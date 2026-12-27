package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// commandUser finds the user of a command run: the user with the email,
// or the first admin. Rows that the command writes belong to that one
// user (LEN-090).
func commandUser(ctx context.Context, email string) (models.User, error) {
	q := model.Query[models.User]()
	if email != "" {
		q = q.WhereEq("email", strings.ToLower(strings.TrimSpace(email)))
	} else {
		q = q.WhereEq("is_admin", true).OrderBy("id")
	}
	user, err := q.First(ctx)
	if db.IsNotFound(err) {
		if email != "" {
			return user, fmt.Errorf("no user has the email %q", email)
		}
		return user, errors.New("no admin user: sign up first or give --user")
	}
	if err != nil {
		return user, fmt.Errorf("find the user: %w", err)
	}
	return user, nil
}
