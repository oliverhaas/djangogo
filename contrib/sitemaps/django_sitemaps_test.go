package sitemaps_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/oliverhaas/djangogo/contrib/sitemaps"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// testModel is Django's TestModel of tests/sitemaps_tests.
type testModel struct {
	ID      int64
	Name    string     `orm:"max_length=100"`
	Lastmod *time.Time `orm:"null"`
}

// GetAbsoluteURL returns "/testmodel/<id>/".
func (m testModel) GetAbsoluteURL() string { return fmt.Sprintf("/testmodel/%d/", m.ID) }

// object is an item without attributes, Python's object().
type object struct{}

// The lastmods of the URLconf of the tests.
var (
	lastmod2013      = time.Date(2013, 3, 13, 10, 0, 0, 0, time.UTC)
	lastmod2014      = time.Date(2014, 3, 13, 10, 0, 0, 0, time.UTC)
	lastmodNewer     = time.Date(2013, 4, 20, 5, 0, 0, 0, time.UTC)
	lastmodDate      = orm.NewDate(2013, time.March, 13)
	lastmodTimezone  = time.Date(2013, 3, 13, 10, 0, 0, 0, time.FixedZone("", -300*60))
	lastmod2013Index = "2013-03-13T10:00:00+00:00"
)

// today is Python's date.today().
func today() orm.Date { return orm.DateFromTime(time.Now()) }

// at returns a pointer to t.
func at(t time.Time) *time.Time { return &t }

// location returns a Location that gives every item path, a constant
// location of Django.
func location[T any](path string) func(T) (string, error) {
	return func(T) (string, error) { return path, nil }
}

// simpleSitemap is Django's SimpleSitemap.
func simpleSitemap() *sitemaps.Sitemap[object] {
	return &sitemaps.Sitemap[object]{
		Items:      views.SliceList([]object{{}}),
		Location:   location[object]("/location/"),
		Lastmod:    today(),
		Changefreq: "never",
		Priority:   "0.5",
	}
}

// simpleWithLastmod is SimpleSitemap with another lastmod, Django's
// FixedLastmodSitemap, FixedNewerLastmodSitemap, DateSiteMap and
// TimezoneSiteMap.
func simpleWithLastmod(lastmod any) *sitemaps.Sitemap[object] {
	s := simpleSitemap()
	s.Lastmod = lastmod
	return s
}

// emptySitemap is Django's EmptySitemap.
func emptySitemap() *sitemaps.Sitemap[object] {
	return &sitemaps.Sitemap[object]{
		Location:   location[object]("/location/"),
		Changefreq: "never",
		Priority:   "0.5",
	}
}

// callableLastmodSitemap is Django's CallableLastmod*Sitemap: the items have
// the given lastmods, and the lastmod of an item is its own.
func callableLastmodSitemap(lastmods ...*time.Time) *sitemaps.Sitemap[testModel] {
	items := make([]testModel, 0, len(lastmods))
	for _, l := range lastmods {
		items = append(items, testModel{Lastmod: l})
	}
	return &sitemaps.Sitemap[testModel]{
		Items:       views.SliceList(items),
		Location:    location[testModel]("/location/"),
		LastmodFunc: func(m testModel) any { return m.Lastmod },
	}
}

// sitemapEnv is the setup of Django's SitemapTestsBase: one TestModel, the
// example.com site, the URLconf sitemaps_tests.urls.http and the URLconf
// sitemaps_tests.urls.https of HTTPSSitemapTests.
type sitemapEnv struct {
	db           *orm.DB
	manager      sites.Manager
	router       *urls.Router
	secureRouter *urls.Router
}

// client returns a test client of the URLconf with the sites framework.
func (e *sitemapEnv) client(t *testing.T) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, sites.Middleware(e.manager)(e.router))
}

// secureClient returns a test client of the https URLconf with the sites
// framework.
func (e *sitemapEnv) secureClient(t *testing.T) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, sites.Middleware(e.manager)(e.secureRouter))
}

