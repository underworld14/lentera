package content_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"app/content"
	"lentera/checkspec"
)

func fixture(t *testing.T) *content.Store {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return content.New(filepath.Join(filepath.Dir(file), "..", "tests", "fixtures", "content"))
}

func TestCatalogCourseAndLessonsLoad(t *testing.T) {
	s := fixture(t)

	catalog, err := s.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Courses) != 2 || catalog.Courses[1].Slug != "sample-checks" || catalog.Courses[0].Slug != "sample-go-basics" || catalog.Courses[0].LessonCount != 6 {
		t.Fatalf("catalog courses = %+v", catalog.Courses)
	}
	if len(catalog.Paths) != 2 || catalog.Paths[0].Courses[0] != "sample-go-basics" || catalog.Paths[1].Courses[0] != "sample-go-basics" {
		t.Errorf("catalog paths = %+v", catalog.Paths)
	}

	course, err := s.Course("sample-go-basics")
	if err != nil {
		t.Fatal(err)
	}
	if len(course.Chapters) != 2 || course.Source != nil {
		t.Errorf("course = %+v", course)
	}
	ids := course.LessonIDs()
	if len(ids) != 6 || ids[0] != "001-welcome" || ids[5] != "006-local-project" {
		t.Errorf("lesson ids = %v", ids)
	}

	reading, err := s.Lesson("sample-go-basics", "001-welcome")
	if err != nil {
		t.Fatal(err)
	}
	if reading.Kind != content.KindReading || reading.Challenge != nil || len(reading.Videos) != 2 || reading.Videos[0].URL != nil {
		t.Errorf("reading lesson = %+v", reading)
	}
	if strings.HasPrefix(reading.Content, "# ") {
		t.Error("content keeps the first heading")
	}

	quiz, err := s.Lesson("sample-go-basics", "002-variables-quiz")
	if err != nil {
		t.Fatal(err)
	}
	if quiz.Kind != content.KindQuiz || len(quiz.Quiz) != 2 {
		t.Errorf("quiz lesson = %+v", quiz)
	}

	challenge, err := s.Lesson("sample-go-basics", "004-sum-a-slice")
	if err != nil {
		t.Fatal(err)
	}
	c := challenge.Challenge
	if c == nil || c.Language != "go" || len(c.Files.Starter) != 1 || len(c.Files.Tests) != 1 || len(c.Run.Test) != 1 {
		t.Errorf("challenge = %+v", c)
	}

	project, err := s.Lesson("sample-go-basics", "006-local-project")
	if err != nil {
		t.Fatal(err)
	}
	if project.Kind != content.KindProject || project.Challenge == nil || project.Challenge.CLIChecks == nil {
		t.Errorf("project lesson = %+v", project)
	}

	if challenge.Challenge.ReferenceMissing() || project.Challenge.ReferenceMissing() {
		t.Error("a challenge with a reference or a project shows reference missing")
	}
	for _, id := range []string{"001-print-total", "002-parse-config"} {
		l, err := s.Lesson("sample-checks", id)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := l.Challenge.ReferenceMissing(), id == "002-parse-config"; got != want {
			t.Errorf("%s ReferenceMissing = %v, want %v", id, got, want)
		}
	}

	search, err := s.Search()
	if err != nil {
		t.Fatal(err)
	}
	if len(search) != 8 || search[0].LessonID != "001-welcome" {
		t.Errorf("search = %+v", search)
	}

	checks, err := s.CLIChecks("sample-go-basics")
	if err != nil {
		t.Fatal(err)
	}
	if len(checks.Lessons) != 1 || len(checks.Lessons[0].Steps) != 1 {
		t.Fatalf("cli checks = %+v", checks)
	}
	step := checks.Lessons[0].Steps[0]
	if step.Kind != checkspec.KindCLI || step.Command != "go run . hello" || step.Expect.ExitCode == nil || *step.Expect.ExitCode != 0 {
		t.Errorf("step = %+v", step)
	}
	if len(step.Expect.StdoutContainsAll) != 1 || step.Expect.StdoutContainsAll[0] != "hello" {
		t.Errorf("expect = %+v", step.Expect)
	}
}

func TestCheckReadsTheWholeFixtureWithNoErrors(t *testing.T) {
	report, err := fixture(t).Check()
	if err != nil {
		t.Fatal(err)
	}
	if report.Courses != 2 || report.Lessons != 12 || len(report.Errors) != 0 {
		t.Errorf("report = %+v", report)
	}
	// With no sandbox, only the CLI checks can pass a lesson.
	if g := report.Grades; g[content.CanPass] != 3 || g[content.ManualOnly] != 1 || g[content.NoCheck] != 6 {
		t.Errorf("grades without a sandbox = %v", g)
	}
	sandbox := func(c *content.Challenge) bool { return len(c.Run.Test) > 0 || c.ExpectedOutput != nil }
	report, err = fixture(t).CheckWith(sandbox)
	if err != nil {
		t.Fatal(err)
	}
	// sample-checks/002 has a test, but it has no reference solution.
	if g := report.Grades; g[content.CanPass] != 7 || g[content.ManualOnly] != 1 || g[content.NoCheck] != 2 {
		t.Errorf("grades with a sandbox = %v", g)
	}
}

