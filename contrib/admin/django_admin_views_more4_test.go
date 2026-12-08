package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// Book stands in for tests/admin_views/models.py::Book.
type Book struct {
	ID   int64
	Name string `orm:"max_length=100;verbose_name=¿Name?"`
}

// String returns the name.
func (b Book) String() string { return b.Name }

// GetAbsoluteURL is Django's Book.get_absolute_url.
func (b Book) GetAbsoluteURL() string { return fmt.Sprintf("/books/%d/", b.ID) }

// Promo stands in for tests/admin_views/models.py::Promo.
type Promo struct {
	ID     int64
	Name   string            `orm:"max_length=100;verbose_name=¿Name?"`
	Book   orm.FK[Book]      `orm:"on_delete=cascade"`
	Author orm.FK[auth.User] `orm:"null;blank;on_delete=set_null"`
}

// String returns the name.
func (p Promo) String() string { return p.Name }

// BookChapter stands in for tests/admin_views/models.py::Chapter. The package
// has a Chapter model of its own; the related name keeps Django's form
// prefix "chapter_set".
type BookChapter struct {
	ID      int64
	Title   string       `orm:"max_length=100;verbose_name=¿Title?"`
	Content string       `orm:"type=text"`
	Book    orm.FK[Book] `orm:"on_delete=cascade;related_name=chapter_set"`
}

// String returns the title.
func (c BookChapter) String() string { return c.Title }

// Meta gives BookChapter Django's verbose name.
func (BookChapter) Meta() orm.Meta { return orm.Meta{VerboseName: "¿Chapter?"} }

// ChapterXtra1 stands in for tests/admin_views/models.py::ChapterXtra1.
type ChapterXtra1 struct {
	ID          int64
	Chap        orm.O2O[BookChapter] `orm:"on_delete=cascade;verbose_name=¿Chap?"`
	Xtra        string               `orm:"max_length=100;verbose_name=¿Xtra?"`
	GuestAuthor orm.FK[auth.User]    `orm:"null;blank;on_delete=set_null"`
}

// String returns Django's label of the row.
func (c ChapterXtra1) String() string { return "¿Xtra1: " + c.Xtra }

// ChapterXtra2 stands in for tests/admin_views/models.py::ChapterXtra2.
type ChapterXtra2 struct {
	ID   int64
	Chap orm.O2O[BookChapter] `orm:"on_delete=cascade;verbose_name=¿Chap?"`
	Xtra string               `orm:"max_length=100;verbose_name=¿Xtra?"`
}

// String returns Django's label of the row.
func (c ChapterXtra2) String() string { return "¿Xtra2: " + c.Xtra }

// Fabric stands in for tests/admin_views/models.py::Fabric.
type Fabric struct {
	ID      int64
	Surface string `orm:"max_length=20"`
}

// Meta gives Surface Django's NG_CHOICES, with the named group "Textured".
func (Fabric) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Surface": {
		{Label: "Textured", Group: []orm.Choice{{Value: "x", Label: "Horizontal"}, {Value: "y", Label: "Vertical"}}},
		{Value: "plain", Label: "Smooth"},
	}}}
}

// Answer2 stands in for tests/admin_views/models.py::Answer2, a proxy of
// Answer.
type Answer2 struct{ Answer }

// Meta makes Answer2 a proxy.
func (Answer2) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// bookModels returns the models of the Book, Fabric and filtering tests.
func bookModels() []any {
	return append(adminViewsModels(), djangotest.App("admin_views",
		&Book{}, &Promo{}, &BookChapter{}, &ChapterXtra1{}, &ChapterXtra2{}, &Fabric{},
		&Color{}, &Thing{}, &Person{}, &Employee{}, &WorkHour{},
	))
}

