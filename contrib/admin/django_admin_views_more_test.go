package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// UserMessenger stands in for tests/admin_views/models.py::UserMessenger.
type UserMessenger struct {
	ID int64
}

// ExplicitlyProvidedPK stands in for
// tests/admin_views/models.py::ExplicitlyProvidedPK.
type ExplicitlyProvidedPK struct {
	Name int64 `orm:"pk"`
}

// ImplicitlyGeneratedPK stands in for
// tests/admin_views/models.py::ImplicitlyGeneratedPK.
type ImplicitlyGeneratedPK struct {
	ID   int64
	Name int64 `orm:"unique"`
}

// Widget stands in for tests/admin_views/models.py::Widget.
type Widget struct {
	ID    int64
	Owner orm.FK[Collector] `orm:"on_delete=cascade"`
	Name  string            `orm:"max_length=100"`
}

// DooHickey stands in for tests/admin_views/models.py::DooHickey.
type DooHickey struct {
	Code  string            `orm:"pk;max_length=10"`
	Owner orm.FK[Collector] `orm:"on_delete=cascade"`
	Name  string            `orm:"max_length=100"`
}

// Grommet stands in for tests/admin_views/models.py::Grommet.
type Grommet struct {
	Code  int64             `orm:"pk;type=auto"`
	Owner orm.FK[Collector] `orm:"on_delete=cascade"`
	Name  string            `orm:"max_length=100"`
}

// Whatsit stands in for tests/admin_views/models.py::Whatsit.
type Whatsit struct {
	Index int64             `orm:"pk;type=int"`
	Owner orm.FK[Collector] `orm:"on_delete=cascade"`
	Name  string            `orm:"max_length=100"`
}

// Doodad stands in for tests/admin_views/models.py::Doodad.
type Doodad struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// FancyDoodad stands in for tests/admin_views/models.py::FancyDoodad.
type FancyDoodad struct {
	Doodad
	Owner     orm.FK[Collector] `orm:"on_delete=cascade"`
	Expensive bool              `orm:"default=true"`
}

// moreViewsModels returns the models of the tests of this file.
func moreViewsModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_views",
			&Article{}, &Section{}, &Actor{}, &State{}, &City{}, &Restaurant{}, &Worker{}, &Album{},
			&MethodArticle{}, &ROBook{}, &ROChapter{}, &Color{},
			&Person{}, &Language{}, &ViewsMedia{}, &Podcast{},
			&UserMessenger{}, &ExplicitlyProvidedPK{}, &ImplicitlyGeneratedPK{},
			&Collector{}, &Widget{}, &DooHickey{}, &Grommet{}, &Whatsit{}, &Doodad{}, &FancyDoodad{}, &Category{},
		),
	}
}

// messageAction returns an action of MessageTestingAdmin of
// tests/admin_views/admin.py: it adds a message of a level and leaves the
// response to the changelist.
func messageAction(name string, add func(r *http.Request, message string, extraTags ...string) error, message string, extraTags ...string) admin.Action {
	return admin.Action{
		Name: name,
		Handler: func(_ http.ResponseWriter, r *http.Request, _ *admin.ActionContext) (bool, error) {
			return false, add(r, message, extraTags...)
		},
	}
}

// getFormsetsArgumentCheckingAdmin is GetFormsetsArgumentCheckingAdmin of
// tests/admin_views/admin.py. Django's get_formsets_with_inlines raises when
// the add page passes an object or the change page passes none; the hook
// fails the test instead.
func getFormsetsArgumentCheckingAdmin(t *testing.T) admin.ModelAdmin {
	return admin.ModelAdmin{
		Fields: []any{"name"},
		GetInlines: func(r *http.Request, obj any) []admin.Inline {
			isAddView := strings.HasSuffix(r.URL.Path, "/add/")
			if isAddView && obj != nil {
				t.Errorf("'obj' passed to get_formsets_with_inlines wasn't None during add_view")
			}
			if !isAddView && obj == nil {
				t.Errorf("'obj' passed to get_formsets_with_inlines was None during change_view")
			}
			return nil
		},
	}
}

