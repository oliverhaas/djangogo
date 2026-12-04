package checks_test

import (
	"database/sql/driver"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
)

// textValue is a string in a char column. The field types of the deprecation
// tests embed it, which makes them custom value types.
type textValue struct{ s string }

// Scan reads the string from its column.
func (v *textValue) Scan(src any) error {
	v.s, _ = src.(string)
	return nil
}

// Value returns the string for its column.
func (v textValue) Value() (driver.Value, error) { return v.s, nil }

// MyDeprecatedField is the MyField of TestDeprecatedField.test_default_details.
type MyDeprecatedField struct{ textValue }

// SystemCheckDeprecatedDetails returns the default details, Django's {}.
func (MyDeprecatedField) SystemCheckDeprecatedDetails() checks.FieldDetails {
	return checks.FieldDetails{}
}

// MyDeprecatedDetailsField is the MyField of
// TestDeprecatedField.test_user_specified_details.
type MyDeprecatedDetailsField struct{ textValue }

// SystemCheckDeprecatedDetails returns the details of the test.
func (MyDeprecatedDetailsField) SystemCheckDeprecatedDetails() checks.FieldDetails {
	return checks.FieldDetails{
		Msg:  "This field is deprecated and will be removed soon.",
		Hint: "Use something else.",
		ID:   "fields.W999",
	}
}

// MyRemovedField is the MyField of TestRemovedField.test_default_details.
type MyRemovedField struct{ textValue }

// SystemCheckRemovedDetails returns the default details, Django's {}.
func (MyRemovedField) SystemCheckRemovedDetails() checks.FieldDetails {
	return checks.FieldDetails{}
}

// MyRemovedDetailsField is the MyField of
// TestRemovedField.test_user_specified_details.
type MyRemovedDetailsField struct{ textValue }

// SystemCheckRemovedDetails returns the details of the test.
func (MyRemovedDetailsField) SystemCheckRemovedDetails() checks.FieldDetails {
	return checks.FieldDetails{
		Msg:  "Support for this field is gone.",
		Hint: "Use something else.",
		ID:   "fields.E999",
	}
}

// Go: a field type is a custom value type that implements
// checks.DeprecatedField. The default text names the Go type, which has
// its own name in each test.
//
// Ported from Django: tests/check_framework/test_model_field_deprecation.py::TestDeprecatedField.test_default_details
func TestDeprecatedFieldDefaultDetails(t *testing.T) {
	type Model struct {
		ID   int64
		Name MyDeprecatedField `orm:"type=char"`
	}
	reg := modelRegistry(t, "check_framework", &Model{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		"MyDeprecatedField has been deprecated.",
		checks.Obj("check_framework.Model.name"),
		checks.ID("fields.WXXX"),
	))
}

// Ported from Django: tests/check_framework/test_model_field_deprecation.py::TestDeprecatedField.test_user_specified_details
func TestDeprecatedFieldUserSpecifiedDetails(t *testing.T) {
	type Model struct {
		ID   int64
		Name MyDeprecatedDetailsField `orm:"type=char"`
	}
	reg := modelRegistry(t, "check_framework", &Model{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		"This field is deprecated and will be removed soon.",
		checks.Hint("Use something else."),
		checks.Obj("check_framework.Model.name"),
		checks.ID("fields.W999"),
	))
}

// Go: a field type is a custom value type that implements
// checks.RemovedField. The default text names the Go type.
//
// Ported from Django: tests/check_framework/test_model_field_deprecation.py::TestRemovedField.test_default_details
func TestRemovedFieldDefaultDetails(t *testing.T) {
	type Model struct {
		ID   int64
		Name MyRemovedField `orm:"type=char"`
	}
	reg := modelRegistry(t, "check_framework", &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"MyRemovedField has been removed except for support in historical migrations.",
		checks.Obj("check_framework.Model.name"),
		checks.ID("fields.EXXX"),
	))
}

// Ported from Django: tests/check_framework/test_model_field_deprecation.py::TestRemovedField.test_user_specified_details
func TestRemovedFieldUserSpecifiedDetails(t *testing.T) {
	type Model struct {
		ID   int64
		Name MyRemovedDetailsField `orm:"type=char"`
	}
	reg := modelRegistry(t, "check_framework", &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"Support for this field is gone.",
		checks.Hint("Use something else."),
		checks.Obj("check_framework.Model.name"),
		checks.ID("fields.E999"),
	))
}
