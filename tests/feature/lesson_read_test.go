package feature_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/webtest"

	"app/content"
	"app/database/factories"
	"app/models"
	"app/runner"
	"app/services"
	"app/tests"

	"lentera/checkspec"
)

// New test file: the reader page is new and no existing test covers it.
func TestLessonPageNeedsLoginAndAKnownLesson(t *testing.T) {
	client := tests.New(t)
	client.Get("/courses/sample-go-basics/lessons/001-welcome").AssertRedirectToRoute("login")

	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	as.Get("/courses/sample-go-basics/lessons/999-missing").AssertNotFound()
	as.Get("/courses/missing/lessons/001-welcome").AssertNotFound()
}

func TestLessonPageRendersTextVideoAndNeighbours(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/courses/sample-go-basics/lessons/001-welcome").
		AssertOK().
		AssertInertia("Lessons/Read").
		AssertTitle("Welcome · Lentera").
		AssertProp("lesson.title", "Welcome").
		AssertProp("lesson.done", false).
		AssertProp("chapter.title", "Getting started").
		AssertProp("chapter.lessons.0.id", "001-welcome").
		AssertProp("chapter.lessons.0.state", "current").
		AssertProp("chapter.lessons.2.state", "upcoming").
		AssertProp("previous", nil).
		AssertProp("next.id", "002-variables-quiz").
		AssertProp("next.title", "Variables quiz").
		AssertProp("videos.0.source", "missing").
		AssertProp("videos.0.src", "").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Where("lesson.html", func(html string) bool {
				return strings.Contains(html, "<h2") &&
					strings.Contains(html, `class="code-block"`) &&
					strings.Contains(html, `src="/media/offline/assets/sample-lamp.svg"`)
			}).Etc()
		})
}

func TestLessonPageShowsDoneAndTheLastLessonHasNoNext(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", "006-local-project"); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&user).Get("/courses/sample-go-basics/lessons/006-local-project").
		AssertOK().
		AssertProp("lesson.done", true).
		AssertProp("chapter.number", 2).
		AssertProp("chapter.lessons.0.state", "upcoming").
		AssertProp("chapter.lessons.2.id", "006-local-project").
		AssertProp("chapter.lessons.2.state", "done").
		AssertProp("previous.id", "005-count-words").
		AssertProp("next", nil)
}

func TestProjectLessonShowsTheCLICommandAndTheLatestCheck(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	lessonURL := "/courses/sample-go-basics/lessons/006-local-project"

	as.Get(lessonURL).
		AssertOK().
		AssertInertia("Lessons/Project").
		AssertProp("lesson.title", "Local project").
		AssertProp("check.command", "lentera check sample-go-basics/006-local-project").
		AssertProp("check.server", "").
		AssertProp("check.steps.0.title", "Say hello").
		AssertProp("check.steps.0.command", "go run . hello").
		AssertProp("check.latest", nil)

	plain, err := models.CreateCLIToken(client.Context(), user.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(plain)
	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: false, Output: "Expected the output to contain \"hello\"."}}}).AssertCreated()
	as.Get(lessonURL).
		AssertProp("check.latest.passed", false).
		AssertProp("check.latest.steps.0.passed", false).
		AssertProp("check.latest.steps.0.output", "Expected the output to contain \"hello\".").
		AssertProp("lesson.done", false)

	api.PostJSON(resultsURL, checkspec.Result{Steps: []checkspec.StepResult{{Title: "Say hello", Passed: true, Output: "$ go run . hello\nhello"}}}).AssertCreated()
	as.Get(lessonURL).
		AssertProp("check.latest.passed", true).
		AssertProp("check.latest.steps.0.passed", true).
		AssertProp("lesson.done", true)

	other := client.Create(factories.User)
	client.ActingAs(&other).Get(lessonURL).AssertInertia("Lessons/Project").AssertProp("check.latest", nil)
}

