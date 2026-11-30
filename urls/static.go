package urls

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Static returns the route that serves the files under prefix with view
// during development, Django's django.conf.urls.static.static(). The route
// matches the paths that start with prefix and captures the rest as "path",
// which staticfiles.Serve reads, so a project serves its uploaded files with
//
//	urls.Static(s.MediaURL, staticfiles.Serve(s.MediaRoot), s.Debug)
//
// It returns no route when debug is false, as Django's helper returns none
// unless DEBUG is on, and none for a prefix that names a host, such as the URL
// of a CDN, whose files another server delivers. It panics for an empty
// prefix, which would take over every path of the site; Django raises
// ImproperlyConfigured.
func Static(prefix string, view http.Handler, debug bool) []Route {
	if prefix == "" {
		panic("urls: Static: Empty static prefix not permitted")
	}
	if u, err := url.Parse(prefix); !debug || (err == nil && u.Host != "") {
		return nil
	}
	expr := "^" + regexp.QuoteMeta(strings.TrimLeft(prefix, "/")) + "(?P<path>.*)$"
	return []Route{RePath(expr, view, "")}
}
