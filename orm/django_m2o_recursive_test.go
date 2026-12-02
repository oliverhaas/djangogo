package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// m2orCategory is tests/m2o_recursive/models.py::Category: a nullable foreign
// key to itself.
type m2orCategory struct {
	ID     int64
	Name   string               `orm:"max_length=20"`
	Parent orm.FK[m2orCategory] `orm:"on_delete=set_null;blank;null;related_name=child_set"`
}

// String returns the name, as Django's Category.__str__.
func (c m2orCategory) String() string { return c.Name }

// m2orPerson is tests/m2o_recursive/models.py::Person: two nullable foreign
// keys to itself.
type m2orPerson struct {
	ID       int64
	FullName string             `orm:"max_length=20"`
	Mother   orm.FK[m2orPerson] `orm:"on_delete=set_null;null;related_name=mothers_child_set"`
	Father   orm.FK[m2orPerson] `orm:"on_delete=set_null;null;related_name=fathers_child_set"`
}

// String returns the full name, as Django's Person.__str__.
func (p m2orPerson) String() string { return p.FullName }

// m2orModels returns the model list for the m2o_recursive test app.
func m2orModels() []any {
	return []any{djangotest.App("m2o_recursive", &m2orCategory{}, &m2orPerson{})}
}

// Ported from Django: tests/m2o_recursive/tests.py::ManyToOneRecursiveTests.test_m2o_recursive
func TestM2ORecursive(t *testing.T) {
	djangotest.EachDB(t, m2orModels(), func(t *testing.T, db *orm.DB) {
		r := create(t, db, &m2orCategory{Name: "Root category"})
		c := create(t, db, &m2orCategory{Name: "Child category", Parent: fkOf(r)})

		id := func(c m2orCategory) int64 { return c.ID }
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orCategory](db, r, "child_set"), []int64{c.ID}, id)
		djangotest.AssertEqual(t,
			mustGet(t, orm.Related[m2orCategory](db, r, "child_set"), "name__startswith", "Child").ID, c.ID)
		djangotest.AssertEqual(t, r.Parent.Key(), nil)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orCategory](db, c, "child_set"), []int64{}, id)
		djangotest.AssertEqual(t, c.Parent.PK(), r.ID)
	})
}

// Ported from Django: tests/m2o_recursive/tests.py::MultipleManyToOneRecursiveTests.test_m2o_recursive2
func TestM2ORecursive2(t *testing.T) {
	djangotest.EachDB(t, m2orModels(), func(t *testing.T, db *orm.DB) {
		dad := create(t, db, &m2orPerson{FullName: "John Smith Senior"})
		mom := create(t, db, &m2orPerson{FullName: "Jane Smith"})
		kid := create(t, db, &m2orPerson{FullName: "John Smith Junior", Mother: fkOf(mom), Father: fkOf(dad)})

		djangotest.AssertEqual(t, kid.Mother.PK(), mom.ID)
		djangotest.AssertEqual(t, kid.Father.PK(), dad.ID)
		id := func(p m2orPerson) int64 { return p.ID }
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orPerson](db, dad, "fathers_child_set"), []int64{kid.ID}, id)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orPerson](db, mom, "mothers_child_set"), []int64{kid.ID}, id)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orPerson](db, kid, "mothers_child_set"), []int64{}, id)
		djangotest.AssertQuerySetEqual(t, orm.Related[m2orPerson](db, kid, "fathers_child_set"), []int64{}, id)
	})
}
