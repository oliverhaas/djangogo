package orm

import (
	"fmt"
	"reflect"
	"slices"
)

// AllowedDefault reports whether e can be the database default of a field,
// Django's allowed_default: a literal, RawSQL, or a function or a
// computation of literals, such as Now(), Pi().Add(4.5) or
// Coalesce(4.5, Pi()). An expression that reads a field, an aggregate, a
// window, a query, a collation or a condition on fields cannot. A lookup expression of
// literals, such as GreaterThan(2, 1), can.
func (e Expr) AllowedDefault() bool {
	if e.err != nil {
		return false
	}
	switch e.kind {
	case exprValue, exprRawSQL:
		return true
	case exprBinary:
		return e.left.AllowedDefault() && e.right.AllowedDefault()
	case exprFunc, exprCast, exprNot, exprWrap, exprKeyTransform:
		return e.arg.AllowedDefault()
	case exprCall:
		return e.fn != fnCollate && !slices.ContainsFunc(e.args, func(a Expr) bool { return !a.AllowedDefault() })
	case exprLookup:
		if e.right != nil {
			return e.arg.AllowedDefault() && e.right.AllowedDefault()
		}
		return e.arg.AllowedDefault() && !valueHas(e.value, isQuerySet)
	case exprCond:
		return e.filter.allowedDefault()
	case exprCase:
		for _, w := range e.whens {
			if !w.Cond.allowedDefault() || !fieldOrExpr(w.Then).AllowedDefault() {
				return false
			}
		}
		return e.def == nil || e.def.AllowedDefault()
	default:
		return false
	}
}

// allowedDefault reports whether the condition can be part of a database
// default: one made of boolean expressions that Expr.AllowedDefault allows.
// A lookup on a field key reads the field, so it cannot.
func (c Cond) allowedDefault() bool {
	if c.err != nil || len(c.children) == 0 {
		return false
	}
	for _, ch := range c.children {
		switch {
		case ch.expr != nil:
			if !ch.expr.AllowedDefault() {
				return false
			}
		case ch.sub != nil:
			if !ch.sub.allowedDefault() {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// usesDBDefault reports whether a new row leaves the column of f to its
// database default when the field holds fv: f has a database default and
// no default, and fv is unset, the zero value, a relation without a key or
// a file without a name. A default fills the field before the insert, as
// Django's Field.get_default prefers default to db_default.
func (f *Field) usesDBDefault(fv reflect.Value) bool {
	if f.DBDefault == nil || f.HasDefault {
		return false
	}
	if ff, ok := fv.Interface().(FieldFile); ok {
		return ff.Name == "" && ff.pending == nil
	}
	return pkFieldIsZero(f, fv)
}

// resolveDBDefault resolves the database default of f for dialect d. The
// expression reads no field, so it resolves without the table of a model.
func resolveDBDefault(d Dialect, f *Field) (sqlNode, error) {
	e := *f.DBDefault
	if e.kind == exprValue {
		// A literal is a value of the field, Django's Value(db_default,
		// field).
		arg, err := bindField(d, f, e.value)
		if err != nil {
			return nil, fmt.Errorf("orm: db_default of field %s: %w", f.Name, err)
		}
		return paramNode{value: arg}, nil
	}
	if !e.AllowedDefault() {
		return nil, fmt.Errorf("orm: db_default of field %s: the expression reads a field or is not a database default", f.Name)
	}
	db := &DB{dialect: d, registry: NewRegistry()}
	m := &Model{}
	c := &compiler{q: newQuery(db, m), d: d, joins: newJoinSet(m), annots: map[string]sqlNode{}}
	n, err := c.resolveExpr(e)
	if err != nil {
		return nil, fmt.Errorf("orm: db_default of field %s: %w", f.Name, err)
	}
	return n, nil
}

// DBDefaultSQL returns the clause "DEFAULT expression" of the column of f
// on dialect d, the database default of its DBDefault, and "" for a field
// without one. The dialects call it from ColumnType.
func DBDefaultSQL(d Dialect, f *Field) (string, error) {
	if f.DBDefault == nil {
		return "", nil
	}
	s, err := dbDefaultExprSQL(d, f)
	if err != nil {
		return "", err
	}
	return "DEFAULT " + s, nil
}

// dbDefaultExprSQL returns the database default of f as SQL without
// parameters: a literal as a value of the column, any other expression in
// parentheses, as Django's SchemaEditor.db_default_sql writes it.
func dbDefaultExprSQL(d Dialect, f *Field) (string, error) {
	n, err := resolveDBDefault(d, f)
	if err != nil {
		return "", err
	}
	w := newSQLWriter(d)
	w.ddl = true
	n.render(w)
	if w.err != nil {
		return "", fmt.Errorf("orm: db_default of field %s: %w", f.Name, w.err)
	}
	if f.DBDefault.kind == exprValue {
		return w.String(), nil
	}
	return "(" + w.String() + ")", nil
}