// bookEnv registers the admins of tests/admin_views/admin.py that these
// tests reach and logs in the superuser.
func bookEnv(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		registerBasicAdminModels(db)(site)
		// Promo and ChapterXtra1 are registered but BookChapter and
		// ChapterXtra2 are not, to cover the four paths through
		// get_deleted_objects when a book is deleted.
		admin.Register[Book](site, admin.ModelAdmin{
			Inlines: []admin.Inline{admin.TabularInline[Book, BookChapter](admin.InlineModelAdmin{})},
		})
		admin.Register[Promo](site, admin.ModelAdmin{})
		// ChapterXtra1Admin
		admin.Register[ChapterXtra1](site, admin.ModelAdmin{
			ListFilter: []any{
				"chap",
				"chap__title",
				"chap__book",
				"chap__book__name",
				"chap__book__promo",
				"chap__book__promo__name",
				"guest_author__promo__book",
			},
		})
		// FabricAdmin
		admin.Register[Fabric](site, admin.ModelAdmin{
			ListDisplay: []string{"surface"},
			ListFilter:  []any{"surface"},
		})
		// AlbumAdmin
		admin.Register[Album](site, admin.ModelAdmin{ListFilter: []any{"title"}})
		// ThingAdmin
		admin.Register[Thing](site, admin.ModelAdmin{
			ListFilter: []any{"color", "color__warm", "color__value", "pub_date"},
		})
		admin.Register[Person](site, personAdmin(db))
		// WorkHourAdmin
		admin.Register[WorkHour](site, admin.ModelAdmin{
			ListDisplay: []string{"datum", "employee"},
			ListFilter:  []any{"employee"},
			ShowFacets:  admin.ShowFacetsAlways,
		})
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	return env
}

// newBookChapter creates a chapter of book.
func newBookChapter(t *testing.T, db *orm.DB, book *Book, title, content string) *BookChapter {
	t.Helper()
	c := &BookChapter{Title: title, Content: content}
	c.Book.SetPK(book.ID)
	return mustCreate(t, db, c)
}

// newPromo creates a promo of book.
func newPromo(t *testing.T, db *orm.DB, book *Book, name string) *Promo {
	t.Helper()
	p := &Promo{Name: name}
	p.Book.SetPK(book.ID)
	return mustCreate(t, db, p)
}

// newChapterXtra1 creates the ChapterXtra1 of chap.
func newChapterXtra1(t *testing.T, db *orm.DB, chap *BookChapter, xtra string) *ChapterXtra1 {
	t.Helper()
	x := &ChapterXtra1{Xtra: xtra}
	x.Chap.SetPK(chap.ID)
	return mustCreate(t, db, x)
}

// newChapterXtra2 creates the ChapterXtra2 of chap.
func newChapterXtra2(t *testing.T, db *orm.DB, chap *BookChapter, xtra string) *ChapterXtra2 {
	t.Helper()
	x := &ChapterXtra2{Xtra: xtra}
	x.Chap.SetPK(chap.ID)
	return mustCreate(t, db, x)
}

// unicodeChapters holds the rows of AdminViewUnicodeTest.setUpTestData.
type unicodeChapters struct {
	b1                  *Book
	chap1, chap2, chap3 *BookChapter
}

// newUnicodeChapters creates the rows of AdminViewUnicodeTest.setUpTestData.
func newUnicodeChapters(t *testing.T, db *orm.DB) *unicodeChapters {
	t.Helper()
	d := &unicodeChapters{b1: mustCreate(t, db, &Book{Name: "Lærdommer"})}
	newPromo(t, db, d.b1, "<Promo for Lærdommer>")
	d.chap1 = newBookChapter(t, db, d.b1, "Norske bostaver æøå skaper problemer",
		"<p>Svært frustrerende med UnicodeDecodeErro</p>")
	d.chap2 = newBookChapter(t, db, d.b1, "Kjærlighet", "<p>La kjærligheten til de lidende seire.</p>")
	d.chap3 = newBookChapter(t, db, d.b1, "Kjærlighet", "<p>Noe innhold</p>")
	newChapterXtra1(t, db, d.chap1, "<Xtra(1) Norske bostaver æøå skaper problemer>")
	newChapterXtra1(t, db, d.chap2, "<Xtra(1) Kjærlighet>")
	newChapterXtra1(t, db, d.chap3, "<Xtra(1) Kjærlighet>")
	newChapterXtra2(t, db, d.chap1, "<Xtra(2) Norske bostaver æøå skaper problemer>")
	newChapterXtra2(t, db, d.chap2, "<Xtra(2) Kjærlighet>")
	newChapterXtra2(t, db, d.chap3, "<Xtra(2) Kjærlighet>")
	return d
}

