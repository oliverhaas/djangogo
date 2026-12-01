package orm_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/validators"
)

// intRangeModel holds a value of each integer kind in an int64, so that a
// value reaches the whole range of the column of its kind.
type intRangeModel struct {
	ID          int64
	SmallInt    int64 `orm:"type=smallint"`
	Int         int64 `orm:"type=int"`
	BigInt      int64 `orm:"type=bigint"`
	PosSmallInt int64 `orm:"type=positive_smallint"`
	PosInt      int64 `orm:"type=positive_int"`
	PosBigInt   int64 `orm:"type=positive_bigint"`
}

// integerKindFields names the field of intRangeModel of each integer kind.
var integerKindFields = []string{"int", "small_int", "big_int", "pos_small_int", "pos_int", "pos_big_int"}

// intRangeWith returns an intRangeModel whose field attr holds v and whose
// other fields hold 0.
func intRangeWith(attr string, v int64) intRangeModel {
	var m intRangeModel
	*intRangeField(&m, attr) = v
	return m
}

// intRangeField returns the field attr of m.
func intRangeField(m *intRangeModel, attr string) *int64 {
	switch attr {
	case "small_int":
		return &m.SmallInt
	case "int":
		return &m.Int
	case "big_int":
		return &m.BigInt
	case "pos_small_int":
		return &m.PosSmallInt
	case "pos_int":
		return &m.PosInt
	case "pos_big_int":
		return &m.PosBigInt
	}
	panic("no field " + attr)
}

