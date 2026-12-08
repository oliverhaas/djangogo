package admin_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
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
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/views"
)

// Models ported from tests/admin_changelist/models.py.

type CLParent struct {
	ID   int64
	Name string `orm:"max_length=128"`
}

func (p CLParent) String() string { return p.Name }

func (CLParent) Meta() orm.Meta {
	return orm.Meta{VerboseName: "parent", VerboseNamePlural: "parents"}
}

type CLChild struct {
	ID       int64
	Parent   orm.FK[CLParent] `orm:"null;blank;related_name=children;related_query_name=child"`
	Name     string           `orm:"max_length=30;blank"`
	Age      *int64           `orm:"null;blank"`
	IsActive bool
}

func (c CLChild) String() string { return c.Name }

func (CLChild) Meta() orm.Meta {
	return orm.Meta{VerboseName: "child", VerboseNamePlural: "children"}
}

type CLGrandChild struct {
	ID     int64
	Parent orm.FK[CLChild] `orm:"null;blank"`
	Name   string          `orm:"max_length=30;blank"`
}

func (g CLGrandChild) String() string { return g.Name }

// HTML is the __html__ of Django's GrandChild.
func (g CLGrandChild) HTML() string { return `<h2 class="main">` + g.Name + `</h2>` }

func (CLGrandChild) Meta() orm.Meta {
	return orm.Meta{VerboseName: "grand child", VerboseNamePlural: "grand children"}
}

type CLGenre struct {
	ID   int64
	Name string `orm:"max_length=20"`
	URL  string `orm:"type=url;blank"`
}

func (g CLGenre) String() string { return g.Name }

func (CLGenre) Meta() orm.Meta {
	return orm.Meta{VerboseName: "genre", VerboseNamePlural: "genres"}
}

type CLBand struct {
	ID          int64
	Name        string           `orm:"max_length=20"`
	NrOfMembers int64            `orm:"verbose_name=number of members"`
	Genres      orm.M2M[CLGenre] `orm:"blank"`
}

func (b CLBand) String() string { return b.Name }

func (CLBand) Meta() orm.Meta {
	return orm.Meta{VerboseName: "band", VerboseNamePlural: "bands"}
}

type CLMusician struct {
	ID   int64
	Name string `orm:"max_length=30"`
	Age  *int64 `orm:"null;blank"`
}

func (m CLMusician) String() string { return m.Name }

type CLGroup struct {
	ID      int64
	Name    string              `orm:"max_length=30"`
	Members orm.M2M[CLMusician] `orm:"through=CLMembership"`
}

func (g CLGroup) String() string { return g.Name }

func (CLGroup) Meta() orm.Meta {
	return orm.Meta{VerboseName: "group", VerboseNamePlural: "groups"}
}

type CLConcert struct {
	ID    int64
	Name  string          `orm:"max_length=30"`
	Group orm.FK[CLGroup] `orm:"related_query_name=concert"`
}

func (c CLConcert) String() string { return c.Name }

func (CLConcert) Meta() orm.Meta {
	return orm.Meta{VerboseName: "concert", VerboseNamePlural: "concerts"}
}

type CLMembership struct {
	ID    int64
	Music orm.FK[CLMusician] `orm:"on_delete=cascade"`
	Group orm.FK[CLGroup]    `orm:"on_delete=cascade"`
	Role  string             `orm:"max_length=15"`
}

// CLSwallow is tests/admin_changelist/models.py::Swallow. Go: the key is
// an integer id in place of a uuid; the RelCache holds the reverse
// one-to-one relation of CLSwallowOneToOne.
type CLSwallow struct {
	orm.RelCache
	ID     int64
	Origin string `orm:"max_length=255"`
	Load   float64
	Speed  float64
}

func (s CLSwallow) String() string { return s.Origin }

func (CLSwallow) Meta() orm.Meta {
	return orm.Meta{
		Ordering:          []string{"speed", "load"},
		VerboseName:       "swallow",
		VerboseNamePlural: "swallows",
	}
}

type CLSwallowOneToOne struct {
	ID      int64
	Swallow orm.O2O[CLSwallow] `orm:"on_delete=cascade"`
}

type CLUnorderedObject struct {
	ID   int64
	Bool bool
}

func (u CLUnorderedObject) String() string { return fmt.Sprintf("UnorderedObject (%d)", u.ID) }

type CLOrderedObject struct {
	ID     int64
	Name   string `orm:"max_length=255;blank"`
	Bool   bool
	Number int64
}

func (o CLOrderedObject) String() string { return o.Name }

func (CLOrderedObject) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"number"}}
}

type CLQuartet struct {
	CLGroup       `orm:"parent_link=clgroup_ptr"`
	PlaysWeddings *bool `orm:"null"`
}

type CLMixedFields struct {
	ID          int64
	Name        string `orm:"max_length=50;blank"`
	ChoiceField int64
}

func (m CLMixedFields) String() string { return m.Name }

func (CLMixedFields) Meta() orm.Meta {
	return orm.Meta{
		Choices: map[string][]orm.Choice{
			"ChoiceField": {
				orm.ChoiceOf(int64(1), "First Choice"),
				orm.ChoiceOf(int64(2), "Second Choice"),
			},
		},
	}
}

type CLChordsMusician struct {
	CLMusician `orm:"parent_link=clmusician_ptr"`
}

// CLChordsBand is tests/admin_changelist/models.py::ChordsBand. Go: its
// label is the name, so that the page shows a text the tests can find.
type CLChordsBand struct {
	ID      int64
	Name    string                    `orm:"max_length=30"`
	Members orm.M2M[CLChordsMusician] `orm:"through=CLInvitation"`
}

func (b CLChordsBand) String() string { return b.Name }

type CLInvitation struct {
	ID         int64
	Player     orm.FK[CLChordsMusician] `orm:"on_delete=cascade"`
	Band       orm.FK[CLChordsBand]     `orm:"on_delete=cascade"`
	Instrument string                   `orm:"max_length=15"`
}

type CLEvent struct {
	ID   int64
	Date orm.Date `orm:"column=event_date"`
}

type CLCharPK struct {
	CharPK string `orm:"pk;max_length=100"`
}

// CLCustomIDUser is a model whose primary key is not named ID, Django's
// CustomIdUser.
type CLCustomIDUser struct {
	UUID int64 `orm:"pk"`
}

func changelistModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_changelist",
			&CLParent{},
			&CLChild{},
			&CLGrandChild{},
			&CLGenre{},
			&CLBand{},
			&CLMusician{},
			&CLGroup{},
			&CLConcert{},
			&CLMembership{},
			&CLSwallow{},
			&CLSwallowOneToOne{},
			&CLUnorderedObject{},
			&CLOrderedObject{},
			&CLQuartet{},
			&CLMixedFields{},
			&CLChordsMusician{},
			&CLChordsBand{},
			&CLInvitation{},
			&CLEvent{},
			&CLCharPK{},
			&CLCustomIDUser{},
		),
	}
}

func int64Ptr(v int64) *int64 { return &v }
func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_default_str_column_is_not_sortable
func TestDefaultStrColumnIsNotSortable(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		_ = orm.Query[CLGrandChild](db).Create(context.Background(), &CLGrandChild{Name: "Grandchild"})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGrandChild](site, admin.ModelAdmin{
				ListDisplay: []string{"__str__"},
			})
		})
		env.client.ForceLogin(super)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_changelist"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertContains(t, resp, `<th scope="col" class="column-__str__">`)
		djangotest.AssertNotContains(t, resp, `<th scope="col" class="sortable column-__str__">`)
	})
}

// bandHeaders renders the band changelist of one band under ordering and
// returns the page, whose column headers show the sort arrows.
func bandHeaders(t *testing.T, db *orm.DB, ordering []any) *djangotest.Response {
	t.Helper()
	super := createTestUser(t, db, "super", "secret", true, true)
	if err := orm.Query[CLBand](db).Create(context.Background(), &CLBand{Name: "Pink Floyd", NrOfMembers: 4}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[CLBand](site, admin.ModelAdmin{
			ListDisplay:   []string{"name", "genres", "nr_of_members"},
			OrderingExprs: ordering,
		})
	})
	env.client.ForceLogin(super)
	resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clband_changelist"))
	djangotest.AssertStatus(t, resp, http.StatusOK)
	return resp
}

// Django reads ChangeList.get_ordering_field_columns; the port reads the sort
// arrows of the column headers, which it feeds. Django's check admin.E109
// rejects the many-to-many genres in list_display, and the Go admin leaves
// that column out, so the port checks the other two.
//
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_specified_ordering_by_f_expression
func TestSpecifiedOrderingByFExpression(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		resp := bandHeaders(t, db, []any{
			orm.F("nr_of_members").Desc().NullsLast(),
			orm.Upper(orm.F("name")).Asc(),
			orm.F("genres").Asc(),
		})
		djangotest.AssertContains(t, resp, `class="sortable column-nr_of_members sorted descending"`)
		djangotest.AssertContains(t, resp, `class="sortable column-name"`)
	})
}

// Django reads ChangeList.get_ordering_field_columns; the port reads the sort
// arrows of the column headers, which it feeds. Django's check admin.E109
// rejects the many-to-many genres in list_display, and the Go admin leaves
// that column out, so the port checks the other two.
//
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_specified_ordering_by_f_expression_without_asc_desc
func TestSpecifiedOrderingByFExpressionWithoutAscDesc(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		resp := bandHeaders(t, db, []any{orm.F("nr_of_members"), orm.Upper("name"), orm.F("genres")})
		djangotest.AssertContains(t, resp, `class="sortable column-nr_of_members sorted ascending"`)
		djangotest.AssertContains(t, resp, `class="sortable column-name"`)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_many_search_terms
func TestManySearchTerms(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "Mary"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c1 := &CLChild{Name: "Danielle"}
		c1.Parent.SetPK(p.ID)
		c2 := &CLChild{Name: "Daniel"}
		c2.Parent.SetPK(p.ID)
		_ = orm.Query[CLChild](db).Create(ctx, c1)
		_ = orm.Query[CLChild](db).Create(ctx, c2)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLParent](site, admin.ModelAdmin{
				ListDisplay:  []string{"name"},
				SearchFields: []string{"child__name"},
			})
		})
		env.client.ForceLogin(super)

		q := strings.Repeat("daniel ", 20)
		urlStr := mustReverse(t, env.router, "admin:admin_changelist_clparent_changelist")
		resp := env.client.Get(urlStr, djangotest.Query(url.Values{"q": {q}}))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_related_field_multiple_search_terms
func TestRelatedFieldMultipleSearchTerms(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "Mary"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c1 := &CLChild{Name: "Danielle", Age: int64Ptr(18)}
		c1.Parent.SetPK(p.ID)
		c2 := &CLChild{Name: "Daniel", Age: int64Ptr(19)}
		c2.Parent.SetPK(p.ID)
		_ = orm.Query[CLChild](db).Create(ctx, c1)
		_ = orm.Query[CLChild](db).Create(ctx, c2)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLParent](site, admin.ModelAdmin{
				ListDisplay:  []string{"name"},
				SearchFields: []string{"child__name", "child__age"},
			})
		})
		env.client.ForceLogin(super)

		urlStr := mustReverse(t, env.router, "admin:admin_changelist_clparent_changelist")
		resp := env.client.Get(urlStr, djangotest.Query(url.Values{"q": {"danielle 19"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		resp = env.client.Get(urlStr, djangotest.Query(url.Values{"q": {"daniel 19"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_empty_changelist_value
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_empty_changelist_value_blank_string
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_set_empty_value_display_on_admin_site
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_set_empty_value_display_in_model_admin
func TestResultListEmptyValueDisplay(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		child := &CLChild{Name: ""}
		_ = orm.Query[CLChild](db).Create(ctx, child)

		// Default "-" for blank string and NULL FK.
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent"},
			})
		})
		env.client.ForceLogin(super)
		urlStr := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		changeURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_change", child.ID)
		resp := env.client.Get(urlStr)
		djangotest.AssertContains(t, resp, `<a href="`+changeURL+`">-</a>`)
		djangotest.AssertContains(t, resp, `<td class="field-parent nowrap">-</td>`)

		// Site-level EmptyValueDisplay.
		envSite := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.EmptyValueDisplay = "???"
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent"},
			})
		})
		envSite.client.ForceLogin(super)
		resp = envSite.client.Get(mustReverse(t, envSite.router, "admin:admin_changelist_clchild_changelist"))
		djangotest.AssertContains(t, resp, `<td class="field-parent nowrap">???</td>`)

		// ModelAdmin-level and per-column EmptyValueDisplay.
		envMA := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:       []string{"name", "age_display", "age"},
				EmptyValueDisplay: "-empty-",
				DisplayColumns: map[string]admin.DisplayColumn{
					"age_display": {
						Description: "Age display",
						EmptyValue:  "&dagger;",
						Value: func(obj any) any {
							c := obj.(*CLChild)
							if c.Age == nil {
								return nil
							}
							return *c.Age
						},
					},
				},
			})
		})
		envMA.client.ForceLogin(super)
		resp = envMA.client.Get(mustReverse(t, envMA.router, "admin:admin_changelist_clchild_changelist"))
		djangotest.AssertContains(t, resp, `<td class="field-age_display">&amp;dagger;</td>`)
		djangotest.AssertContains(t, resp, `<td class="field-age">-empty-</td>`)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_html
