package orm_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The ports of Django's tests/queries/test_qs_combinators.py.

// qcEach runs fn on every database with the numbers of Django's
// QuerySetSetOperationTests.setUpTestData: num 0 to 9, other_num 10 - num.
func qcEach(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, qModels(), func(t *testing.T, db *orm.DB) {
		nums := make([]*qNumber, 10)
		for i := range nums {
			nums[i] = &qNumber{Num: int64(i), OtherNum: int64(10 - i)}
		}
		must(t, orm.Query[qNumber](db).BulkCreate(context.Background(), nums))
		fn(t, db)
	})
}

// qcNumbers is Django's assertNumbersEqual: the num of each row of qs.
func qcNumbers(t *testing.T, qs *orm.QuerySet[qNumber], want []int64, ordered bool) {
	t.Helper()
	if ordered {
		djangotest.AssertQuerySetEqual(t, qs, want, qNumberNum)
		return
	}
	djangotest.AssertQuerySetEqual(t, qs, want, qNumberNum, djangotest.Unordered())
}

// qcSlicing reports Django's supports_slicing_ordering_in_compound.
func qcSlicing(db *orm.DB) bool {
	fd, ok := db.Dialect().(orm.FeatureDialect)
	return ok && fd.Features().SlicingOrderingInCompound
}

// qcFlat returns the values of the single key of vl.
func qcFlat(t *testing.T, vl *orm.ValuesListQuerySet) []any {
	t.Helper()
	vals, err := vl.Flat(context.Background())
	if err != nil {
		t.Fatalf("Flat: %v", err)
	}
	return vals
}

// qcLists returns the rows of vl.
func qcLists(t *testing.T, vl *orm.ValuesListQuerySet) [][]any {
	t.Helper()
	rows, err := vl.All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	return rows
}

// qcMaps returns the rows of vs.
func qcMaps(t *testing.T, vs *orm.ValuesQuerySet) []map[string]any {
	t.Helper()
	rows, err := vs.All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	return rows
}

// qcOne returns the single row of rows, Django's get() on a values queryset.
func qcOne[R any](t *testing.T, rows []R) R {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %v", len(rows), rows)
	}
	return rows[0]
}

