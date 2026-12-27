package tests

import (
	"path/filepath"
	"runtime"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// FixtureContent is the absolute path of the sample course. Tests use it as
// CONTENT_DIR and MEDIA_DIR, so they do not depend on .env.
var FixtureContent = func() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "fixtures", "content")
}()

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	return NewWith(t, bootstrap.Options(nil), with...)
}

// NewWith is New for a test that builds its own options, such as one that
// passes embedded public files to bootstrap.Options.
func NewWith(t testing.TB, options laravel.Options, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_NAME":             "Lentera",
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
			"CONTENT_DIR":          FixtureContent,
			"MEDIA_DIR":            FixtureContent,
			// The fixture problem-specifications folder is in tests/fixtures.
			"MATERIALS_DIR": filepath.Dir(FixtureContent),
			// A key in the developer's .env must not reach a real provider.
			"LLM_API_KEY":          "",
			"LLM_MODEL":            "",
			"GENERATOR_MODEL":      "",
			"LLM_REASONING_EFFORT": "",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, options, with...)
}
