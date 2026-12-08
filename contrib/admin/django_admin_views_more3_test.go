package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// SearchTitle stands in for tests/admin_views/models.py::Title. The package
// has a Title model of its own.
type SearchTitle struct {
	ID int64
}

// SearchTitleTranslation stands in for
// tests/admin_views/models.py::TitleTranslation.
type SearchTitleTranslation struct {
	ID    int64
	Title orm.FK[SearchTitle] `orm:"on_delete=cascade"`
	Text  string              `orm:"max_length=100"`
}

// SearchRecommender stands in for tests/admin_views/models.py::Recommender.
type SearchRecommender struct {
	SearchTitle
}

// SearchRecommendation stands in for
// tests/admin_views/models.py::Recommendation.
type SearchRecommendation struct {
	SearchTitle
	TheRecommender orm.FK[SearchRecommender] `orm:"on_delete=cascade"`
}

// Meta names the model "recommendation", as Django's Recommendation.
func (SearchRecommendation) Meta() orm.Meta {
	return orm.Meta{VerboseName: "recommendation", VerboseNamePlural: "recommendations"}
}

// PluggableSearchPerson stands in for
// tests/admin_views/models.py::PluggableSearchPerson.
type PluggableSearchPerson struct {
	ID   int64
	Name string `orm:"max_length=100"`
	Age  int64
}

// adminSearchModels returns the models of the AdminSearchTest tests.
func adminSearchModels() []any {
	return append(adminViewsModels(), djangotest.App("admin_views",
		&Person{}, &SearchTitle{}, &SearchTitleTranslation{}, &SearchRecommender{}, &SearchRecommendation{},
		&PluggableSearchPerson{},
	))
}

// adminSearchEnv registers the admins of AdminSearchTest, creates the rows of
// its setUpTestData and logs in the superuser.
//
// Go: the articles and the prepopulated post of setUpTestData play no part
// in the search tests and are left out. The search fields of
// RecommendationAdmin name the Go models.
func adminSearchEnv(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[auth.User](site, admin.UserAdmin(db))
		admin.Register[Person](site, personAdmin(db))
		// RecommendationAdmin
		admin.Register[SearchRecommendation](site, admin.ModelAdmin{
			ShowFullResultCount: new(false),
			SearchFields: []string{
				"=searchtitletranslation__text", "=the_recommender__searchtitletranslation__text",
			},
		})
		// PluggableSearchPersonAdmin
		admin.Register[PluggableSearchPerson](site, admin.ModelAdmin{
			ListDisplay:  []string{"name", "age"},
			SearchFields: []string{"name"},
			GetSearchResults: func(_ *http.Request, term string, res admin.SearchResult) admin.SearchResult {
				if n, err := strconv.ParseInt(term, 10, 64); err == nil && res.Apply {
					res.Cond = res.Cond.Or(orm.Q("age", n))
				}
				return res
			},
		})
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	createTestUser(t, db, "joepublic", "secret", false, false)

	for _, p := range []*Person{
		{Name: "John Mauchly", Gender: 1, Alive: true},
		{Name: "Grace Hopper", Gender: 1, Alive: false},
		{Name: "Guido van Rossum", Gender: 1, Alive: true},
		{Name: "John Doe", Gender: 1, Alive: true},
		{Name: `John O"Hara`, Gender: 1, Alive: true},
		{Name: "John O'Hara", Gender: 1, Alive: true},
	} {
		mustCreate(t, db, p)
	}

	t1 := mustCreate(t, db, &SearchRecommender{})
	t2 := &SearchRecommendation{}
	t2.TheRecommender.SetPK(t1.ID)
	mustCreate(t, db, t2)
	t3 := mustCreate(t, db, &SearchRecommender{})
	t4 := &SearchRecommendation{}
	t4.TheRecommender.SetPK(t3.ID)
	mustCreate(t, db, t4)
	for _, tt := range []struct {
		title int64
		text  string
	}{{t1.ID, "Bar"}, {t2.ID, "Foo"}, {t3.ID, "Few"}, {t4.ID, "Bas"}} {
		tr := &SearchTitleTranslation{Text: tt.text}
		tr.Title.SetPK(tt.title)
		mustCreate(t, db, tr)
	}
	return env
}

