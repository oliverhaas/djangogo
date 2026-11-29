package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/orm"
)

// userModelSetting is the setting that names the user model.
const userModelSetting = "AUTH_USER_MODEL"

// GetUserModel returns the user model of reg: the model that the setting
// AUTH_USER_MODEL names, or auth.User when the setting has no value (Django's
// get_user_model).
func GetUserModel(reg *orm.Registry) (*orm.Model, error) {
	label, ok := reg.SwapValue(userModelSetting)
	if !ok {
		label = "auth.User"
	}
	m, err := reg.GetModel(label)
	if !ok && errors.Is(err, orm.ErrModelNotFound) {
		// A registry built without app labels still knows auth.User by
		// its Go type.
		if um, found := reg.ModelOf((*User)(nil)); found {
			return um, nil
		}
	}
	switch {
	case errors.Is(err, orm.ErrInvalidLabel):
		//nolint:revive,staticcheck // Django's message
		return nil, errors.New("AUTH_USER_MODEL must be of the form 'app_label.model_name'")
	case errors.Is(err, orm.ErrModelNotFound):
		//nolint:revive,staticcheck // Django's message
		return nil, fmt.Errorf("AUTH_USER_MODEL refers to model '%s' that has not been installed", label)
	}
	return m, err
}

// userState is the part of a user value that is not stored: the backend
// that authenticated the user and the cache of its permissions.
type userState struct {
	// backend names the backend that authenticated the user, which Login
	// records in the session (Django's user.backend).
	backend string
	// perms caches the permissions of the user for as long as the value
	// lives, like Django's _perm_cache: load the user again to see a
	// changed permission.
	perms *permCache
	// rawPassword is the password that SetPassword hashed since the last
	// save, for PasswordChanged (Django's _password).
	rawPassword *string
}

// baseFields addresses the fields of a user that the auth functions read and
// write for every user model.
type baseFields struct {
	password  *string
	lastLogin **time.Time
	state     *userState
}

// BaseUser is a user of any user model (Django's AbstractBaseUser). *User
// implements it, and so does a pointer to the struct of a custom user model
// that embeds AbstractBaseUser or AbstractUser. The unexported method keeps
// other implementations out.
type BaseUser interface {
	// IsAuthenticated reports whether the user is a stored user, as
	// opposed to the anonymous user (Django's is_authenticated).
	IsAuthenticated() bool
	// IsAnonymous reports whether the user is the anonymous user (Django's
	// is_anonymous).
	IsAnonymous() bool
	// SetPassword hashes raw and stores the hash in the password field
	// (Django's set_password). It does not save the user.
	SetPassword(raw string) error
	// CheckPassword reports whether raw matches the password hash (Django's
	// check_password).
	CheckPassword(raw string) bool
	// SetUnusablePassword marks the user as having no password (Django's
	// set_unusable_password). It does not save the user.
	SetUnusablePassword() error
	// HasUsablePassword reports whether a password was set (Django's
	// has_usable_password).
	HasUsablePassword() bool
	// SessionAuthHash returns an HMAC of the password field (Django's
	// get_session_auth_hash).
	SessionAuthHash() string
	// Backend returns the name of the backend that authenticated the user.
	Backend() string
	// SetBackend records the backend that Login stores in the session.
	SetBackend(name string)

	base() baseFields
}

// AbstractBaseUser holds the fields that every user model has, the password
// and the time of the last login (Django's AbstractBaseUser). Embed it in the
// struct of a custom user model, and name the username field with a method
// UsernameField; see UsernameFieldName.
type AbstractBaseUser struct {
	Password  string     `orm:"max_length=128"`
	LastLogin *time.Time `orm:"null;blank"`

	state userState
}

// Meta makes AbstractBaseUser an abstract base model.
func (AbstractBaseUser) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// base addresses the fields of u.
func (u *AbstractBaseUser) base() baseFields {
	return baseFields{password: &u.Password, lastLogin: &u.LastLogin, state: &u.state}
}