// eachIntegerKind runs fn in a subtest for each integer field of
// intRangeModel, with no row in its table, and the field itself.
func eachIntegerKind(t *testing.T, db *orm.DB, fn func(t *testing.T, attr string, f *orm.Field)) {
	t.Helper()
	m := modelOf(t, db, &intRangeModel{})
	for _, attr := range integerKindFields {
		t.Run(attr, func(t *testing.T) {
			if _, err := orm.Query[intRangeModel](db).Delete(context.Background()); err != nil {
				t.Fatal(err)
			}
			f, ok := m.FieldByAttr(attr)
			if !ok {
				t.Fatalf("no field %s", attr)
			}
			fn(t, attr, f)
		})
	}
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_backend_range_save
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_backend_range_save
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_backend_range_save
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_backend_range_save
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_backend_range_save
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_backend_range_save
//
// Go: the range is orm.IntegerFieldRange, the range of the column. The
// instance is saved without FullClean, whose validators check the documented
// range of the kind on every backend (see
// TestIntegerFieldBackendRangeValidation).
func TestIntegerFieldBackendRangeSave(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, f *orm.Field) {
			minVal, maxVal, ok := orm.IntegerFieldRange(db.Dialect(), f)
			djangotest.AssertEqual(t, ok, true)
			for _, c := range []struct {
				value  int64
				lookup string
			}{{minVal, "__lte"}, {maxVal, "__gte"}} {
				inst := intRangeWith(attr, c.value)
				djangotest.AssertEqual(t, orm.Query[intRangeModel](db).Create(ctx, &inst), nil)
				rows := mustAll(t, orm.Query[intRangeModel](db).Filter(attr+c.lookup, c.value))
				djangotest.AssertEqual(t, len(rows), 1)
				djangotest.AssertEqual(t, *intRangeField(&rows[0], attr), c.value)
			}
		})
	})
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_backend_range_validation
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_backend_range_validation
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_backend_range_validation
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_backend_range_validation
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_backend_range_validation
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_backend_range_validation
//
// Go: the validators check the documented range of the kind
// (Field.IntRange) on every backend, not the wider range of an SQLite column
// or of the BIGINT column of an int field on PostgreSQL. No Go value lies
// beyond a bound of the int64 range, so such a bound is not checked.
func TestIntegerFieldBackendRangeValidation(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, f *orm.Field) {
			minVal, maxVal, _ := f.IntRange()
			if minVal > math.MinInt64 {
				inst := intRangeWith(attr, minVal-1)
				assertErrorContains(t, orm.FullClean(ctx, db, &inst),
					fmt.Sprintf("Ensure this value is greater than or equal to %d.", minVal))
				inst = intRangeWith(attr, minVal)
				djangotest.AssertEqual(t, orm.FullClean(ctx, db, &inst), nil)
			}
			if maxVal < math.MaxInt64 {
				inst := intRangeWith(attr, maxVal+1)
				assertErrorContains(t, orm.FullClean(ctx, db, &inst),
					fmt.Sprintf("Ensure this value is less than or equal to %d.", maxVal))
				inst = intRangeWith(attr, maxVal)
				djangotest.AssertEqual(t, orm.FullClean(ctx, db, &inst), nil)
			}
		})
	})
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_backend_range_min_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_backend_range_min_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_backend_range_min_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_backend_range_min_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_backend_range_min_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_backend_range_min_value_lookups
//
// Go: no Go value lies below the int64 range, so a column that reaches its
// minimum skips the test, as Django does for a backend without a minimum.
func TestIntegerFieldBackendRangeMinValueLookups(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, f *orm.Field) {
			minVal, _, _ := orm.IntegerFieldRange(db.Dialect(), f)
			if minVal == math.MinInt64 {
				t.Skip("no Go value lies below the int64 range")
			}
			underflow := minVal - 1
			inst := intRangeWith(attr, minVal)
			djangotest.AssertEqual(t, orm.Query[intRangeModel](db).Create(ctx, &inst), nil)
			obj := mustGet(t, orm.Query[intRangeModel](db), attr, minVal)
			qs := orm.Query[intRangeModel](db)
			djangotest.AssertNumQueries(t, db, 0, func() {
				_, err := qs.Get(ctx, attr, underflow)
				djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
			})
			djangotest.AssertNumQueries(t, db, 1, func() {
				djangotest.AssertEqual(t, mustGet(t, qs, attr+"__gt", underflow), obj)
			})
			djangotest.AssertNumQueries(t, db, 1, func() {
				djangotest.AssertEqual(t, mustGet(t, qs, attr+"__gte", underflow), obj)
			})
			djangotest.AssertNumQueries(t, db, 0, func() {
				_, err := qs.Get(ctx, attr+"__lt", underflow)
				djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
			})
			djangotest.AssertNumQueries(t, db, 0, func() {
				_, err := qs.Get(ctx, attr+"__lte", underflow)
				djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
			})
		})
	})
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_backend_range_max_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_backend_range_max_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_backend_range_max_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_backend_range_max_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_backend_range_max_value_lookups
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_backend_range_max_value_lookups
//
// Go: a uint64 holds the value above the int64 range.
func TestIntegerFieldBackendRangeMaxValueLookups(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, f *orm.Field) {
			_, maxVal, _ := orm.IntegerFieldRange(db.Dialect(), f)
			var overflow any = maxVal + 1
			if maxVal == math.MaxInt64 {
				overflow = uint64(maxVal) + 1
			}
			inst := intRangeWith(attr, maxVal)
			djangotest.AssertEqual(t, orm.Query[intRangeModel](db).Create(ctx, &inst), nil)
			obj := mustGet(t, orm.Query[intRangeModel](db), "pk", inst.ID)
			qs := orm.Query[intRangeModel](db)
			for _, lookup := range []string{"", "__gt", "__gte"} {
				djangotest.AssertNumQueries(t, db, 0, func() {
					_, err := qs.Get(ctx, attr+lookup, overflow)
					djangotest.AssertErrorIs(t, err, orm.ErrDoesNotExist)
				})
			}
			for _, lookup := range []string{"__lt", "__lte"} {
				djangotest.AssertNumQueries(t, db, 1, func() {
					djangotest.AssertEqual(t, mustGet(t, qs, attr+lookup, overflow), obj)
				})
			}
		})
	})
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_coercing
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_coercing
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_coercing
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_coercing
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_coercing
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_coercing
//
// Go: the struct field holds an integer, so only the filter value is text.
func TestIntegerFieldCoercing(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, _ *orm.Field) {
			inst := intRangeWith(attr, 10)
			djangotest.AssertEqual(t, orm.Query[intRangeModel](db).Create(ctx, &inst), nil)
			got := mustGet(t, orm.Query[intRangeModel](db), attr, "10")
			djangotest.AssertEqual(t, *intRangeField(&got, attr), int64(10))
		})
	})
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_invalid_value
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_invalid_value
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_invalid_value
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_invalid_value
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_invalid_value
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_invalid_value
//
// Go: the struct field holds an integer, so the values go to a filter and to
// an update.
func TestIntegerFieldInvalidValue(t *testing.T) {
	djangotest.EachDB(t, []any{&intRangeModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		eachIntegerKind(t, db, func(t *testing.T, attr string, _ *orm.Field) {
			for _, c := range []struct {
				value any
				repr  string
			}{
				{[]int{}, "[]int{}"},
				{map[string]int{}, "map[string]int{}"},
				{struct{}{}, "struct {}{}"},
				{complex(0, 0), "(0+0i)"},
				{"non-numeric string", "'non-numeric string'"},
				{[]byte("non-numeric byte-string"), "'non-numeric byte-string'"},
			} {
				want := fmt.Sprintf("Field '%s' expected a number but got %s", attr, c.repr)
				_, err := orm.Query[intRangeModel](db).Filter(attr, c.value).Count(ctx)
				assertErrorContains(t, err, want)
				_, err = orm.Query[intRangeModel](db).Update(ctx, attr, c.value)
				assertErrorContains(t, err, want)
			}
		})
	})
}

