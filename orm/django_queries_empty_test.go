package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ports of the tests of Django's tests/queries/tests.py on none() and on
// the ordered attribute of a queryset.

// qoTag is the Tag model of QuerysetOrderedTests, which Django orders by
// name.
type qoTag struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta orders the tags by name, as Django's Tag does.
func (qoTag) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// qoAnnotation is the Annotation model of QuerysetOrderedTests, which has no
// default ordering.
type qoAnnotation struct {
	ID   int64
	Name string `orm:"max_length=10"`
	Tag  orm.FK[qoTag]
}

// qoDB returns a database with the models of QuerysetOrderedTests.
func qoDB(t *testing.T) *orm.DB {
	t.Helper()
	return djangotest.NewDB(t, djangotest.App("queries", &qoTag{}, &qoAnnotation{}))
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_no_default_or_explicit_ordering
func TestQuerysetOrderedNoDefaultOrExplicitOrdering(t *testing.T) {
	db := qoDB(t)
	djangotest.AssertEqual(t, orm.Query[qoAnnotation](db).Ordered(), false)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_cleared_default_ordering
func TestQuerysetOrderedClearedDefaultOrdering(t *testing.T) {
	db := qoDB(t)
	djangotest.AssertEqual(t, orm.Query[qoTag](db).Ordered(), true)
	djangotest.AssertEqual(t, orm.Query[qoTag](db).OrderBy().Ordered(), false)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_explicit_ordering
func TestQuerysetOrderedExplicitOrdering(t *testing.T) {
	db := qoDB(t)
	djangotest.AssertEqual(t, orm.Query[qoAnnotation](db).OrderBy("id").Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_empty_queryset
func TestQuerysetOrderedEmptyQueryset(t *testing.T) {
	db := qoDB(t)
	djangotest.AssertEqual(t, orm.Query[qoAnnotation](db).None().Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_order_by_extra
func TestQuerysetOrderedOrderByExtra(t *testing.T) {
	db := qoDB(t)
	djangotest.AssertEqual(t, orm.Query[qoAnnotation](db).Extra(orm.Extra{OrderBy: []string{"id"}}).Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_annotated_ordering
//
// Annotation has no many-to-many notes here; the count of its tag stands in
// for the count of its notes.
func TestQuerysetOrderedAnnotatedOrdering(t *testing.T) {
	db := qoDB(t)
	qs := orm.Query[qoAnnotation](db).Annotate("num_notes", orm.Count("tag"))
	djangotest.AssertEqual(t, qs.Ordered(), false)
	djangotest.AssertEqual(t, qs.OrderBy("num_notes").Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_annotated_default_ordering
func TestQuerysetOrderedAnnotatedDefaultOrdering(t *testing.T) {
	db := qoDB(t)
	qs := orm.Query[qoTag](db).Annotate("num_notes", orm.Count("pk"))
	djangotest.AssertEqual(t, qs.Ordered(), false)
	djangotest.AssertEqual(t, qs.OrderBy("name").Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::QuerysetOrderedTests.test_annotated_values_default_ordering
func TestQuerysetOrderedAnnotatedValuesDefaultOrdering(t *testing.T) {
	db := qoDB(t)
	qs := orm.Query[qoTag](db).Values("name").Annotate("num_notes", orm.Count("pk"))
	djangotest.AssertEqual(t, qs.Ordered(), false)
	djangotest.AssertEqual(t, qs.OrderBy("name").Ordered(), true)
}

// Ported from Django: tests/queries/tests.py::Queries1Tests.test_ticket7235
//
// Go: Filter takes the condition of complex_filter, and Offset stands in for
// setting low_mark.
func TestQueriesTicket7235(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// An empty queryset doesn't raise errors if it is filtered.
		create(t, db, &qEaten{Meal: "m"})
		q := orm.Query[qEaten](db).None()
		meal := func(e qEaten) string { return e.Meal }
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertQuerySetEqual(t, q, []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Filter("meal", "m"), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Exclude("meal", "m"), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Filter("pk", 1), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.SelectRelated("food"), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Annotate(orm.Count("food")), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.OrderBy("meal", "food"), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Distinct(), []string{}, meal)
			foo := orm.Extra{Select: []orm.ExtraSelect{{Name: "foo", SQL: "1"}}}
			djangotest.AssertQuerySetEqual(t, q.Extra(foo), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Reverse(), []string{}, meal)
			_, err := q.Offset(1).Extra(foo).All(context.Background())
			assertErrorContains(t, err, "annot change a query once a slice has been taken")
			djangotest.AssertQuerySetEqual(t, q.Defer("meal"), []string{}, meal)
			djangotest.AssertQuerySetEqual(t, q.Only("meal"), []string{}, meal)
		})
	})
}

// Ported from Django: tests/queries/tests.py::EmptyQuerySetTests.test_emptyqueryset_values
func TestEmptyQuerySetValues(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		rows, err := orm.Query[qNumber](db).None().Values("num").OrderBy("num").All(context.Background())
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertEqual(t, len(rows), 0)
	})
}

// Ported from Django: tests/queries/tests.py::EmptyQuerySetTests.test_values_subquery
func TestEmptyQuerySetValuesSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &qNumber{Num: 1})
		numbers := orm.Query[qNumber](db)
		djangotest.AssertQuerySetEqual(t, numbers.Filter("pk__in", numbers.None().Values("pk")), []int64{}, qNumberNum)
		djangotest.AssertQuerySetEqual(t, numbers.Filter("pk__in", numbers.None().ValuesList("pk")), []int64{}, qNumberNum)
	})
}

// Ported from Django: tests/queries/tests.py::EmptyQuerySetTests.test_ticket_19151
func TestEmptyQuerySetTicket19151(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q := orm.Query[qAuthor](db).None()
		rows, err := q.Values().All(ctx)
		if err != nil {
			t.Fatalf("Values: %v", err)
		}
		djangotest.AssertEqual(t, len(rows), 0)
		tuples, err := q.ValuesList().All(ctx)
		if err != nil {
			t.Fatalf("ValuesList: %v", err)
		}
		djangotest.AssertEqual(t, len(tuples), 0)
	})
}
