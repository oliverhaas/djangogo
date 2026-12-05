package orm_test

import (
	"context"
	"fmt"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ports of ValuesQuerysetTests, QuerySetSupportsPythonIdioms and
// Queries2Tests to Queries6Tests in Django's tests/queries/tests.py.

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_duplicate_values_list
//
// Go: ValuesList takes keys, so the variant with F("num") twice has no
// counterpart.
func TestQueriesDuplicateValuesList(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &qNumber{Num: 72})
		value, err := orm.Query[qNumber](db).ValuesList("num", "num").Get(context.Background())
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertSequenceEqual(t, value, []any{int64(72), int64(72)})
	})
}

// qvEach runs fn on each database with the number of
// ValuesQuerysetTests.setUpTestData.
func qvEach(t *testing.T, fn func(t *testing.T, numbers *orm.QuerySet[qNumber])) {
	t.Helper()
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &qNumber{Num: 72})
		fn(t, orm.Query[qNumber](db))
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_values
func TestQueriesExtraValues(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{
			Select:       erSelect("value_plus_x", "num+?", "value_minus_x", "num-?"),
			SelectParams: []any{1, 2},
		}).OrderBy("value_minus_x")
		assertValues(t, qs.Values("num"), []map[string]any{{"num": int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_values_order_twice
//
// Go: OrderBy adds to the ordering, so the rows are ordered by both names.
func TestQueriesExtraValuesOrderTwice(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{Select: erSelect("value_plus_one", "num+1", "value_minus_one", "num-1")}).
			OrderBy("value_minus_one").OrderBy("value_plus_one")
		assertValues(t, qs.Values("num"), []map[string]any{{"num": int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_values_order_multiple
func TestQueriesExtraValuesOrderMultiple(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		// PostgreSQL doesn't allow constants in ORDER BY, so check for that.
		qs := numbers.Extra(orm.Extra{
			Select: erSelect("value_plus_one", "num+1", "value_minus_one", "num-1", "constant_value", "1"),
		}).OrderBy("value_plus_one", "value_minus_one", "constant_value")
		assertValues(t, qs.Values("num"), []map[string]any{{"num": int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_values_order_in_extra
//
// Go: a query reports its errors when it runs, so the port runs it.
func TestQueriesExtraValuesOrderInExtra(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{
			Select:  erSelect("value_plus_one", "num+1", "value_minus_one", "num-1"),
			OrderBy: []string{"value_minus_one"},
		})
		assertValues(t, qs.Values("num"), []map[string]any{{"num": int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_select_params_values_order_in_extra
func TestQueriesExtraSelectParamsValuesOrderInExtra(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{
			Select:       erSelect("value_plus_x", "num+?"),
			SelectParams: []any{1},
			OrderBy:      []string{"value_plus_x"},
		}).Filter("num", 72)
		assertValues(t, qs.Values("num"), []map[string]any{{"num": int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_multiple_select_params_values_order_by
func TestQueriesExtraMultipleSelectParamsValuesOrderBy(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{
			Select:       erSelect("value_plus_x", "num+?", "value_minus_x", "num-?"),
			SelectParams: []any{72, 72},
		}).OrderBy("value_minus_x").Filter("num", 1)
		assertValues(t, qs.Values("num"), []map[string]any{})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_extra_values_list
func TestQueriesExtraValuesList(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{Select: erSelect("value_plus_one", "num+1")}).OrderBy("value_plus_one")
		assertValuesList(t, qs.ValuesList("num"), [][]any{{int64(72)}})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_flat_extra_values_list
func TestQueriesFlatExtraValuesList(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		qs := numbers.Extra(orm.Extra{Select: erSelect("value_plus_one", "num+1")}).OrderBy("value_plus_one")
		assertFlat(t, qs.ValuesList("num"), []any{int64(72)})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_field_error_values_list
//
// Go: the error comes when the queryset runs.
func TestQueriesFieldErrorValuesList(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qTag](db).ValuesList("name__foo").All(context.Background())
		assertFieldError(t, err, "annot resolve keyword 'foo' into field. Join on 'name' not permitted.")
	})
}

// No Go counterpart: tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_flat,
// tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_bad_field_name, tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_with_fields,
// tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_without_fields
// and tests/queries/tests.py::ValuesQuerysetTests.test_named_values_pickle: a row of
// ValuesList is a []any, and Go has no named tuples.

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_expression_with_default_alias
//
// Go: a row of ValuesList has no names, so Values reads the values under
// the names that ValuesList gave them, Django's _fields.
func TestQueriesNamedValuesListExpressionWithDefaultAlias(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		expr := orm.Count("id")
		values, err := numbers.Annotate("id__count1", expr).ValuesList(expr, "id__count1").
			Values("id__count2", "id__count1").First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, values, map[string]any{"id__count2": int64(1), "id__count1": int64(1)})
	})
}

// Ported from Django: tests/queries/tests.py::ValuesQuerysetTests.test_named_values_list_expression
//
// Go: Values reads the values under the names that ValuesList gave them.
func TestQueriesNamedValuesListExpression(t *testing.T) {
	qvEach(t, func(t *testing.T, numbers *orm.QuerySet[qNumber]) {
		expr := orm.F("num").Add(1)
		values, err := numbers.Annotate("combinedexpression1", expr).ValuesList(expr, "combinedexpression1").
			Values("combinedexpression2", "combinedexpression1").First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, values, map[string]any{"combinedexpression2": int64(73), "combinedexpression1": int64(73)})
	})
}

// No Go counterpart: tests/model_utils/tests.py::NamedTupleClassTests.test_immutability:
// create_namedtuple_class builds the named tuples of named=True, and Go has
// no named tuples.

// qArticleName returns the name of an article.
func qArticleName(x qArticle) string { return x.Name }

// qSetUpArticles creates the rows of
// QuerySetSupportsPythonIdioms.setUpTestData.
func qSetUpArticles(t *testing.T, db *orm.DB) {
	t.Helper()
	someDate := time.Date(2014, 5, 16, 12, 1, 0, 0, time.UTC)
	for i := 1; i <= 7; i++ {
		create(t, db, &qArticle{Name: fmt.Sprintf("Article %d", i), Created: someDate})
	}
}

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_can_get_items_using_index_and_slice_notation
//
// Go: Offset and Limit are the slice.
func TestQueriesCanGetItemsUsingIndexAndSliceNotation(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpArticles(t, db)
		ordered := orm.Query[qArticle](db).OrderBy("name")
		djangotest.AssertEqual(t, mustAll(t, ordered.Limit(1))[0].Name, "Article 1")
		djangotest.AssertQuerySetEqual(t, ordered.Offset(1).Limit(2),
			[]string{"Article 2", "Article 3"}, qArticleName)
	})
}

// No Go counterpart: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_with_steps_can_be_used
// and tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_with_tests_is_not_lazy: Limit and Offset take no step;
// a loop over the rows picks every second one.

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_without_step_is_lazy
func TestQueriesSlicingWithoutStepIsLazy(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpArticles(t, db)
		djangotest.AssertNumQueries(t, db, 0, func() {
			orm.Query[qArticle](db).OrderBy("name").Offset(0).Limit(5)
		})
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_can_slice_again_after_slicing
//
// Go: Limit and Offset replace an earlier limit and offset, where Django
// counts the slice of a slice from the first slice. The cases whose Go form
// selects the same rows are ported: a second Limit inside the first, and
// an offset without a limit.
func TestQueriesSlicingCanSliceAgainAfterSlicing(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpArticles(t, db)
		ordered := orm.Query[qArticle](db).OrderBy("name")
		djangotest.AssertQuerySetEqual(t, ordered.Limit(5).Limit(2),
			[]string{"Article 1", "Article 2"}, qArticleName)
		// Using an offset without a limit is also possible.
		djangotest.AssertQuerySetEqual(t, ordered.Offset(5),
			[]string{"Article 6", "Article 7"}, qArticleName)
	})
}

// No Go counterpart: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_cannot_filter_queryset_once_sliced
// and tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_cannot_reorder_queryset_once_sliced: Limit and Offset
// set clauses of the one statement, not a slice of the rows, so a Filter or
// OrderBy after them applies before the limit, whatever the order of the
// calls.

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_negative_indexing_not_supported_for_single_element
//
// Go: Django's [-1] is Offset(-1).Limit(1), and the error comes when the
// queryset runs.
func TestQueriesSlicingNegativeIndexingNotSupportedForSingleElement(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qArticle](db).Offset(-1).Limit(1).All(context.Background())
		assertErrorContains(t, err, "egative indexing is not supported")
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_slicing_negative_indexing_not_supported_for_range
//
// Go: Django's [0:-5] is Limit(-5) and [-1:] is Offset(-1).
func TestQueriesSlicingNegativeIndexingNotSupportedForRange(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := orm.Query[qArticle](db).Limit(-5).All(ctx)
		assertErrorContains(t, err, "egative indexing is not supported")
		_, err = orm.Query[qArticle](db).Offset(-1).All(ctx)
		assertErrorContains(t, err, "egative indexing is not supported")
		_, err = orm.Query[qArticle](db).Values("name").Limit(-5).All(ctx)
		assertErrorContains(t, err, "egative indexing is not supported")
		_, err = orm.Query[qArticle](db).ValuesList("name").Offset(-1).All(ctx)
		assertErrorContains(t, err, "egative indexing is not supported")
	})
}

// No Go counterpart: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_invalid_index:
// Limit and Offset take ints, so a string index does not compile.

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_can_get_number_of_items_in_queryset_using_standard_len
func TestQueriesCanGetNumberOfItemsUsingLen(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpArticles(t, db)
		djangotest.AssertEqual(t, len(mustAll(t, orm.Query[qArticle](db).Filter("name__exact", "Article 1"))), 1)
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetSupportsPythonIdioms.test_can_combine_queries_using_and_and_or_operators
func TestQueriesCanCombineQueriesUsingAndAndOr(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUpArticles(t, db)
		s1 := orm.Query[qArticle](db).Filter("name__exact", "Article 1")
		s2 := orm.Query[qArticle](db).Filter("name__exact", "Article 2")
		djangotest.AssertQuerySetEqual(t, s1.Or(s2).OrderBy("name"),
			[]string{"Article 1", "Article 2"}, qArticleName)
		djangotest.AssertQuerySetEqual(t, s1.And(s2), []string{}, qArticleName)
	})
}

// qSetUp2 creates the rows of Queries2Tests.setUpTestData.
func qSetUp2(t *testing.T, db *orm.DB) {
	t.Helper()
	for _, n := range []int64{4, 8, 12} {
		create(t, db, &qNumber{Num: n})
	}
}

// Ported from Django: tests/queries/tests.py::Queries2Tests.test_ticket12239
func TestQueriesTicket12239(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp2(t, db)
		numbers := orm.Query[qNumber](db)
		check := func(key string, value any, want ...int64) {
			t.Helper()
			djangotest.AssertQuerySetEqual(t, numbers.Filter(key, value), want, qNumberNum, djangotest.Unordered())
		}
		// Custom lookups are registered to round float values correctly on
		// gte and lt IntegerField queries.
		check("num__gt", 11.9, 12)
		check("num__gt", 12)
		check("num__gt", 12.0)
		check("num__gt", 12.1)
		check("num__lt", 12, 4, 8)
		check("num__lt", 12.0, 4, 8)
		check("num__lt", 12.1, 4, 8, 12)
		check("num__gte", 11.9, 12)
		check("num__gte", 12, 12)
		check("num__gte", 12.0, 12)
		check("num__gte", 12.1)
		check("num__gte", 12.9)
		check("num__lte", 11.9, 4, 8)
		check("num__lte", 12, 4, 8, 12)
		check("num__lte", 12.0, 4, 8, 12)
		check("num__lte", 12.1, 4, 8, 12)
		check("num__lte", 12.9, 4, 8, 12)
	})
}

// Ported from Django: tests/queries/tests.py::Queries2Tests.test_ticket7759
//
// Go: Iterator is the result set that is read in part.
func TestQueriesTicket7759(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp2(t, db)
		ctx := context.Background()
		// Count should work with a partially read result set.
		numbers := orm.Query[qNumber](db)
		count := mustCount(t, numbers)
		run := func() bool {
			for _, err := range numbers.Iterator(ctx, 0) {
				if err != nil {
					t.Fatalf("Iterator: %v", err)
				}
				return mustCount(t, numbers) == count
			}
			return false
		}
		djangotest.AssertEqual(t, run(), true)
	})
}

