package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/filtered_relation/models.py.

// frAuthor is tests/filtered_relation/models.py::Author.
type frAuthor struct {
	orm.RelCache
	ID            int64
	Name          string                           `orm:"max_length=50;unique"`
	FavoriteBooks orm.M2M[frBook]                  `orm:"related_name=preferred_by_authors;related_query_name=preferred_by_authors"`
	ContentType   orm.FK[contenttypes.ContentType] `orm:"null;on_delete=cascade"`
	ObjectID      *int64                           `orm:"null;type=positive_int"`
	ContentObject contenttypes.GenericForeignKey
}

// frEditor is tests/filtered_relation/models.py::Editor.
type frEditor struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// frBook is tests/filtered_relation/models.py::Book. The states are
// "available", "reserved" and "rented".
type frBook struct {
	orm.RelCache
	ID            int64
	Title         string           `orm:"max_length=255"`
	Author        orm.FK[frAuthor] `orm:"on_delete=cascade;related_name=books;related_query_name=book"`
	Editor        orm.FK[frEditor] `orm:"on_delete=cascade"`
	NumberEditor  int64            `orm:"default=-1"`
	EditorNumber  int64            `orm:"default=-2"`
	GenericAuthor contenttypes.GenericRelation[frAuthor]
	State         string `orm:"max_length=9;default=available"`
}

// frBorrower is tests/filtered_relation/models.py::Borrower.
type frBorrower struct {
	ID   int64
	Name string `orm:"max_length=50;unique"`
}

// frReservation is tests/filtered_relation/models.py::Reservation. The
// states are "new" and "stopped".
type frReservation struct {
	ID       int64
	Borrower orm.FK[frBorrower] `orm:"on_delete=cascade;related_name=reservations;related_query_name=reservation"`
	Book     orm.FK[frBook]     `orm:"on_delete=cascade;related_name=reservations;related_query_name=reservation"`
	State    string             `orm:"max_length=7;default=new"`
}

// frRentalSession is tests/filtered_relation/models.py::RentalSession. The
// states are "new" and "stopped".
type frRentalSession struct {
	ID       int64
	Borrower orm.FK[frBorrower] `orm:"on_delete=cascade;related_name=rental_sessions;related_query_name=rental_session"`
	Book     orm.FK[frBook]     `orm:"on_delete=cascade;related_name=rental_sessions;related_query_name=rental_session"`
	State    string             `orm:"max_length=7;default=new"`
}

// frSeller is tests/filtered_relation/models.py::Seller.
type frSeller struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// frCurrency is tests/filtered_relation/models.py::Currency.
type frCurrency struct {
	ID       int64
	Currency string `orm:"max_length=3"`
}

// frExchangeRate is tests/filtered_relation/models.py::ExchangeRate.
type frExchangeRate struct {
	ID           int64
	RateDate     orm.Date
	FromCurrency orm.FK[frCurrency] `orm:"on_delete=cascade;related_name=rates_from"`
	ToCurrency   orm.FK[frCurrency] `orm:"on_delete=cascade;related_name=rates_to"`
	Rate         orm.Decimal        `orm:"max_digits=6;decimal_places=4"`
}

// frBookDailySales is tests/filtered_relation/models.py::BookDailySales.
type frBookDailySales struct {
	ID       int64
	Book     orm.FK[frBook] `orm:"on_delete=cascade;related_name=daily_sales"`
	SaleDate orm.Date
	Currency orm.FK[frCurrency] `orm:"on_delete=cascade"`
	Seller   orm.FK[frSeller]   `orm:"on_delete=cascade"`
	Sales    orm.Decimal        `orm:"max_digits=10;decimal_places=2"`
}

// frModels returns the models of the filtered_relation tests.
func frModels() []any {
	return []any{contenttypes.App{}, djangotest.App("filtered_relation",
		&frAuthor{}, &frEditor{}, &frBook{}, &frBorrower{}, &frReservation{}, &frRentalSession{},
		&frSeller{}, &frCurrency{}, &frExchangeRate{}, &frBookDailySales{})}
}

// frFixture holds the rows of FilteredRelationTests.setUpTestData.
type frFixture struct {
	author1, author2           *frAuthor
	editorA, editorB           *frEditor
	book1, book2, book3, book4 *frBook
}

// frBookOf creates a book with the defaults of the Django model.
func frBookOf(t *testing.T, db *orm.DB, title string, author *frAuthor, editor *frEditor) *frBook {
	t.Helper()
	b := &frBook{Title: title, NumberEditor: -1, EditorNumber: -2, State: "available"}
	b.Author.SetPK(author.ID)
	b.Editor.SetPK(editor.ID)
	return create(t, db, b)
}

// frSetUp ports FilteredRelationTests.setUpTestData.
func frSetUp(t *testing.T, db *orm.DB) frFixture {
	t.Helper()
	ctx := context.Background()
	var f frFixture
	f.author1 = create(t, db, &frAuthor{Name: "Alice"})
	f.author2 = create(t, db, &frAuthor{Name: "Jane"})
	f.editorA = create(t, db, &frEditor{Name: "a"})
	f.editorB = create(t, db, &frEditor{Name: "b"})
	f.book1 = frBookOf(t, db, "Poem by Alice", f.author1, f.editorA)
	// book1.generic_author.set([author2])
	if err := contenttypes.SetObject(ctx, db, f.author2, "content_object", f.book1); err != nil {
		t.Fatalf("SetObject: %v", err)
	}
	if err := orm.Query[frAuthor](db).Save(ctx, f.author2); err != nil {
		t.Fatalf("save author2: %v", err)
	}
	f.book2 = frBookOf(t, db, "The book by Jane A", f.author2, f.editorB)
	f.book3 = frBookOf(t, db, "The book by Jane B", f.author2, f.editorB)
	f.book4 = frBookOf(t, db, "The book by Alice", f.author1, f.editorA)
	if err := orm.Many[frBook](db, f.author1, "favorite_books").Add(ctx, f.book2, f.book3); err != nil {
		t.Fatalf("add favorite books: %v", err)
	}
	return f
}

