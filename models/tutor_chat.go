package models

import (
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// TutorAnswerLimit is the longest time that one answer can block a chat. A
// server that stops during an answer leaves AnsweringSince set.
const TutorAnswerLimit = 2 * time.Minute

// tutorChatMessages is the number of messages that a chat shows.
const tutorChatMessages = 100

// TutorChat is the tutor chat of one user in one lesson. The messages are in
// the conversation tables of Laravel AI. ConversationID is empty until the
// first question reaches the model.
type TutorChat struct {
	ID             int64      `json:"id"`
	UserID         int64      `json:"user_id"`
	CourseSlug     string     `json:"course_slug"`
	LessonID       string     `json:"lesson_id"`
	ConversationID string     `json:"conversation_id"`
	AnsweringSince *time.Time `json:"answering_since"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// TutorMessage is one message of a chat. Selection is the lesson text that
// the learner selected for a question.
type TutorMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Selection string `json:"selection,omitzero"`
}

func tutorChatOf(userID int64, courseSlug, lessonID string) *model.Builder[TutorChat] {
	return model.Query[TutorChat]().
		WhereEq("user_id", userID).
		WhereEq("course_slug", courseSlug).
		WhereEq("lesson_id", lessonID)
}

// notAnswering keeps the chats that wait for a question.
func notAnswering(ctx context.Context, q *model.Builder[TutorChat]) *model.Builder[TutorChat] {
	return q.WhereGroup(func(q *model.Builder[TutorChat]) *model.Builder[TutorChat] {
		return q.WhereNull("answering_since").OrWhere("answering_since", "<=", date.Now(ctx).Add(-TutorAnswerLimit))
	})
}

// FindTutorChat returns the chat of a user in a lesson, or nil.
func FindTutorChat(ctx context.Context, userID int64, courseSlug, lessonID string) (*TutorChat, error) {
	chat, err := tutorChatOf(userID, courseSlug, lessonID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &chat, nil
}

// ClaimTutorChat takes the chat of a user in a lesson for one answer, and
// makes it when there is none. It returns nil while another answer is being
// made. EndAnswer frees the chat.
func ClaimTutorChat(ctx context.Context, userID int64, courseSlug, lessonID string) (*TutorChat, error) {
	now := date.Now(ctx)
	if _, err := db.Table("tutor_chats").InsertOrIgnore(ctx, db.Values{
		"user_id": userID, "course_slug": courseSlug, "lesson_id": lessonID, "created_at": now, "updated_at": now,
	}); err != nil {
		return nil, err
	}
	claimed, err := notAnswering(ctx, tutorChatOf(userID, courseSlug, lessonID)).
		Update(ctx, db.Values{"answering_since": now, "updated_at": now})
	if err != nil || claimed == 0 {
		return nil, err
	}
	return FindTutorChat(ctx, userID, courseSlug, lessonID)
}

// Answering tells if the tutor makes an answer now. A nil chat does not.
func (c *TutorChat) Answering(now time.Time) bool {
	return c != nil && c.AnsweringSince != nil && now.Sub(*c.AnsweringSince) < TutorAnswerLimit
}

// SetConversation links the chat to the conversation of its first question.
func (c *TutorChat) SetConversation(ctx context.Context, id ai.ConversationID) error {
	c.ConversationID = id.String()
	_, err := c.update(ctx, db.Values{"conversation_id": c.ConversationID})
	return err
}

// EndAnswer lets the next question in. When the student was deleted during
// the answer, it deletes what the answer saved after that.
func (c *TutorChat) EndAnswer(ctx context.Context) error {
	c.AnsweringSince = nil
	updated, err := c.update(ctx, db.Values{"answering_since": nil})
	if err != nil || updated > 0 || c.ConversationID == "" {
		return err
	}
	if _, err := db.Table("agent_conversation_messages").WhereEq("conversation_id", c.ConversationID).Delete(ctx); err != nil {
		return err
	}
	_, err = db.Table("agent_conversations").WhereEq("id", c.ConversationID).Delete(ctx)
	return err
}

func (c *TutorChat) update(ctx context.Context, values db.Values) (int64, error) {
	values["updated_at"] = date.Now(ctx)
	return model.Query[TutorChat]().WhereEq("id", c.ID).WhereEq("user_id", c.UserID).Update(ctx, values)
}

// Messages returns the last messages of the chat, the oldest first. A nil
// chat has none. An answer without text is left out.
func (c *TutorChat) Messages(ctx context.Context) ([]TutorMessage, error) {
	messages := []TutorMessage{}
	if c == nil || c.ConversationID == "" {
		return messages, nil
	}
	rows, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", c.ConversationID).
		WhereEq("user_id", strconv.FormatInt(c.UserID, 10)).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(tutorChatMessages).
		Get[ai.ConversationMessage](ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range slices.Backward(rows) {
		m := TutorMessage{Role: string(row.Role), Content: row.Content}
		if row.Role == ai.RoleUser && row.Meta != nil {
			// The prompt has the selected text in front of the question.
			var meta struct {
				Question  string `json:"question"`
				Selection string `json:"selection"`
			}
			if err := json.Unmarshal([]byte(*row.Meta), &meta); err != nil {
				return nil, err
			}
			m.Content, m.Selection = meta.Question, meta.Selection
		}
		if m.Content != "" {
			messages = append(messages, m)
		}
	}
	return messages, nil
}

// Delete deletes the chat with its messages. It returns false, and deletes
// nothing, while an answer is being made.
func (c *TutorChat) Delete(ctx context.Context) (bool, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		deleted, err := notAnswering(ctx, model.Query[TutorChat]().WhereEq("id", c.ID).WhereEq("user_id", c.UserID)).Delete(ctx)
		if err != nil || deleted == 0 {
			return false, err
		}
		if c.ConversationID == "" {
			return true, nil
		}
		err = ai.Conversations().Delete(ctx, ai.ConversationID(c.ConversationID), ai.OwnerFor(c.UserID))
		if _, gone := errors.AsType[*ai.ConversationNotFoundError](err); gone {
			err = nil
		}
		return err == nil, err
	})
}

// DeleteTutorChats deletes all chats of a user with their messages. The
// conversation tables have no foreign key to the user.
func DeleteTutorChats(ctx context.Context, userID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		owner := strconv.FormatInt(userID, 10)
		for _, table := range []string{"agent_conversation_messages", "agent_conversations"} {
			if _, err := db.Table(table).WhereEq("user_id", owner).Delete(ctx); err != nil {
				return err
			}
		}
		_, err := model.Query[TutorChat]().WhereEq("user_id", userID).Delete(ctx)
		return err
	})
}
