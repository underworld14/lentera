package runner_test

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"app/content"
	"app/runner"
)

// lesson reads a fixture lesson. The id is a lesson of sample-go-basics, or
// "course/lesson" for another course.
func lesson(t *testing.T, id string) content.Lesson {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	s := content.New(filepath.Join(filepath.Dir(file), "..", "tests", "fixtures", "content"))
	course, id, ok := strings.Cut(id, "/")
	if !ok {
		course, id = "sample-go-basics", course
	}
	l, err := s.Lesson(course, id)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func filesOf(cf []content.File) []runner.File {
	var out []runner.File
	for _, f := range cf {
		out = append(out, runner.File{Name: f.Name, Content: f.Content})
	}
	return out
}

func TestJobForRunsSetupThenTestAndKeepsTheTestFiles(t *testing.T) {
	l := lesson(t, "004-sum-a-slice")
	learner := append(filesOf(l.Challenge.Files.Starter), runner.File{Name: "main_test.go", Content: "package main\n"})

	job, err := runner.JobFor(l.Challenge, learner)
	if err != nil {
		t.Fatal(err)
	}
	if job.Capture {
		t.Error("a test challenge must not capture stdout")
	}
	if !strings.Contains(job.Script, "{\ngo mod init lesson\n} > .lentera/setup.log 2>&1 || { s=$?; cat .lentera/setup.log; exit $s; }\ngo test ./...\n") {
		t.Errorf("script = %q", job.Script)
	}
	if len(job.Files) != 2 || job.Files[1].Content != l.Challenge.Files.Tests[0].Content {
		t.Errorf("the learner copy replaced the test file: %+v", job.Files)
	}
	if job.Network {
		t.Error("a challenge without run.network must not get the network")
	}

	// run.network sends the job to the network sandbox (LEN-071).
	ch := *l.Challenge
	ch.Run.Network = true
	if job, _ := runner.JobFor(&ch, learner); !job.Network {
		t.Error("run.network did not reach the job")
	}
}

func TestPairRunsOnlyNetworkJobsInTheNetworkSandbox(t *testing.T) {
	offline, online := &runner.Fake{}, &runner.Fake{}
	p := &runner.Pair{Offline: offline, Online: online}
	for _, job := range []runner.Job{{Script: "a"}, {Script: "b", Network: true}, {Script: "c"}} {
		if _, err := p.Run(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	if len(offline.Jobs()) != 2 || len(online.Jobs()) != 1 || online.Jobs()[0].Script != "b" {
		t.Errorf("offline %+v, online %+v", offline.Jobs(), online.Jobs())
	}
	if _, err := (&runner.Pair{Offline: offline}).Run(context.Background(), runner.Job{Network: true}); err != runner.ErrNoNetwork {
		t.Errorf("no network sandbox: err = %v", err)
	}
	if err := p.Restart(context.Background()); err != nil || offline.Restarts != 1 {
		t.Errorf("restart: %v, offline restarts %d", err, offline.Restarts)
	}
}

func TestJobForCapturesTheExpectedCommand(t *testing.T) {
	l := lesson(t, "003-print-greeting")
	job, err := runner.JobFor(l.Challenge, filesOf(l.Challenge.Files.Solution))
	if err != nil {
		t.Fatal(err)
	}
	if !job.Capture || !strings.HasSuffix(job.Script, "go run . > .lentera/stdout\n") {
		t.Errorf("job = %+v", job)
	}

	// A weak test also passes for the starter code, so the expected command
	// runs after the test and its output must match too.
	weak := lesson(t, "sample-checks/001-print-total")
	job, err = runner.JobFor(weak.Challenge, filesOf(weak.Challenge.Files.Starter))
	if err != nil {
		t.Fatal(err)
	}
	if !job.Capture || !strings.HasSuffix(job.Script, "go test ./...\ngo run . > .lentera/stdout\n") {
		t.Errorf("weak test job = %+v", job)
	}
	if v := runner.VerdictOf(weak.Challenge, job, runner.Result{Stdout: "\n"}); v.Outcome != runner.WrongOutput || v.Expected != "Total: 6\n" {
		t.Errorf("weak test with the starter output = %+v", v)
	}
	if v := runner.VerdictOf(weak.Challenge, job, runner.Result{Stdout: "Total: 6\n"}); !v.Pass() {
		t.Errorf("weak test with the right output = %+v", v)
	}

	// A weak test with no expected output keeps the test only.
	noOutput := *weak.Challenge
	noOutput.ExpectedOutput = nil
	if job, _ := runner.JobFor(&noOutput, nil); job.Capture {
		t.Errorf("a weak test with no expected output captured stdout: %q", job.Script)
	}
}

func TestJobForCopiesHelpersByBaseName(t *testing.T) {
	ch := &content.Challenge{Run: content.Run{
		Test:    []string{"node unit_test.js"},
		Helpers: []content.Helper{{Name: "unit_test.js", Path: "/Users/owner/course/unit_test.js"}},
	}}
	job, err := runner.JobFor(ch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(job.Script, "cp '/opt/lentera/helpers/unit_test.js' 'unit_test.js'\n") {
		t.Errorf("script = %q", job.Script)
	}
}

func TestJobForRefusesBadNamesAndChallengesWithoutACheck(t *testing.T) {
	l := lesson(t, "004-sum-a-slice")
	for _, name := range []string{"../x.go", "/etc/passwd", ".lentera/stdout", "a/../../b"} {
		if _, err := runner.JobFor(l.Challenge, []runner.File{{Name: name}}); err == nil {
			t.Errorf("JobFor accepted %q", name)
		}
	}
	v, err := runner.Check(context.Background(), &runner.Fake{}, &content.Challenge{}, nil)
	if err != nil || v.Outcome != runner.NoCheck {
		t.Errorf("verdict = %+v, %v", v, err)
	}
}

func TestVerdictOfReadsTheResult(t *testing.T) {
	l := lesson(t, "003-print-greeting")
	job, _ := runner.JobFor(l.Challenge, nil)
	cases := []struct {
		res  runner.Result
		want runner.Outcome
	}{
		{runner.Result{Stdout: "Hello, Lentera!  \r\n"}, runner.Passed},
		{runner.Result{Stdout: "Hello\n"}, runner.WrongOutput},
		{runner.Result{ExitCode: 1}, runner.Failed},
		{runner.Result{ExitCode: 137}, runner.MemoryLimit},
		{runner.Result{ExitCode: 137, TimedOut: true}, runner.TimedOut},
		{runner.Result{ExitCode: 134, Output: "FATAL ERROR: Reached heap limit Allocation failed - JavaScript heap out of memory"}, runner.MemoryLimit},
	}
	for _, c := range cases {
		if got := runner.VerdictOf(l.Challenge, job, c.res); got.Outcome != c.want {
			t.Errorf("VerdictOf(%+v) = %s, want %s", c.res, got.Outcome, c.want)
		}
	}
}

// New test: VerifyCourse is the loop over a course; the JobFor tests above
// cover one job each, not which lessons the loop runs.
func TestVerifyCourseRunsEachReferenceSolution(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	store := content.New(filepath.Join(filepath.Dir(file), "..", "tests", "fixtures", "content"))
	sb := &runner.Fake{Result: runner.Result{ExitCode: 0}}
	var got []runner.Reference
	err := runner.VerifyCourse(context.Background(), sb, store, "sample-go-basics", func(r runner.Reference) { got = append(got, r) })
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || len(sb.Jobs()) != len(got) {
		t.Fatalf("references = %d, jobs = %d", len(got), len(sb.Jobs()))
	}
	for _, r := range got {
		l := lesson(t, r.Lesson)
		if !runner.Checkable(l.Challenge) || len(l.Challenge.Files.Solution) == 0 {
			t.Errorf("%s ran but has no check or no solution", r.Lesson)
		}
		// The fake prints nothing, so only an output check can fail.
		if !r.Pass() && r.Verdict.Outcome != runner.WrongOutput {
			t.Errorf("%s = %+v", r.Lesson, r.Verdict)
		}
	}
	if err := runner.VerifyCourse(context.Background(), sb, store, "no-such-course", func(runner.Reference) {}); err == nil {
		t.Error("an unknown course gave no error")
	}

	// VerifyStarters runs the same lessons with the starter files only.
	starters := &runner.Fake{Result: runner.Result{ExitCode: 1}}
	var weak []runner.Reference
	if err := runner.VerifyStarters(context.Background(), starters, store, "sample-go-basics", func(r runner.Reference) { weak = append(weak, r) }); err != nil {
		t.Fatal(err)
	}
	if len(weak) != len(got) {
		t.Fatalf("starters = %d, references = %d", len(weak), len(got))
	}
	for i, job := range starters.Jobs() {
		l := lesson(t, weak[i].Lesson)
		for _, f := range job.Files {
			for _, s := range l.Challenge.Files.Solution {
				if f.Name == s.Name && f.Content == s.Content && !hasFile(l.Challenge.Files.Starter, s) {
					t.Errorf("%s: the starter run has the solution file %s", weak[i].Lesson, f.Name)
				}
			}
		}
	}
}

func hasFile(list []content.File, f content.File) bool {
	for _, x := range list {
		if x.Name == f.Name && x.Content == f.Content {
			return true
		}
	}
	return false
}
