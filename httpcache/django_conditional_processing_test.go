package httpcache_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
)

// The constants of Django's tests/conditional_processing/tests.py.
const (
	cpFullResponse           = "Test conditional get response"
	cpLastModifiedStr        = "Sun, 21 Oct 2007 23:21:47 GMT"
	cpLastModifiedNewerStr   = "Mon, 18 Oct 2010 16:56:23 GMT"
	cpLastModifiedInvalidStr = "Mon, 32 Oct 2010 16:56:23 GMT"
	cpExpiredLastModifiedStr = "Sat, 20 Oct 2007 23:21:47 GMT"
	cpETag                   = `"b4246ffc4f62314ca13147c9d4f76974"`
	cpWeakETag               = `W/"b4246ffc4f62314ca13147c9d4f76974"` // weak match to cpETag
	cpExpiredETag            = `"7fae4cd4b0f81e7d2914700043aa8ed6"`
)

// cpLastModified is LAST_MODIFIED of Django's tests.
var cpLastModified = time.Date(2007, 10, 21, 23, 21, 47, 0, time.UTC)

// cpURLs is tests/conditional_processing/urls.py with the views of
// tests/conditional_processing/views.py.
func cpURLs() http.Handler {
	full := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(cpFullResponse))
	})
	etag := func(*http.Request) string { return cpETag }
	lastModified := func(*http.Request) time.Time { return cpLastModified }
	mux := http.NewServeMux()
	mux.Handle("/condition/{$}", httpcache.Condition(etag, lastModified)(full))
	mux.Handle("/condition/last_modified/", httpcache.Condition(nil, lastModified)(full))
	mux.Handle("/condition/last_modified2/", httpcache.LastModified(lastModified)(full))
	mux.Handle("/condition/etag/", httpcache.Condition(etag, nil)(full))
	mux.Handle("/condition/etag2/", httpcache.ETag(etag)(full))
	mux.Handle("/condition/unquoted_etag/", httpcache.Condition(func(*http.Request) string {
		return strings.Trim(cpETag, `"`)
	}, nil)(full))
	mux.Handle("/condition/weak_etag/", httpcache.Condition(func(*http.Request) string { return cpWeakETag }, nil)(full))
	mux.Handle("/condition/no_etag/", httpcache.Condition(func(*http.Request) string { return "" }, nil)(full))
	return mux
}

// cpClient is the test client of Django's ConditionalGet tests: its defaults
// are request headers sent with every request.
type cpClient struct {
	handler  http.Handler
	defaults http.Header
}

// newCPClient returns a client for cpURLs.
func newCPClient() *cpClient {
	return &cpClient{handler: cpURLs(), defaults: http.Header{}}
}

// do sends a request with method to path.
func (c *cpClient) do(method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for name, values := range c.defaults {
		r.Header[name] = values
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, r)
	return rec
}

func (c *cpClient) get(path string) *httptest.ResponseRecorder  { return c.do(http.MethodGet, path) }
func (c *cpClient) put(path string) *httptest.ResponseRecorder  { return c.do(http.MethodPut, path) }
func (c *cpClient) head(path string) *httptest.ResponseRecorder { return c.do(http.MethodHead, path) }

// cpCheck selects the headers assertFullResponse checks.
type cpCheck struct{ skipLastModified, skipETag bool }

// assertFullResponse is ConditionalGet.assertFullResponse. method is the
// method of the request.
func assertFullResponse(t *testing.T, rec *httptest.ResponseRecorder, method string, check cpCheck) {
	t.Helper()
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, rec.Body.String(), cpFullResponse)
	h := rec.Result().Header
	if method == http.MethodGet || method == http.MethodHead {
		if !check.skipLastModified {
			djangotest.AssertEqual(t, h.Get("Last-Modified"), cpLastModifiedStr)
		}
		if !check.skipETag {
			djangotest.AssertEqual(t, h.Get("ETag"), cpETag)
		}
	} else {
		djangotest.AssertEqual(t, h.Values("Last-Modified"), []string(nil))
		djangotest.AssertEqual(t, h.Values("ETag"), []string(nil))
	}
}

