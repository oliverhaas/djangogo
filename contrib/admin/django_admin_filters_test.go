package admin_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
)

// Models ported from tests/admin_filters/models.py.

type AFDepartment struct {
	ID          int64
	Code        string  `orm:"max_length=4;unique"`
	Description *string `orm:"max_length=50;blank;null"`
}

func (d AFDepartment) String() string {
	if d.Description == nil {
		return ""
	}
	return *d.Description
}

type AFEmployee struct {
	ID         int64
	Name       string               `orm:"max_length=100"`
	Department orm.FK[AFDepartment] `orm:"to_field=code"`
}

func (e AFEmployee) String() string { return e.Name }

func (AFEmployee) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"name"}}
}

type AFBook struct {
	ID             int64
	Title          string             `orm:"max_length=50"`
	Year           *int64             `orm:"null;blank"`
	Author         orm.FK[auth.User]  `orm:"null;blank;verbose_name=Verbose Author;related_name=books_authored"`
	Contributors   orm.M2M[auth.User] `orm:"blank;verbose_name=Verbose Contributors;related_name=books_contributed"`
	Employee       orm.FK[AFEmployee] `orm:"null;blank"`
	IsBestSeller   *bool              `orm:"null;blank"`
	DateRegistered *orm.Date          `orm:"null;blank"`
	Category       *string            `orm:"max_length=20;null;blank"`
	Status         string             `orm:"max_length=20;blank"`
	Availability   *bool              `orm:"null;blank"`
	// No is two characters long on purpose (Django #16080).
	No *int64 `orm:"null;blank;verbose_name=number"`
}

func (b AFBook) String() string { return b.Title }

func (AFBook) Meta() orm.Meta {
	return orm.Meta{
		VerboseName:       "book",
		VerboseNamePlural: "books",
		Choices: map[string][]orm.Choice{
			"Status": {
				orm.ChoiceOf("draft", "Draft"),
				orm.ChoiceOf("pub", "Published"),
			},
			"Availability": {
				orm.ChoiceOf(false, "Paid"),
				orm.ChoiceOf(true, "Free"),
				orm.ChoiceOf(nil, "Obscure"),
			},
			"Category": {
				orm.ChoiceOf("non-fiction", "Non-Fictional"),
				orm.ChoiceOf("fiction", "Fictional"),
				orm.ChoiceOf(nil, "Not categorized"),
				orm.ChoiceOf("", "We don't know"),
			},
		},
	}
}

// AFImprovedBook is Django's ImprovedBook. Go: its reverse query name is
// "afimprovedbook", where Django's is "improvedbook".
type AFImprovedBook struct {
	ID   int64
	Book orm.O2O[AFBook]
}

type AFTaggedItem struct {
	ID            int64
	Tag           string                           `orm:"type=slug"`
	ContentType   orm.FK[contenttypes.ContentType] `orm:"related_name=tagged_items"`
	ObjectID      int64                            `orm:"type=positive_int"`
	ContentObject contenttypes.GenericForeignKey
}

func (t AFTaggedItem) String() string { return t.Tag }

type AFBookmark struct {
	ID         int64
	URL        string `orm:"type=url"`
	Tags       contenttypes.GenericRelation[AFTaggedItem]
	NoneOrNull *string `orm:"max_length=20;blank;null"`
}

func (b AFBookmark) String() string { return b.URL }

func (AFBookmark) Meta() orm.Meta {
	return orm.Meta{
		Choices: map[string][]orm.Choice{
			"NoneOrNull": {
				orm.ChoiceOf("a", "A"),
				orm.ChoiceOf(nil, "None"),
				orm.ChoiceOf("", "-"),
			},
		},
	}
}

func adminFilterModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("admin_filters",
			&AFDepartment{},
			&AFEmployee{},
			&AFBook{},
			&AFImprovedBook{},
			&AFTaggedItem{},
			&AFBookmark{},
		),
	}
}

type afFixture struct {
	today      orm.Date
	tomorrow   orm.Date
	oneWeekAgo orm.Date
	alfred     *auth.User
	bob        *auth.User
	lisa       *auth.User
	dev        *AFDepartment
	design     *AFDepartment
	john       *AFEmployee
	jack       *AFEmployee
	djangonaut *AFBook
	bio        *AFBook
	djangoBook *AFBook
	guitar     *AFBook
}

func setupAdminFiltersFixture(t *testing.T, db *orm.DB) *afFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Now().In(timezone.Default())
	today := orm.Date{Year: now.Year(), Month: now.Month(), Day: now.Day()}
	tomorrowTime := now.AddDate(0, 0, 1)
	tomorrow := orm.Date{Year: tomorrowTime.Year(), Month: tomorrowTime.Month(), Day: tomorrowTime.Day()}
	weekAgoTime := now.AddDate(0, 0, -7)
	oneWeekAgo := orm.Date{Year: weekAgoTime.Year(), Month: weekAgoTime.Month(), Day: weekAgoTime.Day()}

	alfred := createTestUser(t, db, "alfred", "password", true, true)
	alfred.Email = "alfred@example.com"
	_ = orm.Query[auth.User](db).Save(ctx, alfred)
	bob := createTestUser(t, db, "bob", "password", false, false)
	bob.Email = "bob@example.com"
	_ = orm.Query[auth.User](db).Save(ctx, bob)
	lisa := createTestUser(t, db, "lisa", "password", false, false)
	lisa.Email = "lisa@example.com"
	_ = orm.Query[auth.User](db).Save(ctx, lisa)

	dev := &AFDepartment{Code: "DEV", Description: strPtr("Development")}
	design := &AFDepartment{Code: "DSN", Description: strPtr("Design")}
	_ = orm.Query[AFDepartment](db).Create(ctx, dev)
	_ = orm.Query[AFDepartment](db).Create(ctx, design)

	john := &AFEmployee{Name: "John Blue"}
	john.Department.SetKey(dev.Code)
	jack := &AFEmployee{Name: "Jack Red"}
	jack.Department.SetKey(design.Code)
	_ = orm.Query[AFEmployee](db).Create(ctx, john)
	_ = orm.Query[AFEmployee](db).Create(ctx, jack)

	dToday := today
	dWeek := oneWeekAgo
	b1 := &AFBook{
		Title:          "Djangonaut: an art of living",
		Year:           int64Ptr(2009),
		IsBestSeller:   boolPtr(true),
		DateRegistered: &dToday,
		Availability:   boolPtr(true),
		Category:       strPtr("non-fiction"),
		Status:         "pub",
	}
	b1.Author.SetPK(alfred.ID)
	b1.Employee.SetPK(john.ID)
	_ = orm.Query[AFBook](db).Create(ctx, b1)

	b2 := &AFBook{
		Title:        "Django: a biography",
		Year:         int64Ptr(1999),
		IsBestSeller: boolPtr(false),
		Availability: boolPtr(false),
		Category:     strPtr("fiction"),
		Status:       "draft",
		No:           int64Ptr(207),
	}
	b2.Author.SetPK(alfred.ID)
	b2.Employee.SetPK(john.ID)
	_ = orm.Query[AFBook](db).Create(ctx, b2)

	b3 := &AFBook{
		Title:          "The Django Book",
		Year:           nil,
		IsBestSeller:   nil,
		DateRegistered: &dToday,
		Availability:   boolPtr(true),
		Status:         "pub",
		No:             int64Ptr(103),
	}
	b3.Author.SetPK(bob.ID)
	b3.Employee.SetPK(jack.ID)
	_ = orm.Query[AFBook](db).Create(ctx, b3)

	b4 := &AFBook{
		Title:          "Guitar for dummies",
		Year:           int64Ptr(2002),
		IsBestSeller:   boolPtr(true),
		DateRegistered: &dWeek,
		Availability:   nil,
		Category:       strPtr(""),
		Status:         "draft",
	}
	_ = orm.Query[AFBook](db).Create(ctx, b4)
	_ = orm.Many[auth.User](db, b4, "contributors").Add(ctx, bob, lisa)

	return &afFixture{
		today:      today,
		tomorrow:   tomorrow,
		oneWeekAgo: oneWeekAgo,
		alfred:     alfred,
		bob:        bob,
		lisa:       lisa,
		dev:        dev,
		design:     design,
		john:       john,
		jack:       jack,
		djangonaut: b1,
		bio:        b2,
		djangoBook: b3,
		guitar:     b4,
	}
}

