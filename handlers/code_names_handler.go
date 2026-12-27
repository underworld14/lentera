package handlers

import (
	"errors"
	"fmt"

	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/gocomplete"
	"app/models"
)

// CodeNamesHandler gives the names for the autocomplete of the Go editor.
// The app checks the types of the code itself, so it needs no sandbox run.
type CodeNamesHandler struct{}

func NewCodeNamesHandler() *CodeNamesHandler {
	return &CodeNamesHandler{}
}

// CodeNamesForm holds the open file first, then the other files of the
// package. Offset is the cursor in the open file, in bytes.
type CodeNamesForm struct {
	Files  []RunFileForm `json:"files"`
	Offset int           `json:"offset"`
}

func (f *CodeNamesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Files, rule.Required, rule.Max(MaxRunFiles)),
	)
}

// The editor asks one time for each word, so fast typing stays below this.
const codeNamesPerMinute = 240

func (h *CodeNamesHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[CodeNamesForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, fmt.Sprintf("code-names:%d", models.CurrentUser(r).ID), rate.PerMinute(codeNamesPerMinute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("files", "Too many requests. Try again in :seconds seconds."))
		}
		return web.Fail(err)
	}
	files := make([]gocomplete.File, 0, len(form.Files))
	for _, f := range form.Files {
		files = append(files, gocomplete.File(f))
	}
	names, missing := gocomplete.Complete(files, form.Offset)
	if names == nil {
		names = []gocomplete.Item{}
	}
	return web.JSON(map[string]any{"names": names, "import": missing})
}
