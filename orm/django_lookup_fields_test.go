package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// lkDecimalFixture is the data of DecimalFieldLookupTests.setUpTestData.
type lkDecimalFixture struct {
	p1, p2, p3 *lkProduct
	// queryset annotates the stock that each product needs.
	queryset *orm.QuerySet[lkProduct]
}

// lkDecimalSetUp creates the products and stocks of
// DecimalFieldLookupTests.setUpTestData.
func lkDecimalSetUp(t *testing.T, db *orm.DB) lkDecimalFixture {
	t.Helper()
	product := func(name string, available ...string) *lkProduct {
		p := create(t, db, &lkProduct{Name: name, QtyTarget: orm.MustDecimal("10")})
		for _, qty := range available {
			create(t, db, &lkStock{Product: fkOf(p), QtyAvailable: orm.MustDecimal(qty)})
		}
		return p
	}
	var f lkDecimalFixture
	f.p1 = product("Product1", "5", "6")
	f.p2 = product("Product2", "5", "5")
	f.p3 = product("Product3", "5", "4")
	f.queryset = orm.Query[lkProduct](db).
		Annotate("qty_available_sum", orm.Sum("stock__qty_available")).
		Annotate("qty_needed", orm.F("qty_target").Sub(orm.F("qty_available_sum")))
	return f
}

// lkAssertProducts checks the products of qs in any order.
func lkAssertProducts(t *testing.T, qs *orm.QuerySet[lkProduct], want ...*lkProduct) {
	t.Helper()
	ids := make([]int64, len(want))
	for i, p := range want {
		ids[i] = p.ID
	}
	djangotest.AssertQuerySetEqual(t, qs, ids, func(p lkProduct) int64 { return p.ID }, djangotest.Unordered())
}

// Ported from Django: tests/lookup/test_decimalfield.py::DecimalFieldLookupTests.test_gt
func TestDecimalFieldLookupGt(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkDecimalSetUp(t, db)
		lkAssertProducts(t, f.queryset.Filter("qty_needed__gt", 0), f.p3)
	})
}

// Ported from Django: tests/lookup/test_decimalfield.py::DecimalFieldLookupTests.test_gte
func TestDecimalFieldLookupGte(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkDecimalSetUp(t, db)
		lkAssertProducts(t, f.queryset.Filter("qty_needed__gte", 0), f.p2, f.p3)
	})
}

// Ported from Django: tests/lookup/test_decimalfield.py::DecimalFieldLookupTests.test_lt
func TestDecimalFieldLookupLt(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkDecimalSetUp(t, db)
		lkAssertProducts(t, f.queryset.Filter("qty_needed__lt", 0), f.p1)
	})
}

// Ported from Django: tests/lookup/test_decimalfield.py::DecimalFieldLookupTests.test_lte
func TestDecimalFieldLookupLte(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		f := lkDecimalSetUp(t, db)
		lkAssertProducts(t, f.queryset.Filter("qty_needed__lte", 0), f.p1, f.p2)
	})
}

// lkAlarmSetUp creates the alarms of TimeFieldLookupTests.setUpTestData.
func lkAlarmSetUp(t *testing.T, db *orm.DB) (al1, al2, al3 *lkAlarm) {
	t.Helper()
	al1 = create(t, db, &lkAlarm{Desc: "Early", Time: orm.NewTime(5, 30, 0, 0)})
	al2 = create(t, db, &lkAlarm{Desc: "Late", Time: orm.NewTime(10, 0, 0, 0)})
	al3 = create(t, db, &lkAlarm{Desc: "Precise", Time: orm.NewTime(12, 34, 56, 0)})
	return al1, al2, al3
}

// lkAlarmID returns the primary key of an alarm.
func lkAlarmID(a lkAlarm) int64 { return a.ID }

// Ported from Django: tests/lookup/test_timefield.py::TimeFieldLookupTests.test_hour_lookups
func TestTimeFieldLookupHourLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		al1, _, _ := lkAlarmSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[lkAlarm](db).Filter("time__hour", 5), []int64{al1.ID}, lkAlarmID)
	})
}

// Ported from Django: tests/lookup/test_timefield.py::TimeFieldLookupTests.test_minute_lookups
func TestTimeFieldLookupMinuteLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		al1, _, _ := lkAlarmSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[lkAlarm](db).Filter("time__minute", 30), []int64{al1.ID}, lkAlarmID)
	})
}

// Ported from Django: tests/lookup/test_timefield.py::TimeFieldLookupTests.test_second_lookups
func TestTimeFieldLookupSecondLookups(t *testing.T) {
	djangotest.EachDB(t, lkModels(), func(t *testing.T, db *orm.DB) {
		_, _, al3 := lkAlarmSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[lkAlarm](db).Filter("time__second", 56), []int64{al3.ID}, lkAlarmID)
	})
}
