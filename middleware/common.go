package middleware

import (
	"net/http"
	"regexp"
	"strings"
)

// CommonOptions configures Common.
type CommonOptions struct {
	// DisallowedUserAgents is DISALLOWED_USER_AGENTS: a request whose
	// User-Agent header one of them matches is refused.
	DisallowedUserAgents []*regexp.Regexp
	// Forbidden answers a refused request. nil writes a plain 403 with the
	// text "Forbidden user agent". Django raises PermissionDenied with that
	// text, which handler403 answers.
	Forbidden http.Handler
	// PrependWWW is PREPEND_WWW: a request for a host that does not start
	// with "www." is redirected to the same URL on the host with "www." in
	// front.
	PrependWWW bool
	// ProxySSLHeader is SECURE_PROXY_SSL_HEADER, for the scheme of the
	// redirect of PrependWWW (see IsSecure).
	ProxySSLHeader []string
	// PathWithSlash is the check of the APPEND_SLASH redirect,
	// urls.Router.PathWithSlash. The redirect of PrependWWW then appends the
	// slash as well, so that one redirect does both. nil appends none.
	PathWithSlash func(r *http.Request) (string, error)
	// RedirectStatus is the status of the redirect of PrependWWW. 0 means
	// 301 Moved Permanently, the response_redirect_class of Django's
	// CommonMiddleware.
	RedirectStatus int
}

// Common is the request half of Django's CommonMiddleware. It refuses a
// request whose user agent one of DisallowedUserAgents matches, and with
// PrependWWW it redirects a request for a host without "www." to the host
// with it. With neither, Common returns the next handler as it is.
//
// urls.Router makes the APPEND_SLASH redirect of CommonMiddleware, and the
// server of net/http sets the Content-Length header of a response that
// CommonMiddleware adds.
func Common(opts CommonOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if len(opts.DisallowedUserAgents) == 0 && !opts.PrependWWW {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if opts.disallowed(r) {
				if opts.Forbidden != nil {
					opts.Forbidden.ServeHTTP(w, r)
				} else {
					http.Error(w, "Forbidden user agent", http.StatusForbidden)
				}
				return
			}
			host, ok := ValidatedHost(r)
			if !ok {
				host = r.Host
			}
			if opts.PrependWWW && host != "" && !strings.HasPrefix(host, "www.") {
				opts.redirectWWW(w, r, host)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// disallowed reports whether one of DisallowedUserAgents matches the user
// agent of r. A request without a User-Agent header is never refused.
func (o CommonOptions) disallowed(r *http.Request) bool {
	values := r.Header.Values("User-Agent")
	if len(values) == 0 {
		return false
	}
	for _, re := range o.DisallowedUserAgents {
		if re.MatchString(values[0]) {
			return true
		}
	}
	return false
}

// redirectWWW answers with a redirect to the URL of r on the host with "www."
// in front. When the APPEND_SLASH redirect applies to r, the path of the
// target ends in a slash.
func (o CommonOptions) redirectWWW(w http.ResponseWriter, r *http.Request, host string) {
	path := ""
	if o.PathWithSlash != nil {
		var err error
		if path, err = o.PathWithSlash(r); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if path == "" {
		path = FullPath(r, false)
	}
	scheme := "http"
	if IsSecure(r, o.ProxySSLHeader) {
		scheme = "https"
	}
	status := o.RedirectStatus
	if status == 0 {
		status = http.StatusMovedPermanently
	}
	w.Header().Set("Location", scheme+"://www."+host+path)
	w.WriteHeader(status)
}
