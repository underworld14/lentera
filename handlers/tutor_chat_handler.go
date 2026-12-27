package handlers

import (
	"errors"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/services"
)

// TutorChatHandler gives and deletes the saved tutor chat of a lesson.
type TutorChatHandler struct{}

func NewTutorChatHandler() *TutorChatHandler {
	return &TutorChatHandler{}
}

// Show returns the messages of the chat. answering is true while the tutor
// makes an answer, for example in another tab.
func (h *TutorChatHandler) Show(r *web.Request) *web.Response {
	chat, resp := findTutorChat(r)
	if resp != nil {
		return resp
	}
	messages, err := chat.Messages(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"messages": messages, "answering": chat.Answering(date.Now(r))})
}

// Destroy deletes the chat, so the next question starts a new one.
func (h *TutorChatHandler) Destroy(r *web.Request) *web.Response {
	chat, resp := findTutorChat(r)
	if resp != nil {
		return resp
	}
	if chat == nil {
		return web.NoContent()
	}
	deleted, err := chat.Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if !deleted {
		return web.Invalid("question", "Wait for the answer, then start over.")
	}
	return web.NoContent()
}

// findTutorChat returns the user's chat of the lesson in the URL. The chat
// is nil when the user has not asked anything there.
func findTutorChat(r *web.Request) (*models.TutorChat, *web.Response) {
	course, lesson := r.PathValue("course"), r.PathValue("lesson")
	if _, err := services.From(r).Content.Lesson(course, lesson); errors.Is(err, content.ErrNotFound) {
		return nil, web.Abort(http.StatusNotFound)
	} else if err != nil {
		return nil, web.Fail(err)
	}
	chat, err := models.FindTutorChat(r, models.CurrentUser(r).ID, course, lesson)
	if err != nil {
		return nil, web.Fail(err)
	}
	return chat, nil
}
