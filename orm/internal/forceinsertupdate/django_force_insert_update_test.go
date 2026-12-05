package forceinsertupdate_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// save saves obj with opts and fails the test on an error.
func save[T any](t *testing.T, db *orm.DB, obj *T, opts ...orm.SaveOption) {
	t.Helper()
	if err := orm.Query[T](db).Save(context.Background(), obj, opts...); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// create creates obj and fails the test on an error.
func create[T any](t *testing.T, db *orm.DB, obj *T) {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

// atomicSave saves obj with opts in an atomic block and returns the error,
// Django's save() inside transaction.atomic().
func atomicSave[T any](db *orm.DB, obj *T, opts ...orm.SaveOption) error {
	return db.Atomic(context.Background(), func(ctx context.Context) error {
		return orm.Query[T](db).Save(ctx, obj, opts...)
	})
}

// assertErrorContains checks that err is an error whose text holds want.
func assertErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one containing %q", err, want)
	}
}

// assertIntegrityError checks that err is an integrity error.
func assertIntegrityError(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, orm.ErrIntegrity) {
		t.Errorf("got error %v, want an integrity error", err)
	}
}

// counterValue returns the value of the counter with the primary key pk.
func counterValue(t *testing.T, db *orm.DB, pk int64) int64 {
	t.Helper()
	c, err := orm.Query[SubCounter](db).Get(context.Background(), "pk", pk)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return c.Value
}

// Ported from Django: tests/force_insert_update/tests.py::ForceTests.test_force_update
//
// Go: Django's loop over DatabaseError, ObjectNotUpdated and
// WithCustomPK.NotUpdated checks the one sentinel orm.ErrNotUpdated.
func TestForceUpdate(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		c := &Counter{Name: "one", Value: 1}
		create(t, db, c)

		// The normal case
		c.Value = 2
		save(t, db, c)
		// Same thing, via an update
		c.Value = 3
		save(t, db, c, orm.ForceUpdate())

		// Won't work because force_update and force_insert are mutually
		// exclusive
		c.Value = 4
		err := orm.Query[Counter](db).Save(context.Background(), c, orm.ForceInsert(), orm.ForceUpdate())
		assertErrorContains(t, err, "cannot force both insert and updating in model saving")

		// Try to update something that doesn't have a primary key in the
		// first place.
		c1 := &Counter{Name: "two", Value: 2}
		assertErrorContains(t, atomicSave(db, c1, orm.ForceUpdate()),
			"cannot force an update in save() with no primary key")
		save(t, db, c1, orm.ForceInsert())

		// Won't work because we can't insert a pk of the same value.
		c.Value = 5
		assertIntegrityError(t, atomicSave(db, c, orm.ForceInsert()))

		// Trying to update should still fail, even with manual primary keys,
		// if the data isn't in the database already.
		obj := &WithCustomPK{Name: 1, Value: 1}
		err = atomicSave(db, obj, orm.ForceUpdate())
		assertErrorContains(t, err, "forced update did not affect any rows")
		if !errors.Is(err, orm.ErrNotUpdated) {
			t.Errorf("got error %v, want one that wraps orm.ErrNotUpdated", err)
		}
	})
}

// Ported from Django: tests/force_insert_update/tests.py::InheritanceTests.test_force_update_on_inherited_model
func TestForceUpdateOnInheritedModel(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		a := &InheritedCounter{Counter: Counter{Name: "count", Value: 1}, Tag: "spam"}
		save(t, db, a)
		save(t, db, a, orm.ForceUpdate())
	})
}

// Ported from Django: tests/force_insert_update/tests.py::InheritanceTests.test_force_update_on_proxy_model
func TestForceUpdateOnProxyModel(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		a := &ProxyCounter{Counter{Name: "count", Value: 1}}
		save(t, db, a)
		save(t, db, a, orm.ForceUpdate())
	})
}

// Ported from Django: tests/force_insert_update/tests.py::InheritanceTests.test_force_update_on_inherited_model_without_fields
//
// Issue 13864: force_update fails on subclassed models, if they don't
// specify custom fields.
func TestForceUpdateOnInheritedModelWithoutFields(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		a := &SubCounter{Counter{Name: "count", Value: 1}}
		save(t, db, a)
		a.Value = 2
		save(t, db, a, orm.ForceUpdate())
	})
}

