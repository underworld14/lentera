package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// The starter admin features (user access levels and the sidebar menu
// manager) are gone. Lentera has one user, so these tables have no use.
func dropAccessLevelsAndSidebarMenus(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.DropConstrainedForeignID("user_access_level_id")
	}); err != nil {
		return err
	}
	for _, table := range []string{"sidebar_menu_user_access_level", "sidebar_menus", "user_access_levels"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			return err
		}
	}
	return nil
}
