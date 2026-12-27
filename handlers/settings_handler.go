package handlers

import (
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type SettingsHandler struct{}

func NewSettingsHandler() *SettingsHandler {
	return &SettingsHandler{}
}

type cliTokenRow struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// cliSetup is the commands that install the lentera CLI and sign it in.
type cliSetup struct {
	Install string `json:"install"`
	Login   string `json:"login"`
}

// Show shows the settings of the current user. For now it holds the CLI
// setup and tokens.
func (h *SettingsHandler) Show(r *web.Request) *web.Response {
	tokens, err := model.Query[models.CLIToken]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]cliTokenRow, 0, len(tokens))
	for _, t := range tokens {
		rows = append(rows, cliTokenRow{ID: t.ID, Name: t.Name, LastUsedAt: t.LastUsedAt, CreatedAt: t.CreatedAt})
	}

	// No CLI_DIR, no downloads: the owner installs with go install.
	var setup *cliSetup
	if services.From(r).CLIDir != "" {
		appURL := strings.TrimRight(config.From(r).App.URL, "/")
		setup = &cliSetup{
			Install: "curl -fsSL " + appURL + "/cli/install.sh | sh",
			Login:   "lentera login --url " + appURL,
		}
	}

	head.Merge(r, head.Head{Title: "Settings"})
	return inertia.Render("Settings/Show", inertia.Props{"cliTokens": rows, "cliSetup": setup})
}
