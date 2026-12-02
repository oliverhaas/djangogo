package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// rsvThing is tests/reserved_names/models.py::Thing: SQL keywords as the
// table and column names, and a column name with a hyphen.
type rsvThing struct {
	When      string `orm:"pk;max_length=1"`
	Join      string `orm:"max_length=1"`
	Like      string `orm:"max_length=1"`
	Drop      string `orm:"max_length=1"`
	Alter     string `orm:"max_length=1"`
	Having    string `orm:"max_length=1"`
	Where     orm.Date
	HasHyphen string `orm:"max_length=1;column=has-hyphen"`
}

// Meta names the table select.
func (rsvThing) Meta() orm.Meta { return orm.Meta{Table: "select"} }

// String returns When, as Django's Thing.__str__.
func (t rsvThing) String() string { return t.When }

// rsvModels returns the model list for the reserved_names test app.
func rsvModels() []any { return []any{djangotest.App("reserved_names", &rsvThing{})} }

// rsvGenerate is ReservedNameTests.generate.
func rsvGenerate(t *testing.T, db *orm.DB) {
	t.Helper()
	create(t, db, &rsvThing{
		When: "a", Join: "b", Like: "c", Drop: "d", Alter: "e", Having: "f",
		Where: orm.NewDate(2005, time.January, 1), HasHyphen: "h",
	})
	create(t, db, &rsvThing{
		When: "h", Join: "i", Like: "j", Drop: "k", Alter: "l", Having: "m",
		Where: orm.NewDate(2006, time.February, 2),
	})
}

// Ported from Django: tests/reserved_names/tests.py::ReservedNameTests.test_simple
func TestReservedNamesSimple(t *testing.T) {
	djangotest.EachDB(t, rsvModels(), func(t *testing.T, db *orm.DB) {
		tt := create(t, db, &rsvThing{
			When: "a", Join: "b", Like: "c", Drop: "d", Alter: "e", Having: "f",
			Where: orm.NewDate(2005, time.January, 1), HasHyphen: "h",
		})
		djangotest.AssertEqual(t, tt.When, "a")
		u := create(t, db, &rsvThing{
			When: "h", Join: "i", Like: "j", Drop: "k", Alter: "l", Having: "m",
			Where: orm.NewDate(2006, time.February, 2),
		})
		djangotest.AssertEqual(t, u.When, "h")
	})
}

// Ported from Django: tests/reserved_names/tests.py::ReservedNameTests.test_order_by
func TestReservedNamesOrderBy(t *testing.T) {
	djangotest.EachDB(t, rsvModels(), func(t *testing.T, db *orm.DB) {
		rsvGenerate(t, db)
		djangotest.AssertQuerySetEqual(t, orm.Query[rsvThing](db).OrderBy("when"), []string{"a", "h"},
			func(t rsvThing) string { return t.When })
	})
}

// Ported from Django: tests/reserved_names/tests.py::ReservedNameTests.test_fields
func TestReservedNamesFields(t *testing.T) {
	djangotest.EachDB(t, rsvModels(), func(t *testing.T, db *orm.DB) {
		rsvGenerate(t, db)
		v := mustGet(t, orm.Query[rsvThing](db), "pk", "a")
		djangotest.AssertEqual(t, v.Join, "b")
		djangotest.AssertEqual(t, v.Where, orm.NewDate(2005, time.January, 1))
		djangotest.AssertEqual(t, v.HasHyphen, "h")
	})
}

// Ported from Django: tests/reserved_names/tests.py::ReservedNameTests.test_dates
func TestReservedNamesDates(t *testing.T) {
	djangotest.EachDB(t, rsvModels(), func(t *testing.T, db *orm.DB) {
		rsvGenerate(t, db)
		got, err := orm.Query[rsvThing](db).Dates(context.Background(), "where", "year", "ASC")
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertSequenceEqual(t, got,
			[]orm.Date{orm.NewDate(2005, time.January, 1), orm.NewDate(2006, time.January, 1)})
	})
}

// Ported from Django: tests/reserved_names/tests.py::ReservedNameTests.test_month_filter
func TestReservedNamesMonthFilter(t *testing.T) {
	djangotest.EachDB(t, rsvModels(), func(t *testing.T, db *orm.DB) {
		rsvGenerate(t, db)
		djangotest.AssertEqual(t, mustAll(t, orm.Query[rsvThing](db).Filter("where__month", 1))[0].When, "a")
	})
}
