package orm_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// prMTIFixture holds the rows of MultiTableInheritanceTest.setUpTestData in
// tests/prefetch_related/tests.py.
type prMTIFixture struct {
	book1, book2              *prBookWithYear
	author1, author2, author3 *prAuthorWithAge
	authorAddress             *prAuthorAddress
	br1, br2                  *prBookReview
}

// prMTISetUp creates the books with a year, the authors with an age, an
// address and two reviews.
func prMTISetUp(t *testing.T, db *orm.DB) prMTIFixture {
	t.Helper()
	var fx prMTIFixture
	fx.book1 = create(t, db, &prBookWithYear{prBook: prBook{Title: "Poems"}, PublishedYear: 2010})
	fx.book2 = create(t, db, &prBookWithYear{prBook: prBook{Title: "More poems"}, PublishedYear: 2011})
	author := func(name string, book *prBookWithYear, age int64) *prAuthorWithAge {
		return create(t, db, &prAuthorWithAge{prAuthor: prAuthor{Name: name, FirstBook: fkTo[prBook](book.ID)}, Age: age})
	}
	fx.author1 = author("Jane", fx.book1, 50)
	fx.author2 = author("Tom", fx.book1, 49)
	fx.author3 = author("Robert", fx.book2, 48)
	fx.authorAddress = create(t, db, &prAuthorAddress{Author: fkOf(&fx.author1.prAuthor), Address: "SomeStreet 1"})
	if err := orm.Many[prAuthorWithAge](db, fx.book2, "aged_authors").Add(context.Background(), fx.author2, fx.author3); err != nil {
		t.Fatalf("aged_authors.Add: %v", err)
	}
	fx.br1 = create(t, db, &prBookReview{Book: fkTo[prBookWithYear](fx.book1.ID), Notes: "review book1"})
	fx.br2 = create(t, db, &prBookReview{Book: fkTo[prBookWithYear](fx.book2.ID), Notes: "review book2"})
	return fx
}

