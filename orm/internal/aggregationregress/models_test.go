// Package aggregationregress_test ports Django's tests/aggregation_regress.
// It lives in its own package because the tests declare models with names
// that the orm tests use as well, and read their default table and query
// names.
//
// Go: the fields of Entries and Clues have the attribute names entry_id,
// entry, exclude, id and clue, Django's EntryID, Entry, Exclude, ID and Clue.
package aggregationregress_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Author is tests/aggregation_regress/models.py::Author.
//
// Go: it embeds orm.RelCache, where Only records the deferred fields.
type Author struct {
	orm.RelCache
	ID      int64
	Name    string          `orm:"max_length=100"`
	Age     int64           `orm:"type=int"`
	Friends orm.M2M[Author] `orm:"blank"`
}

// Publisher is tests/aggregation_regress/models.py::Publisher.
type Publisher struct {
	ID        int64
	Name      string `orm:"max_length=255"`
	NumAwards int64  `orm:"type=int"`
}

// ItemTag is tests/aggregation_regress/models.py::ItemTag.
type ItemTag struct {
	ID            int64
	Tag           string                           `orm:"max_length=100"`
	ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ObjectID      int64                            `orm:"type=positive_int"`
	ContentObject contenttypes.GenericForeignKey
}

// Book is tests/aggregation_regress/models.py::Book.
type Book struct {
	ID        int64
	Isbn      string `orm:"max_length=9"`
	Name      string `orm:"max_length=255"`
	Pages     int64  `orm:"type=int"`
	Rating    float64
	Price     orm.Decimal `orm:"max_digits=6;decimal_places=2"`
	Authors   orm.M2M[Author]
	Contact   orm.FK[Author]    `orm:"on_delete=cascade;related_name=book_contact_set"`
	Publisher orm.FK[Publisher] `orm:"on_delete=cascade"`
	Pubdate   orm.Date
	Tags      contenttypes.GenericRelation[ItemTag]
}

// Meta orders the books by name.
func (Book) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// Store is tests/aggregation_regress/models.py::Store.
type Store struct {
	ID                 int64
	Name               string `orm:"max_length=255"`
	Books              orm.M2M[Book]
	OriginalOpening    time.Time
	FridayNightClosing orm.Time
}

// Entries is tests/aggregation_regress/models.py::Entries.
type Entries struct {
	EntryID int64  `orm:"pk;column=Entry ID"`
	Entry   string `orm:"unique;max_length=50"`
	Exclude bool   `orm:"default=false"`
}

// Clues is tests/aggregation_regress/models.py::Clues.
type Clues struct {
	ID      int64
	EntryID orm.FK[Entries] `orm:"on_delete=cascade;verbose_name=Entry;column=Entry ID"`
	Clue    string          `orm:"max_length=150"`
}

// WithManualPK is tests/aggregation_regress/models.py::WithManualPK. The
// generic relation test needs two models with the same primary key value.
type WithManualPK struct {
	ID int64 `orm:"pk;type=int"`
}

// HardbackBook is tests/aggregation_regress/models.py::HardbackBook.
type HardbackBook struct {
	Book
	Weight float64
}

// Alfa is tests/aggregation_regress/models.py::Alfa, of ticket #21150.
type Alfa struct {
	ID   int64
	Name *string `orm:"max_length=10;null"`
}

// Bravo is tests/aggregation_regress/models.py::Bravo.
type Bravo struct {
	ID int64
}

// Charlie is tests/aggregation_regress/models.py::Charlie.
type Charlie struct {
	ID    int64
	Alfa  orm.FK[Alfa]  `orm:"null;on_delete=set_null"`
	Bravo orm.FK[Bravo] `orm:"null;on_delete=set_null"`
}

// SelfRefFK is tests/aggregation_regress/models.py::SelfRefFK.
type SelfRefFK struct {
	ID     int64
	Name   string            `orm:"max_length=50"`
	Parent orm.FK[SelfRefFK] `orm:"null;blank;on_delete=set_null;related_name=children"`
}

// AuthorProxy is tests/aggregation_regress/models.py::AuthorProxy.
type AuthorProxy struct {
	Author
}

