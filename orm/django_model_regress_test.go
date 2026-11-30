package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/model_regress/models.py: the chain of
// foreign keys with to_field of ticket #18432.

// mrModel1 is tests/model_regress/models.py::Model1.
type mrModel1 struct {
	ID   int64
	Pkey int64 `orm:"unique;index"`
}

// mrModel2 is tests/model_regress/models.py::Model2.
type mrModel2 struct {
	ID     int64
	Model1 orm.FK[mrModel1] `orm:"on_delete=cascade;unique;to_field=pkey"`
}

// mrModel3 is tests/model_regress/models.py::Model3.
type mrModel3 struct {
	ID     int64
	Model2 orm.FK[mrModel2] `orm:"on_delete=cascade;unique;to_field=model1"`
}

// mrEvent is tests/model_regress/models.py::Event.
type mrEvent struct {
	ID   int64
	When time.Time
}

// modelRegressModels returns the models of the model_regress app.
func modelRegressModels() []any {
	return []any{djangotest.App("model_regress", &mrModel1{}, &mrModel2{}, &mrModel3{}, &mrEvent{})}
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_chained_fks
func TestModelRegressChainedFKs(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m1 := create(t, db, &mrModel1{Pkey: 1000})
		m2 := create(t, db, &mrModel2{Model1: fkOf(m1)})
		create(t, db, &mrModel3{Model2: fkOf(m2)})

		// The actual test for #18432.
		m3, err := orm.Query[mrModel3](db).Get(ctx, "model2", 1000)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		got, err := m3.Model2.Fetch(ctx, db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, m2.ID)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_get_next_prev_by_field
func TestModelRegressGetNextPrevByField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// GetNextBy and GetPreviousBy don't fail when microseconds values
		// are stored in the database.
		at := func(hour, minute, sec, usec int) time.Time {
			return time.Date(2000, 1, 1, hour, minute, sec, usec*1000, time.UTC)
		}
		create(t, db, &mrEvent{When: at(16, 0, 0, 0)})
		create(t, db, &mrEvent{When: at(6, 1, 1, 0)})
		create(t, db, &mrEvent{When: at(13, 1, 1, 0)})
		e := create(t, db, &mrEvent{When: at(12, 0, 20, 24)})
		next, err := orm.GetNextBy(ctx, db, e, "when")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, next.When.Equal(at(13, 1, 1, 0)), true)
		previous, err := orm.GetPreviousBy(ctx, db, e, "when")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, previous.When.Equal(at(6, 1, 1, 0)), true)
	})
}

// Ported from Django: tests/model_regress/tests.py::ModelTests.test_get_next_prev_by_field_unsaved
func TestModelRegressGetNextPrevByFieldUnsaved(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		const msg = "get_next/get_previous cannot be used on unsaved objects"
		_, err := orm.GetNextBy(ctx, db, &mrEvent{}, "when")
		assertErrorContains(t, err, msg)
		_, err = orm.GetPreviousBy(ctx, db, &mrEvent{}, "when")
		assertErrorContains(t, err, msg)
	})
}

// No Django test exists: GetNextBy refuses a field that Django gives no
// get_next_by method, as a field that is not a date or a datetime field.
func TestModelRegressGetNextByNotADateField(t *testing.T) {
	djangotest.EachDB(t, modelRegressModels(), func(t *testing.T, db *orm.DB) {
		e := create(t, db, &mrEvent{When: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)})
		_, err := orm.GetNextBy(context.Background(), db, e, "id")
		assertErrorContains(t, err, "need a date or datetime field that is not null, not mrEvent.id")
	})
}
