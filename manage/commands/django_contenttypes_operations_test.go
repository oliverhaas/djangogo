package commands_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// contenttypesOperationsApp is the contenttypes_tests app of
// ContentTypeOperationsTests. Its models Foo and RenamedFoo exist in its
// migrations only.
type contenttypesOperationsApp struct{}

// Name returns "contenttypes_tests".
func (contenttypesOperationsApp) Name() string { return "contenttypes_tests" }

// Models returns no model. The app provides models, so that the migrate
// signals go out for it.
func (contenttypesOperationsApp) Models() []any { return nil }

// assertFooContentTypeNotCached is the RunPython function of
// tests/contenttypes_tests/operations_migrations/0002_rename_foo.py: after
// the rename, the content type of Foo is not cached under its old name.
func assertFooContentTypeNotCached(ctx context.Context, db *orm.DB, _ *migrations.ProjectState) error {
	ct, err := contenttypes.GetByNaturalKey(ctx, db, "contenttypes_tests", "foo")
	if errors.Is(err, orm.ErrDoesNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	exists, err := orm.Query[contenttypes.ContentType](db).
		Filter("app_label", "contenttypes_tests", "model", "foo").Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("The contenttypes_tests.Foo ContentType should not be cached.") //nolint:revive,staticcheck // The texts are Django's messages.
	}
	if ct.Model != "foo" {
		return errors.New("The cached contenttypes_tests.Foo ContentType should have its model set to 'foo'.") //nolint:revive,staticcheck // The texts are Django's messages.
	}
	return nil
}

// contenttypesOperationsMigrations are the migrations of
// tests/contenttypes_tests/operations_migrations.
func contenttypesOperationsMigrations() []migrations.Migration {
	return []migrations.Migration{
		{
			App: "contenttypes_tests", Name: "0001_initial",
			Operations: []migrations.Operation{
				migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{idField}},
			},
		},
		{
			App: "contenttypes_tests", Name: "0002_rename_foo",
			Dependencies: []migrations.Key{key("contenttypes_tests", "0001_initial")},
			Operations: []migrations.Operation{
				migrations.RenameModel{OldName: "Foo", NewName: "RenamedFoo"},
				migrations.RunGo{Forward: assertFooContentTypeNotCached, Reverse: migrations.Noop},
			},
		},
	}
}

// ctOperationsRouter writes every model to "default", the TestRouter of
// ContentTypeOperationsTests.
type ctOperationsRouter struct{}

// DBForWrite returns "default".
func (ctOperationsRouter) DBForWrite(*orm.Model, orm.Hints) string { return orm.DefaultAlias }

// assertOperationsInjected checks that a RenameContentType of the model
// follows every RenameModel of the plan, Django's assertOperationsInjected.
func assertOperationsInjected(t *testing.T, plan []migrations.PlanStep) {
	t.Helper()
	for _, step := range plan {
		ops := step.Migration.Operations
		for i, op := range ops {
			rename, ok := op.(migrations.RenameModel)
			if !ok {
				continue
			}
			if i+1 == len(ops) {
				t.Errorf("%s: no operation follows the RenameModel", step.Migration)
				continue
			}
			next, ok := ops[i+1].(contenttypes.RenameContentType)
			if !ok {
				t.Errorf("%s: %T follows the RenameModel, want contenttypes.RenameContentType", step.Migration, ops[i+1])
				continue
			}
			djangotest.AssertEqual(t, next.AppLabel, step.Migration.App)
			djangotest.AssertEqual(t, next.OldModel, strings.ToLower(rename.OldName))
			djangotest.AssertEqual(t, next.NewModel, strings.ToLower(rename.NewName))
		}
	}
}

// newContentTypeOperationsApp returns the application of
// ContentTypeOperationsTests: contenttypes and contenttypes_tests installed,
// the databases "default" and "other" with the routers, and the migrations
// of operations_migrations. The migrations of contenttypes, which
// makemigrations writes, are applied on the database alias, as Django's test
// databases have them. PostMigrate checks the plan of contenttypes_tests.
func newContentTypeOperationsApp(t *testing.T, alias string, routers ...any) *djangogo.Application {
	t.Helper()
	app := newTwoDBApp(t, twoDBSettings(t, routers...), contenttypes.App{}, contenttypesOperationsApp{})
	app.MigrationsDir = t.TempDir()
	for _, m := range contenttypesOperationsMigrations() {
		app.Migrations.Add(m)
	}
	if err := app.Execute([]string{"makemigrations", "contenttypes"}); err != nil {
		t.Fatalf("makemigrations: %v", err)
	}
	if err := app.Execute([]string{"migrate", "contenttypes", "--database", alias, "--noinput", "--verbosity", "0"}); err != nil {
		t.Fatalf("migrate contenttypes: %v", err)
	}
	app.PostMigrate.Connect(func(_ context.Context, ev commands.MigrateEvent) error {
		if ev.AppConfig.Name() == "contenttypes_tests" {
			assertOperationsInjected(t, ev.Plan)
		}
		return nil
	})
	return app
}

