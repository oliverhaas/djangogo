package views_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file port the 403 and 404 tests of DebugViewTests in
// Django's tests/view_tests/tests/test_debug.py. Django runs them with DEBUG
// on: they turn Config.Debug on and serve the routes of Django's view_tests
// URLconf through a urls.Router with Debug on and the technical 404 page as
// its NotFoundHandler, as an application with Debug does. The pages name
// Djan-Go-Go where Django's name Django, and a view by the import path of its
// package and its name, where Django names the module and the function.

// indexPage is the index_page view of Django's view_tests.
func indexPage(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("<html><body>Dummy page</body></html>"))
}

// raises403 is the raises403 view of Django's view_tests.
func raises403(http.ResponseWriter, *http.Request) error {
	return views.PermissionDenied("Insufficient Permissions")
}

// technical404 is the technical404 view of Django's view_tests.
func technical404(http.ResponseWriter, *http.Request) error {
	return views.NotFound("Testing technical 404.")
}

// http404View is the Http404View class of Django's view_tests.
type http404View struct{}

// ServeHTTP answers with the 404 of NotFound, Http404View.get.
func (http404View) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	views.ServeError(w, r, nil, views.NotFound("Testing class-based technical 404."))
}

// debugClient returns a client of a router of routes with Debug on and turns
// Config.Debug on for the test. The engine renders the error templates and
// may be nil.
func debugClient(t *testing.T, routes ...urls.Route) *djangotest.Client {
	t.Helper()
	t.Cleanup(views.Configure(views.Config{Debug: true}))
	rt := urls.NewRouter(routes...)
	rt.Debug = true
	rt.NotFoundHandler = views.TechnicalNotFoundHandler(rt)
	return djangotest.NewClient(t, rt)
}

