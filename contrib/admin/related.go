package admin

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// rawIDLabelWords is the number of words of a label a raw-id widget shows,
// the Truncator(obj).words(14) of Django's label_and_url_for_value.
const rawIDLabelWords = 14

// autocompleteFields returns the autocomplete fields for r, Django's
// get_autocomplete_fields.
func (e *entry) autocompleteFields(r *http.Request) []string {
	if e.admin.GetAutocompleteFields != nil {
		return e.admin.GetAutocompleteFields(r)
	}
	return e.admin.AutocompleteFields
}

// listFilter returns the list filters for r, Django's get_list_filter.
func (e *entry) listFilter(r *http.Request) []any {
	if e.admin.GetListFilter != nil {
		return e.admin.GetListFilter(r)
	}
	return e.admin.ListFilter
}

// searchFields returns the search fields for r, Django's get_search_fields.
func (e *entry) searchFields(r *http.Request) []string {
	if e.admin.GetSearchFields != nil {
		return e.admin.GetSearchFields(r)
	}
	return e.admin.SearchFields
}

// limitedFields returns the relation fields of e whose form field loads only
// the related rows it shows or receives: the autocomplete fields for r and
// the raw-id fields, without the fields that FormfieldOverrides gives a
// widget.
func (e *entry) limitedFields(r *http.Request) []*orm.Field {
	autocomplete := e.autocompleteFields(r)
	var out []*orm.Field
	for _, f := range slices.Concat(e.model.Relations(), e.model.ManyToMany()) {
		if _, o := e.formfieldOverride(f); o.Widget != nil {
			continue
		}
		if namesField(autocomplete, f) || namesField(e.admin.RawIDFields, f) {
			out = append(out, f)
		}
	}
	return out
}

// relationWidgets returns the widget options of Django's
// formfield_for_foreignkey and formfield_for_manytomany for the relation
// fields of e: the widget of FormfieldOverrides, else an autocomplete widget
// for an autocomplete field, else a raw-id widget for a raw-id field, else a
// FilteredSelectMultiple for a many-to-many field named in FilterHorizontal
// or FilterVertical. A many-to-many field shown as a list gets the multiple
// selection hint after its help text.
func (s *AdminSite) relationWidgets(r *http.Request, e *entry) []forms.ModelFormOption {
	autocomplete := e.autocompleteFields(r)
	var opts []forms.ModelFormOption
	for _, f := range e.model.Relations() {
		_, o := e.formfieldOverride(f)
		switch {
		case o.Widget != nil:
			opts = append(opts, forms.WithWidget(f.Attr, o.Widget))
		case namesField(autocomplete, f):
			opts = append(opts, forms.WithWidget(f.Attr, NewAutocompleteSelect(s, e.model, f, nil)))
		case namesField(e.admin.RawIDFields, f):
			opts = append(opts, forms.WithWidget(f.Attr, NewForeignKeyRawIDWidget(r.Context(), s, f)))
		}
	}
	for _, mf := range e.model.ManyToMany() {
		if mf.Rel == nil || !mf.Rel.AutoCreated {
			continue
		}
		_, o := e.formfieldOverride(mf)
		w := o.Widget
		vertical := namesField(e.admin.FilterVertical, mf)
		switch {
		case w != nil:
		case namesField(autocomplete, mf):
			w = NewAutocompleteSelectMultiple(s, e.model, mf, nil)
		case namesField(e.admin.RawIDFields, mf):
			w = NewManyToManyRawIDWidget(s, mf)
		case vertical || namesField(e.admin.FilterHorizontal, mf):
			w = FilteredSelectMultiple{VerboseName: fieldVerboseName(mf), IsStacked: vertical}
		}
		if w != nil {
			opts = append(opts, forms.WithWidget(mf.Attr, w))
		}
		if !selectsMultiple(w) {
			continue
		}
		help := multipleSelectHint
		if mf.HelpText != "" {
			help = mf.HelpText + " " + multipleSelectHint
		}
		opts = append(opts, forms.WithHelpText(mf.Attr, help))
	}
	return opts
}

