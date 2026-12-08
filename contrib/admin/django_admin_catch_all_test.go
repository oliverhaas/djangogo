package admin_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// articleAdminWithExtraURL is tests/admin_views/admin.py::ArticleAdminWithExtraUrl:
// it adds the admin view extra.json, named article_extra_json.
func articleAdminWithExtraURL() admin.ModelAdmin {
	return admin.ModelAdmin{GetURLs: func(site *admin.AdminSite, defaults []urls.Route) []urls.Route {
		extraJSON := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))
		})
		return append(defaults, urls.Path("extra.json", site.AdminView(extraJSON), "article_extra_json"))
	}}
}

// catchAllEnv is the setup of AdminSiteFinalCatchAllPatternTests: the sites
// admin, admin9 and admin10 of tests/admin_views/urls.py under /test_admin/,
// non_admin_view under the prefixes of admin and admin10, and the users
// staff and user. admin10 has no catch-all view.
type catchAllEnv struct {
	*adminTestEnv
	staff, nonStaff *auth.User
}

// newCatchAllEnv builds the catchAllEnv on db.
func newCatchAllEnv(t *testing.T, db *orm.DB) *catchAllEnv {
	t.Helper()
	newSite := func(name string) *admin.AdminSite {
		site, err := admin.NewAdminSite(db)
		if err != nil {
			t.Fatalf("NewAdminSite: %v", err)
		}
		site.Name = name
		site.Prefix = "/test_admin/" + name
		return site
	}
	site9 := newSite("admin9")
	admin.Register[Article](site9, admin.ModelAdmin{
		// Simulate that the user can't change a specific object.
		HasChangePermission: func(_ *http.Request, obj any) bool { return obj == nil },
	})
	admin.Register[Actor](site9, admin.ModelAdmin{GetURLs: func(_ *admin.AdminSite, defaults []urls.Route) []urls.Route {
		// Opt-out of append slash for single model.
		for i := range defaults {
			defaults[i].Handler = urls.NoAppendSlash(defaults[i].Handler)
		}
		return defaults
	}})
	site10 := newSite("admin10")
	site10.FinalCatchAllView = false
	admin.Register[Article](site10, articleAdminWithExtraURL())

	nonAdminView := func(http.ResponseWriter, *http.Request) {}
	routes9, routes10 := site9.Routes(), site10.Routes()
	extra := make([]urls.Route, 0, 2+len(routes9)+len(routes10))
	extra = append(extra,
		urls.PathFunc("test_admin/admin/non_admin_view/", nonAdminView, "non_admin"),
		urls.PathFunc("test_admin/admin10/non_admin_view/", nonAdminView, "non_admin10"))
	extra = append(extra, routes9...)
	extra = append(extra, routes10...)
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		site.Prefix = "/test_admin/admin"
		admin.Register[Article](site, articleAdminWithExtraURL())
		admin.Register[Section](site, admin.ModelAdmin{})
		admin.Register[Actor](site, admin.ModelAdmin{})
		admin.Register[auth.User](site, admin.UserAdmin(db))
	}, extra...)
	return &catchAllEnv{
		adminTestEnv: env,
		staff:        createTestUser(t, db, "staff", "secret", true, false),
		nonStaff:     createTestUser(t, db, "user", "secret", false, false),
	}
}

// clientUnder returns a client of env whose requests are served under the
// script name (urls.WithScriptName), Django's SCRIPT_NAME.
func (env *catchAllEnv) clientUnder(t *testing.T, scriptName string) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, urls.WithScriptName(scriptName)(env.handler),
		djangotest.WithDB(env.db),
		djangotest.WithSessions(env.store, djangotest.DefaultSessionCookie),
		djangotest.WithMessages(),
	)
}

// eachCatchAllEnv runs fn with a catchAllEnv on each test database.
func eachCatchAllEnv(t *testing.T, fn func(t *testing.T, env *catchAllEnv)) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		fn(t, newCatchAllEnv(t, db))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unknown_url_redirects_login_if_not_authenticated
func TestCatchAllUnknownURLRedirectsLoginIfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		unknownURL := "/test_admin/admin/unknown/"
		resp := env.client.Get(unknownURL)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+unknownURL)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unknown_url_404_if_authenticated
func TestCatchAllUnknownURL404IfAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		resp := env.client.Get("/test_admin/admin/unknown/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_known_url_redirects_login_if_not_authenticated
func TestCatchAllKnownURLRedirectsLoginIfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+knownURL)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_known_url_missing_slash_redirects_login_if_not_authenticated
func TestCatchAllKnownURLMissingSlashRedirectsLoginIfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		knownURL = knownURL[:len(knownURL)-1]
		resp := env.client.Get(knownURL)
		// Redirects with the next URL also missing the slash.
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+knownURL)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_non_admin_url_shares_url_prefix
func TestCatchAllNonAdminURLSharesURLPrefix(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "non_admin")
		u = u[:len(u)-1]
		resp := env.client.Get(u)
		// Redirects with the next URL also missing the slash.
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+u)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_url_without_trailing_slash_if_not_authenticated
func TestCatchAllURLWithoutTrailingSlashIfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "admin:article_extra_json")
		resp := env.client.Get(u)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+u)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unkown_url_without_trailing_slash_if_not_authenticated
func TestCatchAllUnknownURLWithoutTrailingSlashIfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "admin:article_extra_json")
		u = u[:len(u)-1]
		resp := env.client.Get(u)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:login")+"?next="+u)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_unknown_url
