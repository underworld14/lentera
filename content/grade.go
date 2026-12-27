package content

import (
	"errors"

	"lentera/checkspec"
)

// Grade tells how a lesson with a challenge or CLI checks can be completed.
type Grade string

const (
	// CanPass: a check can pass the lesson, and the learner must pass it.
	// This is a CLI check with a runnable step, or a sandbox check.
	CanPass Grade = "can pass"
	// ManualOnly: the lesson has only manual items. The learner ticks them
	// and marks the lesson as done.
	ManualOnly Grade = "manual only"
	// NoCheck: no check of any kind can pass the lesson. The learner marks
	// it as done.
	NoCheck Grade = "no check"
)

// GradeOf tells how a lesson is completed. cli holds the CLI checks of the
// lesson, or is nil. sandbox tells that the sandbox can check the challenge
// (runner.Checkable). A challenge whose reference is missing has no sandbox
// check. The lesson needs a pass only when the grade is CanPass.
func GradeOf(ch *Challenge, cli *checkspec.Lesson, sandbox bool) Grade {
	switch {
	case cli != nil && len(cli.RunnableSteps()) > 0:
		return CanPass
	case ch != nil && sandbox && !ch.ReferenceMissing():
		return CanPass
	case cli != nil && len(cli.ManualSteps()) > 0:
		return ManualOnly
	}
	return NoCheck
}

// LessonChecks returns the CLI checks of one lesson, or nil when the course
// has no checks file or the file has no entry for the lesson.
func (s *Store) LessonChecks(courseSlug, lessonID string) (*checkspec.Lesson, error) {
	checks, err := s.CLIChecks(courseSlug)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for i := range checks.Lessons {
		if checks.Lessons[i].LessonID == lessonID {
			return &checks.Lessons[i], nil
		}
	}
	return nil, nil
}
