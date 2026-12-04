package middleware

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/oliverhaas/djangogo/internal/reqlog"
)

// requestLogTimeLayout is the server time of a log line, Django's
// "%d/%b/%Y %H:%M:%S".
const requestLogTimeLayout = "02/Jan/2006 15:04:05"

// RequestLogOptions configures the RequestLog middleware.
type RequestLogOptions struct {
	// Out receives the log lines. Nil means os.Stderr, where runserver logs.
	Out io.Writer
	// Now returns the time of a log line. Nil means time.Now. Tests set it to
	// get a fixed time.
	Now func() time.Time
	// Style, when set, styles the message of a line, the part after the time,
	// by the status of the response, as Django's ServerFormatter colors the
	// log of runserver. manage.Style.HTTPStatus fits. Nil writes plain lines.
	Style func(status int, msg string) string
	// Logger, when set, receives every line as a record instead of Out, as
	// Django's development server logs to the "django.server" logger. A 5xx
	// status is logged as an error, a 4xx status as a warning, and any other
	// status as info, as Django's log_message chooses the level. The message
	// is the line without the time and the style, because the handler of the
	// logger adds its own time; the record has the attributes "status" and
	// "method". Out, Now and Style are not used then.
	Logger *slog.Logger
}

// RequestLog writes one line for every request to opts.Out, in the format of
// Django's development server:
//
//	[18/Nov/2026 12:00:00] "GET / HTTP/1.1" 200 123
//
// The fields are the time the response was finished, the request line, the
// status code, and the number of body bytes sent. The request line is escaped
// the way Django escapes it, so a request cannot forge log lines or send
// control sequences to the terminal.
//
// With opts.Logger the line goes to the logger as a record instead.
//
// The line is written after the wrapped handler returned. A request whose
// handler panics is not logged, so put RequestLog outside Recover, as the
// outermost middleware. The size is the one RequestLog sees, which is the
// compressed size when GZip is inside it.
func RequestLog(opts RequestLogOptions) func(http.Handler) http.Handler {
	out := opts.Out
	if out == nil {
		out = os.Stderr
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	// One lock for all requests of this middleware: a writer such as a
	// bytes.Buffer does not allow concurrent writes, and lines must not mix.
	var mu sync.Mutex

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := newResponseWriter(w, nil)
			next.ServeHTTP(rw, r)

			status := rw.statusCode()
			msg := requestLogMessage(r, status, rw.size)
			if opts.Logger != nil {
				opts.Logger.Log(r.Context(), requestLogLevel(status), msg, "status", status, "method", r.Method)
				return
			}
			line := requestLogLine(now(), msg, status, opts.Style)
			mu.Lock()
			defer mu.Unlock()
			// A log that cannot be written must not fail the request.
			_, _ = io.WriteString(out, line)
		})
	}
}

// requestLogLevel returns the level of the record of a response with status,
// the level Django's log_message chooses.
func requestLogLevel(status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status >= http.StatusBadRequest:
		return slog.LevelWarn
	}
	return slog.LevelInfo
}

// requestLogLine formats the log line of a message, with the time and a
// newline. style, when set, styles the message by status.
func requestLogLine(now time.Time, msg string, status int, style func(status int, msg string) string) string {
	if style != nil {
		msg = style(status, msg)
	}
	b := make([]byte, 0, len(requestLogTimeLayout)+len(msg)+4)
	b = append(b, '[')
	b = now.AppendFormat(b, requestLogTimeLayout)
	b = append(b, "] "...)
	b = append(b, msg...)
	b = append(b, '\n')
	return string(b)
}

// requestLogMessage formats the message of a request: the request line, the
// status and the size.
func requestLogMessage(r *http.Request, status int, size int64) string {
	target := r.RequestURI
	if target == "" && r.URL != nil {
		// A request that was not read from a connection has no RequestURI.
		target = r.URL.RequestURI()
	}

	b := make([]byte, 0, 48+len(target))
	b = append(b, '"')
	b = append(b, reqlog.Escape(r.Method)...)
	b = append(b, ' ')
	b = append(b, reqlog.Escape(target)...)
	b = append(b, ' ')
	b = append(b, reqlog.Escape(r.Proto)...)
	b = append(b, `" `...)
	b = strconv.AppendInt(b, int64(status), 10)
	b = append(b, ' ')
	b = strconv.AppendInt(b, size, 10)
	return string(b)
}
