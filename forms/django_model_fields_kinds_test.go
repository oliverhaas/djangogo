package forms_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// mfBoolChoices has the fields models.BooleanField(choices=[(1, "Si"), (2,
// "No")], default=1, null=False) and models.BooleanField(choices=...) of
// Django's test_booleanfield_choices_blank and
// test_booleanfield_choices_blank_desired.
type mfBoolChoices struct {
	ID          int64
	WithDefault bool `orm:"default=true"`
	NoDefault   bool
}

// Meta gives both fields the choices 1 and 2.
func (mfBoolChoices) Meta() orm.Meta {
	choices := []orm.Choice{orm.ChoiceOf(1, "Si"), orm.ChoiceOf(2, "No")}
	return orm.Meta{Choices: map[string][]orm.Choice{"WithDefault": choices, "NoDefault": choices}}
}

// mfChoicesOf returns the choices of the form field f.
func mfChoicesOf(t *testing.T, f forms.Field) []forms.Choice {
	t.Helper()
	typed, ok := f.(*forms.TypedChoiceField)
	if !ok {
		t.Fatalf("form field is %T, want *forms.TypedChoiceField", f)
	}
	return typed.Choices
}

// A BooleanField with choices and a default gets a form field without the
// blank option (#9640, #10549).
//
// Go: a bool default takes true or false, so default=1 is default=true.
//
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_booleanfield_choices_blank
func TestBooleanFieldChoicesBlank(t *testing.T) {
	djangotest.AssertEqual(t, mfChoicesOf(t, mfFormField(t, &mfBoolChoices{}, "WithDefault")),
		[]forms.Choice{{Value: "1", Label: "Si"}, {Value: "2", Label: "No"}})
}

// A BooleanField with choices and no default gets a form field with the blank
// option.
//
// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_booleanfield_choices_blank_desired
func TestBooleanFieldChoicesBlankDesired(t *testing.T) {
	djangotest.AssertEqual(t, mfChoicesOf(t, mfFormField(t, &mfBoolChoices{}, "NoDefault")),
		[]forms.Choice{{Value: "", Label: "---------"}, {Value: "1", Label: "Si"}, {Value: "2", Label: "No"}})
}

// mfNullBool has the field models.BooleanField(null=True) of Django's
// test_nullbooleanfield_formfield.
type mfNullBool struct {
	ID    int64
	Field *bool `orm:"null"`
}

// Ported from Django: tests/model_fields/test_booleanfield.py::BooleanFieldTests.test_nullbooleanfield_formfield
func TestBooleanFieldNullBooleanFieldFormField(t *testing.T) {
	f := mfFormField(t, &mfNullBool{}, "Field")
	if _, ok := f.(*forms.NullBooleanField); !ok {
		t.Fatalf("form field is %T, want *forms.NullBooleanField", f)
	}
}

// mfCharText has the fields models.CharField(), models.CharField(
// max_length=1234), models.TextField(), models.TextField(max_length=2345) and
// models.TextField(choices=[("A", "A"), ("B", "B")]) of Django's
// test_max_length_passed_to_formfield and test_choices_generates_select_widget.
type mfCharText struct {
	ID          int64
	Char        string `orm:"max_length=none"`
	CharMax     string `orm:"max_length=1234"`
	Text        string `orm:"type=text"`
	TextMax     string `orm:"type=text;max_length=2345"`
	TextChoices string `orm:"type=text"`
}

// Meta gives TextChoices the choices A and B.
func (mfCharText) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{
		"TextChoices": {orm.ChoiceOf("A", "A"), orm.ChoiceOf("B", "B")},
	}}
}

// mfMaxLength returns the MaxLength of the form field of the model field name
// of mfCharText.
func mfMaxLength(t *testing.T, name string) int {
	t.Helper()
	f := mfFormField(t, &mfCharText{}, name)
	char, ok := f.(*forms.CharField)
	if !ok {
		t.Fatalf("form field is %T, want *forms.CharField", f)
	}
	return char.MaxLength
}

// CharField passes its max_length to the form field. The tag max_length=none
// is Django's None, a MaxLength of 0.
//
// Ported from Django: tests/model_fields/test_charfield.py::TestCharField.test_max_length_passed_to_formfield
func TestCharFieldMaxLengthPassedToFormField(t *testing.T) {
	djangotest.AssertEqual(t, mfMaxLength(t, "Char"), 0)
	djangotest.AssertEqual(t, mfMaxLength(t, "CharMax"), 1234)
}

// TextField passes its max_length to the form field.
//
// Ported from Django: tests/model_fields/test_textfield.py::TextFieldTests.test_max_length_passed_to_formfield
func TestTextFieldMaxLengthPassedToFormField(t *testing.T) {
	djangotest.AssertEqual(t, mfMaxLength(t, "Text"), 0)
	djangotest.AssertEqual(t, mfMaxLength(t, "TextMax"), 2345)
}

// A TextField with choices uses a Select widget.
//
// Ported from Django: tests/model_fields/test_textfield.py::TextFieldTests.test_choices_generates_select_widget
func TestTextFieldChoicesGeneratesSelectWidget(t *testing.T) {
	f := mfFormField(t, &mfCharText{}, "TextChoices")
	if _, ok := f.Base().Widget.(forms.Select); !ok {
		t.Fatalf("widget is %T, want forms.Select", f.Base().Widget)
	}
}

// mfDuration has the field models.DurationField() of Django's
// test_durationfield.py::TestFormField.
type mfDuration struct {
	ID    int64
	Field time.Duration
}

// Ported from Django: tests/model_fields/test_durationfield.py::TestFormField.test_formfield
func TestDurationFieldFormField(t *testing.T) {
	f := mfFormField(t, &mfDuration{}, "Field")
	if _, ok := f.(*forms.DurationField); !ok {
		t.Fatalf("form field is %T, want *forms.DurationField", f)
	}
}

// mfIPProtocols has the fields models.GenericIPAddressField(protocol="IPv4")
// and models.GenericIPAddressField(protocol="IPv6").
type mfIPProtocols struct {
	ID   int64
	IPv4 string `orm:"type=ip;protocol=ipv4"`
	IPv6 string `orm:"type=ip;protocol=ipv6"`
}

// A GenericIPAddressField with a protocol gets a form field with the same
// protocol.
//
// Ported from Django: tests/model_fields/test_genericipaddressfield.py::GenericIPAddressFieldTests.test_genericipaddressfield_formfield_protocol
func TestGenericIPAddressFieldFormFieldProtocol(t *testing.T) {
	if _, err := mfFormField(t, &mfIPProtocols{}, "IPv4").Clean("::1"); err == nil {
		t.Error(`IPv4 form field Clean("::1") = nil, want an error`)
	}
	if _, err := mfFormField(t, &mfIPProtocols{}, "IPv6").Clean("127.0.0.1"); err == nil {
		t.Error(`IPv6 form field Clean("127.0.0.1") = nil, want an error`)
	}
}
