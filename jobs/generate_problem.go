package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/practice"
	"app/services"
)

// GenerateProblem makes one practice problem with the LLM and checks it in
// the sandbox. It goes through the same worker as RunChallenge, so the
// sandbox runs one job at a time.
type GenerateProblem struct {
	GenerationID int64
}

func (GenerateProblem) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: 5 * time.Minute}
}

func (j GenerateProblem) Handle(ctx context.Context) error {
	svc := services.From(ctx)
	_, err := practice.Produce(ctx, svc.Generator, svc.Sandbox, j.GenerationID)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	return err
}

// Failed rejects the generation, so the page stops waiting.
func (j GenerateProblem) Failed(ctx context.Context, err error) error {
	gen, ferr := model.Find[models.PracticeGeneration](ctx, j.GenerationID)
	if ferr != nil || gen.Final() {
		return nil
	}
	return practice.Reject(ctx, &gen, &practice.Rejection{
		Code:   practice.RejectLLMError,
		Reason: "the generator stopped with an error: " + err.Error(),
	})
}