// Ported from Django: tests/admin_views/tests.py::AdminViewUnicodeTest.test_unicode_edit
func TestAdminViewUnicodeEdit(t *testing.T) {
	// A test to ensure that POST on edit_view handles non-ASCII characters.
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		env := bookEnv(t, db)
		d := newUnicodeChapters(t, db)
		postData := url.Values{
			"name": {"Test lærdommer"},
			// inline data
			"chapter_set-TOTAL_FORMS":   {"6"},
			"chapter_set-INITIAL_FORMS": {"3"},
			"chapter_set-MAX_NUM_FORMS": {"0"},
			"chapter_set-0-id":          {strconv.FormatInt(d.chap1.ID, 10)},
			"chapter_set-0-title":       {"Norske bostaver æøå skaper problemer"},
			"chapter_set-0-content":     {"&lt;p&gt;Svært frustrerende med UnicodeDecodeError&lt;/p&gt;"},
			"chapter_set-1-id":          {strconv.FormatInt(d.chap2.ID, 10)},
			"chapter_set-1-title":       {"Kjærlighet."},
			"chapter_set-1-content":     {"&lt;p&gt;La kjærligheten til de lidende seire.&lt;/p&gt;"},
			"chapter_set-2-id":          {strconv.FormatInt(d.chap3.ID, 10)},
			"chapter_set-2-title":       {"Need a title."},
			"chapter_set-2-content":     {"&lt;p&gt;Newest content&lt;/p&gt;"},
			"chapter_set-3-id":          {""},
			"chapter_set-3-title":       {""},
			"chapter_set-3-content":     {""},
			"chapter_set-4-id":          {""},
			"chapter_set-4-title":       {""},
			"chapter_set-4-content":     {""},
			"chapter_set-5-id":          {""},
			"chapter_set-5-title":       {""},
			"chapter_set-5-content":     {""},
		}
		resp := env.client.Post(mustReverse(t, env.router, "admin:admin_views_book_change", d.b1.ID), postData)
		djangotest.AssertStatus(t, resp, http.StatusFound) // redirect somewhere
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewUnicodeTest.test_unicode_delete
func TestAdminViewUnicodeDelete(t *testing.T) {
	// The delete_view handles non-ASCII characters
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		env := bookEnv(t, db)
		d := newUnicodeChapters(t, db)
		deleteURL := mustReverse(t, env.router, "admin:admin_views_book_delete", d.b1.ID)
		resp := env.client.Get(deleteURL)
		djangotest.AssertStatus(t, resp, http.StatusOK)
		resp = env.client.Post(deleteURL, url.Values{"post": {"yes"}})
		djangotest.AssertRedirects(t, resp, mustReverse(t, env.router, "admin:admin_views_book_changelist"))
	})
}

// spanningFilter is one filter path of test_relation_spanning_filters: the
// values it links to and the check that a row of the filtered changelist
// passes.
type spanningFilter struct {
	path   string
	values []any
	test   func(t *testing.T, obj *ChapterXtra1, value any) bool
}

