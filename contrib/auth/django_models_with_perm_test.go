package auth_test

// Ports of UserWithPermTestCase of tests/auth_tests/test_models.py.

import (
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// withPermBackend is tests/auth_tests/test_models.py::CustomModelBackend: it
// finds the users whose username starts with "charlie", or only
// charliebrown for that user as the object.
type withPermBackend struct{ auth.ModelBackend }

func (withPermBackend) Name() string { return "auth_tests.CustomModelBackend" }

func (withPermBackend) UsersWithPerm(db *orm.DB, _ any, opts auth.UsersWithPermOptions) (*orm.ModelQuerySet, error) {
	m, err := auth.GetUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	users := orm.DefaultQueryModel(db, m)
	if obj, ok := opts.Obj.(*auth.User); ok && obj.Username == "charliebrown" {
		return users.Filter("pk", obj.ID), nil
	}
	return users.Filter("username__startswith", "charlie"), nil
}

// withPermData holds the setUpTestData of UserWithPermTestCase.
type withPermData struct {
	db           *orm.DB
	permission   *auth.Permission
	user1        *auth.User
	user2        *auth.User
	userCharlie  *auth.User
	userCharlieB *auth.User
	superuser    *auth.User
	inactiveUser *auth.User
}

// withPermTest runs fn on each database with the users of the
// setUpTestData of UserWithPermTestCase.
func withPermTest(t *testing.T, fn func(t *testing.T, d *withPermData)) {
	t.Helper()
	eachDB(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		d := &withPermData{db: db, permission: groupPerm(t, db, "test", "test")}
		create := func(username, email string, isActive bool) *auth.User {
			u, err := auth.CreateUser(ctx, db, username, email, "", false, false, isActive)
			must(t, err)
			return u
		}
		// User with permission.
		d.user1 = create("user 1", "foo@example.com", true)
		addUserPermissions(t, db, d.user1, d.permission)
		// User with group permission.
		group1 := createGroup(t, db, "group 1")
		must(t, orm.Many[auth.Permission](db, group1, "permissions").Add(ctx, d.permission))
		group2 := createGroup(t, db, "group 2")
		must(t, orm.Many[auth.Permission](db, group2, "permissions").Add(ctx, d.permission))
		d.user2 = create("user 2", "bar@example.com", true)
		must(t, orm.Many[auth.Group](db, d.user2, "groups").Add(ctx, group1, group2))
		// Users without permissions.
		d.userCharlie = create("charlie", "charlie@example.com", true)
		d.userCharlieB = create("charliebrown", "charlie@brown.com", true)
		// Superuser.
		var err error
		d.superuser, err = auth.CreateSuperuser(ctx, db, "superuser", "superuser@example.com", "superpassword")
		must(t, err)
		// Inactive user with permission.
		d.inactiveUser = create("inactive_user", "baz@example.com", false)
		addUserPermissions(t, db, d.inactiveUser, d.permission)
		fn(t, d)
	})
}

// withPermUsernames returns the sorted usernames of UsersWithPerm for perm
// and opts.
func withPermUsernames(t *testing.T, db *orm.DB, perm any, opts auth.UsersWithPermOptions) []string {
	t.Helper()
	qs, err := auth.UsersWithPerm(db, perm, opts)
	must(t, err)
	rows, err := qs.All(t.Context())
	must(t, err)
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.(*auth.User).Username)
	}
	slices.Sort(names)
	return names
}

