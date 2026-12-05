package migrations_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The remaining ported tests of Django's schema editor.

// assertAlterNoStatements asserts that an AlterField of model to field runs
// no statement, as Django's tests assert with assertNumQueries(0), and
// returns the state after it.
func assertAlterNoStatements(t *testing.T, db *orm.DB, state *migrations.ProjectState, model string, field migrations.FieldState) *migrations.ProjectState {
	t.Helper()
	op := migrations.AlterField{Model: model, Field: field}
	next := stateForwards(t, "schema", state, op)
	sql, err := schemaIndexSQL(db, state, next, op)
	if err != nil {
		t.Fatal(err)
	}
	if sql != "" {
		t.Errorf("AlterField of %s.%s ran statements:\n%s", model, field.Name, sql)
	}
	return applyOps(t, db, "schema", state, op)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_choices_noop
//
// Go: a field state holds no choices, which are no part of the column, so
// the autodetector writes no AlterField for a change of them. Altering the
// field into the same field runs no statement either way.
func TestSchemaAlterFieldChoicesNoop(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		name := charField("Name", "name", 255)
		state = assertAlterNoStatements(t, db, state, "Author", name)
		assertAlterNoStatements(t, db, state, "Author", name)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_default_doesnt_perform_queries
func TestSchemaAlterFieldDefaultDoesntPerformQueries(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		height := schemaAuthorHeight
		height.Default = 42
		state := createSchemaModel(t, db, "schema", "AuthorWithDefaultHeight", idField, charField("Name", "name", 255), height)
		newField := height
		newField.Default = 84
		assertAlterNoStatements(t, db, state, "AuthorWithDefaultHeight", newField)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_default_dropped
func TestSchemaAlterFieldDefaultDropped(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// Create the table
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Create a row
		mustExec(t, db, `INSERT INTO schema_author (name) VALUES ('Anonymous1')`)
		djangotest.AssertEqual(t, queryInt(t, db, `SELECT count(*) FROM schema_author WHERE height IS NULL`), int64(1))
		// The default from the new field is used in updating existing rows.
		alterSchemaField(t, db, "schema", state, "Author", migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindInt, Blank: true, Default: 42,
		})
		djangotest.AssertEqual(t, queryInt(t, db, `SELECT height FROM schema_author`), int64(42))
		// The database default should be removed.
		djangotest.AssertEqual(t, columnDefault(t, db, "schema_author", "height"), "")
	})
}

// errSchemaTest is the error that TestSchemaContextManagerExit returns from
// the schema editor.
var errSchemaTest = errors.New("some error")

// Ported from Django: tests/schema/tests.py::SchemaTests.test_context_manager_exit
//
// Go: WithSchemaEditor returns the error of its function. The transaction is
// rolled back and its connection released: the table created in it is gone,
// and the next query, which on SQLite has the only connection, runs.
func TestSchemaContextManagerExit(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		err := migrations.WithSchemaEditor(context.Background(), db, func(e *migrations.SchemaEditor) error {
			if err := e.Execute(context.Background(), `CREATE TABLE schema_foo (id integer)`); err != nil {
				return err
			}
			return errSchemaTest
		})
		if !errors.Is(err, errSchemaTest) {
			t.Fatalf("WithSchemaEditor returned %v, want %v", err, errSchemaTest)
		}
		djangotest.AssertTableNotExists(t, db, "schema_foo")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_remove_field
func TestSchemaRemoveField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		op := migrations.RemoveField{Model: "Author", Field: "Name"}
		sql, err := schemaIndexSQL(db, state, stateForwards(t, "schema", state, op), op)
		if err != nil {
			t.Fatal(err)
		}
		applyOps(t, db, "schema", state, op)
		djangotest.AssertColumnNotExists(t, db, "schema_author", "name")
		// Table is not rebuilt.
		djangotest.AssertEqual(t, strings.Contains(sql, "CREATE TABLE"), false)
		djangotest.AssertEqual(t, strings.Contains(sql, "DROP TABLE"), false)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_smallint_pk_to_smallautofield_pk
//
// Go: orm.KindAuto, Django's BigAutoField, is the only auto field.
func TestSchemaAlterSmallintPKToSmallAutoFieldPK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		i := migrations.FieldState{Name: "I", Column: "i", Kind: orm.KindSmallInt, PrimaryKey: true}
		state := createSchemaModel(t, db, "schema", "SmallIntegerPK", i)
		i.Kind = orm.KindAuto
		alterSchemaField(t, db, "schema", state, "SmallIntegerPK", i)
		// An id (i) is generated by the database.
		if v := insertReturning(t, db, `INSERT INTO schema_smallintegerpk DEFAULT VALUES RETURNING i`); v == nil {
			t.Error("the database generated no key")
		}
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_autofield_pk_to_smallautofield_pk
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_serial_auto_field_to_bigautofield
//
// Go: orm.KindAuto, Django's BigAutoField, is the only auto field. Django's
// AutoField and SmallAutoField, and the serial columns of their older
// tables, have no Go counterpart.

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_add_foreign_object
//
// Go: djangogo has no ForeignObject field.

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_func_index_unsupported
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_func_unique_constraint_unsupported
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_unsupported_transactional_ddl_disallowed
//
// Go: Django skips these on SQLite and PostgreSQL, which support indexes on
// expressions and roll back DDL.

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_textual_field_not_null_to_null
// (Oracle only).

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_add_binaryfield_mediumblob
// (MySQL only).

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_array_field_decrease_base_field_length
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_array_field_decrease_nested_base_field_length
// No Go counterpart: tests/schema/tests.py::SchemaTests.test_alter_field_with_custom_db_type
//
// Go: djangogo has no ArrayField.

// schemaLogs collects the records of the default slog logger.
type schemaLogs struct{ records []slog.Record }

func (*schemaLogs) Enabled(context.Context, slog.Level) bool { return true }

func (l *schemaLogs) Handle(_ context.Context, r slog.Record) error {
	l.records = append(l.records, r.Clone())
	return nil
}

func (l *schemaLogs) WithAttrs([]slog.Attr) slog.Handler { return l }

func (l *schemaLogs) WithGroup(string) slog.Handler { return l }

// Ported from Django: tests/schema/test_logging.py::SchemaLoggerTests.test_extra_args
// Go: an editor that collects SQL has no database and logs to
// slog.Default(). The parameters print with %v, and neither backend
// binds them on the client.
func TestSchemaLoggerExtraArgs(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		logs := &schemaLogs{}
		previous := slog.Default()
		slog.SetDefault(slog.New(logs))
		t.Cleanup(func() { slog.SetDefault(previous) })
		const sql = "SELECT * FROM foo WHERE id in (%s, %s)"
		params := []any{42, 1337}
		_, err := migrations.CollectSQL(db.Dialect(), func(e *migrations.SchemaEditor) error {
			return e.Execute(context.Background(), sql, params...)
		})
		if err != nil {
			t.Fatalf("CollectSQL: %v", err)
		}
		if len(logs.records) == 0 {
			t.Fatal("no record")
		}
		attrs := map[string]any{}
		logs.records[0].Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = a.Value.Any()
			return true
		})
		djangotest.AssertEqual(t, attrs["sql"], any(sql))
		djangotest.AssertEqual(t, attrs["params"], any(params))
		djangotest.AssertEqual(t, logs.records[0].Message, sql+"; (params [42 1337])")
	})
}
