package auth_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/auth_tests/test_checks.py.
// Django runs the checks with override_system_checks([check_user_model]); a
// port calls auth.CheckUserModel on a registry whose AUTH_USER_MODEL names a
// model of the app auth_tests.

// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_middleware_subclasses: Go has no MIDDLEWARE setting to check (auth.E013); Application builds the default stack in Django's order and Use adds the project middleware after AuthenticationMiddleware
// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_invalid_middleware_skipped: Go has no MIDDLEWARE setting of dotted paths to check
// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_check_ignores_import_error_in_middleware: Go has no MIDDLEWARE setting of dotted paths to import
// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_correct_order_with_login_required_middleware: Go has no MIDDLEWARE setting to check (auth.E013)
// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_incorrect_order_with_login_required_middleware: Go has no MIDDLEWARE setting to check (auth.E013); Use adds auth.LoginRequiredMiddleware after AuthenticationMiddleware
// No Go counterpart: tests/auth_tests/test_checks.py::MiddlewareChecksTests.test_missing_authentication_with_login_required_middleware: Go has no MIDDLEWARE setting to check (auth.E013); Application installs AuthenticationMiddleware whenever it has a database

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

// permissionChecks returns the messages of auth.CheckModelsPermissions for
// the app auth_tests that holds model. Django runs the check on the apps of
// isolate_apps("auth_tests"); each of its tests names the model Checked,
// while a port names it after the test.
func permissionChecks(t *testing.T, model any) []checks.Message {
	t.Helper()
	reg := djangotest.NewRegistry(t, djangotest.App("auth_tests", model))
	return auth.CheckModelsPermissions(&checks.Context{Models: reg, Apps: []string{"auth_tests"}})
}

// ClashingDefaultPermissions declares a permission with the codename of a
// builtin one.
type ClashingDefaultPermissions struct {
	ID int64
}

// Permissions declares change_clashingdefaultpermissions.
func (ClashingDefaultPermissions) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "change_clashingdefaultpermissions", Name: "Can edit permission (duplicate)"}}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_clashing_default_permissions
func TestClashingDefaultPermissions(t *testing.T) {
	assertMessages(t, permissionChecks(t, &ClashingDefaultPermissions{}), "ClashingDefaultPermissions",
		checks.Error(
			"The permission codenamed 'change_clashingdefaultpermissions' clashes with a builtin permission for model 'auth_tests.ClashingDefaultPermissions'.",
			checks.ID("auth.E005"),
		))
}

// NonClashingCustomPermissions declares two permissions of its own.
type NonClashingCustomPermissions struct {
	ID int64
}

// Permissions declares two permissions with distinct codenames.
func (NonClashingCustomPermissions) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{
		{Codename: "my_custom_permission", Name: "Some permission"},
		{Codename: "other_one", Name: "Some other permission"},
	}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_non_clashing_custom_permissions
func TestNonClashingCustomPermissions(t *testing.T) {
	assertMessages(t, permissionChecks(t, &NonClashingCustomPermissions{}), "NonClashingCustomPermissions")
}

// ClashingCustomPermissions declares one codename twice.
type ClashingCustomPermissions struct {
	ID int64
}

// Permissions declares my_custom_permission twice.
func (ClashingCustomPermissions) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{
		{Codename: "my_custom_permission", Name: "Some permission"},
		{Codename: "other_one", Name: "Some other permission"},
		{Codename: "my_custom_permission", Name: "Some permission with duplicate permission code"},
	}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_clashing_custom_permissions
func TestClashingCustomPermissions(t *testing.T) {
	assertMessages(t, permissionChecks(t, &ClashingCustomPermissions{}), "ClashingCustomPermissions",
		checks.Error(
			"The permission codenamed 'my_custom_permission' is duplicated for model 'auth_tests.ClashingCustomPermissions'.",
			checks.ID("auth.E006"),
		))
}

// longName is 290 characters long, longer than a permission name can be.
var longName = strings.Repeat("some ridiculously long verbose name that is out of control", 5)

// LongVerboseName has a verbose name too long for its builtin permission
// names.
type LongVerboseName struct {
	ID int64
}

// Meta sets the verbose name to longName.
func (LongVerboseName) Meta() orm.Meta {
	return orm.Meta{VerboseName: longName}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_verbose_name_max_length
func TestVerboseNameMaxLength(t *testing.T) {
	assertMessages(t, permissionChecks(t, &LongVerboseName{}), "LongVerboseName",
		checks.Error(
			"The verbose_name of model 'auth_tests.LongVerboseName' must be at most 244 characters for its builtin permission names to be at most 255 characters.",
			checks.ID("auth.E007"),
		))
}

// XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX has a name of 94 characters, too long for its builtin
// permission codenames.
type XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX struct {
	ID int64
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_model_name_max_length
func TestModelNameMaxLength(t *testing.T) {
	name := strings.Repeat("X", 94)
	assertMessages(t, permissionChecks(t, &XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX{}), name,
		checks.Error(
			"The name of model 'auth_tests."+name+"' must be at most 93 characters for its builtin permission codenames to be at most 100 characters.",
			checks.ID("auth.E011"),
		))
}

// LongCustomPermissionName declares a permission with a name of longName.
type LongCustomPermissionName struct {
	ID int64
}

// Permissions declares one permission named longName.
func (LongCustomPermissionName) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: "my_custom_permission", Name: longName}}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_custom_permission_name_max_length
func TestCustomPermissionNameMaxLength(t *testing.T) {
	assertMessages(t, permissionChecks(t, &LongCustomPermissionName{}), "LongCustomPermissionName",
		checks.Error(
			"The permission named '"+longName+"' of model 'auth_tests.LongCustomPermissionName' is longer than 255 characters.",
			checks.ID("auth.E008"),
		))
}

// longCodename is 101 characters long, longer than a permission codename can
// be.
var longCodename = strings.Repeat("x", 101)

// LongCustomPermissionCodename declares a permission with the codename
// longCodename.
type LongCustomPermissionCodename struct {
	ID int64
}

// Permissions declares one permission codenamed longCodename.
func (LongCustomPermissionCodename) Permissions() []auth.ModelPermission {
	return []auth.ModelPermission{{Codename: longCodename, Name: "Custom permission"}}
}

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_custom_permission_codename_max_length
func TestCustomPermissionCodenameMaxLength(t *testing.T) {
	assertMessages(t, permissionChecks(t, &LongCustomPermissionCodename{}), "LongCustomPermissionCodename",
		checks.Error(
			"The permission codenamed '"+longCodename+"' of model 'auth_tests.LongCustomPermissionCodename' is longer than 100 characters.",
			checks.ID("auth.E012"),
		))
}

// EmptyDefaultPermissions has no builtin permissions.
type EmptyDefaultPermissions struct {
	ID int64
}

// DefaultPermissions returns no actions.
func (EmptyDefaultPermissions) DefaultPermissions() []string { return []string{} }

// Ported from Django: tests/auth_tests/test_checks.py::ModelsPermissionsChecksTests.test_empty_default_permissions
func TestEmptyDefaultPermissions(t *testing.T) {
	assertMessages(t, permissionChecks(t, &EmptyDefaultPermissions{}), "EmptyDefaultPermissions")
}
