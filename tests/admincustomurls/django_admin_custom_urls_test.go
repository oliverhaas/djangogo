package admincustomurls_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// env is the site of tests/admin_custom_urls/urls.py with a client logged in
// as the superuser of AdminCustomUrlsTest.setUpTestData.
type env struct {
	db     *orm.DB
	router *urls.Router
	client *djangotest.Client
}

// reverse reverses name with args under the test's URL configuration.
func (e *env) reverse(t *testing.T, name string, args ...any) string {
	t.Helper()
	u, err := e.router.Reverse(name, args...)
	if err != nil {
		t.Fatalf("Reverse(%q): %v", name, err)
	}
	return u
}

// actionAdmin is Django's ActionAdmin: it moves the add page of Action to
// "!add/", ahead of the default routes, and drops the default add route.
//
// Go: the handler of a default route is already wrapped by the admin view of
// the site, so the add page needs no wrapper of its own.
func actionAdmin() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListDisplay: []string{"name", "description"},
		GetURLs: func(_ *admin.AdminSite, defaults []urls.Route) []urls.Route {
			const viewName = "admin_custom_urls_action_add"
			var routes []urls.Route
			var add urls.Route
			for _, r := range defaults {
				if r.Name == viewName {
					add = r
					continue
				}
				routes = append(routes, r)
			}
			return append([]urls.Route{urls.RePath(`^!add/$`, add.Handler, viewName)}, routes...)
		},
	}
}

