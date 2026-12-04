package migrations_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// fakeMigrate brings the database to the targets without running the
// operations, Django's migrate(targets, fake=True).
func fakeMigrate(t *testing.T, x *migrations.Executor, targets ...migrations.Key) {
	t.Helper()
	if _, err := x.Migrate(context.Background(), targets, nil, true); err != nil {
		t.Fatalf("fake Migrate(%v): %v", targets, err)
	}
}

// Ported from Django: tests/migrations/test_executor.py::ExecutorTests.test_soft_apply
//
// Go: Executor.FakeInitial is Django's fake_initial argument of migrate, and
// Executor.Progress is the progress callback.
func TestSoftApply(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		var faked any
		x := newExecutor(t, db, testMigrations())
		x.Progress = func(_ string, _ *migrations.Migration, fake bool) { faked = fake }
		// Were the tables there before?
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
		// Run it normally.
		djangotest.AssertSequenceEqual(t, steps(migrationPlan(t, x, k("migrations", "0001_initial"))), []planned{
			forwards("migrations", "0001_initial"),
		})
		migrate(t, x, k("migrations", "0001_initial"))
		// Are the tables there now?
		djangotest.AssertTableExists(t, db, "migrations_author")
		djangotest.AssertTableExists(t, db, "migrations_tribble")
		// We shouldn't have faked that one.
		djangotest.AssertEqual(t, faked, any(false))
		// Fake-reverse that.
		fakeMigrate(t, x, zero("migrations"))
		// Are the tables still there?
		djangotest.AssertTableExists(t, db, "migrations_author")
		djangotest.AssertTableExists(t, db, "migrations_tribble")
		// Make sure that was faked.
		djangotest.AssertEqual(t, faked, any(true))
		// Finally, migrate forwards; this should fake-apply our initial
		// migration.
		djangotest.AssertSequenceEqual(t, steps(migrationPlan(t, x, k("migrations", "0001_initial"))), []planned{
			forwards("migrations", "0001_initial"),
		})
		// Applying the migration should raise a database level error
		// because we haven't given the fake initial option.
		if _, err := x.Migrate(ctx, []migrations.Key{k("migrations", "0001_initial")}, nil, false); err == nil {
			t.Fatal("applying the initial migration over its tables succeeded")
		}
		// Reset the faked state.
		faked = nil
		// Allow faking of initial CreateModel operations.
		x.FakeInitial = true
		migrate(t, x, k("migrations", "0001_initial"))
		djangotest.AssertEqual(t, faked, any(true))
		// And migrate back to clean up the database.
		x.FakeInitial = false
		migrate(t, x, zero("migrations"))
		djangotest.AssertTableNotExists(t, db, "migrations_author")
		djangotest.AssertTableNotExists(t, db, "migrations_tribble")
	})
}

// No Go counterpart: tests/migrations/test_executor.py::ExecutorTests.test_custom_user: it patches the global app registry and introspection.table_names to run detect_soft_applied on the initial migration of the auth app against a custom user model of another app. Go migrations have no swappable dependency on AUTH_USER_MODEL to resolve.

// manyToManyInitialMigrations mirrors Django's
// migrations.test_add_many_to_many_field_initial: two initial migrations,
// each of which adds a many-to-many field.
func manyToManyInitialMigrations() []migrations.Migration {
	return []migrations.Migration{
		{
			App: "migrations", Name: "0001_initial", Initial: true,
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "Project", Fields: []migrations.FieldState{idField}},
				migrations.CreateModel{Name: "Task", Fields: []migrations.FieldState{idField}},
				migrations.AddField{Model: "Project", Field: m2mField("Tasks", "migrations.Task")},
			},
		},
		{
			App: "migrations", Name: "0002_initial", Initial: true,
			Dependencies: []migrations.Key{k("migrations", "0001_initial")},
			Operations: []migrations.Operation{
				migrations.AddField{Model: "Task", Field: m2mField("Projects", "migrations.Project")},
			},
		},
	}
}

