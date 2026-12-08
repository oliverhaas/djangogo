package admindocs_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/admindocs"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// getFlatpagesDoc is the doc string of Django's get_flatpages tag.
const getFlatpagesDoc = "\n    Retrieve all flatpage objects available for the current site and\n" +
	"    visible to the specific user (or visible to all users if no user is\n" +
	"    specified). Populate the template context with them in a variable\n" +
	"    whose name is defined by the ``as`` clause.\n    "

// adminViewsDocsURLs is the URLconf of Django's admin_views tests: the admin
// site and the documentation, which lists the flatpages and admin_list tag
// libraries of the installed apps.
func adminViewsDocsURLs(site *admin.AdminSite) []urls.Route {
	opts := admindocs.Options{
		Site: site,
		Libraries: []admindocs.Library{
			{Name: "flatpages", Tags: map[string]string{"get_flatpages": getFlatpagesDoc}},
			{Name: "admin_list", Tags: map[string]string{"admin_actions": ""}},
		},
	}
	routes := site.Routes()
	return append(routes, urls.Include("admindocs/", "", admindocs.URLs(opts)...)...)
}

// withAdminViewsDocs runs fn per database with the URLconf of Django's
// admin_views tests and the client logged in as the superuser, the setUp of
// AdminDocsTest.
func withAdminViewsDocs(t *testing.T, fn func(t *testing.T, env *docsEnv)) {
	t.Helper()
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, adminViewsDocsURLs)
		env.client.ForceLogin(env.superuser)
		fn(t, env)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminDocsTest.test_tags
// Go: Go template libraries carry no names or doc strings, so the flatpages
// and admin_list libraries come through Options.Libraries.
func TestAdminDocsTags(t *testing.T) {
	withAdminViewsDocs(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-tags"))

		// The builtin tag group exists
		djangotest.AssertContains(t, resp, "<h2>Built-in tags</h2>", djangotest.Count(2), djangotest.HTML())

		// A builtin tag exists in both the index and detail
		djangotest.AssertContains(t, resp, `<h3 id="built_in-autoescape">autoescape</h3>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<li><a href="#built_in-autoescape">autoescape</a></li>`, djangotest.HTML())

		// An app tag exists in both the index and detail
		djangotest.AssertContains(t, resp, `<h3 id="flatpages-get_flatpages">get_flatpages</h3>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<li><a href="#flatpages-get_flatpages">get_flatpages</a></li>`, djangotest.HTML())

		// The admin list tag group exists
		djangotest.AssertContains(t, resp, "<h2>admin_list</h2>", djangotest.Count(2), djangotest.HTML())

		// An admin list tag exists in both the index and detail
		djangotest.AssertContains(t, resp, `<h3 id="admin_list-admin_actions">admin_actions</h3>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<li><a href="#admin_list-admin_actions">admin_actions</a></li>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminDocsTest.test_filters
func TestAdminDocsFilters(t *testing.T) {
	withAdminViewsDocs(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-filters"))

		// The builtin filter group exists
		djangotest.AssertContains(t, resp, "<h2>Built-in filters</h2>", djangotest.Count(2), djangotest.HTML())

		// A builtin filter exists in both the index and detail
		djangotest.AssertContains(t, resp, `<h3 id="built_in-add">add</h3>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<li><a href="#built_in-add">add</a></li>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminDocsTest.test_index_headers
func TestAdminDocsIndexHeaders(t *testing.T) {
	withAdminViewsDocs(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-docroot"))
		djangotest.AssertContains(t, resp, "<h1>Documentation</h1>")
		djangotest.AssertContains(t, resp, `<h2><a href="tags/">Tags</a></h2>`)
		djangotest.AssertContains(t, resp, `<h2><a href="filters/">Filters</a></h2>`)
		djangotest.AssertContains(t, resp, `<h2><a href="models/">Models</a></h2>`)
		djangotest.AssertContains(t, resp, `<h2><a href="views/">Views</a></h2>`)
		djangotest.AssertContains(t, resp, `<h2><a href="bookmarklets/">Bookmarklets</a></h2>`)
	})
}
