package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/oliverhaas/djangogo/orm"
)

// ErrInvalidCredentials is returned by Authenticate when no backend accepts the
// credentials. It does not say whether the username or the password was wrong.
var ErrInvalidCredentials = errors.New("auth: invalid credentials")

// ErrPermissionDenied is returned by a backend to stop the search: no later
// backend is asked, and the authentication or the permission check fails
// (Django's PermissionDenied).
var ErrPermissionDenied = errors.New("auth: permission denied")

// ErrNoBackends is returned by the functions that ask the backends when
// Config.Backends is empty but not nil (Django's ImproperlyConfigured for an
// empty AUTHENTICATION_BACKENDS). A nil Config.Backends means ModelBackend.
var ErrNoBackends = errors.New("auth: no authentication backends are defined; Config.Backends is empty")

// Backend is one way to authenticate a user (Django's authentication backend).
// The configured backends are asked in order.
type Backend interface {
	// Name identifies the backend. Login stores it in the session, and the
	// user is loaded through the backend of that name on later requests.
	Name() string
	// Authenticate returns the user the credentials belong to. username is
	// the value of the username field of the user model (Django's
	// USERNAME_FIELD). A nil user with a nil error means that the backend
	// does not know the credentials and the next one is asked;
	// ErrPermissionDenied ends the search.
	Authenticate(ctx context.Context, db *orm.DB, username, password string) (BaseUser, error)
	// GetUser returns the user with the primary key pk, a value of the key
	// type of the user model (an int64 for auth.User), or nil when there is
	// none or the backend does not let the user in.
	GetUser(ctx context.Context, db *orm.DB, pk any) (BaseUser, error)
}

// UserPermissionsBackend is implemented by a backend that knows the
// permissions granted to a user directly (Django's get_user_permissions).
type UserPermissionsBackend interface {
	GetUserPermissions(ctx context.Context, db *orm.DB, u BaseUser) ([]string, error)
}

// GroupPermissionsBackend is implemented by a backend that knows the
// permissions a user has through groups (Django's get_group_permissions).
type GroupPermissionsBackend interface {
	GetGroupPermissions(ctx context.Context, db *orm.DB, u BaseUser) ([]string, error)
}

// PermissionChecker is implemented by a backend that decides a single
// permission itself (Django's has_perm). A backend without it holds a
// permission when it is among its user and group permissions. Returning
// ErrPermissionDenied denies the permission without asking later backends.
type PermissionChecker interface {
	HasPerm(ctx context.Context, db *orm.DB, u BaseUser, perm string) (bool, error)
}

// ModulePermissionChecker is implemented by a backend that tells whether a
// user holds any permission of an app (Django's has_module_perms).
type ModulePermissionChecker interface {
	HasModulePerms(ctx context.Context, db *orm.DB, u BaseUser, appLabel string) (bool, error)
}

// BaseBackend is a backend that authenticates nobody (Django's BaseBackend).
// Embed it in a backend that only answers permission checks, or that
// implements one of the two methods, and add the Name method.
type BaseBackend struct{}

// Authenticate knows no credentials.
func (BaseBackend) Authenticate(context.Context, *orm.DB, string, string) (BaseUser, error) {
	return nil, nil
}

// GetUser knows no user.
func (BaseBackend) GetUser(context.Context, *orm.DB, any) (BaseUser, error) {
	return nil, nil
}

// Authenticate asks the configured backends in order for the user the
// credentials belong to (Django's authenticate). The returned user remembers
// the backend that accepted it. When no backend does, Authenticate sends
// UserLoginFailed and returns ErrInvalidCredentials, or the error of a
// receiver. username is the value of the username field of the user model.
func Authenticate(ctx context.Context, db *orm.DB, username, password string) (BaseUser, error) {
	return authenticate(ctx, nil, db, username, password)
}

// AuthenticateRequest is Authenticate for the request r, which
// UserLoginFailed passes on to its receivers (Django's authenticate with a
// request). The login views use it.
func AuthenticateRequest(r *http.Request, db *orm.DB, username, password string) (BaseUser, error) {
	return authenticate(r.Context(), r, db, username, password)
}

// authenticate is Authenticate with the request r, nil for none.
func authenticate(ctx context.Context, r *http.Request, db *orm.DB, username, password string) (BaseUser, error) {
	return firstUser(ctx, r, db, map[string]string{"username": username, "password": password},
		func(b Backend) (BaseUser, error) { return b.Authenticate(ctx, db, username, password) })
}

// firstUser returns the user that the first of the configured backends
// accepts, asking each with try in order, and sets the backend on the user
// (the loop of Django's authenticate). When no backend accepts, firstUser
// sends UserLoginFailed with credentials and the request r, nil for none, and
// returns ErrInvalidCredentials, or the error of a receiver. Without
// backends it returns ErrNoBackends.
func firstUser(ctx context.Context, r *http.Request, db *orm.DB, credentials map[string]string, try func(b Backend) (BaseUser, error)) (BaseUser, error) {
	all, err := configuredBackends()
	if err != nil {
		return nil, err
	}
	for _, b := range all {
		u, err := try(b)
		if errors.Is(err, ErrPermissionDenied) {
			// The backend ends the search: the user must not be let in
			// at all.
			break
		}
		if err != nil {
			return nil, err
		}
		if isNilUser(u) {
			continue
		}
		u.SetBackend(b.Name())
		return u, nil
	}
	ev := LoginFailedEvent{Request: r, DB: db, Credentials: cleanCredentials(credentials)}
	if err := UserLoginFailed.Send(ctx, ev); err != nil {
		return nil, err
	}
	return nil, ErrInvalidCredentials
}

