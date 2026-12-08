package admindocs_test

import (
	"context"
	"database/sql/driver"
	"net/http"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/admindocs"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// testPkg is the import path of this test package, the start of the view
// paths of its views.
const testPkg = "github.com/oliverhaas/djangogo/contrib/admindocs_test"

// Company is the Company of Django's tests/admin_docs/models.py.
type Company struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// Group is the Group of Django's tests/admin_docs/models.py.
type Group struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// Family is the Family of Django's tests/admin_docs/models.py.
type Family struct {
	ID       int64
	LastName string `orm:"max_length=200"`
}

// familyDoc is the docstring of Django's Family.
const familyDoc = "\n" +
	"    Links with different link text.\n" +
	"\n" +
	"    This is a line with tag :tag:`extends <built_in-extends>`\n" +
	"    This is a line with model :model:`Family <myapp.Family>`\n" +
	"    This is a line with view :view:`Index <myapp.views.Index>`\n" +
	"    This is a line with template :template:`index template <Index.html>`\n" +
	"    This is a line with filter :filter:`example filter <filtername>`\n" +
	"    "

// Doc returns the docstring of Django's Family.
func (Family) Doc() string { return familyDoc }

// Person is the Person of Django's tests/admin_docs/models.py.
type Person struct {
	ID        int64
	FirstName string          `orm:"max_length=200;help_text=The person's first name"`
	LastName  string          `orm:"max_length=200;help_text=The person's last name"`
	Company   orm.FK[Company] `orm:"on_delete=cascade;help_text=place of work"`
	Family    orm.FK[Family]  `orm:"null;on_delete=set_null;related_name=+"`
	Groups    orm.M2M[Group]  `orm:"help_text=has membership"`
}

// personDoc is the docstring of Django's Person.
const personDoc = "\n" +
	"    Stores information about a person, related to :model:`myapp.Company`.\n" +
	"\n" +
	"    **Notes**\n" +
	"\n" +
	"    Use ``save_changes()`` when saving this object.\n" +
	"\n" +
	"    ``company``\n" +
	"        Field storing :model:`myapp.Company` where the person works.\n" +
	"\n" +
	"    (DESCRIPTION)\n" +
	"\n" +
	"    .. raw:: html\n" +
	"        :file: admin_docs/evilfile.txt\n" +
	"\n" +
	"    .. include:: admin_docs/evilfile.txt\n" +
	"    "

// Doc returns the docstring of Django's Person.
func (*Person) Doc() string { return personDoc }

// MethodDocs returns the docstrings of the methods of Django's Person.
func (*Person) MethodDocs() map[string]string {
	return map[string]string{
		"GetFullName": "\n        Get the full name of the person\n        ",
	}
}

// getFullName is Django's Person._get_full_name.
func (p *Person) getFullName() string { return p.FirstName + " " + p.LastName }

// RenameCompany is Django's Person.rename_company.
func (*Person) RenameCompany(newName string) string { return newName }

// DummyFunction is Django's Person.dummy_function.
func (*Person) DummyFunction(baz, rox int, someArgs ...string) (int, []string) {
	return baz + rox, someArgs
}

// DummyFunctionKeywordOnlyArg is Django's
// Person.dummy_function_keyword_only_arg.
func (*Person) DummyFunctionKeywordOnlyArg(keywordOnlyArg string) string { return keywordOnlyArg }

// AllKindsArgFunction is Django's Person.all_kinds_arg_function.
func (*Person) AllKindsArgFunction(positionOnlyArg int, arg string, kwarg bool) (int, string, bool) {
	return positionOnlyArg, arg, kwarg
}

// AProperty is Django's Person.a_property.
func (*Person) AProperty() string { return "a_property" }

// SuffixCompanyName is Django's Person.suffix_company_name.
func (*Person) SuffixCompanyName(suffix string) string { return "Django" + suffix }

// AddImage is Django's Person.add_image.
func (*Person) AddImage() {}

// DeleteImage is Django's Person.delete_image.
func (*Person) DeleteImage() {}

// SaveChanges is Django's Person.save_changes.
func (*Person) SaveChanges() {}

// SetStatus is Django's Person.set_status.
func (*Person) SetStatus() {}

// GetFullName is Django's Person.get_full_name.
func (p *Person) GetFullName() string { return p.getFullName() }

// GetStatusCount is Django's Person.get_status_count.
func (*Person) GetStatusCount() int { return 0 }

// GetGroupsList is Django's Person.get_groups_list.
func (*Person) GetGroupsList() []string { return nil }

// xview is the xview of Django's tests/admin_docs/views.py.
func xview(http.ResponseWriter, *http.Request) {}

// XViewClass is the XViewClass of Django's tests/admin_docs/views.py.
type XViewClass struct{}

// ServeHTTP answers with an empty page.
func (XViewClass) ServeHTTP(http.ResponseWriter, *http.Request) {}

// XViewCallableObject is the XViewCallableObject of Django's
// tests/admin_docs/views.py.
type XViewCallableObject struct{}

// ServeHTTP answers with an empty page.
func (*XViewCallableObject) ServeHTTP(http.ResponseWriter, *http.Request) {}

// CompanyView is the CompanyView of Django's tests/admin_docs/views.py.
type CompanyView struct{}

// ServeHTTP answers with an empty page.
func (CompanyView) ServeHTTP(http.ResponseWriter, *http.Request) {}

// Doc returns the docstring of Django's CompanyView.
func (CompanyView) Doc() string { return "\n    This is a view for :model:`myapp.Company`\n    " }

// docsModels are the installed models of Django's admin_docs tests.
func docsModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_docs", &Company{}, &Group{}, &Family{}, &Person{}),
	}
}

