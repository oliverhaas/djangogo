package djangogo_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate
func TestMigrate(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		djangotest.AssertTableNotExists(t, db, "migrations_book")

		// Run the migrations to 0001 only.
		stdout := c.call("migrate", "migrations", "0001", "-v", "2")
		assertIn(t, stdout, "Target specific migration: 0001_initial, from migrations")
		assertIn(t, stdout, "Applying migrations.0001_initial... OK")
		assertIn(t, stdout, "Running pre-migrate handlers for application migrations")
		assertIn(t, stdout, "Running post-migrate handlers for application migrations")
		djangotest.AssertTableExists(t, db, "migrations_author")
		djangotest.AssertTableExists(t, db, "migrations_tribble")
		djangotest.AssertTableNotExists(t, db, "migrations_book")

		// Run migrations all the way.
		djangotest.AssertEqual(t, c.call("migrate", "-v", "0"), "")
		djangotest.AssertTableExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		djangotest.AssertTableExists(t, db, "migrations_book")

		// Unmigrate everything.
		stdout = c.call("migrate", "migrations", "zero", "-v", "2")
		assertIn(t, stdout, "Unapply all migrations: migrations")
		assertIn(t, stdout, "Unapplying migrations.0002_second... OK")
		assertIn(t, stdout, "Running pre-migrate handlers for application migrations")
		assertIn(t, stdout, "Running post-migrate handlers for application migrations")
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		djangotest.AssertTableNotExists(t, db, "migrations_book")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_app_without_migrations
func TestAppWithoutMigrations(t *testing.T) {
	db := djangotest.NewDB(t)
	c := newCommand(t, db, testMigrations(),
		djangotest.App("migrations"), djangotest.App("unmigrated_app_syncdb"))
	_, err := c.fail("migrate", "unmigrated_app_syncdb")
	assertCommandError(t, err, "App 'unmigrated_app_syncdb' does not have migrations.", 1)
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_ambiguous_prefix
func TestAmbiguousPrefix(t *testing.T) {
	db := djangotest.NewDB(t)
	clashing := []migrations.Migration{
		{App: "migrations", Name: "a"},
		{App: "migrations", Name: "ab", Dependencies: []migrations.Key{key("migrations", "a")}},
	}
	c := newCommand(t, db, clashing, djangotest.App("migrations"))
	_, err := c.fail("migrate", "migrations", "a")
	assertCommandError(t, err,
		"More than one migration matches 'a' in app 'migrations'. Please be more specific.", 1)
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_unknown_prefix
func TestUnknownPrefix(t *testing.T) {
	db := djangotest.NewDB(t)
	c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("migrate", "migrations", "nonexistent")
	assertCommandError(t, err, "Cannot find a migration matching 'nonexistent' from app 'migrations'.", 1)
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_conflict_exit
func TestMigrateConflictExit(t *testing.T) {
	db := djangotest.NewDB(t)
	c := newCommand(t, db, conflictMigrations(), djangotest.App("migrations"))
	_, err := c.fail("migrate", "migrations")
	assertCommandError(t, err,
		"Conflicting migrations detected; multiple leaf nodes in the migration graph: "+
			"(0002_conflicting_second, 0002_second in migrations).\n"+
			"To fix them run 'manage.py makemigrations --merge'", 1)
}

// Go prints no colors.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_list
func TestShowmigrationsList(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		djangotest.AssertEqual(t, c.call("showmigrations", "--list", "-v", "0"),
			"migrations\n [ ] 0001_initial\n [ ] 0002_second\n")

		c.call("migrate", "migrations", "0001")
		// An explicit app label selects the apps to list.
		djangotest.AssertEqual(t, c.call("showmigrations", "migrations", "--list", "-v", "0"),
			"migrations\n [X] 0001_initial\n [ ] 0002_second\n")
		// The list is the default format.
		djangotest.AssertEqual(t, c.call("showmigrations", "migrations"),
			"migrations\n [X] 0001_initial\n [ ] 0002_second\n")
		// Verbosity 2 shows when a migration was applied.
		applied, err := migrations.NewRecorder(db).AppliedMigrations(context.Background())
		djangotest.AssertEqual(t, err, nil)
		at := applied[key("migrations", "0001_initial")].UTC().Format("2006-01-02 15:04:05")
		djangotest.AssertEqual(t, c.call("showmigrations", "migrations", "-v", "2"),
			"migrations\n [X] 0001_initial (applied at "+at+")\n [ ] 0002_second\n")
		c.call("migrate", "migrations", "zero")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_plan
func TestShowmigrationsPlan(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, runBeforeMigrations(), djangotest.App("migrations"))
		djangotest.AssertEqual(t, c.call("showmigrations", "--plan"),
			"[ ]  migrations.0001_initial\n"+
				"[ ]  migrations.0003_third\n"+
				"[ ]  migrations.0002_second\n")
		djangotest.AssertEqual(t, c.call("showmigrations", "--plan", "-v", "2"),
			"[ ]  migrations.0001_initial\n"+
				"[ ]  migrations.0003_third ... (migrations.0001_initial)\n"+
				"[ ]  migrations.0002_second ... (migrations.0001_initial, migrations.0003_third)\n")

		c.call("migrate", "migrations", "0003")
		djangotest.AssertEqual(t, c.call("showmigrations", "--plan"),
			"[X]  migrations.0001_initial\n"+
				"[X]  migrations.0003_third\n"+
				"[ ]  migrations.0002_second\n")
		djangotest.AssertEqual(t, c.call("showmigrations", "--plan", "-v", "2"),
			"[X]  migrations.0001_initial\n"+
				"[X]  migrations.0003_third ... (migrations.0001_initial)\n"+
				"[ ]  migrations.0002_second ... (migrations.0001_initial, migrations.0003_third)\n")
		c.call("migrate", "migrations", "zero")
	})
}

// Django shows the docstring of a RunPython function and the list of SQL
// statements as Python prints it. A Go function has no docstring, so RunGo
// shows no action, and the statements of RunSQL are shown as they are.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_plan
func TestMigratePlan(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, planMigrations(), djangotest.App("migrations"))
		// Show the plan up to the third migration.
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0003", "--plan"),
			"Planned operations:\n"+
				"migrations.0001_initial\n"+
				"    Create model Salamander\n"+
				"    Raw Go operation\n"+
				"migrations.0002_second\n"+
				"    Create model Book\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_book\n"+
				"migrations.0003_third\n"+
				"    Create model Author\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_author\n")
		// Showing the plan creates no tables.
		djangotest.AssertTableNotExists(t, db, "migrations_salamander")

		// Migrate to the third migration.
		c.call("migrate", "migrations", "0003")
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0003", "--plan"),
			"Planned operations:\n  No planned migration operations.\n")

		// Show the plan when an operation is irreversible.
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0001", "--plan"),
			"Planned operations:\n"+
				"migrations.0003_third\n"+
				"    Undo Create model Author\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_book\n"+
				"migrations.0002_second\n"+
				"    Undo Create model Book\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_salamander\n")
		// A long action is cut off.
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0004", "--plan"),
			"Planned operations:\n"+
				"migrations.0004_fourth\n"+
				"    Raw SQL operation -> SELECT * FROM migrations_author WHE…\n")

		// Migrate to the fourth migration.
		c.call("migrate", "migrations", "0004")
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0003", "--plan"),
			"Planned operations:\n"+
				"migrations.0004_fourth\n"+
				"    Raw SQL operation -> IRREVERSIBLE\n")
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0005", "--plan"),
			"Planned operations:\n"+
				"migrations.0005_fifth\n"+
				"    Raw Go operation\n"+
				"    Raw Go operation\n"+
				"    Raw Go operation\n")

		c.call("migrate", "migrations", "0005")
		djangotest.AssertEqual(t, c.call("migrate", "migrations", "0004", "--plan"),
			"Planned operations:\n"+
				"migrations.0005_fifth\n"+
				"    Raw Go operation -> IRREVERSIBLE\n"+
				"    Raw Go operation -> IRREVERSIBLE\n"+
				"    Raw Go operation\n")

		// The fourth and fifth migrations cannot be unapplied, so fake the
		// way back before the rest is undone.
		stdout := c.call("migrate", "migrations", "0003", "--fake")
		assertIn(t, stdout, "Unapplying migrations.0005_fifth... FAKED")
		assertIn(t, stdout, "Unapplying migrations.0004_fourth... FAKED")
		c.call("migrate", "migrations", "zero")
		djangotest.AssertTableNotExists(t, db, "migrations_salamander")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_unmigrated_app
