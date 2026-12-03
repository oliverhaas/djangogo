package urls

import (
	"net/http"
	"reflect"
	"runtime"
	"strings"
)

// FuncPath returns the dotted path of the view of the match, Django's
// _func_path: the import path of the package of the view and the name of its
// function or type, as "example.com/blog.archive". It follows the
// Unwrap() http.Handler methods of wrappers down to the view, and a handler
// with a FuncPath() string method names its view itself, as the handlers of
// views.Handler name the function they wrap. It is empty without a handler.
func (m *ResolverMatch) FuncPath() string {
	h := m.Handler
	for h != nil {
		if f, ok := h.(interface{ FuncPath() string }); ok {
			return f.FuncPath()
		}
		u, ok := h.(interface{ Unwrap() http.Handler })
		if !ok {
			break
		}
		h = u.Unwrap()
	}
	if h == nil {
		return ""
	}
	if fn, ok := h.(http.HandlerFunc); ok {
		// A method value is named with the suffix "-fm".
		return strings.TrimSuffix(runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name(), "-fm")
	}
	t := reflect.TypeOf(h)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.PkgPath() == "" {
		return t.String()
	}
	return t.PkgPath() + "." + t.Name()
}
