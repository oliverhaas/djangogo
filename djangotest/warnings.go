package djangotest

import (
	"context"
	"log"
	"log/slog"
	"strings"
	"sync"
)

// AssertWarnsMessage asserts that fn logs a warning whose message contains
// msg, Django's assertWarnsMessage. Where Django issues a Python warning,
// djangogo logs a slog record at level Warn on the default logger. As with
// assertWarns, the first warning is the one checked. msg is plain text, not a
// pattern.
//
// The default logger is replaced while fn runs and the records fn logs are
// not passed on, so the helper does not suit a parallel test.
func AssertWarnsMessage(t TB, msg string, fn func()) {
	t.Helper()
	warning, ok := firstWarning(fn)
	if !ok {
		t.Errorf("no warning logged, want one containing %s", pyRepr(msg))
		return
	}
	if !strings.Contains(warning, msg) {
		t.Errorf("%s not found in %s", pyRepr(msg), pyRepr(warning))
	}
}

// firstWarning runs fn with the default slog logger replaced and returns the
// message of the first warning fn logs.
func firstWarning(fn func()) (string, bool) {
	h := &warningCollector{}
	previous := slog.Default()
	// slog.SetDefault also points the log package at the new handler, and
	// restoring a default logger does not point it back.
	logOutput, logFlags := log.Writer(), log.Flags()
	slog.SetDefault(slog.New(h))
	defer func() {
		slog.SetDefault(previous)
		log.SetOutput(logOutput)
		log.SetFlags(logFlags)
	}()
	fn()
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.first, h.seen
}

// warningCollector is the slog handler of AssertWarnsMessage. It keeps the
// message of the first record at level Warn.
type warningCollector struct {
	mu    sync.Mutex
	first string
	seen  bool
}

// Enabled accepts every level; Handle drops what is not a warning.
func (h *warningCollector) Enabled(context.Context, slog.Level) bool { return true }

// Handle keeps the message of the first warning.
func (h *warningCollector) Handle(_ context.Context, r slog.Record) error {
	if r.Level != slog.LevelWarn {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.seen {
		h.first, h.seen = r.Message, true
	}
	return nil
}

// WithAttrs returns the collector itself: the attributes are not checked.
func (h *warningCollector) WithAttrs([]slog.Attr) slog.Handler { return h }

// WithGroup returns the collector itself: the groups are not checked.
func (h *warningCollector) WithGroup(string) slog.Handler { return h }
