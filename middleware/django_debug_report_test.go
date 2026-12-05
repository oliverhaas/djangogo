package middleware_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports from Django's
// tests/view_tests/tests/test_debug.py about reports without a panic and
// about SafeExceptionReporterFilter. A report without a request, or without
// an exception, is the report of a logged record that AdminEmailHandler
// mails, or the page of TechnicalErrorPage without an error. The tests that
// mail use the global mail settings and outbox and must not run in parallel.

// noExceptionPage serves /test_view/ with a view that writes the page of
// TechnicalErrorPage without an error, Django's ExceptionReporter(request,
// None, None, None).
func noExceptionPage(t *testing.T, opts ...djangotest.RequestOption) *djangotest.Response {
	t.Helper()
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{})
	})
	return djangotest.NewClient(t, view).Get("/test_view/", opts...)
}

// recordReport logs msg with attrs at the error level to an
// AdminEmailHandler with IncludeHTML, as a record of the request r, or of no
// request when r is nil, and returns the plain text and the HTML report of
// the mail. Django builds an ExceptionReporter from a message and no
// exception for the same report.
func recordReport(t *testing.T, r *http.Request, msg string, attrs ...any) (text, html string) {
	t.Helper()
	mailTo(t, []string{"admin@example.com"}, nil, "")
	h := &middleware.AdminEmailHandler{IncludeHTML: true}
	if r == nil {
		slog.New(h).Error(msg, attrs...)
	} else {
		logRequestError(h, r, msg, attrs...)
	}
	m := outbox(t)
	if len(m.Alternatives) != 1 {
		t.Fatalf("got %d alternatives, want 1", len(m.Alternatives))
	}
	return m.Body, m.Alternatives[0].Content
}

// assertReport checks that report holds each of want and none of absent.
func assertReport(t *testing.T, report string, want, absent []string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(report, s) {
			t.Errorf("the report lacks %q", s)
		}
	}
	for _, s := range absent {
		if strings.Contains(report, s) {
			t.Errorf("the report has %q", s)
		}
	}
}

// Go: a report without a request is the report of a logged error that
// belongs to no request, which AdminEmailHandler mails. The error carries no
// stack trace, so the traceback has the frame "Traceback: None", where
// Django's has the frames of the exception.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_no_request
func TestNoRequest(t *testing.T) {
	_, html := recordReport(t, nil, "message", "error", errors.New("Can't find my keys"))
	djangotest.AssertInHTML(t, "<h1>*errors.errorString</h1>", html)
	assertReport(t, html, []string{
		`<pre class="exception_value">Can&#x27;t find my keys</pre>`,
		`<th scope="row">Exception Type:</th>`,
		`<th scope="row">Exception Value:</th>`,
		"<h2>Traceback ",
		"<h2>Request information</h2>",
		"<p>Request data not supplied</p>",
	}, []string{
		`<th scope="row">Request Method:</th>`,
		`<th scope="row">Request URL:</th>`,
		`<h3 id="user-info">USER</h3>`,
	})
}

// Go: the plain text report of a logged error without a request, as in
// TestNoRequest. Without a stack trace it has neither the traceback nor the
// lines "Exception Type:" and "Exception Value:" below it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_no_request
func TestPlainTextNoRequest(t *testing.T) {
	text, _ := recordReport(t, nil, "message", "error", errors.New("Can't find my keys"))
	assertReport(t, text, []string{
		"*errors.errorString",
		"Can't find my keys",
		"Request data not supplied",
	}, []string{"Request Method:", "Request URL:", "USER:"})
}

// Go: TechnicalErrorPage without an error stands for ExceptionReporter
// without an exception.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_no_exception
func TestNoException(t *testing.T) {
	resp := noExceptionPage(t)
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	html := resp.Content()
	djangotest.AssertInHTML(t, "<h1>Report at /test_view/</h1>", html)
	assertReport(t, html, []string{
		`<pre class="exception_value">No exception message supplied</pre>`,
		`<th scope="row">Request Method:</th>`,
		`<th scope="row">Request URL:</th>`,
		"<h2>Request information</h2>",
	}, []string{
		`<th scope="row">Exception Type:</th>`,
		`<th scope="row">Exception Value:</th>`,
		"<h2>Traceback ",
		"<p>Request data not supplied</p>",
	})
}

// Go: Django only renders the text. Here the page is checked as well.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_no_exception
func TestPlainTextNoException(t *testing.T) {
	resp := noExceptionPage(t, plainText)
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	assertReport(t, resp.Content(), []string{
		"Report at /test_view/\nNo exception message supplied\n",
		"Request Method: GET",
	}, []string{"Exception Type:", "Traceback"})
}

