package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

func TestSQLiteConnectionsUseWALAndBusyTimeout(t *testing.T) {
	conn := config.Connection{URL: "sqlite://" + filepath.Join(t.TempDir(), "app.sqlite")}
	useSQLiteInit(&conn)

	pool := openPool(t, conn)
	ctx := pool.Context(t.Context())
	if mode, err := db.SelectOne[string](ctx, "pragma journal_mode"); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v; want wal", mode, err)
	}
	if timeout, err := db.SelectOne[int](ctx, "pragma busy_timeout"); err != nil || timeout != 10000 {
		t.Errorf("busy_timeout = %d, %v; want 10000", timeout, err)
	}
}

// The app applies the settings through Options().Configure.
func TestOptionsConfigureAddsTheSQLiteInit(t *testing.T) {
	var cfg config.Config
	cfg.App.BasePath = t.TempDir()
	cfg.Database.Connection.URL = "sqlite:storage/database.sqlite"

	Options(nil).Configure(&cfg, nil)

	if got := cfg.Database.Connection.Init; !slices.Equal(got, sqliteInit) {
		t.Errorf("Init = %q; want %q", got, sqliteInit)
	}
}

func TestOtherDatabasesGetNoSQLiteInit(t *testing.T) {
	conn := config.Connection{URL: "postgres://postgres@127.0.0.1/lentera"}
	useSQLiteInit(&conn)
	if len(conn.Init) != 0 {
		t.Errorf("Init = %q; want empty", conn.Init)
	}
}

// The web server and the queue worker are two pools on one file. This test
// writes from both pools at once. No write may fail with a locked error.
func TestWebAndWorkerWriteAtOnce(t *testing.T) {
	conn := config.Connection{URL: "sqlite://" + filepath.Join(t.TempDir(), "app.sqlite")}
	useSQLiteInit(&conn)

	web := openPool(t, conn)
	worker := openPool(t, conn)
	if _, err := web.Exec(t.Context(), "create table attempts (id integer primary key, source text not null, n integer not null)"); err != nil {
		t.Fatal(err)
	}

	const writers, writes = 4, 50
	var wg sync.WaitGroup
	errs := make(chan error, 2*writers*writes)
	for _, pool := range []struct {
		name string
		db   *db.DB
	}{{"web", web}, {"worker", worker}} {
		for w := range writers {
			wg.Go(func() {
				for i := range writes {
					if err := writeAttempt(t.Context(), pool.db, fmt.Sprintf("%s-%d", pool.name, w), i); err != nil {
						errs <- err
					}
				}
			})
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("write failed: %v", err)
	}

	count, err := db.SelectOne[int](web.Context(t.Context()), "select count(*) from attempts")
	if err != nil || count != 2*writers*writes {
		t.Errorf("count = %d, %v; want %d", count, err, 2*writers*writes)
	}
}

// writeAttempt reads and then writes in one transaction, as a job that saves
// a result does.
func writeAttempt(ctx context.Context, pool *db.DB, source string, n int) error {
	tx, err := pool.Pool().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var last int
	if err := tx.QueryRowContext(ctx, "select count(*) from attempts where source = ?", source).Scan(&last); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "insert into attempts (source, n) values (?, ?)", source, last+n); err != nil {
		return err
	}
	return tx.Commit()
}

func openPool(t *testing.T, conn config.Connection) *db.DB {
	t.Helper()
	pool, err := db.Open(db.Config{URL: conn.URL, Init: conn.Init}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}