// Go: the rows of AdminViewBasicTestCase.setUpTestData that play no part in
// the filters are left out. The changelist exposes its rows as result_pks.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_relation_spanning_filters
func TestRelationSpanningFilters(t *testing.T) {
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		env := bookEnv(t, db)
		b1 := mustCreate(t, db, &Book{Name: "Book 1"})
		b2 := mustCreate(t, db, &Book{Name: "Book 2"})
		newPromo(t, db, b1, "Promo 1")
		newPromo(t, db, b2, "Promo 2")
		chap1 := newBookChapter(t, db, b1, "Chapter 1", "[ insert contents here ]")
		newBookChapter(t, db, b1, "Chapter 2", "[ insert contents here ]")
		chap3 := newBookChapter(t, db, b2, "Chapter 1", "[ insert contents here ]")
		newBookChapter(t, db, b2, "Chapter 2", "[ insert contents here ]")
		newChapterXtra1(t, db, chap1, "ChapterXtra1 1")
		newChapterXtra1(t, db, chap3, "ChapterXtra1 2")

		chapters, err := orm.Query[BookChapter](db).OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("chapters: %v", err)
		}
		books, err := orm.Query[Book](db).OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("books: %v", err)
		}
		promos, err := orm.Query[Promo](db).OrderBy("id").All(ctx)
		if err != nil {
			t.Fatalf("promos: %v", err)
		}
		chapIDs, chapTitles := make([]any, 0, len(chapters)), make([]any, 0, len(chapters))
		bookIDs, bookNames := make([]any, 0, len(books)), make([]any, 0, len(books))
		promoIDs, promoNames := make([]any, 0, len(promos)), make([]any, 0, len(promos))
		for _, c := range chapters {
			chapIDs = append(chapIDs, c.ID)
			chapTitles = append(chapTitles, c.Title)
		}
		for _, b := range books {
			bookIDs = append(bookIDs, b.ID)
			bookNames = append(bookNames, b.Name)
		}
		for _, p := range promos {
			promoIDs = append(promoIDs, p.ID)
			promoNames = append(promoNames, p.Name)
		}

		chapOf := func(t *testing.T, obj *ChapterXtra1) *BookChapter {
			t.Helper()
			chap, err := obj.Chap.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("chap: %v", err)
			}
			return chap
		}
		bookOf := func(t *testing.T, obj *ChapterXtra1) *Book {
			t.Helper()
			book, err := chapOf(t, obj).Book.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("book: %v", err)
			}
			return book
		}
		exists := func(t *testing.T, qs *orm.QuerySet[Promo]) bool {
			t.Helper()
			ok, err := qs.Exists(ctx)
			if err != nil {
				t.Fatalf("Exists: %v", err)
			}
			return ok
		}
		filters := []spanningFilter{
			{"chap__id__exact", chapIDs, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return chapOf(t, obj).ID == value
			}},
			{"chap__title", chapTitles, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return chapOf(t, obj).Title == value
			}},
			{"chap__book__id__exact", bookIDs, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return bookOf(t, obj).ID == value
			}},
			{"chap__book__name", bookNames, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return bookOf(t, obj).Name == value
			}},
			{"chap__book__promo__id__exact", promoIDs, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return exists(t, orm.Query[Promo](db).Filter("book", bookOf(t, obj).ID, "id", value))
			}},
			{"chap__book__promo__name", promoNames, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				return exists(t, orm.Query[Promo](db).Filter("book", bookOf(t, obj).ID, "name", value))
			}},
			// A forward relation (book) after a reverse relation (promo).
			{"guest_author__promo__book__id__exact", bookIDs, func(t *testing.T, obj *ChapterXtra1, value any) bool {
				if obj.GuestAuthor.Key() == nil {
					return false
				}
				return exists(t, orm.Query[Promo](db).Filter("author", obj.GuestAuthor.PK(), "book", value))
			}},
		}

		changelistURL := mustReverse(t, env.router, "admin:admin_views_chapterxtra1_changelist")
		resp := env.client.Get(changelistURL)
		djangotest.AssertContains(t, resp, `<search id="changelist-filter" aria-labelledby="changelist-filter-header">`)
		for _, f := range filters {
			for _, value := range f.values {
				queryString := url.Values{f.path: {fmt.Sprint(value)}}.Encode()
				// ensure filter link exists
				djangotest.AssertContains(t, resp, fmt.Sprintf(`<a href="?%s"`, queryString))
				// ensure link works
				filtered := env.client.Get(changelistURL + "?" + queryString)
				djangotest.AssertStatus(t, filtered, http.StatusOK)
				// ensure changelist contains only valid objects
				pks, _ := ctxVal(t, filtered, "result_pks").([]any)
				for _, pk := range pks {
					obj, err := orm.Query[ChapterXtra1](db).Get(ctx, "id", pk)
					if err != nil {
						t.Fatalf("ChapterXtra1 %v: %v", pk, err)
					}
					if !f.test(t, &obj, value) {
						t.Errorf("%s=%v lists %s", f.path, value, obj)
					}
				}
			}
		}
	})
}