// newEnv builds the admin site "admin_custom_urls" of
// tests/admin_custom_urls/models.py under "admin/", creates the Action rows
// and the superuser of setUpTestData and logs the superuser in, as setUp
// does.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	e := &env{db: djangotest.NewDB(t, auth.App{}, contenttypes.App{}, admin.App{},
		djangotest.App("admin_custom_urls", &Action{}, &Person{}, &Car{}))}
	site, err := admin.NewAdminSite(e.db)
	if err != nil {
		t.Fatal(err)
	}
	site.Name = "admin_custom_urls"
	redirectTo := func(name string) func(w http.ResponseWriter, r *http.Request, obj any) {
		return func(w http.ResponseWriter, r *http.Request, obj any) {
			http.Redirect(w, r, e.reverse(t, name, obj.(*Person).ID), http.StatusFound)
		}
	}
	admin.Register[Action](site, actionAdmin())
	// PersonAdmin.
	admin.Register[Person](site, admin.ModelAdmin{
		ResponsePostSaveAdd:    redirectTo("admin:admin_custom_urls_person_history"),
		ResponsePostSaveChange: redirectTo("admin:admin_custom_urls_person_delete"),
	})
	// CarAdmin.
	admin.Register[Car](site, admin.ModelAdmin{
		PostURLContinue: func(_ *http.Request, obj any) string {
			return e.reverse(t, "admin:admin_custom_urls_car_history", obj.(*Car).ID)
		},
	})
	e.router = urls.NewRouter(site.Routes()...)

	for _, a := range []Action{
		{Name: "delete", Description: "Remove things."},
		{Name: "rename", Description: "Gives things other names."},
		{Name: "add", Description: "Add things."},
		{Name: "path/to/file/", Description: "An action with '/' in its name."},
		{Name: "path/to/html/document.html", Description: "An action with a name similar to a HTML doc path."},
		{
			Name:        "javascript:alert('Hello world');\">Click here</a>",
			Description: "An action with a name suspected of being a XSS attempt",
		},
	} {
		if err := orm.Query[Action](e.db).Create(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}
	superuser, err := auth.CreateSuperuser(ctx, e.db, "super", "super@example.com", "secret")
	if err != nil {
		t.Fatal(err)
	}

	store := sessions.NewSignedCookieStore([]byte("admin-custom-urls-secret"))
	var h http.Handler = e.router
	h = messages.Middleware(h)
	h = auth.Middleware(e.db)(h)
	h = csrf.Middleware(h)
	h = sessions.Middleware(store, djangotest.DefaultSessionCookie)(h)
	e.client = djangotest.NewClient(t, h,
		djangotest.WithDB(e.db),
		djangotest.WithSessions(store, djangotest.DefaultSessionCookie),
		djangotest.WithMessages(),
	)
	e.client.ForceLogin(superuser)
	return e
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_basic_add_GET
func TestAdminCustomURLsBasicAddGET(t *testing.T) {
	e := newEnv(t)
	addURL := e.reverse(t, "admin_custom_urls:admin_custom_urls_action_add")
	if !strings.HasSuffix(addURL, "/!add/") {
		t.Errorf("add URL = %q, want a suffix /!add/", addURL)
	}
	djangotest.AssertStatus(t, e.client.Get(addURL), http.StatusOK)
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_add_with_GET_args
func TestAdminCustomURLsAddWithGETArgs(t *testing.T) {
	e := newEnv(t)
	resp := e.client.Get(e.reverse(t, "admin_custom_urls:admin_custom_urls_action_add"),
		djangotest.Query(url.Values{"name": {"My Action"}}))
	djangotest.AssertContains(t, resp, `value="My Action"`)
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_basic_add_POST
func TestAdminCustomURLsBasicAddPOST(t *testing.T) {
	e := newEnv(t)
	resp := e.client.Post(e.reverse(t, "admin_custom_urls:admin_custom_urls_action_add"), url.Values{
		"_popup":      {"1"},
		"name":        {"Action added through a popup"},
		"description": {"Description of added action"},
	})
	djangotest.AssertContains(t, resp, "Action added through a popup")
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_admin_URLs_no_clash
func TestAdminCustomURLsNoClash(t *testing.T) {
	e := newEnv(t)
	// The change page of the object with the key "add", not the add page.
	resp := e.client.Get(e.reverse(t, "admin_custom_urls:admin_custom_urls_action_change", admin.Quote("add")))
	djangotest.AssertContains(t, resp, "Change action")

	// The change page of the object with a key that looks like a path.
	resp = e.client.Get(e.reverse(t, "admin_custom_urls:admin_custom_urls_action_change",
		admin.Quote("path/to/html/document.html")))
	djangotest.AssertContains(t, resp, "Change action")
	djangotest.AssertContains(t, resp, `value="path/to/html/document.html"`)
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_post_save_add_redirect
func TestAdminCustomURLsPostSaveAddRedirect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	persons := orm.Query[Person](e.db)
	n, err := persons.Count(ctx)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, n, int64(0))
	resp := e.client.Post(e.reverse(t, "admin_custom_urls:admin_custom_urls_person_add"),
		url.Values{"name": {"John Doe"}})
	all, err := persons.All(ctx)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, len(all), 1)
	djangotest.AssertRedirects(t, resp,
		e.reverse(t, "admin_custom_urls:admin_custom_urls_person_history", all[0].ID))
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_post_save_change_redirect
func TestAdminCustomURLsPostSaveChangeRedirect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	person := &Person{Name: "John Doe"}
	if err := orm.Query[Person](e.db).Create(ctx, person); err != nil {
		t.Fatal(err)
	}
	resp := e.client.Post(e.reverse(t, "admin_custom_urls:admin_custom_urls_person_change", person.ID),
		url.Values{"name": {"Jack Doe"}})
	djangotest.AssertRedirects(t, resp,
		e.reverse(t, "admin_custom_urls:admin_custom_urls_person_delete", person.ID))
}

// Ported from Django: tests/admin_custom_urls/tests.py::AdminCustomUrlsTest.test_post_url_continue
func TestAdminCustomURLsPostURLContinue(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	resp := e.client.Post(e.reverse(t, "admin_custom_urls:admin_custom_urls_car_add"),
		url.Values{"name": {"SuperFast"}, "_continue": {"1"}})
	cars, err := orm.Query[Car](e.db).All(ctx)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, len(cars), 1)
	djangotest.AssertRedirects(t, resp,
		e.reverse(t, "admin_custom_urls:admin_custom_urls_car_history", cars[0].ID))
}
