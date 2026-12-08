package views_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's tests/decorators/tests.py.

// fullyDecorated is the view of Django's DecoratorsTest.
func fullyDecorated(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("<html><body>dummy</body></html>"))
}

// fullyDecoratedPath is the name that urls.ResolverMatch.FuncPath gives
// fullyDecorated, Django's __name__.
const fullyDecoratedPath = "github.com/oliverhaas/djangogo/views_test.fullyDecorated"

// viewDecorators are the decorators of Django's full_decorator that djangogo
// has, by the name of the Django decorator, followed by the clickjacking
// decorators, sensitive_post_parameters and conditional_page.
var viewDecorators = []struct {
	name     string
	decorate func(http.Handler) http.Handler
}{
	// django.views.decorators.http
	{"require_http_methods", views.RequireMethods(http.MethodGet)},
	{"require_GET", views.RequireGET},
	{"require_POST", views.RequirePOST},
	{"require_safe", views.RequireSafe},
	{"condition", httpcache.Condition(nil, nil)},
	// django.views.decorators.vary
	{"vary_on_headers", httpcache.VaryOnHeaders("Accept-language")},
	{"vary_on_cookie", httpcache.VaryOnCookie},
	// django.views.decorators.cache
	{"cache_control", httpcache.CacheControl("private")},
	{"never_cache", httpcache.NeverCache},
	// django.contrib.auth.decorators
	{"user_passes_test", auth.UserPassesTest(func(auth.BaseUser) bool { return true })},
	{"login_required", auth.LoginRequired("")},
	{"permission_required", auth.PermissionRequired("change_world")},
	// django.contrib.admin.views.decorators
	{"staff_member_required", auth.StaffRequired()},
	// Not in Django's full_decorator.
	{"xframe_options_deny", middleware.XFrameOptionsDeny},
	{"xframe_options_sameorigin", middleware.XFrameOptionsSameOrigin},
	{"xframe_options_exempt", middleware.XFrameOptionsExempt},
	{"sensitive_post_parameters", middleware.SensitivePostParameters()},
	{"conditional_page", httpcache.ConditionalGet()},
}

// Ported from Django: tests/decorators/tests.py::DecoratorsTest.test_attributes
//
// Go: functools.wraps keeps the name and the attributes of a decorated
// Django view. A Go decorator keeps them with an Unwrap() http.Handler
// method: urls.ResolverMatch.FuncPath names the view under the decorators,
// and csrf.IsExempt finds the mark of csrf.Exempt, the counterpart of an
// attribute in __dict__. A Go function has no docstring to keep. cache_page,
// keep_lazy, keep_lazy_text, lazy and mark_safe are left out: djangogo has no
// decorator of a view for them. The port also checks each decorator alone,
// so that a failure names it.
func TestDecoratorsAttributes(t *testing.T) {
	exemptView := csrf.Exempt(http.HandlerFunc(fullyDecorated))
	check := func(t *testing.T, view http.Handler) {
		t.Helper()
		djangotest.AssertEqual(t, (&urls.ResolverMatch{Handler: view}).FuncPath(), fullyDecoratedPath)
		djangotest.AssertEqual(t, csrf.IsExempt(view), true)
	}
	decorators := make([]func(http.Handler) http.Handler, 0, len(viewDecorators))
	for _, d := range viewDecorators {
		t.Run(d.name, func(t *testing.T) { check(t, d.decorate(exemptView)) })
		decorators = append(decorators, d.decorate)
	}
	check(t, middleware.Chain(decorators...)(exemptView))
}

// Ported from Django: tests/decorators/tests.py::DecoratorsTest.test_user_passes_test_composition
//
// Go: the tests record their calls in a slice of the test, where Django's
// write to an attribute of a dummy user, and the view answers 200 where
// Django's returns that attribute.
func TestUserPassesTestComposition(t *testing.T) {
	var applied []string
	test := func(name string) func(auth.BaseUser) bool {
		return func(auth.BaseUser) bool {
			applied = append(applied, name)
			return true
		}
	}
	var callback http.Handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	callback = auth.UserPassesTest(test("test1"))(callback)
	callback = auth.UserPassesTest(test("test2"))(callback)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 1, Username: "testclient", IsActive: true}))
	rec := httptest.NewRecorder()
	callback.ServeHTTP(rec, req)
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, applied, []string{"test2", "test1"})
}

// Django's method_decorator turns a decorator of a view function into one of
// a method. A Go method value, such as obj.Method, is a function of the same
// type, so a decorator wraps it as it is, and a view type is decorated as a
// whole http.Handler. Go has no decorator syntax, attributes of functions or
// descriptors either.
//
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_preserve_signature: see above
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_preserve_attributes: same reason; Go functions have no attributes
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_new_attribute: same reason
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_bad_iterable: same reason
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_argumented: same reason
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_descriptors: same reason; Go has no descriptors
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_class_decoration: same reason
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_tuple_of_decorators: same reason; middleware.Chain composes decorators in the same order
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_invalid_non_callable_attribute_decoration: same reason; the compiler rejects a decorator of a value that is not a handler
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_invalid_method_name_to_decorate: same reason; the compiler rejects a method that does not exist
// No Go counterpart: tests/decorators/tests.py::MethodDecoratorTests.test_wrapper_assignments: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_preserve_signature: async views are out of scope, and method_decorator has no Go counterpart
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_preserve_attributes: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_new_attribute: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_bad_iterable: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_argumented: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_descriptors: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_class_decoration: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_tuple_of_decorators: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_wrapper_assignments: same reason
// No Go counterpart: tests/decorators/tests.py::AsyncMethodDecoratorTests.test_markcoroutinefunction_applied: same reason; Go has no coroutine functions to mark
