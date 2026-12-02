package forms_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// mfChoicesModel has the field models.Field(choices=[(0, 0), (1, 1)]) of
// Django's test_show_hidden_initial.
type mfChoicesModel struct {
	ID    int64
	Field int
}

// Meta gives Field the choices 0 and 1.
func (mfChoicesModel) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{
		"Field": {orm.ChoiceOf(0, "0"), orm.ChoiceOf(1, "1")},
	}}
}

// mfFormField returns the form field of the model field name of the model of
// obj, from a model form of the field with the options opts, Django's
// model_field.formfield(**kwargs).
func mfFormField(t *testing.T, obj any, name string, opts ...forms.FieldOption) forms.Field {
	t.Helper()
	m, err := orm.NewRegistry().RegisterApp("model_fields", obj)
	if err != nil {
		t.Fatal(err)
	}
	mf, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("no field %s", name)
	}
	form := forms.FromModel(m, forms.WithFields(mf.Attr), forms.WithFieldOptions(mf.Attr, opts...))
	if err := form.Err(); err != nil {
		t.Fatal(err)
	}
	def, ok := form.FieldDef(mf.Attr)
	if !ok {
		t.Fatalf("no form field %s", mf.Attr)
	}
	return def
}

// Ported from Django: tests/model_fields/tests.py::BasicFieldTests.test_show_hidden_initial
func TestModelFieldShowHiddenInitial(t *testing.T) {
	// Fields with choices respect show_hidden_initial as a kwarg to
	// formfield().
	formField := mfFormField(t, &mfChoicesModel{}, "Field", forms.ShowHiddenInitial(true))
	djangotest.AssertEqual(t, formField.Base().ShowHiddenInitial, true)

	formField = mfFormField(t, &mfChoicesModel{}, "Field", forms.ShowHiddenInitial(false))
	djangotest.AssertEqual(t, formField.Base().ShowHiddenInitial, false)
}
