package feature_test

import (
	"fmt"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/runner"
	"app/services"
	"app/tests"

	"lentera/checkspec"
)

// LEN-090: student B must not read or change the data of student A
// through a route, a CLI token or a shared count.

func TestAStudentCannotReachTheRunsOfAnotherStudent(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	problem := practiceProblem(t, client, "target", 850, "basics")

	practiceSubmit(t, client.ActingAs(&a), problem.ID, "solved")
	run, err := model.Query[models.Run]().WhereEq("user_id", a.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/runs/%d", run.ID)

	asB := client.ActingAs(&b)
	asB.GetJSON(path).AssertNotFound()
	asB.Get(path + "/events").AssertNotFound()
	asB.PostJSON(path+"/stop", nil).AssertNotFound()
	client.ActingAs(&a).GetJSON(path).AssertOK()

	// A's pass changes A's rating and review queue only.
	if got := rating(t, client, a.ID, "basics"); got <= 1000 {
		t.Errorf("rating of A = %v, want above 1000", got)
	}
	client.AssertDatabaseMissing("practice_ratings", db.Values{"user_id": b.ID})
	client.AssertDatabaseMissing("practice_reviews", db.Values{"user_id": b.ID})
	client.AssertDatabaseMissing("practice_attempts", db.Values{"user_id": b.ID})
	asB.GetJSON("/practice/reviews").AssertOK().AssertJSONPath("done", float64(0)).AssertJSONPath("due", []any{})
	asB.Get("/practice/skills?language=go").AssertOK().AssertProp("skills.0.memory", nil)
	client.ActingAs(&a).Get("/practice/skills?language=go").AssertOK().AssertProp("skills.0.memory.strength", float64(1))
	// B has not tried the problem, so B still gets it.
	asB.GetJSON("/practice/pick?language=go").AssertOK().AssertJSONPath("problem.slug", "target")
}

func TestAStudentSeesOnlyTheirOwnProgress(t *testing.T) {
	client := tests.New(t)
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	completeLessons(t, client, a.ID, map[string]string{"001-welcome": "reading", "002-variables-quiz": "quiz"})

	client.ActingAs(&b).Get("/dashboard").AssertOK().
		AssertProp("started", false).
		AssertProp("next.id", "001-welcome").
		AssertProp("street.0.done", 0).
		AssertProp("progress.todayXp", 0).
		AssertProp("progress.streak", 0).
		AssertProp("progress.week.6.studied", false)
	client.ActingAs(&a).Get("/dashboard").AssertOK().
		AssertProp("next.done", 2).
		AssertProp("street.0.done", 2).
		AssertProp("progress.week.6.studied", true)
	// The lesson menu shows only the lessons that B completed.
	client.ActingAs(&b).Get("/courses/sample-go-basics/lessons/002-variables-quiz").AssertOK().
		AssertProp("chapter.lessons.0.state", "current").
		AssertProp("chapter.lessons.1.state", "upcoming")
	client.ActingAs(&a).Get("/courses/sample-go-basics/lessons/002-variables-quiz").AssertOK().
		AssertProp("chapter.lessons.0.state", "done").
		AssertProp("chapter.lessons.1.state", "done")

	// B completes a lesson: A's rows stay as they were.
	client.ActingAs(&b).From("/courses/sample-go-basics/lessons/001-welcome").
		Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil)
	done, err := models.CompletedLessons(client.Context(), a.ID, "sample-go-basics")
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 2 {
		t.Errorf("lessons of A = %v, want 2", done)
	}
	client.AssertDatabaseCount("xp_events", 3)

	// A sees a solution: B is still asked first and still gets the XP.
	client.ActingAs(&a).PostJSON("/courses/sample-go-basics/lessons/003-print-greeting/solution", nil).AssertOK()
	client.ActingAs(&b).Get("/courses/sample-go-basics/lessons/003-print-greeting").AssertOK().
		AssertProp("challenge.sawSolution", false)
	if xp, err := models.AddLessonXP(client.Context(), b.ID, "sample-go-basics", "003-print-greeting", "challenge"); err != nil || xp != 10 {
		t.Errorf("XP of B = %d, %v; want 10", xp, err)
	}
}