func TestShowmigrationsUnmigratedApp(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("unmigrated_app"))
	djangotest.AssertEqual(t, c.call("showmigrations", "unmigrated_app"), "unmigrated_app\n (no migrations)\n")
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_plan_no_migrations
func TestShowmigrationsPlanNoMigrations(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("migrations"))
	djangotest.AssertEqual(t, c.call("showmigrations", "--plan"), "(no migrations)\n")
}

// alterFKApps are the apps of the two tests below.
func alterFKApps(t *testing.T, db *orm.DB) *command {
	t.Helper()
	return newCommand(t, db, join(mutateStateBMigrations(), alterFKMigrations()),
		djangotest.App("mutate_state_b"), djangotest.App("author_app"), djangotest.App("book_app"))
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_plan_single_app_label
func TestShowmigrationsPlanSingleAppLabel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := alterFKApps(t, db)
		// A single app with no dependencies on other apps.
		djangotest.AssertEqual(t, c.call("showmigrations", "mutate_state_b", "--plan"),
			"[ ]  mutate_state_b.0001_initial\n"+
				"[ ]  mutate_state_b.0002_add_field\n")
		// A single app with dependencies.
		djangotest.AssertEqual(t, c.call("showmigrations", "author_app", "--plan"),
			"[ ]  author_app.0001_initial\n"+
				"[ ]  book_app.0001_initial\n"+
				"[ ]  author_app.0002_alter_id\n")
		// Some migrations already applied.
		c.call("migrate", "author_app", "0001")
		djangotest.AssertEqual(t, c.call("showmigrations", "author_app", "--plan"),
			"[X]  author_app.0001_initial\n"+
				"[ ]  book_app.0001_initial\n"+
				"[ ]  author_app.0002_alter_id\n")
		c.call("migrate", "author_app", "zero")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_plan_multiple_app_labels
func TestShowmigrationsPlanMultipleAppLabels(t *testing.T) {
	c := alterFKApps(t, djangotest.NewDB(t))
	want := "[ ]  author_app.0001_initial\n" +
		"[ ]  book_app.0001_initial\n" +
		"[ ]  author_app.0002_alter_id\n" +
		"[ ]  mutate_state_b.0001_initial\n" +
		"[ ]  mutate_state_b.0002_add_field\n"
	// Multiple apps: the plan is independent of the order of the labels.
	djangotest.AssertEqual(t, c.call("showmigrations", "mutate_state_b", "author_app", "--plan"), want)
	djangotest.AssertEqual(t, c.call("showmigrations", "author_app", "mutate_state_b", "--plan"), want)
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_showmigrations_plan_app_label_no_migrations
func TestShowmigrationsPlanAppLabelNoMigrations(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("unmigrated_app"))
	djangotest.AssertEqual(t, c.call("showmigrations", "unmigrated_app", "--plan"), "(no migrations)\n")
}

// sqlLines returns the lines sqlmigrate printed without the transaction
// around them. SQLite and PostgreSQL both roll back DDL, so it is always
// there.
func sqlLines(t *testing.T, output string) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(lines) < 2 || lines[0] != "BEGIN;" || lines[len(lines)-1] != "COMMIT;" {
		t.Fatalf("output is not wrapped in a transaction:\n%s", output)
	}
	return lines[1 : len(lines)-1]
}

