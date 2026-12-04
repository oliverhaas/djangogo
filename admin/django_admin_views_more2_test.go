package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/messages"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// MVArticle stands in for the section foreign key of
// tests/admin_views/models.py::Article, which the shared Article of the
// package does not have.
type MVArticle struct {
	ID      int64
	Title   string          `orm:"max_length=100"`
	Section orm.FK[Section] `orm:"null;on_delete=cascade"`
}

// Meta names the model "article", as Django's Article.
func (MVArticle) Meta() orm.Meta {
	return orm.Meta{VerboseName: "article", VerboseNamePlural: "articles"}
}

// UnchangeableObject stands in for
// tests/admin_views/models.py::UnchangeableObject.
type UnchangeableObject struct {
	ID int64
}

// Report stands in for tests/admin_views/models.py::Report.
type Report struct {
	ID    int64
	Title string `orm:"max_length=100"`
}

// String returns the title.
func (r Report) String() string { return r.Title }

// ReadOnlyPizza stands in for tests/admin_views/models.py::ReadOnlyPizza
// without its toppings.
type ReadOnlyPizza struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// DefaultPermissions is empty, as Django's
// ReadOnlyPizza.Meta.default_permissions.
func (ReadOnlyPizza) DefaultPermissions() []string { return []string{} }

// moreViews2Models adds the models of this file to the admin_views app.
func moreViews2Models() []any {
	return append(adminViewsModels(),
		djangotest.App("admin_views",
			&MVArticle{}, &UnchangeableObject{}, &Report{}, &ReadOnlyPizza{}, &Color{}, &Thing{},
		),
	)
}

// registerMoreViews2Admins registers the admins of the tests of this file in
// the shape of tests/admin_views/admin.py.
func registerMoreViews2Admins(db *orm.DB) func(site *admin.AdminSite) {
	return func(site *admin.AdminSite) {
		registerBasicAdminModels(db)(site)
		admin.Register[MVArticle](site, admin.ModelAdmin{})
		admin.Register[Thing](site, admin.ModelAdmin{
			ListFilter: []any{"color", "color__warm", "color__value", "pub_date"},
		})
		// UnchangeableObjectAdmin
		admin.Register[UnchangeableObject](site, admin.ModelAdmin{
			GetURLs: func(_ *admin.AdminSite, defaults []urls.Route) []urls.Route {
				var out []urls.Route
				for _, r := range defaults {
					if r.Name != "" && !strings.HasSuffix(r.Name, "_change") {
						out = append(out, r)
					}
				}
				return out
			},
		})
		// ReportAdmin
		admin.Register[Report](site, admin.ModelAdmin{
			GetURLs: func(*admin.AdminSite, []urls.Route) []urls.Route {
				return []urls.Route{urls.Path("extra/", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "cable_extra")}
			},
		})
		// ReadOnlyPizzaAdmin
		admin.Register[ReadOnlyPizza](site, admin.ModelAdmin{
			ReadonlyFields:      []string{"name"},
			HasAddPermission:    func(*http.Request) bool { return false },
			HasChangePermission: func(*http.Request, any) bool { return true },
			HasDeletePermission: func(*http.Request, any) bool { return true },
		})
	}
}

// moreViews2Env registers the admins of this file and logs in a superuser.
func moreViews2Env(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t, db, registerMoreViews2Admins(db))
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	return env
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_basic_inheritance_GET_string_PK
func TestBasicInheritanceGETStringPK(t *testing.T) {
	djangotest.EachDB(t, deletedObjectsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerDeletedObjectsModels)
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_supervillain_change", "abc"), djangotest.Follow())
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:index"))
		djangotest.AssertMessages(t, resp, []messages.Message{
			{Level: messages.LevelWarning, Message: "super villain with ID “abc” doesn’t exist. Perhaps it was deleted?"}, //nolint:revive,staticcheck // The texts are Django's messages.
		})
	})
}

