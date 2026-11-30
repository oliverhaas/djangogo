package sites

import (
	"context"
	"net/http"
)

// Current is the site of a request: a *Site of the sites framework or a
// RequestSite, which share the domain and the name, as in Django.
type Current interface {
	// SiteDomain returns the domain of the site.
	SiteDomain() string
	// SiteName returns the display name of the site.
	SiteName() string
}

// RequestSite is a site taken from a request instead of the database,
// Django's RequestSite: the domain and the name are the host of the request.
// It has no Save or Delete method, where Django's raises
// NotImplementedError.
type RequestSite struct {
	Domain string
	Name   string
}

// NewRequestSite returns the site of r: the host that the AllowedHosts
// middleware validated, or the Host header.
func NewRequestSite(r *http.Request) RequestSite {
	host := requestHost(r)
	return RequestSite{Domain: host, Name: host}
}

// String returns the domain, as Django's __str__ does.
func (s RequestSite) String() string { return s.Domain }

// SiteDomain returns the domain, for the Current interface.
func (s RequestSite) SiteDomain() string { return s.Domain }

// SiteName returns the name, for the Current interface.
func (s RequestSite) SiteName() string { return s.Name }

// managerKey is the context key of the Manager that Middleware sets.
type managerKey struct{}

// siteKey is the context key of the site that CurrentSiteMiddleware sets.
type siteKey struct{}

// Middleware marks the requests of a project with the sites app installed:
// GetCurrentSite then looks up the Site with m. The application adds it to
// its middleware when sites.App is installed. It does not read the
// database; GetCurrentSite does.
func Middleware(m Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), managerKey{}, m)))
		})
	}
}

// GetCurrentSite returns the site of r, Django's get_current_site: the Site
// of Manager.GetCurrent when Middleware marked the request, and otherwise,
// without the sites app, the RequestSite of r.
func GetCurrentSite(r *http.Request) (Current, error) {
	m, ok := r.Context().Value(managerKey{}).(Manager)
	if !ok {
		return NewRequestSite(r), nil
	}
	site, err := m.GetCurrent(r.Context(), r)
	if err != nil {
		return nil, err
	}
	return site, nil
}

// CurrentSiteMiddleware looks up the site of every request with
// GetCurrentSite and keeps it for FromRequest, Django's
// CurrentSiteMiddleware, which sets request.site. A failed lookup is
// answered with a 500 response.
func CurrentSiteMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site, err := GetCurrentSite(r)
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), siteKey{}, site)))
	})
}

// FromRequest returns the site that CurrentSiteMiddleware found for r,
// Django's request.site, and false without the middleware.
func FromRequest(r *http.Request) (Current, bool) {
	site, ok := r.Context().Value(siteKey{}).(Current)
	return site, ok
}
