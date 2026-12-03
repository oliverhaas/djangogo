package views_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's tests/responses/test_cookie.py.
// Django reads response.cookies; the Go tests parse the Set-Cookie headers of
// a recorder. The SameSite tests are in package conf, because the SameSite of
// http.Cookie is typed and the settings carry the strings.

// setCookies returns the cookies of the Set-Cookie headers of rec by name.
func setCookies(t *testing.T, rec *httptest.ResponseRecorder) map[string]*http.Cookie {
	t.Helper()
	cookies := map[string]*http.Cookie{}
	for _, line := range rec.Header().Values("Set-Cookie") {
		c, err := http.ParseSetCookie(line)
		if err != nil {
			t.Fatalf("ParseSetCookie(%q): %v", line, err)
		}
		if _, ok := cookies[c.Name]; ok {
			t.Fatalf("two Set-Cookie headers for %q", c.Name)
		}
		cookies[c.Name] = c
	}
	return cookies
}

// mustSetCookie is views.SetCookie, which must not fail.
func mustSetCookie(t *testing.T, w http.ResponseWriter, c *http.Cookie) {
	t.Helper()
	if err := views.SetCookie(w, c); err != nil {
		t.Fatal(err)
	}
}

// mustDeleteCookie is views.DeleteCookie, which must not fail.
func mustDeleteCookie(t *testing.T, w http.ResponseWriter, c *http.Cookie) {
	t.Helper()
	if err := views.DeleteCookie(w, c); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_near_expiration
//
// Cookie will expire when a near expiration time is provided.
func TestSetCookieNearExpiration(t *testing.T) {
	rec := httptest.NewRecorder()
	// There's a timing weakness in this test; The expected result for max-age
	// requires that there be a very slight difference between the evaluated
	// expiration time and the time evaluated in set_cookie(). If this
	// difference doesn't exist, the cookie time will be 1 second larger. The
	// sleep guarantees that there will be a time difference.
	expires := time.Now().UTC().Add(10 * time.Second)
	time.Sleep(time.Millisecond)
	mustSetCookie(t, rec, &http.Cookie{Name: "datetime", Expires: expires})
	djangotest.AssertEqual(t, setCookies(t, rec)["datetime"].MaxAge, 10)
}

// Go: every time.Time has a location. The expiry of this test is in another
// zone than UTC.
//
// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_aware_expiration
//
// set_cookie() accepts an aware datetime as expiration time.
func TestSetCookieAwareExpiration(t *testing.T) {
	rec := httptest.NewRecorder()
	expires := time.Now().In(time.FixedZone("UTC+5", 5*3600)).Add(10 * time.Second)
	time.Sleep(time.Millisecond)
	mustSetCookie(t, rec, &http.Cookie{Name: "datetime", Expires: expires})
	djangotest.AssertEqual(t, setCookies(t, rec)["datetime"].MaxAge, 10)
}

// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_create_cookie_after_deleting_cookie
//
// Setting a cookie after deletion clears the expiry date.
func TestSetCookieCreateCookieAfterDeletingCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	mustSetCookie(t, rec, &http.Cookie{Name: "c", Value: "old-value"})
	djangotest.AssertEqual(t, setCookies(t, rec)["c"].RawExpires, "")
	mustDeleteCookie(t, rec, &http.Cookie{Name: "c"})
	djangotest.AssertEqual(t, setCookies(t, rec)["c"].RawExpires, "Thu, 01 Jan 1970 00:00:00 GMT")
	mustSetCookie(t, rec, &http.Cookie{Name: "c", Value: "new-value"})
	c := setCookies(t, rec)["c"]
	djangotest.AssertEqual(t, c.RawExpires, "")
	djangotest.AssertEqual(t, c.Value, "new-value")
}

// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_far_expiration
//
// Cookie will expire when a distant expiration time is provided.
func TestSetCookieFarExpiration(t *testing.T) {
	rec := httptest.NewRecorder()
	future := time.Date(time.Now().Year()+2, 1, 1, 4, 5, 6, 0, time.UTC)
	mustSetCookie(t, rec, &http.Cookie{Name: "datetime", Expires: future})
	got := setCookies(t, rec)["datetime"].RawExpires
	// The second of the expiry depends on the time that passes (#23450).
	if got != future.Format(http.TimeFormat) && got != future.Add(time.Second).Format(http.TimeFormat) {
		t.Errorf("Expires = %q, want %q", got, future.Format(http.TimeFormat))
	}
}

// Go: there is no freeze_time. The expiry is checked against the times
// before and after the call.
//
// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_max_age_expiration
//
// Cookie will expire if max_age is provided.
func TestSetCookieMaxAgeExpiration(t *testing.T) {
	rec := httptest.NewRecorder()
	before := time.Now()
	mustSetCookie(t, rec, &http.Cookie{Name: "max_age", MaxAge: 10})
	after := time.Now()
	c := setCookies(t, rec)["max_age"]
	djangotest.AssertEqual(t, c.MaxAge, 10)
	if c.Expires.Before(before.Add(10*time.Second).Truncate(time.Second)) || c.Expires.After(after.Add(10*time.Second)) {
		t.Errorf("Expires = %v, want 10 seconds after %v", c.Expires, before)
	}
}

// No Go counterpart: tests/responses/test_cookie.py::SetCookieTests.test_max_age_int
// sets a max_age of 10.6 seconds. The MaxAge of http.Cookie is a whole number
// of seconds.

// No Go counterpart: tests/responses/test_cookie.py::SetCookieTests.test_max_age_timedelta
// sets max_age to a timedelta. The MaxAge of http.Cookie is a number of
// seconds.

// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_max_age_with_expires
func TestSetCookieMaxAgeWithExpires(t *testing.T) {
	err := views.SetCookie(httptest.NewRecorder(), &http.Cookie{
		Name: "max_age", Expires: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), MaxAge: 3600,
	})
	if !errors.Is(err, views.ErrExpiresWithMaxAge) {
		t.Fatalf("error = %v, want ErrExpiresWithMaxAge", err)
	}
	djangotest.AssertEqual(t, err.Error(), "'expires' and 'max_age' can't be used together.")
}

// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_httponly_cookie
func TestSetCookieHTTPOnlyCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	mustSetCookie(t, rec, &http.Cookie{Name: "example", HttpOnly: true})
	if line := rec.Header().Get("Set-Cookie"); !strings.Contains(line, "; HttpOnly") {
		t.Errorf("Set-Cookie = %q, want HttpOnly in it", line)
	}
	djangotest.AssertEqual(t, setCookies(t, rec)["example"].HttpOnly, true)
}

// Go: a cookie value holds ASCII only. Django's SimpleCookie writes another
// character as an octal escape, which a cookie of net/http does not read
// back, and http.SetCookie drops the bytes. SetCookie returns an error and
// sets no cookie.
//
// Ported from Django: tests/responses/test_cookie.py::SetCookieTests.test_unicode_cookie
//
// HttpResponse.set_cookie() works with Unicode data.
func TestSetCookieUnicodeCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := views.SetCookie(rec, &http.Cookie{Name: "test", Value: "清風"}); err == nil {
		t.Fatal("SetCookie accepted a value outside ASCII")
	}
	djangotest.AssertEqual(t, rec.Header().Values("Set-Cookie"), []string(nil))
}

// No Django test exists: SetCookie fills in the path, keeps the other cookies
// of the response and leaves the cookie of the caller alone.
func TestSetCookieDefaults(t *testing.T) {
	rec := httptest.NewRecorder()
	in := &http.Cookie{Name: "a", Value: "1", MaxAge: 60}
	mustSetCookie(t, rec, in)
	mustSetCookie(t, rec, &http.Cookie{Name: "b", Value: "2", Path: "/sub/", Domain: "example.com", Secure: true})
	cookies := setCookies(t, rec)
	djangotest.AssertEqual(t, len(cookies), 2)
	djangotest.AssertEqual(t, cookies["a"].Path, "/")
	djangotest.AssertEqual(t, cookies["b"].Path, "/sub/")
	djangotest.AssertEqual(t, cookies["b"].Domain, "example.com")
	djangotest.AssertEqual(t, cookies["b"].Secure, true)
	djangotest.AssertEqual(t, cookies["b"].RawExpires, "")
	djangotest.AssertEqual(t, in.Path, "")
	djangotest.AssertEqual(t, in.Expires.IsZero(), true)

	// An expiry in the past is Max-Age=0.
	rec = httptest.NewRecorder()
	mustSetCookie(t, rec, &http.Cookie{Name: "old", Expires: time.Now().Add(-time.Hour)})
	djangotest.AssertEqual(t, setCookies(t, rec)["old"].MaxAge, -1)
}

// Ported from Django: tests/responses/test_cookie.py::DeleteCookieTests.test_default
func TestDeleteCookieDefault(t *testing.T) {
	rec := httptest.NewRecorder()
	mustDeleteCookie(t, rec, &http.Cookie{Name: "c"})
	cookie := setCookies(t, rec)["c"]
	djangotest.AssertEqual(t, cookie.RawExpires, "Thu, 01 Jan 1970 00:00:00 GMT")
	// Go: a MaxAge of -1 is Max-Age=0.
	djangotest.AssertEqual(t, cookie.MaxAge, -1)
	djangotest.AssertEqual(t, cookie.Path, "/")
	djangotest.AssertEqual(t, cookie.Secure, false)
	djangotest.AssertEqual(t, cookie.Domain, "")
	// Go: the zero SameSite writes no attribute.
	djangotest.AssertEqual(t, cookie.SameSite, http.SameSite(0))
}

// Ported from Django: tests/responses/test_cookie.py::DeleteCookieTests.test_delete_cookie_secure_prefix
//
// delete_cookie() sets the secure flag if the cookie name starts with __Host-
// or __Secure- (without that, browsers ignore cookies with those prefixes).
func TestDeleteCookieSecurePrefix(t *testing.T) {
	rec := httptest.NewRecorder()
	for _, prefix := range []string{"Secure", "Host"} {
		t.Run(prefix, func(t *testing.T) {
			cookieName := "__" + prefix + "-c"
			mustDeleteCookie(t, rec, &http.Cookie{Name: cookieName})
			djangotest.AssertEqual(t, setCookies(t, rec)[cookieName].Secure, true)
		})
	}
}

// Ported from Django: tests/responses/test_cookie.py::DeleteCookieTests.test_delete_cookie_secure_samesite_none
func TestDeleteCookieSecureSamesiteNone(t *testing.T) {
	// delete_cookie() sets the secure flag if samesite='none'.
	rec := httptest.NewRecorder()
	mustDeleteCookie(t, rec, &http.Cookie{Name: "c", SameSite: http.SameSiteNoneMode})
	djangotest.AssertEqual(t, setCookies(t, rec)["c"].Secure, true)
}

// Ported from Django: tests/responses/test_cookie.py::DeleteCookieTests.test_delete_cookie_samesite
func TestDeleteCookieSamesite(t *testing.T) {
	rec := httptest.NewRecorder()
	mustDeleteCookie(t, rec, &http.Cookie{Name: "c", SameSite: http.SameSiteLaxMode})
	djangotest.AssertEqual(t, setCookies(t, rec)["c"].SameSite, http.SameSiteLaxMode)
}
