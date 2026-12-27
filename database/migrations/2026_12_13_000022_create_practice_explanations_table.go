package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice explanation is the text in which the learner explains a
// solution, with the grade (0 to 3) and the feedback of the tutor.
func createPracticeExplanationsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_explanations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.BigInteger("problem_id")
		table.BigInteger("run_id")
		table.Text("text")
		table.Integer("grade").Default(0)
		table.Text("feedback").Default("")
		table.Timestamps()
		table.Index("user_id", "problem_id")
	})
}