// indexFrom returns the position of the first "--" line at or after start.
func indexFrom(t *testing.T, lines []string, start int) int {
	t.Helper()
	for i := start; i < len(lines); i++ {
		if lines[i] == "--" {
			return i
		}
	}
	t.Fatalf("no comment at or after line %d:\n%s", start, strings.Join(lines, "\n"))
	return -1
}

// assertHeader checks that lines has the comment of an operation at pos.
func assertHeader(t *testing.T, lines []string, pos int, description string) {
	t.Helper()
	if pos+3 > len(lines) {
		t.Fatalf("no comment at line %d:\n%s", pos, strings.Join(lines, "\n"))
	}
	djangotest.AssertSequenceEqual(t, lines[pos:pos+3], []string{"--", "-- " + description, "--"})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_forwards
func TestSqlmigrateForwards(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		lines := sqlLines(t, c.call("sqlmigrate", "migrations", "0001"))
		quote := db.Dialect().Quote

		assertHeader(t, lines, 0, "Create model Author")
		assertIn(t, strings.ToLower(lines[3]), "create table "+quote("migrations_author"))
		pos := indexFrom(t, lines, 3)
		assertHeader(t, lines, pos, "Create model Tribble")
		assertIn(t, strings.ToLower(lines[pos+3]), "create table "+quote("migrations_tribble"))
		pos = indexFrom(t, lines, pos+3)
		assertHeader(t, lines, pos, "Add field bool to tribble")
		pos = indexFrom(t, lines, pos+3)
		assertHeader(t, lines, pos, "Alter unique_together for author (1 constraint(s))")

		// Printing the SQL runs nothing.
		djangotest.AssertTableNotExists(t, db, "migrations_author")
	})
}