func TestGradeOfLessonsWithCLIChecks(t *testing.T) {
	s := fixture(t)
	tests := map[string]content.Grade{
		"003-notes-api":       content.CanPass,    // http steps and a manual item
		"004-shell-greeter":   content.CanPass,    // a challenge with CLI checks and no sandbox test
		"005-share-your-repo": content.ManualOnly, // repo and interview steps
		"006-read-the-notes":  content.NoCheck,
	}
	for id, want := range tests {
		lesson, err := s.Lesson("sample-checks", id)
		if err != nil {
			t.Fatal(err)
		}
		checks, err := s.LessonChecks("sample-checks", id)
		if err != nil {
			t.Fatal(err)
		}
		if got := content.GradeOf(lesson.Challenge, checks, false); got != want {
			t.Errorf("%s: grade = %q, want %q", id, got, want)
		}
	}
	if checks, err := s.LessonChecks("sample-checks", "001-print-total"); err != nil || checks != nil {
		t.Errorf("a lesson with no entry: %+v, %v", checks, err)
	}
	if checks, err := s.LessonChecks("sample-go-basics", "001-welcome"); err != nil || checks != nil {
		t.Errorf("a course with no entry for the lesson: %+v, %v", checks, err)
	}
}

func TestCheckReportsABadSearchIndexAndBadCLIChecks(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../tests/fixtures/content")); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index/search.json", `[{"courseSlug":"sample-go-basics","lessonId":"999-gone","title":"Gone"}]`)
	write("cli-checks/sample-go-basics.json", `{"course":"sample-go-basics","lessons":[{"lessonId":"998-gone"}]}`)

	report, err := content.New(dir).Check()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(report.Errors, "\n")
	for _, want := range []string{"index/search.json: lesson sample-go-basics/999-gone", "cli-checks/sample-go-basics.json: lesson 998-gone"} {
		if !strings.Contains(got, want) {
			t.Errorf("errors = %q, want %q", got, want)
		}
	}

	write("index/search.json", `not json`)
	report, _ = content.New(dir).Check()
	if !strings.Contains(strings.Join(report.Errors, "\n"), "parse index/search.json") {
		t.Errorf("bad JSON: errors = %q", report.Errors)
	}
}

func TestMissingCourseAndLessonAreNotFound(t *testing.T) {
	s := fixture(t)
	for name, err := range map[string]error{
		"course":    func() error { _, err := s.Course("no-such-course"); return err }(),
		"lesson":    func() error { _, err := s.Lesson("sample-go-basics", "999-none"); return err }(),
		"traversal": func() error { _, err := s.Lesson("..", "catalog"); return err }(),
		"slash":     func() error { _, err := s.Course("sample-go-basics/lessons"); return err }(),
	} {
		if !errors.Is(err, content.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
}

func TestMissingContentDirGivesAClearError(t *testing.T) {
	_, err := content.New("").Catalog()
	if err == nil || !strings.Contains(err.Error(), "CONTENT_DIR is not set") {
		t.Errorf("empty dir: err = %v", err)
	}

	missing := filepath.Join(t.TempDir(), "lms-data")
	_, err = content.New(missing).Catalog()
	if err == nil || !strings.Contains(err.Error(), "CONTENT_DIR") || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing dir: err = %v", err)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = content.New(file).Catalog()
	if err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("file: err = %v", err)
	}
}

func TestMediaPathDecodesPercentEncoding(t *testing.T) {
	for raw, want := range map[string]string{
		"offline/assets/sample-lamp.svg":             "offline/assets/sample-lamp.svg",
		"offline/assets/course_files/my%20notes.txt": "offline/assets/course_files/my notes.txt",
		"./offline/videos/ports%2B1-1920x1080.mp4":   "offline/videos/ports+1-1920x1080.mp4",
		"offline/assets/caf%C3%A9.png":               "offline/assets/café.png",
	} {
		got, err := content.MediaPath(raw)
		if err != nil || got != want {
			t.Errorf("MediaPath(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "/etc/passwd", "../secret", "offline/%2E%2E/%2E%2E/x", "offline/%zz", `offline\a.png`, "offline/../../x"} {
		if got, err := content.MediaPath(raw); err == nil {
			t.Errorf("MediaPath(%q) = %q, want an error", raw, got)
		}
	}
}