func TestResultListHTML(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "parent"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c := &CLChild{Name: "name"}
		c.Parent.SetPK(p.ID)
		_ = orm.Query[CLChild](db).Create(ctx, c)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent"},
			})
		})
		env.client.ForceLogin(super)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		changeURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_change", c.ID)
		djangotest.AssertContains(t, resp,
			`<input type="checkbox" id="action-toggle" aria-label="Select all objects on this page for an action">`,
			djangotest.HTML(),
		)
		djangotest.AssertContains(t, resp,
			`<td class="action-checkbox"><input type="checkbox" name="_selected_action" value="`+strconv.FormatInt(c.ID, 10)+`" class="action-select" aria-label="Select this object for an action - name"></td>`,
			djangotest.HTML(),
		)
		djangotest.AssertContains(t, resp,
			`<th class="field-name"><a href="`+changeURL+`">name</a></th>`,
			djangotest.HTML(),
		)
		djangotest.AssertContains(t, resp, `<td class="field-parent nowrap">parent</td>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_m2m_in_list_filter
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_non_unique_related_object_in_list_filter
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_non_unique_related_object_in_search_fields
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_many_to_many_at_second_level_in_search_fields
func TestDistinctForMultiValuedRelations(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)

		// Reverse FK duplicates in filter and search.
		p := &CLParent{Name: "Mary"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c1 := &CLChild{Name: "Daniel"}
		c1.Parent.SetPK(p.ID)
		c2 := &CLChild{Name: "Danielle"}
		c2.Parent.SetPK(p.ID)
		c3 := &CLChild{Name: "Daniel"}
		c3.Parent.SetPK(p.ID)
		for _, c := range []*CLChild{c1, c2, c3} {
			_ = orm.Query[CLChild](db).Create(ctx, c)
		}

		// M2M at second level behind FK in search.
		vox := &CLMusician{Name: "Vox"}
		_ = orm.Query[CLMusician](db).Create(ctx, vox)
		vox2 := &CLMusician{Name: "Vox Junior"}
		_ = orm.Query[CLMusician](db).Create(ctx, vox2)
		grp := &CLGroup{Name: "The Hype"}
		_ = orm.Query[CLGroup](db).Create(ctx, grp)
		_ = orm.Many[CLMusician](db, grp, "members").Add(ctx, vox, vox2)
		concert := &CLConcert{Name: "Woodstock"}
		concert.Group.SetPK(grp.ID)
		_ = orm.Query[CLConcert](db).Create(ctx, concert)

		// M2M in list_filter.
		blues := &CLGenre{Name: "Blues"}
		_ = orm.Query[CLGenre](db).Create(ctx, blues)
		band := &CLBand{Name: "B.B. King Review", NrOfMembers: 11}
		_ = orm.Query[CLBand](db).Create(ctx, band)
		_ = orm.Many[CLGenre](db, band, "genres").Add(ctx, blues)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLParent](site, admin.ModelAdmin{
				ListDisplay:  []string{"name"},
				ListFilter:   []any{"child__name"},
				SearchFields: []string{"child__name"},
			})
			admin.Register[CLConcert](site, admin.ModelAdmin{
				ListDisplay:  []string{"name"},
				SearchFields: []string{"group__members__name"},
			})
			admin.Register[CLBand](site, admin.ModelAdmin{
				ListDisplay: []string{"name"},
				ListFilter:  []any{"genres"},
			})
		})
		env.client.ForceLogin(super)

		// Reverse FK list_filter deduplicates.
		resp := env.client.Get(
			mustReverse(t, env.router, "admin:admin_changelist_clparent_changelist"),
			djangotest.Query(url.Values{"child__name": {"Daniel"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))

		// Reverse FK search deduplicates.
		resp = env.client.Get(
			mustReverse(t, env.router, "admin:admin_changelist_clparent_changelist"),
			djangotest.Query(url.Values{"q": {"daniel"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))

		// Second-level M2M behind FK search deduplicates.
		resp = env.client.Get(
			mustReverse(t, env.router, "admin:admin_changelist_clconcert_changelist"),
			djangotest.Query(url.Values{"q": {"vox"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))

		// M2M filter returns 1 band.
		resp = env.client.Get(
			mustReverse(t, env.router, "admin:admin_changelist_clband_changelist"),
			djangotest.Query(url.Values{"genres__id__exact": {strconv.FormatInt(blues.ID, 10)}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_changelist_search_form_validation
func TestChangelistSearchFormValidation(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, admin.ModelAdmin{
				SearchFields: []string{"name"},
			})
		})
		env.client.ForceLogin(super)
		urlStr := mustReverse(t, env.router, "admin:admin_changelist_clconcert_changelist")

		for _, bad := range []string{"\x00", "some\x00thing"} {
			resp := env.client.Get(urlStr, djangotest.Query(url.Values{"q": {bad}}))
			djangotest.AssertStatus(t, resp, http.StatusOK)
			djangotest.AssertMessages(t, resp, []messages.Message{
				{Level: messages.LevelError, Message: "Null characters are not allowed."},
			})
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_multiple_search_fields
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_pk_in_search_fields
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_builtin_lookup_in_search_fields
func TestSearchFieldsAndPrefixes(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)

		duo := &CLGroup{Name: "Duo"}
		hype := &CLGroup{Name: "The Hype"}
		_ = orm.Query[CLGroup](db).Create(ctx, duo)
		_ = orm.Query[CLGroup](db).Create(ctx, hype)
		mary := &CLMusician{Name: "Mary Halvorson"}
		jonathan := &CLMusician{Name: "Jonathan Finlayson"}
		_ = orm.Query[CLMusician](db).Create(ctx, mary)
		_ = orm.Query[CLMusician](db).Create(ctx, jonathan)
		if err := orm.Many[CLMusician](db, duo, "members").Add(ctx, mary, jonathan); err != nil {
			t.Fatal(err)
		}

		c1 := &CLConcert{Name: "Tiny desk concert"}
		c1.Group.SetPK(duo.ID)
		c2 := &CLConcert{Name: "Woodstock concert"}
		c2.Group.SetPK(hype.ID)
		_ = orm.Query[CLConcert](db).Create(ctx, c1)
		_ = orm.Query[CLConcert](db).Create(ctx, c2)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, admin.ModelAdmin{
				SearchFields: []string{"group__name", "name"},
			})
			admin.Register[CLGroup](site, admin.ModelAdmin{
				SearchFields: []string{"name", "concert__name", "members__name"},
			})
		})
		env.client.ForceLogin(super)

		concertURL := mustReverse(t, env.router, "admin:admin_changelist_clconcert_changelist")
		groupURL := mustReverse(t, env.router, "admin:admin_changelist_clgroup_changelist")

		for _, tc := range []struct {
			q    string
			want int
		}{
			{"Duo Concert", 1},
			{"Tiny Desk Concert", 1},
			{"Concert", 2},
			{"Other Concert", 0},
			{"Duo Woodstock", 0},
		} {
			resp := env.client.Get(concertURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))

			resp = env.client.Get(groupURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}

		for _, tc := range []struct {
			q    string
			want int
		}{
			{"Finlayson Duo Tiny", 1},
			{"Finlayson", 1},
			{"Finlayson Hype", 0},
			{"Jonathan Finlayson Duo", 1},
			{"Mary Jonathan Duo", 0},
			{"Oscar Finlayson Duo", 0},
		} {
			resp := env.client.Get(groupURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}

		// Prefix "^" (istartswith) and "=" (iexact) and explicit lookup "__iexact" and "group__pk".
		envPrefixes := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, admin.ModelAdmin{
				SearchFields: []string{"^name"},
			})
			admin.Register[CLGroup](site, admin.ModelAdmin{
				SearchFields: []string{"=name"},
			})
			admin.Register[CLMusician](site, admin.ModelAdmin{
				SearchFields: []string{"name__iexact"},
			})
		})
		envPrefixes.client.ForceLogin(super)

		// ^name matches "tiny" at start, not "desk".
		resp := envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clconcert_changelist"),
			djangotest.Query(url.Values{"q": {"tiny"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
		resp = envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clconcert_changelist"),
			djangotest.Query(url.Values{"q": {"desk"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		// =name matches "duo" case-insensitively, not "du".
		resp = envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clgroup_changelist"),
			djangotest.Query(url.Values{"q": {"duo"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
		resp = envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clgroup_changelist"),
			djangotest.Query(url.Values{"q": {"du"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		// name__iexact with quoted phrase matches full name, not substring.
		resp = envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clmusician_changelist"),
			djangotest.Query(url.Values{"q": {`"mary halvorson"`}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
		resp = envPrefixes.client.Get(
			mustReverse(t, envPrefixes.router, "admin:admin_changelist_clmusician_changelist"),
			djangotest.Query(url.Values{"q": {"mary"}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		// group__pk search field.
		envPK := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, admin.ModelAdmin{
				SearchFields: []string{"group__pk"},
			})
		})
		envPK.client.ForceLogin(super)
		pkURL := mustReverse(t, envPK.router, "admin:admin_changelist_clconcert_changelist")
		resp = envPK.client.Get(pkURL, djangotest.Query(url.Values{"q": {strconv.FormatInt(hype.ID, 10)}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
		resp = envPK.client.Get(pkURL, djangotest.Query(url.Values{"q": {strconv.FormatInt(hype.ID+50, 10)}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_lookup_with_invalid_value
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_lookup_mixed_terms
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_boolean_lookup_is_case_insensitive
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_boolean_lookup_explicit_none
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_lookup_for_choices_field
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_lookup_for_boolean_field
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_exact_lookup_for_null_boolean_field
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_search_with_exact_lookup_relationship_field
func TestSearchExactLookupValidation(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)

		child := &CLChild{Name: "foo123", Age: int64Ptr(123)}
		_ = orm.Query[CLChild](db).Create(ctx, child)
		_ = orm.Query[CLChild](db).Create(ctx, &CLChild{Name: "other", Age: int64Ptr(456)})

		relChild := &CLChild{Name: "I am a child", Age: int64Ptr(11)}
		_ = orm.Query[CLChild](db).Create(ctx, relChild)
		gc := &CLGrandChild{Name: "I am a grandchild"}
		gc.Parent.SetPK(relChild.ID)
		_ = orm.Query[CLGrandChild](db).Create(ctx, gc)

		_ = orm.Query[CLOrderedObject](db).Create(ctx, &CLOrderedObject{Name: "john", Bool: true, Number: 1})
		_ = orm.Query[CLOrderedObject](db).Create(ctx, &CLOrderedObject{Name: "mary", Bool: true, Number: 2})
		_ = orm.Query[CLOrderedObject](db).Create(ctx, &CLOrderedObject{Name: "pete", Bool: false, Number: 3})

		_ = orm.Query[CLQuartet](db).Create(ctx, &CLQuartet{CLGroup: CLGroup{Name: "qnull"}, PlaysWeddings: nil})
		_ = orm.Query[CLQuartet](db).Create(ctx, &CLQuartet{CLGroup: CLGroup{Name: "qfalse"}, PlaysWeddings: boolPtr(false)})
		_ = orm.Query[CLQuartet](db).Create(ctx, &CLQuartet{CLGroup: CLGroup{Name: "qtrue"}, PlaysWeddings: boolPtr(true)})

		_ = orm.Query[CLMixedFields](db).Create(ctx, &CLMixedFields{Name: "john", ChoiceField: 1})
		_ = orm.Query[CLMixedFields](db).Create(ctx, &CLMixedFields{Name: "mary", ChoiceField: 2})

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				SearchFields: []string{"name__icontains", "age__exact"},
			})
			admin.Register[CLGrandChild](site, admin.ModelAdmin{
				SearchFields: []string{"parent__name__exact", "parent__age__exact"},
			})
			admin.Register[CLOrderedObject](site, admin.ModelAdmin{
				SearchFields: []string{"name", "bool__exact"},
			})
			admin.Register[CLQuartet](site, admin.ModelAdmin{
				SearchFields: []string{"plays_weddings__exact"},
			})
			admin.Register[CLMixedFields](site, admin.ModelAdmin{
				ListDisplay:  []string{"name", "choice_field"},
				SearchFields: []string{"name", "choice_field__exact"},
			})
		})
		env.client.ForceLogin(super)

		// Mixed terms: "foo 123" matches foo123; "xyz" matches nothing.
		childURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		resp := env.client.Get(childURL, djangotest.Query(url.Values{"q": {"foo 123"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(1))
		resp = env.client.Get(childURL, djangotest.Query(url.Values{"q": {"xyz"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		// Relationship exact lookup with quoted phrase and integer.
		gcURL := mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_changelist")
		for _, tc := range []struct {
			q    string
			want int
		}{
			{"11", 1},
			{"'I am a child'", 1},
			{"1", 0},
			{"random", 0},
		} {
			resp = env.client.Get(gcURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}

		// Non-nullable Boolean exact lookup.
		ordURL := mustReverse(t, env.router, "admin:admin_changelist_clorderedobject_changelist")
		for _, tc := range []struct {
			q    string
			want int
		}{
			{"john", 1},
			{"random", 0},
			{"true", 2},
			{"True", 2},
			{"1", 2},
			{"false", 1},
			{"FALSE", 1},
			{"0", 1},
			{"None", 0},
		} {
			resp = env.client.Get(ordURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}

		// Nullable Boolean exact lookup including explicit "None".
		qURL := mustReverse(t, env.router, "admin:admin_changelist_clquartet_changelist")
		for _, tc := range []struct {
			q    string
			want int
		}{
			{"arbitrary", 0},
			{"FALSE", 1},
			{"None", 1},
		} {
			resp = env.client.Get(qURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}

		// Choices field exact lookup and choice label display in list_display.
		mixURL := mustReverse(t, env.router, "admin:admin_changelist_clmixedfields_changelist")
		resp = env.client.Get(mixURL)
		djangotest.AssertContains(t, resp, "First Choice")
		djangotest.AssertContains(t, resp, "Second Choice")
		for _, tc := range []struct {
			q    string
			want int
		}{
			{"john", 1},
			{"1", 1},
			{"2", 1},
			{"random", 0},
		} {
			resp = env.client.Get(mixURL, djangotest.Query(url.Values{"q": {tc.q}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(tc.want))
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_pagination
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_pagination_render
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_show_all
func TestChangelistPaginationAndShowAll(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "anything"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		for i := 1; i <= 15; i++ {
			c1 := &CLChild{Name: fmt.Sprintf("name %d", i)}
			c1.Parent.SetPK(p.ID)
			c2 := &CLChild{Name: fmt.Sprintf("filtered %d", i)}
			c2.Parent.SetPK(p.ID)
			_ = orm.Query[CLChild](db).Create(ctx, c1)
			_ = orm.Query[CLChild](db).Create(ctx, c2)
		}
		for i := 1; i <= 4; i++ {
			_ = orm.Query[CLSwallow](db).Create(ctx, &CLSwallow{
				Origin: fmt.Sprintf("Swallow %d", i),
				Load:   float64(i),
				Speed:  float64(i),
			})
		}

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:    []string{"name"},
				ListPerPage:    10,
				ListMaxShowAll: 200,
			})
			admin.Register[CLSwallow](site, admin.ModelAdmin{
				ListDisplay: []string{"origin", "load", "speed"},
				ListPerPage: 3,
			})
		})
		env.client.ForceLogin(super)

		// Default queryset: 30 children, 3 pages of 10.
		childURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		resp := env.client.Get(childURL)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(30))
		djangotest.AssertEqual(t, ctxVal(t, resp, "page_count"), any(10))
		djangotest.AssertContains(t, resp, `30 children`)
		djangotest.AssertContains(t, resp, `class="showall"`)

		// Show all within ListMaxShowAll returns all 30.
		resp = env.client.Get(childURL, djangotest.Query(url.Values{"all": {""}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "page_count"), any(30))

		// Invalid page number redirects to ?e=1.
		resp = env.client.Get(childURL, djangotest.Query(url.Values{"p": {"-1"}}))
		djangotest.AssertRedirects(t, resp, childURL+"?e=1", djangotest.FetchRedirectResponse(false))

		// Show all over ListMaxShowAll falls back to paginated page.
		envSmallMax := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:    []string{"name"},
				ListPerPage:    10,
				ListMaxShowAll: 15,
			})
		})
		envSmallMax.client.ForceLogin(super)
		resp = envSmallMax.client.Get(
			mustReverse(t, envSmallMax.router, "admin:admin_changelist_clchild_changelist"),
			djangotest.Query(url.Values{"all": {""}}),
		)
		djangotest.AssertEqual(t, ctxVal(t, resp, "page_count"), any(10))

		// Custom queryset filter reduces total count and pages.
		envFiltered := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name"},
				ListPerPage: 10,
				GetQuerysetFilter: func(*http.Request) orm.Cond {
					return orm.Q("name__contains", "filtered")
				},
			})
		})
		envFiltered.client.ForceLogin(super)
		resp = envFiltered.client.Get(mustReverse(t, envFiltered.router, "admin:admin_changelist_clchild_changelist"))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(15))
		djangotest.AssertEqual(t, ctxVal(t, resp, "page_count"), any(10))

		// Pagination HTML markup matches Django's paginator.
		swallowURL := mustReverse(t, env.router, "admin:admin_changelist_clswallow_changelist")
		resp = env.client.Get(swallowURL)
		djangotest.AssertContains(t, resp, `<nav class="paginator" aria-labelledby="pagination">`)
		djangotest.AssertContains(t, resp, `<h2 id="pagination" class="visually-hidden">Pagination swallows</h2>`)
		djangotest.AssertContains(t, resp, `<li><a role="button" href="" aria-current="page">1</a></li>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<li><a role="button" href="?p=2">2</a></li>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_dynamic_list_display
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_dynamic_list_display_links
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_no_list_display_links
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_link_field_display_links
func TestListDisplayAndDisplayLinks(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		noparents := createTestUser(t, db, "noparents", "secret", true, true)

		p := &CLParent{Name: "Test Parent"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c := &CLChild{Name: "child 1", Age: int64Ptr(7)}
		c.Parent.SetPK(p.ID)
		_ = orm.Query[CLChild](db).Create(ctx, c)
		g := &CLGenre{Name: "Blues", URL: "http://blues_history.com"}
		_ = orm.Query[CLGenre](db).Create(ctx, g)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				GetListDisplay: func(r *http.Request) []string {
					u, _ := auth.GetUser(r)
					if u != nil && u.Username == "noparents" {
						return []string{"name", "age"}
					}
					return []string{"parent", "name", "age"}
				},
				GetListDisplayLinks: func(_ *http.Request, _ []string) []string {
					return []string{"age"}
				},
			})
			admin.Register[CLParent](site, admin.ModelAdmin{
				ListDisplay:      []string{"name"},
				ListDisplayLinks: []string{}, // No links.
			})
			admin.Register[CLGenre](site, admin.ModelAdmin{
				ListDisplay:      []string{"name", "url"},
				ListDisplayLinks: []string{"name", "url"},
			})
		})

		// Dynamic list_display hides parent column for "noparents", shows for "super".
		childURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		childChangeURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_change", c.ID)
		env.client.ForceLogin(noparents)
		resp := env.client.Get(childURL)
		djangotest.AssertNotContains(t, resp, "Test Parent")
		djangotest.AssertContains(t, resp, `<a href="`+childChangeURL+`">7</a>`)

		env.client.ForceLogin(super)
		resp = env.client.Get(childURL)
		djangotest.AssertContains(t, resp, "Test Parent")
		djangotest.AssertContains(t, resp, `<a href="`+childChangeURL+`">7</a>`)

		// No list_display_links renders no change link.
		parentChangeURL := mustReverse(t, env.router, "admin:admin_changelist_clparent_change", p.ID)
		resp = env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clparent_changelist"))
		djangotest.AssertNotContains(t, resp, `<a href="`+parentChangeURL+`">`)

		// URL field inside list_display_links links to change page, not nested <a>.
		genreChangeURL := mustReverse(t, env.router, "admin:admin_changelist_clgenre_change", g.ID)
		resp = env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clgenre_changelist"))
		djangotest.AssertContains(t, resp, `<a href="`+genreChangeURL+`">http://blues_history.com</a>`)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_clear_all_filters_link
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_clear_all_filters_link_callable_filter
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_no_clear_all_filters_link
func TestClearAllFiltersLink(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[auth.User](site, admin.ModelAdmin{
				ListDisplay:  []string{"username", "is_staff"},
				ListFilter:   []any{"is_staff"},
				SearchFields: []string{"username"},
			})
			admin.Register[CLBand](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "nr_of_members"},
				ListFilter: []any{
					admin.SimpleListFilter{
						Title:         "number of members",
						ParameterName: "nr_of_members_partition",
						Lookups: func(*http.Request) []admin.FilterLookup {
							return []admin.FilterLookup{
								{Value: "5", Display: "0 - 5"},
								{Value: "more", Display: "more than 5"},
							}
						},
						Filter: func(_ *http.Request, val string, selected bool) (orm.Cond, bool) {
							if !selected {
								return orm.Cond{}, false
							}
							if val == "5" {
								return orm.Q("nr_of_members__lte", 5), true
							}
							return orm.Q("nr_of_members__gt", 5), true
						},
					},
				},
			})
		})
		env.client.ForceLogin(super)

		userURL := mustReverse(t, env.router, "admin:auth_user_changelist")
		resp := env.client.Get(userURL)
		djangotest.AssertNotContains(t, resp, "&#10006; Clear all filters")

		for _, tc := range []struct {
			q    url.Values
			href string
		}{
			{url.Values{"is_staff__exact": {"0"}}, "?"},
			{url.Values{"is_staff__exact": {"0"}, "username__startswith": {"test"}}, "?username__startswith=test"},
			{url.Values{"is_staff__exact": {"0"}, "q": {"test"}}, "?q=test"},
			{url.Values{"is_staff__exact": {"0"}, "_popup": {"id"}}, "?_popup=id"},
		} {
			resp = env.client.Get(userURL, djangotest.Query(tc.q))
			djangotest.AssertContains(t, resp, `<a href="`+tc.href+`">&#10006; Clear all filters</a>`)
		}

		// Non-filter params do not trigger Clear all filters link.
		for _, q := range []url.Values{
			{"q": {"test"}},
			{"o": {"-1"}},
			{"p": {"1"}},
			{"_popup": {"1"}},
			{"username__startswith": {"test"}},
		} {
			resp = env.client.Get(userURL, djangotest.Query(q))
			djangotest.AssertNotContains(t, resp, `>&#10006; Clear all filters</a>`)
		}

		// Callable SimpleListFilter triggers Clear all filters link too.
		bandURL := mustReverse(t, env.router, "admin:admin_changelist_clband_changelist")
		resp = env.client.Get(bandURL, djangotest.Query(url.Values{"nr_of_members_partition": {"5"}}))
		djangotest.AssertContains(t, resp, `<a href="?">&#10006; Clear all filters</a>`)
	})
}

