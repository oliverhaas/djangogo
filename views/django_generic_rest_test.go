package views_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// No Go counterpart: tests/generic_views/test_base.py::ViewTest.test_no_init_kwargs,
// tests/generic_views/test_base.py::ViewTest.test_no_init_args,
// tests/generic_views/test_base.py::ViewTest.test_invalid_keyword_argument,
// tests/generic_views/test_base.py::ViewTest.test_class_attributes,
// tests/generic_views/test_base.py::ViewTest.test_dispatch_decoration:
// these test as_view(), which turns a class and its keyword arguments into a
// function. A Go view is a struct value: the compiler checks its fields, and
// there is no function with copied attributes.
//
// No Go counterpart: tests/generic_views/test_base.py::ViewTest.test_setup_get_and_head,
// tests/generic_views/test_base.py::ViewTest.test_calling_more_than_once,
// tests/generic_views/test_base.py::ViewTest.test_args_kwargs_request_on_self,
// tests/generic_views/test_base.py::ViewTest.test_overridden_setup,
// tests/generic_views/test_base.py::ViewTest.test_not_calling_parent_setup_error,
// tests/generic_views/test_base.py::ViewTest.test_setup_adds_args_kwargs_request:
// these test the view instance that Django makes for each request and that
// setup() fills with the request, args and kwargs. A Go view is one value for
// all requests; its methods get the request as an argument, and the path
// values come from r.PathValue. A view without a Get field answers HEAD with
// 405, as TestViewHeadNoGet shows.
//
// No Go counterpart: tests/generic_views/test_base.py::TemplateViewTest.test_cached_views:
// cache_page and the cache backends are out of scope.

// unwrapView returns the view under the decorators of h. A decorator has an
// Unwrap() http.Handler method, as functools.wraps keeps the view in Django.
func unwrapView(h http.Handler) http.Handler {
	for {
		u, ok := h.(interface{ Unwrap() http.Handler })
		if !ok {
			return h
		}
		h = u.Unwrap()
	}
}

// Ported from Django: tests/generic_views/test_base.py::TemplateViewTest.test_resolve_view
// Go: the route holds the view value, so the match gives the TemplateView
// with its fields: Django's view_class and view_initkwargs in one value.
func TestTemplateViewResolve(t *testing.T) {
	router := urls.NewRouter(urls.Path("template/content_type/", views.TemplateView{
		TemplateName: "generic_views/robots.txt", ContentType: "text/plain",
	}, ""))
	match, err := router.Resolve("/template/content_type/")
	if err != nil {
		t.Fatal(err)
	}
	view, ok := match.Handler.(views.TemplateView)
	if !ok {
		t.Fatalf("handler is %T, want views.TemplateView", match.Handler)
	}
	djangotest.AssertEqual(t, view.ContentType, "text/plain")
}

// Ported from Django: tests/generic_views/test_base.py::TemplateViewTest.test_resolve_login_required_view
// Go: the guard of auth.LoginRequired keeps the view under it, which Unwrap
// returns.
func TestTemplateViewResolveLoginRequired(t *testing.T) {
	router := urls.NewRouter(urls.Path("template/login_required/",
		auth.LoginRequired("")(views.TemplateView{TemplateName: "generic_views/about.html"}), ""))
	match, err := router.Resolve("/template/login_required/")
	if err != nil {
		t.Fatal(err)
	}
	if view, ok := unwrapView(match.Handler).(views.TemplateView); !ok {
		t.Errorf("view is %T, want views.TemplateView", view)
	}
}

// nonModel is NonModel of Django's tests/generic_views/views.py: an object
// that is not a model.
type nonModel struct{ ID string }

// Ported from Django: tests/generic_views/test_detail.py::DetailViewTest.test_non_model_object_with_meta
// Go: Django's NonModel has a _meta of None. A Go type that is not a
// registered model has no metadata at all, and the view needs none when
// TemplateName and GetObject are set.
func TestDetailViewNonModelObject(t *testing.T) {
	view := views.DetailView[nonModel]{
		Engine:       genericEngine(t),
		TemplateName: "generic_views/detail.html",
		GetObject:    func(*http.Request) (nonModel, error) { return nonModel{ID: "non_model_1"}, nil },
	}
	resp := mount(t, "/detail/nonmodel/{pk}/{$}", view).Get("/detail/nonmodel/1/")
	djangotest.AssertStatus(t, resp, http.StatusOK)
	object, ok := contextValue(t, resp, "object").(nonModel)
	if !ok || object.ID != "non_model_1" {
		t.Errorf("object = %#v, want nonModel non_model_1", contextValue(t, resp, "object"))
	}
}

// No Go counterpart: tests/generic_views/test_detail.py::DetailViewTest.test_deferred_queryset_template_name,
// tests/generic_views/test_detail.py::DetailViewTest.test_deferred_queryset_context_object_name:
// the tests guard against the class of a deferred instance, which once was a
// subclass of the model. A deferred query in Go gives values of the type T,
// and the template name and the context name come from T.
//
// No Go counterpart: tests/generic_views/test_edit.py::ModelFormMixinTests.test_get_form,
// tests/generic_views/test_edit.py::ModelFormMixinTests.test_get_form_checks_for_object:
// the form of a model view is a forms.ModelForm of the type parameter T,
// which the compiler fixes, so there is no get_form_class to take the model
// from the queryset. There is no get_form_kwargs either: the view builds the
// form from Initial, Prefix and the object it has.
