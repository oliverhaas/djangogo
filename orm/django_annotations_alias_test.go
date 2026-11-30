package orm_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// anAuthor is tests/annotations/models.py::Author.
type anAuthor struct {
	ID      int64
	Name    string `orm:"max_length=100"`
	Age     int64
	Friends orm.M2M[anAuthor] `orm:"blank"`
}

// anPublisher is tests/annotations/models.py::Publisher.
type anPublisher struct {
	ID        int64
	Name      string `orm:"max_length=255"`
	NumAwards int64
}

// anBook is tests/annotations/models.py::Book.
type anBook struct {
	orm.RelCache
	ID        int64
	Isbn      string `orm:"max_length=9"`
	Name      string `orm:"max_length=255"`
	Pages     int64
	Rating    float64
	Price     orm.Decimal         `orm:"max_digits=6;decimal_places=2"`
	Authors   orm.M2M[anAuthor]   `orm:"related_query_name=book"`
	Contact   orm.FK[anAuthor]    `orm:"on_delete=cascade;related_name=book_contact_set"`
	Publisher orm.FK[anPublisher] `orm:"on_delete=cascade;related_query_name=book"`
	Pubdate   orm.Date
}

// anStore is tests/annotations/models.py::Store.
type anStore struct {
	ID                 int64
	Name               string          `orm:"max_length=255"`
	Books              orm.M2M[anBook] `orm:"related_query_name=store"`
	OriginalOpening    time.Time
	FridayNightClosing orm.Time
	Area               *int64 `orm:"null;column=surface"`
}

// anModels returns the models of the annotations app that the ported tests
// use.
func anModels() []any {
	return []any{djangotest.App("annotations", &anAuthor{}, &anPublisher{}, &anBook{}, &anStore{})}
}

// anAliasFixture holds the rows of AliasTests.setUpTestData.
type anAliasFixture struct {
	a1, a2, a3, a4, a5 *anAuthor
	b1, b2, b3, b4     *anBook
}

// anAliasSetUp creates the rows of AliasTests.setUpTestData.
func anAliasSetUp(t *testing.T, db *orm.DB) anAliasFixture {
	t.Helper()
	ctx := context.Background()
	var f anAliasFixture
	author := func(name string, age int64) *anAuthor { return create(t, db, &anAuthor{Name: name, Age: age}) }
	f.a1 = author("Adrian Holovaty", 34)
	f.a2 = author("Jacob Kaplan-Moss", 35)
	f.a3 = author("James Bennett", 34)
	f.a4 = author("Peter Norvig", 57)
	f.a5 = author("Stuart Russell", 46)
	p1 := create(t, db, &anPublisher{Name: "Apress", NumAwards: 3})
	book := func(isbn string, pages int64, rating float64, price string, contact *anAuthor, pubdate orm.Date,
		name string,
	) *anBook {
		return create(t, db, &anBook{
			Isbn: isbn, Name: name, Pages: pages, Rating: rating, Price: orm.MustDecimal(price),
			Contact: fkOf(contact), Publisher: fkOf(p1), Pubdate: pubdate,
		})
	}
	f.b1 = book("159059725", 447, 4.5, "30.00", f.a1, orm.Date{Year: 2007, Month: 12, Day: 6},
		"The Definitive Guide to Django: Web Development Done Right")
	f.b2 = book("159059996", 300, 4.0, "29.69", f.a3, orm.Date{Year: 2008, Month: 6, Day: 23},
		"Practical Django Projects")
	f.b3 = book("013790395", 1132, 4.0, "82.80", f.a4, orm.Date{Year: 1995, Month: 1, Day: 15},
		"Artificial Intelligence: A Modern Approach")
	f.b4 = book("155860191", 946, 5.0, "75.00", f.a4, orm.Date{Year: 1991, Month: 10, Day: 15},
		"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp")
	add := func(b *anBook, authors ...*anAuthor) {
		t.Helper()
		if err := orm.Many[anAuthor](db, b, "authors").Add(ctx, authors...); err != nil {
			t.Fatalf("add authors: %v", err)
		}
	}
	add(f.b1, f.a1, f.a2)
	add(f.b2, f.a3)
	add(f.b3, f.a4, f.a5)
	add(f.b4, f.a4)
	create(t, db, &anStore{
		Name:               "Amazon.com",
		OriginalOpening:    time.Date(1994, 4, 23, 9, 17, 42, 0, time.UTC),
		FridayNightClosing: orm.Time{Hour: 23, Minute: 59, Second: 59},
	})
	create(t, db, &anStore{
		Name:               "Books.com",
		OriginalOpening:    time.Date(2001, 3, 15, 11, 23, 37, 0, time.UTC),
		FridayNightClosing: orm.Time{Hour: 23, Minute: 59, Second: 59},
	})
	return f
}

