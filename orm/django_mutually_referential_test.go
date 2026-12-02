package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mrefParent is tests/mutually_referential/models.py::Parent: a foreign key
// to mrefChild, which has a foreign key back.
type mrefParent struct {
	ID        int64
	Name      string            `orm:"max_length=100"`
	Bestchild orm.FK[mrefChild] `orm:"on_delete=set_null;null;related_name=favored_by"`
}

// mrefChild is tests/mutually_referential/models.py::Child.
type mrefChild struct {
	ID     int64
	Name   string             `orm:"max_length=100"`
	Parent orm.FK[mrefParent] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/mutually_referential/tests.py::MutuallyReferentialTests.test_mutually_referential
func TestMutuallyReferential(t *testing.T) {
	models := []any{djangotest.App("mutually_referential", &mrefParent{}, &mrefChild{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Create a Parent
		q := create(t, db, &mrefParent{Name: "Elizabeth"})

		// Create some children
		children := orm.RelatedSet[mrefChild](db, q, "mrefchild_set")
		c := &mrefChild{Name: "Charles"}
		if err := children.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
		if err := children.Create(ctx, &mrefChild{Name: "Edward"}); err != nil {
			t.Fatal(err)
		}

		// Set the best child
		// No assertion require here; if basic assignment and
		// deletion works, the test passes.
		q.Bestchild = fkOf(c)
		if err := orm.Query[mrefParent](db).Save(ctx, q); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[mrefParent](db).Filter("pk", q.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
	})
}
