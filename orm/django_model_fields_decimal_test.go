package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mfDecimalValidation has the fields models.DecimalField(max_digits=4,
// decimal_places=2), models.DecimalField(default=Decimal("0.00")),
// models.DecimalField(max_digits=2), models.DecimalField(decimal_places=1) and
// models.DecimalField(max_digits=3, decimal_places=1) of Django's
// DecimalFieldTests.
type mfDecimalValidation struct {
	ID          int64
	Field       orm.Decimal `orm:"max_digits=4;decimal_places=2"`
	WithDefault orm.Decimal `orm:"default=0.00"`
	MaxDigits   orm.Decimal `orm:"max_digits=2"`
	Places      orm.Decimal `orm:"decimal_places=1"`
	Whole       orm.Decimal `orm:"max_digits=3;decimal_places=1"`
}

// Go: the values are Go counterparts of Python's (), [], {}, set(), object(),
// complex(), a string and a byte string.
//
// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_invalid_value
func TestDecimalFieldInvalidValue(t *testing.T) {
	field := mfField(t, &mfDecimalValidation{}, "Field")
	for _, c := range []struct {
		value any
		shown string
	}{
		{[]any{}, "[]"},
		{map[string]any{}, "map[]"},
		{struct{}{}, "{}"},
		{complex(0, 0), "(0+0i)"},
		{"non-numeric string", "non-numeric string"},
		{[]byte("non-numeric byte-string"), "b'non-numeric byte-string'"},
	} {
		_, err := field.Clean(c.value, nil)
		assertErrorContains(t, err, "“"+c.shown+"” value must be a decimal number.")
	}
}

// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_default
func TestDecimalFieldDefault(t *testing.T) {
	got, err := mfField(t, &mfDecimalValidation{}, "WithDefault").DefaultValue(context.Background())
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, got, any(orm.MustDecimal("0.00")))
}

// Go fields have no get_prep_value; a lookup value goes through it, so the
// test filters with each value.
//
// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_get_prep_value
func TestDecimalFieldGetPrepValue(t *testing.T) {
	djangotest.EachDB(t, []any{&decimalFoo{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		foo := decimalFoo{A: "abc", D: orm.MustDecimal("2.4")}
		djangotest.AssertEqual(t, orm.Query[decimalFoo](db).Create(ctx, &foo), nil)
		n, err := orm.Query[decimalFoo](db).Filter("d", nil).Count(ctx)
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, n, int64(0))
		got, err := orm.Query[decimalFoo](db).Get(ctx, "d", "2.4")
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, got.ID, foo.ID)
	})
}

// No Go counterpart: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_get_db_prep_value
// mocks Python's DatabaseOperations.adapt_decimalfield_value.

// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_max_digits_validation
func TestDecimalFieldMaxDigitsValidation(t *testing.T) {
	_, err := mfField(t, &mfDecimalValidation{}, "MaxDigits").Clean(100, nil)
	assertErrorContains(t, err, "Ensure that there are no more than 2 digits in total.")
}

// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_max_decimal_places_validation
func TestDecimalFieldMaxDecimalPlacesValidation(t *testing.T) {
	_, err := mfField(t, &mfDecimalValidation{}, "Places").Clean(orm.MustDecimal("0.99"), nil)
	assertErrorContains(t, err, "Ensure that there are no more than 1 decimal place.")
}

// Ported from Django: tests/model_fields/test_decimalfield.py::DecimalFieldTests.test_max_whole_digits_validation
func TestDecimalFieldMaxWholeDigitsValidation(t *testing.T) {
	_, err := mfField(t, &mfDecimalValidation{}, "Whole").Clean(orm.MustDecimal("999"), nil)
	assertErrorContains(t, err, "Ensure that there are no more than 2 digits before the decimal point.")
}

// Go: a float64 field holds no other value, so the test filters with each
// value, which goes through get_prep_value as the value of a save does. The
// values are Go counterparts of Python's (), [], {}, set(), object(),
// complex(), a string and a byte string.
//
// Ported from Django: tests/model_fields/test_floatfield.py::TestFloatField.test_invalid_value
func TestFloatFieldInvalidValue(t *testing.T) {
	djangotest.EachDB(t, []any{&floatModel{}}, func(t *testing.T, db *orm.DB) {
		for _, c := range []struct {
			value any
			repr  string
		}{
			{[]any{}, ""},
			{map[string]any{}, ""},
			{map[any]struct{}{}, ""},
			{struct{}{}, ""},
			{complex(0, 0), ""},
			{"non-numeric string", "'non-numeric string'."},
			{[]byte("non-numeric byte-string"), "b'non-numeric byte-string'."},
		} {
			_, err := orm.Query[floatModel](db).Filter("size", c.value).Count(context.Background())
			if err == nil || !strings.Contains(err.Error(), "Field 'size' expected a number but got "+c.repr) {
				t.Errorf("Filter(size=%#v) = %v, want Field 'size' expected a number", c.value, err)
			}
		}
	})
}
