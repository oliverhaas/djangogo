package unmanagedmodels_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/unmanaged_models/tests.py::SimpleTests.test_simple
//
// The test database is created without errors, and the rows written through
// the first set of models are read back through the second one.
func TestSimple(t *testing.T) {
	djangotest.EachDB(t, unmanagedModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		a := &A01{FA: "foo", FB: 42}
		if err := orm.Query[A01](db).Create(ctx, a); err != nil {
			t.Fatalf("create A01: %v", err)
		}
		b := &B01{FA: "fred", FB: 1729}
		b.FkA.SetPK(a.ID)
		if err := orm.Query[B01](db).Create(ctx, b); err != nil {
			t.Fatalf("create B01: %v", err)
		}
		c := &C01{FA: "barney", FB: 1}
		if err := orm.Query[C01](db).Create(ctx, c); err != nil {
			t.Fatalf("create C01: %v", err)
		}
		if err := orm.Many[A01](db, c, "mm_a").Set(ctx, []*A01{a}); err != nil {
			t.Fatalf("set mm_a: %v", err)
		}

		a2s, err := orm.Query[A02](db).All(ctx)
		if err != nil || len(a2s) == 0 {
			t.Fatalf("A02 rows = %v, %v", a2s, err)
		}
		djangotest.AssertEqual(t, a2s[0].FA, "foo")

		b2s, err := orm.Query[B02](db).All(ctx)
		if err != nil || len(b2s) == 0 {
			t.Fatalf("B02 rows = %v, %v", b2s, err)
		}
		djangotest.AssertEqual(t, b2s[0].FA, "fred")
		fkA, err := b2s[0].FkA.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("fetch B02.fk_a: %v", err)
		}
		djangotest.AssertEqual(t, fkA.FA, "foo")

		none, err := orm.Query[C02](db).Filter("fa", nil).All(ctx)
		if err != nil {
			t.Fatalf("filter fa=nil: %v", err)
		}
		djangotest.AssertEqual(t, len(none), 0)

		resp, err := orm.Query[C02](db).Filter("mm_a", a.ID).All(ctx)
		if err != nil {
			t.Fatalf("filter mm_a: %v", err)
		}
		djangotest.AssertEqual(t, len(resp), 1)
		djangotest.AssertEqual(t, resp[0].FA, "barney")
	})
}

// m2mTable returns the join table of the many-to-many field name of model.
func m2mTable(t *testing.T, db *orm.DB, model any, name string) string {
	t.Helper()
	m, ok := db.Registry().ModelOf(model)
	if !ok {
		t.Fatalf("model %T is not registered", model)
	}
	f, ok := m.ManyToManyField(name)
	if !ok || f.Rel.Through == nil {
		t.Fatalf("model %s has no many-to-many field %s", m.Label(), name)
	}
	return f.Rel.Through.Table()
}

// Ported from Django: tests/unmanaged_models/tests.py::ManyToManyUnmanagedTests.test_many_to_many_between_unmanaged
func TestManyToManyBetweenUnmanaged(t *testing.T) {
	djangotest.EachDB(t, unmanagedModels(), func(t *testing.T, db *orm.DB) {
		table := m2mTable(t, db, &Unmanaged2{}, "mm")
		djangotest.AssertEqual(t, table, "unmanaged_models_proxy2_mm")
		djangotest.AssertTableNotExists(t, db, table)
	})
}

// Ported from Django: tests/unmanaged_models/tests.py::ManyToManyUnmanagedTests.test_many_to_many_between_unmanaged_and_managed
func TestManyToManyBetweenUnmanagedAndManaged(t *testing.T) {
	djangotest.EachDB(t, unmanagedModels(), func(t *testing.T, db *orm.DB) {
		table := m2mTable(t, db, &Managed1{}, "mm")
		djangotest.AssertEqual(t, table, "unmanaged_models_managed1_mm")
		djangotest.AssertTableExists(t, db, table)
	})
}
