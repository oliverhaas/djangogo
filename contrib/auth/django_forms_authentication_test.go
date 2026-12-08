package auth_test

// Ports of AuthenticationFormTest in tests/auth_tests/test_forms.py.
//
// Django's class runs under AllowAllUsersModelBackend, so that an inactive
// user reaches the inactive check of the form; authFormTestDB does the same.
// A subclass that overrides a field or confirm_login_allowed becomes a form
// whose field is replaced with AddField or whose ConfirmLoginAllowed is set.
//
// No Go counterpart: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_inactive_user_i18n: i18n is out of scope

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// invalidLoginMessage is the invalid login error of the form for auth.User.
const invalidLoginMessage = "Please enter a correct username and password. Note that both fields may be case-sensitive."

// IntegerUsernameUser has an integer username without a maximum length
// (Django's auth_tests.models.IntegerUsernameUser).
type IntegerUsernameUser struct {
	ID int64
	auth.AbstractBaseUser
	Username int64
}

// authFormTestDB runs fn on every dialect with the users of
// setUpFormsTestData under AllowAllUsersModelBackend, the settings of
// Django's AuthenticationFormTest.
func authFormTestDB(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	useBackends(t, auth.AllowAllUsersModelBackend{})
	formsTestDB(t, fn)
}

// authForm returns an AuthenticationForm without a request, bound to the
// name and value pairs.
func authForm(db *orm.DB, pairs ...string) *auth.AuthenticationForm {
	return auth.NewAuthenticationForm(nil, db).Bind(values(pairs...))
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_invalid_username
func TestAuthenticationFormInvalidUsername(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "jsmith_does_not_exist", "password", "test123")
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{invalidLoginMessage})
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_inactive_user
func TestAuthenticationFormInactiveUser(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "inactive", "password", "password")
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{"This account is inactive."})
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_inactive_user_incorrect_password
func TestAuthenticationFormInactiveUserIncorrectPassword(t *testing.T) {
	useBackends(t, auth.ModelBackend{})
	formsTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "inactive", "password", "incorrect")
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{invalidLoginMessage})
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_login_failed
func TestAuthenticationFormLoginFailed(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		rec := recordSignals(t)
		r := httptest.NewRequest(http.MethodPost, "/login/", nil)
		form := auth.NewAuthenticationForm(r, db).Bind(values("username", "testclient", "password", "incorrect"))
		djangotest.AssertEqual(t, form.IsValid(), false)
		if len(rec.loginFailed) != 1 || rec.loginFailed[0].Request != r {
			t.Errorf("user_login_failed = %+v, want one signal with the request of the form", rec.loginFailed)
		}
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_custom_login_allowed_policy
func TestAuthenticationFormCustomLoginAllowedPolicy(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		// The user is inactive, but the policy of the form lets them in.
		inactiveOkay := auth.NewAuthenticationForm(nil, db)
		inactiveOkay.ConfirmLoginAllowed = func(*auth.AuthenticationForm, auth.BaseUser) error { return nil }
		form := inactiveOkay.Bind(values("username", "inactive", "password", "password"))
		djangotest.AssertEqual(t, form.IsValid(), true)

		// A validation error of the policy refuses some logins.
		picky := auth.NewAuthenticationForm(nil, db)
		picky.ConfirmLoginAllowed = func(_ *auth.AuthenticationForm, u auth.BaseUser) error {
			if auth.GetUsername(u) == "inactive" {
				return forms.NewValidationError("This user is disallowed.", "")
			}
			return forms.NewValidationError("Sorry, nobody's allowed in.", "")
		}
		form = picky.Bind(values("username", "inactive", "password", "password"))
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{"This user is disallowed."})

		form = picky.Bind(values("username", "testclient", "password", "password"))
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{"Sorry, nobody's allowed in."})
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_success
func TestAuthenticationFormSuccess(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "testclient", "password", "password")
		djangotest.AssertEqual(t, form.IsValid(), true)
		djangotest.AssertEqual(t, form.NonFieldErrors().Len(), 0)
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_unicode_username
func TestAuthenticationFormUnicodeUsername(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		createUser(t, db, "Σαρα", "pwd")
		form := authForm(db, "username", "Σαρα", "password", "pwd")
		djangotest.AssertEqual(t, form.IsValid(), true)
		djangotest.AssertEqual(t, form.NonFieldErrors().Len(), 0)
	})
}