// registerMoreViewsAdmins registers the admins of the tests of this file on
// the site "admin", as tests/admin_views/admin.py does.
func registerMoreViewsAdmins(t *testing.T, db *orm.DB) func(site *admin.AdminSite) {
	return func(site *admin.AdminSite) {
		registerBasicAdminModels(db)(site)
		admin.Register[Album](site, admin.ModelAdmin{ListFilter: []any{"title"}})
		admin.Register[Person](site, personAdmin(db))
		admin.Register[Language](site, admin.ModelAdmin{
			ListDisplay:  []string{"iso", "shortlist", "english_name", "name"},
			ListEditable: []string{"shortlist"},
		})
		admin.Register[Podcast](site, podcastAdmin())
		admin.Register[UserMessenger](site, admin.ModelAdmin{Actions: []admin.Action{
			messageAction("message_debug", messages.Debug, "Test debug"),
			messageAction("message_info", messages.Info, "Test info"),
			messageAction("message_success", messages.Success, "Test success"),
			messageAction("message_warning", messages.Warning, "Test warning"),
			messageAction("message_error", messages.Error, "Test error"),
			messageAction("message_extra_tags", messages.Info, "Test tags", "extra_tag"),
		}})
		admin.Register[ExplicitlyProvidedPK](site, getFormsetsArgumentCheckingAdmin(t))
		admin.Register[ImplicitlyGeneratedPK](site, getFormsetsArgumentCheckingAdmin(t))
		admin.Register[Collector](site, admin.ModelAdmin{Inlines: []admin.Inline{
			admin.StackedInline[Collector, Widget](admin.InlineModelAdmin{}),
			admin.StackedInline[Collector, DooHickey](admin.InlineModelAdmin{}),
			admin.StackedInline[Collector, Grommet](admin.InlineModelAdmin{}),
			admin.StackedInline[Collector, Whatsit](admin.InlineModelAdmin{}),
			admin.StackedInline[Collector, FancyDoodad](admin.InlineModelAdmin{}),
			admin.StackedInline[Collector, Category](admin.InlineModelAdmin{}),
		}})
	}
}

// moreViewsEnv registers the admins of this file and logs in a superuser.
func moreViewsEnv(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t, db, registerMoreViewsAdmins(t, db))
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	return env
}

// Django compares the action functions; a Go Action holds a func, which Go
// cannot compare, so the port compares the names.
//
// Ported from Django: tests/admin_views/test_adminsite.py::SiteActionsTests.test_add_action
// Ported from Django: tests/admin_views/test_adminsite.py::SiteActionsTests.test_disable_action
// Ported from Django: tests/admin_views/test_adminsite.py::SiteActionsTests.test_get_action
func TestSiteActions(t *testing.T) {
	newSite := func(t *testing.T) *admin.AdminSite {
		t.Helper()
		db := djangotest.NewDB(t, adminViewsModels()...)
		site, err := admin.NewAdminSite(db)
		if err != nil {
			t.Fatalf("NewAdminSite: %v", err)
		}
		return site
	}
	enabled := func(site *admin.AdminSite, name string) bool {
		for _, a := range site.Actions() {
			if a.Name == name {
				return true
			}
		}
		return false
	}

	t.Run("test_add_action", func(t *testing.T) {
		site := newSite(t)
		site.AddAction(admin.Action{
			Name:    "test_action",
			Handler: func(http.ResponseWriter, *http.Request, *admin.ActionContext) (bool, error) { return false, nil },
		})
		got, ok := site.GetAction("test_action")
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, got.Name, "test_action")
	})

	t.Run("test_disable_action", func(t *testing.T) {
		site := newSite(t)
		actionName := "delete_selected"
		djangotest.AssertEqual(t, enabled(site, actionName), true)
		site.DisableAction(actionName)
		djangotest.AssertEqual(t, enabled(site, actionName), false)
	})

	// AdminSite.get_action() returns an action even if it's disabled.
	t.Run("test_get_action", func(t *testing.T) {
		site := newSite(t)
		actionName := "delete_selected"
		got, ok := site.GetAction(actionName)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, got.Name, actionName)
		site.DisableAction(actionName)
		got, ok = site.GetAction(actionName)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, got.Name, actionName)
	})
}

// Ported from Django: tests/admin_views/test_breadcrumbs.py::AdminBreadcrumbsTests.test_breadcrumbs_absent
// Ported from Django: tests/admin_views/test_breadcrumbs.py::AdminBreadcrumbsTests.test_breadcrumbs_present
func TestAdminBreadcrumbs(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerBasicAdminModels(db))
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))

		t.Run("test_breadcrumbs_absent", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:index"))
			djangotest.AssertNotContains(t, resp, `<nav aria-label="Breadcrumbs">`)
		})

		t.Run("test_breadcrumbs_present", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:auth_user_add"))
			djangotest.AssertContains(t, resp, `<nav aria-label="Breadcrumbs">`)
			resp = env.client.Get(mustReverse(t, env.router, "admin:app_list", "auth"))
			djangotest.AssertContains(t, resp, `<nav aria-label="Breadcrumbs">`)
		})
	})
}

