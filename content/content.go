// Package content reads the course content (lms-data) from CONTENT_DIR.
// The format is in docs/content-schema.md.
package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"
)

// ErrNotFound tells that a course or a lesson does not exist.
var ErrNotFound = errors.New("content: not found")

// Store reads content files from one folder. It keeps no cache: each call
// reads the file again, so a new capture shows without a restart.
type Store struct {
	dir string
}

// New returns a store for dir. It does not read the folder, so a missing
// CONTENT_DIR does not stop console commands. Each read returns a clear
// error in that case.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Dir returns the content folder.
func (s *Store) Dir() string { return s.dir }

func (s *Store) root() (fs.FS, error) {
	if s.dir == "" {
		return nil, errors.New("content: CONTENT_DIR is not set; set it in .env (tests use tests/fixtures/content)")
	}
	info, err := os.Stat(s.dir)
	if err != nil {
		return nil, fmt.Errorf("content: CONTENT_DIR %q does not exist: %w", s.dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("content: CONTENT_DIR %q is not a folder", s.dir)
	}
	return os.DirFS(s.dir), nil
}

func (s *Store) read(name string, v any) error {
	root, err := s.root()
	if err != nil {
		return err
	}
	data, err := fs.ReadFile(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s in CONTENT_DIR %q", ErrNotFound, name, s.dir)
	}
	if err != nil {
		return fmt.Errorf("content: read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("content: parse %s: %w", name, err)
	}
	return nil
}

// Catalog reads catalog.json.
func (s *Store) Catalog() (Catalog, error) {
	var c Catalog
	if err := s.read("catalog.json", &c); err != nil {
		return Catalog{}, err
	}
	return c, nil
}

// Course reads courses/<slug>/course.json.
func (s *Store) Course(slug string) (Course, error) {
	if !validName(slug) {
		return Course{}, fmt.Errorf("%w: course %q", ErrNotFound, slug)
	}
	var c Course
	if err := s.read(path.Join("courses", slug, "course.json"), &c); err != nil {
		return Course{}, err
	}
	return c, nil
}

// Lesson reads courses/<slug>/lessons/<id>.json.
func (s *Store) Lesson(slug, id string) (Lesson, error) {
	if !validName(slug) || !validName(id) {
		return Lesson{}, fmt.Errorf("%w: lesson %q in course %q", ErrNotFound, id, slug)
	}
	var l Lesson
	if err := s.read(path.Join("courses", slug, "lessons", id+".json"), &l); err != nil {
		return Lesson{}, err
	}
	return l, nil
}

// Search reads index/search.json.
func (s *Store) Search() ([]SearchEntry, error) {
	var entries []SearchEntry
	if err := s.read("index/search.json", &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// CLIChecks reads cli-checks/<slug>.json.
func (s *Store) CLIChecks(slug string) (CLIChecks, error) {
	if !validName(slug) {
		return CLIChecks{}, fmt.Errorf("%w: cli checks %q", ErrNotFound, slug)
	}
	var c CLIChecks
	if err := s.read(path.Join("cli-checks", slug+".json"), &c); err != nil {
		return CLIChecks{}, err
	}
	return c, nil
}

// validName accepts one path element, such as a course slug or a lesson id.
func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// MediaPath decodes a percent-encoded media path from the content, such as
// offline/assets/course%20files/a.png. It returns a clean relative path that
// cannot leave the media root.
func MediaPath(raw string) (string, error) {
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return "", fmt.Errorf("content: media path %q: %w", raw, err)
	}
	return CleanMediaPath(decoded)
}

// CleanMediaPath checks a media path that is already decoded, such as the
// path of a media request. It returns a clean relative path that cannot
// leave the media root.
func CleanMediaPath(decoded string) (string, error) {
	clean := strings.TrimPrefix(decoded, "./")
	if !fs.ValidPath(clean) || clean == "." || strings.Contains(clean, `\`) {
		return "", fmt.Errorf("content: media path %q is not a relative path inside the media root", decoded)
	}
	for part := range strings.SplitSeq(clean, "/") {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("content: media path %q has a hidden file or folder", decoded)
		}
	}
	return clean, nil
}

// IsOfflineMedia reports whether a clean media path is in the offline/
// folder. Course media paths always start with offline/. MEDIA_DIR also
// holds private files, such as lms-data and video-map.json, that the
// media route must not serve.
func IsOfflineMedia(clean string) bool {
	return strings.HasPrefix(clean, "offline/")
}
