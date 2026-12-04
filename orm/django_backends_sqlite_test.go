package orm_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// bkItem is Django's backends.Item.
type bkItem struct {
	ID           int64
	Name         string `orm:"max_length=30"`
	Date         orm.Date
	Time         orm.Time
	LastModified time.Time
}

// Meta sets the table name of Django's backends.Item.
func (bkItem) Meta() orm.Meta { return orm.Meta{Table: "backends_item"} }

// Ported from Django: tests/backends/sqlite/tests.py::Tests.test_aggregation
func TestBackendsSQLiteAggregation(t *testing.T) {
	db := djangotest.NewDB(t, djangotest.App("backends", &bkItem{}))
	ctx := context.Background()
	const msg = "You cannot use Sum, Avg, StdDev, and Variance aggregations on date/time fields in sqlite3 since date/time is saved as text."
	aggregates := map[string]func(arg any) orm.Expr{
		"Sum":      orm.Sum,
		"Avg":      orm.Avg,
		"Variance": func(arg any) orm.Expr { return orm.Variance(arg, false) },
		"StdDev":   func(arg any) orm.Expr { return orm.StdDev(arg, false) },
	}
	for name, aggregate := range aggregates {
		t.Run(name, func(t *testing.T) {
			for _, field := range []string{"time", "date", "last_modified"} {
				_, err := orm.Query[bkItem](db).Aggregate(ctx, "result", aggregate(field))
				assertErrorContains(t, err, msg)
			}
			_, err := orm.Query[bkItem](db).Aggregate(ctx,
				"complex", aggregate("last_modified").Add(aggregate("last_modified")))
			assertErrorContains(t, err, msg)
		})
	}
}

// No Go counterpart: tests/backends/sqlite/tests.py::Tests.test_distinct_aggregation: Go has no Aggregate base type to subclass; TestAggregationRaisesErrorOnMultipleArgumentDistinct covers the distinct StringAgg that SQLite refuses.

// Ported from Django: tests/backends/sqlite/tests.py::Tests.test_distinct_aggregation_multiple_args_no_distinct
// Go: StringAgg is the aggregate of two arguments, and the test runs it, as
// there is no check_expression_support to call.
func TestBackendsSQLiteDistinctAggregationMultipleArgsNoDistinct(t *testing.T) {
	db := djangotest.NewDB(t, bkFlushModels()...)
	create(t, db, &bkPerson{FirstName: "John", LastName: "Doe"})
	res, err := orm.Query[bkPerson](db).Aggregate(context.Background(),
		"names", orm.StringAgg("first_name", orm.Value(",")))
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	djangotest.AssertEqual(t, res["names"], any("John"))
}

// No Go counterpart: tests/backends/sqlite/tests.py::Tests.test_memory_db_test_name: Go has no test database creation; djangotest opens its own databases.

// Ported from Django: tests/backends/sqlite/tests.py::Tests.test_regexp_function
func TestBackendsSQLiteRegexpFunction(t *testing.T) {
	db := djangotest.NewDB(t)
	tests := []struct {
		value, pattern any
		want           sql.NullBool
	}{
		{"test", `[0-9]+`, sql.NullBool{Bool: false, Valid: true}},
		{"test", `[a-z]+`, sql.NullBool{Bool: true, Valid: true}},
		{"test", nil, sql.NullBool{}},
		{nil, `[a-z]+`, sql.NullBool{}},
		{nil, nil, sql.NullBool{}},
	}
	for _, tt := range tests {
		var got sql.NullBool
		bkQueryRow(t, db, "SELECT ? REGEXP ?", []any{tt.value, tt.pattern}, &got)
		if got != tt.want {
			t.Errorf("%v REGEXP %v = %+v, want %+v", tt.value, tt.pattern, got, tt.want)
		}
	}
}

// Ported from Django: tests/backends/sqlite/tests.py::Tests.test_pathlib_name
// Go: the name is a file path string, and Ping stands in for
// ensure_connection.
func TestBackendsSQLitePathlibName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Errorf("%s is no regular file", path)
	}
}