// anAnnotated runs the queryset and returns the rows with their annotations.
func anAnnotated[T any](t *testing.T, qs *orm.QuerySet[T]) []orm.Annotated[T] {
	t.Helper()
	rows, err := qs.AllAnnotated(context.Background())
	if err != nil {
		t.Fatalf("AllAnnotated: %v", err)
	}
	return rows
}

// anFirstHas reports whether the first row of the queryset carries the
// annotation name, the Go form of hasattr(qs.first(), name).
func anFirstHas[T any](t *testing.T, qs *orm.QuerySet[T], name string) bool {
	t.Helper()
	rows := anAnnotated(t, qs.Limit(1))
	if len(rows) == 0 {
		t.Fatalf("no first row")
	}
	_, ok := rows[0].Annotations[name]
	return ok
}

// anAssertEachAnnotation checks that each row of the queryset carries the
// annotation name with the value that want gives for its object.
func anAssertEachAnnotation[T any](t *testing.T, qs *orm.QuerySet[T], name string, want func(T) any) {
	t.Helper()
	rows := anAnnotated(t, qs)
	if len(rows) == 0 {
		t.Fatalf("no rows")
	}
	for _, r := range rows {
		if got, w := r.Annotations[name], want(r.Object); !equalValue(got, w) {
			t.Errorf("%s = %v (%T), want %v (%T)", name, got, got, w, w)
		}
	}
}

// anOne is the want function of anAssertEachAnnotation for Value(1).
func anOne[T any](T) any { return int64(1) }

