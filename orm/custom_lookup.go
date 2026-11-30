package orm

import (
	"errors"
	"fmt"
	"reflect"
	"time"
)

// lookupPredicate returns the predicate of lhs, a value of kind kind,
// compared with value under lookup: the lookup of RegisterLookup of that
// name, or else the built-in lookup. field is the field a value of the
// lookup binds as, or nil for a value that binds as it is.
func (c *compiler) lookupPredicate(lookup string, lhs sqlNode, kind Kind, field *Field, value any, expectedModel *Model) (*predicate, error) {
	fn, ok := lookupRegistry.get(kind, lookup)
	if !ok {
		return c.buildPredicate(lookup, lhs, field, value, expectedModel)
	}
	if field == nil {
		field = &Field{Kind: kind}
	}
	rhs, err := c.lookupRHS(field, value, expectedModel)
	if err != nil {
		return nil, err
	}
	if rhs == nil {
		// Django turns exact=None into isnull=True for a lookup of its own as
		// well, and rejects None for any other lookup.
		if lookup != lookupExact && lookup != lookupIExact {
			return nil, errors.New("orm: cannot use nil as a query value")
		}
		return &predicate{lookup: lookupIsNull, lhs: lhs, flag: true}, nil
	}
	n, err := c.resolveExpr(fn(Expr{kind: exprNode, node: lhs}, *rhs))
	if err != nil {
		return nil, err
	}
	if n.vtype() != typeBool {
		return nil, fmt.Errorf("orm: the %s lookup of RegisterLookup is not a condition", lookup)
	}
	return &predicate{lookup: lookupExpr, lhs: n}, nil
}

// lookupRHS returns value, the value of a lookup, as an expression, as
// Django's Lookup prepares its rhs: an Expr stays as it is, a queryset is a
// Subquery, and another value is bound as a value of field. It returns nil
// for a value that is SQL NULL.
func (c *compiler) lookupRHS(field *Field, value any, expectedModel *Model) (*Expr, error) {
	switch v := value.(type) {
	case Expr:
		return &v, nil
	case *Expr:
		return v, nil
	case Cond:
		e := condExpr(v)
		return &e, nil
	case AnyQuerySet:
		e := Subquery(v)
		return &e, nil
	}
	n, err := c.prepValue(field, value, expectedModel)
	if err != nil || n == nil {
		return nil, err
	}
	if p, ok := n.(paramNode); ok {
		n = lookupParam(field, p)
	}
	return &Expr{kind: exprNode, node: typedNode{node: n, typ: fieldValueType(field)}}, nil
}

// lookupParam returns p, a value bound for field, as a literal whose type
// the dialect states where it has to, such as "$1::date" on PostgreSQL: the
// value of a lookup can be the argument of a function, such as Trunc, where
// no column gives the parameter a type. psycopg types the parameters of
// Django by their Python types in the same way. A date, a time of day, a
// decimal and a UUID are typed by their Go values, which the text they are
// bound as loses. A number, a boolean and a datetime keep their bound value,
// and any other value, such as text, stays an untyped parameter.
func lookupParam(field *Field, p paramNode) paramNode {
	switch field.Kind {
	case KindDate, KindTime, KindDecimal, KindUUID:
		if v, err := field.ToPython(p.value); err == nil && v != nil {
			return paramNode{value: v, literal: true}
		}
		return p
	}
	switch p.value.(type) {
	case int, int8, int16, int32, int64, float32, float64, bool, time.Time:
		return paramNode{value: p.value, literal: true}
	}
	return p
}

// bilateralValue returns value, the value of lookup, with the bilateral
// transforms fns applied, as Django's Lookup.process_rhs and
// batch_process_rhs apply them: to each value of an "in" or "range" lookup,
// and else to the value. kind is the kind of the transformed key, which a Go
// value binds as. A nil value stays nil.
func (c *compiler) bilateralValue(fns []func(arg any) Expr, lookup string, kind Kind, value any) (any, error) {
	if _, ok := value.(AnyQuerySet); ok {
		return nil, errors.New("orm: bilateral transformations on nested querysets are not implemented")
	}
	field := &Field{Kind: kind}
	if lookup == lookupIn || lookup == lookupRange {
		rv := reflect.ValueOf(value)
		if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
			return value, nil
		}
		out := make([]any, rv.Len())
		for i := range out {
			v, err := c.bilateralOne(fns, field, rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	return c.bilateralOne(fns, field, value)
}

// bilateralOne returns the single value value, bound as a value of field,
// with the transforms fns applied. A nil value stays nil.
func (c *compiler) bilateralOne(fns []func(arg any) Expr, field *Field, value any) (any, error) {
	e, err := c.lookupRHS(field, value, nil)
	if err != nil || e == nil {
		return nil, err
	}
	x := *e
	for _, fn := range fns {
		x = fn(x)
	}
	return x, nil
}
