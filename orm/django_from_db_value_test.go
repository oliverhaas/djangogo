package orm_test

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// fdvCash is tests/from_db_value/models.py::Cash: a decimal that its field
// loads from the database.
type fdvCash struct {
	orm.Decimal
	// FromDB reports that Scan built the value, the Go form of Django's
	// isinstance check against Cash.
	FromDB bool
}

// Currency returns the currency of the cash, Django's Cash.currency.
func (fdvCash) Currency() string { return "USD" }

// Scan builds the cash from the decimal of the column, Django's
// CashField.from_db_value.
func (c *fdvCash) Scan(src any) error {
	if err := c.Decimal.Scan(src); err != nil {
		return err
	}
	c.FromDB = true
	return nil
}

// Value returns the decimal of the cash.
func (c fdvCash) Value() (driver.Value, error) { return c.Decimal.Value() }

// fdvCashModel is tests/from_db_value/models.py::CashModel. The tag gives
// the base field and the options of CashField.
type fdvCashModel struct {
	orm.RelCache
	ID   int64
	Cash fdvCash `orm:"type=decimal;max_digits=20;decimal_places=2"`
}

// fdvSetUp creates the row of FromDBValueTest.setUpTestData and runs fn on
// each database.
func fdvSetUp(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	djangotest.EachDB(t, []any{djangotest.App("from_db_value", &fdvCashModel{})}, func(t *testing.T, db *orm.DB) {
		create(t, db, &fdvCashModel{Cash: fdvCash{Decimal: orm.MustDecimal("12.50")}})
		fn(t, db)
	})
}

// Ported from Django: tests/from_db_value/tests.py::FromDBValueTest.test_simple_load
func TestFromDBValueSimpleLoad(t *testing.T) {
	fdvSetUp(t, func(t *testing.T, db *orm.DB) {
		instance, err := orm.Query[fdvCashModel](db).Get(context.Background())
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, instance.Cash.FromDB, true)
		djangotest.AssertEqual(t, instance.Cash.String(), "12.50")
	})
}

// Ported from Django: tests/from_db_value/tests.py::FromDBValueTest.test_values_list
func TestFromDBValueValuesList(t *testing.T) {
	fdvSetUp(t, func(t *testing.T, db *orm.DB) {
		values, err := orm.Query[fdvCashModel](db).ValuesList("cash").Flat(context.Background())
		djangotest.AssertEqual(t, err, nil)
		cash, ok := values[0].(fdvCash)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, cash.FromDB, true)
	})
}

// Ported from Django: tests/from_db_value/tests.py::FromDBValueTest.test_values
func TestFromDBValueValues(t *testing.T) {
	fdvSetUp(t, func(t *testing.T, db *orm.DB) {
		values, err := orm.Query[fdvCashModel](db).Values("cash").All(context.Background())
		djangotest.AssertEqual(t, err, nil)
		_, ok := values[0]["cash"].(fdvCash)
		djangotest.AssertEqual(t, ok, true)
	})
}

// Ported from Django: tests/from_db_value/tests.py::FromDBValueTest.test_aggregation
func TestFromDBValueAggregation(t *testing.T) {
	fdvSetUp(t, func(t *testing.T, db *orm.DB) {
		result, err := orm.Query[fdvCashModel](db).Aggregate(context.Background(), "m", orm.Max("cash"))
		djangotest.AssertEqual(t, err, nil)
		maximum, ok := result["m"].(fdvCash)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, maximum.FromDB, true)
	})
}

// Go: a deferred field loads with RefreshFromDB, where Django loads it on
// access.
//
// Ported from Django: tests/from_db_value/tests.py::FromDBValueTest.test_defer
func TestFromDBValueDefer(t *testing.T) {
	fdvSetUp(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		qs := orm.Query[fdvCashModel](db)
		instance, err := qs.Defer("cash").Get(ctx)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, instance.Cash.FromDB, false)
		djangotest.AssertEqual(t, qs.RefreshFromDB(ctx, &instance, "cash"), nil)
		djangotest.AssertEqual(t, instance.Cash.FromDB, true)
	})
}

// No Go counterpart: tests/from_db_value/tests.py::FromDBValueTest.test_connection
// reads the connection that Django passes to from_db_value. Scan receives
// only the value.