// viewTestsClient returns a debug client of the routes of Django's
// view_tests URLconf that the tests request, in their order there. raises404
// resolves a path that no route matches, as Django's raises404 view does.
func viewTestsClient(t *testing.T, e *templates.Engine) *djangotest.Client {
	t.Helper()
	var rt *urls.Router
	raises404 := func(http.ResponseWriter, *http.Request) error {
		_, err := rt.Resolve("/not-in-urls")
		return err
	}
	t.Cleanup(views.Configure(views.Config{Debug: true}))
	rt = urls.NewRouter(
		urls.PathFunc("", indexPage, ""),
		urls.Path("raises403/", views.Handler(e, raises403), ""),
		urls.Path("raises404/", views.Handler(e, raises404), ""),
		urls.Path("technical404/", views.Handler(e, technical404), "my404"),
		urls.Path("classbased404/", http404View{}, ""),
		urls.RePathFunc(`^regex-post/(?P<pk>[0-9]+)/$`, indexPage, "regex-post"),
		urls.PathFunc("path-post/<int:pk>/", indexPage, "path-post"),
	)
	rt.Debug = true
	rt.NotFoundHandler = views.TechnicalNotFoundHandler(rt)
	return djangotest.NewClient(t, rt)
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_403
func TestDebug403(t *testing.T) {
	resp := viewTestsClient(t, memEngine(t, nil)).Get("/raises403/")
	djangotest.AssertContains(t, resp, "<h1>403 Forbidden</h1>", djangotest.StatusCode(http.StatusForbidden))
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_403_template
func TestDebug403Template(t *testing.T) {
	e := memEngine(t, map[string]string{"403.html": "This is a test template for a 403 error ({{ exception }})."})
	resp := viewTestsClient(t, e).Get("/raises403/")
	djangotest.AssertContains(t, resp, "test template", djangotest.StatusCode(http.StatusForbidden))
	djangotest.AssertContains(t, resp, "(Insufficient Permissions).", djangotest.StatusCode(http.StatusForbidden))
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_404
func TestDebug404(t *testing.T) {
	resp := viewTestsClient(t, nil).Get("/raises404/")
	djangotest.AssertNotContains(t, resp, `<pre class="exception_value">`, djangotest.StatusCode(http.StatusNotFound))
	djangotest.AssertContains(t, resp,
		"<p>The current path, <code>not-in-urls</code>, didn’t match any of these.</p>",
		djangotest.StatusCode(http.StatusNotFound), djangotest.HTML())
}

// Go: the page says "Djan-Go-Go tried these URL patterns".
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_404_not_in_urls
func TestDebug404NotInURLs(t *testing.T) {
	resp := viewTestsClient(t, nil).Get("/not-in-urls")
	notFound := djangotest.StatusCode(http.StatusNotFound)
	djangotest.AssertNotContains(t, resp, "Raised by:", notFound)
	djangotest.AssertNotContains(t, resp, `<pre class="exception_value">`, notFound)
	djangotest.AssertContains(t, resp, "Djan-Go-Go tried these URL patterns", notFound)
	djangotest.AssertContains(t, resp, "<code>technical404/ [name='my404']</code>", notFound, djangotest.HTML())
	djangotest.AssertContains(t, resp,
		"<p>The current path, <code>not-in-urls</code>, didn’t match any of these.</p>",
		notFound, djangotest.HTML())
	// Pattern and view name of a RegexURLPattern appear.
	djangotest.AssertContains(t, resp, `^regex-post/(?P&lt;pk&gt;[0-9]+)/$`, notFound)
	djangotest.AssertContains(t, resp, "[name='regex-post']", notFound)
	// Pattern and view name of a RoutePattern appear.
	djangotest.AssertContains(t, resp, `path-post/&lt;int:pk&gt;/`, notFound)
	djangotest.AssertContains(t, resp, "[name='path-post']", notFound)
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_404_empty_path_not_in_urls
func TestDebug404EmptyPathNotInURLs(t *testing.T) {
	resp := debugClient(t, urls.PathFunc("url/", indexPage, "url")).Get("/")
	djangotest.AssertContains(t, resp, "<p>The empty path didn’t match any of these.</p>",
		djangotest.StatusCode(http.StatusNotFound), djangotest.HTML())
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_technical_404
func TestTechnical404(t *testing.T) {
	resp := viewTestsClient(t, nil).Get("/technical404/")
	notFound := djangotest.StatusCode(http.StatusNotFound)
	djangotest.AssertContains(t, resp, `<header id="summary">`, notFound)
	djangotest.AssertContains(t, resp, `<main id="info">`, notFound)
	djangotest.AssertContains(t, resp, `<footer id="explanation">`, notFound)
	djangotest.AssertContains(t, resp, `<pre class="exception_value">Testing technical 404.</pre>`,
		notFound, djangotest.HTML())
	djangotest.AssertContains(t, resp, "Raised by:", notFound)
	djangotest.AssertContains(t, resp, "<td>github.com/oliverhaas/djangogo/views_test.technical404</td>", notFound)
	djangotest.AssertContains(t, resp,
		"<p>The current path, <code>technical404/</code>, matched the last one.</p>",
		notFound, djangotest.HTML())
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_classbased_technical_404
func TestClassbasedTechnical404(t *testing.T) {
	resp := viewTestsClient(t, nil).Get("/classbased404/")
	djangotest.AssertContains(t, resp,
		`<th scope="row">Raised by:</th><td>github.com/oliverhaas/djangogo/views_test.http404View</td>`,
		djangotest.StatusCode(http.StatusNotFound), djangotest.HTML())
}

// The URLconf of Django's test is view_tests.regression_21530_urls, a single
// route that does not match "/".
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_regression_21530
func TestRegression21530(t *testing.T) {
	resp := debugClient(t, urls.PathFunc("index/", indexPage, "index")).Get("/")
	djangotest.AssertContains(t, resp, "Page not found <small>(404)</small>",
		djangotest.StatusCode(http.StatusNotFound))
}

// raise404Converter is IntConverter with a ToGo that fails with ErrNotFound,
// the to_python that Django's test patches to raise Http404.
type raise404Converter struct{}

// Regex matches a run of decimal digits.
func (raise404Converter) Regex() string { return "[0-9]+" }

// ToGo fails with ErrNotFound.
func (raise404Converter) ToGo(string) (any, error) { return nil, views.ErrNotFound }

// ToURL is not used.
func (raise404Converter) ToURL(any) (string, error) { return "", nil }

// Go: a converter whose ToGo fails makes the route a non-match, whatever the
// error, so the router answers with the technical 404 page of the path.
// Django lets an Http404 from to_python escape the resolver to the same page.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_technical_404_converter_raise_404
func TestTechnical404ConverterRaise404(t *testing.T) {
	err := urls.RegisterConverter("debug_raise404", raise404Converter{})
	if err != nil && !errors.Is(err, urls.ErrImproperlyConfigured) {
		t.Fatal(err)
	}
	resp := debugClient(t, urls.PathFunc("path-post/<debug_raise404:pk>/", indexPage, "path-post")).Get("/path-post/1/")
	djangotest.AssertContains(t, resp, "Page not found", djangotest.StatusCode(http.StatusNotFound))
}

// No Go counterpart: tests/view_tests/tests/test_debug.py::DebugViewTests.test_default_urlconf_template
// and test_default_urlconf_script_name. An application without routes
// answers with a plain liveness line, not Django's page for a new project.

// No Go counterpart: tests/view_tests/tests/test_debug.py::DebugViewTests.test_template_encoding.
// The page is embedded in the binary, not opened as a file.

// No Django test exists: with Config.Debug off a 404 keeps the 404.html of
// the project, and the not-found handler of a router without Debug shows
// "Resolver404" as its exception.
func TestTechnical404OnlyWithDebug(t *testing.T) {
	e := memEngine(t, map[string]string{"404.html": "missing: {{ exception }}"})
	rt := urls.NewRouter(urls.Path("technical404/", views.Handler(e, technical404), "my404"))
	rt.NotFoundHandler = views.NotFoundHandler(e)
	c := djangotest.NewClient(t, rt)
	notFound := djangotest.StatusCode(http.StatusNotFound)
	djangotest.AssertContains(t, c.Get("/technical404/"), "missing: Testing technical 404.", notFound)
	djangotest.AssertContains(t, c.Get("/nowhere/"), "missing: Resolver404", notFound)
}
