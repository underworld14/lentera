package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// LEN-085: only the admin reaches /admin, and the shared props say who is
// the admin.
func TestOnlyTheAdminOpensAdminPages(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)

	client.ActingAs(&student).Get("/admin/students").AssertForbidden()
	client.ActingAs(&student).Get("/dashboard").AssertOK().AssertProp("auth.user.is_admin", false)

	client.ActingAs(&admin).Get("/admin/students").AssertOK()
	client.ActingAs(&admin).Get("/dashboard").AssertOK().AssertProp("auth.user.is_admin", true)
}

// LEN-085: the migration makes the users that exist before it admins, so
// the owner keeps their account and becomes the admin. A fresh database has
// one user from sign-up only, so here the check is that new users start as
// students.
func TestNewUsersAreStudents(t *testing.T) {
	client := tests.New(t)
	student := client.Create(factories.User)
	got, err := model.Query[models.User]().Find(client.Context(), student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.IsAdmin || got.MustChangePassword || got.DisabledAt != nil {
		t.Fatalf("a new user is an active student, got %+v", got)
	}
}

// LEN-086: a disabled student cannot sign in, and the form says why. A
// wrong password does not tell that the account is disabled.
func TestDisabledStudentsCannotSignIn(t *testing.T) {
	client := tests.New(t)
	student := client.Create(factories.User.State(factories.Disabled))

	client.Post("/login", url.Values{
		"email": {student.Email}, "password": {"wrong-password"},
	}).AssertInvalidMessage("credentials", "Invalid email or password.").AssertGuest()

	client.Post("/login", url.Values{
		"email": {student.Email}, "password": {"password"},
	}).AssertInvalidMessage("credentials", "This account is disabled. Ask your admin to enable it.").AssertGuest()
}

// LEN-086: disabling ends an open session and stops the CLI tokens.
// Enabling again lets the tokens work.
func TestDisablingEndsSessionsAndCLITokens(t *testing.T) {
	client := tests.New(t)
	student := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), student.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	client.Post("/login", url.Values{
		"email": {student.Email}, "password": {"password"},
	}).AssertRedirect("/dashboard").AssertAuthenticated()
	client.Get("/dashboard").AssertOK()
	client.WithToken(plain).Get("/api/cli/user").AssertOK()

	if _, err := model.Query[models.User]().WhereEq("id", student.ID).Update(client.Context(), db.Values{"disabled_at": db.Raw("CURRENT_TIMESTAMP")}); err != nil {
		t.Fatal(err)
	}

	client.Get("/dashboard").AssertRedirect("/login").AssertGuest()
	client.Get("/dashboard").AssertRedirect("/login")
	client.PostJSON("/runs", map[string]string{}).AssertUnauthorized()
	client.WithToken(plain).Get("/api/cli/user").AssertUnauthorized()

	if _, err := model.Query[models.User]().WhereEq("id", student.ID).Update(client.Context(), db.Values{"disabled_at": nil}); err != nil {
		t.Fatal(err)
	}
	client.WithToken(plain).Get("/api/cli/user").AssertOK()
}