// Go: the paginator of the changelist indents the result count by two
// spaces, so "\n1 recommendation\n" reads "\n  1 recommendation\n". Django's
// assertNumQueries in test_reset_link and test_no_total_count count the
// queries of its session and user loading, which differ in the Go admin, and
// are left out.
//
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_search_on_sibling_models
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_with_fk_to_field
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_exact_matches
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_beginning_matches
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_pluggable_search
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_reset_link
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_no_total_count
// Ported from Django: tests/admin_views/tests.py::AdminSearchTest.test_search_with_spaces
func TestAdminSearch(t *testing.T) {
	djangotest.EachDB(t, adminSearchModels(), func(t *testing.T, db *orm.DB) {
		env := adminSearchEnv(t, db)
		search := func(t *testing.T, name, q string, extra ...string) *djangotest.Response {
			t.Helper()
			values := url.Values{"q": {q}}
			for i := 0; i+1 < len(extra); i += 2 {
				values.Set(extra[i], extra[i+1])
			}
			return env.client.Get(mustReverse(t, env.router, "admin:"+name), djangotest.Query(values))
		}

		t.Run("test_search_on_sibling_models", func(t *testing.T) {
			// A search that mentions sibling models
			resp := search(t, "admin_views_searchrecommendation_changelist", "bar")
			// confirm the search returned 1 object
			djangotest.AssertContains(t, resp, "\n  1 recommendation\n")
		})

		t.Run("test_with_fk_to_field", func(t *testing.T) {
			// The to_field GET parameter is preserved when a search is
			// performed. Refs #10918.
			resp := search(t, "auth_user_changelist", "joe", "_to_field", "id")
			djangotest.AssertContains(t, resp, "\n  1 user\n")
			djangotest.AssertContains(t, resp, `<input type="hidden" name="_to_field" value="id">`, djangotest.HTML())
		})

		t.Run("test_exact_matches", func(t *testing.T) {
			resp := search(t, "admin_views_searchrecommendation_changelist", "bar")
			// confirm the search returned one object
			djangotest.AssertContains(t, resp, "\n  1 recommendation\n")

			resp = search(t, "admin_views_searchrecommendation_changelist", "ba")
			// confirm the search returned zero objects
			djangotest.AssertContains(t, resp, "\n  0 recommendations\n")
		})

		t.Run("test_beginning_matches", func(t *testing.T) {
			resp := search(t, "admin_views_person_changelist", "Gui")
			// confirm the search returned one object
			djangotest.AssertContains(t, resp, "\n  1 person\n")
			djangotest.AssertContains(t, resp, "Guido")

			resp = search(t, "admin_views_person_changelist", "uido")
			// confirm the search returned zero objects
			djangotest.AssertContains(t, resp, "\n  0 persons\n")
			djangotest.AssertNotContains(t, resp, "Guido")
		})

		t.Run("test_pluggable_search", func(t *testing.T) {
			mustCreate(t, db, &PluggableSearchPerson{Name: "Bob", Age: 10})
			mustCreate(t, db, &PluggableSearchPerson{Name: "Amy", Age: 20})

			resp := search(t, "admin_views_pluggablesearchperson_changelist", "Bob")
			// confirm the search returned one object
			djangotest.AssertContains(t, resp, "\n  1 pluggable search person\n")
			djangotest.AssertContains(t, resp, "Bob")

			resp = search(t, "admin_views_pluggablesearchperson_changelist", "20")
			// confirm the search returned one object
			djangotest.AssertContains(t, resp, "\n  1 pluggable search person\n")
			djangotest.AssertContains(t, resp, "Amy")
		})

		t.Run("test_reset_link", func(t *testing.T) {
			// Test presence of reset link in search bar ("1 result (_x
			// total_)").
			resp := search(t, "admin_views_person_changelist", "Gui")
			djangotest.AssertContains(t, resp, `<span class="small quiet">1 result (<a href="?">6 total</a>)</span>`, djangotest.HTML())
		})

		t.Run("test_no_total_count", func(t *testing.T) {
			// #8408 -- "Show all" should be displayed instead of the total
			// count if ModelAdmin.show_full_result_count is False.
			resp := search(t, "admin_views_searchrecommendation_changelist", "bar")
			djangotest.AssertContains(t, resp, `<span class="small quiet">1 result (<a href="?">Show all</a>)</span>`, djangotest.HTML())
			djangotest.AssertEqual(t, ctxVal(t, resp, "show_admin_actions"), any(true))
		})

		t.Run("test_search_with_spaces", func(t *testing.T) {
			for _, tc := range []struct {
				search string
				hits   int
			}{
				{`"John Doe"`, 1},
				{`'John Doe'`, 1},
				{`John Doe`, 0},
				{`"John Doe" John`, 1},
				{`'John Doe' John`, 1},
				{`John Doe John`, 0},
				{`"John Do"`, 1},
				{`'John Do'`, 1},
				{`'John O'Hara'`, 0},
				{`'John O\'Hara'`, 1},
				{`"John O"Hara"`, 0},
				{`"John O\"Hara"`, 1},
			} {
				t.Run(tc.search, func(t *testing.T) {
					resp := search(t, "admin_views_person_changelist", tc.search)
					djangotest.AssertContains(t, resp, fmt.Sprintf("\n  %d person", tc.hits))
				})
			}
		})
	})
}

