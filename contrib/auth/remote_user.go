package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// RemoteUserAuthenticator is implemented by a backend that trusts the
// username of a user whom the web server in front of the application
// authenticated (a Django backend whose authenticate takes remote_user).
// RemoteUserMiddleware asks these backends.
type RemoteUserAuthenticator interface {
	// AuthenticateRemoteUser returns the user that remoteUser names. A nil
	// user with a nil error means that the backend does not know the user
	// or does not let it in, and the next backend is asked;
	// ErrPermissionDenied ends the search.
	AuthenticateRemoteUser(r *http.Request, db *orm.DB, remoteUser string) (BaseUser, error)
	// RemoteUsername returns the username that remoteUser stands for
	// (Django's clean_username).
	RemoteUsername(remoteUser string) string
}

// AuthenticateRemoteUser asks the configured backends that implement
// RemoteUserAuthenticator in order for the user that remoteUser names
// (Django's authenticate with remote_user). The returned user remembers the
// backend that accepted it. When no backend does, AuthenticateRemoteUser
// sends UserLoginFailed with the credential "remote_user" and returns
// ErrInvalidCredentials, or the error of a receiver.
func AuthenticateRemoteUser(r *http.Request, db *orm.DB, remoteUser string) (BaseUser, error) {
	return firstUser(r.Context(), r, db, map[string]string{"remote_user": remoteUser},
		func(b Backend) (BaseUser, error) {
			rb, ok := b.(RemoteUserAuthenticator)
			if !ok {
				return nil, nil
			}
			return rb.AuthenticateRemoteUser(r, db, remoteUser)
		})
}

// RemoteUserBackend authenticates the users whom the web server in front of
// the application authenticated, for RemoteUserMiddleware (Django's
// RemoteUserBackend). It trusts the username it gets, creates a user for an
// unknown username, and lets in active users only. It checks no passwords,
// and it answers permission checks as ModelBackend does.
type RemoteUserBackend struct {
	ModelBackend
	// NoCreateUnknownUser turns off the creation of a user for an unknown
	// username (Django's create_unknown_user = False).
	NoCreateUnknownUser bool
	// CleanUsername returns the username to look up for the username that
	// the web server passes, such as the part before an "@" (Django's
	// clean_username). nil keeps the username.
	CleanUsername func(username string) string
	// ConfigureUser changes the user after the lookup, saves it and returns
	// it (Django's configure_user). created reports a user that the backend
	// has just created. nil keeps the user as it is.
	ConfigureUser func(r *http.Request, db *orm.DB, u BaseUser, created bool) (BaseUser, error)
}

// Name returns "auth.RemoteUserBackend".
func (RemoteUserBackend) Name() string { return "auth.RemoteUserBackend" }

// Authenticate knows no username and password: RemoteUserBackend
// authenticates through AuthenticateRemoteUser only.
func (RemoteUserBackend) Authenticate(context.Context, *orm.DB, string, string) (BaseUser, error) {
	return nil, nil
}

// RemoteUsername returns remoteUser cleaned by CleanUsername.
func (b RemoteUserBackend) RemoteUsername(remoteUser string) string {
	if b.CleanUsername == nil {
		return remoteUser
	}
	return b.CleanUsername(remoteUser)
}

// AuthenticateRemoteUser returns the active user with the username
// RemoteUsername(remoteUser), created first when there is none and
// NoCreateUnknownUser is false, and configured by ConfigureUser. It returns
// nil for an empty remoteUser.
func (b RemoteUserBackend) AuthenticateRemoteUser(r *http.Request, db *orm.DB, remoteUser string) (BaseUser, error) {
	return b.authenticateRemoteUser(r, db, remoteUser, false)
}

// authenticateRemoteUser is AuthenticateRemoteUser. allowInactive turns the
// is_active check off.
func (b RemoteUserBackend) authenticateRemoteUser(r *http.Request, db *orm.DB, remoteUser string, allowInactive bool) (BaseUser, error) {
	if remoteUser == "" {
		return nil, nil
	}
	m, err := requireUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	username := b.RemoteUsername(remoteUser)
	var (
		u       BaseUser
		created bool
	)
	if b.NoCreateUnknownUser {
		v, err := orm.DefaultQueryModel(db, m).Get(ctx, UsernameFieldName(m), username)
		if errors.Is(err, orm.ErrDoesNotExist) {
			// Django calls configure_user with None here; a nil user
			// has nothing to configure.
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("auth: load user: %w", err)
		}
		u = v.(BaseUser)
	} else if u, created, err = getOrCreateUser(ctx, db, m, username); err != nil {
		return nil, err
	}
	if b.ConfigureUser != nil {
		if u, err = b.ConfigureUser(r, db, u, created); err != nil || isNilUser(u) {
			return nil, err
		}
	}
	if !allowInactive && !IsActive(u) {
		return nil, nil
	}
	return u, nil
}