func bookAdminDefault() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListDisplay: []string{"title", "year", "author", "status"},
		ListFilter: []any{
			"year",
			"author",
			"contributors",
			"is_best_seller",
			"date_registered",
			"no",
			"status",
			"availability",
		},
		Ordering: []string{"-id"},
	}
}

// afChoice is one choice of a list filter: its display, whether it is
// selected and its query string.
type afChoice struct {
	Display     string
	Selected    bool
	QueryString string
}

// afSpecChoices returns the title and the choices of the filter at index i
// of the changelist in resp. A negative i counts from the end.
func afSpecChoices(t *testing.T, resp *djangotest.Response, i int) (string, []afChoice) {
	t.Helper()
	specs, ok := ctxVal(t, resp, "filter_specs").([]map[string]any)
	if !ok {
		t.Fatalf("filter_specs = %T, want []map[string]any", ctxVal(t, resp, "filter_specs"))
	}
	if i < 0 {
		i += len(specs)
	}
	if i < 0 || i >= len(specs) {
		t.Fatalf("filter %d of %d", i, len(specs))
	}
	raw := specs[i]["choices"].([]map[string]any)
	out := make([]afChoice, 0, len(raw))
	for _, ch := range raw {
		out = append(out, afChoice{
			Display:     ch["display"].(string),
			Selected:    ch["selected"].(bool),
			QueryString: ch["query_string"].(string),
		})
	}
	return specs[i]["title"].(string), out
}

// afSortedChoices returns choices sorted by display, for Django's
// assertCountEqual.
func afSortedChoices(choices []afChoice) []afChoice {
	out := slices.Clone(choices)
	slices.SortFunc(out, func(a, b afChoice) int { return strings.Compare(a.Display, b.Display) })
	return out
}

// afPKSet returns the primary keys of result_pks in resp sorted, for
// Django's assertCountEqual on a queryset.
func afPKSet(t *testing.T, resp *djangotest.Response) []int64 {
	t.Helper()
	pks := ctxVal(t, resp, "result_pks").([]any)
	out := make([]int64, 0, len(pks))
	for _, pk := range pks {
		out = append(out, pk.(int64))
	}
	slices.Sort(out)
	return out
}

// afSortedPKs returns pks sorted.
func afSortedPKs(pks ...int64) []int64 {
	slices.Sort(pks)
	return pks
}

