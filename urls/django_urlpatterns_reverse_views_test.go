package urls_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are the ports of tests/urlpatterns_reverse/tests.py
// that reverse a view by its handler value, redirect, name views, or serve a
// request with a URLconf of its own.

// testPkg is the import path of this test package, the module part of the
// view names that FuncPath gives.
const testPkg = "github.com/oliverhaas/djangogo/urls_test"

// assertNoReverseMatch checks that err is a *urls.NoReverseMatch.
func assertNoReverseMatch(t *testing.T, err error) {
	t.Helper()
	var nrm *urls.NoReverseMatch
	if !errors.As(err, &nrm) {
		t.Fatalf("error = %v, want a *urls.NoReverseMatch", err)
	}
}

// assertURL checks a reversed URL.
func assertURL(t *testing.T, got string, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::URLPatternReverse.test_view_func_from_cbv
// Go: reverse() of a view is Router.ReverseView, which finds the route by the
// handler value.
func TestReverseViewFuncFromCBV(t *testing.T) {
	got, err := reverseURLs().ReverseView(viewFuncFromCBV, urls.ReverseOptions{Kwargs: urls.Kwargs{"name": "world"}})
	assertURL(t, got, err, "/hello/world/")
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::URLPatternReverse.test_view_func_from_cbv_no_expected_kwarg
func TestReverseViewFuncFromCBVNoExpectedKwarg(t *testing.T) {
	_, err := reverseURLs().ReverseView(viewFuncFromCBV, urls.ReverseOptions{})
	assertNoReverseMatch(t, err)
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::URLPatternReverse.test_reverse_with_query_from_querydict
func TestReverseWithQueryFromQueryDict(t *testing.T) {
	const queryString = "a=1&b=2&b=3&c=4"
	query, err := url.ParseQuery(queryString)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reverseURLs().ReverseWith("test", urls.ReverseOptions{Query: query})
	assertURL(t, got, err, "/test/1?"+queryString)
}

// view1 is nested_urls.view1.
func view1(http.ResponseWriter, *http.Request) {}

// view2 is nested_urls.view2.
func view2(http.ResponseWriter, *http.Request) {}

// view3 is nested_urls.View3.
type view3 struct{}

// ServeHTTP answers with an empty 200.
func (*view3) ServeHTTP(http.ResponseWriter, *http.Request) {}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ResolverTests.test_namespaced_view_detail
// Go: views are named by FuncPath, the import path of the package and the
// name of the function or type.
func TestIsCallbackNamespacedView(t *testing.T) {
	router := urls.NewRouter(slices.Concat(
		urls.IncludeApp("some/path/", "backend", "nested",
			urls.Path("view1/", http.HandlerFunc(view1), "view1"),
			urls.Path("view3/", &view3{}, "view3"),
		),
		[]urls.Route{urls.Path("view2/", http.HandlerFunc(view2), "view2")},
	)...)
	for name, want := range map[string]bool{
		testPkg + ".view1": true,
		testPkg + ".view2": true,
		testPkg + ".view3": true,
		testPkg + ".blub":  false,
	} {
		if got := router.IsCallback(name); got != want {
			t.Errorf("IsCallback(%q) = %v, want %v", name, got, want)
		}
	}
}

// viewContainer is method_view_urls.ViewContainer.
type viewContainer struct{}

// MethodView is ViewContainer.method_view.
func (viewContainer) MethodView(http.ResponseWriter, *http.Request) {}

// PointerView stands in for ViewContainer.classmethod_view.
func (*viewContainer) PointerView(http.ResponseWriter, *http.Request) {}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ResolverTests.test_view_detail_as_method
// Go: a method value is named after its receiver type. Go has no class
// methods; the second route serves a method with a pointer receiver.
func TestIsCallbackMethodView(t *testing.T) {
	vc := &viewContainer{}
	router := urls.NewRouter(
		urls.Path("", http.HandlerFunc(vc.MethodView), "instance-method-url"),
		urls.Path("", http.HandlerFunc(vc.PointerView), "instance-method-url"),
	)
	for _, name := range []string{testPkg + ".viewContainer.MethodView", testPkg + ".(*viewContainer).PointerView"} {
		if !router.IsCallback(name) {
			t.Errorf("IsCallback(%q) = false, want true", name)
		}
	}
}

// fakeObj is the FakeObj of test_redirect_to_object.
type fakeObj struct{}

// GetAbsoluteURL is FakeObj.get_absolute_url.
func (fakeObj) GetAbsoluteURL() string { return "/hi-there/" }

// redirectLocation redirects with rd to to and returns the status and the
// Location header.
func redirectLocation(t *testing.T, rd views.Redirector, to any, args ...any) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := rd.To(rec, httptest.NewRequest(http.MethodGet, "/", nil), to, args...); err != nil {
		t.Fatalf("redirect to %v: %v", to, err)
	}
	return rec.Code, rec.Header().Get("Location")
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_redirect_to_object
func TestRedirectToObject(t *testing.T) {
	code, location := redirectLocation(t, views.Redirector{}, fakeObj{})
	if code != http.StatusFound || location != "/hi-there/" {
		t.Errorf("redirect = %d %q, want 302 /hi-there/", code, location)
	}
	code, location = redirectLocation(t, views.Redirector{Permanent: true}, fakeObj{})
	if code != http.StatusMovedPermanently || location != "/hi-there/" {
		t.Errorf("permanent redirect = %d %q, want 301 /hi-there/", code, location)
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_redirect_to_view_name
func TestRedirectToViewName(t *testing.T) {
	rd := views.Redirector{Resolver: reverseURLs().Reverse}
	for _, tt := range []struct {
		to   string
		args []any
		want string
	}{
		{"hardcoded2", nil, "/hardcoded/doc.pdf"},
		{"places", []any{1}, "/places/1/"},
		{"headlines", []any{urls.Kwargs{"year": "2008", "month": "02", "day": "17"}}, "/headlines/2008.02.17/"},
	} {
		if _, location := redirectLocation(t, rd, tt.to, tt.args...); location != tt.want {
			t.Errorf("redirect(%q) = %q, want %q", tt.to, location, tt.want)
		}
	}
	if err := rd.To(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), "not-a-view"); err == nil {
		t.Error(`redirect("not-a-view") succeeded, want an error`)
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_redirect_to_url
func TestRedirectToURL(t *testing.T) {
	rd := views.Redirector{Resolver: reverseURLs().Reverse}
	for to, want := range map[string]string{
		"/foo/":               "/foo/",
		"http://example.com/": "http://example.com/",
		"/æøå/abc/":           "/%C3%A6%C3%B8%C3%A5/abc/",
		"/æøå.abc/":           "/%C3%A6%C3%B8%C3%A5.abc/",
		"os.path":             "os.path",
	} {
		if _, location := redirectLocation(t, rd, to); location != want {
			t.Errorf("redirect(%q) = %q, want %q", to, location, want)
		}
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_reverse_by_path_nested
func TestReverseByPathNested(t *testing.T) {
	got, err := reverseURLs().ReverseView(nestedView, urls.ReverseOptions{})
	assertURL(t, got, err, "/includes/nested_path/")
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_redirect_view_object
// Go: redirect(view) is ReverseView followed by Redirector.ToURL.
func TestRedirectViewObject(t *testing.T) {
	router := reverseURLs()
	got, err := router.ReverseView(absoluteKwargsView, urls.ReverseOptions{})
	assertURL(t, got, err, "/absolute_arg_view/")
	_, err = router.ReverseView(absoluteKwargsView, urls.ReverseOptions{Kwargs: urls.Kwargs{"wrong_argument": nil}})
	assertNoReverseMatch(t, err)
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ResolverMatchTests.test_repr
// Ported from Django: tests/urlpatterns_reverse/tests.py::ResolverMatchTests.test_repr_extra_kwargs
// Go: the view is named by FuncPath.
func TestResolverMatchString(t *testing.T) {
	for path, want := range map[string]string{
		"/no_kwargs/42/37/": "ResolverMatch(func=" + testPkg + ".emptyViewFunc, " +
			"args=('42', '37'), kwargs={}, url_name='no-kwargs', app_names=[], " +
			"namespaces=[], route='^no_kwargs/([0-9]+)/([0-9]+)/$')",
		"/mixed_args/1986/11/": "ResolverMatch(func=" + testPkg + ".emptyViewFunc, args=(), " +
			"kwargs={'arg2': '11', 'extra': True}, url_name='mixed-args', " +
			"app_names=[], namespaces=[], " +
			"route='^mixed_args/([0-9]+)/(?P<arg2>[0-9]+)/$', " +
			"captured_kwargs={'arg2': '11'}, extra_kwargs={'extra': True})",
	} {
		if got := mustResolve(t, namespaceURLs(), path).String(); got != want {
			t.Errorf("String() of %s =\n%s\nwant\n%s", path, got, want)
		}
	}
}

// lazyRedirectView is views.LazyRedirectView of reverse_lazy_urls.
type lazyRedirectView struct{}

// ServeHTTP answers with an empty 200.
func (*lazyRedirectView) ServeHTTP(http.ResponseWriter, *http.Request) {}

// Ported from Django: tests/urlpatterns_reverse/tests.py::ResolverMatchTests.test_classbased_repr
func TestResolverMatchStringClassBased(t *testing.T) {
	router := urls.NewRouter(urls.Path("redirect/", &lazyRedirectView{}, ""))
	want := "ResolverMatch(func=" + testPkg + ".lazyRedirectView, " +
		"args=(), kwargs={}, url_name=None, app_names=[], " +
		"namespaces=[], route='redirect/')"
	if got := mustResolve(t, router, "/redirect/").String(); got != want {
		t.Errorf("String() =\n%s\nwant\n%s", got, want)
	}
}

// urlconfRouters returns urlconf_outer and urlconf_inner of the
// RequestURLconfTests. The inner view writes the URLs of the routes "outer"
// and "inner" of the router that serves the request, or "" for a route that
// router does not have, as {% url ... as var %} does.
func urlconfRouters() (outer, inner *urls.Router) {
	innerView := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt := urls.URLconf(r)
		outerURL, _ := rt.Reverse("outer")
		innerURL, _ := rt.Reverse("inner")
		_, _ = fmt.Fprintf(w, "outer:%s,inner:%s", outerURL, innerURL)
	})
	innerRoutes := func() []urls.Route { return []urls.Route{urls.Path("second_test/", innerView, "inner")} }
	inner = urls.NewRouter(innerRoutes()...)
	outer = urls.NewRouter(slices.Concat(
		[]urls.Route{urls.Path("test/me/", innerView, "outer")},
		urls.Include("inner_urlconf/", "", innerRoutes()...),
	)...)
	return outer, inner
}

// changeURLconf is ChangeURLconfMiddleware: it sets the URLconf of the
// request to rt, or with a nil rt back to the default, as
// NullChangeURLconfMiddleware does.
func changeURLconf(rt *urls.Router, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, urls.WithURLconf(r, rt))
	})
}

// get serves a GET request for path with h and returns the status and body.
func get(h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

// assertGet checks the status and, when wantBody is not empty, the body of a
// GET request.
func assertGet(t *testing.T, h http.Handler, path string, wantStatus int, wantBody string) {
	t.Helper()
	code, body := get(h, path)
	if code != wantStatus {
		t.Errorf("GET %s: status %d, want %d", path, code, wantStatus)
	}
	if wantBody != "" && body != wantBody {
		t.Errorf("GET %s: body %q, want %q", path, body, wantBody)
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_urlconf
func TestRequestURLconf(t *testing.T) {
	outer, _ := urlconfRouters()
	assertGet(t, outer, "/test/me/", http.StatusOK, "outer:/test/me/,inner:/inner_urlconf/second_test/")
	assertGet(t, outer, "/inner_urlconf/second_test/", http.StatusOK, "")
	assertGet(t, outer, "/second_test/", http.StatusNotFound, "")
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_urlconf_overridden
func TestRequestURLconfOverridden(t *testing.T) {
	outer, inner := urlconfRouters()
	h := changeURLconf(inner, outer)
	assertGet(t, h, "/test/me/", http.StatusNotFound, "")
	assertGet(t, h, "/inner_urlconf/second_test/", http.StatusNotFound, "")
	assertGet(t, h, "/second_test/", http.StatusOK, "outer:,inner:/second_test/")
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_urlconf_overridden_with_null
func TestRequestURLconfOverriddenWithNull(t *testing.T) {
	outer, _ := urlconfRouters()
	h := changeURLconf(nil, outer)
	assertGet(t, h, "/test/me/", http.StatusOK, "outer:/test/me/,inner:/inner_urlconf/second_test/")
	assertGet(t, h, "/inner_urlconf/second_test/", http.StatusOK, "")
	assertGet(t, h, "/second_test/", http.StatusNotFound, "")
}

// reverseInResponse is ReverseInnerInResponseMiddleware and
// ReverseOuterInResponseMiddleware: after the view it replaces the response
// with the URL of the route name, reversed with the URLconf of the request.
// A failed reverse is stored in *errp.
func reverseInResponse(name string, errp *error, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(httptest.NewRecorder(), r)
		u, err := urls.URLconf(r).Reverse(name)
		if err != nil {
			*errp = err
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, u)
	})
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_reverse_inner_in_response_middleware
// Go: the middleware takes the URLconf from the request with urls.URLconf.
func TestReverseInnerInResponseMiddleware(t *testing.T) {
	outer, inner := urlconfRouters()
	var err error
	h := changeURLconf(inner, reverseInResponse("inner", &err, outer))
	assertGet(t, h, "/second_test/", http.StatusOK, "/second_test/")
	if err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_reverse_outer_in_response_middleware
func TestReverseOuterInResponseMiddleware(t *testing.T) {
	outer, inner := urlconfRouters()
	var err error
	h := changeURLconf(inner, reverseInResponse("outer", &err, outer))
	get(h, "/second_test/")
	const msg = "Reverse for 'outer' not found. 'outer' is not a valid view function or pattern name."
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("error = %v, want it to contain %q", err, msg)
	}
}

// badView is views.bad_view.
func badView(http.ResponseWriter, *http.Request) {
	panic(errors.New("I don't think I'm getting good value for this view"))
}

// Ported from Django: tests/urlpatterns_reverse/tests.py::DefaultErrorHandlerTests.test_default_handler
// Go: without a NotFoundHandler the router answers with http.NotFound, and
// the panic of a view reaches the caller, as the test client of Django raises
// the exception of the view.
func TestDefaultErrorHandler(t *testing.T) {
	router := urls.NewRouter(
		urls.Path("test_view/", emptyView, "test_view"),
		urls.Path("bad_view/", http.HandlerFunc(badView), "bad_view"),
	)
	assertGet(t, router, "/test/", http.StatusNotFound, "")
	defer func() {
		const msg = "I don't think I'm getting good value for this view"
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), msg) {
			t.Fatalf("panic = %v, want %q", r, msg)
		}
	}()
	get(router, "/bad_view/")
}

// No Go counterpart: tests/urlpatterns_reverse/tests.py::NoURLPatternsTests.test_no_urls_exception: Go has no URLconf module to import; routes are values, so a missing urlpatterns variable and its circular import hint have no cause
// No Go counterpart: tests/urlpatterns_reverse/tests.py::NoRootUrlConfTests.test_no_handler_exception: same reason; a Go application is given its router
// No Go counterpart: tests/urlpatterns_reverse/tests.py::URLPatternReverse.test_reverse_with_invalid_fragment: ReverseOptions.Fragment is a string, so the compiler rejects the other types
// No Go counterpart: tests/urlpatterns_reverse/tests.py::URLPatternReverse.test_reverse_with_invalid_query: ReverseOptions.Query is a url.Values, so the compiler rejects the other types
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ResolverTests.test_resolver_repr: a Router has no repr, and its includes are never Python lists
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ResolverTests.test_reverse_lazy_object_coercion_by_resolve: Go has no lazy string objects; Resolve takes a string
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ResolverTests.test_populate_concurrency: NewRouter builds the reverse index once, before the router serves; there is no thread-local populating flag
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ReverseLazyTest.test_redirect_with_lazy_reverse: reverse_lazy defers reversing until the URLconf has been imported; a Go router exists before the views that reverse with it
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ReverseLazyTest.test_user_permission_with_lazy_reverse: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ReverseLazyTest.test_inserting_reverse_lazy_into_string: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ReverseLazySettingsTest.test_lazy_in_settings: same reason; settings are a Go struct, not a module with import cycles
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ReverseShortcutTests.test_no_illegal_imports: redirect never imports modules
// No Go counterpart: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_reverse_inner_in_streaming: Django resets its thread-local URLconf before a streamed body runs; a Go handler writes the stream with the request, and its URLconf, in hand
// No Go counterpart: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_reverse_outer_in_streaming: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::RequestURLconfTests.test_urlconf_is_reset_after_request: there is no process-wide URLconf to reset; WithURLconf sets it for one request
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ErrorHandlerResolutionTests.test_named_handlers: error handlers are not looked up by dotted path; a Router has a NotFoundHandler field
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ErrorHandlerResolutionTests.test_callable_handlers: there is no resolve_error_handler; the 404 handler is the NotFoundHandler field, and the 400, 403 and 500 pages come from views.Configure
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ResolverMatchTests.test_repr_functools_partial: Go has no functools.partial; a closure is named after the function that made it
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ResolverMatchTests.test_pickling: pickling
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_view_loading: views are not loaded from dotted paths
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_view_does_not_exist: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_attributeerror_not_hidden: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_non_string_value: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_string_without_dot: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_module_does_not_exist: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_parent_module_does_not_exist: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::ViewLoadingTests.test_not_callable: same reason; a route holds an http.Handler, which is callable by its type
// No Go counterpart: tests/urlpatterns_reverse/tests.py::IncludeTests.test_include_4_tuple: Include takes its namespaces as typed arguments, not as a tuple
// No Go counterpart: tests/urlpatterns_reverse/tests.py::IncludeTests.test_include_3_tuple: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::IncludeTests.test_include_3_tuple_namespace: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::LookaheadTests.test_valid_resolve: Go's regexp package (RE2) has no lookahead or lookbehind
// No Go counterpart: tests/urlpatterns_reverse/tests.py::LookaheadTests.test_invalid_resolve: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::LookaheadTests.test_valid_reverse: same reason
// No Go counterpart: tests/urlpatterns_reverse/tests.py::LookaheadTests.test_invalid_reverse: same reason