// qcCombinators are the combinators that every dialect has, by Django's
// name, each with a function that applies it to qs and others.
var qcCombinators = []struct {
	name    string
	combine func(qs *orm.QuerySet[qNumber], others ...orm.AnyQuerySet) *orm.QuerySet[qNumber]
}{
	{"union", (*orm.QuerySet[qNumber]).Union},
	{"difference", (*orm.QuerySet[qNumber]).Difference},
	{"intersection", (*orm.QuerySet[qNumber]).Intersection},
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_simple_union
func TestQuerySetSetOperationSimpleUnion(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1)
		qs2 := numbers.Filter("num__gte", 8)
		qs3 := numbers.Filter("num", 5)
		qcNumbers(t, qs1.Union(qs2, qs3), []int64{0, 1, 5, 8, 9}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_simple_intersection
func TestQuerySetSetOperationSimpleIntersection(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 5)
		qs2 := numbers.Filter("num__gte", 5)
		qs3 := numbers.Filter("num__gte", 4, "num__lte", 6)
		qcNumbers(t, qs1.Intersection(qs2, qs3), []int64{5}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_intersection_with_values
func TestQuerySetSetOperationIntersectionWithValues(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "a", Order: 2})
		qs1 := orm.Query[qReservedName](db)
		reserved := qcOne(t, qcMaps(t, qs1.Intersection(qs1).Values("name", "order", "id")))
		if reserved["name"] != "a" || reserved["order"] != int64(2) {
			t.Errorf("values = %v, want name a and order 2", reserved)
		}
		row := qcOne(t, qcLists(t, qs1.Intersection(qs1).ValuesList("name", "order", "id")))
		djangotest.AssertSequenceEqual(t, row[:2], []any{"a", int64(2)})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_simple_difference
func TestQuerySetSetOperationSimpleDifference(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 5)
		qs2 := numbers.Filter("num__lte", 4)
		qcNumbers(t, qs1.Difference(qs2), []int64{5}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_distinct
func TestQuerySetSetOperationUnionDistinct(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		qs2 := orm.Query[qNumber](db)
		if n := len(mustAll(t, qs1.UnionAll(qs2))); n != 20 {
			t.Errorf("UnionAll: %d rows, want 20", n)
		}
		if n := len(mustAll(t, qs1.Union(qs2))); n != 10 {
			t.Errorf("Union: %d rows, want 10", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_none
func TestQuerySetSetOperationUnionNone(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs3 := numbers.Filter("num__lte", 1).Union(numbers.Filter("num__gte", 8))
		qcNumbers(t, qs3.None(), []int64{}, true)
		qcNumbers(t, qs3, []int64{0, 1, 8, 9}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_none_slice
func TestQuerySetSetOperationUnionNoneSlice(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs3 := numbers.Filter("num__lte", 0).Union(numbers.None())
		qcNumbers(t, qs3.Limit(1), []int64{0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_empty_slice
func TestQuerySetSetOperationUnionEmptySlice(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qcNumbers(t, numbers.Union().Limit(1), []int64{0}, true)
		qs := numbers.UnionAll()
		qcNumbers(t, qs.Limit(1), []int64{0}, true)
		qcNumbers(t, qs.OrderBy("num").Offset(0), []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_all_none_slice
func TestQuerySetSetOperationUnionAllNoneSlice(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db).Filter("id__in", []int64{})
		djangotest.AssertNumQueries(t, db, 0, func() {
			qcNumbers(t, qs.Union(qs), []int64{}, true)
			qcNumbers(t, qs.Union(qs).Limit(0), []int64{}, true)
		})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_empty_filter_slice
func TestQuerySetSetOperationUnionEmptyFilterSlice(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs3 := numbers.Filter("num__lte", 0).Union(numbers.Filter("pk__in", []int64{}))
		qcNumbers(t, qs3.Limit(1), []int64{0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_slice_compound_empty
func TestQuerySetSetOperationUnionSliceCompoundEmpty(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if !qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		numbers := orm.Query[qNumber](db)
		qs3 := numbers.Filter("num__lte", 0).Limit(1).Union(numbers.None())
		qcNumbers(t, qs3.Limit(1), []int64{0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_combined_slice_compound_empty
func TestQuerySetSetOperationUnionCombinedSliceCompoundEmpty(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if !qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		numbers := orm.Query[qNumber](db)
		qs3 := numbers.Filter("num__lte", 2).Limit(3).Union(numbers.None())
		qcNumbers(t, qs3.OrderBy("num").Offset(2).Limit(1), []int64{2}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_slice_index
func TestQuerySetSetOperationUnionSliceIndex(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qCelebrity{Name: "Famous"})
		c1 := create(t, db, &qCelebrity{Name: "Very famous"})
		celebrities := orm.Query[qCelebrity](db)
		combined := celebrities.Filter("name", "nonexistent").Union(celebrities).OrderBy("name")
		got := qcOne(t, mustAll(t, combined.Offset(1).Limit(1)))
		if got != *c1 {
			t.Errorf("combined[1] = %+v, want %+v", got, *c1)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_order_with_null_first_last
func TestQuerySetSetOperationUnionOrderWithNullFirstLast(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		numbers := orm.Query[qNumber](db)
		if _, err := numbers.Filter("other_num", 5).Update(ctx, "other_num", nil); err != nil {
			t.Fatal(err)
		}
		qs3 := numbers.Filter("num__lte", 1).Union(numbers.Filter("num__gte", 2))
		djangotest.AssertSequenceEqual(t,
			qcFlat(t, qs3.OrderBy(orm.F("other_num").Asc().NullsFirst()).ValuesList("other_num")),
			[]any{nil, int64(1), int64(2), int64(3), int64(4), int64(6), int64(7), int64(8), int64(9), int64(10)})
		djangotest.AssertSequenceEqual(t,
			qcFlat(t, qs3.OrderBy(orm.F("other_num").Asc().NullsLast()).ValuesList("other_num")),
			[]any{int64(1), int64(2), int64(3), int64(4), int64(6), int64(7), int64(8), int64(9), int64(10), nil})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_nested
func TestQuerySetSetOperationUnionNested(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		qs2 := qs1.Union(qs1)
		qcNumbers(t, qs1.Union(qs2), []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_intersection_with_empty_qs
func TestQuerySetSetOperationIntersectionWithEmptyQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		qs2 := qs1.None()
		qs3 := qs1.Filter("pk__in", []int64{})
		for i, qs := range []*orm.QuerySet[qNumber]{
			qs1.Intersection(qs2), qs1.Intersection(qs3), qs2.Intersection(qs1),
			qs3.Intersection(qs1), qs2.Intersection(qs2), qs3.Intersection(qs3),
		} {
			if n := len(mustAll(t, qs)); n != 0 {
				t.Errorf("intersection %d: %d rows, want 0", i, n)
			}
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_difference_with_empty_qs
func TestQuerySetSetOperationDifferenceWithEmptyQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		qs2 := qs1.None()
		qs3 := qs1.Filter("pk__in", []int64{})
		for i, c := range []struct {
			qs   *orm.QuerySet[qNumber]
			want int
		}{
			{qs1.Difference(qs2), 10},
			{qs1.Difference(qs3), 10},
			{qs2.Difference(qs1), 0},
			{qs3.Difference(qs1), 0},
			{qs2.Difference(qs2), 0},
			{qs3.Difference(qs3), 0},
		} {
			if n := len(mustAll(t, c.qs)); n != c.want {
				t.Errorf("difference %d: %d rows, want %d", i, n, c.want)
			}
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_difference_with_values
func TestQuerySetSetOperationDifferenceWithValues(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "a", Order: 2})
		qs1 := orm.Query[qReservedName](db)
		qs2 := qs1.None()
		reserved := qcOne(t, qcMaps(t, qs1.Difference(qs2).Values("name", "order", "id")))
		if reserved["name"] != "a" || reserved["order"] != int64(2) {
			t.Errorf("values = %v, want name a and order 2", reserved)
		}
		row := qcOne(t, qcLists(t, qs1.Difference(qs2).ValuesList("name", "order", "id")))
		djangotest.AssertSequenceEqual(t, row[:2], []any{"a", int64(2)})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_empty_qs
func TestQuerySetSetOperationUnionWithEmptyQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		qs2 := qs1.None()
		qs3 := qs1.Filter("pk__in", []int64{})
		for i, c := range []struct {
			qs   *orm.QuerySet[qNumber]
			want int
		}{
			{qs1.Union(qs2), 10},
			{qs2.Union(qs1), 10},
			{qs1.Union(qs3), 10},
			{qs3.Union(qs1), 10},
			{qs2.Union(qs1, qs1, qs1), 10},
			{qs2.UnionAll(qs1, qs1), 20},
			{qs2.Union(qs2), 0},
			{qs3.Union(qs3), 0},
		} {
			if n := len(mustAll(t, c.qs)); n != c.want {
				t.Errorf("union %d: %d rows, want %d", i, n, c.want)
			}
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_empty_qs_union_with_ordered_qs
func TestQuerySetSetOperationEmptyQsUnionWithOrderedQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db).OrderBy("num")
		qs2 := orm.Query[qNumber](db).None().Union(qs1).OrderBy("num")
		djangotest.AssertSequenceEqual(t, mustAll(t, qs2), mustAll(t, qs1))
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_limits
func TestQuerySetSetOperationLimits(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs1 := orm.Query[qNumber](db)
		if n := len(mustAll(t, qs1.Union(qs1).Limit(2))); n != 2 {
			t.Errorf("%d rows, want 2", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_ordering
func TestQuerySetSetOperationOrdering(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1)
		qs2 := numbers.Filter("num__gte", 2, "num__lte", 3)
		qcNumbers(t, qs1.Union(qs2).OrderBy("-num"), []int64{3, 2, 1, 0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_ordering_by_alias
func TestQuerySetSetOperationOrderingByAlias(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1).Annotate("alias", orm.F("num")).Values("alias")
		qs2 := numbers.Filter("num__gte", 2, "num__lte", 3).Annotate("alias", orm.F("num")).Values("alias")
		rows := qcMaps(t, qs1.Union(qs2).OrderBy("-alias"))
		got := make([]any, 0, len(rows))
		for _, row := range rows {
			got = append(got, row["alias"])
		}
		djangotest.AssertSequenceEqual(t, got, []any{int64(3), int64(2), int64(1), int64(0)})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_ordering_by_f_expression
func TestQuerySetSetOperationOrderingByFExpression(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1)
		qs2 := numbers.Filter("num__gte", 2, "num__lte", 3)
		qcNumbers(t, qs1.Union(qs2).OrderBy(orm.F("num").Desc()), []int64{3, 2, 1, 0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_ordering_by_f_expression_and_alias
func TestQuerySetSetOperationOrderingByFExpressionAndAlias(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1).Annotate("alias", orm.F("other_num")).Values("alias")
		qs2 := numbers.Filter("num__gte", 2, "num__lte", 3).Annotate("alias", orm.F("other_num")).Values("alias")
		aliases := func(vs *orm.ValuesQuerySet) []any {
			rows := qcMaps(t, vs)
			out := make([]any, 0, len(rows))
			for _, row := range rows {
				out = append(out, row["alias"])
			}
			return out
		}
		djangotest.AssertSequenceEqual(t, aliases(qs1.Union(qs2).OrderBy(orm.F("alias").Desc())),
			[]any{int64(10), int64(9), int64(8), int64(7)})
		create(t, db, &qNumber{Num: -1})
		if _, err := numbers.Filter("num", -1).Update(context.Background(), "other_num", nil); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertSequenceEqual(t, aliases(qs1.Union(qs2).OrderBy(orm.F("alias").Desc().NullsLast())),
			[]any{int64(10), int64(9), int64(8), int64(7), nil})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_values
func TestQuerySetSetOperationUnionWithValues(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "a", Order: 2})
		qs1 := orm.Query[qReservedName](db)
		reserved := qcOne(t, qcMaps(t, qs1.Union(qs1).Values("name", "order", "id")))
		if reserved["name"] != "a" || reserved["order"] != int64(2) {
			t.Errorf("values = %v, want name a and order 2", reserved)
		}
		row := qcOne(t, qcLists(t, qs1.Union(qs1).ValuesList("name", "order", "id")))
		djangotest.AssertSequenceEqual(t, row[:2], []any{"a", int64(2)})
		// The list of columns can be changed.
		row = qcOne(t, qcLists(t, qs1.Union(qs1).ValuesList("order")))
		djangotest.AssertSequenceEqual(t, row, []any{int64(2)})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_two_annotated_values_list
func TestQuerySetSetOperationUnionWithTwoAnnotatedValuesList(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num", 1).Annotate("count", orm.Value(0)).ValuesList("num", "count")
		qs2 := numbers.Filter("num", 2).Values("pk").
			Annotate("count", orm.F("num")).
			Annotate("num", orm.Value(1)).
			Values("num", "count")
		djangotest.AssertSequenceEqual(t, qcLists(t, qs1.Union(qs2)),
			[][]any{{int64(1), int64(0)}, {int64(1), int64(2)}}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_field_and_annotation_values
func TestQuerySetSetOperationUnionWithFieldAndAnnotationValues(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num", 1).Annotate("zero", orm.Value(0)).ValuesList("num", "zero")
		qs2 := numbers.Filter("num", 2).Annotate("zero", orm.Value(0)).ValuesList("zero", "num")
		djangotest.AssertSequenceEqual(t, qcLists(t, qs1.Union(qs2)),
			[][]any{{int64(1), int64(0)}, {int64(0), int64(2)}}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_extra_and_values_list
func TestQuerySetSetOperationUnionWithExtraAndValuesList(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num", 1).
			Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "count", SQL: "0"}}}).
			ValuesList("num", "count")
		qs2 := numbers.Filter("num", 2).Extra(orm.Extra{Select: []orm.ExtraSelect{{Name: "count", SQL: "1"}}})
		djangotest.AssertSequenceEqual(t, qcLists(t, qs1.Union(qs2)),
			[][]any{{int64(1), int64(0)}, {int64(2), int64(1)}}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_values_list_on_annotated_and_unannotated
func TestQuerySetSetOperationUnionWithValuesListOnAnnotatedAndUnannotated(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "rn1", Order: 1})
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Annotate("has_reserved_name",
			orm.Exists(orm.Query[qReservedName](db).Filter("order", orm.OuterRef("num")))).
			Filter("has_reserved_name", true)
		qs2 := numbers.Filter("num", 9)
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs1.Union(qs2).ValuesList("num")),
			[]any{int64(1), int64(9)}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_values_list_and_order
func TestQuerySetSetOperationUnionWithValuesListAndOrder(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		names := orm.Query[qReservedName](db)
		must(t, names.BulkCreate(context.Background(), []*qReservedName{
			{Name: "rn1", Order: 7}, {Name: "rn2", Order: 5}, {Name: "rn0", Order: 6}, {Name: "rn9", Order: -1},
		}))
		unionQS := names.Filter("order__gte", 6).Union(names.Filter("order__lte", 5))
		for _, c := range []struct {
			name string
			vl   *orm.ValuesListQuerySet
			want []any
		}{
			// Order by a single column.
			{"-pk then values", unionQS.OrderBy("-pk").ValuesList("order"), []any{int64(-1), int64(6), int64(5), int64(7)}},
			{"pk then values", unionQS.OrderBy("pk").ValuesList("order"), []any{int64(7), int64(5), int64(6), int64(-1)}},
			{"values then -pk", unionQS.ValuesList("order").OrderBy("-pk"), []any{int64(-1), int64(6), int64(5), int64(7)}},
			{"values then pk", unionQS.ValuesList("order").OrderBy("pk"), []any{int64(7), int64(5), int64(6), int64(-1)}},
			// Order by multiple columns.
			{
				"-name, pk then values", unionQS.OrderBy("-name", "pk").ValuesList("order"),
				[]any{int64(-1), int64(5), int64(7), int64(6)},
			},
			{
				"values then -name, pk", unionQS.ValuesList("order").OrderBy("-name", "pk"),
				[]any{int64(-1), int64(5), int64(7), int64(6)},
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				djangotest.AssertSequenceEqual(t, qcFlat(t, c.vl), c.want)
			})
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_values_list_and_order_on_annotation
func TestQuerySetSetOperationUnionWithValuesListAndOrderOnAnnotation(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Annotate("annotation", orm.Value(-1), "multiplier", orm.F("annotation")).Filter("num__gte", 6)
		qs2 := numbers.Annotate("annotation", orm.Value(2), "multiplier", orm.F("annotation")).Filter("num__lte", 5)
		want := []any{int64(6), int64(7), int64(8), int64(9), int64(0), int64(1), int64(2), int64(3), int64(4), int64(5)}
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs1.Union(qs2).OrderBy("annotation", "num").ValuesList("num")), want)
		rows := qcMaps(t, qs1.Union(qs2).OrderBy(orm.F("annotation").Mul(orm.F("multiplier")), "num").Values("num"))
		got := make([]any, 0, len(rows))
		for _, row := range rows {
			got = append(got, row["num"])
		}
		djangotest.AssertSequenceEqual(t, got, want)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_order_by_annotation_transform
func TestQuerySetSetOperationOrderByAnnotationTransform(t *testing.T) {
	mod2 := func(arg any) orm.Expr { return orm.Mod(arg, 2) }
	t.Cleanup(orm.RegisterTransform(orm.KindInt, "mod2", mod2))
	t.Cleanup(orm.RegisterTransform(orm.KindBigInt, "mod2", mod2))
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Annotate("annotation", orm.Value(1))
		qs2 := numbers.Annotate("annotation", orm.Value(2))
		_, err := qs1.Union(qs2).OrderBy("annotation__mod2").All(context.Background())
		assertErrorContains(t, err, "ordering combined queries by transforms is not implemented")
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_select_related_and_order
func TestQuerySetSetOperationUnionWithSelectRelatedAndOrder(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		e1 := create(t, db, &qExtraInfo{Value: 7, Info: "e1"})
		a1 := create(t, db, &qAuthor{Name: "a1", Num: 1, Extra: fkOf(e1)})
		a2 := create(t, db, &qAuthor{Name: "a2", Num: 3, Extra: fkOf(e1)})
		create(t, db, &qAuthor{Name: "a3", Num: 2, Extra: fkOf(e1)})
		base := orm.Query[qAuthor](db).SelectRelated("extra").OrderBy()
		got := mustAll(t, base.Filter("name", "a1").Union(base.Filter("name", "a2")).OrderBy("pk"))
		djangotest.AssertSequenceEqual(t, qcAuthorIDs(got), []int64{a1.ID, a2.ID})
		for _, a := range got {
			if extra, ok := a.Extra.Object(); !ok || extra.Info != "e1" {
				t.Errorf("author %s: extra = %+v, %v, want e1 loaded", a.Name, extra, ok)
			}
		}
	})
}

// qcAuthorIDs returns the primary keys of authors.
func qcAuthorIDs(authors []qAuthor) []int64 {
	ids := make([]int64, len(authors))
	for i, a := range authors {
		ids[i] = a.ID
	}
	return ids
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_select_related_and_first
//
// Django runs it where supports_slicing_ordering_in_compound holds; the
// statement is valid on SQLite as well, so it runs on every database here.
func TestQuerySetSetOperationUnionWithSelectRelatedAndFirst(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		e1 := create(t, db, &qExtraInfo{Value: 7, Info: "e1"})
		a1 := create(t, db, &qAuthor{Name: "a1", Num: 1, Extra: fkOf(e1)})
		create(t, db, &qAuthor{Name: "a2", Num: 3, Extra: fkOf(e1)})
		base := orm.Query[qAuthor](db).SelectRelated("extra").OrderBy()
		first, err := base.Filter("name", "a1").Union(base.Filter("name", "a2")).OrderBy("name").First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if first.ID != a1.ID {
			t.Errorf("first = %s, want a1", first.Name)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_with_first
func TestQuerySetSetOperationUnionWithFirst(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		e1 := create(t, db, &qExtraInfo{Value: 7, Info: "e1"})
		a1 := create(t, db, &qAuthor{Name: "a1", Num: 1, Extra: fkOf(e1)})
		base := orm.Query[qAuthor](db).OrderBy()
		first, err := base.Filter("name", "a1").Union(base.Filter("name", "a2")).First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if first.ID != a1.ID {
			t.Errorf("first = %s, want a1", first.Name)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_multiple_models_with_values_list_and_order
func TestQuerySetSetOperationUnionMultipleModelsWithValuesListAndOrder(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		reserved := create(t, db, &qReservedName{Name: "rn1", Order: 0})
		qs1 := orm.Query[qCelebrity](db)
		qs2 := orm.Query[qReservedName](db)
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs1.Union(qs2).OrderBy("name").ValuesList("pk")),
			[]any{reserved.ID})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_multiple_models_with_values_list_and_order_by_extra_select
func TestQuerySetSetOperationUnionMultipleModelsWithValuesListAndOrderByExtraSelect(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		reserved := create(t, db, &qReservedName{Name: "rn1", Order: 0})
		extra := orm.Extra{Select: []orm.ExtraSelect{{Name: "extra_name", SQL: "name"}}}
		qs1 := orm.Query[qCelebrity](db).Extra(extra)
		qs2 := orm.Query[qReservedName](db).Extra(extra)
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs1.Union(qs2).OrderBy("extra_name").ValuesList("pk")),
			[]any{reserved.ID})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_multiple_models_with_values_list_and_annotations
func TestQuerySetSetOperationUnionMultipleModelsWithValuesListAndAnnotations(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "rn1", Order: 10})
		create(t, db, &qCelebrity{Name: "c1"})
		qs1 := orm.Query[qReservedName](db).Annotate("row_type", orm.Value("rn")).ValuesList("name", "order", "row_type")
		qs2 := orm.Query[qCelebrity](db).Annotate("row_type", orm.Value("cb"), "order", orm.Value(-10)).
			ValuesList("name", "order", "row_type")
		djangotest.AssertSequenceEqual(t, qcLists(t, qs1.Union(qs2).OrderBy("order")),
			[][]any{{"c1", int64(-10), "cb"}, {"rn1", int64(10), "rn"}})
	})
}

// qcGenX and qcGenY are the datetimes of the tests of a union of a model
// field and an annotation of datetimes.
var (
	qcGenX = time.Date(1966, 6, 6, 0, 0, 0, 0, time.UTC)
	qcGenY = time.Date(1991, 10, 10, 0, 0, 0, 0, time.UTC)
)

// qcDateTime is the output field of the Cast of the datetime tests.
var qcDateTime = orm.Field{Kind: orm.KindDateTime}

// qcTime returns v as a time in UTC, so that the rows compare with
// reflect.DeepEqual.
func qcTime(t *testing.T, v any) any {
	t.Helper()
	tm, ok := v.(time.Time)
	if !ok {
		t.Errorf("value %v (%T) is not a time.Time", v, v)
		return v
	}
	return tm.UTC()
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_multiple_models_with_values_list_and_datetime_annotations
func TestQuerySetSetOperationUnionMultipleModelsWithValuesListAndDatetimeAnnotations(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qArticle{Name: "Bellatrix", Created: qcGenX})
		qs1 := orm.Query[qArticle](db).Annotate("order", orm.Value(1)).ValuesList("name", "created", "order")
		create(t, db, &qReservedName{Name: "Rigel", Order: 2})
		qs2 := orm.Query[qReservedName](db).Annotate("created", orm.Cast(orm.Value(qcGenY), qcDateTime)).
			ValuesList("name", "created", "order")
		rows := qcLists(t, qs1.Union(qs2).OrderBy("order"))
		for _, row := range rows {
			row[1] = qcTime(t, row[1])
		}
		djangotest.AssertSequenceEqual(t, rows, [][]any{{"Bellatrix", qcGenX, int64(1)}, {"Rigel", qcGenY, int64(2)}})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_multiple_models_with_values_and_datetime_annotations
func TestQuerySetSetOperationUnionMultipleModelsWithValuesAndDatetimeAnnotations(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qArticle{Name: "Bellatrix", Created: qcGenX})
		qs1 := orm.Query[qArticle](db).Annotate("order", orm.Value(1)).Values("name", "created", "order")
		create(t, db, &qReservedName{Name: "Rigel", Order: 2})
		qs2 := orm.Query[qReservedName](db).Annotate("created", orm.Cast(orm.Value(qcGenY), qcDateTime)).
			Values("name", "created", "order")
		rows := qcMaps(t, qs1.Union(qs2).OrderBy("order"))
		for _, row := range rows {
			row["created"] = qcTime(t, row["created"])
		}
		djangotest.AssertSequenceEqual(t, rows, []map[string]any{
			{"name": "Bellatrix", "created": qcGenX, "order": int64(1)},
			{"name": "Rigel", "created": qcGenY, "order": int64(2)},
		})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_in_subquery
func TestQuerySetSetOperationUnionInSubquery(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		names := orm.Query[qReservedName](db)
		must(t, names.BulkCreate(context.Background(), []*qReservedName{
			{Name: "rn1", Order: 8}, {Name: "rn2", Order: 1}, {Name: "rn3", Order: 5},
		}))
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gt", 7, "num", orm.OuterRef("order"))
		qs2 := numbers.Filter("num__lt", 2, "num", orm.OuterRef("order"))
		got := qcFlat(t, names.Annotate("number", orm.Subquery(qs1.Union(qs2).Values("num"))).
			Filter("number__isnull", false).ValuesList("order"))
		djangotest.AssertSequenceEqual(t, got, []any{int64(8), int64(1)}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_intersection_in_nested_subquery
func TestQuerySetSetOperationIntersectionInNestedSubquery(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		tag := create(t, db, &qTag{Name: "tag"})
		note := create(t, db, &qNote{Tag: fkOf(tag)})
		annotation := create(t, db, &qAnnotation{Tag: fkOf(tag)})
		tags := orm.Query[qTag](db).OrderBy()
		tags = tags.Filter("id", orm.OuterRef("tag_id")).Intersection(
			tags.Filter("id", orm.OuterRef(orm.OuterRef("tag_id"))))
		qs := orm.Query[qNote](db).Filter(orm.Exists(
			orm.Query[qAnnotation](db).Filter(orm.Exists(tags), "notes__in", orm.OuterRef("pk"))))
		if _, err := qs.First(ctx); !errors.Is(err, orm.ErrDoesNotExist) {
			t.Fatalf("First = %v, want ErrDoesNotExist", err)
		}
		if err := orm.Many[qNote](db, annotation, "notes").Add(ctx, note); err != nil {
			t.Fatal(err)
		}
		first, err := qs.First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if first.ID != note.ID {
			t.Errorf("first = %d, want note %d", first.ID, note.ID)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_in_subquery_related_outerref
func TestQuerySetSetOperationUnionInSubqueryRelatedOuterref(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		e1 := create(t, db, &qExtraInfo{Value: 7, Info: "e3"})
		e2 := create(t, db, &qExtraInfo{Value: 5, Info: "e2"})
		e3 := create(t, db, &qExtraInfo{Value: 1, Info: "e1"})
		must(t, orm.Query[qAuthor](db).BulkCreate(context.Background(), []*qAuthor{
			{Name: "a1", Num: 1, Extra: fkOf(e1)},
			{Name: "a2", Num: 3, Extra: fkOf(e2)},
			{Name: "a3", Num: 2, Extra: fkOf(e3)},
		}))
		infos := orm.Query[qExtraInfo](db).OrderBy()
		qs1 := infos.Filter("value", orm.OuterRef("num"))
		qs2 := infos.Filter("value__lt", orm.OuterRef("extra__value"))
		qs := orm.Query[qAuthor](db).
			Annotate("info", orm.Subquery(qs1.Union(qs2).Values("info").Limit(1))).
			Filter("info__isnull", false).
			ValuesList("name")
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs), []any{"a1", "a2"}, djangotest.Unordered())
		// Combined queries don't mutate.
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs), []any{"a1", "a2"}, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_in_with_ordering
func TestQuerySetSetOperationUnionInWithOrdering(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if !qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gt", 7).OrderBy("num")
		qs2 := numbers.Filter("num__lt", 2).OrderBy("num")
		qcNumbers(t, numbers.Exclude("id__in", qs1.Union(qs2).Values("id")), []int64{2, 3, 4, 5, 6, 7}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_union_in_with_ordering_and_slice
func TestQuerySetSetOperationUnionInWithOrderingAndSlice(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if !qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gt", 7).OrderBy("num").Limit(1)
		qs2 := numbers.Filter("num__lt", 2).OrderBy("-num").Limit(1)
		qcNumbers(t, numbers.Exclude("id__in", qs1.Union(qs2).Values("id")), []int64{0, 2, 3, 4, 5, 6, 7, 9}, false)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_count_union
func TestQuerySetSetOperationCountUnion(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__lte", 1).Values("num")
		qs2 := numbers.Filter("num__gte", 2, "num__lte", 3).Values("num")
		n, err := qs1.Union(qs2).Count(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if n != 4 {
			t.Errorf("Count = %d, want 4", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_count_union_empty_result
func TestQuerySetSetOperationCountUnionEmptyResult(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db).Filter("pk__in", []int64{})
		if n := mustCount(t, qs.Union(qs)); n != 0 {
			t.Errorf("Count = %d, want 0", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_count_union_with_select_related
func TestQuerySetSetOperationCountUnionWithSelectRelated(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		e1 := create(t, db, &qExtraInfo{Value: 1, Info: "e1"})
		create(t, db, &qAuthor{Name: "a1", Num: 1, Extra: fkOf(e1)})
		qs := orm.Query[qAuthor](db).SelectRelated("extra").OrderBy()
		if n := mustCount(t, qs.Union(qs)); n != 1 {
			t.Errorf("Count = %d, want 1", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_count_difference
func TestQuerySetSetOperationCountDifference(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		if n := mustCount(t, numbers.Filter("num__lt", 10).Difference(numbers.Filter("num__lt", 9))); n != 1 {
			t.Errorf("Count = %d, want 1", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_count_intersection
func TestQuerySetSetOperationCountIntersection(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		if n := mustCount(t, numbers.Filter("num__gte", 5).Intersection(numbers.Filter("num__lte", 5))); n != 1 {
			t.Errorf("Count = %d, want 1", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_exists_union
//
// Exists runs SELECT EXISTS(...) here, so the statement takes one LIMIT 1,
// after the combined parts, as the statement of Django does.
func TestQuerySetSetOperationExistsUnion(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gte", 5)
		qs2 := numbers.Filter("num__lte", 5)
		capture := djangotest.CaptureQueries(db)
		if !mustExists(t, qs1.Union(qs2)) {
			t.Error("Exists = false, want true")
		}
		capture.Stop()
		queries := capture.Queries()
		if len(queries) != 1 {
			t.Fatalf("%d queries, want 1", len(queries))
		}
		sql := queries[0].SQL
		if strings.Contains(sql, `"id"`) {
			t.Errorf("SQL selects the primary key: %s", sql)
		}
		if n := strings.Count(sql, "LIMIT 1"); n != 1 {
			t.Errorf("SQL has %d LIMIT 1, want 1: %s", n, sql)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_exists_union_empty_result
func TestQuerySetSetOperationExistsUnionEmptyResult(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db).Filter("pk__in", []int64{})
		if mustExists(t, qs.Union(qs)) {
			t.Error("Exists = true, want false")
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_exists_intersection
func TestQuerySetSetOperationExistsIntersection(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gt", 5)
		qs2 := numbers.Filter("num__lt", 5)
		if !mustExists(t, qs1.Intersection(qs1)) {
			t.Error("qs1 & qs1: Exists = false, want true")
		}
		if mustExists(t, qs1.Intersection(qs2)) {
			t.Error("qs1 & qs2: Exists = true, want false")
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_exists_difference
func TestQuerySetSetOperationExistsDifference(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter("num__gte", 5)
		qs2 := numbers.Filter("num__gte", 3)
		if mustExists(t, qs1.Difference(qs2)) {
			t.Error("qs1 - qs2: Exists = true, want false")
		}
		if !mustExists(t, qs2.Difference(qs1)) {
			t.Error("qs2 - qs1: Exists = false, want true")
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_get_union
func TestQuerySetSetOperationGetUnion(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db).Filter("num", 2)
		if got := mustGet(t, qs.Union(qs)); got.Num != 2 {
			t.Errorf("Get().Num = %d, want 2", got.Num)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_get_difference
func TestQuerySetSetOperationGetDifference(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		if got := mustGet(t, numbers.Difference(numbers.Exclude("num", 2))); got.Num != 2 {
			t.Errorf("Get().Num = %d, want 2", got.Num)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_get_intersection
func TestQuerySetSetOperationGetIntersection(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		if got := mustGet(t, numbers.Intersection(numbers.Filter("num", 2))); got.Num != 2 {
			t.Errorf("Get().Num = %d, want 2", got.Num)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_ordering_subqueries
func TestQuerySetSetOperationOrderingSubqueries(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if !qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.OrderBy("num").Limit(2)
		qs2 := numbers.OrderBy("-num").Limit(2)
		qcNumbers(t, qs1.Union(qs2).OrderBy("-num").Limit(4), []int64{9, 8, 1, 0}, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_unsupported_ordering_slicing_raises_db_error
func TestQuerySetSetOperationUnsupportedOrderingSlicingRaisesDBError(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		if qcSlicing(db) {
			t.Skip("supports_slicing_ordering_in_compound")
		}
		ctx := context.Background()
		qs1 := orm.Query[qNumber](db)
		qs2 := orm.Query[qNumber](db)
		qs3 := orm.Query[qNumber](db)
		_, err := qs1.Union(qs2.Limit(10)).All(ctx)
		assertErrorContains(t, err, "LIMIT/OFFSET not allowed in subqueries of compound statements")
		_, err = qs1.OrderBy("id").Union(qs2).All(ctx)
		assertErrorContains(t, err, "ORDER BY not allowed in subqueries of compound statements")
		_, err = qs1.Union(qs2).OrderBy("id").Union(qs3).All(ctx)
		assertErrorContains(t, err, "ORDER BY not allowed in subqueries of compound statements")
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_unsupported_intersection_raises_db_error
func TestQuerySetSetOperationUnsupportedIntersectionRaisesDBError(t *testing.T) {
	t.Skip("supports_select_intersection: PostgreSQL and SQLite have INTERSECT")
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_combining_multiple_models
func TestQuerySetSetOperationCombiningMultipleModels(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		create(t, db, &qReservedName{Name: "99 little bugs", Order: 99})
		qs1 := orm.Query[qNumber](db).Filter("num", 1).ValuesList("num")
		qs2 := orm.Query[qReservedName](db).ValuesList("order")
		djangotest.AssertSequenceEqual(t, qcFlat(t, qs1.Union(qs2).OrderBy("num")), []any{int64(1), int64(99)})
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_order_raises_on_non_selected_column
func TestQuerySetSetOperationOrderRaisesOnNonSelectedColumn(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		numbers := orm.Query[qNumber](db)
		qs1 := numbers.Filter().Annotate("annotation", orm.Value(1), "num2", orm.F("num")).Values("annotation", "num2")
		qs2 := numbers.Filter().Values("id", "num")
		// Should not raise.
		qcMaps(t, qs1.Union(qs2).OrderBy("annotation"))
		qcMaps(t, qs1.Union(qs2).OrderBy("num2"))
		const msg = "ORDER BY term does not match any column in the result set"
		// 'id' is not part of the select.
		_, err := qs1.Union(qs2).OrderBy("id").All(ctx)
		assertErrorContains(t, err, msg)
		// 'num' got realiased to num2.
		_, err = qs1.Union(qs2).OrderBy("num").All(ctx)
		assertErrorContains(t, err, msg)
		_, err = qs1.Union(qs2).OrderBy(orm.F("num")).All(ctx)
		assertErrorContains(t, err, msg)
		_, err = qs1.Union(qs2).OrderBy(orm.F("num").Desc()).All(ctx)
		assertErrorContains(t, err, msg)
		// Switched order, now 'exists' again.
		qcMaps(t, qs2.Union(qs1).OrderBy("num"))
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_qs_with_subcompound_qs
func TestQuerySetSetOperationQsWithSubcompoundQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		numbers := orm.Query[qNumber](db)
		qs2 := numbers.Intersection(numbers.Filter("num__gt", 1))
		if n := mustCount(t, numbers.Difference(qs2)); n != 2 {
			t.Errorf("Count = %d, want 2", n)
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_order_by_same_type
func TestQuerySetSetOperationOrderBySameType(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db)
		union := qs.Union(qs)
		numbers := []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
		qcNumbers(t, union.OrderBy("num"), numbers, true)
		reversed := slices.Clone(numbers)
		slices.Reverse(reversed)
		qcNumbers(t, union.OrderBy("other_num"), reversed, true)
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_unsupported_operations_on_combined_qs
func TestQuerySetSetOperationUnsupportedOperationsOnCombinedQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		all := func(qs *orm.QuerySet[qNumber]) error {
			_, err := qs.All(ctx)
			return err
		}
		operations := []struct {
			name string
			run  func(qs *orm.QuerySet[qNumber]) error
		}{
			{"alias", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Alias()) }},
			{"annotate", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Annotate()) }},
			{"defer", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Defer()) }},
			{"delete", func(qs *orm.QuerySet[qNumber]) error {
				_, err := qs.Delete(ctx)
				return err
			}},
			{"distinct", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Distinct()) }},
			{"exclude", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Exclude()) }},
			{"extra", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Extra(orm.Extra{})) }},
			{"filter", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Filter()) }},
			{"only", func(qs *orm.QuerySet[qNumber]) error { return all(qs.Only()) }},
			{"prefetch_related", func(qs *orm.QuerySet[qNumber]) error { return all(qs.PrefetchRelated()) }},
			{"select_related", func(qs *orm.QuerySet[qNumber]) error { return all(qs.SelectRelated()) }},
			{"update", func(qs *orm.QuerySet[qNumber]) error {
				_, err := qs.Update(ctx)
				return err
			}},
		}
		qs := orm.Query[qNumber](db)
		for _, c := range qcCombinators {
			for _, op := range operations {
				t.Run(c.name+"/"+op.name, func(t *testing.T) {
					err := op.run(c.combine(qs, qs))
					assertErrorContains(t, err, fmt.Sprintf("calling QuerySet.%s() after %s() is not supported", op.name, c.name))
				})
			}
			t.Run(c.name+"/contains", func(t *testing.T) {
				obj, _ := orm.Query[qNumber](db).First(ctx)
				_, err := c.combine(qs, qs).Contains(ctx, &obj)
				assertErrorContains(t, err, fmt.Sprintf("calling QuerySet.contains() after %s() is not supported", c.name))
			})
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_get_with_filters_unsupported_on_combined_qs
func TestQuerySetSetOperationGetWithFiltersUnsupportedOnCombinedQs(t *testing.T) {
	qcEach(t, func(t *testing.T, db *orm.DB) {
		qs := orm.Query[qNumber](db)
		for _, c := range qcCombinators {
			t.Run(c.name, func(t *testing.T) {
				_, err := c.combine(qs, qs).Get(context.Background(), "num", 2)
				assertErrorContains(t, err, fmt.Sprintf("calling QuerySet.get(...) with filters after %s() is not supported", c.name))
			})
		}
	})
}

// Ported from Django: tests/queries/test_qs_combinators.py::QuerySetSetOperationTests.test_operator_on_combined_qs_error
func TestQuerySetSetOperationOperatorOnCombinedQsError(t *testing.T) {
	t.Skip("needs the |, & and ^ operators on querysets, which Go does not have")
}
