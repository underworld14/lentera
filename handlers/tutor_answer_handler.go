package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/services"
	"app/tutor"
)

// TutorAnswerHandler streams a tutor answer as server-sent events.
type TutorAnswerHandler struct{}

func NewTutorAnswerHandler() *TutorAnswerHandler {
	return &TutorAnswerHandler{}
}

// TutorQuestionForm is one question about a lesson. The challenge page also
// sends the code and the latest test output. The reader sends the selected
// text. Reveal is true after the learner confirms that they want the full
// solution.
type TutorQuestionForm struct {
	Question   string        `json:"question"`
	CourseSlug string        `json:"courseSlug"`
	LessonID   string        `json:"lessonId"`
	Selection  string        `json:"selection"`
	Files      []RunFileForm `json:"files"`
	Output     string        `json:"output"`
	Reveal     bool          `json:"reveal"`
}

func (f *TutorQuestionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Required, rule.Max(2000)),
		rule.Field(&f.CourseSlug, rule.Required, rule.Max(200)),
		rule.Field(&f.LessonID, rule.Required, rule.Max(200)),
		rule.Field(&f.Selection, rule.Max(4000)),
		rule.Field(&f.Files, rule.Max(MaxRunFiles)),
		rule.Field(&f.Output, rule.Max(64_000)),
	)
}

const (
	// A reasoning model at minimal effort used up to 274 tokens for a hint
	// (LEN-097); the rest is room for a long answer.
	tutorMaxTokens     = 1000
	tutorLessonContext = 6000
	tutorCodeContext   = 6000
	tutorOutputContext = 3000
	// tutorMaxHistory is the number of earlier messages that the model gets.
	tutorMaxHistory = 10
	// tutorFailedRuns is the number of failed runs of a lesson after which
	// the tutor can give the full solution.
	tutorFailedRuns = 3
	// The tutor gives hints first. The server decides when it can give the
	// full solution: after tutorFailedRuns failed runs of the lesson, or
	// when the learner confirms a reveal.
	tutorSystemPrompt = "You are a patient coding tutor for one learner. Give hints first: one small hint or one guiding question at a time. " +
		"Keep answers short. Use Markdown and fenced code blocks. "
	tutorHintsOnly = "Never write the full solution, even if the learner asks for it. Explain the idea and point at the problem instead."
	tutorMaySolve  = "The learner may now see the full solution. Give a hint first when it helps. Give the full solution when the learner asks for it."
)

