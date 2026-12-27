package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// One row for each user and month counts the tutor tokens for the
// monthly cap.
func createTutorUsageTable(ctx context.Context) error {
	return schema.Create(ctx, "tutor_usage", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("month").Length(7)
		table.BigInteger("prompt_tokens").Default(0)
		table.BigInteger("completion_tokens").Default(0)
		table.Timestamps()
		table.Unique("user_id", "month")
	})
}
