package orm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// prepare checks the options of idx, as Django's Index.__init__ does, and
// returns idx with the entries of Fields and Include as Go field names of m
// and with a Name: Django's default name for an index on fields without
// one.
func (idx Index) prepare(m *Model) (Index, error) {
	//nolint:revive,staticcheck // The texts are Django's messages.
	switch {
	case len(idx.OpClasses) > 0 && idx.Name == "":
		return Index{}, errors.New("An index must be named to use opclasses.")
	case idx.Condition.err != nil:
		return Index{}, fmt.Errorf("index %q: %w", idx.Name, idx.Condition.err)
	case !idx.Condition.empty() && idx.Name == "":
		return Index{}, errors.New("An index must be named to use condition.")
	case len(idx.Fields) == 0 && len(idx.Expressions) == 0:
		return Index{}, errors.New("At least one field or expression is required to define an index.")
	case len(idx.Fields) > 0 && len(idx.Expressions) > 0:
		return Index{}, errors.New("Index.fields and expressions are mutually exclusive.")
	case len(idx.Expressions) > 0 && idx.Name == "":
		return Index{}, errors.New("An index must be named to use expressions.")
	case len(idx.Expressions) > 0 && len(idx.OpClasses) > 0:
		return Index{}, errors.New("Index.opclasses cannot be used with expressions.")
	case len(idx.OpClasses) > 0 && len(idx.OpClasses) != len(idx.Fields):
		return Index{}, errors.New("Index.fields and Index.opclasses must have the same number of elements.")
	case len(idx.Include) > 0 && idx.Name == "":
		return Index{}, errors.New("A covering index must be named.")
	}
	out := idx.clone()
	columns := make([]string, len(idx.Fields))
	for i, raw := range idx.Fields {
		bare, desc := strings.CutPrefix(raw, "-")
		f, err := indexField(m, bare)
		if err != nil {
			return Index{}, err
		}
		out.Fields[i], columns[i] = f.Name, f.Column
		if desc {
			out.Fields[i], columns[i] = "-"+f.Name, "-"+f.Column
		}
	}
	for i, name := range idx.Include {
		f, err := indexField(m, name)
		if err != nil {
			return Index{}, err
		}
		out.Include[i] = f.Name
	}
	if out.Name == "" {
		out.Name = IndexName(m.table, columns)
	}
	return out, nil
}

// indexField returns the field of m that an entry of Index.Fields or
// Index.Include names, with Django's message for a name that m lacks
// (models.E012), for a many-to-many field (models.E013) and for a field of a
// parent model (models.E016).
func indexField(m *Model, name string) (*Field, error) {
	f, ok := resolveMetaField(name, m.byName, m.byAttr, m.byColumn)
	switch {
	case ok && f.inheritedFrom != nil:
		return nil, notLocalError(m, "indexes", f)
	case ok:
		return f, nil
	}
	for _, mf := range m.m2mFields {
		if mf.Name == name || mf.Attr == name {
			return nil, fmt.Errorf("'indexes' refers to a ManyToManyField '%s', but "+ //nolint:revive,staticcheck // Django's message
				"ManyToManyFields are not permitted in 'indexes'.", mf.Attr)
		}
	}
	return nil, fmt.Errorf("'indexes' refers to the nonexistent field '%s'.", name) //nolint:revive,staticcheck // Django's message
}

// clone returns a copy of idx that shares no slice with it.
func (idx Index) clone() Index {
	idx.Fields = slices.Clone(idx.Fields)
	idx.Expressions = slices.Clone(idx.Expressions)
	idx.Include = slices.Clone(idx.Include)
	idx.OpClasses = slices.Clone(idx.OpClasses)
	return idx
}

// IndexSQL returns the CREATE INDEX statement of idx on the table of m, for
// the migration schema editor, which renders the indexes of a model state
// with it. It checks idx as the registry does.
func IndexSQL(d Dialect, m *Model, idx Index) (string, error) {
	prepared, err := idx.prepare(m)
	if err != nil {
		return "", fmt.Errorf("orm: model %s: %w", m.Label(), err)
	}
	return prepared.ddl(NewDB(nil, d, NewRegistry()), m)
}

// ddl renders the CREATE INDEX statement of idx, a prepared index of m, as
// Django's Index.create_sql does: the columns with their operator classes
// and order, or the expressions, the included columns and the condition.
func (idx Index) ddl(db *DB, m *Model) (string, error) {
	d := db.Dialect()
	features := dialectFeatures(d)
	cols := make([]string, 0, len(idx.Fields)+len(idx.Expressions))
	for i, raw := range idx.Fields {
		bare, desc := strings.CutPrefix(raw, "-")
		f, ok := m.byName[bare]
		if !ok {
			return "", fmt.Errorf("orm: create index %s on %s: unknown field %q", idx.Name, m.Table(), raw)
		}
		col := d.Quote(f.Column)
		if features.IndexOpClasses && len(idx.OpClasses) > 0 {
			col += " " + idx.OpClasses[i]
		}
		if desc {
			col += " DESC"
		}
		cols = append(cols, col)
	}
	exprs, err := indexExpressionsSQL(db, m, idx.Name, idx.Expressions)
	if err != nil {
		return "", err
	}
	cols = append(cols, exprs...)
	stmt := "CREATE INDEX " + d.Quote(idx.Name) + " ON " + d.Quote(m.Table()) + " (" + strings.Join(cols, ", ") + ")"
	if features.CoveringIndexes && len(idx.Include) > 0 {
		include := make([]string, len(idx.Include))
		for i, name := range idx.Include {
			f, ok := m.byName[name]
			if !ok {
				return "", fmt.Errorf("orm: create index %s on %s: unknown field %q", idx.Name, m.Table(), name)
			}
			include[i] = d.Quote(f.Column)
		}
		stmt += " INCLUDE (" + strings.Join(include, ", ") + ")"
	}
	if !idx.Condition.empty() {
		cond, err := conditionSQL(db, m, idx.Name, idx.Condition)
		if err != nil {
			return "", err
		}
		stmt += " WHERE " + cond
	}
	return stmt, nil
}

// indexExpressionsSQL renders the expressions of the index or unique
// constraint named name on the table of m. An expression other than a plain
// column is written in parentheses, as an index on an expression needs.
func indexExpressionsSQL(db *DB, m *Model, name string, exprs []Expr) ([]string, error) {
	if len(exprs) == 0 {
		return nil, nil
	}
	if _, err := constraintRefs(m, name, Cond{}, exprs...); err != nil {
		return nil, err
	}
	comp := &compiler{q: newQuery(db, m), d: db.Dialect(), joins: newJoinSet(m), annots: map[string]sqlNode{}}
	out := make([]string, 0, len(exprs))
	for _, e := range exprs {
		n, err := comp.resolveExpr(e)
		if err != nil {
			return nil, err
		}
		w := newSQLWriter(db.Dialect())
		w.ddl = true
		n.render(w)
		if w.err != nil {
			return nil, w.err
		}
		if _, isColumn := n.(colNode); isColumn {
			out = append(out, w.String())
		} else {
			out = append(out, "("+w.String()+")")
		}
	}
	return out, nil
}