// Go: the inline of Section is SectionedPost, as in saveAsSectionEnv,
// because the shared Article has no section key.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_basic_add_POST
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_basic_edit_POST
func TestBasicAddEditPOST(t *testing.T) {
	models := append(adminViewsModels(), djangotest.App("blog", &SectionedPost{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		env, s1, inlinePostData := saveAsSectionEnv(t, db)

		t.Run("test_basic_add_POST", func(t *testing.T) {
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_section_add"), url.Values{
				"name":                            {"Another Section"},
				"sectionedpost_set-TOTAL_FORMS":   {"3"},
				"sectionedpost_set-INITIAL_FORMS": {"0"},
				"sectionedpost_set-MAX_NUM_FORMS": {"0"},
			})
			djangotest.AssertStatus(t, resp, http.StatusFound)
		})

		t.Run("test_basic_edit_POST", func(t *testing.T) {
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_section_change", s1.ID), inlinePostData)
			djangotest.AssertStatus(t, resp, http.StatusFound)
		})
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_incorrect_lookup_parameters
func TestIncorrectLookupParameters(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := moreViews2Env(t, db)
		changelistURL := mustReverse(t, env.router, "admin:admin_views_thing_changelist")
		for _, query := range []url.Values{
			{"notarealfield": {"5"}},
			// Spanning relationships through a nonexistent related object
			// (Refs #16716)
			{"notarealfield__whatever": {"5"}},
			{"color__id__exact": {"StringNotInteger!"}},
			// Regression test for #18530
			{"pub_date__gte": {"foo"}},
		} {
			resp := env.client.Get(changelistURL, djangotest.Query(query))
			djangotest.AssertRedirects(t, resp, changelistURL+"?e=1", djangotest.FetchRedirectResponse(false))
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_isnull_lookups
func TestIsnullLookups(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := moreViews2Env(t, db)
		s1 := mustCreate(t, db, &Section{Name: "Test section"})
		for _, title := range []string{"Article 1", "Article 2", "Article 3"} {
			a := &MVArticle{Title: title}
			a.Section.SetPK(s1.ID)
			mustCreate(t, db, a)
		}
		mustCreate(t, db, &MVArticle{Title: "I Could Go Anywhere"})

		changelistURL := mustReverse(t, env.router, "admin:admin_views_mvarticle_changelist")
		resp := env.client.Get(changelistURL)
		djangotest.AssertContains(t, resp, "4 articles")
		for _, tc := range []struct{ value, want string }{
			{"false", "3 articles"},
			{"0", "3 articles"},
			{"true", "1 article"},
			{"1", "1 article"},
		} {
			resp := env.client.Get(changelistURL, djangotest.Query(url.Values{"section__isnull": {tc.value}}))
			djangotest.AssertContains(t, resp, tc.want)
		}
	})
}

// Go: the Post of Django is the ROPost of the ReadonlyTest ports, whose
// admin lists the nullable public flag as well.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_list_null_boolean_display
func TestChangeListNullBooleanDisplay(t *testing.T) {
	djangotest.EachDB(t, readonlyModels(), func(t *testing.T, db *orm.DB) {
		env, _ := readonlyEnv(t, db, "admin")
		mustCreate(t, db, &ROPost{})
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_ropost_changelist"))
		djangotest.AssertContains(t, resp, "icon-unknown.svg")
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_jsi18n_with_context
func TestJSI18nWithContext(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "admin-extra-context"
			site.ExtraContext = func(*http.Request, string) map[string]any {
				return map[string]any{"extra": "context"}
			}
			registerBasicAdminModels(db)(site)
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		resp := env.client.Get(mustReverse(t, env.router, "admin-extra-context:jsi18n"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// Go: the get_app_list override of Django's customadmin.Admin2 is
// AdminSite.AppList.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_app_index_context_reordered
func TestAppIndexContextReordered(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "admin2"
			site.AppList = func(_ *http.Request, appList []map[string]any) []map[string]any {
				// Reverse order of apps and models.
				slices.Reverse(appList)
				for _, app := range appList {
					models := app["models"].([]map[string]any)
					sort.SliceStable(models, func(i, j int) bool {
						return models[i]["name"].(string) > models[j]["name"].(string)
					})
				}
				return appList
			}
			registerBasicAdminModels(db)(site)
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))

		resp := env.client.Get(mustReverse(t, env.router, "admin2:app_list", "admin_views"))
		djangotest.AssertContains(t, resp, "<title>Admin_Views administration | Django site admin</title>")
		// Models are in reverse order.
		appList, ok := ctxVal(t, resp, "app_list").([]map[string]any)
		if !ok || len(appList) == 0 {
			t.Fatalf("app_list = %#v, want a non-empty list", ctxVal(t, resp, "app_list"))
		}
		var names []string
		for _, m := range appList[0]["models"].([]map[string]any) {
			names = append(names, m["name"].(string))
		}
		want := slices.Clone(names)
		sort.Sort(sort.Reverse(sort.StringSlice(want)))
		djangotest.AssertEqual(t, names, want)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_changelist_with_no_change_url
func TestChangelistWithNoChangeURL(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := moreViews2Env(t, db)
		o := mustCreate(t, db, &UnchangeableObject{})
		m, ok := db.Registry().ModelOf(o)
		if !ok {
			t.Fatalf("model of %T is not registered", o)
		}
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_unchangeableobject_changelist"))
		// Check the format of the shown object -- shouldn't contain a change
		// link
		djangotest.AssertContains(t, resp, `<th class="field-__str__">`+orm.Label(m, o)+`</th>`, djangotest.HTML())
	})
}

// Go: the port also opens the index as the superuser, whose index lists
// Report without its standard URLs.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewsNoUrlTest.test_no_standard_modeladmin_urls
func TestNoStandardModelAdminURLs(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerMoreViews2Admins(db))
		changeUser := createTestUser(t, db, "changeuser", "secret", true, false)
		grantPerm(t, db, changeUser, "admin_views", "change_article")
		super := createTestUser(t, db, "super", "secret", true, true)
		for _, u := range []*auth.User{changeUser, super} {
			env.client.ForceLogin(u)
			r := env.client.Get(mustReverse(t, env.router, "admin:index"))
			// we shouldn't get a 500 error caused by a NoReverseMatch
			djangotest.AssertStatus(t, r, http.StatusOK)
			env.client.Post(mustReverse(t, env.router, "admin:logout"), url.Values{})
		}
	})
}

// Go: ReadOnlyPizza is a plain model without the toppings of Django's Pizza,
// and the user holds no permission, where Django's adduser holds
// add_article, which the view does not look at.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_delete_view_with_no_default_permissions
func TestDeleteViewWithNoDefaultPermissions(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerMoreViews2Admins(db))
		pizza := mustCreate(t, db, &ReadOnlyPizza{Name: "Double Cheese"})
		deleteURL := mustReverse(t, env.router, "admin:admin_views_readonlypizza_delete", pizza.ID)
		env.client.ForceLogin(createTestUser(t, db, "adduser", "secret", true, false))

		resp := env.client.Get(deleteURL)
		djangotest.AssertContains(t, resp, "admin_views/readonlypizza/"+strconv.FormatInt(pizza.ID, 10)+"/")
		djangotest.AssertContains(t, resp, "<h2>Summary</h2>")
		djangotest.AssertContains(t, resp, "<li>Read only pizzas: 1</li>")
		post := env.client.Post(deleteURL, url.Values{"post": {"yes"}})
		djangotest.AssertRedirects(t, post, mustReverse(t, env.router, "admin:admin_views_readonlypizza_changelist"))
		count, err := orm.Query[ReadOnlyPizza](db).Count(context.Background())
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		djangotest.AssertEqual(t, count, int64(0))
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_shortcut_view_only_available_to_staff
func TestShortcutViewOnlyAvailableToStaff(t *testing.T) {
	djangotest.EachDB(t, stringPKModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[ModelWithStringPrimaryKey](site, admin.ModelAdmin{})
		})
		obj := mustCreate(t, db, &ModelWithStringPrimaryKey{StringPK: "foo"})
		shortcutURL := mustReverse(t, env.router, "admin:view_on_site", contentTypeID(t, db, obj), obj.StringPK)

		// Not logged in: we should see the login page.
		resp := env.client.Get(shortcutURL, djangotest.Follow())
		djangotest.AssertTemplateUsed(t, resp, "admin/login.html")

		// Logged in? Redirect.
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		resp = env.client.Get(shortcutURL)
		// Can't use AssertRedirects() because the target is absolute.
		djangotest.AssertStatus(t, resp, http.StatusFound)
		// Domain may depend on contrib.sites tests also run
		if !regexp.MustCompile(`http://(testserver|example.com)/dummy/foo/`).MatchString(resp.URL()) {
			t.Errorf("redirect URL = %q, want http://(testserver|example.com)/dummy/foo/", resp.URL())
		}
	})
}

