package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/practice"
	"app/runner"
	"app/services"
)

// RunChallenge checks the code of one run in the sandbox. Run the worker
// with the default concurrency of 1: the sandbox runs one job at a time.
type RunChallenge struct {
	RunID int64
}

func (RunChallenge) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 90 * time.Second}
}

func (j RunChallenge) Handle(ctx context.Context) error {
	// The Stop button marks the run as stopped. watchStop cancels the run
	// context then, so the sandbox kills the code at once.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go watchStop(ctx, cancel, j.RunID)
	err := j.handle(ctx)
	if stopped(ctx, j.RunID) {
		return nil
	}
	return err
}

func (j RunChallenge) handle(ctx context.Context) error {
	run, err := model.Find[models.Run](ctx, j.RunID)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	if run.Final() {
		return nil
	}
	if err := setRun(ctx, run.ID, db.Values{"status": models.RunRunning}); err != nil {
		return err
	}

	if run.ProblemID != nil {
		return checkPractice(ctx, run)
	}

	svc := services.From(ctx)
	lesson, err := svc.Content.Lesson(run.CourseSlug, run.LessonID)
	if err != nil {
		return queue.Fail(err)
	}
	verdict, err := runner.Check(ctx, svc.Sandbox, lesson.Challenge, run.Files.V)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	values := verdictValues(verdict)
	if verdict.Pass() && run.Mode == models.RunModeSubmit {
		completed, err := models.CompleteLesson(ctx, run.UserID, run.CourseSlug, run.LessonID)
		if err != nil {
			return err
		}
		xp, err := models.AddLessonXP(ctx, run.UserID, run.CourseSlug, run.LessonID, lesson.Kind)
		if err != nil {
			return err
		}
		values["completed"] = completed
		values["xp"] = xp
	}
	return setRun(ctx, run.ID, values)
}

// checkPractice checks a run of a practice problem. A submit that passes or
// fails is an attempt: it can change the ratings and the review schedule.
func checkPractice(ctx context.Context, run models.Run) error {
	problem, err := model.Find[models.PracticeProblem](ctx, *run.ProblemID)
	if err != nil {
		return queue.Fail(err)
	}
	lang, ok := problem.Languages.V[run.Language]
	if !ok {
		return queue.Fail(fmt.Errorf("practice problem %d has no %q tests", problem.ID, run.Language))
	}
	verdict, err := runner.Check(ctx, services.From(ctx).Sandbox, &lang.Challenge, run.Files.V)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	values := verdictValues(verdict)
	if run.Mode == models.RunModeSubmit && verdict.Outcome != runner.NoCheck {
		if _, err := practice.RecordAttempt(ctx, run.UserID, problem.ID, run.Language, run.ID, verdict.Pass()); err != nil {
			return err
		}
	}
	return setRun(ctx, run.ID, values)
}

func verdictValues(verdict runner.Verdict) db.Values {
	values := db.Values{
		"outcome":    string(verdict.Outcome),
		"output":     verdict.Output,
		"output_cut": verdict.Cut,
		"expected":   verdict.Expected,
		"got":        verdict.Got,
		"exit_code":  verdict.ExitCode,
		"status":     models.RunFailed,
	}
	switch {
	case verdict.Outcome == runner.NoCheck:
		values["status"] = models.RunError
	case verdict.Pass():
		values["status"] = models.RunPassed
	}
	return values
}

// Failed marks the run as an error, so the page stops waiting.
func (j RunChallenge) Failed(ctx context.Context, err error) error {
	return setRun(ctx, j.RunID, db.Values{
		"status": models.RunError,
		"output": "The sandbox did not run the code. Try again. If it fails again, start the worker and Docker.",
	})
}

func setRun(ctx context.Context, id int64, values db.Values) error {
	values["updated_at"] = date.Now(ctx)
	_, err := db.Table("runs").WhereEq("id", id).WhereNe("status", models.RunStopped).Update(ctx, values)
	return err
}

// stopPoll is how often the job looks for the Stop button.
const stopPoll = 250 * time.Millisecond

func watchStop(ctx context.Context, cancel context.CancelFunc, id int64) {
	tick := time.NewTicker(stopPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if stopped(context.WithoutCancel(ctx), id) {
				cancel()
				return
			}
		}
	}
}

// stopped is true when the learner stopped the run, and also when the run
// row is gone: a deleted student or a cleaned-up run has nobody to wait for.
func stopped(ctx context.Context, id int64) bool {
	n, err := db.Table("runs").WhereEq("id", id).WhereNe("status", models.RunStopped).Count(context.WithoutCancel(ctx))
	return err == nil && n == 0
}
