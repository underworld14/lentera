package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice attempt is one submit of a practice problem. studied_on is the
// day in the study zone. rated_on is set only for the first attempt of a
// problem on that day, the attempt that changes the ratings. The unique key
// keeps it to one rated attempt; NULL values do not collide.
func createPracticeAttemptsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_attempts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("problem_id").References("practice_problems").CascadeOnDelete()
		table.String("language")
		table.BigInteger("run_id").Nullable()
		table.Boolean("passed")
		table.String("studied_on").Length(10)
		table.String("rated_on").Length(10).Nullable()
		table.Float("expected").Default(0)
		table.Float("rating_change").Default(0)
		table.Boolean("review").Default(false)
		table.Timestamps()
		table.Unique("user_id", "problem_id", "rated_on")
		table.Index("user_id", "studied_on")
		table.Index("run_id")
	})
}
