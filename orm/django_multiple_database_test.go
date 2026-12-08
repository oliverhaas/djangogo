package orm_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django runs the tests of tests/multiple_database/tests.py with the
// databases "default" and "other". A Djan-Go-Go query runs on the handle it
// starts from, the Go form of using() and db_manager(); a handle made by
// DB.Routing asks the routers, as a manager without using() does. An
// instance of a model that embeds orm.RelCache records the database it came
// from, Django's _state.db.

// No Go counterpart: tests/multiple_database/tests.py::QueryTestCase.test_o2o_cross_database_protection: the profile is linked by the reverse manager of the user, whose error names the user, where Django's names the profile; an unsaved object does not take the database of the object it is assigned.
// No Go counterpart: tests/multiple_database/tests.py::RouterTestCase.test_deferred_models: a deferred field keeps its zero value; nothing loads it later from the database of the instance.
// No Go counterpart: tests/multiple_database/tests.py::PickleQuerySetTestCase.test_pickling: Go has no pickling.

// mdbPerson is the Person model of tests/multiple_database.
type mdbPerson struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=100;unique"`
}

// String returns the name, as Django's Person.__str__ does.
func (p mdbPerson) String() string { return p.Name }

func (mdbPerson) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_person", Ordering: []string{"name"}}
}

// mdbBook is the Book model of tests/multiple_database.
type mdbBook struct {
	orm.RelCache
	ID        int64
	Title     string `orm:"max_length=100"`
	Published orm.Date
	Authors   orm.M2M[mdbPerson]
	Editor    orm.FK[mdbPerson] `orm:"null;on_delete=set_null;related_name=edited"`
	Reviews   contenttypes.GenericRelation[mdbReview]
	Pages     int `orm:"default=100"`
}

// String returns the title, as Django's Book.__str__ does.
func (b mdbBook) String() string { return b.Title }

func (mdbBook) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_book", Ordering: []string{"title"}}
}

// mdbUser stands for the User model of django.contrib.auth, a model of
// another app, in the router tests.
type mdbUser struct {
	orm.RelCache
	ID       int64
	Username string `orm:"max_length=150;unique"`
}

func (mdbUser) Meta() orm.Meta { return orm.Meta{Table: "auth_user"} }

// mdbReview is the Review model of tests/multiple_database.
type mdbReview struct {
	orm.RelCache
	ID            int64
	Source        string                           `orm:"max_length=100"`
	ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ObjectID      int64                            `orm:"type=positive_int"`
	ContentObject contenttypes.GenericForeignKey
}

// String returns the source, as Django's Review.__str__ does.
func (r mdbReview) String() string { return r.Source }

func (mdbReview) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_review", Ordering: []string{"source"}}
}

// mdbPet is the Pet model of tests/multiple_database.
type mdbPet struct {
	orm.RelCache
	ID    int64
	Name  string            `orm:"max_length=100"`
	Owner orm.FK[mdbPerson] `orm:"on_delete=cascade"`
}

func (mdbPet) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_pet", Ordering: []string{"name"}}
}

// mdbUserProfile is the UserProfile model of tests/multiple_database.
type mdbUserProfile struct {
	orm.RelCache
	ID     int64
	User   orm.O2O[mdbUser] `orm:"null;on_delete=set_null"`
	Flavor string           `orm:"max_length=100"`
}

func (mdbUserProfile) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_userprofile", Ordering: []string{"flavor"}}
}

// mdbApps are the apps of the models of the tests.
func mdbApps() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("multiple_database", &mdbPerson{}, &mdbBook{}, &mdbReview{}, &mdbPet{}, &mdbUserProfile{}),
		djangotest.App("auth", &mdbUser{}),
	}
}

