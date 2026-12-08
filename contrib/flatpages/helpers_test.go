package flatpages_test

import (
	"io"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/flatpages"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// defaultTemplate is tests/flatpages_tests/templates/flatpages/default.html.
const defaultTemplate = `<!DOCTYPE html>
<html>
<head>
<title>{{ flatpage.title }}</title>
</head>
<body>
<p>{{ flatpage.content }}</p>
</body>
</html>
`

// customTemplate is the template of the pages with the template name
// "flatpages/custom.html".
const customTemplate = `<h1>{{ flatpage.title }}</h1>{{ flatpage.content }}`

// flatpageTests runs fn on each database with the example.com site, the
// site of SITE_ID 1, and the four pages of Django's TestDataMixin.
func flatpageTests(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	models := []any{contenttypes.App{}, auth.App{}, &sessions.Record{}, sites.App{}, flatpages.App{}}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		if err := sites.CreateDefaultSite(t.Context(), db, sites.DefaultSiteOptions{}); err != nil {
			t.Fatal(err)
		}
		m := sites.Manager{DB: db, SiteID: 1}
		m.ClearCache()
		t.Cleanup(m.ClearCache)
		createPage(t, db, "/flatpage/", "A Flatpage", "Isn't it flat!", false)
		createPage(t, db, "/location/flatpage/", "A Nested Flatpage", "Isn't it flat and deep!", false)
		createPage(t, db, "/sekrit/", "Sekrit Flatpage", "Isn't it sekrit!", true)
		createPage(t, db, "/location/sekrit/", "Sekrit Nested Flatpage", "Isn't it sekrit and deep!", true)
		fn(t, db)
	})
}

// createPage saves a flat page of the site 1.
func createPage(t *testing.T, db *orm.DB, url, title, content string, registrationRequired bool) {
	t.Helper()
	ctx := t.Context()
	fp := flatpages.FlatPage{URL: url, Title: title, Content: content, RegistrationRequired: registrationRequired}
	if err := orm.Query[flatpages.FlatPage](db).Create(ctx, &fp); err != nil {
		t.Fatal(err)
	}
	if err := orm.Many[sites.Site](db, &fp, "sites").AddPKs(ctx, int64(1)); err != nil {
		t.Fatal(err)
	}
}

// stack picks the settings of a test class.
type stack struct {
	// appendSlash is APPEND_SLASH.
	appendSlash bool
	// fallback adds FlatpageFallbackMiddleware.
	fallback bool
	// csrfChecks is Client(enforce_csrf_checks=True).
	csrfChecks bool
}

// newClient returns a test client of the URLconf flatpages_tests.urls with
// the middleware of the test classes: sessions, CSRF, authentication, the
// sites framework and, with s.fallback, FallbackMiddleware.
func newClient(t *testing.T, db *orm.DB, s stack) *djangotest.Client {
	t.Helper()
	engine, err := templates.NewEngineFS(fstest.MapFS{
		"flatpages/default.html": &fstest.MapFile{Data: []byte(defaultTemplate)},
		"flatpages/custom.html":  &fstest.MapFile{Data: []byte(customTemplate)},
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := flatpages.Options{DB: db, Engine: engine, AppendSlash: s.appendSlash, LoginURL: "/accounts/login/"}
	login := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "login")
	})
	routes := urls.Include("flatpage_root/", "", flatpages.URLs(opts)...)
	routes = append(routes, urls.Path("accounts/login/", login, "login"))
	router, err := urls.NewRouterChecked(routes...)
	if err != nil {
		t.Fatal(err)
	}
	router.AppendSlash = s.appendSlash
	var h http.Handler = router
	if s.fallback {
		h = flatpages.FallbackMiddleware(opts)(h)
	}
	h = sites.Middleware(sites.Manager{DB: db, SiteID: 1})(h)
	h = csrf.Middleware(auth.Middleware(db)(h))
	store := sessions.NewDBStore(db)
	h = sessions.Middleware(store, "sessionid")(h)
	clientOpts := []djangotest.ClientOption{djangotest.WithSessions(store, "sessionid"), djangotest.WithDB(db)}
	if s.csrfChecks {
		clientOpts = append(clientOpts, djangotest.WithCSRFChecks())
	}
	return djangotest.NewClient(t, h, clientOpts...)
}

// forceLogin creates the user "testuser" and logs the client in as it.
func forceLogin(t *testing.T, c *djangotest.Client, db *orm.DB) {
	t.Helper()
	u, err := auth.CreateUser(t.Context(), db, "testuser", "test@example.com", "s3krit", false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	c.ForceLogin(u)
}