// IsAuthenticated reports true: a value of a user model is a stored user
// (Django's is_authenticated).
func (u *AbstractBaseUser) IsAuthenticated() bool { return u != nil }

// IsAnonymous reports false (Django's is_anonymous).
func (u *AbstractBaseUser) IsAnonymous() bool { return u == nil }

// SetPassword hashes raw with the preferred hasher and stores the result in
// the password field (Django's set_password). It does not save the user.
func (u *AbstractBaseUser) SetPassword(raw string) error { return setPassword(u.base(), raw) }

// AfterSave calls PasswordChanged when SetPassword set a password since the
// last save (Django's AbstractBaseUser.save). obj is the saved user. A user
// model that defines its own AfterSave calls this one.
func (u *AbstractBaseUser) AfterSave(_ context.Context, obj any) error {
	user, _ := obj.(BaseUser)
	passwordSaved(u.base(), user)
	return nil
}

// CheckPassword reports whether raw matches the stored password hash
// (Django's check_password). It never matches an unusable password.
func (u *AbstractBaseUser) CheckPassword(raw string) bool { return CheckPassword(raw, u.Password) }

// SetUnusablePassword marks the user as having no password: CheckPassword
// fails for every input (Django's set_unusable_password). It does not save
// the user.
func (u *AbstractBaseUser) SetUnusablePassword() error { return setUnusablePassword(u.base()) }

// HasUsablePassword reports whether a password was set, as opposed to
// SetUnusablePassword (Django's has_usable_password).
func (u *AbstractBaseUser) HasUsablePassword() bool { return IsPasswordUsable(u.Password) }

// SessionAuthHash returns an HMAC of the password field under
// Config.SecretKey (Django's get_session_auth_hash).
func (u *AbstractBaseUser) SessionAuthHash() string { return sessionAuthHash(u.Password) }

// Backend returns the name of the backend that authenticated the user, or ""
// for a user that was loaded in another way.
func (u *AbstractBaseUser) Backend() string { return u.state.backend }

// SetBackend records the backend that Login stores in the session for the
// user.
func (u *AbstractBaseUser) SetBackend(name string) { u.state.backend = name }

// PermissionsMixin holds the fields of the permission system: the superuser
// flag, the groups and the permissions of the user (Django's
// PermissionsMixin). Embed it next to AbstractBaseUser in the struct of a
// custom user model.
type PermissionsMixin struct {
	IsSuperuser bool `orm:"verbose_name=superuser status;help_text=Designates that this user has all permissions without explicitly assigning them."`
	//nolint:lll // The help text is Django's.
	Groups          orm.M2M[Group]      `orm:"blank;related_name=user_set;related_query_name=user;help_text=The groups this user belongs to. A user will get all permissions granted to each of their groups."`
	UserPermissions orm.M2M[Permission] `orm:"blank;related_name=user_set;related_query_name=user;help_text=Specific permissions for this user."`
}

// Meta makes PermissionsMixin an abstract base model.
func (PermissionsMixin) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// AbstractUser is a complete user with a username, the names, an email
// address and the staff and active flags, the fields of auth.User (Django's
// AbstractUser). Embed it in the struct of a custom user model that adds
// fields to these.
type AbstractUser struct {
	AbstractBaseUser
	PermissionsMixin

	Username  string `orm:"unique;max_length=150;help_text=Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only."`
	FirstName string `orm:"max_length=150;blank"`
	LastName  string `orm:"max_length=150;blank"`
	Email     string `orm:"type=email;blank;verbose_name=email address"`
	IsStaff   bool   `orm:"verbose_name=staff status;help_text=Designates whether the user can log into this admin site."`
	//nolint:lll // The help text is Django's.
	IsActive   bool `orm:"verbose_name=active;help_text=Designates whether this user should be treated as active. Unselect this instead of deleting accounts."`
	DateJoined time.Time
}

