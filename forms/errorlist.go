package forms

import (
	"encoding/json"
	"strings"
)

// ErrorList is the list of errors of one field or of the form, the counterpart
// of Django's ErrorList. The zero value is an empty list.
type ErrorList struct {
	data       []*ValidationError
	errorClass string
	fieldID    string
	// renderer is the ErrorRenderer of the form the list belongs to.
	renderer ErrorRenderer
	// owner is the form or formset the list belongs to, nil for a list of
	// its own.
	owner renderOwner
}

// ErrorRenderer renders an error list as HTML. Set as Form.ErrorRenderer or
// FormSet.ErrorRenderer, it renders every error list of the form or formset
// in place of the default <ul class="errorlist">. It is the counterpart of
// Django's error_class argument with an ErrorList subclass that overrides
// __str__ or template_name. The list it gets has no renderer, so its String
// method returns the default HTML.
type ErrorRenderer interface {
	RenderErrors(l ErrorList) string
}

// ErrorRendererFunc adapts a function to an ErrorRenderer.
type ErrorRendererFunc func(l ErrorList) string

// RenderErrors calls fn.
func (fn ErrorRendererFunc) RenderErrors(l ErrorList) string { return fn(l) }

// newErrorList returns an empty list. extraClass is appended to the CSS class
// "errorlist" (Django passes "nonfield" for form-level errors) and fieldID is
// the auto id of the field the list belongs to.
func newErrorList(extraClass, fieldID string) *ErrorList {
	l := &ErrorList{errorClass: "errorlist", fieldID: fieldID}
	if extraClass != "" {
		l.errorClass += " " + extraClass
	}
	return l
}

// NewErrorList returns a list of the given errors. Each is a message string,
// an error or a *ValidationError; a list error contributes all its errors.
func NewErrorList(errs ...any) ErrorList {
	l := newErrorList("", "")
	for _, e := range errs {
		l.data = append(l.data, toValidationError(e).ErrorList()...)
	}
	return *l
}

// Len returns the number of errors.
func (l ErrorList) Len() int { return len(l.data) }

// Messages returns the formatted messages, what iterating a Django ErrorList
// yields. It never returns nil, so it compares equal to an empty literal.
func (l ErrorList) Messages() []string {
	out := make([]string, len(l.data))
	for i, e := range l.data {
		out[i] = e.Format()
	}
	return out
}

// AsData returns the errors as ValidationError values, Django's as_data().
func (l ErrorList) AsData() []*ValidationError {
	return append([]*ValidationError(nil), l.data...)
}

// Contains reports whether msg is one of the formatted messages.
func (l ErrorList) Contains(msg string) bool {
	for _, e := range l.data {
		if e.Format() == msg {
			return true
		}
	}
	return false
}

// ErrorJSON is one entry of the JSON form of an error list.
type ErrorJSON struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

// JSONData returns the errors as message and code pairs, Django's
// get_json_data(). With escapeHTML the messages are HTML-escaped, for output
// that is inserted into a page without escaping.
func (l ErrorList) JSONData(escapeHTML bool) []ErrorJSON {
	out := make([]ErrorJSON, len(l.data))
	for i, e := range l.data {
		msg := e.Format()
		if escapeHTML {
			msg = escape(msg)
		}
		out[i] = ErrorJSON{Message: msg, Code: e.Code}
	}
	return out
}

// AsJSON returns JSONData serialized as JSON, Django's as_json(). The JSON is
// compact; Django's has a space after each separator.
func (l ErrorList) AsJSON(escapeHTML bool) string {
	return marshalJSON(l.JSONData(escapeHTML))
}

// AsText returns the errors as a plain-text list, Django's as_text().
func (l ErrorList) AsText() string {
	var b strings.Builder
	for i, e := range l.data {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("* " + e.Format())
	}
	return b.String()
}

