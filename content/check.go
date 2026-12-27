package content

import (
	"errors"
	"fmt"
	"slices"

	"lentera/checkspec"
)

// Report is the result of Check.
type Report struct {
	Courses int
	Lessons int
	Errors  []string
	// Grades counts the lessons that have a challenge or CLI checks, by how
	// the learner completes them.
	Grades map[Grade]int
}

// Check reads the catalog, every course, every lesson, the search index and
// the CLI checks. It collects each
// problem and does not stop at the first one. The error is not nil only when
// the catalog cannot be read.
func (s *Store) Check() (Report, error) {
	return s.CheckWith(nil)
}

// CheckWith is Check with a test for the sandbox: it tells if the sandbox
// can check a challenge (runner.Checkable). A nil test means that it cannot.
// The content package cannot import the runner, so the caller gives it.
func (s *Store) CheckWith(sandbox func(*Challenge) bool) (Report, error) {
	r := Report{Grades: map[Grade]int{}}
	catalog, err := s.Catalog()
	if err != nil {
		return r, err
	}
	fail := func(format string, args ...any) { r.Errors = append(r.Errors, fmt.Sprintf(format, args...)) }

	lessonIDs := map[string][]string{}
	cliChecks := map[string]CLIChecks{}
	for _, summary := range catalog.Courses {
		course, err := s.Course(summary.Slug)
		if err != nil {
			fail("%v", err)
			continue
		}
		r.Courses++
		ids := course.LessonIDs()
		lessonIDs[summary.Slug] = ids
		if len(ids) != summary.LessonCount {
			fail("course %s: catalog lessonCount is %d, course.json has %d lessons", summary.Slug, summary.LessonCount, len(ids))
		}

		// Only courses with project lessons have a CLI checks file.
		checks, err := s.CLIChecks(summary.Slug)
		if err != nil && !errors.Is(err, ErrNotFound) {
			fail("%v", err)
		}
		cliChecks[summary.Slug] = checks
		cliByLesson := map[string]*checkspec.Lesson{}
		for i := range checks.Lessons {
			cliByLesson[checks.Lessons[i].LessonID] = &checks.Lessons[i]
		}

		for _, id := range ids {
			lesson, err := s.Lesson(summary.Slug, id)
			if err != nil {
				fail("%v", err)
				continue
			}
			r.Lessons++
			if lesson.ID != id || lesson.Course != summary.Slug {
				fail("lesson %s/%s: file has id %q and course %q", summary.Slug, id, lesson.ID, lesson.Course)
			}
			for _, v := range lesson.Videos {
				if v.File == nil {
					continue
				}
				if _, err := MediaPath(*v.File); err != nil {
					fail("lesson %s/%s: %v", summary.Slug, id, err)
				}
			}
			if cli := cliByLesson[id]; cli != nil || lesson.Challenge != nil {
				r.Grades[GradeOf(lesson.Challenge, cli, sandbox != nil && sandbox(lesson.Challenge))]++
			}
			for i, q := range lesson.Quiz {
				if q.AnswerIndex < 0 || q.AnswerIndex >= len(q.Options) {
					fail("lesson %s/%s: quiz %d answerIndex %d is outside %d options", summary.Slug, id, i+1, q.AnswerIndex, len(q.Options))
				}
			}
		}
	}

	known := func(slug, id string) bool { return slices.Contains(lessonIDs[slug], id) }

	// The course page and search need the index, so a bad index is an error.
	entries, err := s.Search()
	if err != nil {
		fail("%v", err)
	}
	for _, e := range entries {
		if !known(e.CourseSlug, e.LessonID) {
			fail("index/search.json: lesson %s/%s is not in a course.json", e.CourseSlug, e.LessonID)
		}
	}

	for slug, checks := range cliChecks {
		for _, l := range checks.Lessons {
			if !known(slug, l.LessonID) {
				fail("cli-checks/%s.json: lesson %s is not in course.json", slug, l.LessonID)
			}
		}
	}
	return r, nil
}
