package auth

import (
	"context"
	"maps"
	"net/http"
	"regexp"

	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/orm"
)

// LoggedInEvent is the argument of UserLoggedIn (the arguments of Django's
// user_logged_in).
type LoggedInEvent struct {
	// Request is the request of the login.
	Request *http.Request
	// DB holds the user.
	DB *orm.DB
	// User is the user who logged in.
	User BaseUser
}

// LoggedOutEvent is the argument of UserLoggedOut (the arguments of
// Django's user_logged_out).
type LoggedOutEvent struct {
	// Request is the request of the logout.
	Request *http.Request
	// DB is the database of the auth middleware of the request, nil for a
	// request that did not go through Middleware.
	DB *orm.DB
	// User is the user who logged out, nil for an anonymous request.
	User BaseUser
}

// LoginFailedEvent is the argument of UserLoginFailed (the arguments of
// Django's user_login_failed).
type LoginFailedEvent struct {
	// Request is the request of AuthenticateRequest, nil for Authenticate.
	Request *http.Request
	// DB is the database the backends looked in.
	DB *orm.DB
	// Credentials are the credentials that no backend accepted, by name.
	// The value of a sensitive name, such as "password", is
	// CleansedSubstitute.
	Credentials map[string]string
}

// UpdateLastLoginUID is the dispatch UID of the receiver of UserLoggedIn
// that calls UpdateLastLogin (Django's "update_last_login"). Disconnect it
// to keep last_login unchanged on login:
//
//	auth.UserLoggedIn.DisconnectUID(auth.UpdateLastLoginUID)
const UpdateLastLoginUID = "update_last_login"

// The signals of the auth app.
var (
	// UserLoggedIn is sent by LoginRequest after the login (Django's
	// user_logged_in). Its receiver under UpdateLastLoginUID stores the
	// time of the login in last_login.
	UserLoggedIn = newUserLoggedIn()
	// UserLoggedOut is sent by LogoutRequest before the logout, so that its
	// receivers see who logs out (Django's user_logged_out).
	UserLoggedOut = new(dispatch.Signal[LoggedOutEvent])
	// UserLoginFailed is sent by Authenticate when no backend accepts the
	// credentials (Django's user_login_failed).
	UserLoginFailed = new(dispatch.Signal[LoginFailedEvent])
)

// newUserLoggedIn returns the signal UserLoggedIn with UpdateLastLogin
// connected, as Django's AuthConfig.ready connects update_last_login.
func newUserLoggedIn() *dispatch.Signal[LoggedInEvent] {
	s := new(dispatch.Signal[LoggedInEvent])
	s.ConnectUID(UpdateLastLoginUID, func(ctx context.Context, ev LoggedInEvent) error {
		return UpdateLastLogin(ctx, ev.DB, ev.User)
	})
	return s
}

// CleansedSubstitute replaces the value of a sensitive credential in
// LoginFailedEvent (Django's CLEANSED_SUBSTITUTE).
const CleansedSubstitute = "********************"

// sensitiveCredentials matches the names of the credentials whose values
// LoginFailedEvent hides (Django's SENSITIVE_CREDENTIALS).
var sensitiveCredentials = regexp.MustCompile(`(?i)api|token|key|secret|password|signature`)

// cleanCredentials returns a copy of credentials with the values of the
// sensitive names replaced by CleansedSubstitute (Django's
// _clean_credentials).
func cleanCredentials(credentials map[string]string) map[string]string {
	out := maps.Clone(credentials)
	for name := range out {
		if sensitiveCredentials.MatchString(name) {
			out[name] = CleansedSubstitute
		}
	}
	return out
}
