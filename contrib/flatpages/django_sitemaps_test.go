package flatpages_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/contrib/sitemaps"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// Ported from Django: tests/flatpages_tests/test_sitemaps.py::FlatpagesSitemapTests.test_flatpage_sitemap
func TestFlatpageSitemap(t *testing.T) {
	formTests(t, func(t *testing.T, db *orm.DB) {
		m := sites.Manager{DB: db, SiteID: 1}
		m.ClearCache()
		t.Cleanup(m.ClearCache)
		createPage(t, db, "/foo/", "foo", "", false)
		createPage(t, db, "/private-foo/", "private foo", "", true)

		sitemap := sitemaps.View{Sitemaps: map[string]sitemaps.Section{"flatpages": flatpages.Sitemap(db, 1)}}
		routes := append([]urls.Route{urls.Path("flatpages/sitemap.xml", sitemap, "django.contrib.sitemaps.views.sitemap")},
			urls.Include("flatpage_root/", "", flatpages.URLs(flatpages.Options{DB: db})...)...)
		useURLConf(t, routes...)
		router, err := urls.NewRouterChecked(routes...)
		if err != nil {
			t.Fatal(err)
		}
		c := djangotest.NewClient(t, sites.Middleware(m)(router))

		resp := c.Get("/flatpages/sitemap.xml")
		djangotest.AssertContains(t, resp, "<url><loc>http://example.com/flatpage_root/foo/</loc></url>")
		djangotest.AssertNotContains(t, resp, "<url><loc>http://example.com/flatpage_root/private-foo/</loc></url>")
	})
}
