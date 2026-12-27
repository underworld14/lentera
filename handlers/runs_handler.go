package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/jobs"
	"app/models"
	"app/runner"
	"app/services"
)

// RunsHandler starts checks of learner code and shows their results.
type RunsHandler struct{}

func NewRunsHandler() *RunsHandler {
	return &RunsHandler{}
}

// MaxRunFiles is the most files that one run can send.
const MaxRunFiles = 20

// CodeFields are the input fields that hold code. The TrimStrings and
// ConvertEmptyStrings middleware do not change them, because spaces and
// empty files are part of the code.
func CodeFields() []string {
	fields := []string{"code"}
	for i := range MaxRunFiles {
		fields = append(fields, fmt.Sprintf("files.%d.content", i))
	}
	return fields
}

// RunForm is the code of one run. Files must be starter files of the lesson.
type RunForm struct {
	Course string        `json:"course"`
	Lesson string        `json:"lesson"`
	Mode   string        `json:"mode"`
	Files  []RunFileForm `json:"files"`
}

func (f *RunForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Course, rule.Required, rule.Max(200)),
		rule.Field(&f.Lesson, rule.Required, rule.Max(200)),
		rule.Field(&f.Mode, rule.Required, rule.In(models.RunModeRun, models.RunModeSubmit)),
		rule.Field(&f.Files, rule.Required, rule.Max(MaxRunFiles)),
	)
}

type RunFileForm struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

func (f *RunFileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Content, rule.Max(64_000)),
	)
}

// runsPerMinute limits the runs of one user, so the sandbox queue stays short.
const runsPerMinute = 30

