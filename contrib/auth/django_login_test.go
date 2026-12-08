package auth_test

// Ports of TestLogin of tests/auth_tests/test_login.py.

import (
	"strconv"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// loginTest runs fn on each database with the user testuser of the
// setUpTestData of TestLogin and a new session.
func loginTest(t *testing.T, fn func(t *testing.T, db *orm.DB, user *auth.User, sess *sessions.Session)) {
	t.Helper()
	eachDB(t, func(t *testing.T, db *orm.DB) {
		user, err := auth.CreateUser(t.Context(), db, "testuser", "", "password", false, false, true)
		must(t, err)
		fn(t, db, user, sessions.NewDBStore(db).New())
	})
}

// Ported from Django: tests/auth_tests/test_login.py::TestLogin.test_user_login
func TestDjangoLoginUserLogin(t *testing.T) {
	loginTest(t, func(t *testing.T, db *orm.DB, user *auth.User, sess *sessions.Session) {
		must(t, auth.Login(sess, db, user))
		key, _ := sess.Get(auth.SessionKey)
		djangotest.AssertEqual(t, key, any(strconv.FormatInt(user.ID, 10)))
	})
}

// Ported from Django: tests/auth_tests/test_login.py::TestLogin.test_inactive_user
func TestDjangoLoginInactiveUser(t *testing.T) {
	loginTest(t, func(t *testing.T, db *orm.DB, user *auth.User, sess *sessions.Session) {
		user.IsActive = false
		_, err := orm.Query[auth.User](db).Filter("id", user.ID).Update(t.Context(), "is_active", false)
		must(t, err)

		must(t, auth.Login(sess, db, user))
		key, _ := sess.Get(auth.SessionKey)
		djangotest.AssertEqual(t, key, any(strconv.FormatInt(user.ID, 10)))
	})
}

// Ported from Django: tests/auth_tests/test_login.py::TestLogin.test_without_user_no_request_user
//
// Django 6.1 raises AttributeError for a login without a user; Login returns
// an error and leaves the session as it is.
func TestDjangoLoginWithoutUser(t *testing.T) {
	loginTest(t, func(t *testing.T, db *orm.DB, _ *auth.User, sess *sessions.Session) {
		if err := auth.Login(sess, db, nil); err == nil {
			t.Fatal("Login without a user returned no error")
		}
		_, ok := sess.Get(auth.SessionKey)
		djangotest.AssertEqual(t, ok, false)
	})
}

// No Go counterpart: tests/auth_tests/test_login.py::TestLogin.test_without_user_anonymous_request: it tests the deprecated fallback to request.user for a login without a user, which Django 6.1 removes
// No Go counterpart: tests/auth_tests/test_login.py::TestLogin.test_without_user_authenticated_request: it tests the deprecated fallback to request.user for a login without a user, which Django 6.1 removes
