package handlers

import (
	"context"
	"errors"
	"fmt"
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
	"app/runner"
)

// FormatsHandler formats the code of the editor in the sandbox. It does not
// use the queue: the call changes no data and the editor waits for the
// answer, so the handler runs one short job and answers at once.
type FormatsHandler struct{}

func NewFormatsHandler() *FormatsHandler {
	return &FormatsHandler{}
}

type FormatForm struct {
	Language string `json:"language"`
	Code     string `json:"code"`
}

func (f *FormatForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Language, rule.Required, rule.Max(40)),
		rule.Field(&f.Code, rule.Max(64_000)),
	)
}

const formatsPerMinute = 30

// formatWait is how long the request waits for the worker.
const formatWait = 20 * time.Second

// Store returns the formatted code and if it is different. When the
// formatter fails, for example on a syntax error, the answer is 422 with
// the first lines of the formatter message.
func (h *FormatsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[FormatForm]()
	if err != nil {
		return web.Fail(err)
	}
	_, err = runner.FormatJob(form.Language, form.Code)
	if errors.Is(err, runner.ErrNoFormatter) {
		return web.Invalid("language", "This language has no formatter.")
	}
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if _, err := rate.Attempt(r, fmt.Sprintf("formats:%d", user.ID), rate.PerMinute(formatsPerMinute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("code", "Too many formats. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}

	f := models.Format{UserID: user.ID, Language: form.Language, Code: form.Code, Status: models.FormatQueued}
	if err := model.Create(r, &f); err != nil {
		return web.Fail(err)
	}
	defer db.Table("formats").WhereEq("id", f.ID).Delete(context.WithoutCancel(r))
	if _, err := queue.Dispatch(r, jobs.FormatCode{FormatID: f.ID}); err != nil {
		return web.Fail(err)
	}
	// The worker runs the formatter, so the web server needs no Docker access.
	deadline := time.Now().Add(formatWait)
	for !f.Final() {
		if time.Now().After(deadline) {
			return web.Invalid("code", "The format took too long. Check that the worker runs.")
		}
		select {
		case <-r.Done():
			return web.Fail(r.Err())
		case <-time.After(100 * time.Millisecond):
		}
		if f, err = model.Find[models.Format](r, f.ID); err != nil {
			return web.Fail(err)
		}
	}
	if f.Status == models.FormatFailed {
		return web.Invalid("code", f.Error)
	}
	return web.JSON(map[string]any{"code": f.Result, "changed": f.Result != form.Code})
}
