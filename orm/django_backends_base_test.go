package orm_test

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/backends/test_utils.py::TestUtils.test_truncate_name
// Go: Django's length None is 0 and its default hash_len is 4. The orm
// shortens the names of indexes and constraints, but not the default
// table name of a model, which Django shortens with the max_name_length of
// the default connection: a Registry has no dialect, and one Registry
// serves databases of different dialects.
func TestBackendsUtilsTruncateName(t *testing.T) {
	djangotest.AssertEqual(t, orm.TruncateName("some_table", 10, 4), "some_table")
	djangotest.AssertEqual(t, orm.TruncateName("some_long_table", 10, 4), "some_la38a")
	djangotest.AssertEqual(t, orm.TruncateName("some_long_table", 10, 3), "some_loa38")
	djangotest.AssertEqual(t, orm.TruncateName("some_long_table", 0, 4), "some_long_table")
	// "user"."table" syntax
	djangotest.AssertEqual(t, orm.TruncateName(`username"."some_table`, 10, 4), `username"."some_table`)
	djangotest.AssertEqual(t, orm.TruncateName(`username"."some_long_table`, 10, 4), `username"."some_la38a`)
	djangotest.AssertEqual(t, orm.TruncateName(`username"."some_long_table`, 10, 3), `username"."some_loa38`)
}

// Ported from Django: tests/backends/test_utils.py::TestUtils.test_split_identifier
func TestBackendsUtilsSplitIdentifier(t *testing.T) {
	for _, tt := range [][3]string{
		{"some_table", "", "some_table"},
		{`"some_table"`, "", "some_table"},
		{`namespace"."some_table`, "namespace", "some_table"},
		{`"namespace"."some_table"`, "namespace", "some_table"},
	} {
		namespace, name := orm.SplitIdentifier(tt[0])
		djangotest.AssertEqual(t, [2]string{namespace, name}, [2]string{tt[1], tt[2]})
	}
}

// No Go counterpart: tests/backends/test_utils.py::TestUtils.test_format_number: Go has no format_number; orm.Decimal formats its own digits.

// Ported from Django: tests/backends/test_utils.py::TestUtils.test_split_tzname_delta
// Go: Django's None is the empty string.
func TestBackendsUtilsSplitTZNameDelta(t *testing.T) {
	for _, tt := range []struct {
		tzname string
		want   [3]string
	}{
		{"Asia/Ust+Nera", [3]string{"Asia/Ust+Nera", "", ""}},
		{"Asia/Ust-Nera", [3]string{"Asia/Ust-Nera", "", ""}},
		{"Asia/Ust+Nera-02:00", [3]string{"Asia/Ust+Nera", "-", "02:00"}},
		{"Asia/Ust-Nera+05:00", [3]string{"Asia/Ust-Nera", "+", "05:00"}},
		{"America/Coral_Harbour-01:00", [3]string{"America/Coral_Harbour", "-", "01:00"}},
		{"America/Coral_Harbour+02:30", [3]string{"America/Coral_Harbour", "+", "02:30"}},
		{"UTC+15:00", [3]string{"UTC", "+", "15:00"}},
		{"UTC-04:43", [3]string{"UTC", "-", "04:43"}},
		{"UTC", [3]string{"UTC", "", ""}},
		{"UTC+1", [3]string{"UTC+1", "", ""}},
	} {
		name, sign, offset := orm.SplitTimeZoneName(tt.tzname)
		if got := [3]string{name, sign, offset}; got != tt.want {
			t.Errorf("SplitTimeZoneName(%q) = %q, want %q", tt.tzname, got, tt.want)
		}
	}
}

// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_without_params: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_with_int_params: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_callproc_kparams: database/sql has no callproc; a procedure is called with CALL in SQL.
// No Go counterpart: tests/backends/test_utils.py::CursorWrapperTests.test_unsupported_callproc_kparams_raises_error: database/sql has no callproc; a procedure is called with CALL in SQL.