// CLTotalRelated is the Related model of Django's
// ChangeListTests.test_total_ordering_optimization.
type CLTotalRelated struct {
	ID          int64
	UniqueField bool `orm:"unique"`
}

// Meta orders by the unique field.
func (CLTotalRelated) Meta() orm.Meta { return orm.Meta{Ordering: []string{"unique_field"}} }

// CLTotalModel is the Model of Django's
// ChangeListTests.test_total_ordering_optimization.
type CLTotalModel struct {
	ID                  int64
	UniqueField         bool                    `orm:"unique"`
	UniqueNullableField *bool                   `orm:"unique;null"`
	Related             orm.FK[CLTotalRelated]  `orm:"on_delete=cascade;related_name=+"`
	OtherRelated        orm.FK[CLTotalRelated]  `orm:"on_delete=cascade;related_name=+"`
	RelatedUnique       orm.O2O[CLTotalRelated] `orm:"on_delete=cascade;related_name=+"`
	Field               bool
	OtherField          bool
	NullField           *bool `orm:"null"`
}

// Meta declares the unique_together sets.
func (CLTotalModel) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{
		{"field", "other_field"},
		{"field", "null_field"},
		{"related", "other_related_id"},
	}}
}

// CLConstraintModel is the Model of Django's
// ChangeListTests.test_total_ordering_optimization_meta_constraints. The
// names snake-case to Django's field_1 and related_1.
//
//nolint:revive,staticcheck // the names must snake-case to Django's
type CLConstraintModel struct {
	ID         int64
	Field_1    bool
	Field_2    bool
	Field_3    bool
	Field_4    bool
	Field_5    bool
	Field_6    bool
	Nullable_1 *bool                  `orm:"null"`
	Nullable_2 *bool                  `orm:"null"`
	Related_1  orm.FK[CLTotalRelated] `orm:"column=related_1_id;on_delete=cascade;related_name=+"`
	Related_2  orm.FK[CLTotalRelated] `orm:"column=related_2_id;on_delete=cascade;related_name=+"`
	Related_3  orm.FK[CLTotalRelated] `orm:"column=related_3_id;on_delete=cascade;related_name=+"`
	Related_4  orm.FK[CLTotalRelated] `orm:"column=related_4_id;on_delete=cascade;related_name=+"`
}

