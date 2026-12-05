package forms

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// BoundField is a field together with the form it belongs to and that form's
// data, the counterpart of Django's BoundField. It renders the widget, the
// label and the errors of the field.
type BoundField struct {
	// Name is the name of the field in the form.
	Name string

	form  *Form
	field Field

	initial    any
	hasInitial bool
}

// Field returns the field definition.
func (bf *BoundField) Field() Field { return bf.field }

// Form returns the form the field belongs to.
func (bf *BoundField) Form() *Form { return bf.form }

// HTMLName returns the name attribute of the widget: the field name with the
// form's prefix.
func (bf *BoundField) HTMLName() string { return bf.form.AddPrefix(bf.Name) }

// HTMLInitialName returns the name attribute of the hidden input with the
// initial value: "initial-" and the HTML name.
func (bf *BoundField) HTMLInitialName() string { return "initial-" + bf.HTMLName() }

// AutoID returns the HTML id of the field according to the form's AutoID
// pattern, "" when ids are switched off.
func (bf *BoundField) AutoID() string {
	pattern := bf.form.AutoID
	if pattern == "" {
		return ""
	}
	return strings.ReplaceAll(pattern, "%s", bf.HTMLName())
}

// htmlInitialID returns the id of the hidden input with the initial value:
// "initial-" and the automatic id with the form's prefix added again, as
// Django's html_initial_id.
func (bf *BoundField) htmlInitialID() string { return "initial-" + bf.form.AddPrefix(bf.AutoID()) }

// widgetID returns the id the widget is rendered with: its own id attribute or
// the automatic one.
func (bf *BoundField) widgetID() string {
	if id, ok := bf.field.Base().Widget.Attributes()["id"]; ok && id != nil {
		if s := pyString(id); s != "" {
			return s
		}
	}
	return bf.AutoID()
}

// IDForLabel returns the id a <label for> of the field points at.
func (bf *BoundField) IDForLabel() string {
	return bf.field.Base().Widget.IDForLabel(bf.widgetID())
}

// Label returns the label of the field: the configured one, or one derived
// from the name.
func (bf *BoundField) Label() string {
	if label := bf.field.Base().Label; label != nil {
		return *label
	}
	return prettyName(bf.Name)
}

// HelpText returns the help text of the field.
func (bf *BoundField) HelpText() string { return bf.field.Base().HelpText }

// IsHidden reports whether the widget of the field is hidden.
func (bf *BoundField) IsHidden() bool { return bf.field.Base().Widget.IsHidden() }

// UseFieldset reports whether the widget is a group of inputs.
func (bf *BoundField) UseFieldset() bool { return bf.field.Base().Widget.UseFieldset() }

// Errors returns the errors of the field.
func (bf *BoundField) Errors() ErrorList {
	if l, ok := bf.form.Errors().lists[bf.Name]; ok {
		return *l
	}
	return *newErrorList("", bf.AutoID())
}

// Data returns the value the widget extracted from the submitted data, nil
// for an unbound form.
func (bf *BoundField) Data() any {
	if !bf.form.bound {
		return nil
	}
	w := bf.withFieldState(bf.field.Base().Widget)
	return widgetValue(w, bf.form.data, bf.form.files, bf.HTMLName())
}

// withFieldState returns w with the state of the field when w depends on it,
// see FieldStateWidget.
func (bf *BoundField) withFieldState(w Widget) Widget {
	sw, ok := w.(FieldStateWidget)
	if !ok {
		return w
	}
	var data url.Values
	if bf.form.bound {
		data = bf.form.data
	}
	return sw.WithFieldState(bf.field.Base().Required, data, bf.HTMLName())
}

// Initial returns the initial value of the field: the form's entry or the
// field's own. A func() any is called once; the result is kept, as Django's
// cached BoundField.initial.
func (bf *BoundField) Initial() any {
	if bf.hasInitial {
		return bf.initial
	}
	value, ok := bf.form.Initial[bf.Name]
	if !ok {
		value = bf.field.Base().Initial
	}
	if fn, ok := value.(func() any); ok {
		value = fn()
	}
	// A date or time widget shows whole seconds, so a fraction would make an
	// unchanged value look changed.
	if t, ok := value.(time.Time); ok && !supportsMicroseconds(bf.field.Base().Widget) {
		value = t.Truncate(time.Second)
	}
	bf.initial, bf.hasInitial = value, true
	return value
}

// Value returns the value the widget displays: the submitted data of a bound
// form, the initial value otherwise.
func (bf *BoundField) Value() any {
	data := bf.Initial()
	if bf.form.bound {
		data = bf.field.BoundData(bf.Data(), data)
	}
	return bf.field.PrepareValue(data)
}

// AriaDescribedBy returns the ids of the help text and the error list, for
// the aria-describedby attribute of the widget.
func (bf *BoundField) AriaDescribedBy() string {
	if v, ok := bf.field.Base().Widget.Attributes()["aria-describedby"]; ok && v != nil && v != "" {
		return ""
	}
	id := bf.AutoID()
	if id == "" || bf.IsHidden() {
		return ""
	}
	var ids []string
	if bf.HelpText() != "" {
		ids = append(ids, id+"_helptext")
	}
	if bf.Errors().Len() > 0 {
		ids = append(ids, id+"_error")
	}
	return strings.Join(ids, " ")
}

