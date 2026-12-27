package models

import (
	"time"

	"go.laravel.com/db"

	"lentera/checkspec"
)

// CLICheckResult is one run of the checks of a project lesson by the
// learner CLI.
type CLICheckResult struct {
	ID         int64                           `json:"id"`
	UserID     int64                           `json:"user_id"`
	CourseSlug string                          `json:"course_slug"`
	LessonID   string                          `json:"lesson_id"`
	Passed     bool                            `json:"passed"`
	Steps      db.JSON[[]checkspec.StepResult] `json:"steps"`
	CreatedAt  time.Time                       `json:"created_at"`
	UpdatedAt  time.Time                       `json:"updated_at"`
}

func (CLICheckResult) TableName() string {
	return "cli_check_results"
}