// clientWithoutSites returns a test client of the URLconf without the sites
// framework, Django's modify_settings that removes django.contrib.sites.
func (e *sitemapEnv) clientWithoutSites(t *testing.T) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, e.router)
}

// testTemplates are the templates of tests/sitemaps_tests/templates, and a
// 404 page that shows the exception.
var testTemplates = fstest.MapFS{
	"custom_sitemap.xml": {Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!-- This is a customized template -->
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
{% spaceless %}
{% for url in urlset %}
  <url>
    <loc>{{ url.location }}</loc>
    {% if url.lastmod %}<lastmod>{{ url.lastmod|date:"Y-m-d" }}</lastmod>{% endif %}
    {% if url.changefreq %}<changefreq>{{ url.changefreq }}</changefreq>{% endif %}
    {% if url.priority %}<priority>{{ url.priority }}</priority>{% endif %}
  </url>
{% endfor %}
{% endspaceless %}
</urlset>
`)},
	"custom_sitemap_lastmod_index.xml": {Data: []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!-- This is a customized template -->
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
{% spaceless %}
{% for site in sitemaps %}
    <sitemap>
        <loc>{{ site.location }}</loc>
        {% if site.last_mod %}
        <lastmod>{{ site.last_mod|date:"c" }}</lastmod>
        {% endif %}
    </sitemap>
{% endfor %}
{% endspaceless %}
</sitemapindex>
`)},
	"404.html": {Data: []byte(`{{ exception }}`)},
}