// No Go counterpart: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_not_bool_or_tuple
// passes force_insert values of other types; ForceInsert is an option that
// takes models.

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_not_model
//
// Go: a value of a model struct names its model, so Django's second case, an
// instance of Counter, is valid here.
func TestForceInsertNotModel(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		assertErrorContains(t, atomicSave(db, &Counter{}, orm.ForceInsert(time.Time{})),
			"invalid force_insert member: time.Time must be a model")
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_not_base
func TestForceInsertNotBase(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		err := orm.Query[Counter](db).Save(context.Background(), &Counter{}, orm.ForceInsert(SubCounter{}))
		assertErrorContains(t, err, "invalid force_insert member: SubCounter must be a base of Counter")
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_false
//
// Go: Django's force_insert=False and force_insert=() are a Save without
// ForceInsert, which the second save checks.
func TestForceInsertFalse(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		obj := &SubCounter{Counter{ID: 1, Value: 0}}
		djangotest.AssertNumQueries(t, db, 3, func() { create(t, db, obj) })
		djangotest.AssertNumQueries(t, db, 2, func() { save(t, db, &SubCounter{Counter{ID: obj.ID, Value: 1}}) })
		djangotest.AssertEqual(t, counterValue(t, db, obj.ID), int64(1))
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_false_with_existing_parent
func TestForceInsertFalseWithExistingParent(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		parent := &Counter{ID: 1, Value: 1}
		create(t, db, parent)
		djangotest.AssertNumQueries(t, db, 2, func() { create(t, db, &SubCounter{Counter{ID: parent.ID, Value: 2}}) })
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_parent
func TestForceInsertParent(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		djangotest.AssertNumQueries(t, db, 3, func() {
			save(t, db, &SubCounter{Counter{ID: 1, Value: 1}}, orm.ForceInsert())
		})
		// Force insert a new parent and don't UPDATE first.
		djangotest.AssertNumQueries(t, db, 2, func() {
			save(t, db, &SubCounter{Counter{ID: 2, Value: 1}}, orm.ForceInsert(Counter{}))
		})
		djangotest.AssertNumQueries(t, db, 2, func() {
			save(t, db, &SubCounter{Counter{ID: 3, Value: 1}}, orm.ForceInsert(orm.AllParents))
		})
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_with_grandparent
func TestForceInsertWithGrandparent(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		subSub := func(pk int64) *SubSubCounter { return &SubSubCounter{SubCounter{Counter{ID: pk, Value: 1}}} }
		djangotest.AssertNumQueries(t, db, 4, func() { save(t, db, subSub(1), orm.ForceInsert()) })
		// Force insert parents on all levels and don't UPDATE first.
		djangotest.AssertNumQueries(t, db, 3, func() { save(t, db, subSub(2), orm.ForceInsert(orm.AllParents)) })
		djangotest.AssertNumQueries(t, db, 3, func() { save(t, db, subSub(3), orm.ForceInsert(Counter{})) })
		// Force insert only the last parent.
		djangotest.AssertNumQueries(t, db, 4, func() { save(t, db, subSub(4), orm.ForceInsert(SubCounter{})) })
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_with_existing_grandparent
func TestForceInsertWithExistingGrandparent(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		subSub := func(pk int64) *SubSubCounter { return &SubSubCounter{SubCounter{Counter{ID: pk, Value: 1}}} }
		// Force insert only the last child.
		grandparent := &Counter{ID: 1, Value: 1}
		create(t, db, grandparent)
		djangotest.AssertNumQueries(t, db, 4, func() { save(t, db, subSub(grandparent.ID), orm.ForceInsert()) })
		// Force insert a parent, and don't force insert a grandparent.
		grandparent = &Counter{ID: 2, Value: 1}
		create(t, db, grandparent)
		djangotest.AssertNumQueries(t, db, 3, func() {
			save(t, db, subSub(grandparent.ID), orm.ForceInsert(SubCounter{}))
		})
		// Force insert parents on all levels, grandparent conflicts.
		grandparent = &Counter{ID: 3, Value: 1}
		create(t, db, grandparent)
		assertIntegrityError(t, atomicSave(db, subSub(grandparent.ID), orm.ForceInsert(Counter{})))
	})
}

// Ported from Django: tests/force_insert_update/tests.py::ForceInsertInheritanceTests.test_force_insert_diamond_mti
func TestForceInsertDiamondMTI(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		// Go: the struct holds Counter twice, and Go promotes neither ID
		// nor Value. The ORM reads the copy of the first parent.
		diamond := func(pk int64) *DiamondSubSubCounter {
			return &DiamondSubSubCounter{SubCounter: SubCounter{Counter{ID: pk, Value: 1}}}
		}
		// Force insert all parents.
		djangotest.AssertNumQueries(t, db, 4, func() {
			save(t, db, diamond(1), orm.ForceInsert(Counter{}, SubCounter{}, OtherSubCounter{}))
		})
		djangotest.AssertNumQueries(t, db, 4, func() { save(t, db, diamond(2), orm.ForceInsert(orm.AllParents)) })
		// Force insert parents, and don't force insert a common grandparent.
		djangotest.AssertNumQueries(t, db, 5, func() {
			save(t, db, diamond(3), orm.ForceInsert(SubCounter{}, OtherSubCounter{}))
		})
		grandparent := &Counter{ID: 4, Value: 1}
		create(t, db, grandparent)
		djangotest.AssertNumQueries(t, db, 4, func() {
			save(t, db, diamond(grandparent.ID), orm.ForceInsert(SubCounter{}, OtherSubCounter{}))
		})
		// Force insert all parents, grandparent conflicts.
		grandparent = &Counter{ID: 5, Value: 1}
		create(t, db, grandparent)
		assertIntegrityError(t, atomicSave(db, diamond(grandparent.ID), orm.ForceInsert(orm.AllParents)))
	})
}
