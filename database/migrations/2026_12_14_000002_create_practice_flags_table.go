package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice flag hides one problem from the student who flagged it. A
// student's flag does not change the shared bank for other students; only
// an admin's flag sets practice_problems.flagged_at (LEN-090).
func createPracticeFlagsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_flags", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("problem_id").References("practice_problems").CascadeOnDelete()
		table.Text("reason")
		table.Timestamps()
		table.Unique("user_id", "problem_id")
	})
}
