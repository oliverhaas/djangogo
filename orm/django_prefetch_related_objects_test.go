package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// proFixture holds the rows of PrefetchRelatedObjectsTests.setUpTestData:
// the books, authors and readers of prSetUp, and two houses with a room
// each, which is the main room of its house.
type proFixture struct {
	prFixture
	house1, house2 *prHouse
	room1, room2   *prRoom
}

// proSetUp creates the rows of PrefetchRelatedObjectsTests.setUpTestData.
func proSetUp(t *testing.T, db *orm.DB) proFixture {
	t.Helper()
	f := proFixture{prFixture: prSetUp(t, db)}
	f.house1 = create(t, db, &prHouse{Name: "b1", Address: "1"})
	f.house2 = create(t, db, &prHouse{Name: "b2", Address: "2"})
	f.room1 = create(t, db, &prRoom{Name: "a1", House: fkTo[prHouse](f.house1.ID), MainRoomOf: o2oTo[prHouse](f.house1.ID)})
	f.room2 = create(t, db, &prRoom{Name: "a2", House: fkTo[prHouse](f.house2.ID), MainRoomOf: o2oTo[prHouse](f.house2.ID)})
	return f
}

// proGetBook returns a fresh copy of book from the database.
func proGetBook(t *testing.T, db *orm.DB, book *prBook) prBook {
	t.Helper()
	b, err := orm.Query[prBook](db).Get(context.Background(), "id", book.ID)
	if err != nil {
		t.Fatalf("Get book: %v", err)
	}
	return b
}

// proPrefetch runs PrefetchRelatedObjects and returns its one query, which
// it asserts.
func proPrefetch(t *testing.T, db *orm.DB, instances any, lookups ...any) string {
	t.Helper()
	capture := djangotest.CaptureQueries(db)
	err := orm.PrefetchRelatedObjects(context.Background(), db, instances, lookups...)
	queries := capture.Queries()
	capture.Stop()
	if err != nil {
		t.Fatalf("PrefetchRelatedObjects: %v", err)
	}
	if len(queries) != 1 {
		t.Fatalf("queries = %d, want 1: %v", len(queries), queries)
	}
	return queries[0].SQL
}