// nonAtomicMigrations mirrors Django's migrations.test_migrations_non_atomic.
func nonAtomicMigrations() []migrations.Migration {
	abort := func(context.Context, *orm.DB, *migrations.ProjectState) error {
		return errors.New("abort migration")
	}
	nameField := migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 255, PrimaryKey: true}
	titleField := migrations.FieldState{Name: "Title", Column: "title", Kind: orm.KindChar, MaxLength: 255, PrimaryKey: true}
	publisherField := migrations.FieldState{
		Name: "Publisher", Column: "publisher_id", Kind: orm.KindChar, MaxLength: 255, Null: true,
		RelKind: orm.RelFK, RelTo: "migrations.Publisher", RelOnDelete: orm.OnDeleteSetNull,
	}
	return []migrations.Migration{{
		App: "migrations", Name: "0001_initial", NonAtomic: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Publisher", Fields: []migrations.FieldState{nameField}},
			migrations.RunGo{Forward: abort},
			migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{titleField, publisherField}},
		},
	}}
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_for_non_atomic_migration
func TestSqlmigrateForNonAtomicMigration(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nonAtomicMigrations(), djangotest.App("migrations"))
		output := strings.ToLower(c.call("sqlmigrate", "migrations", "0001"))
		var queries []string
		for line := range strings.SplitSeq(output, "\n") {
			queries = append(queries, strings.TrimSpace(line))
		}
		for _, stmt := range []string{"begin;", "commit;"} {
			if slices.Contains(queries, stmt) {
				t.Errorf("the output has %q:\n%s", stmt, output)
			}
		}
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_for_non_transactional_databases
func TestSqlmigrateForNonTransactionalDatabases(t *testing.T) {
	t.Skip("both dialects roll back DDL; there is no can_rollback_ddl feature to switch off")
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_backwards
func TestSqlmigrateBackwards(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		// Cannot generate the reverse SQL unless the migration is applied.
		c.call("migrate", "migrations")
		lines := sqlLines(t, c.call("sqlmigrate", "migrations", "0001", "--backwards"))
		quote := db.Dialect().Quote

		assertHeader(t, lines, 0, "Alter unique_together for author (1 constraint(s))")
		pos := indexFrom(t, lines, 3)
		assertHeader(t, lines, pos, "Add field bool to tribble")
		pos = indexFrom(t, lines, pos+3)
		assertHeader(t, lines, pos, "Create model Tribble")
		next := indexFrom(t, lines, pos+3)
		assertIn(t, strings.ToLower(strings.Join(lines[pos+3:next], "\n")), "drop table "+quote("migrations_tribble"))
		assertHeader(t, lines, next, "Create model Author")
		assertIn(t, strings.ToLower(strings.Join(lines[next+3:], "\n")), "drop table "+quote("migrations_author"))

		c.call("migrate", "migrations", "zero")
	})
}

// Django prints the message to stderr. A Go command has one output.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_no_operations
func TestSqlmigrateNoOperations(t *testing.T) {
	empty := []migrations.Migration{{App: "migrations", Name: "0001_initial"}}
	c := newCommand(t, djangotest.NewDB(t), empty, djangotest.App("migrations"))
	djangotest.AssertEqual(t, c.call("sqlmigrate", "migrations", "0001_initial"), "No operations found.\n")
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_noop
func TestSqlmigrateNoop(t *testing.T) {
	noop := []migrations.Migration{{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{migrations.RunSQL{SQL: []string{""}, ReverseSQL: []string{""}}},
	}}
	c := newCommand(t, djangotest.NewDB(t), noop, djangotest.App("migrations"))
	lines := sqlLines(t, c.call("sqlmigrate", "migrations", "0001"))
	djangotest.AssertSequenceEqual(t, lines, []string{"--", "-- Raw SQL operation", "--", "-- (no-op)"})
}

// Go: the operation is a RunGo, described as a raw Go operation.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_sqlmigrate_unrepresentable
func TestSqlmigrateUnrepresentable(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), manualPortingMigrations(), djangotest.App("migrations"))
	lines := sqlLines(t, c.call("sqlmigrate", "migrations", "0002"))
	djangotest.AssertSequenceEqual(t, lines,
		[]string{"--", "-- Raw Go operation", "--", "-- THIS OPERATION CANNOT BE WRITTEN AS SQL"})
}

// Django's message ends after the dependency when the database alias is not
// part of the assertion; the full text names the database 'default', as here.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_inconsistent_history
func TestMigrateInconsistentHistory(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
		recorder := migrations.NewRecorder(db)
		if err := recorder.RecordApplied(ctx, key("migrations", "0002_second")); err != nil {
			t.Fatalf("record applied: %v", err)
		}
		_, err := c.fail("migrate")
		var inconsistent *migrations.InconsistentMigrationHistoryError
		if !errors.As(err, &inconsistent) {
			t.Fatalf("error = %v (%T), want an InconsistentMigrationHistoryError", err, err)
		}
		assertIn(t, err.Error(),
			"Migration migrations.0002_second is applied before its dependency migrations.0001_initial")
		applied, err := recorder.AppliedMigrations(ctx)
		if err != nil {
			t.Fatalf("applied migrations: %v", err)
		}
		if _, ok := applied[key("migrations", "0001_initial")]; ok {
			t.Error("0001_initial is recorded as applied")
		}
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_not_reflected_changes
func TestMigrateNotReflectedChanges(t *testing.T) {
	type NewModel1 struct{ ID int64 }
	type NewModel2 struct{ ID int64 }
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, migratedAppsMigrations(),
			djangotest.App("migrated_unapplied_app", &NewModel2{}),
			djangotest.App("migrated_app", &NewModel1{}))
		c.call("migrate")
		djangotest.AssertEqual(t, c.call("migrate"),
			"Operations to perform:\n"+
				"  Apply all migrations: migrated_app, migrated_unapplied_app\n"+
				"Running migrations:\n"+
				"  No migrations to apply.\n"+
				"  Your models in app(s): 'migrated_app', 'migrated_unapplied_app' have changes that are not "+
				"yet reflected in a migration, and so won't be applied.\n"+
				"  Run 'manage.py makemigrations' to make new migrations, and then re-run 'manage.py migrate' "+
				"to apply them.\n")
		c.call("migrate", "migrated_app", "zero")
		c.call("migrate", "migrated_unapplied_app", "zero")
	})
}

