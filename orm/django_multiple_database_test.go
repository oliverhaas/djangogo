package orm_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django runs the tests of tests/multiple_database/tests.py with the
// databases "default" and "other". A Djan-Go-Go query runs on the handle it
// starts from, the Go form of using() and db_manager(), and an instance does
// not record the database it came from. These tests have no Go counterpart:
//
//   - test_refresh_router_instance_hint, the RouterTestCase tests, the
//     RouteForWriteTestCase tests, test_migrate_to_other_database_with_router
//     and the RouterAttributeErrorTestCase and RouterModelArgumentTestCase
//     tests: there are no database routers.
//   - the *_cross_database_protection tests, test_invalid_set_foreign_key_assignment,
//     the RelationAssignmentTests and test_foreign_key_validation: an
//     instance does not record its database, so nothing refuses a relation
//     to an object of another database.
//   - test_m2m_forward_operations, test_m2m_reverse_operations,
//     test_m2m_deletion, test_foreign_key_reverse_operations,
//     test_foreign_key_deletion: they check that a related manager writes
//     to the database of its instance, and the manager takes the handle.
//   - test_o2o_separation, the generic key tests,
//     test_contenttype_in_separate_db and AuthTestCase: they repeat the
//     separation below for other relations and the contrib models.
//   - PickleQuerySetTestCase and SignalTests: Go has no pickling, and a
//     signal handler gets the handle of the query.

// mdbPerson is the Person model of tests/multiple_database.
type mdbPerson struct {
	ID   int64
	Name string `orm:"max_length=100;unique"`
}

func (mdbPerson) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_person", Ordering: []string{"name"}}
}

// mdbBook is the Book model of tests/multiple_database, without the generic
// relation to Review.
type mdbBook struct {
	ID        int64
	Title     string `orm:"max_length=100"`
	Published orm.Date
	Authors   orm.M2M[mdbPerson]
	Editor    orm.FK[mdbPerson] `orm:"null;on_delete=set_null;related_name=edited"`
	Pages     int               `orm:"default=100"`
}

func (mdbBook) Meta() orm.Meta {
	return orm.Meta{Table: "multiple_database_book", Ordering: []string{"title"}}
}

// mdbEachDB runs fn on every dialect with the databases "default" and
// "other", each with the tables of the multiple_database models.
func mdbEachDB(t *testing.T, fn func(t *testing.T, db, other *orm.DB)) {
	t.Helper()
	models := []any{djangotest.App("multiple_database", &mdbPerson{}, &mdbBook{})}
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
//
// The instance has no _state.db to check.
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
