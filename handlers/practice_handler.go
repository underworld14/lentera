package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/jobs"
	"app/models"
	"app/practice"
	"app/runner"
)

// PracticeLanguageQuery picks the language of a practice request.
type PracticeLanguageQuery struct {
	Language string `json:"language"`
}

func (q *PracticeLanguageQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Language, rule.Required, rule.In(practice.Languages...)),
	)
}

// PracticeProblemView is what a page shows of a practice problem. Only
// verified languages are in it.
type PracticeProblemView struct {
	ID        int64                           `json:"id"`
	Slug      string                          `json:"slug"`
	Title     string                          `json:"title"`
	Statement string                          `json:"statement"`
	Concepts  []string                        `json:"concepts"`
	Rating    float64                         `json:"rating"`
	Source    string                          `json:"source"`
	License   string                          `json:"license"`
	Languages map[string]PracticeLanguageView `json:"languages"`
}

// PracticeLanguageView gives the files of one language. The test files are
// read-only, so the page can show them.
type PracticeLanguageView struct {
	Signature string         `json:"signature"`
	Starter   []content.File `json:"starter"`
	Tests     []content.File `json:"tests"`
}

func practiceProblemView(p models.PracticeProblem) PracticeProblemView {
	view := PracticeProblemView{
		ID: p.ID, Slug: p.Slug, Title: p.Title, Statement: p.Statement,
		Concepts: p.Concepts.V, Rating: p.Rating, Source: p.Source, License: p.License,
		Languages: map[string]PracticeLanguageView{},
	}
	for name, l := range p.Languages.V {
		if l.Status == models.LanguageVerified {
			view.Languages[name] = PracticeLanguageView{
				Signature: l.Signature, Starter: l.Challenge.Files.Starter, Tests: l.Challenge.Files.Tests,
			}
		}
	}
	return view
}

func findPracticeProblem(r *web.Request) (models.PracticeProblem, *web.Response) {
	id, err := strconv.ParseInt(r.PathValue("problem"), 10, 64)
	if err != nil {
		return models.PracticeProblem{}, web.Abort(http.StatusNotFound)
	}
	p, err := model.Find[models.PracticeProblem](r, id)
	if err != nil {
		return p, web.Fail(err)
	}
	if p.Status != models.ProblemVerified {
		return p, web.Abort(http.StatusNotFound)
	}
	return p, nil
}

// PracticeProblemsHandler shows one problem of the practice bank.
type PracticeProblemsHandler struct{}

func NewPracticeProblemsHandler() *PracticeProblemsHandler {
	return &PracticeProblemsHandler{}
}

// Show is the practice problem page. When the problem is in today's queue,
// the page shows its place, and the next URL goes to the next problem of
// the queue. Otherwise the next URL goes back to the practice home.
func (h *PracticeProblemsHandler) Show(r *web.Request) *web.Response {
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	user := models.CurrentUser(r)
	view := practiceProblemView(p)
	language := practiceLanguage(r)
	if _, ok := view.Languages[language]; !ok {
		for _, l := range practice.Languages {
			if _, ok := view.Languages[l]; ok {
				language = l
				break
			}
		}
	}

	all, err := practice.Ratings(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	ratings := map[string]float64{}
	for _, c := range p.Concepts.V {
		ratings[c] = models.StartRating
		if v, ok := all[c]; ok {
			ratings[c] = v
		}
	}
	queue, err := practice.Today(r, user.ID, language)
	if err != nil {
		return web.Fail(err)
	}
	var place any
	next := "/practice"
	for i, item := range queue.Items {
		if item.Problem.ID != p.ID {
			continue
		}
		place = map[string]int{"position": queue.Done + i + 1, "size": queue.Size}
		if i+1 < len(queue.Items) {
			next = practiceProblemURL(queue.Items[i+1].Problem.ID, language)
		}
	}
	if place == nil {
		for _, item := range queue.Items {
			next = practiceProblemURL(item.Problem.ID, language)
			break
		}
	}

	features := practiceFeatures(r)
	features.ReviewAI = p.ReviewAI != nil && p.Verified(p.ReviewAI.V.Language)
	head.Merge(r, head.Head{Title: p.Title})
	return inertia.Render("Practice/Problem", inertia.Props{
		"problem":    view,
		"language":   language,
		"ratings":    ratings,
		"difficulty": practice.Difficulty(practice.Expected(practice.UserRating(all, p.Concepts.V), p.Rating)),
		"generated":  generated(p),
		"queue":      place,
		"nextUrl":    next,
		"features":   features,
	})
}

// PracticePickHandler gives the next new problem for the current user.
type PracticePickHandler struct{}

func NewPracticePickHandler() *PracticePickHandler {
	return &PracticePickHandler{}
}

// PracticePickView is the next problem. Problem is null when no problem
// fits: all are tried, locked, or not verified in the language.
type PracticePickView struct {
	Language   string               `json:"language"`
	Problem    *PracticeProblemView `json:"problem"`
	UserRating float64              `json:"userRating"`
	Expected   float64              `json:"expected"`
}

func (h *PracticePickHandler) Show(r *web.Request) *web.Response {
	query, err := r.Query[PracticeLanguageQuery]()
	if err != nil {
		return web.Fail(err)
	}
	pick, ok, err := practice.Next(r, models.CurrentUser(r).ID, query.Language)
	if err != nil {
		return web.Fail(err)
	}
	view := PracticePickView{Language: query.Language}
	if ok {
		p := practiceProblemView(pick.Problem)
		view.Problem, view.UserRating, view.Expected = &p, pick.UserRating, pick.Expected
	}
	return web.JSON(view)
}

// PracticeRunsHandler starts a check of the code for a practice problem.
type PracticeRunsHandler struct{}

func NewPracticeRunsHandler() *PracticeRunsHandler {
	return &PracticeRunsHandler{}
}

// PracticeRunForm is the code of one practice run. A submit is an attempt.
type PracticeRunForm struct {
	Language string        `json:"language"`
	Mode     string        `json:"mode"`
	Files    []RunFileForm `json:"files"`
}

func (f *PracticeRunForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Language, rule.Required, rule.In(practice.Languages...)),
		rule.Field(&f.Mode, rule.Required, rule.In(models.RunModeRun, models.RunModeSubmit)),
		rule.Field(&f.Files, rule.Required, rule.Max(MaxRunFiles)),
	)
}

