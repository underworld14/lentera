package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/practice"
	"app/services"
)

// VerifyProblem checks the generated tests of one bank problem in the
// sandbox. It goes through the same worker as RunChallenge, so the sandbox
// runs one job at a time.
type VerifyProblem struct {
	ProblemID int64
}

func (VerifyProblem) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 3 * time.Minute}
}

func (j VerifyProblem) Handle(ctx context.Context) error {
	_, err := practice.VerifyProblem(ctx, services.From(ctx).Sandbox, j.ProblemID)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	return err
}