// Django's CSSTest creates articles of a section; the Article of this
// package has no section, and none of the ported tests reads them.
//
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_index_css_classes
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_app_model_in_form_body_class
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_app_model_in_list_body_class
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_app_model_in_delete_confirmation_body_class
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_app_model_in_app_index_body_class
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_app_model_in_delete_selected_confirmation_body_class
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_changelist_field_classes
func TestCSSClasses(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		env := moreViewsEnv(t, db)
		s1 := mustCreate(t, db, &Section{Name: "Test section"})
		visuallyHiddenHead := `<thead class="visually-hidden"><tr><th scope="col">Model name</th>` +
			`<th scope="col">Add link</th><th scope="col">Change or view list link</th>` +
			"</tr></thead>"

		// CSS class names are used for each app and model on the admin index
		// pages (#17050).
		t.Run("test_index_css_classes", func(t *testing.T) {
			// General index page
			resp := env.client.Get(mustReverse(t, env.router, "admin:index"))
			djangotest.AssertContains(t, resp, `<div class="app-admin_views module`)
			djangotest.AssertContains(t, resp, visuallyHiddenHead, djangotest.HTML())
			djangotest.AssertContains(t, resp, `<tr class="model-actor">`)
			djangotest.AssertContains(t, resp, `<tr class="model-album">`)

			// App index page
			resp = env.client.Get(mustReverse(t, env.router, "admin:app_list", "admin_views"))
			djangotest.AssertContains(t, resp, `<div class="app-admin_views module`)
			djangotest.AssertContains(t, resp, visuallyHiddenHead, djangotest.HTML())
			djangotest.AssertContains(t, resp, `<tr class="model-actor">`)
			djangotest.AssertContains(t, resp, `<tr class="model-album">`)
		})

		t.Run("test_app_model_in_form_body_class", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_section_add"))
			djangotest.AssertContains(t, resp, `<body class=" app-admin_views model-section `)
		})

		t.Run("test_app_model_in_list_body_class", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_section_changelist"))
			djangotest.AssertContains(t, resp, `<body class=" app-admin_views model-section `)
		})

		t.Run("test_app_model_in_delete_confirmation_body_class", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_section_delete", s1.ID))
			djangotest.AssertContains(t, resp, `<body class=" app-admin_views model-section `)
		})

		t.Run("test_app_model_in_app_index_body_class", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin:app_list", "admin_views"))
			djangotest.AssertContains(t, resp, `<body class=" dashboard app-admin_views`)
		})

		t.Run("test_app_model_in_delete_selected_confirmation_body_class", func(t *testing.T) {
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_section_changelist"), url.Values{
				admin.ActionCheckboxName: {strconv.FormatInt(s1.ID, 10)},
				"action":                 {"delete_selected"},
				"index":                  {"0"},
			})
			djangotest.AssertContains(t, resp, `<body class=" app-admin_views model-section `)
		})

		// Cells of the change list table should contain the field name in
		// their class attribute.
		t.Run("test_changelist_field_classes", func(t *testing.T) {
			mustCreate(t, db, &Podcast{ViewsMedia: ViewsMedia{Name: "Django Dose"}, ReleaseDate: orm.DateFromTime(time.Now())})
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_podcast_changelist"))
			djangotest.AssertContains(t, resp, `<th class="field-name">`)
			djangotest.AssertContains(t, resp, `<td class="field-release_date nowrap">`)
			djangotest.AssertContains(t, resp, `<td class="action-checkbox">`)
		})
	})
}

