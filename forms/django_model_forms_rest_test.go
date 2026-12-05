package forms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// --- tests/model_forms/tests.py ---

// Ported from Django: tests/model_forms/tests.py::OtherModelFormTests.test_iterable_model_m2m
func TestOtherModelFormIterableModelM2M(t *testing.T) {
	djangotest.EachDB(t, []any{&Color{}, &ColorfulItem{}}, func(t *testing.T, db *orm.DB) {
		color := &Color{Name: "Blue"}
		if err := orm.Query[Color](db).Create(context.Background(), color); err != nil {
			t.Fatal(err)
		}
		form := forms.NewModelForm[ColorfulItem](db, forms.WithFields(forms.AllFields))
		assertHTMLEqual(t, form.AsP(), fmt.Sprintf(`<p>
<label for="id_name">Name:</label>
<input id="id_name" type="text" name="name" maxlength="50" required></p>
<p><label for="id_colors">Colors:</label>
<select multiple name="colors" id="id_colors" required>
<option value="%d">Blue</option>
</select></p>`, color.ID))
	})
}

// Ported from Django: tests/model_forms/tests.py::OtherModelFormTests.test_media_on_modelform
// Go: ExtraMedia is the counterpart of the class Media; the form is for
// Person, where Django's is for TextFile, because the model does not matter.
func TestOtherModelFormMediaOnModelform(t *testing.T) {
	djangotest.EachDB(t, []any{&Person{}}, func(t *testing.T, db *orm.DB) {
		f := forms.NewModelForm[Person](db, forms.WithFields(forms.AllFields))
		f.ExtraMedia = forms.NewMedia(map[string][]string{"all": {"/some/form/css"}}, []string{"/some/form/javascript"})
		assertHTMLEqual(t, f.Media().String(),
			`<link href="/some/form/css" media="all" rel="stylesheet"><script src="/some/form/javascript"></script>`)
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelOtherFieldTests.test_modelform_non_editable_field
// Go: the form reports the FieldError through Err.
func TestModelOtherFieldModelformNonEditableField(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[Article](db, articleOptions(forms.WithFields(forms.AllFields))...)
		if slices.Contains(form.FieldNames(), "created") {
			t.Errorf("fields %v include the non-editable field created", form.FieldNames())
		}
		invalid := forms.NewModelForm[Article](db, forms.WithFields("headline", "created"))
		assertErrContains(t, invalid.Err(),
			"'created' cannot be specified for Article model form as it is a non-editable field")
	})
}

// Ported from Django: tests/model_forms/tests.py::FormFieldCallbackTests.test_modelform_factory_with_all_fields
func TestFormFieldCallbackModelformFactoryWithAllFields(t *testing.T) {
	djangotest.EachDB(t, []any{&Person{}}, func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[Person](db, forms.WithFields(forms.AllFields))
		equal(t, form.FieldNames(), []string{"name"})
	})
}

// Ported from Django: tests/model_forms/tests.py::ModelFormBaseTest.test_renderer_kwarg
// Go: Renderer is a field of the form rather than an argument.
func TestModelFormBaseRendererKwarg(t *testing.T) {
	eachMF(t, func(t *testing.T, db *orm.DB) {
		custom := forms.TemplateRenderer{FormTemplateName: forms.FormTemplateP}
		form := forms.NewModelForm[Product](db)
		form.Renderer = custom
		equal(t, form.Renderer, forms.Renderer(custom))
	})
}

// notAModel is a struct that no registry knows.
type notAModel struct {
	ID int64
}

// Ported from Django: tests/model_forms/tests.py::ModelFormBaseTest.test_no_model_class
// Go: a model form always names its type, so the counterpart of a form
// without a model class is a type that is not a registered model.
func TestModelFormBaseNoModelClass(t *testing.T) {
	djangotest.EachDB(t, []any{&Person{}}, func(t *testing.T, db *orm.DB) {
		f := forms.NewModelForm[notAModel](db)
		assertErrContains(t, f.Err(), "is not a registered model")
	})
}