// routes returns the URLconf of sitemaps_tests.urls.http without the routes
// of the i18n sitemaps.
func (e *sitemapEnv) routes() []urls.Route {
	index := func(sections map[string]sitemaps.Section) sitemaps.Index { return indexOf(sections, &e.router) }
	const name = sitemaps.SitemapURLName
	simple := map[string]sitemaps.Section{"simple": simpleSitemap()}
	paged := &sitemaps.Sitemap[object]{
		Items:   views.SliceList(make([]object, sitemaps.Limit+1)),
		Lastmod: today(),
	}
	generic := &sitemaps.GenericSitemap[testModel]{QuerySet: orm.Query[testModel](e.db).OrderBy("pk")}
	genericLastmod := &sitemaps.GenericSitemap[testModel]{
		QuerySet:  orm.Query[testModel](e.db).OrderBy("pk"),
		DateField: "lastmod",
	}
	fixedLastmodMixed := &sitemaps.Sitemap[testModel]{
		Items:      views.SliceList([]testModel{{Lastmod: at(lastmod2013)}, {}}),
		Location:   location[testModel]("/location/"),
		Changefreq: "never",
		Priority:   "0.5",
	}
	getLatestLastmodNone := &sitemaps.Sitemap[object]{
		Items:         views.SliceList([]object{{}}),
		Location:      location[object]("/location/"),
		LastmodFunc:   func(object) any { return lastmod2013 },
		Changefreq:    "never",
		Priority:      "0.5",
		LatestLastmod: func(context.Context) (any, error) { return nil, nil },
	}
	getLatestLastmod := simpleSitemap()
	getLatestLastmod.LatestLastmod = func(context.Context) (any, error) { return lastmod2013, nil }
	sitemapLastmods := map[string]sitemaps.Section{
		"date":           simpleWithLastmod(lastmodDate),
		"datetime":       simpleWithLastmod(lastmod2013),
		"datetime-newer": simpleWithLastmod(lastmodNewer),
	}
	mixedLastmods := map[string]sitemaps.Section{
		"no-lastmod": emptySitemap(),
		"lastmod":    simpleWithLastmod(lastmod2013),
	}
	partial := map[string]sitemaps.Section{"callable-lastmod": callableLastmodSitemap(at(lastmod2013), nil)}
	full := map[string]sitemaps.Section{"callable-lastmod": callableLastmodSitemap(at(lastmod2013), at(lastmod2014))}
	noItems := map[string]sitemaps.Section{"callable-lastmod": callableLastmodSitemap()}
	customIndex := index(simple)
	customIndex.TemplateName = "custom_sitemap_lastmod_index.xml"
	customSitemap := sitemapOf(simple)
	customSitemap.TemplateName = "custom_sitemap.xml"
	cachedIndex := index(simple)
	cachedIndex.SitemapURLName = "cached_sitemap"
	return []urls.Route{
		urls.Path("simple/index.xml", index(simple), ""),
		urls.Path("simple-paged/index.xml", index(map[string]sitemaps.Section{"simple": paged}), ""),
		urls.Path("simple-not-callable/index.xml", index(simple), ""),
		urls.Path("simple/custom-lastmod-index.xml", customIndex, ""),
		urls.Path("simple/sitemap-<section>.xml", sitemapOf(simple), name),
		urls.Path("simple/sitemap.xml", sitemapOf(simple), name),
		urls.Path("simple/custom-sitemap.xml", customSitemap, name),
		urls.Path("empty/sitemap.xml", sitemapOf(map[string]sitemaps.Section{"empty": emptySitemap()}), name),
		urls.Path("lastmod/sitemap.xml",
			sitemapOf(map[string]sitemaps.Section{"fixed-lastmod": simpleWithLastmod(lastmod2013)}), name),
		urls.Path("lastmod-mixed/sitemap.xml",
			sitemapOf(map[string]sitemaps.Section{"fixed-lastmod-mixed": fixedLastmodMixed}), name),
		urls.Path("lastmod/date-sitemap.xml",
			sitemapOf(map[string]sitemaps.Section{"date-sitemap": simpleWithLastmod(lastmodDate)}), name),
		urls.Path("lastmod/tz-sitemap.xml",
			sitemapOf(map[string]sitemaps.Section{"tz-sitemap": simpleWithLastmod(lastmodTimezone)}), name),
		urls.Path("lastmod-sitemaps/mixed-ascending.xml", sitemapOf(mixedLastmods), name),
		urls.Path("lastmod-sitemaps/mixed-descending.xml", sitemapOf(mixedLastmods), name),
		urls.Path("lastmod-sitemaps/ascending.xml", sitemapOf(sitemapLastmods), name),
		urls.Path("lastmod-sitemaps/descending.xml", sitemapOf(sitemapLastmods), name),
		urls.Path("lastmod/get-latest-lastmod-none-sitemap.xml",
			index(map[string]sitemaps.Section{"get-latest-lastmod-none": getLatestLastmodNone}), ""),
		urls.Path("lastmod/get-latest-lastmod-sitemap.xml",
			index(map[string]sitemaps.Section{"get-latest-lastmod": getLatestLastmod}), ""),
		urls.Path("lastmod/latest-lastmod-timezone-sitemap.xml",
			index(map[string]sitemaps.Section{"latest-lastmod-timezone": simpleWithLastmod(lastmodTimezone)}), ""),
		urls.Path("generic/sitemap.xml", sitemapOf(map[string]sitemaps.Section{"generic": generic}), name),
		urls.Path("generic-lastmod/sitemap.xml",
			sitemapOf(map[string]sitemaps.Section{"generic": genericLastmod}), name),
		urls.Path("cached/index.xml", cachedIndex, ""),
		urls.Path("cached/sitemap-<section>.xml", sitemapOf(simple), "cached_sitemap"),
		urls.Path("sitemap-without-entries/sitemap.xml", sitemapOf(map[string]sitemaps.Section{}), name),
		urls.Path("callable-lastmod-partial/index.xml", index(partial), ""),
		urls.Path("callable-lastmod-partial/sitemap.xml", sitemapOf(partial), ""),
		urls.Path("callable-lastmod-full/index.xml", index(full), ""),
		urls.Path("callable-lastmod-full/sitemap.xml", sitemapOf(full), ""),
		urls.Path("callable-lastmod-no-items/index.xml", index(noItems), ""),
		urls.Path("generic-lastmod/index.xml", index(map[string]sitemaps.Section{"generic": genericLastmod}), ""),
	}
}

