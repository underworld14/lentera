package feature_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/database/factories"
	"app/handlers"
	"app/models"
	"app/tests"
	"app/tutor"
)

// New test file: the tutor-chat routes are new.

type tutorChatState struct {
	Messages  []models.TutorMessage `json:"messages"`
	Answering bool                  `json:"answering"`
}

func tutorChatURL(lesson string) string {
	return "/courses/sample-go-basics/lessons/" + lesson + "/tutor-chat"
}

func tutorChat(as *laraveltest.Client, lesson string) tutorChatState {
	return as.GetJSON(tutorChatURL(lesson)).AssertOK().JSON[tutorChatState]()
}

func TestTheTutorRemembersTheChatOfALesson(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client).For(tutor.AgentTutor, aitest.Text("A list of values."), aitest.Text("Keys and values."))
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.PostJSON("/tutor/answers", inLesson("What is a slice?")).AssertOK()
	as.PostJSON("/tutor/answers", inLesson("And a map?")).AssertOK()

	sent := fake.Requests()[1].Request.Messages
	if len(sent) != 3 || sent[0].Text() != "What is a slice?" || sent[1].Role != ai.RoleAssistant || sent[2].Text() != "And a map?" {
		t.Errorf("second request = %+v", sent)
	}
	want := []models.TutorMessage{
		{Role: "user", Content: "What is a slice?"}, {Role: "assistant", Content: "A list of values."},
		{Role: "user", Content: "And a map?"}, {Role: "assistant", Content: "Keys and values."},
	}
	if got := tutorChat(as, "001-welcome"); got.Answering || !slices.Equal(got.Messages, want) {
		t.Errorf("chat = %+v", got)
	}
	as.GetJSON(tutorChatURL("004-sum-a-slice")).AssertOK().AssertJSONPath("messages", []any{})
	as.GetJSON(tutorChatURL("999-none")).AssertNotFound()
	client.GetJSON(tutorChatURL("001-welcome")).AssertUnauthorized()
}

func TestTheSelectedTextStaysWithItsQuestion(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	body := inLesson("What does this mean?")
	body["selection"] = "line one\nline two"

	as.PostJSON("/tutor/answers", body).AssertOK()
	if got := fake.Requests()[0].LastUserText(); got != "> line one\n> line two\n\nWhat does this mean?" {
		t.Errorf("prompt = %q", got)
	}
	want := models.TutorMessage{Role: "user", Content: "What does this mean?", Selection: "line one\nline two"}
	if got := tutorChat(as, "001-welcome").Messages; len(got) != 2 || got[0] != want {
		t.Errorf("messages = %+v", got)
	}
}

func TestAnAnswerIsSavedWhenTheStudentLeaves(t *testing.T) {
	client := tests.New(t)
	tests.FakeAI(client).For(tutor.AgentTutor, aitest.Text("The whole answer.").WithUsage(ai.Usage{InputTokens: 40, OutputTokens: 20}))
	user := client.Create(factories.User)
	ctx := client.Context()
	chat, err := models.ClaimTutorChat(ctx, user.ID, "sample-go-basics", "001-welcome")
	if err != nil || chat == nil {
		t.Fatalf("chat = %v, %v", chat, err)
	}

	gone, leave := context.WithCancel(ctx)
	leave()
	_ = handlers.StreamTutorAnswer(gone, chat, handlers.TutorTurn{System: "Be kind.", Question: "Hi"}, func(web.Event) error {
		return errors.New("the browser is gone")
	})

	got := tutorChat(client.ActingAs(&user), "001-welcome")
	if got.Answering || len(got.Messages) != 2 || got.Messages[1].Content != "The whole answer." {
		t.Errorf("chat = %+v", got)
	}
	if used, _ := models.TutorTokensThisMonth(ctx, user.ID); used != 60 {
		t.Errorf("tokens = %d, want 60", used)
	}
}

