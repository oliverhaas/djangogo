package middleware_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports from Django's tests/servers/test_basehttp.py,
// which tests the request handler of runserver. RequestLog writes the same log
// line. The other tests there are about WSGI and sockets.

// serverLogRecords collects the records of the logger given to RequestLog,
// the counterpart of assertLogs("django.server").
type serverLogRecords struct {
	mu      sync.Mutex
	records []slog.Record
}

// Enabled accepts every level.
func (l *serverLogRecords) Enabled(context.Context, slog.Level) bool { return true }

// Handle keeps the record.
func (l *serverLogRecords) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r.Clone())
	return nil
}

// WithAttrs returns the collector itself.
func (l *serverLogRecords) WithAttrs([]slog.Attr) slog.Handler { return l }

// WithGroup returns the collector itself.
func (l *serverLogRecords) WithGroup(string) slog.Handler { return l }

// TestLogMessage checks that the line of a request is logged at the level of
// its status: info for 1xx to 3xx, warning for 4xx, and error for 5xx.
//
// Go: Django calls log_message with each status and the logger
// "django.server"; here a view answers with the status, and RequestLog logs
// to RequestLogOptions.Logger. A record has one level, so the check that the
// other levels get no message is the check of the level.
//
// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_log_message
func TestLogMessage(t *testing.T) {
	levelStatusCodes := []struct {
		level slog.Level
		codes []int
	}{
		{slog.LevelInfo, []int{200, 301, 304}},
		{slog.LevelWarn, []int{400, 403, 404}},
		{slog.LevelError, []int{500, 503}},
	}
	for _, lc := range levelStatusCodes {
		for _, code := range lc.codes {
			logs := &serverLogRecords{}
			view := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
			handler := middleware.RequestLog(middleware.RequestLogOptions{Logger: slog.New(logs)})(view)
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/A", nil))

			if len(logs.records) != 1 {
				t.Fatalf("status %d: %d records, want 1", code, len(logs.records))
			}
			rec := logs.records[0]
			if rec.Level != lc.level {
				t.Errorf("status %d: level %v, want %v", code, rec.Level, lc.level)
			}
			if want := fmt.Sprintf(`"GET /A HTTP/1.1" %d `, code); !strings.Contains(rec.Message, want) {
				t.Errorf("status %d: message %q, want %q in it", code, rec.Message, want)
			}
		}
	}
}

// TestLogMessageEscapesControlSequences checks that control sequences in the
// request line are escaped, so a request cannot color or rewrite the terminal
// of the developer. Django calls log_message with a malicious path. Here the
// request is built by hand, because a client refuses to send such a target.
//
// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_log_message_escapes_control_sequences
func TestLogMessageEscapesControlSequences(t *testing.T) {
	const maliciousPath = "\x1b[31mALERT\x1b[0m"

	var out bytes.Buffer
	handler := middleware.RequestLog(middleware.RequestLogOptions{Out: &out})(http.NotFoundHandler())
	req := &http.Request{
		Method:     http.MethodGet,
		URL:        &url.URL{Path: maliciousPath},
		RequestURI: maliciousPath,
		Proto:      "HTTP/1.1",
		Host:       "testserver",
		Header:     make(http.Header),
	}
	handler.ServeHTTP(httptest.NewRecorder(), req)

	log := out.String()
	if strings.Contains(log, "\x1b[31m") {
		t.Errorf("the log holds a raw control sequence: %q", log)
	}
	if !strings.Contains(log, `\x1b[31mALERT\x1b[0m`) {
		t.Errorf("the log lacks the escaped path: %q", log)
	}
	if !strings.Contains(log, " 404 ") {
		t.Errorf("the log lacks the status 404: %q", log)
	}
}
