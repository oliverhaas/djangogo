package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// nfkPerson is tests/nested_foreign_keys/models.py::Person.
type nfkPerson struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// nfkMovie is Django's Movie.
type nfkMovie struct {
	ID       int64
	Title    string            `orm:"max_length=200"`
	Director orm.FK[nfkPerson] `orm:"on_delete=cascade"`
}

// nfkEvent is Django's Event.
type nfkEvent struct {
	ID int64
}

// nfkScreening is Django's Screening, a multi-table child of Event. Go: the
// related name gives the reverse relation of the parent Django's name.
type nfkScreening struct {
	nfkEvent `orm:"parent_link=event_ptr;related_name=screening"`
	Movie    orm.FK[nfkMovie] `orm:"on_delete=cascade"`
}

// nfkScreeningNullFK is Django's ScreeningNullFK, a multi-table child of
// Event with a nullable foreign key.
type nfkScreeningNullFK struct {
	nfkEvent `orm:"parent_link=event_ptr;related_name=screeningnullfk"`
	Movie    orm.FK[nfkMovie] `orm:"null;on_delete=set_null"`
}

// nfkPackage is Django's Package.
type nfkPackage struct {
	ID        int64
	Screening orm.FK[nfkScreening] `orm:"null;on_delete=set_null"`
}

// nfkPackageNullFK is Django's PackageNullFK.
type nfkPackageNullFK struct {
	ID        int64
	Screening orm.FK[nfkScreeningNullFK] `orm:"null;on_delete=set_null"`
}

// nfkModels returns the models of nested_foreign_keys.
func nfkModels() []any {
	return []any{djangotest.App("nested_foreign_keys",
		&nfkPerson{}, &nfkMovie{}, &nfkEvent{}, &nfkScreening{}, &nfkScreeningNullFK{}, &nfkPackage{}, &nfkPackageNullFK{})}
}

// nfkEach runs fn on each database with the director and the movie of
// setUpTestData.
func nfkEach(t *testing.T, fn func(t *testing.T, db *orm.DB, director *nfkPerson, movie *nfkMovie)) {
	t.Helper()
	djangotest.EachDB(t, nfkModels(), func(t *testing.T, db *orm.DB) {
		director := create(t, db, &nfkPerson{Name: "Terry Gilliam / Terry Jones"})
		movie := create(t, db, &nfkMovie{Title: "Monty Python and the Holy Grail", Director: fkOf(director)})
		fn(t, db, director, movie)
	})
}

