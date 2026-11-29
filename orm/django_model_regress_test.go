package orm_test

import (
	"context"
	"testing"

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

// modelRegressModels returns the models of the model_regress app.
func modelRegressModels() []any {
	return []any{djangotest.App("model_regress", &mrModel1{}, &mrModel2{}, &mrModel3{})}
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