// Meta declares the constraints.
func (CLConstraintModel) Meta() orm.Meta {
	constraints := make([]orm.Constraint, 0, 11)
	for _, fields := range [][]string{
		{"field_1"},
		{"nullable_1"},
		{"related_1"},
		{"related_2_id"},
		{"field_2", "field_3"},
		{"field_2", "nullable_2"},
		{"field_2", "related_3"},
		{"field_3", "related_4_id"},
	} {
		constraints = append(constraints, orm.UniqueConstraint{Fields: fields, Name: strings.Join(fields, "")})
	}
	constraints = append(constraints,
		orm.CheckConstraint{Condition: orm.Q("id__gt", 0), Name: "foo"},
		orm.UniqueConstraint{Fields: []string{"field_5"}, Condition: orm.Q("id__gt", 10), Name: "total_ordering_1"},
		orm.UniqueConstraint{Fields: []string{"field_6"}, Condition: orm.Q(), Name: "total_ordering"},
	)
	return orm.Meta{Constraints: constraints}
}

// assertDeterministicOrdering checks the ordering that the changelist of
// model completes each ordering to.
func assertDeterministicOrdering(t *testing.T, site *admin.AdminSite, model string, tests [][2][]any) {
	t.Helper()
	for _, tc := range tests {
		djangotest.AssertEqual(t, admin.DeterministicOrdering(site, "admin_changelist", model, tc[0]), tc[1])
	}
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_total_ordering_optimization
func TestChangeListTotalOrderingOptimization(t *testing.T) {
	models := []any{djangotest.App("admin_changelist", &CLTotalRelated{}, &CLTotalModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		site, err := admin.NewAdminSite(db)
		if err != nil {
			t.Fatalf("NewAdminSite: %v", err)
		}
		admin.Register[CLTotalModel](site, admin.ModelAdmin{})
		totalOrdering := []any{orm.F("field"), orm.F("other_field").Desc().NullsLast()}
		nonTotalOrdering := []any{orm.F("field"), orm.F("null_field").Desc().NullsLast()}
		assertDeterministicOrdering(t, site, "cltotalmodel", [][2][]any{
			{nil, {"-pk"}},
			// Unique non-nullable field.
			{{"unique_field"}, {"unique_field"}},
			{{"-unique_field"}, {"-unique_field"}},
			// Unique nullable field.
			{{"unique_nullable_field"}, {"unique_nullable_field", "-pk"}},
			// Field.
			{{"field"}, {"field", "-pk"}},
			// Related field introspection is not implemented.
			{{"related__unique_field"}, {"related__unique_field", "-pk"}},
			// Related attname unique.
			{{"related_unique_id"}, {"related_unique_id"}},
			// Related ordering introspection is not implemented.
			{{"related_unique"}, {"related_unique", "-pk"}},
			// Composite unique.
			{{"field", "-other_field"}, {"field", "-other_field"}},
			// Composite unique nullable.
			{{"-field", "null_field"}, {"-field", "null_field", "-pk"}},
			// Composite unique and nullable.
			{{"-field", "null_field", "other_field"}, {"-field", "null_field", "other_field"}},
			// Composite unique attnames.
			{{"related_id", "-other_related_id"}, {"related_id", "-other_related_id"}},
			// Composite unique names.
			{{"related", "-other_related_id"}, {"related", "-other_related_id", "-pk"}},
			// F() objects composite unique.
			{totalOrdering, totalOrdering},
			// F() objects composite unique nullable.
			{nonTotalOrdering, append(slices.Clone(nonTotalOrdering), "-pk")},
		})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_total_ordering_optimization_meta_constraints
func TestChangeListTotalOrderingOptimizationMetaConstraints(t *testing.T) {
	models := []any{djangotest.App("admin_changelist", &CLTotalRelated{}, &CLConstraintModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		site, err := admin.NewAdminSite(db)
		if err != nil {
			t.Fatalf("NewAdminSite: %v", err)
		}
		admin.Register[CLConstraintModel](site, admin.ModelAdmin{})
		assertDeterministicOrdering(t, site, "clconstraintmodel", [][2][]any{
			// Unique non-nullable field.
			{{"field_1"}, {"field_1"}},
			// Unique nullable field.
			{{"nullable_1"}, {"nullable_1", "-pk"}},
			// Related attname unique.
			{{"related_1_id"}, {"related_1_id"}},
			{{"related_2_id"}, {"related_2_id"}},
			// Related ordering introspection is not implemented.
			{{"related_1"}, {"related_1", "-pk"}},
			// Composite unique.
			{{"-field_2", "field_3"}, {"-field_2", "field_3"}},
			// Composite unique nullable.
			{{"field_2", "-nullable_2"}, {"field_2", "-nullable_2", "-pk"}},
			// Composite unique and nullable.
			{{"field_2", "-nullable_2", "field_3"}, {"field_2", "-nullable_2", "field_3"}},
			// Composite field and related field name.
			{{"field_2", "-related_3"}, {"field_2", "-related_3", "-pk"}},
			{{"field_3", "related_4"}, {"field_3", "related_4", "-pk"}},
			// Composite field and related field attname.
			{{"field_2", "related_3_id"}, {"field_2", "related_3_id"}},
			{{"field_3", "-related_4_id"}, {"field_3", "-related_4_id"}},
			// Partial unique constraint is ignored.
			{{"field_5"}, {"field_5", "-pk"}},
			// Unique constraint with an empty condition.
			{{"field_6"}, {"field_6"}},
		})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_deterministic_order_for_unordered_model
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_ordering_from_model_meta
func TestChangelistOrderingPrecedenceAndDeterministicPK(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)

		var uIDs []int64
		for i := 1; i <= 15; i++ {
			u := &CLUnorderedObject{Bool: true}
			_ = orm.Query[CLUnorderedObject](db).Create(ctx, u)
			uIDs = append(uIDs, u.ID)
		}

		_ = orm.Query[CLSwallow](db).Create(ctx, &CLSwallow{Origin: "Swallow A", Load: 4, Speed: 2})
		_ = orm.Query[CLSwallow](db).Create(ctx, &CLSwallow{Origin: "Swallow B", Load: 2, Speed: 1})
		_ = orm.Query[CLSwallow](db).Create(ctx, &CLSwallow{Origin: "Swallow C", Load: 5, Speed: 1})

		// Unordered model defaults to -pk across pages.
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLUnorderedObject](site, admin.ModelAdmin{
				ListDisplay: []string{"id", "bool"},
				ListPerPage: 10,
			})
			admin.Register[CLSwallow](site, admin.ModelAdmin{
				ListDisplay: []string{"origin", "load", "speed"},
			})
		})
		env.client.ForceLogin(super)

		uoURL := mustReverse(t, env.router, "admin:admin_changelist_clunorderedobject_changelist")
		resp1 := env.client.Get(uoURL, djangotest.Query(url.Values{"p": {"1"}}))
		resp2 := env.client.Get(uoURL, djangotest.Query(url.Values{"p": {"2"}}))
		pks1 := ctxVal(t, resp1, "result_pks").([]any)
		pks2 := ctxVal(t, resp2, "result_pks").([]any)
		combined := append(pks1, pks2...)
		wantDesc := make([]any, len(uIDs))
		for i := range uIDs {
			wantDesc[i] = uIDs[len(uIDs)-1-i]
		}
		djangotest.AssertSequenceEqual(t, combined, wantDesc)

		// Meta.Ordering ("speed", "load") applies when ModelAdmin.Ordering is empty.
		swallowURL := mustReverse(t, env.router, "admin:admin_changelist_clswallow_changelist")
		resp := env.client.Get(swallowURL, djangotest.Query(url.Values{"o": {""}}))
		body := string(resp.Body)
		idxB := strings.Index(body, "Swallow B")
		idxC := strings.Index(body, "Swallow C")
		idxA := strings.Index(body, "Swallow A")
		if idxB < 0 || idxB >= idxC || idxC >= idxA {
			t.Fatalf("Meta.Ordering expected Swallow B < Swallow C < Swallow A, got indices %d, %d, %d", idxB, idxC, idxA)
		}

		// ?o=-1 sorts by column 1 (origin) descending (column 0 is action_checkbox).
		resp = env.client.Get(swallowURL, djangotest.Query(url.Values{"o": {"-1"}}))
		body = string(resp.Body)
		idxC = strings.Index(body, "Swallow C")
		idxB = strings.Index(body, "Swallow B")
		idxA = strings.Index(body, "Swallow A")
		if idxC < 0 || idxC >= idxB || idxB >= idxA {
			t.Fatalf("?o=-1 expected Swallow C < Swallow B < Swallow A, got indices %d, %d, %d", idxC, idxB, idxA)
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_object_tools_displayed_no_add_permission
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_search_help_text
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_search_role
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_search_bar_total_link_preserves_options
func TestSearchFormMarkupAndObjectTools(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLBand](site, admin.ModelAdmin{
				SearchFields:     []string{"name"},
				SearchHelpText:   "Search help text",
				HasAddPermission: func(*http.Request) bool { return false },
			})
			admin.Register[auth.User](site, admin.ModelAdmin{
				SearchFields: []string{"username"},
				ListFilter:   []any{"is_staff"},
			})
		})
		env.client.ForceLogin(super)

		bandURL := mustReverse(t, env.router, "admin:admin_changelist_clband_changelist")
		resp := env.client.Get(bandURL)
		djangotest.AssertContains(t, resp, `<ul class="object-tools">`)
		djangotest.AssertNotContains(t, resp, "Add band")
		djangotest.AssertContains(t, resp, `<div class="help" id="searchbar_helptext">Search help text</div>`)
		djangotest.AssertContains(t, resp, `aria-describedby="searchbar_helptext"`)
		djangotest.AssertContains(t, resp, `<h2 id="changelist-search-form" class="visually-hidden">Search bands</h2>`)
		djangotest.AssertContains(t, resp, `<form id="changelist-search" method="get" role="search" aria-labelledby="changelist-search-form">`)

		// Result count in search bar when filtered.
		userURL := mustReverse(t, env.router, "admin:auth_user_changelist")
		resp = env.client.Get(userURL, djangotest.Query(url.Values{"is_staff__exact": {"0"}}))
		djangotest.AssertContains(t, resp, `0 results (<a href="?">1 total</a>)`)

		resp = env.client.Get(userURL, djangotest.Query(url.Values{"is_staff__exact": {"0"}, "_popup": {"1"}}))
		djangotest.AssertContains(t, resp, `0 results (<a href="?_popup=1">1 total</a>)`)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_display_related_field
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_display_related_field_null
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_display_related_field_ordering
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_display_related_field_boolean_display
func TestListDisplayRelatedFieldAndOrdering(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)

		pa := &CLParent{Name: "Alice"}
		pz := &CLParent{Name: "Zara"}
		_ = orm.Query[CLParent](db).Create(ctx, pa)
		_ = orm.Query[CLParent](db).Create(ctx, pz)

		ca := &CLChild{Name: "Alice's child", IsActive: true}
		ca.Parent.SetPK(pa.ID)
		cz := &CLChild{Name: "Zara's child", IsActive: false}
		cz.Parent.SetPK(pz.ID)
		_ = orm.Query[CLChild](db).Create(ctx, ca)
		_ = orm.Query[CLChild](db).Create(ctx, cz)

		gc1 := &CLGrandChild{Name: "GC Active"}
		gc1.Parent.SetPK(ca.ID)
		gc2 := &CLGrandChild{Name: "GC Inactive"}
		gc2.Parent.SetPK(cz.ID)
		gcNull := &CLGrandChild{Name: "GC Parentless"}
		for _, g := range []*CLGrandChild{gc1, gc2, gcNull} {
			_ = orm.Query[CLGrandChild](db).Create(ctx, g)
		}

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGrandChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent__name", "parent__parent__name", "parent__is_active"},
			})
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent__name"},
				ListPerPage: 1,
			})
		})
		env.client.ForceLogin(super)

		gcURL := mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_changelist")
		resp := env.client.Get(gcURL)
		djangotest.AssertContains(t, resp, "Alice")
		djangotest.AssertContains(t, resp, "Alice&#x27;s child")
		djangotest.AssertContains(t, resp, `<th scope="col" class="sortable column-parent__name">`)
		djangotest.AssertContains(t, resp, `<th scope="col" class="sortable column-parent__parent__name">`)
		djangotest.AssertContains(t, resp, `<td class="field-parent__name">-</td>`)
		djangotest.AssertContains(t, resp, `<td class="field-parent__parent__name">-</td>`)
		djangotest.AssertContains(t, resp, `alt="True"`)
		djangotest.AssertContains(t, resp, `alt="False"`)
		djangotest.AssertNotContains(t, resp, ">True<")
		djangotest.AssertNotContains(t, resp, ">False<")

		// Sort ascending and descending by related column parent__name (index 2 with action checkbox).
		childURL := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		resp = env.client.Get(childURL, djangotest.Query(url.Values{"o": {"2"}}))
		djangotest.AssertContains(t, resp, "Alice")
		djangotest.AssertNotContains(t, resp, "Zara")

		resp = env.client.Get(childURL, djangotest.Query(url.Values{"o": {"-2"}}))
		djangotest.AssertNotContains(t, resp, "Alice")
		djangotest.AssertContains(t, resp, "Zara")
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_pagination_page_range
func TestPaginationElidedPageRange(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		for i := 1; i <= 15; i++ {
			_ = orm.Query[CLGroup](db).Create(ctx, &CLGroup{Name: fmt.Sprintf("Band %02d", i)})
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGroup](site, admin.ModelAdmin{
				ListDisplay: []string{"name"},
				ListPerPage: 1,
			})
		})
		env.client.ForceLogin(super)
		grpURL := mustReverse(t, env.router, "admin:admin_changelist_clgroup_changelist")

		// Page 8 of 15 elides both sides: [1, 2, …, 5..11, …, 14, 15].
		resp := env.client.Get(grpURL, djangotest.Query(url.Values{"p": {"8"}}))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertContains(t, resp, "<li>… </li>", djangotest.Count(2))
		djangotest.AssertContains(t, resp, `<a role="button" href="" aria-current="page">8</a>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<a role="button" href="?p=1">1</a>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<a role="button" href="?p=15">15</a>`, djangotest.HTML())
		djangotest.AssertNotContains(t, resp, `href="?p=3"`)
		djangotest.AssertNotContains(t, resp, `href="?p=13"`)
	})
}

