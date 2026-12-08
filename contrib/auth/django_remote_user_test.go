package auth_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's
// tests/auth_tests/test_remote_user.py. Django runs the tests of
// RemoteUserTest again in subclasses with another middleware, backend or
// header; a port runs them for each remoteUserCase. Django reads the user
// from the context of the view /remote_user/; a port reads the body of
// whoami, the username or "anonymous". The web server variable REMOTE_USER
// of Django is the header Remote-User here.

// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_passing_explicit_none.
// Go middleware takes the next handler as a func argument, not as a value
// that the middleware checks.

// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_no_remote_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_csrf_validation_passes_after_process_request_login_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_unknown_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_known_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_last_login_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_header_disappears_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_user_switch_forces_new_login_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_inactive_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::RemoteUserNoCreateTest.test_unknown_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::AllowAllUsersRemoteUserBackendTest.test_inactive_user_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::PersistentRemoteUserTest.test_header_disappears_async: async is out of scope
// No Go counterpart: tests/auth_tests/test_remote_user.py::CustomProcessRequestMiddlewareTest.test_async_warns_sync_only_middleware: async is out of scope; Go middleware has no sync and async flavors and no process_request to override
// No Go counterpart: tests/auth_tests/test_remote_user.py::CustomProcessRequestMiddlewareTest.test_async_no_warning_sync_and_async_middleware: async is out of scope; Go middleware has no sync and async flavors and no process_request to override

// remoteUserCase is one of Django's test classes based on RemoteUserTest.
type remoteUserCase struct {
	// name is the name of the Django class.
	name string
	// middleware is the middleware under test.
	middleware func(header string) func(http.Handler) http.Handler
	// backend is the backend added after ModelBackend.
	backend auth.Backend
	// header names the header that carries the username.
	header string
	// knownUser and knownUser2 are the usernames that test_known_user
	// passes in the header.
	knownUser, knownUser2 string
}

// remoteEmailHeader is the header that customRemoteUserBackend reads the
// email address from (Django's REMOTE_EMAIL).
const remoteEmailHeader = "Remote-Email"

// customRemoteUserBackend is Django's CustomRemoteUserBackend: it takes the
// part of the username before "@", sets the email address of the user from
// the header Remote-Email, and the last name of an existing user to the
// username.
func customRemoteUserBackend() auth.RemoteUserBackend {
	return auth.RemoteUserBackend{
		CleanUsername: func(username string) string {
			name, _, _ := strings.Cut(username, "@")
			return name
		},
		ConfigureUser: func(r *http.Request, db *orm.DB, u auth.BaseUser, created bool) (auth.BaseUser, error) {
			user := u.(*auth.User)
			user.Email = r.Header.Get(remoteEmailHeader)
			if !created {
				user.LastName = user.Username
			}
			return user, orm.Query[auth.User](db).Save(r.Context(), user)
		},
	}
}

// The classes of Django's test_remote_user.py that run the tests of
// RemoteUserTest.
var (
	remoteUserTest = remoteUserCase{
		"RemoteUserTest", auth.RemoteUserMiddleware,
		auth.RemoteUserBackend{},
		"Remote-User", "knownuser", "knownuser2",
	}
	remoteUserNoCreateTest = remoteUserCase{
		"RemoteUserNoCreateTest", auth.RemoteUserMiddleware,
		auth.RemoteUserBackend{NoCreateUnknownUser: true},
		"Remote-User", "knownuser", "knownuser2",
	}
	allowAllUsersRemoteUserBackendTest = remoteUserCase{
		"AllowAllUsersRemoteUserBackendTest", auth.RemoteUserMiddleware,
		auth.AllowAllUsersRemoteUserBackend{},
		"Remote-User", "knownuser", "knownuser2",
	}
	remoteUserCustomTest = remoteUserCase{
		"RemoteUserCustomTest", auth.RemoteUserMiddleware, customRemoteUserBackend(),
		"Remote-User", "knownuser@example.com", "knownuser2@example.com",
	}
	customHeaderRemoteUserTest = remoteUserCase{
		"CustomHeaderRemoteUserTest", auth.RemoteUserMiddleware,
		auth.RemoteUserBackend{},
		"AuthUser", "knownuser", "knownuser2",
	}
	persistentRemoteUserTest = remoteUserCase{
		"PersistentRemoteUserTest", auth.PersistentRemoteUserMiddleware,
		auth.RemoteUserBackend{},
		"Remote-User", "knownuser", "knownuser2",
	}
)