// Ported from Django: tests/prefetch_related/tests.py::MultiTableInheritanceTest.test_foreignkey
func TestPrefetchRelatedMTIForeignKey(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTISetUp(t, db)
		var addresses [][]int64
		djangotest.AssertNumQueries(t, db, 2, func() {
			authors := mustAll(t, orm.Query[prAuthorWithAge](db).PrefetchRelated("addresses"))
			for i := range authors {
				rows, err := orm.RelatedSet[prAuthorAddress](db, &authors[i], "addresses").All(ctx)
				if err != nil {
					t.Fatalf("addresses.All: %v", err)
				}
				ids := []int64{}
				for _, r := range rows {
					ids = append(ids, r.ID)
				}
				addresses = append(addresses, ids)
			}
		})
		djangotest.AssertEqual(t, addresses, [][]int64{{fx.authorAddress.ID}, {}, {}})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiTableInheritanceTest.test_foreignkey_to_inherited
func TestPrefetchRelatedMTIForeignKeyToInherited(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		prMTISetUp(t, db)
		var titles []string
		djangotest.AssertNumQueries(t, db, 2, func() {
			reviews := mustAll(t, orm.Query[prBookReview](db).PrefetchRelated("book"))
			for i := range reviews {
				book, err := reviews[i].Book.Fetch(ctx, db)
				if err != nil {
					t.Fatalf("book: %v", err)
				}
				titles = append(titles, book.Title)
			}
		})
		slices.Sort(titles)
		djangotest.AssertEqual(t, titles, []string{"More poems", "Poems"})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiTableInheritanceTest.test_m2m_to_inheriting_model
func TestPrefetchRelatedMTIM2MToInheritingModel(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		prMTISetUp(t, db)
		booksOf := func(authors []prAuthorWithAge) [][]string {
			out := make([][]string, 0, len(authors))
			for i := range authors {
				books, err := orm.Many[prBookWithYear](db, &authors[i], "books_with_year").All(ctx)
				if err != nil {
					t.Fatalf("books_with_year.All: %v", err)
				}
				titles := []string{}
				for _, b := range books {
					titles = append(titles, b.Title)
				}
				out = append(out, titles)
			}
			return out
		}
		authors := mustAll(t, orm.Query[prAuthorWithAge](db).PrefetchRelated("books_with_year"))
		var lst [][]string
		djangotest.AssertNumQueries(t, db, 0, func() { lst = booksOf(authors) })
		djangotest.AssertEqual(t, lst, booksOf(mustAll(t, orm.Query[prAuthorWithAge](db))))

		authorsOf := func(books []prBookWithYear) [][]string {
			out := make([][]string, 0, len(books))
			for i := range books {
				authors, err := orm.Many[prAuthorWithAge](db, &books[i], "aged_authors").All(ctx)
				if err != nil {
					t.Fatalf("aged_authors.All: %v", err)
				}
				names := []string{}
				for _, a := range authors {
					names = append(names, a.Name)
				}
				out = append(out, names)
			}
			return out
		}
		books := mustAll(t, orm.Query[prBookWithYear](db).PrefetchRelated("aged_authors"))
		djangotest.AssertNumQueries(t, db, 0, func() { lst = authorsOf(books) })
		djangotest.AssertEqual(t, lst, authorsOf(mustAll(t, orm.Query[prBookWithYear](db))))
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiTableInheritanceTest.test_parent_link_prefetch
//
// Go: the parent of a child is its embedded struct, which the query of the
// child loads, so the prefetch of the parent link runs no query of its own.
func TestPrefetchRelatedMTIParentLinkPrefetch(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prMTISetUp(t, db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			authors := mustAll(t, orm.Query[prAuthorWithAge](db).PrefetchRelated("author"))
			djangotest.AssertEqual(t, len(authors), 3)
			djangotest.AssertEqual(t, authors[0].Name, "Jane")
		})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiTableInheritanceTest.test_child_link_prefetch
func TestPrefetchRelatedMTIChildLinkPrefetch(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		prMTISetUp(t, db)
		childrenOf := func(authors []prAuthor) []int64 {
			out := make([]int64, 0, len(authors))
			for i := range authors {
				child, err := orm.RelatedOne[prAuthorWithAge](ctx, db, &authors[i], "prauthorwithage")
				if err != nil {
					t.Fatalf("authorwithage: %v", err)
				}
				out = append(out, child.Age)
			}
			return out
		}
		var ages []int64
		capture := djangotest.CaptureQueries(db)
		djangotest.AssertNumQueries(t, db, 2, func() {
			ages = childrenOf(mustAll(t, orm.Query[prAuthor](db).PrefetchRelated("prauthorwithage")))
		})
		capture.Stop()
		// Regression for #18090: the prefetching query must include an IN
		// clause.
		queries := capture.Queries()
		last := queries[len(queries)-1].SQL
		if !strings.Contains(strings.ToLower(last), "prauthorwithage") || !strings.Contains(last, " IN ") {
			t.Errorf("prefetch query = %s", last)
		}
		djangotest.AssertEqual(t, ages, childrenOf(mustAll(t, orm.Query[prAuthor](db))))
	})
}

// prMTICacheFixture holds the rows of
// PrefetchRelatedMTICacheTests.setUpTestData.
type prMTICacheFixture struct {
	book                                   *prBook
	related1, related2, related3, related4 *prAuthor
	child, m2mChild                        *prAuthorWithAgeChild
}

// prMTICacheSetUp creates a book, four authors and two grandchildren of
// prAuthor, the second of which likes the first three authors.
func prMTICacheSetUp(t *testing.T, db *orm.DB) prMTICacheFixture {
	t.Helper()
	var fx prMTICacheFixture
	fx.book = create(t, db, &prBook{Title: "Book1"})
	author := func(name string) *prAuthor {
		return create(t, db, &prAuthor{Name: name, FirstBook: fkTo[prBook](fx.book.ID)})
	}
	fx.related1, fx.related2, fx.related3, fx.related4 = author("related1"), author("related2"), author("related3"), author("related4")
	grandchild := func(name string) *prAuthorWithAgeChild {
		return create(t, db, &prAuthorWithAgeChild{prAuthorWithAge{
			prAuthor: prAuthor{Name: name, FirstBook: fkTo[prBook](fx.book.ID)}, Age: 31,
		}})
	}
	fx.child = grandchild("child")
	fx.m2mChild = grandchild("m2m_child")
	if err := orm.Many[prAuthor](db, fx.m2mChild, "favorite_authors").Set(context.Background(),
		[]*prAuthor{fx.related1, fx.related2, fx.related3}); err != nil {
		t.Fatalf("favorite_authors.Set: %v", err)
	}
	return fx
}

// prFavoriteNames returns the sorted names of the favorite authors of owner.
func prFavoriteNames(t *testing.T, db *orm.DB, owner any) []string {
	t.Helper()
	authors, err := orm.Many[prAuthor](db, owner, "favorite_authors").All(context.Background())
	if err != nil {
		t.Fatalf("favorite_authors.All: %v", err)
	}
	names := prAuthorNames(authors)
	slices.Sort(names)
	return names
}

// prAgedChild returns the child of author that SelectRelated loaded.
func prAgedChild(t *testing.T, db *orm.DB, author *prAuthor) *prAuthorWithAge {
	t.Helper()
	child, err := orm.RelatedOne[prAuthorWithAge](context.Background(), db, author, "prauthorwithage")
	if err != nil {
		t.Fatalf("authorwithage: %v", err)
	}
	return child
}

// prAgedGrandchild returns the grandchild of author that SelectRelated
// loaded.
func prAgedGrandchild(t *testing.T, db *orm.DB, author *prAuthor) *prAuthorWithAgeChild {
	t.Helper()
	grandchild, err := orm.RelatedOne[prAuthorWithAgeChild](context.Background(), db, prAgedChild(t, db, author), "prauthorwithagechild")
	if err != nil {
		t.Fatalf("authorwithagechild: %v", err)
	}
	return grandchild
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_parent_fk_available_in_child
func TestPrefetchRelatedMTICacheParentFKAvailableInChild(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		qs := orm.Query[prAuthor](db).SelectRelated("prauthorwithage").PrefetchRelated("first_book").Filter("pk", fx.child.ID)
		djangotest.AssertNumQueries(t, db, 2, func() {
			results := mustAll(t, qs)
			djangotest.AssertEqual(t, len(results), 1)
			book, err := prAgedChild(t, db, &results[0]).FirstBook.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("first_book: %v", err)
			}
			djangotest.AssertEqual(t, book.ID, fx.book.ID)
		})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_grandparent_fk_available_in_child
func TestPrefetchRelatedMTICacheGrandparentFKAvailableInChild(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		qs := orm.Query[prAuthor](db).SelectRelated("prauthorwithage", "prauthorwithage__prauthorwithagechild").
			PrefetchRelated("first_book").Filter("pk", fx.child.ID)
		djangotest.AssertNumQueries(t, db, 2, func() {
			results := mustAll(t, qs)
			djangotest.AssertEqual(t, len(results), 1)
			book, err := prAgedGrandchild(t, db, &results[0]).FirstBook.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("first_book: %v", err)
			}
			djangotest.AssertEqual(t, book.ID, fx.book.ID)
		})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_parent_m2m_available_in_child
func TestPrefetchRelatedMTICacheParentM2MAvailableInChild(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		fx := prMTICacheSetUp(t, db)
		qs := orm.Query[prAuthor](db).SelectRelated("prauthorwithage").PrefetchRelated("favorite_authors").Filter("pk", fx.m2mChild.ID)
		djangotest.AssertNumQueries(t, db, 2, func() {
			results := mustAll(t, qs)
			djangotest.AssertEqual(t, len(results), 1)
			djangotest.AssertEqual(t, prFavoriteNames(t, db, prAgedChild(t, db, &results[0])),
				[]string{"related1", "related2", "related3"})
		})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_grandparent_m2m_available_in_child
func TestPrefetchRelatedMTICacheGrandparentM2MAvailableInChild(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		fx := prMTICacheSetUp(t, db)
		qs := orm.Query[prAuthor](db).SelectRelated("prauthorwithage", "prauthorwithage__prauthorwithagechild").
			PrefetchRelated("favorite_authors").Filter("pk", fx.m2mChild.ID)
		djangotest.AssertNumQueries(t, db, 2, func() {
			results := mustAll(t, qs)
			djangotest.AssertEqual(t, len(results), 1)
			djangotest.AssertEqual(t, prFavoriteNames(t, db, prAgedGrandchild(t, db, &results[0])),
				[]string{"related1", "related2", "related3"})
		})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_add_clears_prefetched_objects_in_parent
func TestPrefetchRelatedMTICacheAddClearsPrefetchedObjectsInParent(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		gp, err := orm.Query[prAuthor](db).SelectRelated("prauthorwithage").PrefetchRelated("favorite_authors").Get(ctx, "pk", fx.m2mChild.ID)
		if err != nil {
			t.Fatal(err)
		}
		three := []string{"related1", "related2", "related3"}
		child := prAgedChild(t, db, &gp)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), three)
		if err := orm.Many[prAuthor](db, child, "favorite_authors").Add(ctx, fx.related4); err != nil {
			t.Fatal(err)
		}
		four := []string{"related1", "related2", "related3", "related4"}
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), four)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), four)
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_add_clears_prefetched_objects_in_grandparent
func TestPrefetchRelatedMTICacheAddClearsPrefetchedObjectsInGrandparent(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		gp, err := orm.Query[prAuthor](db).SelectRelated("prauthorwithage", "prauthorwithage__prauthorwithagechild").
			PrefetchRelated("favorite_authors").Get(ctx, "pk", fx.m2mChild.ID)
		if err != nil {
			t.Fatal(err)
		}
		three := []string{"related1", "related2", "related3"}
		child, grandchild := prAgedChild(t, db, &gp), prAgedGrandchild(t, db, &gp)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, grandchild), three)
		if err := orm.Many[prAuthor](db, grandchild, "favorite_authors").Add(ctx, fx.related4); err != nil {
			t.Fatal(err)
		}
		four := []string{"related1", "related2", "related3", "related4"}
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), four)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), four)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, grandchild), four)
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_remove_clears_prefetched_objects_in_parent
func TestPrefetchRelatedMTICacheRemoveClearsPrefetchedObjectsInParent(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		gp, err := orm.Query[prAuthor](db).SelectRelated("prauthorwithage").PrefetchRelated("favorite_authors").Get(ctx, "pk", fx.m2mChild.ID)
		if err != nil {
			t.Fatal(err)
		}
		three := []string{"related1", "related2", "related3"}
		child := prAgedChild(t, db, &gp)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), three)
		if err := orm.Many[prAuthor](db, child, "favorite_authors").Clear(ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), []string{})
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), []string{})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchRelatedMTICacheTests.test_remove_clears_prefetched_objects_in_grandparent
func TestPrefetchRelatedMTICacheRemoveClearsPrefetchedObjectsInGrandparent(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		fx := prMTICacheSetUp(t, db)
		gp, err := orm.Query[prAuthor](db).SelectRelated("prauthorwithage", "prauthorwithage__prauthorwithagechild").
			PrefetchRelated("favorite_authors").Get(ctx, "pk", fx.m2mChild.ID)
		if err != nil {
			t.Fatal(err)
		}
		three := []string{"related1", "related2", "related3"}
		child, grandchild := prAgedChild(t, db, &gp), prAgedGrandchild(t, db, &gp)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), three)
		djangotest.AssertEqual(t, prFavoriteNames(t, db, grandchild), three)
		if err := orm.Many[prAuthor](db, child, "favorite_authors").Clear(ctx); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, prFavoriteNames(t, db, &gp), []string{})
		djangotest.AssertEqual(t, prFavoriteNames(t, db, child), []string{})
		djangotest.AssertEqual(t, prFavoriteNames(t, db, grandchild), []string{})
	})
}