// Ported from Django: tests/annotations/tests.py::AliasTests.test_basic_alias
func TestAnnotationsAliasBasicAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("is_book", orm.Value(1))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book"), false)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_basic_alias_annotation
func TestAnnotationsAliasBasicAliasAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("is_book_alias", orm.Value(1)).
			Annotate("is_book", orm.F("is_book_alias"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book_alias"), false)
		anAssertEachAnnotation(t, qs, "is_book", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_basic_alias_f_annotation
func TestAnnotationsAliasBasicAliasFAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("another_rating_alias", orm.F("rating")).
			Annotate("another_rating", orm.F("another_rating_alias"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "another_rating_alias"), false)
		anAssertEachAnnotation(t, qs, "another_rating", func(b anBook) any { return b.Rating })
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_basic_alias_f_transform_annotation
func TestAnnotationsAliasBasicAliasFTransformAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("pubdate_alias", orm.F("pubdate")).
			Annotate("pubdate_year", orm.F("pubdate_alias__year"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "pubdate_alias"), false)
		anAssertEachAnnotation(t, qs, "pubdate_year", func(b anBook) any { return int64(b.Pubdate.Year) })
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_after_annotation
func TestAnnotationsAliasAfterAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate("is_book", orm.Value(1)).
			Alias("is_book_alias", orm.F("is_book"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book"), true)
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book_alias"), false)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_overwrite_annotation_with_alias
func TestAnnotationsAliasOverwriteAnnotationWithAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate("is_book", orm.Value(1)).Alias("is_book", orm.F("is_book"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book"), false)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_overwrite_alias_with_annotation
func TestAnnotationsAliasOverwriteAliasWithAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("is_book", orm.Value(1)).Annotate("is_book", orm.F("is_book"))
		anAssertEachAnnotation(t, qs, "is_book", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_annotation_expression
func TestAnnotationsAliasAnnotationExpression(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("is_book_alias", orm.Value(1)).
			Annotate("is_book", orm.Coalesce("is_book_alias", orm.Value(0)))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book_alias"), false)
		anAssertEachAnnotation(t, qs, "is_book", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_default_alias_expression
func TestAnnotationsAliasDefaultAliasExpression(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		f := anAliasSetUp(t, db)
		qs := orm.Query[anAuthor](db).Alias(orm.Sum("book__pages")).Filter("book__pages__sum__gt", 2000)
		djangotest.AssertEqual(t, anFirstHas(t, qs, "book__pages__sum"), false)
		got := mustAll(t, qs)
		djangotest.AssertEqual(t, len(got), 1)
		djangotest.AssertEqual(t, got[0].ID, f.a4.ID)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_joined_alias_annotation
func TestAnnotationsAliasJoinedAliasAnnotation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).SelectRelated("publisher").
			Alias("num_awards_alias", orm.F("publisher__num_awards")).
			Annotate("num_awards", orm.F("num_awards_alias"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "num_awards_alias"), false)
		anAssertEachAnnotation(t, qs, "num_awards", func(b anBook) any {
			p, ok := b.Publisher.Object()
			if !ok {
				return "publisher not loaded"
			}
			return p.NumAwards
		})
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_annotate_with_aggregation
func TestAnnotationsAliasAnnotateWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias(
			"is_book_alias", orm.Value(1),
			"rating_count_alias", orm.Count("rating"),
		).Annotate(
			"is_book", orm.F("is_book_alias"),
			"rating_count", orm.F("rating_count_alias"),
		)
		djangotest.AssertEqual(t, anFirstHas(t, qs, "is_book_alias"), false)
		djangotest.AssertEqual(t, anFirstHas(t, qs, "rating_count_alias"), false)
		anAssertEachAnnotation(t, qs, "is_book", anOne[anBook])
		anAssertEachAnnotation(t, qs, "rating_count", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_filter_alias_with_f
func TestAnnotationsAliasFilterAliasWithF(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		f := anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("other_rating", orm.F("rating")).Filter("other_rating", 4.5)
		djangotest.AssertEqual(t, anFirstHas(t, qs, "other_rating"), false)
		got := mustAll(t, qs)
		djangotest.AssertEqual(t, len(got), 1)
		djangotest.AssertEqual(t, got[0].ID, f.b1.ID)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_filter_alias_with_double_f
func TestAnnotationsAliasFilterAliasWithDoubleF(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("other_rating", orm.F("rating")).
			Filter("other_rating", orm.F("rating"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "other_rating"), false)
		djangotest.AssertEqual(t, mustCount(t, qs), mustCount(t, orm.Query[anBook](db)))
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_filter_alias_agg_with_double_f
func TestAnnotationsAliasFilterAliasAggWithDoubleF(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("sum_rating", orm.Sum("rating")).
			Filter("sum_rating", orm.F("sum_rating"))
		djangotest.AssertEqual(t, anFirstHas(t, qs, "sum_rating"), false)
		djangotest.AssertEqual(t, mustCount(t, qs), mustCount(t, orm.Query[anBook](db)))
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_update_with_alias
func TestAnnotationsAliasUpdateWithAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		f := anAliasSetUp(t, db)
		ctx := context.Background()
		_, err := orm.Query[anBook](db).Alias("other_rating", orm.F("rating").Sub(1)).
			Update(ctx, "rating", orm.F("other_rating"))
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		b1 := mustGet(t, orm.Query[anBook](db), "pk", f.b1.ID)
		djangotest.AssertEqual(t, b1.Rating, 3.5)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_order_by_alias
func TestAnnotationsAliasOrderByAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anAuthor](db).Alias("other_age", orm.F("age")).OrderBy("other_age")
		djangotest.AssertEqual(t, anFirstHas(t, qs, "other_age"), false)
		authors := mustAll(t, qs)
		ages := make([]int64, 0, len(authors))
		for _, a := range authors {
			ages = append(ages, a.Age)
		}
		djangotest.AssertEqual(t, ages, []int64{34, 34, 35, 46, 57})
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_order_by_alias_aggregate
func TestAnnotationsAliasOrderByAliasAggregate(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		ctx := context.Background()
		qs := orm.Query[anAuthor](db).Values("age").Alias("age_count", orm.Count("age")).
			OrderBy("age_count", "age")
		first, err := qs.First(ctx)
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		_, ok := first["age_count"]
		djangotest.AssertEqual(t, ok, false)
		rows, err := qs.All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		ages := make([]any, 0, len(rows))
		for _, r := range rows {
			ages = append(ages, r["age"])
		}
		djangotest.AssertEqual(t, ages, []any{int64(35), int64(46), int64(57), int64(34)})
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_dates_alias
func TestAnnotationsAliasDatesAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		got, err := orm.Query[anBook](db).Alias("pubdate_alias", orm.F("pubdate")).
			Dates(context.Background(), "pubdate_alias", "month", "ASC")
		if err != nil {
			t.Fatalf("Dates: %v", err)
		}
		djangotest.AssertEqual(t, got, []orm.Date{
			{Year: 1991, Month: 10, Day: 1},
			{Year: 1995, Month: 1, Day: 1},
			{Year: 2007, Month: 12, Day: 1},
			{Year: 2008, Month: 6, Day: 1},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_datetimes_alias
func TestAnnotationsAliasDatetimesAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		got, err := orm.Query[anStore](db).Alias("original_opening_alias", orm.F("original_opening")).
			DateTimes(context.Background(), "original_opening_alias", "year", "ASC")
		if err != nil {
			t.Fatalf("DateTimes: %v", err)
		}
		want := []time.Time{day(1994, 1, 1), day(2001, 1, 1)}
		if len(got) != len(want) || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
			t.Errorf("DateTimes = %v, want %v", got, want)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_aggregate_alias
func TestAnnotationsAliasAggregateAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		_, err := orm.Query[anAuthor](db).Alias("other_age", orm.F("age")).
			Aggregate(context.Background(), "otherage_sum", orm.Sum("other_age"))
		assertFieldError(t, err, "cannot aggregate over the 'other_age' alias; use Annotate to promote it")
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_defer_only_alias
func TestAnnotationsAliasDeferOnlyAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("rating_alias", orm.F("rating").Sub(1))
		for name, op := range map[string]func(...string) *orm.QuerySet[anBook]{"defer": qs.Defer, "only": qs.Only} {
			t.Run(name, func(t *testing.T) {
				_, err := op("rating_alias").First(context.Background())
				assertFieldError(t, err, "has no field named 'rating_alias'")
			})
		}
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_distinct_on_alias
func TestAnnotationsAliasDistinctOnAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		qs := orm.Query[anBook](db).Alias("rating_alias", orm.F("rating").Sub(1))
		_, err := qs.Distinct("rating_alias").First(context.Background())
		assertFieldError(t, err, "cannot resolve keyword 'rating_alias' into field")
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_values_alias
func TestAnnotationsAliasValuesAlias(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		anAliasSetUp(t, db)
		ctx := context.Background()
		qs := orm.Query[anBook](db).Alias("rating_alias", orm.F("rating").Sub(1))
		const msg = "cannot select the 'rating_alias' alias; use Annotate to promote it"
		_, err := qs.Values("rating_alias").All(ctx)
		assertFieldError(t, err, msg)
		_, err = qs.ValuesList("rating_alias").All(ctx)
		assertFieldError(t, err, msg)
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_after_values
func TestAnnotationsAliasAfterValues(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		f := anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).ValuesList("pk").Alias("other_pk", orm.F("pk"))
		assertValuesList(t, qs.Filter("pk", f.b1.ID), [][]any{{f.b1.ID}})
	})
}

// anCraftedAliases are the aliases of the SQL injection tests of AliasTests:
// a quote and a comment, and each control character.
func anCraftedAliases() []string {
	crafted := []string{`injected_name" from "annotations_book"; --`}
	for c := range 32 {
		crafted = append(crafted, fmt.Sprintf("name%c", rune(c)))
	}
	for c := 0x7F; c < 0xA0; c++ {
		crafted = append(crafted, fmt.Sprintf("name%c", rune(c)))
	}
	return crafted
}

// anAliasInjectionMsg is the error of a crafted alias.
const anAliasInjectionMsg = "column aliases cannot contain whitespace characters, hashes, " +
	"control characters, quotation marks, semicolons, or SQL comments"

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_sql_injection
func TestAnnotationsAliasSQLInjection(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range anCraftedAliases() {
			_, err := orm.Query[anBook](db).Alias(name, orm.Value(1)).All(context.Background())
			assertErrorContains(t, err, anAliasInjectionMsg)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_filtered_relation_sql_injection
func TestAnnotationsAliasFilteredRelationSQLInjection(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range anCraftedAliases() {
			_, err := orm.Query[anBook](db).Alias(name, orm.FilteredRelation("authors")).All(context.Background())
			assertErrorContains(t, err, anAliasInjectionMsg)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::AliasTests.test_alias_filtered_relation_sql_injection_dollar_sign
//
// Django refuses the alias on PostgreSQL, where it writes table aliases
// unquoted. The ORM quotes every alias, so the query works on each database.
func TestAnnotationsAliasFilteredRelationSQLInjectionDollarSign(t *testing.T) {
	djangotest.EachDB(t, anModels(), func(t *testing.T, db *orm.DB) {
		f := anAliasSetUp(t, db)
		qs := orm.Query[anBook](db).Alias("crafted_alia$", orm.FilteredRelation("authors")).
			Values("name", "crafted_alia$")
		first, err := qs.First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if first["name"] != f.b1.Name {
			t.Errorf("name = %v, want %q", first["name"], f.b1.Name)
		}
	})
}