// afChangelist registers ma for T on a new admin site and returns the
// client logged in as alfred and the URL of the changelist of T, whose
// model name is name.
func afChangelist[T any](t *testing.T, db *orm.DB, f *afFixture, name string, ma admin.ModelAdmin, extra ...func(*admin.AdminSite)) (*adminTestEnv, string) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[T](site, ma)
		for _, fn := range extra {
			fn(site)
		}
	})
	env.client.ForceLogin(f.alfred)
	app := "admin_filters"
	if name == "user" {
		app = "auth"
	}
	return env, mustReverse(t, env.router, "admin:"+app+"_"+name+"_changelist")
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_booleanfieldlistfilter
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_booleanfieldlistfilter_choices
func TestBooleanFieldListFilter(t *testing.T) {
	assertBooleanFieldListFilter(t, bookAdminDefault())
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_booleanfieldlistfilter_tuple
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_booleanfieldlistfilter_tuple_choices
func TestBooleanFieldListFilterTuple(t *testing.T) {
	// Go: admin.BooleanFilter is the (field, BooleanFieldListFilter) tuple.
	assertBooleanFieldListFilter(t, admin.ModelAdmin{
		ListFilter: []any{
			"year",
			"author",
			"contributors",
			admin.BooleanFilter("is_best_seller"),
			"date_registered",
			"no",
			admin.BooleanFilter("availability"),
		},
		Ordering: []string{"-id"},
	})
}

// assertBooleanFieldListFilter is Django's verify_booleanfieldlistfilter and
// verify_booleanfieldlistfilter_choices.
func assertBooleanFieldListFilter(t *testing.T, ma admin.ModelAdmin) {
	t.Helper()
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", ma)
		cases := []struct {
			query    url.Values
			want     []any
			title    string
			selected string
			qs       string
		}{
			{url.Values{"is_best_seller__exact": {"0"}}, []any{f.bio.ID}, "is best seller", "No", "?is_best_seller__exact=0"},
			{url.Values{"is_best_seller__exact": {"1"}}, []any{f.guitar.ID, f.djangonaut.ID}, "is best seller", "Yes", "?is_best_seller__exact=1"},
			{url.Values{"is_best_seller__isnull": {"True"}}, []any{f.djangoBook.ID}, "is best seller", "Unknown", "?is_best_seller__isnull=True"},
			{url.Values{"availability__exact": {"0"}}, []any{f.bio.ID}, "availability", "Paid", "?availability__exact=0"},
			{url.Values{"availability__exact": {"1"}}, []any{f.djangoBook.ID, f.djangonaut.ID}, "availability", "Free", "?availability__exact=1"},
			{url.Values{"availability__isnull": {"True"}}, []any{f.guitar.ID}, "availability", "Obscure", "?availability__isnull=True"},
			{url.Values{}, []any{f.guitar.ID, f.djangoBook.ID, f.bio.ID, f.djangonaut.ID}, "availability", "All", "?"},
		}
		for _, tc := range cases {
			resp := env.client.Get(bookURL, djangotest.Query(tc.query))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any(tc.want))
			idx := 3
			if tc.title == "availability" {
				idx = -1
			}
			title, choices := afSpecChoices(t, resp, idx)
			djangotest.AssertEqual(t, title, tc.title)
			found := false
			for _, ch := range choices {
				if ch.Display == tc.selected {
					found = true
					djangotest.AssertEqual(t, ch, afChoice{tc.selected, true, tc.qs})
				}
			}
			if !found {
				t.Errorf("%v: no choice %q in %v", tc.query, tc.selected, choices)
			}
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_choicesfieldlistfilter_has_none_choice
func TestChoicesFieldListFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, bookAdminDefault())
		})
		env.client.ForceLogin(f.alfred)
		bookURL := mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")

		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"status__exact": {"pub"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID, f.djangonaut.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?status__exact=pub">Published</a></li>`, djangotest.HTML())
		djangotest.AssertContains(t, resp, `<a href="?status__exact=draft">Draft</a>`)
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_datefieldlistfilter
func TestDateFieldListFilter(t *testing.T) {
	assertDateFieldListFilter(t)
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_datefieldlistfilter_with_time_zone_support
func TestDateFieldListFilterWithTimeZoneSupport(t *testing.T) {
	// Django's test settings have TIME_ZONE "America/Chicago".
	t.Cleanup(timezone.Configure(timezone.Config{Location: loadZone(t, "America/Chicago"), UseTZ: true}))
	assertDateFieldListFilter(t)
}

// assertDateFieldListFilter is test_datefieldlistfilter.
func assertDateFieldListFilter(t *testing.T) {
	t.Helper()
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, bookAdminDefault())
		})
		env.client.ForceLogin(f.alfred)
		bookURL := mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")

		// Today.
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{
			"date_registered__gte": {f.today.String()},
			"date_registered__lt":  {f.tomorrow.String()},
		}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID, f.djangonaut.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?date_registered__gte=`+
			f.today.String()+`&amp;date_registered__lt=`+f.tomorrow.String()+`">Today</a></li>`, djangotest.HTML())

		// Past 7 days.
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{
			"date_registered__gte": {f.oneWeekAgo.String()},
			"date_registered__lt":  {f.tomorrow.String()},
		}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangoBook.ID, f.djangonaut.ID}))

		// No date (isnull=True).
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"date_registered__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?date_registered__isnull=True">No date</a></li>`, djangotest.HTML())

		// Has date (isnull=False).
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"date_registered__isnull": {"False"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangoBook.ID, f.djangonaut.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?date_registered__isnull=False">Has date</a></li>`, djangotest.HTML())
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_allvaluesfieldlistfilter
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_allvaluesfieldlistfilter_custom_qs
func TestAllValuesFieldListFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, bookAdminDefault())
		})
		env.client.ForceLogin(f.alfred)
		bookURL := mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")

		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"year__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?year__isnull=True">-</a></li>`, djangotest.HTML())

		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"year": {"2002"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?year=2002">2002</a></li>`, djangotest.HTML())

		// Custom base queryset restricts displayed year choices to alfred's books (1999, 2009).
		envCustom := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, admin.ModelAdmin{
				ListFilter: []any{"year"},
				GetQuerysetFilter: func(*http.Request) orm.Cond {
					return orm.Q("author", f.alfred.ID)
				},
			})
		})
		envCustom.client.ForceLogin(f.alfred)
		resp = envCustom.client.Get(mustReverse(t, envCustom.router, "admin:admin_filters_afbook_changelist"))
		djangotest.AssertContains(t, resp, `?year=1999`)
		djangotest.AssertContains(t, resp, `?year=2009`)
		djangotest.AssertNotContains(t, resp, `?year=2002`)
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_foreignkey
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_foreignkey_ordering
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_foreignkey_ordering_reverse
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_foreignkey_default_ordering
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_manytomany
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_reverse_relationships
func TestRelatedFieldListFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, bookAdminDefault())
			admin.Register[AFEmployee](site, admin.ModelAdmin{
				Ordering: []string{"-name"},
			})
			admin.Register[auth.User](site, admin.ModelAdmin{
				ListFilter: []any{"books_authored", "books_contributed"},
				Ordering:   []string{"-id"},
			})
		})
		env.client.ForceLogin(f.alfred)
		bookURL := mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")

		// FK isnull=True -> guitar.
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"author__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID}))
		djangotest.AssertContains(t, resp, `By Verbose Author`)
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?author__isnull=True">-</a></li>`, djangotest.HTML())

		// FK exact -> alfred's books.
		alfredPK := strconv.FormatInt(f.alfred.ID, 10)
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"author__id__exact": {alfredPK}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID, f.djangonaut.ID}))
		djangotest.AssertContains(t, resp, `<li class="selected"><a href="?author__id__exact=`+alfredPK+`">alfred</a></li>`, djangotest.HTML())

		// M2M isnull=True -> books without contributors.
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"contributors__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID, f.bio.ID, f.djangonaut.ID}))
		djangotest.AssertContains(t, resp, `By Verbose Contributors`)

		// M2M exact -> guitar_book.
		bobPK := strconv.FormatInt(f.bob.ID, 10)
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"contributors__id__exact": {bobPK}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID}))

		// Reverse FK & reverse M2M on User.
		userURL := mustReverse(t, env.router, "admin:auth_user_changelist")
		resp = env.client.Get(userURL, djangotest.Query(url.Values{"books_authored__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.lisa.ID}))

		resp = env.client.Get(userURL, djangotest.Query(url.Values{"books_contributed__isnull": {"True"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.alfred.ID}))

		// Related ordering respects related ModelAdmin.Ordering (-name puts John Blue before Jack Red).
		envOrder := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFEmployee](site, admin.ModelAdmin{Ordering: []string{"-name"}})
			admin.Register[AFBook](site, admin.ModelAdmin{ListFilter: []any{"employee"}})
		})
		envOrder.client.ForceLogin(f.alfred)
		resp = envOrder.client.Get(mustReverse(t, envOrder.router, "admin:admin_filters_afbook_changelist"))
		idxJohn := indexOf(string(resp.Body), "John Blue")
		idxJack := indexOf(string(resp.Body), "Jack Red")
		if idxJohn < 0 || idxJohn >= idxJack {
			t.Fatalf("expected John Blue before Jack Red under reverse ordering, got %d, %d", idxJohn, idxJack)
		}

		// Without related ModelAdmin, respects Meta.Ordering (name puts Jack Red before John Blue).
		envMetaOrder := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, admin.ModelAdmin{ListFilter: []any{"employee"}})
		})
		envMetaOrder.client.ForceLogin(f.alfred)
		resp = envMetaOrder.client.Get(mustReverse(t, envMetaOrder.router, "admin:admin_filters_afbook_changelist"))
		idxJohn = indexOf(string(resp.Body), "John Blue")
		idxJack = indexOf(string(resp.Body), "Jack Red")
		if idxJack < 0 || idxJack >= idxJohn {
			t.Fatalf("expected Jack Red before John Blue under Meta.Ordering, got %d, %d", idxJack, idxJohn)
		}
	})
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_foreignkey
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_manytomany
func TestRelatedOnlyFieldListFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, admin.ModelAdmin{
				ListFilter: []any{
					admin.RelatedOnlyFilter("author"),
					admin.RelatedOnlyFilter("contributors"),
				},
			})
		})
		env.client.ForceLogin(f.alfred)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_filters_afbook_changelist"))
		// Lisa authored no books, so she must NOT appear under author filter.
		djangotest.AssertContains(t, resp, "?author__id__exact="+strconv.FormatInt(f.alfred.ID, 10))
		djangotest.AssertContains(t, resp, "?author__id__exact="+strconv.FormatInt(f.bob.ID, 10))
		djangotest.AssertNotContains(t, resp, "?author__id__exact="+strconv.FormatInt(f.lisa.ID, 10))
		// Alfred contributed to no books, so he must NOT appear under contributors filter.
		djangotest.AssertNotContains(t, resp, "?contributors__id__exact="+strconv.FormatInt(f.alfred.ID, 10))
		djangotest.AssertContains(t, resp, "?contributors__id__exact="+strconv.FormatInt(f.bob.ID, 10))
		djangotest.AssertContains(t, resp, "?contributors__id__exact="+strconv.FormatInt(f.lisa.ID, 10))
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_fieldlistfilter_underscorelookup_tuple
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_fieldlistfilter_invalid_lookup_parameters
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_simplelistfilter
func TestSimpleEmptyAndInvalidListFilters(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[AFBook](site, admin.ModelAdmin{
				ListDisplay: []string{"title", "year"},
				ListFilter: []any{
					"author",
					afDecadeFilter(),
					admin.AllValuesFilter("author__email"),
					admin.EmptyFilter("category"),
				},
				Ordering: []string{"-id"},
			})
		})
		env.client.ForceLogin(f.alfred)
		bookURL := mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")

		// SimpleListFilter alone and combined with FK filter.
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"publication-decade": {"the 80s"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_count"), any(0))

		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"publication-decade": {"the 90s"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID}))

		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"publication-decade": {"the 00s"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangonaut.ID}))

		resp = env.client.Get(bookURL, djangotest.Query(url.Values{
			"publication-decade": {"the 00s"},
			"author__id__exact":  {strconv.FormatInt(f.alfred.ID, 10)},
		}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangonaut.ID}))

		// Spanning AllValuesFieldListFilter on author__email.
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"author__email": {"alfred@example.com"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID, f.djangonaut.ID}))

		// EmptyFieldListFilter on category (empty string or NULL).
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"category__isempty": {"1"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangoBook.ID}))
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"category__isempty": {"0"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID, f.djangonaut.ID}))

		// Invalid lookup value redirects to ?e=1.
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"author__id__exact": {"StringNotInteger!"}}))
		djangotest.AssertRedirects(t, resp, bookURL+"?e=1", djangotest.FetchRedirectResponse(false))

		// Disallowed relational lookup returns 400 Bad Request.
		resp = env.client.Get(bookURL, djangotest.Query(url.Values{"author__password__startswith": {"pbkdf2"}}))
		djangotest.AssertStatus(t, resp, http.StatusBadRequest)
	})
}