// mdbEachDB runs fn on every dialect with the databases "default" and
// "other", each with the tables of the multiple_database models.
func mdbEachDB(t *testing.T, fn func(t *testing.T, db, other *orm.DB)) {
	t.Helper()
	models := mdbApps()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	t.Run("sqlite", func(t *testing.T) {
		fn(t, djangotest.NewDB(t, models...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		fn(t, djangotest.NewPostgresDB(t, models...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// mdbAssertExists checks that the book titled title exists on db, or does
// not when want is false.
func mdbAssertExists(t *testing.T, db *orm.DB, title string, want bool) {
	t.Helper()
	_, err := orm.Query[mdbBook](db).Get(context.Background(), "title", title)
	switch {
	case want && err != nil:
		t.Errorf("%q on %s: %v, want it to exist", title, db.Alias(), err)
	case !want && !errors.Is(err, orm.ErrDoesNotExist):
		t.Errorf("%q on %s: error %v, want ErrDoesNotExist", title, db.Alias(), err)
	}
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_db_selection
//
// Querysets use the database of their handle; the handles name their
// aliases.
func TestMultipleDatabaseDBSelection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		djangotest.AssertEqual(t, db.Alias(), orm.DefaultAlias)
		djangotest.AssertEqual(t, other.Alias(), "other")
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_default_creation
//
// Objects created on the default database don't leak onto other databases.
func TestMultipleDatabaseDefaultCreation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		dive := &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)}
		if err := orm.Query[mdbBook](db).Save(ctx, dive); err != nil {
			t.Fatal(err)
		}

		mdbAssertExists(t, db, "Pro Django", true)
		mdbAssertExists(t, other, "Pro Django", false)
		mdbAssertExists(t, db, "Dive into Python", true)
		mdbAssertExists(t, other, "Dive into Python", false)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_other_creation
//
// Objects created on another database don't leak onto the default database.
func TestMultipleDatabaseOtherCreation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		create(t, other, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		dive := &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)}
		if err := orm.Query[mdbBook](other).Save(ctx, dive); err != nil {
			t.Fatal(err)
		}

		mdbAssertExists(t, other, "Pro Django", true)
		mdbAssertExists(t, db, "Pro Django", false)
		mdbAssertExists(t, other, "Dive into Python", true)
		mdbAssertExists(t, db, "Dive into Python", false)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_refresh
func TestMultipleDatabaseRefresh(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		dive2, err := orm.Query[mdbBook](other).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		dive2.Title = "Dive into Python (on default)"
		if err := orm.Query[mdbBook](db).Save(ctx, &dive2); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[mdbBook](other).RefreshFromDB(ctx, dive); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dive.Title, "Dive into Python")
		if err := orm.Query[mdbBook](db).RefreshFromDB(ctx, dive); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dive.Title, "Dive into Python (on default)")
		state, _ := orm.State(dive)
		djangotest.AssertEqual(t, state.DB, orm.DefaultAlias)
	})
}

// mdbReadRecorder records the questions of reads and answers none, Django's
// Mock router whose db_for_read returns None.
type mdbReadRecorder struct{ calls *[]mdbRouterUsed }

func (r mdbReadRecorder) DBForRead(m *orm.Model, hints orm.Hints) string {
	*r.calls = append(*r.calls, mdbRouterUsed{model: m, hints: hints})
	return ""
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_refresh_router_instance_hint
func TestMultipleDatabaseRefreshRouterInstanceHint(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		book := create(t, db, &mdbBook{Title: "Dive Into Python", Published: orm.NewDate(1957, 10, 12)})
		var calls []mdbRouterUsed
		routing := mdbRouting(t, db, other, mdbReadRecorder{calls: &calls})
		if err := orm.RefreshFromDB(context.Background(), routing, book); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 {
			t.Fatalf("db_for_read called %d times, want once", len(calls))
		}
		mdbAssertRouterUsed(t, calls[0], mdbModel[mdbBook](t, db), book)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_basic_queries
//
// Queries are constrained to a single database.
func TestMultipleDatabaseBasicQueries(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})

		for _, args := range [][]any{
			{"published", orm.NewDate(2009, 5, 4)},
			{"title__icontains", "dive"},
			{"title__iexact", "dive INTO python"},
			{"published__year", 2009},
		} {
			dive, err := orm.Query[mdbBook](other).Get(ctx, args...)
			if err != nil {
				t.Fatalf("other Get(%v): %v", args, err)
			}
			djangotest.AssertEqual(t, dive.Title, "Dive into Python")
			djangotest.AssertEqual(t, dive.Published, orm.NewDate(2009, 5, 4))
			if _, err := orm.Query[mdbBook](db).Get(ctx, args...); !errors.Is(err, orm.ErrDoesNotExist) {
				t.Errorf("default Get(%v) = %v, want ErrDoesNotExist", args, err)
			}
		}

		years, err := orm.Query[mdbBook](other).Dates(ctx, "published", "year", "ASC")
		assertDates(t, years, err, orm.NewDate(2009, 1, 1))
		years, err = orm.Query[mdbBook](db).Dates(ctx, "published", "year", "ASC")
		assertDates(t, years, err)
		months, err := orm.Query[mdbBook](other).Dates(ctx, "published", "month", "ASC")
		assertDates(t, months, err, orm.NewDate(2009, 5, 1))
		months, err = orm.Query[mdbBook](db).Dates(ctx, "published", "month", "ASC")
		assertDates(t, months, err)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_m2m_separation
//
// M2M fields are constrained to a single database.
func TestMultipleDatabaseM2MSeparation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})

		if err := orm.Many[mdbPerson](db, pro, "authors").Set(ctx, []*mdbPerson{marty}); err != nil {
			t.Fatal(err)
		}
		if err := orm.Many[mdbPerson](other, dive, "authors").Set(ctx, []*mdbPerson{mark}); err != nil {
			t.Fatal(err)
		}

		// Inspect the m2m tables directly.
		book, _ := db.Registry().ModelOf(&mdbBook{})
		authors, _ := book.ManyToManyField("authors")
		for _, d := range []*orm.DB{db, other} {
			n, err := orm.QueryModel(d, authors.Rel.Through).Count(ctx)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, n, int64(1))
		}

		// Queries work across m2m joins.
		assertFlat(t, orm.Query[mdbBook](db).Filter("authors__name", "Marty Alchin").ValuesList("title"),
			[]any{"Pro Django"})
		assertFlat(t, orm.Query[mdbBook](other).Filter("authors__name", "Marty Alchin").ValuesList("title"),
			[]any{})
		assertFlat(t, orm.Query[mdbBook](db).Filter("authors__name", "Mark Pilgrim").ValuesList("title"),
			[]any{})
		assertFlat(t, orm.Query[mdbBook](other).Filter("authors__name", "Mark Pilgrim").ValuesList("title"),
			[]any{"Dive into Python"})

		// Related objects come from the database of the handle.
		assertFlat(t, orm.Many[mdbPerson](other, dive, "authors").QuerySet().ValuesList("name"),
			[]any{"Mark Pilgrim"})
		assertFlat(t, orm.Many[mdbBook](other, mark, "mdbbook_set").QuerySet().ValuesList("title"),
			[]any{"Dive into Python"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_separation
//
// FK fields are constrained to a single database.
func TestMultipleDatabaseForeignKeySeparation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		george := create(t, db, &mdbPerson{Name: "George Vilches"})
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		chris := create(t, other, &mdbPerson{Name: "Chris Mills"})

		pro.Editor = fkOf(george)
		if err := orm.Query[mdbBook](db).Save(ctx, pro); err != nil {
			t.Fatal(err)
		}
		dive.Editor = fkOf(chris)
		if err := orm.Query[mdbBook](other).Save(ctx, dive); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct {
			db           *orm.DB
			title, label string
		}{{db, "Pro Django", "George Vilches"}, {other, "Dive into Python", "Chris Mills"}} {
			book, err := orm.Query[mdbBook](tc.db).Get(ctx, "title", tc.title)
			if err != nil {
				t.Fatal(err)
			}
			editor, err := book.Editor.Fetch(ctx, tc.db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, editor.Name, tc.label)
		}

		// Queries work across foreign key joins.
		assertFlat(t, orm.Query[mdbPerson](db).Filter("edited__title", "Pro Django").ValuesList("name"),
			[]any{"George Vilches"})
		assertFlat(t, orm.Query[mdbPerson](other).Filter("edited__title", "Pro Django").ValuesList("name"),
			[]any{})
		assertFlat(t, orm.Query[mdbPerson](db).Filter("edited__title", "Dive into Python").ValuesList("name"),
			[]any{})
		assertFlat(t, orm.Query[mdbPerson](other).Filter("edited__title", "Dive into Python").ValuesList("name"),
			[]any{"Chris Mills"})

		// Related objects come from the database of the handle.
		assertFlat(t, orm.Related[mdbBook](other, chris, "edited").ValuesList("title"),
			[]any{"Dive into Python"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_raw
//
// Test the raw() method across databases.
func TestMultipleDatabaseRaw(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		for _, d := range []*orm.DB{other, db} {
			rows, err := orm.Raw[mdbBook](d, "SELECT id FROM multiple_database_book").All(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var pks []int64
			for _, r := range rows {
				pks = append(pks, r.ID)
			}
			if d == other {
				djangotest.AssertEqual(t, pks, []int64{dive.ID})
			} else {
				djangotest.AssertEqual(t, len(pks), 0)
			}
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_select_related
//
// Database assignment is retained if an object is retrieved with
// select_related().
func TestMultipleDatabaseSelectRelated(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, _, other *orm.DB) {
		// Create a book and author on the other database
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4), Editor: fkOf(mark)})

		// Retrieve the Person using select_related()
		book, err := orm.Query[mdbBook](other).SelectRelated("editor").Get(context.Background(), "title", "Dive into Python")
		if err != nil {
			t.Fatal(err)
		}
		editor, ok := book.Editor.Object()
		if !ok {
			t.Fatal("select_related did not load the editor")
		}

		// The editor instance should have a db state
		state, _ := orm.State(editor)
		djangotest.AssertEqual(t, state.DB, "other")
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_subquery
//
// A subquery on another database is an error. A queryset has no str(qs.query)
// to check, so Count stands in for it.
func TestMultipleDatabaseSubquery(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		sub := orm.Query[mdbPerson](other).Filter("name", "fff")
		qs := orm.Query[mdbBook](db).Filter("editor__in", sub)
		const msg = "subqueries aren't allowed across different databases"
		if _, err := qs.Count(ctx); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("Count error = %v, want %q", err, msg)
		}
		if _, err := qs.All(ctx); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("All error = %v, want %q", err, msg)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_related_manager
//
// The related managers create on the database of their handle. Go has no
// BookManager whose extra argument would show that the manager runs.
func TestMultipleDatabaseRelatedManager(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		books := orm.Many[mdbBook](other, mark, "mdbbook_set")
		if err := books.Create(ctx, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)}); err != nil {
			t.Fatal(err)
		}
		_, created, err := books.GetOrCreate(ctx, orm.Defaults{"published": orm.NewDate(2009, 5, 4)},
			"title", "Dive into Python")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, created, false)
		edited := orm.RelatedSet[mdbBook](other, mark, "edited")
		if err := edited.Create(ctx, &mdbBook{Title: "Dive into Water", Published: orm.NewDate(2009, 5, 4)}); err != nil {
			t.Fatal(err)
		}
		_, created, err = edited.GetOrCreate(ctx, orm.Defaults{"published": orm.NewDate(2009, 5, 4)},
			"title", "Dive into Water")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, created, false)

		for _, d := range []*orm.DB{other, db} {
			n, err := orm.Query[mdbBook](d).Count(ctx)
			if err != nil {
				t.Fatal(err)
			}
			want := int64(2)
			if d == db {
				want = 0
			}
			djangotest.AssertEqual(t, n, want)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_m2m_forward_operations
//
// M2M forward manipulations are all constrained to a single DB.
func TestMultipleDatabaseM2MForwardOperations(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, _, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		authors := orm.Many[mdbPerson](other, dive, "authors")
		if err := authors.Set(ctx, []*mdbPerson{mark}); err != nil {
			t.Fatal(err)
		}
		byAuthor := func(name string) *orm.ValuesListQuerySet {
			return orm.Query[mdbBook](other).Filter("authors__name", name).ValuesList("title")
		}

		// Add a second author
		john := create(t, other, &mdbPerson{Name: "John Smith"})
		assertFlat(t, byAuthor("John Smith"), []any{})
		if err := authors.Add(ctx, john); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byAuthor("Mark Pilgrim"), []any{"Dive into Python"})
		assertFlat(t, byAuthor("John Smith"), []any{"Dive into Python"})

		// Remove the second author
		if err := authors.Remove(ctx, john); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byAuthor("Mark Pilgrim"), []any{"Dive into Python"})
		assertFlat(t, byAuthor("John Smith"), []any{})

		// Clear all authors
		if err := authors.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byAuthor("Mark Pilgrim"), []any{})
		assertFlat(t, byAuthor("John Smith"), []any{})

		// Create an author through the m2m interface
		if err := authors.Create(ctx, &mdbPerson{Name: "Jane Brown"}); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byAuthor("Mark Pilgrim"), []any{})
		assertFlat(t, byAuthor("Jane Brown"), []any{"Dive into Python"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_m2m_reverse_operations
//
// M2M reverse manipulations are all constrained to a single DB.
func TestMultipleDatabaseM2MReverseOperations(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, _, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		if err := orm.Many[mdbPerson](other, dive, "authors").Set(ctx, []*mdbPerson{mark}); err != nil {
			t.Fatal(err)
		}
		byBook := func(title string) *orm.ValuesListQuerySet {
			return orm.Query[mdbPerson](other).Filter("mdbbook__title", title).ValuesList("name")
		}

		// Create a second book on the other database
		grease := create(t, other, &mdbBook{Title: "Greasemonkey Hacks", Published: orm.NewDate(2005, 11, 1)})

		// Add a books to the m2m
		books := orm.Many[mdbBook](other, mark, "mdbbook_set")
		if err := books.Add(ctx, grease); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byBook("Dive into Python"), []any{"Mark Pilgrim"})
		assertFlat(t, byBook("Greasemonkey Hacks"), []any{"Mark Pilgrim"})

		// Remove a book from the m2m
		if err := books.Remove(ctx, grease); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byBook("Dive into Python"), []any{"Mark Pilgrim"})
		assertFlat(t, byBook("Greasemonkey Hacks"), []any{})

		// Clear the books associated with mark
		if err := books.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byBook("Dive into Python"), []any{})
		assertFlat(t, byBook("Greasemonkey Hacks"), []any{})

		// Create a book through the m2m interface
		if err := books.Create(ctx, &mdbBook{Title: "Dive into HTML5", Published: orm.NewDate(2020, 1, 1)}); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byBook("Dive into Python"), []any{})
		assertFlat(t, byBook("Dive into HTML5"), []any{"Mark Pilgrim"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_m2m_cross_database_protection
//
// Operations that involve sharing M2M objects across databases raise an
// error
func TestMultipleDatabaseM2MCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Create a book and author on the default database
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		// Create a book and author on the other database
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})

		// Set a foreign key set with an object from a different database
		msg := `Cannot assign "<mdbPerson: Marty Alchin>": the current database router prevents this relation.`
		assertErrorContains(t, db.Atomic(ctx, func(ctx context.Context) error {
			return orm.RelatedSet[mdbBook](db, marty, "edited").Set(ctx, []*mdbBook{pro, dive})
		}), msg)

		// Add to an m2m with an object from a different database
		msg = `Cannot add "<mdbBook: Dive into Python>": instance is on database "default", value is on database "other"`
		books := orm.Many[mdbBook](db, marty, "mdbbook_set")
		assertErrorContains(t, db.Atomic(ctx, func(ctx context.Context) error {
			return books.Add(ctx, dive)
		}), msg)
		// Set a m2m with an object from a different database
		assertErrorContains(t, db.Atomic(ctx, func(ctx context.Context) error {
			return books.Set(ctx, []*mdbBook{pro, dive})
		}), msg)

		// Add to a reverse m2m with an object from a different database
		msg = `Cannot add "<mdbPerson: Marty Alchin>": instance is on database "other", value is on database "default"`
		authors := orm.Many[mdbPerson](other, dive, "authors")
		assertErrorContains(t, other.Atomic(ctx, func(ctx context.Context) error {
			return authors.Add(ctx, marty)
		}), msg)
		// Set a reverse m2m with an object from a different database
		assertErrorContains(t, other.Atomic(ctx, func(ctx context.Context) error {
			return authors.Set(ctx, []*mdbPerson{mark, marty})
		}), msg)
	})
}

