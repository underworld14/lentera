package handlers

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/services"
)

type QuizAnswersHandler struct{}

func NewQuizAnswersHandler() *QuizAnswersHandler {
	return &QuizAnswersHandler{}
}

type QuizAnswerForm struct {
	Question int `json:"question"`
	Option   int `json:"option"`
}

func (f *QuizAnswerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Min(0)),
		rule.Field(&f.Option, rule.Min(0)),
	)
}

// Store checks one answer of a lesson quiz. The answer index stays on the
// server, so the page gets only "correct" back.
func (h *QuizAnswersHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[QuizAnswerForm]()
	if err != nil {
		return web.Fail(err)
	}
	lesson, err := services.From(r).Content.Lesson(r.PathValue("course"), r.PathValue("lesson"))
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	if form.Question >= len(lesson.Quiz) {
		return web.Invalid("question", "The question does not exist.")
	}
	q := lesson.Quiz[form.Question]
	if form.Option >= len(q.Options) {
		return web.Invalid("option", "The option does not exist.")
	}
	return web.JSON(map[string]bool{"correct": form.Option == q.AnswerIndex})
}

// quizPassed tells if answers has one correct answer for each question.
func quizPassed(quiz []content.Question, answers []int) bool {
	if len(answers) != len(quiz) {
		return false
	}
	for i, q := range quiz {
		if answers[i] != q.AnswerIndex {
			return false
		}
	}
	return true
}