// getOrCreateUser returns the user of the model m with the username, and
// creates it with only that field set when there is none (Django's
// get_or_create on USERNAME_FIELD). It reports whether it created the user.
func getOrCreateUser(ctx context.Context, db *orm.DB, m *orm.Model, username string) (BaseUser, bool, error) {
	attr := UsernameFieldName(m)
	get := func() (BaseUser, error) {
		v, err := orm.DefaultQueryModel(db, m).Get(ctx, attr, username)
		if err != nil {
			return nil, err
		}
		return v.(BaseUser), nil
	}
	u, err := get()
	if err == nil {
		return u, false, nil
	}
	if !errors.Is(err, orm.ErrDoesNotExist) {
		return nil, false, fmt.Errorf("auth: load user: %w", err)
	}
	obj := modelValue(m)
	u, ok := obj.(BaseUser)
	if !ok {
		return nil, false, fmt.Errorf("auth: %s is not a user model", m.Name())
	}
	if err := m.ApplyDefaults(ctx, obj); err != nil {
		return nil, false, fmt.Errorf("auth: create user: %w", err)
	}
	if err := forms.PopulateStruct(m, map[string]any{attr: username}, obj); err != nil {
		return nil, false, fmt.Errorf("auth: create user: %w", err)
	}
	applyUserDefaults(u, func(string) bool { return false })
	createErr := db.Atomic(ctx, func(ctx context.Context) error {
		return orm.DefaultQueryModel(db, m).Create(ctx, obj)
	})
	if createErr == nil {
		return u, true, nil
	}
	// Another request created the user since the lookup.
	if errors.Is(createErr, orm.ErrIntegrity) {
		if existing, err := get(); err == nil {
			return existing, false, nil
		}
	}
	return nil, false, fmt.Errorf("auth: create user: %w", createErr)
}

// AllowAllUsersRemoteUserBackend is RemoteUserBackend that lets inactive
// users in as well (Django's AllowAllUsersRemoteUserBackend).
type AllowAllUsersRemoteUserBackend struct{ RemoteUserBackend }

// Name returns "auth.AllowAllUsersRemoteUserBackend".
func (AllowAllUsersRemoteUserBackend) Name() string { return "auth.AllowAllUsersRemoteUserBackend" }

// AuthenticateRemoteUser is the AuthenticateRemoteUser of RemoteUserBackend
// for active and inactive users.
func (b AllowAllUsersRemoteUserBackend) AuthenticateRemoteUser(r *http.Request, db *orm.DB, remoteUser string) (BaseUser, error) {
	return b.authenticateRemoteUser(r, db, remoteUser, true)
}

// GetUser returns the user with the primary key pk, active or not, or nil.
func (AllowAllUsersRemoteUserBackend) GetUser(ctx context.Context, db *orm.DB, pk any) (BaseUser, error) {
	return modelGetUser(ctx, db, pk, true)
}

// RemoteUserMiddleware returns middleware that logs in the user whom the web
// server in front of the application authenticated and named in the request
// header header (Django's RemoteUserMiddleware, which reads the variable
// REMOTE_USER of the server by default). The backends that implement
// RemoteUserAuthenticator, such as RemoteUserBackend, authenticate the
// username, and the session keeps the user logged in. When the header names
// another user, that user is logged in instead. A request without the header
// logs out a user whom such a backend logged in.
//
// The web server must set the header on every request and remove it from the
// requests of clients; otherwise any client logs in as any user. Middleware
// must run first: RemoteUserMiddleware panics on a request without it, and
// on an empty header name.
func RemoteUserMiddleware(header string) func(http.Handler) http.Handler {
	return remoteUserMiddleware(header, true)
}

// PersistentRemoteUserMiddleware is RemoteUserMiddleware that keeps the user
// logged in on a request without the header (Django's
// PersistentRemoteUserMiddleware). Use it when the web server authenticates
// the users on a login page only, and the session keeps them logged in on the
// other pages.
func PersistentRemoteUserMiddleware(header string) func(http.Handler) http.Handler {
	return remoteUserMiddleware(header, false)
}

// remoteUserMiddleware is RemoteUserMiddleware. forceLogout logs out a user
// on a request without the header (Django's force_logout_if_no_header).
func remoteUserMiddleware(header string, forceLogout bool) func(http.Handler) http.Handler {
	if header == "" {
		panic("auth: RemoteUserMiddleware needs a header name")
	}
	key := http.CanonicalHeaderKey(header)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := remoteUserLogin(r, key, forceLogout); err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// remoteUserLogin logs in the user that the header key of r names (the
// process_request of Django's RemoteUserMiddleware).
func remoteUserLogin(r *http.Request, key string, forceLogout bool) error {
	st := stateFrom(r.Context())
	if st == nil {
		panic("auth: RemoteUserMiddleware needs auth.Middleware to run before it")
	}
	values, present := r.Header[key]
	if !present && !forceLogout {
		return nil
	}
	u, err := RequestUser(r)
	if err != nil {
		return err
	}
	if !present {
		if u.IsAuthenticated() {
			return logoutRemoteUser(r, u)
		}
		return nil
	}
	remoteUser := values[0]
	if u.IsAuthenticated() {
		if GetUsername(u) == remoteUsername(u, remoteUser) {
			return nil
		}
		if err := logoutRemoteUser(r, u); err != nil {
			return err
		}
	}
	u, err = AuthenticateRemoteUser(r, st.db, remoteUser)
	if errors.Is(err, ErrInvalidCredentials) {
		return nil
	}
	if err != nil {
		return err
	}
	return LoginRequest(r, st.db, u)
}

// remoteUsername returns remoteUser cleaned by the backend that logged in u
// (the clean_username of Django's RemoteUserMiddleware).
func remoteUsername(u BaseUser, remoteUser string) string {
	if b, ok := backendByName(u.Backend()).(RemoteUserAuthenticator); ok {
		return b.RemoteUsername(remoteUser)
	}
	return remoteUser
}

// logoutRemoteUser logs out u, the user of r, when a RemoteUserAuthenticator
// backend logged it in (Django's _remove_invalid_user). A user whom another
// backend logged in stays.
func logoutRemoteUser(r *http.Request, u BaseUser) error {
	b := backendByName(u.Backend())
	if _, ok := b.(RemoteUserAuthenticator); b != nil && !ok {
		return nil
	}
	return LogoutRequest(r)
}