// fabricEnv creates the fabrics of AdminViewBasicTestCase.setUpTestData.
func fabricEnv(t *testing.T, db *orm.DB) (*adminTestEnv, *Fabric, *Fabric) {
	t.Helper()
	env := bookEnv(t, db)
	fab1 := mustCreate(t, db, &Fabric{Surface: "x"})
	fab2 := mustCreate(t, db, &Fabric{Surface: "y"})
	mustCreate(t, db, &Fabric{Surface: "plain"})
	return env, fab1, fab2
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_named_group_field_choices_change_list
func TestNamedGroupFieldChoicesChangeList(t *testing.T) {
	// Ensures the admin changelist shows correct values in the relevant
	// column for rows corresponding to instances of a model in which a
	// named group has been used in the choices option of a field.
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		env, fab1, fab2 := fabricEnv(t, db)
		link1 := mustReverse(t, env.router, "admin:admin_views_fabric_change", fab1.ID)
		link2 := mustReverse(t, env.router, "admin:admin_views_fabric_change", fab2.ID)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_fabric_changelist"))
		failMsg := "Changelist table isn't showing the right human-readable values " +
			"set by a model field 'choices' option named group."
		djangotest.AssertContains(t, resp, fmt.Sprintf(`<a href="%s">Horizontal</a>`, link1),
			djangotest.MsgPrefix(failMsg), djangotest.HTML())
		djangotest.AssertContains(t, resp, fmt.Sprintf(`<a href="%s">Vertical</a>`, link2),
			djangotest.MsgPrefix(failMsg), djangotest.HTML())
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_named_group_field_choices_filter
func TestNamedGroupFieldChoicesFilter(t *testing.T) {
	// Ensures the filter UI shows correctly when at least one named group
	// has been used in the choices option of a model field.
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		env, _, _ := fabricEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_fabric_changelist"))
		failMsg := "Changelist filter isn't showing options contained inside a model " +
			"field 'choices' option named group."
		djangotest.AssertContains(t, resp, `<search id="changelist-filter" aria-labelledby="changelist-filter-header">`)
		djangotest.AssertContains(t, resp, `<a href="?surface__exact=x">Horizontal</a>`,
			djangotest.MsgPrefix(failMsg), djangotest.HTML())
		djangotest.AssertContains(t, resp, `<a href="?surface__exact=y">Vertical</a>`,
			djangotest.MsgPrefix(failMsg), djangotest.HTML())
	})
}

