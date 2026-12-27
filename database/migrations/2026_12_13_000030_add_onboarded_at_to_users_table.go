package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// onboarded_at is set when the user finishes or skips onboarding. Users that
// exist before this migration skip onboarding, so their onboarded_at is
// their sign-up time.
func addOnboardedAtToUsersTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("onboarded_at").Nullable()
	}); err != nil {
		return err
	}
	_, err := db.Table("users").Update(ctx, db.Values{"onboarded_at": db.Raw("created_at")})
	return err
}