// Meta makes the model a proxy of Author.
func (AuthorProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Recipe is tests/aggregation_regress/models.py::Recipe.
type Recipe struct {
	ID      int64
	Name    string               `orm:"max_length=20"`
	Author  orm.FK[AuthorProxy]  `orm:"on_delete=cascade"`
	Tasters orm.M2M[AuthorProxy] `orm:"related_name=recipes"`
}

// RecipeProxy is tests/aggregation_regress/models.py::RecipeProxy.
type RecipeProxy struct {
	Recipe
}

// Meta makes the model a proxy of Recipe.
func (RecipeProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// AuthorUnmanaged is tests/aggregation_regress/models.py::AuthorUnmanaged.
type AuthorUnmanaged struct {
	ID  int64
	Age int64 `orm:"type=int"`
}

// Meta names the table of Author and leaves the table alone.
func (AuthorUnmanaged) Meta() orm.Meta {
	return orm.Meta{Table: "aggregation_regress_author", Unmanaged: true}
}

// RecipeTasterUnmanaged is
// tests/aggregation_regress/models.py::RecipeTasterUnmanaged.
type RecipeTasterUnmanaged struct {
	ID     int64
	Recipe orm.FK[RecipeUnmanaged] `orm:"on_delete=cascade"`
	Author orm.FK[AuthorUnmanaged] `orm:"on_delete=cascade;column=authorproxy_id"`
}

// Meta names the join table of Recipe.Tasters and leaves the table alone.
func (RecipeTasterUnmanaged) Meta() orm.Meta {
	return orm.Meta{Table: "aggregation_regress_recipe_tasters", Unmanaged: true}
}

// RecipeUnmanaged is tests/aggregation_regress/models.py::RecipeUnmanaged.
type RecipeUnmanaged struct {
	ID      int64
	Author  orm.FK[AuthorUnmanaged]  `orm:"on_delete=cascade"`
	Tasters orm.M2M[AuthorUnmanaged] `orm:"through=RecipeTasterUnmanaged;related_name=+"`
}

// Meta names the table of Recipe and leaves the table alone.
func (RecipeUnmanaged) Meta() orm.Meta {
	return orm.Meta{Table: "aggregation_regress_recipe", Unmanaged: true}
}

// models returns the models of the aggregation_regress app.
func models() []any {
	return []any{contenttypes.App{}, djangotest.App("aggregation_regress",
		&Author{}, &Publisher{}, &ItemTag{}, &Book{}, &Store{}, &Entries{}, &Clues{},
		&WithManualPK{}, &HardbackBook{}, &Alfa{}, &Bravo{}, &Charlie{}, &SelfRefFK{},
		&AuthorProxy{}, &Recipe{}, &RecipeProxy{}, &AuthorUnmanaged{},
		&RecipeTasterUnmanaged{}, &RecipeUnmanaged{},
	)}
}

// create saves obj through the queryset of its model and returns it.
func create[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// fk returns a foreign key to the row of T with primary key pk.
func fk[T any](pk int64) orm.FK[T] {
	var f orm.FK[T]
	f.SetPK(pk)
	return f
}

// add adds targets to the many-to-many field name of owner.
func add[T any](t *testing.T, db *orm.DB, owner any, name string, targets ...*T) {
	t.Helper()
	if err := orm.Many[T](db, owner, name).Add(context.Background(), targets...); err != nil {
		t.Fatalf("add %s: %v", name, err)
	}
}

// fixture holds the rows of AggregationTests.setUpTestData.
type fixture struct {
	a1, a2, a3, a4, a5, a6, a7, a8, a9 *Author
	p1, p2, p3, p4, p5                 *Publisher
	b1, b2, b3, b4                     *Book
	b5, b6                             *HardbackBook
}

// setUp creates the rows of AggregationTests.setUpTestData.
func setUp(t *testing.T, db *orm.DB) fixture {
	t.Helper()
	var f fixture
	author := func(name string, age int64) *Author { return create(t, db, &Author{Name: name, Age: age}) }
	f.a1 = author("Adrian Holovaty", 34)
	f.a2 = author("Jacob Kaplan-Moss", 35)
	f.a3 = author("Brad Dayley", 45)
	f.a4 = author("James Bennett", 29)
	f.a5 = author("Jeffrey Forcier", 37)
	f.a6 = author("Paul Bissex", 29)
	f.a7 = author("Wesley J. Chun", 25)
	f.a8 = author("Peter Norvig", 57)
	f.a9 = author("Stuart Russell", 46)
	add(t, db, f.a1, "friends", f.a2, f.a4)
	add(t, db, f.a2, "friends", f.a1, f.a7)
	add(t, db, f.a4, "friends", f.a1)
	add(t, db, f.a5, "friends", f.a6, f.a7)
	add(t, db, f.a6, "friends", f.a5, f.a7)
	add(t, db, f.a7, "friends", f.a2, f.a5, f.a6)
	add(t, db, f.a8, "friends", f.a9)
	add(t, db, f.a9, "friends", f.a8)

	f.p1 = create(t, db, &Publisher{Name: "Apress", NumAwards: 3})
	f.p2 = create(t, db, &Publisher{Name: "Sams", NumAwards: 1})
	f.p3 = create(t, db, &Publisher{Name: "Prentice Hall", NumAwards: 7})
	f.p4 = create(t, db, &Publisher{Name: "Morgan Kaufmann", NumAwards: 9})
	f.p5 = create(t, db, &Publisher{Name: "Jonno's House of Books", NumAwards: 0})

	book := func(isbn, name string, pages int64, rating float64, price string, contact *Author, publisher *Publisher, pubdate orm.Date) Book {
		b := Book{Isbn: isbn, Name: name, Pages: pages, Rating: rating, Price: orm.MustDecimal(price), Pubdate: pubdate}
		b.Contact.SetPK(contact.ID)
		b.Publisher.SetPK(publisher.ID)
		return b
	}
	b1 := book("159059725", "The Definitive Guide to Django: Web Development Done Right", 447, 4.5, "30.00",
		f.a1, f.p1, orm.Date{Year: 2007, Month: 12, Day: 6})
	f.b1 = create(t, db, &b1)
	b2 := book("067232959", "Sams Teach Yourself Django in 24 Hours", 528, 3.0, "23.09",
		f.a3, f.p2, orm.Date{Year: 2008, Month: 3, Day: 3})
	f.b2 = create(t, db, &b2)
	b3 := book("159059996", "Practical Django Projects", 300, 4.0, "29.69",
		f.a4, f.p1, orm.Date{Year: 2008, Month: 6, Day: 23})
	f.b3 = create(t, db, &b3)
	b4 := book("013235613", "Python Web Development with Django", 350, 4.0, "29.69",
		f.a5, f.p3, orm.Date{Year: 2008, Month: 11, Day: 3})
	f.b4 = create(t, db, &b4)
	f.b5 = create(t, db, &HardbackBook{
		Book: book("013790395", "Artificial Intelligence: A Modern Approach", 1132, 4.0, "82.80",
			f.a8, f.p3, orm.Date{Year: 1995, Month: 1, Day: 15}),
		Weight: 4.5,
	})
	f.b6 = create(t, db, &HardbackBook{
		Book: book("155860191", "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 946, 5.0, "75.00",
			f.a8, f.p4, orm.Date{Year: 1991, Month: 10, Day: 15}),
		Weight: 3.7,
	})
	add(t, db, f.b1, "authors", f.a1, f.a2)
	add(t, db, f.b2, "authors", f.a3)
	add(t, db, f.b3, "authors", f.a4)
	add(t, db, f.b4, "authors", f.a5, f.a6, f.a7)
	add(t, db, &f.b5.Book, "authors", f.a8, f.a9)
	add(t, db, &f.b6.Book, "authors", f.a8)

	s1 := create(t, db, &Store{
		Name:            "Amazon.com",
		OriginalOpening: time.Date(1994, 4, 23, 9, 17, 42, 0, time.UTC), FridayNightClosing: orm.NewTime(23, 59, 59, 0),
	})
	s2 := create(t, db, &Store{
		Name:            "Books.com",
		OriginalOpening: time.Date(2001, 3, 15, 11, 23, 37, 0, time.UTC), FridayNightClosing: orm.NewTime(23, 59, 59, 0),
	})
	s3 := create(t, db, &Store{
		Name:            "Mamma and Pappa's Books",
		OriginalOpening: time.Date(1945, 4, 25, 16, 24, 14, 0, time.UTC), FridayNightClosing: orm.NewTime(21, 30, 0, 0),
	})
	add(t, db, s1, "books", f.b1, f.b2, f.b3, f.b4, &f.b5.Book, &f.b6.Book)
	add(t, db, s2, "books", f.b1, f.b3, &f.b5.Book, &f.b6.Book)
	add(t, db, s3, "books", f.b3, f.b4, &f.b6.Book)
	return f
}