// afDecadeFilter is Django's DecadeListFilterWithTitleAndParameter. Its
// "other" lookup filters nothing, so the filter shows no count for it.
func afDecadeFilter() admin.SimpleListFilter {
	return admin.SimpleListFilter{
		Title:         "publication decade",
		ParameterName: "publication-decade",
		Lookups: func(*http.Request) []admin.FilterLookup {
			return []admin.FilterLookup{
				{Value: "the 80s", Display: "the 1980's"},
				{Value: "the 90s", Display: "the 1990's"},
				{Value: "the 00s", Display: "the 2000's"},
				{Value: "other", Display: "other decades"},
			}
		},
		Filter: func(_ *http.Request, val string, _ bool) (orm.Cond, bool) {
			switch val {
			case "the 80s":
				return orm.Q("year__gte", 1980, "year__lte", 1989), true
			case "the 90s":
				return orm.Q("year__gte", 1990, "year__lte", 1999), true
			case "the 00s":
				return orm.Q("year__gte", 2000, "year__lte", 2009), true
			default:
				return orm.Cond{}, false
			}
		},
	}
}

// afDepartmentOwnershipFilter is Django's DepartmentOwnershipListFilter. It
// annotates the books with the count of their DEV department as Django's
// does, and selects them with a pk__in subquery, since a Go filter returns a
// condition and not a queryset.
func afDepartmentOwnershipFilter(db *orm.DB) admin.SimpleListFilter {
	return admin.SimpleListFilter{
		Title:         "Department Ownership",
		ParameterName: "department_ownership",
		Lookups: func(*http.Request) []admin.FilterLookup {
			return []admin.FilterLookup{
				{Value: "DEV_OWNED", Display: "Owned by Dev Department"},
				{Value: "OTHER", Display: "Other"},
			}
		},
		Filter: func(_ *http.Request, val string, _ bool) (orm.Cond, bool) {
			owned := orm.Query[AFBook](db).Annotate(
				"owned_book_count",
				orm.Count("employee__department").Filter("employee__department__code", "DEV"),
			)
			switch val {
			case "DEV_OWNED":
				return orm.Q("pk__in", owned.Filter("owned_book_count__gt", 0).ValuesList("pk")), true
			case "OTHER":
				return orm.Q("pk__in", owned.Filter("owned_book_count", 0).ValuesList("pk")), true
			default:
				return orm.Cond{}, false
			}
		},
	}
}

// afDecadeFilterBookAdmin is Django's DecadeFilterBookAdmin with show_facets.
func afDecadeFilterBookAdmin(db *orm.DB, show admin.ShowFacets) admin.ModelAdmin {
	return admin.ModelAdmin{
		EmptyValueDisplay: "???",
		ListFilter: []any{
			"author",
			afDecadeFilter(),
			"is_best_seller",
			"category",
			"date_registered",
			admin.AllValuesFilter("author__email"),
			admin.RelatedOnlyFilter("contributors"),
			admin.EmptyFilter("category"),
			afDepartmentOwnershipFilter(db),
		},
		Ordering:   []string{"-id"},
		ShowFacets: show,
	}
}

// afFilterChoices returns the displays and the query strings of the choices
// of each filter of the changelist in resp.
func afFilterChoices(t *testing.T, resp *djangotest.Response) (displays, queryStrings [][]string) {
	t.Helper()
	specs, ok := ctxVal(t, resp, "filter_specs").([]map[string]any)
	if !ok {
		t.Fatalf("filter_specs = %T, want []map[string]any", ctxVal(t, resp, "filter_specs"))
	}
	for _, spec := range specs {
		var ds, qs []string
		for _, ch := range spec["choices"].([]map[string]any) {
			ds = append(ds, ch["display"].(string))
			qs = append(qs, ch["query_string"].(string))
		}
		displays = append(displays, ds)
		queryStrings = append(queryStrings, qs)
	}
	return displays, queryStrings
}

// afFacetsSetUp registers DecadeFilterBookAdmin with show and returns the
// URL of its changelist, logged in as alfred.
func afFacetsSetUp(t *testing.T, db *orm.DB, f *afFixture, show admin.ShowFacets) (*adminTestEnv, string) {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[AFBook](site, afDecadeFilterBookAdmin(db, show))
	})
	env.client.ForceLogin(f.alfred)
	return env, mustReverse(t, env.router, "admin:admin_filters_afbook_changelist")
}

// assertFacets is Django's ListFiltersTests._test_facets: every filter counts
// the four books, and each link keeps queryString when it is not empty.
func assertFacets(t *testing.T, f *afFixture, resp *djangotest.Response, queryString string) {
	t.Helper()
	djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangoBook.ID, f.bio.ID, f.djangonaut.ID}))
	expectedDateFilters := []string{"Any date (4)", "Today (2)", "Past 7 days (3)"}
	switch {
	case f.today.Month == f.oneWeekAgo.Month && f.today.Year == f.oneWeekAgo.Year:
		expectedDateFilters = append(expectedDateFilters, "This month (3)", "This year (3)")
	case f.today.Year == f.oneWeekAgo.Year:
		expectedDateFilters = append(expectedDateFilters, "This month (2)", "This year (3)")
	default:
		expectedDateFilters = append(expectedDateFilters, "This month (2)", "This year (2)")
	}
	expectedDateFilters = append(expectedDateFilters, "No date (1)", "Has date (3)")
	// No Go counterpart: connection.features.interprets_empty_strings_as_nulls
	// (Oracle) is false on every supported database.
	want := [][]string{
		// RelatedFieldListFilter.
		{"All", "alfred (2)", "bob (1)", "lisa (0)", "??? (1)"},
		// SimpleListFilter.
		{"All", "the 1980's (0)", "the 1990's (1)", "the 2000's (2)", "other decades (-)"},
		// BooleanFieldListFilter.
		{"All", "Yes (2)", "No (1)", "Unknown (1)"},
		// ChoicesFieldListFilter.
		{"All", "Non-Fictional (1)", "Fictional (1)", "We don't know (1)", "Not categorized (1)"},
		// DateFieldListFilter.
		expectedDateFilters,
		// AllValuesFieldListFilter.
		{"All", "alfred@example.com (2)", "bob@example.com (1)", "lisa@example.com (0)"},
		// RelatedOnlyFieldListFilter.
		{"All", "bob (1)", "lisa (1)", "??? (3)"},
		// EmptyFieldListFilter.
		{"All", "Empty (2)", "Not empty (2)"},
		// SimpleListFilter with join relations.
		{"All", "Owned by Dev Department (2)", "Other (2)"},
	}
	displays, queryStrings := afFilterChoices(t, resp)
	djangotest.AssertEqual(t, displays, want)
	if queryString != "" {
		for _, qs := range queryStrings {
			for _, q := range qs {
				if !strings.Contains(q, queryString) {
					t.Errorf("query string %q lacks %q", q, queryString)
				}
			}
		}
	}
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_facets_always
func TestFacetsAlways(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afFacetsSetUp(t, db, f, admin.ShowFacetsAlways)
		assertFacets(t, f, env.client.Get(bookURL), "")
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_facets_no_filter
func TestFacetsNoFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afFacetsSetUp(t, db, f, admin.ShowFacetsAllow)
		assertFacets(t, f, env.client.Get(bookURL+"?_facets"), "_facets")
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_facets_filter
func TestFacetsFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afFacetsSetUp(t, db, f, admin.ShowFacetsAllow)
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{
			"author__id__exact": {strconv.FormatInt(f.alfred.ID, 10)},
			"_facets":           {""},
		}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID, f.djangonaut.ID}))
		want := [][]string{
			// RelatedFieldListFilter.
			{"All", "alfred (2)", "bob (1)", "lisa (0)", "??? (1)"},
			// SimpleListFilter.
			{"All", "the 1980's (0)", "the 1990's (1)", "the 2000's (1)", "other decades (-)"},
			// BooleanFieldListFilter.
			{"All", "Yes (1)", "No (1)", "Unknown (0)"},
			// ChoicesFieldListFilter.
			{"All", "Non-Fictional (1)", "Fictional (1)", "We don't know (0)", "Not categorized (0)"},
			// DateFieldListFilter.
			{"Any date (2)", "Today (1)", "Past 7 days (1)", "This month (1)", "This year (1)", "No date (1)", "Has date (1)"},
			// AllValuesFieldListFilter.
			{"All", "alfred@example.com (2)", "bob@example.com (0)", "lisa@example.com (0)"},
			// RelatedOnlyFieldListFilter.
			{"All", "bob (0)", "lisa (0)", "??? (2)"},
			// EmptyFieldListFilter.
			{"All", "Empty (0)", "Not empty (2)"},
			// SimpleListFilter with join relations.
			{"All", "Owned by Dev Department (2)", "Other (0)"},
		}
		displays, queryStrings := afFilterChoices(t, resp)
		djangotest.AssertEqual(t, displays, want)
		for _, qs := range queryStrings {
			for _, q := range qs {
				if !strings.Contains(q, "_facets") {
					t.Errorf("query string %q lacks _facets", q)
				}
			}
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_facets_disallowed
func TestFacetsDisallowed(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afFacetsSetUp(t, db, f, admin.ShowFacetsNever)
		// Facets are not visible even when in the url query.
		resp := env.client.Get(bookURL + "?_facets")
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.guitar.ID, f.djangoBook.ID, f.bio.ID, f.djangonaut.ID}))
		want := [][]string{
			// RelatedFieldListFilter.
			{"All", "alfred", "bob", "lisa", "???"},
			// SimpleListFilter.
			{"All", "the 1980's", "the 1990's", "the 2000's", "other decades"},
			// BooleanFieldListFilter.
			{"All", "Yes", "No", "Unknown"},
			// ChoicesFieldListFilter.
			{"All", "Non-Fictional", "Fictional", "We don't know", "Not categorized"},
			// DateFieldListFilter.
			{"Any date", "Today", "Past 7 days", "This month", "This year", "No date", "Has date"},
			// AllValuesFieldListFilter.
			{"All", "alfred@example.com", "bob@example.com", "lisa@example.com"},
			// RelatedOnlyFieldListFilter.
			{"All", "bob", "lisa", "???"},
			// EmptyFieldListFilter.
			{"All", "Empty", "Not empty"},
			// SimpleListFilter with join relations.
			{"All", "Owned by Dev Department", "Other"},
		}
		displays, _ := afFilterChoices(t, resp)
		djangotest.AssertEqual(t, displays, want)
	})
}

