package handlers

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/runner"
	"app/services"
)

type LessonCompletionHandler struct{}

func NewLessonCompletionHandler() *LessonCompletionHandler {
	return &LessonCompletionHandler{}
}

// LessonCompletionForm holds the quiz answers, one option index for each
// question. Lessons without a quiz send no answers.
type LessonCompletionForm struct {
	Answers []int `json:"answers"`
}

func (f *LessonCompletionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Answers, rule.Max(200), rule.Each(rule.Min(0))),
	)
}

// Store marks a lesson of a course as done for the current user. A lesson
// with a quiz is done only when every answer is correct. A lesson with a
// challenge or CLI check is done only through a pass (docs/architecture.md),
// so this route refuses it, except when no check can pass it (content.GradeOf).
// After the change, the user goes to the next lesson, or
// to the course page after the last lesson.
func (h *LessonCompletionHandler) Store(r *web.Request) *web.Response {
	store := services.From(r).Content
	course, err := store.Course(r.PathValue("course"))
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	ids := course.LessonIDs()
	index := slices.Index(ids, r.PathValue("lesson"))
	if index < 0 {
		return web.Abort(http.StatusNotFound)
	}
	lesson, err := store.Lesson(course.Slug, ids[index])
	if err != nil {
		if errors.Is(err, content.ErrNotFound) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	checks, err := store.LessonChecks(course.Slug, lesson.ID)
	if err != nil {
		return web.Fail(err)
	}
	if content.GradeOf(lesson.Challenge, checks, runner.Checkable(lesson.Challenge)) == content.CanPass {
		return web.Invalid("lesson", "Pass the challenge to complete this lesson.")
	}
	if len(lesson.Quiz) > 0 {
		form, err := r.Validate[LessonCompletionForm]()
		if err != nil {
			return web.Fail(err)
		}
		if !quizPassed(lesson.Quiz, form.Answers) {
			return web.Invalid("answers", "Answer every question correctly first.")
		}
	}

	userID := models.CurrentUser(r).ID
	first, err := models.CompleteLesson(r, userID, course.Slug, lesson.ID)
	if err != nil {
		return web.Fail(err)
	}
	xp, err := models.AddLessonXP(r, userID, course.Slug, lesson.ID, lesson.Kind)
	if err != nil {
		return web.Fail(err)
	}
	if xp > 0 {
		inertia.Flash(r, "xp", xp)
	}
	if first {
		done, err := NewCompletion(r, userID, course, lesson, xp)
		if err != nil {
			return web.Fail(err)
		}
		inertia.Flash(r, "completion", done)
	}

	if index+1 < len(ids) {
		return web.RedirectRoute("lessons.show", "course", course.Slug, "lesson", ids[index+1])
	}
	return web.RedirectRoute("courses.show", "course", course.Slug)
}

// Completion is the data of the completion toast. Chapter is set only when
// the lesson was the last open lesson of its chapter.
type Completion struct {
	Lesson  string       `json:"lesson"`
	XP      int          `json:"xp"`
	Chapter *ChapterDone `json:"chapter,omitempty"`
}

type ChapterDone struct {
	Title   string `json:"title"`
	Lessons int    `json:"lessons"`
}

// NewCompletion makes the toast data for a lesson that the user completed
// one moment ago. The challenge page uses it after a passed submit too.
func NewCompletion(ctx context.Context, userID int64, course content.Course, lesson content.Lesson, xp int) (Completion, error) {
	done := Completion{Lesson: lesson.Title, XP: xp}
	completed, err := models.CompletedLessons(ctx, userID, course.Slug)
	if err != nil {
		return done, err
	}
	for _, ch := range course.Chapters {
		if !slices.Contains(ch.Lessons, lesson.ID) {
			continue
		}
		if !slices.ContainsFunc(ch.Lessons, func(id string) bool { return !completed[id] }) {
			done.Chapter = &ChapterDone{Title: ch.Title, Lessons: len(ch.Lessons)}
		}
		break
	}
	return done, nil
}
