package orm

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/validators"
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
		f, err := localMetaField(m, "indexes", bare)
		if err != nil {
			return Index{}, err
		}
		out.Fields[i], columns[i] = f.Name, f.Column
		if desc {
			out.Fields[i], columns[i] = "-"+f.Name, "-"+f.Column
		}
	}
	for i, name := range idx.Include {
		f, err := localMetaField(m, "indexes", name)
		if err != nil {
			return Index{}, err
		}
		out.Include[i] = f.Name
	}
	// Check the first part of every key an expression refers to, as
	// Django's Index.check does; the rest is transforms.
	refs := func(key string) error {
		first, _, _ := strings.Cut(key, lookupSep)
		_, err := localMetaField(m, "indexes", first)
		return err
	}
	if err := walkKeys(Cond{}, idx.Expressions, refs, func() error { return nil }); err != nil {
		return Index{}, err
	}
	if out.Name == "" {
		out.Name = IndexName(m.table, columns)
	}
	return out, nil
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
// and order, or the expressions, the included columns, the tablespace and
// the condition.
func (idx Index) ddl(db *DB, m *Model) (string, error) {
	d := db.Dialect()
	features := dialectFeatures(d)
	cols := make([]string, 0, len(idx.Fields)+len(idx.Expressions))
	fields := make([]*Field, 0, len(idx.Fields))
	for i, raw := range idx.Fields {
		bare, desc := strings.CutPrefix(raw, "-")
		f, ok := m.byName[bare]
		if !ok {
			return "", fmt.Errorf("orm: create index %s on %s: unknown field %q", idx.Name, m.Table(), raw)
		}
		fields = append(fields, f)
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
	tablespace := idx.DBTablespace
	if tablespace == "" {
		tablespace = m.IndexTablespace(fields...)
	}
	stmt = withTablespace(d, stmt, tablespace)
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
// constraint named name on the table of m, as Django's IndexExpression: an
// expression other than a plain column is written in parentheses, as an
// index on an expression needs, and a Collate and an OrderBy around it come
// after, such as (LOWER("name")) COLLATE "C" DESC.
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
		root, collation, order, err := unwrapIndexExpression(e)
		if err != nil {
			return nil, err
		}
		n, err := comp.resolveExpr(root)
		if err != nil {
			return nil, err
		}
		if collation != "" && !collationName.MatchString(collation) {
			return nil, fmt.Errorf("orm: invalid collation name: %s.", validators.PyRepr(collation)) //nolint:revive,staticcheck // Django's message
		}
		w := newSQLWriter(db.Dialect())
		w.ddl = true
		if _, isColumn := n.(colNode); isColumn {
			n.render(w)
		} else {
			w.write("(")
			n.render(w)
			w.write(")")
		}
		if collation != "" {
			w.write(" COLLATE ")
			w.ident(collation)
		}
		if order != nil {
			writeDirection(w, order.desc, order.nullsFirst, order.nullsLast)
		}
		if w.err != nil {
			return nil, w.err
		}
		out = append(out, w.String())
	}
	return out, nil
}

// errIndexWrapperTwice and errIndexWrapperNested are the errors of an index
// expression with two OrderBy or two Collate expressions, or with one inside
// another expression, which Django's IndexExpression raises as ValueErrors.
var (
	errIndexWrapperTwice  = errors.New("Multiple references to OrderBy, Collate can't be used in an indexed expression.") //nolint:revive,staticcheck // Django's message
	errIndexWrapperNested = errors.New("OrderBy, Collate must be topmost expressions in an indexed expression.")          //nolint:revive,staticcheck // Django's message
)

// unwrapIndexExpression splits an index expression into the expression it
// indexes and the Collate and the OrderBy around it, Django's
// IndexExpression.resolve_expression. Each of them must be outermost, in
// either order, and at most once.
func unwrapIndexExpression(e Expr) (root Expr, collation string, order *OrderExpr, err error) {
	var orders, collates int
	countIndexWrappers(&e, &orders, &collates)
	if orders > 1 || collates > 1 {
		return Expr{}, "", nil, errIndexWrapperTwice
	}
	root = e
	for unwrapped := 0; ; unwrapped++ {
		if root.err != nil {
			return Expr{}, "", nil, root.err
		}
		switch {
		case root.kind == exprOrderBy:
			o := root.orderExpr()
			order = &o
			root = *root.arg
		case root.kind == exprCall && root.fn == fnCollate:
			collation, _ = root.value.(string)
			root = root.args[0]
		default:
			if unwrapped != orders+collates {
				return Expr{}, "", nil, errIndexWrapperNested
			}
			return root, collation, order, nil
		}
	}
}

// countIndexWrappers adds the OrderBy expressions in e to orders and the
// Collate expressions to collates.
func countIndexWrappers(e *Expr, orders, collates *int) {
	if e == nil {
		return
	}
	switch {
	case e.kind == exprOrderBy:
		*orders++
	case e.kind == exprCall && e.fn == fnCollate:
		*collates++
	}
	for _, sub := range []*Expr{e.left, e.right, e.arg, e.def} {
		countIndexWrappers(sub, orders, collates)
	}
	for i := range e.args {
		countIndexWrappers(&e.args[i], orders, collates)
	}
	for _, w := range e.whens {
		then := fieldOrExpr(w.Then)
		countIndexWrappers(&then, orders, collates)
	}
}