// No Go counterpart: tests/model_forms/tests.py::FormFieldCallbackTests.test_modelform_factory_without_fields: without WithFields a Go model form takes every editable field (see FromModel); Go makes no field list mandatory.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_missing_fields_attribute: the same rule, Meta without fields or exclude.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_limit_fields_with_string: Meta.fields given as a str instead of a tuple; WithFields takes strings.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_exclude_fields_with_string: Meta.exclude given as a str instead of a tuple; WithExclude takes strings.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_mixmodel_form: ModelForm class inheritance with a Meta of another model.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_bad_form: ModelForm class inheritance with a Meta of another model.
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_invalid_meta_model: Meta.model set to a non-model class; the type parameter of NewModelForm covers it (see test_no_model_class).
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_subcategory_form: ModelForm subclassing without a new Meta.
// No Go counterpart: tests/model_forms/tests.py::ModelFormInheritanceTests.test_form_subclass_inheritance: Python class inheritance of form fields.
// No Go counterpart: tests/model_forms/tests.py::ModelFormInheritanceTests.test_field_removal: Python class inheritance (a field set to None in a subclass).
// No Go counterpart: tests/model_forms/tests.py::ModelFormInheritanceTests.test_field_removal_name_clashes: Python class inheritance (a field set to None in a subclass).
// No Go counterpart: tests/model_forms/tests.py::FormFieldCallbackTests.test_bad_callback: formfield_callback of a non-callable type; Go options are typed.
// No Go counterpart: tests/model_forms/tests.py::FormFieldCallbackTests.test_inherit_after_custom_callback: formfield_callback inherited through Python classes.
// No Go counterpart: tests/model_forms/tests.py::FormFieldCallbackTests.test_custom_callback_from_base_form_meta: formfield_callback inherited through Python classes.
// No Go counterpart: tests/model_forms/tests.py::LocalizedModelFormTest.test_model_form_applies_localize_to_some_fields: localized_fields (l10n).
// No Go counterpart: tests/model_forms/tests.py::LocalizedModelFormTest.test_model_form_applies_localize_to_all_fields: localized_fields (l10n).
// No Go counterpart: tests/model_forms/tests.py::LocalizedModelFormTest.test_model_form_refuses_arbitrary_string: localized_fields (l10n).
// No Go counterpart: tests/model_forms/tests.py::CustomMetaclassTestCase.test_modelform_factory_metaclass: Python metaclasses.
// No Go counterpart: tests/model_forms/tests.py::StrictAssignmentTests.test_setattr_raises_validation_error_field_specific: a Python __setattr__ override on the model.
// No Go counterpart: tests/model_forms/tests.py::StrictAssignmentTests.test_setattr_raises_validation_error_non_field: a Python __setattr__ override on the model.
// No Go counterpart: tests/model_forms/tests.py::ModelToDictTests.test_many_to_many: model_to_dict is internal, and the Python concern (a lazy QuerySet evaluated later) does not exist with Go slices.

// No Go counterpart: tests/model_forms/test_modelchoicefield.py::ModelChoiceFieldTests.test_choice_value_hash: Python __hash__ of ModelChoiceIteratorValue.

// --- tests/model_forms/test_uuid.py ---

// UUIDPK is the UUIDPK model of Django's tests/model_forms/models.py.
type UUIDPK struct {
	UUID orm.UUID `orm:"pk;default=uuid4;editable=false"`
	Name string   `orm:"max_length=30"`
}

// String returns the name.
func (u UUIDPK) String() string { return u.Name }

// Ported from Django: tests/model_forms/test_uuid.py::ModelFormBaseTest.test_create_save_error
// Go: Save returns the error Django raises.
func TestUUIDModelFormCreateSaveError(t *testing.T) {
	djangotest.EachDB(t, []any{&UUIDPK{}}, func(t *testing.T, db *orm.DB) {
		form := forms.NewModelForm[UUIDPK](db, forms.WithFields(forms.AllFields)).Bind(url.Values{})
		equal(t, form.IsValid(), false)
		_, err := form.Save(context.Background())
		assertErrContains(t, err, "The UUIDPK could not be created because the data didn't validate.")
	})
}

