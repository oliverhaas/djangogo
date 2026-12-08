package auth_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// This file holds the user models of Django's tests/auth_tests/models that
// the ports use, under the app label auth_tests.

// customUserApp is the app label of the custom user models.
const customUserApp = "auth_tests"

// CustomUser uses the email address as the username and requires a date of
// birth and a first name (Django's auth_tests.models.CustomUser).
type CustomUser struct {
	ID int64
	auth.AbstractBaseUser
	Email       string `orm:"max_length=255;unique;verbose_name=email address"`
	IsActive    bool
	IsAdmin     bool
	DateOfBirth orm.Date
	FirstName   string `orm:"max_length=50"`
}

// UsernameField names the email address as the username.
func (*CustomUser) UsernameField() string { return "email" }

// RequiredFields names the date of birth and the first name.
func (*CustomUser) RequiredFields() []string { return []string{"date_of_birth", "first_name"} }

// String returns the email address.
func (u *CustomUser) String() string { return u.Email }

// IsStaff lets an admin into the admin site.
func (u *CustomUser) IsStaff() bool { return u.IsAdmin }

// HasPerm grants every permission.
func (*CustomUser) HasPerm(context.Context, *orm.DB, string) (bool, error) { return true, nil }

// HasModulePerms grants the permissions of every app.
func (*CustomUser) HasModulePerms(context.Context, *orm.DB, string) (bool, error) { return true, nil }

// CustomEmailField names another field than email as its email field
// (Django's auth_tests.models.CustomEmailField).
type CustomEmailField struct {
	ID int64
	auth.AbstractBaseUser
	Username     string  `orm:"max_length=255"`
	EmailAddress *string `orm:"null"`
	IsActive     bool
}

// EmailField names the field email_address.
func (*CustomEmailField) EmailField() string { return "email_address" }

// ExtensionUser adds a required date of birth to the fields of AbstractUser
// (Django's auth_tests.models.ExtensionUser). Its groups and permissions
// clash with the ones of auth.User, so it is only installed as the user
// model.
type ExtensionUser struct {
	ID int64
	auth.AbstractUser
	DateOfBirth orm.Date
}

// RequiredFields adds the date of birth to the fields of AbstractUser.
func (u *ExtensionUser) RequiredFields() []string {
	return append(u.AbstractUser.RequiredFields(), "date_of_birth")
}

// CustomPermissionsUser adds the permissions of PermissionsMixin to a user
// model that names the email address as the username (Django's
// auth_tests.models.CustomPermissionsUser). Like ExtensionUser it is only
// installed as the user model.
type CustomPermissionsUser struct {
	ID int64
	auth.AbstractBaseUser
	auth.PermissionsMixin
	Email       string `orm:"max_length=255;unique;verbose_name=email address"`
	DateOfBirth orm.Date
}

// UsernameField names the email address as the username.
func (*CustomPermissionsUser) UsernameField() string { return "email" }

// RequiredFields names the date of birth.
func (*CustomPermissionsUser) RequiredFields() []string { return []string{"date_of_birth"} }

// String returns the email address.
func (u *CustomPermissionsUser) String() string { return u.Email }

// CustomUserWithoutIsActiveField is a user model without an is_active field
// (Django's auth_tests.models.CustomUserWithoutIsActiveField).
type CustomUserWithoutIsActiveField struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=150;unique"`
	Email    string `orm:"max_length=254;unique"`
}

// Organization is the model that CustomUserWithM2M relates to (Django's
// auth_tests.models.Organization).
type Organization struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// CustomUserWithM2M requires organizations, a many-to-many field (Django's
// auth_tests.models.CustomUserWithM2M).
type CustomUserWithM2M struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=30;unique"`
	Orgs     orm.M2M[Organization]
}

// RequiredFields names the organizations.
func (*CustomUserWithM2M) RequiredFields() []string { return []string{"orgs"} }

// UUIDUser is AbstractUser with a UUID primary key (Django's
// auth_tests.models.UUIDUser). Like ExtensionUser it is only installed as
// the user model.
type UUIDUser struct {
	ID orm.UUID `orm:"pk;default=uuid4"`
	auth.AbstractUser
}

// IsActiveTestUser1 is a user model without an is_active field, for the
// default of is_active (Django's auth_tests.models.IsActiveTestUser1).
type IsActiveTestUser1 struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=30;unique"`
}

// customUserModels returns the models of the auth tests with the custom
// user models, and AUTH_USER_MODEL set to the model of user, or left unset
// for nil. A user model based on AbstractUser is installed only when it is
// the user model, because its groups and permissions clash with the ones
// of auth.User.
func customUserModels(user any) []any {
	var out []any
	models := []any{
		&CustomUser{}, &CustomEmailField{}, &CustomUserWithoutIsActiveField{},
		&Organization{}, &CustomUserWithM2M{},
	}
	if user != nil {
		out = append(out, djangotest.Swap("AUTH_USER_MODEL", customUserApp+"."+modelName(user)))
		switch user.(type) {
		case *CustomUser, *CustomEmailField, *CustomUserWithoutIsActiveField, *CustomUserWithM2M:
		default:
			models = append(models, user)
		}
	}
	return append(out, contenttypes.App{}, auth.App{}, &sessions.Record{},
		djangotest.App(customUserApp, models...))
}

// userModel returns the descriptor of the model of the user value user.
func userModel(t *testing.T, reg *orm.Registry, user any) *orm.Model {
	t.Helper()
	m, ok := reg.ModelOf(user)
	if !ok {
		t.Fatalf("%T is not registered", user)
	}
	return m
}
