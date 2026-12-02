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

// mfCharChoices has the field models.CharField(choices=[("a", "a")]) of
// Django's test_choices_form_class and test_formfield_disabled.
type mfCharChoices struct {
	ID    int64
	Field string `orm:"max_length=10"`
}

// Meta gives Field the choice "a".
func (mfCharChoices) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"Field": {orm.ChoiceOf("a", "a")}}}
}

// Ported from Django: tests/model_fields/tests.py::BasicFieldTests.test_choices_form_class
func TestModelFieldChoicesFormClass(t *testing.T) {
	// Can supply a custom choices form class to Field.formfield().
	m, err := orm.NewRegistry().RegisterApp("model_fields", &mfCharChoices{})
	if err != nil {
		t.Fatal(err)
	}
	form := forms.FromModel(m, forms.WithFields("field"),
		forms.WithChoicesFieldClass("field", forms.NewTypedMultipleChoiceField))
	if err := form.Err(); err != nil {
		t.Fatal(err)
	}
	def, _ := form.FieldDef("field")
	if _, ok := def.(*forms.TypedMultipleChoiceField); !ok {
		t.Fatalf("form field is %T, want *forms.TypedMultipleChoiceField", def)
	}
}

// Ported from Django: tests/model_fields/tests.py::BasicFieldTests.test_formfield_disabled
func TestModelFieldFormFieldDisabled(t *testing.T) {
	// Field.formfield() sets disabled for fields with choices.
	formField := mfFormField(t, &mfCharChoices{}, "Field", forms.Disabled())
	djangotest.AssertEqual(t, formField.Base().Disabled, true)
}

// mfChoiceful has the fields of Django's tests/model_fields/models.py::Choiceful
// that test_formfield reads.
type mfChoiceful struct {
	ID                  int64
	NoChoices           *int `orm:"null"`
	EmptyChoices        *int `orm:"null"`
	WithChoices         *int `orm:"null"`
	WithChoicesGrouped  *int `orm:"null"`
	EmptyChoicesBool    bool
	EmptyChoicesText    string `orm:"type=text"`
	ChoicesFromCallable int
}

// Meta declares empty, flat, grouped and callable choices.
func (mfChoiceful) Meta() orm.Meta {
	return orm.Meta{
		Choices: map[string][]orm.Choice{
			"EmptyChoices":       {},
			"EmptyChoicesBool":   {},
			"EmptyChoicesText":   {},
			"WithChoices":        {orm.ChoiceOf(1, "A")},
			"WithChoicesGrouped": {orm.ChoiceGroup("Thing", orm.ChoiceOf(1, "A"))},
		},
		ChoicesFunc: map[string]func() []orm.Choice{
			"ChoicesFromCallable": func() []orm.Choice {
				return []orm.Choice{orm.ChoiceOf(0, "0"), orm.ChoiceOf(1, "1"), orm.ChoiceOf(2, "2")}
			},
		},
	}
}

// Ported from Django: tests/model_fields/tests.py::ChoicesTests.test_formfield
//
// Go: TypedChoiceField stands in for Django's ChoiceField subclass check.
func TestChoicesFormField(t *testing.T) {
	noChoices := mfFormField(t, &mfChoiceful{}, "NoChoices")
	if _, ok := noChoices.(*forms.IntegerField); !ok {
		t.Fatalf("NoChoices form field is %T, want *forms.IntegerField", noChoices)
	}
	for _, name := range []string{
		"EmptyChoices", "EmptyChoicesBool", "EmptyChoicesText", "WithChoices",
		"WithChoicesGrouped", "ChoicesFromCallable",
	} {
		t.Run(name, func(t *testing.T) {
			f := mfFormField(t, &mfChoiceful{}, name)
			if _, ok := f.(*forms.TypedChoiceField); !ok {
				t.Fatalf("form field is %T, want *forms.TypedChoiceField", f)
			}
		})
	}
}