// Ported from Django: tests/model_forms/test_uuid.py::ModelFormBaseTest.test_update_save_error
// Go: Save returns the error Django raises.
func TestUUIDModelFormUpdateSaveError(t *testing.T) {
	djangotest.EachDB(t, []any{&UUIDPK{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := &UUIDPK{Name: "foo"}
		if err := orm.Query[UUIDPK](db).Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		form := forms.NewModelForm[UUIDPK](db, forms.WithFields(forms.AllFields)).WithInstance(obj).Bind(url.Values{})
		equal(t, form.IsValid(), false)
		_, err := form.Save(ctx)
		assertErrContains(t, err, "The UUIDPK could not be changed because the data didn't validate.")
	})
}

// Ported from Django: tests/model_forms/test_uuid.py::ModelFormBaseTest.test_model_multiple_choice_field_uuid_pk
func TestUUIDModelMultipleChoiceFieldUUIDPK(t *testing.T) {
	djangotest.EachDB(t, []any{&UUIDPK{}}, func(t *testing.T, db *orm.DB) {
		f := forms.NewModelMultipleChoiceField(db, orm.Query[UUIDPK](db))
		rejects(t, f, []string{"invalid_uuid"}, "“invalid_uuid” is not a valid value.")
	})
}

// Ported from Django: tests/model_forms/test_uuid.py::ModelFormBaseTest.test_model_choice_invalid_pk_value_error_messages
func TestUUIDModelChoiceInvalidPKValueErrorMessages(t *testing.T) {
	djangotest.EachDB(t, []any{&UUIDPK{}}, func(t *testing.T, db *orm.DB) {
		f := forms.NewModelChoiceField(db, orm.Query[UUIDPK](db))
		rejects(t, f, "invalid", "Select a valid choice. That choice is not one of the available choices.")
	})
}

// --- tests/forms_tests/tests/tests.py ---

// BoundaryModel is the BoundaryModel of Django's tests/forms_tests/models.py.
type BoundaryModel struct {
	ID              int64
	PositiveInteger *int `orm:"type=positive_int;null;blank"`
}

// LabelChoiceModel is the ChoiceModel of Django's tests/forms_tests/models.py,
// named after what EmptyLabelTestCase tests.
type LabelChoiceModel struct {
	ID                int64
	Name              string  `orm:"max_length=10"`
	Choice            string  `orm:"max_length=2;blank"`
	ChoiceStringWNone *string `orm:"max_length=2;blank;null"`
	ChoiceInteger     *int    `orm:"blank;null"`
}

// Choices returns CHOICES, STRING_CHOICES_WITH_NONE and INTEGER_CHOICES.
func (LabelChoiceModel) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{
		"Choice": {orm.ChoiceOf("", "No Preference"), orm.ChoiceOf("f", "Foo"), orm.ChoiceOf("b", "Bar")},
		"ChoiceStringWNone": {
			orm.ChoiceOf(nil, "No Preference"), orm.ChoiceOf("f", "Foo"), orm.ChoiceOf("b", "Bar"),
		},
		"ChoiceInteger": {
			orm.ChoiceOf(nil, "No Preference"), orm.ChoiceOf(1, "Foo"), orm.ChoiceOf(2, "Bar"),
		},
	}
}