// Django's PostAdmin has a lambda among its readonly fields, which shows a
// row without a field class; a Go column has a name, so the port leaves the
// lambda out and asserts no bare row.
//
// Ported from Django: tests/admin_views/tests.py::CSSTest.test_field_prefix_css_classes
func TestFieldPrefixCSSClasses(t *testing.T) {
	djangotest.EachDB(t, readonlyModels(), func(t *testing.T, db *orm.DB) {
		env, _ := readonlyEnv(t, db, "admin")
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_ropost_add"))

		// The main form
		djangotest.AssertContains(t, resp, `class="form-row field-title"`)
		djangotest.AssertContains(t, resp, `class="form-row field-content"`)
		djangotest.AssertContains(t, resp, `class="form-row field-public"`)
		djangotest.AssertContains(t, resp, `class="form-row field-awesomeness_level"`)
		djangotest.AssertContains(t, resp, `class="form-row field-coolness"`)
		djangotest.AssertContains(t, resp, `class="form-row field-value"`)

		// The tabular inline
		djangotest.AssertContains(t, resp, `<td class="field-url">`)
		djangotest.AssertContains(t, resp, `<td class="field-posted">`)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_enable_zooming_on_mobile
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_view_subtitle_per_object
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_view_subtitle_per_object
// Ported from Django: tests/admin_views/tests.py::ValidXHTMLTests.test_lang_name_present
func TestAdminViewPageHead(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, registerBasicAdminModels(db))
		super := createTestUser(t, db, "super", "secret", true, true)
		a1 := mustCreate(t, db, &Article{Title: "Article 1"})
		a2 := mustCreate(t, db, &Article{Title: "Article 2"})

		t.Run("test_enable_zooming_on_mobile", func(t *testing.T) {
			env.client.ForceLogin(super)
			resp := env.client.Get(mustReverse(t, env.router, "admin:index"))
			djangotest.AssertContains(t, resp, `<meta name="viewport" content="width=device-width, initial-scale=1.0">`)
		})

		t.Run("test_change_view_subtitle_per_object", func(t *testing.T) {
			env.client.ForceLogin(super)
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_article_change", a1.ID))
			djangotest.AssertContains(t, resp, "<title>Article 1 | Change article | Django site admin</title>")
			djangotest.AssertContains(t, resp, "<h1>Change article</h1>")
			djangotest.AssertContains(t, resp, "<h2>Article 1</h2>")
			resp = env.client.Get(mustReverse(t, env.router, "admin:admin_views_article_change", a2.ID))
			djangotest.AssertContains(t, resp, "<title>Article 2 | Change article | Django site admin</title>")
			djangotest.AssertContains(t, resp, "<h1>Change article</h1>")
			djangotest.AssertContains(t, resp, "<h2>Article 2</h2>")
		})

		t.Run("test_view_subtitle_per_object", func(t *testing.T) {
			viewuser := createTestUser(t, db, "viewuser", "secret", true, false)
			grantPerm(t, db, viewuser, "admin_views", "view_article")
			env.client.ForceLogin(viewuser)
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_article_change", a1.ID))
			djangotest.AssertContains(t, resp, "<title>Article 1 | View article | Django site admin</title>")
			djangotest.AssertContains(t, resp, "<h1>View article</h1>")
			djangotest.AssertContains(t, resp, "<h2>Article 1</h2>")
			resp = env.client.Get(mustReverse(t, env.router, "admin:admin_views_article_change", a2.ID))
			djangotest.AssertContains(t, resp, "<title>Article 2 | View article | Django site admin</title>")
			djangotest.AssertContains(t, resp, "<h1>View article</h1>")
			djangotest.AssertContains(t, resp, "<h2>Article 2</h2>")
		})

		// Go: Django deactivates the translation; the Go admin has none.
		t.Run("test_lang_name_present", func(t *testing.T) {
			env.client.ForceLogin(super)
			resp := env.client.Get(mustReverse(t, env.router, "admin:app_list", "admin_views"))
			djangotest.AssertNotContains(t, resp, ` lang=""`)
			djangotest.AssertNotContains(t, resp, ` xml:lang=""`)
		})
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_list_sorting_multiple
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_list_sorting_model_meta
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_change_list_sorting_override_model_admin
func TestChangeListSortingMore(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		env := moreViewsEnv(t, db)
		get := func(name string, query url.Values) []byte {
			return env.client.Get(mustReverse(t, env.router, name), djangotest.Query(query)).Body
		}

		t.Run("test_change_list_sorting_multiple", func(t *testing.T) {
			p1 := mustCreate(t, db, &Person{Name: "Chris", Gender: 1, Alive: true})
			p2 := mustCreate(t, db, &Person{Name: "Chris", Gender: 2, Alive: true})
			p3 := mustCreate(t, db, &Person{Name: "Bob", Gender: 1, Alive: true})
			link1 := mustReverse(t, env.router, "admin:admin_views_person_change", p1.ID)
			link2 := mustReverse(t, env.router, "admin:admin_views_person_change", p2.ID)
			link3 := mustReverse(t, env.router, "admin:admin_views_person_change", p3.ID)

			// Sort by name, gender
			body := get("admin:admin_views_person_changelist", url.Values{"o": {"1.2"}})
			assertContentBefore(t, body, link3, link1, "name, gender")
			assertContentBefore(t, body, link1, link2, "name, gender")

			// Sort by gender descending, name
			body = get("admin:admin_views_person_changelist", url.Values{"o": {"-2.1"}})
			assertContentBefore(t, body, link2, link3, "gender descending, name")
			assertContentBefore(t, body, link3, link1, "gender descending, name")
		})

		// Test ordering on Model Meta is respected
		t.Run("test_change_list_sorting_model_meta", func(t *testing.T) {
			mustCreate(t, db, &Language{ISO: "ur", Name: "Urdu"})
			mustCreate(t, db, &Language{ISO: "ar", Name: "Arabic"})
			link1 := mustReverse(t, env.router, "admin:admin_views_language_change", "ur")
			link2 := mustReverse(t, env.router, "admin:admin_views_language_change", "ar")

			body := get("admin:admin_views_language_changelist", url.Values{})
			assertContentBefore(t, body, link2, link1, "Meta.ordering")

			// Test we can override with query string
			body = get("admin:admin_views_language_changelist", url.Values{"o": {"-1"}})
			assertContentBefore(t, body, link1, link2, "query string")
		})

		// Test ordering on Model Admin is respected, and overrides Model Meta
		t.Run("test_change_list_sorting_override_model_admin", func(t *testing.T) {
			dt := time.Now()
			p1 := mustCreate(t, db, &Podcast{ViewsMedia: ViewsMedia{Name: "A"}, ReleaseDate: orm.DateFromTime(dt)})
			p2 := mustCreate(t, db, &Podcast{
				ViewsMedia: ViewsMedia{Name: "B"}, ReleaseDate: orm.DateFromTime(dt.AddDate(0, 0, -10)),
			})
			link1 := mustReverse(t, env.router, "admin:admin_views_podcast_change", p1.ID)
			link2 := mustReverse(t, env.router, "admin:admin_views_podcast_change", p2.ID)

			body := get("admin:admin_views_podcast_changelist", url.Values{})
			assertContentBefore(t, body, link1, link2, "ModelAdmin.ordering")
		})
	})
}

// ArticleAdmin6 of Django shows the section of the article too; the
// MethodArticle of this package has none.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_sortable_by_columns_subset
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_get_sortable_by_columns_subset
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_sortable_by_no_column
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_get_sortable_by_no_column
func TestSortableBy(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		year := func(obj any) any { return obj.(*MethodArticle).Date.Year() }
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "admin6"
			// ArticleAdmin6
			admin.Register[MethodArticle](site, admin.ModelAdmin{
				ListDisplay: []string{
					"content", "date", "callable_year", "model_year", "modeladmin_year", "model_year_reversed",
				},
				SortableBy: []string{"date", "callable_year"},
				DisplayColumns: map[string]admin.DisplayColumn{
					"callable_year":       {OrderField: "date", Value: year},
					"model_year":          {OrderField: "date"},
					"modeladmin_year":     {OrderField: "date", Value: year},
					"model_year_reversed": {OrderField: "-date"},
				},
			})
			// ActorAdmin6
			admin.Register[Actor](site, admin.ModelAdmin{
				ListDisplay:   []string{"name", "age"},
				SortableBy:    []string{"name"},
				GetSortableBy: func(*http.Request) []string { return []string{"age"} },
			})
			// ChapterAdmin6
			admin.Register[ROChapter](site, admin.ModelAdmin{
				ListDisplay: []string{"title", "book"},
				SortableBy:  []string{},
			})
			// ColorAdmin6
			admin.Register[Color](site, admin.ModelAdmin{
				ListDisplay:   []string{"value"},
				GetSortableBy: func(*http.Request) []string { return []string{} },
			})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		// The rows of AdminViewBasicTestCase.setUpTestData that the
		// changelists show: without a row, a changelist has no header.
		for _, a := range []*MethodArticle{
			{Title: "Article 1", Content: "<p>Middle content</p>", Date: time.Date(2008, 3, 18, 11, 54, 58, 0, time.UTC)},
			{Title: "Article 2", Content: "<p>Oldest content</p>", Date: time.Date(2000, 3, 18, 11, 54, 58, 0, time.UTC)},
			{Content: "<p>Newest content</p>", Date: time.Date(2009, 3, 18, 11, 54, 58, 0, time.UTC)},
		} {
			mustCreate(t, db, a)
		}
		mustCreate(t, db, &Actor{Name: "Palin", Age: 27})
		b1 := mustCreate(t, db, &ROBook{Name: "Book 1"})
		chap := &ROChapter{Title: "Chapter 1", Content: "[ insert contents here ]"}
		chap.Book.SetPK(b1.ID)
		mustCreate(t, db, chap)
		mustCreate(t, db, &Color{Value: "Red", Warm: true})

		t.Run("test_sortable_by_columns_subset", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin6:admin_views_methodarticle_changelist"))
			for _, fieldName := range []string{"date", "callable_year"} {
				djangotest.AssertContains(t, resp, `<th scope="col" class="sortable column-`+fieldName+`">`)
			}
			for _, fieldName := range []string{"content", "model_year", "modeladmin_year", "model_year_reversed"} {
				djangotest.AssertContains(t, resp, `<th scope="col" class="column-`+fieldName+`">`)
			}
		})

		t.Run("test_get_sortable_by_columns_subset", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin6:admin_views_actor_changelist"))
			djangotest.AssertContains(t, resp, `<th scope="col" class="sortable column-age">`)
			djangotest.AssertContains(t, resp, `<th scope="col" class="column-name">`)
		})

		t.Run("test_sortable_by_no_column", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin6:admin_views_rochapter_changelist"))
			for _, fieldName := range []string{"title", "book"} {
				djangotest.AssertContains(t, resp, `<th scope="col" class="column-`+fieldName+`">`)
			}
			djangotest.AssertNotContains(t, resp, `<th scope="col" class="sortable column`)
		})

		t.Run("test_get_sortable_by_no_column", func(t *testing.T) {
			resp := env.client.Get(mustReverse(t, env.router, "admin6:admin_views_color_changelist"))
			djangotest.AssertContains(t, resp, `<th scope="col" class="column-value">`)
			djangotest.AssertNotContains(t, resp, `<th scope="col" class="sortable column`)
		})
	})
}

