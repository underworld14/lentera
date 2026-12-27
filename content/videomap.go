package content

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"regexp"
)

// driveID matches a Google Drive file id. Other values are refused, so a
// bad map cannot put another URL in the player.
var driveID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,100}$`)

// ReadVideoMap reads video-map.json. It maps a video file name, such as
// ports-1920x1080.mp4, to a Drive file id. A missing or bad file gives an
// empty map, so the reader shows that the video is not available.
func ReadVideoMap(ctx context.Context, path string) map[string]string {
	out := map[string]string{}
	if path == "" {
		return out
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out
	}
	if err != nil {
		slog.WarnContext(ctx, "video map: cannot read file", "path", path, "error", err)
		return out
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.WarnContext(ctx, "video map: bad JSON", "path", path, "error", err)
		return out
	}
	for name, id := range raw {
		if driveID.MatchString(id) {
			out[name] = id
		}
	}
	return out
}

// DrivePreviewURL is the URL of the Drive preview player for a file id.
func DrivePreviewURL(id string) string {
	return "https://drive.google.com/file/d/" + url.PathEscape(id) + "/preview"
}
