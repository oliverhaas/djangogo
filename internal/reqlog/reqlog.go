// Package reqlog logs responses to requests the way Django's
// django.utils.log.log_response does, and escapes request values for log
// messages as Django does.
package reqlog

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// trackKey is the context key of the tracker of a request.
type trackKey struct{}

// tracker records whether the response to a request has been logged.
type tracker struct{ logged atomic.Bool }

// Track returns r with a tracker that records whether the response to r has
// been logged, the place of Django's response._has_been_logged. Response logs
// the response to a tracked request once, and the requests derived from r
// share its tracker. A request that has a tracker is returned unchanged.
func Track(r *http.Request) *http.Request {
	if trackerOf(r) != nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), trackKey{}, &tracker{}))
}

// MarkLogged records that the response to r was logged in some other way, so
// that Response does not log it again. It does nothing for a request without
// a tracker.
func MarkLogged(r *http.Request) {
	if t := trackerOf(r); t != nil {
		t.logged.Store(true)
	}
}

// trackerOf returns the tracker of r, or nil.
func trackerOf(r *http.Request) *tracker {
	if r == nil {
		return nil
	}
	t, _ := r.Context().Value(trackKey{}).(*tracker)
	return t
}

// Response logs a response to r with the default slog logger, Django's
// log_response: a 5xx status is logged as an error, a 4xx status as a
// warning, and any other status as info. format is a fmt format, and an
// argument that is a string is escaped with Escape first, so a request value
// in the message cannot forge log lines. The record has the attributes
// "status" and "method", and "error" with err when err is not nil. r can be
// nil, for a response without a request. The response to a request with a
// tracker (Track) is logged once: a second call does nothing.
func Response(r *http.Request, status int, err error, format string, args ...any) {
	if t := trackerOf(r); t != nil && t.logged.Swap(true) {
		return
	}
	Log(r, status, err, format, args...)
}

// Log writes the record of Response whether or not the response to r was
// logged already. Use it for a second failure while answering a request, such
// as an error page that cannot be rendered.
func Log(r *http.Request, status int, err error, format string, args ...any) {
	level := slog.LevelInfo
	switch {
	case status >= http.StatusInternalServerError:
		level = slog.LevelError
	case status >= http.StatusBadRequest:
		level = slog.LevelWarn
	}
	escaped := make([]any, len(args))
	for i, arg := range args {
		if s, ok := arg.(string); ok {
			arg = Escape(s)
		}
		escaped[i] = arg
	}
	ctx := context.Background()
	attrs := []any{"status", status}
	if r != nil {
		ctx = r.Context()
		attrs = append(attrs, "method", r.Method)
	}
	if err != nil {
		attrs = append(attrs, "error", err)
	}
	slog.Log(ctx, level, fmt.Sprintf(format, escaped...), attrs...)
}

// Escape is Python's s.encode("unicode_escape").decode("ascii"), which Django
// applies to the arguments of its request log messages: printable ASCII is
// kept, a backslash is doubled, and everything else becomes an escape
// sequence. A request cannot forge log lines or send terminal control
// sequences through a string escaped this way. A byte that is not valid UTF-8
// is written as \xhh.
func Escape(s string) string {
	clean := true
	for i := range len(s) {
		if c := s[i]; c < ' ' || c >= 0x7f || c == '\\' {
			clean = false
			break
		}
	}
	if clean {
		return s
	}

	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			_, _ = fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r >= ' ' && r < 0x7f:
			b.WriteRune(r)
		default:
			WriteEscapedRune(&b, r)
		}
		i += size
	}
	return b.String()
}

// WriteEscapedRune writes r as the escape sequence Python uses for a character
// it does not print: \xhh, \uhhhh, or \Uhhhhhhhh, depending on the code point.
func WriteEscapedRune(w io.Writer, r rune) {
	switch {
	case r <= 0xff:
		_, _ = fmt.Fprintf(w, `\x%02x`, r)
	case r <= 0xffff:
		_, _ = fmt.Fprintf(w, `\u%04x`, r)
	default:
		_, _ = fmt.Fprintf(w, `\U%08x`, r)
	}
}
