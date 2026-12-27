package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/services"
)

// cliBuild is the name of one lentera CLI build in CLI_DIR.
var cliBuild = regexp.MustCompile(`^lentera-(linux|darwin)-(amd64|arm64)$`)

// CLIDownloadsHandler serves the lentera CLI and its install script
// (LEN-094). The routes need no login: a student runs the script in a
// terminal, and the builds hold no secret.
type CLIDownloadsHandler struct{}

func NewCLIDownloadsHandler() *CLIDownloadsHandler {
	return &CLIDownloadsHandler{}
}

func (h *CLIDownloadsHandler) Show(r *web.Request) *web.Response {
	dir := services.From(r).CLIDir
	file := r.PathValue("file")
	if dir == "" {
		return web.Abort(http.StatusNotFound)
	}
	if file == "install.sh" {
		appURL := strings.TrimRight(config.From(r).App.URL, "/")
		return web.Text(installScript(appURL)).
			WithHeader("Content-Type", "text/x-shellscript; charset=utf-8").
			WithHeader("Cache-Control", "no-cache")
	}
	if !cliBuild.MatchString(file) {
		return web.Abort(http.StatusNotFound)
	}
	path := filepath.Join(dir, file)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return web.Abort(http.StatusNotFound)
	}
	return web.File(path).
		WithHeader("Content-Type", "application/octet-stream").
		WithHeader("Cache-Control", "no-cache")
}

// installScript downloads the build for this machine to
// $LENTERA_INSTALL_DIR (default ~/.local/bin). Windows users run it in WSL.
func installScript(appURL string) string {
	return fmt.Sprintf(`#!/bin/sh
# Install the lentera CLI from %[1]s
set -eu

case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) echo "lentera: this script works on Linux and macOS. On Windows, run it in WSL." >&2; exit 1 ;;
esac
case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) echo "lentera: no build for the CPU $(uname -m)." >&2; exit 1 ;;
esac

dir=${LENTERA_INSTALL_DIR:-$HOME/.local/bin}
mkdir -p "$dir"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
curl -fsSL "%[1]s/cli/lentera-$os-$arch" -o "$tmp"
chmod 0755 "$tmp"
mv "$tmp" "$dir/lentera"
trap - EXIT

echo "Installed $dir/lentera"
case ":$PATH:" in
	*":$dir:"*) ;;
	*) echo "Add $dir to your PATH, for example: echo 'export PATH=\"$dir:\$PATH\"' >> ~/.profile" ;;
esac
"$dir/lentera" --version
`, appURL)
}
