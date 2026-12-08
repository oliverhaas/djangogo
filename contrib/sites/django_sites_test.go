package sites_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// siteModels are the models of the sites app.
func siteModels() []any {
	return []any{djangotest.App("sites", &sites.Site{})}
}

// siteID is the SITE_ID of Django's test settings.
const siteID = 1

// newSite creates the site of SitesFrameworkTests.setUpTestData, example.com
// with the ID siteID, and returns it with a Manager whose SiteID is siteID.
// As in Django's test database, the site comes from CreateDefaultSite, which
// also resets the sequence of the IDs on PostgreSQL.
func newSite(t *testing.T, db *orm.DB) (*sites.Site, sites.Manager) {
	t.Helper()
	createDefaultSite(t, db, sites.DefaultSiteOptions{SiteID: siteID})
	stored, err := orm.Query[sites.Site](db).Get(t.Context(), "pk", siteID)
	if err != nil {
		t.Fatal(err)
	}
	site := &stored
	m := sites.Manager{DB: db, SiteID: siteID}
	m.ClearCache()
	t.Cleanup(m.ClearCache)
	return site, m
}

// getCurrentSite returns sites.GetCurrentSite for a request to host. With m,
// the request passes sites.Middleware, as in a project with the sites app;
// without, it does not.
func getCurrentSite(t *testing.T, m *sites.Manager, host string) (sites.Current, error) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = host
	var site sites.Current
	var err error
	var h http.Handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		site, err = sites.GetCurrentSite(r)
	})
	if m != nil {
		h = sites.Middleware(*m)(h)
	}
	h.ServeHTTP(httptest.NewRecorder(), r)
	return site, err
}

// assertDoesNotExist fails unless err matches orm.ErrDoesNotExist.
func assertDoesNotExist(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, orm.ErrDoesNotExist) {
		t.Fatalf("err = %v, want orm.ErrDoesNotExist", err)
	}
}

