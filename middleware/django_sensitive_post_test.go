package middleware_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports from Django's
// tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests and
// NonHTMLResponseExceptionReporterFilter. Django's views call
// technical_500_response and log the error to the django logger, whose
// AdminEmailHandler includes HTML. Here the views run inside Recover, whose
// Debug is the DEBUG setting, and LogHandler with an AdminEmailHandler. Go
// has no frame variables, so the checks of sensitive_variables have no
// counterpart. They use the global mail settings and outbox and must not run
// in parallel.

// breakfastData is ExceptionReportTestMixin.breakfast_data. Go: the names end
// in "-field" instead of "-key": djangogo hides the values of names with
// "key" in any case, as Django hides settings.
var breakfastData = url.Values{
	"sausage-field":     {"sausage-value"},
	"baked-beans-field": {"baked-beans-value"},
	"hash-brown-field":  {"hash-brown-value"},
	"bacon-field":       {"bacon-value"},
}

// nonSensitiveView is the port of non_sensitive_view: it logs an error of
// the request (send_log) and writes the technical 500 page.
var nonSensitiveView = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	err := errors.New("breakfast")
	middleware.LogRequestError(r, "Internal Server Error: "+r.URL.Path, "status", 500, "error", err)
	middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{Err: err})
})

// sensitiveView is the port of sensitive_view.
var sensitiveView = middleware.SensitivePostParameters("bacon-field", "sausage-field")(nonSensitiveView)

// paranoidView is the port of paranoid_view.
var paranoidView = middleware.SensitivePostParameters()(nonSensitiveView)

