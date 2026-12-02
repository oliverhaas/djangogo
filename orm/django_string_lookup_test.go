package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// slkFoo is tests/string_lookup/models.py::Foo.
type slkFoo struct {
	ID     int64
	Name   string `orm:"max_length=50"`
	Friend string `orm:"max_length=50;blank"`
}

// slkBar is tests/string_lookup/models.py::Bar: foreign keys to a model
// declared before it and to one declared after it.
type slkBar struct {
	ID     int64
	Name   string          `orm:"max_length=50"`
	Normal orm.FK[slkFoo]  `orm:"on_delete=cascade;related_name=normal_foo"`
	Fwd    orm.FK[slkWhiz] `orm:"on_delete=cascade"`
	Back   orm.FK[slkFoo]  `orm:"on_delete=cascade"`
}

// slkWhiz is tests/string_lookup/models.py::Whiz.
type slkWhiz struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// slkChild is tests/string_lookup/models.py::Child: a one-to-one field to a
// model declared after it.
type slkChild struct {
	ID     int64
	Parent orm.O2O[slkBase] `orm:"on_delete=cascade"`
	Name   string           `orm:"max_length=50"`
}

// slkBase is tests/string_lookup/models.py::Base.
type slkBase struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// slkArticle is tests/string_lookup/models.py::Article.
type slkArticle struct {
	ID            int64
	Name          string `orm:"max_length=50"`
	Text          string `orm:"type=text"`
	SubmittedFrom string `orm:"type=ip;blank;null"`
}

// slkModels returns the model list for the string_lookup test app.
func slkModels() []any {
	return []any{djangotest.App("string_lookup",
		&slkFoo{}, &slkBar{}, &slkWhiz{}, &slkChild{}, &slkBase{}, &slkArticle{})}
}

// Go: a relation names its target by the Go type, so the order of the
// declarations does not matter. The related objects load with SelectRelated,
// where Django fetches them on access.
//
// Ported from Django: tests/string_lookup/tests.py::StringLookupTests.test_string_form_referencing
func TestStringFormReferencing(t *testing.T) {
	djangotest.EachDB(t, slkModels(), func(t *testing.T, db *orm.DB) {
		f1 := create(t, db, &slkFoo{Name: "Foo1"})
		f2 := create(t, db, &slkFoo{Name: "Foo2"})
		w1 := create(t, db, &slkWhiz{Name: "Whiz1"})
		b1 := create(t, db, &slkBar{Name: "Bar1", Normal: fkOf(f1), Fwd: fkOf(w1), Back: fkOf(f2)})

		b := mustGet(t, orm.Query[slkBar](db).SelectRelated("normal", "fwd", "back"), "pk", b1.ID)
		normal, _ := b.Normal.Object()
		djangotest.AssertEqual(t, normal.Name, f1.Name)
		fwd, _ := b.Fwd.Object()
		djangotest.AssertEqual(t, fwd.Name, w1.Name)
		back, _ := b.Back.Object()
		djangotest.AssertEqual(t, back.Name, f2.Name)

		base1 := create(t, db, &slkBase{Name: "Base1"})
		child1 := create(t, db, &slkChild{Name: "Child1", Parent: o2oOf(base1)})
		child := mustGet(t, orm.Query[slkChild](db).SelectRelated("parent"), "pk", child1.ID)
		parent, _ := child.Parent.Object()
		djangotest.AssertEqual(t, parent.ID, base1.ID)
	})
}

// Ported from Django: tests/string_lookup/tests.py::StringLookupTests.test_unicode_chars_in_queries
func TestUnicodeCharsInQueries(t *testing.T) {
	djangotest.EachDB(t, slkModels(), func(t *testing.T, db *orm.DB) {
		fx := create(t, db, &slkFoo{Name: "Bjorn", Friend: "François"})
		djangotest.AssertEqual(t, mustGet(t, orm.Query[slkFoo](db), "friend__contains", "\u00e7").ID, fx.ID)
	})
}

// Ported from Django: tests/string_lookup/tests.py::StringLookupTests.test_queries_on_textfields
func TestQueriesOnTextfields(t *testing.T) {
	djangotest.EachDB(t, slkModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &slkArticle{Name: "Test", Text: "The quick brown fox jumps over the lazy dog."})
		djangotest.AssertEqual(t, mustGet(t, orm.Query[slkArticle](db),
			"text__exact", "The quick brown fox jumps over the lazy dog.").ID, a.ID)
		djangotest.AssertEqual(t, mustGet(t, orm.Query[slkArticle](db), "text__contains", "quick brown fox").ID, a.ID)
	})
}

// Ported from Django: tests/string_lookup/tests.py::StringLookupTests.test_ipaddress_on_postgresql
func TestIPAddressOnPostgreSQL(t *testing.T) {
	djangotest.EachDB(t, slkModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &slkArticle{Name: "IP test", Text: "The body", SubmittedFrom: "192.0.2.100"})
		djangotest.AssertQuerySetEqual(t, orm.Query[slkArticle](db).Filter("submitted_from__contains", "192.0.2"),
			[]int64{a.ID}, func(a slkArticle) int64 { return a.ID })
		// The searches do not match the subnet mask (/32 in this case)
		djangotest.AssertEqual(t, mustCount(t, orm.Query[slkArticle](db).Filter("submitted_from__contains", "32")), int64(0))
	})
}
