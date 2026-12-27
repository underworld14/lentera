package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// path_id is the career path that the user chose. It is empty until the
// user starts or continues a path on the paths pages. path_chosen_at is the
// time of that choice.
func addPathIDToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("path_id").Default("")
		table.Timestamp("path_chosen_at").Nullable()
	})
}