// No Go counterpart: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_types
// No Go counterpart: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_types
// No Go counterpart: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_types
// No Go counterpart: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_types
// No Go counterpart: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_types
// No Go counterpart: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_types
//
// The Go type of the struct field fixes the type of the value.

// irtSmall, irtInt, irtBig, irtPosSmall, irtPos and irtPosBig have a primary
// key of each integer kind, for the foreign keys of irtSource.
type irtSmall struct {
	ID int64 `orm:"pk;type=smallint"`
}

// irtInt is described at irtSmall.
type irtInt struct {
	ID int64 `orm:"pk;type=int"`
}

// irtBig is described at irtSmall.
type irtBig struct {
	ID int64 `orm:"pk;type=bigint"`
}

// irtPosSmall is described at irtSmall.
type irtPosSmall struct {
	ID int64 `orm:"pk;type=positive_smallint"`
}

// irtPos is described at irtSmall.
type irtPos struct {
	ID int64 `orm:"pk;type=positive_int"`
}

// irtPosBig is described at irtSmall.
type irtPosBig struct {
	ID int64 `orm:"pk;type=positive_bigint"`
}

// irtSource has a foreign key to each of the irt models.
type irtSource struct {
	ID       int64
	Small    orm.FK[irtSmall]
	Int      orm.FK[irtInt]
	Big      orm.FK[irtBig]
	PosSmall orm.FK[irtPosSmall]
	Pos      orm.FK[irtPos]
	PosBig   orm.FK[irtPosBig]
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_rel_db_type
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_rel_db_type
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_rel_db_type
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_rel_db_type
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_rel_db_type
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_rel_db_type
//
// Go: a foreign key column takes the kind of the column it refers to,
// positive kinds included, as Django does on a backend with
// related_fields_match_type.
func TestIntegerFieldRelDBType(t *testing.T) {
	reg := orm.NewRegistry()
	for _, m := range []any{&irtSmall{}, &irtInt{}, &irtBig{}, &irtPosSmall{}, &irtPos{}, &irtPosBig{}, &irtSource{}} {
		if _, err := reg.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatal(err)
	}
	src, _ := reg.ModelOf(&irtSource{})
	for _, c := range []struct {
		attr string
		want orm.Kind
	}{
		{"small", orm.KindSmallInt},
		{"int", orm.KindInt},
		{"big", orm.KindBigInt},
		{"pos_small", orm.KindPositiveSmallInt},
		{"pos", orm.KindPositiveInt},
		{"pos_big", orm.KindPositiveBigInt},
	} {
		f, ok := src.FieldByAttr(c.attr)
		if !ok {
			t.Fatalf("no field %s", c.attr)
		}
		djangotest.AssertEqual(t, f.Kind, c.want)
	}
}

// Ported from Django: tests/model_fields/test_integerfield.py::IntegerFieldTests.test_redundant_backend_range_validators
// Ported from Django: tests/model_fields/test_integerfield.py::SmallIntegerFieldTests.test_redundant_backend_range_validators
// Ported from Django: tests/model_fields/test_integerfield.py::BigIntegerFieldTests.test_redundant_backend_range_validators
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveSmallIntegerFieldTests.test_redundant_backend_range_validators
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveIntegerFieldTests.test_redundant_backend_range_validators
// Ported from Django: tests/model_fields/test_integerfield.py::PositiveBigIntegerFieldTests.test_redundant_backend_range_validators
//
// Go: the range validators check the documented range of the kind
// (Field.IntRange). No Go value lies beyond a bound of the int64 range, so
// such a bound is not checked.
func TestIntegerFieldRedundantBackendRangeValidators(t *testing.T) {
	for _, kind := range []orm.Kind{
		orm.KindInt, orm.KindSmallInt, orm.KindBigInt,
		orm.KindPositiveSmallInt, orm.KindPositiveInt, orm.KindPositiveBigInt,
	} {
		for _, callableLimit := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/callable=%t", kind, callableLimit), func(t *testing.T) {
				limit := func(v int64) any {
					if callableLimit {
						return func() int64 { return v }
					}
					return v
				}
				minVal, maxVal, _ := (&orm.Field{Kind: kind}).IntRange()
				if minVal > math.MinInt64 {
					minCustom := minVal + 1
					f := &orm.Field{Kind: kind, Validators: []orm.Validator{validators.MinValueValidator(limit(minCustom))}}
					assertValidationMessages(t, f.RunValidators(minVal-1),
						fmt.Sprintf("Ensure this value is greater than or equal to %d.", minCustom))
				}
				if maxVal < math.MaxInt64 {
					maxCustom := maxVal - 1
					f := &orm.Field{Kind: kind, Validators: []orm.Validator{validators.MaxValueValidator(limit(maxCustom))}}
					assertValidationMessages(t, f.RunValidators(maxVal+1),
						fmt.Sprintf("Ensure this value is less than or equal to %d.", maxCustom))
				}
			})
		}
	}
}

