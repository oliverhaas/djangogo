package orm_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// strInternationalArticle is tests/str/models.py::InternationalArticle.
type strInternationalArticle struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	PubDate  time.Time
}

// String returns the headline, as Django's InternationalArticle.__str__.
func (a strInternationalArticle) String() string { return a.Headline }

// Default is the model Default of tests/str/tests.py::SimpleTests.test_defaults,
// a model without a String method.
type Default struct {
	ID int64
}

// Ported from Django: tests/str/tests.py::SimpleTests.test_international
func TestStrInternational(t *testing.T) {
	djangotest.EachDB(t, []any{djangotest.App("str", &strInternationalArticle{})}, func(t *testing.T, db *orm.DB) {
		a := create(t, db, &strInternationalArticle{
			Headline: "Girl wins €12.500 in lottery",
			PubDate:  day(2005, time.July, 28),
		})
		m, ok := db.Registry().ModelOf(a)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, orm.Label(m, a), "Girl wins €12.500 in lottery")
	})
}

// Go: Label is Django's str(); Go has no repr, so the repr() assertions have
// no counterpart. The label of an unsaved instance shows Django's None for
// the zero primary key.
//
// Ported from Django: tests/str/tests.py::SimpleTests.test_defaults
func TestStrDefaults(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("str", &Default{}))
	m, ok := reg.ModelOf(&Default{})
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, orm.Label(m, &Default{}), "Default object (None)")
	djangotest.AssertEqual(t, orm.Label(m, &Default{ID: 100}), "Default object (100)")
}
