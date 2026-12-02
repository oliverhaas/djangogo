package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// dtyDonut is tests/datatypes/models.py::Donut: booleans, dates and times,
// some of them nullable.
type dtyDonut struct {
	ID           int64
	Name         string `orm:"max_length=100"`
	IsFrosted    bool   `orm:"default=false"`
	HasSprinkles *bool
	BakedDate    *orm.Date
	BakedTime    *orm.Time
	ConsumedAt   *time.Time
	Review       string `orm:"type=text"`
}

// Meta orders the donuts by the time they were consumed.
func (dtyDonut) Meta() orm.Meta { return orm.Meta{Ordering: []string{"consumed_at"}} }

// dtyRumBaba is tests/datatypes/models.py::RumBaba.
type dtyRumBaba struct {
	ID             int64
	BakedDate      orm.Date  `orm:"auto_now_add"`
	BakedTimestamp time.Time `orm:"auto_now_add"`
}

// dtyModels returns the model list for the datatypes test app.
func dtyModels() []any {
	return []any{djangotest.App("datatypes", &dtyDonut{}, &dtyRumBaba{})}
}

// Ported from Django: tests/datatypes/tests.py::DataTypesTestCase.test_boolean_type
func TestDatatypesBooleanType(t *testing.T) {
	djangotest.EachDB(t, dtyModels(), func(t *testing.T, db *orm.DB) {
		d := &dtyDonut{Name: "Apple Fritter"}
		djangotest.AssertEqual(t, d.IsFrosted, false)
		djangotest.AssertEqual(t, d.HasSprinkles, (*bool)(nil))
		d.HasSprinkles = new(true)
		djangotest.AssertEqual(t, *d.HasSprinkles, true)

		create(t, db, d)

		d2 := mustGet(t, orm.Query[dtyDonut](db), "name", "Apple Fritter")
		djangotest.AssertEqual(t, d2.IsFrosted, false)
		djangotest.AssertEqual(t, d2.HasSprinkles != nil && *d2.HasSprinkles, true)
	})
}

// Ported from Django: tests/datatypes/tests.py::DataTypesTestCase.test_date_type
func TestDatatypesDateType(t *testing.T) {
	djangotest.EachDB(t, dtyModels(), func(t *testing.T, db *orm.DB) {
		d := &dtyDonut{Name: "Apple Fritter"}
		d.BakedDate = new(orm.NewDate(1938, time.June, 4))
		d.BakedTime = new(orm.NewTime(5, 30, 0, 0))
		d.ConsumedAt = new(time.Date(2007, time.April, 20, 16, 19, 59, 0, time.UTC))
		create(t, db, d)

		d2 := mustGet(t, orm.Query[dtyDonut](db), "name", "Apple Fritter")
		djangotest.AssertEqual(t, *d2.BakedDate, orm.NewDate(1938, time.June, 4))
		djangotest.AssertEqual(t, *d2.BakedTime, orm.NewTime(5, 30, 0, 0))
		djangotest.AssertEqual(t, d2.ConsumedAt.Equal(time.Date(2007, time.April, 20, 16, 19, 59, 0, time.UTC)), true)
	})
}

// No Go counterpart: tests/datatypes/tests.py::DataTypesTestCase.test_time_field
// assigns a datetime to a TimeField. An orm.Time field holds a time of day by
// its type.

// Go: an orm.Date field takes an orm.Date, where Django passes a datetime to
// a DateField.
//
// Ported from Django: tests/datatypes/tests.py::DataTypesTestCase.test_year_boundaries
func TestDatatypesYearBoundaries(t *testing.T) {
	djangotest.EachDB(t, dtyModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &dtyDonut{
			Name:       "Date Test 2007",
			BakedDate:  new(orm.NewDate(2007, time.December, 31)),
			ConsumedAt: new(time.Date(2007, time.December, 31, 23, 59, 59, 0, time.UTC)),
		})
		create(t, db, &dtyDonut{
			Name:       "Date Test 2006",
			BakedDate:  new(orm.NewDate(2006, time.January, 1)),
			ConsumedAt: new(day(2006, time.January, 1)),
		})
		djangotest.AssertEqual(t, mustAll(t, orm.Query[dtyDonut](db).Filter("baked_date__year", 2007))[0].Name, "Date Test 2007")
		djangotest.AssertEqual(t, mustAll(t, orm.Query[dtyDonut](db).Filter("baked_date__year", 2006))[0].Name, "Date Test 2006")

		create(t, db, &dtyDonut{
			Name:       "Apple Fritter",
			ConsumedAt: new(time.Date(2007, time.April, 20, 16, 19, 59, 0, time.UTC)),
		})

		names, err := orm.Query[dtyDonut](db).Filter("consumed_at__year", 2007).OrderBy("name").
			ValuesList("name").Flat(context.Background())
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertSequenceEqual(t, names, []any{"Apple Fritter", "Date Test 2007"})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[dtyDonut](db).Filter("consumed_at__year", 2005)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[dtyDonut](db).Filter("consumed_at__year", 2008)), int64(0))
	})
}

// No Go counterpart: tests/datatypes/tests.py::DataTypesTestCase.test_textfields_str
// checks that a TextField loads as str. The string field type fixes that.

// No Go counterpart: tests/datatypes/tests.py::DataTypesTestCase.test_error_on_timezone
// runs only on a backend without time zone support, MySQL or Oracle.

// Go: the field types fix the Python types that Django checks; the test
// checks that auto_now_add sets both fields.
//
// Ported from Django: tests/datatypes/tests.py::DataTypesTestCase.test_datefield_auto_now_add
func TestDatatypesDatefieldAutoNowAdd(t *testing.T) {
	djangotest.EachDB(t, dtyModels(), func(t *testing.T, db *orm.DB) {
		b := create(t, db, &dtyRumBaba{})
		djangotest.AssertEqual(t, b.BakedTimestamp.IsZero(), false)
		djangotest.AssertEqual(t, b.BakedDate == orm.Date{}, false)
	})
}
