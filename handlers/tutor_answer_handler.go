package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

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

// TutorQuestionForm is one question. The challenge page also sends the
// code and the latest test output. The reader sends the selected text.
// History holds the earlier messages of the same panel. Reveal is true
// after the learner confirms that they want the full solution.
type TutorQuestionForm struct {
	Question   string             `json:"question"`
	CourseSlug string             `json:"courseSlug"`
	LessonID   string             `json:"lessonId"`
	Selection  string             `json:"selection"`
	Files      []RunFileForm      `json:"files"`
	Output     string             `json:"output"`
	History    []TutorHistoryForm `json:"history"`
	Reveal     bool               `json:"reveal"`
}

func (f *TutorQuestionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Required, rule.Max(2000)),
		rule.Field(&f.CourseSlug, rule.Max(200)),
		rule.Field(&f.LessonID, rule.Max(200)),
		rule.Field(&f.Selection, rule.Max(4000)),
		rule.Field(&f.Files, rule.Max(MaxRunFiles)),
		rule.Field(&f.Output, rule.Max(64_000)),
		rule.Field(&f.History, rule.Max(tutorMaxHistory)),
	)
}

type TutorHistoryForm struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (f *TutorHistoryForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Role, rule.Required, rule.In(string(tutor.RoleUser), string(tutor.RoleAssistant))),
		rule.Field(&f.Content, rule.Required, rule.Max(8000)),
	)
}

const (
	// A reasoning model at minimal effort used up to 274 tokens for a hint
	// (LEN-097); the rest is room for a long answer.
	tutorMaxTokens     = 1000
	tutorLessonContext = 6000
	tutorCodeContext   = 6000
	tutorOutputContext = 3000
	tutorMaxHistory    = 10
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

	solve := form.Reveal
	var lesson *content.Lesson
	var course content.Course
	if form.CourseSlug != "" && form.LessonID != "" {
		found, err := services.From(r).Content.Lesson(form.CourseSlug, form.LessonID)
		if err == nil {
			course, err = services.From(r).Content.Course(form.CourseSlug)
		}
		if errors.Is(err, content.ErrNotFound) {
			return web.Invalid("lessonId", "The lesson does not exist.")
		}
		if err != nil {
			return web.Fail(err)
		}
		lesson = &found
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
	}
	system := tutorSystemPrompt + tutorHintsOnly
	if solve {
		system = tutorSystemPrompt + tutorMaySolve
	}
	if lesson != nil {
		system += "\n\n" + lessonContext(course, *lesson, solve)
	}
	system += learnerContext(form)

	messages := make([]tutor.Message, 0, len(form.History)+1)
	for _, m := range form.History {
		messages = append(messages, tutor.Message{Role: tutor.Role(m.Role), Content: m.Content})
	}
	messages = append(messages, tutor.Message{Role: tutor.RoleUser, Content: form.Question})

	answers := services.From(r).Tutor.Stream(r, tutor.Request{
		System:    system,
		Messages:  messages,
		MaxTokens: tutorMaxTokens,
	})
	return web.StreamEvents(func(send func(web.Event) error) error {
		var answer strings.Builder
		var usage *tutor.Usage
		// Count the tokens also when the learner closes the stream early.
		defer func() {
			if usage == nil {
				prompt := estimateTokens(system)
				for _, m := range messages {
					prompt += estimateTokens(m.Content)
				}
				usage = &tutor.Usage{PromptTokens: prompt, CompletionTokens: estimateTokens(answer.String())}
			}
			if err := models.AddTutorUsage(context.WithoutCancel(r), user.ID, usage.PromptTokens, usage.CompletionTokens); err != nil {
				slog.ErrorContext(r, "tutor usage not saved", "error", err)
			}
		}()

		for chunk, err := range answers {
			if errors.Is(err, tutor.ErrOffline) {
				slog.WarnContext(r, "tutor offline", "error", err)
				usage = &tutor.Usage{}
				return send(web.Event{Name: "offline", Data: "The tutor is offline."})
			}
			if errors.Is(err, tutor.ErrCutOff) {
				slog.WarnContext(r, "tutor answer cut off", "chars", answer.Len())
				if answer.Len() == 0 {
					return send(web.Event{Name: "error", Data: "The tutor gave no answer. Ask a shorter question."})
				}
				return send(web.Event{Name: "error", Data: "The answer is cut off. Ask a shorter question."})
			}
			if err != nil {
				slog.ErrorContext(r, "tutor answer failed", "error", err)
				if answer.Len() == 0 {
					usage = &tutor.Usage{}
				}
				return send(web.Event{Name: "error", Data: "The tutor is not available."})
			}
			if chunk.Text != "" {
				answer.WriteString(chunk.Text)
				if err := send(web.Event{Name: "delta", Data: chunk.Text}); err != nil {
					return err
				}
			}
			if chunk.Usage != nil {
				usage = chunk.Usage
				if err := send(web.Event{Name: "usage", Data: chunk.Usage}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// estimateTokens guesses the tokens of a text when the provider sends no
// usage. Four characters are about one token.
func estimateTokens(text string) int64 {
	return int64((len(text) + 3) / 4)
}

// learnerContext adds the selected text, the code and the test output to
// the system prompt. Each part has a length limit.
func learnerContext(form TutorQuestionForm) string {
	var b strings.Builder
	if form.Selection != "" {
		fmt.Fprintf(&b, "\n\nThe learner selected this text in the lesson:\n\n> %s", strings.ReplaceAll(form.Selection, "\n", "\n> "))
	}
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