// No Go counterpart: tests/backends/sqlite/tests.py::Tests.test_check_database_version_supported: the SQLite engine is compiled into the driver, so its version is fixed.

// Ported from Django: tests/backends/sqlite/tests.py::Tests.test_init_command
// Go: the driver runs each _pragma of the DSN on a new connection, which
// stands in for the init_command option.
func TestBackendsSQLiteInitCommand(t *testing.T) {
	db, err := sqlite.Open(":memory:?_pragma=synchronous(3)&_pragma=cache_size(2000)")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	var synchronous, cacheSize int
	if err := db.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&synchronous); err != nil {
		t.Fatalf("PRAGMA synchronous: %v", err)
	}
	djangotest.AssertEqual(t, synchronous, 3)
	if err := db.QueryRowContext(ctx, "PRAGMA cache_size").Scan(&cacheSize); err != nil {
		t.Fatalf("PRAGMA cache_size: %v", err)
	}
	djangotest.AssertEqual(t, cacheSize, 2000)
}

// Ported from Django: tests/backends/sqlite/tests.py::SchemaTests.test_autoincrement
// Go: the dialect's CREATE TABLE statement stands in for the SQL that the
// schema editor collects. It writes the type in upper case and leaves out
// NOT NULL, since an INTEGER PRIMARY KEY is never NULL.
func TestBackendsSQLiteAutoincrement(t *testing.T) {
	db := djangotest.NewDB(t, bkSquareModels()...)
	square, ok := db.Registry().ModelOf(bkSquare{})
	if !ok {
		t.Fatal("bkSquare not registered")
	}
	statement := db.Dialect().CreateTableSQL(square)
	match := regexp.MustCompile(`"id" ([^,]+),`).FindStringSubmatch(statement)
	if match == nil {
		t.Fatalf("no id column in %q", statement)
	}
	djangotest.AssertEqual(t, match[1], "INTEGER PRIMARY KEY AUTOINCREMENT")
}

// Ported from Django: tests/backends/sqlite/tests.py::SchemaTests.test_disable_constraint_checking_failure_disallowed
func TestBackendsSQLiteDisableConstraintCheckingFailureDisallowed(t *testing.T) {
	db := djangotest.NewDB(t)
	const msg = "SQLite schema editor cannot be used while foreign key " +
		"constraint checks are enabled. Make sure to disable them " +
		"before entering a transaction.atomic() context because " +
		"SQLite does not support disabling them in the middle of " +
		"a multi-statement transaction."
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		return migrations.WithSchemaEditor(ctx, db, func(*migrations.SchemaEditor) error { return nil })
	})
	djangotest.AssertErrorIs(t, err, migrations.ErrForeignKeyChecksEnabled)
	djangotest.AssertErrorContains(t, err, msg)
}

// Ported from Django: tests/backends/sqlite/tests.py::SchemaTests.test_constraint_checks_disabled_atomic_allowed
// Go: ConstraintChecksDisabled takes a function, where Django's is a context
// manager, and its context holds the connection whose checks it turned off.
func TestBackendsSQLiteConstraintChecksDisabledAtomicAllowed(t *testing.T) {
	db := djangotest.NewDB(t)
	ctx := context.Background()
	err := db.ConstraintChecksDisabled(ctx, func(ctx context.Context) error {
		return db.Atomic(ctx, func(ctx context.Context) error {
			err := migrations.WithSchemaEditor(ctx, db, func(*migrations.SchemaEditor) error {
				if bkForeignKeysOn(ctx, t, db) {
					t.Error("the foreign key checks are on in the schema editor")
				}
				return nil
			})
			if err != nil {
				return err
			}
			if bkForeignKeysOn(ctx, t, db) {
				t.Error("the foreign key checks are on after the schema editor")
			}
			return nil
		})
	})
	if err != nil {
		t.Fatalf("ConstraintChecksDisabled: %v", err)
	}
	if !bkForeignKeysOn(ctx, t, db) {
		t.Error("the foreign key checks are off after ConstraintChecksDisabled")
	}
}

