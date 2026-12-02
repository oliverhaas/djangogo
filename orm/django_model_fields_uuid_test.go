package orm_test

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// relatedToUUIDModel is Django's RelatedToUUIDModel in
// tests/model_fields/models.py.
type relatedToUUIDModel struct {
	ID     int64
	UUIDFk orm.FK[primaryKeyUUIDModel] `orm:"on_delete=cascade"`
}

// uuidChild is Django's UUIDChild, a child of primaryKeyUUIDModel.
type uuidChild struct {
	primaryKeyUUIDModel
}

// uuidGrandchild is Django's UUIDGrandchild, a child of uuidChild.
type uuidGrandchild struct {
	uuidChild
}

// uuidPKModels returns the models of the TestAsPrimaryKey tests.
func uuidPKModels() []any {
	return []any{djangotest.App("model_fields",
		&primaryKeyUUIDModel{}, &relatedToUUIDModel{}, &uuidChild{}, &uuidGrandchild{},
	)}
}

// uuidField returns the UUID field of uuidModel.
func uuidField(t *testing.T) *orm.Field {
	t.Helper()
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &uuidModel{}))
	m, _ := reg.ModelOf(&uuidModel{})
	f, ok := m.FieldByName("Field")
	if !ok {
		t.Fatal("no field Field")
	}
	return f
}

// Ported from Django: tests/model_fields/test_uuid.py::TestSaveLoad.test_pk_validated
func TestUUIDFieldPKValidated(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		_, err := orm.Query[primaryKeyUUIDModel](db).Get(ctx, "pk", map[string]any{})
		assertErrorContains(t, err, "is not a valid UUID")
		_, err = orm.Query[primaryKeyUUIDModel](db).Get(ctx, "pk", []any{})
		assertErrorContains(t, err, "is not a valid UUID")
	})
}

// No Go counterpart: tests/model_fields/test_uuid.py::TestMethods.test_deconstruct
// checks the keyword arguments of UUIDField.deconstruct(); a Go field is a
// struct field with tags, which TestUUIDFieldSaveLoad covers.

// Ported from Django: tests/model_fields/test_uuid.py::TestMethods.test_to_python
func TestUUIDFieldToPython(t *testing.T) {
	got, err := uuidField(t).ToPython(nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, nil)
}

// Ported from Django: tests/model_fields/test_uuid.py::TestMethods.test_to_python_int_values
//
// Go: an integer of more than 64 bits is a *big.Int.
func TestUUIDFieldToPythonIntValues(t *testing.T) {
	f := uuidField(t)
	got, err := f.ToPython(0)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any(orm.MustUUID("00000000-0000-0000-0000-000000000000")))
	// Works for integers less than 128 bits.
	maxValue := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	got, err = f.ToPython(maxValue)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any(orm.MustUUID("ffffffff-ffff-ffff-ffff-ffffffffffff")))
}

// Ported from Django: tests/model_fields/test_uuid.py::TestMethods.test_to_python_int_too_large
func TestUUIDFieldToPythonIntTooLarge(t *testing.T) {
	// Fails for integers larger than 128 bits.
	_, err := uuidField(t).ToPython(new(big.Int).Lsh(big.NewInt(1), 128))
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("ToPython(2**128) = %v, want a *ValidationError", err)
	}
}