// deleteSites deletes the sites that match args.
func deleteSites(t *testing.T, db *orm.DB, args ...any) {
	t.Helper()
	if _, err := orm.Query[sites.Site](db).Filter(args...).Delete(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_site_manager
func TestSiteManager(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		// Make sure that GetCurrent does not return a deleted Site object.
		s, err := m.GetCurrent(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		deleteSites(t, db, "pk", s.ID)
		_, err = m.GetCurrent(t.Context(), nil)
		assertDoesNotExist(t, err)
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_site_cache
func TestSiteCache(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		// After updating a Site object (e.g. via the admin), we shouldn't
		// return a bogus value from the cache.
		site, err := m.GetCurrent(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.Name, "example.com")
		s2, err := orm.Query[sites.Site](db).Get(t.Context(), "id", siteID)
		if err != nil {
			t.Fatal(err)
		}
		s2.Name = "Example site"
		if err := orm.Query[sites.Site](db).Save(t.Context(), &s2); err != nil {
			t.Fatal(err)
		}
		site, err = m.GetCurrent(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.Name, "Example site")
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_delete_all_sites_clears_cache
func TestDeleteAllSitesClearsCache(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		// When all site objects are deleted the cache should also be cleared
		// and GetCurrent should return an orm.ErrDoesNotExist.
		if _, err := m.GetCurrent(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		deleteSites(t, db)
		_, err := m.GetCurrent(t.Context(), nil)
		assertDoesNotExist(t, err)
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_get_current_site
func TestGetCurrentSite(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		// The correct Site object is returned.
		current, err := getCurrentSite(t, &m, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		site, ok := current.(*sites.Site)
		if !ok {
			t.Fatalf("GetCurrentSite = %T, want *sites.Site", current)
		}
		djangotest.AssertEqual(t, site.ID, int64(siteID))

		// An error is returned if the sites framework is installed but there
		// is no matching Site.
		deleteSites(t, db, "pk", site.ID)
		_, err = getCurrentSite(t, &m, "example.com")
		assertDoesNotExist(t, err)

		// A RequestSite is returned if the sites framework is not installed.
		current, err = getCurrentSite(t, nil, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		rs, ok := current.(sites.RequestSite)
		if !ok {
			t.Fatalf("GetCurrentSite = %T, want sites.RequestSite", current)
		}
		djangotest.AssertEqual(t, rs.Name, "example.com")
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_get_current_site_no_site_id
func TestGetCurrentSiteNoSiteID(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		m.SiteID = 0
		site, err := getCurrentSite(t, &m, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.SiteName(), "example.com")
	})
}

// The site is matched if the name in the request has a trailing dot.
//
// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_get_current_site_host_with_trailing_dot
func TestGetCurrentSiteHostWithTrailingDot(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		m.SiteID = 0
		site, err := getCurrentSite(t, &m, "example.com.")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.SiteName(), "example.com")
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_get_current_site_no_site_id_and_handle_port_fallback
func TestGetCurrentSiteNoSiteIDAndHandlePortFallback(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		s1, m := newSite(t, db)
		m.SiteID = 0
		s2 := &sites.Site{Domain: "example.com:80", Name: "example.com:80"}
		if err := orm.Query[sites.Site](db).Create(t.Context(), s2); err != nil {
			t.Fatal(err)
		}
		siteFor := func(host string) int64 {
			t.Helper()
			site, err := getCurrentSite(t, &m, host)
			if err != nil {
				t.Fatalf("host %s: %v", host, err)
			}
			return site.(*sites.Site).ID
		}

		// Host header without port.
		djangotest.AssertEqual(t, siteFor("example.com"), s1.ID)
		// Host header with port: a match, no fallback without the port.
		djangotest.AssertEqual(t, siteFor("example.com:80"), s2.ID)
		// Host header with port: no match, fallback without the port.
		djangotest.AssertEqual(t, siteFor("example.com:81"), s1.ID)
		// Host header with a domain that does not match.
		_, err := getCurrentSite(t, &m, "example.net")
		assertDoesNotExist(t, err)

		// The domain of a RequestSite always matches the Host header.
		site, err := getCurrentSite(t, nil, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.SiteName(), "example.com")
		site, err = getCurrentSite(t, nil, "example.com:80")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.SiteName(), "example.com:80")
	})
}

// Domain names are not allowed to contain white space (#17320).
//
// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_domain_name_with_whitespaces
func TestDomainNameWithWhitespaces(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		for _, domain := range []string{"test test", "test\ttest", "test\ntest"} {
			site := &sites.Site{Name: "test name", Domain: domain}
			err := orm.FullClean(t.Context(), db, site)
			var ve *orm.ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("FullClean of domain %q = %v, want a ValidationError", domain, err)
			}
		}
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_clear_site_cache
func TestClearSiteCache(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		site, m := newSite(t, db)
		djangotest.AssertEqual(t, len(sites.CacheKeys(db)), 0)
		if _, err := getCurrentSite(t, &m, "example.com"); err != nil {
			t.Fatal(err)
		}
		expected := map[any]int64{site.ID: site.ID}
		djangotest.AssertEqual(t, sites.CacheKeys(db), expected)

		noSiteID := sites.Manager{DB: db}
		if _, err := getCurrentSite(t, &noSiteID, "example.com"); err != nil {
			t.Fatal(err)
		}
		expected[site.Domain] = site.ID
		djangotest.AssertEqual(t, sites.CacheKeys(db), expected)

		if err := sites.ClearSiteCache(t.Context(), db, site); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(sites.CacheKeys(db)), 0)
	})
}

// The cache is kept per database, so clearing the site in another database
// leaves the cache of the first alone.
//
// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_clear_site_cache_domain
func TestClearSiteCacheDomain(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		m := sites.Manager{DB: db}
		t.Cleanup(m.ClearCache)
		site := &sites.Site{Name: "example2.com", Domain: "example2.com"}
		if err := orm.Query[sites.Site](db).Create(t.Context(), site); err != nil {
			t.Fatal(err)
		}
		// Prime the cache.
		if _, err := getCurrentSite(t, &m, "example2.com"); err != nil {
			t.Fatal(err)
		}
		expected := map[any]int64{site.Domain: site.ID}
		djangotest.AssertEqual(t, sites.CacheKeys(db), expected)

		// The site exists in the first database, so the other one shouldn't
		// clear it.
		other := djangotest.NewDB(t, siteModels()...)
		if err := sites.ClearSiteCache(t.Context(), other, site); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, sites.CacheKeys(db), expected)
		// The first database should clear it.
		if err := sites.ClearSiteCache(t.Context(), db, site); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(sites.CacheKeys(db)), 0)
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_unique_domain
func TestUniqueDomain(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		site, _ := newSite(t, db)
		err := orm.ValidateUnique(t.Context(), db, &sites.Site{Domain: site.Domain})
		if err == nil || !strings.Contains(err.Error(), "Site with this Domain name already exists.") {
			t.Fatalf("ValidateUnique = %v, want the unique domain error", err)
		}
	})
}

