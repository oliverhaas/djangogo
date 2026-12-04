package urls

import (
	"net/http"
	"reflect"
	"runtime"
	"slices"
	"strings"
)

// FuncPath returns the dotted path of the view of the match, Django's
// _func_path: the import path of the package of the view and the name of its
// function or type, as "example.com/blog.archive". It follows the
// Unwrap() http.Handler methods of wrappers down to the view, and a handler
// with a FuncPath() string method names its view itself, as the handlers of
// views.Handler name the function they wrap. It is empty without a handler.
func (m *ResolverMatch) FuncPath() string { return funcPath(m.Handler) }

// funcPath names a view as FuncPath does. view is an http.Handler or a
// func(http.ResponseWriter, *http.Request).
func funcPath(view any) string {
	for view != nil {
		if f, ok := view.(interface{ FuncPath() string }); ok {
			return f.FuncPath()
		}
		u, ok := view.(interface{ Unwrap() http.Handler })
		if !ok {
			break
		}
		if h := u.Unwrap(); h != nil {
			view = h
		} else {
			view = nil
		}
	}
	if view == nil {
		return ""
	}
	switch fn := view.(type) {
	case http.HandlerFunc:
		return funcName(reflect.ValueOf(fn))
	case func(http.ResponseWriter, *http.Request):
		return funcName(reflect.ValueOf(fn))
	}
	t := reflect.TypeOf(view)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.PkgPath() == "" {
		return t.String()
	}
	return t.PkgPath() + "." + t.Name()
}

// funcName returns the qualified name of a function value. A method value is
// named with the suffix "-fm", which is dropped.
func funcName(fn reflect.Value) string {
	if fn.IsNil() {
		return ""
	}
	return strings.TrimSuffix(runtime.FuncForPC(fn.Pointer()).Name(), "-fm")
}

// IsCallback reports whether a route of rt, in any include, serves the view
// that FuncPath names name, Django's URLResolver._is_callback. The admin
// documentation uses it to show only views that the URLconf serves.
func (rt *Router) IsCallback(name string) bool {
	var walk func(n *node) bool
	walk = func(n *node) bool {
		if n.leaf != nil {
			return name != "" && funcPath(n.leaf.handler) == name
		}
		return slices.ContainsFunc(n.children, walk)
	}
	return walk(rt.root)
}
