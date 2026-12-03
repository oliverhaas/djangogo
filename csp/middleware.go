package csp

import (
	"context"
	"net/http"
	"sync"
)

// Options configures Middleware.
type Options struct {
	// Policy is the policy of the Content-Security-Policy header
	// (SECURE_CSP). An empty policy adds no header.
	Policy Policy
	// ReportOnly is the policy of the Content-Security-Policy-Report-Only
	// header (SECURE_CSP_REPORT_ONLY). An empty policy adds no header.
	ReportOnly Policy
}

// stateKey is the context key of the state of a request.
type stateKey struct{}

// state is what Middleware keeps for one request: its nonce and the policies
// of the two headers, which Override and ReportOnlyOverride replace.
type state struct {
	nonce LazyNonce

	mu         sync.Mutex
	policy     Policy
	reportOnly Policy
	// overridden and reportOnlyOverridden are set by the first override, so
	// that the outermost of nested overrides wins, as in Django.
	overridden           bool
	reportOnlyOverridden bool
}

// Middleware is Django's ContentSecurityPolicyMiddleware. It gives every
// request a nonce (GetNonce) and adds the Content-Security-Policy and
// Content-Security-Policy-Report-Only headers with the policies of opts to
// every response. A header that the handler set already is kept, and an
// empty policy adds no header. A Nonce value in a policy becomes the nonce of
// the request when the handler or its template used it, and is dropped
// otherwise.
func Middleware(opts Options) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			st := &state{policy: opts.Policy, reportOnly: opts.ReportOnly}
			r = r.WithContext(context.WithValue(r.Context(), stateKey{}, st))
			rw := &responseWriter{ResponseWriter: w, st: st}
			// A handler that returns or panics without writing gets the
			// headers too: net/http, or the middleware that recovers the
			// panic, sends its response later.
			defer rw.addHeaders()
			next.ServeHTTP(rw, r)
		})
	}
}

// stateOf returns the state that Middleware stored for r, or nil.
func stateOf(r *http.Request) *state {
	st, _ := r.Context().Value(stateKey{}).(*state)
	return st
}

// GetNonce returns the nonce of the request, Django's get_nonce. It is nil
// when the request did not pass through Middleware.
func GetNonce(r *http.Request) *LazyNonce {
	if st := stateOf(r); st != nil {
		return &st.nonce
	}
	return nil
}

// Override is Django's csp_override decorator: the responses of next get the
// policy p in the Content-Security-Policy header in place of the policy of
// Middleware. An empty policy sends no header. When overrides are nested, the
// outermost one wins. It has no effect on a request that did not pass
// through Middleware.
func Override(p Policy) func(http.Handler) http.Handler {
	return override(p, false)
}

// ReportOnlyOverride is Django's csp_report_only_override decorator, Override
// for the Content-Security-Policy-Report-Only header.
func ReportOnlyOverride(p Policy) func(http.Handler) http.Handler {
	return override(p, true)
}

// override returns the decorator of Override or, with reportOnly,
// ReportOnlyOverride.
func override(p Policy, reportOnly bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if st := stateOf(r); st != nil {
				st.mu.Lock()
				switch {
				case reportOnly && !st.reportOnlyOverridden:
					st.reportOnly, st.reportOnlyOverridden = p, true
				case !reportOnly && !st.overridden:
					st.policy, st.overridden = p, true
				}
				st.mu.Unlock()
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ContextProcessor adds the nonce of the request to the template context as
// csp_nonce (Django's context processor csp). Printing it makes the nonce,
// so a page whose template prints it gets a policy with it. Without
// Middleware it is nil.
//
// {% if csp_nonce %} is true whenever Middleware ran. In Django it is false
// until the nonce is made; in Go, LazyNonce.Generated tells that.
func ContextProcessor(r *http.Request) map[string]any {
	if n := GetNonce(r); n != nil {
		return map[string]any{"csp_nonce": n}
	}
	return map[string]any{"csp_nonce": nil}
}

// responseWriter adds the headers right before the response header is sent.
type responseWriter struct {
	http.ResponseWriter
	st *state
	// done guards against adding the headers twice.
	done bool
}

// Unwrap returns the wrapped writer for http.ResponseController.
func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// WriteHeader adds the headers and writes the status. An informational
// status (1xx other than 101) leaves them for the final header.
func (w *responseWriter) WriteHeader(code int) {
	if code >= 200 || code == http.StatusSwitchingProtocols || code < 100 {
		w.addHeaders()
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write adds the headers before the first bytes of the body.
func (w *responseWriter) Write(b []byte) (int, error) {
	w.addHeaders()
	return w.ResponseWriter.Write(b)
}

// Flush adds the headers and flushes the wrapped writer.
func (w *responseWriter) Flush() {
	w.addHeaders()
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// addHeaders adds the two headers on the first call, Django's
// process_response.
func (w *responseWriter) addHeaders() {
	if w.done {
		return
	}
	w.done = true
	st := w.st
	nonce := ""
	if st.nonce.Generated() {
		nonce = st.nonce.String()
	}
	st.mu.Lock()
	policy, reportOnly := st.policy, st.reportOnly
	st.mu.Unlock()
	h := w.Header()
	for header, p := range map[string]Policy{HeaderEnforce: policy, HeaderReportOnly: reportOnly} {
		if len(p) > 0 && h.Values(header) == nil {
			h.Set(header, BuildPolicy(p, nonce))
		}
	}
}
