package feature_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/content"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/runner"
	"app/services"
	"app/tests"
)

// New test file: lesson progress is new and no existing test covers it.
func TestCompletingALessonNeedsLogin(t *testing.T) {
	client := tests.New(t)

	client.Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).AssertRedirectToRoute("login")
	client.AssertDatabaseEmpty("lesson_progress")
}

func TestCompletingALessonKeysOnTheLessonID(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).AssertRedirect("/courses/sample-go-basics/lessons/002-variables-quiz")
	as.Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).AssertRedirect("/courses/sample-go-basics/lessons/002-variables-quiz")

	client.AssertDatabaseCount("lesson_progress", 1)
	client.AssertDatabaseHas("lesson_progress", db.Values{"user_id": user.ID, "course_slug": "sample-go-basics", "lesson_id": "001-welcome"})

	as.Post("/courses/sample-go-basics/lessons/999-missing/completion", nil).AssertNotFound()
	as.Post("/courses/missing/lessons/001-welcome/completion", nil).AssertNotFound()
	client.AssertDatabaseCount("lesson_progress", 1)
}

func TestCompleteLessonIsTrueOnlyTheFirstTime(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ctx := client.Context()

	for i, want := range []bool{true, false, false} {
		first, err := models.CompleteLesson(ctx, user.ID, "sample-go-basics", "004-sum-a-slice")
		if err != nil || first != want {
			t.Fatalf("call %d: CompleteLesson = %v, %v; want %v", i+1, first, err, want)
		}
	}

	done, err := models.CompletedLessons(ctx, user.ID, "sample-go-basics")
	if err != nil || len(done) != 1 || !done["004-sum-a-slice"] {
		t.Fatalf("CompletedLessons = %v, %v", done, err)
	}
}