// Ported from Django: tests/prefetch_related/tests.py::ReadPrefetchedObjectsCacheTests.test_retrieves_results_from_prefetched_objects_cache
//
// Go: the parent link author reaches the embedded parent of each child,
// which the query of the children loads, so the test runs three queries
// where Django runs four: AuthorWithAge, FavoriteAuthors and Book.
func TestPrefetchRelatedRetrievesResultsFromPrefetchedObjectsCache(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		book1 := create(t, db, &prBook{Title: "Les confessions Volume I"})
		book2 := create(t, db, &prBook{Title: "Candide"})
		author1 := create(t, db, &prAuthorWithAge{prAuthor: prAuthor{Name: "Rousseau", FirstBook: fkTo[prBook](book1.ID)}, Age: 70})
		author2 := create(t, db, &prAuthorWithAge{prAuthor: prAuthor{Name: "Voltaire", FirstBook: fkTo[prBook](book2.ID)}, Age: 65})
		if err := orm.Many[prAuthor](db, book1, "authors").Add(ctx, &author1.prAuthor); err != nil {
			t.Fatal(err)
		}
		if err := orm.Many[prAuthor](db, book2, "authors").Add(ctx, &author2.prAuthor); err != nil {
			t.Fatal(err)
		}
		create(t, db, &prFavoriteAuthors{Author: fkOf(&author1.prAuthor), LikesAuthor: fkOf(&author2.prAuthor)})

		qs := orm.Query[prAuthorWithAge](db).PrefetchRelated(orm.Prefetch{
			Lookup: "author",
			// Results are saved in the cache of the manager and do not
			// replace it on the authors (favorite_authors).
			QuerySet: orm.Query[prAuthor](db).PrefetchRelated("favorite_authors__first_book"),
		})
		djangotest.AssertNumQueries(t, db, 3, func() {
			authors := mustAll(t, qs)
			djangotest.AssertEqual(t, []string{authors[0].Name, authors[1].Name}, []string{"Rousseau", "Voltaire"})
			favorites, err := orm.Many[prAuthor](db, &authors[0], "favorite_authors").All(ctx)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, prAuthorNames(favorites), []string{"Voltaire"})
			book, err := favorites[0].FirstBook.Fetch(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			djangotest.AssertEqual(t, book.Title, "Candide")
		})
	})
}
