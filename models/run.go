package models

import (
	"time"

	"go.laravel.com/db"

	"app/runner"
)

// Run statuses. Passed, failed and error are final.
const (
	RunQueued  = "queued"
	RunRunning = "running"
	RunPassed  = "passed"
	RunFailed  = "failed"
	RunError   = "error"
	// RunStopped is a run that the learner stopped with the Stop button.
	RunStopped = "stopped"
)

// Run modes. A submit run completes the lesson on a pass. A plain run only
// shows the result.
const (
	RunModeRun    = "run"
	RunModeSubmit = "submit"
)

// Run is one check of learner code in the sandbox.
type Run struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	CourseSlug string `json:"course_slug"`
	LessonID   string `json:"lesson_id"`
	// ProblemID and Language are set for a run of a practice problem. Its
	// CourseSlug and LessonID are empty.
	ProblemID *int64                 `json:"problem_id"`
	Language  string                 `json:"language"`
	Mode      string                 `json:"mode"`
	Status    string                 `json:"status"`
	Outcome   string                 `json:"outcome"`
	Files     db.JSON[[]runner.File] `json:"files"`
	Output    string                 `json:"output"`
	OutputCut bool                   `json:"output_cut"`
	Expected  string                 `json:"expected"`
	Got       string                 `json:"got"`
	ExitCode  int                    `json:"exit_code"`
	XP        int                    `json:"xp" db:"xp"`
	Completed bool                   `json:"completed"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

func (Run) TableName() string {
	return "runs"
}

// Final tells that the run will not change again.
func (r Run) Final() bool {
	return r.Status == RunPassed || r.Status == RunFailed || r.Status == RunError || r.Status == RunStopped
}