// The schema editor of Go runs each statement when it makes it and keeps no
// statement objects to rename references in, so the DDL reference tests have
// no counterpart. A subclass of Django's runs the tests that it inherits
// again; they are listed once, under the class that defines them.
//
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::TableTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ColumnsTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::IndexNameTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::IndexNameTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ForeignKeyNameTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_references_index: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_repr: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::StatementTests.test_str: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_references_table: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_references_column: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_table_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_table_references_without_alias: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_rename_column_references: Go keeps no deferred DDL statement objects.
// No Go counterpart: tests/backends/test_ddl_references.py::ExpressionsTests.test_str: Go keeps no deferred DDL statement objects.

// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_repr: Go has no DatabaseWrapper object.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_initialization_class_attributes: Go has no DatabaseWrapper classes; a Dialect value holds the operations of a backend.

// Ported from Django: tests/backends/base/test_base.py::DatabaseWrapperTests.test_initialization_display_name
// Go: the zero Features has no display name, where Django's base class
// says "unknown".
func TestBackendsBaseInitializationDisplayName(t *testing.T) {
	djangotest.AssertEqual(t, orm.Features{}.DisplayName, "")
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		features, ok := db.Dialect().(orm.FeatureDialect)
		if !ok || features.Features().DisplayName == "" {
			t.Errorf("dialect %s has no display name", db.Dialect().Name())
		}
	})
}

// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_get_database_version: Go has no base DatabaseWrapper and keeps no server version.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_check_database_version_supported_with_none_as_database_version: Go does not check the version of the server.
// No Go counterpart: tests/backends/base/test_base.py::DatabaseWrapperTests.test_release_memory_without_garbage_collection: it checks reference cycles of Python's garbage collector.
// logQueries turns the debug log of the statements of db on, Django's
// DEBUG, and returns the collector of its records.
func logQueries(db *orm.DB) *thLogs {
	logs := &thLogs{}
	db.SetQueryLogger(slog.New(logs))
	db.SetQueriesLogged(true)
	return logs
}

// messages returns the messages of the records, Django's cm.output.
func (l *thLogs) messages() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, len(l.records))
	for i, r := range l.records {
		out[i] = r.Message
	}
	return out
}

// createLoggedPerson creates a person inside an atomic block that then
// returns want, with the QueryLog of the returned context.
func createLoggedPerson(t *testing.T, db *orm.DB, want error) context.Context {
	t.Helper()
	ctx := orm.WithQueryLog(context.Background())
	err := db.Atomic(ctx, func(ctx context.Context) error {
		if err := orm.Query[bkPerson](db).Create(ctx, &bkPerson{FirstName: "first", LastName: "last"}); err != nil {
			return err
		}
		return want
	})
	djangotest.AssertErrorIs(t, err, want)
	return ctx
}

// Ported from Django: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_commit_debug_log
// Go: DEBUG is SetQueriesLogged, and the queries_log is the orm.QueryLog
// of the context. database/sql sends the BEGIN on both backends.
func TestBackendsBaseCommitDebugLog(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		logs := logQueries(db)
		queries := orm.QueryLogFrom(createLoggedPerson(t, db, nil)).Queries()
		output := logs.messages()

		if len(queries) < 3 || len(output) == 0 {
			t.Fatalf("queries %v, output %v", queries, output)
		}
		djangotest.AssertEqual(t, queries[len(queries)-3].SQL, "BEGIN")
		assertMatch(t, output[0], `^\(\d+.\d{3}\) BEGIN; args=None; alias=default$`)
		djangotest.AssertEqual(t, queries[len(queries)-1].SQL, "COMMIT")
		assertMatch(t, output[len(output)-1], `^\(\d+.\d{3}\) COMMIT; args=None; alias=default$`)
	})
}