// AsUL returns the errors as an HTML list, Django's as_ul(). An empty list
// renders as the empty string.
func (l ErrorList) AsUL() string {
	if len(l.data) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="` + escape(l.CSSClass()) + `"`)
	if l.fieldID != "" {
		b.WriteString(` id="` + escape(l.fieldID) + `_error"`)
	}
	b.WriteString(">")
	for _, e := range l.data {
		b.WriteString("<li>" + escape(e.Format()) + "</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}

// String returns the list rendered by the ErrorRenderer of its form, or
// without one the template ErrorListTemplate rendered by Renderer, as str()
// of a Django ErrorList does. The template gets the list as "errors" and its
// CSS class as "error_class"; its default layout is AsUL. An empty list
// renders as the empty string without calling a renderer.
func (l ErrorList) String() string {
	if len(l.data) == 0 {
		return ""
	}
	if l.renderer != nil {
		plain := l
		plain.renderer = nil
		return l.renderer.RenderErrors(plain)
	}
	out, err := render(l.Renderer(), ErrorListTemplate, l, func() map[string]any {
		return map[string]any{"errors": l, "error_class": l.CSSClass()}
	})
	if err != nil {
		if l.owner != nil {
			l.owner.fail(err)
		}
		return ""
	}
	return out
}

// Renderer returns the Renderer of the form or formset the list belongs to,
// or DefaultRenderer() for a list of its own, Django's renderer of an
// ErrorList.
func (l ErrorList) Renderer() Renderer {
	if l.owner != nil {
		return l.owner.renderer()
	}
	return DefaultRenderer()
}

// builtIn renders ErrorListTemplate as AsUL.
func (l ErrorList) builtIn(name string) (string, bool) {
	if name != ErrorListTemplate {
		return "", false
	}
	return l.AsUL(), true
}

// CSSClass returns the CSS class of the HTML list: "errorlist", followed by
// "nonfield" for the errors of a form as a whole and by "nonform" for those
// of a formset, Django's error_class attribute of an ErrorList.
func (l ErrorList) CSSClass() string {
	if l.errorClass == "" {
		return "errorlist"
	}
	return l.errorClass
}

// FieldID returns the auto id of the field the list belongs to, "" for the
// errors of a form or formset as a whole, Django's field_id.
func (l ErrorList) FieldID() string { return l.fieldID }

// WithErrorClass returns a copy of l whose HTML list has the CSS class
// "errorlist" followed by class, Django's ErrorList(error_class=...).
func (l ErrorList) WithErrorClass(class string) ErrorList {
	c := l
	c.data = append([]*ValidationError(nil), l.data...)
	c.errorClass = newErrorList(class, "").errorClass
	return c
}

// MarshalJSON encodes the messages, as json.dumps() of a Django ErrorList
// does.
func (l ErrorList) MarshalJSON() ([]byte, error) { return json.Marshal(l.Messages()) }

// HTML returns the rendered markup; templates print it without escaping.
func (l ErrorList) HTML() string { return l.String() }

// ErrorDict holds the errors of a form by field name, the counterpart of
// Django's ErrorDict. Form-level errors are stored under NonFieldErrors. The
// fields keep the order in which their first error was added.
type ErrorDict struct {
	order []string
	lists map[string]*ErrorList
	// renderer and owner are given to each list the dictionary creates.
	renderer ErrorRenderer
	owner    renderOwner
}

// newErrorDict returns an empty dictionary.
func newErrorDict() *ErrorDict {
	return &ErrorDict{lists: map[string]*ErrorList{}}
}

// Len returns the number of fields that have errors.
func (d *ErrorDict) Len() int {
	if d == nil {
		return 0
	}
	return len(d.order)
}

// Has reports whether field has at least one error.
func (d *ErrorDict) Has(field string) bool {
	if d == nil {
		return false
	}
	_, ok := d.lists[field]
	return ok
}

// Get returns the errors of field, an empty list when it has none.
func (d *ErrorDict) Get(field string) ErrorList {
	if d == nil {
		return ErrorList{}
	}
	if l, ok := d.lists[field]; ok {
		return *l
	}
	return ErrorList{}
}

// Fields returns the names of the fields with errors, in the order their first
// error was added.
func (d *ErrorDict) Fields() []string {
	if d == nil {
		return nil
	}
	return append([]string(nil), d.order...)
}

// Messages returns the formatted messages by field name, the value a Django
// test compares form.errors against.
func (d *ErrorDict) Messages() map[string][]string {
	out := map[string][]string{}
	if d == nil {
		return out
	}
	for _, name := range d.order {
		out[name] = d.lists[name].Messages()
	}
	return out
}

// AsData returns the errors by field name as ValidationError values, Django's
// as_data().
func (d *ErrorDict) AsData() map[string][]*ValidationError {
	out := map[string][]*ValidationError{}
	if d == nil {
		return out
	}
	for _, name := range d.order {
		out[name] = d.lists[name].AsData()
	}
	return out
}

// JSONData returns the errors by field name as message and code pairs, Django's
// get_json_data().
func (d *ErrorDict) JSONData(escapeHTML bool) map[string][]ErrorJSON {
	out := map[string][]ErrorJSON{}
	if d == nil {
		return out
	}
	for _, name := range d.order {
		out[name] = d.lists[name].JSONData(escapeHTML)
	}
	return out
}

// AsJSON returns JSONData serialized as JSON, Django's as_json(). The keys are
// in alphabetical order.
func (d *ErrorDict) AsJSON(escapeHTML bool) string {
	return marshalJSON(d.JSONData(escapeHTML))
}

// AsText returns the errors as a plain-text outline, Django's as_text().
func (d *ErrorDict) AsText() string {
	if d == nil {
		return ""
	}
	var b strings.Builder
	for i, name := range d.order {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("* " + name)
		for _, msg := range d.lists[name].Messages() {
			b.WriteString("\n  * " + msg)
		}
	}
	return b.String()
}

// AsUL returns the errors as a nested HTML list, Django's as_ul(). An empty
// dictionary renders as the empty string.
func (d *ErrorDict) AsUL() string {
	if d.Len() == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="errorlist">`)
	for _, name := range d.order {
		b.WriteString("<li>" + escape(name) + d.lists[name].String() + "</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}

// String returns the template ErrorDictTemplate rendered by the renderer of
// the form, as str() of a Django ErrorDict does. The template gets the
// dictionary as "errors" and "errorlist" as "error_class"; its default
// layout is AsUL. An empty dictionary renders as the empty string without
// calling the renderer.
func (d *ErrorDict) String() string {
	if d.Len() == 0 {
		return ""
	}
	r := DefaultRenderer()
	if d.owner != nil {
		r = d.owner.renderer()
	}
	out, err := render(r, ErrorDictTemplate, d, func() map[string]any {
		return map[string]any{"errors": d, "error_class": "errorlist"}
	})
	if err != nil {
		if d.owner != nil {
			d.owner.fail(err)
		}
		return ""
	}
	return out
}

// builtIn renders ErrorDictTemplate as AsUL.
func (d *ErrorDict) builtIn(name string) (string, bool) {
	if name != ErrorDictTemplate {
		return "", false
	}
	return d.AsUL(), true
}

// HTML returns the rendered markup; templates print it without escaping.
func (d *ErrorDict) HTML() string { return d.String() }

// MarshalJSON encodes the messages by field name, as json.dumps() of a
// Django ErrorDict does.
func (d *ErrorDict) MarshalJSON() ([]byte, error) { return json.Marshal(d.Messages()) }

// add appends errs to the list of field, creating the list with the given CSS
// class and field id when it is the first error of that field.
func (d *ErrorDict) add(field, extraClass, fieldID string, errs []*ValidationError) {
	l, ok := d.lists[field]
	if !ok {
		l = newErrorList(extraClass, fieldID)
		l.renderer = d.renderer
		l.owner = d.owner
		d.lists[field] = l
		d.order = append(d.order, field)
	}
	l.data = append(l.data, errs...)
}

// marshalJSON serializes v without escaping HTML characters, as Python's
// json.dumps does.
func marshalJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSuffix(b.String(), "\n")
}