// Ported from Django: tests/sites_tests/tests.py::SitesFrameworkTests.test_site_natural_key
func TestSiteNaturalKey(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		site, m := newSite(t, db)
		got, err := m.GetByNaturalKey(t.Context(), site.Domain)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, *got, *site)
		djangotest.AssertSequenceEqual(t, site.NaturalKey(), []any{site.Domain})
	})
}

// No Go counterpart: tests/sites_tests/tests.py::SitesFrameworkTests.test_check_site_id
// and tests/sites_tests/tests.py::SitesFrameworkTests.test_valid_site_id check that SITE_ID is an integer or None (sites.E101).
// conf.Settings.SiteID is an int64, and zero is unset.

// No Django test exists: without SiteID and a request, GetCurrent reports
// Django's ImproperlyConfigured message.
func TestGetCurrentWithoutSiteIDOrRequest(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, err := sites.Manager{DB: db}.GetCurrent(t.Context(), nil)
		var ic *conf.ImproperlyConfigured
		if !errors.As(err, &ic) {
			t.Fatalf("GetCurrent = %v, want ImproperlyConfigured", err)
		}
		if !strings.HasPrefix(ic.Msg, `You're using the Django "sites framework" without having set the SITE_ID setting.`) {
			t.Errorf("message = %q", ic.Msg)
		}
	})
}

// requestSite returns the RequestSite of a request to example.com, as
// RequestSiteTests.setUp builds it.
func requestSite() sites.RequestSite {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "example.com"
	return sites.NewRequestSite(r)
}

// Ported from Django: tests/sites_tests/tests.py::RequestSiteTests.test_init_attributes
func TestRequestSiteInitAttributes(t *testing.T) {
	site := requestSite()
	djangotest.AssertEqual(t, site.Domain, "example.com")
	djangotest.AssertEqual(t, site.Name, "example.com")
}

// Ported from Django: tests/sites_tests/tests.py::RequestSiteTests.test_str
func TestRequestSiteStr(t *testing.T) {
	djangotest.AssertEqual(t, requestSite().String(), "example.com")
}

// No Go counterpart: tests/sites_tests/tests.py::RequestSiteTests.test_save
// and tests/sites_tests/tests.py::RequestSiteTests.test_delete check the NotImplementedError of RequestSite.save() and
// delete(). sites.RequestSite has neither method.

// createDefaultSite calls sites.CreateDefaultSite and fails the test on an
// error.
func createDefaultSite(t *testing.T, db *orm.DB, opts sites.DefaultSiteOptions) {
	t.Helper()
	if err := sites.CreateDefaultSite(t.Context(), db, opts); err != nil {
		t.Fatal(err)
	}
}

// countSites returns the number of sites in db.
func countSites(t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[sites.Site](db).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// CreateDefaultSite creates an example site only if none exist (#15346,
// #15573).
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_basic
func TestCreateDefaultSiteBasic(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		var stdout bytes.Buffer
		createDefaultSite(t, db, sites.DefaultSiteOptions{Out: &stdout, Verbosity: 2})
		djangotest.AssertEqual(t, countSites(t, db), int64(1))
		if !strings.Contains(stdout.String(), "Creating example.com") {
			t.Errorf("output = %q, want it to contain %q", stdout.String(), "Creating example.com")
		}

		stdout.Reset()
		createDefaultSite(t, db, sites.DefaultSiteOptions{Out: &stdout, Verbosity: 2})
		djangotest.AssertEqual(t, countSites(t, db), int64(1))
		djangotest.AssertEqual(t, stdout.String(), "")
	})
}

// justOtherRouter allows migrating only on the database "other".
type justOtherRouter struct{}

func (justOtherRouter) AllowMigrate(db, _ string, _ orm.Hints) (allow, ok bool) {
	return db == "other", true
}

