package feature_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/content"
	"app/database/factories"
	"app/models"
	"app/runner"
	"app/services"
	"app/tests"
)

// New test file: the Elo picker, the rated attempts and the concept unlock
// of LEN-054 had no tests. tests/fixtures/practice-concepts.json locks
// "loops" behind lesson 004 and "strings" behind lessons 004 and 005.

func practiceProblem(t *testing.T, client *laraveltest.Client, slug string, rating float64, concepts ...string) models.PracticeProblem {
	t.Helper()
	p := models.PracticeProblem{
		Slug: slug, Title: slug, Statement: "Write the function.", Rating: rating,
		Status: models.ProblemVerified, Source: "exercism/problem-specifications/exercises/" + slug, License: "MIT",
	}
	p.Concepts.V = concepts
	p.Languages.V = map[string]models.ProblemLanguage{
		"go": {Status: models.LanguageVerified, Signature: "func Solve() int", Challenge: content.Challenge{
			Language: "go",
			Files: content.Files{
				Starter: []content.File{{Name: "solution.go", Language: "go", Content: "package practice\n"}},
				Tests:   []content.File{{Name: "solution_test.go", Language: "go", Content: "package practice\n"}},
			},
			Run: content.Run{Setup: []string{"go mod init practice"}, Test: []string{"go test ./..."}},
		}},
		"python": {Status: models.LanguageRejected, Reason: "the empty starter passes the tests"},
	}
	if err := model.Create(client.Context(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// passWhenSolved acts as the sandbox: code that holds "solved" passes.
func passWhenSolved(job runner.Job) (runner.Result, error) {
	for _, f := range job.Files {
		if f.Name == "solution.go" && strings.Contains(f.Content, "solved") {
			return runner.Result{Output: "ok practice"}, nil
		}
	}
	return runner.Result{ExitCode: 1, Output: "--- FAIL: TestSolve"}, nil
}

type attemptState struct {
	Status   string `json:"status"`
	Practice *struct {
		Passed       bool       `json:"passed"`
		Rated        bool       `json:"rated"`
		Expected     float64    `json:"expected"`
		RatingChange float64    `json:"ratingChange"`
		Review       bool       `json:"review"`
		NextReview   *time.Time `json:"nextReview"`
	} `json:"practice"`
}

func practiceSubmit(t *testing.T, as *laraveltest.Client, problemID int64, code string) attemptState {
	t.Helper()
	started := as.PostJSON(fmt.Sprintf("/practice/problems/%d/runs", problemID), map[string]any{
		"language": "go", "mode": "submit",
		"files": []runner.File{{Name: "solution.go", Content: code}},
	}).AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	state := as.GetJSON(fmt.Sprintf("/runs/%d", started.ID)).AssertOK().JSON[attemptState]()
	if state.Practice == nil {
		t.Fatalf("run %d has no attempt: %+v", started.ID, state)
	}
	return state
}

func rating(t *testing.T, client *laraveltest.Client, userID int64, concept string) float64 {
	t.Helper()
	r, err := model.Query[models.PracticeRating]().WhereEq("user_id", userID).WhereEq("concept", concept).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return r.Rating
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestPracticePickTargetsSeventyPercent(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	practiceProblem(t, client, "too-easy", 600, "basics")
	target := practiceProblem(t, client, "target", 850, "basics")
	practiceProblem(t, client, "hard", 1200, "basics")
	practiceProblem(t, client, "locked-loop", 853, "loops")

	as.GetJSON("/practice/pick?language=go").AssertOK().
		AssertJSONPath("problem.slug", "target").
		AssertJSONPath("problem.license", "MIT").
		AssertJSONPath("userRating", float64(1000))
	pick := as.GetJSON("/practice/pick?language=go").JSON[struct {
		Expected float64 `json:"expected"`
		Problem  struct {
			Languages map[string]any `json:"languages"`
		} `json:"problem"`
	}]()
	if !near(pick.Expected, 0.7006) || len(pick.Problem.Languages) != 1 || pick.Problem.Languages["go"] == nil {
		t.Errorf("pick = %+v", pick)
	}

	// No problem is verified in Python, and the language must be known.
	as.GetJSON("/practice/pick?language=python").AssertOK().AssertJSONPath("problem", nil)
	as.GetJSON("/practice/pick?language=rust").AssertBadRequest()

	// A tried problem comes back only through the reviews. After the pass
	// (1009 points), too-easy (91%) is nearer the target than hard (25%).
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	practiceSubmit(t, as, target.ID, "solved")
	as.GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "too-easy")
}

func TestPracticeConceptsUnlockAfterTheirLessons(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	practiceProblem(t, client, "basic", 600, "basics")
	practiceProblem(t, client, "loop", 853, "loops")
	practiceProblem(t, client, "word", 853, "strings")

	as.GetJSON("/practice/ratings").AssertOK().
		AssertJSONPath("0.concept", "basics").AssertJSONPath("0.locked", false).
		AssertJSONPath("1.concept", "loops").AssertJSONPath("1.locked", true).
		AssertJSONPath("1.lessons.0", "sample-go-basics/004-sum-a-slice").
		AssertJSONPath("2.concept", "strings").AssertJSONPath("2.rating", float64(1000))
	as.GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "basic")

	if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", "004-sum-a-slice"); err != nil {
		t.Fatal(err)
	}
	as.GetJSON("/practice/ratings").
		AssertJSONPath("1.locked", false).
		AssertJSONPath("2.locked", true).
		AssertJSONPath("2.lessons", []any{"sample-go-basics/005-count-words"})
	as.GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "loop")
}