// New test: TestAdminDeletesAStudentAndTheirData deletes between answers.
// This one deletes while the model makes an answer.
func TestADeletedStudentLeavesNoAnswer(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ctx := client.Context()
	tests.FakeAI(client).RespondFunc(func(aitest.RecordedRequest) (aitest.Reply, error) {
		if err := models.DeleteTutorChats(ctx, user.ID); err != nil {
			t.Error(err)
		}
		if _, err := model.Query[models.User]().WhereEq("id", user.ID).Delete(ctx); err != nil {
			t.Error(err)
		}
		return aitest.Text("A private answer."), nil
	})
	chat, err := models.ClaimTutorChat(ctx, user.ID, "sample-go-basics", "001-welcome")
	if err != nil || chat == nil {
		t.Fatalf("chat = %v, %v", chat, err)
	}

	_ = handlers.StreamTutorAnswer(ctx, chat, handlers.TutorTurn{System: "Be kind.", Question: "Hi"}, func(web.Event) error { return nil })

	for _, table := range []string{"tutor_chats", "tutor_usage", "agent_conversations", "agent_conversation_messages"} {
		client.AssertDatabaseMissing(table, db.Values{"user_id": user.ID})
	}
}

func TestOneAnswerAtATimePerLesson(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	claim := func() *models.TutorChat {
		chat, err := models.ClaimTutorChat(client.Context(), user.ID, "sample-go-basics", "001-welcome")
		if err != nil {
			t.Fatal(err)
		}
		return chat
	}
	if claim() == nil || claim() != nil {
		t.Fatal("two answers at the same time have the chat")
	}

	as.PostJSON("/tutor/answers", inLesson("Hi")).
		AssertInvalidMessage("question", "The tutor is still answering. Wait a moment.")
	as.DeleteJSON(tutorChatURL("001-welcome"), nil).
		AssertInvalidMessage("question", "Wait for the answer, then start over.")
	if got := tutorChat(as, "001-welcome"); !got.Answering {
		t.Errorf("chat = %+v, want answering", got)
	}
	fake.AssertPromptedCount(0)

	// A server that stopped during an answer does not block the chat.
	client.Travel(models.TutorAnswerLimit + time.Second)
	if got := tutorChat(as, "001-welcome"); got.Answering {
		t.Errorf("chat after the limit = %+v", got)
	}
	as.PostJSON("/tutor/answers", inLesson("Hi")).AssertOK().AssertSee("event: delta")
}

func TestAnEmptyAnswerIsNotShown(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client).For(tutor.AgentTutor, aitest.Text("").WithFinishReason(ai.FinishLength))
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.PostJSON("/tutor/answers", inLesson("Hi")).AssertOK().AssertSee("The tutor gave no answer.")
	if got := tutorChat(as, "001-welcome").Messages; len(got) != 1 || got[0].Content != "Hi" {
		t.Errorf("messages = %+v", got)
	}
	// Some models refuse an empty message.
	as.PostJSON("/tutor/answers", inLesson("Hi again")).AssertOK()
	for _, m := range fake.Requests()[1].Request.Messages {
		if m.Text() == "" {
			t.Errorf("empty message in %+v", fake.Requests()[1].Request.Messages)
		}
	}
}

func TestStartOverDeletesTheChat(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.DeleteJSON(tutorChatURL("001-welcome"), nil).AssertNoContent()
	as.PostJSON("/tutor/answers", inLesson("Hi")).AssertOK()
	as.DeleteJSON(tutorChatURL("001-welcome"), nil).AssertNoContent()

	if got := tutorChat(as, "001-welcome").Messages; len(got) != 0 {
		t.Errorf("messages = %+v", got)
	}
	for _, table := range []string{"tutor_chats", "agent_conversations", "agent_conversation_messages"} {
		client.AssertDatabaseEmpty(table)
	}
	as.PostJSON("/tutor/answers", inLesson("Hello")).AssertOK()
	if n := len(fake.Requests()[1].Request.Messages); n != 1 {
		t.Errorf("messages after start over = %d, want 1", n)
	}
}
