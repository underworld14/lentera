package bootstrap

import (
	"io/fs"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/access"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

// Options builds the application. public is the embedded public directory
// that the binary serves when the directory is missing on disk; pass nil to
// serve public files from disk only, as tests do.
func Options(public fs.FS) laravel.Options {
	embedded, err := newEmbeddedPublic(public)
	if err != nil {
		panic(err)
	}

	options := laravel.Options{
		Configure: configure,
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Caddy runs on the same host and sends HTTPS traffic to 127.0.0.1
			// (deploy/Caddyfile). Trust its X-Forwarded-* headers only.
			m.TrustedProxies = []string{"127.0.0.1/32", "::1/128"}
			m.Replace(middleware.TrimStrings{Except: handlers.CodeFields()})
			m.Replace(middleware.ConvertEmptyStrings{Except: handlers.CodeFields()})
			m.Web.Append(auth.Session[models.User]{})

			pages := inertia.Middleware{
				Share:          share,
				ErrorPage:      "Error",
				EncryptHistory: true,
			}
			if embedded != nil {
				m.Global.Append(embedded)
				pages.Version = embedded.version
			}
			m.Web.Append(pages)
			// After auth.Session and inertia: it signs out disabled accounts.
			m.Web.Append(access.Active{})
		},
		Views: resources.Views,

		// Both drivers are compiled in, so DATABASE_URL alone picks SQLite
		// (sqlite:) or PostgreSQL (postgres://).
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
	if embedded != nil {
		options.ViewFuncs = embedded.viewFuncs
	}

	return options
}

func share(r *web.Request) (inertia.Props, error) {
	var progress *models.DailyProgress
	if user := models.CurrentUser(r); user != nil {
		p, err := models.DailyProgressFor(r, user)
		if err != nil {
			return nil, err
		}
		progress = &p
	}

	return inertia.Props{
		"progress": progress,
		"name":     config.From(r).App.Name,
		"status":   r.Session().Get("status"),
		"auth":     inertia.Props{"user": models.CurrentUser(r)},
	}, nil
}

func configure(cfg *config.Config, env *config.Env) {
	createStorageDirs(cfg, env)
	useSQLiteInit(&cfg.Database.Connection)
}

// sqliteInit holds the settings that each new SQLite connection gets. The
// web server and the queue worker write to the same file at the same time.
// WAL lets readers continue while one connection writes. busy_timeout makes
// a writer wait for the lock, so it does not fail with "database is locked".
var sqliteInit = []string{
	"pragma journal_mode = wal",
	"pragma busy_timeout = 10000",
}

// useSQLiteInit adds sqliteInit to the Init list of a SQLite connection. It
// does not change a connection to another database.
func useSQLiteInit(conn *config.Connection) {
	if strings.HasPrefix(conn.URL, "sqlite:") {
		conn.Init = append(conn.Init, sqliteInit...)
	}
}

// createStorageDirs makes the storage directories that a binary deployed to
// an empty folder lacks. SQLite creates its file only inside a directory that
// exists. A failure here shows up as the clearer error of whatever then
// opens the missing path, so it is not reported twice.
func createStorageDirs(cfg *config.Config, _ *config.Env) {
	for _, dir := range []string{"app/private", "app/public", "framework/sessions", "logs"} {
		_ = os.MkdirAll(cfg.App.StoragePath(dir), 0o755)
	}
}