func TestACourseInManyPathsShowsTheSameProgress(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	ctx := client.Context()

	for _, id := range []string{"001-welcome", "002-variables-quiz"} {
		if _, err := models.CompleteLesson(ctx, user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := models.CompleteLesson(ctx, other.ID, "sample-go-basics", "003-print-greeting"); err != nil {
		t.Fatal(err)
	}

	page := client.ActingAs(&user).Get("/paths").
		AssertOK().
		AssertInertia("Paths/Index").
		AssertTitle("Career paths · Lentera").
		AssertProp("shared.0.slug", "sample-go-basics").
		AssertProp("shared.0.state", "started")
	for i, id := range []string{"sample-path", "sample-tools-path"} {
		prefix := fmt.Sprintf("paths.%d.", i)
		page.AssertProp(prefix+"id", id).
			AssertProp(prefix+"lessons", 6).
			AssertProp(prefix+"doneLessons", 2).
			AssertProp(prefix+"percent", 33).
			AssertProp(prefix+"languages.0", "go").
			AssertProp(prefix+"courses.0.state", "current").
			AssertProp(prefix+"courses.0.language", "go").
			AssertProp(prefix+"next.course", "sample-go-basics").
			AssertProp(prefix+"next.id", "003-print-greeting").
			AssertProp(prefix+"recent", i == 0)
	}
}

func TestQuizAnswerCheckSaysOnlyCorrectOrNot(t *testing.T) {
	client := tests.New(t)
	url := "/courses/sample-go-basics/lessons/002-variables-quiz/quiz-answers"
	client.PostJSON(url, map[string]any{"question": 0, "option": 0}).AssertUnauthorized()

	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	as.PostJSON(url, map[string]any{"question": 0, "option": 0}).AssertOK().AssertJSON(map[string]any{"correct": true})
	as.PostJSON(url, map[string]any{"question": 1, "option": 0}).AssertOK().AssertJSON(map[string]any{"correct": false})
	as.PostJSON(url, map[string]any{"question": 2, "option": 0}).AssertUnprocessable().AssertJSONPath("errors.question.0", "The question does not exist.")
	as.PostJSON(url, map[string]any{"question": 0, "option": 4}).AssertUnprocessable()
	as.PostJSON(url, map[string]any{"question": -1, "option": 0}).AssertUnprocessable()
	as.PostJSON("/courses/sample-go-basics/lessons/999-missing/quiz-answers", map[string]any{"question": 0, "option": 0}).AssertNotFound()
	client.AssertDatabaseEmpty("lesson_progress")
}

func TestQuizLessonIsDoneOnlyWithAllAnswersCorrect(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	url := "/courses/sample-go-basics/lessons/002-variables-quiz/completion"

	as.PostJSON(url, map[string]any{}).AssertUnprocessable()
	as.PostJSON(url, map[string]any{"answers": []int{0}}).AssertUnprocessable()
	as.PostJSON(url, map[string]any{"answers": []int{0, 0}}).AssertUnprocessable().AssertJSONPath("errors.answers.0", "Answer every question correctly first.")
	client.AssertDatabaseEmpty("lesson_progress")

	as.From("/dashboard").Post(url, nil).AssertRedirect("/dashboard")
	client.AssertDatabaseEmpty("lesson_progress")

	as.PostJSON(url, map[string]any{"answers": []int{0, 1}}).AssertRedirect("/courses/sample-go-basics/lessons/003-print-greeting")
	client.AssertDatabaseHas("lesson_progress", db.Values{"user_id": user.ID, "course_slug": "sample-go-basics", "lesson_id": "002-variables-quiz"})
}

func TestALessonWithAChallengeIsDoneOnlyThroughAPassUnlessTheReferenceIsMissing(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	for _, id := range []string{"003-print-greeting", "004-sum-a-slice", "005-count-words", "006-local-project"} {
		as.Get("/courses/sample-go-basics/lessons/"+id).AssertProp("lesson.needsPass", true)
		as.PostJSON("/courses/sample-go-basics/lessons/"+id+"/completion", map[string]any{"answers": []int{0}}).
			AssertUnprocessable().
			AssertJSONPath("errors.lesson.0", "Pass the challenge to complete this lesson.")
	}
	as.Get("/courses/sample-go-basics/lessons/001-welcome").AssertProp("lesson.needsPass", false)
	as.PostJSON("/courses/sample-checks/lessons/001-print-total/completion", nil).AssertUnprocessable()
	client.AssertDatabaseEmpty("lesson_progress")
	client.AssertDatabaseEmpty("xp_events")

	// No run can pass a challenge whose reference is missing, so the learner
	// marks it as done.
	missing := "/courses/sample-checks/lessons/002-parse-config"
	as.Get(missing).AssertProp("lesson.needsPass", false).AssertProp("lesson.referenceMissing", true)
	as.Get("/courses/sample-go-basics/lessons/004-sum-a-slice").AssertProp("lesson.referenceMissing", false)
	as.From(missing).Post(missing+"/completion", nil).AssertRedirect("/courses/sample-checks/lessons/003-notes-api")
	client.AssertDatabaseHas("lesson_progress", db.Values{"user_id": user.ID, "course_slug": "sample-checks", "lesson_id": "002-parse-config"})

	// A lesson that a CLI check can pass needs the pass, whatever its kind.
	for _, id := range []string{"003-notes-api", "004-shell-greeter"} {
		as.PostJSON("/courses/sample-checks/lessons/"+id+"/completion", nil).
			AssertUnprocessable().
			AssertJSONPath("errors.lesson.0", "Pass the challenge to complete this lesson.")
	}
	// Manual items and a lesson with no check at all do not block completion.
	as.Post("/courses/sample-checks/lessons/005-share-your-repo/completion", nil).AssertRedirect("/courses/sample-checks/lessons/006-read-the-notes")
	as.Post("/courses/sample-checks/lessons/006-read-the-notes/completion", nil).AssertRedirect("/courses/sample-checks")
	client.AssertDatabaseCount("lesson_progress", 3)
}

func TestTheLastLessonGoesBackToTheCourse(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../fixtures/content")); err != nil {
		t.Fatal(err)
	}
	// The last fixture lesson is a project. Turn it into a reading lesson,
	// and remove its CLI checks.
	if err := os.Remove(filepath.Join(dir, "cli-checks/sample-go-basics.json")); err != nil {
		t.Fatal(err)
	}
	lessonFile := filepath.Join(dir, "courses/sample-go-basics/lessons/006-local-project.json")
	data, err := os.ReadFile(lessonFile)
	if err != nil {
		t.Fatal(err)
	}
	var lesson map[string]any
	if err := json.Unmarshal(data, &lesson); err != nil {
		t.Fatal(err)
	}
	delete(lesson, "challenge")
	lesson["kind"] = "reading"
	data, _ = json.Marshal(lesson)
	if err := os.WriteFile(lessonFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).Content = content.New(dir)

	client.ActingAs(&user).Post("/courses/sample-go-basics/lessons/006-local-project/completion", nil).
		AssertRedirect("/courses/sample-go-basics")
}

func TestALessonGivesXPOneTime(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.From("/dashboard").Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).
		AssertOK().
		AssertFlash("xp", 10).
		AssertFlash("completion.lesson", "Welcome").
		AssertFlash("completion.xp", 10).
		AssertFlashMissing("completion.chapter").
		AssertProp("progress.todayXp", 10).
		AssertProp("progress.goalXp", 50).
		AssertProp("progress.streak", 1).
		AssertProp("progress.totalXp", 10)
	as.From("/dashboard").Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).
		AssertOK().
		AssertFlashMissing("xp").
		AssertFlashMissing("completion").
		AssertProp("progress.todayXp", 10)
	client.AssertDatabaseCount("xp_events", 1)

	// 002 is the last open lesson of chapter 1 when 003 is done.
	if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", "003-print-greeting"); err != nil {
		t.Fatal(err)
	}
	as.From("/dashboard").PostJSON("/courses/sample-go-basics/lessons/002-variables-quiz/completion", map[string]any{"answers": []int{0, 1}}).
		AssertOK().
		AssertFlash("xp", 5).
		AssertFlash("completion.lesson", "Variables quiz").
		AssertFlash("completion.chapter.title", "Getting started").
		AssertFlash("completion.chapter.lessons", 3).
		AssertProp("progress.todayXp", 15)
	client.AssertDatabaseHas("xp_events", db.Values{"user_id": user.ID, "source_key": "sample-go-basics/002-variables-quiz", "xp": 5})
}