// The default site creation should respect db routing (#16353, #16828).
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_multi_db_with_router
func TestCreateDefaultSiteMultiDBWithRouter(t *testing.T) {
	routers := djangotest.Routers{justOtherRouter{}}
	djangotest.EachDB(t, append(siteModels(), routers), func(t *testing.T, db *orm.DB) {
		other := djangotest.NewDB(t, append(siteModels(), routers, djangotest.Alias("other"))...)
		createDefaultSite(t, db, sites.DefaultSiteOptions{})
		createDefaultSite(t, other, sites.DefaultSiteOptions{})
		djangotest.AssertEqual(t, countSites(t, db), int64(0))
		djangotest.AssertEqual(t, countSites(t, other), int64(1))
	})
}

// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_multi_db
func TestCreateDefaultSiteMultiDB(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		other := djangotest.NewDB(t, siteModels()...)
		createDefaultSite(t, db, sites.DefaultSiteOptions{})
		createDefaultSite(t, other, sites.DefaultSiteOptions{})
		djangotest.AssertEqual(t, countSites(t, db), int64(1))
		djangotest.AssertEqual(t, countSites(t, other), int64(1))
	})
}

// Another site can be created right after the default one (#17415). On
// PostgreSQL the sequence must be reset after the save with an explicit ID.
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_save_another
func TestCreateDefaultSiteSaveAnother(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		createDefaultSite(t, db, sites.DefaultSiteOptions{})
		err := orm.Query[sites.Site](db).Create(t.Context(), &sites.Site{Domain: "example2.com", Name: "example2.com"})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// The configured SiteID is respected (#23945).
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_custom_site_id
func TestCreateDefaultSiteCustomSiteID(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		createDefaultSite(t, db, sites.DefaultSiteOptions{SiteID: 35696})
		site, err := orm.Query[sites.Site](db).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.ID, int64(35696))
	})
}

// The pk defaults to 1 if no SiteID is configured (#24488).
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_no_site_id
func TestCreateDefaultSiteNoSiteID(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		createDefaultSite(t, db, sites.DefaultSiteOptions{})
		site, err := orm.Query[sites.Site](db).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, site.ID, int64(1))
	})
}

// unrelated is a model of a database without the Site model.
type unrelated struct {
	ID int64
}

// A Site isn't created if the model isn't available (#24075).
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_unavailable_site_model
func TestCreateDefaultSiteUnavailableSiteModel(t *testing.T) {
	db := djangotest.NewDB(t, djangotest.App("sites_tests", &unrelated{}))
	createDefaultSite(t, db, sites.DefaultSiteOptions{})
	djangotest.AssertTableNotExists(t, db, "django_site")
}

// The post_migrate part, tests/sites_tests/tests.py::CreateDefaultSiteTests.test_signal,
// is TestPostMigrateCreatesDefaultSite in the root package.

// Ported from Django: tests/sites_tests/tests.py::MiddlewareTest.test_request
func TestCurrentSiteMiddleware(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		_, m := newSite(t, db)
		getResponse := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			site, _ := sites.FromRequest(r)
			_, _ = w.Write([]byte(strconv.FormatInt(site.(*sites.Site).ID, 10)))
		})
		w := httptest.NewRecorder()
		sites.Middleware(m)(sites.CurrentSiteMiddleware(getResponse)).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		djangotest.AssertEqual(t, w.Code, http.StatusOK)
		djangotest.AssertEqual(t, w.Body.String(), strconv.Itoa(siteID))
	})
}

// No Django test exists: CurrentSiteMiddleware answers with a 500 response
// when the lookup fails.
func TestCurrentSiteMiddlewareFailedLookup(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		m := sites.Manager{DB: db, SiteID: siteID}
		t.Cleanup(m.ClearCache)
		next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the view ran") })
		w := httptest.NewRecorder()
		sites.Middleware(m)(sites.CurrentSiteMiddleware(next)).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		djangotest.AssertEqual(t, w.Code, http.StatusInternalServerError)
	})
}

// No Django test exists: the serializers find a site by its natural key.
func TestSiteGetByNaturalKeyForSerializers(t *testing.T) {
	djangotest.EachDB(t, siteModels(), func(t *testing.T, db *orm.DB) {
		site, _ := newSite(t, db)
		got, err := (*sites.Site)(nil).GetByNaturalKey(context.Background(), db, "example.com")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.(*sites.Site).ID, site.ID)
		_, err = (*sites.Site)(nil).GetByNaturalKey(context.Background(), db, "example.org")
		assertDoesNotExist(t, err)
	})
}
