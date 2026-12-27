package commands_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"app/commands"
)

// New test file: the snapshot runs VACUUM INTO, which SQLite refuses inside
// a transaction, and each feature test runs in one. So this plain test uses
// its own SQLite file in WAL mode, as the app does.

type sqlExec struct{ db *sql.DB }

func (s sqlExec) ExecContext(ctx context.Context, q string, args ...any) error {
	_, err := s.db.ExecContext(ctx, q, args...)
	return err
}

func openWAL(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", path+"?_pragma=journal_mode(wal)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestSnapshotCopiesRowsThatAreOnlyInTheWAL(t *testing.T) {
	dir := t.TempDir()
	src := openWAL(t, filepath.Join(dir, "app.sqlite"))
	ctx := context.Background()
	for _, q := range []string{"create table progress (lesson text)", "insert into progress values ('001'), ('002')"} {
		if _, err := src.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "app.sqlite-wal")); err != nil {
		t.Fatalf("the test needs rows in the WAL file: %v", err)
	}

	file := filepath.Join(dir, "copy.sqlite")
	if err := commands.Snapshot(ctx, sqlExec{src}, file); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := openWAL(t, file).QueryRowContext(ctx, "select count(*) from progress").Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows in the copy = %d, %v", n, err)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
	if err := commands.Snapshot(ctx, sqlExec{src}, file); err == nil {
		t.Error("a second snapshot wrote over the first")
	}
}

func TestPruneSnapshotsKeepsTheNewest(t *testing.T) {
	dir := t.TempDir()
	for day := 1; day <= 16; day++ {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("lentera-202612%02d-040000.sqlite", day)), nil, 0o600)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600)

	removed, err := commands.PruneSnapshots(dir, 14)
	if err != nil || len(removed) != 2 {
		t.Fatalf("removed = %v, %v", removed, err)
	}
	for _, gone := range []string{"lentera-20261201-040000.sqlite", "lentera-20261202-040000.sqlite"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s stays", gone)
		}
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 15 {
		t.Errorf("files left = %d, want 14 snapshots and notes.txt", len(left))
	}
}
