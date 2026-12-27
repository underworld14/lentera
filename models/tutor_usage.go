package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// TutorUsage counts the tutor tokens of one user in one month of
// StudyZone.
type TutorUsage struct {
	ID               int64     `json:"id"`
	UserID           int64     `json:"user_id"`
	Month            string    `json:"month"`
	PromptTokens     int64     `json:"prompt_tokens"`
	CompletionTokens int64     `json:"completion_tokens"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (TutorUsage) TableName() string {
	return "tutor_usage"
}

// TutorTokensThisMonth returns the tokens that the user used in the
// current month.
func TutorTokensThisMonth(ctx context.Context, userID int64) (int64, error) {
	usage, err := model.Query[TutorUsage]().
		WhereEq("user_id", userID).
		WhereEq("month", StudyMonth(date.Now(ctx))).
		First(ctx)
	if db.IsNotFound(err) {
		return 0, nil
	}
	return usage.PromptTokens + usage.CompletionTokens, err
}

// AddTutorUsage adds the tokens of one answer to the current month.
func AddTutorUsage(ctx context.Context, userID int64, prompt, completion int64) error {
	now := date.Now(ctx)
	_, err := db.Table("tutor_usage").UpsertSet(ctx,
		[]db.Values{{"user_id": userID, "month": StudyMonth(now), "prompt_tokens": prompt, "completion_tokens": completion, "created_at": now, "updated_at": now}},
		[]string{"user_id", "month"},
		db.Values{
			"prompt_tokens":     db.Raw("tutor_usage.prompt_tokens + ?", db.Excluded("prompt_tokens")),
			"completion_tokens": db.Raw("tutor_usage.completion_tokens + ?", db.Excluded("completion_tokens")),
			"updated_at":        now,
		},
	)
	return err
}