// nonexistentAppError is Django's message for a label that names no app.
const nonexistentAppError = "No installed app with label 'nonexistent_app'."

// Django's makemigrations prints the message and exits with status 2. The Go
// command returns it as an error that carries the status.
//
// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_makemigrations_nonexistent_app_label
func TestMakemigrationsNonexistentAppLabel(t *testing.T) {
	c := newCommand(t, nil, nil, djangotest.App("migrations"))
	_, err := c.fail("makemigrations", "nonexistent_app")
	assertCommandError(t, err, nonexistentAppError, 2)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_migrate_nonexistent_app_label
func TestMigrateNonexistentAppLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("migrations"))
	_, err := c.fail("migrate", "nonexistent_app")
	assertCommandError(t, err, nonexistentAppError, 1)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_showmigrations_nonexistent_app_label
func TestShowmigrationsNonexistentAppLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("migrations"))
	_, err := c.fail("showmigrations", "nonexistent_app")
	assertCommandError(t, err, nonexistentAppError, 2)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_sqlmigrate_nonexistent_app_label
func TestSqlmigrateNonexistentAppLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("migrations"))
	_, err := c.fail("sqlmigrate", "nonexistent_app", "0002")
	assertCommandError(t, err, nonexistentAppError, 1)
}

// syncClassroom is Django's unmigrated_app_syncdb.Classroom.
type syncClassroom struct {
	ID int64
}

// Meta gives syncClassroom the table of Django's model.
func (syncClassroom) Meta() orm.Meta { return orm.Meta{Table: "unmigrated_app_syncdb_classroom"} }

// syncLesson is Django's unmigrated_app_syncdb.Lesson.
type syncLesson struct {
	ID        int64
	Classroom orm.FK[syncClassroom] `orm:"on_delete=cascade"`
}

// Meta gives syncLesson the table of Django's model.
func (syncLesson) Meta() orm.Meta { return orm.Meta{Table: "unmigrated_app_syncdb_lesson"} }

// syncUnmigratedModel is Django's unmigrated_app_simple.UnmigratedModel, a
// model of an app without migrations.
type syncUnmigratedModel struct {
	ID int64
}

// Meta gives syncUnmigratedModel the table of Django's model.
func (syncUnmigratedModel) Meta() orm.Meta {
	return orm.Meta{Table: "unmigrated_app_simple_unmigratedmodel"}
}

// syncdbApp returns Django's unmigrated_app_syncdb test app.
func syncdbApp() djangotest.AppModels {
	return djangotest.App("unmigrated_app_syncdb", &syncClassroom{}, &syncLesson{})
}

// createTableStatements returns the captured statements that create a table.
func createTableStatements(qc *djangotest.QueryCapture) []string {
	var out []string
	for _, q := range qc.Queries() {
		if strings.Contains(q.SQL, "CREATE TABLE") {
			out = append(out, q.SQL)
		}
	}
	return out
}

// Go: the captured statements stand in for the mocked
// BaseDatabaseSchemaEditor.execute. Besides the two CREATE TABLE statements,
// the index of the foreign key is created.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_syncdb_deferred_sql_executed_with_schemaeditor
func TestMigrateSyncdbDeferredSQLExecutedWithSchemaeditor(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil, syncdbApp())
		qc := djangotest.CaptureQueries(db)
		stdout := c.call("migrate", "--run-syncdb")
		qc.Stop()
		djangotest.AssertEqual(t, len(createTableStatements(qc)), 2)
		djangotest.AssertIndexExists(t, db, "unmigrated_app_syncdb_lesson", "classroom_id")
		assertIn(t, stdout, "Synchronize unmigrated apps: unmigrated_app_syncdb")
		assertIn(t, stdout, "Creating tables...")
		assertIn(t, stdout, "Creating table unmigrated_app_syncdb_classroom")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_syncdb_app_with_migrations
func TestMigrateSyncdbAppWithMigrations(t *testing.T) {
	db := djangotest.NewDB(t)
	c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("migrate", "migrations", "--run-syncdb")
	assertCommandError(t, err, "Can't use run_syncdb with app 'migrations' as it has migrations.", 1)
}