// registerFormsTestsModel registers a model of tests/forms_tests/models.py in
// a registry of its own.
func registerFormsTestsModel(t *testing.T, model any) *orm.Model {
	t.Helper()
	m, err := orm.NewRegistry().RegisterApp("forms_tests", model)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Ported from Django: tests/forms_tests/tests/tests.py::FormsModelTestCase.test_boundary_conditions
// Go: FromModel builds the form without a database.
func TestFormsModelBoundaryConditions(t *testing.T) {
	m := registerFormsTestsModel(t, &BoundaryModel{})
	equal(t, forms.FromModel(m, forms.WithFields(forms.AllFields)).Bind(vals("positive_integer", "100")).IsValid(), true)
	equal(t, forms.FromModel(m, forms.WithFields(forms.AllFields)).Bind(vals("positive_integer", "0")).IsValid(), true)
	equal(t, forms.FromModel(m, forms.WithFields(forms.AllFields)).Bind(vals("positive_integer", "-100")).IsValid(), false)
}

// emptyLabelNameP is the first paragraph of the EmptyLabelTestCase forms.
const emptyLabelNameP = `<p><label for="id_name">Name:</label>
<input id="id_name" maxlength="10" name="name" type="text" required></p>`

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_empty_field_char
func TestEmptyLabelEmptyFieldChar(t *testing.T) {
	m := registerFormsTestsModel(t, &LabelChoiceModel{})
	f := forms.FromModel(m, forms.WithFields("name", "choice"))
	assertHTMLEqual(t, f.AsP(), emptyLabelNameP+`
<p><label for="id_choice">Choice:</label>
<select id="id_choice" name="choice">
<option value="" selected>No Preference</option>
<option value="f">Foo</option>
<option value="b">Bar</option>
</select></p>`)
}

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_empty_field_char_none
func TestEmptyLabelEmptyFieldCharNone(t *testing.T) {
	m := registerFormsTestsModel(t, &LabelChoiceModel{})
	f := forms.FromModel(m, forms.WithFields("name", "choice_string_w_none"))
	assertHTMLEqual(t, f.AsP(), emptyLabelNameP+`
<p><label for="id_choice_string_w_none">Choice string w none:</label>
<select id="id_choice_string_w_none" name="choice_string_w_none">
<option value="" selected>No Preference</option>
<option value="f">Foo</option>
<option value="b">Bar</option>
</select></p>`)
}

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_empty_field_integer
func TestEmptyLabelEmptyFieldInteger(t *testing.T) {
	m := registerFormsTestsModel(t, &LabelChoiceModel{})
	f := forms.FromModel(m, forms.WithFields("name", "choice_integer"))
	assertHTMLEqual(t, f.AsP(), emptyLabelNameP+`
<p><label for="id_choice_integer">Choice integer:</label>
<select id="id_choice_integer" name="choice_integer">
<option value="" selected>No Preference</option>
<option value="1">Foo</option>
<option value="2">Bar</option>
</select></p>`)
}

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_html_rendering_of_prepopulated_models
// Go: FromStruct is the form of an instance without a database.
func TestEmptyLabelHTMLRenderingOfPrepopulatedModels(t *testing.T) {
	m := registerFormsTestsModel(t, &LabelChoiceModel{})
	noneModel := &LabelChoiceModel{Name: "none-test"}
	f := forms.FromStruct(m, noneModel, forms.WithFields("name", "choice_integer"))
	assertHTMLEqual(t, f.AsP(), `<p><label for="id_name">Name:</label>
<input id="id_name" maxlength="10" name="name" type="text" value="none-test" required>
</p>
<p><label for="id_choice_integer">Choice integer:</label>
<select id="id_choice_integer" name="choice_integer">
<option value="" selected>No Preference</option>
<option value="1">Foo</option>
<option value="2">Bar</option>
</select></p>`)

	one := 1
	fooModel := &LabelChoiceModel{Name: "foo-test", ChoiceInteger: &one}
	f = forms.FromStruct(m, fooModel, forms.WithFields("name", "choice_integer"))
	assertHTMLEqual(t, f.AsP(), `<p><label for="id_name">Name:</label>
<input id="id_name" maxlength="10" name="name" type="text" value="foo-test" required>
</p>
<p><label for="id_choice_integer">Choice integer:</label>
<select id="id_choice_integer" name="choice_integer">
<option value="">No Preference</option>
<option value="1" selected>Foo</option>
<option value="2">Bar</option>
</select></p>`)
}

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_save_empty_label_forms
// Go: orm.GetDisplay is get_<field>_display().
func TestEmptyLabelSaveEmptyLabelForms(t *testing.T) {
	djangotest.EachDB(t, []any{&LabelChoiceModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, _ := db.Registry().ModelOf(&LabelChoiceModel{})
		for _, key := range []string{"choice_string_w_none", "choice_integer", "choice"} {
			t.Run(key, func(t *testing.T) {
				f := forms.NewModelForm[LabelChoiceModel](db, forms.WithFields("name", key)).
					Bind(vals("name", "some-key", key, ""))
				equal(t, f.IsValid(), true)
				obj, err := f.Save(ctx)
				if err != nil {
					t.Fatal(err)
				}
				switch key {
				case "choice_string_w_none":
					equal(t, obj.ChoiceStringWNone, (*string)(nil))
				case "choice_integer":
					equal(t, obj.ChoiceInteger, (*int)(nil))
				default:
					equal(t, obj.Choice, "")
				}
				equal(t, orm.GetDisplay(m, obj, key), any("No Preference"))
			})
		}
	})
}

// Ported from Django: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_get_display_value_on_none
// Go: orm.GetDisplay is get_choice_integer_display().
func TestEmptyLabelGetDisplayValueOnNone(t *testing.T) {
	djangotest.EachDB(t, []any{&LabelChoiceModel{}}, func(t *testing.T, db *orm.DB) {
		obj := &LabelChoiceModel{Name: "test"}
		if err := orm.Query[LabelChoiceModel](db).Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
		equal(t, obj.ChoiceInteger, (*int)(nil))
		m, _ := db.Registry().ModelOf(&LabelChoiceModel{})
		equal(t, orm.GetDisplay(m, obj, "choice_integer"), any("No Preference"))
	})
}

// ChoiceOptionModel is the ChoiceOptionModel of Django's
// tests/forms_tests/models.py, the target of the relations of
// ChoiceFieldModel and OptionalMultiChoiceModel.
type ChoiceOptionModel struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta orders the options by name.
func (ChoiceOptionModel) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns "ChoiceOption <pk>".
func (o ChoiceOptionModel) String() string { return fmt.Sprintf("ChoiceOption %d", o.ID) }

// ChoiceFieldModel is the ChoiceFieldModel of Django's
// tests/forms_tests/models.py: relations to ChoiceOptionModel whose defaults
// are functions.
type ChoiceFieldModel struct {
	ID             int64
	Choice         orm.FK[ChoiceOptionModel]
	ChoiceInt      orm.FK[ChoiceOptionModel]  `orm:"related_name=choice_int"`
	MultiChoice    orm.M2M[ChoiceOptionModel] `orm:"related_name=multi_choice"`
	MultiChoiceInt orm.M2M[ChoiceOptionModel] `orm:"related_name=multi_choice_int"`
}

// Meta gives the defaults choice_default, int_default, choice_default_list
// and int_list_default. Django's choice_default runs get_or_create for the
// option "default"; a function of Meta.DefaultFunc has no database, so it
// returns the key 1 of that option, which the tests create first.
func (ChoiceFieldModel) Meta() orm.Meta {
	key := func(v any) orm.ValueFunc { return func(context.Context) (any, error) { return v, nil } }
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"Choice":         key(int64(1)),
		"ChoiceInt":      key(1),
		"MultiChoice":    key([]any{int64(1)}),
		"MultiChoiceInt": key([]any{1}),
	}}
}

