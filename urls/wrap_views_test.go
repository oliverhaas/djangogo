package urls_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// tagView returns a wrapper that writes tag before and after the view, and
// records the name of the route it wraps.
func tagView(tag string, names *[]string) func(http.Handler, *urls.ResolverMatch) http.Handler {
	return func(view http.Handler, m *urls.ResolverMatch) http.Handler {
		*names = append(*names, m.URLName)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, tag+"(")
			view.ServeHTTP(w, r)
			_, _ = io.WriteString(w, ")")
		})
	}
}

// TestWrapViews checks that a Router wraps the view of the route it matched,
// the wrapper of the outer middleware outermost, after the view hooks ran,
// and that a Router that the view serves in turn does not wrap its own view a
// second time.
//
// No Django test exists: Django's handler wraps the view itself, in
// make_view_atomic.
func TestWrapViews(t *testing.T) {
	var names []string
	inner := urls.NewRouter(urls.PathFunc("page/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "view")
	}, "page"))
	router := urls.NewRouter(
		urls.PathFunc("plain/", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "view")
		}, "plain"),
		urls.RePath(`^sub/`, http.StripPrefix("/sub", inner), "sub"),
		urls.PathFunc("hooked/", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "view")
		}, "hooked"),
	)
	handler := urls.WrapViews(tagView("outer", &names))(
		urls.ProcessView(func(w http.ResponseWriter, _ *http.Request, m *urls.ResolverMatch) bool {
			if m.URLName != "hooked" {
				return false
			}
			_, _ = io.WriteString(w, "hook")
			return true
		})(urls.WrapViews(tagView("inner", &names))(router)))

	serve := func(path string) string {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Body.String()
	}
	djangotest.AssertEqual(t, serve("/plain/"), "outer(inner(view))")
	djangotest.AssertEqual(t, serve("/sub/page/"), "outer(inner(view))")
	djangotest.AssertEqual(t, serve("/hooked/"), "hook")
	djangotest.AssertEqual(t, strings.Join(names, " "), "plain plain sub sub")
}
