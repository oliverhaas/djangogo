package orm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// anDepartmentStore is tests/annotations/models.py::DepartmentStore.
type anDepartmentStore struct {
	anStore
	Chain string `orm:"max_length=255"`
}

// anEmployee is tests/annotations/models.py::Employee.
type anEmployee struct {
	orm.RelCache
	ID        int64
	FirstName string          `orm:"max_length=20"`
	Manager   bool            `orm:"default=false"`
	LastName  string          `orm:"max_length=20"`
	Store     orm.FK[anStore] `orm:"on_delete=cascade"`
	Age       int64
	Salary    orm.Decimal `orm:"max_digits=8;decimal_places=2"`
}

// anCompany is tests/annotations/models.py::Company.
type anCompany struct {
	ID          int64
	Name        string  `orm:"max_length=200"`
	Motto       *string `orm:"max_length=200;null;blank"`
	TickerName  *string `orm:"max_length=10;null;blank"`
	Description *string `orm:"max_length=200;null;blank"`
}

// anTicket is tests/annotations/models.py::Ticket.
type anTicket struct {
	ID       int64
	ActiveAt time.Time
	Duration time.Duration
}

// anJSONModel is tests/annotations/models.py::JsonModel.
type anJSONModel struct {
	ID   int64           `orm:"pk"`
	Data json.RawMessage `orm:"blank"`
}

// anAllModels returns every model of the annotations app.
func anAllModels() []any {
	return []any{djangotest.App("annotations",
		&anAuthor{}, &anPublisher{}, &anBook{}, &anStore{}, &anDepartmentStore{},
		&anEmployee{}, &anCompany{}, &anTicket{}, &anJSONModel{},
	)}
}

// anFixture holds the rows of NonAggregateAnnotationTestCase.setUpTestData.
type anFixture struct {
	a1, a2, a3, a4, a5, a6, a7, a8, a9 *anAuthor
	p1, p2, p3, p4, p5                 *anPublisher
	b1, b2, b3, b4, b5, b6             *anBook
	s1, s2, s3                         *anStore
}

// anSetUp creates the rows of NonAggregateAnnotationTestCase.setUpTestData.
func anSetUp(t *testing.T, db *orm.DB) anFixture {
	t.Helper()
	ctx := context.Background()
	var f anFixture
	author := func(name string, age int64) *anAuthor { return create(t, db, &anAuthor{Name: name, Age: age}) }
	f.a1 = author("Adrian Holovaty", 34)
	f.a2 = author("Jacob Kaplan-Moss", 35)
	f.a3 = author("Brad Dayley", 45)
	f.a4 = author("James Bennett", 29)
	f.a5 = author("Jeffrey Forcier", 37)
	f.a6 = author("Paul Bissex", 29)
	f.a7 = author("Wesley J. Chun", 25)
	f.a8 = author("Peter Norvig", 57)
	f.a9 = author("Stuart Russell", 46)
	friends := func(a *anAuthor, others ...*anAuthor) {
		t.Helper()
		if err := orm.Many[anAuthor](db, a, "friends").Add(ctx, others...); err != nil {
			t.Fatalf("add friends: %v", err)
		}
	}
	friends(f.a1, f.a2, f.a4)
	friends(f.a2, f.a1, f.a7)
	friends(f.a4, f.a1)
	friends(f.a5, f.a6, f.a7)
	friends(f.a6, f.a5, f.a7)
	friends(f.a7, f.a2, f.a5, f.a6)
	friends(f.a8, f.a9)
	friends(f.a9, f.a8)

	publisher := func(name string, awards int64) *anPublisher {
		return create(t, db, &anPublisher{Name: name, NumAwards: awards})
	}
	f.p1 = publisher("Apress", 3)
	f.p2 = publisher("Sams", 1)
	f.p3 = publisher("Prentice Hall", 7)
	f.p4 = publisher("Morgan Kaufmann", 9)
	f.p5 = publisher("Jonno's House of Books", 0)

	book := func(isbn, name string, pages int64, rating float64, price string, contact *anAuthor,
		pub *anPublisher, pubdate orm.Date,
	) *anBook {
		return create(t, db, &anBook{
			Isbn: isbn, Name: name, Pages: pages, Rating: rating, Price: orm.MustDecimal(price),
			Contact: fkOf(contact), Publisher: fkOf(pub), Pubdate: pubdate,
		})
	}
	f.b1 = book("159059725", "The Definitive Guide to Django: Web Development Done Right", 447, 4.5, "30.00",
		f.a1, f.p1, orm.Date{Year: 2007, Month: 12, Day: 6})
	f.b2 = book("067232959", "Sams Teach Yourself Django in 24 Hours", 528, 3.0, "23.09",
		f.a3, f.p2, orm.Date{Year: 2008, Month: 3, Day: 3})
	f.b3 = book("159059996", "Practical Django Projects", 300, 4.0, "29.69",
		f.a4, f.p1, orm.Date{Year: 2008, Month: 6, Day: 23})
	f.b4 = book("013235613", "Python Web Development with Django", 350, 4.0, "29.69",
		f.a5, f.p3, orm.Date{Year: 2008, Month: 11, Day: 3})
	f.b5 = book("013790395", "Artificial Intelligence: A Modern Approach", 1132, 4.0, "82.80",
		f.a8, f.p3, orm.Date{Year: 1995, Month: 1, Day: 15})
	f.b6 = book("155860191", "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
		946, 5.0, "75.00", f.a8, f.p4, orm.Date{Year: 1991, Month: 10, Day: 15})
	authors := func(b *anBook, as ...*anAuthor) {
		t.Helper()
		if err := orm.Many[anAuthor](db, b, "authors").Add(ctx, as...); err != nil {
			t.Fatalf("add authors: %v", err)
		}
	}
	authors(f.b1, f.a1, f.a2)
	authors(f.b2, f.a3)
	authors(f.b3, f.a4)
	authors(f.b4, f.a5, f.a6, f.a7)
	authors(f.b5, f.a8, f.a9)
	authors(f.b6, f.a8)

	store := func(name string, opening time.Time, closing orm.Time) *anStore {
		return create(t, db, &anStore{Name: name, OriginalOpening: opening, FridayNightClosing: closing})
	}
	f.s1 = store("Amazon.com", time.Date(1994, 4, 23, 9, 17, 42, 0, time.UTC),
		orm.Time{Hour: 23, Minute: 59, Second: 59})
	f.s2 = store("Books.com", time.Date(2001, 3, 15, 11, 23, 37, 0, time.UTC),
		orm.Time{Hour: 23, Minute: 59, Second: 59})
	f.s3 = store("Mamma and Pappa's Books", time.Date(1945, 4, 25, 16, 24, 14, 0, time.UTC),
		orm.Time{Hour: 21, Minute: 30})
	books := func(s *anStore, bs ...*anBook) {
		t.Helper()
		if err := orm.Many[anBook](db, s, "books").Add(ctx, bs...); err != nil {
			t.Fatalf("add books: %v", err)
		}
	}
	books(f.s1, f.b1, f.b2, f.b3, f.b4, f.b5, f.b6)
	books(f.s2, f.b1, f.b3, f.b5, f.b6)
	books(f.s3, f.b3, f.b4, f.b6)
	return f
}

