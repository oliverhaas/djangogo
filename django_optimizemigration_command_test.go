package djangogo_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
)

// Go: the fixture migrations live in the registry, not in files, so the
// test checks that no file is written where Django checks that the file is
// still there.
//
// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_no_optimization_possible
func TestOptimizemigrationNoOptimizationPossible(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	out := c.call("optimizemigration", "migrations", "0002")
	assertNoFile(t, c.path("migrations", "0002_second.go"))
	out += c.call("optimizemigration", "migrations", "0002", "-v", "0")
	djangotest.AssertEqual(t, out, "No optimizations possible.\n")
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_optimization
func TestOptimizemigrationOptimization(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	out := c.call("optimizemigration", "migrations", "0001")
	path := c.path("migrations", "0001_initial.go")
	assertIn(t, c.read("migrations", "0001_initial.go"), `Name: "Bool"`)
	djangotest.AssertEqual(t, out,
		"Optimizing from 4 operations to 2 operations.\n"+
			"Optimized migration "+path+"\n")
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_optimization_no_verbosity
func TestOptimizemigrationOptimizationNoVerbosity(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	out := c.call("optimizemigration", "migrations", "0001", "-v", "0")
	assertIn(t, c.read("migrations", "0001_initial.go"), `Name: "Bool"`)
	djangotest.AssertEqual(t, out, "")
}

// Django also warns when black cannot format the file. Go migration files
// are written formatted.
//
// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_creates_replace_migration_manual_porting
func TestOptimizemigrationCreatesReplaceMigrationManualPorting(t *testing.T) {
	c := newCommand(t, nil, manualPortingMigrations(), djangotest.App("migrations"))
	out := c.call("optimizemigration", "migrations", "0003")
	path := c.path("migrations", "0003_third_optimized.go")
	assertIn(t, c.read("migrations", "0003_third_optimized.go"), "Replaces: []migrations.Key{")
	djangotest.AssertEqual(t, out,
		"Optimizing from 3 operations to 2 operations.\n"+
			"Manual porting required\n"+
			"  Your migrations contained functions that must be manually copied over,\n"+
			"  as we could not safely copy their implementation.\n"+
			"  See the comment at the top of the optimized migration for details.\n"+
			"Optimized migration "+path+"\n")
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_fails_squash_migration_manual_porting
func TestOptimizemigrationFailsSquashMigrationManualPorting(t *testing.T) {
	c := newCommand(t, nil, manualPortingMigrations(), djangotest.App("migrations"))
	out, err := c.fail("optimizemigration", "migrations", "0004")
	assertCommandError(t, err,
		"Migration will require manual porting but is already a squashed migration.\n"+
			"Transition to a normal migration first: "+
			"https://docs.djangoproject.com/en/6.0/topics/migrations/#squashing-migrations", 1)
	assertNoFile(t, c.path("migrations", "0004_fourth_optimized.go"))
	djangotest.AssertEqual(t, out, "Optimizing from 3 operations to 2 operations.\n")
}

// Go: Django exits through sys.exit(1); the command returns an error with
// exit status 1.
//
// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_optimizemigration_check
func TestOptimizemigrationCheck(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("optimizemigration", "--check", "migrations", "0001", "-v", "0")
	assertCommandError(t, err, "Migration migrations.0001_initial can be optimized.", 1)
	assertNoFile(t, c.path("migrations", "0001_initial.go"))

	c.call("optimizemigration", "--check", "migrations", "0002", "-v", "0")
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_app_without_migrations
func TestOptimizemigrationAppWithoutMigrations(t *testing.T) {
	c := newCommand(t, nil, nil, djangotest.App("unmigrated_app_simple"))
	_, err := c.fail("optimizemigration", "unmigrated_app_simple", "0001")
	assertCommandError(t, err, "App 'unmigrated_app_simple' does not have migrations.", 1)
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_ambigious_prefix
func TestOptimizemigrationAmbiguousPrefix(t *testing.T) {
	clashing := []migrations.Migration{
		{App: "migrations", Name: "a"},
		{App: "migrations", Name: "ab", Dependencies: []migrations.Key{key("migrations", "a")}},
	}
	c := newCommand(t, nil, clashing, djangotest.App("migrations"))
	_, err := c.fail("optimizemigration", "migrations", "a")
	assertCommandError(t, err,
		"More than one migration matches 'a' in app 'migrations'. Please be more specific.", 1)
}

// Ported from Django: tests/migrations/test_commands.py::OptimizeMigrationTests.test_unknown_prefix
func TestOptimizemigrationUnknownPrefix(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("optimizemigration", "migrations", "nonexistent")
	assertCommandError(t, err, "Cannot find a migration matching 'nonexistent' from app 'migrations'.", 1)
}

// No Go counterpart: tests/migrations/test_commands.py::OptimizeMigrationTests.test_failure_to_format_code: the writer formats the file with go/format and runs no formatter command

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_optimizemigration_nonexistent_app_label
func TestOptimizemigrationNonexistentAppLabel(t *testing.T) {
	c := newCommand(t, nil, testMigrations(), djangotest.App("migrations"))
	_, err := c.fail("optimizemigration", "nonexistent_app", "0002")
	assertCommandError(t, err, nonexistentAppError, 1)
}

// didYouMeanAuthError is Django's message for the name of an installed app
// given where a label belongs.
const didYouMeanAuthError = "No installed app with label 'django.contrib.auth'. Did you mean 'auth'?"

// authNamedApp is an app named django.contrib.auth, whose label is auth.
func authNamedApp() djangotest.AppModels { return djangotest.App("django.contrib.auth") }

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_makemigrations_app_name_specified_as_label
func TestMakemigrationsAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, nil, nil, authNamedApp())
	_, err := c.fail("makemigrations", "django.contrib.auth")
	assertCommandError(t, err, didYouMeanAuthError, 2)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_migrate_app_name_specified_as_label
func TestMigrateAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, authNamedApp())
	_, err := c.fail("migrate", "django.contrib.auth")
	assertCommandError(t, err, didYouMeanAuthError, 1)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_showmigrations_app_name_specified_as_label
func TestShowmigrationsAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, authNamedApp())
	_, err := c.fail("showmigrations", "django.contrib.auth")
	assertCommandError(t, err, didYouMeanAuthError, 2)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_sqlmigrate_app_name_specified_as_label
func TestSqlmigrateAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, djangotest.NewDB(t), nil, authNamedApp())
	_, err := c.fail("sqlmigrate", "django.contrib.auth", "0002")
	assertCommandError(t, err, didYouMeanAuthError, 1)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_squashmigrations_app_name_specified_as_label
func TestSquashmigrationsAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, nil, nil, authNamedApp())
	_, err := c.fail("squashmigrations", "django.contrib.auth", "0002")
	assertCommandError(t, err, didYouMeanAuthError, 1)
}

// Ported from Django: tests/migrations/test_commands.py::AppLabelErrorTests.test_optimizemigration_app_name_specified_as_label
func TestOptimizemigrationAppNameSpecifiedAsLabel(t *testing.T) {
	c := newCommand(t, nil, nil, authNamedApp())
	_, err := c.fail("optimizemigration", "django.contrib.auth", "0002")
	assertCommandError(t, err, didYouMeanAuthError, 1)
}