// OptionalMultiChoiceModel is the OptionalMultiChoiceModel of Django's
// tests/forms_tests/models.py. The default of multi_choice is left out: the
// only test binds data, so the form never shows it.
type OptionalMultiChoiceModel struct {
	ID                  int64
	MultiChoice         orm.M2M[ChoiceOptionModel] `orm:"related_name=not_relevant"`
	MultiChoiceOptional orm.M2M[ChoiceOptionModel] `orm:"blank;related_name=not_relevant2"`
}

// createChoiceOption creates a ChoiceOptionModel with the given name and, when
// id is not 0, primary key.
func createChoiceOption(t *testing.T, db *orm.DB, id int64, name string) *ChoiceOptionModel {
	t.Helper()
	option := &ChoiceOptionModel{ID: id, Name: name}
	if err := orm.Query[ChoiceOptionModel](db).Create(context.Background(), option); err != nil {
		t.Fatal(err)
	}
	return option
}

// optionIDs returns the primary keys of options, in order.
func optionIDs(options []ChoiceOptionModel) []int64 {
	ids := make([]int64, len(options))
	for i, o := range options {
		ids[i] = o.ID
	}
	return ids
}

// eachChoiceField runs fn for each database with the tables of
// ChoiceOptionModel and ChoiceFieldModel.
func eachChoiceField(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	djangotest.EachDB(t, []any{&ChoiceOptionModel{}, &ChoiceFieldModel{}}, fn)
}

// choiceFieldForm is Django's ChoiceFieldForm.
func choiceFieldForm(db *orm.DB) *forms.ModelForm[ChoiceFieldModel] {
	return forms.NewModelForm[ChoiceFieldModel](db, forms.WithFields(forms.AllFields))
}

// Ported from Django: tests/forms_tests/tests/tests.py::TestTicket14567.test_empty_queryset_return
// Go: the cleaned value of a many-to-many field of a model form is a []any of
// primary keys, an empty one for no selection, where Django's is a QuerySet.
// url.Values holds lists, and the list [""] is not an empty selection, so
// the data leaves multi_choice_optional out where Django's dict has "".
func TestTicket14567EmptyQuerysetReturn(t *testing.T) {
	djangotest.EachDB(t, []any{&ChoiceOptionModel{}, &OptionalMultiChoiceModel{}}, func(t *testing.T, db *orm.DB) {
		option := createChoiceOption(t, db, 0, "default")
		form := forms.NewModelForm[OptionalMultiChoiceModel](db, forms.WithFields(forms.AllFields)).
			Bind(vals("multi_choice", strconv.FormatInt(option.ID, 10)))
		equal(t, form.IsValid(), true)
		equal(t, form.CleanedData()["multi_choice_optional"], []any{})
		equal(t, form.CleanedData()["multi_choice"], []any{option.ID})
	})
}

