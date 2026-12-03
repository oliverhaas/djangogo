package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file are ports of the PREPEND_WWW, Content-Length and
// DISALLOWED_USER_AGENTS tests of Django's tests/middleware/tests.py,
// CommonMiddlewareTest. The APPEND_SLASH tests are in package urls, because
// the router makes that redirect.

// commonURLs returns a router of the routes that the tests use, of
// tests/middleware/urls.py and, under customurlconf/, of extra_urls.py.
func commonURLs(appendSlash bool) *urls.Router {
	router := urls.NewRouter(
		urls.Path("noslash", emptyView, ""),
		urls.Path("slash/", emptyView, ""),
		urls.Path("needsquoting#/", emptyView, ""),
		urls.Path("customurlconf/noslash", emptyView, ""),
		urls.Path("customurlconf/slash/", emptyView, ""),
		urls.Path("customurlconf/needsquoting#/", emptyView, ""),
	)
	router.AppendSlash = appendSlash
	return router
}

// prependWWW returns the response of Common with PREPEND_WWW to a GET of
// target, with the APPEND_SLASH setting of appendSlash.
func prependWWW(appendSlash bool, target string) *httptest.ResponseRecorder {
	router := commonURLs(appendSlash)
	handler := middleware.Common(middleware.CommonOptions{PrependWWW: true, PathWithSlash: router.PathWithSlash})(router)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://testserver"+target, nil))
	return rec
}

// Go: a request has no urlconf of its own. The router of the tests holds the
// routes of extra_urls.py under customurlconf/, so the custom_urlconf
// variants of the tests are the same requests to those paths.
//
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www_append_slash_have_slash
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www_append_slash_slashless
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www_custom_urlconf
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www_append_slash_have_slash_custom_urlconf
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_prepend_www_append_slash_slashless_custom_urlconf
func TestCommonPrependWWW(t *testing.T) {
	tests := []struct {
		django      string
		appendSlash bool
		target      string
		location    string
	}{
		{"test_prepend_www", false, "/path/", "http://www.testserver/path/"},
		{"test_prepend_www_append_slash_have_slash", true, "/slash/", "http://www.testserver/slash/"},
		{"test_prepend_www_append_slash_slashless", true, "/slash", "http://www.testserver/slash/"},
		{"test_prepend_www_custom_urlconf", false, "/customurlconf/path/", "http://www.testserver/customurlconf/path/"},
		{"test_prepend_www_append_slash_have_slash_custom_urlconf", true, "/customurlconf/slash/", "http://www.testserver/customurlconf/slash/"},
		{"test_prepend_www_append_slash_slashless_custom_urlconf", true, "/customurlconf/slash", "http://www.testserver/customurlconf/slash/"},
	}
	for _, tt := range tests {
		t.Run(tt.django, func(t *testing.T) {
			rec := prependWWW(tt.appendSlash, tt.target)
			djangotest.AssertEqual(t, rec.Code, http.StatusMovedPermanently)
			djangotest.AssertEqual(t, rec.Header().Get("Location"), tt.location)
		})
	}
}

