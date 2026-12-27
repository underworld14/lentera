package feature_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestTheDashboardPageRenders(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(func(_ *factory.Faker, u *models.User) { u.Name = "Dina Putri" }))

	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertInertia("Dashboard").
		AssertTitle("Home · Lentera").
		AssertProp("firstName", "Dina").
		AssertProp("started", false).
		AssertProp("next.course", "sample-go-basics").
		AssertProp("next.id", "001-welcome").
		AssertProp("next.position", 1).
		AssertProp("next.total", 6).
		AssertProp("next.chapterTitle", "Getting started").
		AssertProp("street.0.state", "current").
		AssertProp("street.0.lessons.0.state", "current").
		AssertProp("street.1.state", "upcoming").
		AssertProp("finished", "").
		AssertProp("path.id", "sample-path").
		AssertProp("path.courses.0.state", "current").
		AssertProp("reviews", 0).
		AssertProp("progress.todayXp", 0).
		AssertProp("progress.streak", 0)
}

func TestTheDashboardContinuesTheLastCourse(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ctx := client.Context()

	for id, kind := range map[string]string{"001-welcome": "reading", "002-variables-quiz": "quiz"} {
		if _, err := models.CompleteLesson(ctx, user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
		if _, err := models.AddLessonXP(ctx, user.ID, "sample-go-basics", id, kind); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&user).Get("/dashboard").AssertOK().
		AssertProp("started", true).
		AssertProp("next.id", "003-print-greeting").
		AssertProp("next.position", 3).
		AssertProp("next.done", 2).
		AssertProp("street.0.done", 2).
		AssertProp("street.0.lessons.1.state", "done").
		AssertProp("street.0.lessons.2.state", "current").
		AssertProp("path.doneLessons", 2).
		AssertProp("progress.streak", 1).
		AssertProp("progress.todayXp", models.LessonXP("reading")+models.LessonXP("quiz"))
}

func TestTheDashboardShowsADonePath(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ctx := client.Context()

	for _, id := range []string{"001-welcome", "002-variables-quiz", "003-print-greeting", "004-sum-a-slice", "005-count-words", "006-local-project"} {
		if _, err := models.CompleteLesson(ctx, user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&user).Get("/dashboard").AssertOK().
		AssertProp("started", true).
		AssertProp("next", nil).
		AssertProp("street.0.state", "done").
		AssertProp("street.1.state", "done").
		AssertProp("path.percent", 100)
}

// Not a case of TestTheDashboardShowsADonePath: the fixture paths hold the
// same single course, so this test needs its own catalog.
func TestTheDashboardShowsThePathThatTheStudentFollows(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../fixtures/content")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]any
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	catalog["paths"] = []map[string]any{
		{"id": "long-path", "title": "Long path", "courses": []string{"sample-checks", "sample-go-basics"}},
		{"id": "short-path", "title": "Short path", "courses": []string{"sample-go-basics", "sample-checks"}},
		{"id": "checks-path", "title": "Checks path", "courses": []string{"sample-checks"}},
	}
	if raw, err = json.Marshal(catalog); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{"CONTENT_DIR": dir}))

	// Both paths have the course, so the progress is equal: the first path
	// shows, also when the student jumped over a course of it (LEN-128).
	user, other := client.Create(factories.User), client.Create(factories.User)
	for _, u := range []models.User{user, other} {
		if _, err := models.CompleteLesson(client.Context(), u.ID, "sample-go-basics", "001-welcome"); err != nil {
			t.Fatal(err)
		}
		client.ActingAs(&u).Get("/dashboard").AssertOK().AssertProp("path.id", "long-path").AssertProp("finished", "")
		client.ActingAs(&u).Get("/paths").AssertOK().AssertProp("paths.0.recent", true).AssertProp("paths.1.recent", false)
	}

	// The choice of the student wins, and it is only theirs.
	client.ActingAs(&user).Put("/paths/short-path/follow", nil).
		AssertRedirect("/courses/sample-go-basics/lessons/002-variables-quiz")
	reload(t, client, &user)
	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("path.id", "short-path")
	client.ActingAs(&user).Get("/paths").AssertOK().AssertProp("paths.0.recent", false).AssertProp("paths.1.recent", true)
	client.ActingAs(&other).Get("/dashboard").AssertOK().AssertProp("path.id", "long-path")
	client.ActingAs(&user).Put("/paths/missing/follow", nil).AssertNotFound()
	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("path.id", "short-path")

	// A path that left the catalog no longer counts.
	user.PathID = "old-path"
	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("path.id", "long-path")

	// A new choice moves Home to that path. A lesson outside it, done after
	// the choice, moves Home back to that course.
	user = client.Create(factories.User)
	if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", "001-welcome"); err != nil {
		t.Fatal(err)
	}
	client.Travel(time.Minute)
	client.ActingAs(&user).Put("/paths/checks-path/follow", nil)
	reload(t, client, &user)
	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("path.id", "checks-path").AssertProp("next.course", "sample-checks")
	client.Travel(time.Minute)
	if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", "003-print-greeting"); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("path.id", "checks-path").AssertProp("next.course", "sample-go-basics")

	// A done course names itself and gives the next course of the path.
	user = client.Create(factories.User)
	completeLessons(t, client, user.ID, map[string]string{
		"001-welcome": "reading", "002-variables-quiz": "quiz", "003-print-greeting": "challenge",
		"004-sum-a-slice": "challenge", "005-count-words": "challenge", "006-local-project": "project",
	})
	client.ActingAs(&user).Get("/dashboard").AssertOK().
		AssertProp("finished", "Sample Go Basics").
		AssertProp("next.course", "sample-checks").
		AssertProp("next.done", 0).
		AssertProp("street.0.title", "Special checks")
}

func TestTheDashboardCountsDueReviews(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, models.StudyZone)
	client.TravelTo(now)
	user := client.Create(factories.User)

	p := practiceProblem(t, client, "two-fer", 900, "basics")
	card := fsrs.NewCard(now.AddDate(0, 0, -2))
	card.Due = now.Add(-time.Hour)
	if err := db.Table("practice_reviews").Insert(client.Context(), db.Values{
		"user_id": user.ID, "problem_id": p.ID, "card": db.NewJSON(card), "due": card.Due.UTC(),
		"created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/dashboard").AssertOK().AssertProp("reviews", 1)
}

func TestTheDashboardWithoutCourses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), []byte(`{"paths":[],"courses":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	client := tests.New(t, laraveltest.Env(map[string]string{"CONTENT_DIR": dir}))
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/dashboard").AssertOK().
		AssertProp("next", nil).
		AssertProp("street", []any{}).
		AssertProp("path", nil)
}

func TestTheStarterAdminPagesAreGone(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	for _, uri := range []string{"/users", "/user-access-levels", "/sidebar-menus"} {
		as.Get(uri).AssertNotFound()
	}
}
