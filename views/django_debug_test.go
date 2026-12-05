package views_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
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
		urls.Path("raises400/", views.Handler(e, raises400), ""),
		urls.Path("raises400_bad_request/", views.Handler(e, raises400BadRequest), ""),
		urls.Path("raises500/", views.Handler(e, raises500), ""),
		urls.Path("classbased500/", raises500View{}, ""),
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

// No Go counterpart: tests/view_tests/tests/test_debug.py::DebugViewTests.test_default_urlconf_template: an application without routes answers with a plain liveness line, not Django's page for a new project.
// No Go counterpart: tests/view_tests/tests/test_debug.py::DebugViewTests.test_default_urlconf_script_name: an application without routes answers with a plain liveness line, not Django's page for a new project.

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

// raises400 is the raises400 view of Django's view_tests, which raises a
// SuspiciousOperation without a message.
func raises400(http.ResponseWriter, *http.Request) error {
	return views.SuspiciousOperation("")
}

// raises400BadRequest is the raises400_bad_request view of Django's
// view_tests.
func raises400BadRequest(http.ResponseWriter, *http.Request) error {
	return views.BadRequest("Malformed request syntax")
}

// raises500 is the raises500 view of Django's view_tests: it returns an
// error, where Django's view raises an Exception and answers with
// technical_500_response itself.
func raises500(http.ResponseWriter, *http.Request) error {
	return errors.New("boom")
}

// raises500View is the Raises500View class of Django's view_tests.
type raises500View struct{}

// ServeHTTP answers with the response of an error, Raises500View.get.
func (raises500View) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	views.ServeError(w, r, nil, errors.New("boom"))
}

// Go: the page names the Go type of the error, *errors.errorString, where
// Django names the class Exception, and a view returns the error instead of
// writing the page itself.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_technical_500
func TestTechnical500(t *testing.T) {
	logs := captureLogs(t)
	c := viewTestsClient(t, nil)
	serverError := djangotest.StatusCode(http.StatusInternalServerError)
	resp := c.Get("/raises500/")
	djangotest.AssertContains(t, resp, `<header id="summary">`, serverError)
	djangotest.AssertContains(t, resp, `<main id="info">`, serverError)
	djangotest.AssertContains(t, resp, `<footer id="explanation">`, serverError)
	djangotest.AssertContains(t, resp,
		`<th scope="row">Raised during:</th><td>github.com/oliverhaas/djangogo/views_test.raises500</td>`,
		serverError, djangotest.HTML())
	resp = c.Get("/raises500/", djangotest.Header("Accept", "text/plain"))
	djangotest.AssertContains(t, resp, "Raised during: github.com/oliverhaas/djangogo/views_test.raises500", serverError)
	want := []string{"Internal Server Error: /raises500/", "Internal Server Error: /raises500/"}
	if got := logs.messages(slog.LevelError); !slices.Equal(got, want) {
		t.Errorf("error log = %q, want %q", got, want)
	}
}

