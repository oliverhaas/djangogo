package orm

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// errFilterArgs is reported when the arguments of Filter, Exclude, Get, or Q
// are not conditions and alternating string keys and values.
var errFilterArgs = errors.New("orm: Filter requires alternating string keys and values")

// connector is how the children of a condition are combined.
type connector uint8

const (
	// connAnd requires every child to hold.
	connAnd connector = iota
	// connOr requires at least one child to hold.
	connOr
	// connXor requires an odd number of children to hold.
	connXor
)

// String returns the SQL keyword of the connector.
func (c connector) String() string {
	switch c {
	case connOr:
		return "OR"
	case connXor:
		return "XOR"
	}
	return "AND"
}

// Cond is a tree of filter conditions, the counterpart of Django's Q object.
// Build one with Q and combine conditions with And, Or, and Not:
//
//	Q(name="x") | Q(age__gt=3)     orm.Q("name", "x").Or(orm.Q("age__gt", 3))
//	Q(a=1) ^ Q(b=2)                orm.Q("a", 1).Xor(orm.Q("b", 2))
//	Q(a=1) & Q(b=2)                orm.Q("a", 1).And(orm.Q("b", 2)) or orm.Q("a", 1, "b", 2)
//	~Q(name="x")                   orm.Not(orm.Q("name", "x")) or orm.Q("name", "x").Not()
//
// A Cond is immutable: every method returns a new value. Pass it to Filter,
// Exclude, or Get, alone or mixed with key/value pairs. The zero Cond is empty
// and matches every row.
type Cond struct {
	conn     connector
	negated  bool
	children []condChild
	err      error
}

// condChild is one child of a Cond: a key/value leaf, a nested condition
// when sub is set, or a boolean expression when expr is set.
type condChild struct {
	key   string
	value any
	sub   *Cond
	expr  *Expr
}

// Q builds a condition from alternating keys and values, combined with AND,
// like Django's Q(**kwargs). A key is a field name with an optional lookup
// ("name", "age__gt", "author__name__icontains"). An argument may also be
// another Cond, which is ANDed in, or a boolean Expr such as Exists, which
// holds where the expression is true:
//
//	orm.Q(orm.Exists(orm.Query[Comment](db).Filter("post", orm.OuterRef("pk"))), "draft", false)
//
// A malformed argument list, or an expression that is not boolean, is
// reported when the queryset runs.
func Q(args ...any) Cond {
	c, err := parseConds(args)
	if err != nil {
		c.err = err
	}
	return c
}

// Not returns the negation of c, like Django's ~Q.
func Not(c Cond) Cond { return c.Not() }

// And returns the conjunction of c and the given conditions (Django's &).
func (c Cond) And(others ...Cond) Cond {
	out := c
	for _, o := range others {
		out = combine(connAnd, out, o)
	}
	return out
}

// Or returns the disjunction of c and the given conditions (Django's |).
func (c Cond) Or(others ...Cond) Cond {
	out := c
	for _, o := range others {
		out = combine(connOr, out, o)
	}
	return out
}

// Xor returns the exclusive disjunction of c and the given conditions
// (Django's ^): it holds where an odd number of them hold. Neither backend
// has a logical XOR, so it is written as Django writes it for such a
// database: (a OR b OR ...) AND MOD(CASE WHEN a THEN 1 ELSE 0 END + ..., 2)
// = 1.
func (c Cond) Xor(others ...Cond) Cond {
	out := c
	for _, o := range others {
		out = combine(connXor, out, o)
	}
	return out
}

// Not returns the negation of c (Django's ~).
func (c Cond) Not() Cond {
	out := c.copy()
	out.negated = !out.negated
	return out
}

