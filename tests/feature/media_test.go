package feature_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"app/database/factories"
	"app/services"
	"app/tests"
)

// New test file: the media route is new and no existing test serves files
// from MEDIA_DIR.
func TestMediaNeedsLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/media/offline/assets/sample-lamp.svg").AssertRedirectToRoute("login")
}

func TestMediaServesFilesFromMediaDir(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Get("/media/offline/assets/sample-lamp.svg").
		AssertOK().
		AssertHeader("Content-Type", "image/svg+xml").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeaderContains("Content-Security-Policy", "sandbox").
		AssertSee("<svg")

	dir := t.TempDir()
	writeMedia(t, dir, "offline/videos/clip one.mp4", "0123456789")
	services.From(client.Context()).MediaDir = dir

	as.Get("/media/offline/videos/clip%20one.mp4").
		AssertOK().
		AssertHeader("Accept-Ranges", "bytes").
		AssertSee("0123456789")

	// The file is read from disk on each request.
	writeMedia(t, dir, "offline/videos/clip one.mp4", "abcdefghij")
	as.Get("/media/offline/videos/clip%20one.mp4").AssertSee("abcdefghij")
}

func TestMediaAnswersRangeRequests(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	dir := t.TempDir()
	writeMedia(t, dir, "offline/videos/clip.mp4", "0123456789")
	services.From(client.Context()).MediaDir = dir

	res := client.ActingAs(&user).
		WithHeader("Range", "bytes=2-5").
		Get("/media/offline/videos/clip.mp4").
		AssertStatus(http.StatusPartialContent).
		AssertHeader("Content-Range", "bytes 2-5/10")
	if res.Body != "2345" {
		t.Errorf("body = %q, want %q", res.Body, "2345")
	}
}

func TestMediaRefusesPathsOutsideMediaDir(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	parent := t.TempDir()
	dir := filepath.Join(parent, "media")
	writeMedia(t, parent, "secret.txt", "secret")
	writeMedia(t, dir, "offline/assets/a.png", "png")
	if err := os.Symlink(filepath.Join(parent, "secret.txt"), filepath.Join(dir, "offline", "link.txt")); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).MediaDir = dir
	as := client.ActingAs(&user)

	as.Get("/media/offline/assets/a.png").AssertOK()
	as.Get("/media/offline/assets/missing.png").AssertNotFound()
	as.Get("/media/offline/assets").AssertNotFound()
	as.Get("/media/offline/link.txt").AssertNotFound()
	as.Get("/media/offline/%2E%2E/%2E%2E/secret.txt").AssertNotFound()
	as.Get("/media/offline%2F..%2F..%2Fsecret.txt").AssertNotFound()
}

func TestMediaServesOnlyTheOfflineFolder(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	dir := t.TempDir()
	writeMedia(t, dir, "offline/assets/a.png", "png")
	writeMedia(t, dir, "offline/.hidden/a.png", "png")
	writeMedia(t, dir, "lms-data/courses/c/lessons/l.json", `{"answerIndex":1}`)
	writeMedia(t, dir, "video-map.json", `{"a.mp4":"drive-id"}`)
	writeMedia(t, dir, ".env", "LLM_API_KEY=x")
	services.From(client.Context()).MediaDir = dir
	as := client.ActingAs(&user)

	as.Get("/media/offline/assets/a.png").AssertOK()
	as.Get("/media/offline/.hidden/a.png").AssertNotFound()
	as.Get("/media/lms-data/courses/c/lessons/l.json").AssertNotFound()
	as.Get("/media/video-map.json").AssertNotFound()
	as.Get("/media/.env").AssertNotFound()
}

func writeMedia(t *testing.T, dir, name, data string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