// Meta makes AbstractUser an abstract base model and gives the username
// Django's validator and the message for a taken name.
func (AbstractUser) Meta() orm.Meta {
	return orm.Meta{
		Abstract:   true,
		Validators: map[string][]orm.Validator{"username": {validateUsernameField}},
		ErrorMessages: map[string]map[string]string{
			"username": {"unique": "A user with that username already exists."},
		},
	}
}

// UsernameField names the field username (Django's USERNAME_FIELD).
func (*AbstractUser) UsernameField() string { return "username" }

// EmailField names the field email (Django's EMAIL_FIELD).
func (*AbstractUser) EmailField() string { return "email" }

// RequiredFields names the field email, which createsuperuser asks for
// (Django's REQUIRED_FIELDS).
func (*AbstractUser) RequiredFields() []string { return []string{"email"} }

// GetUsername returns the username (Django's get_username).
func (u *AbstractUser) GetUsername() string { return u.Username }

// GetFullName returns the first and the last name with a space in between
// (Django's get_full_name).
func (u *AbstractUser) GetFullName() string {
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

// GetShortName returns the first name (Django's get_short_name).
func (u *AbstractUser) GetShortName() string { return u.FirstName }

// String returns the username, as Django's AbstractBaseUser.__str__ does.
func (u *AbstractUser) String() string { return u.Username }

// Clean normalizes the username with NormalizeUsername and the email with
// NormalizeEmail (Django's AbstractUser.clean). orm.FullClean calls it, as
// the forms of the model do.
func (u *AbstractUser) Clean() error {
	u.Username = NormalizeUsername(u.Username)
	u.Email = NormalizeEmail(u.Email)
	return nil
}

// EmailUser sends a message to the email address of u (Django's
// email_user). An empty from means the DefaultFromEmail setting.
func (u *AbstractUser) EmailUser(subject, message, from string, opts ...mail.Option) error {
	_, err := mail.SendMail(subject, message, from, []string{u.Email}, opts...)
	return err
}

// setPassword is SetPassword of the user that f addresses.
func setPassword(f baseFields, raw string) error {
	encoded, err := MakePassword(raw)
	if err != nil {
		return err
	}
	*f.password = encoded
	if f.state != nil {
		f.state.rawPassword = &raw
	}
	return nil
}

// setUnusablePassword is SetUnusablePassword of the user that f addresses.
func setUnusablePassword(f baseFields) error {
	encoded, err := MakeUnusablePassword()
	if err != nil {
		return err
	}
	*f.password = encoded
	return nil
}

// usernameFielder is a user model that names its username field.
type usernameFielder interface{ UsernameField() string }

// emailFielder is a user model that names its email field.
type emailFielder interface{ EmailField() string }

// requiredFielder is a user model that names the fields that createsuperuser
// asks for.
type requiredFielder interface{ RequiredFields() []string }

// usernameGetter is a user that returns its username itself.
type usernameGetter interface{ GetUsername() string }

// UsernameFieldName returns the attribute name of the field of m that holds
// the username (Django's USERNAME_FIELD): the result of a method
// UsernameField of the model, and "username" for a model without one.
func UsernameFieldName(m *orm.Model) string {
	if f, ok := modelValue(m).(usernameFielder); ok {
		return f.UsernameField()
	}
	return "username"
}

// EmailFieldName returns the attribute name of the field of m that holds the
// email address (Django's get_email_field_name): the result of a method
// EmailField of the model, and "email" for a model without one.
func EmailFieldName(m *orm.Model) string {
	if f, ok := modelValue(m).(emailFielder); ok {
		return f.EmailField()
	}
	return "email"
}

// RequiredFields returns the attribute names of the fields of m that
// createsuperuser asks for besides the username and the password (Django's
// REQUIRED_FIELDS): the result of a method RequiredFields of the model, and
// none for a model without one.
func RequiredFields(m *orm.Model) []string {
	if f, ok := modelValue(m).(requiredFielder); ok {
		return f.RequiredFields()
	}
	return nil
}

// modelValue returns a pointer to a new zero instance of m.
func modelValue(m *orm.Model) any {
	return reflect.New(m.GoType()).Interface()
}

// GetUsername returns the username of u (Django's get_username): the result
// of a method GetUsername of u, or else the value of the field that the
// method UsernameField of u names, "username" by default.
func GetUsername(u BaseUser) string {
	if g, ok := u.(usernameGetter); ok {
		return g.GetUsername()
	}
	name := "username"
	if f, ok := u.(usernameFielder); ok {
		name = f.UsernameField()
	}
	if v, ok := userAttr(u, name); ok {
		return fmt.Sprint(v.Interface())
	}
	return ""
}

// userAttr returns the field of the struct that u points to whose attribute
// name is attr, as the orm names it: the snake_case form of the Go name.
func userAttr(u any, attr string) (reflect.Value, bool) {
	v, _, ok := userField(u, attr)
	return v, ok
}

// userField is userAttr that also returns the declaration of the field.
func userField(u any, attr string) (reflect.Value, reflect.StructField, bool) {
	v := reflect.ValueOf(u)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, reflect.StructField{}, false
	}
	v = v.Elem()
	for _, sf := range reflect.VisibleFields(v.Type()) {
		if sf.IsExported() && !sf.Anonymous && naming.SnakeCase(sf.Name) == attr {
			return v.FieldByIndex(sf.Index), sf, true
		}
	}
	return reflect.Value{}, reflect.StructField{}, false
}