// mdbAssertCounts checks the number of people, books and author links on
// db.
func mdbAssertCounts(t *testing.T, db *orm.DB, people, books, links int64) {
	t.Helper()
	book, _ := db.Registry().ModelOf(&mdbBook{})
	authors, _ := book.ManyToManyField("authors")
	n, err := orm.QueryModel(db, authors.Rel.Through).Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPerson](db)), people)
	djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbBook](db)), books)
	djangotest.AssertEqual(t, n, links)
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_m2m_deletion
//
// Cascaded deletions of m2m relations issue queries on the right database.
func TestMultipleDatabaseM2MDeletion(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		if err := orm.Many[mdbPerson](other, dive, "authors").Set(ctx, []*mdbPerson{mark}); err != nil {
			t.Fatal(err)
		}

		// Check the initial state
		mdbAssertCounts(t, db, 0, 0, 0)
		mdbAssertCounts(t, other, 1, 1, 1)

		// Delete the object on the other database
		if _, err := orm.Query[mdbBook](other).Filter("pk", dive.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		mdbAssertCounts(t, db, 0, 0, 0)
		// The person still exists, but the book and the relationship object
		// have been deleted.
		mdbAssertCounts(t, other, 1, 0, 0)

		// Now try deletion in the reverse direction. Set up the relation again
		dive = create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		if err := orm.Many[mdbPerson](other, dive, "authors").Set(ctx, []*mdbPerson{mark}); err != nil {
			t.Fatal(err)
		}
		mdbAssertCounts(t, db, 0, 0, 0)
		mdbAssertCounts(t, other, 1, 1, 1)

		// Delete the object on the other database
		if _, err := orm.Query[mdbPerson](other).Filter("pk", mark.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		mdbAssertCounts(t, db, 0, 0, 0)
		// The person has been deleted, the book still exists, and the
		// relationship object has been deleted.
		mdbAssertCounts(t, other, 0, 1, 0)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_reverse_operations
//
// FK reverse manipulations are all constrained to a single DB.
func TestMultipleDatabaseForeignKeyReverseOperations(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, _, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		chris := create(t, other, &mdbPerson{Name: "Chris Mills"})

		// Save the author relations
		dive.Editor = fkOf(chris)
		if err := orm.Query[mdbBook](other).Save(ctx, dive); err != nil {
			t.Fatal(err)
		}
		byEdited := func(title string) *orm.ValuesListQuerySet {
			return orm.Query[mdbPerson](other).Filter("edited__title", title).ValuesList("name")
		}

		// Add a second book edited by chris
		html5 := create(t, other, &mdbBook{Title: "Dive into HTML5", Published: orm.NewDate(2010, 3, 15)})
		assertFlat(t, byEdited("Dive into HTML5"), []any{})
		edited := orm.RelatedSet[mdbBook](other, chris, "edited")
		if err := edited.Add(ctx, html5); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byEdited("Dive into HTML5"), []any{"Chris Mills"})
		assertFlat(t, byEdited("Dive into Python"), []any{"Chris Mills"})

		// Remove the second editor
		if err := edited.Remove(ctx, html5); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byEdited("Dive into HTML5"), []any{})
		assertFlat(t, byEdited("Dive into Python"), []any{"Chris Mills"})

		// Clear all edited books
		if err := edited.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byEdited("Dive into HTML5"), []any{})
		assertFlat(t, byEdited("Dive into Python"), []any{})

		// Create an author through the m2m interface
		if err := edited.Create(ctx, &mdbBook{Title: "Dive into Water", Published: orm.NewDate(2010, 3, 15)}); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, byEdited("Dive into HTML5"), []any{})
		assertFlat(t, byEdited("Dive into Water"), []any{"Chris Mills"})
		assertFlat(t, byEdited("Dive into Python"), []any{})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_cross_database_protection
//
// Operations that involve sharing FK objects across databases raise an
// error
//
// Go: SetObject knows no owner, so the key to marty is refused when dive is
// saved.
func TestMultipleDatabaseForeignKeyCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Create a book and author on the default database
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		// Create a book and author on the other database
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})

		// Set a foreign key with an object from a different database
		msg := `Cannot assign "<mdbPerson: Marty Alchin>": the current database router prevents this relation.`
		dive.Editor = fkOf(marty)
		assertErrorContains(t, orm.Query[mdbBook](other).Save(ctx, dive), msg)
		dive.Editor = orm.FK[mdbPerson]{}

		edited := orm.RelatedSet[mdbBook](db, marty, "edited")
		// Set a foreign key set with an object from a different database
		assertErrorContains(t, db.Atomic(ctx, func(ctx context.Context) error {
			return edited.Set(ctx, []*mdbBook{pro, dive})
		}), msg)
		// Add to a foreign key set with an object from a different database
		assertErrorContains(t, db.Atomic(ctx, func(ctx context.Context) error {
			return edited.Add(ctx, dive)
		}), msg)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_deletion
//
// Cascaded deletions of Foreign Key relations issue queries on the right
// database.
func TestMultipleDatabaseForeignKeyDeletion(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		mark := create(t, other, &mdbPerson{Name: "Mark Pilgrim"})
		create(t, other, &mdbPet{Name: "Fido", Owner: fkOf(mark)})

		// Check the initial state
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPerson](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPet](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPerson](other)), int64(1))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPet](other)), int64(1))

		// Delete the person object, which will cascade onto the pet
		if _, err := orm.Query[mdbPerson](other).Filter("pk", mark.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPerson](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPet](db)), int64(0))

		// Both the pet and the person have been deleted from the right
		// database
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPerson](other)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPet](other)), int64(0))
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_validation
//
// ForeignKey.validate() uses the correct database: FullClean takes it from
// the handle.
func TestMultipleDatabaseForeignKeyValidation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, _, other *orm.DB) {
		mickey := create(t, other, &mdbPerson{Name: "Mickey"})
		pluto := create(t, other, &mdbPet{Name: "Pluto", Owner: fkOf(mickey)})
		if err := orm.FullClean(context.Background(), other, pluto); err != nil {
			t.Errorf("FullClean = %v, want nil", err)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_foreign_key_validation_with_router
//
// ForeignKey.validate() passes the model to the read router even without a
// model instance.
//
// Go: Field.Clean has no database, so Field.ValidateRelated on the routing
// handle checks the row.
func TestMultipleDatabaseForeignKeyValidationWithRouter(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbAuthRouter{})
		mickey := create(t, routing.Using(orm.DefaultAlias), &mdbPerson{Name: "Mickey"})
		pet, _ := db.Registry().ModelOf(&mdbPet{})
		owner, _ := pet.FieldByAttr("owner")
		got, err := owner.Clean(mickey.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual[any](t, got, mickey.ID)
		if err := owner.ValidateRelated(context.Background(), routing, mickey.ID); err != nil {
			t.Errorf("ValidateRelated = %v, want nil", err)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_o2o_separation
//
// OneToOne fields are constrained to a single database.
//
// Go: a plain row stands for create_user.
func TestMultipleDatabaseO2OSeparation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Create a user and profile on the default database
		alice := create(t, db, &mdbUser{Username: "alice"})
		create(t, db, &mdbUserProfile{User: o2oOf(alice), Flavor: "chocolate"})
		// Create a user and profile on the other database
		bob := create(t, other, &mdbUser{Username: "bob"})
		create(t, other, &mdbUserProfile{User: o2oOf(bob), Flavor: "crunchy frog"})

		cases := []struct {
			db               *orm.DB
			username, flavor string
		}{{db, "alice", "chocolate"}, {other, "bob", "crunchy frog"}}

		// Retrieve related objects; queries should be database constrained
		for _, tc := range cases {
			user, err := orm.Query[mdbUser](tc.db).Get(ctx, "username", tc.username)
			if err != nil {
				t.Fatal(err)
			}
			profile, err := orm.RelatedOne[mdbUserProfile](ctx, tc.db, &user, "mdbuserprofile")
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, profile.Flavor, tc.flavor)
		}

		// Queries work across joins
		byFlavor := func(d *orm.DB, flavor string) *orm.ValuesListQuerySet {
			return orm.Query[mdbUser](d).Filter("mdbuserprofile__flavor", flavor).ValuesList("username")
		}
		assertFlat(t, byFlavor(db, "chocolate"), []any{"alice"})
		assertFlat(t, byFlavor(other, "chocolate"), []any{})
		assertFlat(t, byFlavor(db, "crunchy frog"), []any{})
		assertFlat(t, byFlavor(other, "crunchy frog"), []any{"bob"})

		// Retrieve related object by descriptor. Related objects should be
		// database-bound.
		for _, tc := range cases {
			profile, err := orm.Query[mdbUserProfile](tc.db).Get(ctx, "flavor", tc.flavor)
			if err != nil {
				t.Fatal(err)
			}
			user, err := profile.User.Fetch(ctx, tc.db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, user.Username, tc.username)
		}
	})
}

// mdbReviewOf creates the review titled source of book on db.
func mdbReviewOf(t *testing.T, db *orm.DB, source string, book *mdbBook) *mdbReview {
	t.Helper()
	r := &mdbReview{Source: source}
	if err := contenttypes.SetObject(context.Background(), db, r, "content_object", book); err != nil {
		t.Fatal(err)
	}
	return create(t, db, r)
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_generic_key_separation
//
// Generic fields are constrained to a single database.
func TestMultipleDatabaseGenericKeySeparation(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Create a book and author on the default database
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		mdbReviewOf(t, db, "Python Monthly", pro)
		// Create a book and author on the other database
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mdbReviewOf(t, other, "Python Weekly", dive)

		for _, tc := range []struct {
			db            *orm.DB
			source, title string
		}{{db, "Python Monthly", "Pro Django"}, {other, "Python Weekly", "Dive into Python"}} {
			review, err := orm.Query[mdbReview](tc.db).Get(ctx, "source", tc.source)
			if err != nil {
				t.Fatal(err)
			}
			obj, err := contenttypes.GetObject(ctx, tc.db, &review, "content_object")
			if err != nil {
				t.Fatal(err)
			}
			book, ok := obj.(*mdbBook)
			if !ok {
				t.Fatalf("content_object of %q = %#v, want a *mdbBook", tc.source, obj)
			}
			djangotest.AssertEqual(t, book.Title, tc.title)
		}

		// Reget the objects to clear caches
		got, err := orm.Query[mdbBook](other).Get(ctx, "title", "Dive into Python")
		if err != nil {
			t.Fatal(err)
		}
		// Retrieve related object by descriptor. Related objects should be
		// database-bound.
		assertFlat(t, orm.GenericSet[mdbReview](other, &got, "reviews").QuerySet().ValuesList("source"),
			[]any{"Python Weekly"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_generic_key_reverse_operations
//
// Generic reverse manipulations are all constrained to a single DB.
func TestMultipleDatabaseGenericKeyReverseOperations(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		temp := create(t, other, &mdbBook{Title: "Temp", Published: orm.NewDate(2009, 5, 4)})
		review1 := mdbReviewOf(t, other, "Python Weekly", dive)
		review2 := mdbReviewOf(t, other, "Python Monthly", temp)
		sources := func(d *orm.DB) *orm.ValuesListQuerySet {
			return orm.Query[mdbReview](d).Filter("object_id", dive.ID).ValuesList("source")
		}
		assertFlat(t, sources(db), []any{})
		assertFlat(t, sources(other), []any{"Python Weekly"})

		// Add a second review
		reviews := orm.GenericSet[mdbReview](other, dive, "reviews")
		if err := reviews.Add(ctx, review2); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, sources(db), []any{})
		assertFlat(t, sources(other), []any{"Python Monthly", "Python Weekly"})

		// Remove the second author
		if err := reviews.Remove(ctx, review1); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, sources(db), []any{})
		assertFlat(t, sources(other), []any{"Python Monthly"})

		// Clear all reviews
		if err := reviews.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, sources(db), []any{})
		assertFlat(t, sources(other), []any{})

		// Create an author through the generic interface
		if err := reviews.Create(ctx, &mdbReview{Source: "Python Daily"}); err != nil {
			t.Fatal(err)
		}
		assertFlat(t, sources(db), []any{})
		assertFlat(t, sources(other), []any{"Python Daily"})
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_generic_key_cross_database_protection
//
// Operations that involve sharing generic key objects across databases
// raise an error.
//
// Go: a ContentType does not record its database, so nothing refuses the
// assignment of dive to review1. An unsaved review does not take the
// database of the object it is set to. Those parts are not ported.
func TestMultipleDatabaseGenericKeyCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Create a book and author on the default database
		pro := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		review1 := mdbReviewOf(t, db, "Python Monthly", pro)
		// Create a book and author on the other database
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mdbReviewOf(t, other, "Python Weekly", dive)

		// Add to a generic foreign key set with an object from a different
		// database
		msg := "<mdbReview: Python Monthly> instance isn't saved. Use AddSave or save the object first."
		err := other.Atomic(ctx, func(ctx context.Context) error {
			return orm.GenericSet[mdbReview](other, dive, "reviews").Add(ctx, review1)
		})
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_generic_key_deletion
//
// Cascaded deletions of Generic Key relations issue queries on the right
// database.
func TestMultipleDatabaseGenericKeyDeletion(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mdbReviewOf(t, other, "Python Weekly", dive)

		// Check the initial state
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbBook](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbReview](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbBook](other)), int64(1))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbReview](other)), int64(1))

		// Delete the Book object, which will cascade onto the pet
		if _, err := orm.Query[mdbBook](other).Filter("pk", dive.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbBook](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbReview](db)), int64(0))

		// Both the pet and the person have been deleted from the right
		// database
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbBook](other)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbReview](other)), int64(0))
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_ordering
//
// get_next_by_XXX commands stick to a single database.
func TestMultipleDatabaseOrdering(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		learn := create(t, other, &mdbBook{Title: "Learning Python", Published: orm.NewDate(2008, 7, 16)})

		next, err := orm.GetNextBy(ctx, other, learn, "published")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, next.Title, "Dive into Python")
		previous, err := orm.GetPreviousBy(ctx, other, dive, "published")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, previous.Title, "Learning Python")
	})
}

