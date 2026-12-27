package handlers

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type CLITokensHandler struct{}

func NewCLITokensHandler() *CLITokensHandler {
	return &CLITokensHandler{}
}

type CLITokenForm struct {
	Name string `json:"name"`
}

func (f *CLITokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
	)
}

// Store makes a token and shows the plain token one time, on the next page
// only.
func (h *CLITokensHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[CLITokenForm]()
	if err != nil {
		return web.Fail(err)
	}
	plain, err := models.CreateCLIToken(r, models.CurrentUser(r).ID, form.Name)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "cliToken", map[string]string{"name": form.Name, "token": plain})
	return web.Back()
}

// Destroy revokes a token. The CLI that holds it gets 401 from then on.
func (h *CLITokensHandler) Destroy(r *web.Request) *web.Response {
	deleted, err := model.Query[models.CLIToken]().
		WhereEq("id", r.PathValue("token")).
		WhereEq("user_id", models.CurrentUser(r).ID).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if deleted == 0 {
		return web.Abort(http.StatusNotFound)
	}
	inertia.Flash(r, "toast", "Token revoked.")
	return web.Back()
}
