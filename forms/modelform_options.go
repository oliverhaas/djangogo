package forms

import (
	"slices"

	"github.com/oliverhaas/djangogo/orm"
)

// ModelFormOption configures how a form is derived from a model, the
// counterpart of the Meta options of a Django ModelForm:
//
//	Meta.fields          WithFields
//	Meta.exclude         WithExclude
//	Meta.labels          WithLabel, once per field
//	Meta.widgets         WithWidget, once per field
//	Meta.help_texts      WithHelpText, once per field
//	Meta.error_messages  WithErrorMessages, once per field
//	Meta.field_classes   WithFieldClass, once per field
//
// WithChoicesFieldClass is the choices_form_class argument of Django's
// Field.formfield.
//
// A field is named by its attribute name ("created_at"); the Go field name
// ("CreatedAt") is accepted as well.
type ModelFormOption func(*modelFormConfig)

// fieldFactory builds the form field of a model field from the options that
// its model field implies.
type fieldFactory func(db *orm.DB, mf *orm.Field, opts []FieldOption) Field

// fieldClass builds a form field from its options, as the constructors of the
// form fields do.
type fieldClass func(opts ...FieldOption) Field

// modelFormConfig accumulates the options of a model form.
type modelFormConfig struct {
	model         *orm.Model // nil for ModelFormLabels
	only          []string
	fieldsSet     bool // WithFields was given, maybe without names
	declared      []string
	exclude       map[string]bool
	labels        map[string]string
	widgets       map[string]Widget
	helpTexts     map[string]string
	required      map[string]bool
	errorMessages map[string]map[string]string
	formFields    map[string]Field
	factories     map[string]fieldFactory
	classes       map[string]fieldClass
	choiceClasses map[string]fieldClass
	extraOptions  map[string][]FieldOption
	callback      func(mf *orm.Field, f Field) Field
	cleaners      []func(*Form) error
	fieldCleaners map[string]func(*Form, any) (any, error)
}

// AllFields is the name list entry that selects every editable field of the
// model, Django's ALL_FIELDS ("__all__"): WithFields(AllFields).
const AllFields = "__all__"

// WithFields restricts the form to the named fields, in the given order
// (Meta.fields); without names the form has no model fields. AllFields selects
// every editable field, in the order of the model. A name that is neither a
// model field nor declared with WithFormField makes the form fail (see
// Form.Err) with Django's FieldError message "Unknown field(s) (name)
// specified for Model", and so does a field that is not editable. The auto
// primary key is ignored.
func WithFields(names ...string) ModelFormOption {
	return func(c *modelFormConfig) {
		c.fieldsSet = true
		c.only = append(c.only, names...)
	}
}

// WithExclude drops the named fields from the form (Meta.exclude). An
// exclusion wins over an inclusion.
func WithExclude(names ...string) ModelFormOption {
	return func(c *modelFormConfig) {
		for _, n := range names {
			c.exclude[n] = true
		}
	}
}

// ReplaceExclude drops the exclusions of the options before it and excludes
// the named fields instead, as the exclude argument of Django's
// modelform_factory replaces the Meta.exclude of the form it extends. The
// exclusions of later options add to it.
func ReplaceExclude(names ...string) ModelFormOption {
	return func(c *modelFormConfig) {
		c.exclude = make(map[string]bool, len(names))
		for _, n := range names {
			c.exclude[n] = true
		}
	}
}

// WithLabel overrides the label of a field (Meta.labels).
func WithLabel(field, label string) ModelFormOption {
	return func(c *modelFormConfig) { c.labels[field] = label }
}

// WithWidget overrides the widget of a field (Meta.widgets).
func WithWidget(field string, w Widget) ModelFormOption {
	return func(c *modelFormConfig) { c.widgets[field] = w }
}

// WithHelpText overrides the help text of a field (Meta.help_texts).
func WithHelpText(field, text string) ModelFormOption {
	return func(c *modelFormConfig) { c.helpTexts[field] = text }
}

// WithRequired overrides whether a field is required, which otherwise follows
// the blank option of the model field.
func WithRequired(field string, required bool) ModelFormOption {
	return func(c *modelFormConfig) { c.required[field] = required }
}

// WithErrorMessages overrides error messages of a field by code
// (Meta.error_messages).
func WithErrorMessages(field string, messages map[string]string) ModelFormOption {
	return func(c *modelFormConfig) {
		if c.errorMessages[field] == nil {
			c.errorMessages[field] = map[string]string{}
		}
		for code, msg := range messages {
			c.errorMessages[field][code] = msg
		}
	}
}

