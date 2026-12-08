package flatpages_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_view_flatpage
func TestCSRFViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Get("/flatpage_root/flatpage/")
		djangotest.AssertContains(t, resp, "<p>Isn't it flat!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_view_non_existent_flatpage
func TestCSRFViewNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Get("/flatpage_root/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_view_authenticated_flatpage
func TestCSRFViewAuthenticatedFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Get("/flatpage_root/sekrit/")
		djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/flatpage_root/sekrit/")
		forceLogin(t, c, db)
		resp = c.Get("/flatpage_root/sekrit/")
		djangotest.AssertContains(t, resp, "<p>Isn't it sekrit!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_fallback_flatpage
func TestCSRFFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Get("/flatpage/")
		djangotest.AssertContains(t, resp, "<p>Isn't it flat!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_fallback_non_existent_flatpage
func TestCSRFFallbackNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Get("/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_post_view_flatpage
func TestCSRFPostViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Post("/flatpage_root/flatpage/", nil)
		djangotest.AssertStatus(t, resp, http.StatusForbidden)
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_post_fallback_flatpage
func TestCSRFPostFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Post("/flatpage/", nil)
		djangotest.AssertStatus(t, resp, http.StatusForbidden)
	})
}

// Ported from Django: tests/flatpages_tests/test_csrf.py::FlatpageCSRFTests.test_post_unknown_page
//
// The POST answers 403, not 404: csrf.Middleware checks every unsafe request
// before the URL resolves.
func TestCSRFPostUnknownPage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true, csrfChecks: true})
		resp := c.Post("/no_such_page/", nil)
		djangotest.AssertStatus(t, resp, http.StatusForbidden)
	})
}
