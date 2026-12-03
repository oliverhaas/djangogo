package urls

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
)

// scriptPrefix is the prefix SetScriptPrefix set, nil for none.
var scriptPrefix atomic.Pointer[string]

// SetScriptPrefix sets the script prefix, the path under which the site is
// served. Reverse puts it in front of every URL it builds. A prefix without a
// trailing slash gets one. It is Django's set_script_prefix; djangogo.New
// sets it from Settings.ForceScriptName, as django.setup() does.
func SetScriptPrefix(prefix string) {
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	scriptPrefix.Store(&prefix)
}

// ScriptPrefix returns the script prefix, "/" when none is set. It is
// Django's get_script_prefix.
func ScriptPrefix() string {
	if p := scriptPrefix.Load(); p != nil {
		return *p
	}
	return "/"
}

// ClearScriptPrefix unsets the script prefix, Django's clear_script_prefix.
func ClearScriptPrefix() { scriptPrefix.Store(nil) }

// scriptNameKey is the context key of the script name of a request.
type scriptNameKey struct{}

// WithScriptName returns a middleware that serves the site under name, the
// SCRIPT_NAME of Django's request handlers. A request path that starts with
// name loses it, so that the routes see the path below it, Django's
// path_info. A path without it stays as it is: that is the path a proxy
// that strips the prefix sends. Each request keeps name as its script name
// for ScriptName and RequestPath. An empty name or "/" changes nothing.
//
// Go: the server sees the whole path, as Django's ASGI handler does, which
// strips FORCE_SCRIPT_NAME from the path the same way.
func WithScriptName(name string) func(http.Handler) http.Handler {
	prefix := strings.TrimSuffix(name, "/")
	escaped := (&url.URL{Path: prefix}).EscapedPath()
	return func(next http.Handler) http.Handler {
		if prefix == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(context.WithValue(r.Context(), scriptNameKey{}, name))
			if rest, ok := strings.CutPrefix(r.URL.Path, prefix); ok && (rest == "" || rest[0] == '/') {
				u := *r.URL
				u.Path = "/" + strings.TrimPrefix(rest, "/")
				if rawRest, ok := strings.CutPrefix(u.RawPath, escaped); ok && u.RawPath != "" {
					u.RawPath = "/" + strings.TrimPrefix(rawRest, "/")
				} else {
					u.RawPath = ""
				}
				r.URL = &u
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ScriptName returns the script name of r as WithScriptName got it, or ""
// outside it. It is Django's request.META["SCRIPT_NAME"].
func ScriptName(r *http.Request) string {
	name, _ := r.Context().Value(scriptNameKey{}).(string)
	return name
}

// RequestPath returns the whole path of r, Django's request.path: the script
// name of r (see WithScriptName) followed by r.URL.Path, the path the routes
// match, Django's request.path_info.
func RequestPath(r *http.Request) string {
	name := strings.TrimSuffix(ScriptName(r), "/")
	if name == "" {
		return r.URL.Path
	}
	return name + "/" + strings.TrimPrefix(r.URL.Path, "/")
}