// Go: Django's views.secure_view and secure_view2 are handlers behind
// auth.StaffRequired. StaffRequired takes the login URL itself, where
// Django's staff_member_required resolves "admin:login".
//
// Ported from Django: tests/admin_views/tests.py::SecureViewTests.test_secure_view_shows_login_if_not_logged_in
// Ported from Django: tests/admin_views/tests.py::SecureViewTests.test_staff_member_required_decorator_works_with_argument
func TestSecureView(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		const loginURL = "/test_admin/admin/login/"
		ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Prefix = "/test_admin/admin"
			registerBasicAdminModels(db)(site)
		},
			urls.Path("test_admin/admin/secure-view/", auth.StaffRequired(auth.WithLoginURL(loginURL))(ok), "secure_view"),
			urls.Path("test_admin/admin/secure-view2/",
				auth.StaffRequired(auth.WithLoginURL(loginURL), auth.WithRedirectFieldName("myfield"))(ok), "secure_view2"),
		)
		djangotest.AssertEqual(t, mustReverse(t, env.router, "admin:login"), loginURL)

		t.Run("test_secure_view_shows_login_if_not_logged_in", func(t *testing.T) {
			secureURL := mustReverse(t, env.router, "secure_view")
			resp := env.client.Get(secureURL)
			djangotest.AssertRedirects(t, resp, loginURL+"?next="+secureURL)
			resp = env.client.Get(secureURL, djangotest.Follow())
			djangotest.AssertTemplateUsed(t, resp, "admin/login.html")
			djangotest.AssertEqual(t, ctxVal(t, resp, "next"), any(secureURL))
		})

		t.Run("test_staff_member_required_decorator_works_with_argument", func(t *testing.T) {
			secureURL := "/test_admin/admin/secure-view2/"
			resp := env.client.Get(secureURL)
			djangotest.AssertRedirects(t, resp, loginURL+"?myfield="+secureURL)
		})
	})
}

