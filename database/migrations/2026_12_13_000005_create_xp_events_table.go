package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// One row for each XP award. The unique key gives each source its XP one
// time, so a lesson done twice gives XP once. earned_on is the day in the
// study zone, so the daily goal and the streak need no time zone math in
// SQL.
func createXPEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "xp_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("source").Length(20)
		table.String("source_key")
		table.Integer("xp")
		table.String("earned_on").Length(10)
		table.Timestamps()
		table.Unique("user_id", "source", "source_key")
		table.Index("user_id", "earned_on")
	})
}

func addDailyGoalXPToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Integer("daily_goal_xp").Default(50)
	})
}
