package contenttypes_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// GetAbsoluteURL is Author.get_absolute_url of tests/contenttypes_tests/models.py.
func (a Author) GetAbsoluteURL() string { return fmt.Sprintf("/authors/%d/", a.ID) }

// GetAbsoluteURL is FooWithUrl.get_absolute_url of
// tests/contenttypes_tests/models.py.
func (f FooWithURL) GetAbsoluteURL() string { return "/users/" + url.PathEscape(f.Name) + "/" }

// Article is tests/contenttypes_tests/models.py::Article. It has no
// GetAbsoluteURL.
type Article struct {
	ID          int64
	Title       string         `orm:"max_length=100"`
	Slug        string         `orm:"type=slug"`
	Author      orm.FK[Author] `orm:"on_delete=cascade"`
	DateCreated time.Time
}

// SchemeIncludedURL is tests/contenttypes_tests/models.py::SchemeIncludedURL.
type SchemeIncludedURL struct {
	ID  int64
	URL string `orm:"type=url;max_length=100"`
}

// GetAbsoluteURL returns the stored URL, which includes a scheme.
func (s SchemeIncludedURL) GetAbsoluteURL() string { return s.URL }

// FooWithoutURL is tests/contenttypes_tests/models.py::FooWithoutUrl.
type FooWithoutURL struct {
	ID   int64
	Name string `orm:"max_length=30;unique"`
}

// UUIDModel is tests/contenttypes_tests/models.py::UUIDModel.
type UUIDModel struct {
	ID orm.UUID `orm:"pk;default=uuid4"`
}

// GetAbsoluteURL is UUIDModel.get_absolute_url.
func (u UUIDModel) GetAbsoluteURL() string { return "/uuid/" + u.ID.String() + "/" }

// viewModels is the registry of the ported view tests. It is kept apart from
// testModels, whose tests count the content types.
func viewModels() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("contenttypes_tests",
			&Author{}, &Article{}, &SchemeIncludedURL{}, &FooWithoutURL{}, &FooWithURL{}, &UUIDModel{}),
	}
}

// viewsData holds the rows of ContentTypesViewsTests.setUpTestData.
type viewsData struct {
	authors  []*Author
	articles []*Article
	schemes  []*SchemeIncludedURL
}

// mustCreate inserts obj and returns it.
func mustCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// viewsSetUp creates the rows of ContentTypesViewsTests.setUpTestData and
// returns a client for "contenttypes_tests.urls". The router has no
// sites.Middleware, so the domain is the host of the request, not the site of
// Django's setUpTestData.
func viewsSetUp(t *testing.T, db *orm.DB) (*djangotest.Client, viewsData) {
	t.Helper()
	var d viewsData
	author := mustCreate(t, db, &Author{Name: "Boris"})
	d.authors = []*Author{author}
	for _, a := range []struct {
		title, slug string
		created     time.Time
	}{
		{"Old Article", "old_article", time.Date(2001, 1, 1, 21, 22, 23, 0, time.UTC)},
		{"Current Article", "current_article", time.Date(2007, 9, 17, 21, 22, 23, 0, time.UTC)},
		{"Future Article", "future_article", time.Date(3000, 1, 1, 21, 22, 23, 0, time.UTC)},
	} {
		article := &Article{Title: a.title, Slug: a.slug, DateCreated: a.created}
		article.Author.SetPK(author.ID)
		d.articles = append(d.articles, mustCreate(t, db, article))
	}
	for _, u := range []string{"http://test_scheme_included_http/", "https://test_scheme_included_https/", "//test_default_scheme_kept/"} {
		d.schemes = append(d.schemes, mustCreate(t, db, &SchemeIncludedURL{URL: u}))
	}
	router := urls.NewRouter(
		urls.RePath(`^shortcut/(?P<content_type_id>[0-9]+)/(?P<object_id>.*)/$`, views.Handler(nil, views.ContentTypeShortcut(db)), ""),
	)
	return djangotest.NewClient(t, router), d
}