// Store sends "delta" events with text, one "usage" event with the token
// counts, an "offline" event when the provider cannot be reached, and an
// "error" event for other failures. Each user has a rate limit and a
// monthly token cap.
func (h *TutorAnswerHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[TutorQuestionForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	limits := services.From(r).TutorLimits

	const stillAnswering = "The tutor is still answering. Wait a moment."
	chat, err := models.FindTutorChat(r, user.ID, form.CourseSlug, form.LessonID)
	if err != nil {
		return web.Fail(err)
	}
	if chat.Answering(date.Now(r)) {
		return web.Invalid("question", stillAnswering)
	}

	if _, err := rate.Attempt(r, fmt.Sprintf("tutor:%d", user.ID), rate.PerMinute(limits.PerMinute), rate.PerDay(limits.PerDay)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("question", "Too many questions. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}
	used, err := models.TutorTokensThisMonth(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if used >= limits.MonthlyTokens {
		return web.Invalid("question", "The tutor budget for this month is used up. It starts again next month.")
	}

	lesson, err := services.From(r).Content.Lesson(form.CourseSlug, form.LessonID)
	var course content.Course
	if err == nil {
		course, err = services.From(r).Content.Course(form.CourseSlug)
	}
	if errors.Is(err, content.ErrNotFound) {
		return web.Invalid("lessonId", "The lesson does not exist.")
	}
	if err != nil {
		return web.Fail(err)
	}
	solve := form.Reveal
	if !solve {
		failed, err := model.Query[models.Run]().
			WhereEq("user_id", user.ID).
			WhereEq("course_slug", form.CourseSlug).
			WhereEq("lesson_id", form.LessonID).
			WhereEq("status", models.RunFailed).
			Count(r)
		if err != nil {
			return web.Fail(err)
		}
		solve = failed >= tutorFailedRuns
	}
	system := tutorSystemPrompt + tutorHintsOnly
	if solve {
		system = tutorSystemPrompt + tutorMaySolve
	}
	system += "\n\n" + lessonContext(course, lesson, solve) + learnerContext(form)

	chat, err = models.ClaimTutorChat(r, user.ID, form.CourseSlug, form.LessonID)
	if err != nil {
		return web.Fail(err)
	}
	if chat == nil {
		return web.Invalid("question", stillAnswering)
	}
	turn := TutorTurn{System: system, Question: form.Question, Selection: form.Selection}
	return web.StreamEvents(func(send func(web.Event) error) error {
		return StreamTutorAnswer(r, chat, turn, send)
	})
}

// TutorTurn is one question for the model. System has the rules, the lesson
// and the code of the learner. It is not saved.
type TutorTurn struct {
	System    string
	Question  string
	Selection string
}

// prompt quotes the selected text in front of the question, so the model
// still has it in later turns.
func (t TutorTurn) prompt() string {
	if t.Selection == "" {
		return t.Question
	}
	return "> " + strings.ReplaceAll(t.Selection, "\n", "\n> ") + "\n\n" + t.Question
}

// StreamTutorAnswer asks the model in a chat from models.ClaimTutorChat. It
// saves the question and the answer, counts the tokens and frees the chat.
// It goes on when send fails or ctx is canceled, so an answer is complete
// when the learner comes back.
func StreamTutorAnswer(ctx context.Context, chat *models.TutorChat, turn TutorTurn, send func(web.Event) error) error {
	ctx = context.WithoutCancel(ctx)
	defer func() {
		if err := chat.EndAnswer(ctx); err != nil {
			slog.ErrorContext(ctx, "tutor chat not freed", "error", err)
		}
	}()
	var sendErr error
	emit := func(event web.Event) error {
		if sendErr == nil {
			sendErr = send(event)
		}
		return sendErr
	}

	prompt := services.From(ctx).Tutor.
		Agent(tutor.AgentTutor, tutor.Call{MaxTokens: tutorMaxTokens}).
		Instructions(turn.System).
		Prompt(turn.prompt()).
		Conversation(ai.ConversationID(chat.ConversationID), ai.OwnerFor(chat.UserID)).
		MaxConversationMessages(tutorMaxHistory).
		Meta("question", turn.Question).
		Meta("selection", turn.Selection).
		// An answer that was cut off before its first word is saved empty,
		// and some models refuse an empty message.
		PrepareStep(func(_ context.Context, step *ai.PendingStep) error {
			step.Messages = slices.DeleteFunc(slices.Clone(step.Messages), func(m ai.Message) bool { return m.Text() == "" })
			return nil
		})
	// The answer ends before another question can take the chat.
	askCtx, cancel := context.WithTimeout(ctx, models.TutorAnswerLimit-10*time.Second)
	defer cancel()
	answer, usage, err := tutor.Ask(askCtx, prompt, func(ev ai.StreamEvent[string]) error {
		switch ev.Kind {
		case ai.StreamEventStart:
			if chat.ConversationID == "" {
				return chat.SetConversation(ctx, ev.ConversationID)
			}
		case ai.StreamEventTextDelta:
			_ = emit(web.Event{Name: "delta", Data: ev.Delta})
		}
		return nil
	})
	cutOff := errors.Is(err, tutor.ErrCutOff)
	if err != nil && !cutOff && answer == "" {
		usage = tutor.Usage{}
	}
	if err := models.AddTutorUsage(ctx, chat.UserID, usage.PromptTokens, usage.CompletionTokens); err != nil {
		slog.ErrorContext(ctx, "tutor usage not saved", "error", err)
	}

	switch {
	case errors.Is(err, tutor.ErrOffline):
		slog.WarnContext(ctx, "tutor offline", "error", err)
		return emit(web.Event{Name: "offline", Data: "The tutor is offline."})
	case cutOff:
		slog.WarnContext(ctx, "tutor answer cut off", "chars", len(answer))
		if answer == "" {
			return emit(web.Event{Name: "error", Data: "The tutor gave no answer. Ask a shorter question."})
		}
		return emit(web.Event{Name: "error", Data: "The answer is cut off. Ask a shorter question."})
	case err != nil:
		slog.ErrorContext(ctx, "tutor answer failed", "error", err)
		return emit(web.Event{Name: "error", Data: "The tutor is not available."})
	}
	return emit(web.Event{Name: "usage", Data: usage})
}

// learnerContext adds the code and the test output to the system prompt. Each part has a length limit.
func learnerContext(form TutorQuestionForm) string {
	var b strings.Builder
	if len(form.Files) > 0 {
		b.WriteString("\n\nThe code of the learner:")
		left := tutorCodeContext
		for _, f := range form.Files {
			text := cut(f.Content, left)
			left -= len(text)
			fmt.Fprintf(&b, "\n\n%s:\n```\n%s\n```", f.Name, text)
			if left <= 0 {
				break
			}
		}
	}
	if strings.TrimSpace(form.Output) != "" {
		fmt.Fprintf(&b, "\n\nThe latest test output:\n```\n%s\n```", cut(form.Output, tutorOutputContext))
	}
	return b.String()
}

func cut(s string, n int) string {
	if n < 0 {
		n = 0
	}
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "")
	}
	return s
}

// lessonContext tells the tutor where the learner is: the course, the
// chapter, the lesson and its text. A quiz gives its questions; the answers
// only when the tutor may solve.
func lessonContext(c content.Course, l content.Lesson, solve bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The learner takes the course %q (language: %s).", c.Title, c.Language)
	fmt.Fprintf(&b, " They are in chapter %d of %d, %q, at lesson %d of the chapter: %q (%s).",
		l.Chapter, len(c.Chapters), l.ChapterTitle, l.LessonInChapter, l.Title, l.Kind)
	if l.Challenge != nil && l.Challenge.Language != "" {
		fmt.Fprintf(&b, " The code of the lesson is %s.", l.Challenge.Language)
	}
	fmt.Fprintf(&b, " Lesson text:\n\n%s", cut(l.Content, tutorLessonContext))
	if len(l.Quiz) > 0 {
		b.WriteString("\n\nThe quiz of the lesson:")
		for i, q := range l.Quiz {
			fmt.Fprintf(&b, "\n\n%d. %s", i+1, q.Question)
			for j, o := range q.Options {
				fmt.Fprintf(&b, "\n   %c) %s", 'a'+j, o)
			}
			if solve && q.AnswerIndex >= 0 && q.AnswerIndex < len(q.Options) {
				fmt.Fprintf(&b, "\n   Correct answer: %c", 'a'+q.AnswerIndex)
			}
		}
	}
	return b.String()
}