// usernames returns the sorted usernames of users.
func usernames(users ...*auth.User) []string {
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, u.Username)
	}
	slices.Sort(names)
	return names
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_invalid_permission_name
func TestUserWithPermInvalidPermissionName(t *testing.T) {
	db := newTestDB(t)
	for _, perm := range []string{"nodots", "too.many.dots", "...", ""} {
		t.Run(perm, func(t *testing.T) {
			_, err := auth.UsersWithPerm(db, perm, auth.UsersWithPermOptions{})
			djangotest.AssertErrorIs(t, err, auth.ErrPermissionName)
		})
	}
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_invalid_permission_type
func TestUserWithPermInvalidPermissionType(t *testing.T) {
	db := newTestDB(t)
	for _, perm := range []any{[]byte("auth.test"), struct{}{}, nil} {
		_, err := auth.UsersWithPerm(db, perm, auth.UsersWithPermOptions{})
		djangotest.AssertErrorIs(t, err, auth.ErrPermissionType)
	}
}

// No Go counterpart: tests/auth_tests/test_models.py::UserWithPermTestCase.test_invalid_backend_type: it passes the backend as a dotted import path or another value; UsersWithPermOptions.Backend is a Backend, so other types do not compile
// No Go counterpart: tests/auth_tests/test_models.py::UserWithPermTestCase.test_nonexistent_backend: it imports the backend from a dotted path; UsersWithPermOptions.Backend is a Backend value, so there is no path to resolve
// No Go counterpart: tests/auth_tests/test_models.py::UserWithPermTestCase.test_invalid_backend_submodule: it imports the backend from a dotted path; UsersWithPermOptions.Backend is a Backend value, so there is no module to import

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_basic
func TestUserWithPermBasic(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		active := []*auth.User{d.user1, d.user2}
		tests := []struct {
			name string
			opts auth.UsersWithPermOptions
			want []*auth.User
		}{
			{"default", auth.UsersWithPermOptions{}, append(slices.Clone(active), d.superuser)},
			{"obj", auth.UsersWithPermOptions{Obj: d.user1}, nil},
			// Only inactive users.
			{"inactive", auth.UsersWithPermOptions{Active: auth.InactiveUsers}, []*auth.User{d.inactiveUser}},
			// All users.
			{"any active", auth.UsersWithPermOptions{Active: auth.AnyActive}, append(slices.Clone(active), d.superuser, d.inactiveUser)},
			// Exclude superusers.
			{"no superusers", auth.UsersWithPermOptions{ExcludeSuperusers: true}, active},
			{
				"no superusers, inactive",
				auth.UsersWithPermOptions{ExcludeSuperusers: true, Active: auth.InactiveUsers},
				[]*auth.User{d.inactiveUser},
			},
			{
				"no superusers, any active",
				auth.UsersWithPermOptions{ExcludeSuperusers: true, Active: auth.AnyActive},
				append(slices.Clone(active), d.inactiveUser),
			},
		}
		for _, tt := range tests {
			for _, perm := range []any{"auth.test", d.permission} {
				t.Run(tt.name, func(t *testing.T) {
					djangotest.AssertSequenceEqual(t, withPermUsernames(t, d.db, perm, tt.opts), usernames(tt.want...))
				})
			}
		}
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_backend_without_with_perm
//
// Django configures BaseBackend; simpleBackend is a BaseBackend that
// finds no users either.
func TestUserWithPermBackendWithoutWithPerm(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		useBackends(t, simpleBackend{})
		djangotest.AssertSequenceEqual(t, withPermUsernames(t, d.db, "auth.test", auth.UsersWithPermOptions{}), []string{})
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_nonexistent_permission
func TestUserWithPermNonexistentPermission(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		djangotest.AssertSequenceEqual(t, withPermUsernames(t, d.db, "auth.perm", auth.UsersWithPermOptions{}), usernames(d.superuser))
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_custom_backend
func TestUserWithPermCustomBackend(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		useBackends(t, withPermBackend{})
		for _, perm := range []any{"auth.test", d.permission} {
			djangotest.AssertSequenceEqual(t, withPermUsernames(t, d.db, perm, auth.UsersWithPermOptions{}), usernames(d.userCharlie, d.userCharlieB))
		}
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_custom_backend_pass_obj
func TestUserWithPermCustomBackendPassObj(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		useBackends(t, withPermBackend{})
		for _, perm := range []any{"auth.test", d.permission} {
			got := withPermUsernames(t, d.db, perm, auth.UsersWithPermOptions{Obj: d.userCharlieB})
			djangotest.AssertSequenceEqual(t, got, usernames(d.userCharlieB))
		}
	})
}

// Ported from Django: tests/auth_tests/test_models.py::UserWithPermTestCase.test_multiple_backends
func TestUserWithPermMultipleBackends(t *testing.T) {
	withPermTest(t, func(t *testing.T, d *withPermData) {
		useBackends(t, withPermBackend{}, auth.ModelBackend{})
		_, err := auth.UsersWithPerm(d.db, "auth.test", auth.UsersWithPermOptions{})
		djangotest.AssertErrorIs(t, err, auth.ErrMultipleBackends)

		got := withPermUsernames(t, d.db, "auth.test", auth.UsersWithPermOptions{Backend: withPermBackend{}})
		djangotest.AssertSequenceEqual(t, got, usernames(d.userCharlie, d.userCharlieB))
	})
}
