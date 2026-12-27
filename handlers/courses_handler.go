package handlers

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/services"
)

// Progress states of a chapter or a lesson on the course page. An upcoming
// lesson is not locked: the learner can open it.
const (
	stateDone     = "done"
	stateCurrent  = "current"
	stateUpcoming = "upcoming"
)

type CoursesHandler struct{}

func NewCoursesHandler() *CoursesHandler {
	return &CoursesHandler{}
}

type courseLesson struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	State  string `json:"state"`
}

type courseChapter struct {
	Number  int            `json:"number"`
	Title   string         `json:"title"`
	State   string         `json:"state"`
	Done    int            `json:"done"`
	Lessons []courseLesson `json:"lessons"`
}

// Show shows the chapters and lessons of a course with the progress of the
// current user.
func (h *CoursesHandler) Show(r *web.Request) *web.Response {
	store := services.From(r).Content
	course, err := store.Course(r.PathValue("course"))
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	entries, err := store.Search()
	if err != nil {
		return web.Fail(err)
	}
	done, err := models.CompletedLessons(r, models.CurrentUser(r).ID, course.Slug)
	if err != nil {
		return web.Fail(err)
	}

	chapters, current := courseOutline(course, entries, done)
	total, doneCount := 0, 0
	for _, ch := range chapters {
		total += len(ch.Lessons)
		doneCount += ch.Done
	}

	head.Merge(r, head.Head{Title: course.Title})
	return inertia.Render("Courses/Show", inertia.Props{
		"course":   inertia.Props{"slug": course.Slug, "title": course.Title, "language": course.Language},
		"chapters": chapters,
		"current":  current,
		"total":    total,
		"done":     doneCount,
	})
}

// courseOutline gives each lesson a state. The current lesson is the first
// lesson in course order that is not done. Lessons after it that are not
// done are upcoming. A chapter is done when all its lessons are done, current
// when it holds the current lesson, and upcoming after that.
func courseOutline(course content.Course, entries []content.SearchEntry, done map[string]bool) ([]courseChapter, *courseLesson) {
	meta := make(map[string]content.SearchEntry)
	for _, e := range entries {
		if e.CourseSlug == course.Slug {
			meta[e.LessonID] = e
		}
	}

	var current *courseLesson
	chapters := make([]courseChapter, 0, len(course.Chapters))
	for _, ch := range course.Chapters {
		chapter := courseChapter{Number: ch.Number, Title: ch.Title, Lessons: make([]courseLesson, 0, len(ch.Lessons))}
		for _, id := range ch.Lessons {
			lesson := courseLesson{ID: id, Number: lessonNumber(id), Title: meta[id].Title, Kind: meta[id].Kind}
			if lesson.Title == "" {
				lesson.Title = id
			}
			switch {
			case done[id]:
				lesson.State = stateDone
				chapter.Done++
			case current == nil:
				lesson.State = stateCurrent
				current = &lesson
			default:
				lesson.State = stateUpcoming
			}
			chapter.Lessons = append(chapter.Lessons, lesson)
		}
		switch {
		case chapter.Done == len(chapter.Lessons):
			chapter.State = stateDone
		case slices.ContainsFunc(chapter.Lessons, func(l courseLesson) bool { return l.State == stateCurrent }):
			chapter.State = stateCurrent
		default:
			chapter.State = stateUpcoming
		}
		chapters = append(chapters, chapter)
	}
	return chapters, current
}

// lessonNumber returns the index part of a lesson id, such as "055" for
// "055-interfaces-in-go".
func lessonNumber(id string) string {
	number, _, _ := strings.Cut(id, "-")
	return number
}