// Go: the HTML page is sent as "text/html; charset=utf-8", where Django sends
// "text/html".
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_technical_500_content_type_negotiation
func TestTechnical500ContentTypeNegotiation(t *testing.T) {
	captureLogs(t)
	c := viewTestsClient(t, nil)
	for _, tc := range []struct{ accepts, contentType string }{
		{"text/plain", "text/plain; charset=utf-8"},
		{"text/html", "text/html; charset=utf-8"},
		{"text/html,text/plain;q=0.9", "text/html; charset=utf-8"},
		{"text/plain,text/html;q=0.9", "text/plain; charset=utf-8"},
		{"text/*", "text/html; charset=utf-8"},
	} {
		resp := c.Get("/raises500/", djangotest.Header("Accept", tc.accepts))
		djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
		if got := resp.Header.Get("Content-Type"); got != tc.contentType {
			t.Errorf("Accept %q: Content-Type = %q, want %q", tc.accepts, got, tc.contentType)
		}
	}
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_classbased_technical_500
func TestClassbasedTechnical500(t *testing.T) {
	captureLogs(t)
	c := viewTestsClient(t, nil)
	serverError := djangotest.StatusCode(http.StatusInternalServerError)
	djangotest.AssertContains(t, c.Get("/classbased500/"),
		`<th scope="row">Raised during:</th><td>github.com/oliverhaas/djangogo/views_test.raises500View</td>`,
		serverError, djangotest.HTML())
	djangotest.AssertContains(t, c.Get("/classbased500/", djangotest.Header("Accept", "text/plain")),
		"Raised during: github.com/oliverhaas/djangogo/views_test.raises500View", serverError)
}

// Go: the traceback has no frames with source lines, Django's
// <div class="context">, so the test looks for the summary of the page and
// its heading. The log record of a suspicious operation is an error, which
// Django sends to its django.security logger.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_400
func TestDebug400(t *testing.T) {
	logs := captureLogs(t)
	resp := viewTestsClient(t, nil).Get("/raises400/")
	badRequest := djangotest.StatusCode(http.StatusBadRequest)
	djangotest.AssertContains(t, resp, `<header id="summary">`, badRequest)
	djangotest.AssertContains(t, resp, "<h1>SuspiciousOperation at /raises400/</h1>", badRequest, djangotest.HTML())
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// Go: as in TestDebug400, the test looks for the summary of the page.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_400_bad_request
func TestDebug400BadRequest(t *testing.T) {
	logs := captureLogs(t)
	resp := viewTestsClient(t, nil).Get("/raises400_bad_request/")
	badRequest := djangotest.StatusCode(http.StatusBadRequest)
	djangotest.AssertContains(t, resp, `<header id="summary">`, badRequest)
	djangotest.AssertContains(t, resp, "<h1>BadRequest at /raises400_bad_request/</h1>", badRequest, djangotest.HTML())
	want := []string{"Malformed request syntax: /raises400_bad_request/"}
	if got := logs.messages(slog.LevelWarn); !slices.Equal(got, want) {
		t.Errorf("warning log = %q, want %q", got, want)
	}
}

// No Go counterpart: tests/view_tests/tests/test_debug.py::DebugViewTests.test_non_l10ned_numeric_ids: the page has no source context blocks of frames, whose ids Django must not localize, and Go does not localize numbers.
// customExceptionReporter is the CustomExceptionReporter of Django's
// view_tests: its HTML page is "custom traceback text".
var customExceptionReporter = middleware.ExceptionReporter{
	HTML: func(*middleware.ExceptionReport) string { return "custom traceback text" },
}

// customReporterClassView is the custom_reporter_class_view of Django's
// view_tests: it sets the reporter of its request and writes the technical
// 500 page of an error.
func customReporterClassView(w http.ResponseWriter, r *http.Request) {
	r = middleware.WithExceptionReporter(r, customExceptionReporter)
	middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{Err: errors.New("")})
}

// templateReporter returns a reporter that renders the report with the
// templates html and text of e, as Django's ExceptionReporter renders its
// html_template_path and text_template_path, the TemplateOverrideExceptionReporter
// of Django's view_tests.
func templateReporter(t *testing.T, e *templates.Engine, html, text string) middleware.ExceptionReporter {
	render := func(name string) func(*middleware.ExceptionReport) string {
		return func(rep *middleware.ExceptionReport) string {
			out, err := e.Render(name, map[string]any{"report": rep})
			if err != nil {
				t.Errorf("render %s: %v", name, err)
			}
			return out
		}
	}
	return middleware.ExceptionReporter{HTML: render(html), Text: render(text)}
}

// reporterClient returns a client of the routes of Django's view_tests URLconf
// that the reporter tests request, inside LogResponses and Recover with Debug
// and reporter, the DEFAULT_EXCEPTION_REPORTER setting.
func reporterClient(t *testing.T, reporter middleware.ExceptionReporter) *djangotest.Client {
	t.Helper()
	t.Cleanup(views.Configure(views.Config{Debug: true}))
	rt := urls.NewRouter(
		urls.Path("raises500/", views.Handler(nil, raises500), ""),
		urls.PathFunc("custom_reporter_class_view/", customReporterClassView, ""),
	)
	rt.Debug = true
	h := middleware.Recover(middleware.RecoverOptions{Debug: true, Reporter: reporter, Log: io.Discard})(rt)
	return djangotest.NewClient(t, middleware.LogResponses()(h))
}

// assertErrorLogged checks that the error of one request to path was logged,
// Django's assertLogs("django.request", "ERROR").
func assertErrorLogged(t *testing.T, logs *logRecords, path string) {
	t.Helper()
	want := []string{"Internal Server Error: " + path}
	if got := logs.messages(slog.LevelError); !slices.Equal(got, want) {
		t.Errorf("error log = %q, want %q", got, want)
	}
	logs.reset()
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_exception_reporter_from_request
func TestExceptionReporterFromRequest(t *testing.T) {
	logs := captureLogs(t)
	resp := reporterClient(t, middleware.ExceptionReporter{}).Get("/custom_reporter_class_view/")
	djangotest.AssertContains(t, resp, "custom traceback text", djangotest.StatusCode(http.StatusInternalServerError))
	assertErrorLogged(t, logs, "/custom_reporter_class_view/")
}

// Go: the reporter is the Reporter option of Recover, which the Application
// sets from its ExceptionReporter field.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_exception_reporter_from_settings
func TestExceptionReporterFromSettings(t *testing.T) {
	logs := captureLogs(t)
	resp := reporterClient(t, customExceptionReporter).Get("/raises500/")
	djangotest.AssertContains(t, resp, "custom traceback text", djangotest.StatusCode(http.StatusInternalServerError))
	assertErrorLogged(t, logs, "/raises500/")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_template_override_exception_reporter
func TestTemplateOverrideExceptionReporter(t *testing.T) {
	logs := captureLogs(t)
	e := memEngine(t, map[string]string{
		"my_technical_500.html": "<h1>Oh no, an error occurred!</h1>\n",
		"my_technical_500.txt":  "Oh dear, an error occurred!\n",
	})
	c := reporterClient(t, templateReporter(t, e, "my_technical_500.html", "my_technical_500.txt"))
	serverError := djangotest.StatusCode(http.StatusInternalServerError)
	resp := c.Get("/raises500/")
	djangotest.AssertContains(t, resp, "<h1>Oh no, an error occurred!</h1>", serverError, djangotest.HTML())
	assertErrorLogged(t, logs, "/raises500/")

	resp = c.Get("/raises500/", djangotest.Header("Accept", "text/plain"))
	djangotest.AssertContains(t, resp, "Oh dear, an error occurred!", serverError)
	assertErrorLogged(t, logs, "/raises500/")
}

// Go: Django's test client raises the error of the view again, and the
// test finds the raise of the tag in the last frame of the traceback. A Go
// view returns its error, and a Go traceback is the stack where the page is
// written, so the test finds the place of the error in the section "Error
// during template rendering": the tag that failed, highlighted on its line,
// and its message. The library of the tag is registered for every template,
// so {% load debugtags %} is a no-op.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_template_exceptions
func TestTemplateExceptions(t *testing.T) {
	logs := captureLogs(t)
	lib := templates.NewLibrary()
	lib.SimpleTag("go_boom", templates.Signature{}, func(*templates.TagContext, *templates.Args) (any, error) {
		return nil, errors.New("boom")
	})
	t.Cleanup(templates.Register(lib))
	e := memEngine(t, map[string]string{
		"debug/template_exception.html": "{% load debugtags %}\n{% go_boom %}\n",
	})
	view := func(w http.ResponseWriter, r *http.Request) error {
		return views.Render(w, r, e, "debug/template_exception.html", nil)
	}
	resp := debugClient(t, urls.Path("template_exception/", views.Handler(e, view), "template_exception")).
		Get("/template_exception/")
	serverError := djangotest.StatusCode(http.StatusInternalServerError)
	djangotest.AssertContains(t, resp, "<h2>Error during template rendering</h2>", serverError)
	djangotest.AssertContains(t, resp,
		"In template <code>fs:debug/template_exception.html</code>, error at line <strong>2</strong>", serverError)
	djangotest.AssertContains(t, resp, "<h3>boom</h3>", serverError)
	djangotest.AssertContains(t, resp,
		`<tr class="error"><th scope="row">2</th><td><span class="specific">{% go_boom %}</span>`, serverError)
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// Go: the report is the plain text technical 500 page of a view that
// renders the template, where Django builds an ExceptionReporter of the
// error that render raised. The engine reads the template from a temporary
// directory, whose file path the report names.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_template_exception
func TestPlainTextTemplateException(t *testing.T) {
	captureLogs(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "debug", "template_error.html")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Template with error:\n{% cycle %}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := templates.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	view := func(w http.ResponseWriter, r *http.Request) error {
		return views.Render(w, r, e, "debug/template_error.html", nil)
	}
	resp := debugClient(t, urls.Path("test_view/", views.Handler(e, view), "test_view")).
		Get("/test_view/", djangotest.Header("Accept", "text/plain"))
	want := "Template error:\n" +
		"In template " + path + ", error at line 2\n" +
		"   'cycle' tag requires at least two arguments\n" +
		"   1 : Template with error:\n" +
		"   2 :  {% cycle %} \n" +
		"   3 : "
	djangotest.AssertContains(t, resp, want, djangotest.StatusCode(http.StatusInternalServerError))
}

// templateDoesNotExistClient returns a debug client of the route of
// Django's raises_template_does_not_exist view, which renders the template
// named by the path with e.
func templateDoesNotExistClient(t *testing.T, e *templates.Engine) *djangotest.Client {
	t.Helper()
	view := func(w http.ResponseWriter, r *http.Request) error {
		return views.Render(w, r, e, r.PathValue("path"), nil)
	}
	return debugClient(t, urls.Path("raises_template_does_not_exist/<path:path>",
		views.Handler(e, view), "raises_template_does_not_exist"))
}

// Go: the engine reads a temporary directory, and the value of the error
// lists the places that the engine searched. Django shows them in the
// template-loader postmortem, with the name of the loader.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_template_loader_postmortem
func TestTemplateLoaderPostmortem(t *testing.T) {
	logs := captureLogs(t)
	dir := t.TempDir()
	e, err := templates.NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	resp := templateDoesNotExistClient(t, e).Get("/raises_template_does_not_exist/notfound.html")
	djangotest.AssertContains(t, resp, filepath.Join(dir, "notfound.html")+" (Source does not exist)",
		djangotest.StatusCode(http.StatusInternalServerError))
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// Go: RenderFirst without names answers with the technical 500 page of
// ErrTemplateDoesNotExist. Django's test client raises the
// TemplateDoesNotExist of the view again.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_no_template_source_loaders
func TestNoTemplateSourceLoaders(t *testing.T) {
	logs := captureLogs(t)
	e := memEngine(t, nil)
	view := func(w http.ResponseWriter, r *http.Request) error {
		return views.RenderFirst(w, r, e, nil, map[string]any{})
	}
	resp := debugClient(t, urls.Path("render_no_template/", views.Handler(e, view), "render_no_template")).
		Get("/render_no_template/")
	djangotest.AssertContains(t, resp, "TemplateDoesNotExist at /render_no_template/",
		djangotest.StatusCode(http.StatusInternalServerError))
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// Go: the page names the Go type of the error of the driver, where Django
// names the class OperationalError, and ServeError writes the page of the
// error, Django's technical_500_response.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewQueriesAllowedTests.test_handle_db_exception
func TestHandleDBException(t *testing.T) {
	captureLogs(t)
	t.Cleanup(views.Configure(views.Config{Debug: true}))
	db := djangotest.NewDB(t)
	_, err := db.Exec(t.Context(), "INVALID SQL")
	if err == nil {
		t.Fatal("INVALID SQL ran without an error")
	}
	rec := httptest.NewRecorder()
	views.ServeError(rec, httptest.NewRequest(http.MethodGet, "/", nil), nil, err)
	djangotest.AssertEqual(t, rec.Code, http.StatusInternalServerError)
	if want := fmt.Sprintf("%T at /", err); !strings.Contains(rec.Body.String(), want) {
		t.Errorf("the page does not contain %q:\n%s", want, rec.Body.String())
	}
}

// The tests of NonDjangoTemplatesDebugViewTests run with an engine without
// templates, where Django configures the dummy TemplateStrings backend. The
// debug pages do not use the engine of the project.

// Go: as in TestDebug400, the test looks for the summary of the page.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::NonDjangoTemplatesDebugViewTests.test_400
func TestNonDjangoTemplates400(t *testing.T) {
	logs := captureLogs(t)
	resp := viewTestsClient(t, memEngine(t, nil)).Get("/raises400/")
	djangotest.AssertContains(t, resp, `<header id="summary">`, djangotest.StatusCode(http.StatusBadRequest))
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// Go: as in TestDebug400, the test looks for the summary of the page.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::NonDjangoTemplatesDebugViewTests.test_400_bad_request
func TestNonDjangoTemplates400BadRequest(t *testing.T) {
	logs := captureLogs(t)
	resp := viewTestsClient(t, memEngine(t, nil)).Get("/raises400_bad_request/")
	djangotest.AssertContains(t, resp, `<header id="summary">`, djangotest.StatusCode(http.StatusBadRequest))
	want := []string{"Malformed request syntax: /raises400_bad_request/"}
	if got := logs.messages(slog.LevelWarn); !slices.Equal(got, want) {
		t.Errorf("warning log = %q, want %q", got, want)
	}
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonDjangoTemplatesDebugViewTests.test_403
func TestNonDjangoTemplates403(t *testing.T) {
	captureLogs(t)
	resp := viewTestsClient(t, memEngine(t, nil)).Get("/raises403/")
	djangotest.AssertContains(t, resp, "<h1>403 Forbidden</h1>", djangotest.StatusCode(http.StatusForbidden))
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonDjangoTemplatesDebugViewTests.test_404
func TestNonDjangoTemplates404(t *testing.T) {
	resp := viewTestsClient(t, memEngine(t, nil)).Get("/raises404/")
	djangotest.AssertStatus(t, resp, http.StatusNotFound)
}

// Go: the page has no source context blocks of frames, so the test looks
// for its heading.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::NonDjangoTemplatesDebugViewTests.test_template_not_found_error
func TestNonDjangoTemplatesTemplateNotFoundError(t *testing.T) {
	logs := captureLogs(t)
	resp := templateDoesNotExistClient(t, memEngine(t, nil)).Get("/raises_template_does_not_exist/notfound.html")
	djangotest.AssertContains(t, resp, "TemplateDoesNotExist at /raises_template_does_not_exist/notfound.html",
		djangotest.StatusCode(http.StatusInternalServerError))
	if got := logs.messages(slog.LevelError); len(got) != 1 {
		t.Errorf("error log = %q, want one record", got)
	}
}

// No Django test exists: with Config.Debug off a 400 and a 500 keep the
// 400.html and the 500.html of the project and show nothing of the error,
// and a 403 is logged as Django logs it.
func TestTechnical500OnlyWithDebug(t *testing.T) {
	t.Cleanup(views.Configure(views.Config{}))
	logs := captureLogs(t)
	e := memEngine(t, map[string]string{"400.html": "bad request", "500.html": "server error"})
	c := djangotest.NewClient(t, urls.NewRouter(
		urls.Path("raises400_bad_request/", views.Handler(e, raises400BadRequest), ""),
		urls.Path("raises500/", views.Handler(e, raises500), ""),
		urls.Path("raises403/", views.Handler(e, raises403), ""),
	))
	resp := c.Get("/raises400_bad_request/")
	djangotest.AssertContains(t, resp, "bad request", djangotest.StatusCode(http.StatusBadRequest))
	djangotest.AssertNotContains(t, resp, "Malformed", djangotest.StatusCode(http.StatusBadRequest))
	resp = c.Get("/raises500/")
	djangotest.AssertContains(t, resp, "server error", djangotest.StatusCode(http.StatusInternalServerError))
	djangotest.AssertNotContains(t, resp, "boom", djangotest.StatusCode(http.StatusInternalServerError))
	c.Get("/raises403/")
	want := []string{"Malformed request syntax: /raises400_bad_request/", "Forbidden (Permission denied): /raises403/"}
	if got := logs.messages(slog.LevelWarn); !slices.Equal(got, want) {
		t.Errorf("warning log = %q, want %q", got, want)
	}
}