// Running migrate --run-syncdb with an app label only creates the tables of
// that app.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_syncdb_app_label
func TestMigrateSyncdbAppLabel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil, syncdbApp(),
			djangotest.App("unmigrated_app_simple", &syncUnmigratedModel{}))
		qc := djangotest.CaptureQueries(db)
		stdout := c.call("migrate", "unmigrated_app_syncdb", "--run-syncdb")
		qc.Stop()
		djangotest.AssertEqual(t, len(createTableStatements(qc)), 2)
		djangotest.AssertIndexExists(t, db, "unmigrated_app_syncdb_lesson", "classroom_id")
		assertIn(t, stdout, "Synchronize unmigrated app: unmigrated_app_syncdb")
		djangotest.AssertTableNotExists(t, db, "unmigrated_app_simple_unmigratedmodel")
	})
}

// No Django test exists: a second migrate --run-syncdb leaves the existing
// tables alone, and the synchronized app gets no hint about missing
// migrations.
func TestMigrateSyncdbExistingTables(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil, syncdbApp())
		c.call("migrate", "--run-syncdb")
		qc := djangotest.CaptureQueries(db)
		stdout := c.call("migrate", "--run-syncdb")
		qc.Stop()
		djangotest.AssertEqual(t, len(createTableStatements(qc)), 0)
		assertIn(t, stdout, "Creating tables...")
		assertNotIn(t, stdout, "have changes")
	})
}

// Go: a check counts its runs where Django mocks BaseCommand.check, and it
// sees the database that migrate migrates, as Django's get_check_kwargs
// passes it. The test installs migrated_app alone; the line it checks does
// not depend on the other apps.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_with_system_checks
func TestMigrateWithSystemChecks(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), migratedAppsMigrations()[:1], djangotest.App("migrated_app"))
	calls := 0
	var databases []string
	c.app.Checks.Register(func(ctx *checks.Context) []checks.Message {
		calls++
		databases = ctx.Databases
		return nil
	})
	assertIn(t, c.call("migrate"), "Apply all migrations: migrated_app")
	djangotest.AssertEqual(t, calls, 1)
	djangotest.AssertEqual(t, databases, []string{"default"})
}

// customMigrateCommand stands for a subclass of Django's migrate command
// that sets requires_system_checks: it runs the migrate command of the
// application under its own name and runs only the checks with its tags
// first.
type customMigrateCommand struct {
	manage.Command
	name string
	tags []string
}

// Name returns the name of the command.
func (c *customMigrateCommand) Name() string { return c.name }

// Flags declares the flags of migrate.
func (c *customMigrateCommand) Flags(fs *flag.FlagSet) { c.Command.(manage.Flagger).Flags(fs) }

// Usage names the positional arguments of migrate.
func (c *customMigrateCommand) Usage() string { return c.Command.(manage.Usager).Usage() }

// CheckTags returns the tags of the checks that run first.
func (c *customMigrateCommand) CheckTags() []string { return c.tags }

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_with_custom_system_checks
func TestMigrateWithCustomSystemChecks(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, djangotest.App("migrations"))
	c.app.Checks.Register(func(*checks.Context) []checks.Message {
		return []checks.Message{checks.Error("my error")}
	}, checks.TagSignals)
	migrate, _ := c.app.Commands.Get("migrate")
	for name, tag := range map[string]string{
		"migrate_signals":  checks.TagSignals,
		"migrate_security": checks.TagSecurity,
	} {
		if err := c.app.Commands.Register(&customMigrateCommand{Command: migrate, name: name, tags: []string{tag}}); err != nil {
			t.Fatal(err)
		}
	}

	_, err := c.fail("migrate_signals")
	var checkErr *checks.SystemCheckError
	if !errors.As(err, &checkErr) {
		t.Fatalf("error = %v (%T), want a SystemCheckError", err, err)
	}

	c.call("migrate_security")
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_initial_false
//
// Migration.NotInitial (Django's initial = False) skips fake-initial
// detection.
func TestMigrateInitialFalse(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, initialFalseMigrations(), djangotest.App("migrations"))
		// Make sure no tables are created.
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		// Run the migrations to 0001 only.
		c.call("migrate", "migrations", "0001")
		// Fake rollback.
		c.call("migrate", "migrations", "zero", "--fake")
		// Make sure fake-initial detection does not run.
		c.fail("migrate", "migrations", "0001", "--fake-initial")

		c.call("migrate", "migrations", "0001", "--fake")
		// Real rollback.
		c.call("migrate", "migrations", "zero")
		// Make sure it's all gone.
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		djangotest.AssertTableNotExists(t, db, "migrations_book")
	})
}

// newTwoDBCommand returns the command of an application with the databases
// default and other of twoDBSettings, the routers and the migrations migs.
func newTwoDBCommand(t *testing.T, migs []migrations.Migration, routers []any, configs ...apps.Config) *command {
	t.Helper()
	app := newTwoDBApp(t, twoDBSettings(t, routers...), configs...)
	app.Commands.Prog = "manage.py"
	app.In = strings.NewReader("")
	app.MigrationsDir = t.TempDir()
	app.Migrations = migrations.NewRegistry()
	for _, m := range migs {
		app.Migrations.Add(m)
	}
	out, _ := app.Out.(*bytes.Buffer)
	return &command{t: t, app: app, out: out}
}

