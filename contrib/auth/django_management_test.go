package auth_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Report declares a permission beyond the default four, like the model of
// test_default_permissions after Permission._meta.permissions is set.
type Report struct {
	ID    int64
	Title string `orm:"max_length=50"`
}

// Permissions is Django's Meta.permissions.
func (Report) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "my_custom_permission", Name: "Some permission"}}
}

// CustomOnly has no default permissions, like the model of
// test_default_permissions after Permission._meta.default_permissions is
// emptied.
type CustomOnly struct {
	ID int64
}

// Permissions is Django's Meta.permissions.
func (CustomOnly) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "my_custom_permission", Name: "Some permission"}}
}

// DefaultPermissions is Django's Meta.default_permissions.
func (CustomOnly) DefaultPermissions() []string { return nil }

// UserProxy is Django's auth_tests.UserProxy, a proxy of auth.User in an app
// of its own.
type UserProxy struct{ auth.User }

// Meta makes UserProxy a proxy.
func (UserProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Permissions is Django's Meta.permissions.
func (UserProxy) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "use_different_app_label", Name: "May use a different app label"}}
}

// permissionModels is authModels plus the models that declare permissions.
func permissionModels() []any {
	return append(authModels(), djangotest.App("auth_tests", &Report{}, &CustomOnly{}, &UserProxy{}))
}

// countPerms returns the number of permissions of the content type of
// instance.
func countPerms(t *testing.T, db *orm.DB, instance any) int64 {
	t.Helper()
	ctx := context.Background()
	ct, err := contenttypes.GetForInstance(ctx, db, instance)
	must(t, err)
	n, err := orm.Query[auth.Permission](db).Filter("content_type_id", ct.ID).Count(ctx)
	must(t, err)
	return n
}

// Ported from Django: tests/auth_tests/test_management.py::CreatePermissionsTests.test_default_permissions
//
// Django changes the Meta options of Permission between two runs. Model
// options are fixed at compile time here, so two models stand for the two
// states.
func TestCreatePermissionsDefaultPermissions(t *testing.T) {
	djangotest.EachDB(t, permissionModels(), func(t *testing.T, db *orm.DB) {
		_, err := auth.SyncPermissions(context.Background(), db)
		must(t, err)

		// view/add/change/delete permission by default + custom permission
		djangotest.AssertEqual(t, countPerms(t, db, &Report{}), int64(5))
		// custom permission only since default permissions is empty
		djangotest.AssertEqual(t, countPerms(t, db, &CustomOnly{}), int64(1))
	})
}

// Ported from Django: tests/auth_tests/test_management.py::CreatePermissionsTests.test_unavailable_models
//
// #24075 - Permissions shouldn't be created or deleted if the ContentType or
// Permission models aren't available.
func TestCreatePermissionsUnavailableModels(t *testing.T) {
	ctx := context.Background()
	// Unavailable contenttypes.ContentType
	db := djangotest.NewDB(t, auth.App{})
	djangotest.AssertNumQueries(t, db, 0, func() {
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
	})
	// Unavailable auth.Permission
	db = djangotest.NewDB(t, contenttypes.App{})
	djangotest.AssertNumQueries(t, db, 0, func() {
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
	})
}

// Ported from Django: tests/auth_tests/test_management.py::CreatePermissionsTests.test_create_permissions_checks_contenttypes_created
//
// The content type of Group is cached and then removed from the table, as a
// flush would do. SyncPermissions has to create it again instead of pointing
// permissions at the id that is gone.
func TestCreatePermissionsChecksContentTypesCreated(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Warm the cache.
		stale, err := contenttypes.GetForInstance(ctx, db, &auth.Group{})
		must(t, err)
		_, err = orm.Query[contenttypes.ContentType](db).Filter("app_label", "auth", "model", "group").Delete(ctx)
		must(t, err)

		_, err = auth.SyncPermissions(ctx, db)
		must(t, err)

		fresh, err := contenttypes.GetByNaturalKey(ctx, db, "auth", "group")
		must(t, err)
		djangotest.AssertNotEqual(t, fresh.ID, stale.ID)
		djangotest.AssertEqual(t, countPerms(t, db, &auth.Group{}), int64(4))
	})
}