// No Go counterpart: tests/admin_filters/tests.py::FacetsMixinTests.test_get_facet_counts
// checks the NotImplementedError of an abstract Python method.
//
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_lookup_using_custom_divider
//
// Filter __in lookups with a custom divider. Go: the ListSeparator of a
// FieldFilter stands for the list_separator of a FieldListFilter subclass.
func TestLookupUsingCustomDivider(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		jane := &AFEmployee{Name: "Jane,Green"}
		jane.Department.SetKey(f.design.Code)
		afCreate(t, db, jane)
		env, empURL := afChangelist[AFEmployee](t, db, f, "afemployee", admin.ModelAdmin{
			ListDisplay: []string{"name", "department"},
			ListFilter:  []any{admin.FieldFilter{Field: "name", ListSeparator: "|"}},
		})

		// test for lookup with custom divider
		resp := env.client.Get(empURL, djangotest.Query(url.Values{"name__in": {jane.Name + "|" + f.jack.Name}}))
		// Go: AFEmployee orders by name, so Jack comes before Jane.
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.jack.ID, jane.ID}))

		// test for lookup with comma in the lookup string
		resp = env.client.Get(empURL, djangotest.Query(url.Values{"name": {jane.Name}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{jane.ID}))
	})
}

// afSave saves obj and fails the test on error.
func afSave[T any](t *testing.T, db *orm.DB, obj *T) {
	t.Helper()
	if err := orm.Query[T](db).Save(context.Background(), obj); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// afCreate creates obj and fails the test on error.
func afCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return obj
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedfieldlistfilter_reverse_relationships_default_ordering
func TestRelatedFieldListFilterReverseRelationshipsDefaultOrdering(t *testing.T) {
	// Go: a Meta cannot change for one test, so the test reads the ordering
	// of AFEmployee (name) through the reverse relation of AFDepartment, in
	// place of the ordering of Book set for the reverse relations of User.
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, deptURL := afChangelist[AFDepartment](t, db, f, "afdepartment", admin.ModelAdmin{
			ListFilter: []any{"afemployee"},
		})
		_, choices := afSpecChoices(t, env.client.Get(deptURL), 0)
		djangotest.AssertEqual(t, choices[1:3], []afChoice{
			{"Jack Red", false, "?afemployee__id__exact=" + strconv.FormatInt(f.jack.ID, 10)},
			{"John Blue", false, "?afemployee__id__exact=" + strconv.FormatInt(f.john.ID, 10)},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_foreignkey_reverse_relationships
func TestRelatedOnlyFieldListFilterForeignKeyReverseRelationships(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		f.djangonaut.Employee.SetPK(f.john.ID)
		afSave(t, db, f.djangonaut)
		f.djangoBook.Employee.SetPK(f.jack.ID)
		afSave(t, db, f.djangoBook)

		// Go: the reverse query name of AFBook.Employee is "afbook".
		env, empURL := afChangelist[AFEmployee](t, db, f, "afemployee", admin.ModelAdmin{
			ListFilter: []any{admin.RelatedOnlyFilter("afbook")},
		})
		_, choices := afSpecChoices(t, env.client.Get(empURL), 0)
		displays := make([]string, 0, len(choices)-1)
		for _, ch := range choices[1:] {
			displays = append(displays, ch.Display)
		}
		slices.Sort(displays)
		djangotest.AssertEqual(t, displays, []string{"-", "Django: a biography", "Djangonaut: an art of living", "The Django Book"})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_manytomany_reverse_relationships
func TestRelatedOnlyFieldListFilterManyToManyReverseRelationships(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, userURL := afChangelist[auth.User](t, db, f, "user", admin.ModelAdmin{
			ListFilter: []any{admin.RelatedOnlyFilter("books_contributed")},
		})
		_, choices := afSpecChoices(t, env.client.Get(userURL), 0)
		djangotest.AssertEqual(t, choices[1:len(choices)-1], []afChoice{
			{"Guitar for dummies", false, "?books_contributed__id__exact=" + strconv.FormatInt(f.guitar.ID, 10)},
		})
	})
}

// afAlbertFixture adds Albert Green of the DEV department as the employee
// of the Djangonaut book, and Jack Red as the employee of the biography.
func afAlbertFixture(t *testing.T, db *orm.DB, f *afFixture) *AFEmployee {
	t.Helper()
	albert := &AFEmployee{Name: "Albert Green"}
	albert.Department.SetKey(f.dev.Code)
	afCreate(t, db, albert)
	f.djangonaut.Employee.SetPK(albert.ID)
	afSave(t, db, f.djangonaut)
	f.bio.Employee.SetPK(f.jack.ID)
	afSave(t, db, f.bio)
	return albert
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_foreignkey_ordering
func TestRelatedOnlyFieldListFilterForeignKeyOrdering(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		albert := afAlbertFixture(t, db, f)
		// Go: AFEmployee orders by name in its Meta, so the ModelAdmin
		// orders by -name to tell the two orderings apart.
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{
			ListFilter: []any{admin.RelatedOnlyFilter("employee")},
		}, func(site *admin.AdminSite) {
			admin.Register[AFEmployee](site, admin.ModelAdmin{Ordering: []string{"-name"}})
		})
		_, choices := afSpecChoices(t, env.client.Get(bookURL), 0)
		djangotest.AssertEqual(t, choices[1:3], []afChoice{
			{"Jack Red", false, "?employee__id__exact=" + strconv.FormatInt(f.jack.ID, 10)},
			{"Albert Green", false, "?employee__id__exact=" + strconv.FormatInt(albert.ID, 10)},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_foreignkey_default_ordering
func TestRelatedOnlyFieldListFilterForeignKeyDefaultOrdering(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		albert := afAlbertFixture(t, db, f)
		// Go: AFEmployee orders by name in its Meta for every test.
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{
			ListFilter: []any{admin.RelatedOnlyFilter("employee")},
		})
		_, choices := afSpecChoices(t, env.client.Get(bookURL), 0)
		djangotest.AssertEqual(t, choices[1:3], []afChoice{
			{"Albert Green", false, "?employee__id__exact=" + strconv.FormatInt(albert.ID, 10)},
			{"Jack Red", false, "?employee__id__exact=" + strconv.FormatInt(f.jack.ID, 10)},
		})
	})
}

// afBookAdminRelatedOnlyFilter is Django's BookAdminRelatedOnlyFilter.
func afBookAdminRelatedOnlyFilter() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListFilter: []any{
			"year",
			"is_best_seller",
			"date_registered",
			"no",
			admin.RelatedOnlyFilter("author"),
			admin.RelatedOnlyFilter("contributors"),
			admin.RelatedOnlyFilter("employee__department"),
		},
		Ordering: []string{"-id"},
	}
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_relatedonlyfieldlistfilter_underscorelookup_foreignkey
func TestRelatedOnlyFieldListFilterUnderscoreLookupForeignKey(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		afCreate(t, db, &AFDepartment{Code: "TEST", Description: strPtr("Testing")})
		f.djangonaut.Employee.SetPK(f.john.ID)
		afSave(t, db, f.djangonaut)
		f.bio.Employee.SetPK(f.jack.ID)
		afSave(t, db, f.bio)

		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afBookAdminRelatedOnlyFilter())
		// Only the departments in use are choices, by the code that
		// references them. The department of an employee is required, so
		// there is no empty choice after them.
		_, choices := afSpecChoices(t, env.client.Get(bookURL), 6)
		djangotest.AssertEqual(t, afSortedChoices(choices[1:]), []afChoice{
			{"Design", false, "?employee__department__code__exact=DSN"},
			{"Development", false, "?employee__department__code__exact=DEV"},
		})
	})
}

