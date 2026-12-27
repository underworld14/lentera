package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
)

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	DailyGoalXP     int        `json:"daily_goal_xp" db:"daily_goal_xp,default"`
	// OnboardedAt is nil until the user finishes or skips onboarding.
	OnboardedAt *time.Time `json:"onboarded_at"`
	// PathID is the career path that the user chose, or "".
	PathID       string     `json:"path_id"`
	PathChosenAt *time.Time `json:"path_chosen_at"`
	// IsAdmin marks the one admin. Everyone else is a student.
	IsAdmin bool `json:"is_admin"`
	// MustChangePassword is true while a student signs in with the
	// temporary password that the admin gave.
	MustChangePassword bool `json:"must_change_password"`
	// DisabledAt is set while the admin keeps the account from signing in.
	DisabledAt   *time.Time `json:"disabled_at"`
	LastActiveAt *time.Time `json:"last_active_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Disabled reports whether the admin disabled the account.
func (u User) Disabled() bool {
	return u.DisabledAt != nil
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// FollowPath saves the career path that the user chose.
func FollowPath(ctx context.Context, userID int64, pathID string) error {
	now := date.Now(ctx)
	_, err := model.Query[User]().WhereEq("id", userID).
		Update(ctx, db.Values{"path_id": pathID, "path_chosen_at": now, "updated_at": now})
	return err
}

func (u User) MailAddress() mail.Address {
	return mail.Address{Name: u.Name, Email: u.Email}
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}