// No Django test exists: an atomic block on one database does not hold the
// queries of another, so a rollback of one keeps the writes of the other,
// as Django keeps an atomic block per connection.
func TestMultipleDatabaseAtomicPerDatabase(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		errRollback := errors.New("roll back")
		err := db.Atomic(ctx, func(ctx context.Context) error {
			if err := orm.Query[mdbPerson](db).Create(ctx, &mdbPerson{Name: "on default"}); err != nil {
				return err
			}
			err := other.Atomic(ctx, func(ctx context.Context) error {
				if err := orm.Query[mdbPerson](other).Create(ctx, &mdbPerson{Name: "on other"}); err != nil {
					return err
				}
				// The default database still sees its own transaction.
				n, err := orm.Query[mdbPerson](db).Count(ctx)
				if err != nil {
					return err
				}
				djangotest.AssertEqual(t, n, int64(1))
				return nil
			})
			if err != nil {
				return err
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatalf("Atomic = %v, want the error of the block", err)
		}
		for _, tc := range []struct {
			db   *orm.DB
			want int64
		}{{db, 0}, {other, 1}} {
			n, err := orm.Query[mdbPerson](tc.db).Count(ctx)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, n, tc.want)
		}
	})
}

// mdbTestRouter vaguely behaves like primary/replica, but the databases
// aren't assumed to propagate changes (Django's TestRouter).
//
// Go: AllowRelation also allows an object that records no state, an
// instance of a model without orm.RelCache such as a ContentType, which
// Django loads with a _state.db.
type mdbTestRouter struct{}

func (mdbTestRouter) DBForRead(_ *orm.Model, hints orm.Hints) string {
	if instance := hints["instance"]; instance != nil {
		if s, _ := orm.State(instance); s.DB != "" {
			return s.DB
		}
	}
	return "other"
}

func (mdbTestRouter) DBForWrite(*orm.Model, orm.Hints) string { return orm.DefaultAlias }

func (mdbTestRouter) AllowRelation(obj1, obj2 any, _ orm.Hints) (allow, ok bool) {
	known := func(obj any) bool {
		s, ok := orm.State(obj)
		return !ok || s.DB == orm.DefaultAlias || s.DB == "other"
	}
	return known(obj1) && known(obj2), true
}

func (mdbTestRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) {
	return true, true
}

// mdbWriteRouter only expresses an opinion on writes (Django's
// WriteRouter).
type mdbWriteRouter struct{}

func (mdbWriteRouter) DBForWrite(*orm.Model, orm.Hints) string { return "writer" }

// mdbAuthRouter controls all database operations on models in the auth
// application (Django's AuthRouter): it reads them from "default", writes
// them to "other" and keeps their tables on "other".
type mdbAuthRouter struct{}

func (mdbAuthRouter) DBForRead(m *orm.Model, _ orm.Hints) string {
	if m.App() == "auth" {
		return orm.DefaultAlias
	}
	return ""
}

func (mdbAuthRouter) DBForWrite(m *orm.Model, _ orm.Hints) string {
	if m.App() == "auth" {
		return "other"
	}
	return ""
}

func (mdbAuthRouter) AllowMigrate(db, app string, _ orm.Hints) (allow, ok bool) {
	if app == "auth" {
		return db == "other", true
	}
	return false, false
}

// mdbRouting returns a handle that routes the querysets of db and other
// with routers, Django's override_settings(DATABASE_ROUTERS=routers) for
// the managers without using(). Both handles share the registry of db, as
// the databases of a project do.
func mdbRouting(t *testing.T, db, other *orm.DB, routers ...any) *orm.DB {
	t.Helper()
	r, err := orm.NewConnectionRouter(routers...)
	if err != nil {
		t.Fatal(err)
	}
	def := orm.NewDB(db.SQL(), db.Dialect(), db.Registry(), orm.WithRouter(r))
	oth := orm.NewDB(other.SQL(), other.Dialect(), db.Registry(), orm.WithAlias("other"), orm.WithRouter(r))
	return def.Routing(oth)
}

// Ported from Django: tests/multiple_database/tests.py::ConnectionRouterTestCase.test_router_init_arg
//
// Go has no import paths to name a router by, so only the part with router
// values is ported.
func TestMultipleDatabaseRouterInitArg(t *testing.T) {
	r, err := orm.NewConnectionRouter(mdbTestRouter{}, mdbWriteRouter{})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(r.Routers()))
	for _, router := range r.Routers() {
		names = append(names, fmt.Sprintf("%T", router))
	}
	djangotest.AssertEqual(t, names, []string{"orm_test.mdbTestRouter", "orm_test.mdbWriteRouter"})
}

// No Django test exists: without routers, a read and a write go to the
// default database and every migration is allowed.
func TestMultipleDatabaseRouterDefaults(t *testing.T) {
	reg := djangotest.NewRegistry(t, mdbApps()...)
	person, _ := reg.ModelOf(&mdbPerson{})

	var none *orm.ConnectionRouter
	djangotest.AssertEqual(t, none.DBForRead(person, nil), orm.DefaultAlias)
	djangotest.AssertEqual(t, none.DBForWrite(person, nil), orm.DefaultAlias)
	djangotest.AssertEqual(t, none.AllowMigrateModel("other", person), true)
}

// mdbRouter returns the ConnectionRouter of routers.
func mdbRouter(t *testing.T, routers ...any) *orm.ConnectionRouter {
	t.Helper()
	r, err := orm.NewConnectionRouter(routers...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_db_selection
//
// Querysets obey the router for db suggestions. DB.Using is Django's
// using() and db_manager().
func TestMultipleDatabaseRouterDBSelection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		djangotest.AssertEqual(t, orm.Query[mdbBook](routing).DB().Alias(), "other")
		djangotest.AssertEqual(t, orm.Query[mdbBook](routing).Filter("pages__gt", 0).DB().Alias(), "other")

		def := routing.Using(orm.DefaultAlias)
		djangotest.AssertEqual(t, orm.Query[mdbBook](def).DB().Alias(), orm.DefaultAlias)
		djangotest.AssertEqual(t, orm.Query[mdbBook](def).Filter("pages__gt", 0).DB().Alias(), orm.DefaultAlias)
	})
}

// Ported from Django: tests/multiple_database/tests.py::QueryTestCase.test_contenttype_in_separate_db
//
// Go: the content type is read on "default" with GetForModel, as the Go
// test model has no Django model name to look it up by. Django's using
// argument is the handle of DB.Using.
func TestMultipleDatabaseContenttypeInSeparateDB(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		def, oth := routing.Using(orm.DefaultAlias), routing.Using("other")
		for _, h := range []*orm.DB{def, oth} {
			if _, err := contenttypes.Sync(ctx, h); err != nil {
				t.Fatalf("Sync(%s): %v", h.Alias(), err)
			}
		}
		if _, err := orm.Query[contenttypes.ContentType](oth).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		bookOther := create(t, oth, &mdbBook{Title: "Test title other", Published: orm.NewDate(2009, 5, 4)})
		bookDefault := create(t, def, &mdbBook{Title: "Test title default", Published: orm.NewDate(2009, 5, 4)})
		bookModel, _ := routing.Registry().ModelOf(&mdbBook{})
		bookType, err := contenttypes.GetForModel(ctx, def, bookModel)
		if err != nil {
			t.Fatal(err)
		}

		bookID := func(h *orm.DB, title string) (int64, error) {
			obj, err := contenttypes.GetObjectForThisType(ctx, h, bookType, "title", title)
			if err != nil {
				return 0, err
			}
			return obj.(*mdbBook).ID, nil
		}
		for _, h := range []*orm.DB{routing, oth} {
			id, err := bookID(h, bookOther.Title)
			if err != nil {
				t.Fatalf("GetObjectForThisType on %s: %v", h.Alias(), err)
			}
			djangotest.AssertEqual(t, id, bookOther.ID)
		}

		if _, err := bookID(routing, bookDefault.Title); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("GetObjectForThisType(%q): error %v, want ErrDoesNotExist", bookDefault.Title, err)
		}
		id, err := bookID(def, bookDefault.Title)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, id, bookDefault.ID)

		qs, err := contenttypes.GetAllObjectsForThisType(routing, bookType)
		if err != nil {
			t.Fatal(err)
		}
		all, err := qs.All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int64, len(all))
		for i, obj := range all {
			ids[i] = obj.(*mdbBook).ID
		}
		djangotest.AssertEqual(t, ids, []int64{bookOther.ID})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_migrate_selection