// frName is the name of an author.
func frName(a frAuthor) string { return a.Name }

// frTitle is the title of a book.
func frTitle(b frBook) string { return b.Title }

// frEach runs fn on each test database with the rows of setUpTestData.
func frEach(t *testing.T, fn func(t *testing.T, db *orm.DB, f frFixture)) {
	t.Helper()
	djangotest.EachDB(t, frModels(), func(t *testing.T, db *orm.DB) {
		fn(t, db, frSetUp(t, db))
	})
}

// frJoined returns the object that SelectRelated gave owner under the name of
// a filtered relation, Django's attribute of that name.
func frJoined[T any](t *testing.T, owner any, name string) *T {
	t.Helper()
	obj, ok := orm.PrefetchedOne[T](owner, name)
	if !ok || obj == nil {
		t.Fatalf("%s is not loaded", name)
	}
	return obj
}

// frLoaded returns the object of fk, which must be loaded.
func frLoaded[T any](t *testing.T, fk orm.FK[T]) *T {
	t.Helper()
	obj, ok := fk.Object()
	if !ok || obj == nil {
		t.Fatal("the object of the foreign key is not loaded")
	}
	return obj
}

// frBookAlice is FilteredRelation("book", condition=Q(book__title__iexact="poem by alice")).
func frBookAlice() orm.Expr {
	return orm.FilteredRelation("book", orm.Q("book__title__iexact", "poem by alice"))
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_related
func TestFilteredRelationSelectRelated(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_join", orm.FilteredRelation("book")).
			SelectRelated("book_join__editor").OrderBy("pk", "book_join__pk")
		var got [][4]int64
		djangotest.AssertNumQueries(t, db, 1, func() {
			for _, a := range mustAll(t, qs) {
				b := frJoined[frBook](t, &a, "book_join")
				got = append(got, [4]int64{a.ID, b.ID, frLoaded(t, b.Editor).ID, frLoaded(t, b.Author).ID})
			}
		})
		djangotest.AssertEqual(t, got, [][4]int64{
			{f.author1.ID, f.book1.ID, f.editorA.ID, f.author1.ID},
			{f.author1.ID, f.book4.ID, f.editorA.ID, f.author1.ID},
			{f.author2.ID, f.book2.ID, f.editorB.ID, f.author2.ID},
			{f.author2.ID, f.book3.ID, f.editorB.ID, f.author2.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_related_multiple
func TestFilteredRelationSelectRelatedMultiple(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frBook](db).Annotate(
			"author_join", orm.FilteredRelation("author"),
			"editor_join", orm.FilteredRelation("editor"),
		).SelectRelated("author_join", "editor_join").OrderBy("pk")
		books := mustAll(t, qs)
		got := make([][3]int64, 0, len(books))
		for _, b := range books {
			got = append(got, [3]int64{
				b.ID, frJoined[frAuthor](t, &b, "author_join").ID, frJoined[frEditor](t, &b, "editor_join").ID,
			})
		}
		djangotest.AssertEqual(t, got, [][3]int64{
			{f.book1.ID, f.author1.ID, f.editorA.ID},
			{f.book2.ID, f.author2.ID, f.editorB.ID},
			{f.book3.ID, f.author2.ID, f.editorB.ID},
			{f.book4.ID, f.author1.ID, f.editorA.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_related_with_empty_relation
func TestFilteredRelationSelectRelatedWithEmptyRelation(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_join", orm.FilteredRelation("book", orm.Q("pk", -1))).
			SelectRelated("book_join").OrderBy("pk")
		authors := mustAll(t, qs)
		djangotest.AssertEqual(t, frIDs(authors), []int64{f.author1.ID, f.author2.ID})
		// Django leaves the attribute unset; the cache holds nil.
		for _, a := range authors {
			b, ok := orm.PrefetchedOne[frBook](&a, "book_join")
			if !ok || b != nil {
				t.Errorf("book_join = %v, %v, want nil, true", b, ok)
			}
		}
	})
}

// frIDs returns the primary keys of authors.
func frIDs(authors []frAuthor) []int64 {
	ids := make([]int64, len(authors))
	for i, a := range authors {
		ids[i] = a.ID
	}
	return ids
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_related_foreign_key
func TestFilteredRelationSelectRelatedForeignKey(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frBook](db).Annotate("author_join", orm.FilteredRelation("author")).
			SelectRelated("author_join").OrderBy("pk")
		var got [][2]int64
		djangotest.AssertNumQueries(t, db, 1, func() {
			for _, b := range mustAll(t, qs) {
				got = append(got, [2]int64{b.ID, frJoined[frAuthor](t, &b, "author_join").ID})
			}
		})
		djangotest.AssertEqual(t, got, [][2]int64{
			{f.book1.ID, f.author1.ID},
			{f.book2.ID, f.author2.ID},
			{f.book3.ID, f.author2.ID},
			{f.book4.ID, f.author1.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_related_foreign_key_for_update_of
//
// Go: SQLite ignores SelectForUpdate, so the test runs on every dialect.
func TestFilteredRelationSelectRelatedForeignKeyForUpdateOf(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frBook](db).Annotate("author_join", orm.FilteredRelation("author")).
			SelectRelated("author_join").SelectForUpdate(orm.LockOf("self")).OrderBy("pk")
		var got [][2]int64
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var books []frBook
			var err error
			djangotest.AssertNumQueries(t, db, 1, func() {
				books, err = qs.All(ctx)
				for _, b := range books {
					got = append(got, [2]int64{b.ID, frJoined[frAuthor](t, &b, "author_join").ID})
				}
			})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got, [][2]int64{
			{f.book1.ID, f.author1.ID},
			{f.book2.ID, f.author2.ID},
			{f.book3.ID, f.author2.ID},
			{f.book4.ID, f.author1.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_without_join
func TestFilteredRelationWithoutJoin(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice())
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice", "Jane"}, frName, djangotest.Unordered())
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_join
func TestFilteredRelationWithJoin(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).Filter("book_alice__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_exclude
func TestFilteredRelationWithExclude(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).Exclude("book_alice__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Jane"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_join_and_complex_condition
func TestFilteredRelationWithJoinAndComplexCondition(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", orm.FilteredRelation("book",
			orm.Q("book__title__iexact", "poem by alice").Or(orm.Q("book__state", "rented")))).
			Filter("book_alice__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_internal_queryset_alias_mapping
func TestFilteredRelationInternalQuerysetAliasMapping(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).Filter("book_alice__isnull", false)
		capture := djangotest.CaptureQueries(db)
		mustAll(t, qs)
		capture.Stop()
		sql := capture.Queries()[0].SQL
		if !strings.Contains(sql, `INNER JOIN "filtered_relation_frbook" "book_alice" ON`) {
			t.Errorf("SQL = %s, want the filtered relation joined as book_alice", sql)
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_period_forbidden
func TestFilteredRelationPeriodForbidden(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book.alice", frBookAlice()).All(context.Background())
		assertErrorContains(t, err, "FilteredRelation doesn't support aliases with periods (got 'book.alice')")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_multiple
func TestFilteredRelationMultiple(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		vs := orm.Query[frAuthor](db).Annotate(
			"book_title_alice", orm.FilteredRelation("book", orm.Q("book__title__contains", "Alice")),
			"book_title_jane", orm.FilteredRelation("book", orm.Q("book__title__icontains", "Jane")),
		).Filter("name", "Jane").Values("book_title_alice__title", "book_title_jane__title").
			OrderBy("book_title_jane__title")
		assertValues(t, vs, []map[string]any{
			{"book_title_alice__title": nil, "book_title_jane__title": "The book by Jane A"},
			{"book_title_alice__title": nil, "book_title_jane__title": "The book by Jane B"},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_multiple_filter
func TestFilteredRelationWithMultipleFilter(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_editor_a", orm.FilteredRelation("book",
			orm.Q("book__title__icontains", "book", "book__editor_id", f.editorA.ID))).
			Filter("book_editor_a__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_multiple_times
func TestFilteredRelationMultipleTimes(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_title_alice", orm.FilteredRelation("book",
			orm.Q("book__title__icontains", "alice"))).
			Filter("book_title_alice__isnull", false).
			Filter("book_title_alice__isnull", false).
			Distinct()
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_exclude_relation_with_join
func TestFilteredRelationExcludeRelationWithJoin(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", orm.FilteredRelation("book",
			orm.Not(orm.Q("book__title__icontains", "alice")))).
			Filter("book_alice__isnull", false).
			Distinct()
		djangotest.AssertQuerySetEqual(t, qs, []string{"Jane"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_m2m
func TestFilteredRelationWithM2M(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("favorite_books_written_by_jane", orm.FilteredRelation(
			"favorite_books", orm.Q("favorite_books__in", []*frBook{f.book2}))).
			Filter("favorite_books_written_by_jane__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_m2m_deep
func TestFilteredRelationWithM2MDeep(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("favorite_books_written_by_jane", orm.FilteredRelation(
			"favorite_books", orm.Q("favorite_books__author", f.author2))).
			Filter("favorite_books_written_by_jane__title", "The book by Jane B")
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_m2m_multijoin
func TestFilteredRelationWithM2MMultijoin(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("favorite_books_written_by_jane", orm.FilteredRelation(
			"favorite_books", orm.Q("favorite_books__author", f.author2))).
			Filter("favorite_books_written_by_jane__editor__name", "b").
			Distinct()
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_values_list
func TestFilteredRelationValuesList(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		vl := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).
			Filter("book_alice__isnull", false).
			ValuesList("book_alice__title")
		assertFlat(t, vl, []any{"Poem by Alice"})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_values
func TestFilteredRelationValues(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		vs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).
			Filter("book_alice__isnull", false).
			Values()
		assertValues(t, vs, []map[string]any{
			{"id": f.author1.ID, "name": "Alice", "content_type_id": nil, "object_id": nil},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_extra
func TestFilteredRelationExtra(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).
			Filter("book_alice__isnull", false).
			Extra(orm.Extra{Where: []string{"1 = 1"}})
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_union
//
// The rows of a union have no order, so the port compares them unordered.
func TestFilteredRelationUnion(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs1, qs2 := frAliceAndJane(db)
		djangotest.AssertSequenceEqual(t, frIDs(mustAll(t, qs1.Union(qs2))), []int64{f.author1.ID, f.author2.ID},
			djangotest.Unordered())
	})
}

// frAliceAndJane returns the authors of the book "poem by alice" and of the
// book "the book by jane a", each through a FilteredRelation.
func frAliceAndJane(db *orm.DB) (alice, jane *orm.QuerySet[frAuthor]) {
	alice = orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).Filter("book_alice__isnull", false)
	jane = orm.Query[frAuthor](db).
		Annotate("book_jane", orm.FilteredRelation("book", orm.Q("book__title__iexact", "the book by jane a"))).
		Filter("book_jane__isnull", false)
	return alice, jane
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_intersection
func TestFilteredRelationIntersection(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs1, qs2 := frAliceAndJane(db)
		djangotest.AssertSequenceEqual(t, frIDs(mustAll(t, qs1.Intersection(qs2))), []int64{})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_difference
func TestFilteredRelationDifference(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs1, qs2 := frAliceAndJane(db)
		djangotest.AssertSequenceEqual(t, frIDs(mustAll(t, qs1.Difference(qs2))), []int64{f.author1.ID})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_select_for_update
func TestFilteredRelationSelectForUpdate(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			qs := orm.Query[frAuthor](db).Annotate("book_jane", orm.FilteredRelation("book",
				orm.Q("book__title__iexact", "the book by jane a"))).
				Filter("book_jane__isnull", false).
				SelectForUpdate()
			rows, err := qs.All(ctx)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, len(rows), 1)
			djangotest.AssertEqual(t, rows[0].Name, "Jane")
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_defer
func TestFilteredRelationDefer(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		ctx := context.Background()
		qs := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).
			Filter("book_alice__isnull", false).SelectRelated("book_alice").Defer("book_alice__title")
		// One query for the list and one query for the deferred title.
		var titles []string
		djangotest.AssertNumQueries(t, db, 2, func() {
			for _, a := range mustAll(t, qs) {
				b := frJoined[frBook](t, &a, "book_alice")
				djangotest.AssertEqual(t, orm.DeferredFields(b), []string{"title"})
				if err := orm.Query[frBook](db).RefreshFromDB(ctx, b, "title"); err != nil {
					t.Fatalf("RefreshFromDB: %v", err)
				}
				titles = append(titles, b.Title)
			}
		})
		djangotest.AssertEqual(t, titles, []string{"Poem by Alice"})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_only_not_supported
func TestFilteredRelationOnlyNotSupported(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).
			Filter("book_alice__isnull", false).SelectRelated("book_alice").Only("book_alice__state").
			All(context.Background())
		assertErrorContains(t, err, "only() is not supported with FilteredRelation")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_as_subquery
func TestFilteredRelationAsSubquery(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		inner := orm.Query[frAuthor](db).Annotate("book_alice", frBookAlice()).Filter("book_alice__isnull", false)
		qs := orm.Query[frAuthor](db).Filter("id__in", inner)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_nested_foreign_key
func TestFilteredRelationNestedForeignKey(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_editor_worked_with", orm.FilteredRelation(
			"book__editor", orm.Q("book__title__icontains", "book by"))).
			Filter("book_editor_worked_with__isnull", false).
			SelectRelated("book_editor_worked_with").
			OrderBy("pk", "book_editor_worked_with__pk")
		var got [][2]int64
		djangotest.AssertNumQueries(t, db, 1, func() {
			for _, a := range mustAll(t, qs) {
				got = append(got, [2]int64{a.ID, frJoined[frEditor](t, &a, "book_editor_worked_with").ID})
			}
		})
		djangotest.AssertEqual(t, got, [][2]int64{
			{f.author1.ID, f.editorA.ID},
			{f.author2.ID, f.editorB.ID},
			{f.author2.ID, f.editorB.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_nested_foreign_key_nested_field
func TestFilteredRelationNestedForeignKeyNestedField(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		vs := orm.Query[frAuthor](db).Annotate("book_editor_worked_with", orm.FilteredRelation(
			"book__editor", orm.Q("book__title__icontains", "book by"))).
			Filter("book_editor_worked_with__isnull", false).
			Values("name", "book_editor_worked_with__name").
			OrderBy("name", "book_editor_worked_with__name").
			Distinct()
		assertValues(t, vs, []map[string]any{
			{"name": "Alice", "book_editor_worked_with__name": "a"},
			{"name": "Jane", "book_editor_worked_with__name": "b"},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_nested_foreign_key_filtered_base_object
func TestFilteredRelationNestedForeignKeyFilteredBaseObject(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		vs := orm.Query[frAuthor](db).Annotate("alice_editors", orm.FilteredRelation(
			"book__editor", orm.Q("name", "Alice"))).
			Values("name", "alice_editors__pk").
			OrderBy("name", "alice_editors__name").
			Distinct()
		assertValues(t, vs, []map[string]any{
			{"name": "Alice", "alice_editors__pk": f.editorA.ID},
			{"name": "Jane", "alice_editors__pk": nil},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_nested_m2m_filtered
func TestFilteredRelationNestedM2MFiltered(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		vs := orm.Query[frBook](db).Annotate("favorite_book", orm.FilteredRelation(
			"author__favorite_books", orm.Q("author__favorite_books__title__icontains", "book by"))).
			Values("title", "favorite_book__pk").
			OrderBy("title", "favorite_book__title")
		assertValues(t, vs, []map[string]any{
			{"title": f.book1.Title, "favorite_book__pk": f.book2.ID},
			{"title": f.book1.Title, "favorite_book__pk": f.book3.ID},
			{"title": f.book4.Title, "favorite_book__pk": f.book2.ID},
			{"title": f.book4.Title, "favorite_book__pk": f.book3.ID},
			{"title": f.book2.Title, "favorite_book__pk": nil},
			{"title": f.book3.Title, "favorite_book__pk": nil},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_nested_chained_relations
func TestFilteredRelationNestedChainedRelations(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		vl := orm.Query[frAuthor](db).Annotate(
			"my_books", orm.FilteredRelation("book", orm.Q("book__title__icontains", "book by")),
			"preferred_by_authors", orm.FilteredRelation("my_books__preferred_by_authors",
				orm.Q("my_books__preferred_by_authors__name", "Alice")),
		).Annotate(
			"author", orm.F("name"),
			"book_title", orm.F("my_books__title"),
			"preferred_by_author_pk", orm.F("preferred_by_authors"),
		).OrderBy("author", "book_title", "preferred_by_author_pk").
			ValuesList("author", "book_title", "preferred_by_author_pk")
		assertValuesList(t, vl, [][]any{
			{"Alice", "The book by Alice", nil},
			{"Jane", "The book by Jane A", f.author1.ID},
			{"Jane", "The book by Jane B", f.author1.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_three_level_nested_chained_relations
func TestFilteredRelationThreeLevelNestedChainedRelations(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		borrower := create(t, db, &frBorrower{Name: "Jenny"})
		r := &frReservation{State: "stopped"}
		r.Borrower.SetPK(borrower.ID)
		r.Book.SetPK(f.book1.ID)
		create(t, db, r)
		qs := orm.Query[frAuthor](db).Annotate(
			"my_books", orm.FilteredRelation("book"),
			"my_reserved_books", orm.FilteredRelation("my_books__reservation",
				orm.Q("my_books__reservation__state", "stopped")),
			"my_readers", orm.FilteredRelation("my_reserved_books__borrower",
				orm.Q("my_reserved_books__borrower", borrower)),
		)
		assertFlat(t, qs.Filter("my_readers", borrower).ValuesList("name"), []any{"Alice"})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_reuse_same_filtered_relation
func TestFilteredRelationReuseSameFilteredRelation(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		borrower := create(t, db, &frBorrower{Name: "Jenny"})
		r := &frReservation{State: "stopped"}
		r.Borrower.SetPK(borrower.ID)
		r.Book.SetPK(f.book1.ID)
		create(t, db, r)
		condition := orm.Q("book__reservation__state", "stopped")
		myReservedBooks := orm.FilteredRelation("book__reservation", condition)
		first := mustAll(t, orm.Query[frAuthor](db).Annotate("my_reserved_books", myReservedBooks))
		djangotest.AssertEqual(t, condition.String(), orm.Q("book__reservation__state", "stopped").String())
		second := mustAll(t, orm.Query[frAuthor](db).Annotate("my_reserved_books", myReservedBooks))
		djangotest.AssertEqual(t, len(first), len(second))
		for i := range first {
			djangotest.AssertEqual(t, first[i].ID, second[i].ID)
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_deep_nested_foreign_key
func TestFilteredRelationDeepNestedForeignKey(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, f frFixture) {
		qs := orm.Query[frBook](db).Annotate("author_favorite_book_editor", orm.FilteredRelation(
			"author__favorite_books__editor", orm.Q("author__favorite_books__title__icontains", "Jane A"))).
			Filter("author_favorite_book_editor__isnull", false).
			SelectRelated("author_favorite_book_editor").
			OrderBy("pk", "author_favorite_book_editor__pk")
		var got [][2]int64
		djangotest.AssertNumQueries(t, db, 1, func() {
			for _, b := range mustAll(t, qs) {
				got = append(got, [2]int64{b.ID, frJoined[frEditor](t, &b, "author_favorite_book_editor").ID})
			}
		})
		djangotest.AssertEqual(t, got, [][2]int64{
			{f.book1.ID, f.editorB.ID},
			{f.book4.ID, f.editorB.ID},
		})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_relation_name_lookup
func TestFilteredRelationRelationNameLookup(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book_title", orm.FilteredRelation("book__title__icontains",
			orm.Q("book__title", "Poem by Alice"))).All(context.Background())
		assertErrorContains(t, err, "FilteredRelation's relation_name cannot contain lookups (got 'book__title__icontains')")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_condition_outside_relation_name
func TestFilteredRelationConditionOutsideRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book__editor",
			orm.Q("book__author__name__icontains", "book"))).All(context.Background())
		assertErrorContains(t, err, "FilteredRelation's condition doesn't support relations outside "+
			"the 'book__editor' (got 'book__author__name__icontains')")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_condition_with_exact_lookup_outside_relation_name
func TestFilteredRelationConditionWithExactLookupOutsideRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book__editor",
			orm.Q("book__author__name", "book"))).Filter("book_editor__isnull", true)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(4))
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_condition_with_func_and_lookup_outside_relation_name
func TestFilteredRelationConditionWithFuncAndLookupOutsideRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book__editor",
			orm.Q("book__title", orm.Concat(orm.Value("The book by "), orm.F("book__author__name"))))).
			Filter("book_editor__isnull", false)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_condition_deeper_relation_name
func TestFilteredRelationConditionDeeperRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book",
			orm.Q("book__editor__name__icontains", "b"))).All(context.Background())
		assertErrorContains(t, err, "FilteredRelation's condition doesn't support nested relations "+
			"deeper than the relation_name (got 'book__editor__name__icontains' for 'book')")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_condition_deeper_relation_name_implicit_exact
func TestFilteredRelationConditionDeeperRelationNameImplicitExact(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book",
			orm.Q("book__editor__name", "b"))).All(context.Background())
		assertErrorContains(t, err, "FilteredRelation's condition doesn't support nested relations "+
			"deeper than the relation_name (got 'book__editor__name' for 'book')")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_empty_relation_name_error
func TestFilteredRelationWithEmptyRelationNameError(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("x", orm.FilteredRelation("", orm.Q("blank", ""))).
			All(context.Background())
		assertErrorContains(t, err, "relation_name cannot be empty")
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_condition_as_expression_error
func TestFilteredRelationWithConditionAsExpressionError(t *testing.T) {
	t.Skip("FilteredRelation takes Cond values in Go, so an expression as the condition does not compile")
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_prefetch_related
func TestFilteredRelationWithPrefetchRelated(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_title_contains_b", orm.FilteredRelation("book",
			orm.Q("book__title__icontains", "b"))).Filter("book_title_contains_b__isnull", false)
		for _, lookup := range []string{"book_title_contains_b", "book_title_contains_b__editor"} {
			_, err := qs.PrefetchRelated(lookup).All(context.Background())
			assertErrorContains(t, err, "prefetch_related() is not supported with FilteredRelation")
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_with_generic_foreign_key
func TestFilteredRelationWithGenericForeignKey(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("generic_authored_book", orm.FilteredRelation("generic_author",
			orm.Q("generic_author__isnull", false))).Filter("generic_authored_book__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Poem by Alice"}, frTitle)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_eq
func TestFilteredRelationEq(t *testing.T) {
	t.Skip("compares with mock.ANY, which has no Go counterpart")
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression
func TestFilteredRelationConditionalExpression(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("the_book", orm.FilteredRelation("book", orm.Q(orm.Value(false)))).
			Filter("the_book__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_expression_outside_relation_name
func TestFilteredRelationExpressionOutsideRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book__editor", orm.Q(
			orm.Exact(orm.F("book__author__name"), "Alice"),
			orm.Value(true),
			"book__title__startswith", "Poem",
		))).Filter("book_editor__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_with_case
func TestFilteredRelationConditionalExpressionWithCase(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("alice_author", orm.FilteredRelation("author", orm.Q(
			orm.Case(orm.When{Cond: orm.Q("author__name", "Alice"), Then: orm.Value(true)}).Default(orm.Value(false)),
		))).Filter("alice_author__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Poem by Alice", "The book by Alice"}, frTitle,
			djangotest.Unordered())
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_outside_relation_name
//
// Go: a Cond is a boolean value as it is, so the second condition nests the
// Q in a Q where Django wraps it in an ExpressionWrapper.
func TestFilteredRelationConditionalExpressionOutsideRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		tests := []orm.Cond{
			orm.Q(orm.Case(orm.When{Cond: orm.Q("book__author__name", "Alice"), Then: orm.Value(true)}).
				Default(orm.Value(false))),
			orm.Q(orm.Q(orm.Value(true), orm.Exact(orm.F("book__author__name"), "Alice"))),
		}
		for _, condition := range tests {
			t.Run(condition.String(), func(t *testing.T) {
				qs := orm.Query[frAuthor](db).Annotate("book_editor", orm.FilteredRelation("book__editor", condition)).
					Filter("book_editor__isnull", true)
				// Go: Django's assertSequenceEqual reads the unordered
				// queryset as it is, which AssertQuerySetEqual refuses.
				rows := mustAll(t, qs)
				names := make([]string, len(rows))
				for i, a := range rows {
					names[i] = frName(a)
				}
				djangotest.AssertSequenceEqual(t, names, []string{"Jane", "Jane"})
			})
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_with_lookup
func TestFilteredRelationConditionalExpressionWithLookup(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		lookups := []orm.Cond{
			orm.Q("book__title__istartswith", "poem"),
			orm.Q(orm.IStartsWith(orm.F("book__title"), "poem")),
		}
		for _, condition := range lookups {
			t.Run(condition.String(), func(t *testing.T) {
				qs := orm.Query[frAuthor](db).Annotate("poem_book", orm.FilteredRelation("book", condition)).
					Filter("poem_book__isnull", false)
				djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
			})
		}
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_with_expressionwrapper
//
// Go: a Cond is a boolean value as it is, so the condition nests the Q in a
// Q where Django wraps it in an ExpressionWrapper.
func TestFilteredRelationConditionalExpressionWithExpressionWrapper(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("poem_book", orm.FilteredRelation("book",
			orm.Q(orm.Q(orm.Exact(orm.F("book__title"), "Poem by Alice"))))).Filter("poem_book__isnull", false)
		djangotest.AssertQuerySetEqual(t, qs, []string{"Alice"}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_with_multiple_fields
func TestFilteredRelationConditionalExpressionWithMultipleFields(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frAuthor](db).Annotate("my_books", orm.FilteredRelation("book__author",
			orm.Q(orm.Exact(orm.F("book__author__name"), orm.F("book__author__name"))))).
			Filter("my_books__isnull", true)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frName)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_rhs_contains_relation_name
func TestFilteredRelationConditionalExpressionRHSContainsRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("rel", orm.FilteredRelation("editor",
			orm.Q("id", orm.Value(1).Mul(orm.F("number_editor"))))).Filter("rel__isnull", true)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frTitle)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_rhs_startswith_relation_name
func TestFilteredRelationConditionalExpressionRHSStartswithRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("rel", orm.FilteredRelation("editor",
			orm.Q("id", orm.Value(1).Mul(orm.F("editor_number"))))).Filter("rel__isnull", true)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frTitle)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_lhs_startswith_relation_name
func TestFilteredRelationConditionalExpressionLHSStartswithRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("rel", orm.FilteredRelation("editor",
			orm.Q("editor_number__gt", 1))).Filter("rel__isnull", true)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frTitle)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_lhs_contains_relation_name
func TestFilteredRelationConditionalExpressionLHSContainsRelationName(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		qs := orm.Query[frBook](db).Annotate("rel", orm.FilteredRelation("editor",
			orm.Q("number_editor__gt", 1))).Filter("rel__isnull", true)
		djangotest.AssertQuerySetEqual(t, qs, []string{}, frTitle)
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationTests.test_conditional_expression_does_not_support_queryset
func TestFilteredRelationConditionalExpressionDoesNotSupportQueryset(t *testing.T) {
	frEach(t, func(t *testing.T, db *orm.DB, _ frFixture) {
		_, err := orm.Query[frAuthor](db).Annotate("poem_book", orm.FilteredRelation("book",
			orm.Q("book__in", orm.Query[frBook](db).Filter("title__istartswith", "a")))).
			Filter("poem_book__isnull", false).All(context.Background())
		assertErrorContains(t, err, "Passing a QuerySet within a FilteredRelation is not supported")
	})
}

// frAggFixture holds the rows of FilteredRelationAggregationTests.setUpTestData.
type frAggFixture struct {
	author1              *frAuthor
	editorA              *frEditor
	book1                *frBook
	borrower1, borrower2 *frBorrower
}

// frAggEach runs fn on each test database with the rows of
// FilteredRelationAggregationTests.setUpTestData.
func frAggEach(t *testing.T, fn func(t *testing.T, db *orm.DB, f frAggFixture)) {
	t.Helper()
	djangotest.EachDB(t, frModels(), func(t *testing.T, db *orm.DB) {
		var f frAggFixture
		f.author1 = create(t, db, &frAuthor{Name: "Alice"})
		f.editorA = create(t, db, &frEditor{Name: "a"})
		f.book1 = frBookOf(t, db, "Poem by Alice", f.author1, f.editorA)
		f.borrower1 = create(t, db, &frBorrower{Name: "Jenny"})
		f.borrower2 = create(t, db, &frBorrower{Name: "Kevin"})
		// Each borrower reserves, rents, and returns book1.
		for _, b := range []*frBorrower{f.borrower1, f.borrower2} {
			r := &frReservation{State: "stopped"}
			r.Borrower.SetPK(b.ID)
			r.Book.SetPK(f.book1.ID)
			create(t, db, r)
			s := &frRentalSession{State: "stopped"}
			s.Borrower.SetPK(b.ID)
			s.Book.SetPK(f.book1.ID)
			create(t, db, s)
		}
		fn(t, db, f)
	})
}

// frTotals returns the "total" values of rows.
func frTotals(t *testing.T, vs *orm.ValuesQuerySet) []any {
	t.Helper()
	rows, err := vs.All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	totals := make([]any, len(rows))
	for i, row := range rows {
		totals[i] = row["total"]
	}
	return totals
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationAggregationTests.test_aggregate
func TestFilteredRelationAggregationAggregate(t *testing.T) {
	frAggEach(t, func(t *testing.T, db *orm.DB, f frAggFixture) {
		qs := orm.Query[frBook](db).Annotate("is_reserved_or_rented_by", orm.Case(
			orm.When{Cond: orm.Q("reservation__state", "new"), Then: orm.F("reservation__borrower__pk")},
			orm.When{Cond: orm.Q("rental_session__state", "new"), Then: orm.F("rental_session__borrower__pk")},
		)).Filter(orm.Q("is_reserved_or_rented_by", f.borrower1.ID).Or(orm.Q("state", "available"))).Distinct()
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
		// If count is equal to 1, the same aggregation should return in the
		// same result but it returns 4.
		djangotest.AssertEqual(t, frTotals(t, qs.Annotate("total", orm.Count("pk")).Values("total")), []any{int64(4)})
		// With FilteredRelation, the result is as expected (1).
		qs = orm.Query[frBook](db).Annotate("active_reservations", orm.FilteredRelation("reservation",
			orm.Q("reservation__state", "new", "reservation__borrower", f.borrower1))).
			Annotate("active_rental_sessions", orm.FilteredRelation("rental_session",
				orm.Q("rental_session__state", "new", "rental_session__borrower", f.borrower1))).
			Filter(orm.Q("active_reservations__isnull", false).
				Or(orm.Q("active_rental_sessions__isnull", false)).
				Or(orm.Q("state", "available"))).
			Distinct()
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
		djangotest.AssertEqual(t, frTotals(t, qs.Annotate("total", orm.Count("pk")).Values("total")), []any{int64(1)})
	})
}

// frBookIDs returns the primary keys of the books of qs.
func frBookIDs(t *testing.T, qs *orm.QuerySet[frBook]) []int64 {
	t.Helper()
	books := mustAll(t, qs)
	ids := make([]int64, len(books))
	for i, b := range books {
		ids[i] = b.ID
	}
	return ids
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationAggregationTests.test_condition_spans_join
func TestFilteredRelationAggregationConditionSpansJoin(t *testing.T) {
	frAggEach(t, func(t *testing.T, db *orm.DB, f frAggFixture) {
		qs := orm.Query[frBook](db).Annotate("contains_editor_author", orm.FilteredRelation(
			"author", orm.Q("author__name__icontains", orm.F("editor__name")))).
			Filter("contains_editor_author__isnull", false)
		djangotest.AssertEqual(t, frBookIDs(t, qs), []int64{f.book1.ID})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationAggregationTests.test_condition_spans_join_chained
func TestFilteredRelationAggregationConditionSpansJoinChained(t *testing.T) {
	frAggEach(t, func(t *testing.T, db *orm.DB, f frAggFixture) {
		qs := orm.Query[frBook](db).Annotate(
			"contains_editor_author", orm.FilteredRelation(
				"author", orm.Q("author__name__icontains", orm.F("editor__name"))),
			"contains_editor_author_ref", orm.FilteredRelation(
				"author", orm.Q("author__name", orm.F("contains_editor_author__name"))),
		).Filter("contains_editor_author_ref__isnull", false)
		djangotest.AssertEqual(t, frBookIDs(t, qs), []int64{f.book1.ID})
	})
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationAggregationTests.test_condition_self_ref
func TestFilteredRelationAggregationConditionSelfRef(t *testing.T) {
	frAggEach(t, func(t *testing.T, db *orm.DB, f frAggFixture) {
		qs := orm.Query[frBook](db).Annotate("contains_author", orm.FilteredRelation(
			"author", orm.Q("title__icontains", orm.F("author__name")))).
			Filter("contains_author__isnull", false)
		djangotest.AssertEqual(t, frBookIDs(t, qs), []int64{f.book1.ID})
	})
}

// frAnalyticalFixture holds the books of
// FilteredRelationAnalyticalAggregationTests.setUpTestData.
type frAnalyticalFixture struct {
	book1, book2, book3 *frBook
	seller1             *frSeller
	usd                 *frCurrency
	salesDate2          orm.Date
}

// frAnalyticalSetUp creates the rows of
// FilteredRelationAnalyticalAggregationTests.setUpTestData.
func frAnalyticalSetUp(t *testing.T, db *orm.DB) frAnalyticalFixture {
	t.Helper()
	ctx := context.Background()
	var f frAnalyticalFixture
	author := create(t, db, &frAuthor{Name: "Author"})
	editor := create(t, db, &frEditor{Name: "Editor"})
	f.book1 = frBookOf(t, db, "Poem by Alice", author, editor)
	f.book2 = frBookOf(t, db, "The book by Jane A", author, editor)
	f.book3 = frBookOf(t, db, "The book by Jane B", author, editor)
	f.seller1 = create(t, db, &frSeller{Name: "Seller 1"})
	seller2 := create(t, db, &frSeller{Name: "Seller 2"})
	f.usd = create(t, db, &frCurrency{Currency: "USD"})
	eur := create(t, db, &frCurrency{Currency: "EUR"})
	salesDate1 := orm.NewDate(2020, 7, 6)
	f.salesDate2 = orm.NewDate(2020, 7, 7)
	rate := func(day orm.Date, from, to *frCurrency, r string) *frExchangeRate {
		x := &frExchangeRate{RateDate: day, Rate: orm.MustDecimal(r)}
		x.FromCurrency.SetPK(from.ID)
		x.ToCurrency.SetPK(to.ID)
		return x
	}
	if err := orm.Query[frExchangeRate](db).BulkCreate(ctx, []*frExchangeRate{
		rate(salesDate1, f.usd, eur, "0.40"),
		rate(salesDate1, eur, f.usd, "1.60"),
		rate(f.salesDate2, f.usd, eur, "0.50"),
		rate(f.salesDate2, eur, f.usd, "1.50"),
		rate(f.salesDate2, f.usd, f.usd, "1.00"),
	}); err != nil {
		t.Fatalf("BulkCreate rates: %v", err)
	}
	sale := func(book *frBook, day orm.Date, currency *frCurrency, sales string, seller *frSeller) *frBookDailySales {
		s := &frBookDailySales{SaleDate: day, Sales: orm.MustDecimal(sales)}
		s.Book.SetPK(book.ID)
		s.Currency.SetPK(currency.ID)
		s.Seller.SetPK(seller.ID)
		return s
	}
	if err := orm.Query[frBookDailySales](db).BulkCreate(ctx, []*frBookDailySales{
		sale(f.book1, salesDate1, f.usd, "100.00", f.seller1),
		sale(f.book2, salesDate1, eur, "200.00", f.seller1),
		sale(f.book1, f.salesDate2, f.usd, "50.00", seller2),
		sale(f.book2, f.salesDate2, eur, "100.00", seller2),
	}); err != nil {
		t.Fatalf("BulkCreate sales: %v", err)
	}
	return f
}

// Ported from Django: tests/filtered_relation/tests.py::FilteredRelationAnalyticalAggregationTests.test_aggregate
func TestFilteredRelationAnalyticalAggregationAggregate(t *testing.T) {
	djangotest.EachDB(t, frModels(), func(t *testing.T, db *orm.DB) {
		f := frAnalyticalSetUp(t, db)
		for _, condition := range []orm.Cond{
			orm.Q("daily_sales__sale_date__gte", f.salesDate2),
			orm.Not(orm.Q("daily_sales__seller", f.seller1)),
		} {
			t.Run(condition.String(), func(t *testing.T) {
				vs := orm.Query[frBook](db).Annotate(
					"recent_sales", orm.FilteredRelation("daily_sales", condition),
					"recent_sales_rates", orm.FilteredRelation("recent_sales__currency__rates_from", orm.Q(
						"recent_sales__currency__rates_from__rate_date", orm.F("recent_sales__sale_date"),
						"recent_sales__currency__rates_from__to_currency", f.usd,
					)),
				).
					// The product of two decimals is a decimal, so Sum needs
					// no output_field.
					Annotate("sales_sum", orm.Sum(orm.F("recent_sales__sales").Mul(orm.F("recent_sales_rates__rate")))).
					Values("title", "sales_sum").
					OrderBy(orm.F("sales_sum").Desc().NullsLast())
				rows, err := vs.All(context.Background())
				if err != nil {
					t.Fatalf("All: %v", err)
				}
				want := []struct {
					title string
					sum   string
				}{{f.book2.Title, "150"}, {f.book1.Title, "50"}, {f.book3.Title, ""}}
				if len(rows) != len(want) {
					t.Fatalf("rows = %v, want %d of them", rows, len(want))
				}
				for i, w := range want {
					djangotest.AssertEqual(t, rows[i]["title"], any(w.title))
					got, _ := rows[i]["sales_sum"].(orm.Decimal)
					switch {
					case w.sum == "" && rows[i]["sales_sum"] != nil:
						t.Errorf("%s: sales_sum = %v, want nil", w.title, rows[i]["sales_sum"])
					case w.sum != "" && !got.Equal(orm.MustDecimal(w.sum)):
						t.Errorf("%s: sales_sum = %v, want %s", w.title, rows[i]["sales_sum"], w.sum)
					}
				}
			})
		}
	})
}
