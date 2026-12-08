package admin

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/internal/iri"
	"github.com/oliverhaas/djangogo/orm"
)

// formfieldCallback returns the form field callback of the forms of e for r,
// formfieldForDBField. It adds the attribute name of each field it builds to
// built.
func (e *entry) formfieldCallback(r *http.Request, built map[string]bool) func(mf *orm.Field, f forms.Field) forms.Field {
	autocomplete := e.autocompleteFields(r)
	return func(mf *orm.Field, f forms.Field) forms.Field {
		built[mf.Attr] = true
		return e.formfieldForDBField(mf, f, autocomplete)
	}
}

// formfieldForDBField gives f, the form field of mf, the admin's widget,
// Django's ModelAdmin.formfield_for_dbfield. A field with choices or a
// foreign key of RadioFields gets radio buttons, unless the foreign key is an
// autocomplete field or a raw-id field or FormfieldOverrides gives it a
// widget. A foreign key takes the empty label of FormfieldOverrides. Any
// other field takes the widget of formfieldOverride, and a date and time
// field becomes a SplitDateTimeField unless its entry has a FormClass. The
// FormClass and the Options of an entry apply through overrideOptions,
// before the field is built. relationWidgets sets the other widgets
// of the relations. ModelAdmin.FormOptions apply after it, as the Meta
// options of a Django ModelAdmin.form win over the defaults.
func (e *entry) formfieldForDBField(mf *orm.Field, f forms.Field, autocomplete []string) forms.Field {
	style, ok := e.admin.RadioFields[mf.Attr]
	if !ok {
		style = e.admin.RadioFields[mf.Name]
	}
	class, o := e.formfieldOverride(mf)
	switch {
	case mf.HasChoices:
		if style != 0 {
			return radioField(mf, f, style, nil)
		}
	case mf.Rel != nil:
		if style != 0 && o.Widget == nil && !namesField(autocomplete, mf) && !namesField(e.admin.RawIDFields, mf) {
			return radioField(mf, f, style, o.EmptyLabel)
		}
		if field, ok := f.(*forms.ModelChoiceField); ok && o.EmptyLabel != nil {
			field.EmptyLabel = o.EmptyLabel
		}
	case class == DateTimeField && o.FormClass == nil:
		return splitDateTimeField(f, o.Widget)
	case o.Widget != nil:
		f.Base().Widget = o.Widget
	}
	return f
}

// overrideOptions returns the form options that give the model fields of e
// the FormClass and the Options of their FormfieldOverrides entry, as
// Django's formfield_for_dbfield passes the entry to formfield(). A field
// with choices takes none, as in Django, and a relation keeps its choice
// field. Pass them before the form options of the admin, which win, as the
// Meta options of a Django ModelAdmin.form do.
func (e *entry) overrideOptions() []forms.ModelFormOption {
	var out []forms.ModelFormOption
	for _, mf := range slices.Concat(e.model.Fields(), e.model.ManyToMany()) {
		if mf.HasChoices {
			continue
		}
		_, o := e.formfieldOverride(mf)
		if len(o.Options) > 0 {
			out = append(out, forms.WithFieldOptions(mf.Attr, o.Options...))
		}
		if o.FormClass != nil && mf.Rel == nil {
			out = append(out, forms.WithFieldClass(mf.Attr, o.FormClass))
		}
	}
	return out
}

// formfieldOverride returns the class of mf whose FormfieldOverrides entry
// or default widget applies to mf, with the entry merged over the default,
// as Django's formfield_for_dbfield walks the mro of the model field class.
// A relation has its own class alone and no default. class is 0 when no
// class of mf has an entry or a default.
func (e *entry) formfieldOverride(mf *orm.Field) (FieldClass, FormfieldOverride) {
	classes := fieldClasses(mf)
	if mf.Rel != nil {
		return classes[0], e.admin.FormfieldOverrides[classes[0]]
	}
	for _, class := range classes {
		o, ok := e.admin.FormfieldOverrides[class]
		def := defaultWidget(class)
		if !ok && def == nil {
			continue
		}
		if o.Widget == nil {
			o.Widget = def
		}
		return class, o
	}
	return 0, FormfieldOverride{}
}