func TestXPDaysAndStreakCountInJakarta(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	// 16:30 UTC is 23:30 in Jakarta on December 13.
	client.TravelTo(time.Date(2026, 12, 13, 16, 30, 0, 0, time.UTC))
	as.From("/dashboard").Post("/courses/sample-go-basics/lessons/001-welcome/completion", nil).AssertOK()
	// 17:30 UTC is already 00:30 on December 14 in Jakarta.
	client.TravelTo(time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC))
	as.From("/dashboard").PostJSON("/courses/sample-go-basics/lessons/002-variables-quiz/completion", map[string]any{"answers": []int{0, 1}}).
		AssertOK().
		AssertProp("progress.todayXp", 5).
		AssertProp("progress.streak", 2)
	client.AssertDatabaseHas("xp_events", db.Values{"source_key": "sample-go-basics/001-welcome", "earned_on": "2026-12-13"})
	client.AssertDatabaseHas("xp_events", db.Values{"source_key": "sample-go-basics/002-variables-quiz", "earned_on": "2026-12-14"})

	// The streak stays during a day with no XP yet.
	client.TravelTo(time.Date(2026, 12, 15, 12, 0, 0, 0, models.StudyZone))
	as.Get("/dashboard").AssertProp("progress.todayXp", 0).AssertProp("progress.streak", 2)

	// A full day with no XP ends the streak.
	client.TravelTo(time.Date(2026, 12, 16, 0, 1, 0, 0, models.StudyZone))
	as.Get("/dashboard").AssertProp("progress.streak", 0).AssertProp("progress.totalXp", 15).
		// The lamps of the week show the two days, the missed day and today.
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("progress.week", 7).
				Equals("progress.week.0.date", "2026-12-10").Equals("progress.week.0.studied", false).
				Equals("progress.week.3.date", "2026-12-13").Equals("progress.week.3.studied", true).
				Equals("progress.week.4.studied", true).
				Equals("progress.week.5.studied", false).
				Equals("progress.week.6.date", "2026-12-16").Equals("progress.week.6.studied", false).
				Etc()
		})
}

func TestGuestsGetNoProgress(t *testing.T) {
	client := tests.New(t)
	client.Get("/login").AssertOK().AssertProp("progress", nil)
}

func submit(as *laraveltest.Client, lesson, mode string, files ...runner.File) *webtest.Response {
	if files == nil {
		files = []runner.File{{Name: "main.go", Content: "package main\n"}}
	}
	return as.PostJSON("/runs", map[string]any{"course": "sample-go-basics", "lesson": lesson, "mode": mode, "files": files})
}