// Go: the message is the message of a record of the request without an
// error, which AdminEmailHandler mails, as Django's handler passes the
// message of a record without exc_info to ExceptionReporter. The record has
// no stack trace, so the traceback has the frame "Traceback: None", as
// Django's has.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_request_and_message
func TestRequestAndMessage(t *testing.T) {
	_, html := recordReport(t, httptest.NewRequest(http.MethodGet, "/test_view/", nil), "I'm a little teapot")
	djangotest.AssertInHTML(t, "<h1>Report at /test_view/</h1>", html)
	assertReport(t, html, []string{
		`<pre class="exception_value">I&#x27;m a little teapot</pre>`,
		`<th scope="row">Request Method:</th>`,
		`<th scope="row">Request URL:</th>`,
		"<h2>Traceback ",
		"<h2>Request information</h2>",
	}, []string{
		`<th scope="row">Exception Type:</th>`,
		`<th scope="row">Exception Value:</th>`,
		"<p>Request data not supplied</p>",
	})
}

// Go: the plain text report of the record of TestRequestAndMessage. Django
// only renders it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_request_and_message
func TestPlainTextRequestAndMessage(t *testing.T) {
	text, _ := recordReport(t, httptest.NewRequest(http.MethodGet, "/test_view/", nil), "I'm a little teapot")
	assertReport(t, text, []string{
		"Report at /test_view/\nI'm a little teapot\n",
		"Request Method: GET",
	}, []string{"Exception Type:", "Request data not supplied"})
}

// Go: the message is the message of a record without a request and without
// an error. The traceback has the frame "Traceback: None", as in
// TestRequestAndMessage.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_message_only
func TestMessageOnly(t *testing.T) {
	_, html := recordReport(t, nil, "I'm a little teapot")
	djangotest.AssertInHTML(t, "<h1>Report</h1>", html)
	assertReport(t, html, []string{
		`<pre class="exception_value">I&#x27;m a little teapot</pre>`,
		"<h2>Traceback ",
		"<h2>Request information</h2>",
		"<p>Request data not supplied</p>",
	}, []string{
		`<th scope="row">Request Method:</th>`,
		`<th scope="row">Request URL:</th>`,
		`<th scope="row">Exception Type:</th>`,
		`<th scope="row">Exception Value:</th>`,
	})
}

// Go: the plain text report of the record of TestMessageOnly. Django only
// renders it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_message_only
func TestPlainTextMessageOnly(t *testing.T) {
	text, _ := recordReport(t, nil, "I'm a little teapot")
	assertReport(t, text, []string{
		"Report\nI'm a little teapot\n",
		"Request data not supplied",
	}, []string{"Request Method:", "Exception Type:"})
}

// Go: Python exceptions have notes, Go errors have not. errors.Join stands
// for them: a joined error shows its parts on lines of their own, below the
// heading and in the summary table, escaped, and as they are on the plain
// text page.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_exception_with_notes
func TestExceptionWithNotes(t *testing.T) {
	err := errors.Join(errors.New("Oops"), errors.New("First Note"), errors.New("Second Note"),
		errors.New("<script>alert(1);</script>"))
	c := djangotest.NewClient(t, technical500(raises500(err)))
	resp := c.Get("/test_view/")
	escaped := "Oops\nFirst Note\nSecond Note\n&lt;script&gt;alert(1);&lt;/script&gt;"
	djangotest.AssertContains(t, resp, `<pre class="exception_value">`+escaped+"</pre>", djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp, `<th scope="row">Exception Value:</th><td><pre>`+escaped+"</pre></td>",
		djangotest.StatusCode(500))
	djangotest.AssertNotContains(t, resp, "<script>alert", djangotest.StatusCode(500))

	resp = c.Get("/test_view/", plainText)
	djangotest.AssertContains(t, resp,
		"Exception Value: Oops\nFirst Note\nSecond Note\n<script>alert(1);</script>", djangotest.StatusCode(500))
}

// Go: Django shows the bytes that are not UTF-8 in the repr of the exception
// and of a local variable as escapes. Go has no frame variables, and the page
// shows each byte of the panic value that is not UTF-8 as U+FFFD.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_non_utf8_values_handling
func TestNonUTF8ValuesHandling(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500(errors.New("EXC\xe9EXC")))).Get("/test_view/")
	djangotest.AssertContains(t, resp, "EXC�EXC", djangotest.StatusCode(500))
}

// oomError is an error whose message cannot be formatted, the port of
// OomOutput.
type oomError struct{}

