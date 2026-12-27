package handlers

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/runner"
	"app/services"
)

type LessonSolutionHandler struct{}

func NewLessonSolutionHandler() *LessonSolutionHandler {
	return &LessonSolutionHandler{}
}

// Store returns the reference solution of a challenge lesson and records
// that the learner saw it. The first pass after that gives no XP.
func (h *LessonSolutionHandler) Store(r *web.Request) *web.Response {
	course, lessonID := r.PathValue("course"), r.PathValue("lesson")
	lesson, err := services.From(r).Content.Lesson(course, lessonID)
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	// Only a lesson with the challenge page has the Show solution button.
	if !runner.Checkable(lesson.Challenge) || len(lesson.Challenge.Files.Solution) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	if err := models.RecordSolutionView(r, models.CurrentUser(r).ID, course, lesson.ID); err != nil {
		return web.Fail(err)
	}
	files := []editorFile{}
	for _, f := range lesson.Challenge.Files.Solution {
		files = append(files, editorFile{Name: f.Name, Language: or(f.Language, lesson.Challenge.Language), Content: f.Content})
	}
	return web.JSON(map[string]any{"files": files})
}
