package handlers

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/practice"
	"app/services"
)

// PracticeGenerationsHandler starts and shows the generation of new
// practice problems by the LLM.
type PracticeGenerationsHandler struct{}

func NewPracticeGenerationsHandler() *PracticeGenerationsHandler {
	return &PracticeGenerationsHandler{}
}

// PracticeGenerationForm asks for one new problem.
type PracticeGenerationForm struct {
	Concept  string `json:"concept"`
	Language string `json:"language"`
}

func (f *PracticeGenerationForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Concept, rule.Required, rule.Max(40), rule.Regex(`^[a-z][a-z0-9 -]*$`)),
		rule.Field(&f.Language, rule.Required, rule.In(practice.Languages...)),
	)
}

// PracticeGenerationView is one generation. ProblemID is set when the
// status is ready, and Reason when it is rejected.
type PracticeGenerationView struct {
	ID        int64     `json:"id"`
	Status    string    `json:"status"`
	Concept   string    `json:"concept"`
	Language  string    `json:"language"`
	ProblemID *int64    `json:"problemId"`
	Reason    *string   `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}

func practiceGenerationView(g models.PracticeGeneration) PracticeGenerationView {
	view := PracticeGenerationView{
		ID: g.ID, Status: g.Status, Concept: g.Concept, Language: g.Language,
		ProblemID: g.ProblemID, CreatedAt: g.CreatedAt,
	}
	if g.Status == models.GenerationRejected {
		view.Reason = &g.Reason
	}
	return view
}

// generationsListed is the number of generations that Index lists.
const generationsListed = 20

// Index lists the latest generations of the current user, the newest first.
func (h *PracticeGenerationsHandler) Index(r *web.Request) *web.Response {
	rows, err := model.Query[models.PracticeGeneration]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		OrderByDesc("id").
		Limit(generationsListed).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	views := make([]PracticeGenerationView, len(rows))
	for i, g := range rows {
		views[i] = practiceGenerationView(g)
	}
	return web.JSON(views)
}

func (h *PracticeGenerationsHandler) Show(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("generation"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	g, err := model.Find[models.PracticeGeneration](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if g.UserID != models.CurrentUser(r).ID {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(practiceGenerationView(g))
}

// Store saves a generation with a random mix and dispatches
// GenerateProblem. It returns 202 with the URL to poll.
func (h *PracticeGenerationsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PracticeGenerationForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	used, err := models.TutorTokensThisMonth(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if used >= services.From(r).TutorLimits.MonthlyTokens {
		return web.Invalid("concept", "The tutor budget for this month is used up. It starts again next month.")
	}
	perHour := services.From(r).GenerationsPerHour
	if _, err := rate.Attempt(r, fmt.Sprintf("generations:%d", user.ID), rate.PerHour(perHour)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("concept", "Too many new problems. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}

	g := models.PracticeGeneration{
		UserID: user.ID, Concept: form.Concept, Language: form.Language,
		Mix:    db.NewJSON(practice.RandomMix(form.Concept, rand.IntN)),
		Status: models.GenerationGenerating,
	}
	if err := model.Create(r, &g); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.GenerateProblem{GenerationID: g.ID}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"id": g.ID, "status": g.Status, "url": fmt.Sprintf("/practice/generations/%d", g.ID),
	}).WithStatus(http.StatusAccepted)
}

// PracticeGenerationRejectsHandler counts the rejected generations of the
// current user for each reject code.
type PracticeGenerationRejectsHandler struct{}

func NewPracticeGenerationRejectsHandler() *PracticeGenerationRejectsHandler {
	return &PracticeGenerationRejectsHandler{}
}

func (h *PracticeGenerationRejectsHandler) Index(r *web.Request) *web.Response {
	counts, err := practice.RejectCounts(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	return web.JSON(map[string]any{"total": total, "codes": counts})
}

// PracticeFlagsHandler flags a bad practice problem.
type PracticeFlagsHandler struct{}

func NewPracticeFlagsHandler() *PracticeFlagsHandler {
	return &PracticeFlagsHandler{}
}

// PracticeFlagForm tells why the problem is bad.
type PracticeFlagForm struct {
	Reason string `json:"reason"`
}

func (f *PracticeFlagForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.Max(500)),
	)
}

// Store flags the problem. It leaves the pick and the review queue of the
// current user, and of everyone when the user is an admin.
func (h *PracticeFlagsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PracticeFlagForm]()
	if err != nil {
		return web.Fail(err)
	}
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	if err := practice.Flag(r, *models.CurrentUser(r), p.ID, form.Reason); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