// Ported from Django: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_no_empty_option
// Go: Form.Choices is the choices of the form field.
func TestModelFormCallableModelDefaultNoEmptyOption(t *testing.T) {
	eachChoiceField(t, func(t *testing.T, db *orm.DB) {
		option := createChoiceOption(t, db, 0, "default")
		equal(t, choiceFieldForm(db).Choices("choice"),
			[]forms.Choice{{Value: strconv.FormatInt(option.ID, 10), Label: option.String()}})
	})
}

// Ported from Django: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_callable_initial_value
func TestModelFormCallableModelDefaultCallableInitialValue(t *testing.T) {
	eachChoiceField(t, func(t *testing.T, db *orm.DB) {
		createChoiceOption(t, db, 1, "default")
		createChoiceOption(t, db, 2, "option 2")
		createChoiceOption(t, db, 3, "option 3")
		assertHTMLEqual(t, choiceFieldForm(db).AsP(), `
<p><label for="id_choice">Choice:</label>
<select name="choice" id="id_choice">
<option value="1" selected>ChoiceOption 1</option>
<option value="2">ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-choice" value="1" id="initial-id_choice">
</p>
<p><label for="id_choice_int">Choice int:</label>
<select name="choice_int" id="id_choice_int">
<option value="1" selected>ChoiceOption 1</option>
<option value="2">ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-choice_int" value="1"
    id="initial-id_choice_int">
</p>
<p><label for="id_multi_choice">Multi choice:</label>
<select multiple name="multi_choice" id="id_multi_choice" required>
<option value="1" selected>ChoiceOption 1</option>
<option value="2">ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-multi_choice" value="1"
    id="initial-id_multi_choice_0">
</p>
<p><label for="id_multi_choice_int">Multi choice int:</label>
<select multiple name="multi_choice_int" id="id_multi_choice_int" required>
<option value="1" selected>ChoiceOption 1</option>
<option value="2">ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-multi_choice_int" value="1"
    id="initial-id_multi_choice_int_0">
</p>`)
	})
}

// Ported from Django: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_initial_instance_value
// Go: the QuerySet of multi_choice_int is evaluated to a slice of objects,
// which the form field takes as a list.
func TestModelFormCallableModelDefaultInitialInstanceValue(t *testing.T) {
	eachChoiceField(t, func(t *testing.T, db *orm.DB) {
		createChoiceOption(t, db, 1, "default")
		obj2 := createChoiceOption(t, db, 2, "option 2")
		obj3 := createChoiceOption(t, db, 3, "option 3")
		rest, err := orm.Query[ChoiceOptionModel](db).Exclude("name", "default").All(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		form := choiceFieldForm(db)
		form.Initial = map[string]any{
			"choice":           obj2,
			"choice_int":       obj2,
			"multi_choice":     []*ChoiceOptionModel{obj2, obj3},
			"multi_choice_int": rest,
		}
		assertHTMLEqual(t, form.AsP(), `
<p><label for="id_choice">Choice:</label>
<select name="choice" id="id_choice">
<option value="1">ChoiceOption 1</option>
<option value="2" selected>ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-choice" value="2" id="initial-id_choice">
</p>
<p><label for="id_choice_int">Choice int:</label>
<select name="choice_int" id="id_choice_int">
<option value="1">ChoiceOption 1</option>
<option value="2" selected>ChoiceOption 2</option>
<option value="3">ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-choice_int" value="2"
    id="initial-id_choice_int">
</p>
<p><label for="id_multi_choice">Multi choice:</label>
<select multiple name="multi_choice" id="id_multi_choice" required>
<option value="1">ChoiceOption 1</option>
<option value="2" selected>ChoiceOption 2</option>
<option value="3" selected>ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-multi_choice" value="2"
    id="initial-id_multi_choice_0">
<input type="hidden" name="initial-multi_choice" value="3"
    id="initial-id_multi_choice_1">
</p>
<p><label for="id_multi_choice_int">Multi choice int:</label>
<select multiple name="multi_choice_int" id="id_multi_choice_int" required>
<option value="1">ChoiceOption 1</option>
<option value="2" selected>ChoiceOption 2</option>
<option value="3" selected>ChoiceOption 3</option>
</select>
<input type="hidden" name="initial-multi_choice_int" value="2"
    id="initial-id_multi_choice_int_0">
<input type="hidden" name="initial-multi_choice_int" value="3"
    id="initial-id_multi_choice_int_1">
</p>`)
	})
}

// FieldWithCallableDefaultsModel is the model of Django's
// test_callable_default_hidden_widget_value_not_overridden.
type FieldWithCallableDefaultsModel struct {
	ID        int64
	IntField  int
	JSONField json.RawMessage
}

// Meta gives the defaults lambda: 1 and dict.
func (FieldWithCallableDefaultsModel) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"IntField":  func(context.Context) (any, error) { return 1, nil },
		"JSONField": func(context.Context) (any, error) { return map[string]any{}, nil },
	}}
}

