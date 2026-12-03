package djangogo

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// requestSignals returns next with the request signals around it:
// RequestStarted before next serves the request, RequestFinished after it
// wrote the response, as Django's WSGIHandler sends request_started and the
// close of the response sends request_finished.
func (a *Application) requestSignals(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := a.RequestStarted.Send(r.Context(), r); err != nil {
			views.ServeError(w, r, a.Templates, err)
			return
		}
		defer func() {
			// The client can be gone; the receivers still see the end of
			// the request.
			if err := a.RequestFinished.Send(context.WithoutCancel(r.Context()), r); err != nil {
				slog.ErrorContext(r.Context(), "djangogo: a request_finished receiver failed",
					"error", err, "path", urls.RequestPath(r))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
