package reqlog_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/internal/reqlog"
)

// The tests in this file are ports from Django's tests/logging_tests/tests.py.
// Django's log_response writes to the django.request logger; Response writes
// to the default slog logger.

// recorder is a slog.Handler that keeps the records.
type recorder struct {
	mu      sync.Mutex
	records []slog.Record
}

func (*recorder) Enabled(context.Context, slog.Level) bool { return true }

func (h *recorder) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

func (h *recorder) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *recorder) WithGroup(string) slog.Handler { return h }

// captureLogs routes the default slog logger into the returned recorder for
// the duration of the test. Tests using it must not run in parallel.
func captureLogs(t *testing.T) *recorder {
	t.Helper()
	previous := slog.Default()
	rec := &recorder{}
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return rec
}

// attrs returns the attributes of a record by key.
func attrs(r slog.Record) map[string]any {
	out := map[string]any{}
	r.Attrs(func(a slog.Attr) bool {
		out[a.Key] = a.Value.Any()
		return true
	})
	return out
}

// assertLogRecord is Django's LoggingAssertionMixin.assertLogRecord: one
// record with the message, the level and the status. withRequest reports
// whether the record names the method of a request.
func assertLogRecord(t *testing.T, logs *recorder, msg string, level slog.Level, status int, withRequest bool) {
	t.Helper()
	if len(logs.records) != 1 {
		t.Fatalf("got %d records, want 1", len(logs.records))
	}
	record := logs.records[0]
	if record.Message != msg {
		t.Errorf("message = %q, want %q", record.Message, msg)
	}
	if record.Level != level {
		t.Errorf("level = %v, want %v", record.Level, level)
	}
	got := attrs(record)
	if got["status"] != int64(status) {
		t.Errorf("status = %v, want %d", got["status"], status)
	}
	if _, ok := got["method"]; ok != withRequest {
		t.Errorf("method attribute present = %v, want %v", ok, withRequest)
	}
}

// testRequest is the request of LogResponseRealLoggerTests.
func testRequest() *http.Request {
	return httptest.NewRequest(http.MethodGet, "/test-path/", nil)
}

// No Go counterpart: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_missing_response_raises_attribute_error.
// Response takes the status, not a response.

// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_missing_request_logs_with_none
func TestMissingRequestLogsWithNone(t *testing.T) {
	logs := captureLogs(t)
	reqlog.Response(nil, http.StatusForbidden, nil, "Missing request")
	assertLogRecord(t, logs, "Missing request", slog.LevelWarn, http.StatusForbidden, false)
}

// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_logs_5xx_as_error
func TestLogs5xxAsError(t *testing.T) {
	logs := captureLogs(t)
	reqlog.Response(testRequest(), http.StatusLoopDetected, nil, "Server error occurred")
	assertLogRecord(t, logs, "Server error occurred", slog.LevelError, http.StatusLoopDetected, true)
}

// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_logs_4xx_as_warning
func TestLogs4xxAsWarning(t *testing.T) {
	logs := captureLogs(t)
	reqlog.Response(testRequest(), http.StatusTeapot, nil, "This is a teapot!")
	assertLogRecord(t, logs, "This is a teapot!", slog.LevelWarn, http.StatusTeapot, true)
}

// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_logs_2xx_as_info
func TestLogs2xxAsInfo(t *testing.T) {
	logs := captureLogs(t)
	reqlog.Response(testRequest(), http.StatusCreated, nil, "OK response")
	assertLogRecord(t, logs, "OK response", slog.LevelInfo, http.StatusCreated, true)
}

// No Go counterpart: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_custom_log_level,
// tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_logs_with_custom_logger:
// the level follows the status, and the logger is slog's default logger,
// which slog.SetDefault replaces.

// Go: the request carries the mark of the logged response (Track), where
// Django sets it on the response.
//
// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_logs_only_once_per_response
func TestLogsOnlyOncePerResponse(t *testing.T) {
	logs := captureLogs(t)
	r := reqlog.Track(testRequest())
	reqlog.Response(r, http.StatusInternalServerError, nil, "First log")
	reqlog.Response(r, http.StatusInternalServerError, nil, "Second log")
	assertLogRecord(t, logs, "First log", slog.LevelError, http.StatusInternalServerError, true)
}

// otherKey is a context key of TestTrackAndMarkLogged.
type otherKey struct{}