// Ported from Django: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_rollback_debug_log
func TestBackendsBaseRollbackDebugLog(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		logs := logQueries(db)
		queries := orm.QueryLogFrom(createLoggedPerson(t, db, errors.New("Force rollback"))).Queries()
		output := logs.messages()

		if len(queries) == 0 || len(output) == 0 {
			t.Fatalf("queries %v, output %v", queries, output)
		}
		djangotest.AssertEqual(t, queries[len(queries)-1].SQL, "ROLLBACK")
		assertMatch(t, output[len(output)-1], `^\(\d+.\d{3}\) ROLLBACK; args=None; alias=default$`)
	})
}

// Ported from Django: tests/backends/base/test_base.py::DatabaseWrapperLoggingTests.test_no_logs_without_debug
// Go: the DB has a query logger but does not log its statements.
func TestBackendsBaseNoLogsWithoutDebug(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		logs := &thLogs{}
		db.SetQueryLogger(slog.New(logs))
		ctx := createLoggedPerson(t, db, errors.New("Force rollback"))

		djangotest.AssertEqual(t, len(logs.messages()), 0)
		djangotest.AssertEqual(t, len(orm.QueryLogFrom(ctx).Queries()), 0)
	})
}

// No Django test exists: a statement of ExecMany is one entry of the
// queries log, "N times: " and the statement, and one record with the
// parameter sets, as Django's executemany logs it.
func TestBackendsBaseExecManyDebugLog(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		logs := logQueries(db)
		ctx := orm.WithQueryLog(context.Background())
		query := `DELETE FROM "backends_square" WHERE 0=1 AND 0=` + db.Dialect().Placeholder(1)
		if _, err := db.ExecMany(ctx, query, [][]any{{0}, {1}, {2}}); err != nil {
			t.Fatalf("ExecMany: %v", err)
		}
		queries := orm.QueryLogFrom(ctx).Queries()
		output := logs.messages()

		if len(queries) != 1 || len(output) != 1 {
			t.Fatalf("queries %v, output %v", queries, output)
		}
		djangotest.AssertEqual(t, queries[0].SQL, "3 times: "+query)
		djangotest.AssertEqual(t, queries[0].Alias, "default")
		assertMatch(t, output[0], `^\(\d+.\d{3}\) `+regexp.QuoteMeta(query+"; args=[[0] [1] [2]]; alias=default")+`$`)
	})
}

// xwModels returns the models of the execute wrapper tests.
func xwModels() []any {
	return []any{djangotest.App("backends", &bkSquare{}, &bkPerson{})}
}

// xwRecorder is Django's mock_wrapper: an execute wrapper that records the
// statements it sees and runs them.
type xwRecorder struct {
	calls []orm.Execution
}

// wrap records x and calls next.
func (r *xwRecorder) wrap(ctx context.Context, x orm.Execution, next orm.ExecuteFunc) error {
	r.calls = append(r.calls, x)
	return next(ctx, x)
}

// last returns the last statement r saw, failing the test when there is none.
func (r *xwRecorder) last(t *testing.T) orm.Execution {
	t.Helper()
	if len(r.calls) == 0 {
		t.Fatal("the wrapper was not called")
	}
	return r.calls[len(r.calls)-1]
}

// xwCallExecute is Django's call_execute without parameters.
func xwCallExecute(t *testing.T, db *orm.DB) {
	t.Helper()
	if _, err := db.Exec(context.Background(), "SELECT 1"); err != nil {
		t.Fatalf("Exec: %v", err)
	}
}