// assertNotModified is ConditionalGet.assertNotModified.
func assertNotModified(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	djangotest.AssertEqual(t, rec.Code, http.StatusNotModified)
	djangotest.AssertEqual(t, rec.Body.String(), "")
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_without_conditions
func TestDjangoConditionalGetWithoutConditions(t *testing.T) {
	c := newCPClient()
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_if_modified_since
func TestDjangoConditionalGetIfModifiedSince(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	assertNotModified(t, c.get("/condition/"))
	assertFullResponse(t, c.put("/condition/"), http.MethodPut, cpCheck{})
	c.defaults.Set("If-Modified-Since", cpLastModifiedNewerStr)
	assertNotModified(t, c.get("/condition/"))
	assertFullResponse(t, c.put("/condition/"), http.MethodPut, cpCheck{})
	c.defaults.Set("If-Modified-Since", cpLastModifiedInvalidStr)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
	c.defaults.Set("If-Modified-Since", cpExpiredLastModifiedStr)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_if_unmodified_since
func TestDjangoConditionalGetIfUnmodifiedSince(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Unmodified-Since", cpLastModifiedStr)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
	c.defaults.Set("If-Unmodified-Since", cpLastModifiedNewerStr)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
	c.defaults.Set("If-Unmodified-Since", cpLastModifiedInvalidStr)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
	c.defaults.Set("If-Unmodified-Since", cpExpiredLastModifiedStr)
	djangotest.AssertEqual(t, c.get("/condition/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_if_none_match
func TestDjangoConditionalGetIfNoneMatch(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/"))
	djangotest.AssertEqual(t, c.put("/condition/").Code, http.StatusPreconditionFailed)
	c.defaults.Set("If-None-Match", cpExpiredETag)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})

	// Several etags in If-None-Match is a bit exotic but why not?
	c.defaults.Set("If-None-Match", cpETag+", "+cpExpiredETag)
	assertNotModified(t, c.get("/condition/"))
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_weak_if_none_match
func TestDjangoConditionalGetWeakIfNoneMatch(t *testing.T) {
	// If-None-Match comparisons use weak matching, so weak and strong ETags
	// with the same value result in a 304 response.
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/weak_etag/"))
	djangotest.AssertEqual(t, c.put("/condition/weak_etag/").Code, http.StatusPreconditionFailed)

	c.defaults.Set("If-None-Match", cpWeakETag)
	assertNotModified(t, c.get("/condition/weak_etag/"))
	djangotest.AssertEqual(t, c.put("/condition/weak_etag/").Code, http.StatusPreconditionFailed)
	assertNotModified(t, c.get("/condition/"))
	djangotest.AssertEqual(t, c.put("/condition/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_all_if_none_match
func TestDjangoConditionalGetAllIfNoneMatch(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", "*")
	assertNotModified(t, c.get("/condition/"))
	djangotest.AssertEqual(t, c.put("/condition/").Code, http.StatusPreconditionFailed)
	assertFullResponse(t, c.get("/condition/no_etag/"), http.MethodGet, cpCheck{skipLastModified: true, skipETag: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_if_match
func TestDjangoConditionalGetIfMatch(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Match", cpETag)
	assertFullResponse(t, c.put("/condition/"), http.MethodPut, cpCheck{})
	c.defaults.Set("If-Match", cpExpiredETag)
	djangotest.AssertEqual(t, c.put("/condition/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_weak_if_match
func TestDjangoConditionalGetWeakIfMatch(t *testing.T) {
	// If-Match comparisons use strong matching, so any comparison involving
	// a weak ETag return a 412 response.
	c := newCPClient()
	c.defaults.Set("If-Match", cpETag)
	djangotest.AssertEqual(t, c.get("/condition/weak_etag/").Code, http.StatusPreconditionFailed)

	c.defaults.Set("If-Match", cpWeakETag)
	djangotest.AssertEqual(t, c.get("/condition/weak_etag/").Code, http.StatusPreconditionFailed)
	djangotest.AssertEqual(t, c.get("/condition/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_all_if_match
func TestDjangoConditionalGetAllIfMatch(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Match", "*")
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
	djangotest.AssertEqual(t, c.get("/condition/no_etag/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_both_headers
func TestDjangoConditionalGetBothHeaders(t *testing.T) {
	// See RFC 9110 Section 13.2.2.
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/"))

	c.defaults.Set("If-Modified-Since", cpExpiredLastModifiedStr)
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/"))

	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	c.defaults.Set("If-None-Match", cpExpiredETag)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})

	c.defaults.Set("If-Modified-Since", cpExpiredLastModifiedStr)
	c.defaults.Set("If-None-Match", cpExpiredETag)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_both_headers_2
func TestDjangoConditionalGetBothHeaders2(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Unmodified-Since", cpLastModifiedStr)
	c.defaults.Set("If-Match", cpETag)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})

	c.defaults.Set("If-Unmodified-Since", cpExpiredLastModifiedStr)
	c.defaults.Set("If-Match", cpETag)
	assertFullResponse(t, c.get("/condition/"), http.MethodGet, cpCheck{})

	c.defaults.Set("If-Unmodified-Since", cpExpiredLastModifiedStr)
	c.defaults.Set("If-Match", cpExpiredETag)
	djangotest.AssertEqual(t, c.get("/condition/").Code, http.StatusPreconditionFailed)

	c.defaults.Set("If-Unmodified-Since", cpLastModifiedStr)
	c.defaults.Set("If-Match", cpExpiredETag)
	djangotest.AssertEqual(t, c.get("/condition/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_1
func TestDjangoConditionalGetSingleCondition1(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	assertNotModified(t, c.get("/condition/last_modified/"))
	assertFullResponse(t, c.get("/condition/etag/"), http.MethodGet, cpCheck{skipLastModified: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_2
func TestDjangoConditionalGetSingleCondition2(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/etag/"))
	assertFullResponse(t, c.get("/condition/last_modified/"), http.MethodGet, cpCheck{skipETag: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_3
func TestDjangoConditionalGetSingleCondition3(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpExpiredLastModifiedStr)
	assertFullResponse(t, c.get("/condition/last_modified/"), http.MethodGet, cpCheck{skipETag: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_4
func TestDjangoConditionalGetSingleCondition4(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpExpiredETag)
	assertFullResponse(t, c.get("/condition/etag/"), http.MethodGet, cpCheck{skipLastModified: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_5
func TestDjangoConditionalGetSingleCondition5(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	assertNotModified(t, c.get("/condition/last_modified2/"))
	assertFullResponse(t, c.get("/condition/etag2/"), http.MethodGet, cpCheck{skipLastModified: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_6
func TestDjangoConditionalGetSingleCondition6(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/etag2/"))
	assertFullResponse(t, c.get("/condition/last_modified2/"), http.MethodGet, cpCheck{skipETag: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_7
func TestDjangoConditionalGetSingleCondition7(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Unmodified-Since", cpExpiredLastModifiedStr)
	djangotest.AssertEqual(t, c.get("/condition/last_modified/").Code, http.StatusPreconditionFailed)
	djangotest.AssertEqual(t, c.get("/condition/etag/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_8
func TestDjangoConditionalGetSingleCondition8(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Unmodified-Since", cpLastModifiedStr)
	assertFullResponse(t, c.get("/condition/last_modified/"), http.MethodGet, cpCheck{skipETag: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_9
func TestDjangoConditionalGetSingleCondition9(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Unmodified-Since", cpExpiredLastModifiedStr)
	djangotest.AssertEqual(t, c.get("/condition/last_modified2/").Code, http.StatusPreconditionFailed)
	djangotest.AssertEqual(t, c.get("/condition/etag2/").Code, http.StatusPreconditionFailed)
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_single_condition_head
func TestDjangoConditionalGetSingleConditionHead(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Modified-Since", cpLastModifiedStr)
	assertNotModified(t, c.head("/condition/"))
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_unquoted
func TestDjangoConditionalGetUnquoted(t *testing.T) {
	// The same quoted ETag should be set on the header regardless of whether
	// etag_func() in condition() returns a quoted or an unquoted ETag.
	c := newCPClient()
	quoted := c.get("/condition/etag/")
	unquoted := c.get("/condition/unquoted_etag/")
	djangotest.AssertEqual(t, quoted.Header().Get("ETag"), unquoted.Header().Get("ETag"))
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_unquoted_if_none_match
func TestDjangoConditionalGetUnquotedIfNoneMatch(t *testing.T) {
	// It's possible that the matching algorithm could use the wrong value even
	// if the ETag header is set correctly (as tested by test_unquoted()), so
	// check that the unquoted value is matched.
	c := newCPClient()
	c.defaults.Set("If-None-Match", cpETag)
	assertNotModified(t, c.get("/condition/unquoted_etag/"))
	djangotest.AssertEqual(t, c.put("/condition/unquoted_etag/").Code, http.StatusPreconditionFailed)
	c.defaults.Set("If-None-Match", cpExpiredETag)
	assertFullResponse(t, c.get("/condition/unquoted_etag/"), http.MethodGet, cpCheck{skipLastModified: true})
}

// Ported from Django: tests/conditional_processing/tests.py::ConditionalGet.test_invalid_etag
func TestDjangoConditionalGetInvalidETag(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-None-Match", `"""`)
	assertFullResponse(t, c.get("/condition/etag/"), http.MethodGet, cpCheck{skipLastModified: true})
}

// TestConditionPreconditionFailedResponse covers the 412 response of
// Condition: an HTML response that carries the ETag and the Last-Modified
// headers for a GET request, without calling the view.
//
// No Django test exists: Django's tests check the status of a 412 only.
func TestConditionPreconditionFailedResponse(t *testing.T) {
	c := newCPClient()
	c.defaults.Set("If-Match", cpExpiredETag)
	rec := c.get("/condition/")
	djangotest.AssertEqual(t, rec.Code, http.StatusPreconditionFailed)
	djangotest.AssertEqual(t, rec.Body.String(), "")
	h := rec.Result().Header
	djangotest.AssertEqual(t, h.Get("Content-Type"), "text/html; charset=utf-8")
	djangotest.AssertEqual(t, h.Get("ETag"), cpETag)
	djangotest.AssertEqual(t, h.Get("Last-Modified"), cpLastModifiedStr)
}
