package auth

import "net/http"

// HasRequestUser reports whether the request has a user: Middleware runs
// for it, or WithUser set one. It is Django's hasattr(request, "user"),
// which middleware that needs the authentication middleware checks.
func HasRequestUser(r *http.Request) bool {
	ctx := r.Context()
	if _, ok := ctx.Value(userContextKey{}).(userOverride); ok {
		return true
	}
	return stateFrom(ctx) != nil
}
