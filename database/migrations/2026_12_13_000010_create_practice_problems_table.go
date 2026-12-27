package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A practice problem is one problem of the practice bank. The first problems
// come from the Exercism problem specifications (MIT). Each language keeps
// its generated starter and test files and its sandbox verification.
func createPracticeProblemsTable(ctx context.Context) error {
	return schema.Create(ctx, "practice_problems", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("title")
		table.Text("statement")
		table.JSON("concepts")
		table.Float("rating").Default(1200)
		table.JSON("languages")
		table.String("status").Default("imported")
		table.String("source")
		table.String("license")
		table.Timestamps()
		table.Index("status")
	})
}
