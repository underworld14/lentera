package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice review is the FSRS card of one user and one practice problem.
// card keeps the whole FSRS state. due is a copy of the card due time, so
// the review queue can sort and filter in SQL.
func createPracticeReviewsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_reviews", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("problem_id").References("practice_problems").CascadeOnDelete()
		table.JSON("card")
		table.Timestamp("due")
		table.Timestamps()
		table.Unique("user_id", "problem_id")
		table.Index("user_id", "due")
	})
}
