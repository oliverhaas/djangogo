package djangogo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports from Django's tests/logging_tests/tests.py
// that send requests through the whole application. Django logs to its
// django.request and django.security loggers; the application logs with the
// default slog logger, and Recover writes a panic to Application.Err.

// logRecorder is a slog.Handler that keeps the records.
type logRecorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (*logRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (h *logRecorder) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *logRecorder) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *logRecorder) WithGroup(string) slog.Handler { return h }

// atLeast returns the records at level or above, the records Django's
// assertLogs sees for that level.
func (h *logRecorder) atLeast(level slog.Level) []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []slog.Record
	for _, r := range h.records {
		if r.Level >= level {
			out = append(out, r)
		}
	}
	return out
}

// captureSlog routes the default slog logger into the returned recorder for
// the duration of the test. Tests using it must not run in parallel.
func captureSlog(t *testing.T) *logRecorder {
	t.Helper()
	previous := slog.Default()
	rec := &logRecorder{}
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return rec
}

// errUncaught is the port of logging_tests.views.UncaughtException.
var errUncaught = errors.New("Uncaught exception") //nolint:revive,staticcheck // Django's message

// internalServerError is logging_tests.views.internal_server_error: a 500
// response, or one with the status of the status query parameter.
func internalServerError(w http.ResponseWriter, r *http.Request) {
	status := http.StatusInternalServerError
	if s := r.URL.Query().Get("status"); s != "" {
		status, _ = strconv.Atoi(s)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, "Server Error")
}

// raising returns a view that returns err.
func raising(err error) http.Handler {
	return views.Handler(nil, func(http.ResponseWriter, *http.Request) error { return err })
}

// newLoggingApp builds the application of Django's logging_tests: Debug on,
// the views of logging_tests.urls, and the log of Recover in the returned
// buffer.
func newLoggingApp(t *testing.T) (*Application, *bytes.Buffer) {
	t.Helper()
	return newLoggingAppWith(t, conf.Settings{Debug: true, AllowedHosts: []string{djangotest.DefaultHost}})
}

// newMailingApp builds the application of newLoggingApp with Debug off and an
// admin, and makes the mail of the test go to the outbox.
func newMailingApp(t *testing.T) *Application {
	t.Helper()
	app, _ := newLoggingAppWith(t, conf.Settings{
		AllowedHosts: []string{djangotest.DefaultHost},
		Admins:       []string{"admin@example.com"},
	})
	djangotest.LocmemMail(t)
	return app
}

// newLoggingAppWith builds the application of newLoggingApp with the settings.
func newLoggingAppWith(t *testing.T, s conf.Settings) (*Application, *bytes.Buffer) {
	t.Helper()
	app := newWiredApp(t, s, routeApp{[]urls.Route{
		urls.PathFunc("innocent/", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "innocent")
		}, "innocent"),
		urls.PathFunc("redirect/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/", http.StatusFound)
		}, "redirect"),
		urls.Path("suspicious/", raising(views.SuspiciousOperation("dubious")), "suspicious"),
		urls.PathFunc("internal_server_error/", internalServerError, "internal_server_error"),
		urls.PathFunc("uncaught_exception/", func(http.ResponseWriter, *http.Request) {
			panic(errUncaught)
		}, "uncaught_exception"),
		urls.Path("permission_denied/", raising(views.PermissionDenied("")), "permission_denied"),
		urls.Path("multi_part_parser_error/",
			raising(fmt.Errorf("%w: parsing error", files.ErrMultiPartParser)), "multi_part_parser_error"),
		urls.Path("does_not_exist_raised/", raising(views.NotFound("Not Found")), "does_not_exist_raised"),
	}})
	var errLog bytes.Buffer
	app.Err = &errLog
	return app, &errLog
}

// assertLogsRequest is Django's LoggingAssertionMixin.assertLogsRequest: the
// request to path gives one record at level or above, with the message, the
// level, and the status. It returns the response.
func assertLogsRequest(t *testing.T, app *Application, path string, level slog.Level, msg string, status int) *djangotest.Response {
	t.Helper()
	logs := captureSlog(t)
	resp := djangotest.NewClient(t, app.Handler).Get(path)
	records := logs.atLeast(level)
	if len(records) != 1 {
		t.Fatalf("GET %s: got %d records at %v or above, want 1: %v", path, len(records), level, records)
	}
	record := records[0]
	djangotest.AssertEqual(t, record.Message, msg)
	djangotest.AssertEqual(t, record.Level, level)
	var got any
	record.Attrs(func(a slog.Attr) bool {
		if a.Key == "status" {
			got = a.Value.Any()
		}
		return true
	})
	djangotest.AssertEqual(t, got, any(int64(status)))
	return resp
}

