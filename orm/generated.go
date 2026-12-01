package orm

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// errJoinedRef is Django's FieldError for an expression of a generated
// field, or a value of an update, that reads a field of another table.
var errJoinedRef = errors.New("Joined field references are not permitted in this query") //nolint:revive,staticcheck // Django's message

// IsGenerated reports whether f is a generated field, Django's
// Field.generated: the database computes its column.
func (f *Field) IsGenerated() bool { return f.Generated != nil }

// checkGeneratedFields reports a field of m tagged generated= for which
// Meta.Generated gives no expression. The fields that m inherits from a
// parent model were checked with the parent.
func checkGeneratedFields(m *Model) error {
	for _, f := range m.fields {
		if f.generatedTag && f.Generated == nil && f.inheritedFrom == nil {
			return fmt.Errorf("orm: model %s: field %q is tagged generated= but Meta.Generated gives it no expression", m.name, f.Name)
		}
	}
	return nil
}

// generatedRefs returns the fields of the table of f that the expression of
// f, a generated field, reads, Django's GeneratedField.referenced_fields.
// A field of another table or a subquery is an error.
func generatedRefs(f *Field) ([]*Field, error) {
	if f.owner == nil {
		return nil, fmt.Errorf("orm: generated field %s belongs to no model", f.Name)
	}
	var refs []*Field
	add := func(key string) error {
		p, err := resolvePath(f.owner, strings.Split(key, lookupSep), pathNames{})
		if err != nil {
			return err
		}
		if len(p.hops) > 0 {
			return errJoinedRef
		}
		refs = append(refs, p.field)
		return nil
	}
	subquery := func() error { return errors.New("the expression uses a subquery") }
	if err := walkKeys(Cond{}, []Expr{*f.Generated}, add, subquery); err != nil {
		return nil, fmt.Errorf("orm: generated field %s: %w", f.Name, err)
	}
	return refs, nil
}

// ReferencedBaseFields returns the first part of each field path that e
// reads, in the order of first use and without repeats, Django's
// Q(expression).referenced_base_fields: "name" for orm.F("name__lower"). The
// names are spelled as in e. The migrations order the operations of a
// generated field by them.
func ReferencedBaseFields(e Expr) []string {
	var names []string
	add := func(key string) error {
		name, _, _ := strings.Cut(key, lookupSep)
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
		return nil
	}
	_ = walkKeys(Cond{}, []Expr{e}, add, func() error { return nil })
	return names
}

// GeneratedSQL returns the clause "GENERATED ALWAYS AS (expression) STORED"
// or "GENERATED ALWAYS AS (expression) VIRTUAL" of the column of f on
// dialect d, Django's _column_generated_sql, and "" for a field that is not
// generated. The values of the expression are written as literals. The
// dialects call it from ColumnType.
func GeneratedSQL(d Dialect, f *Field) (string, error) {
	if f.Generated == nil {
		return "", nil
	}
	if _, err := generatedRefs(f); err != nil {
		return "", err
	}
	db := &DB{dialect: d, registry: NewRegistry()}
	c := &compiler{q: newQuery(db, f.owner), d: d, joins: newJoinSet(f.owner), annots: map[string]sqlNode{}}
	n, err := c.resolveExpr(*f.Generated)
	if err != nil {
		return "", fmt.Errorf("orm: generated field %s: %w", f.Name, err)
	}
	w := newSQLWriter(d)
	w.ddl = true
	n.render(w)
	if w.err != nil {
		return "", fmt.Errorf("orm: generated field %s: %w", f.Name, w.err)
	}
	persistency := "VIRTUAL"
	if f.DBPersist {
		persistency = "STORED"
	}
	return "GENERATED ALWAYS AS (" + w.String() + ") " + persistency, nil
}

// generatedReading returns the generated fields of the table of part whose
// expressions read one of fields, the ones whose values an UPDATE of fields
// changes, Django's referenced_fields.intersection(non_pks_non_generated).
// The fields compare by column: the table of an ancestor holds copies of
// its fields in the model of a child.
func generatedReading(part tablePart, fields []*Field) ([]*Field, error) {
	var out []*Field
	for _, f := range part.fields {
		if f.Generated == nil {
			continue
		}
		refs, err := generatedRefs(f)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(refs, func(ref *Field) bool {
			return slices.ContainsFunc(fields, func(u *Field) bool { return u.Column == ref.Column })
		}) {
			out = append(out, f)
		}
	}
	return out, nil
}

// deferredStored returns the deferred fields of sv, a struct of model m,
// without the generated ones, Django's deferred_non_generated_fields: the
// database computes those, so a save neither writes nor needs them.
func deferredStored(m *Model, sv reflect.Value) []string {
	deferred := deferredOf(m, sv)
	if !slices.ContainsFunc(deferred, func(name string) bool { return isGeneratedName(m, name) }) {
		return deferred
	}
	return slices.DeleteFunc(slices.Clone(deferred), func(name string) bool { return isGeneratedName(m, name) })
}

// isGeneratedName reports whether name names a generated field of m.
func isGeneratedName(m *Model, name string) bool {
	f, ok := lookupField(m, name)
	return ok && f.Generated != nil
}