// bkForeignKeysOn reports whether the foreign key checks of the SQLite
// connection that db uses for ctx are on.
func bkForeignKeysOn(ctx context.Context, t *testing.T, db *orm.DB) bool {
	t.Helper()
	rows, err := db.QueryRows(ctx, "PRAGMA foreign_keys")
	if err != nil {
		t.Fatalf("PRAGMA foreign_keys: %v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("PRAGMA foreign_keys: no row: %v", rows.Err())
	}
	var on int
	if err := rows.Scan(&on); err != nil {
		t.Fatalf("PRAGMA foreign_keys: scan: %v", err)
	}
	return on == 1
}

// Ported from Django: tests/backends/sqlite/tests.py::LastExecutedQueryTest.test_no_interpolation
// Go: CaptureQueries stands in for connection.queries, which needs no DEBUG.
func TestBackendsSQLiteNoInterpolation(t *testing.T) {
	db := djangotest.NewDB(t)
	query := "SELECT strftime('%Y', 'now');"
	qc := djangotest.CaptureQueries(db)
	_, err := db.Exec(context.Background(), query)
	qc.Stop()
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	queries := qc.Queries()
	if len(queries) == 0 {
		t.Fatal("no query captured")
	}
	djangotest.AssertEqual(t, queries[len(queries)-1].SQL, query)
}

// No Go counterpart: tests/backends/sqlite/tests.py::LastExecutedQueryTest.test_parameter_quoting: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.
// No Go counterpart: tests/backends/sqlite/tests.py::LastExecutedQueryTest.test_large_number_of_parameters: database/sql sends the SQL and its arguments apart, so Go has no last_executed_query.

// Ported from Django: tests/backends/sqlite/tests.py::EscapingChecks.test_parameter_escaping
func TestBackendsSQLiteParameterEscaping(t *testing.T) {
	db := djangotest.NewDB(t)
	var seconds int64
	bkQueryRow(t, db, "select strftime('%s', date('now'))", nil, &seconds)
	if seconds == 0 {
		t.Errorf("strftime('%%s', date('now')) = 0, want a non-zero integer")
	}
}

// No Go counterpart: tests/backends/sqlite/tests.py::EscapingChecksDebug.test_parameter_escaping: DEBUG adds no cursor wrapper in Go, so EscapingChecks covers it.

// Ported from Django: tests/backends/sqlite/tests.py::ThreadSharing.test_database_sharing_in_threads
// Go: the pool of database/sql serves every goroutine, so there are no
// connections of a thread to close.
func TestBackendsSQLiteDatabaseSharingInThreads(t *testing.T) {
	db := djangotest.NewDB(t, bkDBConstraintModels()...)
	createObject := func() error {
		return orm.Query[bkObject](db).Create(context.Background(), &bkObject{})
	}
	if err := createObject(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	done := make(chan error)
	go func() { done <- createObject() }()
	if err := <-done; err != nil {
		t.Fatalf("Create in a goroutine: %v", err)
	}
	n, err := orm.Query[bkObject](db).Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	djangotest.AssertEqual(t, n, int64(2))
}

// No Go counterpart: tests/backends/sqlite/tests.py::TestTransactionMode.test_default_transaction_mode: Go has no transaction_mode option, and the query hooks do not see BEGIN and COMMIT.
// No Go counterpart: tests/backends/sqlite/tests.py::TestTransactionMode.test_invalid_transaction_mode: Go has no transaction_mode option.
// No Go counterpart: tests/backends/sqlite/tests.py::TestTransactionMode.test_valid_transaction_modes: Go has no transaction_mode option; the driver's _txlock DSN parameter sets the BEGIN mode.

// bkAssertUnsupportedTrunc runs query, a call of a truncation function of
// the SQLite backend with an unknown kind, and checks its error.
func bkAssertUnsupportedTrunc(t *testing.T, query string) {
	t.Helper()
	db := djangotest.NewDB(t)
	// The driver reports the error of the function from Query or from Next.
	rows, err := db.QueryRows(context.Background(), query)
	if err == nil {
		defer rows.Close()
		if rows.Next() {
			t.Errorf("%s returned a row", query)
		}
		err = rows.Err()
	}
	assertErrorContains(t, err, "Unsupported lookup type: 'unknown-lookup'")
}

// Ported from Django: tests/backends/sqlite/test_functions.py::FunctionTests.test_sqlite_date_trunc
// Go: the test calls the SQL function, since the Go function is not exported.
func TestBackendsSQLiteDateTrunc(t *testing.T) {
	bkAssertUnsupportedTrunc(t, "SELECT django_date_trunc('unknown-lookup', '2005-08-11', NULL, NULL)")
}

// Ported from Django: tests/backends/sqlite/test_functions.py::FunctionTests.test_sqlite_datetime_trunc
// Go: the test calls the SQL function, since the Go function is not exported.
func TestBackendsSQLiteDatetimeTrunc(t *testing.T) {
	bkAssertUnsupportedTrunc(t, "SELECT django_datetime_trunc('unknown-lookup', '2005-08-11 1:00:00', NULL, NULL)")
}

// Ported from Django: tests/backends/sqlite/test_functions.py::FunctionTests.test_sqlite_time_trunc
// Go: the test calls the SQL function, since the Go function is not exported.
func TestBackendsSQLiteTimeTrunc(t *testing.T) {
	bkAssertUnsupportedTrunc(t, "SELECT django_time_trunc('unknown-lookup', '2005-08-11 1:00:00', NULL, NULL)")
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::IntrospectionTests.test_get_primary_key_column
func TestBackendsSQLiteGetPrimaryKeyColumn(t *testing.T) {
	db := djangotest.NewDB(t)
	ctx := context.Background()
	for _, tt := range [][2]string{
		{"id", "id"},
		{"[id]", "id"},
		{"`id`", "id"},
		{`"id"`, "id"},
		{"[id col]", "id col"},
		{"`id col`", "id col"},
		{`"id col"`, "id col"},
	} {
		t.Run(tt[0], func(t *testing.T) {
			if _, err := db.Exec(ctx, "CREATE TABLE test_primary ("+tt[0]+" int PRIMARY KEY NOT NULL)"); err != nil {
				t.Fatalf("CREATE TABLE: %v", err)
			}
			defer func() {
				if _, err := db.Exec(ctx, "DROP TABLE test_primary"); err != nil {
					t.Fatalf("DROP TABLE: %v", err)
				}
			}()
			got, err := db.PrimaryKeyColumns(ctx, "test_primary")
			if err != nil {
				t.Fatalf("PrimaryKeyColumns: %v", err)
			}
			djangotest.AssertEqual(t, got, []string{tt[1]})
		})
	}
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::IntrospectionTests.test_get_primary_key_column_pk_constraint
func TestBackendsSQLiteGetPrimaryKeyColumnPKConstraint(t *testing.T) {
	db := djangotest.NewDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `
		CREATE TABLE test_primary(
			id INTEGER NOT NULL,
			created DATE,
			PRIMARY KEY(id)
		)`); err != nil {
		t.Fatalf("CREATE TABLE: %v", err)
	}
	defer func() {
		if _, err := db.Exec(ctx, "DROP TABLE test_primary"); err != nil {
			t.Fatalf("DROP TABLE: %v", err)
		}
	}()
	got, err := db.PrimaryKeyColumns(ctx, "test_primary")
	if err != nil {
		t.Fatalf("PrimaryKeyColumns: %v", err)
	}
	djangotest.AssertEqual(t, got, []string{"id"})
}

// bkParseCase is a definition of Django's ParsingTests: its SQL, the name of
// its table constraint and the columns its constraint covers.
type bkParseCase struct {
	sql     string
	name    string
	columns []string
}

// bkAssertParsed parses each definition and checks its constraint name, and
// that it has a unique constraint when unique is set and a check constraint
// when check is set, of the columns of the case, and none otherwise.
func bkAssertParsed(t *testing.T, cases []bkParseCase, unique, check bool) {
	t.Helper()
	for _, tt := range cases {
		name, gotUnique, gotCheck := orm.ParseSQLiteDefinitionForTest(tt.sql, tt.columns)
		djangotest.AssertEqual(t, name, tt.name)
		var wantUnique, wantCheck *orm.ConstraintInfo
		if unique {
			wantUnique = &orm.ConstraintInfo{Columns: tt.columns, Unique: true}
		}
		if check {
			wantCheck = &orm.ConstraintInfo{Columns: tt.columns, Check: true}
		}
		djangotest.AssertEqual(t, gotUnique, wantUnique)
		djangotest.AssertEqual(t, gotCheck, wantCheck)
	}
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_unique_column
func TestBackendsSQLiteParseUniqueColumn(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `"ref" integer UNIQUE,`, columns: []string{"ref"}},
		{sql: `ref integer UNIQUE,`, columns: []string{"ref"}},
		{sql: `"customname" integer UNIQUE,`, columns: []string{"customname"}},
		{sql: `customname integer UNIQUE,`, columns: []string{"customname"}},
	}, true, false)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_unique_constraint
func TestBackendsSQLiteParseUniqueConstraint(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `CONSTRAINT "ref" UNIQUE ("ref"),`, name: "ref", columns: []string{"ref"}},
		{sql: `CONSTRAINT ref UNIQUE (ref),`, name: "ref", columns: []string{"ref"}},
		{sql: `CONSTRAINT "customname1" UNIQUE ("customname2"),`, name: "customname1", columns: []string{"customname2"}},
		{sql: `CONSTRAINT customname1 UNIQUE (customname2),`, name: "customname1", columns: []string{"customname2"}},
	}, true, false)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_unique_constraint_multicolumn