// usernameMaxLength returns the maximum length of the username field of
// form.
func usernameMaxLength(t *testing.T, form *auth.AuthenticationForm) int {
	t.Helper()
	field, _ := form.FieldDef("username")
	username, ok := field.(*auth.UsernameField)
	if !ok {
		t.Fatalf("username is a %T, want *auth.UsernameField", field)
	}
	return username.MaxLength
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_max_length_matches_user_model
func TestAuthenticationFormUsernameMaxLengthMatchesUserModel(t *testing.T) {
	useBackends(t, auth.AllowAllUsersModelBackend{})
	customFormsTestDB(t, &CustomEmailField{}, func(t *testing.T, db *orm.DB) {
		username := strings.Repeat("u", 255)
		email := "test@example.com"
		u := &CustomEmailField{Username: username, EmailAddress: &email, IsActive: true}
		must(t, u.SetPassword("pwd"))
		must(t, orm.Query[CustomEmailField](db).Create(t.Context(), u))
		form := authForm(db, "username", username, "password", "pwd", "email", email)
		djangotest.AssertEqual(t, usernameMaxLength(t, form), 255)
		djangotest.AssertEqual(t, widgetAttrs(t, form.Form, "username")["maxlength"], any("255"))
		djangotest.AssertEqual(t, form.Errors().Len(), 0)
	})
}

// createIntegerUsernameUser stores an IntegerUsernameUser (Django's
// IntegerUsernameUserManager.create_user).
func createIntegerUsernameUser(t *testing.T, db *orm.DB, username int64, password string) *IntegerUsernameUser {
	t.Helper()
	u := &IntegerUsernameUser{Username: username}
	must(t, u.SetPassword(password))
	must(t, orm.Query[IntegerUsernameUser](db).Create(t.Context(), u))
	return u
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_max_length_defaults_to_254
func TestAuthenticationFormUsernameMaxLengthDefaultsTo254(t *testing.T) {
	useBackends(t, auth.AllowAllUsersModelBackend{})
	customFormsTestDB(t, &IntegerUsernameUser{}, func(t *testing.T, db *orm.DB) {
		createIntegerUsernameUser(t, db, 123456, "password")
		form := authForm(db, "username", "0123456", "password", "password")
		djangotest.AssertEqual(t, usernameMaxLength(t, form), 254)
		djangotest.AssertEqual(t, widgetAttrs(t, form.Form, "username")["maxlength"], any("254"))
		djangotest.AssertEqual(t, form.Errors().Len(), 0)
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_label
func TestAuthenticationFormUsernameFieldLabel(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := auth.NewAuthenticationForm(nil, db)
		form.AddField("username", forms.NewCharField(forms.Label("Name"), forms.MaxLength(75)))
		djangotest.AssertEqual(t, form.Field("username").Label(), "Name")
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_label_not_set
//
// A field added without a label gets the label of its name, which is the
// capitalized verbose name of the username field of auth.User.
func TestAuthenticationFormUsernameFieldLabelNotSet(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := auth.NewAuthenticationForm(nil, db)
		form.AddField("username", forms.NewCharField())
		djangotest.AssertEqual(t, form.Field("username").Label(), "Username")
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_autocapitalize_none
func TestAuthenticationFormUsernameAutocapitalizeNone(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := auth.NewAuthenticationForm(nil, db)
		djangotest.AssertEqual(t, widgetAttrs(t, form.Form, "username")["autocapitalize"], any("none"))
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_username_field_label_empty_string
func TestAuthenticationFormUsernameFieldLabelEmptyString(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := auth.NewAuthenticationForm(nil, db)
		form.AddField("username", forms.NewCharField(forms.Label("")))
		djangotest.AssertEqual(t, form.Field("username").Label(), "")
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_password_whitespace_not_stripped
func TestAuthenticationFormPasswordWhitespaceNotStripped(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "testuser", "password", " pass ")
		form.IsValid() // The credentials need not be valid.
		djangotest.AssertEqual(t, form.CleanedData()["password"], any(" pass "))
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_integer_username
func TestAuthenticationFormIntegerUsername(t *testing.T) {
	useBackends(t, auth.AllowAllUsersModelBackend{})
	customFormsTestDB(t, &IntegerUsernameUser{}, func(t *testing.T, db *orm.DB) {
		user := createIntegerUsernameUser(t, db, 0, "pwd")
		custom := auth.NewAuthenticationForm(nil, db)
		custom.AddField("username", forms.NewIntegerField())
		form := custom.Bind(values("username", "0", "password", "pwd"))
		djangotest.AssertEqual(t, form.IsValid(), true)
		djangotest.AssertEqual(t, form.CleanedData()["username"], any(int64(0)))
		djangotest.AssertEqual(t, form.CleanedData()["password"], any("pwd"))
		djangotest.AssertEqual(t, form.Errors().Len(), 0)
		got, ok := form.User().(*IntegerUsernameUser)
		if !ok || got.ID != user.ID {
			t.Errorf("User() = %+v, want the user with ID %d", form.User(), user.ID)
		}
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_get_invalid_login_error
func TestAuthenticationFormGetInvalidLoginError(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		err := auth.NewAuthenticationForm(nil, db).InvalidLoginError()
		djangotest.AssertEqual(t, err.Message,
			"Please enter a correct %(username)s and password. Note that both fields may be case-sensitive.")
		djangotest.AssertEqual(t, err.Code, "invalid_login")
		djangotest.AssertEqual(t, err.Params["username"], any("username"))
		djangotest.AssertEqual(t, len(err.Params), 1)
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_html_autocomplete_attributes
func TestAuthenticationFormHTMLAutocompleteAttributes(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := auth.NewAuthenticationForm(nil, db)
		for field, autocomplete := range map[string]string{
			"username": "username",
			"password": "current-password",
		} {
			t.Run(field, func(t *testing.T) {
				djangotest.AssertEqual(t, widgetAttrs(t, form.Form, field)["autocomplete"], any(autocomplete))
			})
		}
	})
}

// Ported from Django: tests/auth_tests/test_forms.py::AuthenticationFormTest.test_no_password
func TestAuthenticationFormNoPassword(t *testing.T) {
	authFormTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "username")
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.Field("password").Errors().Messages(), []string{msgFieldRequired})
	})
}

// No Django test exists: a backend that fails makes the form invalid, and
// Err returns the failure instead of a message for the user.
func TestAuthenticationFormBackendFailure(t *testing.T) {
	useBackends(t, failingBackend{})
	formsTestDB(t, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "testclient", "password", "password")
		djangotest.AssertEqual(t, form.IsValid(), false)
		if !errors.Is(form.Err(), errBackend) {
			t.Errorf("Err() = %v, want %v", form.Err(), errBackend)
		}
		djangotest.AssertEqual(t, form.NonFieldErrors().Len(), 0)
	})
}

// No Django test exists: the username field takes its label from the verbose
// name of the username field of the user model, and the invalid login error
// names it.
func TestAuthenticationFormCustomUsernameField(t *testing.T) {
	useBackends(t, auth.ModelBackend{})
	customFormsTestDB(t, &CustomUser{}, func(t *testing.T, db *orm.DB) {
		form := authForm(db, "username", "nobody@example.com", "password", "password")
		djangotest.AssertEqual(t, form.Field("username").Label(), "Email address")
		djangotest.AssertEqual(t, usernameMaxLength(t, form), 255)
		djangotest.AssertEqual(t, form.IsValid(), false)
		djangotest.AssertSequenceEqual(t, form.NonFieldErrors().Messages(), []string{
			"Please enter a correct email address and password. Note that both fields may be case-sensitive.",
		})
	})
}