// radioField gives f, the form field of mf, the radio buttons of style,
// Django's formfield_for_choice_field and formfield_for_foreignkey for a
// field of RadioFields. Django's AdminRadioSelect renders as a RadioSelect.
// Only a field that can be blank has the empty choice. Its label is "None",
// or emptyLabel for a foreign key with one. A field that is neither a
// foreign key nor a field with choices keeps f.
func radioField(mf *orm.Field, f forms.Field, style RadioStyle, emptyLabel *string) forms.Field {
	switch field := f.(type) {
	case *forms.TypedChoiceField:
		field.Choices = radioChoices(mf)
	case *forms.ModelChoiceField:
		field.EmptyLabel = nil
		if mf.Blank {
			field.EmptyLabel = cmp.Or(emptyLabel, new("None"))
		}
	default:
		return f
	}
	f.Base().Widget = forms.RadioSelect{Attrs: forms.Attrs{"class": radioClass(style)}}
	return f
}

// radioChoices returns the choices of mf as radio buttons, Django's
// get_choices(include_blank=db_field.blank, blank_choice=[("", "None")]): the
// empty choice "None" first for a field that can be blank and has no empty
// choice of its own, then the choices with their option groups.
func radioChoices(mf *orm.Field) []forms.Choice {
	var out []forms.Choice
	if mf.Blank && len(mf.GetChoices(true)) > len(mf.GetChoices(false)) {
		out = append(out, forms.Choice{Value: "", Label: "None"})
	}
	for _, c := range mf.GetChoices(false) {
		out = append(out, formChoice(c))
	}
	return out
}

// formChoice converts a choice of a model field to a form choice, with the
// options of its group.
func formChoice(c orm.Choice) forms.Choice {
	out := forms.Choice{Value: c.Value, Label: c.Label}
	for _, sub := range c.Group {
		out.Group = append(out.Group, formChoice(sub))
	}
	return out
}

// radioClass returns the class of the radio buttons of style, Django's
// get_ul_class.
func radioClass(style RadioStyle) string {
	if style == Vertical {
		return "radiolist"
	}
	return "radiolist inline"
}

// splitDateTimeField returns the admin's field for a date and time model
// field, which Django's defaults give the form class SplitDateTimeField: a
// SplitDateTimeField with the options of the model form's field f and the
// widget w.
func splitDateTimeField(f forms.Field, w forms.Widget) forms.Field {
	b := f.Base()
	split := forms.NewSplitDateTimeField(forms.Required(b.Required), forms.Initial(b.Initial),
		forms.HelpText(b.HelpText), forms.Validators(b.Validators...), forms.UseWidget(w))
	split.Label, split.LabelSuffix = b.Label, b.LabelSuffix
	return split
}

// kindClasses maps each kind of a model field that is not a relation to the
// Django class of the kind and the classes it derives from, most specific
// first, without Field.
var kindClasses = map[orm.Kind][]FieldClass{
	orm.KindBool:             {BooleanField},
	orm.KindChar:             {CharField},
	orm.KindSlug:             {SlugField, CharField},
	orm.KindEmail:            {EmailField, CharField},
	orm.KindURL:              {URLField, CharField},
	orm.KindText:             {TextField},
	orm.KindDate:             {DateField},
	orm.KindDateTime:         {DateTimeField, DateField},
	orm.KindTime:             {TimeField},
	orm.KindDuration:         {DurationField},
	orm.KindDecimal:          {DecimalField},
	orm.KindFloat:            {FloatField},
	orm.KindInt:              {IntegerField},
	orm.KindSmallInt:         {SmallIntegerField, IntegerField},
	orm.KindBigInt:           {BigIntegerField, IntegerField},
	orm.KindPositiveInt:      {PositiveIntegerField, IntegerField},
	orm.KindPositiveSmallInt: {PositiveSmallIntegerField, SmallIntegerField, IntegerField},
	orm.KindPositiveBigInt:   {PositiveBigIntegerField, BigIntegerField, IntegerField},
	orm.KindUUID:             {UUIDField},
	orm.KindJSON:             {JSONField},
	orm.KindBinary:           {BinaryField},
	orm.KindGenericIPAddress: {GenericIPAddressField},
	orm.KindFile:             {FileField},
	orm.KindImage:            {ImageField, FileField},
	orm.KindFilePath:         {FilePathField},
}