// String renders the condition tree in the form of Django's Q repr, for
// example "(OR: ('a', 1), (NOT (AND: ('b', 2))))".
func (c Cond) String() string {
	var b strings.Builder
	if c.negated {
		b.WriteString("(NOT ")
	}
	b.WriteString("(" + c.conn.String() + ": ")
	for i, ch := range c.children {
		if i > 0 {
			b.WriteString(", ")
		}
		switch {
		case ch.sub != nil:
			b.WriteString(ch.sub.String())
		case ch.expr != nil:
			b.WriteString(exprLabel(*ch.expr))
		default:
			fmt.Fprintf(&b, "('%s', %v)", ch.key, formatCondValue(ch.value))
		}
	}
	b.WriteString(")")
	if c.negated {
		b.WriteString(")")
	}
	return b.String()
}

// exprLabel names a boolean expression of a Cond for Cond.String, in the form
// of Django's repr where it has a readable one, such as "Exists(Post)" or
// "~F(is_active)".
func exprLabel(e Expr) string {
	switch e.kind {
	case exprSubquery:
		name := "Subquery"
		if e.exists {
			name = "Exists"
		}
		if e.sub == nil {
			return name + "()"
		}
		return name + "(" + e.sub.model.Name() + ")"
	case exprNot:
		return "~" + exprLabel(*e.arg)
	case exprField:
		return "F(" + e.key + ")"
	case exprWrap:
		return "ExpressionWrapper(" + exprLabel(*e.arg) + ")"
	case exprCase:
		return "Case()"
	case exprValue:
		return "Value(" + formatCondValue(e.value) + ")"
	case exprLookup:
		return lookupLabel(e)
	case exprCond:
		return e.filter.String()
	case exprRawSQL:
		params, _ := e.value.([]any)
		items := make([]string, len(params))
		for i, p := range params {
			items[i] = formatCondValue(p)
		}
		return "RawSQL(" + e.key + ", (" + strings.Join(items, ", ") + "))"
	default:
		return "Expr"
	}
}

// formatCondValue renders a leaf value for Cond.String: strings are quoted, as
// Python's repr quotes them, and other values use their default format.
func formatCondValue(v any) string {
	if s, ok := v.(string); ok {
		return "'" + s + "'"
	}
	return fmt.Sprint(v)
}

// Pairs returns the alternating keys and values of c when c is a conjunction
// of key/value pairs, such as orm.Q("warm", true, "age__gt", 3): the
// counterpart of a Django lookup dict. It reports false for a negated, OR or
// nested condition, for one with an expression and for one with an error.
func (c Cond) Pairs() ([]any, bool) {
	if c.err != nil || c.negated || c.conn != connAnd {
		return nil, false
	}
	out := make([]any, 0, 2*len(c.children))
	for _, ch := range c.children {
		if ch.sub != nil || ch.expr != nil {
			return nil, false
		}
		out = append(out, ch.key, ch.value)
	}
	return out, true
}

// empty reports whether the condition has no children, so it restricts nothing.
func (c Cond) empty() bool { return len(c.children) == 0 }

// copy returns a Cond whose children slice is not shared with c.
func (c Cond) copy() Cond {
	out := c
	out.children = append([]condChild(nil), c.children...)
	return out
}

// combine joins a and b under conn the way Django's Q._combine does: an empty
// side yields the other side unchanged, and children that use the same
// connector are merged into one level.
func combine(conn connector, a, b Cond) Cond {
	switch {
	case a.err != nil:
		return a
	case b.err != nil:
		return b
	case b.empty():
		return a.copy()
	case a.empty():
		return b.copy()
	}
	out := Cond{conn: conn}
	out.add(a)
	out.add(b)
	return out
}

// add appends child to c. A child that is not negated and either uses c's
// connector or has a single child is merged into c instead of nested, which
// keeps the tree, and so the generated SQL, flat.
func (c *Cond) add(child Cond) {
	if child.err != nil && c.err == nil {
		c.err = child.err
	}
	if child.empty() {
		return
	}
	if !child.negated && (child.conn == c.conn || len(child.children) == 1) {
		c.children = append(c.children, child.children...)
		return
	}
	sub := child.copy()
	c.children = append(c.children, condChild{sub: &sub})
}