// WithFormField declares a form field, as a field declared on a Django
// ModelForm: the form always has it, whatever WithFields and WithExclude say.
// For a model field it takes the place of the derived field; WithFields gives
// its position, and
// without one it comes after the fields of the form, in the order of the
// options. WithLabel, WithWidget and the other overrides of the same name
// apply to it as well.
func WithFormField(field string, f Field) ModelFormOption {
	return func(c *modelFormConfig) {
		if _, ok := c.formFields[field]; !ok {
			c.declared = append(c.declared, field)
		}
		c.formFields[field] = f
	}
}

// WithFieldClass builds the form field of a model field with class instead of
// the constructor of its kind, Django's Meta.field_classes. class receives the
// options the model field implies, such as the label, the help text and the
// maximum length:
//
//	forms.WithFieldClass("url", forms.NewURLField)
//
// Unlike WithFormField, the field is part of the form only when WithFields
// and WithExclude select it. A field with choices keeps its TypedChoiceField,
// as in Django; WithChoicesFieldClass replaces it. A relation keeps its
// choice field, where Django uses class: use WithQuerySet or WithFormField
// for it.
func WithFieldClass[F Field](field string, class func(opts ...FieldOption) F) ModelFormOption {
	return func(c *modelFormConfig) { c.classes[field] = Class(class) }
}

// WithChoicesFieldClass builds the form field of a model field with choices
// with class instead of NewTypedChoiceField, Django's
// Field.formfield(choices_form_class=). class receives the choices, the
// coercion and the empty value of the TypedChoiceField:
//
//	forms.WithChoicesFieldClass("sizes", forms.NewTypedMultipleChoiceField)
//
// A field without choices ignores it.
func WithChoicesFieldClass[F Field](field string, class func(opts ...FieldOption) F) ModelFormOption {
	return func(c *modelFormConfig) { c.choiceClasses[field] = Class(class) }
}

// WithFieldOptions adds options to the form field of a model field, the
// keyword arguments that Django's formfield_callback passes to
// Field.formfield, such as forms.Strip(false). They apply after the options
// that the model field implies, so they win, and before WithLabel,
// WithWidget and the other Meta options. Name the field the same way in
// every WithFieldOptions: the options of one name add up.
func WithFieldOptions(field string, opts ...FieldOption) ModelFormOption {
	return func(c *modelFormConfig) { c.extraOptions[field] = append(c.extraOptions[field], opts...) }
}

// WithQuerySet restricts the options of a foreign key or many-to-many field
// to the rows of qs, the counterpart of setting the queryset of a
// ModelChoiceField or ModelMultipleChoiceField. The cleaned value of the field
// becomes the selected *R, or the []*R of a many-to-many field. It needs a
// database, so it applies to NewModelForm and FromInstance and not to
// FromModel.
func WithQuerySet[R any](field string, qs *orm.QuerySet[R]) ModelFormOption {
	return func(c *modelFormConfig) {
		c.factories[field] = func(db *orm.DB, mf *orm.Field, opts []FieldOption) Field {
			if db == nil {
				return nil
			}
			if isM2M(mf) {
				return NewModelMultipleChoiceField(db, qs, opts...)
			}
			return NewModelChoiceField(db, qs, opts...)
		}
	}
}

// WithFormFieldCallback builds the form fields of the model fields through fn,
// Django's formfield_callback. fn receives each model field of the form with
// its default form field and returns the field to use; nil leaves the field
// out. It is not called for the auto primary key, which has no form field,
// nor for a field declared with WithFormField. The overrides of WithWidget,
// WithLabel and the like apply to the field that fn returns. A later
// WithFormFieldCallback replaces an earlier one.
func WithFormFieldCallback(fn func(mf *orm.Field, f Field) Field) ModelFormOption {
	return func(c *modelFormConfig) { c.callback = fn }
}

// WithClean registers a form-level clean function, the counterpart of a
// clean() method on a ModelForm subclass. It runs after the fields have been
// cleaned and before the model validation, as Form.CleanWith does. Unlike
// CleanWith on a built form, the option travels with the form options, so a
// form that a formset or the admin builds from them has it too. Several
// WithClean options run in order.
func WithClean(fn func(form *Form) error) ModelFormOption {
	return func(c *modelFormConfig) { c.cleaners = append(c.cleaners, fn) }
}

// WithCleanField registers a function that runs after the named field has
// been cleaned, the counterpart of a clean_<field>() method on a ModelForm
// subclass, as Form.CleanFieldWith does. Unlike CleanFieldWith on a built
// form, the option travels with the form options. A later WithCleanField for
// the same field replaces an earlier one.
func WithCleanField(field string, fn func(form *Form, value any) (any, error)) ModelFormOption {
	return func(c *modelFormConfig) { c.fieldCleaners[field] = fn }
}

// ForModel adds the options that fn returns for the model of the form, at
// the place of ForModel among the options, as a method of a Django ModelForm
// reads self._meta.model. A reusable set of options, such as the ones of the
// user creation forms, uses it to query or describe the model it is given.
// ModelFormLabels, which has no model, skips it.
func ForModel(fn func(m *orm.Model) []ModelFormOption) ModelFormOption {
	return func(c *modelFormConfig) {
		if c.model == nil {
			return
		}
		for _, opt := range fn(c.model) {
			opt(c)
		}
	}
}

