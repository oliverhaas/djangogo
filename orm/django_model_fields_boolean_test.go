package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mfField returns the field name of the model of obj.
func mfField(t *testing.T, obj any, name string) *orm.Field {
	t.Helper()
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", obj))
	m, _ := reg.ModelOf(obj)
	f, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("no field %s", name)
	}
	return f
}

// Go fields have no get_prep_value; a lookup value goes through it, so the
// test filters with each value.
//
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_booleanfield_get_prep_value
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_nullbooleanfield_get_prep_value
func TestBooleanFieldGetPrepValue(t *testing.T) {
	djangotest.EachDB(t, []any{&boolModel{}, &nullBoolModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		tr, fa := true, false
		djangotest.AssertEqual(t, orm.Query[boolModel](db).BulkCreate(ctx,
			[]*boolModel{{BField: true}, {BField: false}}), nil)
		djangotest.AssertEqual(t, orm.Query[nullBoolModel](db).BulkCreate(ctx,
			[]*nullBoolModel{{NBField: &tr}, {NBField: &fa}, {NBField: nil}}), nil)
		for _, c := range []struct {
			value any
			want  bool
		}{{true, true}, {"1", true}, {1, true}, {false, false}, {"0", false}, {0, false}} {
			got, err := orm.Query[boolModel](db).Get(ctx, "b_field", c.value)
			djangotest.AssertEqual(t, err, nil)
			djangotest.AssertEqual(t, got.BField, c.want)
			gotNull, err := orm.Query[nullBoolModel](db).Get(ctx, "nb_field", c.value)
			djangotest.AssertEqual(t, err, nil)
			djangotest.AssertEqual(t, gotNull.NBField, &c.want)
		}
		gotNull, err := orm.Query[nullBoolModel](db).Get(ctx, "nb_field", nil)
		djangotest.AssertEqual(t, err, nil)
		if gotNull.NBField != nil {
			t.Fatalf("got %v, want nil", *gotNull.NBField)
		}
	})
}

// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_booleanfield_to_python
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_nullbooleanfield_to_python
func TestBooleanFieldToPython(t *testing.T) {
	for _, f := range []*orm.Field{mfField(t, &boolModel{}, "BField"), mfField(t, &nullBoolModel{}, "NBField")} {
		got, err := f.ToPython(1)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, any(true))
		got, err = f.ToPython(0)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got, any(false))
	}
}

// A Go bool is never nil: a new BooleanModel holds false and saves without
// an error, where Django's holds None and violates NOT NULL.
//
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_null_default
func TestBooleanFieldNullDefault(t *testing.T) {
	// A BooleanField has no default.
	djangotest.AssertEqual(t, mfField(t, &boolModel{}, "BField").HasDefault, false)
	djangotest.EachDB(t, []any{&nullBoolModel{}}, func(t *testing.T, db *orm.DB) {
		nb := nullBoolModel{}
		if nb.NBField != nil {
			t.Fatalf("got %v, want nil", *nb.NBField)
		}
		djangotest.AssertEqual(t, orm.Query[nullBoolModel](db).Create(context.Background(), &nb), nil)
	})
}

// Ported from Django: tests/model_fields/test_booleanfield.py::ValidationTest.test_boolean_field_doesnt_accept_empty_input
func TestBooleanFieldDoesntAcceptEmptyInput(t *testing.T) {
	assertCleanError(t, mfField(t, &boolModel{}, "BField"), nil, "null")
}

// Ported from Django: tests/model_fields/test_booleanfield.py::ValidationTest.test_nullbooleanfield_blank
func TestBooleanFieldNullBooleanFieldBlank(t *testing.T) {
	djangotest.EachDB(t, []any{&nullBoolModel{}}, func(t *testing.T, db *orm.DB) {
		djangotest.AssertEqual(t, orm.FullClean(context.Background(), db, &nullBoolModel{NBField: nil}), nil)
	})
}
