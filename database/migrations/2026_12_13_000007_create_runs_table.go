package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A run is one check of learner code in the sandbox. The RunChallenge job
// changes its status: queued, running, then passed, failed or error.
func createRunsTable(ctx context.Context) error {
	return schema.Create(ctx, "runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("course_slug")
		table.String("lesson_id")
		table.String("mode")
		table.String("status")
		table.String("outcome").Default("")
		table.JSON("files")
		table.Text("output").Default("")
		table.Boolean("output_cut").Default(false)
		table.Text("expected").Default("")
		table.Text("got").Default("")
		table.Integer("exit_code").Default(0)
		table.Integer("xp").Default(0)
		table.Boolean("completed").Default(false)
		table.Timestamps()
		table.Index("user_id", "course_slug", "lesson_id")
	})
}
