package auth

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// ErrEmptyUsername is returned by CreateUser when the username is blank.
var ErrEmptyUsername = errors.New("auth: username must not be empty")

// ErrUserExists is returned by CreateUser when the username is already taken.
var ErrUserExists = errors.New("auth: a user with that username already exists")

// NormalizeEmail lowercases the domain part of an email address and trims
// surrounding space (Django's normalize_email). The local part is kept as it
// is, because it may be case sensitive.
func NormalizeEmail(email string) string {
	email = strings.TrimSpace(email)
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return email
	}
	return email[:at] + "@" + strings.ToLower(email[at+1:])
}

// NormalizeUsername returns the username in Unicode normalization form NFKC
// (Django's normalize_username). Names that look the same but are spelled with
// different code points, such as the ohm sign and the Greek capital omega,
// become one name, so that they cannot be registered as two users.
func NormalizeUsername(username string) string {
	return norm.NFKC.String(username)
}

// CreateUser hashes password and inserts a new user with the given flags,
// returning it with its primary key (Django's create_user). The username is
// normalized with NormalizeUsername and the email with NormalizeEmail. An empty
// password gives the user an unusable password, as create_user does without
// one. CreateUser returns ErrEmptyUsername for a blank username and
// ErrUserExists when the username is taken.
func CreateUser(ctx context.Context, db *orm.DB, username, email, password string, isStaff, isSuperuser, isActive bool) (*User, error) {
	if username == "" {
		return nil, ErrEmptyUsername
	}
	username = NormalizeUsername(username)
	switch _, err := orm.Query[User](db).Get(ctx, "username", username); {
	case err == nil:
		return nil, ErrUserExists
	case !errors.Is(err, orm.ErrDoesNotExist):
		return nil, fmt.Errorf("auth: look up username: %w", err)
	}

	u := &User{
		Username:    username,
		Email:       NormalizeEmail(email),
		IsActive:    isActive,
		IsStaff:     isStaff,
		IsSuperuser: isSuperuser,
		DateJoined:  time.Now().UTC(),
	}
	// Hash the password directly, as Django's create_user does with
	// make_password, so that the save is no password change.
	var raw any
	if password != "" {
		raw = password
	}
	if err := setRawPassword(u, raw); err != nil {
		return nil, err
	}
	if err := orm.Query[User](db).Create(ctx, u); err != nil {
		return nil, fmt.Errorf("auth: create user: %w", err)
	}
	return u, nil
}

// CreateSuperuser creates an active staff superuser (Django's
// create_superuser).
func CreateSuperuser(ctx context.Context, db *orm.DB, username, email, password string) (*User, error) {
	return CreateUser(ctx, db, username, email, password, true, true, true)
}

// SuperuserMaker is a user model whose superusers need more than the fields
// is_staff and is_superuser, such as a model with an is_admin field.
// CreateModelSuperuser calls MakeSuperuser on the new user before it saves
// it, as the create_superuser of a custom user manager in Django sets such
// fields.
type SuperuserMaker interface {
	MakeSuperuser()
}