func TestCatchAllMissingSlashAppendSlashTrueUnknownURL(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		resp := env.client.Get("/test_admin/admin/unknown")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true
func TestCatchAllMissingSlashAppendSlashTrue(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, knownURL,
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.TargetStatusCode(http.StatusForbidden))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_query_string
func TestCatchAllMissingSlashAppendSlashTrueQueryString(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1] + "?id=1")
		djangotest.AssertRedirects(t, resp, knownURL+"?id=1",
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_script_name
func TestCatchAllMissingSlashAppendSlashTrueScriptName(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		client := env.clientUnder(t, "/prefix/")
		client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, "/prefix"+knownURL,
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_script_name_query_string
func TestCatchAllMissingSlashAppendSlashTrueScriptNameQueryString(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		client := env.clientUnder(t, "/prefix/")
		client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := client.Get(knownURL[:len(knownURL)-1] + "?id=1")
		djangotest.AssertRedirects(t, resp, "/prefix"+knownURL+"?id=1",
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Go: Reverse puts the forced script name in front of the URL, as Django's
// reverse does while a request is served, so the expected URL is the
// reversed one.
//
// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_force_script_name
func TestCatchAllMissingSlashAppendSlashTrueForceScriptName(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		urls.SetScriptPrefix("/prefix/")
		t.Cleanup(urls.ClearScriptPrefix)
		client := env.clientUnder(t, "/prefix/")
		client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		djangotest.AssertEqual(t, knownURL, "/prefix/test_admin/admin/admin_views/article/")
		resp := client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, knownURL,
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_non_staff_user
func TestCatchAllMissingSlashAppendSlashTrueNonStaffUser(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.nonStaff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, "/test_admin/admin/login/?next=/test_admin/admin/admin_views/article")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_non_staff_user_query_string
func TestCatchAllMissingSlashAppendSlashTrueNonStaffUserQueryString(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.nonStaff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1] + "?id=1")
		djangotest.AssertRedirects(t, resp,
			"/test_admin/admin/login/?next=/test_admin/admin/admin_views/article%3Fid%3D1")
	})
}

// Go: APPEND_SLASH is Router.AppendSlash.
//
// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_false
func TestCatchAllMissingSlashAppendSlashFalse(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.router.AppendSlash = false
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_single_model_no_append_slash
func TestCatchAllSingleModelNoAppendSlash(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin9:admin_views_actor_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unknown_url_404_if_not_authenticated_without_final_catch_all_view
func TestCatchAllUnknownURL404IfNotAuthenticatedWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		resp := env.client.Get("/test_admin/admin10/unknown/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unknown_url_404_if_authenticated_without_final_catch_all_view
func TestCatchAllUnknownURL404IfAuthenticatedWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		resp := env.client.Get("/test_admin/admin10/unknown/")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_known_url_redirects_login_if_not_auth_without_final_catch_all_view
func TestCatchAllKnownURLRedirectsLoginIfNotAuthWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		knownURL := mustReverse(t, env.router, "admin10:admin_views_article_changelist")
		resp := env.client.Get(knownURL)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin10:login")+"?next="+knownURL)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_known_url_missing_slash_redirects_with_slash_if_not_auth_no_catch_all_view
func TestCatchAllKnownURLMissingSlashRedirectsWithSlashIfNotAuthNoCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		knownURL := mustReverse(t, env.router, "admin10:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, knownURL,
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_non_admin_url_shares_url_prefix_without_final_catch_all_view
func TestCatchAllNonAdminURLSharesURLPrefixWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "non_admin10")
		resp := env.client.Get(u[:len(u)-1])
		djangotest.AssertRedirects(t, resp, u, djangotest.StatusCode(http.StatusMovedPermanently))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_url_no_trailing_slash_if_not_auth_without_final_catch_all_view
func TestCatchAllURLNoTrailingSlashIfNotAuthWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "admin10:article_extra_json")
		resp := env.client.Get(u)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin10:login")+"?next="+u)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_unknown_url_no_trailing_slash_if_not_auth_without_final_catch_all_view
func TestCatchAllUnknownURLNoTrailingSlashIfNotAuthWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		u := mustReverse(t, env.router, "admin10:article_extra_json")
		u = u[:len(u)-1]
		resp := env.client.Get(u)
		// Matches test_admin/admin10/admin_views/article/<path:object_id>/
		djangotest.AssertRedirects(t, resp, u+"/",
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_unknown_url_without_final_catch_all_view
func TestCatchAllMissingSlashAppendSlashTrueUnknownURLWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		resp := env.client.Get("/test_admin/admin10/unknown")
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_without_final_catch_all_view
func TestCatchAllMissingSlashAppendSlashTrueWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin10:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertRedirects(t, resp, knownURL,
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.TargetStatusCode(http.StatusForbidden))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_true_query_without_final_catch_all_view
func TestCatchAllMissingSlashAppendSlashTrueQueryWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin10:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1] + "?id=1")
		djangotest.AssertRedirects(t, resp, knownURL+"?id=1",
			djangotest.StatusCode(http.StatusMovedPermanently), djangotest.FetchRedirectResponse(false))
	})
}

// Go: APPEND_SLASH is Router.AppendSlash.
//
// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_missing_slash_append_slash_false_without_final_catch_all_view
func TestCatchAllMissingSlashAppendSlashFalseWithoutFinalCatchAllView(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		env.router.AppendSlash = false
		env.client.ForceLogin(env.staff)
		knownURL := mustReverse(t, env.router, "admin10:admin_views_article_changelist")
		resp := env.client.Get(knownURL[:len(knownURL)-1])
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminSiteFinalCatchAllPatternTests.test_non_admin_url_404_if_not_authenticated
func TestCatchAllNonAdminURL404IfNotAuthenticated(t *testing.T) {
	eachCatchAllEnv(t, func(t *testing.T, env *catchAllEnv) {
		resp := env.client.Get("/unknown/")
		// Does not redirect to the admin login.
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}