// Ported from Django: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_callable_default_hidden_widget_value_not_overridden
// Go: FromModel builds the form without a database.
func TestModelFormCallableModelDefaultCallableDefaultHiddenWidgetValueNotOverridden(t *testing.T) {
	m := registerFormsTestsModel(t, &FieldWithCallableDefaultsModel{})
	form := forms.FromModel(m, forms.WithFields(forms.AllFields)).Bind(vals(
		"initial-int_field", "1",
		"int_field", "1000",
		"initial-json_field", "{}",
		"json_field", `{"key": "val"}`,
	))
	assertHTMLEqual(t, form.AsP(), `
<p>
<label for="id_int_field">Int field:</label>
<input type="number" name="int_field" value="1000"
    required id="id_int_field">
<input type="hidden" name="initial-int_field" value="1"
    id="initial-id_int_field">
</p>
<p>
<label for="id_json_field">Json field:</label>
<textarea cols="40" id="id_json_field" name="json_field" required rows="10">
{&quot;key&quot;: &quot;val&quot;}
</textarea>
<input id="initial-id_json_field" name="initial-json_field" type="hidden"
    value="{}">
</p>`)
}

// ftStorage is the temp_storage of Django's tests/forms_tests/models.py. A
// test that stores a file points it at a new temporary directory.
var ftStorage = &files.FileSystemStorage{}

// FileModel is the FileModel of Django's tests/forms_tests/models.py.
type FileModel struct {
	ID   int64
	File orm.FieldFile `orm:"upload_to=tests"`
}

// Meta stores the files of File in ftStorage.
func (*FileModel) Meta() orm.Meta {
	return orm.Meta{Storage: map[string]files.Storage{"File": ftStorage}}
}

// Ported from Django: tests/forms_tests/tests/tests.py::FormsModelTestCase.test_unicode_filename
// Go: orm.FileUpload is the assignment of the uploaded file to the field.
func TestFormsModelUnicodeFilename(t *testing.T) {
	djangotest.EachDB(t, []any{&FileModel{}}, func(t *testing.T, db *orm.DB) {
		ftStorage.Location = t.TempDir()
		file1 := upload("我隻氣墊船裝滿晒鱔.txt", "मेरी मँडराने वाली नाव सर्पमीनों से भरी ह")
		f := fileForm().BindFiles(url.Values{}, files.UploadedFiles{"file1": {file1}})
		equal(t, f.IsValid(), true)
		cleaned, ok := f.CleanedData()["file1"].(*files.UploadedFile)
		if !ok {
			t.Fatalf("cleaned file1 is %T, want *files.UploadedFile", f.CleanedData()["file1"])
		}
		m := &FileModel{File: orm.FileUpload(cleaned)}
		if err := orm.Query[FileModel](db).Create(context.Background(), m); err != nil {
			t.Fatal(err)
		}
		equal(t, m.File.Name, "tests/我隻氣墊船裝滿晒鱔.txt")
		if err := m.File.Delete(); err != nil {
			t.Fatal(err)
		}
		deleteRow[FileModel](t, db, m.ID)
	})
}

// callableDefaultCounter is the counter of callable_default in Django's
// tests/forms_tests/models.py.
var callableDefaultCounter atomic.Int64

// Defaults is the Defaults model of Django's tests/forms_tests/models.py.
type Defaults struct {
	ID              int64
	Name            string   `orm:"max_length=255;default=class default value"`
	DefDate         orm.Date `orm:"default=1980-01-01"`
	Value           int      `orm:"default=42"`
	CallableDefault int
}

// Meta gives callable_default, the next number of callableDefaultCounter.
func (Defaults) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"CallableDefault": func(context.Context) (any, error) { return callableDefaultCounter.Add(1) - 1, nil },
	}}
}

