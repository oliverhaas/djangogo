package orm_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// rvDumbCategory is Django's queries.DumbCategory.
type rvDumbCategory struct {
	ID int64
}

// rvReturningModel is Django's queries.ReturningModel.
//
// Go: Django's CreatedField is a DateTimeField with db_returning and
// default=Now; db_default=Now() returns the column the same way.
type rvReturningModel struct {
	ID      int64
	Created time.Time `orm:"editable=false"`
}

// Meta gives created its database default.
func (rvReturningModel) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{"created": orm.Now()}}
}

// rvNonIntegerPKReturningModel is Django's
// queries.NonIntegerPKReturningModel.
type rvNonIntegerPKReturningModel struct {
	Created time.Time `orm:"pk;editable=false"`
}

// Meta gives the primary key its database default.
func (rvNonIntegerPKReturningModel) Meta() orm.Meta {
	return orm.Meta{DBDefault: map[string]orm.Expr{"created": orm.Now()}}
}

// rvModels returns the models of the ReturningValuesTests.
func rvModels() []any {
	return []any{djangotest.App("queries",
		&rvDumbCategory{}, &rvReturningModel{}, &rvNonIntegerPKReturningModel{})}
}

// rvLastInsert creates obj and returns the SQL of its INSERT.
func rvLastInsert[T any](t *testing.T, db *orm.DB, obj *T) string {
	t.Helper()
	capture := djangotest.CaptureQueries(db)
	err := orm.Query[T](db).Create(context.Background(), obj)
	queries := capture.Queries()
	capture.Stop()
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return queries[len(queries)-1].SQL
}

// Ported from Django: tests/queries/test_db_returning.py::ReturningValuesTests.test_insert_returning
//
// Go: the RETURNING clause names the columns without their table.
func TestReturningValuesInsertReturning(t *testing.T) {
	djangotest.EachDB(t, rvModels(), func(t *testing.T, db *orm.DB) {
		sql := rvLastInsert(t, db, &rvDumbCategory{})
		if !strings.Contains(sql, `RETURNING "id"`) {
			t.Fatalf("%q has no RETURNING of the key", sql)
		}
	})
}

// Ported from Django: tests/queries/test_db_returning.py::ReturningValuesTests.test_insert_returning_non_integer
func TestReturningValuesInsertReturningNonInteger(t *testing.T) {
	djangotest.EachDB(t, rvModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &rvNonIntegerPKReturningModel{})
		if obj.Created.IsZero() {
			t.Fatal("created was not returned")
		}
	})
}

// Ported from Django: tests/queries/test_db_returning.py::ReturningValuesTests.test_insert_returning_non_integer_from_literal_value
func TestReturningValuesInsertReturningNonIntegerFromLiteralValue(t *testing.T) {
	djangotest.EachDB(t, rvModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &rvNonIntegerPKReturningModel{Created: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)})
		if obj.Created.IsZero() {
			t.Fatal("created is zero")
		}
		got, err := orm.Query[rvNonIntegerPKReturningModel](db).Get(context.Background(), "pk", obj.Created)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		djangotest.AssertEqual(t, got.Created.Equal(obj.Created), true)
	})
}

// Ported from Django: tests/queries/test_db_returning.py::ReturningValuesTests.test_insert_returning_multiple
func TestReturningValuesInsertReturningMultiple(t *testing.T) {
	djangotest.EachDB(t, rvModels(), func(t *testing.T, db *orm.DB) {
		obj := &rvReturningModel{}
		sql := rvLastInsert(t, db, obj)
		if !strings.Contains(sql, `RETURNING "id", "created"`) {
			t.Fatalf("%q has no RETURNING of the key and created", sql)
		}
		djangotest.AssertEqual(t, strings.Count(strings.SplitN(sql, "RETURNING ", 2)[1], `"created"`), 1)
		if obj.ID == 0 || obj.Created.IsZero() {
			t.Fatalf("returned values not set: %+v", obj)
		}
	})
}

// Ported from Django: tests/queries/test_db_returning.py::ReturningValuesTests.test_bulk_insert
func TestReturningValuesBulkInsert(t *testing.T) {
	djangotest.EachDB(t, rvModels(), func(t *testing.T, db *orm.DB) {
		objs := []*rvReturningModel{{}, {ID: 1 << 11}, {}}
		if err := orm.Query[rvReturningModel](db).BulkCreate(context.Background(), objs); err != nil {
			t.Fatalf("BulkCreate: %v", err)
		}
		for i, obj := range objs {
			if obj.ID == 0 || obj.Created.IsZero() {
				t.Errorf("objs[%d] = %+v, want key and created", i, obj)
			}
		}
	})
}

// No Go counterpart: tests/queries/test_sqlcompiler.py::SQLCompilerTest.test_repr
// (the compiler is internal and has no Python repr).
