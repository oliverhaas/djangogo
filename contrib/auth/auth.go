package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
)

// Session values of a logged-in user, with Django's names.
const (
	// SessionKey holds the primary key of the user as a decimal string
	// (Django's SESSION_KEY).
	SessionKey = "_auth_user_id"
	// BackendSessionKey holds the name of the backend that authenticated the
	// user (Django's BACKEND_SESSION_KEY).
	BackendSessionKey = "_auth_user_backend"
	// HashSessionKey holds User.SessionAuthHash at login (Django's
	// HASH_SESSION_KEY). A session whose value no longer matches is dropped,
	// which logs the user out everywhere after a password change.
	HashSessionKey = "_auth_user_hash"
)

// ErrNoSession is returned by the functions that log a request in or out when
// the request has no session: the sessions middleware must run first.
var ErrNoSession = errors.New("auth: the request has no session; the sessions middleware must run first")

// ErrMultipleBackends is returned when several backends are configured and
// the call names none. LoginRequest returns it for a user that did not come
// from Authenticate, because the backend that loads the user on later
// requests is ambiguous; set it with User.SetBackend. UsersWithPerm returns
// it when UsersWithPermOptions.Backend is nil.
var ErrMultipleBackends = errors.New(
	"auth: multiple authentication backends are configured and the backend is not given")

// sessionAuthSalt is the key salt of Django's get_session_auth_hash, so that a
// hash made here equals the one Django makes for the same key and password.
const sessionAuthSalt = "django.contrib.auth.models.AbstractBaseUser.get_session_auth_hash"

