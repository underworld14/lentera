package runner

import (
	"context"
	"errors"
	"path"
	"strings"

	"app/content"
)

// HelpersDir is the folder of the course helper files in the image.
const HelpersDir = "/opt/lentera/helpers"

// Outcome is the result kind of a check.
type Outcome string

const (
	Passed      Outcome = "passed"
	Failed      Outcome = "failed"
	WrongOutput Outcome = "wrong_output"
	TimedOut    Outcome = "time_limit"
	MemoryLimit Outcome = "memory_limit"
	NoCheck     Outcome = "no_check"
)

// Verdict is the result of Check.
type Verdict struct {
	Outcome  Outcome `json:"outcome"`
	Output   string  `json:"output"`
	Cut      bool    `json:"cut"`
	ExitCode int     `json:"exitCode"`
	// Expected and Got are set for WrongOutput.
	Expected string `json:"expected,omitempty"`
	Got      string `json:"got,omitempty"`
}

// Pass tells that the learner code passed.
func (v Verdict) Pass() bool { return v.Outcome == Passed }

// ErrNoCheck tells that a challenge has no test and no expected output.
var ErrNoCheck = errors.New("runner: the challenge has no test and no expected output")

// Checkable tells if Check can check the challenge.
func Checkable(ch *content.Challenge) bool {
	if ch == nil {
		return false
	}
	return len(ch.Run.Test) > 0 || expectedMode(ch)
}

func expectedMode(ch *content.Challenge) bool {
	return len(ch.Run.Test) == 0 && hasExpected(ch)
}

// comparesOutput tells that the check compares the stdout of the expected
// command. A weak test also passes for the starter code, so the check of a
// weak test also compares the output when the challenge has one.
func comparesOutput(ch *content.Challenge) bool {
	return expectedMode(ch) || (ch.WeakTest && hasExpected(ch))
}

func hasExpected(ch *content.Challenge) bool {
	return ch.ExpectedOutput != nil && ch.ExpectedCommand != nil && *ch.ExpectedCommand != ""
}

// JobFor makes the job that checks the learner files against the challenge:
// the learner files and the test files go in a fresh folder, then setup,
// typecheck and test run. When the challenge has no test command, or its test
// is weak, the expected command runs after the tests and its stdout is
// captured.
func JobFor(ch *content.Challenge, files []File) (Job, error) {
	if !Checkable(ch) {
		return Job{}, ErrNoCheck
	}
	var all []File
	seen := map[string]int{}
	put := func(f File) {
		if i, ok := seen[f.Name]; ok {
			all[i] = f
			return
		}
		seen[f.Name] = len(all)
		all = append(all, f)
	}
	for _, f := range files {
		put(f)
	}
	// The test files are read-only: the learner copy cannot replace them.
	for _, t := range ch.Files.Tests {
		put(File{Name: t.Name, Content: t.Content})
	}
	for _, f := range all {
		if err := ValidName(f.Name); err != nil {
			return Job{}, err
		}
	}

	var script strings.Builder
	script.WriteString("set -e\nexec 2>&1\n")
	for _, h := range ch.Run.Helpers {
		if err := ValidName(h.Name); err != nil {
			return Job{}, err
		}
		// The helper path in the content is a path of the owner's machine.
		// The image keeps the helper under its base name.
		script.WriteString("cp " + quote(HelpersDir+"/"+path.Base(strings.ReplaceAll(h.Path, "\\", "/"))) + " " + quote(h.Name) + "\n")
	}
	// The setup output (for example of go mod init) is not about the
	// learner code. It shows only when the setup fails.
	for _, c := range ch.Run.Setup {
		script.WriteString("{\n" + c + "\n} > .lentera/setup.log 2>&1 || { s=$?; cat .lentera/setup.log; exit $s; }\n")
	}
	for _, step := range [][]string{ch.Run.Typecheck, ch.Run.Test} {
		for _, c := range step {
			script.WriteString(c + "\n")
		}
	}
	job := Job{Files: all, Network: ch.Run.Network}
	if comparesOutput(ch) {
		script.WriteString(*ch.ExpectedCommand + " > .lentera/stdout\n")
		job.Capture = true
	}
	job.Script = script.String()
	return job, nil
}

// Check runs the learner files against the challenge in the sandbox.
func Check(ctx context.Context, sb Sandbox, ch *content.Challenge, files []File) (Verdict, error) {
	job, err := JobFor(ch, files)
	if errors.Is(err, ErrNoCheck) {
		return Verdict{Outcome: NoCheck}, nil
	}
	if err != nil {
		return Verdict{}, err
	}
	res, err := sb.Run(ctx, job)
	if err != nil {
		return Verdict{}, err
	}
	return VerdictOf(ch, job, res), nil
}

// VerdictOf reads the run result.
func VerdictOf(ch *content.Challenge, job Job, res Result) Verdict {
	v := Verdict{Output: res.Output, Cut: res.Cut, ExitCode: res.ExitCode}
	switch {
	case res.TimedOut:
		v.Outcome = TimedOut
	case res.Killed() || outOfMemory(res):
		v.Outcome = MemoryLimit
	case res.ExitCode != 0:
		v.Outcome = Failed
	case job.Capture:
		v.Output = res.Output + res.Stdout
		if SameOutput(res.Stdout, *ch.ExpectedOutput) {
			v.Outcome = Passed
		} else {
			v.Outcome = WrongOutput
			v.Expected = *ch.ExpectedOutput
			v.Got = res.Stdout
		}
	default:
		v.Outcome = Passed
	}
	return v
}

// outOfMemory tells a run that stopped at its own heap limit before the
// container limit. V8 sizes its heap from the container memory and aborts
// with this message. A larger V8 heap makes the garbage collector so slow near
// the container limit that the run hits the time limit first.
func outOfMemory(res Result) bool {
	return res.ExitCode != 0 && strings.Contains(res.Output, "JavaScript heap out of memory")
}

// SameOutput compares program output. Line ends and trailing space at the
// end of each line and of the text do not count.
func SameOutput(got, want string) bool {
	return normalize(got) == normalize(want)
}

func normalize(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// quote makes a single-quoted shell word.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
