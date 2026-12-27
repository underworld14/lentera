package handlers

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/models"
)

type AuthHandler struct{}

func NewAuthHandler() *AuthHandler {
	return &AuthHandler{}
}

type LoginForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

type RegisterForm struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *RegisterForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

type ForgotPasswordForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
	)
}

type ResetPasswordForm struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *ResetPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

type NewPasswordForm struct {
	Password string `json:"password"`
}

func (f *NewPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

type ChangePasswordForm struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *ChangePasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

func (h *AuthHandler) ShowLogin(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Sign in"})

	open, err := registrationOpen(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Auth/Login", inertia.Props{
		"canRegister": open,
	})
}

func (h *AuthHandler) Login(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "login:" + strings.ToLower(form.Email) + "|" + r.IP()

	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("credentials", "Too many login attempts. Please try again later."))
		}

		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		_ = rate.Hit(r, key, limit)

		return web.Invalid("credentials", "Invalid email or password.")
	}
	// Only the right password learns that the account is disabled.
	if user.Disabled() {
		return web.Invalid("credentials", access.DisabledMessage)
	}

	// Every sign-in is remembered (owner, 2026-12-14): a session alone ends
	// after SESSION_LIFETIME minutes without a request.
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	_ = rate.Clear(r, key)

	return auth.RedirectIntendedRoute("dashboard")
}

func (h *AuthHandler) ShowRegister(r *web.Request) *web.Response {
	if open, err := registrationOpen(r); err != nil || !open {
		return registrationClosed(err)
	}

	head.Merge(r, head.Head{Title: "Create account"})

	return inertia.Render("Auth/Register")
}

func (h *AuthHandler) Register(r *web.Request) *web.Response {
	if open, err := registrationOpen(r); err != nil || !open {
		return registrationClosed(err)
	}

	form, err := r.Validate[RegisterForm]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user := models.User{
		Name:     strings.TrimSpace(form.Name),
		Email:    form.Email,
		Password: hashed,
		// The first account is the admin. Sign-up closes after it.
		IsAdmin: true,
	}

	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}

	// Two sign-ups at the same time can both pass registrationOpen. The
	// account with the lowest id stays. The other one is removed.
	if first, err := model.Query[models.User]().Min[int64](r, "id"); err != nil {
		return web.Fail(err)
	} else if first != user.ID {
		if err := model.Delete(r, &user); err != nil {
			return web.Fail(err)
		}
		return registrationClosed(nil)
	}

	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Welcome! Your account has been created.")

	return web.RedirectRoute("onboarding.show")
}

// Sign-up makes the admin, so it closes after the first account. The admin
// adds the students on the Students page.
func registrationOpen(r *web.Request) (bool, error) {
	exists, err := model.Query[models.User]().Exists(r)

	return !exists, err
}

func registrationClosed(err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("login")
}

func (h *AuthHandler) Logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	return web.Redirect("/")
}

func (h *AuthHandler) ShowForgotPassword(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Forgot password"})

	return inertia.Render("Auth/ForgotPassword")
}

func (h *AuthHandler) SendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.SendResetLink[models.User](r, form.Email); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "status", "If that email has an account, we've sent it a reset link.")

	return web.Back()
}

func (h *AuthHandler) ShowResetPassword(r *web.Request) *web.Response {
	token := r.PathValue("token")
	email := r.URL.Query().Get("email")

	user, err := auth.ValidateResetToken[models.User](r, email, token)
	if err != nil {
		return web.Fail(err)
	}

	title := "Reset password"
	if user == nil {
		title = "Reset link expired"
	}
	head.Merge(r, head.Head{Title: title})

	return inertia.Render("Auth/ResetPassword", inertia.Props{
		"token": token,
		"email": email,
		"valid": user != nil,
	})
}

func (h *AuthHandler) ResetPassword(r *web.Request) *web.Response {
	form, err := r.Validate[ResetPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	// The user chose this password, so it is not a temporary one.
	if user.MustChangePassword {
		if _, err := model.Query[models.User]().WhereEq("id", user.ID).Update(r, db.Values{"must_change_password": false}); err != nil {
			return web.Fail(err)
		}
	}

	inertia.Flash(r, "status", "Your password has been reset. You can now sign in.")

	return web.RedirectRoute("login")
}

func (h *AuthHandler) ShowChangePassword(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Change password"})

	return inertia.Render("Auth/ChangePassword")
}

func (h *AuthHandler) ChangePassword(r *web.Request) *web.Response {
	form, err := r.Validate[ChangePasswordForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Password updated successfully!")

	return web.Back()
}

// ShowNewPassword is "Set a new password", where a student replaces the
// temporary password that the admin gave. Other users go home.
func (h *AuthHandler) ShowNewPassword(r *web.Request) *web.Response {
	if !models.CurrentUser(r).MustChangePassword {
		return web.RedirectRoute("dashboard")
	}
	head.Merge(r, head.Head{Title: "Set a new password"})

	return inertia.Render("Auth/NewPassword")
}

// StoreNewPassword saves the new password and clears must_change_password.
// Home then sends a new student to onboarding.
func (h *AuthHandler) StoreNewPassword(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !user.MustChangePassword {
		return web.RedirectRoute("dashboard")
	}
	form, err := r.Validate[NewPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}
	if auth.CheckPassword(r, form.Password) {
		return web.Invalid("password", "Enter a password that is different from the temporary password.")
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}
	if _, err := model.Query[models.User]().WhereEq("id", user.ID).Update(r, db.Values{"must_change_password": false}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Password saved.")

	return web.RedirectRoute("dashboard")
}
