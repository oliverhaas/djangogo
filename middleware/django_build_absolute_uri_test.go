package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/urls"
)

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_httprequest_full_path
//
// Go: a request carries one path, so get_full_path_info, the path without
// the script prefix, has no counterpart.
func TestFullPath(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.URL.Path = "/prefix/;some/?awful/=path/foo:bar/"
	r.URL.RawQuery = ";some=query&+query=string"
	djangotest.AssertEqual(t, middleware.FullPath(r, false),
		"/prefix/%3Bsome/%3Fawful/%3Dpath/foo:bar/?;some=query&+query=string")
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_httprequest_full_path_with_query_string_and_fragment
func TestFullPathWithQueryStringAndFragment(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.URL.Path = "/prefix/foo#bar"
	r.URL.RawQuery = "baz#quux"
	djangotest.AssertEqual(t, middleware.FullPath(r, false), "/prefix/foo%23bar?baz#quux")
}

// No Django test exists: get_full_path(force_append_slash=True) adds the
// slash between the path and the query string.
func TestFullPathForceAppendSlash(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/a/b?x=1", nil)
	djangotest.AssertEqual(t, middleware.FullPath(r, true), "/a/b/?x=1")
	r = httptest.NewRequest(http.MethodGet, "/a/b/?x=1", nil)
	djangotest.AssertEqual(t, middleware.FullPath(r, true), "/a/b/?x=1")
}

// Ported from Django: tests/requests_tests/tests.py::BuildAbsoluteURITests.test_absolute_url
func TestBuildAbsoluteURIAbsoluteURL(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	url := "https://www.example.com/asdf"
	djangotest.AssertEqual(t, middleware.BuildAbsoluteURI(r, url, false), url)
}

// Ported from Django: tests/requests_tests/tests.py::BuildAbsoluteURITests.test_host_retrieval
func TestBuildAbsoluteURIHostRetrieval(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "www.example.com"
	r.URL.Path = ""
	djangotest.AssertEqual(t, middleware.BuildAbsoluteURI(r, "/path/with:colons", false),
		"http://www.example.com/path/with:colons")
}

// Ported from Django: tests/requests_tests/tests.py::BuildAbsoluteURITests.test_request_path_begins_with_two_slashes
func TestBuildAbsoluteURIRequestPathBeginsWithTwoSlashes(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "//absolute-uri", nil)
	r.Host = "testserver"
	for _, tc := range []struct{ location, want string }{
		// No location.
		{"", "http://testserver//absolute-uri"},
		// An absolute URL.
		{"http://example.com/?foo=bar", "http://example.com/?foo=bar"},
		// A scheme-relative URL.
		{"//example.com/?foo=bar", "http://example.com/?foo=bar"},
		// Relative URLs.
		{"/foo/bar/", "http://testserver/foo/bar/"},
		{"/foo/./bar/", "http://testserver/foo/bar/"},
		{"/foo/../bar/", "http://testserver/bar/"},
		{"///foo/bar/", "http://testserver/foo/bar/"},
	} {
		t.Run(tc.location, func(t *testing.T) {
			djangotest.AssertEqual(t, middleware.BuildAbsoluteURI(r, tc.location, false), tc.want)
		})
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseLazyTest.test_build_absolute_uri
func TestBuildAbsoluteURIReversedLocation(t *testing.T) {
	router := urls.NewRouter(urls.PathFunc("/login/", func(http.ResponseWriter, *http.Request) {}, "some-login-page"))
	location, err := router.Reverse("some-login-page")
	djangotest.AssertEqual(t, err, nil)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "testserver"
	djangotest.AssertEqual(t, middleware.BuildAbsoluteURI(r, location, false), "http://testserver/login/")
}

// No Django test exists: a secure request gets the scheme "https", a
// relative location resolves against the path of the request, the query
// string of the request stays out of it, and a location without a path
// keeps the path of the request.
func TestBuildAbsoluteURIRelativeLocations(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/a/b/c?x=1", nil)
	r.Host = "testserver"
	for _, tc := range []struct{ location, want string }{
		{"", "https://testserver/a/b/c?x=1"},
		{"d", "https://testserver/a/b/d"},
		{"../d", "https://testserver/a/d"},
		{"?y=2", "https://testserver/a/b/c?y=2"},
		{"/café/", "https://testserver/caf%C3%A9/"},
	} {
		t.Run(tc.location, func(t *testing.T) {
			djangotest.AssertEqual(t, middleware.BuildAbsoluteURI(r, tc.location, true), tc.want)
		})
	}
}

// No Django test exists: the host is the one that the AllowedHosts
// middleware validated, which can come from X-Forwarded-Host.
func TestBuildAbsoluteURIValidatedHost(t *testing.T) {
	var got string
	h := middleware.AllowedHosts(middleware.AllowedHostsOptions{
		AllowedHosts:      []string{"proxy.example.com"},
		UseXForwardedHost: true,
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = middleware.BuildAbsoluteURI(r, "/x/", false)
	}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "internal:8000"
	r.Header.Set("X-Forwarded-Host", "proxy.example.com")
	h.ServeHTTP(httptest.NewRecorder(), r)
	djangotest.AssertEqual(t, got, "http://proxy.example.com/x/")
}
