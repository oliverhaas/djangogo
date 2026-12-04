package views_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// resolveURLRedirector resolves names through the routes of Django's
// tests/resolve_url/urls.py: "some-url/" named "some-view".
func resolveURLRedirector() (views.Redirector, *urls.Router) {
	router := urls.NewRouter(urls.PathFunc("/some-url/", func(http.ResponseWriter, *http.Request) {}, "some-view"))
	return views.Redirector{Resolver: router.Reverse}, router
}

// unimportantThing is the UnimportantThing model of Django's
// tests/resolve_url/models.py.
type unimportantThing struct{ importance int }

func (m unimportantThing) GetAbsoluteURL() string {
	return fmt.Sprintf("/importance/%d/", m.importance)
}

// lazyReverse is reverse_lazy: the name is reversed when the value is
// turned into a string.
type lazyReverse struct {
	router *urls.Router
	name   string
}

func (l lazyReverse) String() string {
	u, err := l.router.Reverse(l.name)
	if err != nil {
		panic(err)
	}
	return u
}

// resolveURL is resolve_url(to) under the test's URL configuration.
func resolveURL(t *testing.T, to any) string {
	t.Helper()
	rd, _ := resolveURLRedirector()
	got, err := rd.Resolve(to)
	djangotest.AssertEqual(t, err, nil)
	return got
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_url_path
func TestResolveURLURLPath(t *testing.T) {
	djangotest.AssertEqual(t, resolveURL(t, "/something/"), "/something/")
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_relative_path
func TestResolveURLRelativePath(t *testing.T) {
	djangotest.AssertEqual(t, resolveURL(t, "../"), "../")
	djangotest.AssertEqual(t, resolveURL(t, "../relative/"), "../relative/")
	djangotest.AssertEqual(t, resolveURL(t, "./"), "./")
	djangotest.AssertEqual(t, resolveURL(t, "./relative/"), "./relative/")
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_full_url
func TestResolveURLFullURL(t *testing.T) {
	url := "http://example.com/"
	djangotest.AssertEqual(t, resolveURL(t, url), url)
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_model
func TestResolveURLModel(t *testing.T) {
	m := unimportantThing{importance: 1}
	djangotest.AssertEqual(t, resolveURL(t, m), m.GetAbsoluteURL())
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_lazy_reverse
//
// Go: reverse_lazy is a fmt.Stringer that reverses when it is turned into a
// string.
func TestResolveURLLazyReverse(t *testing.T) {
	_, router := resolveURLRedirector()
	djangotest.AssertEqual(t, resolveURL(t, lazyReverse{router: router, name: "some-view"}), "/some-url/")
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_valid_view_name
func TestResolveURLValidViewName(t *testing.T) {
	djangotest.AssertEqual(t, resolveURL(t, "some-view"), "/some-url/")
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_domain
func TestResolveURLDomain(t *testing.T) {
	djangotest.AssertEqual(t, resolveURL(t, "example.com"), "example.com")
}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_non_view_callable_raises_no_reverse_match
//
// Go: Resolve takes no view values, so every func value, a view or not, is
// an error. Router.ReverseView reverses a handler value, as
// TestResolveURLViewFunction shows.
func TestResolveURLNonViewCallable(t *testing.T) {
	rd, _ := resolveURLRedirector()
	if _, err := rd.Resolve(func() string { return "asdf" }); err == nil {
		t.Error("Resolve of a func succeeded, want an error")
	}
}

// someView is some_view of Django's tests/resolve_url/urls.py.
func someView(http.ResponseWriter, *http.Request) {}

// Ported from Django: tests/resolve_url/tests.py::ResolveUrlTests.test_view_function
//
// Passing a view function to resolve_url() results in the URL path mapping
// to that view name. Go: Resolve takes no view values, so the port reverses
// the view with Router.ReverseView, the reverse() that Django's resolve_url
// calls for a view.
func TestResolveURLViewFunction(t *testing.T) {
	router := urls.NewRouter(urls.PathFunc("/some-url/", someView, "some-view"))
	got, err := router.ReverseView(someView, urls.ReverseOptions{})
	if err != nil {
		t.Fatalf("ReverseView: %v", err)
	}
	djangotest.AssertEqual(t, got, "/some-url/")
}