// newModelFormConfig applies opts to an empty configuration of a form of m;
// m is nil when only the labels are needed.
func newModelFormConfig(m *orm.Model, opts []ModelFormOption) *modelFormConfig {
	c := &modelFormConfig{
		model:         m,
		exclude:       map[string]bool{},
		labels:        map[string]string{},
		widgets:       map[string]Widget{},
		helpTexts:     map[string]string{},
		required:      map[string]bool{},
		errorMessages: map[string]map[string]string{},
		formFields:    map[string]Field{},
		factories:     map[string]fieldFactory{},
		classes:       map[string]fieldClass{},
		choiceClasses: map[string]fieldClass{},
		extraOptions:  map[string][]FieldOption{},
		fieldCleaners: map[string]func(*Form, any) (any, error){},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ModelFormLabels returns the labels and the help texts that opts set with
// WithLabel and WithHelpText, keyed by the field name as given, Django's
// ModelForm._meta.labels and _meta.help_texts. The admin reads them for
// read-only fields, which the form leaves out.
func ModelFormLabels(opts ...ModelFormOption) (labels, helpTexts map[string]string) {
	c := newModelFormConfig(nil, opts)
	return c.labels, c.helpTexts
}

// ModelFormOwnFields returns the attribute names of the fields of m whose
// form field opts build: the fields that WithFormField declares and the
// fields whose rows WithQuerySet sets. The admin leaves the options of these
// fields alone, as Django's admin keeps the fields and the querysets of a
// form class.
func ModelFormOwnFields(m *orm.Model, opts ...ModelFormOption) map[string]bool {
	c := newModelFormConfig(m, opts)
	c.normalize(m)
	out := make(map[string]bool, len(c.formFields)+len(c.factories))
	for name := range c.formFields {
		out[name] = true
	}
	for name := range c.factories {
		out[name] = true
	}
	return out
}

// attrName returns the attribute name of the model field that name refers to,
// by attribute name or by Go field name, and name itself when there is none.
func attrName(m *orm.Model, name string) string {
	if _, ok := m.FieldByAttr(name); ok {
		return name
	}
	if mf, ok := m.FieldByName(name); ok {
		return mf.Attr
	}
	if mf, ok := m.ManyToManyField(name); ok {
		return mf.Attr
	}
	return name
}

// normalize rewrites every field name of the configuration to its attribute
// name, so that the rest of the code looks names up one way.
func (c *modelFormConfig) normalize(m *orm.Model) {
	for i, n := range c.only {
		c.only[i] = attrName(m, n)
	}
	for i, n := range c.declared {
		c.declared[i] = attrName(m, n)
	}
	c.exclude = renamed(m, c.exclude)
	c.labels = renamed(m, c.labels)
	c.widgets = renamed(m, c.widgets)
	c.helpTexts = renamed(m, c.helpTexts)
	c.required = renamed(m, c.required)
	c.errorMessages = renamed(m, c.errorMessages)
	c.formFields = renamed(m, c.formFields)
	c.factories = renamed(m, c.factories)
	c.classes = renamed(m, c.classes)
	c.choiceClasses = renamed(m, c.choiceClasses)
	c.extraOptions = renamed(m, c.extraOptions)
	c.fieldCleaners = renamed(m, c.fieldCleaners)
}

// renamed returns in with its keys rewritten to attribute names.
func renamed[V any](m *orm.Model, in map[string]V) map[string]V {
	out := make(map[string]V, len(in))
	for k, v := range in {
		out[attrName(m, k)] = v
	}
	return out
}

// includedNames returns the names of the fields to include, in order: the
// WithFields list when given, the model's declaration order otherwise, without
// the excluded names.
func (c *modelFormConfig) includedNames(all []string) []string {
	source := all
	if c.fieldsSet && !slices.Contains(c.only, AllFields) {
		source = c.only
	}
	out := make([]string, 0, len(source))
	for _, name := range source {
		// A name given twice counts once, as in the field dict of Django's
		// fields_for_model.
		if !c.exclude[name] && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// apply sets the per-field overrides on a built field.
func (c *modelFormConfig) apply(name string, f Field) {
	base := f.Base()
	if label, ok := c.labels[name]; ok {
		base.SetLabel(label)
	}
	if w, ok := c.widgets[name]; ok {
		base.Widget = w
	}
	if text, ok := c.helpTexts[name]; ok {
		base.HelpText = text
	}
	if req, ok := c.required[name]; ok {
		base.Required = req
	}
	for code, msg := range c.errorMessages[name] {
		base.ErrorMessages[code] = msg
	}
}