// attrVerboseName returns the verbose name of the attribute attr of u, as
// Django's UserAttributeSimilarityValidator finds it: the verbose_name of
// the orm tag of the field, or else attr with underscores replaced by
// spaces. An attribute that is no field, such as a method, is named attr.
func attrVerboseName(u BaseUser, attr string) string {
	_, sf, ok := userField(u, attr)
	if !ok {
		return attr
	}
	for _, token := range strings.Split(sf.Tag.Get("orm"), ";") {
		if name, found := strings.CutPrefix(strings.TrimSpace(token), "verbose_name="); found {
			return name
		}
	}
	return strings.ReplaceAll(attr, "_", " ")
}

// baseUserType is the type of the interface BaseUser.
var baseUserType = reflect.TypeFor[BaseUser]()

// requireUserModel returns the user model of reg, or an error when it is not
// configured or its instances are not BaseUser values, which the login and
// the backends need.
func requireUserModel(reg *orm.Registry) (*orm.Model, error) {
	m, err := GetUserModel(reg)
	if err != nil {
		return nil, err
	}
	if !reflect.PointerTo(m.GoType()).Implements(baseUserType) {
		return nil, fmt.Errorf("auth: the user model %s does not embed auth.AbstractBaseUser", m.Label())
	}
	return m, nil
}

