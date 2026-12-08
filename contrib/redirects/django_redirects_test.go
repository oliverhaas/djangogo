package redirects_test

import (
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/redirects"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// redirectTests runs fn on each database with the example.com site, the
// site of SITE_ID 1.
func redirectTests(t *testing.T, fn func(t *testing.T, db *orm.DB, site *sites.Site)) {
	t.Helper()
	models := []any{djangotest.App("redirects", &sites.Site{}, &redirects.Redirect{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		if err := sites.CreateDefaultSite(ctx, db, sites.DefaultSiteOptions{}); err != nil {
			t.Fatal(err)
		}
		m := sites.Manager{DB: db, SiteID: 1}
		m.ClearCache()
		t.Cleanup(m.ClearCache)
		site, err := orm.Query[sites.Site](db).Get(ctx, "id", 1)
		if err != nil {
			t.Fatal(err)
		}
		fn(t, db, &site)
	})
}

// registry returns an app registry with the apps of names.
func registry(t *testing.T, configs ...apps.Config) *apps.Registry {
	t.Helper()
	reg := apps.NewRegistry()
	for _, c := range configs {
		if err := reg.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

// client returns a test client of the URLconf redirects_tests.urls with
// FallbackMiddleware last in the middleware and the sites framework.
func client(t *testing.T, db *orm.DB, opts redirects.Options) *djangotest.Client {
	t.Helper()
	opts.DB = db
	mw, err := redirects.FallbackMiddleware(registry(t, sites.App{}, redirects.App{}), opts)
	if err != nil {
		t.Fatal(err)
	}
	router, err := urls.NewRouterChecked(urls.Path("", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "OK")
	}), ""))
	if err != nil {
		t.Fatal(err)
	}
	router.AppendSlash = opts.AppendSlash
	return djangotest.NewClient(t, sites.Middleware(sites.Manager{DB: db, SiteID: 1})(mw(router)))
}

// create saves a redirect of site.
func create(t *testing.T, db *orm.DB, site *sites.Site, oldPath, newPath string) redirects.Redirect {
	t.Helper()
	r := redirects.Redirect{OldPath: oldPath, NewPath: newPath}
	r.Site.SetPK(site.ID)
	if err := orm.Query[redirects.Redirect](db).Create(t.Context(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_model
func TestModel(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		r1 := create(t, db, site, "/initial", "/new_target")
		djangotest.AssertEqual(t, r1.String(), "/initial ---> /new_target")
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_redirect
func TestRedirect(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial", "/new_target")
		resp := client(t, db, redirects.Options{}).Get("/initial")
		djangotest.AssertRedirects(t, resp, "/new_target", djangotest.StatusCode(301), djangotest.TargetStatusCode(404))
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_redirect_with_append_slash
func TestRedirectWithAppendSlash(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial/", "/new_target/")
		resp := client(t, db, redirects.Options{AppendSlash: true}).Get("/initial")
		djangotest.AssertRedirects(t, resp, "/new_target/", djangotest.StatusCode(301), djangotest.TargetStatusCode(404))
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_redirect_with_append_slash_and_query_string
func TestRedirectWithAppendSlashAndQueryString(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial/?foo", "/new_target/")
		resp := client(t, db, redirects.Options{AppendSlash: true}).Get("/initial?foo")
		djangotest.AssertRedirects(t, resp, "/new_target/", djangotest.StatusCode(301), djangotest.TargetStatusCode(404))
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_redirect_not_found_with_append_slash
func TestRedirectNotFoundWithAppendSlash(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, _ *sites.Site) {
		resp := client(t, db, redirects.Options{AppendSlash: true}).Get("/test")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_redirect_shortcircuits_non_404_response
func TestRedirectShortcircuitsNon404Response(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, _ *sites.Site) {
		resp := client(t, db, redirects.Options{}).Get("/")
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertEqual(t, resp.Content(), "OK")
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_response_gone
func TestResponseGone(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial", "")
		resp := client(t, db, redirects.Options{}).Get("/initial")
		djangotest.AssertStatus(t, resp, http.StatusGone)
	})
}

// Ported from Django: tests/redirects_tests/tests.py::RedirectTests.test_sites_not_installed
func TestSitesNotInstalled(t *testing.T) {
	_, err := redirects.FallbackMiddleware(registry(t, redirects.App{}), redirects.Options{})
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) {
		t.Fatalf("got error %v, want a *conf.ImproperlyConfigured", err)
	}
	const msg = "You cannot use RedirectFallbackMiddleware when django.contrib.sites is not installed."
	djangotest.AssertEqual(t, err.Error(), msg)
}

// overridden returns the options of OverriddenRedirectFallbackMiddleware,
// which answers with responses other than the defaults.
func overridden() redirects.Options {
	return redirects.Options{
		AppendSlash: true,
		Gone: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}),
		Redirect: func(w http.ResponseWriter, r *http.Request, url string) error {
			return views.Redirector{}.ToURL(w, r, url)
		},
	}
}

// Ported from Django: tests/redirects_tests/tests.py::OverriddenRedirectMiddlewareTests.test_response_gone_class
func TestResponseGoneClass(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial/", "")
		resp := client(t, db, overridden()).Get("/initial/")
		djangotest.AssertStatus(t, resp, http.StatusForbidden)
	})
}

// Ported from Django: tests/redirects_tests/tests.py::OverriddenRedirectMiddlewareTests.test_response_redirect_class
func TestResponseRedirectClass(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial/", "/new_target/")
		resp := client(t, db, overridden()).Get("/initial/")
		djangotest.AssertStatus(t, resp, http.StatusFound)
	})
}

// No Django test exists: a 404 without a redirect goes out with its headers
// and body, and a redirect drops the headers of the 404.
func TestFallbackKeepsThe404(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, site *sites.Site) {
		create(t, db, site, "/initial", "/new_target")
		notFound := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Not-Found", "yes")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no such page")
		})
		mw, err := redirects.FallbackMiddleware(registry(t, sites.App{}), redirects.Options{DB: db})
		if err != nil {
			t.Fatal(err)
		}
		c := djangotest.NewClient(t, sites.Middleware(sites.Manager{DB: db, SiteID: 1})(mw(notFound)))

		resp := c.Get("/missing")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
		djangotest.AssertEqual(t, resp.Content(), "no such page")
		djangotest.AssertEqual(t, resp.Header.Get("X-Not-Found"), "yes")

		resp = c.Get("/initial")
		djangotest.AssertStatus(t, resp, http.StatusMovedPermanently)
		djangotest.AssertEqual(t, resp.Header.Get("Location"), "/new_target")
		djangotest.AssertEqual(t, resp.Header.Get("X-Not-Found"), "")
		djangotest.AssertEqual(t, resp.Content(), "")
	})
}

// No Django test exists: the redirects are per site, so a redirect of
// another site does not apply.
func TestRedirectOfAnotherSite(t *testing.T) {
	redirectTests(t, func(t *testing.T, db *orm.DB, _ *sites.Site) {
		other := sites.Site{Domain: "other.example.com", Name: "other"}
		if err := orm.Query[sites.Site](db).Create(t.Context(), &other); err != nil {
			t.Fatal(err)
		}
		create(t, db, &other, "/initial", "/new_target")
		resp := client(t, db, redirects.Options{}).Get("/initial")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}