// Go: the two databases are SQLite.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_fake_initial
//
// --fake-initial only works if all tables created in the initial migration
// of an app exists. Database routers must be obeyed when doing that check.
func TestMigrateFakeInitial(t *testing.T) {
	c := newTwoDBCommand(t, testMigrations(), []any{migrationsTestRouter{}}, djangotest.App("migrations"))
	dflt, other := c.app.Database("default"), c.app.Database("other")
	// Make sure no tables are created.
	for _, db := range []*orm.DB{dflt, other} {
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
	}

	// Run the migrations to 0001 only.
	c.call("migrate", "migrations", "0001")
	c.call("migrate", "migrations", "0001", "--database", "other")
	// Make sure the right tables exist.
	djangotest.AssertTableExists(t, dflt, "migrations_author")
	djangotest.AssertTableNotExists(t, dflt, "migrations_tribble")
	// Also check the "other" database.
	djangotest.AssertTableNotExists(t, other, "migrations_author")
	djangotest.AssertTableExists(t, other, "migrations_tribble")
	// Fake a roll-back.
	c.call("migrate", "migrations", "zero", "--fake")
	c.call("migrate", "migrations", "zero", "--fake", "--database", "other")
	// Make sure the tables still exist.
	djangotest.AssertTableExists(t, dflt, "migrations_author")
	djangotest.AssertTableExists(t, other, "migrations_tribble")
	// Try to run initial migration.
	c.fail("migrate", "migrations", "0001")
	// Run initial migration with an explicit --fake-initial.
	out := c.call("migrate", "migrations", "0001", "--fake-initial")
	c.call("migrate", "migrations", "0001", "--fake-initial", "--database", "other")
	assertIn(t, strings.ToLower(out), "migrations.0001_initial... faked")

	// Run migrations all the way.
	c.call("migrate")
	c.call("migrate", "--database", "other")
	djangotest.AssertTableExists(t, dflt, "migrations_author")
	djangotest.AssertTableNotExists(t, dflt, "migrations_tribble")
	djangotest.AssertTableExists(t, dflt, "migrations_book")
	djangotest.AssertTableNotExists(t, other, "migrations_author")
	djangotest.AssertTableNotExists(t, other, "migrations_tribble")
	djangotest.AssertTableNotExists(t, other, "migrations_book")
	// Fake a roll-back.
	c.call("migrate", "migrations", "zero", "--fake")
	c.call("migrate", "migrations", "zero", "--fake", "--database", "other")
	djangotest.AssertTableExists(t, dflt, "migrations_author")
	djangotest.AssertTableNotExists(t, dflt, "migrations_tribble")
	djangotest.AssertTableExists(t, dflt, "migrations_book")
	// Run initial migration.
	c.fail("migrate", "migrations")
	// Run initial migration with an explicit --fake-initial. It fails
	// because "migrations_tribble" does not exist but needs to in order to
	// make --fake-initial work.
	c.fail("migrate", "migrations", "--fake-initial")
	// Fake an apply.
	c.call("migrate", "migrations", "--fake")
	c.call("migrate", "migrations", "--fake", "--database", "other")

	// Unmigrate everything.
	c.call("migrate", "migrations", "zero")
	c.call("migrate", "migrations", "zero", "--database", "other")
	// Make sure it's all gone.
	for _, db := range []*orm.DB{dflt, other} {
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		djangotest.AssertTableNotExists(t, db, "migrations_book")
	}
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_fake_initial_case_insensitive
func TestMigrateFakeInitialCaseInsensitive(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !db.Features().IgnoresTableNameCase {
			t.Skip("Database doesn't support feature(s): ignores_table_name_case")
		}
		c := newCommand(t, db, caseInsensitiveInitialMigrations(), djangotest.App("migrations"))
		c.call("migrate", "migrations", "0001")
		c.call("migrate", "migrations", "zero", "--fake")

		c = newCommand(t, db, caseInsensitiveFakeInitialMigrations(), djangotest.App("migrations"))
		out := c.call("migrate", "migrations", "0001", "--fake-initial")
		assertIn(t, strings.ToLower(out), "migrations.0001_initial... faked")
	})
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_fake_split_initial
//
// Split initial migrations can be faked with --fake-initial.
func TestMigrateFakeSplitInitial(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, fakeSplitInitialMigrations(), djangotest.App("migrations"))
		c.call("migrate", "migrations", "0002")
		c.call("migrate", "migrations", "zero", "--fake")
		value := strings.ToLower(c.call("migrate", "migrations", "0002", "--fake-initial"))
		assertIn(t, value, "migrations.0001_initial... faked")
		assertIn(t, value, "migrations.0002_second... faked")
		// Fake an apply.
		c.call("migrate", "migrations", "--fake")
		// Unmigrate everything.
		c.call("migrate", "migrations", "zero")
	})
}

