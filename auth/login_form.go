package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/orm"
)

// Messages of AuthenticationForm, in Django's wording.
const (
	// msgInvalidLogin is the error of credentials that no backend accepts;
	// %(username)s is the verbose name of the username field.
	msgInvalidLogin = "Please enter a correct %(username)s and password. Note that both fields may be case-sensitive."
	// msgInactive is the error of an inactive user.
	msgInactive = "This account is inactive."
)

// defaultUsernameMaxLength is the maximum length of the username of
// AuthenticationForm when the username field of the user model has none.
const defaultUsernameMaxLength = 254

// AuthenticationForm checks a username and a password with the configured
// backends (Django's AuthenticationForm); LoginView logs in the user of a
// valid form. The field username is a UsernameField with the maximum length
// and the verbose name of the username field of the user model, 254 and
// "Username" without one; password keeps its spaces.
//
// The form is valid when a backend accepts the credentials and
// ConfirmLoginAllowed accepts the user. A database failure makes it invalid,
// and Err returns it. admin.NewAdminAuthenticationForm sets ErrorMessages
// and ConfirmLoginAllowed for the admin login.
type AuthenticationForm struct {
	*forms.Form
	// Request is passed to the backends and to UserLoginFailed. Nil
	// authenticates without a request.
	Request *http.Request
	// DB holds the users.
	DB *orm.DB
	// ConfirmLoginAllowed returns an error, normally a
	// *forms.ValidationError, when the user of valid credentials must not
	// log in (Django's confirm_login_allowed). f is the bound form. Nil is
	// ConfirmActive, which rejects inactive users.
	ConfirmLoginAllowed func(f *AuthenticationForm, u BaseUser) error
	// ErrorMessages replaces messages of the form by code (Django's
	// error_messages): "invalid_login", where %(username)s is the verbose
	// name of the username field, and "inactive".
	ErrorMessages map[string]string

	// unbound is the form without data that Bind copies.
	unbound *forms.Form
	// usernameName is the verbose name of the username field, for the
	// invalid login error.
	usernameName string
	// user is the user of the credentials.
	user BaseUser
}

// NewAuthenticationForm returns an unbound AuthenticationForm for the users
// of db. r is passed to the backends; it can be nil.
func NewAuthenticationForm(r *http.Request, db *orm.DB) *AuthenticationForm {
	maxLength, name := defaultUsernameMaxLength, "username"
	if db != nil {
		if m, err := requireUserModel(db.Registry()); err == nil {
			if field, ok := m.FieldByAttr(UsernameFieldName(m)); ok {
				if field.MaxLength > 0 {
					maxLength = field.MaxLength
				}
				name = field.VerboseName
				if name == "" {
					name = strings.ReplaceAll(field.Attr, "_", " ")
				}
			}
		}
	}
	form := forms.New()
	form.AddField("username", newAutofocusUsernameField(
		forms.Label(naming.Capfirst(name)),
		forms.MaxLength(maxLength),
	))
	form.AddField("password", forms.NewCharField(
		forms.Label("Password"),
		forms.Strip(false),
		forms.UseWidget(forms.PasswordInput{Attrs: forms.Attrs{"autocomplete": "current-password"}}),
	))
	return &AuthenticationForm{Form: form, Request: r, DB: db, unbound: form, usernameName: name}
}

// Bind returns a copy of the form bound to data. Fields that were added to
// or replaced in the unbound form stay.
func (f *AuthenticationForm) Bind(data url.Values) *AuthenticationForm {
	b := *f
	b.user = nil
	b.Form = f.unbound.Bind(data)
	b.CleanWith(b.clean)
	return &b
}

// User returns the user of the credentials, after IsValid. It is nil when no
// backend accepted them, and set when ConfirmLoginAllowed rejected the user
// (Django's get_user).
func (f *AuthenticationForm) User() BaseUser { return f.user }

// InvalidLoginError returns the error of credentials that no backend accepts
// (Django's get_invalid_login_error).
func (f *AuthenticationForm) InvalidLoginError() *forms.ValidationError {
	return forms.NewValidationError(f.message("invalid_login", msgInvalidLogin), "invalid_login", map[string]any{"username": f.usernameName})
}

// ConfirmActive returns the "inactive" error for an inactive user (Django's
// AuthenticationForm.confirm_login_allowed). A ConfirmLoginAllowed that adds
// a check calls it first.
func (f *AuthenticationForm) ConfirmActive(u BaseUser) error {
	if !IsActive(u) {
		return forms.NewValidationError(f.message("inactive", msgInactive), "inactive")
	}
	return nil
}

// message returns the message of code from ErrorMessages, or def.
func (f *AuthenticationForm) message(code, def string) string {
	if m, ok := f.ErrorMessages[code]; ok {
		return m
	}
	return def
}

// clean authenticates the cleaned username and password and asks
// ConfirmLoginAllowed about the user (Django's AuthenticationForm.clean).
func (f *AuthenticationForm) clean(form *forms.Form) error {
	cleaned := form.CleanedData()
	username, ok := cleaned["username"]
	password, _ := cleaned["password"].(string)
	if !ok || username == nil || password == "" {
		return nil
	}
	if f.DB == nil {
		return forms.Fail(errNoDatabase)
	}
	name := fmt.Sprint(username)
	var (
		u   BaseUser
		err error
	)
	if f.Request != nil {
		u, err = AuthenticateRequest(f.Request, f.DB, name, password)
	} else {
		u, err = Authenticate(form.Context(), f.DB, name, password)
	}
	if errors.Is(err, ErrInvalidCredentials) {
		return f.InvalidLoginError()
	}
	if err != nil {
		return forms.Fail(err)
	}
	f.user = u
	if f.ConfirmLoginAllowed != nil {
		return f.ConfirmLoginAllowed(f, u)
	}
	return f.ConfirmActive(u)
}
