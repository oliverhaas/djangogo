package views_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file port Django's tests/view_tests/tests/test_json.py
// and test_specials.py, which use the view_tests.generic_urls URLconf.

// jsonResponseView is the json_response_view of Django's view_tests.
func jsonResponseView(w http.ResponseWriter, _ *http.Request) error {
	return views.JSONResponse(w, map[string]any{
		"a":         []int{1, 2, 3},
		"foo":       map[string]string{"bar": "baz"},
		"timestamp": time.Date(2013, 5, 19, 20, 0, 0, 0, time.UTC),
		"value":     orm.MustDecimal("3.14"),
	})
}

// genericURLsClient returns a client of the routes of Django's
// view_tests.generic_urls that the tests request.
func genericURLsClient(t *testing.T) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, urls.NewRouter(
		urls.PathFunc("中文/target/", indexPage, ""),
		urls.Path("nonascii_redirect/", views.RedirectView{URL: "/中文/target/"}, ""),
		urls.Path("permanent_nonascii_redirect/", views.RedirectView{URL: "/中文/target/", Permanent: true}, ""),
		urls.Path("json/response/", views.Handler(nil, jsonResponseView), ""),
	))
}

// Go: a time.Time always has a zone, so the timestamp ends in "Z", where
// Django encodes the naive datetime without an offset.
//
// Ported from Django: tests/view_tests/tests/test_json.py::JsonResponseTests.test_json_response
func TestJSONResponseView(t *testing.T) {
	resp := genericURLsClient(t).Get("/json/response/")
	djangotest.AssertStatus(t, resp, http.StatusOK)
	djangotest.AssertEqual(t, resp.Header.Get("Content-Type"), "application/json")
	djangotest.AssertJSONEqual(t, resp.Content(), map[string]any{
		"a":         []any{1, 2, 3},
		"foo":       map[string]any{"bar": "baz"},
		"timestamp": "2013-05-19T20:00:00Z",
		"value":     "3.14",
	})
}

// redirectTarget is URLHandling.redirect_target.
const redirectTarget = "/%E4%B8%AD%E6%96%87/target/"

// Ported from Django: tests/view_tests/tests/test_specials.py::URLHandling.test_nonascii_redirect
func TestNonASCIIRedirect(t *testing.T) {
	resp := genericURLsClient(t).Get("/nonascii_redirect/")
	djangotest.AssertRedirects(t, resp, redirectTarget)
}

// Ported from Django: tests/view_tests/tests/test_specials.py::URLHandling.test_permanent_nonascii_redirect
func TestPermanentNonASCIIRedirect(t *testing.T) {
	resp := genericURLsClient(t).Get("/permanent_nonascii_redirect/")
	djangotest.AssertRedirects(t, resp, redirectTarget, djangotest.StatusCode(http.StatusMovedPermanently))
}
