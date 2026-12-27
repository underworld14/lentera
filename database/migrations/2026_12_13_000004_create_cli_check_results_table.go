package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Each CLI run of a project lesson keeps one row. The lesson page shows the
// latest row.
func createCLICheckResultsTable(ctx context.Context) error {
	return schema.Create(ctx, "cli_check_results", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("course_slug")
		table.String("lesson_id")
		table.Boolean("passed")
		table.JSON("steps")
		table.Timestamps()
		table.Index("user_id", "course_slug", "lesson_id")
	})
}
