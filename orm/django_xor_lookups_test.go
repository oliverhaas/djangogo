package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// xorNumber is Number of Django's tests/xor_lookups/models.py.
type xorNumber struct {
	ID  int64
	Num int
}

// xorModels returns the models of the xor_lookups app.
func xorModels() []any {
	return []any{djangotest.App("xor_lookups", &xorNumber{})}
}

// xorSetup creates the numbers 0 to 9, as Django's
// XorLookupsTests.setUpTestData does.
func xorSetup(t *testing.T, db *orm.DB) {
	t.Helper()
	for i := range 10 {
		create(t, db, &xorNumber{Num: i})
	}
}

// xorNum is the transform of the assertions: the value of num.
func xorNum(n xorNumber) int { return n.Num }

// xorRange returns the integers from lo up to, not including, hi.
func xorRange(lo, hi int) []int {
	out := make([]int, 0, hi-lo)
	for i := lo; i < hi; i++ {
		out = append(out, i)
	}
	return out
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_filter
func TestXorLookupsFilter(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		numbers := orm.Query[xorNumber](db)
		want := []int{0, 1, 2, 8, 9}
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter("num__lte", 7).Xor(numbers.Filter("num__gte", 3)),
			want, xorNum, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter(orm.Q("num__lte", 7).Xor(orm.Q("num__gte", 3))),
			want, xorNum, djangotest.Unordered())
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_filter_multiple
func TestXorLookupsFilterMultiple(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		qs := orm.Query[xorNumber](db).Filter(orm.Q("num__gte", 1).Xor(
			orm.Q("num__gte", 3), orm.Q("num__gte", 5), orm.Q("num__gte", 7), orm.Q("num__gte", 9),
		))
		djangotest.AssertQuerySetEqual(t, qs, []int{1, 2, 5, 6, 9}, xorNum, djangotest.Unordered())
		var want []int
		for i := range 10 {
			if (i >= 1) != (i >= 3) != (i >= 5) != (i >= 7) != (i >= 9) {
				want = append(want, i)
			}
		}
		got, err := qs.ValuesList("num").Flat(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		nums := make([]int, len(got))
		for i, v := range got {
			nums[i] = int(v.(int64))
		}
		djangotest.AssertSequenceEqual(t, nums, want, djangotest.Unordered())
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_filter_negated
func TestXorLookupsFilterNegated(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		numbers := orm.Query[xorNumber](db)
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter(orm.Q("num__lte", 7).Xor(orm.Not(orm.Q("num__lt", 3)))),
			[]int{0, 1, 2, 8, 9}, xorNum, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter(orm.Not(orm.Q("num__gt", 7)).Xor(orm.Not(orm.Q("num__lt", 3)))),
			[]int{0, 1, 2, 8, 9}, xorNum, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter(orm.Q("num__lte", 7).Xor(orm.Not(orm.Q("num__lt", 3)), orm.Q("num__lte", 1))),
			[]int{2, 8, 9}, xorNum, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter(orm.Not(orm.Q("num__lte", 7).Xor(orm.Not(orm.Q("num__lt", 3)), orm.Q("num__lte", 1)))),
			[]int{0, 1, 3, 4, 5, 6, 7}, xorNum, djangotest.Unordered())
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_exclude
func TestXorLookupsExclude(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		djangotest.AssertQuerySetEqual(t,
			orm.Query[xorNumber](db).Exclude(orm.Q("num__lte", 7).Xor(orm.Q("num__gte", 3))),
			xorRange(3, 8), xorNum, djangotest.Unordered())
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_stages
func TestXorLookupsStages(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		numbers := orm.Query[xorNumber](db)
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter("num__gte", 0).Xor(numbers.Filter("num__lte", 11)), []int{}, xorNum)
		djangotest.AssertQuerySetEqual(t,
			numbers.Filter("num__gt", 0).Xor(numbers.Filter("num__lt", 11)), []int{0}, xorNum)
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_pk_q
func TestXorLookupsPkQ(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		numbers, err := orm.Query[xorNumber](db).OrderBy("num").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertQuerySetEqual(t,
			orm.Query[xorNumber](db).Filter(orm.Q("pk", numbers[0].ID).Xor(orm.Q("pk", numbers[1].ID))),
			[]int{0, 1}, xorNum, djangotest.Unordered())
	})
}

// Ported from Django: tests/xor_lookups/tests.py::XorLookupsTests.test_empty_in
func TestXorLookupsEmptyIn(t *testing.T) {
	djangotest.EachDB(t, xorModels(), func(t *testing.T, db *orm.DB) {
		xorSetup(t, db)
		djangotest.AssertQuerySetEqual(t,
			orm.Query[xorNumber](db).Filter(orm.Q("pk__in", []int64{}).Xor(orm.Q("num__gte", 5))),
			xorRange(5, 10), xorNum, djangotest.Unordered())
	})
}
