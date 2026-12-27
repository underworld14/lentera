package runner

import (
	"errors"
	"strings"
)

// ErrNoFormatter tells that a language has no formatter in the image.
var ErrNoFormatter = errors.New("runner: no formatter for this language")

// formatters are the format commands of the runner image. Each reads the
// file and writes the formatted code to .lentera/stdout.
var formatters = map[string]struct{ file, command string }{
	"go":         {"main.go", "gofmt main.go"},
	"python":     {"main.py", "ruff format --quiet --no-cache - < main.py"},
	"javascript": {"main.js", "prettier --stdin-filepath main.js < main.js"},
	"typescript": {"main.ts", "prettier --stdin-filepath main.ts < main.ts"},
}

// FormatJob makes a job that formats one file of code. Result.Stdout is the
// formatted code when the exit code is 0.
func FormatJob(language, code string) (Job, error) {
	f, ok := formatters[strings.ToLower(language)]
	if !ok {
		return Job{}, ErrNoFormatter
	}
	return Job{
		Files:   []File{{Name: f.file, Content: code}},
		Script:  "exec 2>&1\n" + f.command + " > .lentera/stdout\n",
		Capture: true,
	}, nil
}

// CanFormat tells if a language has a formatter.
func CanFormat(language string) bool {
	_, ok := formatters[strings.ToLower(language)]
	return ok
}
