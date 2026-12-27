package feature_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"

	"lentera/checkspec"
)

// New test file: the CLI API and the token settings are new, and no
// existing test covers them.

const resultsURL = "/api/cli/courses/sample-go-basics/lessons/006-local-project/results"

func TestSettingsMakesListsAndRevokesCLITokens(t *testing.T) {
	client := tests.New(t)
	client.Get("/settings").AssertRedirectToRoute("login")

	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	as.Get("/settings").AssertOK().AssertInertia("Settings/Show").AssertProp("cliTokens", []any{})

	as.From("/settings").Post("/settings/cli-tokens", url.Values{"name": {""}}).AssertRedirect("/settings")
	client.AssertDatabaseCount("cli_tokens", 0)

	res := as.From("/settings").Post("/settings/cli-tokens", url.Values{"name": {"laptop"}}).
		AssertOK().
		AssertInertia("Settings/Show").
		AssertFlash("cliToken.name", "laptop").
		AssertProp("cliTokens.0.name", "laptop").
		AssertProp("cliTokens.0.lastUsedAt", nil).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Missing("cliTokens.0.token_hash").Etc() })
	plain := res.Flash[string]("cliToken.token")
	if !strings.HasPrefix(plain, "lnt_") {
		t.Fatalf("token %q has no lnt_ prefix", plain)
	}
	sum := sha256.Sum256([]byte(plain))
	client.AssertDatabaseHas("cli_tokens", db.Values{"user_id": user.ID, "token_hash": hex.EncodeToString(sum[:])})
	client.AssertDatabaseMissing("cli_tokens", db.Values{"token_hash": plain})

	client.WithToken(plain).Get("/api/cli/user").AssertOK().AssertJSONPath("name", user.Name)
	as.Get("/settings").AssertInertiaMatches(func(p *webtest.JSON) {
		p.Where("cliTokens.0.lastUsedAt", func(v string) bool { return v != "" }).Etc()
	})

	token := strconv.FormatInt(res.Prop[int64]("cliTokens.0.id"), 10)
	other := client.Create(factories.User)
	client.ActingAs(&other).Delete("/settings/cli-tokens/" + token).AssertNotFound()
	client.WithToken(plain).Get("/api/cli/user").AssertOK()

	as.From("/settings").Delete("/settings/cli-tokens/"+token).AssertOK().AssertProp("cliTokens", []any{})
	client.AssertDatabaseEmpty("cli_tokens")
	client.WithToken(plain).Get("/api/cli/user").AssertUnauthorized()
}

func TestCLIChecksNeedAToken(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), user.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	client.Get("/api/cli/courses/sample-go-basics/lessons/006-local-project/checks").AssertUnauthorized()
	client.WithToken("lnt_wrong").Get("/api/cli/courses/sample-go-basics/lessons/006-local-project/checks").AssertUnauthorized()

	api := client.WithToken(plain)
	api.Get("/api/cli/courses/sample-go-basics/lessons/006-local-project/checks").
		AssertOK().
		AssertJSONPath("lessonId", "006-local-project").
		AssertJSONPath("steps.0.kind", "cli").
		AssertJSONPath("steps.0.command", "go run . hello")
	api.Get("/api/cli/courses/sample-go-basics/lessons/001-welcome/checks").AssertNotFound()
	api.Get("/api/cli/courses/missing/lessons/006-local-project/checks").AssertNotFound()
}

func TestCLIResultsSaveStepsAndCompleteOnPass(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), user.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(plain)

	api.PostJSON(resultsURL, map[string]any{"steps": []any{}}).AssertUnprocessable()
	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: true}, {Title: "Extra", Passed: true}}}).
		AssertUnprocessable().
		AssertJSONPath("errors.steps.0", "Send one result for each step of the lesson.")
	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Other step", Passed: true}}}).
		AssertUnprocessable()
	client.AssertDatabaseEmpty("cli_check_results")

	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: false, Output: "exit code 1"}}}).
		AssertCreated().
		AssertJSON(map[string]any{"passed": false, "completed": false, "xp": 0})
	client.AssertDatabaseHas("cli_check_results", db.Values{"user_id": user.ID, "lesson_id": "006-local-project", "passed": false})
	client.AssertDatabaseEmpty("lesson_progress")

	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: true, Output: "hello"}}}).
		AssertCreated().
		AssertJSON(map[string]any{"passed": true, "completed": true, "xp": 10})
	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: true}}}).
		AssertCreated().
		AssertJSON(map[string]any{"passed": true, "completed": false, "xp": 0})
	client.AssertDatabaseCount("cli_check_results", 3)
	client.AssertDatabaseHas("lesson_progress", db.Values{"user_id": user.ID, "course_slug": "sample-go-basics", "lesson_id": "006-local-project"})
}

