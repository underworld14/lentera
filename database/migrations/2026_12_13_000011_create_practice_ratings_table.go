package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice rating is the Elo rating of one user in one concept. A
// concept with no row has the start rating.
func createPracticeRatingsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_ratings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("concept")
		table.Float("rating")
		table.Integer("attempts").Default(0)
		table.Timestamps()
		table.Unique("user_id", "concept")
	})
}
