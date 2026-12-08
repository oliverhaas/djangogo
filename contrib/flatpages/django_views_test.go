package flatpages_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_view_flatpage
func TestViewViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		resp := c.Get("/flatpage_root/flatpage/")
		djangotest.AssertContains(t, resp, "<p>Isn't it flat!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_view_non_existent_flatpage
func TestViewViewNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		resp := c.Get("/flatpage_root/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_view_authenticated_flatpage
func TestViewViewAuthenticatedFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		resp := c.Get("/flatpage_root/sekrit/")
		djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/flatpage_root/sekrit/")
		forceLogin(t, c, db)
		resp = c.Get("/flatpage_root/sekrit/")
		djangotest.AssertContains(t, resp, "<p>Isn't it sekrit!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_fallback_flatpage
func TestViewFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		resp := c.Get("/flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_fallback_non_existent_flatpage
func TestViewFallbackNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		resp := c.Get("/no_such_flatpage/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewTests.test_view_flatpage_special_chars
func TestViewViewFlatpageSpecialChars(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{})
		createPage(t, db, "/some.very_special~chars-here/", "A very special page", "Isn't it special!", false)
		resp := c.Get("/flatpage_root/some.very_special~chars-here/")
		djangotest.AssertContains(t, resp, "<p>Isn't it special!</p>")
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewAppendSlashTests.test_redirect_view_flatpage
func TestViewAppendSlashRedirectViewFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true})
		resp := c.Get("/flatpage_root/flatpage")
		djangotest.AssertRedirects(t, resp, "/flatpage_root/flatpage/", djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewAppendSlashTests.test_redirect_view_non_existent_flatpage
func TestViewAppendSlashRedirectViewNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true})
		resp := c.Get("/flatpage_root/no_such_flatpage")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewAppendSlashTests.test_redirect_fallback_flatpage
func TestViewAppendSlashRedirectFallbackFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true})
		resp := c.Get("/flatpage")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewAppendSlashTests.test_redirect_fallback_non_existent_flatpage
func TestViewAppendSlashRedirectFallbackNonExistentFlatpage(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true})
		resp := c.Get("/no_such_flatpage")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/flatpages_tests/test_views.py::FlatpageViewAppendSlashTests.test_redirect_view_flatpage_special_chars
func TestViewAppendSlashRedirectViewFlatpageSpecialChars(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		c := newClient(t, db, stack{appendSlash: true})
		createPage(t, db, "/some.very_special~chars-here/", "A very special page", "Isn't it special!", false)
		resp := c.Get("/flatpage_root/some.very_special~chars-here")
		djangotest.AssertRedirects(t, resp, "/flatpage_root/some.very_special~chars-here/", djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// No Django test exists: a page with a template name renders that template,
// and a template name that the engine lacks falls back to
// flatpages/default.html.
func TestViewTemplateName(t *testing.T) {
	flatpageTests(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		for url, name := range map[string]string{"/custom/": "flatpages/custom.html", "/missing/": "flatpages/missing.html"} {
			fp := flatpages.FlatPage{URL: url, Title: "<b>Custom</b>", Content: "<i>page</i>", TemplateName: name}
			if err := orm.Query[flatpages.FlatPage](db).Create(ctx, &fp); err != nil {
				t.Fatal(err)
			}
			if err := orm.Many[sites.Site](db, &fp, "sites").AddPKs(ctx, int64(1)); err != nil {
				t.Fatal(err)
			}
		}
		c := newClient(t, db, stack{})
		resp := c.Get("/flatpage_root/custom/")
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertEqual(t, resp.Content(), "<h1><b>Custom</b></h1><i>page</i>")
		resp = c.Get("/flatpage_root/missing/")
		djangotest.AssertContains(t, resp, "<p><i>page</i></p>")
	})
}