// migrateContentTypesTests runs migrate for contenttypes_tests on the
// database alias, to the migration of args.
func migrateContentTypesTests(t *testing.T, app *djangogo.Application, alias string, args ...string) {
	t.Helper()
	cmd := append([]string{"migrate", "contenttypes_tests"}, args...)
	cmd = append(cmd, "--database", alias, "--noinput", "--verbosity", "0")
	if err := app.Execute(cmd); err != nil {
		t.Fatalf("%s: %v", strings.Join(cmd, " "), err)
	}
}

// createTestsContentType creates the content type contenttypes_tests.model
// on db.
func createTestsContentType(t *testing.T, db *orm.DB, model string) {
	t.Helper()
	ct := contenttypes.ContentType{AppLabel: "contenttypes_tests", Model: model}
	if err := orm.Query[contenttypes.ContentType](db).Create(context.Background(), &ct); err != nil {
		t.Fatal(err)
	}
}

// testsContentTypeExists reports whether db has the content type
// contenttypes_tests.model.
func testsContentTypeExists(t *testing.T, db *orm.DB, model string) bool {
	t.Helper()
	ok, err := orm.Query[contenttypes.ContentType](db).
		Filter("app_label", "contenttypes_tests", "model", model).Exists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// Ported from Django: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_existing_content_type_rename
func TestExistingContentTypeRename(t *testing.T) {
	app := newContentTypeOperationsApp(t, "default")
	db := app.Database("default")
	createTestsContentType(t, db, "foo")
	migrateContentTypesTests(t, app, "default")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), false)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), true)
	migrateContentTypesTests(t, app, "default", "zero")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), true)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), false)
}

// Ported from Django: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_existing_content_type_rename_other_database
func TestExistingContentTypeRenameOtherDatabase(t *testing.T) {
	app := newContentTypeOperationsApp(t, "other", ctOperationsRouter{})
	other := app.Database("other")
	createTestsContentType(t, other, "foo")
	migrateContentTypesTests(t, app, "other")
	djangotest.AssertEqual(t, testsContentTypeExists(t, other, "foo"), false)
	djangotest.AssertEqual(t, testsContentTypeExists(t, other, "renamedfoo"), true)
	migrateContentTypesTests(t, app, "other", "zero")
	djangotest.AssertEqual(t, testsContentTypeExists(t, other, "foo"), true)
	djangotest.AssertEqual(t, testsContentTypeExists(t, other, "renamedfoo"), false)
}

// Go: Django's create_contenttypes creates the content type of RenamedFoo
// from the migration state after the forward migrate. contenttypes.Sync
// creates the content types of the registered models, and the app of the
// test registers none, so the test checks that the forward migrate created
// no row and then creates the row of RenamedFoo itself.
//
// Ported from Django: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_missing_content_type_rename_ignore
func TestMissingContentTypeRenameIgnore(t *testing.T) {
	app := newContentTypeOperationsApp(t, "default")
	db := app.Database("default")
	migrateContentTypesTests(t, app, "default")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), false)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), false)
	createTestsContentType(t, db, "renamedfoo")
	migrateContentTypesTests(t, app, "default", "zero")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), true)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), false)
}

// Ported from Django: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_content_type_rename_conflict
func TestContentTypeRenameConflict(t *testing.T) {
	app := newContentTypeOperationsApp(t, "default")
	db := app.Database("default")
	createTestsContentType(t, db, "foo")
	createTestsContentType(t, db, "renamedfoo")
	migrateContentTypesTests(t, app, "default")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), true)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), true)
	migrateContentTypesTests(t, app, "default", "zero")
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "foo"), true)
	djangotest.AssertEqual(t, testsContentTypeExists(t, db, "renamedfoo"), true)
}
