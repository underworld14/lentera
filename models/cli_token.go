package models

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// cliTokenPrefix marks a token, so a leaked token is easy to find in logs
// and in code.
const cliTokenPrefix = "lnt_"

// CLIToken lets the learner CLI call the CLI API for one user.
type CLIToken struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (CLIToken) TableName() string {
	return "cli_tokens"
}

// CreateCLIToken makes a new token. It returns the plain token one time.
// The database keeps only its hash.
func CreateCLIToken(ctx context.Context, userID int64, name string) (string, error) {
	plain := cliTokenPrefix + rand.Text()
	token := CLIToken{UserID: userID, Name: name, TokenHash: hashCLIToken(plain)}
	if err := model.Create(ctx, &token); err != nil {
		return "", err
	}
	return plain, nil
}

// UserForCLIToken returns the owner of a plain token, or nil when no token
// matches. It also records when the token was last used.
func UserForCLIToken(ctx context.Context, plain string) (*User, error) {
	token, err := model.Query[CLIToken]().WhereEq("token_hash", hashCLIToken(plain)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := model.Query[CLIToken]().WhereEq("id", token.ID).Update(ctx, db.Values{"last_used_at": date.Now(ctx)}); err != nil {
		return nil, err
	}
	user, err := model.Query[User]().Find(ctx, token.UserID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// The tokens of a disabled account stop working until the admin enables
	// it again. After a password reset by the admin, they stop until the
	// student sets a new password.
	if user.Disabled() || user.MustChangePassword {
		return nil, nil
	}
	return &user, nil
}

func hashCLIToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