// afBookmarks creates the bookmarks of djangoproject.com, python.org and
// kernel.org, each tagged with the matching tag of tags when there is one.
func afBookmarks(t *testing.T, db *orm.DB, tags ...string) (djangoBM, pythonBM, kernelBM *AFBookmark) {
	t.Helper()
	ctx := context.Background()
	djangoBM = afCreate(t, db, &AFBookmark{URL: "https://www.djangoproject.com/"})
	pythonBM = afCreate(t, db, &AFBookmark{URL: "https://www.python.org/"})
	kernelBM = afCreate(t, db, &AFBookmark{URL: "https://www.kernel.org/"})
	for i, bm := range []*AFBookmark{djangoBM, pythonBM, kernelBM} {
		if i >= len(tags) {
			break
		}
		item := &AFTaggedItem{Tag: tags[i]}
		if err := contenttypes.SetObject(ctx, db, item, "content_object", bm); err != nil {
			t.Fatalf("SetObject: %v", err)
		}
		afCreate(t, db, item)
	}
	return djangoBM, pythonBM, kernelBM
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_listfilter_genericrelation
func TestListFilterGenericRelation(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		djangoBM, pythonBM, _ := afBookmarks(t, db, "python", "python", "linux")
		env, bmURL := afChangelist[AFBookmark](t, db, f, "afbookmark", admin.ModelAdmin{
			ListFilter: []any{"tags__tag"},
		})
		resp := env.client.Get(bmURL, djangotest.Query(url.Values{"tags__tag": {"python"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{pythonBM.ID, djangoBM.ID}))
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_fieldlistfilter_multiple_invalid_lookup_parameters
func TestFieldListFilterMultipleInvalidLookupParameters(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", bookAdminDefault())
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{
			"author__id__exact": {strconv.FormatInt(f.alfred.ID, 10) + "," + strconv.FormatInt(f.bob.ID, 10)},
		}))
		djangotest.AssertRedirects(t, resp, bookURL+"?e=1", djangotest.FetchRedirectResponse(false))
	})
}

// afAssertImproperlyConfigured checks that the changelist of the model slug
// of admin_filters fails with the ImproperlyConfigured error want, Django's
// assertRaisesMessage(ImproperlyConfigured, want) around
// get_changelist_instance, and that the page at url is a 500.
//
// Go: the changelist view answers the error with the 500 page.
func afAssertImproperlyConfigured(t *testing.T, env *adminTestEnv, slug, url, want string) {
	t.Helper()
	err := admin.ChangeListError(env.site, "admin_filters", slug, httptest.NewRequest(http.MethodGet, url, nil))
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) || ic.Msg != want {
		t.Errorf("ChangeListError = %v, want ImproperlyConfigured %q", err, want)
	}
	djangotest.AssertStatus(t, env.client.Get(url), http.StatusInternalServerError)
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_listfilter_without_title
func TestListFilterWithoutTitle(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		filter.Title = ""
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		// Go: a SimpleListFilter has no class name, so the message names
		// its parameter.
		afAssertImproperlyConfigured(t, env, "afbook", bookURL,
			"The list filter 'publication-decade' does not specify a 'title'.")
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_simplelistfilter_without_parameter
func TestSimpleListFilterWithoutParameter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		filter.ParameterName = ""
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		// Go: a SimpleListFilter has no class name, so the message names
		// its title.
		afAssertImproperlyConfigured(t, env, "afbook", bookURL,
			"The list filter 'publication decade' does not specify a 'parameter_name'.")
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_simplelistfilter_with_none_returning_lookups
func TestSimpleListFilterWithNoneReturningLookups(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		filter.Lookups = func(*http.Request) []admin.FilterLookup { return nil }
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		specs := ctxVal(t, env.client.Get(bookURL), "filter_specs").([]map[string]any)
		djangotest.AssertEqual(t, len(specs), 0)
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_filter_with_failing_queryset
func TestFilterWithFailingQueryset(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		zero := 0
		filter.Filter = func(*http.Request, string, bool) (orm.Cond, bool) {
			_ = 1 / zero
			return orm.Cond{}, false
		}
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		// The failure of the filter reaches the caller and is not swallowed.
		defer func() {
			err, ok := recover().(error)
			if !ok || !strings.Contains(err.Error(), "divide by zero") {
				t.Errorf("panic = %v, want a division by zero", err)
			}
		}()
		env.client.Get(bookURL)
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_simplelistfilter_with_queryset_based_lookups
func TestSimpleListFilterWithQuerysetBasedLookups(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		filter.Lookups = func(r *http.Request) []admin.FilterLookup {
			var out []admin.FilterLookup
			for _, lk := range []struct {
				from, to       int
				value, display string
			}{
				{1980, 1989, "the 80s", "the 1980's"},
				{1990, 1999, "the 90s", "the 1990's"},
				{2000, 2009, "the 00s", "the 2000's"},
			} {
				ok, err := orm.Query[AFBook](db).Filter("year__gte", lk.from, "year__lte", lk.to).Exists(r.Context())
				if err != nil {
					t.Errorf("Exists: %v", err)
				}
				if ok {
					out = append(out, admin.FilterLookup{Value: lk.value, Display: lk.display})
				}
			}
			return out
		}
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		title, choices := afSpecChoices(t, env.client.Get(bookURL), 0)
		djangotest.AssertEqual(t, title, "publication decade")
		djangotest.AssertEqual(t, choices, []afChoice{
			{"All", true, "?"},
			{"the 1990's", false, "?publication-decade=the+90s"},
			{"the 2000's", false, "?publication-decade=the+00s"},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_multi_related_field_filter
func TestMultiRelatedFieldFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afDecadeFilterBookAdmin(db, admin.ShowFacetsAllow))
		alfredPK := strconv.FormatInt(f.alfred.ID, 10)
		bobPK := strconv.FormatInt(f.bob.ID, 10)
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"author__id__exact": {alfredPK, bobPK}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID, f.bio.ID, f.djangonaut.ID}))
		_, choices := afSpecChoices(t, resp, 0)
		djangotest.AssertEqual(t, choices[:4], []afChoice{
			{"All", false, "?"},
			{"alfred", true, "?author__id__exact=" + alfredPK},
			{"bob", true, "?author__id__exact=" + bobPK},
			{"lisa", false, "?author__id__exact=" + strconv.FormatInt(f.lisa.ID, 10)},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_multi_choice_field_filter
func TestMultiChoiceFieldFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afDecadeFilterBookAdmin(db, admin.ShowFacetsAllow))
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"category__exact": {"non-fiction", "fiction"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID, f.djangonaut.ID}))
		_, choices := afSpecChoices(t, resp, 3)
		djangotest.AssertEqual(t, choices, []afChoice{
			{"All", false, "?"},
			{"Non-Fictional", true, "?category__exact=non-fiction"},
			{"Fictional", true, "?category__exact=fiction"},
			{"We don't know", false, "?category__exact="},
			{"Not categorized", false, "?category__isnull=True"},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_multi_all_values_field_filter
func TestMultiAllValuesFieldFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afDecadeFilterBookAdmin(db, admin.ShowFacetsAllow))
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"author__email": {"bob@example.com", "lisa@example.com"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.djangoBook.ID}))
		_, choices := afSpecChoices(t, resp, 5)
		djangotest.AssertEqual(t, choices[:4], []afChoice{
			{"All", false, "?"},
			{"alfred@example.com", false, "?author__email=alfred%40example.com"},
			{"bob@example.com", true, "?author__email=bob%40example.com"},
			{"lisa@example.com", true, "?author__email=lisa%40example.com"},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_two_characters_long_field
func TestTwoCharactersLongField(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", bookAdminDefault())
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"no": {"207"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID}))
		title, choices := afSpecChoices(t, resp, 5)
		djangotest.AssertEqual(t, title, "number")
		djangotest.AssertEqual(t, choices[2], afChoice{"207", true, "?no=207"})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_parameter_ends_with__in__or__isnull
func TestParameterEndsWithInOrIsnull(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		for _, param := range []string{"decade__in", "decade__isnull"} {
			filter := afDecadeFilter()
			filter.ParameterName = param
			env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
			resp := env.client.Get(bookURL, djangotest.Query(url.Values{param: {"the 90s"}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.bio.ID}))
			title, choices := afSpecChoices(t, resp, 0)
			djangotest.AssertEqual(t, title, "publication decade")
			djangotest.AssertEqual(t, choices[2], afChoice{"the 1990's", true, "?" + param + "=the+90s"})
		}
	})
}

