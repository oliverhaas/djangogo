package httpcache

import (
	"bufio"
	"net"
	"net/http"
	"time"
)

// hookWriter is the http.ResponseWriter the decorators hand to the view. It
// runs a hook once, right before the header is sent, which is the last moment
// a header can still be changed.
type hookWriter struct {
	http.ResponseWriter
	hook func()
	ran  bool
}

// run runs the hook unless it ran already.
func (w *hookWriter) run() {
	if !w.ran {
		w.ran = true
		w.hook()
	}
}

// WriteHeader runs the hook and sends the header. An informational status
// (1xx other than 101) is passed on without the hook, because the final header
// is still to come.
func (w *hookWriter) WriteHeader(code int) {
	if code < 100 || code > 199 || code == http.StatusSwitchingProtocols {
		w.run()
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write runs the hook and writes body bytes.
func (w *hookWriter) Write(p []byte) (int, error) {
	w.run()
	return w.ResponseWriter.Write(p)
}

// Flush implements http.Flusher. It does nothing when the wrapped writer
// cannot flush.
func (w *hookWriter) Flush() {
	_ = w.FlushError()
}

// FlushError runs the hook and sends everything written so far. It is the
// method http.ResponseController calls.
func (w *hookWriter) FlushError() error {
	w.run()
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Hijack implements http.Hijacker by delegation. After it the view owns the
// connection and the hook no longer runs.
func (w *hookWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.ran = true
	}
	return conn, rw, err
}

// Unwrap returns the wrapped writer, so that http.ResponseController reaches
// the features this type does not delegate itself.
func (w *hookWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// serveWithHook serves r with next and runs hook right before the header of
// the response is sent. A view that writes nothing gets its header sent by
// net/http after it returned, so the hook runs then.
func serveWithHook(next http.Handler, w http.ResponseWriter, r *http.Request, hook func()) {
	hw := &hookWriter{ResponseWriter: w, hook: hook}
	next.ServeHTTP(hw, r)
	hw.run()
}

// decorated is a view with a decorator around it. Its Unwrap method lets
// urls.ResolverMatch.FuncPath name the view and csrf.IsExempt find a mark
// under the decorator, as functools.wraps keeps the name and the attributes
// of a Django view.
type decorated struct {
	view  http.Handler
	serve func(w http.ResponseWriter, r *http.Request)
}

// ServeHTTP serves the request through the decorator.
func (d *decorated) ServeHTTP(w http.ResponseWriter, r *http.Request) { d.serve(w, r) }

// Unwrap returns the view.
func (d *decorated) Unwrap() http.Handler { return d.view }

// NeverCache adds the headers to the responses of next that keep them from
// ever being cached (Django's never_cache decorator).
func NeverCache(next http.Handler) http.Handler {
	return &decorated{view: next, serve: func(w http.ResponseWriter, r *http.Request) {
		serveWithHook(next, w, r, func() { AddNeverCacheHeaders(w.Header()) })
	}}
}

// CacheControl adds directives to the Cache-Control header of the responses
// of next, as PatchCacheControl does (Django's cache_control decorator).
func CacheControl(directives ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &decorated{view: next, serve: func(w http.ResponseWriter, r *http.Request) {
			serveWithHook(next, w, r, func() { PatchCacheControl(w.Header(), directives...) })
		}}
	}
}

// VaryOnHeaders adds names to the Vary header of the responses of next, as
// PatchVaryHeaders does: a cache then keys a response on the request headers
// of these names as well (Django's vary_on_headers decorator).
func VaryOnHeaders(names ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &decorated{view: next, serve: func(w http.ResponseWriter, r *http.Request) {
			serveWithHook(next, w, r, func() { PatchVaryHeaders(w.Header(), names...) })
		}}
	}
}

// VaryOnCookie adds "Cookie" to the Vary header of the responses of next
// (Django's vary_on_cookie decorator).
func VaryOnCookie(next http.Handler) http.Handler {
	return VaryOnHeaders("Cookie")(next)
}

// Condition answers the conditional requests to next (Django's condition
// decorator). etagFunc returns the ETag of the requested resource and
// lastModified the time it was last modified; either can be nil. They return
// "" and the zero time when the resource has none.
//
// The ETag should be complete, with its quotes, such as `"etag"`: that is the
// only way to tell a weak ETag from a strong one. An unquoted ETag is quoted,
// which makes it a strong one.
//
// When the preconditions of the request fail, Condition answers with a 304
// (Not Modified) or a 412 (Precondition Failed) response instead of calling
// next. For a GET or a HEAD request it adds the ETag and the Last-Modified
// headers to the response, unless the view set them.
func Condition(etagFunc func(*http.Request) string, lastModifiedFunc func(*http.Request) time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return &decorated{view: next, serve: func(w http.ResponseWriter, r *http.Request) {
			var lastModified time.Time
			if lastModifiedFunc != nil {
				if t := lastModifiedFunc(r); !t.IsZero() {
					lastModified = time.Unix(t.Unix(), 0).UTC()
				}
			}
			var etag string
			if etagFunc != nil {
				if e := etagFunc(r); e != "" {
					etag = QuoteETag(e)
				}
			}

			setHeaders := func() {
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					return
				}
				h := w.Header()
				if !lastModified.IsZero() && len(h.Values("Last-Modified")) == 0 {
					h.Set("Last-Modified", HTTPDate(lastModified))
				}
				if etag != "" && len(h.Values("ETag")) == 0 {
					h.Set("ETag", etag)
				}
			}

			switch status := CheckPreconditions(r, etag, lastModified); status {
			case http.StatusNotModified:
				setHeaders()
				w.WriteHeader(status)
			case http.StatusPreconditionFailed:
				logPreconditionFailed(r)
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				setHeaders()
				w.WriteHeader(status)
			default:
				serveWithHook(next, w, r, setHeaders)
			}
		}}
	}
}

// ETag answers the conditional requests to next based on the ETag etagFunc
// returns, as Condition does (Django's etag decorator).
func ETag(etagFunc func(*http.Request) string) func(http.Handler) http.Handler {
	return Condition(etagFunc, nil)
}

// LastModified answers the conditional requests to next based on the time
// lastModifiedFunc returns, as Condition does (Django's last_modified
// decorator).
func LastModified(lastModifiedFunc func(*http.Request) time.Time) func(http.Handler) http.Handler {
	return Condition(nil, lastModifiedFunc)
}
