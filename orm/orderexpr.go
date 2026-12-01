package orm

import (
	"errors"
	"fmt"
)

// errNullsExclusive is the error of an OrderExpr with both NullsFirst and
// NullsLast, as Django's OrderBy raises a ValueError.
var errNullsExclusive = errors.New("orm: NullsFirst and NullsLast are mutually exclusive")

// OrderExpr is an expression with a direction, Django's OrderBy: a term of
// OrderBy, which Expr.Asc and Expr.Desc return. NullsFirst and NullsLast
// place the rows whose expression is NULL:
//
//	OrderBy(orm.F("author").Desc().NullsLast(), "headline")
//	OrderBy(orm.Lower("name").Asc())
type OrderExpr struct {
	expr       Expr
	desc       bool
	nullsFirst bool
	nullsLast  bool
	err        error
}

// Asc orders by e ascending, Django's F("x").asc().
func (e Expr) Asc() OrderExpr { return OrderExpr{expr: e} }

// Desc orders by e descending, Django's F("x").desc().
func (e Expr) Desc() OrderExpr { return OrderExpr{expr: e, desc: true} }

// NullsFirst puts the rows whose expression is NULL first, Django's
// nulls_first=True. A query ordered by a term with both NullsFirst and
// NullsLast fails with an error.
func (o OrderExpr) NullsFirst() OrderExpr {
	if o.nullsLast {
		o.err = errNullsExclusive
	}
	o.nullsFirst = true
	return o
}

// NullsLast puts the rows whose expression is NULL last, Django's
// nulls_last=True.
func (o OrderExpr) NullsLast() OrderExpr {
	if o.nullsFirst {
		o.err = errNullsExclusive
	}
	o.nullsLast = true
	return o
}

// Reverse returns o with the opposite direction, and with NULL rows on the
// other end when NullsFirst or NullsLast is set, Django's
// OrderBy.reverse_ordering.
func (o OrderExpr) Reverse() OrderExpr {
	o.desc = !o.desc
	o.nullsFirst, o.nullsLast = o.nullsLast, o.nullsFirst
	return o
}

// Expr returns the expression that o orders by, Django's OrderBy.expression.
func (o OrderExpr) Expr() Expr { return o.expr }

// Descending reports whether o orders descending, Django's
// OrderBy.descending.
func (o OrderExpr) Descending() bool { return o.desc }

// OrderBy returns o as an Expr, Django's OrderBy: an expression of an index
// or a unique constraint with its direction, or a term of QuerySet.OrderBy:
//
//	orm.Index{Name: "name_desc_idx", Expressions: []orm.Expr{orm.OrderBy(orm.Lower("name").Desc())}}
//
// A function takes an OrderExpr argument as its OrderBy, so
// orm.Collate(orm.F("name").Desc(), "C") is the descending collated name.
// In an index, an OrderBy and a Collate must be the outermost expressions,
// each at most once. Elsewhere, such as in Annotate, an OrderBy fails with an
// error.
func OrderBy(o OrderExpr) Expr {
	inner := o.expr
	o.expr = Expr{}
	return Expr{kind: exprOrderBy, arg: &inner, value: o, err: o.err}
}

// Ordered returns the OrderExpr of an OrderBy expression, and false for any
// other expression.
func (e Expr) Ordered() (OrderExpr, bool) {
	if e.kind != exprOrderBy {
		return OrderExpr{}, false
	}
	return e.orderExpr(), true
}

// orderExpr returns the OrderExpr of an OrderBy expression.
func (e Expr) orderExpr() OrderExpr {
	o, _ := e.value.(OrderExpr)
	o.expr = *e.arg
	return o
}

// errOrderByExpr is the error of an OrderBy expression outside OrderBy and
// the expressions of an index or a unique constraint.
var errOrderByExpr = errors.New("orm: an OrderBy expression applies to OrderBy and to the expressions of an index or a unique constraint only")

// FieldName returns the key of an F expression, Django's F.name, and false
// for any other expression.
func (e Expr) FieldName() (string, bool) {
	if e.kind != exprField {
		return "", false
	}
	return e.key, true
}

// errOrderAggregate is the error of an aggregate in OrderBy, which Django
// raises as a FieldError.
var errOrderAggregate = errors.New("orm: using an aggregate in OrderBy without also including it in Annotate is not allowed")