// assertNoLogs checks that the request to path logs nothing.
func assertNoLogs(t *testing.T, app *Application, path string) {
	t.Helper()
	logs := captureSlog(t)
	djangotest.NewClient(t, app.Handler).Get(path)
	if records := logs.atLeast(slog.LevelDebug); len(records) != 0 {
		t.Errorf("GET %s logged %v", path, records)
	}
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_page_found_no_warning
func TestPageFoundNoWarning(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertNoLogs(t, app, "/innocent/")
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_redirect_no_warning
func TestRedirectNoWarning(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertNoLogs(t, app, "/redirect/")
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_page_not_found_warning
func TestPageNotFoundWarning(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/does_not_exist/", slog.LevelWarn, "Not Found: /does_not_exist/", http.StatusNotFound)
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_control_chars_escaped
func TestPageNotFoundControlCharsEscaped(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/%1B[1;31mNOW IN RED!!!1B[0m/", slog.LevelWarn,
		`Not Found: /\x1b[1;31mNOW IN RED!!!1B[0m/`, http.StatusNotFound)
}

// No Go counterpart: tests/logging_tests/tests.py::HandlerLoggingTests.test_async_page_not_found_warning,
// tests/logging_tests/tests.py::HandlerLoggingTests.test_async_control_chars_escaped:
// async views are out of scope.

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_page_not_found_raised
func TestPageNotFoundRaised(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/does_not_exist_raised/", slog.LevelWarn,
		"Not Found: /does_not_exist_raised/", http.StatusNotFound)
}

// Go: Recover writes the record of a panic to Application.Err, with the
// stack trace in the place of the traceback, and the slog logger gets none.
//
// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_uncaught_exception
func TestUncaughtExceptionLoggedOnce(t *testing.T) {
	app, errLog := newLoggingApp(t)
	assertNoLogs(t, app, "/uncaught_exception/")
	line, _, _ := strings.Cut(errLog.String(), "\n")
	djangotest.AssertEqual(t, line, "Internal Server Error: /uncaught_exception/")
	if !strings.Contains(errLog.String(), "Uncaught exception") {
		t.Errorf("the record lacks the panic:\n%s", errLog)
	}
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_internal_server_error
func TestInternalServerErrorLogged(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/internal_server_error/", slog.LevelError,
		"Internal Server Error: /internal_server_error/", http.StatusInternalServerError)
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_internal_server_error_599
func TestInternalServerError599Logged(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/internal_server_error/?status=599", slog.LevelError,
		"Unknown Status Code: /internal_server_error/", 599)
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_permission_denied
func TestPermissionDeniedLogged(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/permission_denied/", slog.LevelWarn,
		"Forbidden (Permission denied): /permission_denied/", http.StatusForbidden)
}

// Ported from Django: tests/logging_tests/tests.py::HandlerLoggingTests.test_multi_part_parser_error
func TestMultiPartParserErrorLogged(t *testing.T) {
	app, _ := newLoggingApp(t)
	resp := assertLogsRequest(t, app, "/multi_part_parser_error/", slog.LevelWarn,
		"Bad request (Unable to parse request body): /multi_part_parser_error/", http.StatusBadRequest)
	// Django answers with the 400 page even with DEBUG, not the technical 500 page.
	djangotest.AssertContains(t, resp, "Bad Request (400)", djangotest.StatusCode(http.StatusBadRequest))
}

// No Go counterpart: tests/logging_tests/tests.py::I18nLoggingTests.test_i18n_page_found_no_warning,
// tests/logging_tests/tests.py::I18nLoggingTests.test_i18n_page_not_found_warning:
// the LocaleMiddleware and its i18n URL patterns are out of scope.

// Go: the record of the suspicious operation is an error of the default slog
// logger, which also gets the warning "Bad Request: /suspicious/" that
// Django's django.request logger gets.
//
// Ported from Django: tests/logging_tests/tests.py::SecurityLoggerTest.test_suspicious_operation_creates_log_message
func TestSuspiciousOperationCreatesLogMessage(t *testing.T) {
	app, _ := newLoggingApp(t)
	assertLogsRequest(t, app, "/suspicious/", slog.LevelError, "dubious", http.StatusBadRequest)

	logs := captureSlog(t)
	djangotest.NewClient(t, app.Handler).Get("/suspicious/")
	records := logs.atLeast(slog.LevelWarn)
	messages := make([]string, 0, len(records))
	for _, r := range records {
		messages = append(messages, r.Level.String()+" "+r.Message)
	}
	djangotest.AssertEqual(t, strings.Join(messages, "\n"), "ERROR dubious\nWARN Bad Request: /suspicious/")
}

// No Go counterpart: tests/logging_tests/tests.py::SecurityLoggerTest.test_suspicious_operation_uses_sublogger.
// slog has no logger per class of error, and a DisallowedHost is answered by
// the AllowedHosts middleware, not raised by a view.

// Go: the type of the error is its Django name, which the record carries.
//
// Ported from Django: tests/logging_tests/tests.py::SecurityLoggerTest.test_suspicious_email_admins
func TestSuspiciousOperationEmailsAdmins(t *testing.T) {
	app := newMailingApp(t)
	djangotest.NewClient(t, app.Handler).Get("/suspicious/")
	outbox := mail.Outbox()
	if len(outbox) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(outbox))
	}
	djangotest.AssertEqual(t, outbox[0].To, []string{"admin@example.com"})
	if !strings.Contains(outbox[0].Body, "SuspiciousOperation at /suspicious/") {
		t.Errorf("body:\n%s", outbox[0].Body)
	}
}

// Go: the application adds the AdminEmailHandler only without Debug, where
// Django's mail_admins handler has the RequireDebugFalse filter.
//
// Ported from Django: tests/logging_tests/tests.py::LoggingFiltersTest.test_require_debug_false_filter
func TestAdminEmailsRequireDebugFalse(t *testing.T) {
	for _, debug := range []bool{true, false} {
		app, _ := newLoggingAppWith(t, conf.Settings{
			Debug:        debug,
			AllowedHosts: []string{djangotest.DefaultHost},
			Admins:       []string{"admin@example.com"},
		})
		djangotest.LocmemMail(t)
		djangotest.NewClient(t, app.Handler).Get("/uncaught_exception/")
		want := 1
		if debug {
			want = 0
		}
		if n := len(mail.Outbox()); n != want {
			t.Errorf("Debug %v: outbox has %d messages, want %d", debug, n, want)
		}
	}
}

// No Go counterpart: tests/logging_tests/tests.py::LoggingFiltersTest.test_require_debug_true_filter,
// tests/logging_tests/tests.py::DefaultLoggingTests.test_django_logger,
// tests/logging_tests/tests.py::DefaultLoggingTests.test_django_logger_warning,
// tests/logging_tests/tests.py::DefaultLoggingTests.test_django_logger_info,
// tests/logging_tests/tests.py::DefaultLoggingTests.test_django_logger_debug,
// tests/logging_tests/tests.py::CallbackFilterTest.test_sense,
// tests/logging_tests/tests.py::CallbackFilterTest.test_passes_on_record,
// tests/logging_tests/tests.py::SettingsConfigTest.test_circular_dependency,
// tests/logging_tests/tests.py::SetupConfigureLogging.test_configure_initializes_logging,
// tests/logging_tests/tests.py::SettingsCustomLoggingTest.test_custom_logging:
// the application logs with the default slog logger, which the project
// configures. There are no LOGGING and LOGGING_CONFIG settings, no
// DEFAULT_LOGGING with its "django" logger and DEBUG filters, and no
// CallbackFilter.
//
// TODO-PORT: tests/logging_tests/tests.py::LogFormattersTests.test_server_formatter_styles:
// middleware.RequestLog writes plain lines. Coloring them by status needs the
// color palette of django.core.management.color and django.utils.termcolors
// (DJANGO_COLORS) and a terminal check in runserver, which are not ported.

// No Django test exists: the mail of a panic names the panic, the path and
// the request, and the mail of a 500 response the path; a request from one of
// InternalIPs is internal.
func TestAdminEmailsOfServerErrors(t *testing.T) {
	app, _ := newLoggingAppWith(t, conf.Settings{
		AllowedHosts: []string{djangotest.DefaultHost},
		Admins:       []string{"admin@example.com"},
		InternalIPs:  []string{"127.0.0.1"},
	})
	djangotest.LocmemMail(t)
	c := djangotest.NewClient(t, app.Handler)
	c.Get("/uncaught_exception/")
	c.Get("/internal_server_error/")
	outbox := mail.Outbox()
	if len(outbox) != 2 {
		t.Fatalf("outbox has %d messages, want 2", len(outbox))
	}
	djangotest.AssertEqual(t, outbox[0].Subject, "[Django] ERROR (internal IP): Internal Server Error: /uncaught_exception/")
	for _, want := range []string{"*errors.errorString at /uncaught_exception/", "Uncaught exception", "Request Method: GET"} {
		if !strings.Contains(outbox[0].Body, want) {
			t.Errorf("the mail of the panic lacks %q:\n%s", want, outbox[0].Body)
		}
	}
	djangotest.AssertEqual(t, outbox[1].Subject, "[Django] ERROR (internal IP): Internal Server Error: /internal_server_error/")
	if !strings.Contains(outbox[1].Body, "Report at /internal_server_error/") {
		t.Errorf("the mail of the 500 response:\n%s", outbox[1].Body)
	}
}

// Ported from Django: tests/logging_tests/tests.py::SecurityLoggerTest.test_response_logged
func TestSuspiciousOperationResponseLogged(t *testing.T) {
	app, _ := newLoggingApp(t)
	resp := assertLogsRequest(t, app, "/suspicious/", slog.LevelError, "dubious", http.StatusBadRequest)
	djangotest.AssertStatus(t, resp, http.StatusBadRequest)
}
