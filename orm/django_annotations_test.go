package orm_test

import (
	"context"
	"encoding/json"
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
