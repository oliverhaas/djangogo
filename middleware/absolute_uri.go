package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/urls"
)

// FullPath is Django's HttpRequest.get_full_path: the path of r with its
// script name (urls.RequestPath), escaped as Django's escape_uri_path escapes
// it, and the query string of r. With
// forceAppendSlash a path that does not end in a slash gains one.
func FullPath(r *http.Request, forceAppendSlash bool) string {
	path := urls.RequestPath(r)
	full := iri.Quote(path, "/:@&+$,!*'()")
	if forceAppendSlash && !strings.HasSuffix(path, "/") {
		full += "/"
	}
	if r.URL.RawQuery != "" {
		full += "?" + iri.ToURI(r.URL.RawQuery)
	}
	return full
}

// BuildAbsoluteURI is Django's HttpRequest.build_absolute_uri. It returns a
// location with a scheme and a host as it is, and resolves any other one
// against the URL of r. An empty location stands for the full path of r.
// The URL of r has the scheme "https" when secure is set (see IsSecure), else
// "http", and the host that the AllowedHosts middleware validated, else
// r.Host. The result is encoded as Django's iri_to_uri encodes it.
//
// Go: an empty location is Django's location=None. Django resolves an empty
// string against the path of the request without its query string.
func BuildAbsoluteURI(r *http.Request, location string, secure bool) string {
	if location == "" {
		// The full path goes behind "//" so that a path that starts with
		// "//" is not read as a host.
		location = "//" + FullPath(r, false)
	}
	scheme, netloc, path := urlSplit(location)
	if scheme != "" && netloc != "" {
		return iri.ToURI(location)
	}
	base := &url.URL{Scheme: "http", Host: r.Host, Path: urls.RequestPath(r)}
	if secure {
		base.Scheme = "https"
	}
	if host, ok := ValidatedHost(r); ok {
		base.Host = host
	}
	schemeHost := base.Scheme + "://" + base.Host
	if strings.HasPrefix(path, "/") && scheme == "" && netloc == "" &&
		!strings.Contains(path, "/./") && !strings.Contains(path, "/../") {
		// The common case needs no resolution: an absolute path without dot
		// segments. A location that starts with "//" and names no host uses
		// the scheme and the host of r.
		return iri.ToURI(schemeHost + strings.TrimPrefix(location, "//"))
	}
	ref, err := url.Parse(location)
	if err != nil {
		return iri.ToURI(schemeHost + "/" + strings.TrimLeft(location, "/"))
	}
	return iri.ToURI(base.ResolveReference(ref).String())
}

// urlSplit returns the scheme, the network location and the path of rawURL
// as Python's urllib.parse.urlsplit splits them. The scheme is lower-cased.
func urlSplit(rawURL string) (scheme, netloc, path string) {
	rest := rawURL
	if i := strings.IndexByte(rest, ':'); i > 0 && isSchemeName(rest[:i]) {
		scheme, rest = strings.ToLower(rest[:i]), rest[i+1:]
	}
	if after, ok := strings.CutPrefix(rest, "//"); ok {
		end := strings.IndexAny(after, "/?#")
		if end < 0 {
			end = len(after)
		}
		netloc, rest = after[:end], after[end:]
	}
	if end := strings.IndexAny(rest, "?#"); end >= 0 {
		rest = rest[:end]
	}
	return scheme, netloc, rest
}

// isSchemeName reports whether s is a URL scheme as Python's urlsplit takes
// it: an ASCII letter followed by letters, digits, "+", "-" and ".".
func isSchemeName(s string) bool {
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return false
		}
	}
	return s != ""
}