// Go: migrate --check fails with a CommandError of exit status 1, where
// Django exits with status 1 and no message.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_check
func TestMigrateCheck(t *testing.T) {
	db := djangotest.NewDB(t)
	c := newCommand(t, db, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("migrate", "migrations", "0001", "--check")
	assertCommandError(t, err, "There are unapplied migrations.", 1)
	djangotest.AssertTableNotExists(t, db, "migrations_author")
	djangotest.AssertTableNotExists(t, db, "migrations_tribble")
	djangotest.AssertTableNotExists(t, db, "migrations_book")
}

// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_check_migrated_app
func TestMigrateCheckMigratedApp(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), migratedAppsMigrations()[:1], djangotest.App("migrated_app"))
	c.call("migrate", "migrated_app")
	djangotest.AssertEqual(t, c.call("migrate", "migrated_app", "--check"), "")
	// Unmigrate everything.
	c.call("migrate", "migrated_app", "zero")
}

// Go: a RunGo operation shows no description, as in TestMigratePlan, and
// migrate --check fails as in TestMigrateCheck.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_check_plan
func TestMigrateCheckPlan(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), planMigrations(), djangotest.App("migrations"))
	out, err := c.fail("migrate", "migrations", "0001", "--check", "--plan")
	assertCommandError(t, err, "There are unapplied migrations.", 1)
	djangotest.AssertEqual(t, out,
		"Planned operations:\n"+
			"migrations.0001_initial\n"+
			"    Create model Salamander\n"+
			"    Raw Go operation\n")
}

// No Go counterpart: MigrateTests.test_showmigrations_no_migrations. An app
// has migrations once the registry holds one; a migrations package without
// migrations registers nothing, so the app counts as unmigrated and is not
// listed without its label.

// regressionTribble stands for the Tribble that SillyModel of Django's
// unmigrated_app refers to.
type regressionTribble struct{ ID int64 }

// regressionSillyModel is the SillyModel of Django's unmigrated_app.
type regressionSillyModel struct {
	ID           int64
	SillyField   bool
	SillyTribble orm.FK[regressionTribble] `orm:"on_delete=cascade"`
	IsTrouble    bool                      `orm:"default=true"`
}

// Go: a foreign key names a Go type that the registry knows, so SillyModel
// refers to a model of migrated_app where Django's refers to the Tribble that
// only a migration of the migrations app defines.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_regression_22823_unmigrated_fk_to_migrated_model
//
// Assuming you have 3 apps, A, B, and C, such that:
//   - A has migrations
//   - B has a migration we want to apply
//   - C has no migrations, but has an FK to A
//
// When we try to migrate "B", an exception occurs because the "B" was not
// included in the ProjectState that is used to detect soft-applied
// migrations (#22823).
func TestRegression22823UnmigratedFKToMigratedModel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), migratedAppsMigrations(),
		djangotest.App("migrated_app", &regressionTribble{}), djangotest.App("migrated_unapplied_app"),
		djangotest.App("unmigrated_app", &regressionSillyModel{}))
	c.call("migrate", "migrated_unapplied_app")
}

// GenericModel is the GenericModel of Django's with_generic_model app, whose
// class subclasses typing.Generic. Django's GenericModelPEP695 has the same
// form in Go.
type GenericModel[T any] struct{ ID int64 }

// CustomGenericModel is the CustomGenericModel of the same app, whose class
// subclasses a generic class with three type parameters.
type CustomGenericModel[T1, T2, T3 any] struct{ ID int64 }

// withGenericModelMigrations mirrors the migrations of Django's
// with_generic_model app.
func withGenericModelMigrations() []migrations.Migration {
	app := "with_generic_model"
	return []migrations.Migration{
		{
			App: app, Name: "0001_initial", Initial: true,
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "GenericModel", Fields: []migrations.FieldState{idField}},
			},
		},
		{
			App: app, Name: "0002_customgenericmodel", Dependencies: []migrations.Key{key(app, "0001_initial")},
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "CustomGenericModel", Fields: []migrations.FieldState{idField}},
			},
		},
	}
}

// Go: a model class that subclasses typing.Generic is a generic struct, and
// the app registers an instance of it. The model is named after the struct,
// without the type arguments. The test also checks that the migrations match
// the models.
//
// Ported from Django: tests/migrations/test_commands.py::MigrateTests.test_migrate_model_inherit_generic
func TestMigrateModelInheritGeneric(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, withGenericModelMigrations(),
			djangotest.App("with_generic_model", &GenericModel[int]{}, &CustomGenericModel[int, string, bool]{}))
		djangotest.AssertEqual(t, c.call("migrate", "-v", "0"), "")
		djangotest.AssertEqual(t, c.call("makemigrations", "--check", "with_generic_model"),
			"No changes detected in app 'with_generic_model'\n")
		c.call("migrate", "with_generic_model", "zero", "-v", "0")
	})
}