func TestASubmitPassCompletesTheChallengeLessonOneTime(t *testing.T) {
	client := tests.New(t)
	fake := &runner.Fake{Result: runner.Result{Stdout: "Hello, Lentera!\n"}}
	services.From(client.Context()).Sandbox = fake
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	started := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID     int64  `json:"id"`
		Events string `json:"events"`
	}]()
	if started.Events != fmt.Sprintf("/runs/%d/events", started.ID) {
		t.Errorf("events = %q", started.Events)
	}
	as.GetJSON(fmt.Sprintf("/runs/%d", started.ID)).AssertOK().
		AssertJSONPath("status", "passed").
		AssertJSONPath("outcome", "passed").
		AssertJSONPath("completed", true).
		AssertJSONPath("xp", float64(10)).
		AssertJSONPath("completion.lesson", "Print a greeting").
		AssertJSONPath("completion.xp", float64(10))
	as.Get(started.Events).AssertOK().AssertSee("event: passed\ndata: {\"id\":").AssertSee(`"completion":{"lesson":"Print a greeting","xp":10`)
	client.AssertDatabaseHas("lesson_progress", map[string]any{"user_id": user.ID, "lesson_id": "003-print-greeting"})

	jobs := fake.Jobs()
	if len(jobs) != 1 || !jobs[0].Capture || !strings.Contains(jobs[0].Script, "go mod init lesson\n} > .lentera/setup.log 2>&1 || { s=$?; cat .lentera/setup.log; exit $s; }\ngo run . > .lentera/stdout") {
		t.Fatalf("jobs = %+v", jobs)
	}

	again := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	as.GetJSON(fmt.Sprintf("/runs/%d", again.ID)).AssertJSONPath("completed", false).AssertJSONPath("xp", float64(0))
}

// Closest test: TestASubmitPassCompletesTheChallengeLessonOneTime. It checks
// the XP of a plain pass; this one needs a solution view before the pass.
func TestSeeingTheSolutionBeforeAPassGivesNoXP(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Result: runner.Result{Stdout: "Hello, Lentera!\n"}}
	url := "/courses/sample-go-basics/lessons/003-print-greeting/solution"
	client.PostJSON(url, nil).AssertUnauthorized()

	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	as.Get("/courses/sample-go-basics/lessons/003-print-greeting").AssertOK().
		AssertProp("challenge.hasSolution", true).
		AssertProp("challenge.sawSolution", false)
	as.PostJSON("/courses/sample-go-basics/lessons/001-welcome/solution", nil).AssertNotFound()
	as.PostJSON("/courses/sample-go-basics/lessons/999-missing/solution", nil).AssertNotFound()
	as.PostJSON(url, nil).AssertOK().
		AssertJSONPath("files.0.name", "main.go").
		AssertJSONPath("files.0.language", "go")
	as.PostJSON(url, nil).AssertOK()
	client.AssertDatabaseCount("solution_views", 1)
	as.Get("/courses/sample-go-basics/lessons/003-print-greeting").AssertOK().AssertProp("challenge.sawSolution", true)

	run := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	as.GetJSON(fmt.Sprintf("/runs/%d", run.ID)).AssertOK().
		AssertJSONPath("completed", true).
		AssertJSONPath("xp", float64(0))
	// The pass still counts as a study day for the streak.
	client.AssertDatabaseHas("xp_events", db.Values{"user_id": user.ID, "source_key": "sample-go-basics/003-print-greeting", "xp": 0})
}

func TestARunShowsTheResultAndDoesNotCompleteTheLesson(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Result: runner.Result{Stdout: "Hello, Lentera!\n"}}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	submit(as, "003-print-greeting", "run").AssertAccepted()
	client.AssertDatabaseHas("runs", map[string]any{"status": "passed", "completed": false})
	client.AssertDatabaseEmpty("lesson_progress")

	services.From(client.Context()).Sandbox = &runner.Fake{Result: runner.Result{ExitCode: 1, Output: "--- FAIL: TestSum"}}
	submit(as, "004-sum-a-slice", "submit").AssertAccepted()
	client.AssertDatabaseHas("runs", map[string]any{"lesson_id": "004-sum-a-slice", "status": "failed", "outcome": "failed", "output": "--- FAIL: TestSum"})
	client.AssertDatabaseEmpty("lesson_progress")
	client.AssertDatabaseEmpty("xp_events")
}