// secureRoutes returns the URLconf of sitemaps_tests.urls.https.
func (e *sitemapEnv) secureRoutes() []urls.Route {
	secureSimple := simpleSitemap()
	secureSimple.Protocol = "https"
	secure := map[string]sitemaps.Section{"simple": secureSimple}
	return []urls.Route{
		urls.Path("secure/index.xml", indexOf(secure, &e.secureRouter), ""),
		urls.Path("secure/sitemap-<section>.xml", sitemapOf(secure), sitemaps.SitemapURLName),
	}
}

// testEngine renders the templates of the tests and of the package.
var testEngine = templates.New(
	templates.FSSource("sitemaps_tests", testTemplates),
	templates.FSSource("sitemaps", sitemaps.Templates()),
)

// indexOf returns the index of sections that reverses the URLs of the
// sections with *router.
func indexOf(sections map[string]sitemaps.Section, router **urls.Router) sitemaps.Index {
	return sitemaps.Index{
		Sitemaps: sections,
		Engine:   testEngine,
		Resolver: func(name string, args ...any) (string, error) { return (*router).Reverse(name, args...) },
	}
}

// sitemapOf returns the sitemap view of sections.
func sitemapOf(sections map[string]sitemaps.Section) sitemaps.View {
	return sitemaps.View{Sitemaps: sections, Engine: testEngine}
}