// xwCallExecuteMany is Django's call_executemany: a DELETE that removes
// nothing, run for three parameter sets.
func xwCallExecuteMany(t *testing.T, db *orm.DB) {
	t.Helper()
	argsList := [][]any{{0}, {1}, {2}}
	if _, err := db.ExecMany(context.Background(), `DELETE FROM "backends_square" WHERE 0=1 AND 0=?`, argsList); err != nil {
		t.Fatalf("ExecMany: %v", err)
	}
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_invoked
// Go: Django's None parameters are nil Args, and the connection of the
// context is the DB field of the Execution.
func TestBackendsExecuteWrapperInvoked(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		var wrapper xwRecorder
		remove := db.AddExecuteWrapper(wrapper.wrap)
		xwCallExecute(t, db)
		remove()
		x := wrapper.last(t)
		if !strings.Contains(x.SQL, "SELECT") {
			t.Errorf("SQL = %q, want a SELECT", x.SQL)
		}
		if x.Args != nil {
			t.Errorf("Args = %v, want nil", x.Args)
		}
		djangotest.AssertEqual(t, x.Many, false)
		djangotest.AssertEqual(t, x.DB, db)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_invoked_many
// Go: database/sql has no executemany; DB.ExecMany runs the statement once
// for each parameter set and passes the wrappers once, with Many set and the
// sets in ArgsList. BulkCreate and BulkUpdate send one statement per batch,
// as Django's do, so the wrappers see each batch with Many unset.
func TestBackendsExecuteWrapperInvokedMany(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		var wrapper xwRecorder
		remove := db.AddExecuteWrapper(wrapper.wrap)
		xwCallExecuteMany(t, db)
		remove()
		x := wrapper.last(t)
		if !strings.Contains(x.SQL, "DELETE") {
			t.Errorf("SQL = %q, want a DELETE", x.SQL)
		}
		djangotest.AssertEqual(t, len(x.ArgsList), 3)
		djangotest.AssertEqual(t, x.Many, true)
		djangotest.AssertEqual(t, x.DB, db)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_database_queried
func TestBackendsExecuteWrapperDatabaseQueried(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		var wrapper xwRecorder
		defer db.AddExecuteWrapper(wrapper.wrap)()
		var seventeen int
		bkQueryRow(t, db, "SELECT 17", nil, &seventeen)
		djangotest.AssertEqual(t, seventeen, 17)
		xwCallExecuteMany(t, db)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_nested_wrapper_invoked
func TestBackendsExecuteWrapperNestedInvoked(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		var outer, inner xwRecorder
		defer db.AddExecuteWrapper(outer.wrap)()
		defer db.AddExecuteWrapper(inner.wrap)()
		xwCallExecute(t, db)
		djangotest.AssertEqual(t, len(inner.calls), 1)
		xwCallExecuteMany(t, db)
		djangotest.AssertEqual(t, len(inner.calls), 2)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_outer_wrapper_blocks
// Go: a skipped Exec affects no rows and returns no error, as Django's
// execute returns None. A skipped query has no rows to read and returns
// orm.ErrExecutionSkipped.
func TestBackendsExecuteWrapperOuterBlocks(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		var wrapper xwRecorder
		blocker := func(context.Context, orm.Execution, orm.ExecuteFunc) error { return nil }
		defer db.AddExecuteWrapper(wrapper.wrap)()
		defer db.AddExecuteWrapper(blocker)()
		defer db.AddExecuteWrapper(wrapper.wrap)()
		res, err := db.Exec(ctx, "The database never sees this")
		if err != nil {
			t.Fatalf("Exec: %v", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			t.Fatalf("RowsAffected: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(0))
		djangotest.AssertEqual(t, len(wrapper.calls), 1)
		if _, err := db.ExecMany(ctx, "The database never sees this ?", [][]any{{"either"}}); err != nil {
			t.Fatalf("ExecMany: %v", err)
		}
		djangotest.AssertEqual(t, len(wrapper.calls), 2)
		rows, err := db.QueryRows(ctx, "The database never sees this")
		if rows != nil {
			_ = rows.Close()
		}
		djangotest.AssertEqual(t, errors.Is(err, orm.ErrExecutionSkipped), true)
		djangotest.AssertEqual(t, len(wrapper.calls), 3)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_gets_sql
func TestBackendsExecuteWrapperGetsSQL(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		var wrapper xwRecorder
		query := "SELECT 'aloha'"
		remove := db.AddExecuteWrapper(wrapper.wrap)
		_, err := db.Exec(context.Background(), query)
		remove()
		if err != nil {
			t.Fatalf("Exec: %v", err)
		}
		djangotest.AssertEqual(t, wrapper.last(t).SQL, query)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_connection_specific
// Go: the DB keeps no list of its wrappers to compare; the test checks that
// the removed wrapper of other sees no statement of other either.
func TestBackendsExecuteWrapperConnectionSpecific(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		other := djangotest.NewDB(t, append(xwModels(), djangotest.Alias("other"))...)
		var wrapper xwRecorder
		remove := other.AddExecuteWrapper(wrapper.wrap)
		xwCallExecute(t, db)
		remove()
		djangotest.AssertEqual(t, len(wrapper.calls), 0)
		xwCallExecute(t, other)
		djangotest.AssertEqual(t, len(wrapper.calls), 0)
	})
}

// Ported from Django: tests/backends/base/test_base.py::ExecuteWrapperTests.test_wrapper_debug
func TestBackendsExecuteWrapperDebug(t *testing.T) {
	djangotest.EachDB(t, xwModels(), func(t *testing.T, db *orm.DB) {
		wrapWithComment := func(ctx context.Context, x orm.Execution, next orm.ExecuteFunc) error {
			x.SQL = "/* My comment */ " + x.SQL
			return next(ctx, x)
		}
		capture := djangotest.CaptureQueries(db)
		remove := db.AddExecuteWrapper(wrapWithComment)
		_, err := orm.Query[bkPerson](db).All(context.Background())
		remove()
		capture.Stop()
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		queries := capture.Queries()
		if len(queries) == 0 {
			t.Fatal("no query captured")
		}
		lastQuery := queries[len(queries)-1].SQL
		if !strings.HasPrefix(lastQuery, "/* My comment */") {
			t.Errorf("last query = %q, want the comment first", lastQuery)
		}
	})
}

// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_enabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_enabled_errors_occurred: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_health_checks_disabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::ConnectionHealthChecksTests.test_set_autocommit_health_checks_enabled: database/sql checks and replaces the connections of its pool; Go has no CONN_HEALTH_CHECKS.
// No Go counterpart: tests/backends/base/test_base.py::MultiDatabaseTests.test_multi_database_init_connection_state_called_once: Go has no init_connection_state.

// No Go counterpart: tests/backends/base/test_client.py::SimpleDatabaseClientTests.test_settings_to_cmd_args_env: it checks the NotImplementedError of Django's base client class.
// No Go counterpart: tests/backends/base/test_client.py::SimpleDatabaseClientTests.test_runshell_use_environ: Go has no dbshell client classes.

// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_default_name: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_custom_test_name: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbSignatureTests.test_custom_test_name_with_test_prefix: Go has no test database creation; djangotest opens its own databases.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_false: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_false_ensure_schema: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_migrate_test_setting_true: Go has no test database creation; djangotest creates the tables of the models.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_mark_expected_failures_and_skips_call: Go has no expected failures of a backend; a test skips itself.
// No Go counterpart: tests/backends/base/test_creation.py::TestDbCreationTests.test_serialize_deprecation: Go has no test database creation, so there is no serialize option.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_circular_reference: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_self_reference: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_circular_reference_with_natural_key: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_serialize_db_to_string_base_manager: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestDeserializeDbFromString.test_serialize_db_to_string_base_manager_with_prefetch_related: Go has no serialized test database to restore between tests.
// No Go counterpart: tests/backends/base/test_creation.py::TestMarkTests.test_mark_expected_failures_and_skips: Go has no expected failures of a backend; a test skips itself.

// No Go counterpart: tests/backends/base/test_features.py::TestDatabaseFeatures.test_nonexistent_feature: Features is a struct, so the compiler rejects a field it does not have.

// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_table_list: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_table_description: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_sequences: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_relations: it checks the NotImplementedError of Django's base introspection class.
// No Go counterpart: tests/backends/base/test_introspection.py::SimpleDatabaseIntrospectionTests.test_get_constraints: it checks the NotImplementedError of Django's base introspection class.

// No Go counterpart: tests/backends/base/test_schema.py::SchemaEditorTests.test_effective_default_callable: Go has no callable defaults that are also values; a default function is always called.

// Each SimpleDatabaseOperationTests test checks a default or the
// NotImplementedError of Django's base operations class, which Go does not
// have.
//
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_deferrable_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_end_transaction_rollback: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_no_limit_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_quote_name: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_regex_lookup: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_set_time_zone_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_sql_flush: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_pk_default_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_tablespace_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_sequence_reset_by_name_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_decimal: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_date: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_unknown_value_time: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value_none: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_datetimefield_value_none: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_adapt_timefield_value_unaware: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_format_for_duration_arithmetic: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_date_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_time_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_date_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_time_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_trunc_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_cast_date_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_cast_time_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_datetime_extract_sql: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::SimpleDatabaseOperationTests.test_prepare_join_on_clause: Go has no base operations class.
// No Go counterpart: tests/backends/base/test_operations.py::DatabaseOperationTests.test_subtract_temporals: Django skips it on SQLite and PostgreSQL, which both subtract temporal values.

// No Go counterpart: tests/backends/mysql (MySQL backend, which Go does not have):
//   - test_creation.py::DatabaseCreationTests: test_create_test_db_database_exists,
//     test_create_test_db_unexpected_error, test_clone_test_db_database_exists,
//     test_clone_test_db_options_ordering, test_clone_test_db_subprocess_mysqldump_error,
//     test_clone_test_db_subprocess_mysql_error
//   - test_features.py::TestFeatures: test_supports_transactions, test_allows_auto_pk_0,
//     test_allows_group_by_selected_pks
//   - test_introspection.py: ParsingTests.test_parse_constraint_columns,
//     StorageEngineTests.test_get_storage_engine,
//     TestCrossDatabaseRelations.test_omit_cross_database_relations
//   - test_operations.py::MySQLOperationsTests: test_sql_flush, test_sql_flush_sequences
//   - test_schema.py::SchemaEditorTests: test_quote_value
//   - tests.py: IsolationLevelTests.test_auto_is_null_auto_config,
//     IsolationLevelTests.test_connect_isolation_level,
//     IsolationLevelTests.test_setting_isolation_level,
//     IsolationLevelTests.test_uppercase_isolation_level,
//     IsolationLevelTests.test_default_isolation_level,
//     IsolationLevelTests.test_isolation_level_validation,
//     Tests.test_check_database_version_supported

// No Go counterpart: tests/backends/oracle (Oracle backend, which Go does not have):
//   - test_creation.py::DatabaseCreationTests: test_create_test_db, test_create_test_user,
//     test_oracle_managed_files
//   - test_introspection.py::DatabaseSequenceTests: test_get_sequences,
//     test_get_sequences_manually_created_index,
//     test_get_table_description_view_default_collation,
//     test_get_table_description_materialized_view_non_default_collation
//   - test_operations.py::OperationsTests: test_sequence_name_truncation, test_bulk_batch_size,
//     test_sql_flush, test_sql_flush_allow_cascade, test_sql_flush_sequences,
//     test_sql_flush_sequences_allow_cascade
//   - tests.py: Tests.test_quote_name, Tests.test_quote_name_db_table, Tests.test_dbms_session,
//     Tests.test_cursor_var, Tests.test_order_of_nls_parameters, Tests.test_boolean_constraints,
//     Tests.test_check_database_version_supported, Tests.test_pool_set_to_true,
//     Tests.test_pool_reuse, Tests.test_cannot_open_new_connection_in_atomic_block,
//     Tests.test_pooling_not_support_persistent_connections,
//     TransactionalTests.test_password_with_at_sign