func TestAStudentCannotUseOrSeeTheCLITokensOfAnotherStudent(t *testing.T) {
	client := tests.New(t)
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	ctx := client.Context()
	if _, err := models.CreateCLIToken(ctx, a.ID, "laptop of A"); err != nil {
		t.Fatal(err)
	}
	token, err := model.Query[models.CLIToken]().WhereEq("user_id", a.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plainB, err := models.CreateCLIToken(ctx, b.ID, "laptop of B")
	if err != nil {
		t.Fatal(err)
	}

	asB := client.ActingAs(&b)
	asB.Get("/settings").AssertOK().AssertProp("cliTokens.0.name", "laptop of B").AssertDontSee("laptop of A")
	asB.From("/settings").Delete("/settings/cli-tokens/" + strconv.FormatInt(token.ID, 10)).AssertNotFound()
	client.AssertDatabaseHas("cli_tokens", db.Values{"id": token.ID})

	// A result sent with B's token belongs to B only.
	client.WithToken(plainB).PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: true}}}).AssertCreated()
	client.AssertDatabaseHas("cli_check_results", db.Values{"user_id": b.ID})
	client.AssertDatabaseMissing("cli_check_results", db.Values{"user_id": a.ID})
	client.AssertDatabaseMissing("lesson_progress", db.Values{"user_id": a.ID})
}

func TestAStudentCannotReadTheGenerationsOfAnotherStudent(t *testing.T) {
	client := tests.New(t)
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	gen := models.PracticeGeneration{UserID: a.ID, Concept: "basics", Language: "go", Status: models.GenerationRejected, RejectCode: "no_draft", Reason: "No draft."}
	if err := model.Create(client.Context(), &gen); err != nil {
		t.Fatal(err)
	}

	asB := client.ActingAs(&b)
	asB.GetJSON(fmt.Sprintf("/practice/generations/%d", gen.ID)).AssertNotFound()
	asB.GetJSON("/practice/generations").AssertOK().AssertDontSee("No draft.")
	asB.GetJSON("/practice/generations/rejects").AssertOK().AssertJSONPath("total", float64(0))
	client.ActingAs(&a).GetJSON("/practice/generations/rejects").AssertOK().AssertJSONPath("total", float64(1))
}

func TestTheTutorBudgetIsCountedPerStudent(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	tests.FakeAI(client)
	svc.TutorLimits = services.TutorLimits{PerMinute: 100, PerDay: 100, MonthlyTokens: 100}
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	if err := models.AddTutorUsage(client.Context(), a.ID, 80, 20); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&a).PostJSON("/tutor/answers", inLesson("Hi")).
		AssertInvalid("question").
		AssertSee("budget for this month")
	client.ActingAs(&b).PostJSON("/tutor/answers", inLesson("Hi")).AssertOK()
	if used, err := models.TutorTokensThisMonth(client.Context(), a.ID); err != nil || used != 100 {
		t.Errorf("tokens of A = %d, %v; want 100", used, err)
	}
}

func TestAStudentHasTheirOwnTutorChat(t *testing.T) {
	client := tests.New(t)
	fake := tests.FakeAI(client)
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	asA, asB := client.ActingAs(&a), client.ActingAs(&b)
	asA.PostJSON("/tutor/answers", inLesson("Question of A")).AssertOK()

	if got := tutorChat(asB, "001-welcome"); len(got.Messages) != 0 {
		t.Errorf("B sees %+v", got.Messages)
	}
	asB.Delete(tutorChatURL("001-welcome")).AssertNoContent()
	asB.PostJSON("/tutor/answers", inLesson("Question of B")).AssertOK()
	if n := len(fake.Requests()[1].Request.Messages); n != 1 {
		t.Errorf("the question of B has %d messages, want 1", n)
	}
	if got := tutorChat(asA, "001-welcome"); len(got.Messages) != 2 || got.Messages[0].Content != "Question of A" {
		t.Errorf("A sees %+v", got.Messages)
	}
}

func TestAStudentCannotUseTheRunOfAnotherStudent(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	svc.Sandbox = &runner.Fake{Func: passWhenSolved}
	fake := tests.FakeAI(client)
	a := client.Create(factories.User)
	b := client.Create(factories.User)
	p := practiceProblem(t, client, "target", 850, "basics")
	practiceSubmit(t, client.ActingAs(&a), p.ID, "solved")
	run, err := model.Query[models.Run]().WhereEq("user_id", a.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	// B explains A's passed run: the same answer as for a run that does
	// not exist, and nothing is saved.
	text := "I loop over the list once and keep the best value, so the cost is linear."
	url := fmt.Sprintf("/practice/problems/%d/explanations", p.ID)
	asB := client.ActingAs(&b)
	asB.PostJSON(url, map[string]any{"text": text, "runId": run.ID}).
		AssertInvalidMessage("runId", "Explain a run of this problem that passed.")
	asB.PostJSON(url, map[string]any{"text": text, "runId": run.ID + 1000}).
		AssertInvalidMessage("runId", "Explain a run of this problem that passed.")
	client.AssertDatabaseEmpty("practice_explanations")
	fake.AssertPromptedCount(0)
}