// proAuthors returns the names of the authors of book from its cache, and
// asserts that reading them runs no query.
func proAuthors(t *testing.T, db *orm.DB, book *prBook) []string {
	t.Helper()
	var names []string
	djangotest.AssertNumQueries(t, db, 0, func() {
		authors, err := orm.Many[prAuthor](db, book, "authors").All(context.Background())
		if err != nil {
			t.Fatalf("authors.All: %v", err)
		}
		names = prAuthorNames(authors)
	})
	return names
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_unknown
func TestPrefetchRelatedObjectsUnknown(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		err := orm.PrefetchRelatedObjects(context.Background(), db, []*prBook{&book1}, "unknown_attribute")
		assertErrorContains(t, err, "'unknown_attribute' is an invalid parameter to prefetch_related()")
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_m2m_forward
func TestPrefetchRelatedObjectsM2MForward(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		proPrefetch(t, db, []*prBook{&book1}, "authors")
		djangotest.AssertEqual(t, proAuthors(t, db, &book1), []string{f.author1.Name, f.author2.Name, f.author3.Name})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_m2m_reverse
func TestPrefetchRelatedObjectsM2MReverse(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := proSetUp(t, db)
		author1, err := orm.Query[prAuthor](db).Get(ctx, "id", f.author1.ID)
		if err != nil {
			t.Fatalf("Get author: %v", err)
		}
		proPrefetch(t, db, []*prAuthor{&author1}, "books")
		djangotest.AssertNumQueries(t, db, 0, func() {
			books, err := orm.Many[prBook](db, &author1, "books").All(ctx)
			if err != nil {
				t.Fatalf("books.All: %v", err)
			}
			djangotest.AssertEqual(t, prBookTitles(books), []string{f.book1.Title, f.book2.Title})
		})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_foreignkey_forward
func TestPrefetchRelatedObjectsForeignKeyForward(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		proSetUp(t, db)
		authors := mustAll(t, orm.Query[prAuthor](db))
		sql := proPrefetch(t, db, authors, "first_book")
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			for i := range authors {
				if _, err := authors[i].FirstBook.Fetch(ctx, db); err != nil {
					t.Fatalf("FirstBook.Fetch: %v", err)
				}
			}
		})

		authors = mustAll(t, orm.Query[prAuthor](db))
		sql = proPrefetch(t, db, authors,
			orm.Prefetch{Lookup: "first_book", QuerySet: orm.Query[prBook](db).OrderBy("-title")})
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_foreignkey_reverse
func TestPrefetchRelatedObjectsForeignKeyReverse(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		proSetUp(t, db)
		books := mustAll(t, orm.Query[prBook](db))
		sql := proPrefetch(t, db, books, "first_time_authors")
		if !strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has no ORDER BY", sql)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			for i := range books {
				if _, err := orm.RelatedSet[prAuthor](db, &books[i], "first_time_authors").All(ctx); err != nil {
					t.Fatalf("first_time_authors.All: %v", err)
				}
			}
		})

		books = mustAll(t, orm.Query[prBook](db))
		sql = proPrefetch(t, db, books,
			orm.Prefetch{Lookup: "first_time_authors", QuerySet: orm.Query[prAuthor](db).OrderBy("-name")})
		if !strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has no ORDER BY", sql)
		}
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_one_to_one_forward
//
// Go: the one-to-one field is Room.MainRoomOf in the port, so main_room is
// the reverse relation of House here, and test_one_to_one_reverse prefetches
// the forward one.
func TestPrefetchRelatedObjectsOneToOneForward(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		proSetUp(t, db)
		houses := mustAll(t, orm.Query[prHouse](db))
		sql := proPrefetch(t, db, houses, "main_room")
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			for i := range houses {
				if _, err := orm.RelatedOne[prRoom](ctx, db, &houses[i], "main_room"); err != nil {
					t.Fatalf("main_room: %v", err)
				}
			}
		})

		houses = mustAll(t, orm.Query[prHouse](db))
		sql = proPrefetch(t, db, houses,
			orm.Prefetch{Lookup: "main_room", QuerySet: orm.Query[prRoom](db).OrderBy("-name")})
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_one_to_one_reverse
//
// Go: main_room_of is the forward relation in the port; see
// TestPrefetchRelatedObjectsOneToOneForward.
func TestPrefetchRelatedObjectsOneToOneReverse(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		proSetUp(t, db)
		rooms := mustAll(t, orm.Query[prRoom](db))
		sql := proPrefetch(t, db, rooms, "main_room_of")
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			for i := range rooms {
				if _, err := rooms[i].MainRoomOf.Fetch(ctx, db); err != nil {
					t.Fatalf("MainRoomOf.Fetch: %v", err)
				}
			}
		})

		rooms = mustAll(t, orm.Query[prRoom](db))
		sql = proPrefetch(t, db, rooms,
			orm.Prefetch{Lookup: "main_room_of", QuerySet: orm.Query[prHouse](db).OrderBy("-name")})
		if strings.Contains(sql, "ORDER BY") {
			t.Errorf("query %q has an ORDER BY", sql)
		}
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_m2m_then_m2m
func TestPrefetchRelatedObjectsM2MThenM2M(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		proSetUp(t, db)
		authors := mustAll(t, orm.Query[prAuthor](db))
		djangotest.AssertNumQueries(t, db, 2, func() {
			if err := orm.PrefetchRelatedObjects(ctx, db, authors, "books__read_by"); err != nil {
				t.Fatalf("PrefetchRelatedObjects: %v", err)
			}
		})
		var got [][][]string
		djangotest.AssertNumQueries(t, db, 0, func() {
			for i := range authors {
				books, err := orm.Many[prBook](db, &authors[i], "books").All(ctx)
				if err != nil {
					t.Fatalf("books.All: %v", err)
				}
				perBook := [][]string{}
				for j := range books {
					readers, err := orm.Many[prReader](db, &books[j], "read_by").All(ctx)
					if err != nil {
						t.Fatalf("read_by.All: %v", err)
					}
					names := []string{}
					for _, r := range readers {
						names = append(names, r.String())
					}
					perBook = append(perBook, names)
				}
				got = append(got, perBook)
			}
		})
		djangotest.AssertEqual(t, got, [][][]string{
			{{"Amy"}, {"Belinda"}}, // Charlotte - Poems, Jane Eyre
			{{"Amy"}},              // Anne - Poems
			{{"Amy"}, {}},          // Emily - Poems, Wuthering Heights
			{{"Amy", "Belinda"}},   // Jane - Sense and Sense
		})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_object
func TestPrefetchRelatedObjectsPrefetchObject(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		proPrefetch(t, db, []*prBook{&book1}, orm.Prefetch{Lookup: "authors"})
		djangotest.AssertEqual(t, proAuthors(t, db, &book1), []string{f.author1.Name, f.author2.Name, f.author3.Name})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_object_twice
func TestPrefetchRelatedObjectsPrefetchObjectTwice(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		book2 := proGetBook(t, db, f.book2)
		proPrefetch(t, db, []*prBook{&book1}, orm.Prefetch{Lookup: "authors"})
		proPrefetch(t, db, []*prBook{&book1, &book2}, orm.Prefetch{Lookup: "authors"})
		djangotest.AssertEqual(t, proAuthors(t, db, &book2), []string{f.author1.Name})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_object_to_attr
func TestPrefetchRelatedObjectsPrefetchObjectToAttr(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		proPrefetch(t, db, []*prBook{&book1}, orm.Prefetch{Lookup: "authors", ToAttr: "the_authors"})
		djangotest.AssertNumQueries(t, db, 0, func() {
			authors, ok := orm.Prefetched[prAuthor](&book1, "the_authors")
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertEqual(t, prAuthorNames(authors), []string{f.author1.Name, f.author2.Name, f.author3.Name})
		})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_object_to_attr_twice
func TestPrefetchRelatedObjectsPrefetchObjectToAttrTwice(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		book2 := proGetBook(t, db, f.book2)
		proPrefetch(t, db, []*prBook{&book1}, orm.Prefetch{Lookup: "authors", ToAttr: "the_authors"})
		proPrefetch(t, db, []*prBook{&book1, &book2}, orm.Prefetch{Lookup: "authors", ToAttr: "the_authors"})
		djangotest.AssertNumQueries(t, db, 0, func() {
			authors, ok := orm.Prefetched[prAuthor](&book2, "the_authors")
			djangotest.AssertEqual(t, ok, true)
			djangotest.AssertEqual(t, prAuthorNames(authors), []string{f.author1.Name})
		})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_queryset
func TestPrefetchRelatedObjectsPrefetchQueryset(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		book1 := proGetBook(t, db, f.book1)
		proPrefetch(t, db, []*prBook{&book1}, orm.Prefetch{
			Lookup:   "authors",
			QuerySet: orm.Query[prAuthor](db).Filter("id__in", []int64{f.author1.ID, f.author2.ID}),
		})
		djangotest.AssertEqual(t, proAuthors(t, db, &book1), []string{f.author1.Name, f.author2.Name})
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_related_objects_with_various_iterables
//
// Go: PrefetchRelatedObjects takes a slice of structs, a slice of pointers
// or a single pointer, the Go forms of Django's iterables. A fresh copy of
// the book stands for the cleared prefetch cache.
func TestPrefetchRelatedObjectsWithVariousIterables(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		f := proSetUp(t, db)
		want := []string{f.author1.Name, f.author2.Name, f.author3.Name}
		cases := map[string]func() (instances any, book *prBook){
			"slice of structs": func() (any, *prBook) {
				books := []prBook{proGetBook(t, db, f.book1)}
				return books, &books[0]
			},
			"slice of pointers": func() (any, *prBook) {
				book := proGetBook(t, db, f.book1)
				return []*prBook{&book}, &book
			},
			"pointer": func() (any, *prBook) {
				book := proGetBook(t, db, f.book1)
				return &book, &book
			},
		}
		for name, build := range cases {
			t.Run(name, func(t *testing.T) {
				instances, book := build()
				proPrefetch(t, db, instances, "authors")
				djangotest.AssertEqual(t, proAuthors(t, db, book), want)
			})
		}
	})
}

// Ported from Django: tests/prefetch_related/test_prefetch_related_objects.py::PrefetchRelatedObjectsTests.test_prefetch_related_objects_empty
func TestPrefetchRelatedObjectsEmpty(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 0, func() {
			if err := orm.PrefetchRelatedObjects(context.Background(), db, []*prBook{}, "authors"); err != nil {
				t.Fatalf("PrefetchRelatedObjects: %v", err)
			}
		})
	})
}