// parseConds turns the arguments of Filter, Exclude, Get, or Q into one AND
// condition. Each argument is a Cond, a boolean Expr, or a string key
// followed by its value. A value that is an iterator is read here, once, as
// Django reads a generator when the filter is built.
func parseConds(args []any) (Cond, error) {
	var out Cond
	for i := 0; i < len(args); i++ {
		switch a := args[i].(type) {
		case Cond:
			out.add(a)
		case *Cond:
			if a == nil {
				return Cond{}, errFilterArgs
			}
			out.add(*a)
		case Expr:
			out.children = append(out.children, condChild{expr: &a})
		case *Expr:
			if a == nil {
				return Cond{}, errFilterArgs
			}
			e := *a
			out.children = append(out.children, condChild{expr: &e})
		case string:
			if i+1 >= len(args) {
				return Cond{}, errFilterArgs
			}
			i++
			out.children = append(out.children, condChild{key: a, value: seqValues(args[i])})
		case map[string]any:
			return Cond{}, errors.New("orm: cannot parse keyword query as dict")
		default:
			return Cond{}, errFilterArgs
		}
	}
	return out, out.err
}

// condHas reports whether match holds for a part of c: an expression at any
// depth, or the value of a condition, of a lookup expression or of a When.
func condHas(c Cond, match func(v any) bool) bool {
	for _, ch := range c.children {
		switch {
		case ch.sub != nil:
			if condHas(*ch.sub, match) {
				return true
			}
		case ch.expr != nil:
			if exprHas(*ch.expr, match) {
				return true
			}
		default:
			if valueHas(ch.value, match) {
				return true
			}
		}
	}
	return false
}

// valueHas is condHas for the value of a condition, of a lookup expression
// or of a When. An expression is matched as an Expr value.
func valueHas(v any, match func(v any) bool) bool {
	switch x := v.(type) {
	case Expr:
		return exprHas(x, match)
	case *Expr:
		return x != nil && exprHas(*x, match)
	}
	return match(v)
}

// exprHas is condHas for e and the expressions, conditions and values in it.
func exprHas(e Expr, match func(v any) bool) bool {
	if match(e) || e.kind == exprLookup && valueHas(e.value, match) {
		return true
	}
	for _, x := range []*Expr{e.left, e.right, e.arg, e.def} {
		if x != nil && exprHas(*x, match) {
			return true
		}
	}
	for _, x := range e.args {
		if exprHas(x, match) {
			return true
		}
	}
	for _, w := range e.whens {
		if condHas(w.Cond, match) || valueHas(w.Then, match) {
			return true
		}
	}
	return e.filter != nil && condHas(*e.filter, match)
}

// isQuerySet reports whether v is a queryset.
func isQuerySet(v any) bool {
	_, ok := v.(AnyQuerySet)
	return ok
}

// isRawSQL reports whether v is a RawSQL expression.
func isRawSQL(v any) bool {
	e, ok := v.(Expr)
	return ok && e.kind == exprRawSQL
}

// seqValues returns the values of v as a slice when v is an iterator, an
// iter.Seq of any element type, such as the values of an "in" lookup. Any
// other value is returned as it is.
func seqValues(v any) any {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || rv.Kind() != reflect.Func || rv.IsNil() {
		return v
	}
	ft := rv.Type()
	if ft.NumIn() != 1 || ft.NumOut() != 0 {
		return v
	}
	yield := ft.In(0)
	if yield.Kind() != reflect.Func || yield.NumIn() != 1 || yield.NumOut() != 1 || yield.Out(0).Kind() != reflect.Bool {
		return v
	}
	out := reflect.MakeSlice(reflect.SliceOf(yield.In(0)), 0, 0)
	more := reflect.ValueOf(true)
	rv.Call([]reflect.Value{reflect.MakeFunc(yield, func(args []reflect.Value) []reflect.Value {
		out = reflect.Append(out, args[0])
		return []reflect.Value{more}
	})})
	return out.Interface()
}
