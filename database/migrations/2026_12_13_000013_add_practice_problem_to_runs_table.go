package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice run checks the code of a practice problem, not of a lesson.
// Its course_slug and lesson_id are empty.
func addPracticeProblemToRunsTable(ctx context.Context) error {
	return schema.Alter(ctx, "runs", func(table *schema.Blueprint) {
		table.BigInteger("problem_id").Nullable()
		table.String("language").Default("")
	})
}