// Ported from Django: tests/admin_views/test_actions.py::AdminActionsTest.test_model_admin_default_delete_action_no_change_url
func TestDefaultDeleteActionNoChangeURL(t *testing.T) {
	djangotest.EachDB(t, moreViews2Models(), func(t *testing.T, db *orm.DB) {
		env := moreViews2Env(t, db)
		obj := mustCreate(t, db, &UnchangeableObject{})
		m, ok := db.Registry().ModelOf(obj)
		if !ok {
			t.Fatalf("model of %T is not registered", obj)
		}
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_unchangeableobject_changelist"), url.Values{
			admin.ActionCheckboxName: {strconv.FormatInt(obj.ID, 10)},
			"action":                 {"delete_selected"},
			"index":                  {"0"},
		})
		// No 500 caused by NoReverseMatch. The page doesn't display a link to
		// the nonexistent change page.
		djangotest.AssertContains(t, resp, "<li>Unchangeable object: "+orm.Label(m, obj)+"</li>",
			djangotest.Count(1), djangotest.HTML())
	})
}

// Ported from Django: tests/admin_views/test_actions.py::AdminActionsTest.test_custom_function_mail_action
func TestCustomFunctionMailAction(t *testing.T) {
	djangotest.EachDB(t, adminActionModels(), func(t *testing.T, db *orm.DB) {
		djangotest.LocmemMail(t)
		s1 := mustCreate(t, db, &ActSubscriber{Name: "John Doe", Email: "john@example.org"})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[ActSubscriber](site, admin.ModelAdmin{Actions: []admin.Action{{
				Name:        "external_mail",
				Description: "External mail (Another awesome action)",
				Handler: func(http.ResponseWriter, *http.Request, *admin.ActionContext) (bool, error) {
					_, err := mail.SendMail(
						"Greetings from a function action",
						"This is the test email from a function action",
						"from@example.com",
						[]string{"to@example.com"},
					)
					return false, err
				},
			}}})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		env.client.Post(mustReverse(t, env.router, "admin:admin_views_actsubscriber_changelist"), url.Values{
			admin.ActionCheckboxName: {strconv.FormatInt(s1.ID, 10)},
			"action":                 {"external_mail"},
			"index":                  {"0"},
		})
		outbox := mail.Outbox()
		djangotest.AssertEqual(t, len(outbox), 1)
		if len(outbox) == 1 {
			djangotest.AssertEqual(t, outbox[0].Subject, "Greetings from a function action")
		}
	})
}