// afDepartmentFilter is Django's DepartmentListFilterLookupWithNonStringValue
// under the parameter name param. Go: FilterLookup.Value is a string, so the
// lookups format the id of the department.
func afDepartmentFilter(db *orm.DB, param string) admin.SimpleListFilter {
	return admin.SimpleListFilter{
		Title:         "department",
		ParameterName: param,
		Lookups: func(r *http.Request) []admin.FilterLookup {
			rows, err := orm.Query[AFEmployee](db).
				ValuesList("department__id", "department__code").
				Distinct().
				OrderBy("department__id").
				All(r.Context())
			if err != nil {
				panic(err)
			}
			out := make([]admin.FilterLookup, 0, len(rows))
			for _, row := range rows {
				out = append(out, admin.FilterLookup{Value: fmt.Sprint(row[0]), Display: fmt.Sprint(row[1])})
			}
			return out
		},
		Filter: func(_ *http.Request, val string, _ bool) (orm.Cond, bool) {
			if val == "" {
				return orm.Cond{}, false
			}
			return orm.Q("department__id", val), true
		},
	}
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_lookup_with_non_string_value
// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_lookup_with_non_string_value_underscored
func TestLookupWithNonStringValue(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		devPK := strconv.FormatInt(f.dev.ID, 10)
		for _, param := range []string{"department", "department__whatever"} {
			env, empURL := afChangelist[AFEmployee](t, db, f, "afemployee", admin.ModelAdmin{
				ListDisplay: []string{"name", "department"},
				ListFilter:  []any{afDepartmentFilter(db, param)},
			})
			resp := env.client.Get(empURL, djangotest.Query(url.Values{param: {devPK}}))
			djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.john.ID}))
			title, choices := afSpecChoices(t, resp, -1)
			djangotest.AssertEqual(t, title, "department")
			djangotest.AssertEqual(t, choices[1], afChoice{"DEV", true, "?" + param + "=" + devPK})
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_fk_with_to_field
func TestFKWithToField(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, empURL := afChangelist[AFEmployee](t, db, f, "afemployee", admin.ModelAdmin{
			ListDisplay: []string{"name", "department"},
			ListFilter:  []any{"department"},
		})
		resp := env.client.Get(empURL)
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.jack.ID, f.john.ID}))
		title, choices := afSpecChoices(t, resp, -1)
		djangotest.AssertEqual(t, title, "department")
		djangotest.AssertEqual(t, afSortedChoices(choices), []afChoice{
			{"All", true, "?"},
			{"Design", false, "?department__code__exact=DSN"},
			{"Development", false, "?department__code__exact=DEV"},
		})

		// Filter by the Development department.
		resp = env.client.Get(empURL, djangotest.Query(url.Values{"department__code__exact": {"DEV"}}))
		djangotest.AssertEqual(t, ctxVal(t, resp, "result_pks"), any([]any{f.john.ID}))
		title, choices = afSpecChoices(t, resp, -1)
		djangotest.AssertEqual(t, title, "department")
		djangotest.AssertEqual(t, afSortedChoices(choices), []afChoice{
			{"All", false, "?"},
			{"Design", false, "?department__code__exact=DSN"},
			{"Development", true, "?department__code__exact=DEV"},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_lookup_with_dynamic_value
func TestLookupWithDynamicValue(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		filter := afDecadeFilter()
		// Go: the lookups read the value of the filter from the request,
		// where Django's call self.value().
		filter.Lookups = func(r *http.Request) []admin.FilterLookup {
			switch r.URL.Query().Get("publication-decade") {
			case "the 80s":
				return []admin.FilterLookup{{Value: "the 90s", Display: "the 1990's"}}
			case "the 90s":
				return []admin.FilterLookup{{Value: "the 80s", Display: "the 1980's"}}
			default:
				return []admin.FilterLookup{
					{Value: "the 80s", Display: "the 1980's"},
					{Value: "the 90s", Display: "the 1990's"},
				}
			}
		}
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		for _, tc := range []struct {
			query url.Values
			want  []string
		}{
			{url.Values{}, []string{"All", "the 1980's", "the 1990's"}},
			{url.Values{"publication-decade": {"the 80s"}}, []string{"All", "the 1990's"}},
			{url.Values{"publication-decade": {"the 90s"}}, []string{"All", "the 1980's"}},
		} {
			title, choices := afSpecChoices(t, env.client.Get(bookURL, djangotest.Query(tc.query)), 0)
			djangotest.AssertEqual(t, title, "publication decade")
			var displays []string
			for _, ch := range choices {
				displays = append(displays, ch.Display)
			}
			djangotest.AssertEqual(t, displays, tc.want)
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_list_filter_queryset_filtered_by_default
func TestListFilterQuerysetFilteredByDefault(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		// NotNinetiesListFilter leaves out the nineties unless they are
		// selected.
		filter := admin.SimpleListFilter{
			Title:         "Not nineties books",
			ParameterName: "book_year",
			Lookups: func(*http.Request) []admin.FilterLookup {
				return []admin.FilterLookup{{Value: "the 90s", Display: "the 1990's"}}
			},
			Filter: func(_ *http.Request, val string, _ bool) (orm.Cond, bool) {
				nineties := orm.Q("year__gte", 1990, "year__lte", 1999)
				if val == "the 90s" {
					return nineties, true
				}
				return orm.Not(nineties), true
			},
		}
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", admin.ModelAdmin{ListFilter: []any{filter}})
		resp := env.client.Get(bookURL)
		djangotest.AssertEqual(t, ctxVal(t, resp, "full_result_count"), any(4))
	})
}

// afBookAdminWithEmptyFieldListFilter is Django's
// BookAdminWithEmptyFieldListFilter. Go: the reverse query name of
// AFImprovedBook.Book is "afimprovedbook".
func afBookAdminWithEmptyFieldListFilter() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListFilter: []any{
			admin.EmptyFilter("author"),
			admin.EmptyFilter("title"),
			admin.EmptyFilter("afimprovedbook"),
		},
	}
}