func TestATimedOutRunShowsTheTimeLimit(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Result: runner.Result{ExitCode: 137, TimedOut: true}}
	user := client.Create(factories.User)

	submit(client.ActingAs(&user), "004-sum-a-slice", "submit").AssertAccepted()
	client.AssertDatabaseHas("runs", map[string]any{"status": "failed", "outcome": "time_limit"})
}

// New test: the Stop button needs a run that waits in the queue (a queue
// fake) and a sandbox that is stopped in the middle of a run. The time
// limit test above has neither.
func TestTheStopButtonStopsARunAndKeepsNoResult(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	// A run in the queue stops before the worker takes it.
	queuetest.New(client)
	run := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	as.PostJSON(fmt.Sprintf("/runs/%d/stop", run.ID), nil).AssertOK().AssertJSONPath("status", "stopped")
	fake := &runner.Fake{Result: runner.Result{Stdout: "Hello, Lentera!\n"}}
	services.From(client.Context()).Sandbox = fake
	if err := (jobs.RunChallenge{RunID: run.ID}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}
	if len(fake.Jobs()) != 0 {
		t.Errorf("the sandbox ran a stopped run")
	}

	// Another user cannot stop the run.
	other := client.Create(factories.User)
	client.ActingAs(&other).PostJSON(fmt.Sprintf("/runs/%d/stop", run.ID), nil).AssertNotFound()
}

// A run that the learner stops while it runs keeps no result, also when
// the sandbox ends with a pass after the stop.
func TestAStoppedRunDoesNotCompleteTheLesson(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	ctx := client.Context()
	services.From(ctx).Sandbox = &runner.Fake{Func: func(runner.Job) (runner.Result, error) {
		if _, err := db.Table("runs").WhereEq("status", models.RunRunning).Update(ctx, db.Values{"status": models.RunStopped}); err != nil {
			return runner.Result{}, err
		}
		time.Sleep(600 * time.Millisecond)
		return runner.Result{Stdout: "Hello, Lentera!\n"}, nil
	}}
	as := client.ActingAs(&user)
	run := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	as.GetJSON(fmt.Sprintf("/runs/%d", run.ID)).AssertJSONPath("status", "stopped").AssertJSONPath("completed", false)
	client.AssertDatabaseEmpty("lesson_progress")
	client.AssertDatabaseEmpty("xp_events")

	// Stop on a finished run changes nothing.
	services.From(ctx).Sandbox = &runner.Fake{Result: runner.Result{Stdout: "Hello, Lentera!\n"}}
	done := submit(as, "003-print-greeting", "run").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	as.PostJSON(fmt.Sprintf("/runs/%d/stop", done.ID), nil).AssertOK().AssertJSONPath("status", "passed")

	// A run whose row is deleted while it runs (a deleted student, or the
	// sandbox:load cleanup) ends at once, without a retry and without a result.
	vanishing := &runner.Fake{Func: func(runner.Job) (runner.Result, error) {
		if _, err := db.Table("runs").WhereEq("status", models.RunRunning).Delete(ctx); err != nil {
			return runner.Result{}, err
		}
		time.Sleep(600 * time.Millisecond)
		return runner.Result{Stdout: "Hello, Lentera!\n"}, nil
	}}
	services.From(ctx).Sandbox = vanishing
	gone := submit(as, "003-print-greeting", "submit").AssertAccepted().JSON[struct {
		ID int64 `json:"id"`
	}]()
	client.AssertDatabaseMissing("runs", db.Values{"id": gone.ID})
	if n := len(vanishing.Jobs()); n != 1 {
		t.Errorf("sandbox runs = %d, want 1 (no retry)", n)
	}
	client.AssertDatabaseEmpty("lesson_progress")
	client.AssertDatabaseEmpty("xp_events")
}

func TestARunTheSandboxCannotStartEndsAsAnError(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Err: runner.ErrDown}
	user := client.Create(factories.User)

	submit(client.ActingAs(&user), "004-sum-a-slice", "submit")
	client.AssertDatabaseHas("runs", map[string]any{"status": "error"})
}

