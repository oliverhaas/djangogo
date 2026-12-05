package djangogo_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
)

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_connect_pool
// Go: MaxOpenConns is the max_size of the pool, a context deadline replaces
// the timeout of the pool, and pg_backend_pid() replaces backend_pid.
func TestConnectPool(t *testing.T) {
	dsn := os.Getenv("DJANGOGO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("DJANGOGO_TEST_POSTGRES_DSN not set")
	}
	app, err := djangogo.New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "postgres", DSN: dsn, MaxOpenConns: 2},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = app.Close() }()
	pool := app.DB.SQL()
	ctx := context.Background()

	var conns []*sql.Conn
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	getConnection := func() (*sql.Conn, error) {
		waitCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		c, err := pool.Conn(waitCtx)
		if err == nil {
			conns = append(conns, c)
		}
		return c, err
	}
	backendPID := func(c *sql.Conn) int {
		t.Helper()
		var pid int
		if err := c.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			t.Fatalf("pg_backend_pid: %v", err)
		}
		return pid
	}

	connection1, err := getConnection()
	if err != nil {
		t.Fatalf("first connection: %v", err)
	}
	connection1PID := backendPID(connection1)
	if _, err := getConnection(); err != nil {
		t.Fatalf("second connection: %v", err)
	}
	// The pool has a maximum of 2 connections.
	if _, err := getConnection(); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("third connection: got error %v, want %v", err, context.DeadlineExceeded)
	}

	// Release back to the pool.
	if err := connection1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	connection3, err := getConnection()
	if err != nil {
		t.Fatalf("connection after release: %v", err)
	}
	// Reuses the first connection as it is available.
	djangotest.AssertEqual(t, backendPID(connection3), connection1PID)
}

// No Django test exists: the pool settings of a database reach its
// database/sql pool, and a negative MaxIdleConns keeps no idle connection.
func TestDatabasePoolSettings(t *testing.T) {
	app, err := djangogo.New(conf.Settings{
		SecretKey: "k",
		Database: conf.Database{
			Driver:          "sqlite",
			DSN:             filepath.Join(t.TempDir(), "pool.sqlite3"),
			MaxOpenConns:    3,
			MaxIdleConns:    -1,
			ConnMaxLifetime: time.Hour,
			ConnMaxIdleTime: time.Minute,
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = app.Close() }()
	pool := app.DB.SQL()
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatalf("ping: %v", err)
	}
	stats := pool.Stats()
	djangotest.AssertEqual(t, stats.MaxOpenConnections, 3)
	djangotest.AssertEqual(t, stats.Idle, 0)
}

// No Django test exists: without pool settings, a SQLite database in memory
// keeps its single connection.
func TestDatabasePoolSettingsDefault(t *testing.T) {
	app, err := djangogo.New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:pooldefault?mode=memory&cache=shared"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = app.Close() }()
	djangotest.AssertEqual(t, app.DB.SQL().Stats().MaxOpenConnections, 1)
}