// fieldClasses returns the classes of mf, most specific first, as the mro of
// its Django class: ForeignKey, OneToOneField or ManyToManyField for a
// relation, else the classes of its kind and Field.
func fieldClasses(mf *orm.Field) []FieldClass {
	if mf.Rel != nil {
		switch mf.Rel.Kind {
		case orm.RelO2O:
			return []FieldClass{OneToOneField}
		case orm.RelM2M:
			return []FieldClass{ManyToManyField}
		}
		return []FieldClass{ForeignKey}
	}
	return append(slices.Clone(kindClasses[mf.Kind]), Field)
}

// defaultWidget returns the admin's widget for the model fields of class,
// Django's FORMFIELD_FOR_DBFIELD_DEFAULTS, or nil for a class without one.
func defaultWidget(class FieldClass) forms.Widget {
	switch class {
	case DateTimeField:
		return NewAdminSplitDateTime(nil)
	case DateField:
		return NewAdminDateWidget(nil)
	case TimeField:
		return NewAdminTimeWidget(nil)
	case TextField:
		return NewAdminTextareaWidget(nil)
	case URLField:
		return NewAdminURLFieldWidget(nil)
	case IntegerField:
		return NewAdminIntegerFieldWidget(nil)
	case BigIntegerField:
		return NewAdminBigIntegerFieldWidget(nil)
	case CharField:
		return NewAdminTextInputWidget(nil)
	case EmailField:
		return NewAdminEmailInputWidget(nil)
	case UUIDField:
		return NewAdminUUIDInputWidget(nil)
	case FileField:
		return NewAdminFileWidget(nil)
	}
	return nil
}

// classAttrs returns attrs over the given class, the attributes of the admin's
// input widgets.
func classAttrs(class string, attrs forms.Attrs) forms.Attrs {
	return mergeWidgetAttrs(forms.Attrs{"class": class}, attrs)
}

// NewAdminTextInputWidget returns the widget of a character field in the
// admin, Django's AdminTextInputWidget: a text input of class vTextField,
// with attrs over that class.
func NewAdminTextInputWidget(attrs forms.Attrs) forms.TextInput {
	return forms.TextInput{Attrs: classAttrs("vTextField", attrs)}
}

// NewAdminTextareaWidget returns the widget of a text field in the admin,
// Django's AdminTextareaWidget: a textarea of class vLargeTextField.
func NewAdminTextareaWidget(attrs forms.Attrs) forms.Textarea {
	return forms.Textarea{Attrs: classAttrs("vLargeTextField", attrs)}
}

// NewAdminEmailInputWidget returns the widget of an email field in the admin,
// Django's AdminEmailInputWidget: an email input of class vTextField.
func NewAdminEmailInputWidget(attrs forms.Attrs) forms.EmailInput {
	return forms.EmailInput{Attrs: classAttrs("vTextField", attrs)}
}

// NewAdminIntegerFieldWidget returns the widget of an integer field in the
// admin, Django's AdminIntegerFieldWidget: a number input of class
// vIntegerField.
func NewAdminIntegerFieldWidget(attrs forms.Attrs) forms.NumberInput {
	return forms.NumberInput{Attrs: classAttrs("vIntegerField", attrs)}
}

