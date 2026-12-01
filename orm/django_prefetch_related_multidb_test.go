package orm_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// prEachMultiDB runs fn on every dialect with the databases "default" and
// "other", each with the tables of the prefetch_related models. Both handles
// share the models of db, as Django's databases share the model classes.
func prEachMultiDB(t *testing.T, fn func(t *testing.T, db, other *orm.DB)) {
	t.Helper()
	models := prModels()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	run := func(t *testing.T, db, other *orm.DB) {
		fn(t, db, orm.NewDB(other.SQL(), other.Dialect(), db.Registry(), orm.WithAlias("other")))
	}
	t.Run("sqlite", func(t *testing.T) {
		run(t, djangotest.NewDB(t, models...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, djangotest.NewPostgresDB(t, models...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// prAssertQueriesOn checks that fn runs want queries on other and none on
// db.
func prAssertQueriesOn(t *testing.T, db, other *orm.DB, want int, fn func()) {
	t.Helper()
	djangotest.AssertNumQueries(t, db, 0, func() {
		djangotest.AssertNumQueries(t, other, want, fn)
	})
}

// prBooksWithAuthors writes each book with the names of the authors that
// accessor of the book returns, one line per book.
func prBooksWithAuthors(t *testing.T, db *orm.DB, books []prBook, accessor string) string {
	t.Helper()
	var b strings.Builder
	for i := range books {
		authors, err := orm.RelatedSet[prAuthor](db, &books[i], accessor).All(context.Background())
		if err != nil {
			t.Fatalf("%s.All: %v", accessor, err)
		}
		fmt.Fprintf(&b, "%s (%s)\n", books[i].Title, strings.Join(prAuthorNames(authors), ", "))
	}
	return b.String()
}

// Ported from Django: tests/prefetch_related/tests.py::MultiDbTests.test_using_is_honored_m2m
//
// Go: a query runs on the handle it starts from, the Go form of using().
func TestPrefetchRelatedMultiDbM2M(t *testing.T) {
	prEachMultiDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		book1 := create(t, other, &prBook{Title: "Poems"})
		book2 := create(t, other, &prBook{Title: "Jane Eyre"})
		book3 := create(t, other, &prBook{Title: "Wuthering Heights"})
		book4 := create(t, other, &prBook{Title: "Sense and Sensibility"})
		author1 := create(t, other, &prAuthor{Name: "Charlotte", FirstBook: fkTo[prBook](book1.ID)})
		author2 := create(t, other, &prAuthor{Name: "Anne", FirstBook: fkTo[prBook](book1.ID)})
		author3 := create(t, other, &prAuthor{Name: "Emily", FirstBook: fkTo[prBook](book1.ID)})
		author4 := create(t, other, &prAuthor{Name: "Jane", FirstBook: fkTo[prBook](book4.ID)})
		for _, add := range []struct {
			book    *prBook
			authors []*prAuthor
		}{
			{book1, []*prAuthor{author1, author2, author3}},
			{book2, []*prAuthor{author1}},
			{book3, []*prAuthor{author3}},
			{book4, []*prAuthor{author4}},
		} {
			if err := orm.Many[prAuthor](other, add.book, "authors").Add(ctx, add.authors...); err != nil {
				t.Fatalf("authors.Add: %v", err)
			}
		}

		// Forward
		var books string
		prAssertQueriesOn(t, db, other, 2, func() {
			books = prBooksWithAuthors(t, other, mustAll(t, orm.Query[prBook](other).PrefetchRelated("authors")), "authors")
		})
		djangotest.AssertEqual(t, books, "Poems (Charlotte, Anne, Emily)\n"+
			"Jane Eyre (Charlotte)\n"+
			"Wuthering Heights (Emily)\n"+
			"Sense and Sensibility (Jane)\n")

		// Reverse
		var authors strings.Builder
		prAssertQueriesOn(t, db, other, 2, func() {
			rows := mustAll(t, orm.Query[prAuthor](other).PrefetchRelated("books"))
			for i := range rows {
				titles, ok := orm.Prefetched[prBook](&rows[i], "books")
				if !ok {
					t.Fatal("books is not prefetched")
				}
				names := make([]string, len(titles))
				for j, b := range titles {
					names[j] = b.Title
				}
				fmt.Fprintf(&authors, "%s: %s\n", rows[i].Name, strings.Join(names, ", "))
			}
		})
		djangotest.AssertEqual(t, authors.String(), "Charlotte: Poems, Jane Eyre\n"+
			"Anne: Poems\n"+
			"Emily: Poems, Wuthering Heights\n"+
			"Jane: Sense and Sensibility\n")
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiDbTests.test_using_is_honored_fkey
func TestPrefetchRelatedMultiDbForeignKey(t *testing.T) {
	prEachMultiDB(t, func(t *testing.T, db, other *orm.DB) {
		book1 := create(t, other, &prBook{Title: "Poems"})
		book2 := create(t, other, &prBook{Title: "Sense and Sensibility"})
		create(t, other, &prAuthor{Name: "Charlotte Bronte", FirstBook: fkTo[prBook](book1.ID)})
		create(t, other, &prAuthor{Name: "Jane Austen", FirstBook: fkTo[prBook](book2.ID)})

		// Forward
		var titles []string
		prAssertQueriesOn(t, db, other, 2, func() {
			for _, a := range mustAll(t, orm.Query[prAuthor](other).PrefetchRelated("first_book")) {
				b, ok := a.FirstBook.Object()
				if !ok {
					t.Fatal("first_book is not prefetched")
				}
				titles = append(titles, b.Title)
			}
		})
		djangotest.AssertEqual(t, strings.Join(titles, ", "), "Poems, Sense and Sensibility")

		// Reverse
		var books string
		prAssertQueriesOn(t, db, other, 2, func() {
			books = prBooksWithAuthors(t, other,
				mustAll(t, orm.Query[prBook](other).PrefetchRelated("first_time_authors")), "first_time_authors")
		})
		djangotest.AssertEqual(t, books, "Poems (Charlotte Bronte)\nSense and Sensibility (Jane Austen)\n")
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiDbTests.test_using_is_honored_inheritance
//
// Go: the query of the children loads their parents, so the prefetch of the
// parent link runs no query of its own.
func TestPrefetchRelatedMultiDbInheritance(t *testing.T) {
	prEachMultiDB(t, func(t *testing.T, db, other *orm.DB) {
		ctx := context.Background()
		book1 := create(t, other, &prBookWithYear{prBook: prBook{Title: "Poems"}, PublishedYear: 2010})
		create(t, other, &prBookWithYear{prBook: prBook{Title: "More poems"}, PublishedYear: 2011})
		create(t, other, &prAuthorWithAge{prAuthor: prAuthor{Name: "Jane", FirstBook: fkTo[prBook](book1.ID)}, Age: 50})
		create(t, other, &prAuthorWithAge{prAuthor: prAuthor{Name: "Tom", FirstBook: fkTo[prBook](book1.ID)}, Age: 49})

		// parent link
		var names []string
		prAssertQueriesOn(t, db, other, 1, func() {
			for _, a := range mustAll(t, orm.Query[prAuthorWithAge](other).PrefetchRelated("author")) {
				names = append(names, a.Name)
			}
		})
		djangotest.AssertEqual(t, strings.Join(names, ", "), "Jane, Tom")

		// child link
		var ages []string
		prAssertQueriesOn(t, db, other, 2, func() {
			rows := mustAll(t, orm.Query[prAuthorWithAge](other).PrefetchRelated("prauthorwithage"))
			for i := range rows {
				child, err := orm.RelatedOne[prAuthorWithAge](ctx, other, &rows[i].prAuthor, "prauthorwithage")
				if err != nil {
					t.Fatalf("authorwithage: %v", err)
				}
				ages = append(ages, fmt.Sprint(child.Age))
			}
		})
		djangotest.AssertEqual(t, strings.Join(ages, ", "), "50, 49")
	})
}

// Ported from Django: tests/prefetch_related/tests.py::MultiDbTests.test_using_is_honored_custom_qs
//
// Go: the queryset of a Prefetch always has a handle, so there is no
// implicit hint; the first part of Django's test has no Go counterpart.
func TestPrefetchRelatedMultiDbCustomQS(t *testing.T) {
	prEachMultiDB(t, func(t *testing.T, db, other *orm.DB) {
		book1 := create(t, other, &prBook{Title: "Poems"})
		book2 := create(t, other, &prBook{Title: "Sense and Sensibility"})
		create(t, other, &prAuthor{Name: "Charlotte Bronte", FirstBook: fkTo[prBook](book1.ID)})
		create(t, other, &prAuthor{Name: "Jane Austen", FirstBook: fkTo[prBook](book2.ID)})

		// Explicit using on the same db.
		var books string
		prAssertQueriesOn(t, db, other, 2, func() {
			prefetch := orm.Prefetch{Lookup: "first_time_authors", QuerySet: orm.Query[prAuthor](other)}
			books = prBooksWithAuthors(t, other, mustAll(t, orm.Query[prBook](other).PrefetchRelated(prefetch)), "first_time_authors")
		})
		djangotest.AssertEqual(t, books, "Poems (Charlotte Bronte)\nSense and Sensibility (Jane Austen)\n")

		// Explicit using on a different db.
		djangotest.AssertNumQueries(t, db, 1, func() {
			djangotest.AssertNumQueries(t, other, 1, func() {
				prefetch := orm.Prefetch{Lookup: "first_time_authors", QuerySet: orm.Query[prAuthor](db)}
				books = prBooksWithAuthors(t, other, mustAll(t, orm.Query[prBook](other).PrefetchRelated(prefetch)), "first_time_authors")
			})
		})
		djangotest.AssertEqual(t, books, "Poems ()\nSense and Sensibility ()\n")
	})
}