//
// Synchronization behavior is predictable.
func TestMultipleDatabaseRouterMigrateSelection(t *testing.T) {
	reg := djangotest.NewRegistry(t, mdbApps()...)
	user, _ := reg.ModelOf(&mdbUser{})
	book, _ := reg.ModelOf(&mdbBook{})

	r := mdbRouter(t, mdbTestRouter{})
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, user), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, book), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", user), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", book), true)

	// Add the auth router to the chain. TestRouter is a universal
	// synchronizer, so it should have no effect.
	r = mdbRouter(t, mdbTestRouter{}, mdbAuthRouter{})
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, user), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, book), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", user), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", book), true)

	// Now check what happens if the router order is reversed.
	r = mdbRouter(t, mdbAuthRouter{}, mdbTestRouter{})
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, user), false)
	djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, book), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", user), true)
	djangotest.AssertEqual(t, r.AllowMigrateModel("other", book), true)
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_partial_router
//
// A router can choose to implement a subset of methods.
func TestMultipleDatabaseRouterPartialRouter(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		dive := create(t, other, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		user, _ := db.Registry().ModelOf(&mdbUser{})
		book, _ := db.Registry().ModelOf(&mdbBook{})

		// First check the baseline behavior.
		r := mdbRouter(t, mdbTestRouter{})
		djangotest.AssertEqual(t, r.DBForRead(user, nil), "other")
		djangotest.AssertEqual(t, r.DBForRead(book, nil), "other")
		djangotest.AssertEqual(t, r.DBForWrite(user, nil), orm.DefaultAlias)
		djangotest.AssertEqual(t, r.DBForWrite(book, nil), orm.DefaultAlias)
		djangotest.AssertEqual(t, r.AllowRelation(dive, dive, nil), true)
		djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, user), true)
		djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, book), true)

		r = mdbRouter(t, mdbWriteRouter{}, mdbAuthRouter{}, mdbTestRouter{})
		djangotest.AssertEqual(t, r.DBForRead(user, nil), orm.DefaultAlias)
		djangotest.AssertEqual(t, r.DBForRead(book, nil), "other")
		djangotest.AssertEqual(t, r.DBForWrite(user, nil), "writer")
		djangotest.AssertEqual(t, r.DBForWrite(book, nil), "writer")
		djangotest.AssertEqual(t, r.AllowRelation(dive, dive, nil), true)
		djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, user), false)
		djangotest.AssertEqual(t, r.AllowMigrateModel(orm.DefaultAlias, book), true)
	})
}

// No Django test exists: AllowRelation takes the answer of the first
// router with an opinion, and allows the relation when no router has one.
func TestMultipleDatabaseRouterAllowRelation(t *testing.T) {
	dive := &mdbBook{Title: "Dive into Python"}
	djangotest.AssertEqual(t, mdbRouter(t, mdbNoRelationRouter{}).AllowRelation(dive, dive, nil), false)
	djangotest.AssertEqual(t, mdbRouter(t, mdbWriteRouter{}, mdbNoRelationRouter{}).AllowRelation(dive, dive, nil), false)
	var none *orm.ConnectionRouter
	djangotest.AssertEqual(t, none.AllowRelation(dive, dive, nil), true)
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_database_routing
//
// Go: FK.Fetch knows no owner, so the editor is read with the handle of its
// database. The related manager of the authors
// runs on the database for a write of Book, where Django uses the database
// of pro; TestRouter makes both "default".
func TestMultipleDatabaseRouterDatabaseRouting(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		def, oth := routing.Using(orm.DefaultAlias), routing.Using("other")
		marty := create(t, def, &mdbPerson{Name: "Marty Alchin"})
		pro := create(t, def, &mdbBook{
			Title: "Pro Django", Published: orm.NewDate(2008, 12, 16), Editor: fkOf(marty),
		})
		if err := orm.Many[mdbPerson](def, pro, "authors").Set(ctx, []*mdbPerson{marty}); err != nil {
			t.Fatal(err)
		}

		// Create a book and author on the other database
		create(t, oth, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})

		// An update query will be routed to the default database
		if _, err := orm.Query[mdbBook](routing).Filter("title", "Pro Django").Update(ctx, "pages", 200); err != nil {
			t.Fatal(err)
		}

		// By default, the get query will be directed to 'other'
		if _, err := orm.Query[mdbBook](routing).Get(ctx, "title", "Pro Django"); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("Get on the read database: error %v, want ErrDoesNotExist", err)
		}

		// But the same query issued explicitly at a database will work.
		got, err := orm.Query[mdbBook](def).Get(ctx, "title", "Pro Django")
		pro = &got
		if err != nil {
			t.Fatal(err)
		}

		// The update worked.
		djangotest.AssertEqual(t, pro.Pages, 200)

		// An update query with an explicit using clause will be routed
		// to the requested database.
		if _, err := orm.Query[mdbBook](oth).Filter("title", "Dive into Python").Update(ctx, "pages", 300); err != nil {
			t.Fatal(err)
		}
		dive, err := orm.Query[mdbBook](routing).Get(ctx, "title", "Dive into Python")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, dive.Pages, 300)

		// Related object queries stick to the same database
		// as the original object, regardless of the router
		assertFlat(t, orm.Many[mdbPerson](routing, pro, "authors").QuerySet().ValuesList("name"),
			[]any{"Marty Alchin"})
		editor, err := pro.Editor.Fetch(ctx, def)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, editor.Name, "Marty Alchin")

		// get_or_create is a special case. The get needs to be targeted at
		// the write database in order to avoid potential transaction
		// consistency problems
		_, created, err := orm.Query[mdbBook](routing).GetOrCreate(ctx, nil, "title", "Pro Django")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, created, false)

		_, created, err = orm.Query[mdbBook](routing).GetOrCreate(ctx,
			orm.Defaults{"published": orm.NewDate(2009, 5, 4)}, "title", "Dive Into Python")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, created, true)

		// Check the head count of objects
		mdbAssertCount(t, def, 2)
		mdbAssertCount(t, oth, 1)
		// If a database isn't specified, the read database is used
		mdbAssertCount(t, routing, 1)

		// A delete query will also be routed to the default database
		if _, err := orm.Query[mdbBook](routing).Filter("pages__gt", 150).Delete(ctx); err != nil {
			t.Fatal(err)
		}

		// The default database has lost the book.
		mdbAssertCount(t, def, 1)
		mdbAssertCount(t, oth, 1)
	})
}

// mdbAssertCount checks the number of books that a queryset of db counts.
func mdbAssertCount(t *testing.T, db *orm.DB, want int64) {
	t.Helper()
	n, err := orm.Query[mdbBook](db).Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Errorf("%d books counted on %s, want %d", n, orm.Query[mdbBook](db).DB().Alias(), want)
	}
}

