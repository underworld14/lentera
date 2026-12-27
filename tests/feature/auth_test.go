package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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

// publicRoutes can be opened without a login: the auth pages, the health
// check, the public storage disk (signed or public files), the lentera CLI
// downloads (LEN-094) and the fallbacks, which give 404.
var publicRoutes = map[string]bool{
	"/up": true, "/login": true, "/register": true, "/forgot-password": true,
	"/reset-password": true, "/reset-password/{token}": true,
	"/storage/{path...}": true, "/storage/private/local/{path...}": true,
	"/cli/{file}":    true,
	"/{fallback...}": true, "/api/{fallback...}": true,
	// The framework checks the user for each channel. See the test below.
	"/broadcasting/auth": true,
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

// TestGuestsAreRedirectedToLogin walks the route list, so that a new route
// without the auth middleware fails here (LEN-061).
func TestGuestsAreRedirectedToLogin(t *testing.T) {
	client := tests.New(t)
	guest := client.WithoutRedirects()

	list := client.Command("route:list --json").AssertSuccessful()
	var routes []struct {
		Methods []string `json:"methods"`
		URI     string   `json:"uri"`
	}
	if err := json.Unmarshal([]byte(list.Stdout), &routes); err != nil {
		t.Fatalf("route:list --json: %v", err)
	}
	if len(routes) < 50 {
		t.Fatalf("route:list gave %d routes", len(routes))
	}

	for _, route := range routes {
		if publicRoutes[route.URI] {
			continue
		}
		path := routeParam.ReplaceAllString(route.URI, "1")
		for _, method := range route.Methods {
			if method == http.MethodHead {
				continue
			}
			req := httptest.NewRequest(method, path, strings.NewReader(""))
			res := guest.Do(req)
			login := res.Status == http.StatusFound && strings.HasSuffix(res.Header.Get("Location"), "/login")
			if !login && res.Status != http.StatusUnauthorized {
				t.Errorf("%s %s: a guest gets %d (Location %q), not a redirect to /login or 401", method, route.URI, res.Status, res.Header.Get("Location"))
			}
		}
	}

	client.Get("/").AssertRedirect("/login")
	client.PostJSON("/tutor/answers", map[string]string{}).AssertUnauthorized()
	client.PostJSON("/broadcasting/auth", map[string]string{
		"socket_id": "1234.5678", "channel_name": "private-example-channel",
	}).AssertForbidden()
}

func TestUsersCanLogInAndLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertOK().AssertInertia("Auth/Login").AssertTitle("Sign in · Lentera")

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"wrong-password"},
	}).AssertInvalid("credentials").AssertGuest()

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"password"},
	}).AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&user).
		AssertCookiePresent("remember_web")

	client.Get("/dashboard").
		AssertOK().
		AssertInertia("Dashboard").
		AssertProp("auth.user.id", user.ID)

	client.Get("/").AssertRedirect("/dashboard")
	client.Get("/login").AssertRedirect("/dashboard")
	client.Get("/register").AssertRedirect("/dashboard")

	client.Post("/logout", nil).
		AssertRedirect("/").
		AssertGuest()

	client.Get("/dashboard").AssertRedirect("/login")
}

func TestLoginAttemptsAreRateLimited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	for range 5 {
		client.Post("/login", url.Values{
			"email":    {user.Email},
			"password": {"wrong-password"},
		}).AssertInvalid("credentials")
	}

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"password"},
	}).AssertInvalid("credentials").AssertGuest()
}

func TestUsersCanRegister(t *testing.T) {
	client := tests.New(t)
	client.Get("/login").AssertOK().AssertProp("canRegister", true)
	client.Get("/register").AssertOK().AssertInertia("Auth/Register")

	client.Post("/register", url.Values{
		"name":                  {""},
		"email":                 {"not-an-email"},
		"password":              {"short"},
		"password_confirmation": {"mismatch"},
	}).AssertInvalid("name", "email", "password").AssertGuest()

	client.Post("/register", url.Values{
		"name":                  {"New Member"},
		"email":                 {"Member@Example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
	}).AssertRedirect("/onboarding").AssertAuthenticated().AssertCookiePresent("remember_web")

	client.AssertDatabaseHas("users", db.Values{
		"name":  "New Member",
		"email": "member@example.com",
	})

	created, err := model.Query[models.User]().WhereEq("email", "member@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("expected registered user: %v", err)
	}
	if !hash.Check("secret123", created.Password) {
		t.Fatalf("expected stored password to be hashed")
	}
	if !created.IsAdmin || created.MustChangePassword {
		t.Fatalf("the first account is the admin with its own password, got is_admin %v must_change_password %v", created.IsAdmin, created.MustChangePassword)
	}
	client.Get("/onboarding").AssertProp("auth.user.is_admin", true)

	client.Post("/logout", nil).AssertRedirect("/")

	client.Get("/login").AssertOK().AssertProp("canRegister", false)
	client.Get("/register").AssertRedirect("/login")
	client.Post("/register", url.Values{
		"name":                  {"Second Member"},
		"email":                 {"second@example.com"},
		"password":              {"secret123"},
		"password_confirmation": {"secret123"},
	}).AssertRedirect("/login").AssertGuest()

	client.AssertDatabaseCount("users", 1)
	client.AssertDatabaseMissing("users", db.Values{"email": "second@example.com"})
}

func TestUsersCanResetTheirPassword(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	client.Get("/forgot-password").AssertOK().AssertInertia("Auth/ForgotPassword")

	client.Post("/forgot-password", url.Values{
		"email": {user.Email},
	}).AssertRedirect("/forgot-password")

	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("expected 1 reset email queued, got %d", len(sent))
	}

	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatalf("parse reset link: %v", err)
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.Get("/reset-password/"+token+"?email="+url.QueryEscape(user.Email)).
		AssertOK().
		AssertInertia("Auth/ResetPassword").
		AssertProp("valid", true).
		AssertProp("email", user.Email)

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {user.Email},
		"password":              {"new-password-123"},
		"password_confirmation": {"new-password-123"},
	}).AssertRedirect("/login")

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"new-password-123"},
	}).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)
}

func TestUsersCanChangeTheirPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/change-password").AssertRedirect("/login")

	client.Post("/login", url.Values{
		"email":    {user.Email},
		"password": {"password"},
	}).AssertRedirect("/change-password").AssertAuthenticatedAs(&user)

	client.Get("/change-password").
		AssertOK().
		AssertInertia("Auth/ChangePassword")

	client.Put("/change-password", url.Values{
		"current_password":      {"wrong-password"},
		"password":              {"new-secret-123"},
		"password_confirmation": {"mismatch"},
	}).AssertInvalid("current_password", "password")

	client.Put("/change-password", url.Values{
		"current_password":      {"password"},
		"password":              {"new-secret-123"},
		"password_confirmation": {"new-secret-123"},
	}).AssertRedirect("/change-password").AssertAuthenticatedAs(&user)

	updated, err := model.Query[models.User]().WhereEq("id", user.ID).First(client.Context())
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	if !hash.Check("new-secret-123", updated.Password) {
		t.Fatalf("expected password to be updated")
	}
}