// detectSoftApplied runs the soft-apply check of the migration key against
// the state before it, Django's detect_soft_applied(None, migration).
func detectSoftApplied(t *testing.T, x *migrations.Executor, key migrations.Key) bool {
	t.Helper()
	m, ok := x.Loader.Migration(key)
	if !ok {
		t.Fatalf("no migration %v", key)
	}
	state, err := x.Loader.ProjectState([]migrations.Key{key}, false)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := x.DetectSoftApplied(context.Background(), state, m)
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

// Ported from Django: tests/migrations/test_executor.py::ExecutorTests.test_detect_soft_applied_add_field_manytomanyfield
func TestDetectSoftAppliedAddFieldManyToManyField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		tables := []string{
			// From 0001.
			"migrations_project",
			"migrations_task",
			"migrations_project_tasks",
			// From 0002.
			"migrations_task_projects",
		}
		x := newExecutor(t, db, manyToManyInitialMigrations())
		// Create the tables for 0001 but make it look like the migration
		// hasn't been applied.
		migrate(t, x, k("migrations", "0001_initial"))
		fakeMigrate(t, x, zero("migrations"))
		for _, table := range tables[:3] {
			djangotest.AssertTableExists(t, db, table)
		}
		// Table detection sees 0001 is applied but not 0002.
		djangotest.AssertEqual(t, detectSoftApplied(t, x, k("migrations", "0001_initial")), true)
		djangotest.AssertEqual(t, detectSoftApplied(t, x, k("migrations", "0002_initial")), false)
		// Create the tables for both migrations but make it look like neither
		// has been applied.
		fakeMigrate(t, x, k("migrations", "0001_initial"))
		migrate(t, x, k("migrations", "0002_initial"))
		fakeMigrate(t, x, zero("migrations"))
		// Table detection sees 0002 is applied.
		djangotest.AssertEqual(t, detectSoftApplied(t, x, k("migrations", "0002_initial")), true)
		// Leave the tables for 0001 except the many-to-many table. That
		// missing table should cause the check to return false.
		for _, table := range tables[2:] {
			mustExec(t, db, "DROP TABLE "+table)
		}
		djangotest.AssertEqual(t, detectSoftApplied(t, x, k("migrations", "0001_initial")), false)
		// Cleanup by removing the remaining tables.
		for _, table := range tables[:2] {
			mustExec(t, db, "DROP TABLE "+table)
		}
		for _, table := range tables {
			djangotest.AssertTableNotExists(t, db, table)
		}
	})
}

// alterFKMigrations mirrors Django's migrations_test_apps.alter_fk: the
// author_app migration 0002_alter_id turns the auto primary key of Author
// into a char key after book_app has a foreign key to it.
func alterFKMigrations() []migrations.Migration {
	id := charPK("ID", "id")
	id.MaxLength = 10
	return []migrations.Migration{
		{
			App: "author_app", Name: "0001_initial",
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{idField, charField("Name", "name", 50)}},
			},
		},
		{
			App: "author_app", Name: "0002_alter_id",
			// The book_app dependency forces the book table to alter the
			// foreign key.
			Dependencies: []migrations.Key{k("author_app", "0001_initial"), k("book_app", "0001_initial")},
			Operations:   []migrations.Operation{migrations.AlterField{Model: "Author", Field: id}},
		},
		{
			App: "book_app", Name: "0001_initial",
			Dependencies: []migrations.Key{k("author_app", "0001_initial")},
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
					idField, charField("Title", "title", 50), fkField("Author", "author_id", "author_app.Author"),
				}},
			},
		},
	}
}

// Ported from Django: tests/migrations/test_executor.py::ExecutorTests.test_alter_id_type_with_fk
func TestAlterIDTypeWithFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		x := newExecutor(t, db, alterFKMigrations())
		djangotest.AssertTableNotExists(t, db, "author_app_author")
		djangotest.AssertTableNotExists(t, db, "book_app_book")
		// Apply initial migrations.
		migrate(t, x, k("author_app", "0001_initial"), k("book_app", "0001_initial"))
		djangotest.AssertTableExists(t, db, "author_app_author")
		djangotest.AssertTableExists(t, db, "book_app_book")
		// Apply PK type alteration.
		migrate(t, x, k("author_app", "0002_alter_id"))
		djangotest.AssertEqual(t, columnType(t, db, "book_app_book", "author_id"),
			columnType(t, db, "author_app_author", "id"))
		// We can't simply unapply the migrations here because there is no
		// implicit cast from VARCHAR to INT on the database level.
		mustExec(t, db, "DROP TABLE book_app_book")
		mustExec(t, db, "DROP TABLE author_app_author")
		djangotest.AssertTableNotExists(t, db, "author_app_author")
		djangotest.AssertTableNotExists(t, db, "book_app_book")
		fakeMigrate(t, x, zero("author_app"))
	})
}

// No Go counterpart: tests/migrations/test_executor.py::ExecutorTests.test_migrations_not_applied_on_deferred_sql_failure: the Go schema editor keeps no deferred SQL. It runs every statement when the operation asks for it, and a failing one rolls back the migration and its record, which TestMigrationsAppliedAndRecordedAtomically covers.
