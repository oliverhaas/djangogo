package djangogo_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// syncOnlyDefaultDatabaseRouter is
// tests/multiple_database/tests.py::SyncOnlyDefaultDatabaseRouter.
type syncOnlyDefaultDatabaseRouter struct{}

// AllowMigrate allows a migration on the default database only.
func (syncOnlyDefaultDatabaseRouter) AllowMigrate(db, _ string, _ orm.Hints) (allow, ok bool) {
	return db == orm.DefaultAlias, true
}

// newMigrateTestApp returns an application with contenttypes installed, the
// databases "default" and "other" of the test and the routers, and output
// into a buffer. Two applications of the same test share their databases.
// makemigrations writes the initial migration of contenttypes, which
// Djan-Go-Go does not ship.
func newMigrateTestApp(t *testing.T, routers ...any) *djangogo.Application {
	t.Helper()
	app, err := djangogo.New(conf.Settings{
		SecretKey: "k",
		Databases: map[string]conf.Database{
			"default": {Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"},
			"other":   {Driver: "sqlite", DSN: "file:" + t.Name() + "_other?mode=memory&cache=shared"},
		},
		DatabaseRouters: routers,
	}, contenttypes.App{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	app.Out = &bytes.Buffer{}
	app.Err = app.Out
	app.MigrationsDir = t.TempDir()
	if err := app.Execute([]string{"makemigrations"}); err != nil {
		t.Fatalf("makemigrations: %v", err)
	}
	return app
}

// migrate runs migrate on the database alias of app.
func migrate(t *testing.T, app *djangogo.Application, alias string) {
	t.Helper()
	if err := app.Execute([]string{"migrate", "--noinput", "--database", alias}); err != nil {
		t.Fatalf("migrate --database %s: %v", alias, err)
	}
}

// otherContentTypes returns the content types of the contenttypes app on the
// database other. Django counts those of the multiple_database app, whose
// models are not installed here.
func otherContentTypes(app *djangogo.Application) *orm.QuerySet[contenttypes.ContentType] {
	return orm.Query[contenttypes.ContentType](app.Database("other")).Filter("app_label", "contenttypes")
}

// Ported from Django: tests/multiple_database/tests.py::MigrateTestCase.test_migrate_to_other_database
//
// Regression test for #16039: migrate with --database option.
func TestMigrateToOtherDatabase(t *testing.T) {
	ctx := context.Background()
	app := newMigrateTestApp(t)
	migrate(t, app, "other")
	cts := otherContentTypes(app)

	count, err := cts.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("migrate --database other created no content type on other")
	}

	if _, err := cts.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	migrate(t, app, "other")
	got, err := cts.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, count)
}

// Ported from Django: tests/multiple_database/tests.py::MigrateTestCase.test_migrate_to_other_database_with_router
//
// Regression test for #16039: migrate with --database option. Django's test
// database is migrated before the router is set; an application without
// routers migrates it here.
func TestMigrateToOtherDatabaseWithRouter(t *testing.T) {
	ctx := context.Background()
	migrate(t, newMigrateTestApp(t), "other")
	app := newMigrateTestApp(t, syncOnlyDefaultDatabaseRouter{})
	cts := otherContentTypes(app)

	if _, err := cts.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	migrate(t, app, "other")
	got, err := cts.Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, int64(0))
}