// inlinePermsModels returns the models of the inline permission tests.
func inlinePermsModels() []any {
	return append(adminViewsModels(), djangotest.App("blog", &SectionedPost{}))
}

// inlinePermsEnv registers Section with SectionedPost as its inline, creates
// the users of AdminViewPermissionsTest, lets the view user view the posts
// and creates three posts in s1.
//
// Go: SectionedPost stands in for Article in the inline of Section, since
// the shared Article has no section; its inline prefix is
// "sectionedpost_set".
func inlinePermsEnv(t *testing.T, db *orm.DB, inline admin.InlineModelAdmin) (*adminTestEnv, *permUsers, []*SectionedPost) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[Section](site, admin.ModelAdmin{
			Inlines: []admin.Inline{admin.TabularInline[Section, SectionedPost](inline)},
		})
	})
	u := setupPermFixture(t, db, env)
	grantPerm(t, db, u.viewUser, "blog", "view_sectionedpost")
	posts := make([]*SectionedPost, 0, 3)
	for _, title := range []string{"Middle content", "Oldest content", "Newest content"} {
		p := &SectionedPost{Title: title}
		p.Section.SetPK(u.s1.ID)
		posts = append(posts, mustCreate(t, db, p))
	}
	return env, u, posts
}

// assertInlineForms checks that resp has one inline whose formset has n
// forms, Django's len(response.context["inline_admin_formsets"]) and
// len(formset.forms).
func assertInlineForms(t *testing.T, resp *djangotest.Response, n int) {
	t.Helper()
	djangotest.AssertEqual(t, len(inlineSets(t, resp)), 1)
	djangotest.AssertEqual(t, len(inlineFormSet(t, resp, 0)["forms"].([]any)), n)
}

// sectionedPostCount returns the number of SectionedPost rows.
func sectionedPostCount(t *testing.T, db *orm.DB) int64 {
	t.Helper()
	n, err := orm.Query[SectionedPost](db).Count(context.Background())
	if err != nil {
		t.Fatalf("Count(SectionedPost): %v", err)
	}
	return n
}

