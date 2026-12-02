package signing_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/signing"
)

// setSignedCookie returns the cookie that SetSignedCookie sets for c and salt.
func setSignedCookie(t *testing.T, c *http.Cookie, salt string, opts ...signing.Option) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := signing.SetSignedCookie(rec, c, salt, opts...); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("SetSignedCookie set %d cookies", len(cookies))
	}
	return cookies[0]
}

// requestWith returns a request that carries the cookie name=value.
func requestWith(name, value string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: name, Value: value})
	return r
}

// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_can_set_and_read_signed_cookies
func TestCanSetAndReadSignedCookies(t *testing.T) {
	c := setSignedCookie(t, &http.Cookie{Name: "c", Value: "hello"}, "")
	djangotest.AssertEqual(t, c.Name, "c")
	djangotest.AssertEqual(t, strings.HasPrefix(c.Value, "hello:"), true)
	value, err := signing.GetSignedCookie(requestWith("c", c.Value), "c", "")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, "hello")
}

// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_can_use_salt
func TestCanUseSalt(t *testing.T) {
	c := setSignedCookie(t, &http.Cookie{Name: "a", Value: "hello"}, "one")
	r := requestWith("a", c.Value)
	value, err := signing.GetSignedCookie(r, "a", "one")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, "hello")
	_, err = signing.GetSignedCookie(r, "a", "two")
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
}

// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_detects_tampering
func TestDetectsTampering(t *testing.T) {
	c := setSignedCookie(t, &http.Cookie{Name: "c", Value: "hello"}, "")
	_, err := signing.GetSignedCookie(requestWith("c", c.Value[:len(c.Value)-2]+"$$"), "c", "")
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrBadSignature), true)
}

// No Go counterpart: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_default_argument_suppresses_exceptions
// passes default=None to get_signed_cookie. GetSignedCookie returns an error
// that the caller replaces with its default.

// Go: WithNow sets the clock that Django's freeze_time replaces, and the
// maximum age is a time.Duration.
//
// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_max_age_argument
func TestMaxAgeArgument(t *testing.T) {
	value := "hello"
	now := time.Unix(123456789, 0)
	clock := signing.WithNow(func() time.Time { return now })
	c := setSignedCookie(t, &http.Cookie{Name: "c", Value: value}, "", clock)
	r := requestWith("c", c.Value)
	got, err := signing.GetSignedCookie(r, "c", "", clock)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, value)

	now = time.Unix(123456800, 0)
	for _, maxAge := range []time.Duration{12 * time.Second, 11 * time.Second} {
		got, err := signing.GetSignedCookieMaxAge(r, "c", "", maxAge, clock)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, value)
	}
	_, err = signing.GetSignedCookieMaxAge(r, "c", "", 10*time.Second, clock)
	djangotest.AssertEqual(t, errors.Is(err, signing.ErrSignatureExpired), true)
}

// Go: http.Cookie.MaxAge holds seconds, so a duration converts first.
//
// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_set_signed_cookie_max_age_argument
func TestSetSignedCookieMaxAgeArgument(t *testing.T) {
	c := setSignedCookie(t, &http.Cookie{Name: "c", Value: "value", MaxAge: 100}, "")
	djangotest.AssertEqual(t, c.MaxAge, 100)
	d := setSignedCookie(t, &http.Cookie{Name: "d", Value: "value", MaxAge: int((2 * time.Hour).Seconds())}, "")
	djangotest.AssertEqual(t, d.MaxAge, 7200)
}

// Ported from Django: tests/signed_cookies_tests/tests.py::SignedCookieTest.test_signed_cookies_with_binary_key
func TestSignedCookiesWithBinaryKey(t *testing.T) {
	overrideSettings(t, conf.Settings{SecretKey: "\xe7"})
	c := setSignedCookie(t, &http.Cookie{Name: "c", Value: "hello"}, "")
	value, err := signing.GetSignedCookie(requestWith("c", c.Value), "c", "")
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, "hello")
}