// TestColumnSortingMultiToggleAndSortableBy verifies multi-column ?o= sorting,
// sortpriority/sortremove/toggle links, SortableBy restrictions, and custom
// DisplayColumn sorting via OrderField.
func TestColumnSortingMultiToggleAndSortableBy(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		s1 := &CLSwallow{Origin: "B", Load: 10, Speed: 1}
		s2 := &CLSwallow{Origin: "A", Load: 20, Speed: 1}
		s3 := &CLSwallow{Origin: "C", Load: 5, Speed: 2}
		for _, s := range []*CLSwallow{s1, s2, s3} {
			_ = orm.Query[CLSwallow](db).Create(ctx, s)
		}

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLSwallow](site, admin.ModelAdmin{
				ListDisplay: []string{"origin", "speed", "load_display"},
				SortableBy:  []string{"origin", "speed", "load_display"},
				DisplayColumns: map[string]admin.DisplayColumn{
					"load_display": {
						Description: "Load (kg)",
						OrderField:  "load",
						Value: func(obj any) any {
							return obj.(*CLSwallow).Load
						},
					},
				},
			})
		})
		env.client.ForceLogin(super)
		swURL := mustReverse(t, env.router, "admin:admin_changelist_clswallow_changelist")

		// Multi-column sort: speed asc (col 2), then load_display desc (col -3).
		resp := env.client.Get(swURL, djangotest.Query(url.Values{"o": {"2.-3"}}))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{s2.ID, s1.ID, s3.ID}))
		djangotest.AssertContains(t, resp, `class="sortable column-speed sorted ascending"`)
		djangotest.AssertContains(t, resp, `class="sortable column-load_display sorted descending"`)
		djangotest.AssertContains(t, resp, `<span class="sortpriority" title="Sorting priority: 1">1</span>`)
		djangotest.AssertContains(t, resp, `<span class="sortpriority" title="Sorting priority: 2">2</span>`)
		djangotest.AssertContains(t, resp, `class="sortremove" href="?o=-3"`)
		djangotest.AssertContains(t, resp, `class="sortremove" href="?o=2"`)
		djangotest.AssertContains(t, resp, `href="?o=-2.-3" class="toggle ascending"`)
		djangotest.AssertContains(t, resp, `href="?o=2.3" class="toggle descending"`)

		// SortableBy empty slice disables sorting on all columns.
		envNoSort := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLSwallow](site, admin.ModelAdmin{
				ListDisplay: []string{"origin", "speed"},
				SortableBy:  []string{},
			})
		})
		envNoSort.client.ForceLogin(super)
		resp = envNoSort.client.Get(mustReverse(t, envNoSort.router, "admin:admin_changelist_clswallow_changelist"))
		djangotest.AssertNotContains(t, resp, `class="sortable`)
	})
}

// invitationChangelist requests the changelist of CLInvitation under ma with
// one invitation and returns the page and the statement that selects its
// rows, the counterpart of Django's cl.queryset.
func invitationChangelist(t *testing.T, db *orm.DB, ma admin.ModelAdmin) (*djangotest.Response, string) {
	t.Helper()
	player := mustCreate(t, db, &CLChordsMusician{CLMusician: CLMusician{Name: "Django Reinhardt"}})
	band := mustCreate(t, db, &CLChordsBand{Name: "Quintette du Hot Club"})
	inv := &CLInvitation{Instrument: "guitar"}
	inv.Player.SetPK(player.ID)
	inv.Band.SetPK(band.ID)
	mustCreate(t, db, inv)
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[CLInvitation](site, ma)
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	qc := djangotest.CaptureQueries(db)
	resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clinvitation_changelist"))
	qc.Stop()
	djangotest.AssertStatus(t, resp, http.StatusOK)
	for _, q := range qc.Queries() {
		if strings.Contains(q.SQL, `FROM "admin_changelist_clinvitation"`) && !strings.Contains(q.SQL, "COUNT(") {
			return resp, q.SQL
		}
	}
	t.Fatal("no statement selects the invitations")
	return nil, ""
}

// assertJoins asserts which of the player and band tables the statement
// sql joins.
func assertJoins(t *testing.T, sql string, player, band bool) {
	t.Helper()
	for table, want := range map[string]bool{
		`"admin_changelist_clchordsmusician"`: player,
		`"admin_changelist_clchordsband"`:     band,
	} {
		if got := strings.Contains(sql, "JOIN "+table); got != want {
			t.Errorf("JOIN %s: got %v, want %v in %s", table, got, want, sql)
		}
	}
}

// Django reads cl.queryset.query.select_related; the port checks that the
// statement that selects the children joins the parent table.
//
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_select_related_preserved
func TestSelectRelatedPreserved(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		parent := mustCreate(t, db, &CLParent{Name: "Mary"})
		child := &CLChild{Name: "Danielle"}
		child.Parent.SetPK(parent.ID)
		mustCreate(t, db, child)
		// tests/admin_changelist/admin.py::ChildAdmin.
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:  []string{"name", "parent"},
				ListPerPage:  10,
				ListFilter:   []any{"parent", "age"},
				SearchFields: []string{"age__exact", "name__exact"},
				GetQueryset: func(*http.Request) orm.AnyQuerySet {
					return orm.DefaultQuery[CLChild](db).SelectRelated("parent")
				},
			})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		qc := djangotest.CaptureQueries(db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist"))
		qc.Stop()
		djangotest.AssertStatus(t, resp, http.StatusOK)
		for _, q := range qc.Queries() {
			if strings.Contains(q.SQL, `FROM "admin_changelist_clchild"`) && !strings.Contains(q.SQL, "COUNT(") &&
				!strings.Contains(q.SQL, "DISTINCT") {
				if !strings.Contains(q.SQL, `JOIN "admin_changelist_clparent"`) {
					t.Errorf("the children are selected without the parent: %s", q.SQL)
				}
				return
			}
		}
		t.Fatal("no statement selects the children")
	})
}

// No Go counterpart: tests/admin_changelist/tests.py::ChangeListTests.test_select_related_preserved_when_multi_valued_in_search_fields:
// ParentAdmin lists the reverse relation child in list_select_related, which
// a Django count leaves unused and SelectRelated rejects when the queryset
// runs.

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_select_related_as_tuple
func TestSelectRelatedAsTuple(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		// tests/admin_changelist/admin.py::InvitationAdmin.
		resp, sql := invitationChangelist(t, db, admin.ModelAdmin{
			ListDisplay:       []string{"band", "player"},
			ListSelectRelated: []string{"player"},
		})
		assertJoins(t, sql, true, false)
		// No Django test exists: Django loads the band of each row on
		// access. Go loads the bands in one more query and shows them.
		djangotest.AssertContains(t, resp, "Quintette du Hot Club")
		djangotest.AssertContains(t, resp, "Django Reinhardt")
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_select_related_as_empty_tuple
func TestSelectRelatedAsEmptyTuple(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		resp, sql := invitationChangelist(t, db, admin.ModelAdmin{
			ListDisplay:       []string{"band", "player"},
			ListSelectRelated: []string{},
		})
		assertJoins(t, sql, false, false)
		djangotest.AssertContains(t, resp, "Quintette du Hot Club")
		djangotest.AssertContains(t, resp, "Django Reinhardt")
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_get_select_related_custom_method
func TestGetSelectRelatedCustomMethod(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		_, sql := invitationChangelist(t, db, admin.ModelAdmin{
			ListDisplay: []string{"band", "player"},
			GetListSelectRelated: func(*http.Request) []string {
				return []string{"band", "player"}
			},
		})
		assertJoins(t, sql, true, true)
	})
}

// No Django test exists: without ListSelectRelated the query joins the
// foreign keys that the columns show, as Django's default does.
func TestSelectRelatedDefault(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		_, sql := invitationChangelist(t, db, admin.ModelAdmin{ListDisplay: []string{"band", "player"}})
		assertJoins(t, sql, true, true)
	})
}