// shortcutURL returns the shortcut URL of the object objectID of the model of
// instance.
func shortcutURL(t *testing.T, db *orm.DB, instance any, objectID any) string {
	t.Helper()
	return fmt.Sprintf("/shortcut/%d/%v/", mustGet(t, db, instance).ID, objectID)
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_shortcut_with_absolute_url
func TestShortcutWithAbsoluteURL(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, d := viewsSetUp(t, db)
		for _, obj := range d.authors {
			t.Run(obj.Name, func(t *testing.T) {
				resp := client.Get(shortcutURL(t, db, &Author{}, obj.ID))
				djangotest.AssertRedirects(t, resp, "http://testserver"+obj.GetAbsoluteURL(),
					djangotest.TargetStatusCode(http.StatusNotFound))
			})
		}
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_shortcut_with_absolute_url_including_scheme
func TestShortcutWithAbsoluteURLIncludingScheme(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, d := viewsSetUp(t, db)
		for _, obj := range d.schemes {
			t.Run(obj.URL, func(t *testing.T) {
				resp := client.Get(shortcutURL(t, db, &SchemeIncludedURL{}, obj.ID))
				djangotest.AssertRedirects(t, resp, obj.GetAbsoluteURL(), djangotest.FetchRedirectResponse(false))
			})
		}
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_shortcut_no_absolute_url
func TestShortcutNoAbsoluteURL(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, d := viewsSetUp(t, db)
		for _, obj := range d.articles {
			t.Run(obj.Title, func(t *testing.T) {
				resp := client.Get(shortcutURL(t, db, &Article{}, obj.ID))
				djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
			})
		}
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_wrong_type_pk
func TestShortcutWrongTypePK(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, _ := viewsSetUp(t, db)
		resp := client.Get(shortcutURL(t, db, &Author{}, "nobody/expects"))
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_shortcut_bad_pk
func TestShortcutBadPK(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, _ := viewsSetUp(t, db)
		resp := client.Get(shortcutURL(t, db, &Author{}, "42424242"))
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_nonint_content_type
func TestShortcutNonintContentType(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, d := viewsSetUp(t, db)
		resp := client.Get(fmt.Sprintf("/shortcut/%s/%d/", "spam", d.authors[0].ID))
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsTests.test_bad_content_type
func TestShortcutBadContentType(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		client, d := viewsSetUp(t, db)
		resp := client.Get(fmt.Sprintf("/shortcut/%d/%d/", 42424242, d.authors[0].ID))
		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
	})
}

// ModelWithNullFKToSite is
// tests/contenttypes_tests/models.py::ModelWithNullFKToSite without its
// foreign key to Post, which the test does not use.
type ModelWithNullFKToSite struct {
	ID    int64
	Title string             `orm:"max_length=200"`
	Site  orm.FK[sites.Site] `orm:"null;on_delete=cascade"`
}

// GetAbsoluteURL is ModelWithNullFKToSite.get_absolute_url.
func (m ModelWithNullFKToSite) GetAbsoluteURL() string {
	return "/title/" + url.PathEscape(m.Title) + "/"
}

// ModelWithM2MToSite is tests/contenttypes_tests/models.py::ModelWithM2MToSite.
type ModelWithM2MToSite struct {
	ID    int64
	Title string `orm:"max_length=200"`
	Sites orm.M2M[sites.Site]
}

// GetAbsoluteURL is ModelWithM2MToSite.get_absolute_url.
func (m ModelWithM2MToSite) GetAbsoluteURL() string { return "/title/" + url.PathEscape(m.Title) + "/" }

// siteRelTests is Django's ContentTypesViewsSiteRelTests: it runs fn on each
// database with the models of the view tests, the sites app and the sites
// example.com (ID 1), example2.com and example3.com.
func siteRelTests(t *testing.T, fn func(t *testing.T, db *orm.DB, site2, site3 *sites.Site)) {
	t.Helper()
	models := append(viewModels(), sites.App{},
		djangotest.App("contenttypes_tests", &ModelWithNullFKToSite{}, &ModelWithM2MToSite{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		mustCreate(t, db, &sites.Site{ID: 1, Domain: "example.com", Name: "example.com"})
		site2 := mustCreate(t, db, &sites.Site{ID: 2, Domain: "example2.com", Name: "example2.com"})
		site3 := mustCreate(t, db, &sites.Site{ID: 3, Domain: "example3.com", Name: "example3.com"})
		t.Cleanup(sites.Manager{DB: db}.ClearCache)
		fn(t, db, site2, site3)
	})
}

// siteShortcut calls the view of ContentTypeShortcut for the object objectID
// of the model of instance with a request to host that passes
// sites.Middleware(m), as in a project with the sites app, and returns the
// redirect target.
func siteShortcut(t *testing.T, db *orm.DB, m sites.Manager, host string, instance any, objectID int64) string {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = host
	r.SetPathValue("content_type_id", strconv.FormatInt(mustGet(t, db, instance).ID, 10))
	r.SetPathValue("object_id", strconv.FormatInt(objectID, 10))
	w := httptest.NewRecorder()
	var err error
	sites.Middleware(m)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err = views.ContentTypeShortcut(db)(w, r)
	})).ServeHTTP(w, r)
	if err != nil {
		t.Fatalf("shortcut: %v", err)
	}
	djangotest.AssertEqual(t, w.Code, http.StatusFound)
	return w.Header().Get("Location")
}

// The shortcut view works if a model's foreign key to Site is null.
//
// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsSiteRelTests.test_shortcut_view_with_null_site_fk
func TestShortcutViewWithNullSiteFK(t *testing.T) {
	siteRelTests(t, func(t *testing.T, db *orm.DB, _, _ *sites.Site) {
		obj := mustCreate(t, db, &ModelWithNullFKToSite{Title: "title"})
		got := siteShortcut(t, db, sites.Manager{DB: db, SiteID: 1}, "testserver", obj, obj.ID)
		djangotest.AssertEqual(t, got, "http://example.com"+obj.GetAbsoluteURL())
	})
}

// No Django test exists: an object with a foreign key to a site redirects
// to the domain of that site.
func TestShortcutViewWithSiteFK(t *testing.T) {
	siteRelTests(t, func(t *testing.T, db *orm.DB, _, site3 *sites.Site) {
		obj := &ModelWithNullFKToSite{Title: "title"}
		obj.Site.SetPK(site3.ID)
		mustCreate(t, db, obj)
		got := siteShortcut(t, db, sites.Manager{DB: db, SiteID: 1}, "testserver", obj, obj.ID)
		djangotest.AssertEqual(t, got, "http://example3.com"+obj.GetAbsoluteURL())
	})
}

// When the object has a many-to-many relation to Site, the view redirects to
// the current site if it's attached to the object, or else to the domain of
// the first site of the relation.
//
// Ported from Django: tests/contenttypes_tests/test_views.py::ContentTypesViewsSiteRelTests.test_shortcut_view_with_site_m2m
func TestShortcutViewWithSiteM2M(t *testing.T) {
	siteRelTests(t, func(t *testing.T, db *orm.DB, site2, site3 *sites.Site) {
		ctx := t.Context()
		site3Obj := mustCreate(t, db, &ModelWithM2MToSite{Title: "Not Linked to Current Site"})
		if err := orm.Many[sites.Site](db, site3Obj, "sites").Add(ctx, site3); err != nil {
			t.Fatal(err)
		}
		onSite2 := sites.Manager{DB: db, SiteID: site2.ID}

		// Redirects to the domain of the first Site found in the m2m
		// relationship.
		got := siteShortcut(t, db, onSite2, "testserver", site3Obj, site3Obj.ID)
		djangotest.AssertEqual(t, got, "http://"+site3.Domain+site3Obj.GetAbsoluteURL())

		objWithSites := mustCreate(t, db, &ModelWithM2MToSite{Title: "Linked to Current Site"})
		if err := orm.Many[sites.Site](db, objWithSites, "sites").AddPKs(ctx, 1, site2.ID, site3.ID); err != nil {
			t.Fatal(err)
		}
		expected := "http://" + site2.Domain + objWithSites.GetAbsoluteURL()

		// Redirects to the domain of the Site matching the current site's
		// domain.
		got = siteShortcut(t, db, onSite2, "testserver", objWithSites, objWithSites.ID)
		djangotest.AssertEqual(t, got, expected)

		// Redirects to the domain of the Site matching the request's host
		// header.
		got = siteShortcut(t, db, sites.Manager{DB: db}, site2.Domain, objWithSites, objWithSites.ID)
		djangotest.AssertEqual(t, got, expected)
	})
}

// shortcut calls the view of ContentTypeShortcut for content type ctID and
// object objectID with the request of ShortcutViewTests.setUp, as Django's
// tests call shortcut(self.request, ...) directly. It returns the response
// and the error of the view.
func shortcut(t *testing.T, db *orm.DB, ctID int64, objectID string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "Example.com"
	r.SetPathValue("content_type_id", strconv.FormatInt(ctID, 10))
	r.SetPathValue("object_id", objectID)
	w := httptest.NewRecorder()
	return w, views.ContentTypeShortcut(db)(w, r)
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ShortcutViewTests.test_not_dependent_on_sites_app
func TestShortcutNotDependentOnSitesApp(t *testing.T) {
	djangotest.EachDB(t, append(viewModels(), sites.App{}), func(t *testing.T, db *orm.DB) {
		ct := mustGet(t, db, &FooWithURL{})
		obj := mustCreate(t, db, &FooWithURL{Name: "john"})
		mustCreate(t, db, &sites.Site{ID: 1, Domain: "example.com", Name: "example.com"})
		m := sites.Manager{DB: db, SiteID: 1}
		t.Cleanup(m.ClearCache)

		// With the sites app.
		got := siteShortcut(t, db, m, "Example.com", obj, obj.ID)
		djangotest.AssertEqual(t, got, "http://example.com/users/john/")

		// Without the sites app.
		resp, err := shortcut(t, db, ct.ID, strconv.FormatInt(obj.ID, 10))
		if err != nil {
			t.Fatalf("shortcut: %v", err)
		}
		djangotest.AssertEqual(t, resp.Header().Get("Location"), "http://Example.com/users/john/")
	})
}

// Ported from Django: tests/contenttypes_tests/test_views.py::ShortcutViewTests.test_model_without_get_absolute_url
func TestShortcutModelWithoutGetAbsoluteURL(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		ct := mustGet(t, db, &FooWithoutURL{})
		obj := mustCreate(t, db, &FooWithoutURL{Name: "john"})
		_, err := shortcut(t, db, ct.ID, strconv.FormatInt(obj.ID, 10))
		if !errors.Is(err, views.ErrNotFound) {
			t.Fatalf("shortcut: err = %v, want a 404", err)
		}
	})
}

// No Go counterpart: tests/contenttypes_tests/test_views.py::ShortcutViewTests.test_model_with_broken_get_absolute_url
// checks that the view lets the AttributeError of a broken
// get_absolute_url propagate. A Go method that compiles cannot name a missing
// field.

// Ported from Django: tests/contenttypes_tests/test_views.py::ShortcutViewTests.test_invalid_uuid_pk_raises_404
func TestShortcutInvalidUUIDPKRaises404(t *testing.T) {
	djangotest.EachDB(t, viewModels(), func(t *testing.T, db *orm.DB) {
		ct := mustGet(t, db, &UUIDModel{})
		invalidUUID := "1234-zzzz-5678-0000-invaliduuid"
		_, err := shortcut(t, db, ct.ID, invalidUUID)
		if !errors.Is(err, views.ErrNotFound) {
			t.Fatalf("shortcut: err = %v, want a 404", err)
		}
		djangotest.AssertEqual(t, err.Error(), fmt.Sprintf("Content type %d object %s doesn’t exist", ct.ID, invalidUUID))
	})
}
