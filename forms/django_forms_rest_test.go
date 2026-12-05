package forms_test

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/validators"
)

// requireNoSubstring fails the test when s contains substr.
func requireNoSubstring(t *testing.T, s, substr string) {
	t.Helper()
	if strings.Contains(s, substr) {
		t.Errorf("%q contains %q", s, substr)
	}
}

// --- tests/forms_tests/field_tests ---

// Ported from Django: tests/forms_tests/field_tests/test_base.py::BasicFieldsTests.test_field_sets_widget_is_required
// Go: the widget has no is_required flag; the field passes it to the widget
// when it renders, so the test checks the rendered required attribute.
func TestFieldSetsWidgetIsRequired(t *testing.T) {
	form := forms.New(
		forms.F("a", newPlainField(forms.Required(true))),
		forms.F("b", newPlainField(forms.Required(false))),
	)
	requireSubstring(t, form.Field("a").String(), " required")
	requireNoSubstring(t, form.Field("b").String(), " required")
}

// Ported from Django: tests/forms_tests/field_tests/test_base.py::BasicFieldsTests.test_field_deepcopies_widget_instance
// Go: widgets are values, so each field holds its own copy of the shared
// Select; the choices of one field do not reach the other.
func TestFieldDeepcopiesWidgetInstance(t *testing.T) {
	widget := forms.Select{Attrs: forms.Attrs{"class": "my-custom-class"}}
	form := forms.New(
		forms.F("field1", forms.NewChoiceField(forms.UseWidget(widget))),
		forms.F("field2", forms.NewChoiceField(forms.UseWidget(widget))),
	)
	form.SetChoices("field1", [][2]string{{"1", "1"}})
	form.SetChoices("field2", [][2]string{{"2", "2"}})
	equal(t, form.Choices("field1"), []forms.Choice{{Value: "1", Label: "1"}})
	equal(t, form.Choices("field2"), []forms.Choice{{Value: "2", Label: "2"}})
	field1, field2 := form.Field("field1").String(), form.Field("field2").String()
	requireSubstring(t, field1, `<option value="1">1</option>`)
	requireNoSubstring(t, field1, `value="2"`)
	requireSubstring(t, field2, `<option value="2">2</option>`)
	requireNoSubstring(t, field2, `value="1"`)
}

// No Go counterpart: tests/forms_tests/field_tests/test_base.py::BasicFieldsTests.test_cooperative_multiple_inheritance: Python multiple inheritance and super().__init__() chains.
// No Go counterpart: tests/forms_tests/field_tests/test_booleanfield.py::BooleanFieldTest.test_boolean_picklable: pickling.
// No Go counterpart: tests/forms_tests/field_tests/test_charfield.py::CharFieldTest.test_charfield_length_not_int: the Go option MaxLength takes an int, so the compiler rejects a non-integer length.
// No Go counterpart: tests/forms_tests/field_tests/test_datefield.py::DateFieldTest.test_datefield_strptime: it mocks Python's datetime.strptime.
// No Go counterpart: tests/forms_tests/field_tests/test_decimalfield.py::DecimalFieldTest.test_decimalfield_localized: localize=True and l10n are out of scope.
// No Go counterpart: tests/forms_tests/field_tests/test_decimalfield.py::DecimalFieldTest.test_decimalfield_support_decimal_separator: localized input (l10n).
// No Go counterpart: tests/forms_tests/field_tests/test_decimalfield.py::DecimalFieldTest.test_decimalfield_support_thousands_separator: localized input (l10n).
// No Go counterpart: tests/forms_tests/field_tests/test_durationfield.py::DurationFieldTest.test_overflow_translation: translated messages (i18n).
// No Go counterpart: tests/forms_tests/field_tests/test_floatfield.py::FloatFieldTest.test_floatfield_localized: localize=True and l10n are out of scope.
// No Go counterpart: tests/forms_tests/field_tests/test_floatfield.py::FloatFieldTest.test_floatfield_support_decimal_separator: localized input (l10n).
// No Go counterpart: tests/forms_tests/field_tests/test_floatfield.py::FloatFieldTest.test_floatfield_support_thousands_separator: localized input (l10n).
// No Go counterpart: tests/forms_tests/field_tests/test_floatfield.py::FloatFieldHTMLTest.test_float_field_rendering_passes_client_side_validation: a Selenium browser test.
// No Go counterpart: tests/forms_tests/field_tests/test_integerfield.py::IntegerFieldTest.test_integerfield_localized: localize=True and l10n are out of scope.

// Ported from Django: tests/forms_tests/field_tests/test_choicefield.py::ChoiceFieldTest.test_choicefield_callable
// Go: there is no callable choices= argument; a function returns the choices
// when the field is built.
func TestChoiceFieldCallable(t *testing.T) {
	choices := func() []forms.Choice {
		return []forms.Choice{{Value: "J", Label: "John"}, {Value: "P", Label: "Paul"}}
	}
	f := forms.NewChoiceField(forms.ChoiceList(choices()))
	cleans(t, f, "J", "J")
}

// Ported from Django: tests/forms_tests/field_tests/test_choicefield.py::ChoiceFieldTest.test_choicefield_callable_mapping
// Go: a slice stands for the mapping, because a Go map has no order.
func TestChoiceFieldCallableMapping(t *testing.T) {
	choices := func() []forms.Choice {
		return []forms.Choice{{Value: "J", Label: "John"}, {Value: "P", Label: "Paul"}}
	}
	f := forms.NewChoiceField(forms.ChoiceList(choices()))
	cleans(t, f, "J", "J")
}

