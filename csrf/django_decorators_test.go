package csrf_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/csrf"
)

// decoratorRequest is CsrfTestMixin.get_request of Django's
// tests/decorators/test_csrf.py: a POST with the same token in the form and
// in the cookie, or with neither.
func decoratorRequest(withToken bool) request {
	if !withToken {
		return request{method: http.MethodPost}
	}
	return request{method: http.MethodPost, secret: str(maskedTestSecret1), postToken: maskedTestSecret1}
}

// doneView answers 200 and records in done whether a CSRF middleware or
// decorator accepted the request, Django's request.csrf_processing_done.
func doneView(done *bool) http.Handler {
	return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		*done = csrf.ProcessingDone(r)
	})
}

// assertDecoratedView sends the request of the mixin with and without a token
// to view, a handler wrapped in a decorator without a CSRF middleware around
// it. The request with the token is accepted; the one without gets
// wantWithout.
func assertDecoratedView(t *testing.T, decorate func(http.Handler) http.Handler, wantWithout int) {
	t.Helper()
	h := &harness{t: t, bare: true}
	var done bool
	view := decorate(doneView(&done))

	res := h.do(decoratorRequest(true), view)
	if res.rec.Code != http.StatusOK {
		t.Errorf("with a token: status = %d, want 200", res.rec.Code)
	}
	if !done {
		t.Error("with a token: the request was not marked as accepted")
	}

	res = h.do(decoratorRequest(false), view)
	if res.rec.Code != wantWithout {
		t.Errorf("without a token: status = %d, want %d", res.rec.Code, wantWithout)
	}
}

// Go: csrf_protect is Middleware around one handler. Go logs no rejection; the
// status stands for the log record.
//
// Ported from Django: tests/decorators/test_csrf.py::CsrfProtectTests.test_csrf_protect_decorator
func TestCSRFProtectDecorator(t *testing.T) {
	assertDecoratedView(t, csrf.Middleware, http.StatusForbidden)
}

// Ported from Django: tests/decorators/test_csrf.py::RequiresCsrfTokenTests.test_requires_csrf_token_decorator
func TestRequiresCSRFTokenDecorator(t *testing.T) {
	assertDecoratedView(t, csrf.RequiresToken, http.StatusOK)
}

// Ported from Django: tests/decorators/test_csrf.py::EnsureCsrfCookieTests.test_ensure_csrf_cookie_decorator
func TestEnsureCSRFCookieDecorator(t *testing.T) {
	assertDecoratedView(t, csrf.EnsureCookie, http.StatusOK)
}

// Go: the mark of csrf_exempt is read with IsExempt.
//
// Ported from Django: tests/decorators/test_csrf.py::CsrfExemptTests.test_csrf_exempt_decorator
func TestCSRFExemptDecorator(t *testing.T) {
	view := csrf.Exempt(postFormView)
	if !csrf.IsExempt(view) {
		t.Error("IsExempt = false, want true")
	}
	res := (&harness{t: t, bare: true}).do(get(), view)
	assertAccepted(t, res)
}

// No Django test exists: under a middleware that did not accept the request,
// because its handler is exempt, csrf_protect checks it.
func TestCSRFProtectInsideExemptHandler(t *testing.T) {
	inner := csrf.Middleware(postFormView)
	outer := csrf.Exempt(inner)
	h := &harness{t: t, opts: csrf.Options{Resolve: func(*http.Request) http.Handler { return outer }}}
	res := h.do(decoratorRequest(false), outer)
	if res.rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", res.rec.Code)
	}
}

// No Django test exists: a request that the middleware accepted is not checked
// again by csrf_protect, which also sends no second cookie.
func TestCSRFProtectUnderMiddleware(t *testing.T) {
	res := cookieMode(t).do(postWithToken(), csrf.Middleware(tokenView))
	assertAccepted(t, res)
	if n := countCookies(res, csrf.DefaultCookieName); n != 1 {
		t.Errorf("%d CSRF cookies were set, want 1", n)
	}
}