// breakfastReport posts breakfastData to view with the Debug setting debug
// and returns the response and the plain text and HTML bodies of the mail to
// the admins. accept is the Accept header of the request.
func breakfastReport(t *testing.T, view http.Handler, debug bool, accept string) (page, text, html string) {
	t.Helper()
	mailTo(t, []string{"admin@example.com"}, nil, "")
	h := middleware.LogHandler(&middleware.AdminEmailHandler{IncludeHTML: true})(
		middleware.Recover(middleware.RecoverOptions{Debug: debug})(view))
	r := httptest.NewRequest(http.MethodPost, "/some_url/", strings.NewReader(breakfastData.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	m := outbox(t)
	if len(m.Alternatives) != 1 {
		t.Fatalf("got %d alternatives, want 1", len(m.Alternatives))
	}
	return w.Body.String(), m.Body, m.Alternatives[0].Content
}

// checkBreakfast checks that each report shows every name of breakfastData
// and the value of each name unless hidden names it.
func checkBreakfast(t *testing.T, reports map[string]string, hidden ...string) {
	t.Helper()
	for what, report := range reports {
		for name, values := range breakfastData {
			if !strings.Contains(report, name) {
				t.Errorf("%s: the name %q is missing:\n%s", what, name, report)
			}
			shown := strings.Contains(report, values[0])
			if want := !slices.Contains(hidden, name); shown != want {
				t.Errorf("%s: the value of %q shown %v, want %v:\n%s", what, name, shown, want, report)
			}
		}
	}
}

// verifyBreakfast posts breakfastData to view with Debug on and off and
// checks the page and the mail: with Debug every value is shown, without it
// the values of hidden are not.
func verifyBreakfast(t *testing.T, view http.Handler, accept string, hidden ...string) {
	t.Helper()
	page, text, html := breakfastReport(t, view, true, accept)
	checkBreakfast(t, map[string]string{"debug page": page, "debug mail": text, "debug HTML mail": html})
	page, text, html = breakfastReport(t, view, false, accept)
	checkBreakfast(t, map[string]string{"page": page, "mail": text, "HTML mail": html}, hidden...)
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_non_sensitive_request
func TestNonSensitiveRequest(t *testing.T) {
	verifyBreakfast(t, nonSensitiveView, "")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_sensitive_request
func TestSensitiveRequest(t *testing.T) {
	verifyBreakfast(t, sensitiveView, "", "sausage-field", "bacon-field")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_paranoid_request
func TestParanoidRequest(t *testing.T) {
	verifyBreakfast(t, paranoidView, "", "sausage-field", "baked-beans-field", "hash-brown-field", "bacon-field")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_non_sensitive_request
func TestNonHTMLNonSensitiveRequest(t *testing.T) {
	verifyBreakfast(t, nonSensitiveView, "application/json")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_sensitive_request
func TestNonHTMLSensitiveRequest(t *testing.T) {
	verifyBreakfast(t, sensitiveView, "application/json", "sausage-field", "bacon-field")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_paranoid_request
func TestNonHTMLParanoidRequest(t *testing.T) {
	verifyBreakfast(t, paranoidView, "application/json", "sausage-field", "baked-beans-field", "hash-brown-field", "bacon-field")
}

// customExceptionReporterFilterView is the port of
// custom_exception_reporter_filter_view: a paranoid view that sets a filter
// on its request that shows the POST values. Go: the filter is not active,
// where Django's UnsafeExceptionReporterFilter returns the POST data
// without filtering it.
var customExceptionReporterFilterView = middleware.SensitivePostParameters()(
	http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = middleware.WithExceptionReporterFilter(r, middleware.ExceptionReporterFilter{
			IsActive: func(*http.Request) bool { return false },
		})
		nonSensitiveView.ServeHTTP(w, r)
	}))

// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_custom_exception_reporter_filter
func TestCustomExceptionReporterFilter(t *testing.T) {
	verifyBreakfast(t, customExceptionReporterFilterView, "")
}

// Ported from Django: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_custom_exception_reporter_filter
func TestNonHTMLCustomExceptionReporterFilter(t *testing.T) {
	verifyBreakfast(t, customExceptionReporterFilterView, "application/json")
}

// No Django test exists: a panic inside Recover without Debug hides the
// marked values in the mail, and the mark of a view inside reaches the
// report of Recover.
func TestSensitivePostParametersPanic(t *testing.T) {
	view := middleware.SensitivePostParameters("bacon-field", "sausage-field")(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("breakfast") }))
	mailTo(t, []string{"admin@example.com"}, nil, "")
	h := middleware.LogHandler(&middleware.AdminEmailHandler{IncludeHTML: true})(
		middleware.Recover(middleware.RecoverOptions{Log: io.Discard})(view))
	r := httptest.NewRequest(http.MethodPost, "/some_url/", strings.NewReader(breakfastData.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(httptest.NewRecorder(), r)
	m := outbox(t)
	checkBreakfast(t, map[string]string{"mail": m.Body, "HTML mail": m.Alternatives[0].Content},
		"sausage-field", "bacon-field")
}

// No Django test exists: inside Recover the page of a panic comes from the
// reporter that the view set with WithExceptionReporter, and the mail from
// the Reporter option with IsEmail, as Django's AdminEmailHandler keeps its
// reporter_class.
func TestExceptionReporterPanic(t *testing.T) {
	report := func(name string) func(*middleware.ExceptionReport) string {
		return func(rep *middleware.ExceptionReport) string {
			return fmt.Sprintf("%s: %s %s %v %s", name, rep.Type, rep.Value, rep.IsEmail, rep.Request.URL.Path)
		}
	}
	view := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Recover keeps the reporter for the one request, as Django's view
		// sets an attribute of its request object.
		middleware.WithExceptionReporter(r, middleware.ExceptionReporter{HTML: report("request")})
		panic("breakfast")
	})
	mailTo(t, []string{"admin@example.com"}, nil, "")
	h := middleware.LogHandler(&middleware.AdminEmailHandler{IncludeHTML: true})(
		middleware.Recover(middleware.RecoverOptions{
			Debug:    true,
			Log:      io.Discard,
			Reporter: middleware.ExceptionReporter{HTML: report("html"), Text: report("text")},
		})(view))
	r := httptest.NewRequest(http.MethodGet, "/some_url/", nil)
	r.Header.Set("Accept", "text/html")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if want := "request: string breakfast false /some_url/"; w.Body.String() != want {
		t.Errorf("page = %q, want %q", w.Body.String(), want)
	}
	m := outbox(t)
	if want := "Internal Server Error: /some_url/\n\ntext: string breakfast true /some_url/"; m.Body != want {
		t.Errorf("mail = %q, want %q", m.Body, want)
	}
	if want := "html: string breakfast true /some_url/"; m.Alternatives[0].Content != want {
		t.Errorf("HTML mail = %q, want %q", m.Alternatives[0].Content, want)
	}
}

// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_multivalue_dict_key_error: the reports show no frame variables, so sensitive_variables has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_sensitive_method: the reports show no frame variables, so sensitive_variables has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_sensitive_function_arguments: the reports show no frame variables, so sensitive_variables has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_sensitive_function_keyword_arguments: the reports show no frame variables, so sensitive_variables has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_async_sensitive_request: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_async_sensitive_nested_request: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_async_sensitive_method: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_async_sensitive_method_nested: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_async_sensitive_request: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::NonHTMLResponseExceptionReporterFilter.test_async_sensitive_request_nested: there are no async views.
// No Go counterpart: tests/view_tests/tests/test_debug.py::DecoratorsTests.test_sensitive_variables_not_called: Go has no frame variables, so sensitive_variables has no counterpart.
// No Go counterpart: tests/view_tests/tests/test_debug.py::DecoratorsTests.test_sensitive_post_parameters_not_called: the Go types reject SensitivePostParameters without a call at compile time.
// No Go counterpart: tests/view_tests/tests/test_debug.py::DecoratorsTests.test_sensitive_post_parameters_http_request: the Go types reject a view without an *http.Request at compile time.
