package djangogo_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// optionsApp returns an Application on db, closed at the end of the test.
func optionsApp(t *testing.T, db conf.Database) *djangogo.Application {
	t.Helper()
	app, err := djangogo.New(conf.Settings{SecretKey: "k", Database: db})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

// postgresDSN returns the DSN of the PostgreSQL test database, or skips the
// test without one.
func postgresDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DJANGOGO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("DJANGOGO_TEST_POSTGRES_DSN not set")
	}
	return dsn
}

// assertImproperlyConfigured checks that err is a conf.ImproperlyConfigured
// with msg.
func assertImproperlyConfigured(t *testing.T, err error, msg string) {
	t.Helper()
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) {
		t.Fatalf("got %v, want ImproperlyConfigured", err)
	}
	djangotest.AssertErrorContains(t, err, msg)
}

// transactionIsolation returns the isolation level of a transaction on the
// default database of app.
func transactionIsolation(t *testing.T, app *djangogo.Application) string {
	t.Helper()
	var level string
	err := app.DB.Atomic(context.Background(), func(ctx context.Context) error {
		return app.DB.Tx(ctx).QueryRowContext(ctx, "SHOW transaction_isolation").Scan(&level)
	})
	if err != nil {
		t.Fatalf("SHOW transaction_isolation: %v", err)
	}
	return level
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_connect_isolation_level
// Go: SHOW transaction_isolation in an Atomic block replaces the
// isolation_level of the psycopg connection.
func TestConnectIsolationLevel(t *testing.T) {
	dsn := postgresDSN(t)
	// This test assumes that PostgreSQL is configured with the default
	// isolation level.
	djangotest.AssertEqual(t, transactionIsolation(t, optionsApp(t, conf.Database{Driver: "postgres", DSN: dsn})), "read committed")

	app := optionsApp(t, conf.Database{Driver: "postgres", DSN: dsn, IsolationLevel: "SERIALIZABLE"})
	djangotest.AssertEqual(t, transactionIsolation(t, app), "serializable")
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_connect_invalid_isolation_level
// Go: the message lists the names of Database.IsolationLevel in place of
// psycopg.IsolationLevel.
func TestConnectInvalidIsolationLevel(t *testing.T) {
	_, err := djangogo.New(conf.Settings{SecretKey: "k", Database: conf.Database{
		Driver: "postgres", DSN: "postgres://localhost/django", IsolationLevel: "-1",
	}})
	assertImproperlyConfigured(t, err, "Invalid transaction isolation level -1 specified. Use one of "+
		"'read uncommitted', 'read committed', 'repeatable read', or 'serializable'.")
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_connect_role
// Go: database/sql connects on the first use, here a Ping.
func TestConnectRole(t *testing.T) {
	customRole := "django_nonexistent_role"
	app := optionsApp(t, conf.Database{Driver: "postgres", DSN: postgresDSN(t), AssumeRole: customRole})
	err := app.DB.SQL().PingContext(context.Background())
	djangotest.AssertErrorContains(t, err, `role "`+customRole+`" does not exist`)
}

// No Django test exists: a connection with AssumeRole runs its statements
// as the role.
func TestConnectRoleSet(t *testing.T) {
	dsn := postgresDSN(t)
	var role string
	err := optionsApp(t, conf.Database{Driver: "postgres", DSN: dsn}).DB.SQL().
		QueryRowContext(context.Background(), "SELECT current_user").Scan(&role)
	if err != nil {
		t.Fatalf("current_user: %v", err)
	}
	app := optionsApp(t, conf.Database{Driver: "postgres", DSN: dsn, AssumeRole: role})
	var current string
	if err := app.DB.SQL().QueryRowContext(context.Background(), "SELECT current_role").Scan(&current); err != nil {
		t.Fatalf("current_role: %v", err)
	}
	djangotest.AssertEqual(t, current, role)
}

// No Django test exists: the options of one backend are rejected on the
// other.
func TestDatabaseOptionsOfOtherBackend(t *testing.T) {
	_, err := djangogo.New(conf.Settings{SecretKey: "k", Database: conf.Database{
		Driver: "sqlite", DSN: ":memory:", IsolationLevel: "serializable",
	}})
	assertImproperlyConfigured(t, err, "settings.DATABASES['default']['OPTIONS']: isolation_level and assume_role are PostgreSQL options.")
	_, err = djangogo.New(conf.Settings{SecretKey: "k", Database: conf.Database{
		Driver: "postgres", DSN: "postgres://localhost/django", TransactionMode: "immediate",
	}})
	assertImproperlyConfigured(t, err, "settings.DATABASES['default']['OPTIONS']['transaction_mode'] is a SQLite option.")
}

// Ported from Django: tests/backends/sqlite/tests.py::TestTransactionMode.test_default_transaction_mode
// Go: orm.WithQueryLog collects the statements, Django's
// CaptureQueriesContext.
func TestDefaultTransactionMode(t *testing.T) {
	app := optionsApp(t, conf.Database{Driver: "sqlite", DSN: ":memory:"})
	app.DB.SetQueriesLogged(true)
	ctx := orm.WithQueryLog(context.Background())
	if err := app.DB.Atomic(ctx, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("Atomic: %v", err)
	}
	queries := orm.QueryLogFrom(ctx).Queries()
	sqls := make([]string, 0, len(queries))
	for _, q := range queries {
		sqls = append(sqls, q.SQL)
	}
	djangotest.AssertEqual(t, sqls, []string{"BEGIN", "COMMIT"})
}

// Ported from Django: tests/backends/sqlite/tests.py::TestTransactionMode.test_invalid_transaction_mode
func TestInvalidTransactionMode(t *testing.T) {
	_, err := djangogo.New(conf.Settings{SecretKey: "k", Database: conf.Database{
		Driver: "sqlite", DSN: ":memory:", TransactionMode: "invalid",
	}})
	assertImproperlyConfigured(t, err, "settings.DATABASES['default']['OPTIONS']['transaction_mode'] is "+
		"improperly configured to 'invalid'. Use one of 'DEFERRED', 'EXCLUSIVE', "+
		"'IMMEDIATE', or None.")
}

// Ported from Django: tests/backends/sqlite/tests.py::TestTransactionMode.test_valid_transaction_modes
// Go: the driver sends the BEGIN, so the query log reads BEGIN. The test
// checks the lock of the mode instead: in an Atomic block begun IMMEDIATE or
// EXCLUSIVE, a second connection cannot begin a write.
func TestValidTransactionModes(t *testing.T) {
	for _, mode := range []string{"deferred", "immediate", "exclusive"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mode.sqlite3")
			app := optionsApp(t, conf.Database{Driver: "sqlite", DSN: path, TransactionMode: mode})
			other, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(0)")
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			defer func() { _ = other.Close() }()
			err = app.DB.Atomic(context.Background(), func(ctx context.Context) error {
				c, err := other.Conn(ctx)
				if err != nil {
					return err
				}
				defer func() { _ = c.Close() }()
				_, beginErr := c.ExecContext(ctx, "BEGIN IMMEDIATE")
				if beginErr == nil {
					_, _ = c.ExecContext(ctx, "ROLLBACK")
				}
				djangotest.AssertEqual(t, beginErr != nil, mode != "deferred")
				return nil
			})
			if err != nil {
				t.Fatalf("Atomic: %v", err)
			}
		})
	}
}
