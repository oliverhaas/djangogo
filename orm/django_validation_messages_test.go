package orm_test

import (
	"errors"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's
// tests/validation/test_error_messages.py. Django builds each field by
// itself; a Go field belongs to a model, so vemModel holds one of each.

// vemModel has the fields of the error message tests.
type vemModel struct {
	ID       int64
	Integer  int64
	Boolean  bool
	NullBool *bool
	Float    float64
	Decimal  orm.Decimal `orm:"max_digits=5;decimal_places=2"`
	Date     orm.Date
	DateTime time.Time
	Time     orm.Time
}

// vemField returns the field name of vemModel.
func vemField(t *testing.T, name string) *orm.Field {
	t.Helper()
	return mfField(t, &vemModel{}, name)
}

// assertFieldCleanMessages is _test_validation_messages: cleaning value with
// f fails with the messages expected.
func assertFieldCleanMessages(t *testing.T, f *orm.Field, value any, expected []string) {
	t.Helper()
	_, err := f.Clean(value, nil)
	var ve *orm.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Clean(%q) = %v, want a ValidationError", value, err)
	}
	djangotest.AssertEqual(t, ve.Messages(), expected)
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_autofield_field_raises_error_message
func TestValidationMessagesAutofieldFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "ID"), "fõo", []string{"“fõo” value must be an integer."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_integer_field_raises_error_message
func TestValidationMessagesIntegerFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "Integer"), "fõo", []string{"“fõo” value must be an integer."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_boolean_field_raises_error_message
func TestValidationMessagesBooleanFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "Boolean"), "fõo", []string{"“fõo” value must be either True or False."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_nullable_boolean_field_raises_error_message
func TestValidationMessagesNullableBooleanFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "NullBool"), "fõo", []string{"“fõo” value must be either True, False, or None."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_float_field_raises_error_message
func TestValidationMessagesFloatFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "Float"), "fõo", []string{"“fõo” value must be a float."})
}

// Go: a decimal field needs max_digits and decimal_places. The value fails
// before they are checked.
//
// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_decimal_field_raises_error_message
func TestValidationMessagesDecimalFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "Decimal"), "fõo", []string{"“fõo” value must be a decimal number."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_null_boolean_field_raises_error_message
func TestValidationMessagesNullBooleanFieldRaisesErrorMessage(t *testing.T) {
	assertFieldCleanMessages(t, vemField(t, "NullBool"), "fõo", []string{"“fõo” value must be either True, False, or None."})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_date_field_raises_error_message
func TestValidationMessagesDateFieldRaisesErrorMessage(t *testing.T) {
	f := vemField(t, "Date")
	assertFieldCleanMessages(t, f, "fõo", []string{
		"“fõo” value has an invalid date format. It must be in YYYY-MM-DD format.",
	})
	assertFieldCleanMessages(t, f, "aaaa-10-10", []string{
		"“aaaa-10-10” value has an invalid date format. It must be in YYYY-MM-DD format.",
	})
	assertFieldCleanMessages(t, f, "2011-13-10", []string{
		"“2011-13-10” value has the correct format (YYYY-MM-DD) but it is an invalid date.",
	})
	assertFieldCleanMessages(t, f, "2011-10-32", []string{
		"“2011-10-32” value has the correct format (YYYY-MM-DD) but it is an invalid date.",
	})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_datetime_field_raises_error_message
func TestValidationMessagesDatetimeFieldRaisesErrorMessage(t *testing.T) {
	f := vemField(t, "DateTime")
	// Wrong format
	assertFieldCleanMessages(t, f, "fõo", []string{
		"“fõo” value has an invalid format. It must be in YYYY-MM-DD HH:MM[:ss[.uuuuuu]][TZ] format.",
	})
	// Correct format but invalid date
	assertFieldCleanMessages(t, f, "2011-10-32", []string{
		"“2011-10-32” value has the correct format (YYYY-MM-DD) but it is an invalid date.",
	})
	// Correct format but invalid date/time
	assertFieldCleanMessages(t, f, "2011-10-32 10:10", []string{
		"“2011-10-32 10:10” value has the correct format (YYYY-MM-DD HH:MM[:ss[.uuuuuu]][TZ]) but it is an invalid date/time.",
	})
}

// Ported from Django: tests/validation/test_error_messages.py::ValidationMessagesTest.test_time_field_raises_error_message
func TestValidationMessagesTimeFieldRaisesErrorMessage(t *testing.T) {
	f := vemField(t, "Time")
	// Wrong format
	assertFieldCleanMessages(t, f, "fõo", []string{
		"“fõo” value has an invalid format. It must be in HH:MM[:ss[.uuuuuu]] format.",
	})
	// Correct format but invalid time
	assertFieldCleanMessages(t, f, "25:50", []string{
		"“25:50” value has the correct format (HH:MM[:ss[.uuuuuu]]) but it is an invalid time.",
	})
}