// eachRemoteUserCase runs fn for each case of Django's RemoteUserTest classes
// except the ones in except, which override the test, on every database.
func eachRemoteUserCase(t *testing.T, fn func(t *testing.T, c remoteUserCase, db *orm.DB), except ...remoteUserCase) {
	t.Helper()
	for _, c := range []remoteUserCase{
		remoteUserTest, remoteUserNoCreateTest, allowAllUsersRemoteUserBackendTest,
		remoteUserCustomTest, customHeaderRemoteUserTest, persistentRemoteUserTest,
	} {
		if slices.ContainsFunc(except, func(other remoteUserCase) bool { return other.name == c.name }) {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			eachDB(t, func(t *testing.T, db *orm.DB) { fn(t, c, db) })
		})
	}
}

// remoteUserSite returns a site that serves whoami behind the middleware of
// c, with the backend of c after ModelBackend (Django's setUpClass).
func remoteUserSite(t *testing.T, c remoteUserCase, db *orm.DB) *site {
	t.Helper()
	cfg := auth.CurrentConfig()
	cfg.Backends = []auth.Backend{auth.ModelBackend{}, c.backend}
	t.Cleanup(auth.Configure(cfg))
	return newSite(t, db, c.middleware(c.header)(whoami))
}

// getRemoteUser requests /remote_user/ with the header of c set to
// remoteUser, and returns the body: the username of the user of the request
// or "anonymous".
func (s *site) getRemoteUser(c remoteUserCase, remoteUser string, opts ...djangotest.RequestOption) string {
	return string(s.Get("/remote_user/", append(opts, djangotest.Header(c.header, remoteUser))...).Body)
}

// countUsers returns the number of users.
func countUsers(t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[auth.User](db).Count(context.Background())
	must(t, err)
	return n
}

// getUserByName loads the user with the username.
func getUserByName(t *testing.T, db *orm.DB, username string) auth.User {
	t.Helper()
	u, err := orm.Query[auth.User](db).Get(context.Background(), "username", username)
	must(t, err)
	return u
}

// createRemoteUser creates a user with the username and no password
// (Django's User.objects.create(username=...)).
func createRemoteUser(t *testing.T, db *orm.DB, username string, active bool) *auth.User {
	t.Helper()
	u := &auth.User{Username: username, IsActive: active, DateJoined: time.Now().UTC()}
	must(t, orm.Query[auth.User](db).Create(context.Background(), u))
	return u
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_no_remote_user
//
// Users are not created when remote user is not specified. A header cannot
// be None in Go.
func TestRemoteUserNoRemoteUser(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		numUsers := countUsers(t, db)

		djangotest.AssertEqual(t, string(s.Get("/remote_user/").Body), "anonymous")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers)

		djangotest.AssertEqual(t, s.getRemoteUser(c, ""), "anonymous")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers)
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_csrf_validation_passes_after_process_request_login
//
// CSRF check must access the CSRF token from the session or cookie, rather
// than the request, as rotate_token() may have been called by an
// authentication middleware during the process_request() phase. Django sets
// a cookie with a token of its own; a port takes the token of a first,
// anonymous request.
func TestRemoteUserCSRFValidationPassesAfterProcessRequestLogin(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		cfg := auth.CurrentConfig()
		cfg.Backends = []auth.Backend{auth.ModelBackend{}, c.backend}
		t.Cleanup(auth.Configure(cfg))
		view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(csrf.GetToken(r)))
		})
		store := sessions.NewDBStore(db)
		h := sessions.Middleware(store, sessionCookieName)(
			csrf.Middleware(auth.Middleware(db)(c.middleware(c.header)(view))))
		client := djangotest.NewClient(t, h, djangotest.WithCSRFChecks(),
			djangotest.WithSessions(store, sessionCookieName), djangotest.WithDB(db))
		token := string(client.Get("/remote_user/").Body)
		headers := djangotest.Header(c.header, "fakeuser")

		// Verify that CSRF is configured for the view.
		resp := client.Post("/remote_user/", nil, headers)
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusForbidden)
		djangotest.AssertContains(t, resp, "CSRF verification failed.", djangotest.StatusCode(http.StatusForbidden))

		// This request logs the user in, which replaces the CSRF secret. The
		// CSRF check still passes.
		resp = client.Post("/remote_user/", map[string]string{"csrfmiddlewaretoken": token}, headers)
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_unknown_user
//
// Tests the case where the username passed in the header does not exist as a
// User.
func TestRemoteUserUnknownUser(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		numUsers := countUsers(t, db)
		djangotest.AssertEqual(t, s.getRemoteUser(c, "newuser"), "newuser")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers+1)
		getUserByName(t, db, "newuser")

		// Another request with same user should not create any new users.
		s.getRemoteUser(c, "newuser")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers+1)
	}, remoteUserNoCreateTest, remoteUserCustomTest)
}