// sectionName returns the name of the section with the primary key id.
func sectionName(t *testing.T, db *orm.DB, id int64) string {
	t.Helper()
	s, err := orm.Query[Section](db).Get(context.Background(), "pk", id)
	if err != nil {
		t.Fatalf("Get(Section %d): %v", id, err)
	}
	return s.Name
}

// Go: a hook of the inline stands in for the mock of
// InlineModelAdmin.has_change_permission. The number of its calls depends
// on the Go admin, so the test checks that every call got no object, where
// Django checks for exactly two.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_add_view_with_view_only_inlines
func TestAddViewWithViewOnlyInlines(t *testing.T) {
	djangotest.EachDB(t, inlinePermsModels(), func(t *testing.T, db *orm.DB) {
		var calls []any
		env, u, _ := inlinePermsEnv(t, db, admin.InlineModelAdmin{
			HasChangePermission: func(_ *http.Request, obj any) bool {
				calls = append(calls, obj)
				return true
			},
		})
		// User with add permission to a section but view-only for inlines.
		grantPerm(t, db, u.viewUser, "admin_views", "add_section")
		env.client.ForceLogin(u.viewUser)
		// Valid POST creates a new section.
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_section_add"), url.Values{
			"name":                            {"New obj"},
			"sectionedpost_set-TOTAL_FORMS":   {"0"},
			"sectionedpost_set-INITIAL_FORMS": {"0"},
		})
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:index"))
		latest, err := orm.Query[Section](db).Latest(context.Background(), "id")
		if err != nil {
			t.Fatalf("Latest(Section): %v", err)
		}
		djangotest.AssertEqual(t, latest.Name, "New obj")
		// InlineModelAdmin.has_change_permission()'s obj argument is always
		// None during object add.
		if len(calls) == 0 {
			t.Fatal("the inline's HasChangePermission was not called")
		}
		for i, obj := range calls {
			if obj != nil {
				t.Errorf("call %d got obj %v, want nil", i, obj)
			}
		}
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_only_inlines
func TestChangeViewWithViewOnlyInlines(t *testing.T) {
	djangotest.EachDB(t, inlinePermsModels(), func(t *testing.T, db *orm.DB) {
		env, u, _ := inlinePermsEnv(t, db, admin.InlineModelAdmin{})
		// User with change permission to a section but view-only for
		// inlines.
		grantPerm(t, db, u.viewUser, "admin_views", "change_section")
		env.client.ForceLogin(u.viewUser)
		changeURL := mustReverse(t, env.router, "admin:admin_views_section_change", u.s1.ID)
		// GET shows inlines.
		resp := env.client.Get(changeURL)
		assertInlineForms(t, resp, 3)
		// Valid POST changes the name.
		data := url.Values{
			"name":                            {"Can edit name with view-only inlines"},
			"sectionedpost_set-TOTAL_FORMS":   {"3"},
			"sectionedpost_set-INITIAL_FORMS": {"3"},
		}
		resp = env.client.Post(changeURL, data)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_section_changelist"))
		djangotest.AssertEqual(t, sectionName(t, db, u.s1.ID), data.Get("name"))
		// Invalid POST reshows inlines.
		data.Del("name")
		resp = env.client.Post(changeURL, data)
		djangotest.AssertStatus(t, resp, http.StatusOK)
		assertInlineForms(t, resp, 3)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_only_last_inline
func TestChangeViewWithViewOnlyLastInline(t *testing.T) {
	djangotest.EachDB(t, inlinePermsModels(), func(t *testing.T, db *orm.DB) {
		env, u, _ := inlinePermsEnv(t, db, admin.InlineModelAdmin{})
		grantPerm(t, db, u.viewUser, "admin_views", "view_section")
		env.client.ForceLogin(u.viewUser)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_section_change", u.s1.ID))
		assertInlineForms(t, resp, 3)
		// The last inline is not marked as empty.
		djangotest.AssertContains(t, resp, `id="sectionedpost_set-2"`)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_and_add_inlines
func TestChangeViewWithViewAndAddInlines(t *testing.T) {
	djangotest.EachDB(t, inlinePermsModels(), func(t *testing.T, db *orm.DB) {
		env, u, _ := inlinePermsEnv(t, db, admin.InlineModelAdmin{})
		// User has view and add permissions on the inline model.
		grantPerm(t, db, u.viewUser, "admin_views", "change_section")
		grantPerm(t, db, u.viewUser, "blog", "add_sectionedpost")
		env.client.ForceLogin(u.viewUser)
		changeURL := mustReverse(t, env.router, "admin:admin_views_section_change", u.s1.ID)
		// GET shows inlines.
		resp := env.client.Get(changeURL)
		assertInlineForms(t, resp, 6)
		// Valid POST creates a new post.
		data := url.Values{
			"name":                            {"Can edit name with view-only inlines"},
			"sectionedpost_set-TOTAL_FORMS":   {"6"},
			"sectionedpost_set-INITIAL_FORMS": {"3"},
			"sectionedpost_set-3-id":          {""},
			"sectionedpost_set-3-title":       {"A title"},
			"sectionedpost_set-3-section":     {strconv.FormatInt(u.s1.ID, 10)},
		}
		resp = env.client.Post(changeURL, data)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_section_changelist"))
		djangotest.AssertEqual(t, sectionName(t, db, u.s1.ID), data.Get("name"))
		djangotest.AssertEqual(t, sectionedPostCount(t, db), 4)
		// Invalid POST reshows inlines.
		data.Del("name")
		resp = env.client.Post(changeURL, data)
		djangotest.AssertStatus(t, resp, http.StatusOK)
		assertInlineForms(t, resp, 6)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_change_view_with_view_and_delete_inlines
func TestChangeViewWithViewAndDeleteInlines(t *testing.T) {
	djangotest.EachDB(t, inlinePermsModels(), func(t *testing.T, db *orm.DB) {
		env, u, posts := inlinePermsEnv(t, db, admin.InlineModelAdmin{})
		// User has view and delete permissions on the inline model.
		grantPerm(t, db, u.viewUser, "admin_views", "change_section")
		env.client.ForceLogin(u.viewUser)
		changeURL := mustReverse(t, env.router, "admin:admin_views_section_change", u.s1.ID)
		data := url.Values{
			"name":                            {"Name is required."},
			"sectionedpost_set-TOTAL_FORMS":   {"6"},
			"sectionedpost_set-INITIAL_FORMS": {"3"},
			"sectionedpost_set-0-id":          {strconv.FormatInt(posts[0].ID, 10)},
			"sectionedpost_set-0-DELETE":      {"on"},
		}
		// Inline POST details are ignored without delete permission.
		resp := env.client.Post(changeURL, data)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_section_changelist"))
		djangotest.AssertEqual(t, sectionedPostCount(t, db), 3)
		// Deletion successful when delete permission is added.
		grantPerm(t, db, u.viewUser, "blog", "delete_sectionedpost")
		resp = env.client.Post(changeURL, data)
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_section_changelist"))
		djangotest.AssertEqual(t, sectionedPostCount(t, db), 2)
	})
}

// CondArticle stands in for the section and sub_section keys of
// tests/admin_views/models.py::Article, which the shared Article of the
// package does not have.
type CondArticle struct {
	ID         int64
	Title      string          `orm:"max_length=100"`
	Section    orm.FK[Section] `orm:"null;blank;on_delete=cascade"`
	SubSection orm.FK[Section] `orm:"null;blank;on_delete=set_null;related_name=+"`
}

// condArticleEnv registers CondArticle and Section and logs in a staff user
// with the add permission for articles, Django's adduser.
func condArticleEnv(t *testing.T, db *orm.DB) (*adminTestEnv, *auth.User) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[CondArticle](site, admin.ModelAdmin{})
		admin.Register[Section](site, admin.ModelAdmin{})
	})
	adduser := createTestUser(t, db, "adduser", "secret", true, false)
	grantPerm(t, db, adduser, "admin_views", "add_condarticle")
	env.client.ForceLogin(adduser)
	return env, adduser
}

// condArticleModels returns the models of the conditional link tests.
func condArticleModels() []any {
	return append(adminViewsModels(), djangotest.App("admin_views", &CondArticle{}))
}

// Go: the article is CondArticle, so the add page is
// admin_views_condarticle_add. Django's checks of the can_change_related and
// can_delete_related attributes of the widget are left out; the links they
// control are checked on the page.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_add_section_link
// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_change_section_link
// Ported from Django: tests/admin_views/tests.py::AdminViewPermissionsTest.test_conditionally_show_delete_section_link
func TestConditionallyShowSectionLinks(t *testing.T) {
	for _, tc := range []struct {
		name, codename, link string
	}{
		// The foreign key widget should only show the "add related" button
		// if the user has permission to add that related item.
		{"test_conditionally_show_add_section_link", "add_section", "add_id_section"},
		// The foreign key widget should only show the "change related"
		// button if the user has permission to change that related item.
		{"test_conditionally_show_change_section_link", "change_section", "change_id_section"},
		// The foreign key widget should only show the "delete related"
		// button if the user has permission to delete that related item.
		{"test_conditionally_show_delete_section_link", "delete_section", "delete_id_sub_section"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			djangotest.EachDB(t, condArticleModels(), func(t *testing.T, db *orm.DB) {
				env, adduser := condArticleEnv(t, db)
				addURL := mustReverse(t, env.router, "admin:admin_views_condarticle_add")
				// The user can't use sections yet, so they shouldn't see the
				// link.
				resp := env.client.Get(addURL)
				djangotest.AssertNotContains(t, resp, tc.link)
				// Allow the user to use sections too. Now they can see the
				// link.
				grantPerm(t, db, adduser, "admin_views", tc.codename)
				resp = env.client.Get(addURL)
				djangotest.AssertContains(t, resp, tc.link)
			})
		})
	}
}

// UserProxy stands in for tests/admin_views/models.py::UserProxy.
type UserProxy struct{ auth.User }

// Meta makes UserProxy a proxy of auth.User.
func (UserProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Go: auth.User.DateJoined has no default, so the row of setUpTestData sets
// it, and is_active, to what Django's defaults give.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_add
// Ported from Django: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_view
// Ported from Django: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_change
// Ported from Django: tests/admin_views/tests.py::AdminViewProxyModelPermissionsTests.test_delete
func TestAdminViewProxyModelPermissions(t *testing.T) {
	models := append(adminViewsModels(), djangotest.App("admin_views", &UserProxy{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[UserProxy](site, admin.ModelAdmin{})
		})
		users := map[string]*auth.User{}
		for _, action := range []string{"view", "add", "change", "delete"} {
			u := createTestUser(t, db, action+"user", "secret", true, false)
			grantPerm(t, db, u, "admin_views", action+"_userproxy")
			users[action] = u
		}
		userProxy := mustCreate(t, db, &UserProxy{User: auth.User{
			Username: "user_proxy", Password: "secret", IsActive: true, DateJoined: time.Now().UTC(),
		}})
		exists := func(t *testing.T, args ...any) bool {
			t.Helper()
			ok, err := orm.Query[UserProxy](db).Filter(args...).Exists(ctx)
			if err != nil {
				t.Fatalf("Exists(UserProxy): %v", err)
			}
			return ok
		}

		t.Run("test_add", func(t *testing.T) {
			env.client.ForceLogin(users["add"])
			resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_userproxy_add"), url.Values{
				"username":      {"can_add"},
				"password":      {"secret"},
				"date_joined_0": {"2019-01-15"},
				"date_joined_1": {"16:59:10"},
			}, djangotest.Follow())
			djangotest.AssertStatus(t, resp, http.StatusOK)
			djangotest.AssertEqual(t, exists(t, "username", "can_add"), true)
		})

		t.Run("test_view", func(t *testing.T) {
			env.client.ForceLogin(users["view"])
			resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_userproxy_changelist"))
			djangotest.AssertContains(t, resp, "<h1>Select user proxy to view</h1>")
			resp = env.client.Get(mustReverse(t, env.router, "admin:admin_views_userproxy_change", userProxy.ID))
			djangotest.AssertContains(t, resp, "<h1>View user proxy</h1>")
			djangotest.AssertContains(t, resp, `<div class="readonly">user_proxy</div>`)
		})

		t.Run("test_change", func(t *testing.T) {
			env.client.ForceLogin(users["change"])
			changeURL := mustReverse(t, env.router, "admin:admin_views_userproxy_change", userProxy.ID)
			resp := env.client.Post(changeURL, url.Values{
				"password":      {userProxy.Password},
				"username":      {userProxy.Username},
				"date_joined_0": {userProxy.DateJoined.Format(time.DateOnly)},
				"date_joined_1": {userProxy.DateJoined.Format(time.TimeOnly)},
				"first_name":    {"first_name"},
			})
			djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_userproxy_changelist"))
			got, err := orm.Query[UserProxy](db).Get(ctx, "pk", userProxy.ID)
			if err != nil {
				t.Fatalf("Get(UserProxy): %v", err)
			}
			djangotest.AssertEqual(t, got.FirstName, "first_name")
		})

		t.Run("test_delete", func(t *testing.T) {
			env.client.ForceLogin(users["delete"])
			deleteURL := mustReverse(t, env.router, "admin:admin_views_userproxy_delete", userProxy.ID)
			resp := env.client.Post(deleteURL, url.Values{"post": {"yes"}}, djangotest.Follow())
			djangotest.AssertStatus(t, resp, http.StatusOK)
			djangotest.AssertEqual(t, exists(t, "pk", userProxy.ID), false)
		})
	})
}

// Go: the site "admin2" of tests/admin_views/customadmin.py registers User
// with UserLimitedAdmin, whose queryset leaves out the superusers.
//
// Ported from Django: tests/admin_views/tests.py::ReadonlyTest.test_user_password_change_limited_queryset
func TestUserPasswordChangeLimitedQueryset(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.Name = "admin2"
			// UserLimitedAdmin
			ma := admin.UserAdmin(db)
			ma.GetQueryset = func(*http.Request) orm.AnyQuerySet {
				return orm.DefaultQuery[auth.User](db).Filter("is_superuser", false)
			}
			admin.Register[auth.User](site, ma)
		})
		su := createTestUser(t, db, "super", "secret", true, true)
		env.client.ForceLogin(su)
		resp := env.client.Get(mustReverse(t, env.router, "admin2:auth_user_password_change", su.ID))
		djangotest.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// PlotProxy stands in for tests/admin_views/models.py::PlotProxy.
type PlotProxy struct{ Plot }

// Meta makes PlotProxy a proxy of Plot.
func (PlotProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// adminReadonlyField returns the read-only field name of the adminform of
// resp, Django's ReadonlyTest.get_admin_readonly_field.
func adminReadonlyField(t *testing.T, resp *djangotest.Response, name string) map[string]any {
	t.Helper()
	for _, fieldset := range maps(ctxVal(t, resp, "adminform")) {
		for _, line := range maps(fieldset["lines"]) {
			for _, item := range maps(line["items"]) {
				if item["name"] == name {
					return item
				}
			}
		}
	}
	t.Fatalf("adminform has no field %q", name)
	return nil
}

// Ported from Django: tests/admin_views/tests.py::ReadonlyTest.test_readonly_onetoone_backwards_ref
func TestReadonlyOnetooneBackwardsRef(t *testing.T) {
	models := append(deletedObjectsModels(), djangotest.App("admin_views", &PlotProxy{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			registerDeletedObjectsModels(site)
			// PlotReadonlyAdmin
			admin.Register[PlotProxy](site, admin.ModelAdmin{ReadonlyFields: []string{"plotdetails"}})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))

		// Can reference a reverse OneToOneField in
		// ModelAdmin.readonly_fields.
		v1 := mustCreate(t, db, &Villain{Name: "Adam"})
		pl := &Plot{Name: "Test Plot"}
		pl.TeamLeader.SetPK(v1.ID)
		pl.Contact.SetPK(v1.ID)
		mustCreate(t, db, pl)
		pd := &PlotDetails{Details: "Brand New Plot"}
		pd.Plot.SetPK(pl.ID)
		mustCreate(t, db, pd)

		changeURL := mustReverse(t, env.router, "admin:admin_views_plotproxy_change", pl.ID)
		resp := env.client.Get(changeURL)
		field := adminReadonlyField(t, resp, "plotdetails")
		pdURL := mustReverse(t, env.router, "admin:admin_views_plotdetails_change", pd.ID)
		djangotest.AssertEqual(t, fmt.Sprint(field["contents"]), fmt.Sprintf(`<a href="%s">Brand New Plot</a>`, pdURL))

		// The reverse relation also works if the OneToOneField is null.
		pd.Plot.SetKey(nil)
		if err := orm.Query[PlotDetails](db).Save(context.Background(), pd); err != nil {
			t.Fatalf("Save(PlotDetails): %v", err)
		}
		resp = env.client.Get(changeURL)
		field = adminReadonlyField(t, resp, "plotdetails")
		djangotest.AssertEqual(t, fmt.Sprint(field["contents"]), "-") // default empty value
	})
}

// FieldOverridePost stands in for
// tests/admin_views/models.py::FieldOverridePost.
type FieldOverridePost struct{ ROPost }

// Meta makes FieldOverridePost a proxy of ROPost.
func (FieldOverridePost) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Go: FieldOverridePostAdmin is PostAdmin with the labels and help texts of
// FieldOverridePostForm as form options. LinkInline has ROPost as its parent
// type and is left out, and the coolness column reads the proxy.
//
// Ported from Django: tests/admin_views/tests.py::ReadonlyTest.test_readonly_field_overrides
func TestReadonlyFieldOverrides(t *testing.T) {
	models := append(readonlyModels(), djangotest.App("admin_views", &FieldOverridePost{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			// FieldOverridePostAdmin
			ma := roPostAdmin()
			ma.Inlines = nil
			ma.DisplayColumns["coolness"] = admin.DisplayColumn{Value: func(obj any) any {
				if p := obj.(*FieldOverridePost); p.ID != 0 {
					return fmt.Sprintf("%d amount of cool.", p.ID)
				}
				return "Unknown coolness."
			}}
			// FieldOverridePostForm
			ma.FormOptions = []forms.ModelFormOption{
				forms.WithHelpText("posted", "Overridden help text for the date"),
				forms.WithLabel("public", "Overridden public label"),
			}
			admin.Register[FieldOverridePost](site, ma)
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))

		// Regression test for #22087 - ModelForm Meta overrides are ignored
		// by AdminReadonlyField
		p := mustCreate(t, db, &FieldOverridePost{ROPost: ROPost{Title: "Test Post", Content: "Test Content"}})
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_fieldoverridepost_change", p.ID))
		djangotest.AssertContains(t, resp,
			`<div class="help"><div>Overridden help text for the date</div></div>`, djangotest.HTML())
		djangotest.AssertContains(t, resp,
			`<label for="id_public">Overridden public label:</label>`, djangotest.HTML())
		djangotest.AssertNotContains(t, resp, "Some help text for the date (with Unicode ŠĐĆŽćžšđ)")
	})
}
