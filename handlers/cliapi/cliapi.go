// Package cliapi serves the learner CLI. A request signs in with a CLI
// token in the Authorization: Bearer header, not with a session.
package cliapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/services"

	"lentera/checkspec"
)

// User is the request guard of the CLI API.
func User(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	return models.UserForCLIToken(r, token)
}

// UserHandler tells the CLI who owns its token.
type UserHandler struct{}

// Show lets the CLI check that its token works.
func (h *UserHandler) Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	return web.JSON(map[string]string{"name": user.Name})
}

// ChecksHandler serves the checks of project lessons.
type ChecksHandler struct{}

// Show returns the checks of one project lesson.
func (h *ChecksHandler) Show(r *web.Request) *web.Response {
	lesson, resp := findLesson(r)
	if resp != nil {
		return resp
	}
	return web.JSON(lesson)
}

type ResultForm struct {
	Steps []StepResultForm `json:"steps"`
}

func (f *ResultForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Steps, rule.Required, rule.Max(100)),
	)
}

type StepResultForm struct {
	Title  string `json:"title"`
	Passed bool   `json:"passed"`
	Output string `json:"output"`
}

func (f *StepResultForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(500)),
		rule.Field(&f.Output, rule.Max(20000)),
	)
}

// ResultsHandler saves the results of CLI runs.
type ResultsHandler struct{}

// resultsPerMinute limits the results of one user. Each result is a row with
// up to 2 MB of output, so a leaked token cannot fill the database fast.
const resultsPerMinute = 30

// Store saves the result of one CLI run. The lesson passes only when the
// CLI sends one passed step for each step of the lesson, in order. The
// first pass completes the lesson.
func (h *ResultsHandler) Store(r *web.Request) *web.Response {
	lesson, resp := findLesson(r)
	if resp != nil {
		return resp
	}
	user := models.CurrentUser(r)
	if _, err := rate.Attempt(r, fmt.Sprintf("cli-results:%d", user.ID), rate.PerMinute(resultsPerMinute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("steps", "Too many results. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}
	form, err := r.Validate[ResultForm]()
	if err != nil {
		return web.Fail(err)
	}
	runnable := lesson.RunnableSteps()
	if len(form.Steps) != len(runnable) {
		return web.Invalid("steps", "Send one result for each step of the lesson.")
	}
	steps := make([]checkspec.StepResult, len(form.Steps))
	for i, step := range form.Steps {
		if step.Title != runnable[i].Label() {
			return web.Invalid("steps", "The steps do not match the checks of the lesson. Update the CLI.")
		}
		steps[i] = checkspec.StepResult(step)
	}
	passed := len(steps) > 0 && !slices.ContainsFunc(steps, func(s checkspec.StepResult) bool { return !s.Passed })

	course := r.PathValue("course")
	result := models.CLICheckResult{UserID: user.ID, CourseSlug: course, LessonID: lesson.LessonID, Passed: passed}
	result.Steps.V = steps
	if err := model.Create(r, &result); err != nil {
		return web.Fail(err)
	}
	completed, xp := false, 0
	if passed {
		if completed, err = models.CompleteLesson(r, user.ID, course, lesson.LessonID); err != nil {
			return web.Fail(err)
		}
		if xp, err = models.AddLessonXP(r, user.ID, course, lesson.LessonID, content.KindProject); err != nil {
			return web.Fail(err)
		}
	}
	return web.Created(map[string]any{"passed": passed, "completed": completed, "xp": xp})
}

func findLesson(r *web.Request) (checkspec.Lesson, *web.Response) {
	checks, err := services.From(r).Content.CLIChecks(r.PathValue("course"))
	if errors.Is(err, content.ErrNotFound) {
		return checkspec.Lesson{}, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return checkspec.Lesson{}, web.Fail(err)
	}
	id := r.PathValue("lesson")
	i := slices.IndexFunc(checks.Lessons, func(l checkspec.Lesson) bool { return l.LessonID == id })
	if i < 0 {
		return checkspec.Lesson{}, web.Abort(http.StatusNotFound)
	}
	return checks.Lessons[i], nil
}