// Ported from Django: tests/auth_tests/test_management.py::CreatePermissionsTests.test_permission_with_proxy_content_type_created
//
// A proxy model's permissions use its own content type rather than the
// content type of the concrete model.
func TestCreatePermissionsWithProxyContentTypeCreated(t *testing.T) {
	djangotest.EachDB(t, permissionModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)

		ct, err := contenttypes.GetByNaturalKey(ctx, db, "auth_tests", "userproxy")
		must(t, err)
		exists, err := orm.Query[auth.Permission](db).Filter("content_type_id", ct.ID, "codename", "add_userproxy").Exists(ctx)
		must(t, err)
		djangotest.AssertEqual(t, exists, true)
	})
}

// No Django test exists: a proxy model gets the default permissions and only
// the permissions it declares itself. Go promotes the Permissions and
// DefaultPermissions methods of the embedded model, and they do not count,
// as Django proxies do not inherit Meta.permissions and
// Meta.default_permissions. The names use the verbose name of the model.
func TestCreatePermissionsProxyDoesNotInherit(t *testing.T) {
	models := append(authModels(), djangotest.App("auth_tests", &CustomOnly{}, &CustomOnlyProxy{}, &NamedReport{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)

		names := func(instance any) []string {
			t.Helper()
			ct, err := contenttypes.GetForInstance(ctx, db, instance, contenttypes.ForConcreteModel(false))
			must(t, err)
			perms, err := orm.Query[auth.Permission](db).Filter("content_type_id", ct.ID).OrderBy("codename").All(ctx)
			must(t, err)
			got := make([]string, 0, len(perms))
			for _, p := range perms {
				got = append(got, p.Codename+": "+p.Name)
			}
			return got
		}
		djangotest.AssertSequenceEqual(t, names(&CustomOnly{}), []string{"my_custom_permission: Some permission"})
		djangotest.AssertSequenceEqual(t, names(&CustomOnlyProxy{}), []string{
			"add_customonlyproxy: Can add custom only proxy",
			"change_customonlyproxy: Can change custom only proxy",
			"delete_customonlyproxy: Can delete custom only proxy",
			"view_customonlyproxy: Can view custom only proxy",
		})
		djangotest.AssertSequenceEqual(t, names(&NamedReport{}), []string{
			"add_namedreport: Can add quarterly report",
			"change_namedreport: Can change quarterly report",
			"delete_namedreport: Can delete quarterly report",
			"view_namedreport: Can view quarterly report",
		})
	})
}

// CustomOnlyProxy is a proxy of CustomOnly that declares no permissions.
type CustomOnlyProxy struct{ CustomOnly }