func TestBackendsSQLiteParseUniqueConstraintMulticolumn(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `CONSTRAINT "ref" UNIQUE ("ref", "customname"),`, name: "ref", columns: []string{"ref", "customname"}},
		{sql: `CONSTRAINT ref UNIQUE (ref, customname),`, name: "ref", columns: []string{"ref", "customname"}},
	}, true, false)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_check_column
func TestBackendsSQLiteParseCheckColumn(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `"ref" varchar(255) CHECK ("ref" != 'test'),`, columns: []string{"ref"}},
		{sql: `ref varchar(255) CHECK (ref != 'test'),`, columns: []string{"ref"}},
		{sql: `"customname1" varchar(255) CHECK ("customname2" != 'test'),`, columns: []string{"customname2"}},
		{sql: `customname1 varchar(255) CHECK (customname2 != 'test'),`, columns: []string{"customname2"}},
	}, false, true)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_check_constraint
func TestBackendsSQLiteParseCheckConstraint(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `CONSTRAINT "ref" CHECK ("ref" != 'test'),`, name: "ref", columns: []string{"ref"}},
		{sql: `CONSTRAINT ref CHECK (ref != 'test'),`, name: "ref", columns: []string{"ref"}},
		{sql: `CONSTRAINT "customname1" CHECK ("customname2" != 'test'),`, name: "customname1", columns: []string{"customname2"}},
		{sql: `CONSTRAINT customname1 CHECK (customname2 != 'test'),`, name: "customname1", columns: []string{"customname2"}},
	}, false, true)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_check_column_with_operators_and_functions
