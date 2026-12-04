package forms_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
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
// No Go counterpart: tests/model_forms/tests.py::ModelFormBaseTest.test_renderer_kwarg: form renderers (one template engine).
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
// TODO-PORT: tests/model_forms/tests.py::ModelFormBaseTest.test_default_splitdatetime_field: the PublicationDefaults model of the Go tests lacks datetime_published and its default.
// TODO-PORT: tests/model_forms/tests.py::ModelFormBaseTest.test_default_filefield: the PublicationDefaults model of the Go tests lacks the file field with a default.
// TODO-PORT: tests/model_forms/tests.py::ModelFormBaseTest.test_default_selectdatewidget: the PublicationDefaults model of the Go tests lacks date_published with a callable default.
// TODO-PORT: tests/model_forms/tests.py::OtherModelFormTests.test_callable_field_default: the PublicationDefaults model of the Go tests lacks date_published, category and file with callable defaults.
// TODO-PORT: tests/model_forms/tests.py::UniqueTest.test_inherited_unique: the forms tests have no multi-table inheritance models (Book/DerivedBook with a parent link).
// TODO-PORT: tests/model_forms/tests.py::UniqueTest.test_inherited_unique_together: the forms tests have no multi-table inheritance models.
// TODO-PORT: tests/model_forms/tests.py::UniqueTest.test_abstract_inherited_unique: the forms tests have no abstract-base models with unique fields.
// TODO-PORT: tests/model_forms/tests.py::UniqueTest.test_abstract_inherited_unique_together: the forms tests have no abstract-base models with unique_together.
// TODO-PORT: tests/model_forms/tests.py::UniqueTest.test_inherited_unique_for_date: the forms tests have no multi-table inheritance models.
// TODO-PORT: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_modelform_onetoonefield: the forms tests have no one-to-one models (ImprovedArticle, ImprovedArticleWithParentLink).
// TODO-PORT: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_modelform_subclassed_model: the forms tests have no multi-table inheritance models (BetterWriter).
// TODO-PORT: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_onetoonefield: the forms tests have no one-to-one models (WriterProfile).
// TODO-PORT: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_assignment_of_none: the forms tests have no one-to-one models (Publication, Author).
// TODO-PORT: tests/model_forms/tests.py::ModelOneToOneFieldTests.test_assignment_of_none_null_false: the forms tests have no one-to-one models (Author1).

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
// Go: the get_<field>_display half is left out; see the TODO-PORT of
// test_get_display_value_on_none.
func TestEmptyLabelSaveEmptyLabelForms(t *testing.T) {
	djangotest.EachDB(t, []any{&LabelChoiceModel{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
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
			})
		}
	})
}

// TODO-PORT: tests/forms_tests/tests/tests.py::EmptyLabelTestCase.test_get_display_value_on_none: orm's display value of a nil field is nil, where Django's get_FOO_display() returns the label of the None choice ("No Preference").
// TODO-PORT: tests/forms_tests/tests/tests.py::TestTicket14567.test_empty_queryset_return: needs the ChoiceOptionModel and OptionalMultiChoiceModel models of tests/forms_tests/models.py.
// TODO-PORT: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_no_empty_option: needs ChoiceFieldModel, whose foreign key and many-to-many defaults are callables that query the database.
// TODO-PORT: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_callable_initial_value: needs ChoiceFieldModel with database-backed callable defaults.
// TODO-PORT: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_initial_instance_value: needs ChoiceFieldModel with database-backed callable defaults.
// TODO-PORT: tests/forms_tests/tests/tests.py::ModelFormCallableModelDefault.test_callable_default_hidden_widget_value_not_overridden: needs FieldsModel/ChoiceFieldModel with callable defaults and show_hidden_initial.
// TODO-PORT: tests/forms_tests/tests/tests.py::FormsModelTestCase.test_unicode_filename: needs the FileModel of tests/forms_tests/models.py with a storage upload_to.
// TODO-PORT: tests/forms_tests/tests/tests.py::FormsModelTestCase.test_formfield_initial: needs the Defaults model with a callable default.
// TODO-PORT: tests/forms_tests/tests/tests.py::ManyToManyExclusionTestCase.test_m2m_field_exclusion: needs ChoiceFieldModel and ChoiceOptionModel.
// No Go counterpart: tests/forms_tests/tests/tests.py::RelatedModelFormTests.test_invalid_loading_order: lazy string references to models that are not defined yet; Go references model types.
// No Go counterpart: tests/forms_tests/tests/tests.py::RelatedModelFormTests.test_valid_loading_order: lazy string references to models; Go references model types.
