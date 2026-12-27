package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Progress keys on the course slug and the lesson id, never on a path, so
// a course in many paths has one progress.
func createLessonProgressTable(ctx context.Context) error {
	return schema.Create(ctx, "lesson_progress", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("course_slug")
		table.String("lesson_id")
		table.Timestamp("completed_at").Nullable()
		table.Timestamps()
		table.Unique("user_id", "course_slug", "lesson_id")
	})
}
