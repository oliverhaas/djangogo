package httpcache_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
)

// emptyView answers with an empty 200 response, Django's
// "return HttpResponse()".
var emptyView = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

// serve serves a GET request for "/" with h and returns the response.
func serve(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

// Ported from Django: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_empty_decorator
func TestDjangoCacheControlEmptyDecorator(t *testing.T) {
	rec := serve(httpcache.CacheControl()(emptyView))
	djangotest.AssertEqual(t, rec.Header().Values("Cache-Control"), []string{""})
}

// Ported from Django: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_full_decorator
func TestDjangoCacheControlFullDecorator(t *testing.T) {
	rec := serve(httpcache.CacheControl("max_age=123", "private", "public", "custom=456")(emptyView))
	items := strings.Split(rec.Header().Get("Cache-Control"), ", ")
	slices.Sort(items)
	djangotest.AssertEqual(t, items, []string{"custom=456", "max-age=123", "private", "public"})
}

// Ported from Django: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_headers
func TestDjangoNeverCacheDecoratorHeaders(t *testing.T) {
	defer httpcache.SetNow(func() time.Time { return time.Unix(1167616461, 0) })()
	rec := serve(httpcache.NeverCache(emptyView))
	djangotest.AssertEqual(t, rec.Header().Get("Expires"), "Mon, 01 Jan 2007 01:54:21 GMT")
	djangotest.AssertEqual(t, rec.Header().Get("Cache-Control"), "max-age=0, no-cache, no-store, must-revalidate, private")
}

// Ported from Django: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_expires_not_overridden
func TestDjangoNeverCacheDecoratorExpiresNotOverridden(t *testing.T) {
	rec := serve(httpcache.NeverCache(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Expires", "tomorrow")
	})))
	djangotest.AssertEqual(t, rec.Header().Get("Expires"), "tomorrow")
}

// methodView is a view type with a view method, Django's MyClass.
type methodView struct{}

// AView answers an empty 200 response.
func (methodView) AView(http.ResponseWriter, *http.Request) {}

// Ported from Django: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_decorator_http_request_proxy
//
// Go: a method value is a view of the same type as a function, so
// CacheControl wraps it without Django's method_decorator, and there is no
// request proxy to pass.
func TestDjangoCacheControlDecoratorHTTPRequestProxy(t *testing.T) {
	rec := serve(httpcache.CacheControl("a=b")(http.HandlerFunc(methodView{}.AView)))
	djangotest.AssertEqual(t, rec.Header().Get("Cache-Control"), "a=b")
}

// Ported from Django: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_http_request_proxy
//
// Go: as for CacheControl, NeverCache wraps a method value as it is.
func TestDjangoNeverCacheDecoratorHTTPRequestProxy(t *testing.T) {
	rec := serve(httpcache.NeverCache(http.HandlerFunc(methodView{}.AView)))
	djangotest.AssertEqual(t, rec.Header().Get("Cache-Control") != "", true)
	djangotest.AssertEqual(t, rec.Header().Get("Expires") != "", true)
}

// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_decorator_http_request: CacheControl takes an http.Handler, so the compiler rejects a method that is decorated as a function; there is no runtime TypeError to raise
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_http_request: same reason
// No Go counterpart: tests/decorators/test_cache.py::CachePageDecoratorTest.test_cache_page: cache_page needs a cache backend, which is out of scope

// TestNeverCacheBeforeBody covers a view that writes its body: the headers
// are added before the header is sent, and a header the view set before is
// kept.
//
// No Django test exists: a Django view returns its response whole, so the
// decorator never sees a response whose header is sent.
func TestNeverCacheBeforeBody(t *testing.T) {
	rec := serve(httpcache.NeverCache(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public")
		_, _ = w.Write([]byte("body"))
		w.Header().Set("Cache-Control", "too late")
	})))
	djangotest.AssertEqual(t, rec.Result().Header.Get("Cache-Control"), "max-age=0, no-cache, no-store, must-revalidate, private")
	djangotest.AssertEqual(t, rec.Body.String(), "body")
}

// Ported from Django: tests/decorators/test_vary.py::VaryOnHeadersTests.test_vary_on_headers_decorator
func TestDjangoVaryOnHeadersDecorator(t *testing.T) {
	rec := serve(httpcache.VaryOnHeaders("Header", "Another-header")(emptyView))
	djangotest.AssertEqual(t, rec.Header().Get("Vary"), "Header, Another-header")
}

// Ported from Django: tests/decorators/test_vary.py::VaryOnCookieTests.test_vary_on_cookie_decorator
func TestDjangoVaryOnCookieDecorator(t *testing.T) {
	rec := serve(httpcache.VaryOnCookie(emptyView))
	djangotest.AssertEqual(t, rec.Header().Get("Vary"), "Cookie")
}

// Ported from Django: tests/decorators/test_http.py::ConditionDecoratorTest.test_condition_decorator
func TestDjangoConditionDecorator(t *testing.T) {
	etagFunc := func(*http.Request) string { return `"b4246ffc4f62314ca13147c9d4f76974"` }
	latestEntry := func(*http.Request) time.Time { return time.Date(2023, 1, 2, 23, 21, 47, 0, time.UTC) }
	rec := serve(httpcache.Condition(etagFunc, latestEntry)(emptyView))
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, rec.Header().Get("ETag"), `"b4246ffc4f62314ca13147c9d4f76974"`)
	djangotest.AssertEqual(t, rec.Header().Get("Last-Modified"), "Mon, 02 Jan 2023 23:21:47 GMT")
}

// Ported from Django: tests/decorators/test_http.py::ConditionalPageTests.test_conditional_page_decorator_successful
//
// Go: ConditionalGet serves as the conditional_page decorator.
func TestDjangoConditionalPageDecoratorSuccessful(t *testing.T) {
	rec := serve(httpcache.ConditionalGet()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public")
		_, _ = w.Write([]byte("test"))
	})))
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, rec.Header().Get("ETag") != "", true)
}

// Async views are out of scope: a Go handler is never a coroutine function,
// and a goroutine serves each request.
//
// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_decorator_http_request_async_view: async
// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_empty_decorator_async_view: async
// No Go counterpart: tests/decorators/test_cache.py::CacheControlDecoratorTest.test_cache_control_full_decorator_async_view: async
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_headers_async_view: async
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_expires_not_overridden_async_view: async
// No Go counterpart: tests/decorators/test_cache.py::NeverCacheDecoratorTest.test_never_cache_decorator_http_request_async_view: async
// No Go counterpart: tests/decorators/test_vary.py::VaryOnHeadersTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_vary.py::VaryOnHeadersTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_vary.py::VaryOnHeadersTests.test_vary_on_headers_decorator_async_view: async
// No Go counterpart: tests/decorators/test_vary.py::VaryOnCookieTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_vary.py::VaryOnCookieTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_vary.py::VaryOnCookieTests.test_vary_on_cookie_decorator_async_view: async
// No Go counterpart: tests/decorators/test_http.py::ConditionDecoratorTest.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_http.py::ConditionDecoratorTest.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_http.py::ConditionDecoratorTest.test_condition_decorator_async_view: async
// No Go counterpart: tests/decorators/test_http.py::ConditionalPageTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_http.py::ConditionalPageTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_http.py::ConditionalPageTests.test_conditional_page_decorator_successful_async_view: async