// Go: Django logs the rejected lookup to
// django.security.DisallowedModelAdminLookup; the Go admin answers it with
// the same 400 and logs nothing.
//
// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_disallowed_filtering
func TestDisallowedFiltering(t *testing.T) {
	djangotest.EachDB(t, bookModels(), func(t *testing.T, db *orm.DB) {
		env := bookEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_album_changelist") +
			"?owner__email__startswith=fuzzy")
		djangotest.AssertStatus(t, resp, http.StatusBadRequest)

		// Filters are allowed if explicitly included in list_filter
		thingURL := mustReverse(t, env.router, "admin:admin_views_thing_changelist")
		resp = env.client.Get(thingURL + "?color__value__startswith=red")
		djangotest.AssertStatus(t, resp, http.StatusOK)
		resp = env.client.Get(thingURL + "?color__value=red")
		djangotest.AssertStatus(t, resp, http.StatusOK)

		// Filters should be allowed if they involve a local field without
		// the need to allow them in list_filter or date_hierarchy.
		resp = env.client.Get(mustReverse(t, env.router, "admin:admin_views_person_changelist") + "?age__gt=30")
		djangotest.AssertStatus(t, resp, http.StatusOK)

		e1 := mustCreate(t, db, &Employee{Person: Person{Name: "Anonymous", Gender: 1, Age: 22, Alive: true}, Code: "123"})
		e2 := mustCreate(t, db, &Employee{Person: Person{Name: "Visitor", Gender: 2, Age: 19, Alive: true}, Code: "124"})
		now := time.Now()
		for _, e := range []*Employee{e1, e2} {
			wh := &WorkHour{Datum: orm.NewDate(now.Year(), now.Month(), now.Day())}
			wh.Employee.SetPK(e.ID)
			mustCreate(t, db, wh)
		}
		workHourURL := mustReverse(t, env.router, "admin:admin_views_workhour_changelist")
		resp = env.client.Get(workHourURL)
		djangotest.AssertContains(t, resp, "employee__person_ptr__exact")
		resp = env.client.Get(fmt.Sprintf("%s?employee__person_ptr__exact=%d", workHourURL, e1.ID))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_allowed_filtering_15103
func TestAllowedFiltering15103(t *testing.T) {
	// Regressions test for ticket 15103 - filtering on fields defined in a
	// ForeignKey 'limit_choices_to' should be allowed, otherwise
	// raw_id_fields can break.
	djangotest.EachDB(t, rawIDFieldsModels(), func(t *testing.T, db *orm.DB) {
		env := rawIDFieldsEnv(t, db)
		mustCreate(t, db, &Actor{Name: "Palin", Age: 27})
		// Filters should be allowed if they are defined on a ForeignKey
		// pointing to this model.
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_inquisition_changelist") +
			"?leader__name=Palin&leader__age=27")
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_date_hierarchy_empty_queryset
func TestDateHierarchyEmptyQueryset(t *testing.T) {
	models := append(dateHierarchyModels(), djangotest.App("admin_views", &Answer2{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[Question](site, questionAdmin())
			admin.Register[Answer](site, admin.ModelAdmin{DateHierarchy: "question__posted"})
			admin.Register[Answer2](site, admin.ModelAdmin{DateHierarchy: "question__expires"})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		exists, err := orm.Query[Question](db).Exists(context.Background())
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, exists, false)
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_answer2_changelist"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}

// adminThreeEnv registers the basic admins on a site mounted as Django's
// admin3: the URLs of the site under the instance namespace admin3, with the
// extra argument form_url "pony" for every view. It logs in the superuser and
// returns it.
func adminThreeEnv(t *testing.T, db *orm.DB) (*adminTestEnv, *auth.User) {
	t.Helper()
	env := mountAdminTestEnv(t, db, func(site *admin.AdminSite) {
		site.Name = "admin3"
		site.Prefix = "/test_admin/admin3"
		registerBasicAdminModels(db)(site)
	}, func(siteRoutes []urls.Route) []urls.Route {
		return urls.IncludeWith(urls.IncludeOptions{Kwargs: urls.Kwargs{"form_url": "pony"}}, siteRoutes...)
	})
	super := createTestUser(t, db, "super", "secret", true, true)
	env.client.ForceLogin(super)
	return env, super
}

// Ported from Django: tests/admin_views/tests.py::AdminViewFormUrlTest.test_change_form_URL_has_correct_value
func TestChangeFormURLHasCorrectValue(t *testing.T) {
	// change_view has form_url in response.context
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, _ := adminThreeEnv(t, db)
		s1 := mustCreate(t, db, &Section{Name: "Test section"})
		resp := env.client.Get(mustReverse(t, env.router, "admin3:admin_views_section_change", s1.ID))
		djangotest.AssertEqual(t, ctxVal(t, resp, "form_url"), any("pony"))
	})
}

// Ported from Django: tests/admin_views/tests.py::UserAdminTest.test_form_url_present_in_context
func TestUserAdminFormURLPresentInContext(t *testing.T) {
	djangotest.EachDB(t, adminViewsModels(), func(t *testing.T, db *orm.DB) {
		env, u := adminThreeEnv(t, db)
		resp := env.client.Get(mustReverse(t, env.router, "admin3:auth_user_password_change", u.ID))
		djangotest.AssertStatus(t, resp, http.StatusOK)
		djangotest.AssertEqual(t, ctxVal(t, resp, "form_url"), any("pony"))
	})
}

// Persona stands in for tests/admin_views/models.py::Persona.
type Persona struct {
	ID   int64
	Name string `orm:"max_length=80"`
}

// String returns the name.
func (p Persona) String() string { return p.Name }

// Account stands in for tests/admin_views/models.py::Account.
type Account struct {
	ID       int64
	Username string          `orm:"max_length=80"`
	Persona  orm.FK[Persona] `orm:"on_delete=cascade;related_name=accounts"`
}

// FooAccount stands in for tests/admin_views/models.py::FooAccount.
type FooAccount struct{ Account }

// BarAccount stands in for tests/admin_views/models.py::BarAccount.
type BarAccount struct{ Account }

// Ported from Django: tests/admin_views/tests.py::AdminInheritedInlinesTest.test_inline
func TestAdminInheritedInlinesInline(t *testing.T) {
	models := append(adminViewsModels(), djangotest.App("admin_views",
		&Persona{}, &Account{}, &FooAccount{}, &BarAccount{},
	))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			// PersonaAdmin with FooAccountAdmin and BarAccountAdmin
			admin.Register[Persona](site, admin.ModelAdmin{
				Inlines: []admin.Inline{
					admin.StackedInline[Persona, FooAccount](admin.InlineModelAdmin{Extra: new(1)}),
					admin.StackedInline[Persona, BarAccount](admin.InlineModelAdmin{Extra: new(1)}),
				},
			})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		fooUser := "foo username"
		barUser := "bar username"

		nameRE := regexp.MustCompile(`name="(.*?)"`)
		// assertUniqueNames checks that the page has no duplicate HTML names
		// besides the one CSRF token.
		assertUniqueNames := func(t *testing.T, resp *djangotest.Response) {
			t.Helper()
			var names []string
			for _, m := range nameRE.FindAllStringSubmatch(resp.Content(), -1) {
				names = append(names, m[1])
			}
			i := slices.Index(names, "csrfmiddlewaretoken")
			if i < 0 {
				t.Fatalf("no csrfmiddlewaretoken in %q", names)
			}
			names = slices.Delete(names, i, i+1)
			seen := map[string]bool{}
			for _, n := range names {
				if seen[n] {
					t.Errorf("duplicate HTML name %q", n)
				}
				seen[n] = true
			}
		}
		assertRows := func(t *testing.T, foo, bar string) {
			t.Helper()
			count := func(n int64, err error) int64 {
				t.Helper()
				if err != nil {
					t.Fatalf("Count: %v", err)
				}
				return n
			}
			djangotest.AssertEqual(t, count(orm.Query[Persona](db).Count(ctx)), int64(1))
			djangotest.AssertEqual(t, count(orm.Query[FooAccount](db).Count(ctx)), int64(1))
			djangotest.AssertEqual(t, count(orm.Query[BarAccount](db).Count(ctx)), int64(1))
			djangotest.AssertEqual(t, only(t, db, func(a FooAccount) string { return a.Username }), foo)
			djangotest.AssertEqual(t, only(t, db, func(a BarAccount) string { return a.Username }), bar)
			personaID := only(t, db, func(p Persona) int64 { return p.ID })
			// Go: Persona.accounts.count() reads the accounts of the persona.
			djangotest.AssertEqual(t, count(orm.Query[Account](db).Filter("persona", personaID).Count(ctx)), int64(2))
		}

		// test the add case
		addURL := mustReverse(t, env.router, "admin:admin_views_persona_add")
		assertUniqueNames(t, env.client.Get(addURL))

		// test the add case
		postData := url.Values{
			"name": {"Test Name"},
			// inline data
			"accounts-TOTAL_FORMS":     {"1"},
			"accounts-INITIAL_FORMS":   {"0"},
			"accounts-MAX_NUM_FORMS":   {"0"},
			"accounts-0-username":      {fooUser},
			"accounts-2-TOTAL_FORMS":   {"1"},
			"accounts-2-INITIAL_FORMS": {"0"},
			"accounts-2-MAX_NUM_FORMS": {"0"},
			"accounts-2-0-username":    {barUser},
		}
		resp := env.client.Post(addURL, postData)
		djangotest.AssertEqual(t, resp.StatusCode, 302) // redirect somewhere
		assertRows(t, fooUser, barUser)

		personaID := only(t, db, func(p Persona) int64 { return p.ID })
		fooID := only(t, db, func(a FooAccount) int64 { return a.ID })
		barID := only(t, db, func(a BarAccount) int64 { return a.ID })

		// test the edit case
		changeURL := mustReverse(t, env.router, "admin:admin_views_persona_change", personaID)
		assertUniqueNames(t, env.client.Get(changeURL))

		postData = url.Values{
			"name":                     {"Test Name"},
			"accounts-TOTAL_FORMS":     {"2"},
			"accounts-INITIAL_FORMS":   {"1"},
			"accounts-MAX_NUM_FORMS":   {"0"},
			"accounts-0-username":      {fooUser + "-1"},
			"accounts-0-account_ptr":   {strconv.FormatInt(fooID, 10)},
			"accounts-0-persona":       {strconv.FormatInt(personaID, 10)},
			"accounts-2-TOTAL_FORMS":   {"2"},
			"accounts-2-INITIAL_FORMS": {"1"},
			"accounts-2-MAX_NUM_FORMS": {"0"},
			"accounts-2-0-username":    {barUser + "-1"},
			"accounts-2-0-account_ptr": {strconv.FormatInt(barID, 10)},
			"accounts-2-0-persona":     {strconv.FormatInt(personaID, 10)},
		}
		resp = env.client.Post(changeURL, postData)
		djangotest.AssertEqual(t, resp.StatusCode, 302)
		assertRows(t, fooUser+"-1", barUser+"-1")
	})
}

// Ported from Django: tests/admin_views/tests.py::TestInlineNotEditable.test_GET_parent_add
func TestInlineNotEditableGETParentAdd(t *testing.T) {
	djangotest.EachDB(t, saveAsModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[Parent](site, parentAdmin())
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_parent_add"))
		djangotest.AssertStatus(t, resp, http.StatusOK)
	})
}