// Store saves a queued run and dispatches RunChallenge, as RunsHandler.Store
// does for a lesson. It returns 202 with the events URL of the run.
func (h *PracticeRunsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PracticeRunForm]()
	if err != nil {
		return web.Fail(err)
	}
	p, resp := findPracticeProblem(r)
	if resp != nil {
		return resp
	}
	if !p.Verified(form.Language) {
		return web.Invalid("language", "This problem has no checked tests in this language.")
	}
	user := models.CurrentUser(r)
	if _, err := rate.Attempt(r, fmt.Sprintf("runs:%d", user.ID), rate.PerMinute(runsPerMinute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("files", "Too many runs. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}

	starter := p.Languages.V[form.Language].Challenge.Files.Starter
	files := make([]runner.File, 0, len(form.Files))
	for _, f := range form.Files {
		if !slices.ContainsFunc(starter, func(s content.File) bool { return s.Name == f.Name }) {
			return web.Invalid("files", "Send only the files of the problem.")
		}
		files = append(files, runner.File(f))
	}

	run := models.Run{
		UserID: user.ID, ProblemID: &p.ID, Language: form.Language,
		Mode: form.Mode, Status: models.RunQueued,
	}
	run.Files.V = files
	if err := model.Create(r, &run); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.RunChallenge{RunID: run.ID}); err != nil {
		return web.Fail(err)
	}
	events := fmt.Sprintf("/runs/%d/events", run.ID)
	return web.JSON(map[string]any{"id": run.ID, "status": run.Status, "events": events}).
		WithStatus(http.StatusAccepted)
}

// PracticeRatingsHandler lists the concepts with the rating of the current
// user and the lessons that still lock them.
type PracticeRatingsHandler struct{}

func NewPracticeRatingsHandler() *PracticeRatingsHandler {
	return &PracticeRatingsHandler{}
}

type PracticeConceptView struct {
	Concept string   `json:"concept"`
	Rating  float64  `json:"rating"`
	Locked  bool     `json:"locked"`
	Lessons []string `json:"lessons"`
}

func (h *PracticeRatingsHandler) Index(r *web.Request) *web.Response {
	userID := models.CurrentUser(r).ID
	ratings, err := practice.Ratings(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	locked, err := practice.Locked(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	concepts, err := practice.Concepts(r)
	if err != nil {
		return web.Fail(err)
	}
	views := make([]PracticeConceptView, len(concepts))
	for i, c := range concepts {
		rating := models.StartRating
		if v, ok := ratings[c]; ok {
			rating = v
		}
		views[i] = PracticeConceptView{Concept: c, Rating: rating, Locked: len(locked[c]) > 0, Lessons: locked[c]}
		if views[i].Lessons == nil {
			views[i].Lessons = []string{}
		}
	}
	return web.JSON(views)
}

// PracticeReviewsHandler gives the FSRS review queue of the current user.
type PracticeReviewsHandler struct{}

func NewPracticeReviewsHandler() *PracticeReviewsHandler {
	return &PracticeReviewsHandler{}
}

type PracticeReviewQueueView struct {
	Limit   int                  `json:"limit"`
	Done    int                  `json:"done"`
	Waiting int                  `json:"waiting"`
	Due     []PracticeReviewView `json:"due"`
}

type PracticeReviewView struct {
	ProblemID int64     `json:"problemId"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title"`
	Concepts  []string  `json:"concepts"`
	Languages []string  `json:"languages"`
	Due       time.Time `json:"due"`
	Reps      uint64    `json:"reps"`
	Lapses    uint64    `json:"lapses"`
}

func (h *PracticeReviewsHandler) Index(r *web.Request) *web.Response {
	queue, err := practice.DueReviews(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	view := PracticeReviewQueueView{Limit: queue.Limit, Done: queue.Done, Waiting: queue.Waiting, Due: []PracticeReviewView{}}
	for _, item := range queue.Due {
		var langs []string
		for _, lang := range practice.Languages {
			if item.Problem.Verified(lang) {
				langs = append(langs, lang)
			}
		}
		view.Due = append(view.Due, PracticeReviewView{
			ProblemID: item.Problem.ID, Slug: item.Problem.Slug, Title: item.Problem.Title,
			Concepts: item.Problem.Concepts.V, Languages: langs,
			Due: item.Due, Reps: item.Reps, Lapses: item.Lapses,
		})
	}
	return web.JSON(view)
}
