package djangogo_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// sqlfReporter is a model of the sqlflush and sqlsequencereset tests.
type sqlfReporter struct {
	ID   int64
	Name string `orm:"max_length=30"`
}

// sqlfArticle is a model with an auto-created many-to-many join table.
type sqlfArticle struct {
	ID        int64
	Reporters orm.M2M[sqlfReporter]
}

// sqlfApp returns the app of the sqlflush and sqlsequencereset tests.
func sqlfApp() djangotest.AppModels {
	return djangotest.App("sqlf", &sqlfReporter{}, &sqlfArticle{})
}

// newSQLCommand returns a command runner on db whose diagnostics go to the
// returned buffer.
func newSQLCommand(t *testing.T, db *orm.DB) (*command, *bytes.Buffer) {
	t.Helper()
	c := newCommand(t, db, nil, sqlfApp())
	errOut := &bytes.Buffer{}
	c.app.Err = errOut
	return c, errOut
}

// No Django test exists: sqlflush prints the statements of sql_flush with
// reset_sequences inside a transaction.
func TestSqlflush(t *testing.T) {
	djangotest.EachDB(t, []any{sqlfApp()}, func(t *testing.T, db *orm.DB) {
		c, _ := newSQLCommand(t, db)
		want := "BEGIN;\n" +
			`DELETE FROM "sqlf_sqlfreporter";` + "\n" +
			`DELETE FROM "sqlf_sqlfarticle";` + "\n" +
			`DELETE FROM "sqlf_sqlfarticle_reporters";` + "\n" +
			`UPDATE "sqlite_sequence" SET "seq" = 0 WHERE "name" IN ` +
			`('sqlf_sqlfreporter', 'sqlf_sqlfarticle', 'sqlf_sqlfarticle_reporters');` + "\n" +
			"COMMIT;\n"
		if db.Dialect().Name() == "postgres" {
			want = "BEGIN;\n" +
				`TRUNCATE "sqlf_sqlfreporter", "sqlf_sqlfarticle", "sqlf_sqlfarticle_reporters" RESTART IDENTITY;` + "\n" +
				"COMMIT;\n"
		}
		djangotest.AssertEqual(t, c.call("sqlflush"), want)
	})
}

// Ported from Django: tests/empty_models/test_commands.py::CoreCommandsNoOutputTests.test_sqlflush_no_tables
//
// Go: the test also checks that -v 0 silences the message.
func TestSqlflushNoTables(t *testing.T) {
	c, errOut := newSQLCommand(t, djangotest.NewDB(t))
	djangotest.AssertEqual(t, c.call("sqlflush"), "")
	djangotest.AssertEqual(t, errOut.String(), "No tables found.\n")

	errOut.Reset()
	djangotest.AssertEqual(t, c.call("sqlflush", "-v", "0"), "")
	djangotest.AssertEqual(t, errOut.String(), "")
}

// No Django test exists: sqlsequencereset prints the statements of
// sequence_reset_sql for the models of the apps and their join tables.
func TestSqlsequencereset(t *testing.T) {
	djangotest.EachDB(t, []any{sqlfApp()}, func(t *testing.T, db *orm.DB) {
		c, errOut := newSQLCommand(t, db)
		out := c.call("sqlsequencereset", "sqlf")
		if db.Dialect().Name() != "postgres" {
			djangotest.AssertEqual(t, out, "")
			djangotest.AssertEqual(t, errOut.String(), "No sequences found.\n")
			return
		}
		var want strings.Builder
		want.WriteString("BEGIN;\n")
		for _, table := range []string{"sqlf_sqlfreporter", "sqlf_sqlfarticle", "sqlf_sqlfarticle_reporters"} {
			want.WriteString(`SELECT setval(pg_get_serial_sequence('"` + table + `"','id'), ` +
				`coalesce(max("id"), 1), max("id") IS NOT null) FROM "` + table + `";` + "\n")
		}
		want.WriteString("COMMIT;\n")
		djangotest.AssertEqual(t, out, want.String())
		djangotest.AssertEqual(t, errOut.String(), "")
	})
}

// Ported from Django: tests/empty_models/test_commands.py::CoreCommandsNoOutputTests.test_sqlsequencereset_no_sequences
func TestSqlsequenceresetNoSequences(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("empty_models")}, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil, djangotest.App("empty_models"))
		errOut := &bytes.Buffer{}
		c.app.Err = errOut
		djangotest.AssertEqual(t, c.call("sqlsequencereset", "empty_models"), "")
		djangotest.AssertEqual(t, errOut.String(), "No sequences found.\n")
	})
}

// No Django test exists: sqlsequencereset needs an app label and reports an
// unknown one as Django's AppCommand does.
func TestSqlsequenceresetLabels(t *testing.T) {
	c, _ := newSQLCommand(t, djangotest.NewDB(t))
	_, err := c.fail("sqlsequencereset")
	djangotest.AssertEqual(t, err.Error(), "manage.py sqlsequencereset: error: Enter at least one application label.")
	_, err = c.fail("sqlsequencereset", "nonexistent_app")
	djangotest.AssertEqual(t, err.Error(),
		"No installed app with label 'nonexistent_app'. Are you sure your INSTALLED_APPS setting is correct?")
}

// Go: the commands that Djan-Go-Go has no counterpart of (createcachetable,
// inspectdb) are left out.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandDBOptionChoiceTests.test_invalid_choice_db_option
func TestInvalidChoiceDBOption(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, sqlfApp(), auth.App{})
	for _, name := range []string{
		"changepassword", "createsuperuser", "check", "dbshell", "flush", "dumpdata",
		"loaddata", "showmigrations", "sqlflush", "sqlmigrate", "sqlsequencereset", "migrate",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.fail(name, "--database", "deflaut")
			assertIn(t, err.Error(), "argument --database: invalid choice: 'deflaut' (choose from 'default')")
		})
	}
}