// Meta makes CustomOnlyProxy a proxy.
func (CustomOnlyProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// NamedReport has a verbose name of its own.
type NamedReport struct {
	ID int64
}

// Meta sets the verbose name.
func (NamedReport) Meta() orm.Meta { return orm.Meta{VerboseName: "quarterly report"} }

// defaultDBRouter routes all writes to default (Django's DefaultDBRouter).
type defaultDBRouter struct{}

func (defaultDBRouter) DBForWrite(*orm.Model, orm.Hints) string { return orm.DefaultAlias }

// Ported from Django: tests/auth_tests/test_management.py::CreatePermissionsMultipleDatabasesTests.test_set_permissions_fk_to_using_parameter
//
// SyncPermissions writes to the database of its handle, whatever the
// routers say. It creates one permission per INSERT, so the number of
// queries is not ported.
func TestCreatePermissionsMultipleDatabasesUsingParameter(t *testing.T) {
	models := append(authModels(), djangotest.Alias("other"), djangotest.Routers{defaultDBRouter{}})
	djangotest.EachDB(t, models, func(t *testing.T, other *orm.DB) {
		ctx := context.Background()
		_, err := orm.Query[auth.Permission](other).Delete(ctx)
		must(t, err)
		var last string
		remove := other.AddQueryHook(func(_ context.Context, query string, _ []any) { last = query })
		_, err = auth.SyncPermissions(ctx, other)
		remove()
		must(t, err)
		if !strings.Contains(strings.ToUpper(last), "INSERT INTO") {
			t.Errorf("last query %q, want an INSERT", last)
		}
		n, err := orm.Query[auth.Permission](other).Count(ctx)
		must(t, err)
		if n == 0 {
			t.Error("no permission on other")
		}
	})
}

// TestSyncPermissionsNamesAndIdempotence checks the codenames and names of
// the default permissions and that a second run creates nothing.
func TestSyncPermissionsNamesAndIdempotence(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		created, err := auth.SyncPermissions(ctx, db)
		must(t, err)

		ct, err := contenttypes.GetForInstance(ctx, db, &contenttypes.ContentType{})
		must(t, err)
		perms, err := orm.Query[auth.Permission](db).Filter("content_type_id", ct.ID).OrderBy("id").All(ctx)
		must(t, err)
		got := make([][2]string, 0, len(perms))
		for _, p := range perms {
			got = append(got, [2]string{p.Codename, p.Name})
		}
		djangotest.AssertSequenceEqual(t, got, [][2]string{
			{"add_contenttype", "Can add content type"},
			{"change_contenttype", "Can change content type"},
			{"delete_contenttype", "Can delete content type"},
			{"view_contenttype", "Can view content type"},
		})

		// ContentType, User, Group, Permission and the session Record get four
		// permissions each; the three tables of the many-to-many relations get
		// none, as in Django.
		djangotest.AssertEqual(t, len(created), 20)

		again, err := auth.SyncPermissions(ctx, db)
		must(t, err)
		djangotest.AssertEqual(t, len(again), 0)
		total, err := orm.Query[auth.Permission](db).Count(ctx)
		must(t, err)
		djangotest.AssertEqual(t, total, int64(20))
	})
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_actual_implementation
func TestGetDefaultUsernameActualImplementation(t *testing.T) {
	// SystemUsername returns a string, "" when no user is found; there is
	// nothing further to assert about the name of the user running the test.
	t.Logf("system username: %q", auth.SystemUsername())
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_getuser_raises_exception
func TestGetDefaultUsernameGetuserRaisesException(t *testing.T) {
	t.Skip("Go has no getpass.getuser to make raise; SystemUsername returns \"\" when the lookup fails")
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_simple
func TestGetDefaultUsernameSimple(t *testing.T) {
	db := newTestDB(t)
	got, err := auth.DefaultUsername(context.Background(), db, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "joe")
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_existing
func TestGetDefaultUsernameExisting(t *testing.T) {
	db := newTestDB(t)
	createUser(t, db, "joe", "")
	got, err := auth.DefaultUsername(context.Background(), db, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "")
	got, err = auth.DefaultUsername(context.Background(), nil, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "joe")
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_i18n
func TestGetDefaultUsernameI18n(t *testing.T) {
	db := newTestDB(t)
	// 'Julia' with accented 'u':
	got, err := auth.DefaultUsername(context.Background(), db, "Júlia")
	must(t, err)
	djangotest.AssertEqual(t, got, "julia")
}

// Ported from Django: tests/auth_tests/test_management.py::GetDefaultUsernameTestCase.test_with_database
func TestGetDefaultUsernameWithDatabase(t *testing.T) {
	ctx := context.Background()
	db, other := newTestDB(t), newTestDB(t)
	err := orm.Query[auth.User](db).Create(ctx, &auth.User{Username: "joe"})
	must(t, err)
	got, err := auth.DefaultUsername(ctx, db, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "")
	got, err = auth.DefaultUsername(ctx, other, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "joe")

	err = orm.Query[auth.User](other).Create(ctx, &auth.User{Username: "joe"})
	must(t, err)
	got, err = auth.DefaultUsername(ctx, other, "joe")
	must(t, err)
	djangotest.AssertEqual(t, got, "")
}

// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithDifferentAppLabelTests.test_proxy_model_permissions_contenttype: it runs auth migration 0011_update_proxy_permissions, which moves pre-Django 2.2 proxy permissions; djangogo has no auth migrations, and SyncPermissions puts proxy permissions on the proxy content type from the start (TestCreatePermissionsWithProxyContentTypeCreated)
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithDifferentAppLabelTests.test_user_has_now_proxy_model_permissions: it runs auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithDifferentAppLabelTests.test_migrate_backwards: it reverses auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithDifferentAppLabelTests.test_user_keeps_same_permissions_after_migrating_backward: it reverses auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithSameAppLabelTests.test_proxy_model_permissions_contenttype: it runs auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithSameAppLabelTests.test_user_still_has_proxy_model_permissions: it runs auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithSameAppLabelTests.test_migrate_backwards: it reverses auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithSameAppLabelTests.test_user_keeps_same_permissions_after_migrating_backward: it reverses auth migration 0011_update_proxy_permissions; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::ProxyModelWithSameAppLabelTests.test_migrate_with_existing_target_permission: it runs auth migration 0011_update_proxy_permissions on a conflicting permission; djangogo has no auth migrations
// No Go counterpart: tests/auth_tests/test_migrations.py::MultiDBProxyModelAppLabelTests.test_migrate_other_database: it runs auth migration 0011_update_proxy_permissions on another database; djangogo has no auth migrations
