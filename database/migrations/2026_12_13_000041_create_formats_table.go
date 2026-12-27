package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A format is one Format button request. The web server has no Docker
// access, so the FormatCode job runs the formatter in the worker and writes
// the result here (LEN-066). The handler deletes the row after it reads it.
func createFormatsTable(ctx context.Context) error {
	return schema.Create(ctx, "formats", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("language")
		table.Text("code")
		table.String("status")
		table.Text("result").Default("")
		table.Text("error").Default("")
		table.Timestamps()
	})
}
