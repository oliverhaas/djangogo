package orm_test

import (
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// prTail returns names[from:to] with Python's slice bounds: a bound past the
// end stops at the end, and a negative to is the end.
func prTail(names []string, from, to int) []string {
	if to < 0 || to > len(names) {
		to = len(names)
	}
	if from > to {
		from = to
	}
	return names[from:to]
}

// prPrefetchedNames returns the names of the authors cached on owner under
// name, failing the test when nothing is cached.
func prPrefetchedNames(t *testing.T, owner any, name string) []string {
	t.Helper()
	authors, ok := orm.Prefetched[prAuthor](owner, name)
	if !ok {
		t.Fatalf("%s is not prefetched", name)
	}
	return prAuthorNames(authors)
}

// prPrefetchedTitles returns the titles of the books cached on owner under
// name, failing the test when nothing is cached.
func prPrefetchedTitles(t *testing.T, owner any, name string) []string {
	t.Helper()
	books, ok := orm.Prefetched[prBook](owner, name)
	if !ok {
		t.Fatalf("%s is not prefetched", name)
	}
	titles := make([]string, len(books))
	for i, b := range books {
		titles[i] = b.Title
	}
	return titles
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchLimitTests.test_m2m_forward
func TestPrefetchLimitM2MForward(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prSetUp(t, db)
		authors := orm.Query[prAuthor](db) // Meta.Ordering
		var books []prBook
		djangotest.AssertNumQueries(t, db, 3, func() {
			books = mustAll(t, orm.Query[prBook](db).PrefetchRelated(
				orm.Prefetch{Lookup: "authors", QuerySet: authors},
				orm.Prefetch{Lookup: "authors", QuerySet: authors.Offset(1), ToAttr: "authors_sliced"},
			))
		})
		for i := range books {
			djangotest.AssertEqual(t, prPrefetchedNames(t, &books[i], "authors_sliced"),
				prTail(prPrefetchedNames(t, &books[i], "authors"), 1, -1))
		}
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchLimitTests.test_m2m_reverse
func TestPrefetchLimitM2MReverse(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prSetUp(t, db)
		books := orm.Query[prBook](db).OrderBy("title")
		var authors []prAuthor
		djangotest.AssertNumQueries(t, db, 3, func() {
			authors = mustAll(t, orm.Query[prAuthor](db).PrefetchRelated(
				orm.Prefetch{Lookup: "books", QuerySet: books},
				orm.Prefetch{Lookup: "books", QuerySet: books.Offset(1).Limit(1), ToAttr: "books_sliced"},
			))
		})
		for i := range authors {
			djangotest.AssertEqual(t, prPrefetchedTitles(t, &authors[i], "books_sliced"),
				prTail(prPrefetchedTitles(t, &authors[i], "books"), 1, 2))
		}
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchLimitTests.test_foreignkey_reverse
func TestPrefetchLimitForeignKeyReverse(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prSetUp(t, db)
		authors := orm.Query[prAuthor](db).OrderBy("-name")
		var books []prBook
		djangotest.AssertNumQueries(t, db, 3, func() {
			books = mustAll(t, orm.Query[prBook](db).PrefetchRelated(
				orm.Prefetch{Lookup: "first_time_authors", QuerySet: authors},
				orm.Prefetch{Lookup: "first_time_authors", QuerySet: authors.Offset(1), ToAttr: "first_time_authors_sliced"},
			))
		})
		for i := range books {
			djangotest.AssertEqual(t, prPrefetchedNames(t, &books[i], "first_time_authors_sliced"),
				prTail(prPrefetchedNames(t, &books[i], "first_time_authors"), 1, -1))
		}
	})
}

// Ported from Django: tests/prefetch_related/tests.py::PrefetchLimitTests.test_reverse_ordering
func TestPrefetchLimitReverseOrdering(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prSetUp(t, db)
		authors := orm.Query[prAuthor](db).Reverse() // Reverse Meta.Ordering
		var books []prBook
		djangotest.AssertNumQueries(t, db, 3, func() {
			books = mustAll(t, orm.Query[prBook](db).PrefetchRelated(
				orm.Prefetch{Lookup: "authors", QuerySet: authors},
				orm.Prefetch{Lookup: "authors", QuerySet: authors.Offset(1), ToAttr: "authors_sliced"},
			))
		})
		for i := range books {
			djangotest.AssertEqual(t, prPrefetchedNames(t, &books[i], "authors_sliced"),
				prTail(prPrefetchedNames(t, &books[i], "authors"), 1, -1))
		}
	})
}

// No Go counterpart: tests/prefetch_related/tests.py::PrefetchLimitTests.test_window_not_supported
// runs on a backend without window functions. SQLite and PostgreSQL both
// support them.

// Ported from Django: tests/prefetch_related/tests.py::PrefetchLimitTests.test_empty_order
func TestPrefetchLimitEmptyOrder(t *testing.T) {
	djangotest.EachDB(t, prModels(), func(t *testing.T, db *orm.DB) {
		prSetUp(t, db)
		authors := orm.Query[prAuthor](db).OrderBy()
		var books []prBook
		djangotest.AssertNumQueries(t, db, 3, func() {
			books = mustAll(t, orm.Query[prBook](db).PrefetchRelated(
				orm.Prefetch{Lookup: "authors", QuerySet: authors},
				orm.Prefetch{Lookup: "authors", QuerySet: authors.Limit(1), ToAttr: "authors_sliced"},
			))
		})
		for i := range books {
			sliced := prPrefetchedNames(t, &books[i], "authors_sliced")
			djangotest.AssertEqual(t, len(sliced), 1)
			if !slices.Contains(prPrefetchedNames(t, &books[i], "authors"), sliced[0]) {
				t.Errorf("%s: %s is not one of its authors", books[i].Title, sliced[0])
			}
		}
	})
}
