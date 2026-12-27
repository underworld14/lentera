package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A solution view records that a learner opened the reference solution of a
// lesson. A lesson whose solution was seen before its first pass gives no XP.
func createSolutionViewsTable(ctx context.Context) error {
	return schema.Create(ctx, "solution_views", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("course_slug")
		table.String("lesson_id")
		table.Timestamps()
		table.Unique("user_id", "course_slug", "lesson_id")
	})
}