// No Django test exists: the redirect keeps the query string, takes the
// scheme of a secure request, and leaves a host with "www." alone.
func TestCommonPrependWWWSchemeAndQuery(t *testing.T) {
	djangotest.AssertEqual(t, prependWWW(true, "/slash?drink=café").Header().Get("Location"),
		"http://www.testserver/slash/?drink=caf%C3%A9")
	djangotest.AssertEqual(t, prependWWW(false, "/path/?a=1").Header().Get("Location"), "http://www.testserver/path/?a=1")

	router := commonURLs(true)
	handler := middleware.Common(middleware.CommonOptions{
		PrependWWW:     true,
		ProxySSLHeader: []string{"X-Forwarded-Proto", "https"},
		PathWithSlash:  router.PathWithSlash,
		RedirectStatus: http.StatusFound,
	})(router)
	r := httptest.NewRequest(http.MethodGet, "http://testserver/slash", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	djangotest.AssertEqual(t, rec.Code, http.StatusFound)
	djangotest.AssertEqual(t, rec.Header().Get("Location"), "https://www.testserver/slash/")

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://www.testserver/slash/", nil))
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
}

// No Django test exists: with Debug, a POST that the APPEND_SLASH redirect
// would add a slash to is refused with Django's explanation, also when the
// redirect adds "www.".
func TestCommonPrependWWWPostInDebug(t *testing.T) {
	router := commonURLs(true)
	router.Debug = true
	handler := middleware.Common(middleware.CommonOptions{PrependWWW: true, PathWithSlash: router.PathWithSlash})(router)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://testserver/customurlconf/slash", nil))
	djangotest.AssertEqual(t, rec.Code, http.StatusInternalServerError)
	if !strings.Contains(rec.Body.String(), "end in a slash") {
		t.Errorf("body = %q, want the explanation of the slash", rec.Body.String())
	}
}

// Go: Django raises PermissionDenied("Forbidden user agent"), which handler403
// answers. Common calls its Forbidden handler, by default a plain 403 with
// that text.
//
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_disallowed_user_agents
func TestCommonDisallowedUserAgents(t *testing.T) {
	handler := middleware.Common(middleware.CommonOptions{
		DisallowedUserAgents: []*regexp.Regexp{regexp.MustCompile(`foo`)},
	})(commonURLs(true))
	r := httptest.NewRequest(http.MethodGet, "/slash", nil)
	r.Header.Set("User-Agent", "foo")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	djangotest.AssertEqual(t, rec.Code, http.StatusForbidden)
	djangotest.AssertEqual(t, rec.Body.String(), "Forbidden user agent\n")
}

// No Django test exists: another user agent, and a request without one, pass,
// and a Forbidden handler answers a refused request.
func TestCommonDisallowedUserAgentsOthersPass(t *testing.T) {
	forbidden := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	handler := middleware.Common(middleware.CommonOptions{
		DisallowedUserAgents: []*regexp.Regexp{regexp.MustCompile(`^Bad`)},
		Forbidden:            forbidden,
	})(commonURLs(true))
	for ua, want := range map[string]int{"": http.StatusOK, "Good Bad": http.StatusOK, "Bad Bot": http.StatusTeapot} {
		r := httptest.NewRequest(http.MethodGet, "/slash/", nil)
		if ua != "" {
			r.Header.Set("User-Agent", ua)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		djangotest.AssertEqual(t, rec.Code, want)
	}
}

// served is a response of the test server.
type served struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// contentLengthServer runs handler under Common behind a test server, and
// returns the response to a GET of path without following a redirect. A body
// shorter than its Content-Length header is read up to its end.
func contentLengthServer(t *testing.T, handler http.Handler, path string) served {
	t.Helper()
	srv := httptest.NewServer(middleware.Common(middleware.CommonOptions{})(handler))
	t.Cleanup(srv.Close)
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return served{StatusCode: resp.StatusCode, Header: resp.Header, Body: body}
}

// Go: the server of net/http sets the header of a response that the handler
// wrote without flushing, so the test runs a server.
//
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_content_length_header_added
func TestCommonContentLengthHeaderAdded(t *testing.T) {
	resp := contentLengthServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if w.Header().Get("Content-Length") != "" {
			t.Error("the handler sees a Content-Length header")
		}
		_, _ = io.WriteString(w, "content")
	}), "/")
	djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), strconv.Itoa(len(resp.Body)))
	djangotest.AssertEqual(t, string(resp.Body), "content")
}

// Go: a streaming response is one that the handler flushes. The server then
// sends it chunked, without the header.
//
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_content_length_header_not_added_for_streaming_response
func TestCommonContentLengthHeaderNotAddedForStreamingResponse(t *testing.T) {
	resp := contentLengthServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "content")
		_ = http.NewResponseController(w).Flush()
	}), "/")
	djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), "")
}

// Go: the server keeps a header that the handler set.
//
// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_content_length_header_not_changed
func TestCommonContentLengthHeaderNotChanged(t *testing.T) {
	const badContentLength = 500
	resp := contentLengthServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(badContentLength))
	}), "/")
	djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), strconv.Itoa(badContentLength))
}

// Ported from Django: tests/middleware/tests.py::CommonMiddlewareTest.test_content_length_header_added_to_append_slash_redirect
//
// The Content-Length header is set when redirecting with the APPEND_SLASH
// setting.
func TestCommonContentLengthHeaderAddedToAppendSlashRedirect(t *testing.T) {
	resp := contentLengthServer(t, commonURLs(true), "/customurlconf/slash")
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusMovedPermanently)
	djangotest.AssertEqual(t, resp.Header.Get("Location"), "/customurlconf/slash/")
	if resp.Header.Get("Content-Length") == "" {
		t.Error("the redirect has no Content-Length header")
	}
}