// Django's override_settings(MESSAGE_LEVEL=10) maps to messages.Configure.
//
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_debug
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_info
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_success
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_warning
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_error
// Ported from Django: tests/admin_views/tests.py::AdminUserMessageTest.test_message_extra_tags
func TestAdminUserMessage(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		env := moreViewsEnv(t, db)
		changelist := mustReverse(t, env.router, "admin:admin_views_usermessenger_changelist")
		// sendMessage posts to the dummy test methods and asserts that a
		// message with the level has appeared in the response.
		sendMessage := func(t *testing.T, level string) {
			t.Helper()
			resp := env.client.Post(changelist, url.Values{
				admin.ActionCheckboxName: {"1"},
				"action":                 {"message_" + level},
				"index":                  {"0"},
			}, djangotest.Follow())
			djangotest.AssertContains(t, resp, `<li class="`+level+`">Test `+level+`</li>`, djangotest.HTML())
		}

		t.Run("test_message_debug", func(t *testing.T) {
			// Set to DEBUG for this request
			t.Cleanup(messages.Configure(messages.Config{Level: messages.LevelDebug}))
			sendMessage(t, "debug")
		})
		t.Run("test_message_info", func(t *testing.T) { sendMessage(t, "info") })
		t.Run("test_message_success", func(t *testing.T) { sendMessage(t, "success") })
		t.Run("test_message_warning", func(t *testing.T) { sendMessage(t, "warning") })
		t.Run("test_message_error", func(t *testing.T) { sendMessage(t, "error") })

		t.Run("test_message_extra_tags", func(t *testing.T) {
			resp := env.client.Post(changelist, url.Values{
				admin.ActionCheckboxName: {"1"},
				"action":                 {"message_extra_tags"},
				"index":                  {"0"},
			}, djangotest.Follow())
			djangotest.AssertContains(t, resp, `<li class="extra_tag info">Test tags</li>`, djangotest.HTML())
		})
	})
}