// docsTemplates are the templates of Django's tests/admin_docs/templates,
// and a 404.html that shows the message of the error, so that the tests read
// it from the context as Django's response.context["exception"].
var docsTemplates = map[string]string{
	"404.html": "{{ exception }}",
	"view_for_loader_test.html": `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Template for Test</title>
</head>
<body></body>
</html>`,
}

// docsURLs is the URLconf of Django's tests/admin_docs/urls.py.
//
// Go: Django wraps some views in xview_dec, the XViewMiddleware as a
// decorator. Here the middleware wraps the whole router.
func docsURLs(site *admin.AdminSite) []urls.Route {
	var routes []urls.Route
	routes = append(routes, site.Routes()...)
	routes = append(routes, urls.Include("admindocs/", "", admindocs.URLs(admindocs.Options{Site: site})...)...)
	routes = append(routes, urls.Include("", "test", urls.PathFunc("xview/func/", xview, "func"))...)
	return append(routes,
		urls.Path("company/", CompanyView{}, ""),
		urls.PathFunc("xview/func/", xview, ""),
		urls.Path("xview/class/", XViewClass{}, ""),
		urls.Path("xview/callable_object/", &XViewCallableObject{}, ""),
		urls.Path("xview/callable_object_without_xview/", &XViewCallableObject{}, ""),
	)
}

// namespaceURLs is the URLconf of Django's tests/admin_docs/namespace_urls.py.
func namespaceURLs(site *admin.AdminSite) []urls.Route {
	var routes []urls.Route
	routes = append(routes, urls.Include("admin/doc/", "", admindocs.URLs(admindocs.Options{Site: site})...)...)
	routes = append(routes, site.Routes()...)
	return append(routes, urls.Include("api/backend/", "backend", urls.Path("something/", XViewClass{}, "something"))...)
}

// docsEnv is the URLconf, the client and the superuser of the ported tests.
type docsEnv struct {
	router    *urls.Router
	client    *djangotest.Client
	superuser *auth.User
}

// newDocsEnv builds the admin site and the URLconf that routes returns,
// behind sessions, csrf, auth, messages and XViewMiddleware with
// internalIPs, and creates the superuser of Django's TestDataMixin.
func newDocsEnv(t *testing.T, db *orm.DB, routes func(site *admin.AdminSite) []urls.Route, internalIPs ...string) *docsEnv {
	t.Helper()
	if _, err := auth.SyncPermissions(context.Background(), db); err != nil {
		t.Fatalf("SyncPermissions: %v", err)
	}
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatalf("NewAdminSite: %v", err)
	}
	site.SetTemplateSources(
		templates.FSSource("admin", admin.Templates()),
		templates.MapSource("admin_docs", docsTemplates),
	)
	reg := apps.NewRegistry()
	for _, c := range []apps.Config{auth.App{}, contenttypes.App{}, admin.App{}} {
		if err := reg.Register(c); err != nil {
			t.Fatalf("Register(%s): %v", c.Name(), err)
		}
	}
	site.Apps = reg
	router := urls.NewRouter(routes(site)...)
	// The pages reverse the documentation URLs outside the site's namespace.
	prev := templates.URLResolverFunc()
	templates.SetURLResolver(router.Reverse)
	t.Cleanup(func() { templates.SetURLResolver(prev) })

	store := sessions.NewSignedCookieStore([]byte("admindocs-test-secret"))
	var h http.Handler = router
	h = admindocs.XViewMiddleware(internalIPs...)(h)
	h = messages.Middleware(h)
	h = auth.Middleware(db)(h)
	h = csrf.Middleware(h)
	h = sessions.Middleware(store, djangotest.DefaultSessionCookie)(h)
	client := djangotest.NewClient(t, h,
		djangotest.WithDB(db),
		djangotest.WithSessions(store, djangotest.DefaultSessionCookie),
		djangotest.WithMessages(),
	)
	return &docsEnv{
		router:    router,
		client:    client,
		superuser: createUser(t, db, "super", true, true),
	}
}

// reverse reverses name on the URLconf of env, failing the test on error.
func (env *docsEnv) reverse(t *testing.T, name string, args ...any) string {
	t.Helper()
	u, err := env.router.Reverse(name, args...)
	if err != nil {
		t.Fatalf("Reverse(%q, %v): %v", name, args, err)
	}
	return u
}

// withSuperuser runs fn per database with the URLconf of Django's
// admin_docs.urls and the client logged in as the superuser, the setUp of
// most of Django's test classes.
func withSuperuser(t *testing.T, fn func(t *testing.T, env *docsEnv)) {
	t.Helper()
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, docsURLs)
		env.client.ForceLogin(env.superuser)
		fn(t, env)
	})
}

