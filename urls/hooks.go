package urls

import (
	"context"
	"net/http"
	"slices"
)

// ViewHook is the process_view method of a Django middleware. A Router calls
// it with the match of the request before the view runs. It returns true when
// it has written the response; the view then does not run.
type ViewHook func(w http.ResponseWriter, r *http.Request, match *ResolverMatch) bool

// ExceptionHook is the process_exception method of a Django middleware. It
// gets an error that a view returned and returns true when it has written the
// response; the error page is then not written.
type ExceptionHook func(w http.ResponseWriter, r *http.Request, err error) bool

// hooks are the hooks of the middleware a request passed through.
type hooks struct {
	view      []ViewHook
	exception []ExceptionHook
	// wrap are the wrappers of WrapViews, the outermost middleware first.
	wrap []func(view http.Handler, m *ResolverMatch) http.Handler
	// inView is set while a Router serves the view, the only time the
	// exception hooks run.
	inView bool
}

// hooksKey is the context key of the hooks of a request.
type hooksKey struct{}

// requestHooks returns the hooks of ctx, or nil.
func requestHooks(ctx context.Context) *hooks {
	h, _ := ctx.Value(hooksKey{}).(*hooks)
	return h
}

// withHooks returns a context with a copy of the hooks of ctx, changed by
// edit.
func withHooks(ctx context.Context, edit func(h *hooks)) context.Context {
	var h hooks
	if old := requestHooks(ctx); old != nil {
		h = hooks{
			view:      slices.Clip(old.view),
			exception: slices.Clip(old.exception),
			wrap:      slices.Clip(old.wrap),
			inView:    old.inView,
		}
	}
	edit(&h)
	return context.WithValue(ctx, hooksKey{}, &h)
}

// ProcessView returns a middleware that adds hook to the view hooks of the
// request, Django's process_view. After a Router resolves the request, it
// runs the hooks in the order of the middleware, before the view. The first
// hook that writes the response ends the request: the later hooks and the
// view do not run. A request that no route matches runs no hook.
func ProcessView(hook ViewHook) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withHooks(r.Context(), func(h *hooks) { h.view = append(h.view, hook) })
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ProcessException returns a middleware that adds hook to the exception
// hooks of the request, Django's process_exception. An error that a view of a
// Router gives to views.ServeError goes to the hooks, from the innermost
// middleware out. The first hook that writes the response ends the request;
// when none does, ServeError writes the error page. The 404 of a URL that no
// route matches, an error of a middleware and a panic do not go to the hooks.
func ProcessException(hook ExceptionHook) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withHooks(r.Context(), func(h *hooks) { h.exception = append(h.exception, hook) })
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// WrapViews returns a middleware that has a Router serve the view of the route
// it matched through wrap: after the view hooks ran, the handler that wrap
// returns for the view and the match serves the request. The wrapper of an
// outer middleware wraps those of the inner ones. A Router that the view
// serves in turn does not wrap its view again. ATOMIC_REQUESTS uses it, as
// Django's handler wraps the view in make_view_atomic.
func WrapViews(wrap func(view http.Handler, m *ResolverMatch) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := withHooks(r.Context(), func(h *hooks) { h.wrap = append(h.wrap, wrap) })
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// HandleException runs the exception hooks of r for err and reports whether
// one of them wrote the response. The hooks run only while a Router serves
// the view of r. views.ServeError calls it first.
func HandleException(w http.ResponseWriter, r *http.Request, err error) bool {
	h := requestHooks(r.Context())
	if h == nil || !h.inView {
		return false
	}
	for _, hook := range slices.Backward(h.exception) {
		if hook(w, r, err) {
			return true
		}
	}
	return false
}

// serveView serves the view of m: the view hooks first, then the view in the
// wrappers of WrapViews, with the exception hooks turned on.
func serveView(w http.ResponseWriter, r *http.Request, m *ResolverMatch) {
	view := m.Handler
	if h := requestHooks(r.Context()); h != nil {
		for _, hook := range h.view {
			if hook(w, r, m) {
				return
			}
		}
		for _, wrap := range slices.Backward(h.wrap) {
			view = wrap(view, m)
		}
		// A Router that the view serves in turn runs the view hooks and the
		// wrappers no second time.
		r = r.WithContext(withHooks(r.Context(), func(h *hooks) {
			h.view = nil
			h.wrap = nil
			h.inView = true
		}))
	}
	view.ServeHTTP(w, r)
}