// NewAdminBigIntegerFieldWidget returns the widget of a big integer field in
// the admin, Django's AdminBigIntegerFieldWidget: a number input of class
// vBigIntegerField.
func NewAdminBigIntegerFieldWidget(attrs forms.Attrs) forms.NumberInput {
	return forms.NumberInput{Attrs: classAttrs("vBigIntegerField", attrs)}
}

// NewAdminUUIDInputWidget returns the widget of a UUID field in the admin,
// Django's AdminUUIDInputWidget: a text input of class vUUIDField.
func NewAdminUUIDInputWidget(attrs forms.Attrs) forms.TextInput {
	return forms.TextInput{Attrs: classAttrs("vUUIDField", attrs)}
}

// timezoneWarningID returns the id of the warning that Django's
// DateTimeShortcuts.js shows below a date or time input when the browser's
// time zone differs from the server's.
func timezoneWarningID(name string) string {
	return "id_" + name + "_timezone_warning_helptext"
}

// dateTimeMedia returns the scripts of the calendar and the clock, the media
// of Django's BaseAdminDateWidget and BaseAdminTimeWidget.
func dateTimeMedia() forms.Media {
	return adminJS("calendar.js", "admin/DateTimeShortcuts.js")
}

// AdminDateWidget is the widget of a date field in the admin, Django's
// admin.widgets.AdminDateWidget: a text input of class vDateField, to which
// DateTimeShortcuts.js adds a calendar and a "Today" link.
//
//nolint:revive // AdminDateWidget is the intended public name, matching Django.
type AdminDateWidget struct {
	forms.DateInput
}

// NewAdminDateWidget returns the date widget with attrs over its class
// vDateField and size 10.
func NewAdminDateWidget(attrs forms.Attrs) AdminDateWidget {
	return AdminDateWidget{forms.DateInput{Attrs: mergeWidgetAttrs(forms.Attrs{"class": "vDateField", "size": "10"}, attrs)}}
}

// Render implements forms.Widget: the input in a <p class="date">, described
// by the time zone warning.
func (w AdminDateWidget) Render(name string, value any, attrs forms.Attrs) string {
	attrs = mergeWidgetAttrs(attrs, forms.Attrs{"aria-describedby": timezoneWarningID(name)})
	return "<p class=\"date\">\n  " + w.DateInput.Render(name, value, attrs) + "\n</p>"
}

// Media returns the scripts of the calendar.
func (AdminDateWidget) Media() forms.Media { return dateTimeMedia() }

// AdminTimeWidget is the widget of a time field in the admin, Django's
// admin.widgets.AdminTimeWidget: a text input of class vTimeField, to which
// DateTimeShortcuts.js adds a clock and a "Now" link.
//
//nolint:revive // AdminTimeWidget is the intended public name, matching Django.
type AdminTimeWidget struct {
	forms.TimeInput
}

// NewAdminTimeWidget returns the time widget with attrs over its class
// vTimeField and size 8.
func NewAdminTimeWidget(attrs forms.Attrs) AdminTimeWidget {
	return AdminTimeWidget{forms.TimeInput{Attrs: mergeWidgetAttrs(forms.Attrs{"class": "vTimeField", "size": "8"}, attrs)}}
}

// Render implements forms.Widget: the input in a <p class="time">, described
// by the time zone warning.
func (w AdminTimeWidget) Render(name string, value any, attrs forms.Attrs) string {
	attrs = mergeWidgetAttrs(attrs, forms.Attrs{"aria-describedby": timezoneWarningID(name)})
	return "<p class=\"time\">\n  " + w.TimeInput.Render(name, value, attrs) + "\n</p>"
}

// Media returns the scripts of the clock.
func (AdminTimeWidget) Media() forms.Media { return dateTimeMedia() }