// Django's admin passes the object to get_formsets_with_inlines; the Go
// admin passes it to GetInlines, which the port checks instead.
//
// Ported from Django: tests/admin_views/tests.py::GetFormsetsWithInlinesArgumentTest.test_explicitly_provided_pk
// Ported from Django: tests/admin_views/tests.py::GetFormsetsWithInlinesArgumentTest.test_implicitly_generated_pk
func TestGetFormsetsWithInlinesArgument(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		env := moreViewsEnv(t, db)
		for _, tc := range []struct{ test, model string }{
			{"test_explicitly_provided_pk", "explicitlyprovidedpk"},
			{"test_implicitly_generated_pk", "implicitlygeneratedpk"},
		} {
			t.Run(tc.test, func(t *testing.T) {
				resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_"+tc.model+"_add"),
					url.Values{"name": {"1"}})
				djangotest.AssertEqual(t, resp.StatusCode, 302)

				resp = env.client.Post(mustReverse(t, env.router, "admin:admin_views_"+tc.model+"_change", 1),
					url.Values{"name": {"2"}})
				djangotest.AssertEqual(t, resp.StatusCode, 302)
			})
		}
	})
}

// collectorPostData is AdminInlineTests.setUp's post data: the collector's
// name and three empty extra forms of each inline.
func collectorPostData() url.Values {
	data := url.Values{"name": {"Test Name"}}
	forms := map[string][]string{
		"widget_set":      {"id", "name"},
		"doohickey_set":   {"code", "name"},
		"grommet_set":     {"code", "name"},
		"whatsit_set":     {"index", "name"},
		"fancydoodad_set": {"doodad_ptr", "name"},
	}
	for prefix, fields := range forms {
		data.Set(prefix+"-TOTAL_FORMS", "3")
		data.Set(prefix+"-INITIAL_FORMS", "0")
		data.Set(prefix+"-MAX_NUM_FORMS", "0")
		for i := range 3 {
			p := prefix + "-" + strconv.Itoa(i) + "-"
			data.Set(p+"owner", "1")
			for _, f := range fields {
				data.Set(p+f, "")
			}
			if prefix == "fancydoodad_set" {
				data.Set(p+"expensive", "on")
			}
		}
	}
	data.Set("category_set-TOTAL_FORMS", "3")
	data.Set("category_set-INITIAL_FORMS", "0")
	data.Set("category_set-MAX_NUM_FORMS", "0")
	for i := range 3 {
		p := "category_set-" + strconv.Itoa(i) + "-"
		data.Set(p+"order", "")
		data.Set(p+"id", "")
		data.Set(p+"collector", "1")
	}
	return data
}