// assertKnownUser is Django's RemoteUserTest.test_known_user.
func assertKnownUser(t *testing.T, c remoteUserCase, db *orm.DB) {
	t.Helper()
	s := remoteUserSite(t, c, db)
	createRemoteUser(t, db, "knownuser", true)
	createRemoteUser(t, db, "knownuser2", true)
	numUsers := countUsers(t, db)
	djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser), "knownuser")
	djangotest.AssertEqual(t, countUsers(t, db), numUsers)
	// A different user passed in the headers causes the new user to be
	// logged in.
	djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser2), "knownuser2")
	djangotest.AssertEqual(t, countUsers(t, db), numUsers)
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_known_user
//
// Tests the case where the username passed in the header is a valid User.
func TestRemoteUserKnownUser(t *testing.T) {
	eachRemoteUserCase(t, assertKnownUser, remoteUserCustomTest)
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_last_login
//
// A user's last_login is set the first time they make a request but not
// updated in subsequent requests with the same session.
func TestRemoteUserLastLogin(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		ctx := context.Background()
		user := createRemoteUser(t, db, "knownuser", true)
		// Set last_login to something so we can determine if it changes.
		defaultLogin := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		setLastLogin := func() {
			t.Helper()
			_, err := orm.Query[auth.User](db).Filter("pk", user.ID).Update(ctx, "last_login", defaultLogin)
			must(t, err)
		}
		setLastLogin()
		s.getRemoteUser(c, c.knownUser)
		if got := getUserByName(t, db, "knownuser").LastLogin; got == nil || got.Equal(defaultLogin) {
			t.Errorf("last_login = %v, want the time of the login", got)
		}
		setLastLogin()
		s.getRemoteUser(c, c.knownUser)
		if got := getUserByName(t, db, "knownuser").LastLogin; got == nil || !got.Equal(defaultLogin) {
			t.Errorf("last_login = %v, want %v", got, defaultLogin)
		}
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_header_disappears
//
// A logged in user is logged out automatically when the REMOTE_USER header
// disappears during the same browser session.
func TestRemoteUserHeaderDisappears(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		createRemoteUser(t, db, "knownuser", true)
		// Known user authenticates.
		djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser), "knownuser")
		// During the session, the REMOTE_USER header disappears. Should
		// trigger logout.
		djangotest.AssertEqual(t, string(s.Get("/remote_user/").Body), "anonymous")
		// Verify the remoteuser middleware will not remove a user
		// authenticated via another backend.
		createUser(t, db, "modeluser", "foo")
		djangotest.AssertEqual(t, s.Login("modeluser", "foo"), true)
		djangotest.AssertEqual(t, string(s.Get("/remote_user/").Body), "modeluser")
	}, persistentRemoteUserTest)
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_user_switch_forces_new_login
//
// If the username in the header changes between requests that the original
// user is logged out.
func TestRemoteUserUserSwitchForcesNewLogin(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		createRemoteUser(t, db, "knownuser", true)
		// Known user authenticates.
		djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser), "knownuser")
		// During the session, the REMOTE_USER changes to a different user.
		// The current user is not the prior remote_user: in backends that
		// create a new user, it is "newnewuser"; in backends that do not
		// create new users, it is anonymous.
		if got := s.getRemoteUser(c, "newnewuser"); got == "knownuser" {
			t.Errorf("the user is still %q", got)
		}
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserTest.test_inactive_user
func TestRemoteUserInactiveUser(t *testing.T) {
	eachRemoteUserCase(t, func(t *testing.T, c remoteUserCase, db *orm.DB) {
		s := remoteUserSite(t, c, db)
		createRemoteUser(t, db, "knownuser", false)
		djangotest.AssertEqual(t, s.getRemoteUser(c, "knownuser"), "anonymous")
	}, allowAllUsersRemoteUserBackendTest)
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserNoCreateTest.test_unknown_user
func TestRemoteUserNoCreateUnknownUser(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		c := remoteUserNoCreateTest
		s := remoteUserSite(t, c, db)
		numUsers := countUsers(t, db)
		djangotest.AssertEqual(t, s.getRemoteUser(c, "newuser"), "anonymous")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers)
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::AllowAllUsersRemoteUserBackendTest.test_inactive_user
func TestAllowAllUsersRemoteUserBackendInactiveUser(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		c := allowAllUsersRemoteUserBackendTest
		s := remoteUserSite(t, c, db)
		user := createRemoteUser(t, db, "knownuser", false)
		djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser), user.Username)
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserCustomTest.test_known_user
//
// The strings passed in REMOTE_USER should be cleaned and the known users
// should not have been configured with an email address.
func TestRemoteUserCustomKnownUser(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		assertKnownUser(t, remoteUserCustomTest, db)
		knownuser := getUserByName(t, db, "knownuser")
		knownuser2 := getUserByName(t, db, "knownuser2")
		djangotest.AssertEqual(t, knownuser.Email, "")
		djangotest.AssertEqual(t, knownuser2.Email, "")
		djangotest.AssertEqual(t, knownuser.LastName, "knownuser")
		djangotest.AssertEqual(t, knownuser2.LastName, "knownuser2")
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::RemoteUserCustomTest.test_unknown_user
//
// The unknown user created should be configured with an email address
// provided in the request header.
func TestRemoteUserCustomUnknownUser(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		c := remoteUserCustomTest
		s := remoteUserSite(t, c, db)
		numUsers := countUsers(t, db)
		djangotest.AssertEqual(t,
			s.getRemoteUser(c, "newuser", djangotest.Header(remoteEmailHeader, "user@example.com")), "newuser")
		djangotest.AssertEqual(t, countUsers(t, db), numUsers+1)
		newuser := getUserByName(t, db, "newuser")
		djangotest.AssertEqual(t, newuser.Email, "user@example.com")
		djangotest.AssertEqual(t, newuser.LastName, "")
	})
}

// Ported from Django: tests/auth_tests/test_remote_user.py::PersistentRemoteUserTest.test_header_disappears
//
// A logged in user is kept logged in even if the REMOTE_USER header
// disappears during the same browser session.
func TestPersistentRemoteUserHeaderDisappears(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		c := persistentRemoteUserTest
		s := remoteUserSite(t, c, db)
		createRemoteUser(t, db, "knownuser", true)
		// Known user authenticates.
		djangotest.AssertEqual(t, s.getRemoteUser(c, c.knownUser), "knownuser")
		// Should stay logged in if the REMOTE_USER header disappears.
		djangotest.AssertEqual(t, string(s.Get("/remote_user/").Body), "knownuser")
	})
}