// afDepartmentAdminWithEmptyFieldListFilter is Django's
// DepartmentAdminWithEmptyFieldListFilter. Go: the reverse query name of
// AFEmployee.Department is "afemployee".
func afDepartmentAdminWithEmptyFieldListFilter() admin.ModelAdmin {
	return admin.ModelAdmin{
		ListFilter: []any{
			admin.EmptyFilter("description"),
			admin.EmptyFilter("afemployee"),
		},
	}
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter
func TestEmptyListFieldFilter(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		emptyDescription := afCreate(t, db, &AFDepartment{Code: "EMPT", Description: strPtr("")})
		noneDescription := afCreate(t, db, &AFDepartment{Code: "NONE"})
		emptyTitle := &AFBook{Title: ""}
		emptyTitle.Author.SetPK(f.alfred.ID)
		afCreate(t, db, emptyTitle)

		deptEnv, deptURL := afChangelist[AFDepartment](t, db, f, "afdepartment", afDepartmentAdminWithEmptyFieldListFilter())
		bookEnv, bookURL := afChangelist[AFBook](t, db, f, "afbook", afBookAdminWithEmptyFieldListFilter())
		for _, tc := range []struct {
			env   *adminTestEnv
			url   string
			query url.Values
			want  []int64
		}{
			// Allows nulls and empty strings.
			{deptEnv, deptURL, url.Values{"description__isempty": {"1"}}, afSortedPKs(emptyDescription.ID, noneDescription.ID)},
			{deptEnv, deptURL, url.Values{"description__isempty": {"0"}}, afSortedPKs(f.dev.ID, f.design.ID)},
			// Allows nulls.
			{bookEnv, bookURL, url.Values{"author__isempty": {"1"}}, afSortedPKs(f.guitar.ID)},
			{bookEnv, bookURL, url.Values{"author__isempty": {"0"}}, afSortedPKs(f.djangoBook.ID, f.bio.ID, f.djangonaut.ID, emptyTitle.ID)},
			// Allows empty strings.
			{bookEnv, bookURL, url.Values{"title__isempty": {"1"}}, afSortedPKs(emptyTitle.ID)},
			{bookEnv, bookURL, url.Values{"title__isempty": {"0"}}, afSortedPKs(f.djangoBook.ID, f.bio.ID, f.djangonaut.ID, f.guitar.ID)},
		} {
			resp := tc.env.client.Get(tc.url, djangotest.Query(tc.query))
			djangotest.AssertEqual(t, afPKSet(t, resp), tc.want)
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter_reverse_relationships
func TestEmptyListFieldFilterReverseRelationships(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		improved := &AFImprovedBook{}
		improved.Book.SetPK(f.guitar.ID)
		afCreate(t, db, improved)
		noEmployees := afCreate(t, db, &AFDepartment{Code: "NONE"})

		bookEnv, bookURL := afChangelist[AFBook](t, db, f, "afbook", afBookAdminWithEmptyFieldListFilter())
		deptEnv, deptURL := afChangelist[AFDepartment](t, db, f, "afdepartment", afDepartmentAdminWithEmptyFieldListFilter())
		userEnv, userURL := afChangelist[auth.User](t, db, f, "user", admin.ModelAdmin{
			ListFilter: []any{admin.EmptyFilter("books_contributed")},
		})
		for _, tc := range []struct {
			env   *adminTestEnv
			url   string
			query url.Values
			want  []int64
		}{
			// Reverse one-to-one relationship.
			{bookEnv, bookURL, url.Values{"afimprovedbook__isempty": {"1"}}, afSortedPKs(f.djangoBook.ID, f.bio.ID, f.djangonaut.ID)},
			{bookEnv, bookURL, url.Values{"afimprovedbook__isempty": {"0"}}, afSortedPKs(f.guitar.ID)},
			// Reverse foreign key relationship.
			{deptEnv, deptURL, url.Values{"afemployee__isempty": {"1"}}, afSortedPKs(noEmployees.ID)},
			{deptEnv, deptURL, url.Values{"afemployee__isempty": {"0"}}, afSortedPKs(f.dev.ID, f.design.ID)},
			// Reverse many-to-many relationship.
			{userEnv, userURL, url.Values{"books_contributed__isempty": {"1"}}, afSortedPKs(f.alfred.ID)},
			{userEnv, userURL, url.Values{"books_contributed__isempty": {"0"}}, afSortedPKs(f.bob.ID, f.lisa.ID)},
		} {
			resp := tc.env.client.Get(tc.url, djangotest.Query(tc.query))
			djangotest.AssertEqual(t, afPKSet(t, resp), tc.want)
		}
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter_genericrelation
func TestEmptyListFieldFilterGenericRelation(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		djangoBM, pythonBM, noneTags := afBookmarks(t, db, "python", "python")
		env, bmURL := afChangelist[AFBookmark](t, db, f, "afbookmark", admin.ModelAdmin{
			ListFilter: []any{admin.EmptyFilter("tags")},
		})
		resp := env.client.Get(bmURL, djangotest.Query(url.Values{"tags__isempty": {"1"}}))
		djangotest.AssertEqual(t, afPKSet(t, resp), afSortedPKs(noneTags.ID))
		resp = env.client.Get(bmURL, djangotest.Query(url.Values{"tags__isempty": {"0"}}))
		djangotest.AssertEqual(t, afPKSet(t, resp), afSortedPKs(djangoBM.ID, pythonBM.ID))
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter_choices
func TestEmptyListFieldFilterChoices(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afBookAdminWithEmptyFieldListFilter())
		title, choices := afSpecChoices(t, env.client.Get(bookURL), 0)
		djangotest.AssertEqual(t, title, "Verbose Author")
		djangotest.AssertEqual(t, choices, []afChoice{
			{"All", true, "?"},
			{"Empty", false, "?author__isempty=1"},
			{"Not empty", false, "?author__isempty=0"},
		})
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter_non_empty_field
func TestEmptyListFieldFilterNonEmptyField(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, empURL := afChangelist[AFEmployee](t, db, f, "afemployee", admin.ModelAdmin{
			ListFilter: []any{admin.EmptyFilter("department")},
		})
		afAssertImproperlyConfigured(t, env, "afemployee", empURL,
			"The list filter 'EmptyFieldListFilter' cannot be used with field 'department' which doesn't allow empty strings and nulls.")
	})
}

// Ported from Django: tests/admin_filters/tests.py::ListFiltersTests.test_emptylistfieldfilter_invalid_lookup_parameters
func TestEmptyListFieldFilterInvalidLookupParameters(t *testing.T) {
	djangotest.EachDB(t, adminFilterModels(), func(t *testing.T, db *orm.DB) {
		f := setupAdminFiltersFixture(t, db)
		env, bookURL := afChangelist[AFBook](t, db, f, "afbook", afBookAdminWithEmptyFieldListFilter())
		resp := env.client.Get(bookURL, djangotest.Query(url.Values{"author__isempty": {"42"}}))
		djangotest.AssertRedirects(t, resp, bookURL+"?e=1", djangotest.FetchRedirectResponse(false))
	})
}