// Ported from Django: tests/forms_tests/tests/tests.py::FormsModelTestCase.test_formfield_initial
// Go: the initial value of a default= tag has the type the tag parses to, an
// int64 for an integer field, and the initial value of the date of an
// instance is a time.Time. The data of ExcludingForm is submitted text.
func TestFormsModelFormfieldInitial(t *testing.T) {
	djangotest.EachDB(t, []any{&Defaults{}}, func(t *testing.T, db *orm.DB) {
		defaultsForm := func() *forms.ModelForm[Defaults] {
			return forms.NewModelForm[Defaults](db, forms.WithFields(forms.AllFields))
		}
		initialOf := func(name string) any {
			field, ok := defaultsForm().FieldDef(name)
			if !ok {
				t.Fatalf("no field %s", name)
			}
			return field.Base().Initial
		}
		equal(t, initialOf("name"), "class default value")
		equal(t, initialOf("def_date"), orm.NewDate(1980, 1, 1))
		equal(t, initialOf("value"), int64(42))
		r1 := defaultsForm().Field("callable_default").AsWidget(nil, nil)
		r2 := defaultsForm().Field("callable_default").AsWidget(nil, nil)
		if r1 == r2 {
			t.Errorf("both renders of callable_default are %q", r1)
		}

		// In a ModelForm that is passed an instance, the initial values come
		// from the instance's values, not the model's defaults.
		fooInstance := &Defaults{Name: "instance value", DefDate: orm.NewDate(1969, 4, 4), Value: 12}
		instanceForm := defaultsForm().WithInstance(fooInstance)
		equal(t, instanceForm.Initial["name"], "instance value")
		equal(t, instanceForm.Initial["def_date"], date(1969, 4, 4))
		equal(t, instanceForm.Initial["value"], 12)

		f := forms.NewModelForm[Defaults](db,
			forms.WithFormField("name", forms.NewCharField(forms.MaxLength(255))),
			forms.WithExclude("name", "callable_default"),
		).Bind(vals("name", "Hello", "value", "99", "def_date", "1999-03-02"))
		equal(t, f.IsValid(), true)
		equal(t, f.CleanedData()["name"], "Hello")
		obj, err := f.Save(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, obj.Name, "class default value")
		equal(t, obj.Value, 99)
		equal(t, obj.DefDate, orm.NewDate(1999, 3, 2))
	})
}

// Ported from Django: tests/forms_tests/tests/tests.py::ManyToManyExclusionTestCase.test_m2m_field_exclusion
// Go: WithFormField declares the multi_choice CharField of
// ChoiceFieldExclusionForm.
func TestManyToManyExclusionM2MFieldExclusion(t *testing.T) {
	eachChoiceField(t, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		opt1 := createChoiceOption(t, db, 1, "default")
		opt2 := createChoiceOption(t, db, 2, "option 2")
		opt3 := createChoiceOption(t, db, 3, "option 3")
		instance := &ChoiceFieldModel{}
		instance.Choice.SetPK(opt1.ID)
		instance.ChoiceInt.SetPK(opt1.ID)
		if err := orm.Query[ChoiceFieldModel](db).Create(ctx, instance); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"multi_choice", "multi_choice_int"} {
			if err := orm.Many[ChoiceOptionModel](db, instance, name).Set(ctx, []*ChoiceOptionModel{opt2, opt3}); err != nil {
				t.Fatal(err)
			}
		}
		form := forms.NewModelForm[ChoiceFieldModel](db,
			forms.WithFormField("multi_choice", forms.NewCharField(forms.MaxLength(50))),
			forms.WithExclude("multi_choice"),
		).WithInstance(instance).Bind(vals(
			"choice", "2",
			"choice_int", "2",
			"multi_choice", "string data!",
			"multi_choice_int", "1",
		))
		equal(t, form.IsValid(), true)
		equal(t, form.CleanedData()["multi_choice"], "string data!")
		if _, err := form.Save(ctx); err != nil {
			t.Fatal(err)
		}
		equal(t, form.Instance().Choice.PK(), int64(2))
		equal(t, form.Instance().ChoiceInt.PK(), int64(2))
		multi, err := orm.Many[ChoiceOptionModel](db, form.Instance(), "multi_choice").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, optionIDs(multi), []int64{opt2.ID, opt3.ID})
		multiInt, err := orm.Many[ChoiceOptionModel](db, form.Instance(), "multi_choice_int").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, optionIDs(multiInt), []int64{1})
	})
}

// No Go counterpart: tests/forms_tests/tests/tests.py::RelatedModelFormTests.test_invalid_loading_order: lazy string references to models that are not defined yet; Go references model types.
// No Go counterpart: tests/forms_tests/tests/tests.py::RelatedModelFormTests.test_valid_loading_order: lazy string references to models; Go references model types.