// Go: Django's CustomPwdTemplateUserAdmin names its template in a list; the
// Go UserAdmin renders the default template, so the port checks the page of
// a second site.
//
// Ported from Django: tests/admin_views/tests.py::CustomModelAdminTest.test_pwd_change_custom_template
func TestPwdChangeCustomTemplate(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "admin4"
			admin.Register[auth.User](site, admin.UserAdmin(db))
		})
		su := createTestUser(t, db, "super", "secret", true, true)
		env.client.ForceLogin(su)
		resp := env.client.Get(mustReverse(t, env.router, "admin4:auth_user_password_change", su.ID))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_i18n_language_non_english_default: i18n
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_i18n_language_non_english_fallback: i18n
// No Go counterpart: tests/admin_views/tests.py::ReadonlyTest.test_label_suffix_translated: i18n
// No Go counterpart: tests/admin_views/test_actions.py::AdminActionsTest.test_non_localized_pk: l10n (USE_THOUSAND_SEPARATOR)
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_resolve_admin_views: checks the Python attributes of resolved view functions
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_allows_attributeerror_to_bubble_up: a Python AttributeError raised by a model property
// No Go counterpart: tests/admin_views/test_templatetags.py::AdminTemplateTagsTest.test_inclusion_admin_node_deferred_annotation: Python 3.14 deferred annotations
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_has_related_field_in_list_display_fk: calls a method of the ChangeList object in the context, which the Go context does not hold
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_has_related_field_in_list_display_o2o: calls a method of the ChangeList object in the context, which the Go context does not hold
// No Go counterpart: tests/admin_views/test_actions.py::AdminActionsTest.test_popup_template_escaping: Python json.dumps output rendered with render_to_string; the Go popup response builds its JSON itself
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::AdminSidebarTests.test_sidebar_aria_current_page_missing_without_request_context_processor: the Go template engine always adds the request processor
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::AdminSidebarTests.test_included_app_list_template_context_fully_set: assertNoLogs on the template variable resolution of DTL
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_add_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_add_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_change_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_change_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_delete_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
// TODO-PORT: tests/admin_views/test_multidb.py::MultiDatabaseTests.test_read_only_methods_delete_view: the admin views do not route their transaction and reads through the database routers (Django asserts atomic(using=db) with a mock)
//
// TODO-PORT: tests/admin_views/test_multidb.py::ViewOnSiteTests.test_contenttype_in_separate_db: the view_on_site shortcut reads the object through the content type database, not a router (needs a second database in djangotest.EachDB)
// TODO-PORT: tests/admin_views/test_actions.py::AdminActionsTest.test_model_without_action_still_has_jquery: the changelist context has no action_form key
// TODO-PORT: tests/admin_views/test_actions.py::AdminActionsTest.test_media_from_actions_form: ModelAdmin has no ActionForm with its own media
// TODO-PORT: tests/admin_views/test_autocomplete_view.py::AutocompleteJsonViewTests.test_serialize_result: the autocomplete view has no serialize_result hook
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_display_decorator_with_boolean_and_empty_value: no check rejects a DisplayColumn with both Boolean and EmptyValue (Django raises ValueError)
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_relation_spanning_filters: the ChapterXtra1 and Book/Promo/Chapter test models are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_named_group_field_choices_change_list: the Fabric test model with grouped choices is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_named_group_field_choices_filter: the Fabric test model with grouped choices is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_disallowed_filtering: the Album owner and Person/WorkHour lookups of the test are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_allowed_filtering_15103: the Inquisition leader lookups of the test are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewBasicTest.test_date_hierarchy_empty_queryset: the Answer2 proxy with a date_hierarchy across a relation is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminCustomTemplateTests.test_change_password_template_helptext_no_id: UserAdmin has no change_password_form option
// TODO-PORT: tests/admin_views/tests.py::AdminCustomTemplateTests.test_filter_with_custom_template: list filters have no template option
// TODO-PORT: tests/admin_views/tests.py::AdminViewFormUrlTest.test_change_form_URL_has_correct_value: change_view takes no form_url
// TODO-PORT: tests/admin_views/tests.py::CustomModelAdminTest.test_custom_admin_site_view: AdminSite has no get_urls hook for extra site views
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_add_view_with_view_only_inlines: not ported yet (inline permission counts with SectionedPost)
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_only_inlines: not ported yet (inline permission counts with SectionedPost)
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_only_last_inline: not ported yet (inline permission counts with SectionedPost)
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_and_add_inlines: not ported yet (inline permission counts with SectionedPost)
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_and_delete_inlines: not ported yet (inline permission counts with SectionedPost)
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_add_section_link: the article model with section and sub_section keys is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_change_section_link: the article model with section and sub_section keys is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_delete_section_link: the article model with section and sub_section keys is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_add: the UserProxy model and its split date_joined form data are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_view: the UserProxy model is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_change: the UserProxy model and its split date_joined form data are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_delete: the UserProxy model is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewDeletedObjectsTest.test_generic_relations_with_related_query_name: the generic relation test models (FunkyTag, Plot with tags) are not ported here
// TODO-PORT: tests/admin_views/tests.py::TestGenericRelations.test_generic_content_object_in_list_display: the generic relation test models (FunkyTag) are not ported here
// TODO-PORT: tests/admin_views/tests.py::AdminViewUnicodeTest.test_unicode_edit: the Book/Chapter/ChapterXtra1 unicode fixtures are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminViewUnicodeTest.test_unicode_delete: the Book/Chapter/ChapterXtra1 unicode fixtures are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_search_on_sibling_models: the Recommendation/Recommender search models are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_with_fk_to_field: the search fixtures of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_exact_matches: the search fixtures of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_beginning_matches: the search fixtures of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_pluggable_search: the PluggableSearchPerson admin with get_search_results is not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_reset_link: the search fixtures of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_no_total_count: the search fixtures and query counts of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminSearchTest.test_search_with_spaces: the search fixtures of AdminSearchTest are not ported
// TODO-PORT: tests/admin_views/tests.py::AdminInheritedInlinesTest.test_inline: the Persona/Account inheritance inline models are not ported
// TODO-PORT: tests/admin_views/tests.py::TestCustomChangeList.test_custom_changelist: ModelAdmin has no get_changelist hook for a ChangeList subclass
// TODO-PORT: tests/admin_views/tests.py::TestInlineNotEditable.test_GET_parent_add: the Parent/Child inline with a non-editable field is not ported
// TODO-PORT: tests/admin_views/tests.py::ReadonlyTest.test_user_password_change_limited_queryset: not ported yet (readonly User admin with a limited queryset)
// TODO-PORT: tests/admin_views/tests.py::ReadonlyTest.test_readonly_onetoone_backwards_ref: the Plot/PlotProxy one-to-one readonly models are not ported
// TODO-PORT: tests/admin_views/tests.py::ReadonlyTest.test_readonly_field_overrides: the FieldOverridePost model is not ported
// TODO-PORT: tests/admin_views/tests.py::UserAdminTest.test_user_permission_performance: counts the queries of the change page, which differ in the Go admin
// TODO-PORT: tests/admin_views/tests.py::GroupAdminTest.test_group_permission_performance: counts the queries of the change page, which differ in the Go admin
// TODO-PORT: tests/admin_views/tests.py::UserAdminTest.test_form_url_present_in_context: UserAdmin has no user_change_password method to override with a form_url
// TODO-PORT: tests/admin_views/tests.py::AdminDocsTest.test_tags: the admindocs tags page assertions are not ported here
// TODO-PORT: tests/admin_views/tests.py::AdminDocsTest.test_filters: the admindocs filters page assertions are not ported here
// TODO-PORT: tests/admin_views/tests.py::AdminDocsTest.test_index_headers: the admindocs index page assertions are not ported here
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_render_views_no_subtitle: assertNoLogs on DTL variable resolution; the Go engine logs no missing variables
// No Go counterpart: tests/admin_views/tests.py::AdminViewBasicTest.test_render_delete_selected_confirmation_no_subtitle: assertNoLogs on DTL variable resolution; the Go engine logs no missing variables