// swallowAdmin is tests/admin_changelist/admin.py::SwallowAdmin.
func swallowAdmin() admin.ModelAdmin {
	return admin.ModelAdmin{
		DisableActions: true,
		ListDisplay:    []string{"origin", "load", "speed", "clswallowonetoone"},
		ListEditable:   []string{"load", "speed"},
		ListPerPage:    3,
	}
}

// swallowEnv returns an admin with swallowAdmin registered and a logged-in
// superuser, and the URL of the swallow changelist.
func swallowEnv(t *testing.T, db *orm.DB) (*adminTestEnv, string) {
	t.Helper()
	super := createTestUser(t, db, "super", "secret", true, true)
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[CLSwallow](site, swallowAdmin())
	})
	env.client.ForceLogin(super)
	return env, mustReverse(t, env.router, "admin:admin_changelist_clswallow_changelist")
}

// createSwallow saves a swallow with the values given.
func createSwallow(t *testing.T, db *orm.DB, origin string, load, speed float64) *CLSwallow {
	t.Helper()
	s := &CLSwallow{Origin: origin, Load: load, Speed: speed}
	if err := orm.Query[CLSwallow](db).Create(context.Background(), s); err != nil {
		t.Fatalf("create swallow %q: %v", origin, err)
	}
	return s
}

// assertSwallow asserts the stored load and speed of s.
func assertSwallow(t *testing.T, db *orm.DB, s *CLSwallow, load, speed float64) {
	t.Helper()
	got, err := orm.Query[CLSwallow](db).Filter("id", s.ID).Get(context.Background())
	if err != nil {
		t.Fatalf("swallow %q: %v", s.Origin, err)
	}
	if got.Load != load || got.Speed != speed {
		t.Errorf("swallow %q load, speed = %v, %v, want %v, %v", s.Origin, got.Load, got.Speed, load, speed)
	}
}

// swallowFormData returns the management form of a formset with total
// initial forms and the fields given. Django's Swallow has a uuid primary
// key; CLSwallow has an integer id, so the rows submit form-N-id.
func swallowFormData(total int, fields map[string]string) url.Values {
	data := url.Values{
		"form-TOTAL_FORMS":   {strconv.Itoa(total)},
		"form-INITIAL_FORMS": {strconv.Itoa(total)},
		"form-MIN_NUM_FORMS": {"0"},
		"form-MAX_NUM_FORMS": {"1000"},
		"_save":              {"Save"},
	}
	for k, v := range fields {
		data.Set(k, v)
	}
	return data
}

func pkString(id int64) string { return strconv.FormatInt(id, 10) }

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_editable_html
func TestResultListEditableHTML(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "parent"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		c := &CLChild{Name: "name"}
		c.Parent.SetPK(p.ID)
		_ = orm.Query[CLChild](db).Create(ctx, c)

		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:      []string{"id", "name", "parent"},
				ListDisplayLinks: []string{"id"},
				ListEditable:     []string{"name"},
			})
		})
		env.client.ForceLogin(super)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		// The hidden fields are in a div outside the table.
		djangotest.AssertContains(t, resp,
			`<div class="hiddenfields"><input type="hidden" name="form-0-id" value="`+pkString(c.ID)+`" id="id_form-0-id"></div>`,
			djangotest.HTML())
		// The list_editable field renders in its cell.
		djangotest.AssertContains(t, resp,
			`<td class="field-name"><input name="form-0-name" value="name" class="vTextField" maxlength="30" type="text" id="id_form-0-name"></td>`,
			djangotest.HTML())
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_result_list_editable
func TestResultListEditable(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		super := createTestUser(t, db, "super", "secret", true, true)
		p := &CLParent{Name: "parent"}
		_ = orm.Query[CLParent](db).Create(ctx, p)
		for i := 1; i <= 200; i++ {
			c := &CLChild{Name: fmt.Sprintf("name %d", i)}
			c.Parent.SetPK(p.ID)
			_ = orm.Query[CLChild](db).Create(ctx, c)
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay:      []string{"id", "name", "parent"},
				ListDisplayLinks: []string{"id"},
				ListEditable:     []string{"name"},
			})
		})
		env.client.ForceLogin(super)

		// A page outside the range is Django's IncorrectLookupParameters,
		// which changelist_view answers with a redirect to ?e=1.
		u := mustReverse(t, env.router, "admin:admin_changelist_clchild_changelist")
		resp := env.client.Get(u, djangotest.Query(url.Values{"p": {"-1"}}))
		djangotest.AssertRedirects(t, resp, u+"?e=1", djangotest.FetchRedirectResponse(false))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_editable_atomicity
func TestListEditableAtomicity(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		a := createSwallow(t, db, "Swallow A", 4, 1)
		b := createSwallow(t, db, "Swallow B", 2, 2)
		super := createTestUser(t, db, "super", "secret", true, true)

		// Django makes log_change raise; a SaveRelated hook that fails
		// stands in for it, inside the same transaction.
		failOn := 0
		calls := 0
		a2 := swallowAdmin()
		a2.SaveRelated = func(r *http.Request, sc *admin.SaveContext) error {
			calls++
			if calls == failOn {
				return errors.New("database error")
			}
			return sc.SaveRelated(r.Context())
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLSwallow](site, a2)
		})
		env.client.ForceLogin(super)
		u := mustReverse(t, env.router, "admin:admin_changelist_clswallow_changelist")
		data := swallowFormData(2, map[string]string{
			"form-0-id":    pkString(a.ID),
			"form-1-id":    pkString(b.ID),
			"form-0-load":  "9.0",
			"form-0-speed": "3.0",
			"form-1-load":  "5.0",
			"form-1-speed": "1.0",
		})

		for _, fail := range []int{1, 2} {
			failOn, calls = fail, 0
			resp := env.client.Post(u, data)
			djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
			// Original values are preserved.
			assertSwallow(t, db, a, 4, 1)
			assertSwallow(t, db, b, 2, 2)
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_multiuser_edit
func TestListEditableMultiuserEdit(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		// The changelist orders by speed and shows 3 swallows per page. The
		// state is the one after user 2 changed the speed of swallow A from
		// 4 to 1.
		a := createSwallow(t, db, "Swallow A", 4, 1)
		b := createSwallow(t, db, "Swallow B", 2, 2)
		c := createSwallow(t, db, "Swallow C", 5, 5)
		d := createSwallow(t, db, "Swallow D", 9, 9)
		env, u := swallowEnv(t, db)

		// User 1 posts with the order from before the edit of user 2.
		// Django passes o=-2 in extra, which sets a WSGI environ key and
		// not a query parameter, so the request has no ordering.
		data := swallowFormData(3, map[string]string{
			"form-0-id":    pkString(d.ID),
			"form-1-id":    pkString(c.ID),
			"form-2-id":    pkString(a.ID),
			"form-0-load":  "9.0",
			"form-0-speed": "9.0",
			"form-1-load":  "5.0",
			"form-1-speed": "5.0",
			"form-2-load":  "5.0",
			"form-2-speed": "4.0",
		})
		resp := env.client.Post(u, data, djangotest.Follow())

		// The edit of user 1 goes to swallow A, which the page shows.
		djangotest.AssertContains(t, resp, "1 swallow was changed successfully.")
		djangotest.AssertContains(t, resp, a.Origin)
		assertSwallow(t, db, a, 5, 4)
		assertSwallow(t, db, b, 2, 2)
		assertSwallow(t, db, c, 5, 5)
		assertSwallow(t, db, d, 9, 9)
		// No new swallows were created.
		n, err := orm.Query[CLSwallow](db).Count(context.Background())
		if err != nil || n != 4 {
			t.Errorf("swallow count = %d, %v, want 4", n, err)
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_get_edited_object_ids
func TestGetEditedObjectIDs(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		a := createSwallow(t, db, "Swallow A", 4, 1)
		b := createSwallow(t, db, "Swallow B", 2, 2)
		c := createSwallow(t, db, "Swallow C", 5, 5)
		env, _ := swallowEnv(t, db)
		data := swallowFormData(3, map[string]string{
			"form-0-id":    pkString(a.ID),
			"form-1-id":    pkString(b.ID),
			"form-2-id":    pkString(c.ID),
			"form-0-load":  "9.0",
			"form-0-speed": "9.0",
			"form-1-load":  "5.0",
			"form-1-speed": "5.0",
			"form-2-load":  "5.0",
			"form-2-speed": "4.0",
		})
		got := admin.EditedObjectPKs(env.site, "admin_changelist", "clswallow", data, "form")
		want := []string{pkString(a.ID), pkString(b.ID), pkString(c.ID)}
		slices.Sort(want)
		djangotest.AssertEqual(t, got, want)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_get_list_editable_queryset
// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_get_list_editable_queryset_with_regex_chars_in_prefix
func TestGetListEditableQueryset(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := createSwallow(t, db, "Swallow A", 4, 1)
		createSwallow(t, db, "Swallow B", 2, 2)
		env, _ := swallowEnv(t, db)
		count := func(data url.Values, prefix string) int64 {
			t.Helper()
			n, err := admin.ListEditableCount(ctx, env.site, "admin_changelist", "clswallow", data, prefix)
			if err != nil {
				t.Fatalf("ListEditableCount: %v", err)
			}
			return n
		}

		data := swallowFormData(2, map[string]string{"form-0-id": pkString(a.ID), "form-0-load": "10"})
		djangotest.AssertEqual(t, count(data, "form"), int64(1))
		// The unfiltered queryset is returned if there's invalid data.
		data.Set("form-0-id", "INVALD_PRIMARY_KEY")
		djangotest.AssertEqual(t, count(data, "form"), int64(2))

		regex := url.Values{
			"form$-TOTAL_FORMS":   {"2"},
			"form$-INITIAL_FORMS": {"2"},
			"form$-MIN_NUM_FORMS": {"0"},
			"form$-MAX_NUM_FORMS": {"1000"},
			"form$-0-id":          {pkString(a.ID)},
			"form$-0-load":        {"10"},
			"_save":               {"Save"},
		}
		djangotest.AssertEqual(t, count(regex, "form$"), int64(1))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_changelist_view_list_editable_changed_objects_uses_filter
func TestChangelistViewListEditableChangedObjectsUsesFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		a := createSwallow(t, db, "Swallow A", 4, 1)
		createSwallow(t, db, "Swallow B", 2, 2)
		env, u := swallowEnv(t, db)
		data := swallowFormData(2, map[string]string{"form-0-id": pkString(a.ID), "form-0-load": "10"})

		capture := djangotest.CaptureQueries(db)
		resp := env.client.Post(u, data)
		capture.Stop()
		djangotest.AssertStatus(t, resp, http.StatusOK)
		// Django checks the fifth query; the Go admin runs other queries
		// before it, so look for the query that loads the edited rows.
		found := false
		for _, q := range capture.Queries() {
			if strings.Contains(q.SQL, "clswallow") && strings.Contains(q.SQL, "WHERE") &&
				strings.Contains(q.SQL, " IN ") && slices.Contains(q.Args, any(a.ID)) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no query loads the edited swallows with WHERE ... IN (%d): %v", a.ID, capture.Queries())
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_editable_error_title
func TestListEditableErrorTitle(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		a := createSwallow(t, db, "Swallow A", 4, 1)
		createSwallow(t, db, "Swallow B", 2, 2)
		env, u := swallowEnv(t, db)
		data := swallowFormData(2, map[string]string{"form-0-id": pkString(a.ID), "form-0-load": "invalid"})
		resp := env.client.Post(u, data)
		djangotest.AssertContains(t, resp, "Error: Select swallow to change")
	})
}

// changelistOf builds the changelist of the admin_changelist model slug for
// a GET of target by user and loads its results, Django's
// get_changelist_instance on a RequestFactory request followed by
// get_results.
func changelistOf(t *testing.T, site *admin.AdminSite, slug, target string, user auth.BaseUser) *admin.TestChangeList {
	t.Helper()
	r := httptest.NewRequestWithContext(auth.WithUser(t.Context(), user), http.MethodGet, target, nil)
	cl, err := admin.GetChangeList(site, "admin_changelist", slug, r)
	if err != nil {
		t.Fatalf("changelist of %s for %s: %v", slug, target, err)
	}
	return cl
}

// changelistIDs returns the IDs of every row of the query of cl, Django's
// cl.queryset, sorted.
func changelistIDs(t *testing.T, cl *admin.TestChangeList) []int64 {
	t.Helper()
	rows, err := cl.All(t.Context())
	if err != nil {
		t.Fatalf("changelist rows: %v", err)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, reflect.ValueOf(row).Elem().FieldByName("ID").Int())
	}
	slices.Sort(ids)
	return ids
}

// assertChangelistDeletable deletes the rows of the query of cl and asserts
// that none is left, Django's cl.queryset.delete() followed by
// cl.queryset.count().
func assertChangelistDeletable(t *testing.T, cl *admin.TestChangeList) {
	t.Helper()
	if _, err := cl.Delete(t.Context()); err != nil {
		t.Fatalf("delete the changelist rows: %v", err)
	}
	n, err := cl.Count(t.Context())
	if err != nil {
		t.Fatalf("count the changelist rows: %v", err)
	}
	djangotest.AssertEqual(t, n, int64(0))
}

// createMembership saves a membership of music in group with role.
func createMembership(t *testing.T, db *orm.DB, group *CLGroup, music *CLMusician, role string) {
	t.Helper()
	m := &CLMembership{Role: role}
	m.Group.SetPK(group.ID)
	m.Music.SetPK(music.ID)
	mustCreate(t, db, m)
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_through_m2m_in_list_filter
func TestDistinctForThroughM2MInListFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		lead := mustCreate(t, db, &CLMusician{Name: "Vox"})
		band := mustCreate(t, db, &CLGroup{Name: "The Hype"})
		createMembership(t, db, band, lead, "lead voice")
		createMembership(t, db, band, lead, "bass player")
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGroup](site, admin.ModelAdmin{ListFilter: []any{"members"}})
		})

		cl := changelistOf(t, env.site, "clgroup", "/group/?members="+pkString(lead.ID), super)
		// There's only one Group instance.
		djangotest.AssertEqual(t, cl.ResultCount, 1)
		// The queryset must be deletable.
		assertChangelistDeletable(t, cl)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_through_m2m_at_second_level_in_list_filter
func TestDistinctForThroughM2MAtSecondLevelInListFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		lead := mustCreate(t, db, &CLMusician{Name: "Vox"})
		band := mustCreate(t, db, &CLGroup{Name: "The Hype"})
		concert := &CLConcert{Name: "Woodstock"}
		concert.Group.SetPK(band.ID)
		mustCreate(t, db, concert)
		createMembership(t, db, band, lead, "lead voice")
		createMembership(t, db, band, lead, "bass player")
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, concertAdmin())
		})

		cl := changelistOf(t, env.site, "clconcert", "/concert/?group__members="+pkString(lead.ID), super)
		// There's only one Concert instance.
		djangotest.AssertEqual(t, cl.ResultCount, 1)
		// The queryset must be deletable.
		assertChangelistDeletable(t, cl)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_inherited_m2m_in_list_filter