// isNilUser reports whether u is nil or a nil pointer.
func isNilUser(u BaseUser) bool {
	if u == nil {
		return true
	}
	v := reflect.ValueOf(u)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// errNoUser is returned for a nil user where a stored user is needed.
var errNoUser = errors.New("auth: no user")

// userKey returns the model of u in the registry of db and the primary key
// of u. A user that was not saved has no primary key.
func userKey(db *orm.DB, u BaseUser) (*orm.Model, any, error) {
	if isNilUser(u) {
		return nil, nil, errNoUser
	}
	if db == nil {
		return nil, nil, fmt.Errorf("auth: no database to find the model of the user %T", u)
	}
	m, ok := db.Registry().ModelOf(u)
	if !ok {
		return nil, nil, fmt.Errorf("auth: the user %T is not a registered model", u)
	}
	pk, ok := m.PKOf(u)
	if !ok {
		return nil, nil, fmt.Errorf("auth: the user %T has no primary key; save it first", u)
	}
	return m, pk, nil
}

// sessionUserKey returns the primary key of u as text, as Login stores it in
// the session (Django's value_to_string of the primary key). An auth.User
// needs no database.
func sessionUserKey(db *orm.DB, u BaseUser) (string, error) {
	if du, ok := u.(*User); ok && db == nil {
		if du.ID == 0 {
			return "", errors.New("auth: the user has no primary key; save it first")
		}
		return strconv.FormatInt(du.ID, 10), nil
	}
	_, pk, err := userKey(db, u)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(pk), nil
}

// sessionValueString returns the user key of a session as text. Login writes
// text, as Django does; numbers are accepted for sessions that other code
// filled.
func sessionValueString(raw any) (string, bool) {
	switch v := raw.(type) {
	case string:
		return v, true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int:
		return strconv.Itoa(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	default:
		return "", false
	}
}

// passwordOf returns the password field of u, or "" for a user without one.
func passwordOf(u BaseUser) string {
	if p := u.base().password; p != nil {
		return *p
	}
	return ""
}

// IsActive reports whether u is active (Django's user.is_active): the field
// or the method IsActive of u, and true for a user model without one, as
// for Django's AbstractBaseUser. The anonymous user is not active.
func IsActive(u BaseUser) bool {
	if du, ok := u.(*User); ok {
		return du.IsActive
	}
	return boolAttr(u, "is_active", true)
}

// IsStaff reports whether u may enter the admin site (Django's
// user.is_staff): the field or the method IsStaff of u, and false for a user
// model without one.
func IsStaff(u BaseUser) bool {
	if du, ok := u.(*User); ok {
		return du.IsStaff
	}
	return boolAttr(u, "is_staff", false)
}

// IsSuperuser reports whether u holds every permission (Django's
// user.is_superuser): the field or the method IsSuperuser of u, and false
// for a user model without one.
func IsSuperuser(u BaseUser) bool {
	if du, ok := u.(*User); ok {
		return du.IsSuperuser
	}
	return boolAttr(u, "is_superuser", false)
}

// boolAttr returns the attribute attr of u, as Django's getattr(u, attr,
// def) does: the result of a method of u without arguments that returns a
// bool, or else the value of a bool field, whose snake_case Go name is attr.
// def is the value for a user without such an attribute.
func boolAttr(u BaseUser, attr string, def bool) bool {
	if v, ok := attrOf(u, attr, func(t reflect.Type) bool { return t.Kind() == reflect.Bool }); ok {
		return v.Bool()
	}
	return def
}

// stringAttr returns the attribute attr of u when it is text, as Django's
// getattr(u, attr, "") or "" does: the result of a method of u without
// arguments that returns a string or a *string, or else the value of a field
// of such a type, whose snake_case Go name is attr. It returns "" for a nil
// *string and for a user without such an attribute.
func stringAttr(u BaseUser, attr string) string {
	v, ok := attrOf(u, attr, func(t reflect.Type) bool {
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		return t.Kind() == reflect.String
	})
	if !ok {
		return ""
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	return v.String()
}

// attrOf returns the attribute attr of u, as Django's getattr does: the
// result of a method of u without arguments whose snake_case name is attr,
// or else the field of that name. Only a method result or a field of a type
// that want accepts counts.
func attrOf(u BaseUser, attr string, want func(reflect.Type) bool) (reflect.Value, bool) {
	if isNilUser(u) {
		return reflect.Value{}, false
	}
	v := reflect.ValueOf(u)
	t := v.Type()
	for i := range t.NumMethod() {
		mt := t.Method(i)
		if naming.SnakeCase(mt.Name) == attr && mt.Type.NumIn() == 1 && mt.Type.NumOut() == 1 &&
			want(mt.Type.Out(0)) {
			return v.Method(i).Call(nil)[0], true
		}
	}
	if f, ok := userAttr(u, attr); ok && want(f.Type()) {
		return f, true
	}
	return reflect.Value{}, false
}