// Extends the test above with the other check shapes of the sample-checks
// course: http steps, a challenge with CLI checks, manual items. The test
// above uses one lesson of another course with one cli step.
func TestLessonsWithCLIChecksShowTheCheckPanelWhateverTheirKind(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	// http steps use the base URL flag. The step with no title shows its request.
	as.Get("/courses/sample-checks/lessons/003-notes-api").
		AssertInertia("Lessons/Project").
		AssertProp("lesson.needsPass", true).
		AssertProp("check.command", "lentera check sample-checks/003-notes-api --base-url http://localhost:8080").
		AssertProp("check.server", "http://localhost:8080").
		AssertProp("check.steps.0.title", "Log in").
		AssertProp("check.steps.0.command", "POST /api/login").
		AssertProp("check.steps.1.title", "GET /api/notes").
		AssertProp("check.manual.0.kind", "confirm").
		AssertProp("check.manual.0.text", "Did you stop the server?")

	// A challenge lesson with CLI checks and no sandbox test needs the CLI pass.
	as.Get("/courses/sample-checks/lessons/004-shell-greeter").
		AssertInertia("Lessons/Project").
		AssertProp("lesson.needsPass", true).
		AssertProp("check.command", "lentera check sample-checks/004-shell-greeter").
		AssertProp("check.steps.0.command", "sh greet.sh Ada").
		AssertProp("check.manual.0.text", "Run in your terminal: sh greet.sh")

	// A lesson with only manual items shows them with no command, and the
	// learner can mark it as done.
	as.Get("/courses/sample-checks/lessons/005-share-your-repo").
		AssertInertia("Lessons/Project").
		AssertProp("lesson.needsPass", false).
		AssertProp("check.command", "").
		AssertProp("check.steps", []any{}).
		AssertProp("check.manual.0.text", "Paste the link to your public repo:").
		AssertProp("check.manual.1.kind", "interview").
		AssertProp("check.latest", nil)

	as.Get("/courses/sample-checks/lessons/006-read-the-notes").
		AssertInertia("Lessons/Read").
		AssertProp("lesson.needsPass", false)
}

func TestQuizLessonsOpenTheQuizPageWithoutAnswers(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Get("/courses/sample-go-basics/lessons/002-variables-quiz").
		AssertOK().
		AssertInertia("Lessons/Quiz").
		AssertProp("questions.0.question", "Which keyword declares a variable in Go?").
		AssertProp("questions.0.options.1", "let").
		AssertProp("questions.1.question", "What does <u>:=</u> do?").
		AssertPropMissing("questions.0.answerIndex").
		AssertDontSee("answerIndex")

	as.Get("/courses/sample-go-basics/lessons/001-welcome").AssertOK().AssertInertia("Lessons/Read")
}

func TestChallengeLessonsOpenTheEditorWithoutTheSolution(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Result: runner.Result{ExitCode: 1, Output: "--- FAIL: TestSum"}}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	lessonURL := "/courses/sample-go-basics/lessons/004-sum-a-slice"

	as.Get(lessonURL).
		AssertOK().
		AssertInertia("Lessons/Challenge").
		AssertProp("challenge.language", "go").
		AssertProp("challenge.starter.0.name", "main.go").
		AssertProp("challenge.files.0.name", "main.go").
		AssertProp("challenge.tests.0.name", "main_test.go").
		AssertProp("challenge.expectedOutput", nil).
		AssertProp("challenge.latest", nil).
		AssertDontSee("total += n")

	mine := "package main\n\nfunc Sum(nums []int) int { return 1 }\n"
	as.PostJSON("/runs", map[string]any{"course": "sample-go-basics", "lesson": "004-sum-a-slice", "mode": "run",
		"files": []runner.File{{Name: "main.go", Content: mine}}}).AssertAccepted()
	as.Get(lessonURL).
		AssertProp("challenge.files.0.content", mine).
		AssertProp("challenge.latest.outcome", "failed").
		AssertProp("challenge.latest.output", "--- FAIL: TestSum")

	as.Get("/courses/sample-go-basics/lessons/003-print-greeting").
		AssertInertia("Lessons/Challenge").
		AssertProp("challenge.expectedOutput", "Hello, Lentera!\n").
		AssertProp("challenge.tests", []any{})
	// A mixed lesson shows its quiz on the challenge page. A pass completes it.
	as.Get("/courses/sample-go-basics/lessons/005-count-words").
		AssertInertia("Lessons/Challenge").
		AssertProp("challenge.language", "python").
		AssertProp("questions.0.question", "What does str.split() with no argument split on?").
		AssertPropMissing("questions.0.answerIndex")
}

