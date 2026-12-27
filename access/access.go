// Package access holds the middleware for the roles of Lentera: one admin
// and many students.
package access

import (
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// activeEvery is how often LastActiveAt is written. A write per request is
// not necessary for "Last active".
const activeEvery = 5 * time.Minute

// Active signs out a user whose account the admin disabled, so disabling
// ends open sessions and remember cookies. It also records when a user was
// last active. It runs on every web route, after auth.Session.
type Active struct{}

func (Active) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}
	if user.Disabled() {
		if err := auth.Logout(r); err != nil {
			return web.Fail(err)
		}
		inertia.ClearHistory(r)
		if r.Route().JSON {
			return web.Abort(http.StatusUnauthorized)
		}
		inertia.Flash(r, "status", DisabledMessage)
		return web.RedirectRoute("login")
	}

	now := date.Now(r)
	if user.LastActiveAt == nil || now.Sub(*user.LastActiveAt) >= activeEvery {
		if _, err := model.Query[models.User]().WhereEq("id", user.ID).Update(r, db.Values{"last_active_at": now}); err != nil {
			return web.Fail(err)
		}
		user.LastActiveAt = &now
	}
	return next(r)
}

// DisabledMessage is the error of a disabled account at sign-in.
const DisabledMessage = "This account is disabled. Ask your admin to enable it."

// Admin lets only the admin through. A student gets 403. It runs behind
// auth.Authenticate.
type Admin struct{}

func (Admin) Handle(r *web.Request, next web.Next) *web.Response {
	if user := models.CurrentUser(r); user == nil || !user.IsAdmin {
		return web.Abort(http.StatusForbidden)
	}
	return next(r)
}

// PasswordChanged sends a user who still has a temporary password to "Set a
// new password". It runs behind auth.Authenticate on every route but that
// page and sign-out.
type PasswordChanged struct{}

func (PasswordChanged) Handle(r *web.Request, next web.Next) *web.Response {
	if user := models.CurrentUser(r); user != nil && user.MustChangePassword {
		if r.Route().JSON {
			return web.Abort(http.StatusForbidden)
		}
		return web.RedirectRoute("password.new")
	}
	return next(r)
}