// countCookies returns how many cookies named name the response sets.
func countCookies(res *result, name string) int {
	n := 0
	for _, c := range res.rec.Result().Cookies() {
		if c.Name == name {
			n++
		}
	}
	return n
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTestMixin.test_get_token_for_requires_csrf_token_view
//
// get_token() works for a view decorated solely with requires_csrf_token.
func TestGetTokenForRequiresCSRFTokenView(t *testing.T) {
	eachMode(t, func(t *testing.T, h *harness) {
		if h.useSessions {
			t.Skip("Go: RequiresToken without a CSRF middleware around it uses Django's default options, which keep the secret in a cookie")
		}
		h.bare = true
		res := h.do(withSecret(http.MethodGet), csrf.RequiresToken(tokenView))
		checkTokenPresent(t, res, testSecret)
	})
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTestMixin.test_ensures_csrf_cookie_no_logging
//
// ensure_csrf_cookie() doesn't log warnings (#19436).
func TestEnsuresCSRFCookieNoLogging(t *testing.T) {
	h := &harness{t: t, bare: true}
	for _, q := range []request{get(), {method: http.MethodPost}} {
		res := h.do(q, csrf.EnsureCookie(postFormView))
		if res.rec.Code != http.StatusOK || res.rec.Body.String() != "OK" {
			t.Errorf("%s: status = %d, body = %q, want 200 OK", q.method, res.rec.Code, res.rec.Body.String())
		}
		if len(res.logs) != 0 {
			t.Errorf("%s: logged %d records, want none", q.method, len(res.logs))
		}
	}
}

// assertEnsuredCookie checks that the response sends a new secret and varies
// on the cookie.
func assertEnsuredCookie(t *testing.T, res *result) {
	t.Helper()
	if !res.sent || len(res.secret) != csrf.SecretLength {
		t.Errorf("secret = %q (sent = %v), want a new one", res.secret, res.sent)
	}
	if vary := res.rec.Header().Get("Vary"); !strings.Contains(vary, "Cookie") {
		t.Errorf("Vary = %q, want Cookie in it", vary)
	}
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTests.test_ensures_csrf_cookie_no_middleware
//
// The ensure_csrf_cookie() decorator works without middleware.
func TestEnsuresCSRFCookieNoMiddleware(t *testing.T) {
	res := (&harness{t: t, bare: true}).do(get(), csrf.EnsureCookie(postFormView))
	assertEnsuredCookie(t, res)
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTests.test_ensures_csrf_cookie_with_middleware
//
// The ensure_csrf_cookie() decorator works with the CsrfViewMiddleware
// enabled.
func TestEnsuresCSRFCookieWithMiddleware(t *testing.T) {
	res := cookieMode(t).do(get(), csrf.EnsureCookie(postFormView))
	assertEnsuredCookie(t, res)
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareUseSessionsTests.test_ensures_csrf_cookie_with_middleware
//
// The ensure_csrf_cookie() decorator works with the CsrfViewMiddleware
// enabled.
func TestSessionsEnsuresCSRFCookieWithMiddleware(t *testing.T) {
	res := sessionMode(t).do(get(), csrf.EnsureCookie(postFormView))
	if !res.sent || len(res.secret) != csrf.SecretLength {
		t.Errorf("secret in the session = %q (saved = %v), want a new one", res.secret, res.sent)
	}
}

// Ported from Django: tests/csrf_tests/tests.py::CsrfViewMiddlewareTests.test_set_cookie_called_only_once
//
// set_cookie() is called only once when the view is decorated with both
// ensure_csrf_cookie and csrf_protect.
func TestSetCookieCalledOnlyOnce(t *testing.T) {
	view := csrf.Middleware(csrf.EnsureCookie(postFormView))
	res := (&harness{t: t, bare: true}).do(postWithToken(), view)
	if body := res.rec.Body.String(); body != "OK" {
		t.Errorf("body = %q, want OK", body)
	}
	if res.secret != testSecret {
		t.Errorf("secret = %q, want %q", res.secret, testSecret)
	}
	if n := countCookies(res, csrf.DefaultCookieName); n != 1 {
		t.Errorf("%d CSRF cookies were set, want 1", n)
	}
}

// Go: a token of the wrong length does not match, where Django's
// _does_token_match fails an assertion.
//
// Ported from Django: tests/csrf_tests/tests.py::CsrfFunctionTests.test_does_token_match_wrong_token_length
func TestDoesTokenMatchWrongTokenLength(t *testing.T) {
	if csrf.TokenMatches(strings.Repeat("a", 16), testSecret) {
		t.Error("a token of 16 characters matches")
	}
}

// Async views are out of scope: a Go handler is never a coroutine function,
// and a goroutine serves each request.
//
// No Go counterpart: tests/decorators/test_csrf.py::CsrfProtectTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_csrf.py::CsrfProtectTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_csrf.py::CsrfProtectTests.test_csrf_protect_decorator_async_view: async
// No Go counterpart: tests/decorators/test_csrf.py::RequiresCsrfTokenTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_csrf.py::RequiresCsrfTokenTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_csrf.py::RequiresCsrfTokenTests.test_requires_csrf_token_decorator_async_view: async
// No Go counterpart: tests/decorators/test_csrf.py::EnsureCsrfCookieTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_csrf.py::EnsureCsrfCookieTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_csrf.py::EnsureCsrfCookieTests.test_ensure_csrf_cookie_decorator_async_view: async
// No Go counterpart: tests/decorators/test_csrf.py::CsrfExemptTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_csrf.py::CsrfExemptTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_csrf.py::CsrfExemptTests.test_csrf_exempt_decorator_async_view: async