// nfkLen returns the number of rows of qs, Django's len of a queryset.
func nfkLen[T any](t *testing.T, qs *orm.QuerySet[T]) int {
	t.Helper()
	rows, err := qs.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

// nfkValuesLen returns the number of rows of qs.values(*fields).
func nfkValuesLen[T any](t *testing.T, qs *orm.QuerySet[T], fields ...string) int {
	t.Helper()
	rows, err := qs.Values(fields...).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

// nfkCount returns qs.count().
func nfkCount[T any](t *testing.T, qs *orm.QuerySet[T]) int64 {
	t.Helper()
	n, err := qs.Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Ported from Django: tests/nested_foreign_keys/tests.py::NestedForeignKeysTests.test_inheritance
func TestNestedForeignKeysInheritance(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, _ *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkEvent{})
		create(t, db, &nfkScreening{Movie: fkOf(movie)})
		events := orm.Query[nfkEvent](db)

		djangotest.AssertEqual(t, nfkLen(t, events), 2)
		djangotest.AssertEqual(t, nfkLen(t, events.SelectRelated("screening")), 2)
		djangotest.AssertEqual(t, nfkLen(t, events.SelectRelated("screening__movie")), 2)

		djangotest.AssertEqual(t, nfkValuesLen(t, events), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screening__pk"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screening__movie__pk"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screening__movie__title"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screening__movie__pk", "screening__movie__title"), 2)

		djangotest.AssertEqual(t, nfkCount(t, events.Filter("screening__movie", movie)), 1)
		djangotest.AssertEqual(t, nfkCount(t, events.Exclude("screening__movie", movie)), 1)
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::NestedForeignKeysTests.test_inheritance_null_FK
func TestNestedForeignKeysInheritanceNullFK(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, _ *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkEvent{})
		create(t, db, &nfkScreeningNullFK{})
		create(t, db, &nfkScreeningNullFK{Movie: fkOf(movie)})
		events := orm.Query[nfkEvent](db)

		djangotest.AssertEqual(t, nfkLen(t, events), 3)
		djangotest.AssertEqual(t, nfkLen(t, events.SelectRelated("screeningnullfk")), 3)
		djangotest.AssertEqual(t, nfkLen(t, events.SelectRelated("screeningnullfk__movie")), 3)

		djangotest.AssertEqual(t, nfkValuesLen(t, events), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screeningnullfk__pk"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screeningnullfk__movie__pk"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screeningnullfk__movie__title"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, events, "screeningnullfk__movie__pk", "screeningnullfk__movie__title"), 3)

		djangotest.AssertEqual(t, nfkCount(t, events.Filter("screeningnullfk__movie", movie)), 1)
		djangotest.AssertEqual(t, nfkCount(t, events.Exclude("screeningnullfk__movie", movie)), 2)
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::NestedForeignKeysTests.test_null_exclude
func TestNestedForeignKeysNullExclude(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, _ *nfkPerson, movie *nfkMovie) {
		screening := create(t, db, &nfkScreeningNullFK{})
		create(t, db, &nfkScreeningNullFK{Movie: fkOf(movie)})
		got, err := orm.Query[nfkScreeningNullFK](db).Exclude("movie__id", movie.ID).All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int64, len(got))
		for i, s := range got {
			ids[i] = s.ID
		}
		djangotest.AssertSequenceEqual(t, ids, []int64{screening.ID})
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::NestedForeignKeysTests.test_explicit_ForeignKey
func TestNestedForeignKeysExplicitForeignKey(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, _ *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkPackage{})
		screening := create(t, db, &nfkScreening{Movie: fkOf(movie)})
		create(t, db, &nfkPackage{Screening: fkOf(screening)})
		packages := orm.Query[nfkPackage](db)

		djangotest.AssertEqual(t, nfkLen(t, packages), 2)
		djangotest.AssertEqual(t, nfkLen(t, packages.SelectRelated("screening")), 2)
		djangotest.AssertEqual(t, nfkLen(t, packages.SelectRelated("screening__movie")), 2)

		djangotest.AssertEqual(t, nfkValuesLen(t, packages), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__pk"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__pk"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__title"), 2)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__pk", "screening__movie__title"), 2)

		djangotest.AssertEqual(t, nfkCount(t, packages.Filter("screening__movie", movie)), 1)
		djangotest.AssertEqual(t, nfkCount(t, packages.Exclude("screening__movie", movie)), 1)
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::NestedForeignKeysTests.test_explicit_ForeignKey_NullFK
func TestNestedForeignKeysExplicitForeignKeyNullFK(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, _ *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkPackageNullFK{})
		screening := create(t, db, &nfkScreeningNullFK{})
		withMovie := create(t, db, &nfkScreeningNullFK{Movie: fkOf(movie)})
		create(t, db, &nfkPackageNullFK{Screening: fkOf(screening)})
		create(t, db, &nfkPackageNullFK{Screening: fkOf(withMovie)})
		packages := orm.Query[nfkPackageNullFK](db)

		djangotest.AssertEqual(t, nfkLen(t, packages), 3)
		djangotest.AssertEqual(t, nfkLen(t, packages.SelectRelated("screening")), 3)
		djangotest.AssertEqual(t, nfkLen(t, packages.SelectRelated("screening__movie")), 3)

		djangotest.AssertEqual(t, nfkValuesLen(t, packages), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__pk"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__pk"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__title"), 3)
		djangotest.AssertEqual(t, nfkValuesLen(t, packages, "screening__movie__pk", "screening__movie__title"), 3)

		djangotest.AssertEqual(t, nfkCount(t, packages.Filter("screening__movie", movie)), 1)
		djangotest.AssertEqual(t, nfkCount(t, packages.Exclude("screening__movie", movie)), 2)
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::DeeplyNestedForeignKeysTests.test_inheritance
func TestDeeplyNestedForeignKeysInheritance(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, director *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkEvent{})
		create(t, db, &nfkScreening{Movie: fkOf(movie)})
		events := orm.Query[nfkEvent](db)

		djangotest.AssertEqual(t, nfkLen(t, events), 2)
		djangotest.AssertEqual(t, nfkLen(t, events.SelectRelated("screening__movie__director")), 2)

		djangotest.AssertEqual(t, nfkValuesLen(t, events), 2)
		for _, fields := range [][]string{
			{"screening__movie__director__pk"},
			{"screening__movie__director__name"},
			{"screening__movie__director__pk", "screening__movie__director__name"},
			{"screening__movie__pk", "screening__movie__director__pk"},
			{"screening__movie__pk", "screening__movie__director__name"},
			{"screening__movie__title", "screening__movie__director__pk"},
			{"screening__movie__title", "screening__movie__director__name"},
		} {
			djangotest.AssertEqual(t, nfkValuesLen(t, events, fields...), 2)
		}

		djangotest.AssertEqual(t, nfkCount(t, events.Filter("screening__movie__director", director)), 1)
		djangotest.AssertEqual(t, nfkCount(t, events.Exclude("screening__movie__director", director)), 1)
	})
}

// Ported from Django: tests/nested_foreign_keys/tests.py::DeeplyNestedForeignKeysTests.test_explicit_ForeignKey
func TestDeeplyNestedForeignKeysExplicitForeignKey(t *testing.T) {
	nfkEach(t, func(t *testing.T, db *orm.DB, director *nfkPerson, movie *nfkMovie) {
		create(t, db, &nfkPackage{})
		screening := create(t, db, &nfkScreening{Movie: fkOf(movie)})
		create(t, db, &nfkPackage{Screening: fkOf(screening)})
		packages := orm.Query[nfkPackage](db)

		djangotest.AssertEqual(t, nfkLen(t, packages), 2)
		djangotest.AssertEqual(t, nfkLen(t, packages.SelectRelated("screening__movie__director")), 2)

		djangotest.AssertEqual(t, nfkValuesLen(t, packages), 2)
		for _, fields := range [][]string{
			{"screening__movie__director__pk"},
			{"screening__movie__director__name"},
			{"screening__movie__director__pk", "screening__movie__director__name"},
			{"screening__movie__pk", "screening__movie__director__pk"},
			{"screening__movie__pk", "screening__movie__director__name"},
			{"screening__movie__title", "screening__movie__director__pk"},
			{"screening__movie__title", "screening__movie__director__name"},
		} {
			djangotest.AssertEqual(t, nfkValuesLen(t, packages, fields...), 2)
		}

		djangotest.AssertEqual(t, nfkCount(t, packages.Filter("screening__movie__director", director)), 1)
		djangotest.AssertEqual(t, nfkCount(t, packages.Exclude("screening__movie__director", director)), 1)
	})
}