// widget returns the field's widget, supplied with the field's choices.
func (bf *BoundField) widget(w Widget) Widget {
	if w == nil {
		w = bf.field.Base().Widget
	}
	w = bf.withFieldState(w)
	if cf, ok := bf.field.(choiceField); ok {
		if cw, ok := w.(ChoiceWidget); ok {
			choices, err := cf.widgetChoices(bf.form.Context())
			if err != nil {
				bf.form.fail(fmt.Errorf("forms: field %q: %w", bf.Name, err))
			}
			return cw.WithChoices(choices)
		}
	}
	return w
}

// AsWidget renders the field with the given widget, or with its own when w is
// nil. attrs are added to the widget's attributes.
func (bf *BoundField) AsWidget(w Widget, attrs Attrs) string { return bf.asWidget(w, attrs, false) }

// asWidget is AsWidget. With onlyInitial it renders the hidden input with the
// initial value: its name and id have the prefix "initial-", and it keeps
// the submitted value of that input.
func (bf *BoundField) asWidget(w Widget, attrs Attrs, onlyInitial bool) string {
	w, built, subRequired := bf.widgetAttrs(w, attrs, onlyInitial)
	name := bf.HTMLName()
	if onlyInitial {
		name = bf.HTMLInitialName()
	}
	var value any
	if _, sent := bf.form.data[name]; onlyInitial && bf.form.bound && sent {
		value = widgetValue(hiddenWidget(bf.field), bf.form.data, bf.form.files, name)
	} else {
		value = bf.Value()
	}
	if rc, ok := w.(renderChecker); ok {
		if err := rc.renderError(value); err != nil {
			bf.form.fail(fmt.Errorf("forms: field %q: %w", bf.Name, err))
		}
	}
	if subRequired != nil {
		return w.(MultiValueWidget).RenderRequired(name, value, built, subRequired)
	}
	return w.Render(name, value, built)
}

// widgetAttrs returns the widget AsWidget renders, with its choices, and the
// attributes the field adds to those of the widget, Django's
// build_widget_attrs. subRequired is not nil for a MultiValueField whose
// subwidgets get the required attribute one by one, see subwidgetsRequired.
// With onlyInitial the id is the one of the hidden input with the initial
// value.
func (bf *BoundField) widgetAttrs(w Widget, attrs Attrs, onlyInitial bool) (_ Widget, built Attrs, subRequired []bool) {
	w = bf.widget(w)
	base := bf.field.Base()
	built = mergeAttrs(bf.field.WidgetAttrs(w), attrs)
	if w.UseRequiredAttribute(bf.Initial()) && base.Required && bf.form.UseRequiredAttribute {
		if subRequired = bf.subwidgetsRequired(w); subRequired == nil {
			built["required"] = true
		}
	}
	if base.Disabled {
		built["disabled"] = true
	}
	if !w.IsHidden() && bf.Errors().Len() > 0 {
		built["aria-invalid"] = "true"
	}
	if _, set := built["aria-describedby"]; !set && !w.UseFieldset() {
		if ids := bf.AriaDescribedBy(); ids != "" {
			built["aria-describedby"] = ids
		}
	}
	if id := bf.AutoID(); id != "" {
		if _, own := w.Attributes()["id"]; !own {
			if _, given := built["id"]; !given {
				if onlyInitial {
					id = bf.htmlInitialID()
				}
				built["id"] = id
			}
		}
	}
	return w, built, subRequired
}

// subwidgetsRequired returns whether each subwidget of w gets the required
// attribute, for a MultiValueField that does not require all its subfields:
// a subwidget does when its subfield is required. It returns nil for any
// other field or widget, which gets the required attribute as a whole.
func (bf *BoundField) subwidgetsRequired(w Widget) []bool {
	mf, ok := bf.field.(interface{ multiValue() *MultiValueField })
	if !ok || mf.multiValue().RequireAllFields {
		return nil
	}
	mw, ok := w.(MultiValueWidget)
	if !ok {
		return nil
	}
	fields := mf.multiValue().Fields
	subs := mw.Subwidgets()
	required := make([]bool, min(len(fields), len(subs)))
	for i := range required {
		required[i] = subs[i].UseRequiredAttribute(bf.Initial()) && fields[i].Base().Required
	}
	return required
}

// String renders the field with its own widget, followed by the hidden input
// with the initial value for a field with ShowHiddenInitial.
func (bf *BoundField) String() string {
	if bf.field.Base().ShowHiddenInitial {
		return bf.AsWidget(nil, nil) + bf.asWidget(hiddenWidget(bf.field), nil, true)
	}
	return bf.AsWidget(nil, nil)
}

// HTML returns the rendered markup; templates print it without escaping.
func (bf *BoundField) HTML() string { return bf.String() }

// AsText renders the field as <input type="text">.
func (bf *BoundField) AsText(attrs Attrs) string { return bf.AsWidget(TextInput{}, attrs) }

