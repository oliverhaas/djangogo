package forms_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/forms"
)

// Ported from Django: tests/forms_tests/field_tests/test_combofield.py::ComboFieldTest.test_combofield_1
func TestCombofield1(t *testing.T) {
	f := forms.NewComboField([]forms.Field{forms.NewCharField(forms.MaxLength(20)), forms.NewEmailField()})
	cleans(t, f, "test@example.com", "test@example.com")
	rejects(t, f, "longemailaddress@example.com", "Ensure this value has at most 20 characters (it has 28).")
	rejects(t, f, "not an email", "Enter a valid email address.")
	rejects(t, f, "", "This field is required.")
	rejects(t, f, nil, "This field is required.")
}

// Ported from Django: tests/forms_tests/field_tests/test_combofield.py::ComboFieldTest.test_combofield_2
func TestCombofield2(t *testing.T) {
	f := forms.NewComboField([]forms.Field{forms.NewCharField(forms.MaxLength(20)), forms.NewEmailField()}, forms.Required(false))
	cleans(t, f, "test@example.com", "test@example.com")
	rejects(t, f, "longemailaddress@example.com", "Ensure this value has at most 20 characters (it has 28).")
	rejects(t, f, "not an email", "Enter a valid email address.")
	cleans(t, f, "", "")
	cleans(t, f, nil, "")
}
