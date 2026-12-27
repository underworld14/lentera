package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// The table keeps only the SHA-256 hash of a CLI token, so a copy of the
// database gives no working token.
func createCLITokensTable(ctx context.Context) error {
	return schema.Create(ctx, "cli_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name").Length(60)
		table.String("token_hash").Length(64)
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
		table.Unique("token_hash")
	})
}
