package djangogo_test

import (
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// unserializableModel has a check constraint the writer cannot write, as Go
// source has no literal of a complex number.
type unserializableModel struct {
	ID    int64
	Price float64
}

// Meta returns the constraint with the complex number.
func (unserializableModel) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.CheckConstraint{
		Name: "price_gt_complex", Condition: orm.Q("price__gt", complex(1, 2)),
	}}}
}

// Go: Django's model has a default its serializer does not know. A Go
// default is a value of the kind of the field, which the writer can always
// write, so the condition of a check constraint holds the value instead.
//
// Ported from Django: tests/migrations/test_commands.py::MakeMigrationsTests.test_failing_migration
func TestMakemigrationsFailingMigration(t *testing.T) {
	c := newCommand(t, nil, nil, djangotest.App("migrations", &unserializableModel{}))
	_, err := c.fail("makemigrations", "migrations")
	if !errors.Is(err, migrations.ErrNotSerializable) {
		t.Errorf("error = %v, want migrations.ErrNotSerializable", err)
	}
	assertNoFile(t, c.path("migrations", migrations.FileName("0001_initial")))
	djangotest.AssertEqual(t, len(c.files()), 0)
}

// Go: the function default is the UUID of default=uuid4, where Django uses
// timezone.now. The last choice says "in the model" for "in models.py".
//
// Ported from Django: tests/migrations/test_commands.py::MakeMigrationsTests.test_makemigrations_interactive_unique_callable_default_addition
func TestMakemigrationsInteractiveUniqueCallableDefaultAddition(t *testing.T) {
	type Book struct {
		ID   int64
		Code orm.UUID `orm:"unique;default=uuid4"`
	}
	inputMsg := "Callable default on unique field book.code will not generate unique values upon migrating.\n" +
		"Please choose how to proceed:\n" +
		" 1) Continue making this migration as the first step in writing a manual migration to generate " +
		"unique values described here: " +
		"https://docs.djangoproject.com/en/6.0/howto/writing-migrations/#migrations-that-add-unique-fields.\n" +
		" 2) Quit and edit field options in the model.\n"
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations", &Book{}))

	// 2 - quit.
	c.input("2\n")
	output, err := c.fail("makemigrations", "migrations")
	assertIn(t, output, inputMsg)
	assertNotIn(t, output, "Add field code to book")
	var cerr *migrations.CommandError
	if !errors.As(err, &cerr) || cerr.Code != 3 {
		t.Errorf("error = %v, want a CommandError with exit status 3", err)
	}
	djangotest.AssertEqual(t, len(c.files()), 0)

	// 1 - continue.
	c.input("1\n")
	output = c.call("makemigrations", "migrations")
	assertIn(t, output, inputMsg)
	assertIn(t, output, "Add field code to book")
}

// Ported from Django: tests/migrations/test_commands.py::MakeMigrationsTests.test_makemigrations_non_interactive_unique_callable_default_addition
func TestMakemigrationsNonInteractiveUniqueCallableDefaultAddition(t *testing.T) {
	type Book struct {
		ID   int64
		Code orm.UUID `orm:"unique;default=uuid4"`
	}
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations", &Book{}))
	output := c.call("makemigrations", "migrations", "--noinput")
	assertIn(t, output, "Add field code to book")
	assertNotIn(t, output, "Callable default on unique field")
}

// Go: the commands write no terminal colors, so the output never holds an
// escape sequence.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_transaction_keywords_not_colorized
func TestSqlmigrateTransactionKeywordsNotColorized(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		assertNotIn(t, c.call("sqlmigrate", "migrations", "0001"), "\x1b")
	})
}

// Go: --force-color stands for the patched supports_color, and a check of
// the test gives the error that contrib.auth without contenttypes gives in
// Django.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_system_checks_colorized
func TestSqlmigrateSystemChecksColorized(t *testing.T) {
	c := newCommand(t, nil, nil, djangotest.App("migrations"))
	c.app.Checks.Register(func(*checks.Context) []checks.Message {
		return []checks.Message{checks.Error("my error", checks.ID("test.E001"))}
	})
	_, err := c.fail("sqlmigrate", "migrations", "0001", "--force-color")
	var checkErr *checks.SystemCheckError
	if !errors.As(err, &checkErr) {
		t.Fatalf("error = %v (%T), want a SystemCheckError", err, err)
	}
	assertIn(t, checkErr.Error(), "\x1b")
	assertIn(t, checkErr.Formatted(), "\x1b")
}

// noChangesDetector finds no changes, Django's CustomAutodetector of
// CustomMigrationCommandTests.
type noChangesDetector struct{}

// Changes returns no migrations.
func (noChangesDetector) Changes(*migrations.Graph, []string, string) (map[string][]*migrations.Migration, error) {
	return nil, nil
}

// noChanges is an Application.Autodetector that returns a noChangesDetector.
func noChanges(_, _ *migrations.ProjectState, _ migrations.Questioner) migrations.ChangeDetector {
	return noChangesDetector{}
}

// Go: Django's command subclass with an autodetector class attribute is the
// Autodetector hook of the Application.
//
// Ported from Django: tests/migrations/test_commands.py::CustomMigrationCommandTests.test_makemigrations_custom_autodetector
func TestMakemigrationsCustomAutodetector(t *testing.T) {
	type NewModel struct{ ID int64 }
	c := newCommand(t, nil, migratedAppsMigrations()[:1], djangotest.App("migrated_app", &NewModel{}))
	c.app.Autodetector = noChanges
	assertIn(t, c.call("makemigrations", "migrated_app"), "No changes detected")
	djangotest.AssertEqual(t, len(c.files()), 0)
}

// Go: Django's command subclass with an autodetector class attribute is the
// Autodetector hook of the Application. The output keeps its case.
//
// Ported from Django: tests/migrations/test_commands.py::CustomMigrationCommandTests.test_migrate_custom_autodetector
func TestMigrateCustomAutodetector(t *testing.T) {
	type NewModel struct{ ID int64 }
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, migratedAppsMigrations()[:1], djangotest.App("migrated_app", &NewModel{}))
		c.app.Autodetector = noChanges
		c.call("migrate", "--verbosity", "0")
		djangotest.AssertEqual(t, c.call("migrate"),
			"Operations to perform:\n"+
				"  Apply all migrations: migrated_app\n"+
				"Running migrations:\n"+
				"  No migrations to apply.\n")
		c.call("migrate", "migrated_app", "zero", "--verbosity", "0")
	})
}