// mdbStateDBs checks the database that each of objs records.
func mdbStateDBs(t *testing.T, want string, objs ...any) {
	t.Helper()
	for _, obj := range objs {
		s, _ := orm.State(obj)
		if s.DB != want {
			t.Errorf("%v is on database %q, want %q", obj, s.DB, want)
		}
	}
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_invalid_set_foreign_key_assignment
//
// Go: the message names AddSave, Go's bulk=False.
func TestMultipleDatabaseRouterInvalidSetForeignKeyAssignment(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		marty := create(t, routing.Using(orm.DefaultAlias), &mdbPerson{Name: "Marty Alchin"})
		dive := create(t, routing.Using("other"), &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		// Set a foreign key set with an object from a different database
		msg := "<mdbBook: Dive into Python> instance isn't saved. Use AddSave or save the object first."
		err := orm.RelatedSet[mdbBook](routing, marty, "edited").Set(context.Background(), []*mdbBook{dive})
		assertErrorContains(t, err, msg)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_foreign_key_cross_database_protection
//
// Foreign keys can cross databases if they two databases have a common
// source
//
// Go: an unsaved object does not take the database of the object that a key
// is set to, so the assertions on html5 and water are not ported.
func TestMultipleDatabaseRouterForeignKeyCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		def, oth := routing.Using(orm.DefaultAlias), routing.Using("other")
		// Create a book and author on the default database
		pro := create(t, def, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, def, &mdbPerson{Name: "Marty Alchin"})
		// Create a book and author on the other database
		dive := create(t, oth, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, oth, &mdbPerson{Name: "Mark Pilgrim"})

		// Set a foreign key with an object from a different database
		dive.Editor = fkOf(marty)
		// Database assignments of original objects haven't changed...
		mdbStateDBs(t, orm.DefaultAlias, marty, pro)
		mdbStateDBs(t, "other", dive, mark)
		// ... but they will when the affected object is saved.
		if err := orm.Query[mdbBook](routing).Save(ctx, dive); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, dive)

		// moveBack deletes the copy of dive that the source database now
		// has and reads the original from other again: this isn't a real
		// primary/replica database.
		moveBack := func() *mdbBook {
			t.Helper()
			if _, err := orm.Query[mdbBook](def).Filter("title", "Dive into Python").Delete(ctx); err != nil {
				t.Fatal(err)
			}
			got, err := orm.Query[mdbBook](oth).Get(ctx, "title", "Dive into Python")
			if err != nil {
				t.Fatal(err)
			}
			mdbStateDBs(t, "other", &got)
			return &got
		}
		dive = moveBack()

		edited := orm.RelatedSet[mdbBook](routing, marty, "edited")
		// Set a foreign key set with an object from a different database
		if err := edited.Set(ctx, []*mdbBook{pro, dive}, orm.Bulk(false)); err != nil {
			t.Fatal(err)
		}
		// Assignment implies a save, so database assignments of original
		// objects have changed...
		mdbStateDBs(t, orm.DefaultAlias, marty, pro, dive)
		mdbStateDBs(t, "other", mark)
		dive = moveBack()

		// Add to a foreign key set with an object from a different database
		if err := edited.AddSave(ctx, dive); err != nil {
			t.Fatal(err)
		}
		// Add implies a save, so database assignments of original objects
		// have changed...
		mdbStateDBs(t, orm.DefaultAlias, marty, pro, dive)
		mdbStateDBs(t, "other", mark)
		dive = moveBack()

		chris := &mdbPerson{Name: "Chris Mills"}
		// initially, no db assigned
		mdbStateDBs(t, "", chris)
		if err := orm.Query[mdbPerson](routing).Save(ctx, chris); err != nil {
			t.Fatal(err)
		}
		dive.Editor = fkOf(chris)
		mdbStateDBs(t, "other", dive, mark)
		mdbStateDBs(t, orm.DefaultAlias, chris)

		// For the remainder of this test, create a copy of 'mark' in the
		// 'default' database to prevent integrity errors on backends that
		// don't defer constraints checks until the end of the transaction
		if err := orm.Query[mdbPerson](def).Save(ctx, mark); err != nil {
			t.Fatal(err)
		}
		// This moved 'mark' in the 'default' database, move it back in 'other'
		if err := orm.Query[mdbPerson](oth).Save(ctx, mark); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, "other", mark)

		// If you create an object through a FK relation, it will be
		// written to the write database, even if the original object
		// was on the read database
		markEdited := orm.RelatedSet[mdbBook](routing, mark, "edited")
		cheesecake := &mdbBook{Title: "Dive into Cheesecake", Published: orm.NewDate(2010, 3, 15)}
		if err := markEdited.Create(ctx, cheesecake); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, cheesecake)

		// Same goes for get_or_create, regardless of whether getting or
		// creating
		for _, title := range []string{"Dive into Cheesecake", "Dive into Puddles"} {
			got, _, err := markEdited.GetOrCreate(ctx, nil, "title", title, "published", orm.NewDate(2010, 3, 15))
			if err != nil {
				t.Fatal(err)
			}
			mdbStateDBs(t, orm.DefaultAlias, &got)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_m2m_cross_database_protection
//
// M2M relations can cross databases if the database share a source.
func TestMultipleDatabaseRouterM2MCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		def, oth := routing.Using(orm.DefaultAlias), routing.Using("other")
		book, _ := db.Registry().ModelOf(&mdbBook{})
		authors, _ := book.ManyToManyField("authors")
		links := func(db *orm.DB) int64 {
			t.Helper()
			n, err := orm.QueryModel(db, authors.Rel.Through).Count(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		clearLinks := func() {
			t.Helper()
			if _, err := def.SQL().ExecContext(ctx, "DELETE FROM "+authors.Rel.Through.Table()); err != nil {
				t.Fatal(err)
			}
		}
		saveAll := func(db *orm.DB, objs ...any) {
			t.Helper()
			for _, obj := range objs {
				var err error
				switch o := obj.(type) {
				case *mdbBook:
					err = orm.Query[mdbBook](db).Save(ctx, o)
				case *mdbPerson:
					err = orm.Query[mdbPerson](db).Save(ctx, o)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		// Create a book and author on the other database
		pro := create(t, oth, &mdbBook{ID: 1, Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, oth, &mdbPerson{ID: 1, Name: "Marty Alchin"})
		// Create a book and author on the default database
		dive := create(t, def, &mdbBook{ID: 2, Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		mark := create(t, def, &mdbPerson{ID: 2, Name: "Mark Pilgrim"})
		// Now save back onto the usual database.
		// This simulates primary/replica - the objects exist on both database,
		// but the _state.db is as it is for all other tests.
		saveAll(def, pro, marty)
		saveAll(oth, dive, mark)
		// We have 2 of both types of object on both databases
		mdbAssertCounts(t, def, 2, 2, 0)
		mdbAssertCounts(t, oth, 2, 2, 0)

		assertState := func(wantDefault, wantOther int64) {
			t.Helper()
			// Database assignments don't change
			mdbStateDBs(t, orm.DefaultAlias, marty, pro)
			mdbStateDBs(t, "other", dive, mark)
			// All m2m relations should be saved on the default database
			djangotest.AssertEqual(t, links(def), wantDefault)
			djangotest.AssertEqual(t, links(oth), wantOther)
		}

		// Set a m2m set with an object from a different database
		if err := orm.Many[mdbBook](routing, marty, "mdbbook_set").Set(ctx, []*mdbBook{pro, dive}); err != nil {
			t.Fatal(err)
		}
		assertState(2, 0)
		// Reset relations
		clearLinks()

		// Add to an m2m with an object from a different database
		if err := orm.Many[mdbBook](routing, marty, "mdbbook_set").Add(ctx, dive); err != nil {
			t.Fatal(err)
		}
		assertState(1, 0)
		// Reset relations
		clearLinks()

		diveAuthors := orm.Many[mdbPerson](routing, dive, "authors")
		// Set a reverse m2m with an object from a different database
		if err := diveAuthors.Set(ctx, []*mdbPerson{mark, marty}); err != nil {
			t.Fatal(err)
		}
		assertState(2, 0)
		// Reset relations
		clearLinks()
		djangotest.AssertEqual(t, links(def), int64(0))
		djangotest.AssertEqual(t, links(oth), int64(0))

		// Add to a reverse m2m with an object from a different database
		if err := diveAuthors.Add(ctx, marty); err != nil {
			t.Fatal(err)
		}
		assertState(1, 0)

		// If you create an object through a M2M relation, it will be
		// written to the write database, even if the original object
		// was on the read database
		alice := &mdbPerson{ID: 3, Name: "Alice"}
		if err := diveAuthors.Create(ctx, alice); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, alice)

		// Same goes for get_or_create, regardless of whether getting or
		// creating
		got, _, err := diveAuthors.GetOrCreate(ctx, nil, "name", "Alice")
		if err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, &got)
		got, _, err = diveAuthors.GetOrCreate(ctx, orm.Defaults{"id": int64(4)}, "name", "Bob")
		if err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, &got)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_o2o_cross_database_protection
//
// Operations that involve sharing FK objects across databases raise an
// error
//
// Go: bob.userprofile = alice_profile is the forward key of the profile set
// to bob, which saves nothing, as Django's assignment.
func TestMultipleDatabaseRouterO2OCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		// Create a user and profile on the default database
		alice := create(t, routing.Using(orm.DefaultAlias), &mdbUser{Username: "alice"})
		// Create a user and profile on the other database
		bob := create(t, routing.Using("other"), &mdbUser{Username: "bob"})

		// Set a one-to-one relation with an object from a different database
		aliceProfile := create(t, routing, &mdbUserProfile{User: o2oOf(alice), Flavor: "chocolate"})
		aliceProfile.User = o2oOf(bob)

		// Database assignments of original objects haven't changed...
		mdbStateDBs(t, orm.DefaultAlias, alice, aliceProfile)
		mdbStateDBs(t, "other", bob)
		// ... but they will when the affected object is saved.
		if err := orm.Query[mdbUser](routing).Save(ctx, bob); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, bob)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_generic_key_cross_database_protection
//
// Generic Key operations can span databases if they share a source.
//
// Go: an unsaved review does not take the database of the object it is set
// to, so the assertions on review3 are not ported.
func TestMultipleDatabaseRouterGenericKeyCrossDatabaseProtection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		def, oth := routing.Using(orm.DefaultAlias), routing.Using("other")
		saveDive := func(dive *mdbBook) {
			t.Helper()
			if err := orm.Query[mdbBook](routing).Save(ctx, dive); err != nil {
				t.Fatal(err)
			}
		}
		// moveBack deletes the copy of dive that the source database has
		// and reads the original from other again: this isn't a real
		// primary/replica database.
		moveBack := func() *mdbBook {
			t.Helper()
			if _, err := orm.Query[mdbBook](def).Filter("title", "Dive into Python").Delete(ctx); err != nil {
				t.Fatal(err)
			}
			got, err := orm.Query[mdbBook](oth).Get(ctx, "title", "Dive into Python")
			if err != nil {
				t.Fatal(err)
			}
			return &got
		}
		// Create a book and author on the default database
		pro := create(t, def, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		review1 := mdbReviewOf(t, def, "Python Monthly", pro)
		// Create a book and author on the other database
		dive := create(t, oth, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)})
		review2 := mdbReviewOf(t, oth, "Python Weekly", dive)

		// Set a generic foreign key with an object from a different database
		if err := contenttypes.SetObject(ctx, def, review1, "content_object", dive); err != nil {
			t.Fatal(err)
		}
		// Database assignments of original objects haven't changed...
		mdbStateDBs(t, orm.DefaultAlias, pro, review1)
		mdbStateDBs(t, "other", dive, review2)
		// ... but they will when the affected object is saved.
		saveDive(dive)
		mdbStateDBs(t, orm.DefaultAlias, review1, dive)
		dive = moveBack()
		mdbStateDBs(t, "other", dive)

		// Add to a generic foreign key set with an object from a different
		// database
		if err := orm.GenericSet[mdbReview](routing, dive, "reviews").Add(ctx, review1); err != nil {
			t.Fatal(err)
		}
		// Database assignments of original objects haven't changed...
		mdbStateDBs(t, orm.DefaultAlias, pro, review1)
		mdbStateDBs(t, "other", dive, review2)
		// ... but they will when the affected object is saved.
		saveDive(dive)
		mdbStateDBs(t, orm.DefaultAlias, dive)
		dive = moveBack()

		// If you create an object through a M2M relation, it will be
		// written to the write database, even if the original object
		// was on the read database
		nyt := &mdbReview{Source: "New York Times"}
		if err := orm.GenericSet[mdbReview](routing, dive, "reviews").Create(ctx, nyt); err != nil {
			t.Fatal(err)
		}
		mdbStateDBs(t, orm.DefaultAlias, nyt)
	})
}

// No Django test exists: a router that names a database the handle does
// not know makes the queryset fail with Django's ConnectionDoesNotExist,
// and a read it has no opinion on goes to the default database.
func TestMultipleDatabaseRouterUnknownDatabase(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbWriteRouter{})
		err := orm.Query[mdbBook](routing).Create(ctx, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		var missing *orm.ConnectionDoesNotExistError
		if !errors.As(err, &missing) || err.Error() != "The connection 'writer' doesn't exist." {
			t.Fatalf("Create error = %v, want ConnectionDoesNotExistError for writer", err)
		}
		mdbAssertCount(t, routing, 0)
		djangotest.AssertEqual(t, orm.Query[mdbBook](routing).DB().Alias(), orm.DefaultAlias)
	})
}

// No Django test exists: a value with none of the router methods is an
// error, as it most likely has a method with a wrong signature.
func TestMultipleDatabaseRouterWithoutMethods(t *testing.T) {
	_, err := orm.NewConnectionRouter(mdbTestRouter{}, struct{}{})
	const msg = "orm: router 1 (struct {}) has none of the methods DBForRead, DBForWrite, AllowRelation and AllowMigrate"
	if err == nil || err.Error() != msg {
		t.Errorf("NewConnectionRouter error = %v, want %q", err, msg)
	}
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_m2m_managers
//
// M2M relations are represented by managers, and can be controlled like
// managers.
//
// Go: the manager runs on the handle it is made with, Django's db_manager();
// without routers, so no instance database is needed.
func TestMultipleDatabaseRouterM2MManagers(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		pro := create(t, other, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, other, &mdbPerson{Name: "Marty Alchin"})

		djangotest.AssertEqual(t, orm.Many[mdbPerson](other, pro, "authors").QuerySet().DB().Alias(), "other")
		djangotest.AssertEqual(t, orm.Many[mdbPerson](db, pro, "authors").QuerySet().DB().Alias(), orm.DefaultAlias)

		djangotest.AssertEqual(t, orm.Many[mdbBook](other, marty, "mdbbook_set").QuerySet().DB().Alias(), "other")
		djangotest.AssertEqual(t, orm.Many[mdbBook](db, marty, "mdbbook_set").QuerySet().DB().Alias(), orm.DefaultAlias)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_foreign_key_managers
//
// FK reverse relations are represented by managers, and can be controlled
// like managers.
//
// Go: the manager runs on the handle it is made with, Django's db_manager().
func TestMultipleDatabaseRouterForeignKeyManagers(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		marty := create(t, other, &mdbPerson{Name: "Marty Alchin"})
		create(t, other, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16), Editor: fkOf(marty)})

		djangotest.AssertEqual(t, orm.RelatedSet[mdbBook](other, marty, "edited").QuerySet().DB().Alias(), "other")
		djangotest.AssertEqual(t, orm.RelatedSet[mdbBook](db, marty, "edited").QuerySet().DB().Alias(), orm.DefaultAlias)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_generic_key_managers
//
// Generic key relations are represented by managers, and can be controlled
// like managers.
//
// Go: the manager runs on the handle it is made with, Django's db_manager().
func TestMultipleDatabaseRouterGenericKeyManagers(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		pro := create(t, other, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		mdbReviewOf(t, other, "Python Monthly", pro)

		djangotest.AssertEqual(t, orm.GenericSet[mdbReview](other, pro, "reviews").QuerySet().DB().Alias(), "other")
		djangotest.AssertEqual(t, orm.GenericSet[mdbReview](db, pro, "reviews").QuerySet().DB().Alias(), orm.DefaultAlias)
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterTestCase.test_subquery
//
// Routing instructions do not force a subquery to an incompatible database:
// both querysets read from "other".
func TestMultipleDatabaseRouterSubquery(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbTestRouter{})
		// Create a book and author on the other database
		oth := routing.Using("other")
		mark := create(t, oth, &mdbPerson{Name: "Mark Pilgrim"})
		create(t, oth, &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4), Editor: fkOf(mark)})

		sub := orm.Query[mdbPerson](routing).Filter("name", "Mark Pilgrim")
		qs := orm.Query[mdbBook](routing).Filter("editor__in", sub)
		// If you evaluate the query, it should work, running on 'other'
		assertFlat(t, qs.ValuesList("title"), []any{"Dive into Python"})
	})
}