// Browser tests: Go has no Selenium runner.
//
// No Go counterpart: tests/admin_views/test_autocomplete_view.py::SeleniumTests.test_select: Selenium
// No Go counterpart: tests/admin_views/test_autocomplete_view.py::SeleniumTests.test_select_multiple: Selenium
// No Go counterpart: tests/admin_views/test_autocomplete_view.py::SeleniumTests.test_inline_add_another_widgets: Selenium
// No Go counterpart: tests/admin_views/test_history_view.py::SeleniumTests.test_pagination: Selenium
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::SeleniumTests.test_sidebar_starts_open: Selenium
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::SeleniumTests.test_sidebar_can_be_closed: Selenium
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::SeleniumTests.test_sidebar_state_persists: Selenium
// No Go counterpart: tests/admin_views/test_nav_sidebar.py::SeleniumTests.test_sidebar_filter_persists: Selenium
// No Go counterpart: tests/admin_views/test_password_form.py::SeleniumAuthTests.test_add_new_user: Selenium
// No Go counterpart: tests/admin_views/test_password_form.py::SeleniumAuthTests.test_change_password_for_existing_user: Selenium
// No Go counterpart: tests/admin_views/test_password_form.py::SeleniumAuthTests.test_fieldset_legend_wide_alignment: Selenium
// No Go counterpart: tests/admin_views/test_related_object_lookups.py::SeleniumTests.test_related_object_link_images_attributes: Selenium
// No Go counterpart: tests/admin_views/test_related_object_lookups.py::SeleniumTests.test_related_object_lookup_link_initial_state: Selenium
// No Go counterpart: tests/admin_views/test_related_object_lookups.py::SeleniumTests.test_related_object_lookup_link_enabled: Selenium
// No Go counterpart: tests/admin_views/test_related_object_lookups.py::SeleniumTests.test_related_object_update_with_camel_casing: Selenium
// No Go counterpart: tests/admin_views/test_related_object_lookups.py::SeleniumTests.test_related_object_add_js_actions: Selenium
// No Go counterpart: tests/admin_views/test_skip_link_to_content.py::SeleniumTests.test_use_skip_link_to_content: Selenium
// No Go counterpart: tests/admin_views/test_skip_link_to_content.py::SeleniumTests.test_dont_use_skip_link_to_content: Selenium
// No Go counterpart: tests/admin_views/test_skip_link_to_content.py::SeleniumTests.test_skip_link_with_RTL_language_doesnt_create_horizontal_scrolling: Selenium
// No Go counterpart: tests/admin_views/test_skip_link_to_content.py::SeleniumTests.test_skip_link_keyboard_navigation_in_changelist: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_login_button_centered: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_prepopulated_fields: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_populate_existing_object: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_collapsible_fieldset: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_selectbox_height_collapsible_fieldset: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_selectbox_height_not_collapsible_fieldset: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_selectbox_selected_rows: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_first_field_focus: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_cancel_delete_confirmation: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_cancel_delete_related_confirmation: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_list_editable_popups: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_inline_uuid_pk_edit_with_popup: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_inline_uuid_pk_add_with_popup: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_inline_uuid_pk_delete_with_popup: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_inline_with_popup_cancel_delete: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_list_editable_raw_id_fields: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_input_element_font: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_search_input_filtered_page: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_related_popup_index: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_related_popup_incorrect_close: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_hidden_fields_small_window: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_updating_related_objects_updates_fk_selects_except_autocompletes: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_redirect_on_add_view_add_another_button: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_redirect_on_add_view_continue_button: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_use_fieldset_fields_render: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_use_fieldset_with_grouped_fields: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_messages: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_list_editable_with_filter: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_object_tools: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_long_header_with_object_tools_layout: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_pagination_layout: Selenium
// No Go counterpart: tests/admin_views/tests.py::SeleniumTests.test_changelist_filter_sidebar_with_long_verbose_fields: Selenium
