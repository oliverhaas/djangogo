package middleware_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports from Django's
// tests/logging_tests/tests.py::AdminEmailHandlerTest. Django's tests log to
// the django logger, whose mail_admins handler is an AdminEmailHandler; here
// the records go to an AdminEmailHandler directly, or through LogHandler for
// a record of a request. They use the global mail settings and outbox and
// must not run in parallel.

// mailTo makes the mail of the test go to the outbox, with the admins, the
// managers and the subject prefix of the arguments.
func mailTo(t *testing.T, admins, managers []string, subjectPrefix string) {
	t.Helper()
	djangotest.LocmemMail(t)
	cfg := mail.CurrentConfig()
	cfg.Admins, cfg.Managers, cfg.SubjectPrefix = admins, managers, subjectPrefix
	t.Cleanup(mail.Configure(cfg))
}

// logRequestError serves r through LogHandler(h) with a view that logs msg as
// an error of r, the counterpart of Django's logger.error(msg, extra={"request":
// request}).
func logRequestError(h slog.Handler, r *http.Request, msg string, attrs ...any) {
	view := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		middleware.LogRequestError(r, msg, attrs...)
	})
	middleware.LogHandler(h)(view).ServeHTTP(httptest.NewRecorder(), r)
}

// outbox returns the only message of the outbox.
func outbox(t *testing.T) *mail.Message {
	t.Helper()
	messages := mail.Outbox()
	if len(messages) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(messages))
	}
	return messages[0]
}

// backendOptions records the options of the backends of the tests.
var backendOptions struct {
	sync.Mutex
	failSilently bool
	sent         []*mail.Message
}

// recordingBackend is the backend of TestAdminEmailHandlerUsesCustomEmailBackend,
// Django's logging_tests.logconfig.MyEmailBackend: it keeps the messages.
type recordingBackend struct{ mail.DummyBackend }

// SendMessages keeps the messages.
func (recordingBackend) SendMessages(messages []*mail.Message) (int, error) {
	backendOptions.Lock()
	defer backendOptions.Unlock()
	backendOptions.sent = append(backendOptions.sent, messages...)
	return len(messages), nil
}

func init() {
	mail.RegisterBackend("logging_tests.MyEmailBackend", func(o mail.Options) (mail.Backend, error) {
		backendOptions.Lock()
		defer backendOptions.Unlock()
		backendOptions.failSilently = o.FailSilently
		return recordingBackend{}, nil
	})
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_fail_silently
func TestAdminEmailHandlerFailSilently(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	backendOptions.Lock()
	backendOptions.failSilently = false
	backendOptions.Unlock()
	slog.New(&middleware.AdminEmailHandler{EmailBackend: "logging_tests.MyEmailBackend"}).Error("message")
	backendOptions.Lock()
	defer backendOptions.Unlock()
	if !backendOptions.failSilently {
		t.Error("the connection does not fail silently")
	}
}

// Go: slog has no format arguments; the caller formats the message.
//
// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_accepts_args
func TestAdminEmailHandlerAcceptsArgs(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "-SuperAwesomeSubject-")
	message := "Custom message that says '%s' and '%s'"
	slog.New(&middleware.AdminEmailHandler{}).Error(fmt.Sprintf(message, "ping", "pong"))
	m := outbox(t)
	djangotest.AssertEqual(t, m.To, []string{"admin@example.com"})
	djangotest.AssertEqual(t, m.Subject, "-SuperAwesomeSubject-ERROR: Custom message that says 'ping' and 'pong'")
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_accepts_args_and_request
func TestAdminEmailHandlerAcceptsArgsAndRequest(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "-SuperAwesomeSubject-")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:50000"
	message := "Custom message that says '%s' and '%s'"
	logRequestError(&middleware.AdminEmailHandler{InternalIPs: []string{"127.0.0.1"}}, r,
		fmt.Sprintf(message, "ping", "pong"), "status", http.StatusForbidden)
	m := outbox(t)
	djangotest.AssertEqual(t, m.To, []string{"admin@example.com"})
	djangotest.AssertEqual(t, m.Subject, "-SuperAwesomeSubject-ERROR (internal IP): Custom message that says 'ping' and 'pong'")
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_subject_accepts_newlines
func TestAdminEmailHandlerSubjectAcceptsNewlines(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "")
	slog.New(&middleware.AdminEmailHandler{}).Error("Message \r\n with newlines")
	subject := outbox(t).Subject
	if strings.ContainsAny(subject, "\r\n") {
		t.Errorf("subject %q has a line break", subject)
	}
	djangotest.AssertEqual(t, subject, `ERROR: Message \r\n with newlines`)
}

