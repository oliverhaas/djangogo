package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// signalRecords holds what the auth signals sent during a test (the lists of
// Django's SignalTestCase).
type signalRecords struct {
	loggedIn    []auth.BaseUser
	loggedOut   []auth.BaseUser
	loginFailed []auth.LoginFailedEvent
}

// recordSignals connects receivers that record the auth signals until the
// end of the test (SignalTestCase.setUp).
func recordSignals(t *testing.T) *signalRecords {
	t.Helper()
	rec := &signalRecords{}
	t.Cleanup(auth.UserLoggedIn.Connect(func(_ context.Context, ev auth.LoggedInEvent) error {
		rec.loggedIn = append(rec.loggedIn, ev.User)
		return nil
	}))
	t.Cleanup(auth.UserLoggedOut.Connect(func(_ context.Context, ev auth.LoggedOutEvent) error {
		rec.loggedOut = append(rec.loggedOut, ev.User)
		return nil
	}))
	t.Cleanup(auth.UserLoginFailed.Connect(func(_ context.Context, ev auth.LoginFailedEvent) error {
		rec.loginFailed = append(rec.loginFailed, ev)
		return nil
	}))
	return rec
}

// Ported from Django: tests/auth_tests/test_signals.py::SignalTestCase.test_login
//
// Django also checks that the receiver gets a request argument. The client
// authenticates without a request, so the event holds a nil Request, which
// TestFailedLoginWithoutRequest checks.
func TestSignalLogin(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		rec := recordSignals(t)
		// Only a successful login will trigger the success signal.
		s.Login("testclient", "bad")
		djangotest.AssertEqual(t, len(rec.loggedIn), 0)
		djangotest.AssertEqual(t, len(rec.loginFailed), 1)
		djangotest.AssertEqual(t, rec.loginFailed[0].Credentials["username"], "testclient")
		// verify the password is cleansed
		if !strings.Contains(rec.loginFailed[0].Credentials["password"], "***") {
			t.Errorf("password = %q, want it cleansed", rec.loginFailed[0].Credentials["password"])
		}

		// Like this:
		s.Login("testclient", "password")
		djangotest.AssertEqual(t, len(rec.loggedIn), 1)
		djangotest.AssertEqual(t, auth.GetUsername(rec.loggedIn[0]), "testclient")

		// Ensure there were no more failures.
		djangotest.AssertEqual(t, len(rec.loginFailed), 1)
	})
}

// Ported from Django: tests/auth_tests/test_signals.py::SignalTestCase.test_logout_anonymous
func TestSignalLogoutAnonymous(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		rec := recordSignals(t)
		// The log_out function will still trigger the signal for anonymous
		// users.
		s.Post("/logout/next_page/", nil)
		djangotest.AssertEqual(t, len(rec.loggedOut), 1)
		djangotest.AssertEqual(t, rec.loggedOut[0], auth.BaseUser(nil))
	})
}

// Ported from Django: tests/auth_tests/test_signals.py::SignalTestCase.test_logout
func TestSignalLogout(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		rec := recordSignals(t)
		s.Login("testclient", "password")
		s.Post("/logout/next_page/", nil)
		djangotest.AssertEqual(t, len(rec.loggedOut), 1)
		djangotest.AssertEqual(t, auth.GetUsername(rec.loggedOut[0]), "testclient")
	})
}

// Ported from Django: tests/auth_tests/test_signals.py::SignalTestCase.test_update_last_login
//
// Only last_login is updated by the receiver UpdateLastLogin.
func TestSignalUpdateLastLogin(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		recordSignals(t)
		user := s.u3
		oldLastLogin := user.LastLogin

		user.Username = "This username shouldn't get saved"
		r := httptest.NewRequest(http.MethodGet, "/login", http.NoBody)
		must(t, auth.UserLoggedIn.Send(r.Context(), auth.LoggedInEvent{Request: r, DB: db, User: user}))
		fetched := reload(t, db, user.ID)
		djangotest.AssertEqual(t, fetched.Username, "staff")
		if fetched.LastLogin == nil || (oldLastLogin != nil && fetched.LastLogin.Equal(*oldLastLogin)) {
			t.Errorf("last_login = %v, want a new time (was %v)", fetched.LastLogin, oldLastLogin)
		}
	})
}

// Ported from Django: tests/auth_tests/test_signals.py::SignalTestCase.test_failed_login_without_request
func TestFailedLoginWithoutRequest(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		newViewsSite(t, db)
		rec := recordSignals(t)
		_, err := auth.Authenticate(t.Context(), db, "testclient", "bad")
		djangotest.AssertErrorIs(t, err, auth.ErrInvalidCredentials)
		djangotest.AssertEqual(t, rec.loginFailed[0].Request, (*http.Request)(nil))
	})
}

// No Go counterpart: tests/auth_tests/test_signals.py::SignalTestCase.test_login_with_custom_user_without_last_login_field.
// Every user model embeds AbstractBaseUser, which has the field last_login,
// so UserLoggedIn always has the receiver under UpdateLastLoginUID.
// TestDisconnectUpdateLastLogin checks the way to turn it off.

// No Django test exists: disconnecting the receiver under
// UpdateLastLoginUID keeps last_login unchanged on login, as Django's
// user_logged_in.disconnect(update_last_login).
func TestDisconnectUpdateLastLogin(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		djangotest.AssertEqual(t, auth.UserLoggedIn.DisconnectUID(auth.UpdateLastLoginUID), true)
		t.Cleanup(func() {
			auth.UserLoggedIn.ConnectUID(auth.UpdateLastLoginUID, func(ctx context.Context, ev auth.LoggedInEvent) error {
				return auth.UpdateLastLogin(ctx, ev.DB, ev.User)
			})
		})
		s.Login("testclient", "password")
		djangotest.AssertEqual(t, reload(t, db, s.u1.ID).LastLogin, nil)

		auth.UserLoggedIn.ConnectUID(auth.UpdateLastLoginUID, func(ctx context.Context, ev auth.LoggedInEvent) error {
			return auth.UpdateLastLogin(ctx, ev.DB, ev.User)
		})
		s.Login("testclient", "password")
		if reload(t, db, s.u1.ID).LastLogin == nil {
			t.Error("last_login is nil after the receiver was connected again")
		}
	})
}

// No Django test exists: LoginView authenticates with its request, which
// UserLoginFailed passes on, as Django's AuthenticationForm does (see
// tests/auth_tests/test_forms.py::AuthenticationFormTest.test_login_failed).
func TestLoginViewLoginFailedRequest(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		s := newViewsSite(t, db)
		rec := recordSignals(t)
		s.Post("/login/", url.Values{"username": {"testclient"}, "password": {"incorrect"}})
		djangotest.AssertEqual(t, len(rec.loginFailed), 1)
		r := rec.loginFailed[0].Request
		if r == nil {
			t.Fatal("the event holds no request")
		}
		djangotest.AssertEqual(t, r.URL.Path, "/login/")
	})
}
