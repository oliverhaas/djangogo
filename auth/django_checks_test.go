package auth_test

import (
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/auth_tests/test_checks.py.
// Django runs the checks with override_system_checks([check_user_model]); a
// port calls auth.CheckUserModel on a registry whose AUTH_USER_MODEL names a
// model of the app auth_tests.

// No Go counterpart: tests/auth_tests/test_checks.py::UserModelChecksTests.test_required_fields_is_list.
// RequiredFields returns a []string, so it cannot be another type.

// No Go counterpart: tests/auth_tests/test_checks.py::UserModelChecksTests.test_is_anonymous_authenticated_methods.
// IsAnonymous and IsAuthenticated are methods of auth.BaseUser.

// userModelChecks returns the messages of auth.CheckUserModel for the user
// model user of the app auth_tests.
func userModelChecks(t *testing.T, user any) []checks.Message {
	t.Helper()
	reg := djangotest.NewRegistry(t,
		djangotest.Swap("AUTH_USER_MODEL", "auth_tests."+modelName(user)),
		contenttypes.App{}, auth.App{}, djangotest.App("auth_tests", user))
	return auth.CheckUserModel(&checks.Context{Models: reg})
}

// modelName returns the name of the struct that v points to.
func modelName(v any) string {
	return reflect.TypeOf(v).Elem().Name()
}

// assertMessages fails the test unless got has the level, text, hint and id
// of want, in order, each about the model named model.
func assertMessages(t *testing.T, got []checks.Message, model string, want ...checks.Message) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d messages %v, want %d", len(got), got, len(want))
	}
	for i := range want {
		m, ok := got[i].Obj.(*orm.Model)
		if !ok || m.Name() != model {
			t.Errorf("message %d is about %v, want the model %s", i, got[i].Obj, model)
		}
		got[i].Obj = nil
		djangotest.AssertEqual(t, got[i], want[i])
	}
}

// CustomUserBadRequiredFields names its username field among the required
// fields.
type CustomUserBadRequiredFields struct {
	ID int64
	auth.AbstractBaseUser
	Username    string `orm:"max_length=30;unique"`
	DateOfBirth orm.Date
}

// RequiredFields names the username and the date of birth.
func (*CustomUserBadRequiredFields) RequiredFields() []string {
	return []string{"username", "date_of_birth"}
}

// Ported from Django: tests/auth_tests/test_checks.py::UserModelChecksTests.test_username_not_in_required_fields
//
// USERNAME_FIELD should not appear in REQUIRED_FIELDS.
func TestUsernameNotInRequiredFields(t *testing.T) {
	assertMessages(t, userModelChecks(t, &CustomUserBadRequiredFields{}), "CustomUserBadRequiredFields",
		checks.Error(
			"The field named as the 'USERNAME_FIELD' for a custom user model must not be included in 'REQUIRED_FIELDS'.",
			checks.Hint("The 'USERNAME_FIELD' is currently set to 'username', you should remove 'username' from the 'REQUIRED_FIELDS'."),
			checks.ID("auth.E002"),
		))
}

// CustomUserNonUniqueUsername is a user with a username that is not unique
// (Django's auth_tests.models.CustomUserNonUniqueUsername). It is valid with
// a backend that handles such usernames.
type CustomUserNonUniqueUsername struct {
	ID int64
	auth.AbstractBaseUser
	Username    string `orm:"max_length=30"`
	Email       string `orm:"max_length=254;blank"`
	IsStaff     bool
	IsSuperuser bool
}

// RequiredFields names the email address.
func (*CustomUserNonUniqueUsername) RequiredFields() []string { return []string{"email"} }

// otherBackend is a backend other than ModelBackend, Django's
// "my.custom.backend".
type otherBackend struct{ auth.BaseBackend }

// Name returns the name of the backend.
func (otherBackend) Name() string { return "my.custom.backend" }

// assertNonUniqueUsername checks the messages about the username of user,
// which is not unique: an error with ModelBackend alone, a warning with
// another backend.
func assertNonUniqueUsername(t *testing.T, user any) {
	t.Helper()
	name := modelName(user)
	assertMessages(t, userModelChecks(t, user), name,
		checks.Error(
			"'"+name+".username' must be unique because it is named as the 'USERNAME_FIELD'.",
			checks.ID("auth.E003"),
		))
	useBackends(t, otherBackend{})
	assertMessages(t, userModelChecks(t, user), name,
		checks.Warning(
			"'"+name+".username' is named as the 'USERNAME_FIELD', but it is not unique.",
			checks.Hint("Ensure that your authentication backend(s) can handle non-unique usernames."),
			checks.ID("auth.W004"),
		))
}

// Ported from Django: tests/auth_tests/test_checks.py::UserModelChecksTests.test_username_non_unique
//
// A non-unique USERNAME_FIELD raises an error only if the default
// authentication backend is used. Otherwise, a warning is raised.
func TestUsernameNonUnique(t *testing.T) {
	assertNonUniqueUsername(t, &CustomUserNonUniqueUsername{})
}

// CustomUserPartiallyUnique has a username that is unique only among the
// rows with a password.
type CustomUserPartiallyUnique struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=30"`
}

// Meta declares the unique constraint with a condition.
func (CustomUserPartiallyUnique) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.UniqueConstraint{
		Fields:    []string{"Username"},
		Name:      "partial_username_unique",
		Condition: orm.Q("password__isnull", false),
	}}}
}

// Ported from Django: tests/auth_tests/test_checks.py::UserModelChecksTests.test_username_partially_unique
func TestUsernamePartiallyUnique(t *testing.T) {
	assertNonUniqueUsername(t, &CustomUserPartiallyUnique{})
}

// CustomUserUniqueConstraint has a username that a unique constraint keeps
// unique.
type CustomUserUniqueConstraint struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=30"`
}

// Meta declares the unique constraint.
func (CustomUserUniqueConstraint) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.UniqueConstraint{
		Fields: []string{"Username"},
		Name:   "username_unique",
	}}}
}

// Ported from Django: tests/auth_tests/test_checks.py::UserModelChecksTests.test_username_unique_with_model_constraint
func TestUsernameUniqueWithModelConstraint(t *testing.T) {
	djangotest.AssertEqual(t, len(userModelChecks(t, &CustomUserUniqueConstraint{})), 0)
	useBackends(t, otherBackend{})
	djangotest.AssertEqual(t, len(userModelChecks(t, &CustomUserUniqueConstraint{})), 0)
}
