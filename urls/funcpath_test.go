package urls_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/urls"
)

// funcPathView is a view function for TestFuncPath.
func funcPathView(http.ResponseWriter, *http.Request) {}

// funcPathType is a view type for TestFuncPath.
type funcPathType struct{}

// ServeHTTP does nothing.
func (*funcPathType) ServeHTTP(http.ResponseWriter, *http.Request) {}

// namedView names its view itself, as the handlers of views.Handler do.
type namedView struct{ http.Handler }

// FuncPath returns a fixed name.
func (namedView) FuncPath() string { return "example.com/blog.archive" }

// No Django test exists: FuncPath names a view function by the import path of
// its package and its name, a view type the same way, and follows the
// Unwrap() http.Handler methods of wrappers such as csrf.Exempt down to the
// view, as Django's _func_path names the module and the qualified name of the
// view.
func TestFuncPath(t *testing.T) {
	for _, tc := range []struct {
		handler http.Handler
		want    string
	}{
		{http.HandlerFunc(funcPathView), "github.com/oliverhaas/djangogo/urls_test.funcPathView"},
		{&funcPathType{}, "github.com/oliverhaas/djangogo/urls_test.funcPathType"},
		{csrf.Exempt(http.HandlerFunc(funcPathView)), "github.com/oliverhaas/djangogo/urls_test.funcPathView"},
		{namedView{}, "example.com/blog.archive"},
		{nil, ""},
	} {
		m := &urls.ResolverMatch{Handler: tc.handler}
		if got := m.FuncPath(); got != tc.want {
			t.Errorf("FuncPath of %T = %q, want %q", tc.handler, got, tc.want)
		}
	}
}