// selectsMultiple reports whether w, the widget of a many-to-many field, is
// a list that selects several rows with the Control key, which Django's
// formfield_for_manytomany explains in the help text: the default list (nil),
// a SelectMultiple or a FilteredSelectMultiple.
func selectsMultiple(w forms.Widget) bool {
	switch w.(type) {
	case nil, forms.SelectMultiple, FilteredSelectMultiple:
		return true
	}
	return false
}

// syncAutocompleteRequired sets IsRequired of every autocomplete widget of
// form from its field, as Django's Field sets widget.is_required.
func syncAutocompleteRequired(form *forms.Form) {
	for _, name := range form.FieldNames() {
		fd, _ := form.FieldDef(name)
		base := fd.Base()
		switch w := base.Widget.(type) {
		case AutocompleteSelect:
			w.IsRequired = base.Required
			base.Widget = w
		case AutocompleteSelectMultiple:
			w.IsRequired = base.Required
			base.Widget = w
		}
	}
}

// loadSelectedChoices sets the choices of the raw-id and autocomplete fields
// of form to the related rows whose keys the fields show: the submitted
// values of a bound form, else the initial ones, among the rows that
// relatedRows offers. A key that names no such row has no choice, so
// validation rejects it with Django's invalid_choice message.
func (s *AdminSite) loadSelectedChoices(r *http.Request, e *entry, form *forms.Form) error {
	present := formFieldNames(form)
	for _, f := range e.limitedFields(r) {
		if f.Rel == nil || f.Rel.Target == nil || !present[f.Attr] {
			continue
		}
		keys := relatedKeys(f.Rel, keyTexts(form.Field(f.Attr).Value()))
		rows, err := s.relatedRows(r, e, f, keys)
		if err != nil {
			return err
		}
		form.SetChoices(f.Attr, rows)
	}
	return nil
}

// relatedKeys returns the texts that are keys of the target of rel, the
// values of the field it refers to, converted to the type of the key. A text
// that is no such key is left out, so the result is never nil.
func relatedKeys(rel *orm.Relation, texts []string) []any {
	out := make([]any, 0, len(texts))
	for _, text := range texts {
		if key, err := rel.ParseKey(text); err == nil {
			out = append(out, key)
		}
	}
	return out
}

// rawIDLabel returns the label of the row of the target of rel whose key,
// the value of the field rel refers to, is value, shortened to
// rawIDLabelWords words, and the URL of its change page, Django's
// ForeignKeyRawIdWidget.label_and_url_for_value. Both are "" when no row has
// the key; the URL is "" when the target has no admin on s.
func (s *AdminSite) rawIDLabel(ctx context.Context, rel *orm.Relation, value string) (label, link string) {
	key, err := rel.ParseKey(value)
	if err != nil {
		return "", ""
	}
	obj, err := relatedObject(ctx, orm.DefaultQueryModel(s.db, rel.Target), rel, key)
	if err != nil || obj == nil {
		return "", ""
	}
	label, err = orm.LabelContext(ctx, s.db, rel.Target, obj)
	if err != nil {
		return "", ""
	}
	if e := s.entryByModel(rel.Target); e != nil {
		link = s.changeURL(e, keyOf(reflect.ValueOf(obj).Elem(), rel.Target.PrimaryKey()))
	}
	return truncateWords(label, rawIDLabelWords), link
}

// relatedObject returns the row of qs, a queryset of the target of rel,
// whose value of the field that rel refers to is key, or nil when no row
// has it.
func relatedObject(ctx context.Context, qs *orm.ModelQuerySet, rel *orm.Relation, key any) (any, error) {
	lookup := "pk"
	if k := rel.TargetKey(); k != rel.Target.PrimaryKey() {
		lookup = k.Attr
	}
	objs, err := qs.Filter(lookup, key).All(ctx)
	if err != nil || len(objs) == 0 {
		return nil, err
	}
	return objs[0], nil
}

// truncateWords returns the first n words of s joined by single spaces, with
// "…" after them when s has more, Django's Truncator.words.
func truncateWords(s string, n int) string {
	words := strings.Fields(s)
	if len(words) <= n {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:n], " ") + "…"
}