// ModelBackend authenticates against the table of the user model and answers
// permission checks from the auth_permission tables (Django's ModelBackend).
// It rejects inactive users; a user model without an is_active field has
// active users only.
type ModelBackend struct{}

// Name returns "auth.ModelBackend".
func (ModelBackend) Name() string { return "auth.ModelBackend" }

// Authenticate returns the active user with the given username when the
// password matches, and nil otherwise.
func (ModelBackend) Authenticate(ctx context.Context, db *orm.DB, username, password string) (BaseUser, error) {
	return modelAuthenticate(ctx, db, username, password, false)
}

// GetUser returns the active user with the primary key pk, or nil.
func (ModelBackend) GetUser(ctx context.Context, db *orm.DB, pk any) (BaseUser, error) {
	return modelGetUser(ctx, db, pk, false)
}

// GetUserPermissions returns the permissions granted to u directly, as
// "<app_label>.<codename>". An inactive or anonymous user has none, an active
// superuser has all.
func (ModelBackend) GetUserPermissions(ctx context.Context, db *orm.DB, u BaseUser) ([]string, error) {
	set, err := modelPermissions(ctx, db, u, fromUser)
	return sortedPerms(set), err
}

// GetGroupPermissions returns the permissions u has through its groups, with
// the same rules as GetUserPermissions.
func (ModelBackend) GetGroupPermissions(ctx context.Context, db *orm.DB, u BaseUser) ([]string, error) {
	set, err := modelPermissions(ctx, db, u, fromGroup)
	return sortedPerms(set), err
}

// HasPerm reports whether the active user u holds perm.
func (ModelBackend) HasPerm(ctx context.Context, db *orm.DB, u BaseUser, perm string) (bool, error) {
	if isNilUser(u) || !IsActive(u) {
		return false, nil
	}
	for _, from := range []permSource{fromUser, fromGroup} {
		set, err := modelPermissions(ctx, db, u, from)
		if err != nil {
			return false, err
		}
		if _, ok := set[perm]; ok {
			return true, nil
		}
	}
	return false, nil
}

// HasModulePerms reports whether the active user u holds any permission of
// the app labeled appLabel.
func (ModelBackend) HasModulePerms(ctx context.Context, db *orm.DB, u BaseUser, appLabel string) (bool, error) {
	if isNilUser(u) || !IsActive(u) {
		return false, nil
	}
	for _, from := range []permSource{fromUser, fromGroup} {
		set, err := modelPermissions(ctx, db, u, from)
		if err != nil {
			return false, err
		}
		for perm := range set {
			if permApp(perm) == appLabel {
				return true, nil
			}
		}
	}
	return false, nil
}

// AllowAllUsersModelBackend is ModelBackend without the check for is_active:
// an inactive user can authenticate (Django's AllowAllUsersModelBackend). Use
// it with a login view that tells an inactive user why the login is refused.
type AllowAllUsersModelBackend struct{ ModelBackend }

// Name returns "auth.AllowAllUsersModelBackend".
func (AllowAllUsersModelBackend) Name() string { return "auth.AllowAllUsersModelBackend" }

// Authenticate returns the user with the given username when the password
// matches, active or not, and nil otherwise.
func (AllowAllUsersModelBackend) Authenticate(ctx context.Context, db *orm.DB, username, password string) (BaseUser, error) {
	return modelAuthenticate(ctx, db, username, password, true)
}

// GetUser returns the user with the primary key pk, active or not, or nil.
func (AllowAllUsersModelBackend) GetUser(ctx context.Context, db *orm.DB, pk any) (BaseUser, error) {
	return modelGetUser(ctx, db, pk, true)
}

// modelAuthenticate is the Authenticate of the model backends. allowInactive
// turns the is_active check off.
func modelAuthenticate(ctx context.Context, db *orm.DB, username, password string, allowInactive bool) (BaseUser, error) {
	if username == "" || password == "" {
		return nil, nil
	}
	m, err := requireUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	v, err := orm.DefaultQueryModel(db, m).Get(ctx, UsernameFieldName(m), username)
	if errors.Is(err, orm.ErrDoesNotExist) {
		// Run the default password hasher once to reduce the timing
		// difference between an existing and a nonexistent user (Django
		// ticket #20760).
		_, _ = MakePassword(password)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: load user: %w", err)
	}
	u := v.(BaseUser)
	// A correct password stored with an outdated hasher or work factor is
	// hashed again and saved, as AbstractBaseUser.check_password does.
	ok, err := CheckPasswordAndUpgrade(password, passwordOf(u), func(raw string) error {
		if err := u.SetPassword(raw); err != nil {
			return err
		}
		// A new hash of the same password is no password change.
		if state := u.base().state; state != nil {
			state.rawPassword = nil
		}
		pk, _ := m.PKOf(u)
		_, err := orm.BaseQueryModel(db, m).Filter("pk", pk).Update(ctx, "password", passwordOf(u))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("auth: upgrade password hash: %w", err)
	}
	if !ok {
		return nil, nil
	}
	if !allowInactive && !IsActive(u) {
		return nil, nil
	}
	return u, nil
}

// modelGetUser is the GetUser of the model backends.
func modelGetUser(ctx context.Context, db *orm.DB, pk any, allowInactive bool) (BaseUser, error) {
	m, err := requireUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	v, err := orm.DefaultQueryModel(db, m).Get(ctx, "pk", pk)
	if errors.Is(err, orm.ErrDoesNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: load user: %w", err)
	}
	u := v.(BaseUser)
	if !allowInactive && !IsActive(u) {
		return nil, nil
	}
	return u, nil
}
