package djangogo_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
)

// signalDatabases returns a SQLite database in a file, whose pool can hold
// several connections, and the PostgreSQL test database when its DSN is set.
func signalDatabases(t *testing.T) map[string]conf.Database {
	t.Helper()
	dbs := map[string]conf.Database{
		"sqlite": {Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "db.sqlite3")},
	}
	if dsn := os.Getenv("DJANGOGO_TEST_POSTGRES_DSN"); dsn != "" {
		dbs["postgres"] = conf.Database{Driver: "postgres", DSN: dsn}
	}
	return dbs
}

// Ported from Django: tests/backends/tests.py::ConnectionCreatedSignalTest.test_signal
// Go: the pool of database/sql opens a new connection where Django closes
// and reopens its one connection. SQLite runs on a file, as Django skips an
// in-memory database.
func TestConnectionCreatedSignal(t *testing.T) {
	for name, db := range signalDatabases(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			app := optionsApp(t, db)
			var mu sync.Mutex
			var data []djangogo.ConnectionEvent
			disconnect := app.ConnectionCreated.Connect(func(_ context.Context, ev djangogo.ConnectionEvent) error {
				mu.Lock()
				defer mu.Unlock()
				data = append(data, ev)
				return nil
			})
			conn, err := app.DB.SQL().Conn(ctx)
			if err != nil {
				t.Fatalf("Conn: %v", err)
			}
			defer func() { _ = conn.Close() }()
			mu.Lock()
			got := data
			mu.Unlock()
			if len(got) != 1 {
				t.Fatalf("got %d events, want 1", len(got))
			}
			djangotest.AssertEqual(t, got[0].Alias, "default")
			err = conn.Raw(func(dc any) error {
				if got[0].Conn != dc {
					t.Errorf("the event has connection %v, want %v", got[0].Conn, dc)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("Raw: %v", err)
			}

			disconnect()
			mu.Lock()
			data = nil
			mu.Unlock()
			second, err := app.DB.SQL().Conn(ctx)
			if err != nil {
				t.Fatalf("Conn: %v", err)
			}
			defer func() { _ = second.Close() }()
			mu.Lock()
			defer mu.Unlock()
			djangotest.AssertEqual(t, len(data), 0)
		})
	}
}

// No Django test exists: a receiver of ConnectionCreated sets up the
// session of a connection with ConnectionEvent.Exec, and its error fails
// the query that opened the connection.
func TestConnectionCreatedExec(t *testing.T) {
	ctx := context.Background()
	app := optionsApp(t, conf.Database{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "db.sqlite3")})
	disconnect := app.ConnectionCreated.Connect(func(ctx context.Context, ev djangogo.ConnectionEvent) error {
		return ev.Exec(ctx, "PRAGMA cache_size = -1234")
	})
	conn, err := app.DB.SQL().Conn(ctx)
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	defer func() { _ = conn.Close() }()
	var size int
	if err := conn.QueryRowContext(ctx, "PRAGMA cache_size").Scan(&size); err != nil {
		t.Fatalf("PRAGMA cache_size: %v", err)
	}
	djangotest.AssertEqual(t, size, -1234)
	disconnect()

	errSetup := errors.New("setup failed")
	app.ConnectionCreated.Connect(func(context.Context, djangogo.ConnectionEvent) error { return errSetup })
	second, err := app.DB.SQL().Conn(ctx)
	if err == nil {
		_ = second.Close()
		t.Fatal("Conn: got no error")
	}
	if !errors.Is(err, errSetup) {
		t.Fatalf("Conn: got %v, want %v", err, errSetup)
	}
}