// Ported from Django: tests/forms_tests/field_tests/test_choicefield.py::ChoiceFieldTest.test_choicefield_callable_grouped_mapping
// Go: option groups are Choice values with a Group.
func TestChoiceFieldCallableGroupedMapping(t *testing.T) {
	choices := func() []forms.Choice {
		return []forms.Choice{
			{Label: "Numbers", Group: []forms.Choice{{Value: "1", Label: "One"}, {Value: "2", Label: "Two"}}},
			{Label: "Letters", Group: []forms.Choice{{Value: "3", Label: "A"}, {Value: "4", Label: "B"}}},
		}
	}
	f := forms.NewChoiceField(forms.ChoiceList(choices()))
	for _, i := range []string{"1", "2", "3", "4"} {
		t.Run(i, func(t *testing.T) { cleans(t, f, i, i) })
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_choicefield.py::ChoiceFieldTest.test_choicefield_callable_may_evaluate_to_different_values
// Go: the form constructor reads the current choices each time it builds a
// form, as Django evaluates the callable for each form instance.
func TestChoiceFieldCallableMayEvaluateToDifferentValues(t *testing.T) {
	var choices []forms.Choice
	newForm := func() *forms.Form {
		return forms.New(forms.F("choicefield", forms.NewChoiceField(forms.ChoiceList(choices))))
	}

	choices = []forms.Choice{{Value: "J", Label: "John"}}
	form := newForm()
	equal(t, form.Choices("choicefield"), choices)
	requireSubstring(t, form.Field("choicefield").String(), `<option value="J">John</option>`)

	choices = []forms.Choice{{Value: "P", Label: "Paul"}}
	form = newForm()
	equal(t, form.Choices("choicefield"), choices)
	field := form.Field("choicefield").String()
	requireSubstring(t, field, `<option value="P">Paul</option>`)
	requireNoSubstring(t, field, `value="J"`)
}

// Ported from Django: tests/forms_tests/field_tests/test_choicefield.py::ChoiceFieldTest.test_choicefield_enumeration
// Go: orm.Enum is the counterpart of models.TextChoices; its choices are
// converted to form choices.
func TestChoiceFieldEnumeration(t *testing.T) {
	firstNames := orm.NewEnum(orm.Member("JOHN", "J", "John"), orm.Member("PAUL", "P", "Paul"))
	choices := make([]forms.Choice, 0, len(firstNames.Choices()))
	for _, c := range firstNames.Choices() {
		choices = append(choices, forms.Choice{Value: c.Value, Label: c.Label})
	}
	equal(t, choices, []forms.Choice{{Value: "J", Label: "John"}, {Value: "P", Label: "Paul"}})
	f := forms.NewChoiceField(forms.ChoiceList(choices))
	cleans(t, f, "J", "J")
	rejects(t, f, "3", "Select a valid choice. 3 is not one of the available choices.")
}

// Ported from Django: tests/forms_tests/field_tests/test_emailfield.py::EmailFieldTest.test_emailfield_unable_to_set_strip_kwarg
// Go: an option cannot be refused at the call, so NewEmailField ignores
// Strip(false) and keeps stripping, the behavior Django enforces with a
// TypeError.
func TestEmailFieldUnableToSetStripKwarg(t *testing.T) {
	f := forms.NewEmailField(forms.Strip(false))
	cleans(t, f, " person@example.com ", "person@example.com")
}

// Ported from Django: tests/forms_tests/field_tests/test_urlfield.py::URLFieldTest.test_urlfield_unable_to_set_strip_kwarg
// Go: NewURLField ignores Strip(false), as NewEmailField does.
func TestURLFieldUnableToSetStripKwarg(t *testing.T) {
	f := forms.NewURLField(forms.Strip(false))
	cleans(t, f, " http://example.com ", "http://example.com")
}

// Ported from Django: tests/forms_tests/field_tests/test_urlfield.py::URLFieldTest.test_custom_validator_longer_max_length
// Go: the field's validator list is replaced with a URL validator of
// another length, where Django subclasses URLValidator and URLField.
func TestURLFieldCustomValidatorLongerMaxLength(t *testing.T) {
	f := forms.NewURLField()
	f.Validators[0] = validators.URLValidatorMaxLength(4096)
	prefix := "https://example.com/"
	u := prefix + strings.Repeat("a", 4096-len(prefix))
	equal(t, len(u), 4096)
	if _, err := f.Clean(u); err != nil {
		t.Errorf("Clean(4096 characters) failed: %v", err)
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_integerfield.py::IntegerFieldTest.test_integerfield_subclass
// Go: the widget option is kept by the constructor; the localize=True part
// has no counterpart (l10n).
func TestIntegerFieldSubclass(t *testing.T) {
	f := forms.NewIntegerField(forms.UseWidget(forms.Textarea{}))
	if _, ok := f.Base().Widget.(forms.Textarea); !ok {
		t.Errorf("widget = %T, want forms.Textarea", f.Base().Widget)
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_jsonfield.py::JSONFieldTest.test_custom_widget_attribute
// Go: the widget comes from UseWidget where Django sets a class attribute.
func TestJSONFieldCustomWidgetAttribute(t *testing.T) {
	f := forms.NewJSONField(forms.UseWidget(forms.TextInput{}))
	if _, ok := f.Base().Widget.(forms.TextInput); !ok {
		t.Errorf("widget = %T, want forms.TextInput", f.Base().Widget)
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_regexfield.py::RegexFieldTest.test_change_regex_after_init
// Go: SetRegex is the counterpart of assigning f.regex.
func TestRegexFieldChangeRegexAfterInit(t *testing.T) {
	f := forms.NewRegexField(regexp.MustCompile(`^[a-z]+$`))
	f.SetRegex(regexp.MustCompile(`^[0-9]+$`))
	cleans(t, f, "1234", "1234")
	rejects(t, f, "abcd", "Enter a valid value.")
}

// Ported from Django: tests/forms_tests/field_tests/test_regexfield.py::RegexFieldTest.test_get_regex
func TestRegexFieldGetRegex(t *testing.T) {
	f := forms.NewRegexField(regexp.MustCompile(`^[a-z]+$`))
	equal(t, f.Regex().String(), `^[a-z]+$`)
}

// --- tests/forms_tests/tests/test_error_messages.py ---

// Ported from Django: tests/forms_tests/tests/test_error_messages.py::FormsErrorMessagesTestCase.test_filefield
// Go: a SimpleUploadedFile with None content is one with nil content.
func TestErrorMessagesFileField(t *testing.T) {
	e := map[string]string{
		"required": "REQUIRED",
		"invalid":  "INVALID",
		"missing":  "MISSING",
		"empty":    "EMPTY FILE",
	}
	f := forms.NewFileField(forms.ErrorMessages(e))
	rejects(t, f, "", "REQUIRED")
	rejects(t, f, "abc", "INVALID")
	rejects(t, f, files.NewSimpleUploadedFile("name", nil, ""), "EMPTY FILE")
	rejects(t, f, files.NewSimpleUploadedFile("name", []byte(""), ""), "EMPTY FILE")
}

// Ported from Django: tests/forms_tests/tests/test_error_messages.py::FormsErrorMessagesTestCase.test_splitdatetimefield
func TestErrorMessagesSplitDateTimeField(t *testing.T) {
	e := map[string]string{
		"required":     "REQUIRED",
		"invalid_date": "INVALID DATE",
		"invalid_time": "INVALID TIME",
	}
	f := forms.NewSplitDateTimeField(forms.ErrorMessages(e))
	rejects(t, f, "", "REQUIRED")
	rejects(t, f, []any{"a", "b"}, "INVALID DATE", "INVALID TIME")
}

// Ported from Django: tests/forms_tests/tests/test_error_messages.py::FormsErrorMessagesTestCase.test_generic_ipaddressfield
func TestErrorMessagesGenericIPAddressField(t *testing.T) {
	e := map[string]string{
		"required": "REQUIRED",
		"invalid":  "INVALID IP ADDRESS",
	}
	f := forms.NewGenericIPAddressField(forms.ErrorMessages(e))
	rejects(t, f, "", "REQUIRED")
	rejects(t, f, "127.0.0", "INVALID IP ADDRESS")
}

// Ported from Django: tests/forms_tests/tests/test_error_messages.py::FormsErrorMessagesTestCase.test_subclassing_errorlist
// Go: an ErrorRenderer on the form takes the place of the ErrorList subclass
// passed as error_class. The renderer escapes the messages, which Django's
// test leaves to mark_safe.
func TestErrorMessagesSubclassingErrorList(t *testing.T) {
	newForm := func() *forms.Form {
		return forms.New(
			forms.F("first_name", forms.NewCharField()),
			forms.F("last_name", forms.NewCharField()),
			forms.F("birthday", forms.NewDateField()),
		).CleanWith(func(*forms.Form) error {
			return forms.NewValidationError("I like to be awkward.", "")
		})
	}
	asDivs := forms.ErrorRendererFunc(func(l forms.ErrorList) string {
		var b strings.Builder
		for _, msg := range l.Messages() {
			b.WriteString("<p>" + html.EscapeString(msg) + "</p>")
		}
		return `<div class="error">` + b.String() + "</div>"
	})

	// This form prints errors the default way.
	form1 := newForm().Bind(vals("first_name", "John"))
	assertHTMLEqual(t, form1.Field("last_name").Errors().String(),
		`<ul class="errorlist" id="id_last_name_error"><li>This field is required.</li></ul>`)
	assertHTMLEqual(t, form1.Errors().Get(forms.NonFieldErrors).String(),
		`<ul class="errorlist nonfield"><li>I like to be awkward.</li></ul>`)

	// This one wraps error groups in the customized way.
	form2 := newForm()
	form2.ErrorRenderer = asDivs
	form2 = form2.Bind(vals("first_name", "John"))
	assertHTMLEqual(t, form2.Field("last_name").Errors().String(),
		`<div class="error"><p>This field is required.</p></div>`)
	assertHTMLEqual(t, form2.Errors().Get(forms.NonFieldErrors).String(),
		`<div class="error"><p>I like to be awkward.</p></div>`)
}

// --- tests/forms_tests/tests/test_forms.py ---

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_boundfield_widget_type
// Go: widget_type is a key of the field's template value.
func TestFormsBoundFieldWidgetType(t *testing.T) {
	f := forms.New(
		forms.F("first_name", forms.NewCharField()),
		forms.F("birthday", forms.NewSplitDateTimeField(forms.UseWidget(forms.SplitHiddenDateTimeWidget{}))),
	)
	widgetType := func(name string) any {
		return f.Field(name).TemplateValue().(forms.TemplateField)["widget_type"]
	}
	equal(t, widgetType("first_name"), "text")
	equal(t, widgetType("birthday"), "splithiddendatetime")
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_error_list_class_has_one_class_specified
// Go: WithErrorClass sets the class on a list built from the errors, where
// Django appends to a list created with error_class.
func TestFormsErrorListClassHasOneClassSpecified(t *testing.T) {
	e := forms.NewErrorList(
		"Foo",
		forms.NewValidationError("Foo%(bar)s", "foobar", map[string]any{"bar": "bar"}),
	).WithErrorClass("foobar-error-class")
	equal(t, e.AsUL(), `<ul class="errorlist foobar-error-class"><li>Foo</li><li>Foobar</li></ul>`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_changing_cleaned_data_in_clean
// Go: the clean function has no return value; it edits CleanedData in place,
// which is what Django keeps from the returned dict.
func TestFormsChangingCleanedDataInClean(t *testing.T) {
	f := forms.New(
		forms.F("username", forms.NewCharField(forms.MaxLength(10))),
		forms.F("password", forms.NewCharField(forms.UseWidget(forms.PasswordInput{}))),
	).CleanWith(func(form *forms.Form) error {
		data := form.CleanedData()
		data["username"] = strings.ToLower(data["username"].(string))
		data["password"] = "this_is_not_a_secret"
		return nil
	}).Bind(vals("username", "SirRobin", "password", "blue"))
	equal(t, f.IsValid(), true)
	equal(t, f.CleanedData()["username"], "sirrobin")
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_empty_data_files_multi_value_dict
// Go: the data and files of an unbound form are empty maps of their types
// (nil), the counterpart of empty MultiValueDicts.
func TestFormsEmptyDataFilesMultiValueDict(t *testing.T) {
	p := personForm()
	equal(t, len(p.Data()), 0)
	equal(t, len(p.Files()), 0)
}

// No Go counterpart: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_boundfield_invalid_index: Python indexing of a bound field with a non-integer.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_custom_boundfield: a BoundField subclass returned by get_bound_field(); a Go BoundField is one type, and a field template (the TemplateName option, FieldTemplateName) or TemplateNameLabel changes its markup.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_empty_permitted_and_use_required_attribute: it asserts a Python warning for the two keyword arguments together.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::FormsTestCase.test_field_deep_copy_error_messages: Python deepcopy of a field's error_messages dict.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::RendererTests.test_kwarg_class: its body passes an instance and repeats test_kwarg_instance.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::RendererTests.test_attribute_class: a renderer class that the form instantiates; a Go Renderer is a value (see test_attribute_instance).
// No Go counterpart: tests/forms_tests/tests/test_forms.py::OverrideTests.test_cyclic_context_boundfield_render: a template tag that calls str() on every context value, checking for a Python RecursionError.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::CustomBoundFieldTest.test_renderer_custom_bound_field: BoundField subclasses (bound_field_class); see test_custom_boundfield.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::CustomBoundFieldTest.test_form_custom_boundfield: BoundField subclasses (bound_field_class); see test_custom_boundfield.
// No Go counterpart: tests/forms_tests/tests/test_forms.py::CustomBoundFieldTest.test_field_custom_bound_field: BoundField subclasses (bound_field_class); see test_custom_boundfield.

// customFieldTemplate is Django's forms_tests/custom_field.html.
const customFieldTemplate = `{{ field.label_tag }}
<p>Custom Field</p>
{{ field }}
`

// formsTestsEngine returns an engine with the templates of Django's
// forms_tests app, which Django's renderers find in the installed apps.
func formsTestsEngine() *templates.Engine {
	return templates.New(templates.MapSource("forms_tests", map[string]string{
		"forms_tests/form_snippet.html": formSnippet,
		"forms_tests/custom_field.html": customFieldTemplate,
		"forms_tests/legend_test.html":  legendTestTemplate,
	}))
}

// customRenderer is the CustomRenderer of Django's test_forms.py.
func customRenderer() forms.TemplateRenderer {
	return forms.TemplateRenderer{
		Engine:            formsTestsEngine(),
		FormTemplateName:  "forms_tests/form_snippet.html",
		FieldTemplateName: "forms_tests/custom_field.html",
	}
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_default
// Go: a nil Renderer means DefaultRenderer, which the error lists of the form
// render with.
func TestFormsRendererDefault(t *testing.T) {
	custom := customRenderer()
	defer forms.Configure(forms.Config{Renderer: custom})()
	form := forms.New()
	equal(t, form.Renderer, forms.Renderer(nil))
	equal(t, forms.DefaultRenderer(), forms.Renderer(custom))
	equal(t, form.NonFieldErrors().Renderer(), forms.Renderer(custom))
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_kwarg_instance
// Go: Renderer is a field of the form rather than an argument.
func TestFormsRendererKwargInstance(t *testing.T) {
	custom := customRenderer()
	form := forms.New()
	form.Renderer = custom
	equal(t, form.Renderer, forms.Renderer(custom))
}

// customFormWithRenderer is the CustomForm of test_attribute_instance and
// test_attribute_override. Its constructor sets Renderer, Django's
// default_renderer attribute.
func customFormWithRenderer(r forms.Renderer) func() *forms.Form {
	return func() *forms.Form {
		f := forms.New()
		f.Renderer = r
		return f
	}
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_attribute_instance
func TestFormsRendererAttributeInstance(t *testing.T) {
	defaultRenderer := forms.TemplateRenderer{Engine: formsTestsEngine()}
	form := customFormWithRenderer(defaultRenderer)()
	equal(t, form.Renderer, forms.Renderer(defaultRenderer))
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_attribute_override
func TestFormsRendererAttributeOverride(t *testing.T) {
	custom := customRenderer()
	form := customFormWithRenderer(forms.TemplateRenderer{Engine: formsTestsEngine()})()
	form.Renderer = custom
	equal(t, form.Renderer, forms.Renderer(custom))
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_get_context_errors
func TestFormsRendererGetContextErrors(t *testing.T) {
	custom := customRenderer()
	form := forms.New()
	form.Renderer = custom
	context := form.RenderContext()
	equal(t, context["errors"].(forms.ErrorList).Renderer(), forms.Renderer(custom))
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::RendererTests.test_boundfield_fallback
// Go: a Renderer without a TemplateRenderer has Django's default template
// names, and the field renders with it; a renderer has no BoundField type to
// choose.
func TestFormsRendererBoundfieldFallback(t *testing.T) {
	form := forms.New(forms.F("name", forms.NewCharField()))
	form.Renderer = forms.RendererFunc(func(string, map[string]any) (string, error) { return "Nice", nil })
	equal(t, form.Field("name").AsFieldGroup(), "Nice")
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::TemplateTests.test_custom_field_template
// Go: the form renders with an engine that has the forms_tests templates.
func TestFormsCustomFieldTemplate(t *testing.T) {
	f := forms.New(forms.F("first_name", forms.NewCharField(forms.TemplateName("forms_tests/custom_field.html"))))
	f.Renderer = forms.TemplateRenderer{Engine: formsTestsEngine()}
	assertHTMLEqual(t, f.Render(),
		`<div><label for="id_first_name">First name:</label><p>Custom Field</p>`+
			`<input type="text" name="first_name" required id="id_first_name"></div>`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::TemplateTests.test_custom_field_render_template
// Go: see TestFormsCustomFieldTemplate.
func TestFormsCustomFieldRenderTemplate(t *testing.T) {
	f := forms.New(forms.F("first_name", forms.NewCharField()))
	f.Renderer = forms.TemplateRenderer{Engine: formsTestsEngine()}
	assertHTMLEqual(t, f.Field("first_name").RenderTemplate("forms_tests/custom_field.html"),
		`<label for="id_first_name">First name:</label><p>Custom Field</p>`+
			`<input type="text" name="first_name" required id="id_first_name">`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::OverrideTests.test_custom_renderer_template_name
// Go: Configure sets the default renderer, Django's FORM_RENDERER setting.
func TestFormsCustomRendererTemplateName(t *testing.T) {
	defer forms.Configure(forms.Config{Renderer: customRenderer()})()
	person := forms.New(forms.F("first_name", forms.NewCharField()))
	assertHTMLEqual(t, renderTemplate(t, "{{ form }}", map[string]any{"form": person}), `
<div class="fieldWrapper"><label for="id_first_name">First name:</label>
<input type="text" name="first_name" required id="id_first_name"></div>
`)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::OverrideTests.test_custom_renderer_field_template_name
// Go: see TestFormsCustomRendererTemplateName.
func TestFormsCustomRendererFieldTemplateName(t *testing.T) {
	defer forms.Configure(forms.Config{Renderer: customRenderer()})()
	person := forms.New(forms.F("first_name", forms.NewCharField()))
	assertHTMLEqual(t, renderTemplate(t, "{{ form.first_name.as_field_group }}", map[string]any{"form": person}), `
<label for="id_first_name">First name:</label>
<p>Custom Field</p>
<input type="text" name="first_name" required id="id_first_name">
`)
}

// errorDictRenderer is the CustomRenderer of test_custom_renderer_error_dict:
// it renders the error dict itself and every other template as a
// TemplateRenderer.
type errorDictRenderer struct{ forms.TemplateRenderer }

// Render renders ErrorDictTemplate as a fixed text.
func (r errorDictRenderer) Render(name string, ctx map[string]any) (string, error) {
	if name == forms.ErrorDictTemplate {
		return "<strong>So many errors!</strong>", nil
	}
	return r.TemplateRenderer.Render(name, ctx)
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::OverrideTests.test_custom_renderer_error_dict
func TestFormsCustomRendererErrorDict(t *testing.T) {
	form := forms.New()
	form.Renderer = errorDictRenderer{}
	form = form.Bind(url.Values{})
	form.Errors()
	form.AddError("", "Test error")
	assertHTMLEqual(t, form.Errors().String(), "<strong>So many errors!</strong>")
}

// Ported from Django: tests/forms_tests/tests/test_forms.py::OverrideTests.test_errorlist_override
// Go: the ErrorRenderer of the form renders Django's forms_tests/error.html
// with the engine of the test, where Django's ErrorList subclass names the
// template in template_name.
func TestFormsErrorListOverride(t *testing.T) {
	eng := templates.New(templates.MapSource("forms_tests", map[string]string{
		"forms_tests/error.html": `{% if errors %}<div class="errorlist">{% for error in errors %}` +
			`<div class="error">{{ error }}</div>{% endfor %}</div>{% endif %}`,
	}))
	f := forms.New(
		forms.F("name", forms.NewCharField(forms.MaxLength(50), forms.Required(false))),
		forms.F("email", forms.NewEmailField()),
		forms.F("comment", forms.NewCharField()),
	)
	f.AutoID = ""
	f.ErrorRenderer = forms.ErrorRendererFunc(func(l forms.ErrorList) string {
		out, err := eng.Render("forms_tests/error.html", map[string]any{"errors": l})
		if err != nil {
			t.Errorf("render forms_tests/error.html: %v", err)
		}
		return out
	})
	f = f.Bind(vals("email", "invalid"))
	assertHTMLEqual(t, f.AsP(),
		`<p>Name: <input type="text" name="name" maxlength="50"></p>`+
			`<div class="errorlist">`+
			`<div class="error">Enter a valid email address.</div></div>`+
			`<p>Email: `+
			`<input type="email" name="email" value="invalid" maxlength="320" `+
			`aria-invalid="true" required></p><div class="errorlist">`+
			`<div class="error">This field is required.</div></div>`+
			`<p>Comment: <input type="text" name="comment" aria-invalid="true" `+
			`required></p>`)
}

// --- tests/forms_tests/tests/test_formsets.py ---

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_formset_calls_forms_is_valid
// Go: a form cannot override IsValid; the form's clean function records that
// the formset validated it.
func TestFormsetCallsFormsIsValid(t *testing.T) {
	validated := 0
	fs := forms.NewFormSet(func() *forms.Form {
		return choiceForm().CleanWith(func(*forms.Form) error {
			validated++
			return nil
		})
	})
	fs.Prefix, fs.AutoID = "choices", ""
	fs = fs.Bind(choiceData([][2]string{{"Calexico", "100"}}, 0))
	equal(t, fs.IsValid(), true)
	equal(t, validated, len(fs.Forms()))
}

// No Go counterpart: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_formset_name: the __name__ of the class formset_factory creates.
// No Go counterpart: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_form_default_renderer_class: a renderer class that the form instantiates; a Go Renderer is a value (see test_form_default_renderer).

// nameRenderer renders every template as its name.
var nameRenderer = forms.RendererFunc(func(name string, _ map[string]any) (string, error) { return name, nil })

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_template_name_uses_renderer_value
// Go: the formset has no template_name property; String renders the
// FormSetTemplateName of the renderer, here with an engine that renders the
// name.
func TestFormsetTemplateNameUsesRendererValue(t *testing.T) {
	fs := forms.NewFormSet(choiceForm)
	fs.Renderer = forms.TemplateRenderer{Engine: nameRenderer, FormSetTemplateName: "a/custom/formset/template.html"}
	equal(t, fs.String(), "a/custom/formset/template.html")
}

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_template_name_can_be_overridden
// Go: TemplateName is a field of the formset rather than a class attribute;
// the test also renders it, through the Renderer of the formset.
func TestFormsetTemplateNameCanBeOverridden(t *testing.T) {
	fs := forms.NewFormSet(choiceForm)
	fs.TemplateName = "a/custom/formset/template.html"
	equal(t, fs.TemplateName, "a/custom/formset/template.html")

	fs.Renderer = forms.TemplateRenderer{Engine: templates.New(templates.MapSource("test", map[string]string{
		"a/custom/formset/template.html": `{% for form in formset %}<p>{{ form.prefix }}</p>{% endfor %}`,
	}))}
	equal(t, fs.String(), "<p>form-0</p>")
	if err := fs.Err(); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_custom_renderer
//
// A custom renderer of a formset is passed to all forms and ErrorList.
func TestFormsetCustomRenderer(t *testing.T) {
	renderer := forms.TemplateRenderer{Engine: formsTestsEngine()}
	fs := choiceFormSet()
	fs.Renderer = renderer
	fs = fs.Bind(vals(
		"choices-TOTAL_FORMS", "2",
		"choices-INITIAL_FORMS", "0",
		"choices-MIN_NUM_FORMS", "0",
		"choices-0-choice", "Zero",
		"choices-0-votes", "",
		"choices-1-choice", "One",
		"choices-1-votes", "",
	))
	equal(t, fs.Renderer, forms.Renderer(renderer))
	equal(t, fs.Forms()[0].Renderer, forms.Renderer(renderer))
	equal(t, fs.ManagementForm().Renderer, forms.Renderer(renderer))
	equal(t, fs.NonFormErrors().Renderer(), forms.Renderer(renderer))
	equal(t, fs.EmptyForm().Renderer, forms.Renderer(renderer))
}

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_form_default_renderer
//
// Without a renderer of the formset, the renderer of each form is kept.
// Go: the constructor of the form sets Renderer, Django's default_renderer;
// the nil Renderer of the formset means DefaultRenderer.
func TestFormsetFormDefaultRenderer(t *testing.T) {
	custom := forms.TemplateRenderer{Engine: formsTestsEngine()}
	fs := forms.NewFormSet(func() *forms.Form {
		f := choiceForm()
		f.Renderer = custom
		return f
	})
	fs.Prefix = "choices"
	fs = fs.Bind(vals(
		"choices-TOTAL_FORMS", "1",
		"choices-INITIAL_FORMS", "0",
		"choices-MIN_NUM_FORMS", "0",
	))
	equal(t, fs.Forms()[0].Renderer, forms.Renderer(custom))
	equal(t, fs.EmptyForm().Renderer, forms.Renderer(custom))
	equal(t, fs.Renderer, forms.Renderer(nil))
}

// customErrorList is the CustomErrorList of test_formset_error_class.
type customErrorList struct{}

// RenderErrors renders the list the default way.
func (customErrorList) RenderErrors(l forms.ErrorList) string { return l.String() }

// Ported from Django: tests/forms_tests/tests/test_formsets.py::FormsFormsetTestCase.test_formset_error_class
func TestFormsetErrorClass(t *testing.T) {
	fs := favoriteDrinksFormSet()
	fs.ErrorRenderer = customErrorList{}
	equal(t, fs.Forms()[0].ErrorRenderer, forms.ErrorRenderer(customErrorList{}))
}

// --- i18n, renderers and browser tests ---

// No Go counterpart: tests/forms_tests/tests/test_i18n.py::FormsI18nTests.test_lazy_labels: translated labels (i18n).
// No Go counterpart: tests/forms_tests/tests/test_i18n.py::FormsI18nTests.test_non_ascii_label: gettext_lazy labels (i18n).
// No Go counterpart: tests/forms_tests/tests/test_i18n.py::FormsI18nTests.test_non_ascii_choices: translated error messages (i18n).
// No Go counterpart: tests/forms_tests/tests/test_i18n.py::FormsI18nTests.test_select_translated_text: translated choices (i18n).
// No Go counterpart: tests/forms_tests/tests/test_renderers.py::SharedTests.test_installed_apps_template_found: the get_template and origin of a renderer; a TemplateRenderer leaves the lookup to its Engine.
// No Go counterpart: tests/forms_tests/tests/test_renderers.py::BaseTemplateRendererTests.test_get_renderer: the abstract BaseRenderer class, whose get_template raises NotImplementedError.
// No Go counterpart: tests/forms_tests/tests/test_widgets.py::LiveWidgetTests.test_textarea_trailing_newlines: a Selenium browser test.

// --- tests/forms_tests/tests/test_input_formats.py ---

// assertFormatted asserts that the widget shows value as want, Django's
// widget.format_value(result).
func assertFormatted(t *testing.T, w forms.Widget, value any, want string) {
	t.Helper()
	assertHTMLEqual(t, w.Render("f", value, nil), `<input type="text" name="f" value="`+want+`">`)
}

// rejectsAny asserts that the field rejects every value.
func rejectsAny(t *testing.T, f forms.Field, values ...any) {
	t.Helper()
	for _, v := range values {
		if _, err := f.Clean(v); err == nil {
			t.Errorf("Clean(%#v) succeeded, want an error", v)
		}
	}
}

// The Custom*InputFormatsTests classes override TIME_INPUT_FORMATS,
// DATE_INPUT_FORMATS and DATETIME_INPUT_FORMATS. Go has no such settings: the
// fields get the formats with InputFormats, and the widgets show values in
// the first of them, as Django's widgets do.
var (
	customTimeFormats     = []string{"%I:%M:%S %p", "%I:%M %p"}
	customDateFormats     = []string{"%d.%m.%Y", "%d-%m-%Y"}
	customDateTimeFormats = []string{"%I:%M:%S %p %d/%m/%Y", "%I:%M %p %d-%m-%Y"}
)

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomTimeInputFormatsTests.test_timeField
// Go: the overridden TIME_INPUT_FORMATS become the field's InputFormats and
// the widget's Format.
func TestCustomTimeInputFormatsTimeField(t *testing.T) {
	f := forms.NewTimeField(forms.InputFormats(customTimeFormats...))
	w := forms.TimeInput{Format: customTimeFormats[0]}
	rejectsAny(t, f, "13:30:05")
	cleans(t, f, "1:30:05 PM", clock(13, 30, 5, 0))
	assertFormatted(t, w, clock(13, 30, 5, 0), "01:30:05 PM")
	cleans(t, f, "1:30 PM", clock(13, 30, 0, 0))
	assertFormatted(t, w, clock(13, 30, 0, 0), "01:30:00 PM")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomTimeInputFormatsTests.test_timeField_with_inputformat
// Go: the widget's Format stands for the overridden TIME_INPUT_FORMATS.
func TestCustomTimeInputFormatsTimeFieldWithInputformat(t *testing.T) {
	f := forms.NewTimeField(forms.InputFormats("%H.%M.%S", "%H.%M"))
	w := forms.TimeInput{Format: customTimeFormats[0]}
	rejectsAny(t, f, "1:30:05 PM", "13:30:05")
	cleans(t, f, "13.30.05", clock(13, 30, 5, 0))
	assertFormatted(t, w, clock(13, 30, 5, 0), "01:30:05 PM")
	cleans(t, f, "13.30", clock(13, 30, 0, 0))
	assertFormatted(t, w, clock(13, 30, 0, 0), "01:30:00 PM")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleTimeFormatTests.test_timeField
func TestSimpleTimeFormatTimeField(t *testing.T) {
	f := forms.NewTimeField()
	rejectsAny(t, f, "1:30:05 PM")
	cleans(t, f, "13:30:05", clock(13, 30, 5, 0))
	assertFormatted(t, forms.TimeInput{}, clock(13, 30, 5, 0), "13:30:05")
	cleans(t, f, "13:30", clock(13, 30, 0, 0))
	assertFormatted(t, forms.TimeInput{}, clock(13, 30, 0, 0), "13:30:00")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleTimeFormatTests.test_localized_timeField
// The Django test builds the field without localize=True, so it repeats
// test_timeField.
func TestSimpleTimeFormatLocalizedTimeField(t *testing.T) {
	TestSimpleTimeFormatTimeField(t)
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleTimeFormatTests.test_timeField_with_inputformat
func TestSimpleTimeFormatTimeFieldWithInputformat(t *testing.T) {
	f := forms.NewTimeField(forms.InputFormats("%I:%M:%S %p", "%I:%M %p"))
	rejectsAny(t, f, "13:30:05")
	cleans(t, f, "1:30:05 PM", clock(13, 30, 5, 0))
	assertFormatted(t, forms.TimeInput{}, clock(13, 30, 5, 0), "13:30:05")
	cleans(t, f, "1:30 PM", clock(13, 30, 0, 0))
	assertFormatted(t, forms.TimeInput{}, clock(13, 30, 0, 0), "13:30:00")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomDateInputFormatsTests.test_dateField
// Go: the overridden DATE_INPUT_FORMATS become the field's InputFormats and
// the widget's Format.
func TestCustomDateInputFormatsDateField(t *testing.T) {
	f := forms.NewDateField(forms.InputFormats(customDateFormats...))
	w := forms.DateInput{Format: customDateFormats[0]}
	rejectsAny(t, f, "2010-12-21")
	cleans(t, f, "21.12.2010", date(2010, time.December, 21))
	assertFormatted(t, w, date(2010, time.December, 21), "21.12.2010")
	cleans(t, f, "21-12-2010", date(2010, time.December, 21))
	assertFormatted(t, w, date(2010, time.December, 21), "21.12.2010")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomDateInputFormatsTests.test_dateField_with_inputformat
// Go: the widget's Format stands for the overridden DATE_INPUT_FORMATS.
func TestCustomDateInputFormatsDateFieldWithInputformat(t *testing.T) {
	f := forms.NewDateField(forms.InputFormats("%m.%d.%Y", "%m-%d-%Y"))
	w := forms.DateInput{Format: customDateFormats[0]}
	rejectsAny(t, f, "21.12.2010", "2010-12-21")
	cleans(t, f, "12.21.2010", date(2010, time.December, 21))
	assertFormatted(t, w, date(2010, time.December, 21), "21.12.2010")
	cleans(t, f, "12-21-2010", date(2010, time.December, 21))
	assertFormatted(t, w, date(2010, time.December, 21), "21.12.2010")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleDateFormatTests.test_dateField
func TestSimpleDateFormatDateField(t *testing.T) {
	f := forms.NewDateField()
	rejectsAny(t, f, "21.12.2010")
	cleans(t, f, "2010-12-21", date(2010, time.December, 21))
	assertFormatted(t, forms.DateInput{}, date(2010, time.December, 21), "2010-12-21")
	cleans(t, f, "12/21/2010", date(2010, time.December, 21))
	assertFormatted(t, forms.DateInput{}, date(2010, time.December, 21), "2010-12-21")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleDateFormatTests.test_localized_dateField
// The Django test builds the field without localize=True, so it repeats
// test_dateField.
func TestSimpleDateFormatLocalizedDateField(t *testing.T) {
	TestSimpleDateFormatDateField(t)
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleDateFormatTests.test_dateField_with_inputformat
func TestSimpleDateFormatDateFieldWithInputformat(t *testing.T) {
	f := forms.NewDateField(forms.InputFormats("%d.%m.%Y", "%d-%m-%Y"))
	rejectsAny(t, f, "2010-12-21")
	cleans(t, f, "21.12.2010", date(2010, time.December, 21))
	assertFormatted(t, forms.DateInput{}, date(2010, time.December, 21), "2010-12-21")
	cleans(t, f, "21-12-2010", date(2010, time.December, 21))
	assertFormatted(t, forms.DateInput{}, date(2010, time.December, 21), "2010-12-21")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomDateTimeInputFormatsTests.test_dateTimeField
// Go: the overridden DATETIME_INPUT_FORMATS become the field's InputFormats
// and the widget's Format. The second half of the Django test repeats the
// first with localize=True, which has no counterpart (l10n).
func TestCustomDateTimeInputFormatsDateTimeField(t *testing.T) {
	f := forms.NewDateTimeField(forms.InputFormats(customDateTimeFormats...))
	w := forms.DateTimeInput{Format: customDateTimeFormats[0]}
	rejectsAny(t, f, "2010/12/21 13:30:05")
	cleans(t, f, "1:30:05 PM 21/12/2010", datetime(2010, time.December, 21, 13, 30, 5, 0))
	assertFormatted(t, w, datetime(2010, time.December, 21, 13, 30, 5, 0), "01:30:05 PM 21/12/2010")
	cleans(t, f, "1:30 PM 21-12-2010", datetime(2010, time.December, 21, 13, 30, 0, 0))
	assertFormatted(t, w, datetime(2010, time.December, 21, 13, 30, 0, 0), "01:30:00 PM 21/12/2010")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::CustomDateTimeInputFormatsTests.test_dateTimeField_with_inputformat
// Go: the widget's Format stands for the overridden DATETIME_INPUT_FORMATS.
// The localize=True half has no counterpart (l10n).
func TestCustomDateTimeInputFormatsDateTimeFieldWithInputformat(t *testing.T) {
	f := forms.NewDateTimeField(forms.InputFormats("%m.%d.%Y %H:%M:%S", "%m-%d-%Y %H:%M"))
	w := forms.DateTimeInput{Format: customDateTimeFormats[0]}
	rejectsAny(t, f, "13:30:05 21.12.2010", "2010/12/21 13:30:05")
	cleans(t, f, "12.21.2010 13:30:05", datetime(2010, time.December, 21, 13, 30, 5, 0))
	assertFormatted(t, w, datetime(2010, time.December, 21, 13, 30, 5, 0), "01:30:05 PM 21/12/2010")
	cleans(t, f, "12-21-2010 13:30", datetime(2010, time.December, 21, 13, 30, 0, 0))
	assertFormatted(t, w, datetime(2010, time.December, 21, 13, 30, 0, 0), "01:30:00 PM 21/12/2010")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleDateTimeFormatTests.test_dateTimeField
// The Django test runs the same checks twice on identical fields.
func TestSimpleDateTimeFormatDateTimeField(t *testing.T) {
	f := forms.NewDateTimeField()
	rejectsAny(t, f, "13:30:05 21.12.2010")
	cleans(t, f, "2010-12-21 13:30:05", datetime(2010, time.December, 21, 13, 30, 5, 0))
	assertFormatted(t, forms.DateTimeInput{}, datetime(2010, time.December, 21, 13, 30, 5, 0), "2010-12-21 13:30:05")
	cleans(t, f, "12/21/2010 13:30:05", datetime(2010, time.December, 21, 13, 30, 5, 0))
	assertFormatted(t, forms.DateTimeInput{}, datetime(2010, time.December, 21, 13, 30, 5, 0), "2010-12-21 13:30:05")
}

// Ported from Django: tests/forms_tests/tests/test_input_formats.py::SimpleDateTimeFormatTests.test_dateTimeField_with_inputformat
// The localize=True half has no counterpart (l10n).
func TestSimpleDateTimeFormatDateTimeFieldWithInputformat(t *testing.T) {
	f := forms.NewDateTimeField(forms.InputFormats("%I:%M:%S %p %d.%m.%Y", "%I:%M %p %d-%m-%Y"))
	rejectsAny(t, f, "2010/12/21 13:30:05")
	cleans(t, f, "1:30:05 PM 21.12.2010", datetime(2010, time.December, 21, 13, 30, 5, 0))
	assertFormatted(t, forms.DateTimeInput{}, datetime(2010, time.December, 21, 13, 30, 5, 0), "2010-12-21 13:30:05")
	cleans(t, f, "1:30 PM 21-12-2010", datetime(2010, time.December, 21, 13, 30, 0, 0))
	assertFormatted(t, forms.DateTimeInput{}, datetime(2010, time.December, 21, 13, 30, 0, 0), "2010-12-21 13:30:00")
}

// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedTimeTests.test_timeField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedTimeTests.test_localized_timeField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedTimeTests.test_timeField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedTimeTests.test_localized_timeField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomTimeInputFormatsTests.test_localized_timeField: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomTimeInputFormatsTests.test_localized_timeField_with_inputformat: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::SimpleTimeFormatTests.test_localized_timeField_with_inputformat: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTests.test_dateField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTests.test_localized_dateField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTests.test_dateField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTests.test_localized_dateField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomDateInputFormatsTests.test_localized_dateField: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomDateInputFormatsTests.test_localized_dateField_with_inputformat: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::SimpleDateFormatTests.test_localized_dateField_with_inputformat: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTimeTests.test_dateTimeField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTimeTests.test_localized_dateTimeField: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTimeTests.test_dateTimeField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::LocalizedDateTimeTests.test_localized_dateTimeField_with_inputformat: localized formats (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomDateTimeInputFormatsTests.test_localized_dateTimeField: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::CustomDateTimeInputFormatsTests.test_localized_dateTimeField_with_inputformat: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::SimpleDateTimeFormatTests.test_localized_dateTimeField: localize=True (l10n).
// No Go counterpart: tests/forms_tests/tests/test_input_formats.py::SimpleDateTimeFormatTests.test_localized_dateTimeField_with_inputformat: localize=True (l10n).

// --- tests/forms_tests/tests/test_media.py ---

// mediaCSS is the CSS asset class of Django's test_media.py: a <link> tag
// with rel="stylesheet".
func mediaCSS(href string, attrs forms.Attrs) forms.MediaAsset {
	all := forms.Attrs{"rel": "stylesheet"}
	for k, v := range attrs {
		all[k] = v
	}
	a := forms.NewMediaAsset(href, all)
	a.Template = `<link href="{path}"{attributes}>`
	return a
}

// Ported from Django: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_init
// Go: Key is the counterpart of the private _path.
func TestMediaAssetInit(t *testing.T) {
	attributes := forms.Attrs{"media": "all", "is": "magic-css"}
	asset := forms.NewMediaAsset("path/to/css", attributes)
	equal(t, asset.Key(), "path/to/css")
	equal(t, asset.Attributes(), attributes)
	attributes["media"] = "print"
	equal(t, asset.Attributes()["media"], "all")
}

// Ported from Django: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_str
func TestMediaAssetStr(t *testing.T) {
	mediaStaticURL(t)
	equal(t, forms.NewMediaAsset("path/to/css", nil).String(), "http://media.example.com/static/path/to/css")
	equal(t, forms.NewMediaAsset("http://media.other.com/path/to/css", nil).String(), "http://media.other.com/path/to/css")
}

// Ported from Django: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_path
func TestMediaAssetPath(t *testing.T) {
	mediaStaticURL(t)
	for path, want := range map[string]string{
		"path/to/css":                          "http://media.example.com/static/path/to/css",
		"http://media.other.com/path/to/css":   "http://media.other.com/path/to/css",
		"https://secure.other.com/path/to/css": "https://secure.other.com/path/to/css",
		"/absolute/path/to/css":                "/absolute/path/to/css",
		"//absolute/path/to/css":               "//absolute/path/to/css",
	} {
		equal(t, forms.NewMediaAsset(path, nil).Path(), want)
	}
}

// No Go counterpart: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_eq: Python __eq__; Media compares assets by Key.
// No Go counterpart: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_hash: Python __hash__.
// No Go counterpart: tests/forms_tests/tests/test_media.py::MediaAssetTestCase.test_repr: Python repr().

// Ported from Django: tests/forms_tests/tests/test_media.py::ScriptTestCase.test_init_with_src_kwarg
// Go: NewScript takes the source as its first argument; there are no
// keyword arguments.
func TestScriptInitWithSrcKwarg(t *testing.T) {
	mediaStaticURL(t)
	equal(t, forms.NewScript("path/to/js", nil).Path(), "http://media.example.com/static/path/to/js")
}

// Ported from Django: tests/forms_tests/tests/test_media.py::ScriptTestCase.test_str
func TestScriptStr(t *testing.T) {
	mediaStaticURL(t)
	assertHTMLEqual(t, forms.NewScript("path/to/js", nil).String(),
		`<script src="http://media.example.com/static/path/to/js"></script>`)
	assertHTMLEqual(t, forms.NewScript("path/to/js", forms.Attrs{"async": true, "deferred": false}).String(),
		`<script src="http://media.example.com/static/path/to/js" async></script>`)
}

// Ported from Django: tests/forms_tests/tests/test_media.py::FormsMediaObjectTestCase.test_construction
// The repr() half is Python only.
func TestFormsMediaObjectConstruction(t *testing.T) {
	mediaStaticURL(t)
	m := forms.NewMediaAssets(
		map[string][]any{"all": {
			mediaCSS("path/to/css1", forms.Attrs{"media": "all"}),
			mediaCSS("/path/to/css2", forms.Attrs{"media": "all"}),
		}},
		[]any{
			forms.NewScript("/path/to/js1", nil),
			forms.NewScript("http://media.other.com/path/to/js2", nil),
			forms.NewScript("https://secure.other.com/path/to/js3", forms.Attrs{"integrity": "9d947b87fdeb25030d56d01f7aa75800"}),
		},
	)
	assertHTMLEqual(t, m.String(), `<link href="http://media.example.com/static/path/to/css1" media="all" rel="stylesheet">
<link href="/path/to/css2" media="all" rel="stylesheet">
<script src="/path/to/js1"></script>
<script src="http://media.other.com/path/to/js2"></script>
<script src="https://secure.other.com/path/to/js3" integrity="9d947b87fdeb25030d56d01f7aa75800"></script>`)
}

// simpleJS is the SimpleJS class of Django's test_simplest_class: an asset
// with nothing but its tag.
type simpleJS struct{}

// Key identifies the asset.
func (simpleJS) Key() string { return "https://example.org/asset.js" }

// HTML returns the tag.
func (simpleJS) HTML() string {
	return `<script src="https://example.org/asset.js" rel="stylesheet">`
}

// Ported from Django: tests/forms_tests/tests/test_media.py::FormsMediaObjectTestCase.test_simplest_class
// Go: an asset implements Asset, which adds Key to Django's __html__.
func TestFormsMediaObjectSimplestClass(t *testing.T) {
	m := forms.NewMediaAssets(nil, []any{simpleJS{}})
	equal(t, m.String(), `<script src="https://example.org/asset.js" rel="stylesheet">`)
}

// Ported from Django: tests/forms_tests/tests/test_media.py::FormsMediaObjectTestCase.test_combine_media
func TestFormsMediaObjectCombineMedia(t *testing.T) {
	mediaStaticURL(t)
	w1 := mediaWidget{media: forms.NewMediaAssets(
		map[string][]any{"all": {mediaCSS("path/to/css1", forms.Attrs{"media": "all"}), "/path/to/css2"}},
		[]any{
			"/path/to/js1",
			"http://media.other.com/path/to/js2",
			"https://secure.other.com/path/to/js3",
			forms.NewScript("/path/to/js4", forms.Attrs{"integrity": "9d947b87fdeb25030d56d01f7aa75800"}),
		},
	)}
	w2 := mediaWidget{media: forms.NewMediaAssets(
		map[string][]any{"all": {mediaCSS("/path/to/css2", forms.Attrs{"media": "all"}), "/path/to/css3"}},
		[]any{forms.NewScript("/path/to/js1", nil), "/path/to/js4"},
	)}
	assertHTMLEqual(t, w1.Media().Add(w2.Media()).String(), `<link href="http://media.example.com/static/path/to/css1" media="all" rel="stylesheet">
<link href="/path/to/css2" media="all" rel="stylesheet">
<link href="/path/to/css3" media="all" rel="stylesheet">
<script src="/path/to/js1"></script>
<script src="http://media.other.com/path/to/js2"></script>
<script src="https://secure.other.com/path/to/js3"></script>
<script src="/path/to/js4" integrity="9d947b87fdeb25030d56d01f7aa75800"></script>`)
}

// Ported from Django: tests/forms_tests/tests/test_media.py::FormsMediaObjectTestCase.test_media_deduplication
func TestFormsMediaObjectMediaDeduplication(t *testing.T) {
	media := forms.NewMediaAssets(
		map[string][]any{"all": {
			mediaCSS("/path/to/css1", forms.Attrs{"media": "all"}),
			mediaCSS("/path/to/css1", forms.Attrs{"media": "all"}),
			"/path/to/css1",
		}},
		[]any{forms.NewScript("/path/to/js1", nil), forms.NewScript("/path/to/js1", nil), "/path/to/js1"},
	)
	assertHTMLEqual(t, media.String(), `<link href="/path/to/css1" media="all" rel="stylesheet">
<script src="/path/to/js1"></script>`)
}

// --- tests/forms_tests/tests/test_utils.py ---

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_flatatt
// Go: RenderAttrs is flatatt. "required" is written after the other
// attributes, where Django sorts it among them, so that widget output
// matches Django's templates.
func TestFormsUtilsFlatatt(t *testing.T) {
	equal(t, forms.RenderAttrs(forms.Attrs{"id": "header"}), ` id="header"`)
	equal(t, forms.RenderAttrs(forms.Attrs{"class": "news", "title": "Read this"}), ` class="news" title="Read this"`)
	equal(t, forms.RenderAttrs(forms.Attrs{"class": "news", "title": "Read this", "required": "required"}),
		` class="news" title="Read this" required="required"`)
	equal(t, forms.RenderAttrs(forms.Attrs{"class": "news", "title": "Read this", "required": true}),
		` class="news" title="Read this" required`)
	equal(t, forms.RenderAttrs(forms.Attrs{"class": "news", "title": "Read this", "required": false}),
		` class="news" title="Read this"`)
	equal(t, forms.RenderAttrs(forms.Attrs{"class": nil}), "")
	equal(t, forms.RenderAttrs(forms.Attrs{}), "")
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_flatatt_no_side_effects
func TestFormsUtilsFlattatNoSideEffects(t *testing.T) {
	attrs := forms.Attrs{"foo": "bar", "true": true, "false": false}
	attrsCopy := forms.Attrs{"foo": "bar", "true": true, "false": false}
	firstRun := forms.RenderAttrs(attrs)
	equal(t, attrs, attrsCopy)
	equal(t, firstRun, ` foo="bar" true`)
	secondRun := forms.RenderAttrs(attrs)
	equal(t, attrs, attrsCopy)
	equal(t, firstRun, secondRun)
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_validation_error
// Go: the lazy-string, dict, non-string and mark_safe cases have no
// counterpart: messages are plain strings, and a list of messages is
// escaped as a whole.
func TestFormsUtilsValidationError(t *testing.T) {
	assertHTMLEqual(t, forms.NewErrorList("There was an error.").String(),
		`<ul class="errorlist"><li>There was an error.</li></ul>`)
	assertHTMLEqual(t, forms.NewErrorList("Not π.").String(),
		`<ul class="errorlist"><li>Not π.</li></ul>`)
	assertHTMLEqual(t, forms.NewErrorList("Error one.", "Error two.").String(),
		`<ul class="errorlist"><li>Error one.</li><li>Error two.</li></ul>`)
	example := `Example of link: <a href="http://www.example.com/">example</a>`
	assertHTMLEqual(t, forms.NewErrorList(example).String(),
		`<ul class="errorlist"><li>Example of link: &lt;a href=&quot;http://www.example.com/&quot;&gt;example&lt;/a&gt;</li></ul>`)
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_list_copy
// Go: assignment copies an ErrorList.
func TestFormsUtilsErrorListCopy(t *testing.T) {
	e := forms.NewErrorList(
		forms.NewValidationError("message %(i)s", "", map[string]any{"i": 1}),
		forms.NewValidationError("message %(i)s", "", map[string]any{"i": 2}),
	)
	eCopy := e
	equal(t, eCopy.Messages(), e.Messages())
	equal(t, eCopy.AsData(), e.AsData())
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_list_copy_attributes
// Go: the renderer half has no counterpart: an ErrorList takes its renderer
// from its form, so a list of its own has none to copy. The copy keeps the
// error class.
func TestFormsUtilsErrorListCopyAttributes(t *testing.T) {
	e := forms.NewErrorList("x").WithErrorClass("woopsies")
	eCopy := e
	equal(t, eCopy.AsUL(), e.AsUL())
	requireSubstring(t, eCopy.AsUL(), `class="errorlist woopsies"`)
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_dict_html_safe
// Go: HTML is the counterpart of __html__.
func TestFormsUtilsErrorDictHTMLSafe(t *testing.T) {
	f := forms.New(forms.F("username", forms.NewCharField())).CleanWith(func(form *forms.Form) error {
		form.AddError("username", forms.NewValidationError("Invalid username.", ""))
		return nil
	}).Bind(vals("username", "x"))
	e := f.Errors()
	equal(t, e.Len(), 1)
	equal(t, e.String(), e.HTML())
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_list_html_safe
// Go: HTML is the counterpart of __html__.
func TestFormsUtilsErrorListHTMLSafe(t *testing.T) {
	e := forms.NewErrorList("Invalid username.")
	equal(t, e.String(), e.HTML())
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_dict_is_json_serializable
// Go: the errors come from a form, because ErrorDict has no public
// constructor; an ErrorList that holds an ErrorDict has no counterpart.
func TestFormsUtilsErrorDictIsJSONSerializable(t *testing.T) {
	f := forms.New(forms.F("name", forms.NewCharField())).CleanWith(func(*forms.Form) error {
		return forms.NewValidationError("Sorry this form only works on leap days.", "")
	}).Bind(vals())
	got, err := json.Marshal(f.Errors())
	if err != nil {
		t.Fatal(err)
	}
	equal(t, string(got), `{"__all__":["Sorry this form only works on leap days."],"name":["This field is required."]}`)
}

// Ported from Django: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_pretty_name
// Go: pretty_name is unexported; it makes the default label of a field.
func TestFormsUtilsPrettyName(t *testing.T) {
	f := forms.New(forms.F("john_doe", forms.NewCharField()))
	equal(t, f.Field("john_doe").Label(), "John doe")
}

// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_dict_copy: an ErrorDict is built by a form; Python copy and deepcopy.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_dict_copy_attributes: renderers and Python copy.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_error_dict_is_dict: Python dict subclassing.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_get_context_must_be_implemented: an abstract Python mixin method.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_template_name_must_be_implemented: an abstract Python mixin method.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_field_mixin_as_hidden_must_be_implemented: an abstract Python mixin method; a Go interface requires the method at compile time.
// No Go counterpart: tests/forms_tests/tests/test_utils.py::FormsUtilsTestCase.test_field_mixin_as_widget_must_be_implemented: see test_field_mixin_as_hidden_must_be_implemented.

// --- tests/forms_tests/tests/test_validators.py ---

// Ported from Django: tests/forms_tests/tests/test_validators.py::TestFieldWithValidators.test_all_errors_get_reported
// Go: re.IGNORECASE is the (?i) flag of the pattern.
func TestFieldWithValidatorsAllErrorsGetReported(t *testing.T) {
	newForm := func() *forms.Form {
		return forms.New(
			forms.F("full_name", forms.NewCharField(forms.MaxLength(50),
				forms.Validators(forms.ValidateInteger, forms.ValidateEmail))),
			forms.F("string", forms.NewCharField(forms.MaxLength(50),
				forms.Validators(forms.RegexValidator(regexp.MustCompile(`^[a-zA-Z]*$`), "Letters only.", "")))),
			forms.F("ignore_case_string", forms.NewCharField(forms.MaxLength(50),
				forms.Validators(forms.RegexValidator(regexp.MustCompile(`(?i)^[a-z]*$`), "Letters only.", "")))),
		)
	}
	form := newForm().Bind(vals(
		"full_name", "not int nor mail",
		"string", "2 is not correct",
		"ignore_case_string", "IgnORE Case strIng",
	))
	_, err := form.Field("full_name").Field().Clean("not int nor mail")
	if err == nil {
		t.Fatal("Clean succeeded, want two errors")
	}
	equal(t, len(forms.ValidationErrors(err).Messages()), 2)
	equal(t, form.IsValid(), false)
	equal(t, errorsOf(form, "string"), []string{"Letters only."})
	equal(t, errorsOf(form, "string"), []string{"Letters only."})
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::TestFieldWithValidators.test_field_validators_can_be_any_iterable
// Go: Validators is variadic, so any slice can be spread into it.
func TestFieldWithValidatorsCanBeAnyIterable(t *testing.T) {
	list := []forms.Validator{forms.ValidateInteger, forms.ValidateEmail}
	form := forms.New(forms.F("full_name", forms.NewCharField(forms.MaxLength(50), forms.Validators(list...)))).
		Bind(vals("full_name", "not int nor mail"))
	equal(t, form.IsValid(), false)
	equal(t, errorsOf(form, "full_name"), []string{"Enter a valid integer.", "Enter a valid email address."})
}

// placeholderCase is one validator, value and error code of the
// ValidatorCustomMessageTests.
type placeholderCase struct {
	name      string
	validator forms.Validator
	value     string
	code      string
}

// assertValuePlaceholder asserts that a form with the field reports the
// submitted value as its only error, the message "%(value)s".
func assertValuePlaceholder(t *testing.T, field forms.Field, value, want string) {
	t.Helper()
	form := forms.New(forms.F("field", field)).Bind(vals("field", value))
	equal(t, form.IsValid(), false)
	equal(t, form.Errors().Messages(), map[string][]string{"field": {want}})
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::ValidatorCustomMessageTests.test_value_placeholder_with_char_field
func TestValidatorCustomMessageValuePlaceholderWithCharField(t *testing.T) {
	cases := []placeholderCase{
		{"validate_integer", forms.ValidateInteger, "-42.5", "invalid"},
		{"validate_email", forms.ValidateEmail, "a", "invalid"},
		{"validate_email", forms.ValidateEmail, "a@b\n.com", "invalid"},
		{"validate_email", forms.ValidateEmail, "a\n@b.com", "invalid"},
		{"validate_slug", forms.ValidateSlug, "你 好", "invalid"},
		{"validate_unicode_slug", forms.ValidateUnicodeSlug, "你 好", "invalid"},
		{"validate_ipv4_address", forms.ValidateIPv4Address, "256.1.1.1", "invalid"},
		{"validate_ipv6_address", forms.ValidateIPv6Address, "1:2", "invalid"},
		{"validate_ipv46_address", forms.ValidateIPv46Address, "256.1.1.1", "invalid"},
		{"validate_comma_separated_integer_list", forms.ValidateCommaSeparatedIntegerList, "a,b,c", "invalid"},
		{"int_list_validator", validators.IntListValidator(",", "", "", false), "-1,2,3", "invalid"},
		{"MaxLengthValidator", forms.MaxLengthValidator(10), strings.Repeat("x", 11), "max_length"},
		{"MinLengthValidator", forms.MinLengthValidator(10), strings.Repeat("x", 9), "min_length"},
		{"URLValidator", forms.URLValidator(), "no_scheme", "invalid"},
		{"URLValidator", forms.URLValidator(), "http://test[.com", "invalid"},
		{"URLValidator", forms.URLValidator(), "http://[::1:2::3]/", "invalid"},
		{"URLValidator", forms.URLValidator(), "http://" + strings.TrimSuffix(strings.Repeat(strings.Repeat("a", 35)+".", 9), "."), "invalid"},
		{"RegexValidator", forms.RegexValidator(regexp.MustCompile(`[0-9]+`), "", ""), "xxxxxx", "invalid"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s/%q", c.name, c.value), func(t *testing.T) {
			field := forms.NewCharField(forms.Validators(c.validator), forms.ErrorMessages(map[string]string{c.code: "%(value)s"}))
			assertValuePlaceholder(t, field, c.value, c.value)
		})
	}
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::ValidatorCustomMessageTests.test_value_placeholder_with_null_character
func TestValidatorCustomMessageValuePlaceholderWithNullCharacter(t *testing.T) {
	field := forms.NewCharField(forms.ErrorMessages(map[string]string{"null_characters_not_allowed": "%(value)s"}))
	assertValuePlaceholder(t, field, "a\x00b", "a\x00b")
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::ValidatorCustomMessageTests.test_value_placeholder_with_integer_field
func TestValidatorCustomMessageValuePlaceholderWithIntegerField(t *testing.T) {
	cases := []placeholderCase{
		{"MaxValueValidator", forms.MaxValueValidator(0), "1", "max_value"},
		{"MinValueValidator", forms.MinValueValidator(0), "-1", "min_value"},
		{"URLValidator", forms.URLValidator(), "1", "invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			field := forms.NewIntegerField(forms.Validators(c.validator), forms.ErrorMessages(map[string]string{c.code: "%(value)s"}))
			assertValuePlaceholder(t, field, c.value, c.value)
		})
	}
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::ValidatorCustomMessageTests.test_value_placeholder_with_decimal_field
func TestValidatorCustomMessageValuePlaceholderWithDecimalField(t *testing.T) {
	cases := [][2]string{
		{"NaN", "invalid"},
		{"123", "max_digits"},
		{"0.12", "max_decimal_places"},
		{"12", "max_whole_digits"},
	}
	for _, c := range cases {
		t.Run(c[0], func(t *testing.T) {
			field := forms.NewDecimalField(forms.MaxDigits(2), forms.DecimalPlaces(1),
				forms.ErrorMessages(map[string]string{c[1]: "%(value)s"}))
			assertValuePlaceholder(t, field, c[0], c[0])
		})
	}
}

// Ported from Django: tests/forms_tests/tests/test_validators.py::ValidatorCustomMessageTests.test_value_placeholder_with_file_field
func TestValidatorCustomMessageValuePlaceholderWithFileField(t *testing.T) {
	form := forms.New(forms.F("field", forms.NewFileField(
		forms.Validators(forms.ValidateImageFileExtension),
		forms.ErrorMessages(map[string]string{"invalid_extension": "%(value)s"}),
	))).BindFiles(nil, files.UploadedFiles{"field": {files.NewSimpleUploadedFile("myfile.txt", []byte("abc"), "")}})
	equal(t, form.IsValid(), false)
	equal(t, form.Errors().Messages(), map[string][]string{"field": {"myfile.txt"}})
}

// --- tests/forms_tests/widget_tests ---

// Ported from Django: tests/forms_tests/widget_tests/test_widget.py::WidgetTests.test_format_value
// Go: format_value is internal to rendering; Widget is abstract, so a
// TextInput shows the formatted value. None and "" render no value.
func TestWidgetFormatValue(t *testing.T) {
	w := forms.TextInput{}
	assertHTMLEqual(t, w.Render("f", nil, nil), `<input type="text" name="f">`)
	assertHTMLEqual(t, w.Render("f", "", nil), `<input type="text" name="f">`)
	assertHTMLEqual(t, w.Render("f", "español", nil), `<input type="text" name="f" value="español">`)
	assertHTMLEqual(t, w.Render("f", 42.5, nil), `<input type="text" name="f" value="42.5">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_widget.py::WidgetTests.test_value_omitted_from_data
// Go: Widget is abstract; TextInput keeps the default behavior.
func TestWidgetValueOmittedFromData(t *testing.T) {
	w := forms.TextInput{}
	equal(t, w.ValueOmittedFromData(vals(), "field"), true)
	equal(t, w.ValueOmittedFromData(vals("field", "value"), "field"), false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_widget.py::WidgetTests.test_no_trailing_newline_in_attrs
// Go: there is no bare Input widget; a TextInput is compared byte for byte,
// as strict=True does.
func TestWidgetNoTrailingNewlineInAttrs(t *testing.T) {
	equal(t, forms.TextInput{}.Render("name", "value", nil), `<input type="text" name="name" value="value">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_widget.py::WidgetTests.test_attr_false_not_rendered
// Go: there is no bare Input widget; a TextInput stands in.
func TestWidgetAttrFalseNotRendered(t *testing.T) {
	widgetCheckHTML(t, forms.TextInput{}, "name", "value", forms.Attrs{"readonly": false},
		`<input type="text" name="name" value="value">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_input.py::InputTests.test_attrs_with_type
// Go: there is no bare Input widget; a TextInput stands in. A widget literal
// holds the attrs map itself, not a copy, so the last check of the Django
// test (changing the map leaves the widget alone) has no counterpart; a
// caller copies the map to share it.
func TestInputAttrsWithType(t *testing.T) {
	attrs := forms.Attrs{"type": "date"}
	widget := forms.TextInput{Attrs: attrs}
	widgetCheckHTML(t, widget, "name", "value", nil, `<input type="date" name="name" value="value">`)
	widgetCheckHTML(t, forms.TextInput{Attrs: attrs}, "name", "value", nil, `<input type="date" name="name" value="value">`)
	equal(t, attrs, forms.Attrs{"type": "date"})
}

// Ported from Django: tests/forms_tests/widget_tests/test_multiwidget.py::MultiWidgetTest.test_needs_multipart_false
func TestMultiWidgetNeedsMultipartFalse(t *testing.T) {
	widget := forms.MultiWidget{Widgets: []forms.Widget{forms.TextInput{}, forms.TextInput{}}}
	equal(t, widget.NeedsMultipartForm(), false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_selectmultiple.py::SelectMultipleTest.test_format_value
// Go: format_value is internal to rendering; the selected options show the
// formatted values. None selects nothing, and the integers 3, 0 and 1
// select the options "3", "0" and "1".
func TestSelectMultipleFormatValue(t *testing.T) {
	w := forms.SelectMultiple{Choices: widgetNumericChoices}
	requireNoSubstring(t, w.Render("f", nil, nil), "selected")
	got := w.Render("f", []any{3, 0, 1}, nil)
	for _, v := range []string{"3", "0", "1"} {
		requireSubstring(t, got, `<option value="`+v+`" selected>`)
	}
	requireNoSubstring(t, got, `<option value="2" selected>`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_textarea.py::TextareaTest.test_mark_safe
// Go: SafeHTML is the counterpart of mark_safe.
func TestTextareaMarkSafe(t *testing.T) {
	widgetCheckHTML(t, forms.Textarea{}, "msg", forms.SafeHTML("pre &quot;quoted&quot; value"), nil,
		`<textarea rows="10" cols="40" name="msg">pre &quot;quoted&quot; value</textarea>`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_textinput.py::TextInputTest.test_attrs_safestring
// Go: SafeHTML is the counterpart of mark_safe.
func TestTextInputAttrsSafestring(t *testing.T) {
	widget := forms.TextInput{Attrs: forms.Attrs{"onBlur": forms.SafeHTML("function('foo')")}}
	widgetCheckHTML(t, widget, "email", "", nil, `<input onBlur="function('foo')" type="text" name="email">`)
}

// Ported from Django: tests/forms_tests/widget_tests/test_checkboxinput.py::CheckboxInputTest.test_get_context_does_not_mutate_attrs
// Go: Render is the counterpart of get_context.
func TestCheckboxInputGetContextDoesNotMutateAttrs(t *testing.T) {
	attrs := forms.Attrs{"checked": false}
	forms.CheckboxInput{}.Render("name", true, attrs)
	equal(t, attrs["checked"], false)
}

// Ported from Django: tests/forms_tests/widget_tests/test_choicewidget.py::ChoiceWidgetTest.test_options
// Go: options() is internal; the subwidgets of a bound field are the
// options. The attrs argument only feeds the option attributes, which the
// Django test does not check.
func TestChoiceWidgetOptions(t *testing.T) {
	form := forms.New(forms.F("name", forms.NewChoiceField(forms.ChoiceList(widgetBeatles)))).Bind(vals("name", "J"))
	options := form.Field("name").Subwidgets()
	equal(t, len(options), 4)
	equal(t, options[0].Name, "name")
	equal(t, fmt.Sprint(options[0].Value), "J")
	equal(t, options[0].Label, "John")
	equal(t, options[0].Index, 0)
	equal(t, options[0].Selected, true)
	equal(t, options[1].Name, "name")
	equal(t, fmt.Sprint(options[1].Value), "P")
	equal(t, options[1].Label, "Paul")
	equal(t, options[1].Index, 1)
	equal(t, options[1].Selected, false)
}

// No Go counterpart: tests/forms_tests/widget_tests/test_choicewidget.py::ChoiceWidgetTest.test_deepcopy: widgets are values and copy on assignment; Python deepcopy.
// No Go counterpart: tests/forms_tests/widget_tests/test_choicewidget.py::ChoiceWidgetTest.test_optgroups_integer_choices: a choice value is a string in Go, so there is no typed option value.
// No Go counterpart: tests/forms_tests/widget_tests/test_choicewidget.py::ChoiceWidgetTest.test_renders_required_when_possible_to_select_empty_field_none: Go has one spelling of the empty choice (Value ""), covered by the _str port.
// No Go counterpart: tests/forms_tests/widget_tests/test_choicewidget.py::ChoiceWidgetTest.test_renders_required_when_possible_to_select_empty_field_list: Go has one spelling of a choice (Choice), covered by the _str port.
// No Go counterpart: tests/forms_tests/widget_tests/test_dateinput.py::DateInputTest.test_l10n: localized formats (l10n).
// No Go counterpart: tests/forms_tests/widget_tests/test_datetimeinput.py::DateTimeInputTest.test_l10n: localized formats (l10n).
// No Go counterpart: tests/forms_tests/widget_tests/test_nullbooleanselect.py::NullBooleanSelectTest.test_l10n: translated labels (i18n).
// No Go counterpart: tests/forms_tests/widget_tests/test_timeinput.py::TimeInputTest.test_l10n: localized formats (l10n).