// Error panics, as the repr of OomOutput raises MemoryError.
func (oomError) Error() string { panic("OOM") }

// Go: Django formats a local variable whose repr raises. Go has no frame
// variables: the panic value is the one whose Error method panics, and the
// page shows what fmt makes of it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_unprintable_values_handling
func TestUnprintableValuesHandling(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500(oomError{}))).Get("/test_view/")
	djangotest.AssertContains(t, resp,
		`<pre class="exception_value">%!v(PANIC=Error method: OOM)</pre>`, djangotest.StatusCode(500))
}

// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_sharing_traceback: the page has no form to share the traceback on dpaste.com.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_eol_support: the page shows no source lines read from files.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_suppressed_context: Go errors have no suppressed context (raise ... from None).
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_innermost_exception_without_traceback: a Go error carries no traceback of its own.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_mid_stack_exception_without_traceback: a Go error carries no traceback of its own.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_reporting_of_nested_exceptions: the page shows the message of a wrapped error, which holds the messages of its causes, and lists no chain of exceptions.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_highlight_error_position: Go has no column positions of expressions (co_positions).
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_reporting_frames_without_source: the page shows no source lines of frames.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_reporting_frames_source_not_match: the page shows no source lines of frames.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_reporting_frames_for_cyclic_reference: Go errors have no __cause__ chains that can form a cycle.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_local_variable_escaping: Go has no frame variables.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_too_large_values_handling: Go has no frame variables to trim.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_encoding_error: the page has no Unicode error hint, as UnicodeError has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_unfrozen_importlib: Python import machinery.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_ignore_traceback_evaluation_exceptions: Go has no lazy frame values to evaluate.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_template_encoding: the built-in page is built in Go code, not read from a template file; an ExceptionReporter that renders templates reads them through its template engine.
// No Go counterpart: tests/view_tests/tests/test_debug.py::CallableSettingWrapperTests.test_repr: the page shows a function setting by its type and never calls it, without a wrapper.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_callable_settings_forbidding_to_set_attributes: Python __slots__.

// Go: the user function of the request returns an error, where the str of
// Django's request.user raises. The test reads the HTML and the plain text
// page of TechnicalErrorPage, where Django's reads the reporter.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_exception_fetching_user
func TestExceptionFetchingUser(t *testing.T) {
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = middleware.WithReportUser(r, func(context.Context) (string, error) {
			return "", errors.New("the database is unavailable")
		})
		middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{Err: errors.New("Oops")})
	})
	c := djangotest.NewClient(t, view)
	html := c.Get("/test_view/").Content()
	djangotest.AssertInHTML(t, "<h1>*errors.errorString at /test_view/</h1>", html)
	assertReport(t, html, []string{
		`<pre class="exception_value">Oops</pre>`,
		`<h3 id="user-info">USER</h3>`,
		"<p>[unable to retrieve the current user]</p>",
	}, nil)
	text := c.Get("/test_view/", djangotest.Header("Accept", "text/plain")).Content()
	assertReport(t, text, []string{"USER: [unable to retrieve the current user]"}, nil)
}

// The port of PlainTextReportTests.test_template_exception is
// TestPlainTextTemplateException in the views package, which fills the
// TemplateInfo of the page from the error of a template.

// No Django test exists: the section "Error during template rendering" of
// the HTML page escapes the template source and the message, highlights the
// tag on the line of the error, and marks a table whose last lines are left
// out; the plain text page shows the same lines.
func TestTemplateInfoSection(t *testing.T) {
	info := &middleware.TemplateInfo{
		Name:    "/srv/templates/page.html",
		Message: "Invalid filter: '<x>'",
		Line:    2,
		SourceLines: []middleware.TemplateSourceLine{
			{Number: 1, Text: "<p>\n"},
			{Number: 2, Text: "{{ a|<x> }} & more\n"},
		},
		Before: "", During: "{{ a|<x> }}", After: " & more\n",
		Top: 1, Bottom: 3, Total: 20,
	}
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{Err: errors.New("render failed"), Template: info})
	})
	c := djangotest.NewClient(t, view)
	assertReport(t, c.Get("/page/").Content(), []string{
		`<div id="template">`,
		"In template <code>/srv/templates/page.html</code>, error at line <strong>2</strong>",
		"<h3>Invalid filter: &#x27;&lt;x&gt;&#x27;</h3>",
		`<table class="source cut-bottom">`,
		`<tr><th scope="row">1</th><td>&lt;p&gt;` + "\n</td></tr>",
		`<tr class="error"><th scope="row">2</th><td><span class="specific">{{ a|&lt;x&gt; }}</span> &amp; more` + "\n</td></tr>",
	}, []string{"cut-top"})
	assertReport(t, c.Get("/page/", plainText).Content(), []string{
		"\nTemplate error:\nIn template /srv/templates/page.html, error at line 2\n" +
			"   Invalid filter: '<x>'\n   1 : <p>\n   2 :  {{ a|<x> }}  & more\n\n",
	}, nil)
}