// anCreateCompanies creates the companies of test_custom_functions.
func anCreateCompanies(t *testing.T, db *orm.DB) {
	t.Helper()
	create(t, db, &anCompany{Name: "Apple", TickerName: new("APPL"), Description: new("Beautiful Devices")})
	create(t, db, &anCompany{Name: "Django Software Foundation"})
	create(t, db, &anCompany{
		Name: "Google", Motto: new("Do No Evil"), TickerName: new("GOOG"), Description: new("Internet Company"),
	})
	create(t, db, &anCompany{Name: "Yahoo", Description: new("Internet Company")})
}

// anTagline is the tagline annotation of test_custom_functions.
func anTagline() orm.Expr {
	return orm.Func("COALESCE", "motto", "ticker_name", "description", orm.Value("No Tag"))
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_custom_functions
func TestAnnotationsCustomFunctions(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anCreateCompanies(t, db)
		qs := orm.Query[anCompany](db).Annotate("tagline", anTagline()).OrderBy("name")
		assertValuesList(t, qs.ValuesList("name", "tagline"), [][]any{
			{"Apple", "APPL"},
			{"Django Software Foundation", "No Tag"},
			{"Google", "Do No Evil"},
			{"Yahoo", "Internet Company"},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_custom_functions_can_ref_other_functions
//
// Go: Func("LOWER", ...) stands for the Func subclass Lower of the test.
func TestAnnotationsCustomFunctionsCanRefOtherFunctions(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anCreateCompanies(t, db)
		qs := orm.Query[anCompany](db).
			Annotate("tagline", anTagline()).
			Annotate("tagline_lower", orm.Func("LOWER", orm.F("tagline"))).
			OrderBy("name")
		assertValuesList(t, qs.ValuesList("name", "tagline_lower"), [][]any{
			{"Apple", "appl"},
			{"Django Software Foundation", "no tag"},
			{"Google", "do no evil"},
			{"Yahoo", "internet company"},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_raw_sql_with_inherited_field
func TestAnnotationsRawSQLWithInheritedField(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		create(t, db, &anDepartmentStore{
			anStore: anStore{
				Name:               "Angus & Robinson",
				OriginalOpening:    time.Date(2014, 3, 8, 0, 0, 0, 0, time.UTC),
				FridayNightClosing: orm.Time{Hour: 21},
				Area:               new(int64(123)),
			},
			Chain: "Westfield",
		})
		for _, tc := range []struct {
			sql  string
			want any
		}{
			{"name", "Angus & Robinson"},
			{"surface", int64(123)},
			{"case when name='Angus & Robinson' then chain else name end", "Westfield"},
		} {
			t.Run(tc.sql, func(t *testing.T) {
				got, err := orm.Query[anDepartmentStore](db).
					Annotate("annotation", orm.RawSQL(tc.sql)).
					ValuesList("annotation").Flat(context.Background())
				if err != nil {
					t.Fatalf("Flat: %v", err)
				}
				if len(got) != 1 || !equalValue(got[0], tc.want) {
					t.Errorf("got %v, want [%v]", got, tc.want)
				}
			})
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_set_returning_functions
//
// Go: Func(...).SetReturning().Output(orm.KindJSON) stands for the Func
// subclass JSONBPathQuery of the test.
func TestAnnotationsSetReturningFunctions(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		if db.Dialect().Name() != "postgres" {
			t.Skip("PostgreSQL tests")
		}
		testModel := create(t, db, &anJSONModel{ID: 1, Data: json.RawMessage(
			`{"key": [{"id": 1, "name": "test1"}, {"id": 2, "name": "test2"}]}`)})
		qs := orm.Query[anJSONModel](db).
			Annotate("table_element", orm.Func("jsonb_path_query", "data", orm.Value("$.key[*]")).
				SetReturning().Output(orm.KindJSON)).
			Filter("pk", testModel.ID)
		count, err := qs.Count(context.Background())
		if err != nil {
			t.Fatalf("Count: %v", err)
		}
		rows := anAnnotated(t, qs)
		djangotest.AssertEqual(t, count, int64(len(rows)))
		djangotest.AssertEqual(t, count, int64(2))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_basic_annotation
func TestAnnotationsBasicAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("is_book", orm.Value(1)), "is_book", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_basic_f_annotation
func TestAnnotationsBasicFAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("another_rating", orm.F("rating")),
			"another_rating", func(b anBook) any { return b.Rating })
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_joined_annotation
func TestAnnotationsJoinedAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anBook](db).SelectRelated("publisher").
			Annotate("num_awards", orm.F("publisher__num_awards"))
		anAssertEachAnnotation(t, qs, "num_awards", func(b anBook) any {
			p, ok := b.Publisher.Object()
			if !ok {
				return "publisher not loaded"
			}
			return p.NumAwards
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_joined_transformed_annotation
//
// Go: the year of each store's opening comes from the fixture, where Django
// loads employee.store.
func TestAnnotationsJoinedTransformedAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		employee := func(first, last string, age int64, store *anStore, salary string) *anEmployee {
			return &anEmployee{FirstName: first, LastName: last, Age: age, Store: fkOf(store), Salary: orm.MustDecimal(salary)}
		}
		if err := orm.Query[anEmployee](db).BulkCreate(context.Background(), []*anEmployee{
			employee("John", "Doe", 18, f.s1, "15000"),
			employee("Jane", "Jones", 30, f.s2, "30000"),
			employee("Jo", "Smith", 55, f.s3, "50000"),
		}); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		years := map[int64]int64{}
		for _, s := range []*anStore{f.s1, f.s2, f.s3} {
			years[s.ID] = int64(s.OriginalOpening.Year())
		}
		qs := orm.Query[anEmployee](db).Annotate("store_opened_year", orm.F("store__original_opening__year"))
		anAssertEachAnnotation(t, qs, "store_opened_year", func(e anEmployee) any { return years[e.Store.PK()] })
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_custom_transform_annotation
//
// Go: the transform stays registered until the query runs, since the ORM
// resolves the key then.
func TestAnnotationsCustomTransformAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		defer orm.RegisterTransform(orm.KindDecimal, "floor", orm.Floor)()
		books := orm.Query[anBook](db).Annotate("floor_price", orm.F("price__floor")).OrderBy("pk")
		got, err := books.ValuesList("pk", "floor_price").All(context.Background())
		if err != nil {
			t.Fatalf("ValuesList: %v", err)
		}
		want := map[int64]string{f.b1.ID: "30", f.b2.ID: "23", f.b3.ID: "29", f.b4.ID: "29", f.b5.ID: "82", f.b6.ID: "75"}
		djangotest.AssertEqual(t, len(got), len(want))
		for _, row := range got {
			pk, _ := row[0].(int64)
			d, ok := row[1].(orm.Decimal)
			if !ok || d.Cmp(orm.MustDecimal(want[pk])) != 0 {
				t.Errorf("floor_price of %d = %v (%T), want %s", pk, row[1], row[1], want[pk])
			}
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_chaining_transforms
func TestAnnotationsChainingTransforms(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &anCompany{Name: " Django Software Foundation  "})
		create(t, db, &anCompany{Name: "Yahoo"})
		defer orm.RegisterTransform(orm.KindChar, "trim", orm.Trim)()
		defer orm.RegisterTransform(orm.KindChar, "length", orm.Length)()
		for name, expr := range map[string]orm.Expr{
			"Length(name__trim)":    orm.Length("name__trim"),
			"F(name__trim__length)": orm.F("name__trim__length"),
		} {
			t.Run(name, func(t *testing.T) {
				assertValues(t, orm.Query[anCompany](db).Annotate("length", expr).OrderBy("name").Values("name", "length"),
					[]map[string]any{
						{"name": " Django Software Foundation  ", "length": int64(26)},
						{"name": "Yahoo", "length": int64(5)},
					})
			})
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_mixed_type_annotation_date_interval
func TestAnnotationsMixedTypeAnnotationDateInterval(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		active := time.Date(2015, 3, 20, 14, 0, 0, 0, time.UTC)
		duration := time.Hour
		expires := active.Add(duration)
		create(t, db, &anTicket{ActiveAt: active, Duration: duration})
		rows := anAnnotated(t, orm.Query[anTicket](db).Annotate("expires", orm.ExpressionWrapper(
			orm.F("active_at").Add(orm.F("duration")), orm.Field{Kind: orm.KindDateTime})).Limit(1))
		if len(rows) != 1 || !equalValue(rows[0].Annotations["expires"], expires) {
			t.Errorf("expires = %v, want %v", rows, expires)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_mixed_type_annotation_numbers
func TestAnnotationsMixedTypeAnnotationNumbers(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		test := anSetUp(t, db).b1
		rows := anAnnotated(t, orm.Query[anBook](db).Annotate("combined", orm.ExpressionWrapper(
			orm.F("pages").Add(orm.F("rating")), orm.Field{Kind: orm.KindInt})).Filter("isbn", test.Isbn))
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
		djangotest.AssertEqual(t, rows[0].Annotations["combined"], any(int64(float64(test.Pages)+test.Rating)))
	})
}

// anAssertSelected checks that the queryset holds every book, each with the
// annotation selected equal to want.
func anAssertSelected(t *testing.T, db *orm.DB, qs *orm.QuerySet[anBook], want bool) {
	t.Helper()
	rows := anAnnotated(t, qs)
	djangotest.AssertEqual(t, int64(len(rows)), mustCount(t, orm.Query[anBook](db)))
	for _, r := range rows {
		if r.Annotations["selected"] != want {
			t.Errorf("selected of %s = %v, want %v", r.Object.Isbn, r.Annotations["selected"], want)
		}
	}
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_empty_expression_annotation
func TestAnnotationsEmptyExpressionAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		boolean := orm.Field{Kind: orm.KindBool}
		anAssertSelected(t, db, orm.Query[anBook](db).Annotate("selected",
			orm.ExpressionWrapper(orm.Q("pk__in", []int64{}), boolean)), false)
		anAssertSelected(t, db, orm.Query[anBook](db).Annotate("selected",
			orm.ExpressionWrapper(orm.Q("pk__in", orm.Query[anBook](db).None()), boolean)), false)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_full_expression_annotation
func TestAnnotationsFullExpressionAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertSelected(t, db, orm.Query[anBook](db).Annotate("selected",
			orm.ExpressionWrapper(orm.Q("pk__in", []int64{}).Not(), orm.Field{Kind: orm.KindBool})), true)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_full_expression_wrapped_annotation
func TestAnnotationsFullExpressionWrappedAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertSelected(t, db, orm.Query[anBook](db).Annotate("selected",
			orm.Coalesce(orm.Q("pk__in", []int64{}).Not(), true)), true)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_full_expression_annotation_with_aggregation
func TestAnnotationsFullExpressionAnnotationWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anBook](db).Filter("isbn", "159059725").Annotate(
			"selected", orm.ExpressionWrapper(orm.Q("pk__in", []int64{}).Not(), orm.Field{Kind: orm.KindBool}),
			"rating_count", orm.Count("rating"),
		))
		counts := make([]any, len(rows))
		for i, r := range rows {
			counts[i] = r.Annotations["rating_count"]
		}
		djangotest.AssertEqual(t, counts, []any{int64(1)})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_aggregate_over_full_expression_annotation
func TestAnnotationsAggregateOverFullExpressionAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs, err := orm.Query[anBook](db).Annotate(
			"selected", orm.ExpressionWrapper(orm.Q("pk__in", []int64{}).Not(), orm.Field{Kind: orm.KindBool}),
		).Aggregate(context.Background(), "selected__sum", orm.Sum(orm.Cast("selected", orm.Field{Kind: orm.KindInt})))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		djangotest.AssertEqual(t, qs["selected__sum"], any(mustCount(t, orm.Query[anBook](db))))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_empty_queryset_annotation
func TestAnnotationsEmptyQuerysetAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anAuthor](db).
			Annotate("empty", orm.Subquery(orm.Query[anAuthor](db).Values("id").None())).OrderBy("pk").Limit(1))
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
		djangotest.AssertEqual(t, rows[0].Annotations["empty"], nil)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotate_with_aggregation
func TestAnnotationsAnnotateWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate("is_book", orm.Value(1), "rating_count", orm.Count("rating"))
		anAssertEachAnnotation(t, qs, "is_book", anOne[anBook])
		anAssertEachAnnotation(t, qs, "rating_count", anOne[anBook])
	})
}

// anFirstAnnotations returns the annotations of the first row of the
// queryset in primary key order.
func anFirstAnnotations[T any](t *testing.T, qs *orm.QuerySet[T]) map[string]any {
	t.Helper()
	rows := anAnnotated(t, qs.OrderBy("pk").Limit(1))
	if len(rows) == 0 {
		t.Fatalf("no first row")
	}
	return rows[0].Annotations
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_combined_expression_annotation_with_aggregation
func TestAnnotationsCombinedExpressionAnnotationWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		book := anFirstAnnotations(t, orm.Query[anBook](db).Annotate(
			"combined", orm.ExpressionWrapper(orm.Value(3).Mul(orm.Value(4)), orm.Field{Kind: orm.KindInt}),
			"rating_count", orm.Count("rating"),
		))
		djangotest.AssertEqual(t, book["combined"], any(int64(12)))
		djangotest.AssertEqual(t, book["rating_count"], any(int64(1)))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_combined_f_expression_annotation_with_aggregation
func TestAnnotationsCombinedFExpressionAnnotationWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		book := anFirstAnnotations(t, orm.Query[anBook](db).Filter("isbn", "159059725").Annotate(
			"combined", orm.ExpressionWrapper(orm.F("price").Mul(orm.F("pages")), orm.Field{Kind: orm.KindFloat}),
			"rating_count", orm.Count("rating"),
		))
		djangotest.AssertEqual(t, book["combined"], any(13410.0))
		djangotest.AssertEqual(t, book["rating_count"], any(int64(1)))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_q_expression_annotation_with_aggregation
func TestAnnotationsQExpressionAnnotationWithAggregation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		book := anFirstAnnotations(t, orm.Query[anBook](db).Filter("isbn", "159059725").Annotate(
			"isnull_pubdate", orm.ExpressionWrapper(orm.Q("pubdate__isnull", true), orm.Field{Kind: orm.KindBool}),
			"rating_count", orm.Count("rating"),
		))
		djangotest.AssertEqual(t, book["isnull_pubdate"], any(false))
		djangotest.AssertEqual(t, book["rating_count"], any(int64(1)))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_grouping_by_q_expression_annotation
func TestAnnotationsGroupingByQExpressionAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		authors := orm.Query[anAuthor](db).
			Annotate("under_40", orm.ExpressionWrapper(orm.Q("age__lt", 40), orm.Field{Kind: orm.KindBool})).
			Values("under_40").
			Annotate("count_id", orm.Count("id")).
			Values("under_40", "count_id").
			OrderBy("under_40")
		assertValues(t, authors, []map[string]any{
			{"under_40": false, "count_id": int64(3)},
			{"under_40": true, "count_id": int64(6)},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_aggregate_over_annotation
func TestAnnotationsAggregateOverAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		ctx := context.Background()
		agg, err := orm.Query[anAuthor](db).Annotate("other_age", orm.F("age")).
			Aggregate(ctx, "otherage_sum", orm.Sum("other_age"))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		otherAgg, err := orm.Query[anAuthor](db).Aggregate(ctx, "age_sum", orm.Sum("age"))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		djangotest.AssertEqual(t, agg["otherage_sum"], otherAgg["age_sum"])
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_distinct_on_with_annotation
func TestAnnotationsDistinctOnWithAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		if !doDistinctOn(db) {
			t.Skip("can_distinct_on_fields")
		}
		anSetUp(t, db)
		ctx := context.Background()
		store := create(t, db, &anStore{
			Name: "test store", OriginalOpening: time.Now(), FridayNightClosing: orm.Time{Hour: 21},
		})
		for _, name := range []string{
			"Theodore Roosevelt", "Eleanor Roosevelt", "Franklin Roosevelt", "Ned Stark", "Catelyn Stark",
		} {
			first, last, _ := strings.Cut(name, " ")
			create(t, db, &anEmployee{
				Store: fkOf(store), FirstName: first, LastName: last, Age: 30, Salary: orm.MustDecimal("2000"),
			})
		}
		people, err := orm.Query[anEmployee](db).Annotate("name_lower", orm.Lower("last_name")).
			Distinct("name_lower").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		lastNames := map[string]bool{}
		for _, p := range people {
			lastNames[p.LastName] = true
		}
		djangotest.AssertEqual(t, lastNames, map[string]bool{"Stark": true, "Roosevelt": true})
		djangotest.AssertEqual(t, len(people), 2)

		people2, err := orm.Query[anEmployee](db).Annotate("test_alias", orm.F("store__name")).
			Distinct("test_alias").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertEqual(t, len(people2), 1)

		lengths, err := orm.Query[anEmployee](db).Annotate("name_len", orm.Length("first_name")).
			Distinct("name_len").ValuesList("name_len").Flat(ctx)
		if err != nil {
			t.Fatalf("Flat: %v", err)
		}
		djangotest.AssertSequenceEqual(t, lengths, []any{int64(3), int64(7), int64(8)}, djangotest.Unordered())
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_annotation
func TestAnnotationsFilterAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("is_book", orm.Value(1)).Filter("is_book", 1),
			"is_book", anOne[anBook])
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_annotation_with_f
//
// Go: as in Django, no book has a rating of 3.5, so the test checks that the
// query runs and that each row it returns has the rating.
func TestAnnotationsFilterAnnotationWithF(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		for _, r := range anAnnotated(t, orm.Query[anBook](db).Annotate("other_rating", orm.F("rating")).
			Filter("other_rating", 3.5)) {
			djangotest.AssertEqual(t, r.Annotations["other_rating"], any(3.5))
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_annotation_with_double_f
func TestAnnotationsFilterAnnotationWithDoubleF(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("other_rating", orm.F("rating")).
			Filter("other_rating", orm.F("rating")), "other_rating", func(b anBook) any { return b.Rating })
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_agg_with_double_f
func TestAnnotationsFilterAggWithDoubleF(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("sum_rating", orm.Sum("rating")).
			Filter("sum_rating", orm.F("sum_rating")), "sum_rating", func(b anBook) any { return b.Rating })
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_wrong_annotation
func TestAnnotationsFilterWrongAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[anBook](db).Annotate("sum_rating", orm.Sum("rating")).
			Filter("sum_rating", orm.F("nope")).All(context.Background())
		assertFieldError(t, err, "annot resolve keyword 'nope' into field.")
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_values_wrong_annotation
//
// Go: the error comes when the query runs.
func TestAnnotationsValuesWrongAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[anBook](db).Annotate("annotation", orm.Value(1)).
			ValuesList("annotation_typo").All(context.Background())
		assertFieldError(t, err, "annot resolve keyword 'annotation_typo' into field. Choices are: annotation, "+
			"authors, contact, contact_id, id, isbn, name, pages, price, pubdate, publisher, publisher_id, rating, store")
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_decimal_annotation
func TestAnnotationsDecimalAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		create(t, db, &anEmployee{
			FirstName: "Max", LastName: "Paine", Store: fkOf(f.s1), Age: 23, Salary: orm.MustDecimal("0.01"),
		})
		rows := anAnnotated(t, orm.Query[anEmployee](db).Annotate("new_salary", orm.F("salary").Div(10)))
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
		got, ok := rows[0].Annotations["new_salary"].(orm.Decimal)
		if !ok || got.Cmp(orm.MustDecimal("0.001")) != 0 {
			t.Errorf("new_salary = %v (%T), want 0.001", rows[0].Annotations["new_salary"], rows[0].Annotations["new_salary"])
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_filter_decimal_annotation
func TestAnnotationsFilterDecimalAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		got, err := orm.Query[anBook](db).Annotate("new_price", orm.F("price").Add(1)).
			Filter("new_price", orm.MustDecimal("31")).ValuesList("new_price").Flat(context.Background())
		if err != nil {
			t.Fatalf("Flat: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d rows, want 1", len(got))
		}
		if d, ok := got[0].(orm.Decimal); !ok || d.Cmp(orm.MustDecimal("31")) != 0 {
			t.Errorf("new_price = %v (%T), want 31", got[0], got[0])
		}
	})
}

// anAnnotation returns the annotation name of the book with primary key pk.
func anAnnotation(t *testing.T, qs *orm.QuerySet[anBook], pk int64, name string) any {
	t.Helper()
	rows := anAnnotated(t, qs.Filter("pk", pk))
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	return rows[0].Annotations[name]
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_combined_annotation_commutative
func TestAnnotationsCombinedAnnotationCommutative(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		books := orm.Query[anBook](db)
		book1 := anAnnotation(t, books.Annotate("adjusted_rating", orm.F("rating").Add(2)), f.b1.ID, "adjusted_rating")
		book2 := anAnnotation(t, books.Annotate("adjusted_rating", orm.Value(2).Add(orm.F("rating"))), f.b1.ID, "adjusted_rating")
		djangotest.AssertEqual(t, book1, book2)
		book1 = anAnnotation(t, books.Annotate("adjusted_rating", orm.F("rating").Add(nil)), f.b1.ID, "adjusted_rating")
		book2 = anAnnotation(t, books.Annotate("adjusted_rating", orm.Value(nil).Add(orm.F("rating"))), f.b1.ID, "adjusted_rating")
		djangotest.AssertEqual(t, book1, nil)
		djangotest.AssertEqual(t, book1, book2)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_update_with_annotation
func TestAnnotationsUpdateWithAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		ctx := context.Background()
		pre := mustGet(t, orm.Query[anBook](db), "pk", f.b2.ID)
		if _, err := orm.Query[anBook](db).Annotate("other_rating", orm.F("rating").Sub(1)).
			Update(ctx, "rating", orm.F("other_rating")); err != nil {
			t.Fatalf("Update: %v", err)
		}
		post := mustGet(t, orm.Query[anBook](db), "pk", f.b2.ID)
		djangotest.AssertEqual(t, pre.Rating-1, post.Rating)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_with_m2m
func TestAnnotationsAnnotationWithM2M(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anBook](db).Annotate("author_age", orm.F("authors__age")).
			Filter("pk", f.b1.ID).OrderBy("author_age"))
		if len(rows) < 2 {
			t.Fatalf("got %d rows, want 2", len(rows))
		}
		djangotest.AssertEqual(t, rows[0].Annotations["author_age"], any(int64(34)))
		djangotest.AssertEqual(t, rows[1].Annotations["author_age"], any(int64(35)))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_reverse_m2m
func TestAnnotationsAnnotationReverseM2M(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anBook](db).Annotate("store_name", orm.F("store__name")).
			Filter("name", "Practical Django Projects").OrderBy("store_name"))
		names := make([]any, len(rows))
		for i, r := range rows {
			names[i] = r.Annotations["store_name"]
		}
		djangotest.AssertEqual(t, names, []any{"Amazon.com", "Books.com", "Mamma and Pappa's Books"})
	})
}

// anValuesGet returns the one row of the values queryset that matches args,
// the Go form of Django's get() on values().
func anValuesGet(t *testing.T, vs *orm.ValuesQuerySet, args ...any) map[string]any {
	t.Helper()
	rows, err := vs.Filter(args...).All(context.Background())
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	return rows[0]
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_values_annotation
func TestAnnotationsValuesAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		// Annotate references a field in Values.
		qs := orm.Query[anBook](db).Values("rating").Annotate("other_rating", orm.F("rating").Sub(1))
		book := anValuesGet(t, qs, "pk", f.b1.ID)
		djangotest.AssertEqual(t, any(book["rating"].(float64)-1), book["other_rating"])
		// Filter refers to the annotated value.
		book = anValuesGet(t, qs, "other_rating", 4)
		djangotest.AssertEqual(t, book["other_rating"], any(4.0))
		// Annotate adds a field to an existing Values.
		book = anValuesGet(t, qs.Annotate("other_isbn", orm.F("isbn")), "other_rating", 4)
		djangotest.AssertEqual(t, book["other_rating"], any(4.0))
		djangotest.AssertEqual(t, book["other_isbn"], any("155860191"))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_values_fields_annotations_order
//
// Go: a map has no order, so the order of the columns shows in ValuesList
// with the same keys.
func TestAnnotationsValuesFieldsAnnotationsOrder(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate("other_rating", orm.F("rating").Sub(1))
		book := anValuesGet(t, qs.Values("other_rating", "rating"), "pk", f.b1.ID)
		djangotest.AssertEqual(t, book, map[string]any{"other_rating": f.b1.Rating - 1, "rating": f.b1.Rating})
		assertValuesList(t, qs.Filter("pk", f.b1.ID).ValuesList("other_rating", "rating"),
			[][]any{{f.b1.Rating - 1, f.b1.Rating}})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_values_with_pk_annotation
func TestAnnotationsValuesWithPKAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		publishers, err := orm.Query[anPublisher](db).Values("id", "book__rating").
			Annotate("total", orm.Sum("book__rating")).Filter("pk", f.p1.ID).All(context.Background())
		if err != nil {
			t.Fatalf("Values: %v", err)
		}
		if len(publishers) == 0 {
			t.Fatal("no rows")
		}
		for _, p := range publishers {
			djangotest.AssertEqual(t, p["book__rating"], p["total"])
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_defer_annotation
//
// Go: RefreshFromDB loads the deferred field, which Django loads on access.
func TestAnnotationsDeferAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		ctx := context.Background()
		qs := orm.Query[anBook](db).Defer("rating").Annotate("other_rating", orm.F("rating").Sub(1))
		djangotest.AssertNumQueries(t, db, 2, func() {
			rows := anAnnotated(t, qs.Filter("other_rating", 4))
			if len(rows) != 1 {
				t.Fatalf("got %d rows, want 1", len(rows))
			}
			book := &rows[0].Object
			if err := orm.Query[anBook](db).RefreshFromDB(ctx, book, "rating"); err != nil {
				t.Fatalf("RefreshFromDB: %v", err)
			}
			djangotest.AssertEqual(t, book.Rating, 5.0)
			djangotest.AssertEqual(t, rows[0].Annotations["other_rating"], any(4.0))
		})
		_, err := qs.Defer("other_rating").Filter("other_rating", 4).All(ctx)
		assertFieldError(t, err, "has no field named 'other_rating'")
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_mti_annotations
func TestAnnotationsMTIAnnotations(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		ctx := context.Background()
		d := create(t, db, &anDepartmentStore{
			anStore: anStore{
				Name:               "Angus & Robinson",
				OriginalOpening:    time.Date(2014, 3, 8, 0, 0, 0, 0, time.UTC),
				FridayNightClosing: orm.Time{Hour: 21},
			},
			Chain: "Westfield",
		})
		books, err := orm.Query[anBook](db).Filter("rating__gt", 4).All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		for i := range books {
			if err := orm.Many[anBook](db, d, "books").Add(ctx, &books[i]); err != nil {
				t.Fatalf("add books: %v", err)
			}
		}
		qs := orm.Query[anDepartmentStore](db).Annotate(
			"other_name", orm.F("name"),
			"other_chain", orm.F("chain"),
			"is_open", orm.Value(true),
			"book_isbn", orm.F("books__isbn"),
		).OrderBy("book_isbn").Filter("chain", "Westfield")
		rows := anAnnotated(t, qs)
		got := make([][]any, len(rows))
		for i, r := range rows {
			a := r.Annotations
			got[i] = []any{a["other_name"], a["other_chain"], a["is_open"], a["book_isbn"]}
		}
		djangotest.AssertEqual(t, got, [][]any{
			{"Angus & Robinson", "Westfield", true, "155860191"},
			{"Angus & Robinson", "Westfield", true, "159059725"},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_null_annotation
func TestAnnotationsNullAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		book := anFirstAnnotations(t, orm.Query[anBook](db).Annotate("no_value",
			orm.ExpressionWrapper(orm.Value(nil), orm.Field{Kind: orm.KindInt})))
		v, ok := book["no_value"]
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, v, nil)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_order_by_annotation
func TestAnnotationsOrderByAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anAuthor](db).Annotate("other_age", orm.F("age")).OrderBy("other_age"))
		ages := make([]any, len(rows))
		for i, r := range rows {
			ages[i] = r.Annotations["other_age"]
		}
		djangotest.AssertEqual(t, ages, []any{
			int64(25), int64(29), int64(29), int64(34), int64(35), int64(37), int64(45), int64(46), int64(57),
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_order_by_aggregate
func TestAnnotationsOrderByAggregate(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		authors := orm.Query[anAuthor](db).Values("age").Annotate("age_count", orm.Count("age")).
			OrderBy("age_count", "age")
		rows := [][2]int64{{25, 1}, {34, 1}, {35, 1}, {37, 1}, {45, 1}, {46, 1}, {57, 1}, {29, 2}}
		want := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			want = append(want, map[string]any{"age": r[0], "age_count": r[1]})
		}
		assertValues(t, authors, want)
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotate_exists
func TestAnnotationsAnnotateExists(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		ok, err := orm.Query[anAuthor](db).Annotate("c", orm.Count("id")).Filter("c__gt", 1).Exists(context.Background())
		if err != nil {
			t.Fatalf("Exists: %v", err)
		}
		djangotest.AssertEqual(t, ok, false)
	})
}

// anColumnOrderingRows creates the employees of the column ordering tests
// and returns the rows of qs as tuples, with the deferred fields loaded by
// RefreshFromDB.
func anColumnOrderingRows(t *testing.T, db *orm.DB, store *anStore, qs *orm.QuerySet[anEmployee]) [][]any {
	t.Helper()
	ctx := context.Background()
	create(t, db, &anEmployee{
		ID: 1, FirstName: "Max", Manager: true, LastName: "Paine", Store: fkOf(store), Age: 23,
		Salary: orm.MustDecimal("50000.00"),
	})
	create(t, db, &anEmployee{
		ID: 2, FirstName: "Buffy", Manager: false, LastName: "Summers", Store: fkOf(store), Age: 18,
		Salary: orm.MustDecimal("40000.00"),
	})
	rows := anAnnotated(t, qs.OrderBy("id"))
	out := make([][]any, len(rows))
	for i := range rows {
		e := &rows[i].Object
		if len(orm.DeferredFields(e)) > 0 {
			if err := orm.Query[anEmployee](db).RefreshFromDB(ctx, e, orm.DeferredFields(e)...); err != nil {
				t.Fatalf("RefreshFromDB: %v", err)
			}
		}
		s, ok := e.Store.Object()
		if !ok {
			t.Fatal("the store is not loaded")
		}
		a := rows[i].Annotations
		out[i] = []any{
			e.ID, e.FirstName, e.Manager, a["random_value"], e.LastName, e.Age,
			e.Salary.Quantize(2).FixedString(), s.Name, a["annotated_value"],
		}
	}
	return out
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_column_field_ordering
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
func TestAnnotationsColumnFieldOrdering(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		qs := orm.Query[anEmployee](db).Annotate("random_value", orm.RawSQL("42")).SelectRelated("store").
			Annotate("annotated_value", orm.Value(17))
		djangotest.AssertEqual(t, anColumnOrderingRows(t, db, f.s1, qs), [][]any{
			{int64(1), "Max", true, int64(42), "Paine", int64(23), "50000.00", f.s1.Name, int64(17)},
			{int64(2), "Buffy", false, int64(42), "Summers", int64(18), "40000.00", f.s1.Name, int64(17)},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_column_field_ordering_with_deferred
//
// Go: there is no extra(); RawSQL in Annotate selects the SQL.
func TestAnnotationsColumnFieldOrderingWithDeferred(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		qs := orm.Query[anEmployee](db).Annotate("random_value", orm.RawSQL("42")).SelectRelated("store").
			Annotate("annotated_value", orm.Value(17))
		// The deferred columns are respected.
		djangotest.AssertEqual(t, anColumnOrderingRows(t, db, f.s1, qs.Defer("age")), [][]any{
			{int64(1), "Max", true, int64(42), "Paine", int64(23), "50000.00", f.s1.Name, int64(17)},
			{int64(2), "Buffy", false, int64(42), "Summers", int64(18), "40000.00", f.s1.Name, int64(17)},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_boolean_value_annotation
func TestAnnotationsBooleanValueAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		books := anAnnotated(t, orm.Query[anBook](db).Annotate(
			"is_book", orm.Value(true),
			"is_pony", orm.Value(false),
			"is_none", orm.ExpressionWrapper(orm.Value(nil), orm.Field{Kind: orm.KindBool, Null: true}),
		))
		if len(books) == 0 {
			t.Fatal("no books")
		}
		for _, b := range books {
			djangotest.AssertEqual(t, b.Annotations["is_book"], any(true))
			djangotest.AssertEqual(t, b.Annotations["is_pony"], any(false))
			djangotest.AssertEqual(t, b.Annotations["is_none"], nil)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_in_f_grouped_by_annotation
func TestAnnotationsAnnotationInFGroupedByAnnotation(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		// Grouped by name: the sum of value times multiplier.
		qs := orm.Query[anPublisher](db).Annotate("multiplier", orm.Value(3)).
			Values("name").
			Annotate("multiplied_value_sum", orm.Sum(orm.F("multiplier").Mul(orm.F("num_awards")))).
			OrderBy()
		assertValues(t, qs.OrderBy("name"), []map[string]any{
			{"multiplied_value_sum": int64(9), "name": "Apress"},
			{"multiplied_value_sum": int64(0), "name": "Jonno's House of Books"},
			{"multiplied_value_sum": int64(27), "name": "Morgan Kaufmann"},
			{"multiplied_value_sum": int64(21), "name": "Prentice Hall"},
			{"multiplied_value_sum": int64(3), "name": "Sams"},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_arguments_must_be_expressions
//
// Go: Annotate takes names followed by an orm.Expr, and the query fails with
// an error where Django raises a TypeError.
func TestAnnotationsArgumentsMustBeExpressions(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := orm.Query[anBook](db).Annotate(orm.Field{Kind: orm.KindBool}).All(ctx)
		assertErrorContains(t, err, "annotations are names followed by an orm.Expr, got orm.Field")
		_, err = orm.Query[anBook](db).Annotate("is_book", true).All(ctx)
		assertErrorContains(t, err, `annotation "is_book" requires an orm.Expr, got bool`)
		_, err = orm.Query[anBook](db).Annotate(orm.Field{Kind: orm.KindBool}, orm.Value(false), "is_book", true).All(ctx)
		assertErrorContains(t, err, "annotations are names followed by an orm.Expr, got orm.Field")
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_complex_annotations_must_have_an_alias
func TestAnnotationsComplexAnnotationsMustHaveAnAlias(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		books := orm.Query[anBook](db)
		for name, annotation := range map[string]orm.Expr{
			"combined": orm.F("rating").Mul(orm.F("price")),
			"value":    orm.Value("title"),
			"case": orm.Case(orm.When{Cond: orm.Q("pages__gte", 400), Then: orm.Value("Long")}).
				Default(orm.Value("Short")),
			"subquery": orm.Subquery(books.Filter("publisher_id", orm.OuterRef("pk")).
				OrderBy("-pubdate").Values("name").Limit(1)),
			"exists": orm.Exists(books.Filter("publisher_id", orm.OuterRef("pk"))),
		} {
			t.Run(name, func(t *testing.T) {
				_, err := books.Annotate(annotation).All(context.Background())
				assertErrorContains(t, err, "complex annotations require an alias")
			})
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_chaining_annotation_filter_with_m2m
func TestAnnotationsChainingAnnotationFilterWithM2M(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anAuthor](db).Filter("name", "Adrian Holovaty", "friends__age", 35).
			Annotate("jacob_name", orm.F("friends__name")).
			Filter("friends__age", 29).
			Annotate("james_name", orm.F("friends__name")).
			Values("jacob_name", "james_name")
		assertValues(t, qs, []map[string]any{{"jacob_name": "Jacob Kaplan-Moss", "james_name": "James Bennett"}})
	})
}

// anAssertValuesUnordered runs a Values queryset and checks its rows in any
// order, Django's assertCountEqual.
func anAssertValuesUnordered(t *testing.T, vs *orm.ValuesQuerySet, want []map[string]any) {
	t.Helper()
	got, err := vs.All(context.Background())
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	key := func(rows []map[string]any) []string {
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = fmt.Sprintf("%#v", r)
		}
		slices.Sort(out)
		return out
	}
	djangotest.AssertEqual(t, key(got), key(want))
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_filter_with_subquery
func TestAnnotationsAnnotationFilterWithSubquery(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		longBooks := orm.Query[anBook](db).Filter("publisher", orm.OuterRef("pk"), "pages__gt", 400).
			Values("publisher").Annotate("count", orm.Count("pk")).Values("count").Limit(1)
		publisherBooks := orm.Query[anPublisher](db).Annotate("total_books", orm.Count("book")).
			Filter("total_books", orm.ExpressionWrapper(orm.Subquery(longBooks), orm.Field{Kind: orm.KindInt})).
			Values("name")
		anAssertValuesUnordered(t, publisherBooks, []map[string]any{{"name": "Sams"}, {"name": "Morgan Kaufmann"}})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_and_alias_filter_in_subquery
func TestAnnotationsAnnotationAndAliasFilterInSubquery(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		awarded := orm.Query[anPublisher](db).Filter("num_awards__gt", 4).
			Annotate("publisher_annotate", orm.Value(1)).Alias("publisher_alias", orm.Value(1))
		djangotest.AssertQuerySetEqual(t, orm.Query[anPublisher](db).Filter("pk__in", awarded),
			[]int64{f.p3.ID, f.p4.ID}, func(p anPublisher) int64 { return p.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_and_alias_filter_related_in_subquery
func TestAnnotationsAnnotationAndAliasFilterRelatedInSubquery(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		longBooks := orm.Query[anBook](db).Filter("pages__gt", 400).
			Annotate("book_annotate", orm.Value(1)).Alias("book_alias", orm.Value(1))
		anAssertValuesUnordered(t, orm.Query[anPublisher](db).Filter("book__in", longBooks).Values("name"),
			[]map[string]any{{"name": "Apress"}, {"name": "Sams"}, {"name": "Prentice Hall"}, {"name": "Morgan Kaufmann"}})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_exists_none_query
func TestAnnotationsAnnotationExistsNoneQuery(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		f := anSetUp(t, db)
		rows := anAnnotated(t, orm.Query[anAuthor](db).
			Annotate("exists", orm.Exists(orm.Query[anCompany](db).None())).Filter("pk", f.a1.ID))
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
		djangotest.AssertEqual(t, rows[0].Annotations["exists"], any(false))
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_exists_aggregate_values_chaining
//
// Go: a ValuesQuerySet has no ValuesList, so Values selects the one key. The
// field of the through model is named after the Go model, anbook.
func TestAnnotationsAnnotationExistsAggregateValuesChaining(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		book, _ := db.Registry().ModelOf(&anBook{})
		authors, _ := book.ManyToManyField("authors")
		qs := orm.Query[anBook](db).Values("publisher").Annotate(
			"has_authors", orm.Exists(orm.QueryModel(db, authors.Rel.Through).Filter("anbook", orm.OuterRef("pk"))),
			"max_pubdate", orm.Max("pubdate"),
		).Values("max_pubdate").OrderBy("max_pubdate")
		anAssertValuesUnordered(t, qs, []map[string]any{
			{"max_pubdate": orm.Date{Year: 1991, Month: 10, Day: 15}},
			{"max_pubdate": orm.Date{Year: 2008, Month: 3, Day: 3}},
			{"max_pubdate": orm.Date{Year: 2008, Month: 6, Day: 23}},
			{"max_pubdate": orm.Date{Year: 2008, Month: 11, Day: 3}},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_subquery_and_aggregate_values_chaining
func TestAnnotationsAnnotationSubqueryAndAggregateValuesChaining(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate("pub_year", orm.ExtractYear("pubdate")).
			Values("pub_year").
			Annotate(
				"top_rating", orm.Subquery(orm.Query[anBook](db).Filter("pubdate__year", orm.OuterRef("pub_year")).
					OrderBy("-rating").Values("rating").Limit(1)),
				"total_pages", orm.Sum("pages"),
			).
			Values("pub_year", "total_pages", "top_rating")
		anAssertValuesUnordered(t, qs, []map[string]any{
			{"pub_year": int64(1991), "top_rating": 5.0, "total_pages": int64(946)},
			{"pub_year": int64(1995), "top_rating": 4.0, "total_pages": int64(1132)},
			{"pub_year": int64(2007), "top_rating": 4.5, "total_pages": int64(447)},
			{"pub_year": int64(2008), "top_rating": 4.0, "total_pages": int64(1178)},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_subquery_outerref_transform
func TestAnnotationsAnnotationSubqueryOuterRefTransform(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anBook](db).Annotate(
			"top_rating_year", orm.Subquery(orm.Query[anBook](db).Filter("pubdate__year", orm.OuterRef("pubdate__year")).
				OrderBy("-rating").Values("rating").Limit(1)),
		).Values("pubdate__year", "top_rating_year")
		anAssertValuesUnordered(t, qs, []map[string]any{
			{"pubdate__year": int64(1991), "top_rating_year": 5.0},
			{"pubdate__year": int64(1995), "top_rating_year": 4.0},
			{"pubdate__year": int64(2007), "top_rating_year": 4.5},
			{"pubdate__year": int64(2008), "top_rating_year": 4.0},
			{"pubdate__year": int64(2008), "top_rating_year": 4.0},
			{"pubdate__year": int64(2008), "top_rating_year": 4.0},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_annotation_aggregate_with_m2o
func TestAnnotationsAnnotationAggregateWithM2O(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		qs := orm.Query[anAuthor](db).Filter("age__lt", 30).Annotate("max_pages", orm.Case(
			orm.When{Cond: orm.Q("book_contact_set__isnull", true), Then: orm.Value(0)},
		).Default(orm.Max(orm.F("book__pages")))).Values("name", "max_pages")
		anAssertValuesUnordered(t, qs, []map[string]any{
			{"name": "James Bennett", "max_pages": int64(300)},
			{"name": "Paul Bissex", "max_pages": int64(0)},
			{"name": "Wesley J. Chun", "max_pages": int64(0)},
		})
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_alias_sql_injection
func TestAnnotationsAnnotateAliasSQLInjection(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range anCraftedAliases() {
			_, err := orm.Query[anBook](db).Annotate(name, orm.Value(1)).All(context.Background())
			assertErrorContains(t, err, anAliasInjectionMsg)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_alias_filtered_relation_sql_injection
func TestAnnotationsAnnotateFilteredRelationSQLInjection(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		for _, name := range anCraftedAliases() {
			_, err := orm.Query[anBook](db).Annotate(name, orm.FilteredRelation("author")).All(context.Background())
			assertErrorContains(t, err, anAliasInjectionMsg)
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_alias_forbidden_chars
func TestAnnotationsAliasForbiddenChars(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		for _, name := range []string{
			`al"ias`, "a'lias", "ali`as", "alia s", "alias\t", "ali\nas", "alias--", "ali/*as", "alias*/", "alias;",
			// [] and # are used by MSSQL.
			"alias[", "alias]", "ali#as", "ali\x00as",
		} {
			t.Run(name, func(t *testing.T) {
				_, err := orm.Query[anBook](db).Annotate(name, orm.Value(1)).All(ctx)
				assertErrorContains(t, err, anAliasInjectionMsg)
				_, err = orm.Query[anBook](db).Annotate(name, orm.FilteredRelation("authors")).All(ctx)
				assertErrorContains(t, err, anAliasInjectionMsg)
			})
		}
	})
}

// Ported from Django: tests/annotations/tests.py::NonAggregateAnnotationTestCase.test_alias_containing_percent_sign_deprecation
//
// Go: Django deprecates a percent sign in an alias because its SQL is built
// with percent formatting. The ORM binds "?" placeholders and quotes every
// alias, so the alias works.
func TestAnnotationsAliasContainingPercentSign(t *testing.T) {
	djangotest.EachDB(t, anAllModels(), func(t *testing.T, db *orm.DB) {
		anSetUp(t, db)
		anAssertEachAnnotation(t, orm.Query[anBook](db).Annotate("alias%", orm.Value(1)), "alias%", anOne[anBook])
	})
}
