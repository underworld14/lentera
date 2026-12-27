package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice generation is one request for a new problem from the LLM. Its
// status goes from generating to verifying, then to ready or rejected.
// reject_code groups the reasons, so the rejects can be counted.
func createPracticeGenerationsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_generations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("concept")
		table.String("language")
		table.JSON("mix")
		table.String("status").Default("generating")
		table.String("reject_code").Default("")
		table.Text("reason").Default("")
		table.BigInteger("problem_id").Nullable()
		table.Timestamps()
		table.Index("user_id", "created_at")
		table.Index("reject_code")
	})
}
