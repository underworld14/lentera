package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Generated problems need more fields:
//   - hash: the normalized hash of the cases, to remove duplicates.
//   - cases: one key per test case (inputs and expected output), to find
//     problems whose tests overlap.
//   - flagged_at, flag_reason: the learner flagged a bad problem.
//   - review_ai: the buggy variant for "Review AI code".
func addGeneratorFieldsToPracticeProblemsTable(ctx context.Context) error {
	return schema.Alter(ctx, "practice_problems", func(table *schema.Blueprint) {
		table.String("hash").Nullable().Unique()
		table.JSON("cases").Default("[]")
		table.Timestamp("flagged_at").Nullable()
		table.Text("flag_reason").Default("")
		table.JSON("review_ai").Nullable()
	})
}
