package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// DBSnapshot writes a consistent copy of the SQLite database (LEN-060,
// LEN-061). It uses VACUUM INTO, so the copy is correct while the web server
// and the queue worker write. A plain file copy of a WAL database is not.
type DBSnapshot struct {
	keep int
}

func (*DBSnapshot) Name() string { return "db:snapshot" }
func (*DBSnapshot) Description() string {
	return "Write a consistent copy of the SQLite database"
}

func (s *DBSnapshot) Flags(flags *flag.FlagSet) {
	flags.IntVar(&s.keep, "keep", 14, "In a folder, keep only this number of the newest snapshots (0 keeps all)")
}

func (*DBSnapshot) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "PATH", Description: "A new .sqlite file, or a folder for a dated snapshot (default: storage/backups)"},
	}
}

func (s *DBSnapshot) Run(ctx context.Context, c *console.Console) error {
	cfg := config.From(ctx)
	if !strings.HasPrefix(cfg.Database.Connection.URL, "sqlite:") {
		return errors.New("db:snapshot works only with a SQLite DATABASE_URL")
	}
	target := cfg.App.StoragePath("backups")
	if len(c.Args) > 0 {
		target = c.Args[0]
	}

	file, dir := snapshotTarget(target, time.Now())
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	if err := Snapshot(ctx, dbExec{}, file); err != nil {
		return err
	}
	c.Linef("Wrote %s", file)
	if dir == "" || s.keep <= 0 {
		return nil
	}
	removed, err := PruneSnapshots(dir, s.keep)
	for _, f := range removed {
		c.Verbosef("Removed %s", f)
	}
	if len(removed) > 0 {
		c.Linef("Old snapshots removed: %d. Snapshots kept: %d.", len(removed), s.keep)
	}
	return err
}

// SnapshotPrefix starts the name of each dated snapshot file.
const SnapshotPrefix = "lentera-"

// snapshotTarget gives the file to write. A path that is a folder, or that
// ends with a slash, gets a dated file name, and dir is that folder.
func snapshotTarget(target string, now time.Time) (file, dir string) {
	info, err := os.Stat(target)
	if (err == nil && info.IsDir()) || strings.HasSuffix(target, string(os.PathSeparator)) || filepath.Ext(target) == "" {
		name := SnapshotPrefix + now.UTC().Format("20060102-150405") + ".sqlite"
		return filepath.Join(target, name), target
	}
	return target, ""
}

// execer runs one SQL statement. The command uses the app database; a test
// uses its own *sql.DB.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) error
}

type dbExec struct{}

func (dbExec) ExecContext(ctx context.Context, query string, args ...any) error {
	_, err := db.Exec(ctx, query, args...)
	return err
}

// Snapshot writes the database to file with VACUUM INTO. It refuses a file
// that is there, so it never writes over an older snapshot.
func Snapshot(ctx context.Context, conn execer, file string) error {
	if _, err := os.Stat(file); err == nil {
		return fmt.Errorf("%s is there already", file)
	}
	if err := conn.ExecContext(ctx, "vacuum into ?", file); err != nil {
		return fmt.Errorf("write snapshot %s: %w", file, err)
	}
	return os.Chmod(file, 0o600)
}

// PruneSnapshots removes all but the keep newest dated snapshots in dir.
// The dated names sort by time, so the name order is the time order. Other
// files in dir stay.
func PruneSnapshots(dir string, keep int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), SnapshotPrefix) && strings.HasSuffix(e.Name(), ".sqlite") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	if len(names) <= keep {
		return nil, nil
	}
	var removed []string
	for _, name := range names[:len(names)-keep] {
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil {
			return removed, err
		}
		removed = append(removed, path)
	}
	return removed, nil
}