// sensitiveSettings is ExceptionReporterFilterTests.sensitive_settings.
var sensitiveSettings = []string{
	"SECRET_KEY",
	"SECRET_KEY_FALLBACKS",
	"PASSWORD",
	"API_KEY",
	"SOME_TOKEN",
	"MY_AUTH",
}

// settingsPage gets /raises500/ through Recover with Debug and the settings,
// Django's client.get("/raises500/") under self.settings(DEBUG=True, ...).
func settingsPage(t *testing.T, settings map[string]any) *djangotest.Response {
	t.Helper()
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:    true,
		Log:      io.Discard,
		Settings: func() map[string]any { return settings },
	})(raises500("boom"))
	return djangotest.NewClient(t, handler).Get("/raises500/")
}

// Go: the settings are the Settings option of Recover, which an application
// fills from its conf.Settings, where Django overrides them.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_sensitive_settings
func TestSensitiveSettings(t *testing.T) {
	for _, setting := range sensitiveSettings {
		t.Run(setting, func(t *testing.T) {
			resp := settingsPage(t, map[string]any{setting: "should not be displayed"})
			djangotest.AssertNotContains(t, resp, "should not be displayed", djangotest.StatusCode(500))
			djangotest.AssertInHTML(t, debugRow(setting, cleansedSubstitute), resp.Content())
		})
	}
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_settings_with_sensitive_keys
func TestSettingsWithSensitiveKeys(t *testing.T) {
	for _, setting := range sensitiveSettings {
		t.Run(setting, func(t *testing.T) {
			resp := settingsPage(t, map[string]any{"FOOBAR": map[string]any{
				setting:     "should not be displayed",
				"recursive": map[string]any{setting: "should not be displayed"},
			}})
			djangotest.AssertNotContains(t, resp, "should not be displayed", djangotest.StatusCode(500))
			djangotest.AssertContains(t, resp, "<td>FOOBAR</td>", djangotest.StatusCode(500))
		})
	}
}

// Go: a function stands for a callable setting. The page shows its type.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_callable_settings
func TestCallableSettings(t *testing.T) {
	resp := settingsPage(t, map[string]any{"FOOBAR": func() string { return "This should not be displayed" }})
	djangotest.AssertNotContains(t, resp, "This should not be displayed", djangotest.StatusCode(500))
	djangotest.AssertInHTML(t, `<td>FOOBAR</td><td class="code"><pre>func() string</pre></td>`, resp.Content())
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_dict_setting_with_non_str_key
func TestDictSettingWithNonStrKey(t *testing.T) {
	resp := settingsPage(t, map[string]any{"FOOBAR": map[int]any{42: nil}})
	djangotest.AssertContains(t, resp, "FOOBAR", djangotest.StatusCode(500))
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_setting_recurses_in_dictionary
func TestCleanseSettingRecursesInDictionary(t *testing.T) {
	var f middleware.ExceptionReporterFilter
	initial := map[string]any{"login": "cooper", "password": "secret"}
	djangotest.AssertEqual[any](t, f.CleanseSetting("SETTING_NAME", initial),
		map[string]any{"login": "cooper", "password": cleansedSubstitute})
}

// Go: an array stands for the tuple key. A map whose keys are not strings is
// returned as a map[any]any.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_setting_recurses_in_dictionary_with_non_string_key
func TestCleanseSettingRecursesInDictionaryWithNonStringKey(t *testing.T) {
	var f middleware.ExceptionReporterFilter
	initial := map[[2]any]map[string]any{{"localhost", 8000}: {"login": "cooper", "password": "secret"}}
	djangotest.AssertEqual[any](t, f.CleanseSetting("SETTING_NAME", initial), map[any]any{
		[2]any{"localhost", 8000}: map[string]any{"login": "cooper", "password": cleansedSubstitute},
	})
}

// Go: an array stands for a tuple. CleanseSetting returns a []any for a
// slice and for an array alike, where Django keeps the tuple.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_setting_recurses_in_list_tuples
func TestCleanseSettingRecursesInListTuples(t *testing.T) {
	var f middleware.ExceptionReporterFilter
	initial := []map[string]any{
		{
			"login":    "cooper",
			"password": "secret",
			"apps": [2]map[string]any{
				{"name": "app1", "api_key": "a06b-c462cffae87a"},
				{"name": "app2", "api_key": "a9f4-f152e97ad808"},
			},
			"tokens": []string{"98b37c57-ec62-4e39", "8690ef7d-8004-4916"},
		},
		{"SECRET_KEY": "c4d77c62-6196-4f17-a06b-c462cffae87a"},
	}
	cleansed := []any{
		map[string]any{
			"login":    "cooper",
			"password": cleansedSubstitute,
			"apps": []any{
				map[string]any{"name": "app1", "api_key": cleansedSubstitute},
				map[string]any{"name": "app2", "api_key": cleansedSubstitute},
			},
			"tokens": cleansedSubstitute,
		},
		map[string]any{"SECRET_KEY": cleansedSubstitute},
	}
	djangotest.AssertEqual[any](t, f.CleanseSetting("SETTING_NAME", initial), cleansed)
	djangotest.AssertEqual[any](t, f.CleanseSetting("SETTING_NAME", [2]map[string]any{initial[0], initial[1]}), cleansed)
}

// No Django test exists: a struct setting, as conf.Database, is shown as the
// map of its exported fields, each cleansed under its name, a pointer as what
// it points to, and a list of plain values as it is.
func TestCleanseSettingStruct(t *testing.T) {
	type database struct {
		Name     string
		Password string
		Options  map[string]any
	}
	db := database{Name: "app", Password: "secret", Options: map[string]any{"sslkey": "key.pem", "port": 5432}}
	want := map[string]any{
		"Name":     "app",
		"Password": cleansedSubstitute,
		"Options":  map[string]any{"sslkey": cleansedSubstitute, "port": 5432},
	}
	var f middleware.ExceptionReporterFilter
	djangotest.AssertEqual[any](t, f.CleanseSetting("DATABASES", map[string]database{"default": db}),
		map[string]any{"default": want})
	djangotest.AssertEqual[any](t, f.CleanseSetting("DATABASE", &db), want)
	djangotest.AssertEqual[any](t, f.CleanseSetting("NAMES", []string{"a", "b"}), []string{"a", "b"})
}

// customFilter is the port of CustomExceptionReporterFilter.
var customFilter = middleware.ExceptionReporterFilter{
	CleansedSubstitute: "XXXXXXXXXXXXXXXXXXXX",
	HiddenSettings:     regexp.MustCompile(`(?i)PASS|DATABASE`),
}

// Go: the filter is the Filter option of Recover, where Django names a
// subclass in DEFAULT_EXCEPTION_REPORTER_FILTER. The page uses it for the
// settings and for the request data.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::CustomExceptionReporterFilterTests.test_setting_allows_custom_subclass
func TestSettingAllowsCustomFilter(t *testing.T) {
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:  true,
		Log:    io.Discard,
		Filter: &customFilter,
		Settings: func() map[string]any {
			return map[string]any{"DATABASE_URL": "super_secret", "API_KEY": "not hidden"}
		},
	})(raises500("boom"))
	resp := djangotest.NewClient(t, handler).Get("/raises500/?database_url=super_secret")
	djangotest.AssertNotContains(t, resp, "super_secret", djangotest.StatusCode(500))
	html := resp.Content()
	djangotest.AssertInHTML(t, debugRow("DATABASE_URL", customFilter.CleansedSubstitute), html)
	djangotest.AssertInHTML(t, debugRow("database_url", customFilter.CleansedSubstitute), html)
	djangotest.AssertInHTML(t, debugRow("API_KEY", "not hidden"), html)
}

// Ported from Django: tests/view_tests/tests/test_debug.py::CustomExceptionReporterFilterTests.test_cleansed_substitute_override
func TestCleansedSubstituteOverride(t *testing.T) {
	djangotest.AssertEqual[any](t, customFilter.CleanseSetting("password", "super_secret"), "XXXXXXXXXXXXXXXXXXXX")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::CustomExceptionReporterFilterTests.test_hidden_settings_override
func TestHiddenSettingsOverride(t *testing.T) {
	djangotest.AssertEqual[any](t, customFilter.CleanseSetting("database_url", "super_secret"), "XXXXXXXXXXXXXXXXXXXX")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_non_html_response_encoding
func TestNonHTMLResponseEncoding(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("boom"))).Get("/raises500/",
		djangotest.Header("Accept", "application/json"))
	djangotest.AssertEqual(t, resp.Header.Get("Content-Type"), "text/plain; charset=utf-8")
}