// AdminSplitDateTime is the widget of a date and time field in the admin,
// Django's admin.widgets.AdminSplitDateTime: a date input of class vDateField
// and a time input of class vTimeField, each with a label, to which
// DateTimeShortcuts.js adds a calendar and a clock. Its inputs are named
// <name>_0 and <name>_1, as those of forms.SplitDateTimeWidget.
//
//nolint:revive // AdminSplitDateTime is the intended public name, matching Django.
type AdminSplitDateTime struct {
	// Attrs are the HTML attributes of both inputs, over their class and
	// size.
	Attrs forms.Attrs
}

// NewAdminSplitDateTime returns the split date and time widget with attrs on
// both inputs.
func NewAdminSplitDateTime(attrs forms.Attrs) AdminSplitDateTime {
	return AdminSplitDateTime{Attrs: attrs}
}

// multi returns the date and the time input as a MultiWidget.
func (w AdminSplitDateTime) multi() forms.MultiWidget {
	return forms.MultiWidget{
		Widgets: []forms.Widget{
			forms.DateInput{Attrs: forms.Attrs{"class": "vDateField", "size": "10"}},
			forms.TimeInput{Attrs: forms.Attrs{"class": "vTimeField", "size": "8"}},
		},
		Attrs:      w.Attrs,
		Decompress: forms.SplitDateTimeWidget{}.SubValues,
	}
}

// Render implements forms.Widget, Django's admin/widgets/split_datetime.html.
func (w AdminSplitDateTime) Render(name string, value any, attrs forms.Attrs) string {
	return w.RenderRequired(name, value, attrs, nil)
}

// RenderRequired implements forms.MultiValueWidget: the labeled inputs in a
// <p class="datetime">, both described by the time zone warning.
func (w AdminSplitDateTime) RenderRequired(name string, value any, attrs forms.Attrs, required []bool) string {
	attrs = mergeWidgetAttrs(attrs, forms.Attrs{"aria-describedby": timezoneWarningID(name)})
	subs := w.multi().RenderSubwidgets(name, value, attrs, required)
	id, _ := mergeWidgetAttrs(w.Attrs, attrs)["id"].(string)
	label := func(i int, text string) string {
		if id == "" {
			return "<label>" + text + "</label>"
		}
		return fmt.Sprintf(`<label for="%s_%d">%s</label>`, forms.Escape(id), i, text)
	}
	return "<p class=\"datetime\">\n  " + label(0, "Date:") + " " + subs[0] + "<br>\n  " +
		label(1, "Time:") + " " + subs[1] + "\n</p>"
}

// Subwidgets implements forms.MultiValueWidget.
func (w AdminSplitDateTime) Subwidgets() []forms.Widget { return w.multi().Widgets }

// SubValues implements forms.MultiValueWidget.
func (w AdminSplitDateTime) SubValues(value any) []any { return w.multi().SubValues(value) }

// Attributes implements forms.Widget.
func (w AdminSplitDateTime) Attributes() forms.Attrs { return w.Attrs }

// ValueFromData returns the date and the time, a []any.
func (w AdminSplitDateTime) ValueFromData(data url.Values, name string) any {
	return w.multi().ValueFromData(data, name)
}

// ValueOmittedFromData reports whether the data holds neither a date nor a
// time.
func (w AdminSplitDateTime) ValueOmittedFromData(data url.Values, name string) bool {
	return w.multi().ValueOmittedFromData(data, name)
}

// IDForLabel returns id unchanged, as Django's AdminSplitDateTime does.
func (AdminSplitDateTime) IDForLabel(id string) string { return id }

// UseRequiredAttribute reports true: the inputs can be filled in.
func (AdminSplitDateTime) UseRequiredAttribute(any) bool { return true }

// IsHidden reports false.
func (AdminSplitDateTime) IsHidden() bool { return false }

// UseFieldset reports true: the inputs belong in a <fieldset>.
func (AdminSplitDateTime) UseFieldset() bool { return true }

