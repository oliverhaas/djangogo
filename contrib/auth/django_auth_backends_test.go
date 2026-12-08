package auth_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// simpleBackend is tests/auth_tests/test_auth_backends.py::SimpleBackend: a
// backend that only lists permissions.
type simpleBackend struct{ auth.BaseBackend }

func (simpleBackend) Name() string { return "auth_test.simpleBackend" }

func (simpleBackend) GetUserPermissions(context.Context, *orm.DB, auth.BaseUser) ([]string, error) {
	return []string{"user_perm"}, nil
}

func (simpleBackend) GetGroupPermissions(context.Context, *orm.DB, auth.BaseUser) ([]string, error) {
	return []string{"group_perm"}, nil
}

// permissionDeniedBackend is
// tests/auth_tests/test_auth_backends.py::PermissionDeniedBackend: it stops
// every authentication and every permission check.
type permissionDeniedBackend struct{}

func (permissionDeniedBackend) Name() string { return "auth_test.permissionDeniedBackend" }

func (permissionDeniedBackend) Authenticate(context.Context, *orm.DB, string, string) (auth.BaseUser, error) {
	return nil, auth.ErrPermissionDenied
}

func (permissionDeniedBackend) GetUser(context.Context, *orm.DB, any) (auth.BaseUser, error) {
	return nil, nil
}

func (permissionDeniedBackend) HasPerm(context.Context, *orm.DB, auth.BaseUser, string) (bool, error) {
	return false, auth.ErrPermissionDenied
}

func (permissionDeniedBackend) HasModulePerms(context.Context, *orm.DB, auth.BaseUser, string) (bool, error) {
	return false, auth.ErrPermissionDenied
}

