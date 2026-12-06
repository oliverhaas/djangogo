package orm_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
)

// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_nodb_cursor: Go has no _nodb_cursor; the database to connect to is in the DSN.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_nodb_cursor_raises_postgres_authentication_failure: Go has no _nodb_cursor; the database to connect to is in the DSN.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_nodb_cursor_reraise_exceptions: Go has no _nodb_cursor; the database to connect to is in the DSN.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_database_name_too_long: the DSN names the database, and the server checks the name.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_database_name_empty: the DSN names the database, and the driver checks it.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_service_name: the driver reads a service of the DSN itself.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_service_name_default_db: the driver reads a service of the DSN itself.
// Go: tests/backends/postgresql/tests.py::Tests.test_connect_and_rollback is TestConnectAndRollback in django_backends_options_test.go, with conf.Database.TimeZone.
// Go: tests/backends/postgresql/tests.py::Tests.test_connect_pool is TestConnectPool in django_backends_pool_test.go, with the pool settings of conf.Database.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_connect_pool_set_to_true: database/sql always pools the connections; conf.Database holds its limits, so there is no pool switch.
// Go: tests/backends/postgresql/tests.py::Tests.test_connect_pool_with_timezone is TestConnectPoolWithTimezone in django_backends_options_test.go, with conf.Database.TimeZone.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_pooling_health_checks: database/sql checks the connections of its pool.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_cannot_open_new_connection_in_atomic_block: Atomic holds one connection of the pool for its whole block.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_pooling_not_support_persistent_connections: Go has no CONN_MAX_AGE; database/sql pools the connections.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_connect_pool_setting_ignored_for_psycopg2: Go has one PostgreSQL driver, pgx.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_connect_server_side_binding: pgx always binds parameters on the server.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_connect_custom_cursor_factory: Go has no cursor objects.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_connect_no_is_usable_checks: database/sql checks the connections of its pool.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_client_encoding_utf8_enforce: pgx always uses UTF-8 as the client encoding.

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_connect_non_autocommit
//
// The connection wrapper shouldn't believe that autocommit is enabled after
// setting the time zone when AUTOCOMMIT is False (#21452). Go: there is no
// AUTOCOMMIT setting, as a pool hands out connections in autocommit mode;
// Begin binds a context to a transaction on one of them.
func TestBackendsPostgreSQLConnectNonAutocommit(t *testing.T) {
	db := djangotest.NewPostgresDB(t)
	ctx, err := db.Begin(context.Background())
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() {
		if err := db.Rollback(ctx); err != nil {
			t.Errorf("Rollback: %v", err)
		}
	}()
	// Open a database connection.
	rows, err := db.QueryRows(ctx, "SHOW TIME ZONE")
	if err != nil {
		t.Fatalf("SHOW TIME ZONE: %v", err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, db.GetAutocommit(ctx), false)
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_select_ascii_array
// Go: database/sql scans no arrays, so the query selects the first element.
func TestBackendsPostgreSQLSelectASCIIArray(t *testing.T) {
	bkAssertSelectArray(t, []string{"awef"})
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_select_unicode_array
// Go: database/sql scans no arrays, so the query selects the first element.
func TestBackendsPostgreSQLSelectUnicodeArray(t *testing.T) {
	bkAssertSelectArray(t, []string{"ᄲawef"})
}

// bkAssertSelectArray sends a as a text[] parameter and checks that its
// first element comes back, Django's Tests._select.
func bkAssertSelectArray(t *testing.T, a []string) {
	t.Helper()
	db := djangotest.NewPostgresDB(t)
	var got string
	bkQueryRow(t, db, "SELECT (?::text[])[1]", []any{a}, &got)
	djangotest.AssertEqual(t, got, a[0])
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_lookup_cast
// Go: LookupSQL writes the whole condition where Django's lookup_cast gives
// the format of its left side.
func TestBackendsPostgreSQLLookupCast(t *testing.T) {
	for _, lookup := range []string{
		"iexact", "contains", "icontains", "startswith", "istartswith", "endswith", "iendswith", "regex", "iregex",
	} {
		sql, ok := postgres.Dialect{}.LookupSQL(lookup, "CharField", `"name"`, "$1")
		if !ok || !strings.Contains(sql, "::text") {
			t.Errorf("LookupSQL(%q) = %q, %v, want a cast to text", lookup, sql, ok)
		}
	}
}

// Ported from Django: tests/backends/postgresql/tests.py::Tests.test_lookup_cast_isnull_noop
// Go: LookupSQL declines isnull, so the generic IS NULL condition applies
// to the column as it is.
func TestBackendsPostgreSQLLookupCastIsnullNoop(t *testing.T) {
	for _, fieldType := range []string{"CharField", "EmailField", "TextField"} {
		if sql, ok := (postgres.Dialect{}).LookupSQL("isnull", fieldType, `"name"`, "$1"); ok {
			t.Errorf("LookupSQL(isnull, %s) = %q, want no SQL of the dialect", fieldType, sql)
		}
	}
}

// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_correct_extraction_psycopg_version: Go has no psycopg; the module pins the pgx version.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_copy_to_expert_cursors: Go has no cursor objects and no COPY wrapper.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_copy_cursors: Go has no cursor objects and no COPY wrapper.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_get_database_version: Go keeps no server version on the connection.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_check_database_version_supported: Go does not check the version of the server; NewDB opens no connection.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_compose_sql_when_no_connection: Go has no compose_sql; the driver binds the parameters.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_bypass_timezone_configuration: Go has no _configure_timezone to override; postgres.TimeZone sends the zone in the startup message of a connection, so no statement and no commit sets it.
// No Go counterpart: tests/backends/postgresql/tests.py::Tests.test_bypass_role_configuration: Go has no DatabaseWrapper to subclass; the role comes from Database.AssumeRole alone.

// unnestBulkCreate runs the BulkCreate of objs with opts on db, checks that
// it is one statement and returns its SQL.
func unnestBulkCreate[T any](t *testing.T, db *orm.DB, objs []*T, opts ...orm.BulkOption) string {
	t.Helper()
	capture := djangotest.CaptureQueries(db)
	err := orm.Query[T](db).BulkCreate(context.Background(), objs, opts...)
	capture.Stop()
	if err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
	queries := capture.Queries()
	if len(queries) != 1 {
		t.Fatalf("BulkCreate ran %d queries, want 1", len(queries))
	}
	return queries[0].SQL
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_single_object
func TestBackendsPostgreSQLUnnestSingleObject(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkSquareModels()...)
	sql := unnestBulkCreate(t, db, []*bkSquare{{Root: 2, Square: 4}})
	if strings.Contains(sql, "UNNEST") {
		t.Errorf("SQL = %q, want no UNNEST", sql)
	}
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_non_literal
// Go: a struct field cannot hold RawSQL; AssignTo gives the object the
// expression, as Django's model attribute holds it.
func TestBackendsPostgreSQLUnnestNonLiteral(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkSquareModels()...)
	squares := []*bkSquare{{Root: 2}, {Root: 3, Square: 9}}
	sql := unnestBulkCreate(t, db, squares, orm.AssignTo(squares[0], "square", orm.RawSQL("?", 4)))
	if strings.Contains(sql, "UNNEST") {
		t.Errorf("SQL = %q, want no UNNEST", sql)
	}
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_unnest_eligible
func TestBackendsPostgreSQLUnnestEligible(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkSquareModels()...)
	sql := unnestBulkCreate(t, db, []*bkSquare{{Root: 2, Square: 4}, {Root: 3, Square: 9}})
	if !strings.Contains(sql, "UNNEST") {
		t.Errorf("SQL = %q, want UNNEST", sql)
	}
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_unnest_eligible_db_default
func TestBackendsPostgreSQLUnnestEligibleDBDefault(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkSquareModels()...)
	squares := []*bkSquare{{Root: 3}, {Root: 3}}
	sql := unnestBulkCreate(t, db, squares)
	if !strings.Contains(sql, "UNNEST") {
		t.Errorf("SQL = %q, want UNNEST", sql)
	}
	djangotest.AssertEqual(t, []int{squares[0].Square, squares[1].Square}, []int{9, 9})
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_unnest_eligible_foreign_keys
func TestBackendsPostgreSQLUnnestEligibleForeignKeys(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkModels()...)
	reporter := create(t, db, &bkReporter{})
	today := time.Now().UTC().Truncate(24 * time.Hour)
	articles := []*bkArticle{
		{PubDate: today, Reporter: fkOf(reporter)},
		{PubDate: today, Reporter: fkOf(reporter)},
	}
	sql := unnestBulkCreate(t, db, articles)
	if !strings.Contains(sql, "UNNEST") {
		t.Errorf("SQL = %q, want UNNEST", sql)
	}
	for i, article := range articles {
		if got, ok := article.Reporter.Object(); !ok || got != reporter {
			t.Errorf("articles[%d].Reporter = %v, %v, want the reporter", i, got, ok)
		}
	}
}

// Ported from Django: tests/backends/postgresql/test_compilation.py::BulkCreateUnnestTests.test_parametrized_db_type
// Go: there is no DataError, so the test checks that the database refuses
// the value that is longer than its column.
func TestBackendsPostgreSQLParametrizedDBType(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkModels()...)
	err := orm.Query[bkReporter](db).BulkCreate(context.Background(), []*bkReporter{
		{},
		{FirstName: strings.Repeat("a", 31)},
	})
	if err == nil {
		t.Error("BulkCreate of a first name of 31 characters into varchar(30) succeeded")
	}
}

// Ported from Django: tests/backends/postgresql/test_introspection.py::DatabaseSequenceTests.test_get_sequences
func TestBackendsPostgreSQLGetSequences(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkFlushModels()...)
	ctx := context.Background()
	seqs, err := db.Sequences(ctx, "backends_person")
	if err != nil {
		t.Fatalf("Sequences: %v", err)
	}
	djangotest.AssertEqual(t, seqs, []orm.SequenceInfo{{Name: "backends_person_id_seq", Table: "backends_person", Column: "id"}})
	if _, err := db.Exec(ctx, "ALTER SEQUENCE backends_person_id_seq RENAME TO pers_seq"); err != nil {
		t.Fatalf("ALTER SEQUENCE: %v", err)
	}
	seqs, err = db.Sequences(ctx, "backends_person")
	if err != nil {
		t.Fatalf("Sequences: %v", err)
	}
	djangotest.AssertEqual(t, seqs, []orm.SequenceInfo{{Name: "pers_seq", Table: "backends_person", Column: "id"}})
}

// Ported from Django: tests/backends/postgresql/test_introspection.py::DatabaseSequenceTests.test_get_sequences_old_serial
func TestBackendsPostgreSQLGetSequencesOldSerial(t *testing.T) {
	db := djangotest.NewPostgresDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, "CREATE TABLE testing (serial_field SERIAL);"); err != nil {
		t.Fatalf("CREATE TABLE: %v", err)
	}
	seqs, err := db.Sequences(ctx, "testing")
	if err != nil {
		t.Fatalf("Sequences: %v", err)
	}
	djangotest.AssertEqual(t, seqs, []orm.SequenceInfo{{Name: "testing_serial_field_seq", Table: "testing", Column: "serial_field"}})
}

// Ported from Django: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_prepare_join_on_clause_same_type
// Go: there is no prepare_join_on_clause to call, so the test checks that
// the join over a foreign key, whose columns have the same type, has no
// cast.
func TestBackendsPostgreSQLPrepareJoinOnClauseSameType(t *testing.T) {
	db := djangotest.NewPostgresDB(t, bkModels()...)
	sql, _, err := orm.CompileSelectForTest(orm.Query[bkBook](db).OrderBy("author__name"))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !strings.Contains(sql, " JOIN ") || strings.Contains(sql, "CAST(") {
		t.Errorf("SQL = %q, want a join without a cast", sql)
	}
}

// No Go counterpart: tests/backends/postgresql/test_operations.py::PostgreSQLOperationsTests.test_prepare_join_on_clause_different_types: Go has no prepare_join_on_clause; only a generic relation joins columns of different types, and its join casts with CastJoinColumns.

// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_sql_table_creation_suffix_with_none_settings: Go has no test database creation; djangotest opens its own schemas.
// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_sql_table_creation_suffix_with_encoding: Go has no test database creation; djangotest opens its own schemas.
// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_sql_table_creation_suffix_with_template: Go has no test database creation; djangotest opens its own schemas.
// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_sql_table_creation_suffix_with_encoding_and_template: Go has no test database creation; djangotest opens its own schemas.
// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_sql_table_creation_raises_with_collation: Go has no test database creation; djangotest opens its own schemas.
// No Go counterpart: tests/backends/postgresql/test_creation.py::DatabaseCreationTests.test_create_test_db: Go has no test database creation; djangotest opens its own schemas.