// CreateModelSuperuser creates a superuser of the user model m from fields
// and returns it (the create_superuser of Django's user managers, which the
// createsuperuser command calls with the values it collected). fields maps
// attribute names to values: a foreign key takes the value of the field it
// refers to, and a many-to-many field a slice of keys, which are added after
// the user is saved. The key "password" holds the raw password, which is
// hashed; without it, or with nil, the user gets an unusable password.
//
// A string username is normalized with NormalizeUsername and a string email
// with NormalizeEmail. The bool fields is_staff and is_superuser become true
// unless fields gives them, and fields that give them false fail. A user of
// a model that embeds AbstractUser is active and joined now, and a model
// that implements SuperuserMaker sets its own fields last.
func CreateModelSuperuser(ctx context.Context, db *orm.DB, m *orm.Model, fields map[string]any) (BaseUser, error) {
	obj := reflect.New(m.GoType()).Interface()
	user, ok := obj.(BaseUser)
	if !ok {
		return nil, fmt.Errorf("auth: %s is not a user model", m.Name())
	}
	if err := m.ApplyDefaults(ctx, obj); err != nil {
		return nil, fmt.Errorf("auth: create superuser: %w", err)
	}
	values := map[string]any{}
	var many []*orm.Field
	for attr, value := range fields {
		if attr == "password" {
			continue
		}
		if f, ok := m.ManyToManyField(attr); ok {
			many = append(many, f)
			continue
		}
		f, ok := m.FieldByAttr(attr)
		if !ok {
			return nil, fmt.Errorf("auth: %s has no field %s", m.Name(), attr)
		}
		values[attr] = normalizeUserValue(m, f, value)
	}
	for _, attr := range []string{"is_staff", "is_superuser"} {
		f, ok := m.FieldByAttr(attr)
		if !ok || f.Rel != nil || f.Kind != orm.KindBool {
			continue
		}
		value, given := fields[attr]
		if !given {
			values[attr] = true
		} else if value != true {
			return nil, fmt.Errorf("auth: superuser must have %s=True", attr)
		}
	}
	if err := forms.PopulateStruct(m, values, obj); err != nil {
		return nil, fmt.Errorf("auth: create superuser: %w", err)
	}
	applyUserDefaults(user, func(attr string) bool {
		_, given := fields[attr]
		return given
	})
	if err := setRawPassword(user, fields["password"]); err != nil {
		return nil, err
	}
	if maker, ok := user.(SuperuserMaker); ok {
		maker.MakeSuperuser()
	}
	if err := orm.DefaultQueryModel(db, m).Create(ctx, obj); err != nil {
		return nil, fmt.Errorf("auth: create superuser: %w", err)
	}
	for _, f := range many {
		keys, err := keyList(f, fields[f.Attr])
		if err != nil {
			return nil, err
		}
		if err := orm.SetManyPKs(ctx, db, obj, f, keys); err != nil {
			return nil, fmt.Errorf("auth: create superuser: %w", err)
		}
	}
	return user, nil
}

// normalizeUserValue returns value normalized as Django's user managers do
// when f is the username or the email field of m and value is a string.
func normalizeUserValue(m *orm.Model, f *orm.Field, value any) any {
	s, ok := value.(string)
	if !ok || f.Rel != nil {
		return value
	}
	switch f.Attr {
	case UsernameFieldName(m):
		return NormalizeUsername(s)
	case EmailFieldName(m):
		return NormalizeEmail(s)
	}
	return value
}

// setRawPassword hashes raw, a string, as the password of user, or gives
// user an unusable password when raw is nil. Unlike SetPassword, it leaves
// no password for PasswordChanged, as Django's make_password does.
func setRawPassword(user BaseUser, raw any) error {
	var (
		encoded string
		err     error
	)
	switch p := raw.(type) {
	case nil:
		encoded, err = MakeUnusablePassword()
	case string:
		encoded, err = MakePassword(p)
	default:
		return fmt.Errorf("auth: the password is a %T, not a string", raw)
	}
	if err != nil {
		return err
	}
	*user.base().password = encoded
	return nil
}

// keyList returns the keys in value, a slice, for the many-to-many field f,
// converted to the type of the key of its target, so that "1" adds the row
// with the integer key 1 as Django's add does.
func keyList(f *orm.Field, value any) ([]any, error) {
	if value == nil {
		return nil, nil
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice {
		return nil, fmt.Errorf("auth: field %s: %T is not a slice of keys", f.Attr, value)
	}
	target := f.Rel.TargetKey()
	keys := make([]any, rv.Len())
	for i := range keys {
		key := rv.Index(i).Interface()
		if target != nil {
			converted, err := target.ToPython(key)
			if err != nil {
				return nil, fmt.Errorf("auth: field %s: %w", f.Attr, err)
			}
			key = converted
		}
		keys[i] = key
	}
	return keys, nil
}