func TestOnlyTheFirstPracticeAttemptOfTheDayChangesTheRating(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 14, 23, 50, 0, 0, models.StudyZone))
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	p := practiceProblem(t, client, "target", 852.8, "basics")

	first := practiceSubmit(t, as, p.ID, "package practice\n")
	if first.Status != "failed" || !first.Practice.Rated || !near(first.Practice.Expected, 0.70) || !near(first.Practice.RatingChange, -22.4) {
		t.Fatalf("first = %+v %+v", first, *first.Practice)
	}
	if r := rating(t, client, user.ID, "basics"); !near(r, 977.6) {
		t.Errorf("rating after the fail = %v", r)
	}
	again, _ := model.Find[models.PracticeProblem](client.Context(), p.ID)
	if !near(again.Rating, 864) {
		t.Errorf("problem rating = %v", again.Rating)
	}

	second := practiceSubmit(t, as, p.ID, "solved")
	if second.Status != "passed" || second.Practice.Rated || second.Practice.RatingChange != 0 {
		t.Fatalf("second = %+v %+v", second, *second.Practice)
	}
	if r := rating(t, client, user.ID, "basics"); !near(r, 977.6) {
		t.Errorf("rating after the unrated pass = %v", r)
	}

	// 00:05 in Jakarta is a new study day, though it is still 17:05 UTC.
	client.TravelTo(time.Date(2026, 12, 15, 0, 5, 0, 0, models.StudyZone))
	third := practiceSubmit(t, as, p.ID, "solved")
	if !third.Practice.Rated || third.Practice.RatingChange <= 0 {
		t.Fatalf("third = %+v", *third.Practice)
	}
	client.AssertDatabaseCount("practice_attempts", 3)
	client.AssertDatabaseHas("practice_attempts", map[string]any{"user_id": user.ID, "studied_on": "2026-12-14", "rated_on": "2026-12-14", "passed": false})
	client.AssertDatabaseHas("practice_attempts", map[string]any{"user_id": user.ID, "studied_on": "2026-12-15", "rated_on": "2026-12-15", "passed": true})
	client.AssertDatabaseHas("practice_ratings", map[string]any{"user_id": user.ID, "concept": "basics", "attempts": 2})
}

func TestAPracticeRunIsNotAnAttempt(t *testing.T) {
	client := tests.New(t)
	fake := &runner.Fake{Func: passWhenSolved}
	services.From(client.Context()).Sandbox = fake
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	p := practiceProblem(t, client, "target", 850, "basics")
	url := fmt.Sprintf("/practice/problems/%d/runs", p.ID)

	as.PostJSON(url, map[string]any{"language": "go", "mode": "run", "files": []runner.File{{Name: "solution.go", Content: "solved"}}}).AssertAccepted()
	client.AssertDatabaseHas("runs", map[string]any{"problem_id": p.ID, "language": "go", "status": "passed", "course_slug": ""})
	client.AssertDatabaseEmpty("practice_attempts")
	if jobs := fake.Jobs(); len(jobs) != 1 || !strings.Contains(jobs[0].Script, "go test ./...") {
		t.Errorf("jobs = %+v", jobs)
	}

	// A submit that the learner stops is no attempt either.
	ctx := client.Context()
	services.From(ctx).Sandbox = &runner.Fake{Func: func(job runner.Job) (runner.Result, error) {
		if _, err := db.Table("runs").WhereEq("status", models.RunRunning).Update(ctx, db.Values{"status": models.RunStopped}); err != nil {
			return runner.Result{}, err
		}
		time.Sleep(600 * time.Millisecond)
		return passWhenSolved(job)
	}}
	as.PostJSON(url, map[string]any{"language": "go", "mode": "submit", "files": []runner.File{{Name: "solution.go", Content: "solved"}}}).AssertAccepted()
	client.AssertDatabaseHas("runs", map[string]any{"problem_id": p.ID, "mode": "submit", "status": "stopped"})
	client.AssertDatabaseEmpty("practice_attempts")
	services.From(ctx).Sandbox = fake

	as.PostJSON(url, map[string]any{"language": "go", "mode": "run", "files": []runner.File{{Name: "solution_test.go", Content: "x"}}}).
		AssertUnprocessable().AssertJSONPath("errors.files.0", "Send only the files of the problem.")
	as.PostJSON(url, map[string]any{"language": "python", "mode": "run", "files": []runner.File{{Name: "solution.py", Content: "x"}}}).
		AssertUnprocessable()
	as.Get(fmt.Sprintf("/practice/problems/%d", p.ID)).AssertOK().AssertInertia("Practice/Problem").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("problem.languages.go.signature", "func Solve() int").
				Equals("problem.languages.go.tests.0.name", "solution_test.go").
				Missing("problem.languages.python").
				Equals("language", "go").Etc()
		})
	client.Get(fmt.Sprintf("/practice/problems/%d", p.ID)).AssertRedirect("/login")
}
