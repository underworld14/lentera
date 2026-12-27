package feature_test

import (
	"testing"

	"app/database/factories"
	"app/tests"
)

// New test file: the search endpoint is new and no existing test covers it.
func TestSearchNeedsLogin(t *testing.T) {
	client := tests.New(t)
	client.Get("/search?q=welcome").AssertUnauthorized()
}

func TestSearchFindsLessonsAndCourses(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Get("/search?q=").
		AssertOK().
		AssertJSON(map[string]any{"lessons": []any{}, "courses": []any{}})

	as.Get("/search?q=COUNT%20wo").
		AssertOK().
		AssertJSONPath("lessons.0.id", "005-count-words").
		AssertJSONPath("lessons.0.number", "005").
		AssertJSONPath("lessons.0.courseSlug", "sample-go-basics").
		AssertJSONPath("lessons.0.courseTitle", "Sample Go Basics").
		AssertJSONPath("lessons.0.chapterTitle", "Loops").
		AssertJSONPath("lessons.0.kind", "mixed").
		AssertJSONCount("lessons", 1).
		AssertJSONCount("courses", 0)

	as.Get("/search?q=sample%20basics").
		AssertOK().
		AssertJSONPath("courses.0.slug", "sample-go-basics").
		AssertJSONPath("courses.0.lessons", 6).
		AssertJSONCount("lessons", 6)

	as.Get("/search?q=nothing%20like%20this").
		AssertOK().
		AssertJSONCount("lessons", 0).
		AssertJSONCount("courses", 0)
}

func TestSearchPutsTitleMatchesFirst(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	// "a" starts a title word in 003 and 004 of the first course and in 001
	// and 002 of sample-checks, is inside the title of 002 and 006, and is
	// only in the chapter or course title of 001 and 005.
	client.ActingAs(&user).Get("/search?q=a").
		AssertOK().
		AssertJSONPath("lessons.0.id", "003-print-greeting").
		AssertJSONPath("lessons.1.id", "004-sum-a-slice").
		AssertJSONPath("lessons.2.id", "001-print-total").
		AssertJSONPath("lessons.3.id", "002-parse-config").
		AssertJSONPath("lessons.4.id", "002-variables-quiz").
		AssertJSONPath("lessons.5.id", "006-local-project").
		AssertJSONPath("lessons.6.id", "001-welcome").
		AssertJSONPath("lessons.7.id", "005-count-words")
}