func TestBackendsSQLiteParseCheckColumnWithOperatorsAndFunctions(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `"ref" integer CHECK ("ref" BETWEEN 1 AND 10),`, columns: []string{"ref"}},
		{sql: `"ref" varchar(255) CHECK ("ref" LIKE 'test%'),`, columns: []string{"ref"}},
		{sql: `"ref" varchar(255) CHECK (LENGTH(ref) > "max_length"),`, columns: []string{"ref", "max_length"}},
	}, false, true)
}

// Ported from Django: tests/backends/sqlite/test_introspection.py::ParsingTests.test_check_and_unique_column
func TestBackendsSQLiteParseCheckAndUniqueColumn(t *testing.T) {
	bkAssertParsed(t, []bkParseCase{
		{sql: `"ref" varchar(255) CHECK ("ref" != 'test') UNIQUE,`, columns: []string{"ref"}},
		{sql: `ref varchar(255) UNIQUE CHECK (ref != 'test'),`, columns: []string{"ref"}},
	}, true, true)
}

// Ported from Django: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_bulk_batch_size
// Go: there is no bulk_batch_size to call, so the test counts the INSERT
// statements of BulkCreate at the limit and one row past it. The cases of no
// fields and of a composite primary key have no counterpart.
func TestBackendsSQLiteBulkBatchSize(t *testing.T) {
	db := djangotest.NewDB(t, bkFlushModels()...)
	ctx := context.Background()
	tags := func(n int) []*bkTag {
		objs := make([]*bkTag, n)
		for i := range objs {
			objs[i] = &bkTag{Name: "tag"}
		}
		return objs
	}
	people := func(n int) []*bkPerson {
		objs := make([]*bkPerson, n)
		for i := range objs {
			objs[i] = &bkPerson{FirstName: "John", LastName: "Doe"}
		}
		return objs
	}
	// A tag has one column besides its generated key, a person two.
	oneColumn := bkMaxBatchRows(t, db, 1)
	twoColumns := bkMaxBatchRows(t, db, 2)
	djangotest.AssertEqual(t, twoColumns, oneColumn/2)
	for _, tt := range []struct {
		n, want int
		create  func(int) error
	}{
		{oneColumn, 1, func(n int) error { return orm.Query[bkTag](db).BulkCreate(ctx, tags(n)) }},
		{oneColumn + 1, 2, func(n int) error { return orm.Query[bkTag](db).BulkCreate(ctx, tags(n)) }},
		{twoColumns, 1, func(n int) error { return orm.Query[bkPerson](db).BulkCreate(ctx, people(n)) }},
		{twoColumns + 1, 2, func(n int) error { return orm.Query[bkPerson](db).BulkCreate(ctx, people(n)) }},
	} {
		djangotest.AssertNumQueries(t, db, tt.want, func() {
			if err := tt.create(tt.n); err != nil {
				t.Fatalf("BulkCreate of %d rows: %v", tt.n, err)
			}
		})
	}
}

