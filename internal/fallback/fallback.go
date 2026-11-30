// Package fallback holds the middleware of the redirects and the flatpages
// apps: the rest of the project answers a request first, and a 404 it sends
// is held back so that the middleware can answer the request another way.
package fallback

import (
	"bytes"
	"maps"
	"net/http"
)

// Middleware returns a middleware that runs the next handler and calls
// answer when that handler answers 404. answer writes a response and returns
// true, or writes nothing and returns false to send the 404. A response of
// any other status goes out as the next handler writes it.
//
// While answer runs, the response has the headers it had before the next
// handler ran. The headers that the next handler set come back when the 404
// goes out.
func Middleware(answer func(w http.ResponseWriter, r *http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			before := w.Header().Clone()
			hw := &holdWriter{ResponseWriter: w}
			next.ServeHTTP(hw, r)
			if !hw.held {
				return
			}
			h := w.Header()
			notFound := h.Clone()
			reset(h, before)
			if answer(w, r) {
				return
			}
			reset(h, notFound)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(hw.body.Bytes())
		})
	}
}

// reset replaces the headers h with to.
func reset(h, to http.Header) {
	clear(h)
	maps.Copy(h, to)
}

// holdWriter passes a response through, except a 404: it holds the status
// and the body of a 404 back until the middleware has tried to answer.
type holdWriter struct {
	http.ResponseWriter
	// wrote is set once the status is sent or held.
	wrote bool
	// held is set when the status is a held 404.
	held bool
	// body is the body of the held 404.
	body bytes.Buffer
}

// WriteHeader holds a 404 back and sends any other status.
func (w *holdWriter) WriteHeader(code int) {
	informational := code >= 100 && code < 200 && code != http.StatusSwitchingProtocols
	switch {
	case w.held:
		return
	case !w.wrote && code == http.StatusNotFound:
		w.wrote, w.held = true, true
		return
	case !informational:
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write keeps the body of a held 404 and sends any other body.
func (w *holdWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.held {
		return w.body.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

// Flush sends what was written so far, except a held 404.
func (w *holdWriter) Flush() {
	if w.held {
		return
	}
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap returns the wrapped writer, for http.ResponseController.
func (w *holdWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
