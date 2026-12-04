package middleware_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports of the sync tests of Django's
// tests/decorators/test_clickjacking.py and test_gzip.py. A decorated view is
// the decorator around emptyView.

// Ported from Django: tests/decorators/test_clickjacking.py::XFrameOptionsDenyTests.test_decorator_sets_x_frame_options_to_deny
func TestDecoratorSetsXFrameOptionsToDeny(t *testing.T) {
	djangotest.AssertSequenceEqual(t, xframeHeaders(t, middleware.XFrameOptionsDeny(emptyView)), []string{"DENY"})
}

// Ported from Django: tests/decorators/test_clickjacking.py::XFrameOptionsSameoriginTests.test_decorator_sets_x_frame_options_to_sameorigin
func TestDecoratorSetsXFrameOptionsToSameorigin(t *testing.T) {
	djangotest.AssertSequenceEqual(t, xframeHeaders(t, middleware.XFrameOptionsSameOrigin(emptyView)), []string{"SAMEORIGIN"})
}

// Go: the mark of xframe_options_exempt lives in the request, so the decorator
// alone sends no header, and XFrameOptions reads the mark.
//
// Ported from Django: tests/decorators/test_clickjacking.py::XFrameOptionsExemptTests.test_decorator_stops_x_frame_options_being_set
//
// @xframe_options_exempt instructs the XFrameOptionsMiddleware to NOT set the
// header.
func TestDecoratorStopsXFrameOptionsBeingSet(t *testing.T) {
	view := middleware.XFrameOptionsExempt(emptyView)
	if got := xframeHeaders(t, view); got != nil {
		t.Errorf("X-Frame-Options = %q, want none", got)
	}
	// The real purpose of the exempt decorator is to suppress the
	// middleware's functionality.
	if got := xframeHeaders(t, middleware.XFrameOptions("DENY")(view)); got != nil {
		t.Errorf("X-Frame-Options under the middleware = %q, want none", got)
	}
}

// No Django test exists: the value of the decorator wins over that of the
// middleware, which keeps a header that is set already.
func TestXFrameOptionsDecoratorUnderMiddleware(t *testing.T) {
	view := middleware.XFrameOptions("DENY")(middleware.XFrameOptionsSameOrigin(emptyView))
	djangotest.AssertSequenceEqual(t, xframeHeaders(t, view), []string{"SAMEORIGIN"})
}

// No Django test exists: a view that sets the header keeps its value.
func TestXFrameOptionsDecoratorKeepsHeader(t *testing.T) {
	view := middleware.XFrameOptionsDeny(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	}))
	djangotest.AssertSequenceEqual(t, xframeHeaders(t, view), []string{"SAMEORIGIN"})
}

// Async views are out of scope: a Go handler is never a coroutine function,
// and a goroutine serves each request.
//
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsDenyTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsDenyTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsDenyTests.test_decorator_sets_x_frame_options_to_deny_async_view: async
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsSameoriginTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsSameoriginTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsSameoriginTests.test_decorator_sets_x_frame_options_to_sameorigin_async_view: async
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsExemptTests.test_wrapped_sync_function_is_not_coroutine_function: see above
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsExemptTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_clickjacking.py::XFrameOptionsExemptTests.test_exempt_decorator_async_view: async

// Go: gzip_page is GZip around one handler.
//
// Ported from Django: tests/decorators/test_gzip.py::GzipPageTests.test_gzip_page_decorator
func TestGzipPageDecorator(t *testing.T) {
	content := strings.Repeat("Content ", 100)
	view := middleware.GZip()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, content)
	}))
	resp := djangotest.NewClient(t, view).Get("/", djangotest.Header("Accept-Encoding", "gzip"))
	djangotest.AssertStatus(t, resp, http.StatusOK)
	djangotest.AssertEqual(t, resp.Header.Get("Content-Encoding"), "gzip")
}

// Async views are out of scope: a Go handler is never a coroutine function,
// and a goroutine serves each request.
//
// No Go counterpart: tests/decorators/test_gzip.py::GzipPageTests.test_wrapped_sync_function_is_not_coroutine_function: async
// No Go counterpart: tests/decorators/test_gzip.py::GzipPageTests.test_wrapped_async_function_is_coroutine_function: async
// No Go counterpart: tests/decorators/test_gzip.py::GzipPageTests.test_gzip_page_decorator_async_view: async