// inlineNames returns what name reads from each row of T.
func inlineNames[T any](t *testing.T, db *orm.DB, name func(T) string) []string {
	t.Helper()
	rows, err := orm.Query[T](db).All(context.Background())
	if err != nil {
		t.Fatalf("All %T: %v", rows, err)
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = name(row)
	}
	return out
}

// Django's tests are one each; they share their steps, which the port
// runs once for each inline: add the inline row, find its primary key on
// the page, resave it and rename it.
//
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_simple_inline
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_explicit_autofield_inline
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_char_pk_inline
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_integer_pk_inline
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_inherited_inline
// Ported from Django: tests/admin_views/tests.py::AdminInlineTests.test_ordered_inline
func TestAdminInlines(t *testing.T) {
	djangotest.EachDB(t, moreViewsModels(), func(t *testing.T, db *orm.DB) {
		env := moreViewsEnv(t, db)
		collector := mustCreate(t, db, &Collector{ID: 1, Name: "John Fowles"})
		collectorURL := mustReverse(t, env.router, "admin:admin_views_collector_change", collector.ID)

		cases := []struct {
			test   string
			prefix string
			// pkField is the form field of the primary key.
			pkField string
			// added are the values of the new row besides its name.
			added map[string]string
			label string
			names func(t *testing.T) []string
			// pk returns the primary key of the only row.
			pk func(t *testing.T) string
		}{
			{
				test: "test_simple_inline", prefix: "widget_set", pkField: "id", label: "Widget 1",
				names: func(t *testing.T) []string { return inlineNames(t, db, func(w Widget) string { return w.Name }) },
				pk: func(t *testing.T) string {
					return strconv.FormatInt(only(t, db, func(w Widget) int64 { return w.ID }), 10)
				},
			},
			{
				test: "test_explicit_autofield_inline", prefix: "grommet_set", pkField: "code", label: "Grommet 1",
				names: func(t *testing.T) []string { return inlineNames(t, db, func(g Grommet) string { return g.Name }) },
				pk: func(t *testing.T) string {
					return strconv.FormatInt(only(t, db, func(g Grommet) int64 { return g.Code }), 10)
				},
			},
			{
				test: "test_char_pk_inline", prefix: "doohickey_set", pkField: "code", label: "Doohickey 1",
				added: map[string]string{"code": "DH1"},
				names: func(t *testing.T) []string { return inlineNames(t, db, func(d DooHickey) string { return d.Name }) },
				pk:    func(*testing.T) string { return "DH1" },
			},
			{
				test: "test_integer_pk_inline", prefix: "whatsit_set", pkField: "index", label: "Whatsit 1",
				added: map[string]string{"index": "42"},
				names: func(t *testing.T) []string { return inlineNames(t, db, func(w Whatsit) string { return w.Name }) },
				pk:    func(*testing.T) string { return "42" },
			},
			{
				test: "test_inherited_inline", prefix: "fancydoodad_set", pkField: "doodad_ptr", label: "Fancy Doodad 1",
				names: func(t *testing.T) []string { return inlineNames(t, db, func(d FancyDoodad) string { return d.Name }) },
				pk: func(t *testing.T) string {
					return strconv.FormatInt(only(t, db, func(d FancyDoodad) int64 { return d.ID }), 10)
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.test, func(t *testing.T) {
				postData := collectorPostData()
				field := func(name string) string { return tc.prefix + "-0-" + name }
				assertOnly := func(t *testing.T, name string) {
					t.Helper()
					djangotest.AssertSequenceEqual(t, tc.names(t), []string{name})
				}

				// First add a new inline
				for k, v := range tc.added {
					postData.Set(field(k), v)
				}
				postData.Set(field("name"), tc.label)
				resp := env.client.Post(collectorURL, postData)
				djangotest.AssertEqual(t, resp.StatusCode, 302)
				assertOnly(t, tc.label)
				pk := tc.pk(t)

				// The PK link exists on the rendered form
				resp = env.client.Get(collectorURL)
				djangotest.AssertContains(t, resp, `name="`+field(tc.pkField)+`"`)
				if tc.test == "test_simple_inline" {
					// No file or image fields, no enctype on the forms
					djangotest.AssertEqual(t, ctxVal(t, resp, "has_file_field"), any(false))
					djangotest.AssertNotContains(t, resp, `enctype="multipart/form-data"`)
				}

				// Now resave that inline
				postData.Set(tc.prefix+"-INITIAL_FORMS", "1")
				postData.Set(field(tc.pkField), pk)
				postData.Set(field("name"), tc.label)
				resp = env.client.Post(collectorURL, postData)
				djangotest.AssertEqual(t, resp.StatusCode, 302)
				assertOnly(t, tc.label)

				// Now modify that inline
				postData.Set(field("name"), tc.label+" Updated")
				resp = env.client.Post(collectorURL, postData)
				djangotest.AssertEqual(t, resp.StatusCode, 302)
				assertOnly(t, tc.label+" Updated")
			})
		}

		// An inline with an editable ordering fields is updated correctly.
		t.Run("test_ordered_inline", func(t *testing.T) {
			// Create some objects with an initial ordering
			for _, c := range []Category{{ID: 1, Order: 1}, {ID: 2, Order: 2}, {ID: 3, Order: 0}, {ID: 4, Order: 0}} {
				c.Collector.SetPK(collector.ID)
				mustCreate(t, db, &c)
			}
			// NB: The order values must be changed so that the items are
			// reordered.
			postData := collectorPostData()
			postData.Set("name", "Frederick Clegg")
			postData.Set("category_set-TOTAL_FORMS", "7")
			postData.Set("category_set-INITIAL_FORMS", "4")
			postData.Set("category_set-MAX_NUM_FORMS", "0")
			orders := []string{"14", "13", "1", "0", "", "", ""}
			for i, order := range orders {
				p := "category_set-" + strconv.Itoa(i) + "-"
				postData.Set(p+"order", order)
				id := ""
				if i < 4 {
					id = strconv.Itoa(i + 1)
				}
				postData.Set(p+"id", id)
				postData.Set(p+"collector", "1")
			}
			resp := env.client.Post(collectorURL, postData)
			// Successful post will redirect
			djangotest.AssertEqual(t, resp.StatusCode, 302)
			// The order values have been applied to the right objects
			count, err := orm.Query[Category](db).Filter("collector", collector.ID).Count(context.Background())
			if err != nil {
				t.Fatalf("Count: %v", err)
			}
			djangotest.AssertEqual(t, count, int64(4))
			for id, want := range map[int64]uint32{1: 14, 2: 13, 3: 1, 4: 0} {
				c, err := orm.Query[Category](db).Get(context.Background(), "id", id)
				if err != nil {
					t.Fatalf("Get category %d: %v", id, err)
				}
				djangotest.AssertEqual(t, c.Order, want)
			}
		})
	})
}

// only returns the value that get reads from the only row of T.
func only[T any, V any](t *testing.T, db *orm.DB, get func(T) V) V {
	t.Helper()
	rows, err := orm.Query[T](db).All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows of %T, want 1", len(rows), rows)
	}
	return get(rows[0])
}
