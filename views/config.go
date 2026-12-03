package views

import (
	"net/http"
	"sync/atomic"
)

// Config holds the settings of Django that the views read.
type Config struct {
	// Debug makes ServeError answer a 404 with the technical 404 page instead
	// of the 404.html of the project, and a 400 and a 500 with the technical
	// 500 page of the error (DEBUG).
	Debug bool
	// IsSecure reports whether a request reached the site over HTTPS, Django's
	// request.is_secure with SECURE_PROXY_SSL_HEADER. The technical 404 page
	// builds the URL of the request with it. Nil means r.TLS != nil.
	IsSecure func(r *http.Request) bool
}

// current is the active configuration. It is replaced as a whole, so a
// reader never sees a half-applied change.
var current atomic.Pointer[Config]

// Configure replaces the settings and returns a function that puts the
// previous ones back. Call it at startup, before the views serve requests; a
// test that changes the settings defers the restore function and must not run
// in parallel with other tests.
func Configure(cfg Config) (restore func()) {
	next := cfg
	prev := current.Swap(&next)
	return func() { current.Store(prev) }
}

// CurrentConfig returns the active settings: those passed to Configure, or
// the zero Config (Debug off) before the first call.
func CurrentConfig() Config {
	if cfg := current.Load(); cfg != nil {
		return *cfg
	}
	return Config{}
}

// isSecure reports whether r reached the site over HTTPS, as configured.
func (c Config) isSecure(r *http.Request) bool {
	if c.IsSecure != nil {
		return c.IsSecure(r)
	}
	return r.TLS != nil
}