// Ported from Django: tests/queries/tests.py::Queries3Tests.test_ticket7107
func TestQueriesTicket7107(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// This shouldn't create an infinite loop.
		djangotest.AssertQuerySetEqual(t, orm.Query[qValid](db), []string{},
			func(v qValid) string { return v.Valid })
	})
}

// Ported from Django: tests/queries/tests.py::Queries3Tests.test_datetimes_invalid_field
func TestQueriesDatetimesInvalidField(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// An error should be raised when DateTimes is passed the wrong type
		// of field.
		_, err := orm.Query[qItem](db).DateTimes(context.Background(), "name", "month", "ASC")
		assertErrorContains(t, err, "'name' isn't a DateField, TimeField, or DateTimeField")
	})
}

// No Go counterpart: tests/queries/tests.py::Queries3Tests.test_ticket22023:
// a Values or ValuesList queryset has no Only and no Defer method.

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket24525
func TestQueriesTicket24525(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp4(t, db)
		ctx := context.Background()
		tag := create(t, db, &qTag{})
		anth100 := create(t, db, &qNote{Note: "ANTH", Misc: "100", Tag: fkOf(tag)})
		math101 := create(t, db, &qNote{Note: "MATH", Misc: "101", Tag: fkOf(tag)})
		s1 := create(t, db, &qAnnotation{Name: "1", Tag: fkOf(tag)})
		s2 := create(t, db, &qAnnotation{Name: "2", Tag: fkOf(tag)})
		if err := orm.Many[qNote](db, s1, "notes").Set(ctx, []*qNote{math101, anth100}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if err := orm.Many[qNote](db, s2, "notes").Set(ctx, []*qNote{math101}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		result := orm.Related[qAnnotation](db, math101, "qannotation_set").And(
			orm.Related[qAnnotation](db, tag, "qannotation_set").Exclude("notes__in", []*qNote{anth100}))
		djangotest.AssertQuerySetEqual(t, result, []int64{s2.ID}, func(a qAnnotation) int64 { return a.ID })
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket11811
//
// Go: the error comes when the update runs, and the model name is that of
// the Go type.
func TestQueriesTicket11811(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp4(t, db)
		unsavedCategory := &qNamedCategory{Name: "Other"}
		_, err := orm.Query[qTag](db).Filter("name", "t1").Update(context.Background(), "category", unsavedCategory)
		assertErrorContains(t, err, "Unsaved model instance <qNamedCategory: Other> cannot be used in an ORM query.")
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket7095
func TestQueriesTicket7095(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp4(t, db)
		ctx := context.Background()
		t1 := mustGet(t, orm.Query[qTag](db), "name", "t1")
		// Updates that are filtered on the model being updated are somewhat
		// tricky in MySQL.
		create(t, db, &qManagedModel{Data: "mm1", Tag: fkOf(&t1), Public: true})
		n, err := qManagedObjects.Query(db).Update(ctx, "data", "mm")
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(1))

		// A values() or values_list() query across joined models must use
		// outer joins appropriately.
		assertFlat(t, orm.Query[qReport](db).ValuesList("creator__extra__info").OrderBy("name"),
			[]any{"e1", "e2", nil})

		// Similarly for select_related(), joins beyond an initial nullable
		// join must use outer joins so that all results are included.
		djangotest.AssertQuerySetEqual(t, orm.Query[qReport](db).SelectRelated("creator", "creator__extra").OrderBy("name"),
			[]string{"r1", "r2", "r3"}, qReportName)

		// When there are multiple paths to a table from another table, we
		// have to be careful not to accidentally reuse an inappropriate join
		// when using select_related(). We used to return the parent's Detail
		// record here by mistake.
		d1 := create(t, db, &qDetail{Data: "d1"})
		d2 := create(t, db, &qDetail{Data: "d2"})
		m1 := create(t, db, &qMember{Name: "m1", Details: o2oOf(d1)})
		m2 := create(t, db, &qMember{Name: "m2", Details: o2oOf(d2)})
		create(t, db, &qChild{Person: o2oOf(m2), Parent: fkOf(m1)})
		obj, err := orm.Related[qChild](db, m1, "children").SelectRelated("person__details").First(ctx)
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		person, ok := obj.Person.Object()
		if !ok {
			t.Fatal("the person is not loaded")
		}
		details, ok := person.Details.Object()
		if !ok {
			t.Fatal("the details are not loaded")
		}
		djangotest.AssertEqual(t, details.Data, "d2")
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_order_by_resetting
func TestQueriesOrderByResetting(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Calling OrderBy with no terms removes any existing ordering on the
		// model. But it should still be possible to add new ordering after
		// that.
		qs := orm.Query[qAuthor](db).OrderBy().OrderBy("name")
		if sql := qSelectSQL(t, qs); !strings.Contains(sql, "ORDER BY") {
			t.Errorf("no ORDER BY: %s", sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_filter_reverse_non_integer_pk
func TestQueriesFilterReverseNonIntegerPK(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp4(t, db)
		dateObj := create(t, db, &qDateTimePK{})
		extraObj := create(t, db, &qExtraInfo{Info: "extra", Date: fkOf(dateObj)})
		got := mustGet(t, orm.Query[qDateTimePK](db).Filter("qextrainfo", extraObj))
		if d := got.Date.Sub(dateObj.Date); d < -time.Microsecond || d > time.Microsecond {
			t.Errorf("date = %v, want %v", got.Date, dateObj.Date)
		}
	})
}

// qSetUp15316 creates the categories and items of the ticket15316 tests:
// an item of a simple category and two of special categories.
func qSetUp15316(t *testing.T, db *orm.DB) (ci1, ci2, ci3 *qCategoryItem) {
	t.Helper()
	c1 := create(t, db, &qSimpleCategory{Name: "category1"})
	c2 := create(t, db, &qSpecialCategory{qSimpleCategory: qSimpleCategory{Name: "named category1"}, SpecialName: "special1"})
	c3 := create(t, db, &qSpecialCategory{qSimpleCategory: qSimpleCategory{Name: "named category2"}, SpecialName: "special2"})
	ci1 = create(t, db, &qCategoryItem{Category: fkOf(c1)})
	ci2 = create(t, db, &qCategoryItem{Category: fkTo[qSimpleCategory](c2.ID)})
	ci3 = create(t, db, &qCategoryItem{Category: fkTo[qSimpleCategory](c3.ID)})
	return ci1, ci2, ci3
}

// qCategoryItemID returns the primary key of a category item.
func qCategoryItemID(x qCategoryItem) int64 { return x.ID }

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket15316_filter_false
func TestQueriesTicket15316FilterFalse(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, ci2, ci3 := qSetUp15316(t, db)
		qs := orm.Query[qCategoryItem](db).Filter("category__qspecialcategory__isnull", false)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(2))
		djangotest.AssertQuerySetEqual(t, qs, []int64{ci2.ID, ci3.ID}, qCategoryItemID, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket15316_exclude_false
func TestQueriesTicket15316ExcludeFalse(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ci1, _, _ := qSetUp15316(t, db)
		qs := orm.Query[qCategoryItem](db).Exclude("category__qspecialcategory__isnull", false)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
		djangotest.AssertQuerySetEqual(t, qs, []int64{ci1.ID}, qCategoryItemID)
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket15316_filter_true
func TestQueriesTicket15316FilterTrue(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ci1, _, _ := qSetUp15316(t, db)
		qs := orm.Query[qCategoryItem](db).Filter("category__qspecialcategory__isnull", true)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(1))
		djangotest.AssertQuerySetEqual(t, qs, []int64{ci1.ID}, qCategoryItemID)
	})
}

// Ported from Django: tests/queries/tests.py::Queries4Tests.test_ticket15316_exclude_true
func TestQueriesTicket15316ExcludeTrue(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		_, ci2, ci3 := qSetUp15316(t, db)
		qs := orm.Query[qCategoryItem](db).Exclude("category__qspecialcategory__isnull", true)
		djangotest.AssertEqual(t, mustCount(t, qs), int64(2))
		djangotest.AssertQuerySetEqual(t, qs, []int64{ci2.ID, ci3.ID}, qCategoryItemID, djangotest.Unordered())
	})
}

// qRankingRank returns the rank of a ranking.
func qRankingRank(x qRanking) int64 { return x.Rank }

// qGoodSQL is the Extra.Select SQL of Queries5Tests: 1 for a rank above 2,
// else 0.
const qGoodSQL = `case when "rank" > 2 then 1 else 0 end`

// qAnnotations returns the value of the annotation name of each row of qs.
func qAnnotations[T any](t *testing.T, qs *orm.QuerySet[T], name string) []any {
	t.Helper()
	rows, err := qs.AllAnnotated(context.Background())
	if err != nil {
		t.Fatalf("AllAnnotated: %v", err)
	}
	out := make([]any, len(rows))
	for i, r := range rows {
		out[i] = r.Annotations[name]
	}
	return out
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_ordering
//
// Go: the test database has no django_site table, so a qNumber table of one
// row takes its place in the Extra.Tables join.
func TestQueriesQueries5Ordering(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		rs := qSetUp5(t, db)
		rankings := orm.Query[qRanking](db)
		// Cross model ordering is possible in Meta, too.
		djangotest.AssertQuerySetEqual(t, rankings, []int64{3, 2, 1}, qRankingRank)
		djangotest.AssertQuerySetEqual(t, rankings.OrderBy("rank"), []int64{1, 2, 3}, qRankingRank)

		// Ordering of Extra pieces is possible, too, and you can mix extra
		// fields and model fields in the ordering.
		create(t, db, &qNumber{Num: 1})
		numbers := orm.Query[qNumber](db).Model().Table()
		djangotest.AssertQuerySetEqual(t, rankings.Extra(orm.Extra{
			Tables: []string{numbers}, OrderBy: []string{"-" + numbers + ".id", "rank"},
		}), []int64{1, 2, 3}, qRankingRank)

		qs := rankings.Extra(orm.Extra{Select: erSelect("good", qGoodSQL)})
		djangotest.AssertEqual(t, qAnnotations(t, qs.Extra(orm.Extra{OrderBy: []string{"-good"}}), "good"),
			[]any{int64(1), int64(0), int64(0)})
		djangotest.AssertQuerySetEqual(t, qs.Extra(orm.Extra{OrderBy: []string{"-good", "id"}}),
			[]int64{3, 2, 1}, qRankingRank)

		// Despite having some extra aliases in the query, we can still omit
		// them in a Values query.
		assertValues(t, qs.Values("id", "rank").OrderBy("id"), []map[string]any{
			{"id": rs[0].ID, "rank": int64(2)}, {"id": rs[1].ID, "rank": int64(1)}, {"id": rs[2].ID, "rank": int64(3)},
		})
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_ticket7256
func TestQueriesTicket7256(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp5(t, db)
		// An empty Values call includes all aliases, including those from
		// an Extra.
		qs := orm.Query[qRanking](db).Extra(orm.Extra{Select: erSelect("good", qGoodSQL)})
		dicts, err := qs.Values().OrderBy("id").All(context.Background())
		if err != nil {
			t.Fatalf("Values: %v", err)
		}
		for _, d := range dicts {
			delete(d, "id")
			delete(d, "author_id")
		}
		djangotest.AssertEqual(t, dicts, []map[string]any{
			{"good": int64(0), "rank": int64(2)},
			{"good": int64(0), "rank": int64(1)},
			{"good": int64(1), "rank": int64(3)},
		})
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_ticket7045
//
// Go: the qNumber table takes the place of django_site, and the queryset
// runs twice where Django compiles it twice.
func TestQueriesTicket7045(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp5(t, db)
		// Extra tables used to crash SQL construction on the second use.
		qs := orm.Query[qRanking](db).Extra(orm.Extra{Tables: []string{orm.Query[qNumber](db).Model().Table()}})
		mustAll(t, qs)
		mustAll(t, qs)
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_extra_select_literal_percent_s
//
// Go: the parameter placeholder of Extra is "?", not "%s", so a "%s" needs
// no escape, and a "?" inside a quoted string is no placeholder either.
func TestQueriesExtraSelectLiteralPercentS(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp5(t, db)
		notes := orm.Query[qNote](db)
		for sql, want := range map[string]string{
			`'%s'`:        "%s",
			`'%s bar %s'`: "%s bar %s",
			`'bar %s'`:    "bar %s",
			`'? bar ?'`:   "? bar ?",
		} {
			djangotest.AssertEqual(t, erFirst(t, notes.Extra(orm.Extra{Select: erSelect("foo", sql)}), "foo"), any(want))
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_extra_select_alias_sql_injection
func TestQueriesExtraSelectAliasSQLInjection(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		crafted := []string{`injected_name" from "queries_note"; --`}
		for c := range 32 {
			crafted = append(crafted, "name"+string(rune(c)))
		}
		for c := 0x7F; c < 0xA0; c++ {
			crafted = append(crafted, "name"+string(rune(c)))
		}
		for _, alias := range crafted {
			_, err := orm.Query[qNote](db).Extra(orm.Extra{Select: erSelect(alias, "1")}).All(context.Background())
			assertErrorContains(t, err, "column aliases cannot contain whitespace characters, hashes, "+
				"control characters, quotation marks, semicolons, or SQL comments")
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_queryset_reuse
func TestQueriesQuerySetReuse(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		rankings := qSetUp5(t, db)
		// Using querysets doesn't mutate aliases.
		authors := orm.Query[qAuthor](db).Filter(orm.Q("name", "a1").Or(orm.Q("name", "nonexistent")))
		got := mustGet(t, orm.Query[qRanking](db).Filter("author__in", authors))
		djangotest.AssertEqual(t, got.ID, rankings[2].ID)
		djangotest.AssertEqual(t, mustCount(t, authors), int64(1))
	})
}

// Ported from Django: tests/queries/tests.py::Queries5Tests.test_filter_unsaved_object
//
// Go: the error comes when the queryset runs.
func TestQueriesFilterUnsavedObject(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "odel instances passed to related filters must be saved"
		company := create(t, db, &qCompany{Name: "Django"})
		_, err := orm.Query[qEmployment](db).Filter("employer", &qCompany{Name: "unsaved"}).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[qEmployment](db).Filter("employer__in", []*qCompany{company, {Name: "unsaved"}}).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = orm.Query[qStaffUser](db).Filter("staff", &qStaff{Name: "unsaved"}).All(ctx)
		assertErrorContains(t, err, msg)
	})
}

// q6Fixture holds the rows of Queries6Tests.setUpTestData.
type q6Fixture struct {
	t1, t2, t3, t4, t5 *qTag
	ann1, ann2         *qAnnotation
}

// qSetUp6 creates the rows of Queries6Tests.setUpTestData.
func qSetUp6(t *testing.T, db *orm.DB) *q6Fixture {
	t.Helper()
	f := &q6Fixture{}
	generic := create(t, db, &qNamedCategory{Name: "Generic"})
	f.t1 = create(t, db, &qTag{Name: "t1", Category: fkTo[qNamedCategory](generic.ID)})
	f.t2 = create(t, db, &qTag{Name: "t2", Parent: fkOf(f.t1), Category: fkTo[qNamedCategory](generic.ID)})
	f.t3 = create(t, db, &qTag{Name: "t3", Parent: fkOf(f.t1)})
	f.t4 = create(t, db, &qTag{Name: "t4", Parent: fkOf(f.t3)})
	f.t5 = create(t, db, &qTag{Name: "t5", Parent: fkOf(f.t3)})
	n1 := create(t, db, &qNote{Note: "n1", Misc: "foo"})
	f.ann1 = create(t, db, &qAnnotation{Name: "a1", Tag: fkOf(f.t1)})
	qAdd(t, db, f.ann1, "notes", n1)
	f.ann2 = create(t, db, &qAnnotation{Name: "a2", Tag: fkOf(f.t4)})
	return f
}

// qAnnotationName returns the name of an annotation.
func qAnnotationName(x qAnnotation) string { return x.Name }

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_parallel_iterators
//
// Go: iter.Pull2 reads the two iterators of the queryset in turn.
func TestQueriesParallelIterators(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp6(t, db)
		ctx := context.Background()
		// Parallel iterators work.
		qs := orm.Query[qTag](db)
		next1, stop1 := iter.Pull2(qs.Iterator(ctx, 0))
		defer stop1()
		next2, stop2 := iter.Pull2(qs.Iterator(ctx, 0))
		defer stop2()
		name := func(next func() (qTag, error, bool)) string {
			t.Helper()
			tag, err, ok := next()
			if err != nil || !ok {
				t.Fatalf("next: %v, %v", err, ok)
			}
			return tag.Name
		}
		djangotest.AssertEqual(t, name(next1), "t1")
		djangotest.AssertEqual(t, name(next1), "t2")
		djangotest.AssertEqual(t, name(next2), "t1")
		djangotest.AssertEqual(t, name(next2), "t2")
		djangotest.AssertEqual(t, name(next2), "t3")
		djangotest.AssertEqual(t, name(next1), "t3")

		xs := orm.Query[qX](db)
		djangotest.AssertEqual(t, mustExists(t, xs), false)
		djangotest.AssertEqual(t, mustExists(t, xs), false)
	})
}

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_nested_queries_sql
func TestQueriesNestedQueriesSQL(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		// Nested queries should not evaluate the inner query as part of
		// constructing the SQL (so we should see a nested query here,
		// indicated by two "SELECT" calls).
		qs := orm.Query[qAnnotation](db).Filter("notes__in", orm.Query[qNote](db).Filter("note", "xyzzy"))
		djangotest.AssertEqual(t, strings.Count(qSelectSQL(t, qs), "SELECT"), 2)
	})
}

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_tickets_8921_9188
func TestQueriesTickets8921And9188(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp6(t, db)
		// Incorrect SQL was being generated for certain types of exclude()
		// queries that crossed multi-valued relations (#8921, #9188 and some
		// preemptively discovered cases).
		pointerID := func(x qPointerA) int64 { return x.ID }
		djangotest.AssertQuerySetEqual(t, orm.Query[qPointerA](db).Filter("connection__qpointerb__id", 1),
			[]int64{}, pointerID)
		djangotest.AssertQuerySetEqual(t, orm.Query[qPointerA](db).Exclude("connection__qpointerb__id", 1),
			[]int64{}, pointerID)

		tags := orm.Query[qTag](db)
		djangotest.AssertQuerySetEqual(t, tags.Exclude("children", nil), []string{"t1", "t3"}, qTagName)

		// This example is tricky because the parent could be NULL, so only
		// checking parents with annotations omits some results (tag t1, in
		// this case).
		djangotest.AssertQuerySetEqual(t, tags.Exclude("parent__qannotation__name", "a1"),
			[]string{"t1", "t4", "t5"}, qTagName)

		// The annotation->tag link is single values and tag->children links
		// is multi-valued. So we have to split the exclude filter in the
		// middle and then optimize the inner query without losing results.
		annotations := orm.Query[qAnnotation](db)
		djangotest.AssertQuerySetEqual(t, annotations.Exclude("tag__children__name", "t2"),
			[]string{f.ann2.Name}, qAnnotationName)

		// Nested queries are possible (although should be used with care,
		// since they have performance problems on backends like MySQL.
		djangotest.AssertQuerySetEqual(t,
			annotations.Filter("notes__in", orm.Query[qNote](db).Filter("note", "n1")),
			[]string{f.ann1.Name}, qAnnotationName)
	})
}