func TestDistinctForInheritedM2MInListFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		lead := mustCreate(t, db, &CLMusician{Name: "John"})
		four := mustCreate(t, db, &CLQuartet{CLGroup: CLGroup{Name: "The Beatles"}})
		createMembership(t, db, &four.CLGroup, lead, "lead voice")
		createMembership(t, db, &four.CLGroup, lead, "guitar player")
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLQuartet](site, admin.ModelAdmin{ListFilter: []any{"members"}})
		})

		cl := changelistOf(t, env.site, "clquartet", "/quartet/?members="+pkString(lead.ID), super)
		// There's only one Quartet instance.
		djangotest.AssertEqual(t, cl.ResultCount, 1)
		// The queryset must be deletable.
		assertChangelistDeletable(t, cl)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_distinct_for_m2m_to_inherited_in_list_filter
func TestDistinctForM2MToInheritedInListFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		lead := mustCreate(t, db, &CLChordsMusician{CLMusician: CLMusician{Name: "Player A"}})
		three := mustCreate(t, db, &CLChordsBand{Name: "The Chords Trio"})
		for _, instrument := range []string{"guitar", "bass"} {
			inv := &CLInvitation{Instrument: instrument}
			inv.Band.SetPK(three.ID)
			inv.Player.SetPK(lead.ID)
			mustCreate(t, db, inv)
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChordsBand](site, admin.ModelAdmin{ListFilter: []any{"members"}})
		})

		cl := changelistOf(t, env.site, "clchordsband", "/chordsband/?members="+pkString(lead.ID), super)
		// There's only one ChordsBand instance.
		djangotest.AssertEqual(t, cl.ResultCount, 1)
	})
}

// concertAdmin is tests/admin_changelist/admin.py::ConcertAdmin.
func concertAdmin() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListFilter:   []any{"group__members"},
		SearchFields: []string{"group__members__name"},
	}
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_custom_lookup_in_search_fields
func TestCustomLookupInSearchFields(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		band := mustCreate(t, db, &CLGroup{Name: "The Hype"})
		concert := &CLConcert{Name: "Woodstock"}
		concert.Group.SetPK(band.ID)
		mustCreate(t, db, concert)
		ma := concertAdmin()
		ma.SearchFields = []string{"group__name__cc"}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, ma)
		})
		// Go: Django registers the lookup on every Field; the name of a
		// group is a char field.
		t.Cleanup(orm.RegisterLookup(orm.KindChar, "cc", orm.Contains))

		cl := changelistOf(t, env.site, "clconcert", "/?q=Hype", super)
		djangotest.AssertEqual(t, changelistIDs(t, cl), []int64{concert.ID})
		cl = changelistOf(t, env.site, "clconcert", "/?q=Woodstock", super)
		djangotest.AssertEqual(t, changelistIDs(t, cl), []int64{})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_spanning_relations_with_custom_lookup_in_search_fields
func TestSpanningRelationsWithCustomLookupInSearchFields(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		hype := mustCreate(t, db, &CLGroup{Name: "The Hype"})
		concert := &CLConcert{Name: "Woodstock"}
		concert.Group.SetPK(hype.ID)
		mustCreate(t, db, concert)
		vox := mustCreate(t, db, &CLMusician{Name: "Vox", Age: int64Ptr(20)})
		createMembership(t, db, hype, vox, "")
		// Register a custom lookup on IntegerField to ensure that the field
		// traversing logic of the search works.
		t.Cleanup(orm.RegisterLookup(orm.KindInt, "exactly", orm.Exact))
		ma := concertAdmin()
		ma.SearchFields = []string{"group__members__age__exactly"}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLConcert](site, ma)
		})

		cl := changelistOf(t, env.site, "clconcert", "/?q=20", super)
		djangotest.AssertEqual(t, changelistIDs(t, cl), []int64{concert.ID})
		cl = changelistOf(t, env.site, "clconcert", "/?q=21", super)
		djangotest.AssertEqual(t, changelistIDs(t, cl), []int64{})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_custom_lookup_with_pk_shortcut
func TestCustomLookupWithPKShortcut(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		m, ok := db.Registry().Get("admin_changelist.CLCharPK")
		if !ok {
			t.Fatal("CLCharPK is not registered")
		}
		// Not equal to "pk".
		djangotest.AssertEqual(t, m.PrimaryKey().Attr, "char_pk")
		abc := mustCreate(t, db, &CLCharPK{CharPK: "abc"})
		abcd := mustCreate(t, db, &CLCharPK{CharPK: "abcd"})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLCharPK](site, admin.ModelAdmin{SearchFields: []string{"pk__exact"}})
		})

		for _, tc := range []struct {
			q    string
			want string
		}{
			{"abc", abc.CharPK},
			{"abcd", abcd.CharPK},
		} {
			cl := changelistOf(t, env.site, "clcharpk", "/?q="+tc.q, super)
			rows, err := cl.All(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				got = append(got, row.(*CLCharPK).CharPK)
			}
			djangotest.AssertEqual(t, got, []string{tc.want})
		}
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_search_with_exact_lookup_for_non_string_field
func TestSearchWithExactLookupForNonStringField(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		child := mustCreate(t, db, &CLChild{Name: "Asher", Age: int64Ptr(11)})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, childAdmin())
		})

		for _, tc := range []struct {
			q    string
			want []int64
		}{
			{"11", []int64{child.ID}},
			{"Asher", []int64{child.ID}},
			{"1", []int64{}},
			{"A", []int64{}},
			{"random", []int64{}},
		} {
			t.Run(tc.q, func(t *testing.T) {
				var cl *admin.TestChangeList
				// 1 query for the choices of the parent filter, 1 for the
				// filtered count, 1 for the total count. Go: the changelist
				// also loads the values of the age filter and the rows of
				// the page, which Django's lazy querysets load later.
				djangotest.AssertNumQueries(t, db, 5, func() {
					cl = changelistOf(t, env.site, "clchild", "/?q="+url.QueryEscape(tc.q), super)
				})
				djangotest.AssertEqual(t, changelistIDs(t, cl), tc.want)
			})
		}
	})
}

// childAdmin is tests/admin_changelist/admin.py::ChildAdmin. Go: the parent
// column selects the parent, the select_related of its get_queryset.
func childAdmin() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListDisplay:  []string{"name", "parent"},
		ListPerPage:  10,
		ListFilter:   []any{"parent", "age"},
		SearchFields: []string{"age__exact", "name__exact"},
	}
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_no_distinct_for_m2m_in_list_filter_without_params
func TestNoDistinctForM2MInListFilterWithoutParams(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLBand](site, admin.ModelAdmin{ListFilter: []any{"genres"}})
		})
		for _, target := range []string{"/band/", "/band/?name=test"} {
			cl := changelistOf(t, env.site, "clband", target, super)
			djangotest.AssertEqual(t, cl.Distinct, false)
		}

		// A ManyToManyField in params does have distinct applied.
		cl := changelistOf(t, env.site, "clband", "/band/?genres=0", super)
		djangotest.AssertEqual(t, cl.Distinct, true)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_custom_paginator
func TestCustomPaginator(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		parent := mustCreate(t, db, &CLParent{Name: "parent"})
		for i := 1; i <= 200; i++ {
			c := &CLChild{Name: fmt.Sprintf("name %d", i)}
			c.Parent.SetPK(parent.ID)
			mustCreate(t, db, c)
		}
		// CustomPaginationAdmin: a ChildAdmin whose paginator is
		// CustomPaginator, which has 5 rows a page and 2 orphans.
		ma := childAdmin()
		ma.GetPaginator = func(_ *http.Request, list views.ObjectList[any], _ int) *views.Paginator[any] {
			return views.NewPaginator(list, 5, views.WithOrphans(2))
		}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, ma)
		})

		cl := changelistOf(t, env.site, "clchild", "/child/", super)
		// Go: Django asserts the class of the paginator; the Go paginator
		// has the page size and the orphans of CustomPaginator.
		djangotest.AssertEqual(t, cl.Paginator.PerPage, 5)
		djangotest.AssertEqual(t, cl.Paginator.Orphans, 2)
		djangotest.AssertEqual(t, len(cl.ResultList), 5)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_action_checkbox_for_model_with_dunder_html
func TestActionCheckboxForModelWithDunderHTML(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		grandchild := mustCreate(t, db, &CLGrandChild{Name: "name"})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGrandChild](site, grandChildAdmin())
		})
		env.client.ForceLogin(super)

		// Go: the changelist page in place of the result_list tag.
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_changelist"))
		link := mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_change", grandchild.ID)
		djangotest.AssertContains(t, resp, buildTbodyHTML(grandchild.ID, grandchild.Name, link, "name",
			`<td class="field-parent__name">-</td>`+
				`<td class="field-parent__parent__name">-</td>`), djangotest.HTML())
	})
}

// grandChildAdmin is tests/admin_changelist/admin.py::GrandChildAdmin.
func grandChildAdmin() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListDisplay:  []string{"name", "parent__name", "parent__parent__name"},
		SearchFields: []string{"parent__name__exact", "parent__age__exact"},
	}
}