func TestARunAcceptsOnlyTheStarterFilesOfACheckableLessonOfTheUser(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{}
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	as := client.ActingAs(&user)

	client.PostJSON("/runs", map[string]any{}).AssertUnauthorized()
	submit(as, "004-sum-a-slice", "submit", runner.File{Name: "main_test.go"}).AssertUnprocessable().
		AssertJSONPath("errors.files.0", "Send only the files of the lesson.")
	submit(as, "001-welcome", "submit").AssertUnprocessable().
		AssertJSONPath("errors.lesson.0", "This lesson has no check to run.")
	submit(as, "004-sum-a-slice", "watch").AssertUnprocessable()
	submit(as, "999-missing", "submit").AssertNotFound()

	submit(as, "004-sum-a-slice", "run").AssertAccepted()
	client.ActingAs(&other).GetJSON("/runs/1").AssertNotFound()
	client.ActingAs(&other).Get("/runs/1/events").AssertNotFound()
}

// The cases for the names themselves are in gocomplete. This test covers the
// request: no run or format test sends a cursor.
func TestCodeNamesGivesTheNamesAtTheCursorOfTheOpenFile(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	// The two é are four bytes, and the spaces at the start are part of the code.
	code := "\n\npackage main\n\n// é é\nvar name = issue."
	input := map[string]any{"offset": len(code), "files": []map[string]any{
		{"name": "http.go", "content": code},
		{"name": "main.go", "content": "package main\n\nvar issue struct{ Title string }\n"},
	}}

	client.PostJSON("/code-names", input).AssertUnauthorized()
	as.PostJSON("/code-names", input).AssertOK().
		AssertJSONPath("names.0.label", "Title").
		AssertJSONPath("names.0.kind", "property").
		AssertJSONPath("names.0.detail", "string").
		AssertJSONPath("import", "")

	input["offset"] = -1
	as.PostJSON("/code-names", input).AssertOK().AssertJSONPath("names", []any{})
	as.PostJSON("/code-names", map[string]any{"offset": 0}).AssertUnprocessable()
}

func TestFormatRunsTheFormatterInTheSandboxAndKeepsTheCodeOnAnError(t *testing.T) {
	client := tests.New(t)
	messy := "package main\nfunc Sum(nums []int) int {\nreturn 0 }\n"
	clean := "package main\n\nfunc Sum(nums []int) int {\n\treturn 0\n}\n"
	fake := &runner.Fake{Result: runner.Result{Stdout: clean}}
	services.From(client.Context()).Sandbox = fake
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	client.PostJSON("/formats", map[string]any{"language": "go", "code": messy}).AssertUnauthorized()

	as.PostJSON("/formats", map[string]any{"language": "go", "code": messy}).AssertOK().
		AssertJSONPath("code", clean).
		AssertJSONPath("changed", true)
	jobs := fake.Jobs()
	if len(jobs) != 1 || !jobs[0].Capture || jobs[0].Files[0].Content != messy ||
		!strings.Contains(jobs[0].Script, "gofmt main.go > .lentera/stdout") {
		t.Fatalf("jobs = %+v", jobs)
	}

	as.PostJSON("/formats", map[string]any{"language": "go", "code": clean}).AssertOK().AssertJSONPath("changed", false)

	fake.Result = runner.Result{ExitCode: 2, Output: "main.go:3:1: expected '}', found 'EOF'\n"}
	as.PostJSON("/formats", map[string]any{"language": "go", "code": "package main\nfunc {"}).AssertUnprocessable().
		AssertJSONPath("errors.code.0", "The code was not formatted. main.go:3:1: expected '}', found 'EOF'")

	as.PostJSON("/formats", map[string]any{"language": "sql", "code": "select 1"}).AssertUnprocessable().
		AssertJSONPath("errors.language.0", "This language has no formatter.")
	if len(fake.Jobs()) != 3 {
		t.Errorf("jobs = %d, want 3 (no job for sql)", len(fake.Jobs()))
	}
	// The worker writes each result to a row, and the request deletes it.
	client.AssertDatabaseCount("formats", 0)

	services.From(client.Context()).Sandbox = &runner.Fake{Err: runner.ErrDown}
	as.PostJSON("/formats", map[string]any{"language": "python", "code": "x=1\n"}).AssertUnprocessable().
		AssertJSONPath("errors.code.0", "The sandbox is not running. Try again later.")
}