// useBackends configures the given backends for the duration of the test.
func useBackends(t *testing.T, backends ...auth.Backend) {
	t.Helper()
	cfg := auth.CurrentConfig()
	cfg.Backends = backends
	t.Cleanup(auth.Configure(cfg))
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_get_user_permissions
func TestBaseBackendGetUserPermissions(t *testing.T) {
	useBackends(t, simpleBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	perms, err := auth.GetUserPermissions(context.Background(), db, user)
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"user_perm"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_get_group_permissions
func TestBaseBackendGetGroupPermissions(t *testing.T) {
	useBackends(t, simpleBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	perms, err := auth.GetGroupPermissions(context.Background(), db, user)
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"group_perm"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_get_all_permissions
func TestBaseBackendGetAllPermissions(t *testing.T) {
	useBackends(t, simpleBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	perms, err := auth.GetAllPermissions(context.Background(), db, user)
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"group_perm", "user_perm"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_has_perm
//
// Go: the check on an object goes through HasObjectPerm.
func TestBaseBackendHasPerm(t *testing.T) {
	useBackends(t, simpleBackend{})
	db := newTestDB(t)
	ctx := context.Background()
	user := createUser(t, db, "test", "test")
	for perm, want := range map[string]bool{"user_perm": true, "group_perm": true} {
		got, err := auth.HasPerm(ctx, db, user, perm)
		must(t, err)
		if got != want {
			t.Errorf("HasPerm(%q) = %v, want %v", perm, got, want)
		}
	}
	got, err := auth.HasObjectPerm(ctx, db, user, "other_perm", testObj{})
	must(t, err)
	djangotest.AssertEqual(t, got, false)
}

// backendCase is the user model of a subclass of Django's
// BaseModelBackendTest.
type backendCase struct {
	// models returns the registry of the test.
	models func() []any
	// createUsers inserts the user and the superuser of create_users, both
	// with the password "test".
	createUsers func(t *testing.T, db *orm.DB) (user, superuser auth.BaseUser)
}

// eachDB runs fn on every available dialect with the models of c.
func (c backendCase) eachDB(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, c.models(), fn)
}

// modelBackendCase is ModelBackendTest, with auth.User.
var modelBackendCase = backendCase{
	models: authModels,
	createUsers: func(t *testing.T, db *orm.DB) (auth.BaseUser, auth.BaseUser) {
		t.Helper()
		user := createUser(t, db, "test", "test")
		superuser, err := auth.CreateSuperuser(context.Background(), db, "test2", "test2@example.com", "test")
		must(t, err)
		return user, superuser
	},
}

// extensionUserCase is ExtensionUserModelBackendTest, with ExtensionUser.
var extensionUserCase = backendCase{
	models: func() []any { return customUserModels(&ExtensionUser{}) },
	createUsers: func(t *testing.T, db *orm.DB) (auth.BaseUser, auth.BaseUser) {
		t.Helper()
		user := &ExtensionUser{DateOfBirth: orm.NewDate(2006, 4, 25)}
		user.Username, user.Email, user.IsActive = "test", "test@example.com", true
		superuser := &ExtensionUser{DateOfBirth: orm.NewDate(1976, 11, 8)}
		superuser.Username, superuser.Email, superuser.IsActive = "test2", "test2@example.com", true
		superuser.IsStaff, superuser.IsSuperuser = true, true
		return insertUser(t, db, user), insertUser(t, db, superuser)
	},
}

// customPermissionsUserCase is CustomPermissionsUserModelBackendTest, with
// CustomPermissionsUser.
var customPermissionsUserCase = backendCase{
	models: func() []any { return customUserModels(&CustomPermissionsUser{}) },
	createUsers: func(t *testing.T, db *orm.DB) (auth.BaseUser, auth.BaseUser) {
		t.Helper()
		user := &CustomPermissionsUser{Email: "test@example.com", DateOfBirth: orm.NewDate(2006, 4, 25)}
		superuser := &CustomPermissionsUser{Email: "test2@example.com", DateOfBirth: orm.NewDate(1976, 11, 8)}
		superuser.IsSuperuser = true
		return insertUser(t, db, user), insertUser(t, db, superuser)
	},
}

// insertUser sets the password "test" on u and saves it.
func insertUser(t *testing.T, db *orm.DB, u auth.BaseUser) auth.BaseUser {
	t.Helper()
	must(t, u.SetPassword("test"))
	m := userModel(t, db.Registry(), u)
	must(t, orm.BaseQueryModel(db, m).Create(context.Background(), u))
	return u
}

// reloadUser returns a fresh copy of u with an empty permission cache
// (Django's UserModel._default_manager.get(pk=user.pk)).
func reloadUser(t *testing.T, db *orm.DB, u auth.BaseUser) auth.BaseUser {
	t.Helper()
	m := userModel(t, db.Registry(), u)
	pk, ok := m.PKOf(u)
	if !ok {
		t.Fatalf("%T has no primary key", u)
	}
	got, err := orm.DefaultQueryModel(db, m).Get(context.Background(), "pk", pk)
	must(t, err)
	return got.(auth.BaseUser)
}

// setUserFlag sets the boolean field attr of u to value and stores it
// (Django's user.<attr> = value and user.save()). It reports false when the
// model of u has no such field.
func setUserFlag(t *testing.T, db *orm.DB, u auth.BaseUser, attr string, value bool) bool {
	t.Helper()
	m := userModel(t, db.Registry(), u)
	f, ok := m.FieldByAttr(attr)
	if !ok {
		return false
	}
	reflect.ValueOf(u).Elem().FieldByIndex(f.Index).SetBool(value)
	pk, _ := m.PKOf(u)
	_, err := orm.BaseQueryModel(db, m).Filter("pk", pk).Update(context.Background(), attr, value)
	must(t, err)
	return true
}

// deactivate makes u inactive (Django's user.is_active = False and
// user.save()). On a model without an is_active field Python sets a plain
// attribute on the instance; there deactivate wraps u in inactiveUser.
func deactivate(t *testing.T, db *orm.DB, u auth.BaseUser) auth.BaseUser {
	t.Helper()
	if setUserFlag(t, db, u, "is_active", false) {
		return u
	}
	return inactiveUser{u}
}

// inactiveUser is a stored user whose IsActive reports false.
type inactiveUser struct{ auth.BaseUser }

// IsActive reports false.
func (inactiveUser) IsActive() bool { return false }

// patchedAnonymous is a stored user whose IsAnonymous reports true, like
// Django's mock.patch.object(UserModel, "is_anonymous", True).
type patchedAnonymous struct{ auth.BaseUser }

// IsAnonymous reports true.
func (patchedAnonymous) IsAnonymous() bool { return true }

// addUserPermissions grants perms to u (Django's
// user.user_permissions.add).
func addUserPermissions(t *testing.T, db *orm.DB, u auth.BaseUser, perms ...*auth.Permission) {
	t.Helper()
	must(t, orm.Many[auth.Permission](db, u, "user_permissions").Add(context.Background(), perms...))
}

// addUserGroups makes u a member of groups (Django's user.groups.add).
func addUserGroups(t *testing.T, db *orm.DB, u auth.BaseUser, groups ...*auth.Group) {
	t.Helper()
	must(t, orm.Many[auth.Group](db, u, "groups").Add(context.Background(), groups...))
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_has_perm
//
// runHasPerm runs the test of the mixin; the Test functions below run it for
// each of its subclasses.
func runHasPerm(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		hasPerm := func(u auth.BaseUser) bool {
			t.Helper()
			ok, err := auth.HasPerm(ctx, db, u, "auth.test")
			must(t, err)
			return ok
		}

		user, _ := c.createUsers(t, db)
		user = reloadUser(t, db, user)
		djangotest.AssertEqual(t, hasPerm(user), false)

		setUserFlag(t, db, user, "is_staff", true)
		djangotest.AssertEqual(t, hasPerm(user), false)

		setUserFlag(t, db, user, "is_superuser", true)
		djangotest.AssertEqual(t, hasPerm(user), true)

		setUserFlag(t, db, user, "is_staff", true)
		setUserFlag(t, db, user, "is_superuser", true)
		user = deactivate(t, db, user)
		djangotest.AssertEqual(t, hasPerm(user), false)
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_custom_perms
//
// runCustomPerms runs the test for one subclass of the mixin.
func runCustomPerms(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		all := func(u auth.BaseUser) []string {
			t.Helper()
			perms, err := auth.GetAllPermissions(ctx, db, u)
			must(t, err)
			return perms
		}
		userPerms := func(u auth.BaseUser) []string {
			t.Helper()
			perms, err := auth.GetUserPermissions(ctx, db, u)
			must(t, err)
			return perms
		}
		groupPerms := func(u auth.BaseUser) []string {
			t.Helper()
			perms, err := auth.GetGroupPermissions(ctx, db, u)
			must(t, err)
			return perms
		}
		hasPerms := func(u auth.BaseUser, perms ...string) bool {
			t.Helper()
			ok, err := auth.HasPerms(ctx, db, u, perms...)
			must(t, err)
			return ok
		}
		hasModulePerms := func(u auth.BaseUser, app string) bool {
			t.Helper()
			ok, err := auth.HasModulePerms(ctx, db, u, app)
			must(t, err)
			return ok
		}

		user, _ := c.createUsers(t, db)
		user = reloadUser(t, db, user)
		addUserPermissions(t, db, user, groupPerm(t, db, "test", "test"))

		// Reloading the user purges the permission cache.
		user = reloadUser(t, db, user)
		djangotest.AssertSequenceEqual(t, all(user), []string{"auth.test"})
		djangotest.AssertSequenceEqual(t, userPerms(user), []string{"auth.test"})
		djangotest.AssertSequenceEqual(t, groupPerms(user), []string{})
		djangotest.AssertEqual(t, hasModulePerms(user, "Group"), false)
		djangotest.AssertEqual(t, hasModulePerms(user, "auth"), true)

		addUserPermissions(t, db, user, groupPerm(t, db, "test2", "test2"))
		addUserPermissions(t, db, user, groupPerm(t, db, "test3", "test3"))
		user = reloadUser(t, db, user)
		expectedUserPerms := []string{"auth.test", "auth.test2", "auth.test3"}
		djangotest.AssertSequenceEqual(t, all(user), expectedUserPerms)
		djangotest.AssertEqual(t, hasPerms(user, "test"), false)
		djangotest.AssertEqual(t, hasPerms(user, "auth.test"), true)
		djangotest.AssertEqual(t, hasPerms(user, "auth.test2", "auth.test3"), true)

		group := createGroup(t, db, "test_group")
		must(t, group.AddPermissions(ctx, db, groupPerm(t, db, "test_group", "test_group")))
		addUserGroups(t, db, user, group)
		user = reloadUser(t, db, user)
		djangotest.AssertSequenceEqual(t, all(user), []string{"auth.test", "auth.test2", "auth.test3", "auth.test_group"})
		djangotest.AssertSequenceEqual(t, userPerms(user), expectedUserPerms)
		djangotest.AssertSequenceEqual(t, groupPerms(user), []string{"auth.test_group"})
		djangotest.AssertEqual(t, hasPerms(user, "auth.test3", "auth.test_group"), true)

		anonymous := auth.AnonymousUser{}
		djangotest.AssertEqual(t, hasPerms(anonymous, "test"), false)
		djangotest.AssertEqual(t, hasPerms(anonymous, "auth.test2", "auth.test3"), false)
	})
}

// permissionFixture gives the user of c one direct permission and one
// through a group, as test_anonymous_has_no_permissions and
// test_inactive_has_no_permissions set up, and returns the user.
func permissionFixture(t *testing.T, db *orm.DB, c backendCase) auth.BaseUser {
	t.Helper()
	ctx := context.Background()
	user, _ := c.createUsers(t, db)
	user = reloadUser(t, db, user)
	addUserPermissions(t, db, user, groupPerm(t, db, "test", "test_user"))
	group := createGroup(t, db, "test_group")
	addUserGroups(t, db, user, group)
	must(t, group.AddPermissions(ctx, db, groupPerm(t, db, "test2", "test_group")))
	return user
}

// backendPerms returns the user, group and all permissions the model backend
// reports for u.
func backendPerms(t *testing.T, db *orm.DB, u auth.BaseUser) (user, group, all []string) {
	t.Helper()
	ctx := context.Background()
	backend := auth.ModelBackend{}
	user, err := backend.GetUserPermissions(ctx, db, u)
	must(t, err)
	group, err = backend.GetGroupPermissions(ctx, db, u)
	must(t, err)
	all = append(append([]string{}, group...), user...)
	return user, group, all
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_anonymous_has_no_permissions
// Go: Django patches is_anonymous on the user model; the port wraps the user
// in patchedAnonymous.
//
// runAnonymousHasNoPermissions runs the test for one subclass of the mixin.
func runAnonymousHasNoPermissions(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		u := permissionFixture(t, db, c)
		user, group, all := backendPerms(t, db, u)
		djangotest.AssertSequenceEqual(t, all, []string{"auth.test_group", "auth.test_user"})
		djangotest.AssertSequenceEqual(t, user, []string{"auth.test_user"})
		djangotest.AssertSequenceEqual(t, group, []string{"auth.test_group"})

		user, group, all = backendPerms(t, db, patchedAnonymous{u})
		djangotest.AssertSequenceEqual(t, all, []string{})
		djangotest.AssertSequenceEqual(t, user, []string{})
		djangotest.AssertSequenceEqual(t, group, []string{})
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_inactive_has_no_permissions
//
// runInactiveHasNoPermissions runs the test for one subclass of the mixin.
func runInactiveHasNoPermissions(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		u := permissionFixture(t, db, c)
		user, group, all := backendPerms(t, db, u)
		djangotest.AssertSequenceEqual(t, all, []string{"auth.test_group", "auth.test_user"})
		djangotest.AssertSequenceEqual(t, user, []string{"auth.test_user"})
		djangotest.AssertSequenceEqual(t, group, []string{"auth.test_group"})

		u = deactivate(t, db, u)
		user, group, all = backendPerms(t, db, u)
		djangotest.AssertSequenceEqual(t, all, []string{})
		djangotest.AssertSequenceEqual(t, user, []string{})
		djangotest.AssertSequenceEqual(t, group, []string{})
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_get_all_superuser_permissions
//
// runGetAllSuperuserPermissions runs the test for one subclass of the mixin:
// a superuser has all permissions. Refs #14795.
func runGetAllSuperuserPermissions(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)
		_, superuser := c.createUsers(t, db)

		perms, err := auth.GetAllPermissions(ctx, db, reloadUser(t, db, superuser))
		must(t, err)
		count, err := orm.Query[auth.Permission](db).Count(ctx)
		must(t, err)
		if count == 0 {
			t.Fatal("SyncPermissions created no permission")
		}
		djangotest.AssertEqual(t, int64(len(perms)), count)
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_has_perm
func TestModelBackendHasPerm(t *testing.T) { runHasPerm(t, modelBackendCase) }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_custom_perms
func TestModelBackendCustomPerms(t *testing.T) { runCustomPerms(t, modelBackendCase) }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_anonymous_has_no_permissions
func TestModelBackendAnonymousHasNoPermissions(t *testing.T) {
	runAnonymousHasNoPermissions(t, modelBackendCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_inactive_has_no_permissions
func TestModelBackendInactiveHasNoPermissions(t *testing.T) {
	runInactiveHasNoPermissions(t, modelBackendCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_get_all_superuser_permissions
func TestModelBackendGetAllSuperuserPermissions(t *testing.T) {
	runGetAllSuperuserPermissions(t, modelBackendCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_has_perm
func TestExtensionUserModelBackendHasPerm(t *testing.T) { runHasPerm(t, extensionUserCase) }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_custom_perms
func TestExtensionUserModelBackendCustomPerms(t *testing.T) { runCustomPerms(t, extensionUserCase) }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_anonymous_has_no_permissions
func TestExtensionUserModelBackendAnonymousHasNoPermissions(t *testing.T) {
	runAnonymousHasNoPermissions(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_inactive_has_no_permissions
func TestExtensionUserModelBackendInactiveHasNoPermissions(t *testing.T) {
	runInactiveHasNoPermissions(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_get_all_superuser_permissions
func TestExtensionUserModelBackendGetAllSuperuserPermissions(t *testing.T) {
	runGetAllSuperuserPermissions(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_has_perm
//
// CustomPermissionsUser has no is_staff and no is_active field, so setting
// them stores nothing. See deactivate.
func TestCustomPermissionsUserModelBackendHasPerm(t *testing.T) {
	runHasPerm(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_custom_perms
func TestCustomPermissionsUserModelBackendCustomPerms(t *testing.T) {
	runCustomPerms(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_anonymous_has_no_permissions
func TestCustomPermissionsUserModelBackendAnonymousHasNoPermissions(t *testing.T) {
	runAnonymousHasNoPermissions(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_inactive_has_no_permissions
//
// CustomPermissionsUser has no is_active field. See deactivate.
func TestCustomPermissionsUserModelBackendInactiveHasNoPermissions(t *testing.T) {
	runInactiveHasNoPermissions(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_get_all_superuser_permissions
func TestCustomPermissionsUserModelBackendGetAllSuperuserPermissions(t *testing.T) {
	runGetAllSuperuserPermissions(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_authenticate_inactive
//
// An inactive user can't authenticate.
func TestAuthenticateInactive(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	user := createUser(t, db, "test", "test")

	got, err := auth.Authenticate(ctx, db, "test", "test")
	if err != nil {
		t.Fatalf("Authenticate(active user): %v", err)
	}
	if got.(*auth.User).ID != user.ID {
		t.Errorf("Authenticate returned user %d, want %d", got.(*auth.User).ID, user.ID)
	}

	user.IsActive = false
	saveFlags(t, db, user)
	_, err = auth.Authenticate(ctx, db, "test", "test")
	djangotest.AssertErrorIs(t, err, auth.ErrInvalidCredentials)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_permission_denied
//
// The user is not authenticated after a backend raises permission denied
// (#2550).
func TestPermissionDeniedBackendStopsAuthentication(t *testing.T) {
	useBackends(t, permissionDeniedBackend{}, auth.ModelBackend{})
	db := newTestDB(t)
	createUser(t, db, "test", "test")
	rec := recordSignals(t)
	_, err := auth.Authenticate(context.Background(), db, "test", "test")
	djangotest.AssertErrorIs(t, err, auth.ErrInvalidCredentials)
	// user_login_failed signal is sent.
	djangotest.AssertEqual(t, len(rec.loginFailed), 1)
	djangotest.AssertEqual(t, rec.loginFailed[0].Credentials,
		map[string]string{"password": "********************", "username": "test"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_authenticates
func TestPermissionDeniedBackendAfterModelBackend(t *testing.T) {
	useBackends(t, auth.ModelBackend{}, permissionDeniedBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	got, err := auth.Authenticate(context.Background(), db, "test", "test")
	must(t, err)
	djangotest.AssertEqual(t, got.(*auth.User).ID, user.ID)
	djangotest.AssertEqual(t, got.Backend(), "auth.ModelBackend")
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_has_perm_denied
func TestPermissionDeniedBackendDeniesPerm(t *testing.T) {
	useBackends(t, permissionDeniedBackend{}, auth.ModelBackend{})
	db := newTestDB(t)
	ctx := context.Background()
	user := createUser(t, db, "test", "test")
	must(t, user.AddPermissions(ctx, db, groupPerm(t, db, "test", "test")))

	ok, err := auth.HasPerm(ctx, db, user, "auth.test")
	must(t, err)
	djangotest.AssertEqual(t, ok, false)
	ok, err = auth.HasModulePerms(ctx, db, user, "auth")
	must(t, err)
	djangotest.AssertEqual(t, ok, false)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_has_perm
func TestPermissionDeniedBackendAfterModelBackendHasPerm(t *testing.T) {
	useBackends(t, auth.ModelBackend{}, permissionDeniedBackend{})
	db := newTestDB(t)
	ctx := context.Background()
	user := createUser(t, db, "test", "test")
	must(t, user.AddPermissions(ctx, db, groupPerm(t, db, "test", "test")))

	ok, err := auth.HasPerm(ctx, db, user, "auth.test")
	must(t, err)
	djangotest.AssertEqual(t, ok, true)
	ok, err = auth.HasModulePerms(ctx, db, user, "auth")
	must(t, err)
	djangotest.AssertEqual(t, ok, true)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AllowAllUsersModelBackendTest.test_authenticate
func TestAllowAllUsersModelBackendAuthenticate(t *testing.T) {
	useBackends(t, auth.AllowAllUsersModelBackend{})
	db := newTestDB(t)
	ctx := context.Background()
	user, err := auth.CreateUser(ctx, db, "test", "test@example.com", "test", false, false, false)
	must(t, err)

	djangotest.AssertEqual(t, user.IsActive, false)
	got, err := auth.Authenticate(ctx, db, "test", "test")
	must(t, err)
	djangotest.AssertEqual(t, got.(*auth.User).ID, user.ID)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_type_error_raised
//
// An error within a backend is propagated properly (#18171) and not reported
// as bad credentials.
// Go: the TypeError of Django's TypeErrorBackend is an error the backend
// returns.
func TestAuthenticateBackendError(t *testing.T) {
	useBackends(t, failingBackend{})
	db := newTestDB(t)
	_, err := auth.Authenticate(context.Background(), db, "test", "test")
	if !errors.Is(err, errBackend) {
		t.Fatalf("Authenticate error = %v, want errBackend", err)
	}
}

// errBackend is the error failingBackend returns.
var errBackend = errors.New("backend unavailable")

// failingBackend fails every authentication with errBackend.
type failingBackend struct{ auth.BaseBackend }

func (failingBackend) Name() string { return "auth_test.failingBackend" }

func (failingBackend) Authenticate(context.Context, *orm.DB, string, string) (auth.BaseUser, error) {
	return nil, errBackend
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_authenticate_user_without_is_active_field
//
// A custom user without an is_active field is allowed to authenticate.
func TestAuthenticateUserWithoutIsActiveField(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&CustomUserWithoutIsActiveField{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := &CustomUserWithoutIsActiveField{Username: "test", Email: "test@example.com"}
		must(t, user.SetPassword("test"))
		must(t, orm.Query[CustomUserWithoutIsActiveField](db).Create(ctx, user))

		got, err := auth.Authenticate(ctx, db, "test", "test")
		must(t, err)
		djangotest.AssertEqual(t, got.(*CustomUserWithoutIsActiveField).ID, user.ID)
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomUserModelBackendAuthenticateTest.test_authenticate
//
// The model backend accepts the value of the USERNAME_FIELD of a custom user
// model as the username.
func TestCustomUserModelBackendAuthenticate(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&CustomUser{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := &CustomUser{Email: "test@example.com", IsActive: true, DateOfBirth: orm.NewDate(2006, 4, 25)}
		must(t, user.SetPassword("test"))
		must(t, orm.Query[CustomUser](db).Create(ctx, user))

		got, err := auth.Authenticate(ctx, db, "test@example.com", "test")
		must(t, err)
		djangotest.AssertEqual(t, got.(*CustomUser).ID, user.ID)
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::UUIDUserTests.test_login
//
// A custom user with a UUID primary key should be able to login.
func TestUUIDUserLogin(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&UUIDUser{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := &UUIDUser{}
		user.Username, user.IsActive = "uuid", true
		must(t, user.SetPassword("test"))
		must(t, orm.Query[UUIDUser](db).Create(ctx, user))

		s := newSite(t, db, whoami)
		if !s.Login("uuid", "test") {
			t.Fatal("Login(uuid) failed")
		}
		raw, ok := s.Session().Get(auth.SessionKey)
		if !ok {
			t.Fatal("the session holds no user")
		}
		text, ok := raw.(string)
		if !ok {
			t.Fatalf("the session holds the user key %#v, want a string", raw)
		}
		got, err := orm.Query[UUIDUser](db).Get(ctx, "pk", text)
		must(t, err)
		djangotest.AssertEqual(t, got.ID, user.ID)
		djangotest.AssertEqual(t, s.Get("/").Content(), "uuid")
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ImproperlyConfiguredUserModelTest.test_does_not_shadow_exception
//
// An error of GetUserModel reaches the caller of RequestUser (#21439).
func TestImproperlyConfiguredUserModelDoesNotShadowError(t *testing.T) {
	db := djangotest.NewDB(t, djangotest.Swap("AUTH_USER_MODEL", "thismodel.doesntexist"),
		contenttypes.App{}, auth.App{}, &sessions.Record{})
	store := sessions.NewDBStore(db)
	sess := store.New()
	sess.Set(auth.SessionKey, "1")
	sess.Set(auth.BackendSessionKey, auth.ModelBackend{}.Name())

	var err error
	h := sessions.Middleware(store, sessionCookieName)(auth.Middleware(db)(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, err = auth.RequestUser(r)
		})))
	client := djangotest.NewClient(t, h, djangotest.WithSessions(store, sessionCookieName))
	client.SaveSession(sess)
	client.Get("/")
	djangotest.AssertEqual(t, fmt.Sprint(err),
		"AUTH_USER_MODEL refers to model 'thismodel.doesntexist' that has not been installed")
}

// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_aget_user_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_aget_group_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_aget_all_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_ahas_perm: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_ahas_perms_perm_list_invalid: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_ahas_perm: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_acustom_perms: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_ahas_no_object_perm: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_aanonymous_has_no_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_ainactive_has_no_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_aget_all_superuser_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_aauthentication_timing: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_aauthenticate_inactive: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_aauthenticate_user_without_is_active_field: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::CustomUserModelBackendAuthenticateTest.test_aauthenticate: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::UUIDUserTests.test_alogin: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_ahas_perm: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_ahas_perms: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_ahas_perms_perm_list_invalid: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_ahas_module_perms: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_aget_all_permissions: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::NoBackendsTest.test_araises_exception: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_aauthenticate_permission_denied: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_aauthenticate: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_ahas_perm_denied: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::PermissionDeniedBackendTest.test_ahas_perm: async is out of scope
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_aauthenticate_sensitive_variables: async is out of scope

// No Go counterpart: tests/auth_tests/test_auth_backends.py::BaseBackendTest.test_has_perms_perm_list_invalid: HasPerms takes ...string, so a string or another value in place of the list does not compile
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_has_perms_perm_list_invalid: HasPerms takes ...string, so a string or another value in place of the list does not compile

// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_authenticate_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_clean_credentials_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_login_process_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_setpasswordform_validate_passwords_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_setpasswordform_validate_password_for_user_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_passwordchangeform_clean_old_password_sensitive_variables: the Go technical 500 page shows no local variables of frames, so there are none to hide

// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_skips_backends_with_decorated_method: it checks that inspect.signature sees through the sensitive_variables decorator; Go has no decorators, and the Backend interface fixes the arguments of Authenticate
// No Go counterpart: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_backend_uses_deferred_annotations: deferred annotations are a Python 3.14 language feature
// No Go counterpart: tests/auth_tests/test_auth_backends.py::SelectingBackendTests.test_non_string_backend: SetBackend takes a string, so a backend class in its place does not compile

// No Django test exists: a user model that implements
// auth.UserPermissionChecker answers HasPerm, HasPerms and HasModulePerms
// itself, like Django's CustomUser, whose has_perm and has_module_perms
// return True. The backends still list its permissions, and list none.
func TestUserPermissionChecker(t *testing.T) {
	djangotest.EachDB(t, customUserModels(&CustomUser{}), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user := &CustomUser{Email: "test@example.com", IsActive: true, DateOfBirth: orm.NewDate(2006, 4, 25)}
		must(t, user.SetPassword("test"))
		must(t, orm.Query[CustomUser](db).Create(ctx, user))

		ok, err := auth.HasPerm(ctx, db, user, "auth.test")
		must(t, err)
		djangotest.AssertEqual(t, ok, true)
		ok, err = auth.HasPerms(ctx, db, user, "auth.test2", "blog.add_post")
		must(t, err)
		djangotest.AssertEqual(t, ok, true)
		ok, err = auth.HasModulePerms(ctx, db, user, "blog")
		must(t, err)
		djangotest.AssertEqual(t, ok, true)
		perms, err := auth.GetAllPermissions(ctx, db, user)
		must(t, err)
		djangotest.AssertSequenceEqual(t, perms, []string{})
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_authentication_timing
//
// The hasher runs once whether the user exists or not (#20760).
// Go: the counting hasher is configured before the users are created, so the
// port needs no second set_password. Go's MD5Hasher.Verify does not go
// through Encode, so the port counts the calls of both.
//
// runAuthenticationTiming runs the test for one subclass of the mixin.
func runAuthenticationTiming(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		spy := newSpyHasher(false)
		useHashers(t, spy)
		user, _ := c.createUsers(t, db)
		runs := func() int { return *spy.encodes + *spy.verifies }

		*spy.encodes, *spy.verifies = 0, 0
		_, err := auth.Authenticate(ctx, db, auth.GetUsername(user), "test")
		must(t, err)
		djangotest.AssertEqual(t, runs(), 1)

		*spy.encodes, *spy.verifies = 0, 0
		_, err = auth.Authenticate(ctx, db, "no_such_user", "test")
		djangotest.AssertErrorIs(t, err, auth.ErrInvalidCredentials)
		djangotest.AssertEqual(t, runs(), 1)
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_authentication_without_credentials
//
// Go: Authenticate takes both credentials, so an empty string stands for a
// credential that Django leaves out.
//
// runAuthenticationWithoutCredentials runs the test for one subclass of the
// mixin.
func runAuthenticationWithoutCredentials(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		spy := newSpyHasher(false)
		useHashers(t, spy)
		user, _ := c.createUsers(t, db)

		*spy.encodes, *spy.verifies = 0, 0
		for _, credentials := range [][2]string{{"", ""}, {auth.GetUsername(user), ""}, {"", "test"}} {
			t.Run(fmt.Sprintf("username=%q,password=%q", credentials[0], credentials[1]), func(t *testing.T) {
				djangotest.AssertNumQueries(t, db, 0, func() {
					_, err := auth.Authenticate(ctx, db, credentials[0], credentials[1])
					djangotest.AssertErrorIs(t, err, auth.ErrInvalidCredentials)
				})
				djangotest.AssertEqual(t, *spy.encodes+*spy.verifies, 0)
			})
		}
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_authentication_timing
func TestModelBackendAuthenticationTiming(t *testing.T) {
	runAuthenticationTiming(t, modelBackendCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_authentication_without_credentials
func TestModelBackendAuthenticationWithoutCredentials(t *testing.T) {
	runAuthenticationWithoutCredentials(t, modelBackendCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_authentication_timing
func TestExtensionUserModelBackendAuthenticationTiming(t *testing.T) {
	runAuthenticationTiming(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_authentication_without_credentials
func TestExtensionUserModelBackendAuthenticationWithoutCredentials(t *testing.T) {
	runAuthenticationWithoutCredentials(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_authentication_timing
func TestCustomPermissionsUserModelBackendAuthenticationTiming(t *testing.T) {
	runAuthenticationTiming(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_authentication_without_credentials
func TestCustomPermissionsUserModelBackendAuthenticationWithoutCredentials(t *testing.T) {
	runAuthenticationWithoutCredentials(t, customPermissionsUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::NoBackendsTest.test_raises_exception
//
// An appropriate error is returned if no auth backends are provided.
// Go: Django passes the tuple ("perm", TestObj()) as the permission; the port
// asks for "perm". The error is ErrNoBackends, not Django's
// ImproperlyConfigured.
func TestNoBackendsRaisesError(t *testing.T) {
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	useBackends(t, []auth.Backend{}...)
	_, err := auth.HasPerm(context.Background(), db, user, "perm")
	djangotest.AssertErrorIs(t, err, auth.ErrNoBackends)
}

// simpleRowlevelBackend is
// tests/auth_tests/test_auth_backends.py::SimpleRowlevelBackend: it grants
// the permissions of the app "app1" to anonymous and active users.
type simpleRowlevelBackend struct{ auth.BaseBackend }

func (simpleRowlevelBackend) Name() string { return "auth_test.simpleRowlevelBackend" }

func (simpleRowlevelBackend) HasModulePerms(_ context.Context, _ *orm.DB, u auth.BaseUser, appLabel string) (bool, error) {
	return (u.IsAnonymous() || auth.IsActive(u)) && appLabel == "app1", nil
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::InActiveUserBackendTest.test_has_module_perms
func TestInactiveUserBackendHasModulePerms(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	db := newTestDB(t)
	ctx := context.Background()
	user := createUser(t, db, "test", "test")
	user.IsActive = false
	saveFlags(t, db, user)

	for _, app := range []string{"app1", "app2"} {
		ok, err := auth.HasModulePerms(ctx, db, user, app)
		must(t, err)
		djangotest.AssertEqual(t, ok, false)
	}
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_has_module_perms
//
// Go: the test needs no database, as Django's SimpleTestCase, so db is nil.
func TestAnonymousUserBackendHasModulePerms(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	ctx := context.Background()
	user := auth.AnonymousUser{}

	ok, err := auth.HasModulePerms(ctx, nil, user, "app1")
	must(t, err)
	djangotest.AssertEqual(t, ok, true)
	ok, err = auth.HasModulePerms(ctx, nil, user, "app2")
	must(t, err)
	djangotest.AssertEqual(t, ok, false)
}

// skippedBackend is tests/auth_tests/test_auth_backends.py::SkippedBackend.
// Its Authenticate is the one of BaseBackend, which knows no credentials.
type skippedBackend struct{ auth.BaseBackend }

func (skippedBackend) Name() string { return "auth_test.skippedBackend" }

// Ported from Django: tests/auth_tests/test_auth_backends.py::AuthenticateTests.test_skips_backends_without_arguments
//
// A backend that doesn't accept the credentials is skipped.
// Go: the Backend interface fixes the arguments of Authenticate, so the
// skipped backend is one that knows no credentials.
func TestAuthenticateSkipsBackendsWithoutArguments(t *testing.T) {
	useBackends(t, skippedBackend{}, auth.ModelBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	got, err := auth.Authenticate(context.Background(), db, "test", "test")
	must(t, err)
	djangotest.AssertEqual(t, got.(*auth.User).ID, user.ID)
}

// importedModelBackend is ModelBackend under the name of Django's
// tests/auth_tests/backend_alias.py::ImportedModelBackend.
type importedModelBackend struct{ auth.ModelBackend }

func (importedModelBackend) Name() string { return "auth_tests.backend_alias.ImportedModelBackend" }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ImportedBackendTests.test_backend_path
//
// The backend name stored in the session is the name of the configured
// backend (#23925).
// Go: Django imports the backend through an alias module; the Go backend
// names itself, and Login stores that name.
func TestImportedBackendPath(t *testing.T) {
	backend := importedModelBackend{}
	useBackends(t, backend)
	db := newTestDB(t)
	createUser(t, db, "username", "password")

	s := newSite(t, db, whoami)
	if !s.Login("username", "password") {
		t.Fatal("Login(username) failed")
	}
	got, ok := s.Session().Get(auth.BackendSessionKey)
	if !ok {
		t.Fatal("the session holds no backend")
	}
	djangotest.AssertEqual(t, got, any(backend.Name()))
}

// No Go counterpart: tests/auth_tests/test_handlers.py::ModWsgiHandlerTestCase.test_check_password: it tests django.contrib.auth.handlers.modwsgi, the Apache mod_wsgi authentication provider, which a Go server has no use for
// No Go counterpart: tests/auth_tests/test_handlers.py::ModWsgiHandlerTestCase.test_check_password_custom_user: it tests the Apache mod_wsgi authentication provider, which a Go server has no use for
// No Go counterpart: tests/auth_tests/test_handlers.py::ModWsgiHandlerTestCase.test_groups_for_user: it tests the Apache mod_wsgi group provider, which a Go server has no use for
// No Go counterpart: tests/auth_tests/test_handlers.py::ModWsgiHandlerTestCase.test_check_password_fake_runtime: it tests the Apache mod_wsgi authentication provider, which a Go server has no use for

// Ported from Django: tests/auth_tests/test_auth_backends.py::BaseModelBackendTest.test_has_no_object_perm
//
// The model backend grants no permission on a single object (#12462).
// Go: the checks on an object go through HasObjectPerm and
// GetAllObjectPermissions.
//
// runHasNoObjectPerm runs the test for one subclass of the mixin.
func runHasNoObjectPerm(t *testing.T, c backendCase) {
	t.Helper()
	c.eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		user, _ := c.createUsers(t, db)
		user = reloadUser(t, db, user)
		addUserPermissions(t, db, user, groupPerm(t, db, "test", "test"))

		ok, err := auth.HasObjectPerm(ctx, db, user, "auth.test", "object")
		must(t, err)
		djangotest.AssertEqual(t, ok, false)
		perms, err := auth.GetAllObjectPermissions(ctx, db, user, "object")
		must(t, err)
		djangotest.AssertSequenceEqual(t, perms, []string{})
		ok, err = auth.HasPerm(ctx, db, user, "auth.test")
		must(t, err)
		djangotest.AssertEqual(t, ok, true)
		perms, err = auth.GetAllPermissions(ctx, db, user)
		must(t, err)
		djangotest.AssertSequenceEqual(t, perms, []string{"auth.test"})
	})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::ModelBackendTest.test_has_no_object_perm
func TestModelBackendHasNoObjectPerm(t *testing.T) { runHasNoObjectPerm(t, modelBackendCase) }

// Ported from Django: tests/auth_tests/test_auth_backends.py::ExtensionUserModelBackendTest.test_has_no_object_perm
func TestExtensionUserModelBackendHasNoObjectPerm(t *testing.T) {
	runHasNoObjectPerm(t, extensionUserCase)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::CustomPermissionsUserModelBackendTest.test_has_no_object_perm
func TestCustomPermissionsUserModelBackendHasNoObjectPerm(t *testing.T) {
	runHasNoObjectPerm(t, customPermissionsUserCase)
}

// testObj is tests/auth_tests/test_auth_backends.py::TestObj, the object of
// the object permission tests.
type testObj struct{}

// HasObjectPerm grants every permission on a testObj to the user test2, the
// permission "anon" to the anonymous user and "inactive" to an inactive user.
func (simpleRowlevelBackend) HasObjectPerm(_ context.Context, _ *orm.DB, u auth.BaseUser, perm string, obj any) (bool, error) {
	if _, ok := obj.(testObj); !ok {
		return false, nil
	}
	switch {
	case auth.GetUsername(u) == "test2":
		return true, nil
	case u.IsAnonymous() && perm == "anon":
		return true, nil
	case !auth.IsActive(u) && perm == "inactive":
		return true, nil
	}
	return false, nil
}

// GetAllObjectPermissions lists the permissions on a testObj, and "none" for
// another object.
func (simpleRowlevelBackend) GetAllObjectPermissions(_ context.Context, _ *orm.DB, u auth.BaseUser, obj any) ([]string, error) {
	if _, ok := obj.(testObj); !ok {
		return []string{"none"}, nil
	}
	switch {
	case u.IsAnonymous():
		return []string{"anon"}, nil
	case auth.GetUsername(u) == "test2":
		return []string{"simple", "advanced"}, nil
	}
	return []string{"simple"}, nil
}

// GetGroupObjectPermissions grants "group_perm" on a testObj to the members
// of the group test_group.
func (simpleRowlevelBackend) GetGroupObjectPermissions(ctx context.Context, db *orm.DB, u auth.BaseUser, obj any) ([]string, error) {
	if _, ok := obj.(testObj); !ok {
		return []string{"none"}, nil
	}
	groups, err := orm.Many[auth.Group](db, u, "groups").All(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		if g.Name == "test_group" {
			return []string{"group_perm"}, nil
		}
	}
	return []string{"none"}, nil
}

// rowlevelUsers creates the users of Django's RowlevelBackendTest with
// ModelBackend and simpleRowlevelBackend configured.
func rowlevelUsers(t *testing.T) (db *orm.DB, user1, user2, user3 *auth.User) {
	t.Helper()
	useBackends(t, auth.ModelBackend{}, simpleRowlevelBackend{})
	db = newTestDB(t)
	return db, createUser(t, db, "test", "test"), createUser(t, db, "test2", "test"), createUser(t, db, "test3", "test")
}

// hasObjectPerm is auth.HasObjectPerms that fails the test on an error.
func hasObjectPerm(t *testing.T, db *orm.DB, u auth.BaseUser, obj any, perms ...string) bool {
	t.Helper()
	ok, err := auth.HasObjectPerms(context.Background(), db, u, obj, perms...)
	must(t, err)
	return ok
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::RowlevelBackendTest.test_has_perm
func TestRowlevelBackendHasPerm(t *testing.T) {
	db, user1, user2, user3 := rowlevelUsers(t)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user1, testObj{}, "perm"), false)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user2, testObj{}, "perm"), true)
	ok, err := auth.HasPerm(context.Background(), db, user2, "perm")
	must(t, err)
	djangotest.AssertEqual(t, ok, false)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user2, testObj{}, "simple", "advanced"), true)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user3, testObj{}, "perm"), false)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user3, testObj{}, "anon"), false)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user3, testObj{}, "simple", "advanced"), false)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::RowlevelBackendTest.test_get_all_permissions
func TestRowlevelBackendGetAllPermissions(t *testing.T) {
	db, user1, user2, _ := rowlevelUsers(t)
	ctx := context.Background()
	perms, err := auth.GetAllObjectPermissions(ctx, db, user1, testObj{})
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"simple"})
	perms, err = auth.GetAllObjectPermissions(ctx, db, user2, testObj{})
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"advanced", "simple"})
	perms, err = auth.GetAllPermissions(ctx, db, user2)
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::RowlevelBackendTest.test_get_group_permissions
func TestRowlevelBackendGetGroupPermissions(t *testing.T) {
	db, _, _, user3 := rowlevelUsers(t)
	addUserGroups(t, db, user3, createGroup(t, db, "test_group"))
	perms, err := auth.GetGroupObjectPermissions(context.Background(), db, user3, testObj{})
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"group_perm"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_has_perm
//
// Go: the test needs no database, as Django's SimpleTestCase, so db is nil.
func TestAnonymousUserBackendHasPerm(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	user := auth.AnonymousUser{}
	djangotest.AssertEqual(t, hasObjectPerm(t, nil, user, testObj{}, "perm"), false)
	djangotest.AssertEqual(t, hasObjectPerm(t, nil, user, testObj{}, "anon"), true)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_has_perms
func TestAnonymousUserBackendHasPerms(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	user := auth.AnonymousUser{}
	djangotest.AssertEqual(t, hasObjectPerm(t, nil, user, testObj{}, "anon"), true)
	djangotest.AssertEqual(t, hasObjectPerm(t, nil, user, testObj{}, "anon", "perm"), false)
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::AnonymousUserBackendTest.test_get_all_permissions
func TestAnonymousUserBackendGetAllPermissions(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	perms, err := auth.GetAllObjectPermissions(context.Background(), nil, auth.AnonymousUser{}, testObj{})
	must(t, err)
	djangotest.AssertSequenceEqual(t, perms, []string{"anon"})
}

// Ported from Django: tests/auth_tests/test_auth_backends.py::InActiveUserBackendTest.test_has_perm
func TestInactiveUserBackendHasPerm(t *testing.T) {
	useBackends(t, simpleRowlevelBackend{})
	db := newTestDB(t)
	user := createUser(t, db, "test", "test")
	user.IsActive = false
	saveFlags(t, db, user)

	djangotest.AssertEqual(t, hasObjectPerm(t, db, user, testObj{}, "perm"), false)
	djangotest.AssertEqual(t, hasObjectPerm(t, db, user, testObj{}, "inactive"), true)
}
