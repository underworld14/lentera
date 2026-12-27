package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A tutor chat links a user and a lesson to a conversation of Laravel AI.
// answering_since is set while the tutor makes an answer.
func createTutorChatsTable(ctx context.Context) error {
	return schema.Create(ctx, "tutor_chats", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("course_slug")
		table.String("lesson_id")
		table.String("conversation_id").Length(36).Default("")
		table.Timestamp("answering_since").Nullable()
		table.Timestamps()
		table.Unique("user_id", "course_slug", "lesson_id")
	})
}