// parseOrderArgs turns the arguments of OrderBy into orderTerms: a key in the
// form parseOrderTerms takes, an Expr, which is ordered ascending unless it
// is an OrderBy, or an OrderExpr.
func parseOrderArgs(args []any) ([]orderTerm, error) {
	out := make([]orderTerm, 0, len(args))
	for _, a := range args {
		if e, ok := a.(Expr); ok && e.kind == exprOrderBy {
			a = e.orderExpr()
		}
		switch v := a.(type) {
		case string:
			out = append(out, parseOrderTerms([]string{v})...)
		case Expr:
			if v.kind == 0 {
				return nil, errors.New("orm: OrderBy got the zero Expr")
			}
			if v.containsAggregate() {
				return nil, errOrderAggregate
			}
			out = append(out, orderTerm{expr: &v})
		case OrderExpr:
			if v.err != nil {
				return nil, v.err
			}
			if v.expr.kind == 0 {
				return nil, errors.New("orm: OrderBy got the zero OrderExpr")
			}
			if v.expr.containsAggregate() {
				return nil, errOrderAggregate
			}
			out = append(out, orderTerm{
				expr:       &v.expr,
				desc:       v.desc,
				nullsFirst: v.nullsFirst,
				nullsLast:  v.nullsLast,
				directed:   true,
			})
		default:
			return nil, fmt.Errorf("orm: OrderBy takes keys and expressions, not %T", a)
		}
	}
	return out, nil
}

// orderArgs returns terms in the form OrderBy takes them: a key, "-" and a
// key, "?" or an OrderExpr.
func orderArgs(terms []orderTerm) []any {
	out := make([]any, len(terms))
	for i, t := range terms {
		switch {
		case t.random:
			out[i] = "?"
		case t.expr != nil:
			out[i] = OrderExpr{expr: *t.expr, desc: t.desc, nullsFirst: t.nullsFirst, nullsLast: t.nullsLast}
		case t.desc:
			out[i] = "-" + t.key
		default:
			out[i] = t.key
		}
	}
	return out
}

// renamed returns e with rename applied to every field key it reads. It
// ports the renaming of Django's prefix_references, which reads the
// expression of the default ordering of a related model from the model that
// orders by the relation, and of FilteredRelation, which points the keys of
// its condition at its join. keepF leaves the value of a condition that is a
// bare F as it is, as FilteredRelation does.
func (e Expr) renamed(rename func(string) string, keepF bool) Expr {
	out := e
	if e.kind == exprField {
		out.key = rename(e.key)
	}
	out.left = renamedPtr(e.left, rename, keepF)
	out.right = renamedPtr(e.right, rename, keepF)
	out.arg = renamedPtr(e.arg, rename, keepF)
	out.def = renamedPtr(e.def, rename, keepF)
	if e.filter != nil {
		f := e.filter.renamed(rename, keepF)
		out.filter = &f
	}
	if e.args != nil {
		out.args = make([]Expr, len(e.args))
		for i, a := range e.args {
			out.args[i] = a.renamed(rename, keepF)
		}
	}
	if e.whens != nil {
		out.whens = make([]When, len(e.whens))
		for i, w := range e.whens {
			out.whens[i] = When{Cond: w.Cond.renamed(rename, keepF), Then: renamedValue(w.Then, rename, keepF)}
		}
	}
	return out
}

// renamedPtr is Expr.renamed for an optional operand.
func renamedPtr(e *Expr, rename func(string) string, keepF bool) *Expr {
	if e == nil {
		return nil
	}
	p := e.renamed(rename, keepF)
	return &p
}

// renamedValue is Expr.renamed for the value of a condition or a When,
// which is an expression or a plain value.
func renamedValue(v any, rename func(string) string, keepF bool) any {
	switch e := v.(type) {
	case Expr:
		return e.renamed(rename, keepF)
	case *Expr:
		return renamedPtr(e, rename, keepF)
	}
	return v
}

// renamed returns c with rename applied to every key and to the field keys
// of its expression values. With keepF, a value that is a bare F keeps its
// key.
func (c Cond) renamed(rename func(string) string, keepF bool) Cond {
	out := c
	if c.children == nil {
		return out
	}
	out.children = make([]condChild, len(c.children))
	for i, ch := range c.children {
		switch {
		case ch.sub != nil:
			sub := ch.sub.renamed(rename, keepF)
			ch.sub = &sub
		case ch.expr != nil:
			ch.expr = renamedPtr(ch.expr, rename, keepF)
		default:
			ch.key = rename(ch.key)
			if !keepF || !isBareF(ch.value) {
				ch.value = renamedValue(ch.value, rename, keepF)
			}
		}
		out.children[i] = ch
	}
	return out
}

// isBareF reports whether v is F of a key, as an Expr or a pointer to one.
func isBareF(v any) bool {
	switch e := v.(type) {
	case Expr:
		return e.kind == exprField
	case *Expr:
		return e != nil && e.kind == exprField
	}
	return false
}