// Go: the backend gets the message, where Django replaces mail_admins to
// look at the connection it gets.
//
// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_uses_custom_email_backend
func TestAdminEmailHandlerUsesCustomEmailBackend(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	backendOptions.Lock()
	backendOptions.sent = nil
	backendOptions.Unlock()
	slog.New(&middleware.AdminEmailHandler{EmailBackend: "logging_tests.MyEmailBackend"}).
		Error("All work and no play makes Jack a dull boy")
	backendOptions.Lock()
	defer backendOptions.Unlock()
	if len(backendOptions.sent) != 1 || len(mail.Outbox()) != 0 {
		t.Errorf("the backend sent %d messages and the outbox has %d, want 1 and 0",
			len(backendOptions.sent), len(mail.Outbox()))
	}
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_emit_non_ascii
func TestAdminEmailHandlerEmitNonASCII(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	logRequestError(&middleware.AdminEmailHandler{}, httptest.NewRequest(http.MethodGet, "/%C2%BA", nil), "message")
	m := outbox(t)
	djangotest.AssertEqual(t, m.To, []string{"admin@example.com"})
	djangotest.AssertEqual(t, m.Subject, "[Django] ERROR (EXTERNAL IP): message")
	if !strings.Contains(m.Body, "Report at /º") {
		t.Errorf("body does not name the path:\n%s", m.Body)
	}
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_customize_send_mail_method
func TestAdminEmailHandlerCustomizeSendMailMethod(t *testing.T) {
	mailTo(t, nil, []string{"manager@example.com"}, "[Django] ")
	slog.New(&middleware.AdminEmailHandler{SendMail: mail.MailManagers}).Error("message")
	djangotest.AssertEqual(t, outbox(t).To, []string{"manager@example.com"})
}

// Go: the host of the request is not checked again for the report.
//
// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_disallowed_host_doesnt_crash
func TestAdminEmailHandlerDisallowedHostDoesntCrash(t *testing.T) {
	for _, includeHTML := range []bool{false, true} {
		mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
		h := middleware.LogHandler(&middleware.AdminEmailHandler{IncludeHTML: includeHTML})(
			middleware.AllowedHosts(middleware.AllowedHostsOptions{AllowedHosts: []string{"example.com"}})(
				http.NotFoundHandler()))
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Host = "evil.com"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		djangotest.AssertEqual(t, w.Code, http.StatusBadRequest)
		if m := outbox(t); !strings.Contains(m.Subject, "Invalid HTTP_HOST header: 'evil.com'") {
			t.Errorf("include html %v: subject %q", includeHTML, m.Subject)
		}
	}
}

// No Go counterpart: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_default_exception_reporter_class.
// A nil Report is the technical 500 report, which the other tests read.

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_custom_exception_reporter_is_used
func TestAdminEmailHandlerCustomExceptionReporterIsUsed(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	h := &middleware.AdminEmailHandler{
		Report: func(context.Context, *http.Request, slog.Record) (text, html string) {
			return "custom traceback text", ""
		},
	}
	logRequestError(h, httptest.NewRequest(http.MethodGet, "/", nil), "message")
	djangotest.AssertEqual(t, outbox(t).Body, "message\n\ncustom traceback text")
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_emit_no_form_tag
func TestAdminEmailHandlerEmitNoFormTag(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	slog.New(&middleware.AdminEmailHandler{IncludeHTML: true}).Error("message")
	m := outbox(t)
	djangotest.AssertEqual(t, m.Subject, "[Django] ERROR: message")
	if len(m.Alternatives) != 1 {
		t.Fatalf("got %d alternatives, want 1", len(m.Alternatives))
	}
	html := m.Alternatives[0].Content
	if !strings.Contains(html, `<div id="traceback">`) || strings.Contains(html, "<form") {
		t.Errorf("HTML report:\n%s", html)
	}
}

// Ported from Django: tests/logging_tests/tests.py::AdminEmailHandlerTest.test_emit_no_admins
func TestAdminEmailHandlerEmitNoAdmins(t *testing.T) {
	mailTo(t, nil, nil, "[Django] ")
	h := &middleware.AdminEmailHandler{
		Report: func(context.Context, *http.Request, slog.Record) (text, html string) {
			t.Error("Report was called")
			return "", ""
		},
	}
	slog.New(h).Error("message")
	if n := len(mail.Outbox()); n != 0 {
		t.Errorf("outbox has %d messages, want 0", n)
	}
}

// No Django test exists: the mail of a record of Recover reports the panic
// with its stack and the POST data of the request, without the explanation of
// Debug, and the email page leaves the explanation out as well.
func TestAdminEmailHandlerPanic(t *testing.T) {
	mailTo(t, []string{"admin@example.com"}, nil, "[Django] ")
	var log strings.Builder
	h := middleware.LogHandler(&middleware.AdminEmailHandler{IncludeHTML: true})(
		middleware.Recover(middleware.RecoverOptions{Log: &log})(
			http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				panic("boom")
			})))
	r := httptest.NewRequest(http.MethodPost, "/fail/", strings.NewReader("name=value&password=secret"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	djangotest.AssertEqual(t, w.Code, http.StatusInternalServerError)
	m := outbox(t)
	djangotest.AssertEqual(t, m.Subject, "[Django] ERROR (EXTERNAL IP): Internal Server Error: /fail/")
	for _, want := range []string{
		"Internal Server Error: /fail/\n\nstring at /fail/\nboom\n",
		"panic: string: boom",
		"name = 'value'",
		"password = '********************'",
	} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, m.Body)
		}
	}
	if strings.Contains(m.Body, "Debug: true") || strings.Contains(m.Alternatives[0].Content, "Debug: true") {
		t.Error("the report explains Debug")
	}
	if !strings.Contains(log.String(), "Internal Server Error: /fail/") {
		t.Errorf("Recover did not log the panic: %q", log.String())
	}
}