// buildTbodyHTML is build_tbody_html of tests/admin_changelist/tests.py: the
// body of a result list with the one row of the object with key pk and
// label str.
func buildTbodyHTML(pk int64, str, href, fieldName, extraFields string) string {
	return "<tbody><tr>" +
		`<td class="action-checkbox">` +
		`<input type="checkbox" name="_selected_action" value="` + pkString(pk) + `" ` +
		`class="action-select" aria-label="Select this object for an action - ` + str + `"></td>` +
		`<th class="field-name"><a href="` + href + `">` + fieldName + `</a></th>` +
		extraFields + "</tr></tbody>"
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_computed_list_display_localization
func TestComputedListDisplayLocalization(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		now := time.Now()
		event := mustCreate(t, db, &CLEvent{Date: orm.NewDate(now.Year(), now.Month(), now.Day())})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			// EventAdmin.
			admin.Register[CLEvent](site, admin.ModelAdmin{
				DateHierarchy: "date",
				ListDisplay:   []string{"event_date_func"},
				DisplayColumns: map[string]admin.DisplayColumn{
					"event_date_func": {Value: func(obj any) any { return obj.(*CLEvent).Date }},
				},
				HasAddPermission: func(*http.Request) bool { return false },
			})
		})
		env.client.ForceLogin(super)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clevent_changelist"))
		localized, _ := templates.Localize(event.Date)
		djangotest.AssertContains(t, resp, localized)
		djangotest.AssertNotContains(t, resp, event.Date.String())
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_blank_str_display_links
func TestBlankStrDisplayLinks(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		gc := mustCreate(t, db, &CLGrandChild{Name: "          "})
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLGrandChild](site, grandChildAdmin())
		})
		env.client.ForceLogin(super)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_changelist"))
		djangotest.AssertContains(t, resp,
			`<a href="`+mustReverse(t, env.router, "admin:admin_changelist_clgrandchild_change", gc.ID)+`">-</a>`)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_tuple_list_display
func TestTupleListDisplay(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		swallow := createSwallow(t, db, "Africa", 12.34, 22.2)
		swallow2 := createSwallow(t, db, "Africa", 12.34, 22.2)
		swallowO2O := &CLSwallowOneToOne{}
		swallowO2O.Swallow.SetPK(swallow2.ID)
		mustCreate(t, db, swallowO2O)

		env, changelistURL := swallowEnv(t, db)
		resp := env.client.Get(changelistURL)
		// just want to ensure it doesn't blow up during rendering
		djangotest.AssertContains(t, resp, swallow.Origin)
		djangotest.AssertContains(t, resp, "12.34")
		djangotest.AssertContains(t, resp, "22.2")
		// Reverse one-to-one relations should work.
		djangotest.AssertContains(t, resp, `<td class="field-clswallowonetoone">-</td>`)
		djangotest.AssertContains(t, resp,
			fmt.Sprintf(`<td class="field-clswallowonetoone">CLSwallowOneToOne object (%d)</td>`, swallowO2O.ID))
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_deterministic_order_for_model_ordered_by_its_manager
func TestDeterministicOrderForModelOrderedByItsManager(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "superuser", "secret", true, true)
		for counter := int64(1); counter <= 50; counter++ {
			mustCreate(t, db, &CLOrderedObject{ID: counter, Bool: true, Number: counter})
		}

		checkResultsOrder := func(ordering []string, ascending bool) {
			t.Helper()
			env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
				// OrderedObjectAdmin.
				admin.Register[CLOrderedObject](site, admin.ModelAdmin{ListPerPage: 10, Ordering: ordering})
			})
			counter := int64(51)
			if ascending {
				counter = 0
			}
			for page := 1; page <= 5; page++ {
				cl := changelistOf(t, env.site, "clorderedobject", fmt.Sprintf("/orderedobject/?p=%d", page), super)
				for _, result := range cl.ResultList {
					if ascending {
						counter++
					} else {
						counter--
					}
					djangotest.AssertEqual(t, result.(*CLOrderedObject).ID, counter)
				}
			}
		}

		// When no order is defined at all, use the model's default ordering
		// (i.e. 'number'). Go: CLOrderedObject orders by number in its Meta,
		// the ordering of the manager of Django's OrderedObject.
		checkResultsOrder(nil, true)

		// When an order field is defined but multiple records have the same
		// value for that field, make sure everything gets ordered by -pk as
		// well.
		checkResultsOrder([]string{"bool"}, false)

		// When order fields are defined, including the pk itself, use them.
		checkResultsOrder([]string{"bool", "-pk"}, false)
		checkResultsOrder([]string{"bool", "pk"}, true)
		checkResultsOrder([]string{"-id", "bool"}, false)
		checkResultsOrder([]string{"id", "bool"}, true)
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_dynamic_list_filter
func TestDynamicListFilter(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		parent := mustCreate(t, db, &CLParent{Name: "parent"})
		for i := range 10 {
			c := &CLChild{Name: fmt.Sprintf("child %d", i)}
			c.Parent.SetPK(parent.ID)
			mustCreate(t, db, c)
		}
		userNoParents := createTestUser(t, db, "noparents", "secret", true, true)
		userParents := createTestUser(t, db, "parents", "secret", true, true)
		// DynamicListFilterChildAdmin.
		listFilter := []any{"parent", "name", "age"}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListFilter: listFilter,
				GetListFilter: func(r *http.Request) []any {
					myListFilter := listFilter
					if u, _ := auth.GetUser(r); u.Username == "noparents" {
						myListFilter = slices.DeleteFunc(slices.Clone(myListFilter), func(v any) bool { return v == "parent" })
					}
					return myListFilter
				},
			})
		})

		// Test with user 'noparents'.
		cl := changelistOf(t, env.site, "clchild", "/child/", userNoParents)
		djangotest.AssertEqual(t, cl.ListFilter, []any{"name", "age"})

		// Test with user 'parents'.
		cl = changelistOf(t, env.site, "clchild", "/child/", userParents)
		djangotest.AssertEqual(t, cl.ListFilter, []any{"parent", "name", "age"})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_dynamic_search_fields
func TestDynamicSearchFields(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		child := createTestUser(t, db, "child", "secret", true, true)
		// DynamicSearchFieldsChildAdmin.
		searchFields := []string{"name"}
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				SearchFields: searchFields,
				GetSearchFields: func(*http.Request) []string {
					return append(slices.Clone(searchFields), "age")
				},
			})
		})

		cl := changelistOf(t, env.site, "clchild", "/child/", child)
		djangotest.AssertEqual(t, cl.SearchFields, []string{"name", "age"})
	})
}

// Ported from Django: tests/admin_changelist/tests.py::ChangeListTests.test_list_display_related_field_ordering_fields
func TestListDisplayRelatedFieldOrderingFields(t *testing.T) {
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		super := createTestUser(t, db, "super", "secret", true, true)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[CLChild](site, admin.ModelAdmin{
				ListDisplay: []string{"name", "parent__name"},
				Ordering:    []string{"parent__name"},
			})
		})

		cl := changelistOf(t, env.site, "clchild", "/", super)
		djangotest.AssertEqual(t, cl.OrderingFieldColumns(), map[int]string{2: "asc"})
	})
}

// No Go counterpart: tests/admin_changelist/tests.py::ChangeListTests.test_repr: the changelist is no value of the API, so it has no repr.
// adminLogTests runs fn on each database with admin.LogLibrary registered.
func adminLogTests(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, changelistModels(), func(t *testing.T, db *orm.DB) {
		t.Cleanup(templates.Register(admin.LogLibrary()))
		fn(t, db)
	})
}

// adminLogSyntaxError compiles src with admin.LogLibrary registered and
// checks that it fails with msg.
func adminLogSyntaxError(t *testing.T, src, msg string) {
	t.Helper()
	t.Cleanup(templates.Register(admin.LogLibrary()))
	_, err := templates.New().RenderString(src, nil)
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("error = %v, want %q", err, msg)
	}
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_custom_user_pk_not_named_id
func TestGetAdminLogCustomUserPKNotNamedID(t *testing.T) {
	adminLogTests(t, func(t *testing.T, db *orm.DB) {
		out, err := templates.New().RenderString(
			"{% load log %}{% get_admin_log 10 as admin_log for_user user %}",
			map[string]any{"user": &CLCustomIDUser{}, "log_entries": orm.Query[admin.LogEntry](db)})
		if err != nil {
			t.Fatal(err)
		}
		// This template tag just logs.
		djangotest.AssertEqual(t, out, "")
	})
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_no_user
func TestGetAdminLogNoUser(t *testing.T) {
	adminLogTests(t, func(t *testing.T, db *orm.DB) {
		user := createTestUser(t, db, "jondoe", "secret", false, false)
		if _, err := admin.LogActions(t.Context(), db, user.ID, []any{user}, admin.Addition, ""); err != nil {
			t.Fatal(err)
		}
		out, err := templates.New().RenderString(
			"{% load log %}"+
				"{% get_admin_log 100 as admin_log %}"+
				"{% for entry in admin_log %}"+
				"{{ entry|safe }}"+
				"{% endfor %}",
			map[string]any{"log_entries": orm.Query[admin.LogEntry](db)})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, out, "Added “jondoe”.")
	})
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_missing_args
func TestGetAdminLogMissingArgs(t *testing.T) {
	adminLogSyntaxError(t, "{% load log %}{% get_admin_log 10 as %}",
		"'get_admin_log' statements require two arguments")
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_non_integer_limit
func TestGetAdminLogNonIntegerLimit(t *testing.T) {
	adminLogSyntaxError(t, `{% load log %}{% get_admin_log "10" as admin_log for_user user %}`,
		"First argument to 'get_admin_log' must be an integer")
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_without_as
func TestGetAdminLogWithoutAs(t *testing.T) {
	adminLogSyntaxError(t, "{% load log %}{% get_admin_log 10 ad admin_log for_user user %}",
		"Second argument to 'get_admin_log' must be 'as'")
}

// Ported from Django: tests/admin_changelist/tests.py::GetAdminLogTests.test_without_for_user
func TestGetAdminLogWithoutForUser(t *testing.T) {
	adminLogSyntaxError(t, "{% load log %}{% get_admin_log 10 as admin_log foruser user %}",
		"Fourth argument to 'get_admin_log' must be 'for_user'")
}

// No Django test exists: {% get_admin_log %} keeps the entries of the user
// that for_user names, by its id or by a variable with the user, at most
// limit of them, and an anonymous user has none.
func TestGetAdminLogForUser(t *testing.T) {
	adminLogTests(t, func(t *testing.T, db *orm.DB) {
		ctx := t.Context()
		jon := createTestUser(t, db, "jondoe", "secret", false, false)
		ann := createTestUser(t, db, "ann", "secret", false, false)
		for _, u := range []*auth.User{jon, ann, ann} {
			if _, err := admin.LogActions(ctx, db, u.ID, []any{u}, admin.Change, ""); err != nil {
				t.Fatal(err)
			}
		}
		render := func(src string, user any) string {
			t.Helper()
			out, err := templates.New().RenderString(
				"{% get_admin_log "+src+" %}{% for entry in admin_log %}[{{ entry.object_repr }}]{% endfor %}",
				map[string]any{"user": user, "log_entries": orm.Query[admin.LogEntry](db).OrderBy("id")})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		djangotest.AssertEqual(t, render("10 as admin_log for_user user", jon), "[jondoe]")
		djangotest.AssertEqual(t, render("1 as admin_log for_user user", ann), "[ann]")
		djangotest.AssertEqual(t, render(fmt.Sprintf("10 as admin_log for_user %d", ann.ID), nil), "[ann][ann]")
		djangotest.AssertEqual(t, render("10 as admin_log for_user user", auth.AnonymousUser{}), "")
		djangotest.AssertEqual(t, render("10 as admin_log", nil), "[jondoe][ann][ann]")
	})
}

// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_add_row_selection: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_modifier_allows_multiple_section: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_selection_counter_is_synced_when_page_is_shown: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_select_all_across_pages: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_actions_warn_on_pending_edits: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_save_with_changes_warns_on_pending_action: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_save_without_changes_warns_on_pending_action: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_collapse_filters: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_collapse_filter_with_unescaped_title: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_changelist/tests.py::SeleniumTests.test_list_display_ordering: Selenium browser test of the admin JavaScript.