// bkMaxBatchRows returns the rows of ncols columns that fit into one
// statement on db, Django's max_query_params // len(fields).
func bkMaxBatchRows(t *testing.T, db *orm.DB, ncols int) int {
	t.Helper()
	features, ok := db.Dialect().(orm.FeatureDialect)
	if !ok || features.Features().MaxQueryParams == 0 {
		t.Fatal("the dialect caps no parameters")
	}
	return features.Features().MaxQueryParams / ncols
}

// No Go counterpart: tests/backends/sqlite/test_operations.py::SQLiteOperationsTests.test_bulk_batch_size_respects_variable_limit: database/sql gives no access to sqlite3_limit, and MaxQueryParams is a fixed feature of the dialect.

// No Go counterpart: tests/backends/sqlite/test_features.py::FeaturesTests.test_supports_json_field_operational_error: the SQLite engine is compiled into the driver with JSON support, so Features does not probe for it.
// No Go counterpart: tests/backends/sqlite/test_features.py::FeaturesTests.test_max_query_params_respects_variable_limit: database/sql gives no access to sqlite3_limit, and MaxQueryParams is a fixed feature of the dialect.
// No Go counterpart: tests/backends/sqlite/test_features.py::FeaturesTests.test_max_query_params_without_established_connection: MaxQueryParams is a fixed feature of the dialect and needs no connection.

// No Go counterpart: tests/backends/sqlite/test_creation.py::TestDbSignatureTests.test_custom_test_name: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/sqlite/test_creation.py::TestDbSignatureTests.test_get_test_db_clone_settings_name: Go has no test database cloning for parallel test processes.
// No Go counterpart: tests/backends/sqlite/test_creation.py::TestDbSignatureTests.test_get_test_db_clone_settings_not_supported: Go has no test database cloning for parallel test processes.
