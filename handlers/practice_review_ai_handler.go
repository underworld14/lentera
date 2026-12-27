package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/practice"
	"app/services"
	"app/tutor"
)

// PracticeReviewAIHandler shows "Review AI code": the buggy variant of a
// generated problem. The learner finds the line of the bug, fixes it and
// runs the fix through the runs endpoint of the problem. A run is not a
// rated attempt. A pass means that the fix passes all tests.
type PracticeReviewAIHandler struct{}

func NewPracticeReviewAIHandler() *PracticeReviewAIHandler {
	return &PracticeReviewAIHandler{}
}

// PracticeReviewAIView is the buggy code. The sandbox showed that only the
// TargetTest case fails for it. File is the name to send it under.
// LineCheck is true when the server knows the line of the bug.
type PracticeReviewAIView struct {
	Language   string `json:"language"`
	File       string `json:"file"`
	Code       string `json:"code"`
	TargetTest string `json:"targetTest"`
	LineCheck  bool   `json:"lineCheck"`
}

// reviewAIOf gives the buggy variant of p and the line of the bug, or
// false when p has none.
func reviewAIOf(p models.PracticeProblem) (PracticeReviewAIView, int, bool) {
	if p.ReviewAI == nil || !p.Verified(p.ReviewAI.V.Language) {
		return PracticeReviewAIView{}, 0, false
	}
	review := p.ReviewAI.V
	files := p.Languages.V[review.Language].Challenge.Files
	line := 0
	if len(files.Solution) > 0 {
		line = practice.BugLine(files.Solution[0].Content, review.Code)
	}
	return PracticeReviewAIView{
		Language: review.Language, File: files.Starter[0].Name, Code: review.Code,
		TargetTest: review.TargetTest, LineCheck: line > 0,
	}, line, true
}

func (h *PracticeReviewAIHandler) Show(r *web.Request) *web.Response {
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	review, _, ok := reviewAIOf(p)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	head.Merge(r, head.Head{Title: "Review AI code: " + p.Title})
	return inertia.Render("Practice/ReviewAI", inertia.Props{
		"problem": practiceProblemView(p),
		"review":  review,
		"backUrl": practiceProblemURL(p.ID, review.Language),
	})
}

// PracticeReviewAILinesHandler checks the line that the learner picks as
// the line of the bug.
type PracticeReviewAILinesHandler struct{}

func NewPracticeReviewAILinesHandler() *PracticeReviewAILinesHandler {
	return &PracticeReviewAILinesHandler{}
}

// PracticeReviewAILineForm is the picked line, from 1.
type PracticeReviewAILineForm struct {
	Line int `json:"line"`
}

func (f *PracticeReviewAILineForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Line, rule.Required, rule.Min(1)))
}

// Store tells if the picked line is the line of the bug. It does not give
// the right line, so the learner can try again.
func (h *PracticeReviewAILinesHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PracticeReviewAILineForm]()
	if err != nil {
		return web.Fail(err)
	}
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	_, line, ok := reviewAIOf(p)
	if !ok || line == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(map[string]bool{"correct": form.Line == line})
}

// PracticeExplanationsHandler grades the explanation of a passing solution
// with the tutor.
type PracticeExplanationsHandler struct{}

func NewPracticeExplanationsHandler() *PracticeExplanationsHandler {
	return &PracticeExplanationsHandler{}
}

// PracticeExplanationForm is the explanation of the code of one passed run.
type PracticeExplanationForm struct {
	Text  string `json:"text"`
	RunID int64  `json:"runId"`
}

func (f *PracticeExplanationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Text, rule.Required, rule.Min(20), rule.Max(4000)),
		rule.Field(&f.RunID, rule.Required),
	)
}

// explainMaxTokens is the token limit of one grade reply.
// A reasoning model at minimal effort used up to 167 tokens (LEN-097).
const explainMaxTokens = 600

// explainTimeout stops a provider that does not answer.
const explainTimeout = 2 * time.Minute

// Store grades the explanation and saves it. It uses the tutor rate limit
// and the monthly token cap. It returns 200 with the grade (0 to 3) and the
// feedback, or 503 with offline true when the tutor cannot be reached.
func (h *PracticeExplanationsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PracticeExplanationForm]()
	if err != nil {
		return web.Fail(err)
	}
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	user := models.CurrentUser(r)
	// A missing run and another user's run get the same answer, so the
	// message does not tell whether a run id exists.
	run, err := model.Find[models.Run](r, form.RunID)
	if err != nil {
		return web.Invalid("runId", "Explain a run of this problem that passed.")
	}
	if run.UserID != user.ID || run.ProblemID == nil || *run.ProblemID != p.ID || run.Status != models.RunPassed {
		return web.Invalid("runId", "Explain a run of this problem that passed.")
	}

	limits := services.From(r).TutorLimits
	if _, err := rate.Attempt(r, fmt.Sprintf("tutor:%d", user.ID), rate.PerMinute(limits.PerMinute), rate.PerDay(limits.PerDay)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("text", "Too many questions. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}
	used, err := models.TutorTokensThisMonth(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if used >= limits.MonthlyTokens {
		return web.Invalid("text", "The tutor budget for this month is used up. It starts again next month.")
	}

	grader := services.From(r).Tutor.
		Agent(tutor.AgentGrader, tutor.Call{MaxTokens: explainMaxTokens, JSON: true}).
		Instructions(practice.ExplainSystem)
	ctx, cancel := context.WithTimeout(r, explainTimeout)
	defer cancel()
	reply, usage, err := tutor.Ask(ctx, grader.Prompt(practice.ExplainPrompt(p, run.Files.V, form.Text)), nil)
	if uerr := models.AddTutorUsage(context.WithoutCancel(r), user.ID, usage.PromptTokens, usage.CompletionTokens); uerr != nil {
		slog.ErrorContext(r, "tutor usage not saved", "error", uerr)
	}
	if errors.Is(err, tutor.ErrOffline) || errors.Is(err, tutor.ErrNotConfigured) {
		return web.JSON(map[string]any{"offline": true, "message": "The tutor is offline."}).
			WithStatus(http.StatusServiceUnavailable)
	}
	if errors.Is(err, tutor.ErrCutOff) {
		slog.WarnContext(r, "explanation grade cut off")
		return web.JSON(map[string]any{"offline": false, "message": "The tutor gave no grade. Try again."}).
			WithStatus(http.StatusBadGateway)
	}
	if err != nil {
		slog.ErrorContext(r, "explanation grade failed", "error", err)
		return web.JSON(map[string]any{"offline": false, "message": "The tutor is not available."}).
			WithStatus(http.StatusBadGateway)
	}
	grade, feedback, err := practice.ParseGrade(reply)
	if err != nil {
		slog.ErrorContext(r, "explanation grade not read", "error", err)
		return web.JSON(map[string]any{"offline": false, "message": "The tutor gave no grade. Try again."}).
			WithStatus(http.StatusBadGateway)
	}

	e := models.PracticeExplanation{
		UserID: user.ID, ProblemID: p.ID, RunID: run.ID,
		Text: form.Text, Grade: grade, Feedback: feedback,
	}
	if err := model.Create(r, &e); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"id": e.ID, "grade": grade, "maxGrade": practice.MaxGrade, "feedback": feedback})
}