// No Django test exists: MarkLogged stops Response, a derived request shares
// the tracker, Log writes regardless, and a request without a tracker is
// logged every time.
func TestTrackAndMarkLogged(t *testing.T) {
	logs := captureLogs(t)
	r := reqlog.Track(testRequest())
	if reqlog.Track(r) != r {
		t.Error("Track replaced the tracker of a tracked request")
	}
	reqlog.MarkLogged(r.WithContext(context.WithValue(r.Context(), otherKey{}, 1)))
	reqlog.Response(r, http.StatusNotFound, nil, "Not Found: /")
	reqlog.Log(r, http.StatusInternalServerError, nil, "Internal Server Error: /")
	assertLogRecord(t, logs, "Internal Server Error: /", slog.LevelError, http.StatusInternalServerError, true)

	logs = captureLogs(t)
	plain := testRequest()
	reqlog.MarkLogged(plain)
	reqlog.Response(plain, http.StatusNotFound, nil, "Not Found: /")
	assertLogRecord(t, logs, "Not Found: /", slog.LevelWarn, http.StatusNotFound, true)
}

// Go: the error is the "error" attribute of the record, where Django adds the
// traceback of the exception.
//
// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_exc_info_output
func TestExcInfoOutput(t *testing.T) {
	logs := captureLogs(t)
	err := errors.New("Simulated failure") //nolint:revive,staticcheck // Django's message
	reqlog.Response(testRequest(), http.StatusInternalServerError, err, "With exception")
	assertLogRecord(t, logs, "With exception", slog.LevelError, http.StatusInternalServerError, true)
	if got, _ := attrs(logs.records[0])["error"].(error); !errors.Is(got, err) {
		t.Errorf("error = %v, want %v", got, err)
	}
}

// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_format_args_are_applied
func TestFormatArgsAreApplied(t *testing.T) {
	logs := captureLogs(t)
	reqlog.Response(testRequest(), http.StatusInternalServerError, nil,
		"Something went wrong: %s (%d)", "DB error", 42)
	assertLogRecord(t, logs, "Something went wrong: DB error (42)",
		slog.LevelError, http.StatusInternalServerError, true)
}

// Go: the format takes fmt verbs, so the message is "Test message: %v", and a
// value that is not a string is formatted as Go formats it.
//
// Ported from Django: tests/logging_tests/tests.py::LogResponseRealLoggerTests.test_unicode_escape_escaping
func TestUnicodeEscapeEscaping(t *testing.T) {
	testCases := []struct {
		input    any
		expected string
	}{
		// Control characters.
		{"line\nbreak", `line\nbreak`},
		{"carriage\rreturn", `carriage\rreturn`},
		{"tab\tseparated", `tab\tseparated`},
		{"formfeed\f", `formfeed\x0c`},
		{"bell\a", `bell\x07`},
		{"multi\nline\ntext", `multi\nline\ntext`},
		// Slashes.
		{`slash\test`, `slash\\test`},
		{`back\slash`, `back\\slash`},
		// Quotes.
		{`quote"test"`, `quote"test"`},
		{"quote'test'", "quote'test'"},
		// Accented, composed characters, emojis and symbols.
		{"café", `caf\xe9`},
		{"e\u0301", `e\u0301`}, // e + combining acute
		{"smile🙂", `smile\U0001f642`},
		{"weird ☃️", `weird \u2603\ufe0f`},
		// Non-Latin alphabets.
		{"Привет", `\u041f\u0440\u0438\u0432\u0435\u0442`},
		{"你好", `\u4f60\u597d`},
		// ANSI escape sequences.
		{"escape\x1b[31mred\x1b[0m", `escape\x1b[31mred\x1b[0m`},
		{"/\x1b[1;31mCAUTION!!YOU ARE PWNED\x1b[0m/", `/\x1b[1;31mCAUTION!!YOU ARE PWNED\x1b[0m/`},
		{
			"/\r\n\r\n1984-04-22 INFO    Listening on 0.0.0.0:8080\r\n\r\n",
			`/\r\n\r\n1984-04-22 INFO    Listening on 0.0.0.0:8080\r\n\r\n`,
		},
		// Plain safe input.
		{"normal-path", "normal-path"},
		{"slash/colon:", "slash/colon:"},
		// Non strings.
		{0, "0"},
		{[]int{1, 2, 3}, "[1 2 3]"},
		{map[string]string{"test": "🙂"}, "map[test:🙂]"},
	}

	msg := "Test message: %v"
	for _, tc := range testCases {
		logs := captureLogs(t)
		reqlog.Response(testRequest(), http.StatusInternalServerError, nil, msg, tc.input)
		assertLogRecord(t, logs, "Test message: "+tc.expected, slog.LevelError, http.StatusInternalServerError, true)
	}
}

// No Django test exists: a byte that is not valid UTF-8 is escaped as \xhh,
// where Python would not have decoded the string.
func TestEscapeInvalidUTF8(t *testing.T) {
	if got, want := reqlog.Escape("a\xffb"), `a\xffb`; got != want {
		t.Errorf("Escape = %q, want %q", got, want)
	}
}