// No Go counterpart: tests/queries/tests.py::Queries6Tests.test_ticket3739:
// every QuerySet method returns a new queryset, and All runs the query
// instead of copying it.

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_multiple_columns_with_the_same_name_slice
func TestQueriesMultipleColumnsWithTheSameNameSlice(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp6(t, db)
		tags := orm.Query[qTag](db)
		assertValuesList(t, tags.OrderBy("name").ValuesList("name", "category__name").Limit(2),
			[][]any{{"t1", "Generic"}, {"t2", "Generic"}})
		djangotest.AssertQuerySetEqual(t, tags.OrderBy("name").SelectRelated("category").Limit(2),
			[]string{"t1", "t2"}, qTagName)
		assertValuesList(t, tags.OrderBy("-name").ValuesList("name", "parent__name").Limit(2),
			[][]any{{"t5", "t3"}, {"t4", "t3"}})
		djangotest.AssertQuerySetEqual(t, tags.OrderBy("-name").SelectRelated("parent").Limit(2),
			[]string{"t5", "t4"}, qTagName)
	})
}

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_col_alias_quoted
func TestQueriesColAliasQuoted(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		qSetUp6(t, db)
		capture := djangotest.CaptureQueries(db)
		got, err := orm.Query[qTag](db).Values("parent").
			Annotate("tag_per_parent", orm.Count("pk")).
			Aggregate(context.Background(), orm.Max("tag_per_parent"))
		capture.Stop()
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		djangotest.AssertEqual(t, fmt.Sprint(got["tag_per_parent__max"]), "2")
		queries := capture.Queries()
		if len(queries) == 0 {
			t.Fatal("no query ran")
		}
		if sql := queries[0].SQL; !strings.Contains(sql, `AS "parent"`) {
			t.Errorf(`no AS "parent": %s`, sql)
		}
	})
}

// Ported from Django: tests/queries/tests.py::Queries6Tests.test_xor_subquery
//
// Go: Django's Exists(...) ^ Exists(...) is the Xor of the conditions of
// the two expressions.
func TestQueriesXorSubquery(t *testing.T) {
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		f := qSetUp6(t, db)
		tags := orm.Query[qTag](db)
		djangotest.AssertQuerySetEqual(t,
			tags.Filter(orm.Q(orm.Exists(tags.Filter("id", orm.OuterRef("id"), "name", "t3"))).Xor(
				orm.Q(orm.Exists(tags.Filter("id", orm.OuterRef("id"), "parent", f.t1))))),
			[]string{"t2"}, qTagName)
	})
}
