package djangogo_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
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

// twoDBSettings returns the settings of an application with the databases
// "default" and "other" of the test and the routers. Two applications of the
// same test share their databases.
func twoDBSettings(t *testing.T, routers ...any) conf.Settings {
	return conf.Settings{
		SecretKey: "k",
		Databases: map[string]conf.Database{
			"default": {Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"},
			"other":   {Driver: "sqlite", DSN: "file:" + t.Name() + "_other?mode=memory&cache=shared"},
		},
		DatabaseRouters: routers,
	}
}

// newTwoDBApp returns the application of s with the configs installed and
// its output and error output in one buffer.
func newTwoDBApp(t *testing.T, s conf.Settings, configs ...apps.Config) *djangogo.Application {
	t.Helper()
	prev := auth.CurrentConfig()
	t.Cleanup(func() { auth.Configure(prev) })
	app, err := djangogo.New(s, configs...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	app.Out = &bytes.Buffer{}
	app.Err = app.Out
	return app
}

// newMultiDBApp returns an application with the configs installed, the
// databases "default" and "other" with the tables of every model, as Django
// creates its test databases, and the routers.
func newMultiDBApp(t *testing.T, routers []any, configs ...apps.Config) *djangogo.Application {
	t.Helper()
	app := newTwoDBApp(t, twoDBSettings(t, routers...), configs...)
	ctx := context.Background()
	for _, db := range []*orm.DB{app.Database("default"), app.Database("other")} {
		if err := db.CreateTables(ctx, app.Models.Models()...); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// newMigrateTestApp returns an application with contenttypes installed, the
// databases "default" and "other" of the test and the routers.
// makemigrations writes the initial migration of contenttypes, which
// Djan-Go-Go does not ship.
func newMigrateTestApp(t *testing.T, routers ...any) *djangogo.Application {
	t.Helper()
	app := newTwoDBApp(t, twoDBSettings(t, routers...), contenttypes.App{})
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

// Person is tests/multiple_database/models.py::Person.
type Person struct {
	ID   int64
	Name string `orm:"max_length=100;unique"`
}

// Meta orders people by name.
func (Person) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// GetByNaturalKey looks a person up by name, PersonManager.get_by_natural_key.
func (*Person) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	p, err := orm.Query[Person](db).Get(ctx, "name", key[0])
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// Book is tests/multiple_database/models.py::Book without the generic
// relation to Review.
type Book struct {
	ID        int64
	Title     string `orm:"max_length=100"`
	Published orm.Date
	Authors   orm.M2M[Person]
	Editor    orm.FK[Person] `orm:"null;on_delete=set_null;related_name=edited"`
	Pages     int            `orm:"default=100"`
}

// Meta orders books by title.
func (Book) Meta() orm.Meta { return orm.Meta{Ordering: []string{"title"}} }

// Pet is tests/multiple_database/models.py::Pet.
type Pet struct {
	ID    int64
	Name  string         `orm:"max_length=100"`
	Owner orm.FK[Person] `orm:"on_delete=cascade"`
}

// Meta orders pets by name.
func (Pet) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// multipleDatabaseApp is the multiple_database app of Django's tests.
type multipleDatabaseApp struct{}

// Name returns "multiple_database".
func (multipleDatabaseApp) Name() string { return "multiple_database" }

// Models returns the models the ported tests use.
func (multipleDatabaseApp) Models() []any { return []any{&Person{}, &Book{}, &Pet{}} }

// Fixtures returns testdata/multiple_database, the fixtures of the app.
func (multipleDatabaseApp) Fixtures() fs.FS {
	return os.DirFS(filepath.Join("testdata", "multiple_database"))
}

// antiPetRouter is tests/multiple_database/tests.py::AntiPetRouter: a router
// that only expresses an opinion on migrate, passing pets to the 'other'
// database.
type antiPetRouter struct{}

// AllowMigrate keeps pets on other and everything else off it.
func (antiPetRouter) AllowMigrate(db, _ string, hints orm.Hints) (allow, ok bool) {
	if db == "other" {
		return hints["model_name"] == "pet", true
	}
	return hints["model_name"] != "pet", true
}

// assertBookExists checks that the book titled title exists on db, or does
// not when want is false.
func assertBookExists(t *testing.T, db *orm.DB, title string, want bool) {
	t.Helper()
	_, err := orm.Query[Book](db).Get(context.Background(), "title", title)
	switch {
	case want && err != nil:
		t.Errorf("%q on %s: %v, want it to exist", title, db.Alias(), err)
	case !want && !errors.Is(err, orm.ErrDoesNotExist):
		t.Errorf("%q on %s: error %v, want ErrDoesNotExist", title, db.Alias(), err)
	}
}

// Django's TestCase loads its fixtures on each of its databases before the
// router of the test method is set, so the port runs loaddata on each
// database without routers.
//
// Ported from Django: tests/multiple_database/tests.py::FixtureTestCase.test_fixture_loading
//
// Multi-db fixtures are loaded correctly.
func TestMultiDBFixtureLoading(t *testing.T) {
	app := newMultiDBApp(t, nil, multipleDatabaseApp{})
	for _, alias := range []string{"default", "other"} {
		if err := app.Execute([]string{"loaddata", "multidb-common", "multidb", "-v", "0", "--database", alias}); err != nil {
			t.Fatalf("loaddata --database %s: %v", alias, err)
		}
	}
	db, other := app.DB, app.Database("other")

	// "Pro Django" exists on the default database, but not on other
	// database.
	assertBookExists(t, db, "Pro Django", true)
	assertBookExists(t, other, "Pro Django", false)

	// "Dive into Python" exists on the other database, but not on the
	// default database.
	assertBookExists(t, other, "Dive into Python", true)
	assertBookExists(t, db, "Dive into Python", false)

	// "Definitive Guide" exists on the both databases.
	assertBookExists(t, db, "The Definitive Guide to Django", true)
	assertBookExists(t, other, "The Definitive Guide to Django", true)
}

// Ported from Django: tests/multiple_database/tests.py::FixtureTestCase.test_pseudo_empty_fixtures
//
// A fixture can contain entries, but lead to nothing in the database; this
// shouldn't raise an error (#14068).
func TestMultiDBPseudoEmptyFixtures(t *testing.T) {
	app := newMultiDBApp(t, []any{antiPetRouter{}}, multipleDatabaseApp{})
	if err := app.Execute([]string{"loaddata", "pets"}); err != nil {
		t.Fatal(err)
	}
	// No objects will actually be loaded.
	djangotest.AssertEqual(t, strings.TrimSpace(app.Out.(*bytes.Buffer).String()),
		"Installed 0 object(s) (of 2) from 1 fixture(s)")
}

// authRouter is tests/multiple_database/routers.py::AuthRouter without
// allow_relation: it controls all database operations on models in the
// auth application.
type authRouter struct{}

// DBForRead points all read operations on auth models to 'default'.
func (authRouter) DBForRead(m *orm.Model, _ orm.Hints) string {
	if m.App() == "auth" {
		return orm.DefaultAlias
	}
	return ""
}

// DBForWrite points all operations on auth models to 'other'.
func (authRouter) DBForWrite(m *orm.Model, _ orm.Hints) string {
	if m.App() == "auth" {
		return "other"
	}
	return ""
}

// AllowMigrate makes sure the auth app only appears on the 'other' db.
func (authRouter) AllowMigrate(db, app string, _ orm.Hints) (allow, ok bool) {
	if app == "auth" {
		return db == "other", true
	}
	return false, false
}

// Ported from Django: tests/multiple_database/tests.py::AuthTestCase.test_auth_manager
//
// The methods on the auth manager obey database hints. auth.User does not
// embed orm.RelCache, so it records no database and the checks of
// _state.db are not ported.
func TestMultiDBAuthManager(t *testing.T) {
	app := newMultiDBApp(t, []any{authRouter{}}, auth.App{})
	ctx := context.Background()
	def, other := app.Database("default"), app.Database("other")

	// Create one user using default allocation policy
	if _, err := auth.CreateUser(ctx, app.DB, "alice", "alice@example.com", "", false, false, true); err != nil {
		t.Fatal(err)
	}

	// Create another user, explicitly specifying the database
	if _, err := auth.CreateUser(ctx, def, "bob", "bob@example.com", "", false, false, true); err != nil {
		t.Fatal(err)
	}

	// The second user only exists on the other database
	alice, err := orm.Query[auth.User](other).Get(ctx, "username", "alice")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, alice.Username, "alice")
	if _, err := orm.Query[auth.User](def).Get(ctx, "username", "alice"); !errors.Is(err, orm.ErrDoesNotExist) {
		t.Errorf("alice on default: error %v, want ErrDoesNotExist", err)
	}

	// The second user only exists on the default database
	bob, err := orm.Query[auth.User](def).Get(ctx, "username", "bob")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, bob.Username, "bob")
	if _, err := orm.Query[auth.User](other).Get(ctx, "username", "bob"); !errors.Is(err, orm.ErrDoesNotExist) {
		t.Errorf("bob on other: error %v, want ErrDoesNotExist", err)
	}

	// That is... there is one user on each database
	for _, db := range []*orm.DB{def, other} {
		n, err := orm.Query[auth.User](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))
	}
}

// Ported from Django: tests/multiple_database/tests.py::AuthTestCase.test_dumpdata
//
// dumpdata honors allow_migrate restrictions on the router.
func TestMultiDBDumpdataHonorsAllowMigrate(t *testing.T) {
	app := newMultiDBApp(t, []any{authRouter{}}, auth.App{})
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, app.DB, "alice", "alice@example.com", "", false, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser(ctx, app.Database("default"), "bob", "bob@example.com", "", false, false, true); err != nil {
		t.Fatal(err)
	}
	out := app.Out.(*bytes.Buffer)

	// dumping the default database doesn't try to include auth because
	// allow_migrate prohibits auth on default
	if err := app.Execute([]string{"dumpdata", "auth", "--format", "json", "--database", "default"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, strings.TrimSpace(out.String()), "[]")

	// dumping the other database does include auth
	out.Reset()
	if err := app.Execute([]string{"dumpdata", "auth", "--format", "json", "--database", "other"}); err != nil {
		t.Fatal(err)
	}
	assertIn(t, out.String(), `"email": "alice@example.com"`)
}

// No Django test exists: flush empties only the tables that the routers
// keep on its database.
func TestMultiDBFlushHonorsAllowMigrate(t *testing.T) {
	app := newMultiDBApp(t, []any{antiPetRouter{}}, multipleDatabaseApp{})
	ctx := context.Background()
	other := app.Database("other")
	// The router keeps people off the database other; flush leaves a row
	// that is there anyway.
	owner := Person{Name: "Someone"}
	if err := orm.Query[Person](other).Create(ctx, &owner); err != nil {
		t.Fatal(err)
	}
	pet := Pet{Name: "fido"}
	pet.Owner.SetPK(owner.ID)
	if err := orm.Query[Pet](other).Create(ctx, &pet); err != nil {
		t.Fatal(err)
	}
	if err := app.Execute([]string{"flush", "--noinput", "--database", "other"}); err != nil {
		t.Fatal(err)
	}
	pets, err := orm.Query[Pet](other).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, pets, int64(0))
	people, err := orm.Query[Person](other).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, people, int64(1))
}

// otherOnlyRouter keeps every model on the database other.
type otherOnlyRouter struct{}

// AllowMigrate allows a migration on the database other only.
func (otherOnlyRouter) AllowMigrate(db, _ string, _ orm.Hints) (allow, ok bool) {
	return db == "other", true
}

// No Django test exists: remove_stale_contenttypes does nothing on a
// database that the routers keep the content types off.
func TestMultiDBRemoveStaleContentTypesHonorsAllowMigrate(t *testing.T) {
	app := newMultiDBApp(t, []any{otherOnlyRouter{}}, contenttypes.App{})
	ctx := context.Background()
	for _, db := range []*orm.DB{app.Database("default"), app.Database("other")} {
		ct := contenttypes.ContentType{AppLabel: "contenttypes", Model: "Fake"}
		if err := orm.Query[contenttypes.ContentType](db).Create(ctx, &ct); err != nil {
			t.Fatal(err)
		}
	}
	for _, alias := range []string{"default", "other"} {
		if err := app.Execute([]string{"remove_stale_contenttypes", "--noinput", "--database", alias}); err != nil {
			t.Fatal(err)
		}
	}
	stale := func(db *orm.DB) int64 {
		t.Helper()
		n, err := orm.Query[contenttypes.ContentType](db).Filter("model", "Fake").Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	djangotest.AssertEqual(t, stale(app.DB), int64(1))
	djangotest.AssertEqual(t, stale(app.Database("other")), int64(0))
}

// Ported from Django: tests/multiple_database/tests.py::ConnectionRouterTestCase.test_router_init_default
//
// The application asks the routers of Settings.DatabaseRouters, in order.
//
// Go: router values stand for the import paths of DATABASE_ROUTERS, and
// two routers of this file stand for TestRouter and WriteRouter.
func TestMultiDBRouterInitDefault(t *testing.T) {
	app := newTwoDBApp(t, twoDBSettings(t, authRouter{}, otherOnlyRouter{}))
	routers := app.DB.Router().Routers()
	names := make([]string, 0, len(routers))
	for _, r := range routers {
		names = append(names, fmt.Sprintf("%T", r))
	}
	djangotest.AssertEqual(t, names, []string{"djangogo_test.authRouter", "djangogo_test.otherOnlyRouter"})
}
