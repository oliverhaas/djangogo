package reqlog

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// handlersKey is the context key of the handlers of WithHandler.
type handlersKey struct{}

// requestKey is the context key of the request of a record.
type requestKey struct{}

// WithHandler returns r with h added to the handlers that get the records of
// Log, Response, Error and Notify for r and the requests derived from it,
// besides the default slog logger. It is the place of a handler of Django's
// django logger, such as mail_admins.
func WithHandler(r *http.Request, h slog.Handler) *http.Request {
	handlers := append(slices.Clip(handlersOf(r.Context())), h)
	return r.WithContext(context.WithValue(r.Context(), handlersKey{}, handlers))
}

// HasHandlers reports whether r has a handler of WithHandler.
func HasHandlers(r *http.Request) bool {
	return len(handlersOf(r.Context())) > 0
}

// handlersOf returns the handlers of WithHandler in ctx.
func handlersOf(ctx context.Context) []slog.Handler {
	handlers, _ := ctx.Value(handlersKey{}).([]slog.Handler)
	return handlers
}

// Request returns the request of a record that Log, Response, Error or Notify
// wrote, from the context the handlers get, or nil: Django's record.request.
func Request(ctx context.Context) *http.Request {
	r, _ := ctx.Value(requestKey{}).(*http.Request)
	return r
}

// Error logs msg as an error of the request r with the default slog logger
// and the handlers of r, as Django's django.security loggers log a suspicious
// operation. attrs are the attributes, as for slog.Log.
func Error(r *http.Request, msg string, attrs ...any) {
	write(r, slog.LevelError, msg, attrs...)
}

// Notify sends a record to the handlers of r only, for a failure that was
// logged in another way, as Recover writes a panic to its own writer. The
// handlers get ctx, which must derive from the context of r, with r added.
func Notify(ctx context.Context, r *http.Request, level slog.Level, msg string, attrs ...any) {
	handlers := handlersOf(ctx)
	if len(handlers) == 0 {
		return
	}
	ctx = context.WithValue(ctx, requestKey{}, r)
	rec := slog.NewRecord(time.Now(), level, msg, 0)
	rec.Add(attrs...)
	for _, h := range handlers {
		if h.Enabled(ctx, level) {
			// The default logger ignores the error of its handler as well.
			_ = h.Handle(ctx, rec.Clone())
		}
	}
}

// write logs msg at level with the default slog logger and the handlers of r.
// The context of the record carries r for Request.
func write(r *http.Request, level slog.Level, msg string, attrs ...any) {
	if r == nil {
		slog.Log(context.Background(), level, msg, attrs...)
		return
	}
	ctx := context.WithValue(r.Context(), requestKey{}, r)
	slog.Log(ctx, level, msg, attrs...)
	Notify(r.Context(), r, level, msg, attrs...)
}