// AsTextarea renders the field as <textarea>.
func (bf *BoundField) AsTextarea(attrs Attrs) string { return bf.AsWidget(Textarea{}, attrs) }

// AsHidden renders the field as <input type="hidden">, one input per value
// for a field with several values.
func (bf *BoundField) AsHidden(attrs Attrs) string { return bf.AsWidget(hiddenWidget(bf.field), attrs) }

// hiddenWidget returns the widget that renders f as hidden inputs, Django's
// Field.hidden_widget.
func hiddenWidget(f Field) Widget {
	switch f.(type) {
	case *MultipleChoiceField, *TypedMultipleChoiceField, *ModelMultipleChoiceField:
		return MultipleHiddenInput{}
	case *SplitDateTimeField:
		return SplitHiddenDateTimeWidget{}
	}
	return HiddenInput{}
}

// hasChanged reports whether the submitted data differs from the initial
// value, Django's BoundField._has_changed. For a field with
// ShowHiddenInitial the initial value is the submitted value of the hidden
// input, and a value the field cannot convert counts as changed.
func (bf *BoundField) hasChanged() bool {
	var initial any
	if bf.field.Base().ShowHiddenInitial {
		var data url.Values
		if bf.form.bound {
			data = bf.form.data
		}
		v, err := bf.field.ToGo(widgetValue(hiddenWidget(bf.field), data, bf.form.files, bf.HTMLInitialName()))
		if err != nil {
			return true
		}
		initial = v
	} else {
		initial = bf.Initial()
	}
	return bf.field.HasChanged(initial, bf.Data())
}

// LabelTag returns the label of the field wrapped in a <label> tag that points
// at the widget, with the label suffix appended. Without an id the bare label
// text is returned.
func (bf *BoundField) LabelTag() string { return bf.LabelTagWith("", nil, nil, "label") }

// LegendTag returns the label wrapped in a <legend> tag, for a widget that is
// rendered in a <fieldset>.
func (bf *BoundField) LegendTag() string { return bf.LabelTagWith("", nil, nil, "legend") }

// LabelTagWith is LabelTag with every part overridable: contents replaces the
// label text when not empty, attrs are added to the tag, suffix replaces the
// label suffix when not nil, and tag names the element ("label" when empty).
// The contents are text and are escaped.
// The tag renders with the template TemplateNameLabel of the form.
func (bf *BoundField) LabelTagWith(contents string, attrs Attrs, suffix *string, tag string) string {
	if contents == "" {
		contents = bf.Label()
	}
	contents = escape(contents)
	labelSuffix := bf.form.LabelSuffix
	if s := bf.field.Base().LabelSuffix; s != nil {
		labelSuffix = *s
	}
	if suffix != nil {
		labelSuffix = *suffix
	}
	// A label that already ends in punctuation gets no suffix.
	if labelSuffix != "" && contents != "" && !strings.ContainsRune(":?.!", lastRune(contents)) {
		contents += escape(labelSuffix)
	}
	if tag == "" {
		tag = "label"
	}
	parts := labelParts{contents: contents, tag: tag, attrs: attrs}
	if id := bf.widgetID(); id != "" {
		parts.useTag = true
		parts.attrs = mergeAttrs(attrs)
		if forID := bf.field.Base().Widget.IDForLabel(id); forID != "" && tag != "legend" {
			parts.attrs["for"] = forID
		}
		if bf.field.Base().Required && bf.form.RequiredCSSClass != "" {
			if class, ok := parts.attrs["class"]; ok && class != nil {
				parts.attrs["class"] = pyString(class) + " " + bf.form.RequiredCSSClass
			} else {
				parts.attrs["class"] = bf.form.RequiredCSSClass
			}
		}
	}
	// The template gets Django's context of label_tag.
	out, err := render(bf.form.renderer(), orTemplate(bf.form.TemplateNameLabel, LabelTemplate), parts,
		func() map[string]any {
			return map[string]any{"field": bf, "label": parts, "attrs": parts.attrs, "use_tag": parts.useTag, "tag": tag}
		})
	if err != nil {
		bf.form.fail(err)
		return ""
	}
	return out
}

// lastRune returns the last character of s.
func lastRune(s string) rune {
	r := []rune(s)
	return r[len(r)-1]
}

// CSSClasses returns the CSS classes of the field's row: the extra ones, the
// form's error class when the field has errors, and its required class when
// the field is required.
func (bf *BoundField) CSSClasses(extra ...string) string {
	var classes []string
	seen := map[string]bool{}
	add := func(c string) {
		if c != "" && !seen[c] {
			seen[c] = true
			classes = append(classes, c)
		}
	}
	for _, e := range extra {
		for _, c := range strings.Fields(e) {
			add(c)
		}
	}
	if bf.form.ErrorCSSClass != "" && bf.Errors().Len() > 0 {
		add(bf.form.ErrorCSSClass)
	}
	if bf.form.RequiredCSSClass != "" && bf.field.Base().Required {
		add(bf.form.RequiredCSSClass)
	}
	return strings.Join(classes, " ")
}
