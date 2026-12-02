package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mamUser is tests/m2m_and_m2o/models.py::User.
type mamUser struct {
	ID       int64
	Username string `orm:"max_length=20"`
}

// mamIssue is tests/m2m_and_m2o/models.py::Issue: a many-to-many and a
// many-to-one relation to the same model, told apart by their related names.
type mamIssue struct {
	ID     int64
	Num    int
	Cc     orm.M2M[mamUser] `orm:"blank;related_name=test_issue_cc"`
	Client orm.FK[mamUser]  `orm:"on_delete=cascade;related_name=test_issue_client"`
}

// Meta orders the issues by number.
func (mamIssue) Meta() orm.Meta { return orm.Meta{Ordering: []string{"num"}} }

// mamStringReferenceModel is tests/m2m_and_m2o/models.py::StringReferenceModel.
type mamStringReferenceModel struct {
	ID     int64
	Others orm.M2M[mamStringReferenceModel]
}

// mamModels returns the model list for the m2m_and_m2o test app.
func mamModels() []any {
	return []any{djangotest.App("m2m_and_m2o", &mamUser{}, &mamIssue{}, &mamStringReferenceModel{})}
}

// Go: GetField returns the reverse relation, whose QueryName is Django's
// field.related_query_name().
//
// Ported from Django: tests/m2m_and_m2o/tests.py::RelatedObjectTests.test_related_objects_have_name_attribute
func TestRelatedObjectsHaveNameAttribute(t *testing.T) {
	reg := djangotest.NewRegistry(t, mamModels()...)
	m, ok := reg.ModelOf(&mamUser{})
	djangotest.AssertEqual(t, ok, true)
	for _, name := range []string{"test_issue_client", "test_issue_cc"} {
		f, err := m.GetField(name)
		djangotest.AssertEqual(t, err, nil)
		rev, ok := f.(*orm.ReverseRelation)
		djangotest.AssertEqual(t, ok, true)
		djangotest.AssertEqual(t, rev.QueryName, name)
	}
}

// Ported from Django: tests/m2m_and_m2o/tests.py::RelatedObjectTests.test_m2m_and_m2o
func TestM2MAndM2O(t *testing.T) {
	djangotest.EachDB(t, mamModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		r := create(t, db, &mamUser{Username: "russell"})
		g := create(t, db, &mamUser{Username: "gustav"})

		create(t, db, &mamIssue{Num: 1, Client: fkOf(r)})
		i2 := create(t, db, &mamIssue{Num: 2, Client: fkOf(r)})
		if err := orm.Many[mamUser](db, i2, "cc").Add(ctx, r); err != nil {
			t.Fatal(err)
		}
		i3 := create(t, db, &mamIssue{Num: 3, Client: fkOf(g)})
		if err := orm.Many[mamUser](db, i3, "cc").Add(ctx, r); err != nil {
			t.Fatal(err)
		}

		issues := func() *orm.QuerySet[mamIssue] { return orm.Query[mamIssue](db) }
		num := func(i mamIssue) int { return i.Num }
		djangotest.AssertQuerySetEqual(t, issues().Filter("client", r.ID), []int{1, 2}, num)
		djangotest.AssertQuerySetEqual(t, issues().Filter("client", g.ID), []int{3}, num)
		djangotest.AssertQuerySetEqual(t, issues().Filter("cc__id__exact", g.ID), []int{}, num)
		djangotest.AssertQuerySetEqual(t, issues().Filter("cc__id__exact", r.ID), []int{2, 3}, num)

		// These queries combine results from the m2m and the m2o relationships.
		// They're three ways of saying the same thing.
		djangotest.AssertQuerySetEqual(t,
			issues().Filter(orm.Q("cc__id__exact", r.ID).Or(orm.Q("client", r.ID))), []int{1, 2, 3}, num)
		djangotest.AssertQuerySetEqual(t,
			issues().Filter("cc__id__exact", r.ID).Or(issues().Filter("client", r.ID)), []int{1, 2, 3}, num)
		djangotest.AssertQuerySetEqual(t,
			issues().Filter(orm.Q("client", r.ID).Or(orm.Q("cc__id__exact", r.ID))), []int{1, 2, 3}, num)
	})
}

// Ported from Django: tests/m2m_and_m2o/tests.py::RelatedObjectUnicodeTests.test_m2m_with_unicode_reference
func TestM2MWithUnicodeReference(t *testing.T) {
	djangotest.EachDB(t, mamModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m1 := create(t, db, &mamStringReferenceModel{})
		m2 := create(t, db, &mamStringReferenceModel{})
		others := orm.Many[mamStringReferenceModel](db, m2, "others")
		if err := others.Add(ctx, m1); err != nil {
			t.Fatal(err)
		}
		if err := orm.Query[mamStringReferenceModel](db).Save(ctx, m2); err != nil {
			t.Fatal(err)
		}
		if _, err := others.All(ctx); err != nil {
			t.Fatal(err)
		}
	})
}
