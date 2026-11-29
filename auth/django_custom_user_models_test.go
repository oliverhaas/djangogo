package auth_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/sessions"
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

// customUserModels returns the models of the auth tests with the custom
// user models, and AUTH_USER_MODEL set to the model of user, or left unset
// for nil.
func customUserModels(user any) []any {
	var out []any
	if user != nil {
		out = append(out, djangotest.Swap("AUTH_USER_MODEL", customUserApp+"."+modelName(user)))
	}
	models := []any{&CustomUser{}, &CustomEmailField{}}
	if _, ok := user.(*ExtensionUser); ok {
		models = append(models, user)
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
