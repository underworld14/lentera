package jobs

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/runner"
	"app/services"
)

// FormatCode runs gofmt, ruff format or prettier in the sandbox for the
// Format button. Only the worker talks to Docker (LEN-066).
type FormatCode struct {
	FormatID int64
}

func (FormatCode) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 30 * time.Second}
}

func (j FormatCode) Handle(ctx context.Context) error {
	f, err := model.Find[models.Format](ctx, j.FormatID)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	if f.Final() {
		return nil
	}
	values := db.Values{"status": models.FormatFailed}
	job, err := runner.FormatJob(f.Language, f.Code)
	switch {
	case err != nil:
		values["error"] = err.Error()
	default:
		res, err := services.From(ctx).Sandbox.Run(ctx, job)
		switch {
		case errors.Is(err, runner.ErrDown):
			values["error"] = "The sandbox is not running. Try again later."
		case err != nil:
			values["error"] = err.Error()
		case res.TimedOut || res.ExitCode != 0:
			values["error"] = "The code was not formatted. " + firstLines(res.Output, 3)
		default:
			values["status"], values["result"] = models.FormatDone, res.Stdout
		}
	}
	values["updated_at"] = date.Now(ctx)
	_, err = db.Table("formats").WhereEq("id", f.ID).Update(ctx, values)
	return err
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