// createUser creates an active user with the password "secret", Django's
// create_user and create_superuser.
func createUser(t *testing.T, db *orm.DB, username string, isStaff, isSuperuser bool) *auth.User {
	t.Helper()
	u := &auth.User{
		Username:    username,
		IsStaff:     isStaff,
		IsSuperuser: isSuperuser,
		IsActive:    true,
		DateJoined:  time.Now().UTC(),
	}
	if err := u.SetPassword("secret"); err != nil {
		t.Fatalf("SetPassword(%s): %v", username, err)
	}
	if err := orm.Query[auth.User](db).Create(context.Background(), u); err != nil {
		t.Fatalf("Create(%s): %v", username, err)
	}
	return u
}

// saveUser saves the flags of u.
func saveUser(t *testing.T, db *orm.DB, u *auth.User) {
	t.Helper()
	if err := orm.Query[auth.User](db).Save(context.Background(), u); err != nil {
		t.Fatalf("Save(%s): %v", u.Username, err)
	}
}

// grantPerm grants the permission "admin_docs.<codename>" of model to u.
func grantPerm(t *testing.T, db *orm.DB, u *auth.User, model, codename string) {
	t.Helper()
	ctx := context.Background()
	ct, err := contenttypes.GetByNaturalKey(ctx, db, "admin_docs", model)
	if err != nil {
		t.Fatalf("GetByNaturalKey(admin_docs, %s): %v", model, err)
	}
	p, err := orm.Query[auth.Permission](db).Get(ctx, "content_type_id", ct.ID, "codename", codename)
	if err != nil {
		t.Fatalf("Get permission %s: %v", codename, err)
	}
	if err := u.AddPermissions(ctx, db, &p); err != nil {
		t.Fatalf("AddPermissions %s: %v", codename, err)
	}
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_index
func TestIndex(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		root := env.reverse(t, "django-admindocs-docroot")
		resp := env.client.Get(root)
		djangotest.AssertContains(t, resp, "<h1>Documentation</h1>", djangotest.HTML())
		djangotest.AssertContains(t, resp, `<div id="site-name"><a href="/admin/">Django administration</a></div>`)
		env.client.Logout()
		resp = env.client.Get(root, djangotest.Follow())
		// Should display the login screen
		djangotest.AssertContains(t, resp, `<input type="hidden" name="next" value="/admindocs/">`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_bookmarklets
func TestBookmarklets(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-bookmarklets"))
		djangotest.AssertContains(t, resp, "/admindocs/views/")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_templatetag_index
func TestTemplatetagIndex(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-tags"))
		djangotest.AssertContains(t, resp, `<h3 id="built_in-extends">extends</h3>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_templatefilter_index
func TestTemplatefilterIndex(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-filters"))
		djangotest.AssertContains(t, resp, `<h3 id="built_in-first">first</h3>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_view_index
// Go: a view path is the import path of the package and the name of the
// function or type.
func TestViewIndex(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-index"))
		djangotest.AssertContains(t, resp,
			`<h3><a href="/admindocs/views/github.com/oliverhaas/djangogo/contrib/admindocs.BaseAdminDocsView/">/admindocs/</a></h3>`,
			djangotest.HTML())
		djangotest.AssertContains(t, resp, "Views by namespace test")
		djangotest.AssertContains(t, resp, "Name: <code>test:func</code>.")
		djangotest.AssertContains(t, resp,
			`<h3><a href="/admindocs/views/`+testPkg+`.XViewCallableObject/">/xview/callable_object_without_xview/</a></h3>`,
			djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_view_index_with_method
// Go: the admin index is the method (*AdminSite).index.
func TestViewIndexWithMethod(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-index"))
		djangotest.AssertContains(t, resp,
			`<h3><a href="/admindocs/views/github.com/oliverhaas/djangogo/contrib/admin.(*AdminSite).index/">/admin/</a></h3>`,
			djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_view_detail
func TestViewDetail(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		u := env.reverse(t, "django-admindocs-views-detail", "github.com/oliverhaas/djangogo/contrib/admindocs.BaseAdminDocsView")
		resp := env.client.Get(u)
		// View docstring
		djangotest.AssertContains(t, resp, "Base view for admindocs views.")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.testview_docstring_links
func TestViewDocstringLinks(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		summary := `<h2 class="subhead">This is a view for ` +
			`<a class="reference external" href="/admindocs/models/myapp.company/">` +
			`myapp.Company</a></h2>`
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-detail", testPkg+".CompanyView"))
		djangotest.AssertContains(t, resp, summary, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_namespaced_view_detail
func TestNamespacedViewDetail(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, namespaceURLs)
		env.client.ForceLogin(env.superuser)
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-detail", testPkg+".XViewClass"))
		djangotest.AssertContains(t, resp, "<h1>"+testPkg+".XViewClass</h1>")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_view_detail_illegal_import
// Go: no module is imported by name; a path that names no view of the
// URLconf is a 404.
func TestViewDetailIllegalImport(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-detail", "urlpatterns_reverse.nonimported_module.view"))
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_view_detail_as_method
func TestViewDetailAsMethod(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-detail", "github.com/oliverhaas/djangogo/contrib/admin.(*AdminSite).index"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_model_index
// Go: the name of the auth app is "auth".
func TestModelIndex(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-index"))
		djangotest.AssertContains(t, resp, `<h2 id="app-auth">Authentication and Authorization (auth)</h2>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_template_detail
func TestTemplateDetail(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-templates", "admin_doc/template_detail.html"))
		djangotest.AssertContains(t, resp, "<h1>Template: <q>admin_doc/template_detail.html</q></h1>", djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_template_detail_loader
func TestTemplateDetailLoader(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-templates", "view_for_loader_test.html"))
		djangotest.AssertContains(t, resp, "view_for_loader_test.html</code></li>")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewTests.test_no_sites_framework
// Go: the pages do not use the sites framework, which is not installed here.
func TestNoSitesFramework(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-views-index"))
		djangotest.AssertContains(t, resp, "View documentation")
	})
}

// No Go counterpart: tests/admin_docs/test_views.py::AdminDocViewTests.test_missing_docutils: the reST subset is built in, so the page that asks for docutils does not exist.
// No Go counterpart: tests/admin_docs/test_views.py::AdminDocViewTests.test_callable_urlconf: the URLconf is a urls.Router value, not a ROOT_URLCONF setting that can be a lazy callable.
// No Go counterpart: tests/admin_docs/test_views.py::AdminDocViewWithMultipleEngines.test_templatefilter_index: the pages read the engine of the admin site, which the engines of Settings.ExtraTemplates do not change. The class also reruns the tests of AdminDocViewTests.
// No Go counterpart: tests/admin_docs/test_views.py::AdminDocViewWithMultipleEngines.test_templatetag_index: see AdminDocViewWithMultipleEngines.test_templatefilter_index.

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewDefaultEngineOnly.test_template_detail_path_traversal
func TestTemplateDetailPathTraversal(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		for _, fpath := range []string{"/etc/passwd", "../passwd"} {
			t.Run(fpath, func(t *testing.T) {
				resp := env.client.Get(env.reverse(t, "django-admindocs-templates", fpath))
				djangotest.AssertStatus(t, resp, http.StatusBadRequest)
			})
		}
	})
}

// personDetail returns the page of Person, the response of the setUp of
// Django's TestModelDetailView.
func personDetail(t *testing.T, env *docsEnv) *djangotest.Response {
	t.Helper()
	return env.client.Get(env.reverse(t, "django-admindocs-models-detail", "admin_docs", "Person"))
}

// methodArguments maps the names of the methods with arguments on a model
// page to their arguments.
func methodArguments(t *testing.T, resp *djangotest.Response) map[string]string {
	t.Helper()
	v, ok := resp.Context("methods")
	if !ok {
		t.Fatal(`template context missing key "methods"`)
	}
	list, _ := v.([]any)
	out := make(map[string]string, len(list))
	for _, m := range list {
		entry, _ := m.(map[string]any)
		name, _ := entry["name"].(string)
		args, _ := entry["arguments"].(string)
		out[name] = args
	}
	return out
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_table_headers
func TestModelDetailTableHeaders(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		tests := []struct {
			header string
			count  int
		}{
			{"Method", 1},
			{"Arguments", 1},
			{"Description", 2},
			{"Field", 1},
			{"Type", 1},
			{"Method", 1},
		}
		for _, tt := range tests {
			djangotest.AssertContains(t, resp, `<th scope="col">`+tt.header+`</th>`, djangotest.Count(tt.count))
		}
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_method_excludes
// Go: Django's prefixes "_", "add_", "delete", "save" and "set_" match the
// Go names: unexported methods, Add and Set followed by a word, Delete and
// Save.
func TestModelDetailMethodExcludes(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		djangotest.AssertContains(t, resp, "<td>GetFullName</td>")
		djangotest.AssertNotContains(t, resp, "<td>getFullName</td>")
		djangotest.AssertNotContains(t, resp, "<td>AddImage</td>")
		djangotest.AssertNotContains(t, resp, "<td>DeleteImage</td>")
		djangotest.AssertNotContains(t, resp, "<td>SetStatus</td>")
		djangotest.AssertNotContains(t, resp, "<td>SaveChanges</td>")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_methods_with_arguments
func TestModelDetailMethodsWithArguments(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		djangotest.AssertContains(t, resp, "<h3>Methods with arguments</h3>")
		djangotest.AssertContains(t, resp, "<td>RenameCompany</td>")
		djangotest.AssertContains(t, resp, "<td>DummyFunction</td>")
		djangotest.AssertContains(t, resp, "<td>DummyFunctionKeywordOnlyArg</td>")
		djangotest.AssertContains(t, resp, "<td>AllKindsArgFunction</td>")
		djangotest.AssertContains(t, resp, "<td>SuffixCompanyName</td>")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_methods_with_arguments_display_arguments
// Go: Go keeps no parameter names at run time, so the page shows the types
// of the arguments.
func TestModelDetailMethodsWithArgumentsDisplayArguments(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		djangotest.AssertContains(t, resp, "<td>string</td>")
		args := methodArguments(t, resp)
		for _, name := range []string{"RenameCompany", "DummyFunctionKeywordOnlyArg"} {
			if args[name] != "string" {
				t.Errorf("arguments of %s = %q, want %q", name, args[name], "string")
			}
		}
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_methods_with_multiple_arguments_display_arguments
// Go: the types of the arguments stand for their names; a variadic argument
// reads "...T". Go has no keyword arguments.
func TestModelDetailMethodsWithMultipleArgumentsDisplayArguments(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		djangotest.AssertContains(t, resp, "<td>int, int, ...string</td>")
		djangotest.AssertContains(t, resp, "<td>int, string, bool</td>")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_instance_of_property_methods_are_displayed
// Go: a method without arguments stands for a property.
func TestModelDetailPropertyMethodsAreDisplayed(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		djangotest.AssertContains(t, resp, "<td>AProperty</td>")
		if _, ok := methodArguments(t, resp)["AProperty"]; ok {
			t.Error("AProperty is listed as a method with arguments, want a field")
		}
	})
}

// No Go counterpart: tests/admin_docs/test_views.py::TestModelDetailView.test_instance_of_cached_property_methods_are_displayed: Go has no cached_property; a method without arguments is the one form, which TestModelDetailPropertyMethodsAreDisplayed covers.
// No Go counterpart: tests/admin_docs/test_views.py::TestModelDetailView.test_methods_with_arguments_display_arguments_default_value: Go arguments have no default values.

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_method_data_types
// Go: GetReturnDataType reads the Go method names.
func TestModelDetailMethodDataTypes(t *testing.T) {
	if got := admindocs.GetReturnDataType("GetStatusCount"); got != "Integer" {
		t.Errorf("GetReturnDataType(GetStatusCount) = %q, want %q", got, "Integer")
	}
	if got := admindocs.GetReturnDataType("GetGroupsList"); got != "List" {
		t.Errorf("GetReturnDataType(GetGroupsList) = %q, want %q", got, "List")
	}
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_descriptions_render_correctly
// Go: the reST subset writes no system messages to stderr, so the stderr
// checks are left out; the messages are on the page.
func TestModelDetailDescriptionsRenderCorrectly(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		// help text in fields
		djangotest.AssertContains(t, resp, "<td>first name - The person's first name</td>")
		djangotest.AssertContains(t, resp, "<td>last name - The person's last name</td>")

		// method docstrings
		djangotest.AssertContains(t, resp, "<p>Get the full name of the person</p>")

		link := func(target, text string) string {
			return `<a class="reference external" href="/admindocs/models/` + target + `/">` + text + `</a>`
		}
		companyMarkup := "<p>the related " + link("admin_docs.company", "admin_docs.Company") + " object</p>"

		// foreign keys
		djangotest.AssertContains(t, resp, companyMarkup)

		// foreign keys with help text
		djangotest.AssertContains(t, resp, companyMarkup+"\n - place of work")

		// many to many fields
		djangotest.AssertContains(t, resp, "number of related "+link("admin_docs.group", "admin_docs.Group")+" objects")
		djangotest.AssertContains(t, resp, "all related "+link("admin_docs.group", "admin_docs.Group")+" objects")

		// "raw" and "include" directives are disabled
		djangotest.AssertContains(t, resp, "<p>&quot;raw&quot; directive disabled.</p>")
		djangotest.AssertContains(t, resp, ".. raw:: html\n    :file: admin_docs/evilfile.txt")
		djangotest.AssertContains(t, resp, "<p>&quot;include&quot; directive disabled.</p>")
		djangotest.AssertContains(t, resp, ".. include:: admin_docs/evilfile.txt")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_with_many_to_one
func TestModelDetailWithManyToOne(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		link := `<a class="reference external" href="/admindocs/models/admin_docs.person/">admin_docs.Person</a>`
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-detail", "admin_docs", "company"))
		djangotest.AssertContains(t, resp, "number of related "+link+" objects")
		djangotest.AssertContains(t, resp, "all related "+link+" objects")
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_with_no_backward_relations_render_only_relevant_fields
func TestModelDetailNoBackwardRelationsRenderOnlyRelevantFields(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-detail", "admin_docs", "family"))
		v, ok := resp.Context("fields")
		if !ok {
			t.Fatal(`template context missing key "fields"`)
		}
		if fields, _ := v.([]any); len(fields) != 2 {
			t.Errorf("len(fields) = %d, want 2: %v", len(fields), fields)
		}
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_docstring_renders_correctly
func TestModelDetailDocstringRendersCorrectly(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := personDetail(t, env)
		summary := `<h2 class="subhead">Stores information about a person, related to ` +
			`<a class="reference external" href="/admindocs/models/myapp.company/">` +
			`myapp.Company</a>.</h2>`
		subheading := "<p><strong>Notes</strong></p>"
		body := `<p>Use <tt class="docutils literal">save_changes()</tt> when saving this object.</p>`
		modelBody := `<dl class="docutils"><dt><tt class="docutils literal">company</tt></dt>` +
			`<dd>Field storing <a class="reference external" href="/admindocs/models/myapp.company/">` +
			`myapp.Company</a> where the person works.</dd></dl>`
		djangotest.AssertContains(t, resp, "DESCRIPTION")
		djangotest.AssertContains(t, resp, summary, djangotest.HTML())
		djangotest.AssertContains(t, resp, subheading, djangotest.HTML())
		djangotest.AssertContains(t, resp, body, djangotest.HTML())
		djangotest.AssertContains(t, resp, modelBody, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_docstring_built_in_tag_links
func TestModelDetailDocstringBuiltInTagLinks(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		summary := "Links with different link text."
		body := `<p>This is a line with tag <a class="reference external" ` +
			`href="/admindocs/tags/#built_in-extends">extends</a>` + "\n" +
			`This is a line with model <a class="reference external" ` +
			`href="/admindocs/models/myapp.family/">Family</a>` + "\n" +
			`This is a line with view <a class="reference external" ` +
			`href="/admindocs/views/myapp.views.Index/">Index</a>` + "\n" +
			`This is a line with template <a class="reference external" ` +
			`href="/admindocs/templates/Index.html/">index template</a>` + "\n" +
			`This is a line with filter <a class="reference external" ` +
			`href="/admindocs/filters/#filtername">example filter</a></p>`
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-detail", "admin_docs", "family"))
		djangotest.AssertContains(t, resp, summary, djangotest.HTML())
		djangotest.AssertContains(t, resp, body, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_detail_title
func TestModelDetailTitle(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		djangotest.AssertContains(t, personDetail(t, env), "<h1>admin_docs.Person</h1>", djangotest.HTML())
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_app_not_found
func TestModelDetailAppNotFound(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-detail", "doesnotexist", "Person"))
		if got, _ := resp.Context("exception"); got != "App 'doesnotexist' not found" {
			t.Errorf("exception = %v, want %q", got, "App 'doesnotexist' not found")
		}
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_not_found
func TestModelDetailModelNotFound(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-detail", "admin_docs", "doesnotexist"))
		want := "Model 'doesnotexist' not found in app 'admin_docs'"
		if got, _ := resp.Context("exception"); got != want {
			t.Errorf("exception = %v, want %q", got, want)
		}
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelDetailView.test_model_permission_denied
func TestModelDetailPermissionDenied(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, docsURLs)
		personURL := env.reverse(t, "django-admindocs-models-detail", "admin_docs", "person")
		companyURL := env.reverse(t, "django-admindocs-models-detail", "admin_docs", "company")
		staff := createUser(t, db, "staff", true, false)
		env.client.ForceLogin(staff)
		// No access without permissions.
		djangotest.AssertStatus(t, env.client.Get(personURL), http.StatusForbidden)
		djangotest.AssertStatus(t, env.client.Get(companyURL), http.StatusForbidden)
		grantPerm(t, db, staff, "company", "view_company")
		grantPerm(t, db, staff, "person", "change_person")
		// View or change permission grants access.
		djangotest.AssertStatus(t, env.client.Get(personURL), http.StatusOK)
		djangotest.AssertStatus(t, env.client.Get(companyURL), http.StatusOK)
	})
}

// modelLinks are the links of the model index to the pages of the models of
// admin_docs.
var modelLinks = map[string]string{
	"Family":  `<a href="/admindocs/models/admin_docs.family/">Family</a>`,
	"Person":  `<a href="/admindocs/models/admin_docs.person/">Person</a>`,
	"Company": `<a href="/admindocs/models/admin_docs.company/">Company</a>`,
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelIndexView.test_model_index_superuser
func TestModelIndexSuperuser(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "django-admindocs-models-index"))
		for _, name := range []string{"Family", "Person", "Company"} {
			djangotest.AssertContains(t, resp, modelLinks[name], djangotest.HTML())
		}
	})
}

// Ported from Django: tests/admin_docs/test_views.py::TestModelIndexView.test_model_index_with_model_permission
func TestModelIndexWithModelPermission(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, docsURLs)
		staff := createUser(t, db, "staff", true, false)
		env.client.ForceLogin(staff)
		indexURL := env.reverse(t, "django-admindocs-models-index")
		resp := env.client.Get(indexURL)
		// Models are not listed without permissions.
		for _, name := range []string{"Family", "Person", "Company"} {
			djangotest.AssertNotContains(t, resp, modelLinks[name], djangotest.HTML())
		}
		grantPerm(t, db, staff, "company", "view_company")
		grantPerm(t, db, staff, "person", "change_person")
		resp = env.client.Get(indexURL)
		// View or change permission grants access.
		djangotest.AssertNotContains(t, resp, modelLinks["Family"], djangotest.HTML())
		djangotest.AssertContains(t, resp, modelLinks["Person"], djangotest.HTML())
		djangotest.AssertContains(t, resp, modelLinks["Company"], djangotest.HTML())
	})
}

// CustomField is the CustomField of Django's tests/admin_docs/test_views.py:
// a custom value type with a description.
type CustomField string

// Scan reads the value from its column.
func (c *CustomField) Scan(src any) error {
	s, _ := src.(string)
	*c = CustomField(s)
	return nil
}

// Value returns the value for its column.
func (c CustomField) Value() (driver.Value, error) { return string(c), nil }

// Description describes the field, Django's Field.description.
func (CustomField) Description() string { return "A custom field type" }

// DescriptionLackingField is the DescriptionLackingField of Django's
// tests/admin_docs/test_views.py: a custom value type without a
// description.
type DescriptionLackingField string

// Scan reads the value from its column.
func (d *DescriptionLackingField) Scan(src any) error {
	s, _ := src.(string)
	*d = DescriptionLackingField(s)
	return nil
}

// Value returns the value for its column.
func (d DescriptionLackingField) Value() (driver.Value, error) { return string(d), nil }

// customFieldsModel has a field of each custom value type.
type customFieldsModel struct {
	ID      int64
	Custom  CustomField
	Lacking DescriptionLackingField
}

// No Go counterpart: tests/admin_docs/test_views.py::TestFieldType.test_field_name: ReadableFieldDataType takes an *orm.Field, so the compiler rejects a string.

// Ported from Django: tests/admin_docs/test_views.py::TestFieldType.test_builtin_fields
func TestFieldTypeBuiltinFields(t *testing.T) {
	if got, want := admindocs.ReadableFieldDataType(&orm.Field{Kind: orm.KindBool}), "Boolean (Either True or False)"; got != want {
		t.Errorf("ReadableFieldDataType(bool) = %q, want %q", got, want)
	}
}

// Ported from Django: tests/admin_docs/test_views.py::TestFieldType.test_char_fields
// Go: a MaxLength of 0 is Django's max_length=None (the tag max_length=none).
func TestFieldTypeCharFields(t *testing.T) {
	if got, want := admindocs.ReadableFieldDataType(&orm.Field{Kind: orm.KindChar, MaxLength: 255}), "String (up to 255)"; got != want {
		t.Errorf("ReadableFieldDataType(char 255) = %q, want %q", got, want)
	}
	if got, want := admindocs.ReadableFieldDataType(&orm.Field{Kind: orm.KindChar}), "String (unlimited)"; got != want {
		t.Errorf("ReadableFieldDataType(char) = %q, want %q", got, want)
	}
}

// Ported from Django: tests/admin_docs/test_views.py::TestFieldType.test_custom_fields
// Go: a custom field is a field of a custom value type, which describes
// itself with a Description method.
func TestFieldTypeCustomFields(t *testing.T) {
	m, err := orm.NewRegistry().Register(&customFieldsModel{})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	tests := []struct{ attr, want string }{
		{"custom", "A custom field type"},
		{"lacking", "Field of type: DescriptionLackingField"},
	}
	for _, tt := range tests {
		f, ok := m.FieldByAttr(tt.attr)
		if !ok {
			t.Fatalf("no field %q", tt.attr)
		}
		if got := admindocs.ReadableFieldDataType(f); got != tt.want {
			t.Errorf("ReadableFieldDataType(%s) = %q, want %q", tt.attr, got, tt.want)
		}
	}
}

// Ported from Django: tests/admin_docs/test_views.py::AdminDocViewFunctionsTests.test_simplify_regex
func TestSimplifyRegex(t *testing.T) {
	tests := []struct{ pattern, output string }{
		// Named and unnamed groups.
		{`^(?P<a>\w+)/b/(?P<c>\w+)/$`, `/<a>/b/<c>/`},
		{`^(?P<a>\w+)/b/(?P<c>\w+)$`, `/<a>/b/<c>`},
		{`^(?P<a>\w+)/b/(?P<c>\w+)`, `/<a>/b/<c>`},
		{`^(?P<a>\w+)/b/(\w+)$`, `/<a>/b/<var>`},
		{`^(?P<a>\w+)/b/(\w+)`, `/<a>/b/<var>`},
		{`^(?P<a>\w+)/b/((x|y)\w+)$`, `/<a>/b/<var>`},
		{`^(?P<a>\w+)/b/((x|y)\w+)`, `/<a>/b/<var>`},
		{`^(?P<a>(x|y))/b/(?P<c>\w+)$`, `/<a>/b/<c>`},
		{`^(?P<a>(x|y))/b/(?P<c>\w+)`, `/<a>/b/<c>`},
		{`^(?P<a>(x|y))/b/(?P<c>\w+)ab`, `/<a>/b/<c>ab`},
		{`^(?P<a>(x|y)(\(|\)))/b/(?P<c>\w+)ab`, `/<a>/b/<c>ab`},
		// Non-capturing groups.
		{`^a(?:\w+)b`, `/ab`},
		{`^a(?:(x|y))`, `/a`},
		{`^(?:\w+(?:\w+))a`, `/a`},
		{`^a(?:\w+)/b(?:\w+)`, `/a/b`},
		{`(?P<a>\w+)/b/(?:\w+)c(?:\w+)`, `/<a>/b/c`},
		{`(?P<a>\w+)/b/(\w+)/(?:\w+)c(?:\w+)`, `/<a>/b/<var>/c`},
		// Single and repeated metacharacters.
		{`^a`, `/a`},
		{`^^a`, `/a`},
		{`^^^a`, `/a`},
		{`a$`, `/a`},
		{`a$$`, `/a`},
		{`a$$$`, `/a`},
		{`a?`, `/a`},
		{`a??`, `/a`},
		{`a???`, `/a`},
		{`a*`, `/a`},
		{`a**`, `/a`},
		{`a***`, `/a`},
		{`a+`, `/a`},
		{`a++`, `/a`},
		{`a+++`, `/a`},
		{`\Aa`, `/a`},
		{`\A\Aa`, `/a`},
		{`\A\A\Aa`, `/a`},
		{`a\Z`, `/a`},
		{`a\Z\Z`, `/a`},
		{`a\Z\Z\Z`, `/a`},
		{`\ba`, `/a`},
		{`\b\ba`, `/a`},
		{`\b\b\ba`, `/a`},
		{`a\B`, `/a`},
		{`a\B\B`, `/a`},
		{`a\B\B\B`, `/a`},
		// Multiple mixed metacharacters.
		{`^a/?$`, `/a/`},
		{`\Aa\Z`, `/a`},
		{`\ba\B`, `/a`},
		// Escaped single metacharacters.
		{`\^a`, `/^a`},
		{`\\^a`, `/\\a`},
		{`\\\^a`, `/\\^a`},
		{`\\\\^a`, `/\\\\a`},
		{`\\\\\^a`, `/\\\\^a`},
		{`a\$`, `/a$`},
		{`a\\$`, `/a\\`},
		{`a\\\$`, `/a\\$`},
		{`a\\\\$`, `/a\\\\`},
		{`a\\\\\$`, `/a\\\\$`},
		{`a\?`, `/a?`},
		{`a\\?`, `/a\\`},
		{`a\\\?`, `/a\\?`},
		{`a\\\\?`, `/a\\\\`},
		{`a\\\\\?`, `/a\\\\?`},
		{`a\*`, `/a*`},
		{`a\\*`, `/a\\`},
		{`a\\\*`, `/a\\*`},
		{`a\\\\*`, `/a\\\\`},
		{`a\\\\\*`, `/a\\\\*`},
		{`a\+`, `/a+`},
		{`a\\+`, `/a\\`},
		{`a\\\+`, `/a\\+`},
		{`a\\\\+`, `/a\\\\`},
		{`a\\\\\+`, `/a\\\\+`},
		{`\\Aa`, `/\Aa`},
		{`\\\Aa`, `/\\a`},
		{`\\\\Aa`, `/\\\Aa`},
		{`\\\\\Aa`, `/\\\\a`},
		{`\\\\\\Aa`, `/\\\\\Aa`},
		{`a\\Z`, `/a\Z`},
		{`a\\\Z`, `/a\\`},
		{`a\\\\Z`, `/a\\\Z`},
		{`a\\\\\Z`, `/a\\\\`},
		{`a\\\\\\Z`, `/a\\\\\Z`},
		// Escaped mixed metacharacters.
		{`^a\?$`, `/a?`},
		{`^a\\?$`, `/a\\`},
		{`^a\\\?$`, `/a\\?`},
		{`^a\\\\?$`, `/a\\\\`},
		{`^a\\\\\?$`, `/a\\\\?`},
		// Adjacent escaped metacharacters.
		{`^a\?\$`, `/a?$`},
		{`^a\\?\\$`, `/a\\\\`},
		{`^a\\\?\\\$`, `/a\\?\\$`},
		{`^a\\\\?\\\\$`, `/a\\\\\\\\`},
		{`^a\\\\\?\\\\\$`, `/a\\\\?\\\\$`},
		// Complex examples with metacharacters and (un)named groups.
		{`^\b(?P<slug>\w+)\B/(\w+)?`, `/<slug>/<var>`},
		{`^\A(?P<slug>\w+)\Z`, `/<slug>`},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			if got := admindocs.SimplifyRegex(tt.pattern); got != tt.output {
				t.Errorf("SimplifyRegex(%q) = %q, want %q", tt.pattern, got, tt.output)
			}
		})
	}
}

// No Django test exists: the admin's pages link to the documentation for
// active staff when the pages are mounted.
func TestAdminBaseLinksToDocumentation(t *testing.T) {
	withSuperuser(t, func(t *testing.T, env *docsEnv) {
		resp := env.client.Get(env.reverse(t, "admin:index"))
		djangotest.AssertContains(t, resp, `<a href="/admindocs/">Documentation</a>`, djangotest.HTML())
	})
}

// No Django test exists: App mounts the pages under its Prefix with the
// admin site that RegisterAdmin hands it.
func TestAppMountsPages(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		app := &admindocs.App{Prefix: "docs/"}
		env := newDocsEnv(t, db, func(site *admin.AdminSite) []urls.Route {
			app.RegisterAdmin(site)
			return append(site.Routes(), app.URLs()...)
		})
		resp := env.client.Get("/docs/")
		djangotest.AssertStatus(t, resp, http.StatusFound)
		env.client.ForceLogin(env.superuser)
		resp = env.client.Get("/docs/")
		djangotest.AssertContains(t, resp, "<h1>Documentation</h1>", djangotest.HTML())
	})
}