// Store saves a queued run and dispatches RunChallenge. It returns 202 with
// the run id. The page then reads the events of the run.
func (h *RunsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[RunForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if _, err := rate.Attempt(r, fmt.Sprintf("runs:%d", user.ID), rate.PerMinute(runsPerMinute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("files", "Too many runs. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}
	lesson, err := services.From(r).Content.Lesson(form.Course, form.Lesson)
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !runner.Checkable(lesson.Challenge) {
		return web.Invalid("lesson", "This lesson has no check to run.")
	}

	starter := lesson.Challenge.Files.Starter
	files := make([]runner.File, 0, len(form.Files))
	for _, f := range form.Files {
		if !slices.ContainsFunc(starter, func(s content.File) bool { return s.Name == f.Name }) {
			return web.Invalid("files", "Send only the files of the lesson.")
		}
		files = append(files, runner.File(f))
	}

	run := models.Run{
		UserID: user.ID, CourseSlug: lesson.Course, LessonID: lesson.ID,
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

// Show returns the state of one run of the current user.
func (h *RunsHandler) Show(r *web.Request) *web.Response {
	run, resp := findRun(r)
	if resp != nil {
		return resp
	}
	state, err := runStateWithCompletion(r, run)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(state)
}

// RunState is what the page shows of a run.
type RunState struct {
	ID        int64  `json:"id"`
	Mode      string `json:"mode"`
	Status    string `json:"status"`
	Outcome   string `json:"outcome"`
	Output    string `json:"output"`
	OutputCut bool   `json:"outputCut"`
	Expected  string `json:"expected"`
	Got       string `json:"got"`
	XP        int    `json:"xp"`
	Completed bool   `json:"completed"`
	// Completion is set when this run completed the lesson. The challenge
	// page shows it in the completion toast.
	Completion *Completion `json:"completion,omitempty"`
	// Practice is set when the run was a practice submit that the worker
	// saved as an attempt.
	Practice *PracticeAttemptView `json:"practice,omitempty"`
}

// PracticeAttemptView tells what an attempt changed. A second attempt of a
// problem on the same day is not rated, so its change is 0.
type PracticeAttemptView struct {
	ProblemID    int64   `json:"problemId"`
	Passed       bool    `json:"passed"`
	Rated        bool    `json:"rated"`
	Expected     float64 `json:"expected"`
	RatingChange float64 `json:"ratingChange"`
	// Review tells that the attempt was a due review. NextReview is the
	// due time of the problem card after the attempt.
	Review     bool       `json:"review"`
	NextReview *time.Time `json:"nextReview"`
}

func RunStateOf(run models.Run) RunState {
	return RunState{
		ID: run.ID, Mode: run.Mode, Status: run.Status, Outcome: run.Outcome,
		Output: run.Output, OutputCut: run.OutputCut, Expected: run.Expected, Got: run.Got,
		XP: run.XP, Completed: run.Completed,
	}
}

// runStateWithCompletion adds the completion toast data to a run that
// completed its lesson.
func runStateWithCompletion(ctx context.Context, run models.Run) (RunState, error) {
	state := RunStateOf(run)
	if run.ProblemID != nil {
		return state, addPracticeAttempt(ctx, run, &state)
	}
	if !run.Completed {
		return state, nil
	}
	store := services.From(ctx).Content
	course, err := store.Course(run.CourseSlug)
	if err != nil {
		return state, err
	}
	lesson, err := store.Lesson(run.CourseSlug, run.LessonID)
	if err != nil {
		return state, err
	}
	done, err := NewCompletion(ctx, run.UserID, course, lesson, run.XP)
	if err != nil {
		return state, err
	}
	state.Completion = &done
	return state, nil
}

func addPracticeAttempt(ctx context.Context, run models.Run, state *RunState) error {
	if !run.Final() || run.Mode != models.RunModeSubmit {
		return nil
	}
	a, err := model.Query[models.PracticeAttempt]().WhereEq("run_id", run.ID).First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	state.Practice = &PracticeAttemptView{
		ProblemID: a.ProblemID, Passed: a.Passed, Rated: a.Rated(),
		Expected: a.Expected, RatingChange: a.RatingChange, Review: a.Review,
	}
	card, err := model.Query[models.PracticeReview]().
		WhereEq("user_id", run.UserID).
		WhereEq("problem_id", a.ProblemID).
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	state.Practice.NextReview = &card.Due
	return nil
}

func findRun(r *web.Request) (models.Run, *web.Response) {
	id, err := strconv.ParseInt(r.PathValue("run"), 10, 64)
	if err != nil {
		return models.Run{}, web.Abort(http.StatusNotFound)
	}
	run, err := model.Query[models.Run]().
		WhereEq("id", id).
		WhereEq("user_id", models.CurrentUser(r).ID).
		First(r)
	if err != nil {
		return models.Run{}, web.Fail(err)
	}
	return run, nil
}

// RunEventsHandler streams the status of one run.
type RunEventsHandler struct{}

func NewRunEventsHandler() *RunEventsHandler {
	return &RunEventsHandler{}
}

// runPoll is how often the stream reads the run row. The worker is another
// process, so the stream reads the database.
const runPoll = 250 * time.Millisecond

// runStreamLimit ends a stream that waits too long. It is longer than two
// tries of the job (2 x 90 s).
const runStreamLimit = 4 * time.Minute

// Index sends an event each time the status changes: queued, running, then
// passed, failed or error. The event name is the status.
func (h *RunEventsHandler) Index(r *web.Request) *web.Response {
	run, resp := findRun(r)
	if resp != nil {
		return resp
	}
	return web.StreamEvents(func(send func(web.Event) error) error {
		deadline := time.After(runStreamLimit)
		ticker := time.NewTicker(runPoll)
		defer ticker.Stop()
		last := ""
		for {
			if run.Status != last {
				last = run.Status
				state, err := runStateWithCompletion(r, run)
				if err != nil {
					return err
				}
				if err := send(web.Event{Name: run.Status, Data: state}); err != nil {
					return err
				}
			}
			if run.Final() {
				return nil
			}
			select {
			case <-r.Done():
				return nil
			case <-deadline:
				return send(web.Event{Name: "timeout", Data: "The run takes too long. Reload the page."})
			case <-ticker.C:
			}
			next, err := model.Find[models.Run](r, run.ID)
			if err != nil {
				return err
			}
			run = next
		}
	})
}