// errMdbRouter is the panic value of mdbPanicRouter.
var errMdbRouter = errors.New("router failure")

// mdbPanicRouter panics on every read and write question, Django's
// AttributeErrorRouter.
type mdbPanicRouter struct{}

func (mdbPanicRouter) DBForRead(*orm.Model, orm.Hints) string  { panic(errMdbRouter) }
func (mdbPanicRouter) DBForWrite(*orm.Model, orm.Hints) string { panic(errMdbRouter) }

// mdbAssertRouterPanics checks that fn panics with the value of
// mdbPanicRouter.
func mdbAssertRouterPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if r, _ := recover().(error); !errors.Is(r, errMdbRouter) {
			t.Errorf("panic = %v, want the panic of the router", r)
		}
	}()
	fn()
}

// Ported from Django: tests/multiple_database/tests.py::RouterAttributeErrorTestCase.test_attribute_error_read
//
// The panic of the router bubbles up.
func TestMultipleDatabaseRouterPanicRead(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		b := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		routing := mdbRouting(t, db, other, mdbPanicRouter{})
		mdbAssertRouterPanics(t, func() {
			_, _ = orm.Query[mdbBook](routing).Get(context.Background(), "pk", b.ID)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterAttributeErrorTestCase.test_attribute_error_save
//
// The panic of the router bubbles up.
//
// Go: the queryset asks for the read database when it starts, so the read
// question panics first.
func TestMultipleDatabaseRouterPanicSave(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		dive := &mdbBook{Title: "Dive into Python", Published: orm.NewDate(2009, 5, 4)}
		routing := mdbRouting(t, db, other, mdbPanicRouter{})
		mdbAssertRouterPanics(t, func() {
			_ = orm.Query[mdbBook](routing).Save(context.Background(), dive)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterAttributeErrorTestCase.test_attribute_error_delete
//
// The panic of the router bubbles up.
func TestMultipleDatabaseRouterPanicDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		b := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		p := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		if err := orm.Many[mdbPerson](db, b, "authors").Set(ctx, []*mdbPerson{p}); err != nil {
			t.Fatal(err)
		}
		b.Editor = fkOf(p)
		routing := mdbRouting(t, db, other, mdbPanicRouter{})
		mdbAssertRouterPanics(t, func() {
			_, _ = orm.Query[mdbBook](routing).Filter("pk", b.ID).Delete(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterAttributeErrorTestCase.test_attribute_error_m2m
//
// The panic of the router bubbles up.
func TestMultipleDatabaseRouterPanicM2M(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		b := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		p := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		routing := mdbRouting(t, db, other, mdbPanicRouter{})
		mdbAssertRouterPanics(t, func() {
			_ = orm.Many[mdbPerson](routing, b, "authors").Set(context.Background(), []*mdbPerson{p})
		})
	})
}

// mdbModelMetaRouter checks that the write router gets a model, Django's
// ModelMetaRouter.
type mdbModelMetaRouter struct{ t *testing.T }

func (r mdbModelMetaRouter) DBForWrite(m *orm.Model, _ orm.Hints) string {
	if m == nil {
		r.t.Error("DBForWrite got no model")
	}
	return ""
}

// Ported from Django: tests/multiple_database/tests.py::RouterModelArgumentTestCase.test_m2m_collection
//
// The routers get a model for every m2m operation and for the delete that
// collects the m2m rows.
func TestMultipleDatabaseRouterModelArgumentM2MCollection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		routing := mdbRouting(t, db, other, mdbModelMetaRouter{t})
		b := create(t, routing, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		p := create(t, routing, &mdbPerson{Name: "Marty Alchin"})
		authors := orm.Many[mdbPerson](routing, b, "authors")
		// test add
		if err := authors.Add(ctx, p); err != nil {
			t.Fatal(err)
		}
		// test remove
		if err := authors.Remove(ctx, p); err != nil {
			t.Fatal(err)
		}
		// test clear
		if err := authors.Clear(ctx); err != nil {
			t.Fatal(err)
		}
		// test setattr
		if err := authors.Set(ctx, []*mdbPerson{p}); err != nil {
			t.Fatal(err)
		}
		// test M2M collection
		if _, err := orm.Query[mdbBook](routing).Filter("pk", b.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouterModelArgumentTestCase.test_foreignkey_collection
//
// The routers get a model for the delete that collects the related rows.
func TestMultipleDatabaseRouterModelArgumentForeignKeyCollection(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbModelMetaRouter{t})
		person := create(t, routing, &mdbPerson{Name: "Bob"})
		create(t, routing, &mdbPet{Owner: fkOf(person), Name: "Wart"})
		// test related FK collection
		if _, err := orm.Query[mdbPerson](routing).Filter("pk", person.ID).Delete(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// mdbNoRelationRouter disallows all relations (Django's NoRelationRouter).
type mdbNoRelationRouter struct{}

func (mdbNoRelationRouter) AllowRelation(_, _ any, _ orm.Hints) (allow, ok bool) {
	return false, true
}

// mdbRouterPreventsMsg is the part of the error of a relation that the
// routers refuse, which the tests check.
const mdbRouterPreventsMsg = "the current database router prevents this relation"

// Ported from Django: tests/multiple_database/tests.py::RelationAssignmentTests.test_foreign_key_relation
//
// allow_relation() is called with unsaved model instances.
//
// Go: a key field is a plain value, so the relation is made by the reverse
// manager of the person, where djangogo asks the routers. The person has a
// primary key but no row, and the manager refuses before any query.
func TestMultipleDatabaseRelationAssignmentForeignKey(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbNoRelationRouter{})
		person := &mdbPerson{ID: 1, Name: "Someone"}
		err := orm.RelatedSet[mdbPet](routing, person, "mdbpet_set").Create(context.Background(), &mdbPet{})
		assertErrorContains(t, err, mdbRouterPreventsMsg)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbPet](db)), int64(0))
	})
}

// Ported from Django: tests/multiple_database/tests.py::RelationAssignmentTests.test_reverse_one_to_one_relation
//
// allow_relation() is called with unsaved model instances.
//
// Go: the profile is linked by the reverse manager of the user. Its error
// names the user, where Django's names the profile.
func TestMultipleDatabaseRelationAssignmentReverseOneToOne(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		routing := mdbRouting(t, db, other, mdbNoRelationRouter{})
		user := &mdbUser{ID: 1, Username: "Someone"}
		err := orm.RelatedSet[mdbUserProfile](routing, user, "mdbuserprofile").AddSave(context.Background(), &mdbUserProfile{})
		assertErrorContains(t, err, mdbRouterPreventsMsg)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[mdbUserProfile](db)), int64(0))
	})
}

// No Django test exists: a many-to-many manager asks the routers with the
// added object first and refuses the relation, naming the object and the
// databases, before it writes a link.
func TestMultipleDatabaseRelationAssignmentM2M(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		book := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		marty := create(t, db, &mdbPerson{Name: "Marty Alchin"})
		routing := mdbRouting(t, db, other, mdbNoRelationRouter{})
		authors := orm.Many[mdbPerson](routing, book, "authors")
		msg := `Cannot add "<mdbPerson: Marty Alchin>": instance is on database "default", value is on database "default"`
		assertErrorContains(t, authors.Add(ctx, marty), msg)
		assertErrorContains(t, authors.Set(ctx, []*mdbPerson{marty}), msg)
		mdbAssertCounts(t, db, 1, 1, 0)
	})
}

// mdbRouterUsed is a question a router was asked: the model and the hints,
// Django's RouterUsed.
type mdbRouterUsed struct {
	model *orm.Model
	hints orm.Hints
}

// mdbWriteCheckRouter panics with the question at its first question about
// a write, Django's RouteForWriteTestCase.WriteCheckRouter.
type mdbWriteCheckRouter struct{}

func (mdbWriteCheckRouter) DBForWrite(m *orm.Model, hints orm.Hints) string {
	panic(mdbRouterUsed{model: m, hints: hints})
}

// mdbModel returns the model of T on db.
func mdbModel[T any](t *testing.T, db *orm.DB) *orm.Model {
	t.Helper()
	var zero T
	m, ok := db.Registry().ModelOf(zero)
	if !ok {
		t.Fatalf("no model for %T", zero)
	}
	return m
}

// mdbAuthorsThrough returns the through model of Book.authors.
func mdbAuthorsThrough(t *testing.T, db *orm.DB) *orm.Model {
	t.Helper()
	f, ok := mdbModel[mdbBook](t, db).ManyToManyField("authors")
	if !ok {
		t.Fatal("Book has no field authors")
	}
	return f.Rel.Through
}

// mdbAssertRouterUsed checks that used is a question about model with the
// hint "instance", instance, and no other hint.
func mdbAssertRouterUsed(t *testing.T, used mdbRouterUsed, model *orm.Model, instance any) {
	t.Helper()
	if used.model != model {
		t.Errorf("model = %s, want %s", used.model.Name(), model.Name())
	}
	if len(used.hints) != 1 || used.hints["instance"] != instance {
		t.Errorf("hints = %v, want {instance: %v}", used.hints, instance)
	}
}

