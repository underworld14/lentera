package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Lentera has one admin and many students. is_admin marks the admin,
// must_change_password sends a student to "Set a new password" until they
// replace the temporary password, disabled_at blocks sign-in, and
// last_active_at feeds the Students list. Users that exist before this
// migration are the owner, so they become admins.
func addRolesToUsersTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Boolean("is_admin").Default(false)
		table.Boolean("must_change_password").Default(false)
		table.Timestamp("disabled_at").Nullable()
		table.Timestamp("last_active_at").Nullable()
	}); err != nil {
		return err
	}
	_, err := db.Table("users").Update(ctx, db.Values{"is_admin": true})
	return err
}