// New test: the lessons of sample-checks have http steps and manual items,
// which the sample-go-basics lesson of the tests above does not have.
func TestCLIResultsCoverOnlyTheRunnableSteps(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), user.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(plain)
	base := "/api/cli/courses/sample-checks/lessons/003-notes-api"

	// The CLI gets all steps and runs the ones with kind cli and http.
	api.Get(base+"/checks").
		AssertOK().
		AssertJSONPath("steps.0.method", "POST").
		AssertJSONPath("steps.0.url", "/api/login").
		AssertJSONPath("steps.0.captures.0.var", "sessionCookie").
		AssertJSONPath("steps.2.kind", "confirm")

	// The manual step has no result, and a step with no title uses its request.
	api.PostJSON(base+"/results", checkspec.Result{Steps: []checkspec.StepResult{{Title: "Log in", Passed: true}, {Title: "GET /api/notes", Passed: true}, {Title: "Did you stop the server?", Passed: true}}}).
		AssertUnprocessable()
	api.PostJSON(base+"/results", checkspec.Result{Steps: []checkspec.StepResult{{Title: "Log in", Passed: true}, {Title: "GET /api/notes", Passed: false, Output: "Expected status 200, got 401."}}}).
		AssertCreated().
		AssertJSON(map[string]any{"passed": false, "completed": false, "xp": 0})
	api.PostJSON(base+"/results", checkspec.Result{Steps: []checkspec.StepResult{{Title: "Log in", Passed: true}, {Title: "GET /api/notes", Passed: true}}}).
		AssertCreated().
		AssertJSONPath("passed", true).
		AssertJSONPath("completed", true)
	client.AssertDatabaseHas("lesson_progress", db.Values{"user_id": user.ID, "course_slug": "sample-checks", "lesson_id": "003-notes-api"})
}

func TestCLIResultsAreRateLimited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	plain, err := models.CreateCLIToken(client.Context(), user.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(plain)
	failed := checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: false}}}

	for range 30 {
		api.PostJSON(resultsURL, failed).AssertCreated()
	}
	api.PostJSON(resultsURL, failed).
		AssertUnprocessable().
		AssertSee("Too many results.")
	client.AssertDatabaseCount("cli_check_results", 30)
}

func TestCLIDownloadsServeTheInstallScriptAndTheBuildsWithoutALogin(t *testing.T) {
	client := tests.New(t)
	client.Get("/cli/install.sh").AssertNotFound() // no CLI_DIR
	owner := client.Create(factories.User)
	client.ActingAs(&owner).Get("/settings").AssertProp("cliSetup", nil)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lentera-linux-amd64"), []byte("ELF-build"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).CLIDir = dir
	user := client.Create(factories.User)
	settings := client.ActingAs(&user).Get("/settings").AssertOK()
	if install := settings.Prop[string]("cliSetup.install"); !strings.HasPrefix(install, "curl -fsSL http") || !strings.HasSuffix(install, "/cli/install.sh | sh") {
		t.Errorf("cliSetup.install = %q", install)
	}
	if login := settings.Prop[string]("cliSetup.login"); !strings.HasPrefix(login, "lentera login --url http") {
		t.Errorf("cliSetup.login = %q", login)
	}

	client.Get("/cli/install.sh").
		AssertOK().
		AssertHeaderContains("Content-Type", "text/x-shellscript").
		AssertSee("/cli/lentera-$os-$arch").
		AssertSee("lentera\" --version")
	client.Get("/cli/lentera-linux-amd64").AssertOK().AssertSee("ELF-build")
	for _, path := range []string{"/cli/lentera-darwin-arm64", "/cli/notes.txt", "/cli/..%2Fnotes.txt", "/cli/lentera-windows-amd64"} {
		client.Get(path).AssertNotFound()
	}
}