// sitemapTests runs fn on each database with the setup of Django's
// SitemapTestsBase.
func sitemapTests(t *testing.T, fn func(t *testing.T, e *sitemapEnv)) {
	t.Helper()
	models := []any{djangotest.App("sitemaps_tests", &sites.Site{}, &testModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		if err := sites.CreateDefaultSite(ctx, db, sites.DefaultSiteOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[testModel](db).Create(ctx, &testModel{Name: "Test Object"}); err != nil {
			t.Fatal(err)
		}
		e := &sitemapEnv{db: db, manager: sites.Manager{DB: db, SiteID: 1}}
		e.manager.ClearCache()
		t.Cleanup(e.manager.ClearCache)
		router, err := urls.NewRouterChecked(e.routes()...)
		if err != nil {
			t.Fatal(err)
		}
		e.router = router
		if e.secureRouter, err = urls.NewRouterChecked(e.secureRoutes()...); err != nil {
			t.Fatal(err)
		}
		fn(t, e)
	})
}

// baseURL is the base URL of the tests with the sites framework.
const baseURL = "http://example.com"

// urlset returns a sitemap with the given URL elements.
func urlset(urls string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
` + urls + `
</urlset>`
}

// sitemapIndex returns a sitemap index with the given sitemap elements.
func sitemapIndex(sitemapElements string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
` + sitemapElements + `
</sitemapindex>
`
}

// simpleURL is the URL of SimpleSitemap at base.
func simpleURL(base string) string {
	return fmt.Sprintf("<url><loc>%s/location/</loc><lastmod>%s</lastmod>"+
		"<changefreq>never</changefreq><priority>0.5</priority></url>", base, today())
}

// get requests path and asserts the status 200.
func get(t *testing.T, c *djangotest.Client, path string, opts ...djangotest.RequestOption) *djangotest.Response {
	t.Helper()
	resp := c.Get(path, opts...)
	djangotest.AssertStatus(t, resp, http.StatusOK)
	return resp
}

// assertNotFound asserts that path answers 404 with the exception message.
func assertNotFound(t *testing.T, c *djangotest.Client, path, message string) {
	t.Helper()
	resp := c.Get(path)
	djangotest.AssertStatus(t, resp, http.StatusNotFound)
	exception, ok := resp.Context("exception")
	if !ok {
		t.Fatal("the 404 page has no exception")
	}
	djangotest.AssertEqual(t, exception, any(message))
}

// assertNoLastModified asserts that resp has no Last-Modified header.
func assertNoLastModified(t *testing.T, resp *djangotest.Response) {
	t.Helper()
	if v := resp.Header.Get("Last-Modified"); v != "" {
		t.Errorf("Last-Modified = %q, want none", v)
	}
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_sitemap_index
func TestSimpleSitemapIndex(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>%s/simple/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>", baseURL, today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_not_callable
//
// A section of Django is a Sitemap class or instance. A Go section is always
// a value; the test runs the index of the same section again.
func TestSitemapNotCallable(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple-not-callable/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>%s/simple/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>", baseURL, today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_paged_sitemap
func TestPagedSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple-paged/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>%[1]s/simple/sitemap-simple.xml</loc><lastmod>%[2]s</lastmod></sitemap>"+
				"<sitemap><loc>%[1]s/simple/sitemap-simple.xml?p=2</loc><lastmod>%[2]s</lastmod></sitemap>",
			baseURL, today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_sitemap_custom_lastmod_index
func TestSimpleSitemapCustomLastmodIndex(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/custom-lastmod-index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- This is a customized template -->
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
<sitemap><loc>%s/simple/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>
</sitemapindex>
`, baseURL, today()))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_sitemap_section
func TestSimpleSitemapSection(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/sitemap-simple.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(simpleURL(baseURL)))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_no_section
func TestSitemapNoSection(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNotFound(t, e.client(t), "/simple/sitemap-simple2.xml", "No sitemap available for section: 'simple2'")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_empty_page
func TestSitemapEmptyPage(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNotFound(t, e.client(t), "/simple/sitemap-simple.xml?p=0", "Page 0 empty")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_page_not_int
func TestSitemapPageNotInt(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNotFound(t, e.client(t), "/simple/sitemap-simple.xml?p=test", "No page 'test'")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_sitemap
func TestSimpleSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/sitemap.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(simpleURL(baseURL)))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_custom_sitemap
func TestSimpleCustomSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/custom-sitemap.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- This is a customized template -->
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
%s
</urlset>
`, simpleURL(baseURL)))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_last_modified
func TestSitemapLastModified(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/sitemap.xml")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Wed, 13 Mar 2013 10:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_last_modified_date
func TestSitemapLastModifiedDate(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/date-sitemap.xml")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Wed, 13 Mar 2013 00:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_last_modified_tz
func TestSitemapLastModifiedTZ(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/tz-sitemap.xml")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Wed, 13 Mar 2013 15:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_last_modified_missing
func TestSitemapLastModifiedMissing(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNoLastModified(t, get(t, e.client(t), "/generic/sitemap.xml"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_last_modified_mixed
func TestSitemapLastModifiedMixed(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNoLastModified(t, get(t, e.client(t), "/lastmod-mixed/sitemap.xml"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemaps_lastmod_mixed_ascending_last_modified_missing
//
// The sections of a Go map are listed by name, so the ascending and the
// descending URLconf of Django are the same here.
func TestSitemapsLastmodMixedAscendingLastModifiedMissing(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNoLastModified(t, get(t, e.client(t), "/lastmod-sitemaps/mixed-ascending.xml"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemaps_lastmod_mixed_descending_last_modified_missing
func TestSitemapsLastmodMixedDescendingLastModifiedMissing(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		assertNoLastModified(t, get(t, e.client(t), "/lastmod-sitemaps/mixed-descending.xml"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemaps_lastmod_ascending
func TestSitemapsLastmodAscending(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod-sitemaps/ascending.xml")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Sat, 20 Apr 2013 05:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemaps_lastmod_descending
func TestSitemapsLastmodDescending(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod-sitemaps/descending.xml")
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Sat, 20 Apr 2013 05:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_get_latest_lastmod_none
func TestSitemapGetLatestLastmodNone(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/get-latest-lastmod-none-sitemap.xml")
		djangotest.AssertNotContains(t, resp, "<lastmod>")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_get_latest_lastmod
//
// Django's naive datetime shows no offset; a Go time shows +00:00.
func TestSitemapGetLatestLastmod(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/get-latest-lastmod-sitemap.xml")
		djangotest.AssertContains(t, resp, "<lastmod>"+lastmod2013Index+"</lastmod>")
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_latest_lastmod_timezone
//
// The settings of Django's test suite turn USE_TZ off, so the time keeps
// its own offset.
func TestSitemapLatestLastmodTimezone(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{UseTZ: false}))
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/lastmod/latest-lastmod-timezone-sitemap.xml")
		djangotest.AssertContains(t, resp, "<lastmod>2013-03-13T10:00:00-05:00</lastmod>")
	})
}

// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_localized_priority
// djangogo has no localization, so the priority is never localized.

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_requestsite_sitemap
func TestRequestSiteSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.clientWithoutSites(t), "/simple/sitemap.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(simpleURL("http://testserver")))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_get_urls_no_site_1
//
// Django's get_urls looks the site of SITE_ID up itself. Here the caller
// finds the site; without Site rows it has none, and GetURLs reports
// Django's error.
func TestSitemapGetURLsNoSite1(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		ctx := t.Context()
		if _, err := orm.Query[sites.Site](e.db).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		e.manager.ClearCache()
		if _, err := e.manager.GetCurrent(ctx, nil); err == nil {
			t.Fatal("GetCurrent found a site after the sites were deleted")
		}
		_, err := (&sitemaps.Sitemap[object]{}).GetURLs(ctx, 1, nil, "")
		assertNoSiteError(t, err)
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_get_urls_no_site_2
func TestSitemapGetURLsNoSite2(t *testing.T) {
	_, err := (&sitemaps.Sitemap[object]{}).GetURLs(t.Context(), 1, nil, "")
	assertNoSiteError(t, err)
}

// assertNoSiteError asserts Django's ImproperlyConfigured of get_domain.
func assertNoSiteError(t *testing.T, err error) {
	t.Helper()
	djangotest.AssertErrorIs(t, err, views.ErrImproperlyConfigured)
	const msg = "To use sitemaps, either enable the sites framework or pass a Site/RequestSite object in your view."
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("error %v, want %q", err, msg)
	}
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_item
func TestSitemapItem(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		ctx := t.Context()
		site, err := e.manager.GetCurrent(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		s := &sitemaps.Sitemap[testModel]{Items: views.QuerySetList(orm.Query[testModel](e.db).OrderBy("pk"))}
		got, err := s.GetURLs(ctx, 1, site, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatal("GetURLs returned no URLs")
		}
		for _, u := range got {
			if _, ok := u.Item.(testModel); !ok {
				t.Errorf("item %T, want testModel", u.Item)
			}
		}
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_cached_sitemap_index
//
// djangogo has no cache_page; the routes are the ones of the cached URLconf
// without the cache.
func TestCachedSitemapIndex(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/cached/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>%s/cached/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>", baseURL, today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_x_robots_sitemap
func TestXRobotsSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		c := e.client(t)
		for _, path := range []string{"/simple/index.xml", "/simple/sitemap.xml"} {
			resp := get(t, c, path)
			djangotest.AssertEqual(t, resp.Header.Get("X-Robots-Tag"), "noindex, noodp, noarchive")
		}
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_empty_sitemap
func TestEmptySitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		get(t, e.client(t), "/empty/sitemap.xml")
	})
}

// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_simple_i18n_sitemap_index
// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_alternate_i18n_sitemap_index
// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_alternate_i18n_sitemap_limited
// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_alternate_i18n_sitemap_xdefault
// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_language_for_item_i18n_sitemap
// No Go counterpart: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_alternate_language_for_item_i18n_sitemap
// djangogo has no translation, so the i18n sitemaps are left out.

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_sitemap_without_entries
func TestSitemapWithoutEntries(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/sitemap-without-entries/sitemap.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset("\n"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_callable_sitemod_partial
func TestCallableSitemodPartial(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		c := e.client(t)
		index := get(t, c, "/callable-lastmod-partial/index.xml")
		sitemap := get(t, c, "/callable-lastmod-partial/sitemap.xml")
		assertNoLastModified(t, index)
		assertNoLastModified(t, sitemap)
		djangotest.AssertXMLEqual(t, index.Content(), sitemapIndex(
			"<sitemap><loc>http://example.com/simple/sitemap-callable-lastmod.xml</loc></sitemap>"))
		djangotest.AssertXMLEqual(t, sitemap.Content(), urlset(
			"<url><loc>http://example.com/location/</loc><lastmod>2013-03-13</lastmod></url>"+
				"<url><loc>http://example.com/location/</loc></url>"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_callable_sitemod_full
//
// Django's naive datetime shows no offset in the index; a Go time shows
// +00:00.
func TestCallableSitemodFull(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		c := e.client(t)
		index := get(t, c, "/callable-lastmod-full/index.xml")
		sitemap := get(t, c, "/callable-lastmod-full/sitemap.xml")
		djangotest.AssertEqual(t, index.Header.Get("Last-Modified"), "Thu, 13 Mar 2014 10:00:00 GMT")
		djangotest.AssertEqual(t, sitemap.Header.Get("Last-Modified"), "Thu, 13 Mar 2014 10:00:00 GMT")
		djangotest.AssertXMLEqual(t, index.Content(), sitemapIndex(
			"<sitemap><loc>http://example.com/simple/sitemap-callable-lastmod.xml</loc>"+
				"<lastmod>2014-03-13T10:00:00+00:00</lastmod></sitemap>"))
		djangotest.AssertXMLEqual(t, sitemap.Content(), urlset(
			"<url><loc>http://example.com/location/</loc><lastmod>2013-03-13</lastmod></url>"+
				"<url><loc>http://example.com/location/</loc><lastmod>2014-03-13</lastmod></url>"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_http.py::HTTPSitemapTests.test_callable_sitemod_no_items
func TestCallableSitemodNoItems(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		index := get(t, e.client(t), "/callable-lastmod-no-items/index.xml")
		assertNoLastModified(t, index)
		djangotest.AssertXMLEqual(t, index.Content(), sitemapIndex(
			"<sitemap><loc>http://example.com/simple/sitemap-callable-lastmod.xml</loc></sitemap>"))
	})
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_generic_sitemap_attributes
//
// Django reads the attributes back. Here the settings show in the URLs.
func TestGenericSitemapAttributes(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		ctx := t.Context()
		qs := orm.Query[testModel](e.db).OrderBy("pk")
		g := &sitemaps.GenericSitemap[testModel]{
			QuerySet:   qs,
			DateField:  "lastmod",
			Priority:   "0.6",
			Changefreq: "monthly",
			Protocol:   "https",
		}
		djangotest.AssertEqual(t, g.GetProtocol(""), "https")
		got, err := g.GetURLs(ctx, 1, sites.RequestSite{Domain: "example.com"}, "http")
		if err != nil {
			t.Fatal(err)
		}
		rows, err := qs.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(got), len(rows))
		for i, u := range got {
			djangotest.AssertEqual(t, u, sitemaps.URL{
				Item:       rows[i],
				Location:   fmt.Sprintf("https://example.com/testmodel/%d/", rows[i].ID),
				Changefreq: "monthly",
				Priority:   "0.6",
			})
		}
	})
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_generic_sitemap
func TestGenericSitemap(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/generic/sitemap.xml")
		rows, err := orm.Query[testModel](e.db).OrderBy("pk").All(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var expected strings.Builder
		for _, row := range rows {
			fmt.Fprintf(&expected, "<url><loc>%s/testmodel/%d/</loc></url>", baseURL, row.ID)
		}
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(expected.String()))
	})
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_generic_sitemap_lastmod
func TestGenericSitemapLastmod(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		ctx := t.Context()
		first, err := orm.Query[testModel](e.db).OrderBy("pk").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[testModel](e.db).Update(ctx, "lastmod", lastmod2013); err != nil {
			t.Fatal(err)
		}
		resp := get(t, e.client(t), "/generic-lastmod/sitemap.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(fmt.Sprintf(
			"<url><loc>%s/testmodel/%d/</loc><lastmod>2013-03-13</lastmod></url>", baseURL, first.ID)))
		djangotest.AssertEqual(t, resp.Header.Get("Last-Modified"), "Wed, 13 Mar 2013 10:00:00 GMT")
	})
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_get_protocol_defined_in_constructor
func TestGenericSitemapProtocolDefinedInConstructor(t *testing.T) {
	for _, protocol := range []string{"http", "https"} {
		t.Run(protocol, func(t *testing.T) {
			g := &sitemaps.GenericSitemap[testModel]{Protocol: protocol}
			djangotest.AssertEqual(t, g.GetProtocol(""), protocol)
		})
	}
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_get_protocol_passed_as_argument
func TestGenericSitemapProtocolPassedAsArgument(t *testing.T) {
	g := &sitemaps.GenericSitemap[testModel]{}
	for _, protocol := range []string{"http", "https"} {
		t.Run(protocol, func(t *testing.T) {
			djangotest.AssertEqual(t, g.GetProtocol(protocol), protocol)
		})
	}
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_get_protocol_default
func TestGenericSitemapProtocolDefault(t *testing.T) {
	djangotest.AssertEqual(t, (&sitemaps.GenericSitemap[testModel]{}).GetProtocol(""), "https")
}

// Ported from Django: tests/sitemaps_tests/test_generic.py::GenericViewsSitemapTests.test_generic_sitemap_index
//
// Django's naive datetime shows no offset; a Go time shows +00:00.
func TestGenericSitemapIndex(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		if _, err := orm.Query[testModel](e.db).Update(t.Context(), "lastmod", lastmod2013); err != nil {
			t.Fatal(err)
		}
		resp := get(t, e.client(t), "/generic-lastmod/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(
			"<sitemap><loc>http://example.com/simple/sitemap-generic.xml</loc>"+
				"<lastmod>"+lastmod2013Index+"</lastmod></sitemap>"))
	})
}

// No Django test exists: a DateField that the model lacks is an error.
func TestGenericSitemapUnknownDateField(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		g := &sitemaps.GenericSitemap[testModel]{QuerySet: orm.Query[testModel](e.db), DateField: "updated"}
		if _, err := g.GetLatestLastmod(t.Context()); err == nil {
			t.Fatal("GetLatestLastmod accepted an unknown DateField")
		}
	})
}

// Ported from Django: tests/sitemaps_tests/test_https.py::HTTPSSitemapTests.test_secure_sitemap_index
func TestSecureSitemapIndex(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.secureClient(t), "/secure/index.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>https://example.com/secure/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>",
			today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_https.py::HTTPSSitemapTests.test_secure_sitemap_section
func TestSecureSitemapSection(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.secureClient(t), "/secure/sitemap-simple.xml")
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(simpleURL("https://example.com")))
	})
}

// Ported from Django: tests/sitemaps_tests/test_https.py::HTTPSDetectionSitemapTests.test_sitemap_index_with_https_request
func TestSitemapIndexWithHTTPSRequest(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/index.xml", djangotest.Secure())
		djangotest.AssertXMLEqual(t, resp.Content(), sitemapIndex(fmt.Sprintf(
			"<sitemap><loc>https://example.com/simple/sitemap-simple.xml</loc><lastmod>%s</lastmod></sitemap>",
			today())))
	})
}

// Ported from Django: tests/sitemaps_tests/test_https.py::HTTPSDetectionSitemapTests.test_sitemap_section_with_https_request
func TestSitemapSectionWithHTTPSRequest(t *testing.T) {
	sitemapTests(t, func(t *testing.T, e *sitemapEnv) {
		resp := get(t, e.client(t), "/simple/sitemap-simple.xml", djangotest.Secure())
		djangotest.AssertXMLEqual(t, resp.Content(), urlset(simpleURL("https://example.com")))
	})
}