// mdbAssertRouteForWrite runs op on a handle routed by mdbWriteCheckRouter
// and checks that the router was asked about a write of model with the hint
// "instance", instance, Django's override_router() and
// assertRaises(RouterUsed).
func mdbAssertRouteForWrite(t *testing.T, db, other *orm.DB, model *orm.Model, instance any, op func(ctx context.Context, routing *orm.DB)) {
	t.Helper()
	routing := mdbRouting(t, db, other, mdbWriteCheckRouter{})
	used, ok := func() (used mdbRouterUsed, ok bool) {
		defer func() { used, ok = recover().(mdbRouterUsed) }()
		op(context.Background(), routing)
		return used, ok
	}()
	if !ok {
		t.Fatal("the router was not asked about a write")
	}
	mdbAssertRouterUsed(t, used, model, instance)
}

// mdbProDjango creates the book of the RouteForWriteTestCase tests on db.
func mdbProDjango(t *testing.T, db *orm.DB) *mdbBook {
	t.Helper()
	return create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
}

// mdbAddAuthor adds auth to the authors of book on db.
func mdbAddAuthor(t *testing.T, db *orm.DB, book *mdbBook, auth *mdbPerson) {
	t.Helper()
	if err := orm.Many[mdbPerson](db, book, "authors").Add(context.Background(), auth); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_fk_delete
func TestMultipleDatabaseRouteForWriteFKDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		owner := create(t, db, &mdbPerson{Name: "Someone"})
		pet := create(t, db, &mdbPet{Name: "fido", Owner: fkOf(owner)})
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPerson](t, db), owner, func(ctx context.Context, routing *orm.DB) {
			o, err := pet.Owner.Fetch(ctx, routing)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = orm.Query[mdbPerson](routing).Filter("pk", o.ID).Delete(ctx, orm.WithOrigin(o))
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_fk_delete
func TestMultipleDatabaseRouteForWriteReverseFKDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		owner := create(t, db, &mdbPerson{Name: "Someone"})
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPet](t, db), owner, func(ctx context.Context, routing *orm.DB) {
			toDel := orm.RelatedSet[mdbPet](routing, owner, "mdbpet_set").QuerySet()
			_, _ = toDel.Delete(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_fk_get_or_create
func TestMultipleDatabaseRouteForWriteReverseFKGetOrCreate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		owner := create(t, db, &mdbPerson{Name: "Someone"})
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPet](t, db), owner, func(ctx context.Context, routing *orm.DB) {
			_, _, _ = orm.RelatedSet[mdbPet](routing, owner, "mdbpet_set").GetOrCreate(ctx, nil, "name", "fido")
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_fk_update
func TestMultipleDatabaseRouteForWriteReverseFKUpdate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		owner := create(t, db, &mdbPerson{Name: "Someone"})
		create(t, db, &mdbPet{Name: "fido", Owner: fkOf(owner)})
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPet](t, db), owner, func(ctx context.Context, routing *orm.DB) {
			_, _ = orm.RelatedSet[mdbPet](routing, owner, "mdbpet_set").QuerySet().Update(ctx, "name", "max")
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_add
func TestMultipleDatabaseRouteForWriteM2MAdd(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), book, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbPerson](routing, book, "authors").Add(ctx, auth)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_clear
func TestMultipleDatabaseRouteForWriteM2MClear(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), book, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbPerson](routing, book, "authors").Clear(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_delete
func TestMultipleDatabaseRouteForWriteM2MDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPerson](t, db), book, func(ctx context.Context, routing *orm.DB) {
			_, _ = orm.Many[mdbPerson](routing, book, "authors").QuerySet().Delete(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_get_or_create
func TestMultipleDatabaseRouteForWriteM2MGetOrCreate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbBook](t, db), book, func(ctx context.Context, routing *orm.DB) {
			_, _, _ = orm.Many[mdbPerson](routing, book, "authors").GetOrCreate(ctx, nil, "name", "Someone else")
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_remove
func TestMultipleDatabaseRouteForWriteM2MRemove(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), book, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbPerson](routing, book, "authors").Remove(ctx, auth)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_m2m_update
func TestMultipleDatabaseRouteForWriteM2MUpdate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPerson](t, db), book, func(ctx context.Context, routing *orm.DB) {
			_, _ = orm.Many[mdbPerson](routing, book, "authors").QuerySet().Update(ctx, "name", "Different")
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_add
func TestMultipleDatabaseRouteForWriteReverseM2MAdd(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbBook](routing, auth, "mdbbook_set").Add(ctx, book)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_clear
func TestMultipleDatabaseRouteForWriteReverseM2MClear(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbBook](routing, auth, "mdbbook_set").Clear(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_delete
func TestMultipleDatabaseRouteForWriteReverseM2MDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbBook](t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_, _ = orm.Many[mdbBook](routing, auth, "mdbbook_set").QuerySet().Delete(ctx)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_get_or_create
func TestMultipleDatabaseRouteForWriteReverseM2MGetOrCreate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		mdbProDjango(t, db)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbPerson](t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_, _, _ = orm.Many[mdbBook](routing, auth, "mdbbook_set").GetOrCreate(ctx, nil,
				"title", "New Book", "published", orm.NewDate(2026, 12, 5))
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_remove
func TestMultipleDatabaseRouteForWriteReverseM2MRemove(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbAuthorsThrough(t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_ = orm.Many[mdbBook](routing, auth, "mdbbook_set").Remove(ctx, book)
		})
	})
}

// Ported from Django: tests/multiple_database/tests.py::RouteForWriteTestCase.test_reverse_m2m_update
func TestMultipleDatabaseRouteForWriteReverseM2MUpdate(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		auth := create(t, db, &mdbPerson{Name: "Someone"})
		book := mdbProDjango(t, db)
		mdbAddAuthor(t, db, book, auth)
		mdbAssertRouteForWrite(t, db, other, mdbModel[mdbBook](t, db), auth, func(ctx context.Context, routing *orm.DB) {
			_, _ = orm.Many[mdbBook](routing, auth, "mdbbook_set").QuerySet().Update(ctx, "title", "Different")
		})
	})
}

// mdbWriteToOtherRouter sends all writes to the database "other" (Django's
// WriteToOtherRouter).
type mdbWriteToOtherRouter struct{}

func (mdbWriteToOtherRouter) DBForWrite(*orm.Model, orm.Hints) string { return "other" }

// mdbDatabaseReceiver returns a handler that records the database of the
// signal in database (Django's DatabaseReceiver).
func mdbDatabaseReceiver[T any](database *string) func(context.Context, *T) error {
	return func(ctx context.Context, _ *T) error {
		*database = orm.Using(ctx)
		return nil
	}
}

// Ported from Django: tests/multiple_database/tests.py::SignalTests.test_database_arg_save_and_delete
//
// The pre/post_save signal contains the correct database.
func TestMultipleDatabaseSignalDatabaseArgSaveAndDelete(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Make some signal receivers
		var preSave, postSave, preDelete, postDelete string
		defer orm.OnPreSave(mdbDatabaseReceiver[mdbPerson](&preSave))()
		defer orm.OnPostSave(mdbDatabaseReceiver[mdbPerson](&postSave))()
		defer orm.OnPreDelete(mdbDatabaseReceiver[mdbPerson](&preDelete))()
		defer orm.OnPostDelete(mdbDatabaseReceiver[mdbPerson](&postDelete))()
		p := create(t, db, &mdbPerson{Name: "Darth Vader"})
		// Save and test receivers got calls
		if err := orm.Query[mdbPerson](db).Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, preSave, orm.DefaultAlias)
		djangotest.AssertEqual(t, postSave, orm.DefaultAlias)
		// Delete, and test
		if _, err := orm.Query[mdbPerson](db).Filter("pk", p.ID).Delete(ctx, orm.WithOrigin(p)); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, preDelete, orm.DefaultAlias)
		djangotest.AssertEqual(t, postDelete, orm.DefaultAlias)
		// Save again to a different database
		if err := orm.Query[mdbPerson](other).Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, preSave, "other")
		djangotest.AssertEqual(t, postSave, "other")
		// Delete, and test
		if _, err := orm.Query[mdbPerson](other).Filter("pk", p.ID).Delete(ctx, orm.WithOrigin(p)); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, preDelete, "other")
		djangotest.AssertEqual(t, postDelete, "other")
	})
}

// Ported from Django: tests/multiple_database/tests.py::SignalTests.test_database_arg_m2m
//
// The m2m_changed signal has a correct database arg.
func TestMultipleDatabaseSignalDatabaseArgM2M(t *testing.T) {
	mdbEachDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		// Make a receiver
		var database, event string
		defer orm.OnM2MChanged[mdbBook]("authors", func(ctx context.Context, ev orm.M2MChangedEvent) error {
			database, event = orm.Using(ctx), ev.Using
			return nil
		})()
		assertDatabase := func(want string) {
			t.Helper()
			djangotest.AssertEqual(t, database, want)
			djangotest.AssertEqual(t, event, want)
		}
		// Go: override_router is a handle that routes with
		// WriteToOtherRouter.
		routed := mdbRouting(t, db, other, mdbWriteToOtherRouter{})

		// Create the models that will be used for the tests
		b := create(t, db, &mdbBook{Title: "Pro Django", Published: orm.NewDate(2008, 12, 16)})
		p := create(t, db, &mdbPerson{Name: "Marty Alchin"})

		// Create a copy of the models on the 'other' database to prevent
		// integrity errors on backends that don't defer constraints checks
		create(t, other, &mdbBook{ID: b.ID, Title: b.Title, Published: b.Published})
		create(t, other, &mdbPerson{ID: p.ID, Name: p.Name})

		// Test addition
		if err := orm.Many[mdbPerson](db, b, "authors").Add(ctx, p); err != nil {
			t.Fatal(err)
		}
		assertDatabase(orm.DefaultAlias)
		if err := orm.Many[mdbPerson](routed, b, "authors").Add(ctx, p); err != nil {
			t.Fatal(err)
		}
		assertDatabase("other")

		// Test removal
		if err := orm.Many[mdbPerson](db, b, "authors").Remove(ctx, p); err != nil {
			t.Fatal(err)
		}
		assertDatabase(orm.DefaultAlias)
		if err := orm.Many[mdbPerson](routed, b, "authors").Remove(ctx, p); err != nil {
			t.Fatal(err)
		}
		assertDatabase("other")

		// Test addition in reverse
		if err := orm.Many[mdbBook](db, p, "mdbbook_set").Add(ctx, b); err != nil {
			t.Fatal(err)
		}
		assertDatabase(orm.DefaultAlias)
		if err := orm.Many[mdbBook](routed, p, "mdbbook_set").Add(ctx, b); err != nil {
			t.Fatal(err)
		}
		assertDatabase("other")

		// Test clearing
		if err := orm.Many[mdbPerson](db, b, "authors").Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertDatabase(orm.DefaultAlias)
		if err := orm.Many[mdbPerson](routed, b, "authors").Clear(ctx); err != nil {
			t.Fatal(err)
		}
		assertDatabase("other")
	})
}
