package migrations_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// migratedAppMigrations stands for Django's migrated_app, whose only
// migration creates a model.
func migratedAppMigrations() []migrations.Migration {
	return []migrations.Migration{{
		App: "migrated_app", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{idField}},
		},
	}}
}

// Go: the recorder reads the catalog without the query hooks, so instead of
// counting queries the test drops the table and checks that the cached
// answer stays.
//
// Ported from Django: tests/migrations/test_loader.py::RecorderTests.test_has_table_cached
func TestRecorderHasTableCached(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		recorder := migrations.NewRecorder(db)
		if err := recorder.EnsureSchema(context.Background()); err != nil {
			t.Fatalf("EnsureSchema: %v", err)
		}
		djangotest.AssertEqual(t, hasTable(t, recorder), true)
		mustExec(t, db, "DROP TABLE "+db.Dialect().Quote(migrations.TableName))
		djangotest.AssertEqual(t, hasTable(t, recorder), true)
		// A new recorder queries again.
		djangotest.AssertEqual(t, hasTable(t, migrations.NewRecorder(db)), false)
	})
}

// Ported from Django: tests/migrations/test_loader.py::LoaderTests.test_marked_as_migrated
func TestLoaderMarkedAsMigrated(t *testing.T) {
	reg := migrations.NewRegistry()
	for _, m := range migratedAppMigrations() {
		reg.Add(m)
	}
	loader, err := migrations.NewLoader(context.Background(), reg, nil, []string{"migrated_app"})
	if err != nil {
		t.Fatalf("NewLoader: %v", err)
	}
	djangotest.AssertSequenceEqual(t, loader.MigratedApps(), []string{"migrated_app"})
	djangotest.AssertEqual(t, len(loader.UnmigratedApps()), 0)
}

// Go: djangogo.New leaves the registered migrations of an app that
// Settings.MigrationModules disables out of Application.Migrations
// (TestNewMigrationModulesDisabled), so the loader gets a registry without
// them. An installed app without registered migrations is unmigrated.
//
// Ported from Django: tests/migrations/test_loader.py::LoaderTests.test_marked_as_unmigrated
func TestLoaderMarkedAsUnmigrated(t *testing.T) {
	loader, err := migrations.NewLoader(context.Background(), migrations.NewRegistry(), nil, []string{"migrated_app"})
	if err != nil {
		t.Fatalf("NewLoader: %v", err)
	}
	djangotest.AssertEqual(t, len(loader.MigratedApps()), 0)
	djangotest.AssertSequenceEqual(t, loader.UnmigratedApps(), []string{"migrated_app"})
}

// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_explicit_missing_module: migrations are compiled in, so the directory of Settings.MigrationModules is not imported and cannot be missing
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_load_import_error: migrations are compiled in, so no import fails at load time
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_load_module_file: migrations are compiled in, so a migrations module that is a file does not exist
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_load_empty_dir: a Go package needs no __init__ file, and the loader reads no directory
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_ignore_files: the loader reads no directory; the compiler decides which files a package has
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_loading_namespace_package: Python namespace packages; the loader reads no directory
// No Go counterpart: tests/migrations/test_loader.py::LoaderTests.test_loading_package_without__file__: Python module attributes of frozen environments
// No Go counterpart: tests/migrations/test_loader.py::PycLoaderTests.test_valid: Python bytecode files
// No Go counterpart: tests/migrations/test_loader.py::PycLoaderTests.test_invalid: Python bytecode files
