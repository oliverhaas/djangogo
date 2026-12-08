package admindocs

import (
	"net"
	"net/http"
	"slices"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/urls"
)

// errNoAuthMiddleware is Django's ImproperlyConfigured message of
// XViewMiddleware without the authentication middleware.
const errNoAuthMiddleware = "The XView middleware requires authentication middleware to be installed. " +
	"Edit your MIDDLEWARE setting to insert 'django.contrib.auth.middleware.AuthenticationMiddleware'."

// XViewMiddleware returns Django's XViewMiddleware: it answers a HEAD
// request from one of internalIPs (Django's INTERNAL_IPS), or from an active
// staff user, with an empty 200 response whose X-View header names the view
// of the request, as urls.ResolverMatch.FuncPath does. The bookmarklet of
// the documentation reads it. Other requests pass.
//
// It works through urls.ProcessView, so it runs after a urls.Router
// resolved the request. It needs auth.Middleware outside of it, and panics
// without it, as Django raises ImproperlyConfigured.
func XViewMiddleware(internalIPs ...string) func(http.Handler) http.Handler {
	return urls.ProcessView(func(w http.ResponseWriter, r *http.Request, m *urls.ResolverMatch) bool {
		if !auth.HasRequestUser(r) {
			panic(errNoAuthMiddleware)
		}
		if r.Method != http.MethodHead {
			return false
		}
		if !slices.Contains(internalIPs, remoteIP(r)) && !isActiveStaff(r) {
			return false
		}
		w.Header().Set("X-View", m.FuncPath())
		w.WriteHeader(http.StatusOK)
		return true
	})
}

// isActiveStaff reports whether the user of r is active and staff.
func isActiveStaff(r *http.Request) bool {
	u, err := auth.RequestUser(r)
	return err == nil && auth.IsActive(u) && auth.IsStaff(u)
}

// remoteIP returns the address of the peer of r without the port.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