// assertValidationMessages fails t unless err is a *orm.ValidationError with
// the messages want.
func assertValidationMessages(t *testing.T, err error, want ...string) {
	t.Helper()
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("got %v, want a *ValidationError", err)
	}
	djangotest.AssertEqual(t, ve.Messages(), want)
}

// intValidationModel holds the fields of Django's
// tests/model_fields/test_integerfield.py::ValidationTests.
type intValidationModel struct {
	ID           int64
	Plain        int64
	NullNotBlank *int64 `orm:"null"`
	NullBlank    *int64 `orm:"null;blank"`
	OneChoice    int64
	Grouped      int64
	Enum         int64
	Callable     int64
}

// Meta declares the choices of the fields.
func (intValidationModel) Meta() orm.Meta {
	return orm.Meta{
		Choices: map[string][]orm.Choice{
			"OneChoice": {orm.ChoiceOf(1, "1")},
			"Grouped": {
				orm.ChoiceGroup("group", orm.ChoiceOf(10, "A"), orm.ChoiceOf(20, "B")),
				orm.ChoiceOf(30, "C"),
			},
			"Enum": {orm.ChoiceOf(1, "A")},
		},
		ChoicesFunc: map[string]func() []orm.Choice{
			"Callable": func() []orm.Choice {
				return []orm.Choice{orm.ChoiceOf(0, "0"), orm.ChoiceOf(1, "1"), orm.ChoiceOf(2, "2")}
			},
		},
	}
}

