package practice

import (
	"context"
	"regexp"

	"app/content"
	"app/runner"
)

// testsRan finds the line that shows that the generated tests ran and
// failed, not that the test file did not build.
var testsRan = map[string]*regexp.Regexp{
	"go":         regexp.MustCompile(`(?m)^\s*--- FAIL: `),
	"python":     regexp.MustCompile(`(?m)^\d+ failed(, \d+ passed)? in `),
	"typescript": regexp.MustCompile(`(?m)^\d+ of \d+ cases pass$`),
}

// Verify checks one generated language of an imported problem in the
// sandbox. The canonical data has no reference solution, so the check is:
// the test file builds and runs, and the empty starter fails it. A starter
// that passes shows weak tests.
func Verify(ctx context.Context, sb runner.Sandbox, ch content.Challenge) (bool, string, error) {
	verdict, err := runner.Check(ctx, sb, &ch, starterFiles(ch))
	if err != nil {
		return false, "", err
	}
	switch {
	case verdict.Pass():
		return false, "the empty starter passes the tests", nil
	case verdict.Outcome != runner.Failed:
		return false, "the starter run ended with " + string(verdict.Outcome), nil
	case !testsRan[ch.Language].MatchString(verdict.Output):
		return false, "the tests did not run: " + firstLines(verdict.Output, 5), nil
	}
	return true, "", nil
}

func starterFiles(ch content.Challenge) []runner.File {
	files := make([]runner.File, len(ch.Files.Starter))
	for i, f := range ch.Files.Starter {
		files[i] = runner.File{Name: f.Name, Content: f.Content}
	}
	return files
}

func firstLines(s string, n int) string {
	for i, r := range s {
		if r == '\n' {
			n--
			if n == 0 {
				return s[:i]
			}
		}
	}
	return s
}