// LEN-086: a student with a temporary password reaches only "Set a new
// password" and sign-out. After the change, a new student goes to
// onboarding.
func TestTemporaryPasswordMustBeChanged(t *testing.T) {
	client := tests.New(t)
	student := client.Create(factories.User.State(factories.MustChangePassword, factories.NotOnboarded))

	client.Post("/login", url.Values{
		"email": {student.Email}, "password": {"password"},
	}).AssertRedirect("/dashboard").AssertAuthenticated()

	for _, path := range []string{"/", "/dashboard", "/onboarding", "/settings", "/practice", "/paths", "/change-password"} {
		client.Get(path).AssertRedirect("/password/new")
	}
	client.PostJSON("/runs", map[string]string{}).AssertForbidden()
	client.Get("/password/new").AssertOK().AssertInertia("Auth/NewPassword").AssertTitle("Set a new password · Lentera")

	client.Put("/password/new", url.Values{
		"password": {"short"}, "password_confirmation": {"short"},
	}).AssertInvalid("password")
	client.Put("/password/new", url.Values{
		"password": {"new-secret-123"}, "password_confirmation": {"mismatch"},
	}).AssertInvalid("password")
	client.Put("/password/new", url.Values{
		"password": {"password"}, "password_confirmation": {"password"},
	}).AssertInvalidMessage("password", "Enter a password that is different from the temporary password.")

	client.Put("/password/new", url.Values{
		"password": {"new-secret-123"}, "password_confirmation": {"new-secret-123"},
	}).AssertRedirect("/dashboard").AssertAuthenticated()
	client.Get("/dashboard").AssertRedirect("/onboarding")
	client.Get("/password/new").AssertRedirect("/dashboard")

	updated, err := model.Query[models.User]().Find(client.Context(), student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.MustChangePassword || !hash.Check("new-secret-123", updated.Password) {
		t.Fatalf("the new password is saved and the flag is clear, got must_change_password %v", updated.MustChangePassword)
	}

	client.Post("/logout", nil).AssertGuest()
	client.Post("/login", url.Values{
		"email": {student.Email}, "password": {"new-secret-123"},
	}).AssertAuthenticated()
}

// Review: a student cannot use the admin write routes, and a bad id is 404.
func TestStudentsCannotUseTheAdminActions(t *testing.T) {
	client := tests.New(t)
	student := client.Create(factories.User)
	other := client.Create(factories.User)
	as := client.ActingAs(&student).From("/dashboard")
	base := fmt.Sprintf("/admin/students/%d", other.ID)

	as.Post(base+"/disable", nil).AssertForbidden()
	as.Post(base+"/enable", nil).AssertForbidden()
	as.Put(base+"/password", url.Values{"password": {"temporary-1"}}).AssertForbidden()
	as.DeleteJSON(base, map[string]string{"email": other.Email}).AssertForbidden()
	client.AssertDatabaseHas("users", db.Values{"id": other.ID, "disabled_at": nil, "must_change_password": false})

	admin := client.Create(factories.User.State(factories.Admin))
	asAdmin := client.ActingAs(&admin).From("/admin/students")
	asAdmin.Post("/admin/students/nope/disable", nil).AssertNotFound()
	asAdmin.Put("/admin/students/nope/password", url.Values{"password": {"temporary-1"}}).AssertNotFound()
	asAdmin.DeleteJSON("/admin/students/nope", map[string]string{"email": "x@example.com"}).AssertNotFound()
}

// Review: an admin reset deletes the student's CLI tokens. They stay
// refused after the student sets a new password.
func TestCLITokensStopAfterAnAdminReset(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), student.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	client.WithToken(plain).Get("/api/cli/user").AssertOK()

	client.ActingAs(&admin).From("/admin/students").
		Put(fmt.Sprintf("/admin/students/%d/password", student.ID), url.Values{"password": {"temporary-1"}})
	client.WithToken(plain).Get("/api/cli/user").AssertUnauthorized()

	student, err = model.Find[models.User](client.Context(), student.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&student).Put("/password/new", url.Values{
		"password": {"my-own-password"}, "password_confirmation": {"my-own-password"},
	})
	client.WithToken(plain).Get("/api/cli/user").AssertUnauthorized()
	client.AssertDatabaseMissing("cli_tokens", db.Values{"user_id": student.ID})
}

// Review: a reset by email sets the user's own password, so the forced
// change ends too.
func TestAResetByEmailEndsTheForcedChange(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	student := client.Create(factories.User.State(factories.MustChangePassword))

	client.Post("/forgot-password", url.Values{"email": {student.Email}})
	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("reset emails = %d, want 1", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Post("/reset-password", url.Values{
		"token": {strings.TrimPrefix(link.Path, "/reset-password/")}, "email": {student.Email},
		"password": {"new-password-123"}, "password_confirmation": {"new-password-123"},
	}).AssertRedirect("/login")
	client.AssertDatabaseHas("users", db.Values{"id": student.ID, "must_change_password": false})
}

// Review: an admin reset makes an older emailed reset link useless.
func TestAnAdminResetCancelsAnEmailedLink(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)

	client.Post("/forgot-password", url.Values{"email": {student.Email}})
	link, err := url.Parse(emails.Queued[auth.ResetPasswordEmail]()[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).From("/admin/students").
		Put(fmt.Sprintf("/admin/students/%d/password", student.ID), url.Values{"password": {"temporary-1"}})

	client.From("/reset-password").Post("/reset-password", url.Values{
		"token": {strings.TrimPrefix(link.Path, "/reset-password/")}, "email": {student.Email},
		"password": {"new-password-123"}, "password_confirmation": {"new-password-123"},
	}).AssertInvalid("email")
	client.AssertDatabaseHas("users", db.Values{"id": student.ID, "must_change_password": true})
}
