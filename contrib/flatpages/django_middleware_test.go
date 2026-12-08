package flatpages_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_view_flatpage
func TestMiddlewareViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/flatpage_root/flatpage/")
		djangotest.AssertContains(t, resp, "<p>Isn't it flat!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_view_non_existent_flatpage
func TestMiddlewareViewNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/flatpage_root/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_view_authenticated_flatpage
func TestMiddlewareViewAuthenticatedFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/flatpage_root/sekrit/")
		djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/flatpage_root/sekrit/")
		forceLogin(t, c, db)
		resp = c.Get("/flatpage_root/sekrit/")
		djangotest.AssertContains(t, resp, "<p>Isn't it sekrit!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_fallback_flatpage
func TestMiddlewareFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/flatpage/")
		djangotest.AssertContains(t, resp, "<p>Isn't it flat!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_fallback_non_existent_flatpage
func TestMiddlewareFallbackNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_fallback_authenticated_flatpage
func TestMiddlewareFallbackAuthenticatedFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		resp := c.Get("/sekrit/")
		djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/sekrit/")
		forceLogin(t, c, db)
		resp = c.Get("/sekrit/")
		djangotest.AssertContains(t, resp, "<p>Isn't it sekrit!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareTests.test_fallback_flatpage_special_chars
func TestMiddlewareFallbackFlatpageSpecialChars(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{fallback: true})
		createPage(t, db, "/some.very_special~chars-here/", "A very special page", "Isn't it special!", false)
		resp := c.Get("/some.very_special~chars-here/")
		djangotest.AssertContains(t, resp, "<p>Isn't it special!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_view_flatpage
func TestMiddlewareAppendSlashRedirectViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		resp := c.Get("/flatpage_root/flatpage")
		djangotest.AssertRedirects(t, resp, "/flatpage_root/flatpage/", djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_view_non_existent_flatpage
func TestMiddlewareAppendSlashRedirectViewNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		resp := c.Get("/flatpage_root/no_such_flatpage")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_fallback_flatpage
func TestMiddlewareAppendSlashRedirectFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		resp := c.Get("/flatpage")
		djangotest.AssertRedirects(t, resp, "/flatpage/", djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_fallback_non_existent_flatpage
func TestMiddlewareAppendSlashRedirectFallbackNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		resp := c.Get("/no_such_flatpage")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_fallback_flatpage_special_chars
func TestMiddlewareAppendSlashRedirectFallbackFlatpageSpecialChars(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		createPage(t, db, "/some.very_special~chars-here/", "A very special page", "Isn't it special!", false)
		resp := c.Get("/some.very_special~chars-here")
		djangotest.AssertRedirects(t, resp, "/some.very_special~chars-here/", djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// Ported from Django: tests/flatpages_tests/test_middleware.py::FlatpageMiddlewareAppendSlashTests.test_redirect_fallback_flatpage_root
func TestMiddlewareAppendSlashRedirectFallbackFlatpageRoot(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true, fallback: true})
		createPage(t, db, "/", "Root", "Root", false)
		resp := c.Get("/")
		djangotest.AssertContains(t, resp, "<p>Root</p>")
	})
}

// No Django test exists: an error of the fallback keeps the 404, and with
// Debug it answers with the 500 page. A request without sites.Middleware has
// no current site.
func TestMiddlewareErrorKeepsThe404(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		notFound := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no such page")
		})
		opts := flatpages.Options{DB: db}
		resp := djangotest.NewClient(t, flatpages.FallbackMiddleware(opts)(notFound)).Get("/flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
		djangotest.AssertEqual(t, resp.Content(), "no such page")

		opts.Debug = true
		resp = djangotest.NewClient(t, flatpages.FallbackMiddleware(opts)(notFound)).Get("/flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	})
}
