package admin

import (
	"fmt"
	"reflect"
	"time"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// DisplayForField returns the changelist HTML of value in the field name of
// m, Django's display_for_field, for external tests.
func DisplayForField(m *orm.Model, name string, value any, emptyValue string) string {
	f, ok := m.FieldByName(name)
	if !ok {
		panic("admin: no field " + name)
	}
	obj := reflect.New(m.GoType())
	fv := obj.Elem().FieldByIndex(f.Index)
	if value != nil {
		v := reflect.ValueOf(value)
		switch {
		case v.Type().AssignableTo(fv.Type()):
			fv.Set(v)
		case fv.Kind() == reflect.Pointer && v.Type().AssignableTo(fv.Type().Elem()):
			p := reflect.New(fv.Type().Elem())
			p.Elem().Set(v)
			fv.Set(p)
		default:
			fv.Set(v.Convert(fv.Type()))
		}
	}
	out, _ := formatFieldHTML(m, obj.Interface(), f, fv, emptyValue, false, time.UTC)
	return out
}

// DisplayForValue returns the changelist HTML of value, Django's
// display_for_value, for external tests.
func DisplayForValue(value any, emptyValue string, boolean bool) string {
	return formatDisplayValueHTML(value, emptyValue, boolean)
}

// testEntry returns the entry of the model app.slug of site.
func testEntry(site *AdminSite, app, slug string) *entry {
	e, ok := site.byKey[entryKey{app: app, slug: slug}]
	if !ok {
		panic(fmt.Sprintf("admin: %s.%s is not registered", app, slug))
	}
	return e
}

// ColumnLabel returns the changelist header of the column name of the model
// app.slug, Django's label_for_field, for external tests.
func ColumnLabel(site *AdminSite, app, slug, name string) (string, bool) {
	col, ok := resolveDisplayColumn(testEntry(site, app, slug), name)
	return col.label, ok
}

// ColumnCell returns the changelist HTML of the column name for obj, Django's
// lookup_field and display_for_field, for external tests.
func ColumnCell(site *AdminSite, app, slug, name string, obj any) (string, error) {
	e := testEntry(site, app, slug)
	col, ok := resolveDisplayColumn(e, name)
	if !ok {
		return "", fmt.Errorf("admin: no column %s", name)
	}
	out, _, err := renderColumnCell(col, obj, e.model, e.emptyValue(site), false, time.UTC)
	return out, err
}

// ReadonlyHelpText returns the help text of the read-only field name of the
// model app.slug, Django's help_text_for_field, for external tests.
func ReadonlyHelpText(site *AdminSite, app, slug, name string) string {
	e := testEntry(site, app, slug)
	_, help := readonlyLabel(e, nil, nil, readonlyModelField(e.model, name), name)
	return help
}

// ReadonlyLabel returns the label and the help text of the read-only field
// name with the form form, Django's label_for_field with its form argument,
// for external tests.
func ReadonlyLabel(site *AdminSite, app, slug, name string, form *forms.Form) (label, help string) {
	e := testEntry(site, app, slug)
	return readonlyLabel(e, form, nil, readonlyModelField(e.model, name), name)
}

// FlattenFields returns the names of a layout, Django's flatten, for
// external tests.
func FlattenFields(layout []any) []string { return flattenFields(layout) }

// FlattenFieldsets returns the names of the fieldsets, Django's
// flatten_fieldsets, for external tests.
func FlattenFieldsets(sets []Fieldset) []string { return flattenFieldsets(sets) }

// AdminFieldLabelTag returns the label tag of the field name of form as the
// admin renders it, Django's AdminField.label_tag, for external tests.
func AdminFieldLabelTag(form *forms.Form, name string, first bool) string {
	return fmt.Sprint(adminFieldContext(form.Field(name), first)["label_tag"])
}
