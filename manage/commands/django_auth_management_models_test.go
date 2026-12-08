package commands_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// This file holds the user models of Django's tests/auth_tests/models that
// the createsuperuser ports use, under the app label auth_tests.

// superuserTestApp is the app label of the custom user models.
const superuserTestApp = "auth_tests"

// CustomUser uses the email address as the username and requires a date of
// birth and a first name (Django's auth_tests.models.CustomUser).
type CustomUser struct {
	ID int64
	auth.AbstractBaseUser
	Email       string `orm:"type=email;max_length=255;unique;verbose_name=email address"`
	IsActive    bool   `orm:"default=true"`
	IsAdmin     bool
	DateOfBirth orm.Date
	FirstName   string `orm:"max_length=50"`
}

// UsernameField names the email address as the username.
func (*CustomUser) UsernameField() string { return "email" }

// RequiredFields names the date of birth and the first name.
func (*CustomUser) RequiredFields() []string { return []string{"date_of_birth", "first_name"} }

// MakeSuperuser makes the user an admin, as the create_superuser of
// Django's CustomUserManager.
func (u *CustomUser) MakeSuperuser() { u.IsAdmin = true }

// String returns the email address.
func (u *CustomUser) String() string { return u.Email }

// CustomUserNonUniqueUsername has a username that is not unique (Django's
// auth_tests.models.CustomUserNonUniqueUsername).
type CustomUserNonUniqueUsername struct {
	ID int64
	auth.AbstractBaseUser
	Username    string `orm:"max_length=30"`
	Email       string `orm:"type=email;blank"`
	IsStaff     bool
	IsSuperuser bool
}

// RequiredFields names the email address.
func (*CustomUserNonUniqueUsername) RequiredFields() []string { return []string{"email"} }

// Email is the model that the username and the email address of
// CustomUserWithFK refer to (Django's auth_tests.models.Email).
type Email struct {
	ID    int64
	Email string `orm:"type=email;max_length=255;unique;verbose_name=email address"`
}

// CustomUserWithFK has a username, an email address and a group that are
// foreign keys (Django's auth_tests.models.CustomUserWithFK).
type CustomUserWithFK struct {
	ID int64
	auth.AbstractBaseUser
	Username orm.FK[Email]      `orm:"on_delete=cascade;related_name=primary"`
	Email    orm.FK[Email]      `orm:"on_delete=cascade;to_field=email;related_name=secondary"`
	Group    orm.FK[auth.Group] `orm:"on_delete=cascade"`
}

// RequiredFields names the email address and the group.
func (*CustomUserWithFK) RequiredFields() []string { return []string{"email", "group"} }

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

// CustomUserWithM2MThrough requires organizations through Membership
// (Django's auth_tests.models.CustomUserWithM2MThrough).
type CustomUserWithM2MThrough struct {
	ID int64
	auth.AbstractBaseUser
	Username string                `orm:"max_length=30;unique"`
	Orgs     orm.M2M[Organization] `orm:"through=Membership"`
}

// RequiredFields names the organizations.
func (*CustomUserWithM2MThrough) RequiredFields() []string { return []string{"orgs"} }

// Membership is the through model of CustomUserWithM2MThrough (Django's
// auth_tests.models.Membership).
type Membership struct {
	ID           int64
	User         orm.FK[CustomUserWithM2MThrough] `orm:"on_delete=cascade"`
	Organization orm.FK[Organization]             `orm:"on_delete=cascade"`
}

// CustomUserWithUniqueConstraint makes the username unique with a unique
// constraint (Django's auth_tests.models.CustomUserWithUniqueConstraint).
type CustomUserWithUniqueConstraint struct {
	ID int64
	auth.AbstractBaseUser
	Username string `orm:"max_length=150"`
}

// Meta declares the unique constraint on the username.
func (CustomUserWithUniqueConstraint) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"username"}, Name: "unique_custom_username"},
	}}
}

// newCustomSuperuserApp builds the application of newSuperuserApp with the
// user models of this file and AUTH_USER_MODEL set to auth_tests.<model>,
// as override_settings(AUTH_USER_MODEL=...).
func newCustomSuperuserApp(t *testing.T, model string) *djangogo.Application {
	t.Helper()
	return buildSuperuserApp(t, superuserTestApp+"."+model, djangotest.App(superuserTestApp,
		&CustomUser{}, &CustomUserNonUniqueUsername{}, &Email{}, &CustomUserWithFK{},
		&Organization{}, &CustomUserWithM2M{}, &CustomUserWithM2MThrough{}, &Membership{},
		&CustomUserWithUniqueConstraint{},
	))
}

// newCustomCreatesuperuser is newCreatesuperuser with the user model
// auth_tests.<model>.
func newCustomCreatesuperuser(t *testing.T, model string, inputs mockInputs) (*superuserCmd, *bytes.Buffer) {
	t.Helper()
	clearSuperuserEnv(t)
	app := newCustomSuperuserApp(t, model)
	out := app.Out.(*bytes.Buffer)
	c := newSuperuserCmd(app, out)
	inputs.install(t, c, nil)
	return c, out
}

// mustCreate saves v as a new row of T and returns it.
func mustCreate[T any](t *testing.T, app *djangogo.Application, v *T) *T {
	t.Helper()
	if err := orm.Query[T](app.DB).Create(context.Background(), v); err != nil {
		t.Fatalf("create %T: %v", v, err)
	}
	return v
}

// assertUserWithFK checks that the CustomUserWithFK of email has email as
// its username and group as its group.
func assertUserWithFK(t *testing.T, app *djangogo.Application, email *Email, group *auth.Group) {
	t.Helper()
	u, err := orm.Query[CustomUserWithFK](app.DB).Get(context.Background(), "email", email.Email)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(u.Username.Key()), fmt.Sprint(email.ID); got != want {
		t.Errorf("username = %s, want %s", got, want)
	}
	if got, want := fmt.Sprint(u.Group.Key()), fmt.Sprint(group.ID); got != want {
		t.Errorf("group = %s, want %s", got, want)
	}
}

// assertOrgCount checks the number of organizations of the
// CustomUserWithM2M with the username.
func assertOrgCount(t *testing.T, app *djangogo.Application, username string, want int64) {
	t.Helper()
	ctx := context.Background()
	u, err := orm.Query[CustomUserWithM2M](app.DB).Get(ctx, "username", username)
	if err != nil {
		t.Fatal(err)
	}
	n, err := orm.Many[Organization](app.DB, &u, "orgs").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Errorf("organizations = %d, want %d", n, want)
	}
}
