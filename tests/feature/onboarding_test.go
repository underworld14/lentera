package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/practice"
	"app/tests"
)

// New test file: onboarding and placement of LEN-052.

// reload reads the user again. ActingAs keeps the user that the test gave
// it, so a change that a request saved shows only after a reload.
func reload(t *testing.T, client *laraveltest.Client, user *models.User) {
	t.Helper()
	fresh, err := model.Find[models.User](client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	*user = fresh
}

func TestOnboardingShowsOnceBeforeTheDashboard(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(factories.NotOnboarded))
	as := client.ActingAs(&user)

	as.Get("/dashboard").AssertRedirect("/onboarding")
	as.Get("/onboarding").AssertOK().AssertInertia("Onboarding/Start").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("name", user.Name).Equals("dailyGoal", 50).Count("dailyGoals", 3).Etc()
		})

	as.PostJSON("/onboarding", map[string]any{"name": "Ada", "dailyGoal": 7, "experience": "new", "language": "go"}).
		AssertUnprocessable()
	as.PostJSON("/onboarding", map[string]any{"name": " Ada ", "dailyGoal": 100, "experience": "new", "language": "go"}).
		AssertRedirect("/dashboard")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "Ada", "daily_goal_xp": 100})
	reload(t, client, &user)
	as.Get("/onboarding").AssertRedirect("/dashboard")
	as.Get("/dashboard").AssertOK().AssertInertia("Dashboard")
	client.AssertDatabaseEmpty("practice_ratings")
}

func TestOnboardingCanBeSkipped(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(factories.NotOnboarded))
	as := client.ActingAs(&user)

	as.Delete("/onboarding").AssertRedirect("/dashboard")
	reload(t, client, &user)
	as.Get("/dashboard").AssertOK()
	as.Get("/onboarding/placement").AssertRedirect("/dashboard")
}

func TestPlacementSetsTheFirstConceptRatings(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(factories.NotOnboarded))
	other := client.Create(factories.User)
	as := client.ActingAs(&user)
	easy := practiceProblem(t, client, "easy", 600, "basics")
	hard := practiceProblem(t, client, "hard", 1400, "loops")
	skipped := practiceProblem(t, client, "skipped", 900, "strings")
	forged := practiceProblem(t, client, "forged", 1000, "maps")
	practiceProblem(t, client, "a", 700, "basics")
	practiceProblem(t, client, "b", 1100, "basics")
	practiceProblem(t, client, "c", 1200, "basics")

	as.PostJSON("/onboarding", map[string]any{"name": "Ada", "dailyGoal": 20, "experience": "coder", "language": "go"}).
		AssertRedirect("/onboarding/placement?language=go")
	as.Get("/onboarding/placement?language=go").AssertOK().AssertInertia("Onboarding/Placement").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("problems", practice.PlacementSize).
				Equals("problems.0.slug", "easy").
				Equals("problems.4.slug", "hard").Etc()
		})

	run := func(owner int64, problemID int64, status string) int64 {
		r := models.Run{UserID: owner, ProblemID: &problemID, Language: "go", Mode: models.RunModeRun, Status: status}
		if err := model.Create(client.Context(), &r); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	as.PostJSON("/onboarding/placement", map[string]any{"results": []map[string]any{
		{"problemId": easy.ID, "runId": run(user.ID, easy.ID, models.RunPassed)},
		{"problemId": hard.ID, "runId": run(user.ID, hard.ID, models.RunFailed)},
		{"problemId": skipped.ID, "skipped": true},
		// A passed run of another user does not count as a pass.
		{"problemId": forged.ID, "runId": run(other.ID, forged.ID, models.RunPassed)},
	}}).AssertRedirect("/practice")
	reload(t, client, &user)

	ratings, err := practice.Ratings(client.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ratings) != 3 || ratings["basics"] <= 1000 || ratings["loops"] >= 1000 || ratings["maps"] >= 1000 {
		t.Errorf("ratings = %v", ratings)
	}
	if _, ok := ratings["strings"]; ok {
		t.Errorf("a skipped problem set a rating: %v", ratings)
	}
	client.AssertDatabaseEmpty("practice_attempts")
	client.AssertDatabaseEmpty("practice_reviews")
	as.Get("/onboarding").AssertRedirect("/dashboard")
	as.Get("/practice").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Where("role", func(role string) bool { return role != "" }).Etc()
	})
}
