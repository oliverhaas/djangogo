package middleware

import (
	"net/http"

	"github.com/oliverhaas/djangogo/internal/reqlog"
	"github.com/oliverhaas/djangogo/urls"
)

// LogResponses logs every response with a status of 400 or more with the
// default slog logger, as Django's request handler does in get_response: the
// message is the reason phrase of the status and the path, "Not Found: /x",
// or "Unknown Status Code: /x" for a status without a phrase. A 5xx status is
// logged as an error and a 4xx status as a warning, with the attributes
// "status" and "method". The path is escaped as Django escapes it.
//
// A response that was logged already is not logged again: the error pages of
// the views package log their 403, 400 and 500 responses with their own
// messages, the CSRF middleware logs its rejections, and Recover logs a panic.
//
// Put LogResponses outside every other middleware, so that it sees the
// response that is sent.
func LogResponses() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = reqlog.Track(r)
			rw := newResponseWriter(w, nil)
			next.ServeHTTP(rw, r)
			status := rw.statusCode()
			if status < http.StatusBadRequest {
				return
			}
			// Go's phrases differ from Python's for a few codes, such as
			// "I'm a teapot" for 418.
			reason := http.StatusText(status)
			if reason == "" {
				reason = "Unknown Status Code"
			}
			reqlog.Response(r, status, nil, "%s: %s", reason, urls.RequestPath(r))
		})
	}
}
