package handlers

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// RunStopsHandler stops a run of the current user (the Stop button). The
// web server has no Docker access, so it only marks the run. The worker
// sees the mark, stops the code in the sandbox and keeps no result.
type RunStopsHandler struct{}

func NewRunStopsHandler() *RunStopsHandler {
	return &RunStopsHandler{}
}

func (h *RunStopsHandler) Store(r *web.Request) *web.Response {
	run, resp := findRun(r)
	if resp != nil {
		return resp
	}
	if !run.Final() {
		_, err := db.Table("runs").WhereEq("id", run.ID).WhereIn("status", []string{models.RunQueued, models.RunRunning}).
			Update(r, db.Values{"status": models.RunStopped, "outcome": models.RunStopped, "output": "", "updated_at": date.Now(r)})
		if err != nil {
			return web.Fail(err)
		}
		if run, err = model.Find[models.Run](r, run.ID); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(RunStateOf(run))
}
