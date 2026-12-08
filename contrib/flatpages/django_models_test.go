package flatpages_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// cafe is the page of FlatpageModelTests.setUp.
func cafe() flatpages.FlatPage { return flatpages.FlatPage{Title: "Café!", URL: "/café/"} }

// useURLConf makes the router of routes the URL resolver of
// GetAbsoluteURL for the test, Django's ROOT_URLCONF. No routes means no
// resolver.
func useURLConf(t *testing.T, routes ...urls.Route) {
	t.Helper()
	previous := templates.URLResolverFunc()
	t.Cleanup(func() { templates.SetURLResolver(previous) })
	if len(routes) == 0 {
		templates.SetURLResolver(nil)
		return
	}
	router, err := urls.NewRouterChecked(routes...)
	if err != nil {
		t.Fatal(err)
	}
	templates.SetURLResolver(router.Reverse)
}

// view is the flat page view of the URLconfs of the tests. GetAbsoluteURL
// only reverses it.
var view = flatpages.View(flatpages.Options{})

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_get_absolute_url_urlencodes
func TestGetAbsoluteURLUrlencodes(t *testing.T) {
	useURLConf(t)
	page := cafe()
	djangotest.AssertEqual(t, page.GetAbsoluteURL(), "/caf%C3%A9/")
}

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_get_absolute_url_honors_script_prefix
func TestGetAbsoluteURLHonorsScriptPrefix(t *testing.T) {
	useURLConf(t)
	urls.SetScriptPrefix("/prefix/")
	t.Cleanup(urls.ClearScriptPrefix)
	page := cafe()
	djangotest.AssertEqual(t, page.GetAbsoluteURL(), "/prefix/caf%C3%A9/")
}

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_str
func TestStr(t *testing.T) {
	djangotest.AssertEqual(t, cafe().String(), "/café/ -- Café!")
}

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_get_absolute_url_include
func TestGetAbsoluteURLInclude(t *testing.T) {
	useURLConf(t, urls.Include("flatpage_root/", "", urls.Path("<path:url>", view, flatpages.ViewName))...)
	page := cafe()
	djangotest.AssertEqual(t, page.GetAbsoluteURL(), "/flatpage_root/caf%C3%A9/")
}

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_get_absolute_url_include_no_slash
func TestGetAbsoluteURLIncludeNoSlash(t *testing.T) {
	// IncludeWith keeps the prefix without a trailing slash.
	routes := urls.IncludeWith(urls.IncludeOptions{Prefix: "flatpage"}, urls.Path("<path:url>", view, flatpages.ViewName))
	useURLConf(t, routes...)
	page := cafe()
	djangotest.AssertEqual(t, page.GetAbsoluteURL(), "/flatpagecaf%C3%A9/")
}

// Ported from Django: tests/flatpages_tests/test_models.py::FlatpageModelTests.test_get_absolute_url_with_hardcoded_url
func TestGetAbsoluteURLWithHardcodedURL(t *testing.T) {
	route := urls.Path("flatpage/", view, flatpages.ViewName).WithKwargs(urls.Kwargs{"url": "/hardcoded/"})
	useURLConf(t, route)
	fp := flatpages.FlatPage{Title: "Test", URL: "/hardcoded/"}
	djangotest.AssertEqual(t, fp.GetAbsoluteURL(), "/flatpage/")
}
