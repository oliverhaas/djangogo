package csrf_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/urls"
)

// Ported from Django: tests/csrf_tests/test_context_processor.py::TestContextProcessor.test_force_token_to_string
//
// Go: the secret reaches the request through the middleware, which keeps it
// in the request context where Django sets request.META["CSRF_COOKIE"].
func TestContextProcessorForceTokenToString(t *testing.T) {
	h := cookieMode(t)
	secret := strings.Repeat("a", 32)
	var token string
	h.do(request{secret: str(secret)}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = fmt.Sprint(csrf.ContextProcessor(r)["csrf_token"])
		_, _ = io.WriteString(w, "OK")
	}))
	assertMaskedSecretCorrect(t, token, secret)
}

// refererBehindProxy is Django's _test_https_good_referer_behind_proxy. Go has
// no SERVER_PORT, so the server port 8080 is the port in the Host header.
func refererBehindProxy(t *testing.T, h *harness) {
	t.Helper()
	h.opts.CookieDomain = ".example.com"
	h.opts.UseXForwardedPort = true
	q := securePost()
	q.host, q.referer = "10.0.0.2:8080", str("https://www.example.com/somepage")
	q.headers = map[string]string{
		"X-Forwarded-Host": "www.example.com",
		"X-Forwarded-Port": "443",
	}
	assertAccepted(t, h.do(q, postFormView))
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTests.test_https_good_referer_behind_proxy
func TestHTTPSGoodRefererBehindProxy(t *testing.T) {
	refererBehindProxy(t, cookieMode(t))
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareUseSessionsTests.test_https_good_referer_behind_proxy
func TestSessionsHTTPSGoodRefererBehindProxy(t *testing.T) {
	refererBehindProxy(t, sessionMode(t))
}

// No Django test exists: without UseXForwardedPort the port of the Host
// header counts, and the Referer of the proxied request does not match.
func TestHTTPSRefererBehindProxyWithoutForwardedPort(t *testing.T) {
	h := cookieMode(t)
	h.opts.CookieDomain = ".example.com"
	q := securePost()
	q.host, q.referer = "10.0.0.2:8080", str("https://www.example.com/somepage")
	q.headers = map[string]string{"X-Forwarded-Port": "443"}
	assertForbiddenReason(t, h.do(q, postFormView),
		"Referer checking failed - https://www.example.com/somepage does not match any trusted origins.")
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfInErrorHandlingViewsTests.test_csrf_token_on_404_stays_constant
//
// Go: the 404 handler of the router writes the token with status 599, as
// csrf_token_error_handler does. The second request sends back the cookie of
// the first one, as Django's test client does.
func TestCSRFTokenOn404StaysConstant(t *testing.T) {
	router := urls.NewRouter()
	router.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := csrf.GetToken(r)
		w.WriteHeader(599)
		_, _ = io.WriteString(w, token)
	})
	handler := csrf.Middleware(router)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/does%20not%20exist/", nil))
	if rec.Code != 599 {
		t.Fatalf("status = %d, want 599", rec.Code)
	}
	token1 := rec.Body.String()
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == csrf.DefaultCookieName {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("the first response set no CSRF cookie")
	}

	req := httptest.NewRequest(http.MethodGet, "/does%20not%20exist/", nil)
	req.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 599 {
		t.Fatalf("status = %d, want 599", rec.Code)
	}
	secret2 := csrf.UnmaskToken(rec.Body.String())
	assertMaskedSecretCorrect(t, token1, secret2)
}
