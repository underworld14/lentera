package handlers

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"go.laravel.com/web"

	"app/content"
	"app/services"
)

type MediaHandler struct{}

func NewMediaHandler() *MediaHandler {
	return &MediaHandler{}
}

// Show serves one course media file from MEDIA_DIR. web.File answers
// range requests, so the browser can seek in a video.
func (h *MediaHandler) Show(r *web.Request) *web.Response {
	rel, err := content.CleanMediaPath(r.PathValue("path"))
	if err != nil || !content.IsOfflineMedia(rel) {
		return web.Abort(http.StatusNotFound)
	}

	dir := services.From(r).MediaDir
	if dir == "" {
		slog.WarnContext(r, "media: MEDIA_DIR is not set")
		return web.Abort(http.StatusNotFound)
	}

	// os.Root refuses symbolic links that point out of MEDIA_DIR.
	root, err := os.OpenRoot(dir)
	if err != nil {
		slog.WarnContext(r, "media: cannot open MEDIA_DIR", "dir", dir, "error", err)
		return web.Abort(http.StatusNotFound)
	}
	defer root.Close()

	info, err := root.Stat(rel)
	if err != nil || !info.Mode().IsRegular() {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(r, "media: cannot read file", "path", rel, "error", err)
		}
		return web.Abort(http.StatusNotFound)
	}

	// SVG files can hold scripts. The sandbox stops them when a file is
	// opened as a page on its own.
	return web.File(filepath.Join(dir, filepath.FromSlash(rel))).
		WithHeader("Cache-Control", "private, max-age=3600").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; sandbox")
}