// intValidationField returns the field name of intValidationModel.
func intValidationField(t *testing.T, name string) *orm.Field {
	t.Helper()
	reg := djangotest.NewRegistry(t, djangotest.App("model_fields", &intValidationModel{}))
	m, _ := reg.ModelOf(&intValidationModel{})
	f, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("no field %s", name)
	}
	return f
}

// assertCleanError fails t unless cleaning value with f fails with code.
func assertCleanError(t *testing.T, f *orm.Field, value any, code string) {
	t.Helper()
	_, err := f.Clean(value, nil)
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Clean(%#v) = %v, want a *ValidationError", value, err)
	}
	djangotest.AssertEqual(t, ve.Code, code)
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_integerfield_cleans_valid_string
func TestIntegerFieldCleansValidString(t *testing.T) {
	got, err := intValidationField(t, "Plain").Clean("2", nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual[any](t, got, int64(2))
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_integerfield_raises_error_on_invalid_intput
func TestIntegerFieldRaisesErrorOnInvalidInput(t *testing.T) {
	assertCleanError(t, intValidationField(t, "Plain"), "a", "invalid")
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_choices_validation_supports_named_groups
// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_choices_validation_supports_named_groups_dicts
// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_choices_validation_supports_named_groups_nested_dicts
//
// Go: orm.ChoiceGroup declares a named group, the one form of Django's tuple,
// dict and nested dict.
func TestIntegerFieldChoicesValidationSupportsNamedGroups(t *testing.T) {
	got, err := intValidationField(t, "Grouped").Clean(int64(10), nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual[any](t, got, int64(10))
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_nullable_integerfield_raises_error_with_blank_false
func TestIntegerFieldNullableRaisesErrorWithBlankFalse(t *testing.T) {
	assertCleanError(t, intValidationField(t, "NullNotBlank"), nil, "blank")
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_nullable_integerfield_cleans_none_on_null_and_blank_true
func TestIntegerFieldNullableCleansNoneOnNullAndBlankTrue(t *testing.T) {
	got, err := intValidationField(t, "NullBlank").Clean(nil, nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, nil)
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_integerfield_raises_error_on_empty_input
func TestIntegerFieldRaisesErrorOnEmptyInput(t *testing.T) {
	f := intValidationField(t, "Plain")
	assertCleanError(t, f, nil, "null")
	assertCleanError(t, f, "", "invalid")
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_integerfield_validates_zero_against_choices
func TestIntegerFieldValidatesZeroAgainstChoices(t *testing.T) {
	assertCleanError(t, intValidationField(t, "OneChoice"), "0", "invalid_choice")
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_enum_choices_cleans_valid_string
// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_enum_choices_invalid_input
//
// Go: the choices of an enumeration are a list of orm.ChoiceOf.
func TestIntegerFieldEnumChoices(t *testing.T) {
	f := intValidationField(t, "Enum")
	got, err := f.Clean("1", nil)
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual[any](t, got, int64(1))
	assertCleanError(t, f, "A", "invalid")
	assertCleanError(t, f, "3", "invalid_choice")
}

// Ported from Django: tests/model_fields/test_integerfield.py::ValidationTests.test_callable_choices
func TestIntegerFieldCallableChoices(t *testing.T) {
	f := intValidationField(t, "Callable")
	for i := range int64(3) {
		got, err := f.Clean(i, nil)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual[any](t, got, i)
	}
	assertCleanError(t, f, "A", "invalid")
	assertCleanError(t, f, "3", "invalid_choice")
}
