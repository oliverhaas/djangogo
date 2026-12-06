package templates

import (
	"fmt"
	"html/template"
	"io"
	"reflect"
	"strings"

	"github.com/flosch/pongo2/v6"
)

// htmlEscaper escapes the five characters Django's escape() does, with the
// same entities (the apostrophe as &#x27;, where pongo2 writes &#39;).
var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#x27;",
)

// escapeHTML escapes s for HTML text and attribute values like Django.
func escapeHTML(s string) string { return htmlEscaper.Replace(s) }

// HTMLer is implemented by a value that renders itself as HTML, the
// counterpart of Django's __html__ protocol (a form, a bound field or an
// error list, for example). A template prints what HTML returns without
// escaping it, and filters treat it as safe. The text of any other value is
// escaped, also when it comes from a String method. A html/template.HTML
// value counts as safe too.
type HTMLer interface {
	HTML() string
}

// safeHTML returns the HTML of v when v renders itself as HTML.
func safeHTML(v *pongo2.Value) (string, bool) {
	if v == nil {
		return "", false
	}
	switch h := v.Interface().(type) {
	case HTMLer:
		return h.HTML(), true
	case template.HTML:
		return string(h), true
	}
	return "", false
}

// text returns the text of a template value for a filter that works on
// strings, Python's str(). A model instance gives its label unescaped, where
// String would give the escaped form meant for direct output, and a list or
// a map gives its Python repr.
func text(v *pongo2.Value) string {
	if mv, ok := v.Interface().(modelView); ok {
		return mv.label()
	}
	if h, ok := safeHTML(v); ok {
		return h
	}
	if isContainer(v.Interface()) {
		return pyRepr(v)
	}
	return v.String()
}

// isContainer reports whether v is a list or a map, which Python prints as
// its repr. A model instance and a value with a String method, such as a
// uuid.UUID, are not.
func isContainer(v any) bool {
	switch v.(type) {
	case modelView, fmt.Stringer:
		return false
	}
	switch reflect.ValueOf(v).Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return true
	}
	return false
}

// isSafe reports whether v is HTML that needs no escaping: marked by the
// safe filter, by MarkSafe or by a filter of this package that builds HTML,
// or a value that renders itself as HTML (see HTMLer).
//
// pongo2 keeps the mark in an unexported field and has no accessor for it, so
// it is read through reflection. Should the field be renamed, every value
// counts as not safe and is escaped, which TestIsSafe reports.
func isSafe(v *pongo2.Value) bool {
	if v == nil {
		return false
	}
	if _, ok := safeHTML(v); ok {
		return true
	}
	mark := reflect.ValueOf(v).Elem().FieldByName("safe")
	return mark.IsValid() && mark.Kind() == reflect.Bool && mark.Bool()
}

// conditionalEscape returns the text of v escaped for HTML, or as it is when
// v is marked safe, Django's conditional_escape.
func conditionalEscape(v *pongo2.Value) string {
	if isSafe(v) {
		return text(v)
	}
	return escapeHTML(text(v))
}

// filterEscape implements Django's escape filter. pongo2 also runs it on
// every string printed under autoescape, so this is where the entities of
// the whole engine are decided. The result is marked safe, so that
// {{ value|escape }} is escaped once and not again by autoescape. Input that
// is already marked safe is left alone.
func filterEscape(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	return pongo2.AsSafeValue(conditionalEscape(in)), nil
}

// filterForceEscape implements Django's force_escape: it escapes its input
// even when that is marked safe.
func filterForceEscape(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	return pongo2.AsSafeValue(escapeHTML(text(in))), nil
}

// filterSafe implements Django's safe filter. pongo2's own filter only notes
// that it was applied, which is enough to print the value unescaped; this one
// also marks a string, so that a filter or tag that receives the value next
// ({{ text|safe|linebreaks }}) leaves it unescaped too.
func filterSafe(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	if _, isModel := in.Interface().(modelView); isModel || in.IsString() {
		return pongo2.AsSafeValue(text(in)), nil
	}
	return in, nil
}

// MarkSafe marks s as HTML that is safe to output as is, Django's mark_safe.
// A view passes markup it built itself (a rendered form, say) into a context
// this way, and the template prints it without the safe filter. Never mark a
// string safe that contains unescaped user input.
func MarkSafe(s string) any { return pongo2.AsSafeValue(s) }

// FormatHTML formats args like fmt.Sprintf and returns the result as safe
// HTML, Django's format_html. Each argument is escaped unless it is safe
// already: a template.HTML, an HTMLer or a value of MarkSafe. Use it for a
// small piece of markup, such as a column of an admin list.
//
// FormatHTML panics without args, as format_html raises TypeError: a value
// built into the format string is not escaped. Convert a constant string to
// template.HTML instead.
func FormatHTML(format string, args ...any) template.HTML {
	if len(args) == 0 {
		panic("templates: FormatHTML needs args; convert a constant string to template.HTML")
	}
	escaped := make([]any, len(args))
	for i, a := range args {
		escaped[i] = htmlArg{a}
	}
	return template.HTML(fmt.Sprintf(format, escaped...)) //nolint:gosec // the args are escaped
}

// FormatHTMLJoin formats each list of args with FormatHTML and joins the
// results with sep, Django's format_html_join. sep is escaped unless it is
// safe, as an argument is.
func FormatHTMLJoin(sep any, format string, args [][]any) template.HTML {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = string(FormatHTML(format, a...))
	}
	return template.HTML(strings.Join(parts, fmt.Sprint(htmlArg{sep}))) //nolint:gosec // sep is escaped
}

// htmlArg is an argument of FormatHTML. It formats its value with the verb
// and the flags of its directive and escapes the result, unless the value is
// safe HTML.
type htmlArg struct{ v any }

// Format implements fmt.Formatter.
func (a htmlArg) Format(f fmt.State, verb rune) {
	v, safe := a.v, false
	switch x := v.(type) {
	case *pongo2.Value:
		if safe = isSafe(x); safe {
			v = text(x)
		} else {
			v = x.Interface()
		}
	case HTMLer:
		v, safe = x.HTML(), true
	case template.HTML:
		v, safe = string(x), true
	}
	s := fmt.Sprintf(fmt.FormatString(f, verb), v)
	if !safe {
		s = escapeHTML(s)
	}
	_, _ = io.WriteString(f, s)
}
