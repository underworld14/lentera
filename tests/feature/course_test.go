package feature_test

import (
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// New test file: the course page is new and no existing test covers it.
func TestCoursePageNeedsLoginAndAKnownCourse(t *testing.T) {
	client := tests.New(t)
	client.Get("/courses/sample-go-basics").AssertRedirectToRoute("login")

	user := client.Create(factories.User)
	client.ActingAs(&user).Get("/courses/missing").AssertNotFound()
}

func TestCoursePageStartsAtTheFirstLesson(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/courses/sample-go-basics").
		AssertOK().
		AssertInertia("Courses/Show").
		AssertTitle("Sample Go Basics · Lentera").
		AssertProp("course.title", "Sample Go Basics").
		AssertProp("total", 6).
		AssertProp("done", 0).
		AssertProp("current.id", "001-welcome").
		AssertProp("chapters.0.state", "current").
		AssertProp("chapters.0.lessons.0.number", "001").
		AssertProp("chapters.0.lessons.0.title", "Welcome").
		AssertProp("chapters.0.lessons.0.kind", "reading").
		AssertProp("chapters.0.lessons.0.state", "current").
		AssertProp("chapters.0.lessons.1.state", "upcoming").
		AssertProp("chapters.1.state", "upcoming")
}

func TestCoursePageShowsDoneCurrentAndUpcomingStates(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	for _, id := range []string{"001-welcome", "002-variables-quiz", "003-print-greeting", "006-local-project"} {
		if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&user).Get("/courses/sample-go-basics").
		AssertOK().
		AssertProp("done", 4).
		AssertProp("current.id", "004-sum-a-slice").
		AssertProp("chapters.0.state", "done").
		AssertProp("chapters.0.done", 3).
		AssertProp("chapters.1.state", "current").
		AssertProp("chapters.1.lessons.0.state", "current").
		AssertProp("chapters.1.lessons.1.state", "upcoming").
		AssertProp("chapters.1.lessons.2.state", "done")
}

func TestCoursePageHasNoCurrentLessonWhenAllAreDone(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	for _, id := range []string{"001-welcome", "002-variables-quiz", "003-print-greeting", "004-sum-a-slice", "005-count-words", "006-local-project"} {
		if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&user).Get("/courses/sample-go-basics").
		AssertOK().
		AssertProp("done", 6).
		AssertProp("current", nil).
		AssertProp("chapters.1.state", "done")
}

func TestPathPageShowsTheCoursesAndTheLessonToContinue(t *testing.T) {
	client := tests.New(t)
	client.Get("/paths/sample-path").AssertRedirectToRoute("login")

	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	as.Get("/paths/missing").AssertNotFound()
	as.Get("/paths/sample-path").
		AssertOK().
		AssertInertia("Paths/Show").
		AssertTitle("Sample path · Lentera").
		AssertProp("path.title", "Sample path").
		AssertProp("path.percent", 0).
		AssertProp("path.courses.0.title", "Sample Go Basics").
		AssertProp("path.courses.0.state", "current").
		AssertProp("next.id", "001-welcome").
		AssertProp("next.number", "001")

	for _, id := range []string{"001-welcome", "002-variables-quiz", "003-print-greeting", "004-sum-a-slice", "005-count-words", "006-local-project"} {
		if _, err := models.CompleteLesson(client.Context(), user.ID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
	}
	as.Get("/paths/sample-path").
		AssertOK().
		AssertProp("path.percent", 100).
		AssertProp("path.doneCourses", 1).
		AssertProp("path.courses.0.state", "done").
		AssertProp("next", nil)
}