// saltedHMAC is Django's salted_hmac with SHA-256, as a hex string: the HMAC
// of value under the key SHA-256(salt + secret).
func saltedHMAC(salt, value string, secret []byte) string {
	key := sha256.Sum256(append([]byte(salt), secret...))
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// SessionAuthHash returns an HMAC of the password field of u under
// Config.SecretKey (Django's get_session_auth_hash). Login stores it in the
// session; it changes with the password, which invalidates the sessions that
// hold the old value.
func (u *User) SessionAuthHash() string { return sessionAuthHash(u.Password) }

// sessionAuthHash returns the session auth hash of a user with the password
// field password.
func sessionAuthHash(password string) string {
	return saltedHMAC(sessionAuthSalt, password, secretKey())
}

// sameString compares two strings in constant time.
func sameString(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// sessionString returns the string stored in sess under key, or "".
func sessionString(sess *sessions.Session, key string) string {
	v, _ := sess.Get(key)
	s, _ := v.(string)
	return s
}

// Login writes u into the session (the session part of Django's login). A
// session that belongs to another user, or to u under an older password, is
// emptied first; any other session gets a new key, so that a key an attacker
// planted before the login does not identify the logged-in session.
//
// db gives the model of u, whose primary key the session stores as text; an
// auth.User needs no database. The backend stored is the one that
// authenticated u; for a user that did not come from Authenticate it is the
// first configured backend. Login does not touch the database or the CSRF
// secret: a view calls LoginRequest.
func Login(sess *sessions.Session, db *orm.DB, u BaseUser) error {
	key, err := sessionUserKey(db, u)
	if err != nil {
		return err
	}
	hash := u.SessionAuthHash()
	if raw, ok := sess.Get(SessionKey); ok {
		stored, _ := sessionValueString(raw)
		if stored != key || !sameString(sessionString(sess, HashSessionKey), hash) {
			sess.Flush()
		}
	} else {
		sess.CycleKey()
	}
	backend := u.Backend()
	if backend == "" {
		if all := backends(); len(all) > 0 {
			backend = all[0].Name()
		}
	}
	sess.Set(SessionKey, key)
	sess.Set(BackendSessionKey, backend)
	sess.Set(HashSessionKey, hash)
	return nil
}

// LoginRequest logs u in for the request and the ones that follow (Django's
// login): it writes u into the session as Login does, makes u the user of the
// request, replaces the CSRF secret and sends UserLoggedIn, whose receiver
// UpdateLastLogin stores the time in last_login. An error of a receiver is
// the result.
//
// u normally comes from Authenticate. For any other user the single
// configured backend is used, and with several backends the caller chooses
// with SetBackend; otherwise the result is ErrMultipleBackends, or
// ErrNoBackends when no backend is configured.
func LoginRequest(r *http.Request, db *orm.DB, u BaseUser) error {
	sess, ok := sessions.FromContext(r.Context())
	if !ok {
		return ErrNoSession
	}
	if isNilUser(u) {
		return errNoUser
	}
	if u.Backend() == "" {
		all, err := configuredBackends()
		if err != nil {
			return err
		}
		if len(all) != 1 {
			return ErrMultipleBackends
		}
		u.SetBackend(all[0].Name())
	}
	if err := Login(sess, db, u); err != nil {
		return err
	}
	if st := stateFrom(r.Context()); st != nil {
		st.set(u)
	}
	csrf.RotateToken(r)
	return UserLoggedIn.Send(r.Context(), LoggedInEvent{Request: r, DB: db, User: u})
}

// UpdateLastLogin stores the current time as the last login of u (Django's
// update_last_login).
func UpdateLastLogin(ctx context.Context, db *orm.DB, u BaseUser) error {
	m, pk, err := userKey(db, u)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := orm.BaseQueryModel(db, m).Filter("pk", pk).Update(ctx, "last_login", now); err != nil {
		return fmt.Errorf("auth: update last login: %w", err)
	}
	*u.base().lastLogin = &now
	return nil
}

// Logout empties the session and retires its key (the session part of
// Django's logout).
func Logout(sess *sessions.Session) {
	sess.Flush()
}

// LogoutRequest logs the user of the request out (Django's logout): it sends
// UserLoggedOut, empties the session and makes the request anonymous. A
// request without a session keeps its user. An error of a receiver is the
// result, and the user stays logged in.
func LogoutRequest(r *http.Request) error {
	ctx := r.Context()
	st := stateFrom(ctx)
	ev := LoggedOutEvent{Request: r}
	if st != nil {
		ev.DB = st.db
	}
	if UserLoggedOut.HasReceivers() {
		// A user that fails to load counts as anonymous, as for CurrentUser.
		ev.User, _ = contextUser(ctx)
	}
	if err := UserLoggedOut.Send(ctx, ev); err != nil {
		return err
	}
	if sess, ok := sessions.FromContext(ctx); ok {
		Logout(sess)
	}
	if st != nil {
		st.set(nil)
	}
	return nil
}

// UpdateSessionAuthHash keeps the session of the request valid after the
// password of u changed (Django's update_session_auth_hash). Without it the
// user who changed the password is logged out with every other session. The
// session gets a new key as well. A session that belongs to another user is
// not touched beyond that. db gives the model of u, as for Login.
func UpdateSessionAuthHash(r *http.Request, db *orm.DB, u BaseUser) error {
	sess, ok := sessions.FromContext(r.Context())
	if !ok {
		return ErrNoSession
	}
	key, err := sessionUserKey(db, u)
	if err != nil {
		return err
	}
	sess.CycleKey()
	raw, ok := sess.Get(SessionKey)
	if !ok {
		return nil
	}
	if stored, ok := sessionValueString(raw); !ok || stored != key {
		return nil
	}
	sess.Set(HashSessionKey, u.SessionAuthHash())
	if st := stateFrom(r.Context()); st != nil {
		u.SetBackend(sessionString(sess, BackendSessionKey))
		st.set(u)
	}
	return nil
}

// loadUser returns the user the session belongs to, or nil for an anonymous
// session (Django's get_user). The primary key in the session is parsed as a
// key of the user model, and the user is loaded through the backend that
// authenticated it. A session whose auth hash does not match the password of
// the user is emptied; one that matches under a fallback secret is signed
// again with the current secret and gets a new key. A user model that is
// not configured correctly is an error.
func loadUser(ctx context.Context, db *orm.DB, sess *sessions.Session) (BaseUser, error) {
	raw, ok := sess.Get(SessionKey)
	if !ok {
		return nil, nil
	}
	if db == nil {
		return nil, errors.New("auth: no database to load the user from")
	}
	m, err := requireUserModel(db.Registry())
	if err != nil {
		return nil, err
	}
	text, ok := sessionValueString(raw)
	if !ok {
		return nil, nil
	}
	pk, err := m.ParsePK(text)
	if err != nil {
		return nil, nil //nolint:nilerr // A key of another type is an anonymous session.
	}
	backend := backendByName(sessionString(sess, BackendSessionKey))
	if backend == nil {
		return nil, nil
	}
	u, err := backend.GetUser(ctx, db, pk)
	if err != nil || isNilUser(u) {
		return nil, err
	}
	u.SetBackend(backend.Name())

	stored, want := sessionString(sess, HashSessionKey), u.SessionAuthHash()
	if stored != "" && sameString(stored, want) {
		return u, nil
	}
	if stored != "" && matchesFallback(u, stored) {
		sess.CycleKey()
		sess.Set(HashSessionKey, want)
		return u, nil
	}
	sess.Flush()
	return nil, nil
}

// matchesFallback reports whether hash is the session auth hash of u under one
// of Config.SecretKeyFallbacks.
func matchesFallback(u BaseUser, hash string) bool {
	matched := false
	password := passwordOf(u)
	for _, key := range settings().SecretKeyFallbacks {
		if sameString(hash, saltedHMAC(sessionAuthSalt, password, []byte(key))) {
			matched = true
		}
	}
	return matched
}

// UserFromSession returns the logged-in user of the session, or (nil, false)
// for an anonymous session, an unknown or inactive user, or a session whose
// auth hash no longer matches. A database error also counts as anonymous; use
// RequestUser to see it.
func UserFromSession(ctx context.Context, db *orm.DB, sess *sessions.Session) (BaseUser, bool) {
	u, err := loadUser(ctx, db, sess)
	if err != nil || u == nil {
		return nil, false
	}
	return u, true
}

// userContextKey is the context key of a user set with WithUser.
type userContextKey struct{}

// userOverride is the user that WithUser puts into a context; nil makes the
// context anonymous.
type userOverride struct{ user BaseUser }

// stateKey is the context key of the state Middleware keeps for a request.
type stateKey struct{}

// requestState is what Middleware knows about one request. It loads the user
// when first asked, so a request that never looks at the user costs no query
// (Django's lazy request.user).
type requestState struct {
	// db and sess are where the user comes from. sess is nil for a request
	// without a session.
	db   *orm.DB
	sess *sessions.Session

	// mu guards the fields below; handlers may share the request between
	// goroutines.
	mu sync.Mutex
	// loaded reports that user and err are set.
	loaded bool
	// user is the user of the request, nil when it is anonymous.
	user BaseUser
	// err is the error of the load. The request is anonymous then.
	err error
}

// stateFrom returns the state Middleware put into ctx, or nil.
func stateFrom(ctx context.Context) *requestState {
	st, _ := ctx.Value(stateKey{}).(*requestState)
	return st
}

// get returns the user of the request, loading it on the first call.
func (st *requestState) get(ctx context.Context) (BaseUser, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.loaded {
		st.loaded = true
		if st.sess != nil {
			st.user, st.err = loadUser(ctx, st.db, st.sess)
		}
	}
	return st.user, st.err
}

// reportUser returns the user of the request for the line "USER" of its
// technical 500 report (Django's str(request.user)): the user of WithUser in
// ctx, else the one of the session. ctx is the context of the request of the
// report, which carries the transaction of a view for the query.
func (st *requestState) reportUser(ctx context.Context) (string, error) {
	var u BaseUser
	if o, ok := ctx.Value(userContextKey{}).(userOverride); ok {
		u = o.user
	} else {
		var err error
		if u, err = st.get(ctx); err != nil {
			return "", err
		}
	}
	if u == nil {
		u = AnonymousUser{}
	}
	return fmt.Sprint(u), nil
}

// set makes u the user of the request; nil makes the request anonymous.
func (st *requestState) set(u BaseUser) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if isNilUser(u) {
		u = nil
	}
	st.loaded, st.user, st.err = true, u, nil
}

// WithUser returns a copy of ctx in which u is the user, whatever the session
// says. A nil u, a nil pointer or an anonymous user makes the context
// anonymous. Tests and code that authenticates without a session use it.
func WithUser(ctx context.Context, u BaseUser) context.Context {
	if isNilUser(u) || u.IsAnonymous() {
		u = nil
	}
	return context.WithValue(ctx, userContextKey{}, userOverride{user: u})
}

// contextUser returns the logged-in user of ctx, or nil for an anonymous
// request, with the error of loading it.
func contextUser(ctx context.Context) (BaseUser, error) {
	if o, ok := ctx.Value(userContextKey{}).(userOverride); ok {
		return o.user, nil
	}
	st := stateFrom(ctx)
	if st == nil {
		return nil, nil
	}
	return st.get(ctx)
}

// CurrentUser returns the logged-in user of the request ctx belongs to, or
// (nil, false) for an anonymous request. Under Middleware the first call loads
// the user from the database. A database error counts as anonymous; use
// RequestUser to see it.
func CurrentUser(ctx context.Context) (BaseUser, bool) {
	u, _ := contextUser(ctx)
	return u, u != nil
}

// RequestUser returns the user of the request (Django's request.user): the
// logged-in user, a value of the user model, or AnonymousUser. The result is
// never nil. The error is a failure to load the user from the database.
func RequestUser(r *http.Request) (BaseUser, error) {
	u, err := contextUser(r.Context())
	if u == nil {
		return AnonymousUser{}, err
	}
	return u, nil
}

// GetUser returns the user of the request (Django's request.user) as an
// auth.User. The result is never nil: for an anonymous request it is the zero
// User, whose IsAuthenticated method returns false. The error is a failure to
// load the user from the database, or a logged-in user of another user model;
// use RequestUser with a custom user model.
func GetUser(r *http.Request) (*User, error) {
	u, err := contextUser(r.Context())
	if u == nil {
		return &User{}, err
	}
	du, ok := u.(*User)
	if !ok {
		return &User{}, fmt.Errorf("auth: the user of the request is a %T, not an auth.User; use RequestUser", u)
	}
	return du, nil
}

// Middleware makes the logged-in user of the session available to CurrentUser
// and GetUser (Django's AuthenticationMiddleware). The sessions middleware must
// run first; a request without a session is anonymous.
//
// The user is loaded when a handler first asks for it. The load checks the
// auth hash of the session against the password of the user and empties a
// session that no longer matches. The technical 500 report of the request
// shows the user in its line "USER" (see middleware.WithReportUser).
func Middleware(db *orm.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			st := &requestState{db: db}
			if sess, ok := sessions.FromContext(r.Context()); ok {
				st.sess = sess
			}
			r = r.WithContext(context.WithValue(r.Context(), stateKey{}, st))
			next.ServeHTTP(w, middleware.WithReportUser(r, st.reportUser))
		})
	}
}
