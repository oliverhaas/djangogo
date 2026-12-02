package djangogo

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/db_utils/tests.py::ConnectionHandlerTests.test_connection_handler_no_databases
//
// Go: there is no dummy backend. Without a database, or with a default
// database without a DSN, the application opens no database and has no
// handle.
func TestDBUtilsConnectionHandlerNoDatabases(t *testing.T) {
	for _, s := range []conf.Settings{
		{SecretKey: "k"},
		{SecretKey: "k", Databases: map[string]conf.Database{conf.DefaultDatabaseAlias: {}}},
	} {
		app, err := New(s)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		djangotest.AssertEqual(t, app.Database(conf.DefaultDatabaseAlias) == nil, true)
	}
}

// No Go counterpart: tests/db_utils/tests.py::ConnectionHandlerTests.test_no_default_database:
// Settings.Database is the default database, so the default alias always
// exists.

// No Go counterpart: tests/db_utils/tests.py::ConnectionHandlerTests.test_databases_property:
// the property is a Python alias kept for backwards compatibility.

// Ported from Django: tests/db_utils/tests.py::ConnectionHandlerTests.test_nonexistent_alias
//
// Go: Application.Database returns nil for an unknown alias, and a queryset
// that a router sends to one fails with orm.ConnectionDoesNotExistError.
func TestDBUtilsConnectionHandlerNonexistentAlias(t *testing.T) {
	app, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:dbutils?mode=memory&cache=shared"},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	djangotest.AssertEqual(t, app.Database("nonexistent") == nil, true)
	err = &orm.ConnectionDoesNotExistError{Alias: "nonexistent"}
	djangotest.AssertEqual(t, err.Error(), "The connection 'nonexistent' doesn't exist.")
}

// Ported from Django: tests/db_utils/tests.py::DatabaseErrorWrapperTests.test_reraising_backend_specific_database_exception
//
// Go: the error of the statement wraps the error of the driver, which
// carries the SQLSTATE and the primary message.
func TestDBUtilsReraisingBackendSpecificDatabaseException(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL test")
		}
		_, err := db.Exec(context.Background(), `DROP TABLE "X"`)
		if err == nil || !strings.Contains(err.Error(), `table "X" does not exist`) {
			t.Fatalf("Exec error = %v; want the message %q", err, `table "X" does not exist`)
		}
		var pe *pgconn.PgError
		djangotest.AssertEqual(t, errors.As(err, &pe), true)
		djangotest.AssertNotEqual(t, pe.Code, "")
		djangotest.AssertNotEqual(t, pe.Message, "")
	})
}

// Ported from Django: tests/db_utils/tests.py::LoadBackendTests.test_load_backend_invalid_name
//
// Go: a driver names the backend, and Settings.Validate reports an unknown
// one with the drivers there are.
func TestDBUtilsLoadBackendInvalidName(t *testing.T) {
	s := conf.Settings{Database: conf.Database{Driver: "foo"}}
	problems := s.Validate()
	djangotest.AssertEqual(t, len(problems), 1)
	djangotest.AssertEqual(t, problems[0].Msg,
		`The DATABASES setting names the unknown driver "foo" for the database "default"; the drivers are "sqlite" and "postgres".`)
}
