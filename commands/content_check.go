package commands

import (
	"context"
	"fmt"

	"go.laravel.com/console"

	"app/content"
	"app/runner"
	"app/services"
)

// ContentCheck reads every course and lesson in CONTENT_DIR and lists the
// problems. It also counts the lessons by how the learner completes them:
// a check can pass the lesson, only manual items, or no check (LEN-070).
// The owner runs it on the real materials (LEN-010).
type ContentCheck struct{}

func (*ContentCheck) Name() string { return "content:check" }
func (*ContentCheck) Description() string {
	return "Read all courses and lessons in CONTENT_DIR and report errors"
}

func (*ContentCheck) Run(ctx context.Context, c *console.Console) error {
	store := services.From(ctx).Content
	report, err := store.CheckWith(runner.Checkable)
	if err != nil {
		return err
	}
	for _, problem := range report.Errors {
		c.Line(problem)
	}
	c.Line(fmt.Sprintf("%s: %d courses, %d lessons, %d errors", store.Dir(), report.Courses, report.Lessons, len(report.Errors)))
	g := report.Grades
	c.Line(fmt.Sprintf("Lessons with a challenge or CLI checks: %d can pass, %d manual only, %d no check",
		g[content.CanPass], g[content.ManualOnly], g[content.NoCheck]))
	if len(report.Errors) > 0 {
		return fmt.Errorf("content check found %d errors", len(report.Errors))
	}
	return nil
}
