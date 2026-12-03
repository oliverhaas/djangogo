package httpcache_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
)

// cgTest is the state of Django's ConditionalGetMiddlewareTest: the request
// and the headers the view adds to its response.
type cgTest struct {
	req         *http.Request
	respHeaders http.Header
}

// newCGTest is ConditionalGetMiddlewareTest.setUp.
func newCGTest() *cgTest {
	return &cgTest{req: httptest.NewRequest(http.MethodGet, "/", nil), respHeaders: http.Header{}}
}

// getResponse is ConditionalGetMiddlewareTest.get_response: the view of
// middleware/cond_get_urls.py with the headers of respHeaders.
func (c *cgTest) getResponse(w http.ResponseWriter, _ *http.Request) {
	for name, values := range c.respHeaders {
		w.Header()[name] = values
	}
	_, _ = w.Write([]byte("root is here"))
}

// run serves c.req with the middleware around view, or around getResponse
// when view is nil.
func (c *cgTest) run(view http.HandlerFunc) *httptest.ResponseRecorder {
	if view == nil {
		view = c.getResponse
	}
	rec := httptest.NewRecorder()
	httpcache.ConditionalGet()(view).ServeHTTP(rec, c.req)
	return rec
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_middleware_calculates_etag
func TestDjangoConditionalGetMiddlewareCalculatesETag(t *testing.T) {
	resp := newCGTest().run(nil)
	djangotest.AssertEqual(t, resp.Code, http.StatusOK)
	djangotest.AssertEqual(t, resp.Header().Get("ETag") != "", true)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_middleware_wont_overwrite_etag
func TestDjangoConditionalGetMiddlewareWontOverwriteETag(t *testing.T) {
	c := newCGTest()
	c.respHeaders.Set("ETag", "eggs")
	resp := c.run(nil)
	djangotest.AssertEqual(t, resp.Code, http.StatusOK)
	djangotest.AssertEqual(t, resp.Header().Get("ETag"), "eggs")
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_etag_streaming_response
//
// Go: a view that flushes streams its response.
func TestDjangoConditionalGetMiddlewareNoETagStreamingResponse(t *testing.T) {
	resp := newCGTest().run(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("content"))
		_ = http.NewResponseController(w).Flush()
	})
	djangotest.AssertEqual(t, resp.Header().Values("ETag"), []string(nil))
	djangotest.AssertEqual(t, resp.Body.String(), "content")
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_etag_response_empty_content
func TestDjangoConditionalGetMiddlewareNoETagResponseEmptyContent(t *testing.T) {
	resp := newCGTest().run(func(http.ResponseWriter, *http.Request) {})
	djangotest.AssertEqual(t, resp.Header().Values("ETag"), []string(nil))
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_etag_no_store_cache
func TestDjangoConditionalGetMiddlewareNoETagNoStoreCache(t *testing.T) {
	c := newCGTest()
	c.respHeaders.Set("Cache-Control", "No-Cache, No-Store, Max-age=0")
	djangotest.AssertEqual(t, c.run(nil).Header().Values("ETag"), []string(nil))
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_etag_extended_cache_control
func TestDjangoConditionalGetMiddlewareETagExtendedCacheControl(t *testing.T) {
	c := newCGTest()
	c.respHeaders.Set("Cache-Control", `my-directive="my-no-store"`)
	djangotest.AssertEqual(t, c.run(nil).Header().Get("ETag") != "", true)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_none_match_and_no_etag
func TestDjangoConditionalGetMiddlewareIfNoneMatchAndNoETag(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", "spam")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_if_none_match_and_etag
func TestDjangoConditionalGetMiddlewareNoIfNoneMatchAndETag(t *testing.T) {
	c := newCGTest()
	c.respHeaders.Set("ETag", "eggs")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_none_match_and_same_etag
func TestDjangoConditionalGetMiddlewareIfNoneMatchAndSameETag(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", `"spam"`)
	c.respHeaders.Set("ETag", `"spam"`)
	resp := c.run(nil)
	djangotest.AssertEqual(t, resp.Code, http.StatusNotModified)
	djangotest.AssertEqual(t, resp.Body.String(), "")
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_none_match_and_different_etag
func TestDjangoConditionalGetMiddlewareIfNoneMatchAndDifferentETag(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", "spam")
	c.respHeaders.Set("ETag", "eggs")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_none_match_and_redirect
func TestDjangoConditionalGetMiddlewareIfNoneMatchAndRedirect(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", "spam")
	resp := c.run(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", "spam")
		w.Header().Set("Location", "/")
		w.WriteHeader(http.StatusMovedPermanently)
		_, _ = w.Write([]byte("root is here"))
	})
	djangotest.AssertEqual(t, resp.Code, http.StatusMovedPermanently)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_none_match_and_client_error
func TestDjangoConditionalGetMiddlewareIfNoneMatchAndClientError(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", "spam")
	resp := c.run(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", "spam")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("root is here"))
	})
	djangotest.AssertEqual(t, resp.Code, http.StatusBadRequest)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_no_last_modified
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndNoLastModified(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_if_modified_since_and_last_modified
func TestDjangoConditionalGetMiddlewareNoIfModifiedSinceAndLastModified(t *testing.T) {
	c := newCGTest()
	c.respHeaders.Set("Last-Modified", "Sat, 12 Feb 2011 17:38:44 GMT")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_same_last_modified
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndSameLastModified(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	c.respHeaders.Set("Last-Modified", "Sat, 12 Feb 2011 17:38:44 GMT")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusNotModified)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_last_modified_in_the_past
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndLastModifiedInThePast(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	c.respHeaders.Set("Last-Modified", "Sat, 12 Feb 2011 17:35:44 GMT")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusNotModified)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_last_modified_in_the_future
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndLastModifiedInTheFuture(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	c.respHeaders.Set("Last-Modified", "Sat, 12 Feb 2011 17:41:44 GMT")
	djangotest.AssertEqual(t, c.run(nil).Code, http.StatusOK)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_redirect
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndRedirect(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	resp := c.run(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Last-Modified", "Sat, 12 Feb 2011 17:35:44 GMT")
		w.Header().Set("Location", "/")
		w.WriteHeader(http.StatusMovedPermanently)
	})
	djangotest.AssertEqual(t, resp.Code, http.StatusMovedPermanently)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_if_modified_since_and_client_error
func TestDjangoConditionalGetMiddlewareIfModifiedSinceAndClientError(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-Modified-Since", "Sat, 12 Feb 2011 17:38:44 GMT")
	resp := c.run(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Last-Modified", "Sat, 12 Feb 2011 17:35:44 GMT")
		w.WriteHeader(http.StatusBadRequest)
	})
	djangotest.AssertEqual(t, resp.Code, http.StatusBadRequest)
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_not_modified_headers
func TestDjangoConditionalGetMiddlewareNotModifiedHeaders(t *testing.T) {
	// The 304 Not Modified response should include only the headers required
	// by RFC 9110 Section 15.4.5, Last-Modified, and the cookies.
	getResponse := func(w http.ResponseWriter, _ *http.Request) {
		h := w.Header()
		h.Set("Date", "Sat, 12 Feb 2011 17:35:44 GMT")
		h.Set("Last-Modified", "Sat, 12 Feb 2011 17:35:44 GMT")
		h.Set("Expires", "Sun, 13 Feb 2011 17:35:44 GMT")
		h.Set("Vary", "Cookie")
		h.Set("Cache-Control", "public")
		h.Set("Content-Location", "/alt")
		h.Set("Content-Language", "en") // shouldn't be preserved
		h.Set("ETag", `"spam"`)
		http.SetCookie(w, &http.Cookie{Name: "key", Value: "value", Path: "/"})
		_, _ = w.Write([]byte("root is here"))
	}
	c := newCGTest()
	c.req.Header.Set("If-None-Match", `"spam"`)
	newResponse := c.run(getResponse)
	djangotest.AssertEqual(t, newResponse.Code, http.StatusNotModified)

	base := httptest.NewRecorder()
	getResponse(base, c.req)
	for _, header := range []string{
		"Cache-Control", "Content-Location", "Date", "ETag", "Expires", "Last-Modified", "Vary", "Set-Cookie",
	} {
		djangotest.AssertEqual(t, newResponse.Result().Header.Values(header), base.Result().Header.Values(header))
	}
	djangotest.AssertEqual(t, newResponse.Result().Header.Values("Content-Language"), []string(nil))
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_unsafe
func TestDjangoConditionalGetMiddlewareNoUnsafe(t *testing.T) {
	// ConditionalGetMiddleware shouldn't return a conditional response on an
	// unsafe request. A response has already been generated by the time
	// ConditionalGetMiddleware is called, so it's too late to return a 412
	// Precondition Failed.
	etag := newCGTest().run(nil).Header().Get("ETag")
	c := newCGTest()
	c.req = httptest.NewRequest(http.MethodPut, "/", nil)
	c.req.Header.Set("If-Match", etag)
	resp := c.run(func(http.ResponseWriter, *http.Request) {})
	djangotest.AssertEqual(t, resp.Code, http.StatusOK) // should never be a 412
}

// Ported from Django: tests/middleware/tests.py::ConditionalGetMiddlewareTest.test_no_head
func TestDjangoConditionalGetMiddlewareNoHead(t *testing.T) {
	// ConditionalGetMiddleware shouldn't compute and return an ETag on a
	// HEAD request since it can't do so accurately without access to the
	// response body of the corresponding GET.
	c := newCGTest()
	c.req = httptest.NewRequest(http.MethodHead, "/", nil)
	resp := c.run(func(http.ResponseWriter, *http.Request) {})
	djangotest.AssertEqual(t, resp.Header().Values("ETag"), []string(nil))
}

// TestConditionalGetMiddlewareStreamingNotModified covers a streamed response
// with an ETag the view set before it flushed: the decision is made at the
// first flush, and the 304 response drops the rest of the body.
//
// No Django test exists: Django's tests stream no response with an ETag.
func TestConditionalGetMiddlewareStreamingNotModified(t *testing.T) {
	c := newCGTest()
	c.req.Header.Set("If-None-Match", `"spam"`)
	resp := c.run(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"spam"`)
		_, _ = w.Write([]byte("first"))
		_ = http.NewResponseController(w).Flush()
		_, _ = w.Write([]byte("second"))
	})
	djangotest.AssertEqual(t, resp.Code, http.StatusNotModified)
	djangotest.AssertEqual(t, resp.Body.String(), "")
}

// TestConditionalGetMiddlewareKeepsOuterHeaders covers the headers a
// middleware around ConditionalGet set before it: the 304 and the 412
// responses keep them.
//
// No Django test exists: in Django an outer middleware adds its headers
// after ConditionalGetMiddlewareTest replaced the response.
func TestConditionalGetMiddlewareKeepsOuterHeaders(t *testing.T) {
	for _, c := range []struct {
		header string
		value  string
		status int
	}{
		{"If-None-Match", `"spam"`, http.StatusNotModified},
		{"If-Match", `"eggs"`, http.StatusPreconditionFailed},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(c.header, c.value)
		rec := httptest.NewRecorder()
		rec.Header().Set("X-Frame-Options", "DENY")
		httpcache.ConditionalGet()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("ETag", `"spam"`)
			w.Header().Set("Content-Language", "en")
			_, _ = w.Write([]byte("root is here"))
		})).ServeHTTP(rec, req)
		djangotest.AssertEqual(t, rec.Code, c.status)
		h := rec.Result().Header
		djangotest.AssertEqual(t, h.Get("X-Frame-Options"), "DENY")
		djangotest.AssertEqual(t, h.Values("Content-Language"), []string(nil))
		djangotest.AssertEqual(t, rec.Body.String(), "")
	}
}