// SupportsMicroseconds reports false: the time input shows whole seconds.
func (AdminSplitDateTime) SupportsMicroseconds() bool { return false }

// Media returns the scripts of the calendar and the clock.
func (AdminSplitDateTime) Media() forms.Media { return dateTimeMedia() }

// AdminURLFieldWidget is the widget of a URL field in the admin, Django's
// admin.widgets.AdminURLFieldWidget: a URL input of class vURLField that
// shows a valid current URL as a link above it.
//
//nolint:revive // AdminURLFieldWidget is the intended public name, matching Django.
type AdminURLFieldWidget struct {
	forms.URLInput
}

// NewAdminURLFieldWidget returns the URL widget with attrs over its class
// vURLField.
func NewAdminURLFieldWidget(attrs forms.Attrs) AdminURLFieldWidget {
	return AdminURLFieldWidget{forms.URLInput{Attrs: classAttrs("vURLField", attrs)}}
}

// Render implements forms.Widget, Django's admin/widgets/url.html: a value
// that is a valid URL comes first as a "Currently:" link, and the input
// follows as "Change:".
func (w AdminURLFieldWidget) Render(name string, value any, attrs forms.Attrs) string {
	input := w.URLInput.Render(name, value, attrs)
	text := keyText(value)
	if forms.ValidateURL(text) != nil {
		return input
	}
	return `<p class="url">Currently: <a href="` + forms.Escape(iri.SmartURLQuote(text)) + `">` +
		forms.Escape(text) + "</a><br>Change: " + input + "</p>"
}

// AdminFileWidget is the widget of a file field in the admin, Django's
// admin.widgets.AdminFileWidget: a ClearableFileInput whose initial file,
// clear checkbox and input stand in a <p class="file-upload">.
//
//nolint:revive // AdminFileWidget is the intended public name, matching Django.
type AdminFileWidget struct {
	forms.ClearableFileInput
}

// NewAdminFileWidget returns the file widget with attrs.
func NewAdminFileWidget(attrs forms.Attrs) AdminFileWidget {
	return AdminFileWidget{forms.ClearableFileInput{FileInput: forms.FileInput{Attrs: attrs}}}
}

// Render implements forms.Widget, Django's
// admin/widgets/clearable_file_input.html: without an initial file the
// input alone.
func (w AdminFileWidget) Render(name string, value any, attrs forms.Attrs) string {
	c := w.Context(name, value, attrs)
	if !c.IsInitial {
		return c.Input
	}
	var b strings.Builder
	b.WriteString(`<p class="file-upload">Currently: <a href="` + forms.Escape(c.URL) + `">` +
		forms.Escape(c.Value) + "</a>")
	if !c.Required {
		b.WriteString("\n<span class=\"clearable-file-input\">\n" + c.Checkbox() + "</span>")
	}
	b.WriteString("<br>\nChange:\n" + c.Input + "</p>")
	return b.String()
}

// WithFieldState implements forms.FieldStateWidget, as the embedded
// ClearableFileInput does, and keeps the AdminFileWidget.
func (w AdminFileWidget) WithFieldState(required bool, data url.Values, name string) forms.Widget {
	if inner, ok := w.ClearableFileInput.WithFieldState(required, data, name).(forms.ClearableFileInput); ok {
		w.ClearableFileInput = inner
	}
	return w
}

// UseFieldset reports true, as Django's widget does.
func (AdminFileWidget) UseFieldset() bool { return true }

// isASCIILetter reports whether c is an ASCII letter.
func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// pyQuote percent-encodes the UTF-8 bytes of s as Python's
// urllib.parse.quote does: letters, digits, "_.-~" and the characters of safe
// stay as they are.
func pyQuote(s, safe string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c < 0x80 && (isASCIILetter(c) || (c >= '0' && c <= '9') ||
			strings.IndexByte("_.-~", c) >= 0 || strings.IndexByte(safe, c) >= 0) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