// Ported from Django: tests/model_fields/test_uuid.py::TestQuerying.test_filter_with_expr
//
// Go: Django's assertSequenceEqualWithoutHyphens expects no row on a backend
// with a native UUID type, PostgreSQL, which stores the value with hyphens.
func TestUUIDFieldFilterWithExpr(t *testing.T) {
	djangotest.EachDB(t, []any{&nullableUUIDModel{}}, func(t *testing.T, db *orm.DB) {
		u0 := orm.MustUUID("25d405be-4895-4d50-9b2e-d6695359ce47")
		u1 := orm.MustUUID("550e8400e29b41d4a716446655440000")
		create(t, db, &nullableUUIDModel{Field: &u0})
		o1 := create(t, db, &nullableUUIDModel{Field: &u1})
		create(t, db, &nullableUUIDModel{})
		ids := func(qs *orm.QuerySet[nullableUUIDModel]) []int64 {
			t.Helper()
			rows := mustAll(t, qs.OrderBy("id"))
			out := make([]int64, 0, len(rows))
			for _, r := range rows {
				out = append(out, r.ID)
			}
			return out
		}
		withoutHyphens := []int64{o1.ID}
		if db.Dialect().Name() == "postgres" {
			withoutHyphens = []int64{}
		}
		djangotest.AssertEqual(t, ids(orm.Query[nullableUUIDModel](db).
			Annotate("value", orm.Concat(orm.Value("8400"), orm.Value("e29b"))).
			Filter("field__contains", orm.F("value"))), withoutHyphens)
		djangotest.AssertEqual(t, ids(orm.Query[nullableUUIDModel](db).
			Annotate("value", orm.Concat(orm.Value("8400"), orm.Value("-"), orm.Value("e29b"))).
			Filter("field__contains", orm.F("value"))), []int64{o1.ID})
		djangotest.AssertEqual(t, ids(orm.Query[nullableUUIDModel](db).
			Annotate("value", orm.Repeat(orm.Value("0"), 4)).
			Filter("field__contains", orm.F("value"))), []int64{o1.ID})
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestValidation.test_invalid_uuid
func TestUUIDFieldInvalidUUID(t *testing.T) {
	_, err := uuidField(t).Clean("550e8400", nil)
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Clean = %v, want a *ValidationError", err)
	}
	djangotest.AssertEqual(t, ve.Code, "invalid")
	djangotest.AssertEqual(t, ve.Format(), "“550e8400” is not a valid UUID.")
}

// Ported from Django: tests/model_fields/test_uuid.py::TestValidation.test_uuid_instance_ok
func TestUUIDFieldUUIDInstanceOK(t *testing.T) {
	if _, err := uuidField(t).Clean(orm.NewUUID(), nil); err != nil {
		t.Fatalf("Clean: %v", err)
	}
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKey.test_uuid_pk_on_save
func TestUUIDFieldPKOnSave(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		saved := create(t, db, &primaryKeyUUIDModel{ID: orm.UUID{}})
		loaded := mustGet(t, orm.Query[primaryKeyUUIDModel](db))
		if loaded.ID.IsZero() {
			t.Fatal("loaded.ID is zero")
		}
		djangotest.AssertEqual(t, loaded.ID, saved.ID)
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKey.test_underlying_field
func TestUUIDFieldUnderlyingField(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		pkModel := create(t, db, &primaryKeyUUIDModel{})
		create(t, db, &relatedToUUIDModel{UUIDFk: fkOf(pkModel)})
		related := mustGet(t, orm.Query[relatedToUUIDModel](db))
		target, err := related.UUIDFk.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		djangotest.AssertEqual(t, any(target.ID), related.UUIDFk.Key())
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKey.test_update_with_related_model_instance
func TestUUIDFieldUpdateWithRelatedModelInstance(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// regression for #24611
		u1 := create(t, db, &primaryKeyUUIDModel{})
		u2 := create(t, db, &primaryKeyUUIDModel{})
		r := create(t, db, &relatedToUUIDModel{UUIDFk: fkOf(u1)})
		if _, err := orm.Query[relatedToUUIDModel](db).Update(ctx, "uuid_fk", u2); err != nil {
			t.Fatalf("Update: %v", err)
		}
		if err := orm.Query[relatedToUUIDModel](db).RefreshFromDB(ctx, r); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, r.UUIDFk.Key(), any(u2.ID))
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKey.test_update_with_related_model_id
func TestUUIDFieldUpdateWithRelatedModelID(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		u1 := create(t, db, &primaryKeyUUIDModel{})
		u2 := create(t, db, &primaryKeyUUIDModel{})
		r := create(t, db, &relatedToUUIDModel{UUIDFk: fkOf(u1)})
		if _, err := orm.Query[relatedToUUIDModel](db).Update(ctx, "uuid_fk", u2.ID); err != nil {
			t.Fatalf("Update: %v", err)
		}
		if err := orm.Query[relatedToUUIDModel](db).RefreshFromDB(ctx, r); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, r.UUIDFk.Key(), any(u2.ID))
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKey.test_two_level_foreign_keys
//
// Go: the parent link of a child is the primary key of its embedded parent,
// so uuidchild_ptr_id is gc.ID.
func TestUUIDFieldTwoLevelForeignKeys(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		gc := &uuidGrandchild{}
		// exercises ForeignKey.get_db_prep_value()
		if err := orm.Query[uuidGrandchild](db).Save(ctx, gc); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if gc.ID.IsZero() {
			t.Fatal("gc.ID is zero after the save")
		}
		if err := orm.Query[uuidGrandchild](db).RefreshFromDB(ctx, gc); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		if gc.ID.IsZero() {
			t.Fatal("gc.ID is zero after the refresh")
		}
		djangotest.AssertEqual(t, mustCount(t, orm.Query[uuidChild](db).Filter("pk", gc.ID)), int64(1))
	})
}

// Ported from Django: tests/model_fields/test_uuid.py::TestAsPrimaryKeyTransactionTests.test_unsaved_fk
//
// Go: a struct takes its default primary key on the save, not when it is
// built, so the test sets the key of the unsaved row.
func TestUUIDFieldUnsavedFK(t *testing.T) {
	djangotest.EachDB(t, uuidPKModels(), func(t *testing.T, db *orm.DB) {
		u1 := &primaryKeyUUIDModel{ID: orm.NewUUID()}
		err := orm.Query[relatedToUUIDModel](db).Create(context.Background(), &relatedToUUIDModel{UUIDFk: fkOf(u1)})
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("Create = %v, want ErrIntegrity", err)
		}
	})
}