func TestLessonVideoUsesTheMediaFileThenDriveThenMissing(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	svc := services.From(client.Context())
	dir := t.TempDir()
	svc.MediaDir = dir
	svc.VideoMap = filepath.Join(dir, "video-map.json")
	lesson := "/courses/sample-go-basics/lessons/001-welcome"

	as.Get(lesson).
		AssertProp("videos.0.source", "missing").
		AssertProp("videos.0.title", "Sample intro video")

	writeMedia(t, dir, "video-map.json", `{"sample-intro-1920x1080.mp4": "1AbC_dEf-2345678", "bad.mp4": "x\"><script>"}`)
	as.Get(lesson).
		AssertProp("videos.0.source", "drive").
		AssertProp("videos.0.src", "https://drive.google.com/file/d/1AbC_dEf-2345678/preview")

	writeMedia(t, dir, "offline/videos/sample-intro-1920x1080.mp4", "0123456789")
	as.Get(lesson).
		AssertProp("videos.0.source", "file").
		AssertProp("videos.0.src", "/media/offline/videos/sample-intro-1920x1080.mp4")

	// A captured file name can hold a literal "%20". The page finds the file,
	// and the Drive map entry, under that name too.
	as.Get(lesson).AssertProp("videos.1.source", "missing")
	writeMedia(t, dir, "video-map.json", `{"Sample%20outro_1080.mp4": "1OuT_rO-2345678"}`)
	as.Get(lesson).AssertProp("videos.1.source", "drive")
	writeMedia(t, dir, "offline/videos/Sample%20outro_1080.mp4", "0123456789")
	as.Get(lesson).
		AssertProp("videos.1.source", "file").
		AssertProp("videos.1.src", "/media/offline/videos/Sample%2520outro_1080.mp4")
	as.Get("/media/offline/videos/Sample%2520outro_1080.mp4").AssertSee("0123456789")
}

func TestAVideoWithNoFileUsesItsURL(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../fixtures/content")); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).Content = content.New(dir)
	lessonFile := filepath.Join(dir, "courses/sample-go-basics/lessons/001-welcome.json")
	original, err := os.ReadFile(lessonFile)
	if err != nil {
		t.Fatal(err)
	}
	setVideo := func(file, url string) {
		data := strings.Replace(string(original),
			`"file": "offline/videos/sample-intro-1920x1080.mp4",
   "url": null,`, `"file": `+file+`,
   "url": `+url+`,`, 1)
		if data == string(original) {
			t.Fatal("fixture video entry not found")
		}
		if err := os.WriteFile(lessonFile, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lesson := "/courses/sample-go-basics/lessons/001-welcome"

	setVideo("null", `"https://example.com/intro"`)
	client.ActingAs(&user).Get(lesson).
		AssertProp("videos.0.source", "link").
		AssertProp("videos.0.src", "https://example.com/intro")

	setVideo("null", `"javascript:alert(1)"`)
	client.ActingAs(&user).Get(lesson).
		AssertProp("videos.0.source", "missing").
		AssertProp("videos.0.src", "")

	setVideo("null", "null")
	client.ActingAs(&user).Get(lesson).AssertProp("videos.0.source", "missing")
}

func TestABadVideoMapShowsTheVideoAsMissing(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	svc := services.From(client.Context())
	dir := t.TempDir()
	svc.MediaDir = dir
	svc.VideoMap = filepath.Join(dir, "video-map.json")
	writeMedia(t, dir, "video-map.json", `{"sample-intro-1920x1080.mp4": "https://evil.example/x"}`)

	client.ActingAs(&user).Get("/courses/sample-go-basics/lessons/001-welcome").
		AssertOK().
		AssertProp("videos.0.source", "missing")

	writeMedia(t, dir, "video-map.json", `not json`)
	client.ActingAs(&user).Get("/courses/sample-go-basics/lessons/001-welcome").
		AssertOK().
		AssertProp("videos.0.source", "missing")
}
