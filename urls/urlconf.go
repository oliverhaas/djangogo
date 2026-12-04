package urls

import (
	"context"
	"net/http"
)

// urlconfKey is the context key of the router WithURLconf sets.
type urlconfKey struct{}

// WithURLconf returns a shallow copy of r that rt serves, Django's
// request.urlconf: a middleware that passes the copy on makes the Router at
// the end of the chain hand the request to rt, and URLconf returns rt for it,
// so that the middleware and the views reverse the URLs of the router that
// serves the request. A nil rt leaves the request to the router it reaches,
// as request.urlconf = None does.
func WithURLconf(r *http.Request, rt *Router) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), urlconfKey{}, rt))
}

// URLconf returns the router that serves r: the one WithURLconf set, else the
// Router that resolved r, else nil for a request that has not reached a
// Router. Django's reverse() takes the URLconf of the current request the same
// way; in Go the request is passed instead of read from a thread-local.
func URLconf(r *http.Request) *Router {
	if rt := requestURLconf(r); rt != nil {
		return rt
	}
	if m := Match(r); m != nil {
		return m.router
	}
	return nil
}

// requestURLconf returns the router WithURLconf set for r, or nil.
func requestURLconf(r *http.Request) *Router {
	rt, _ := r.Context().Value(urlconfKey{}).(*Router)
	return rt
}
