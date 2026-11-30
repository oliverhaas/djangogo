package orm

import "fmt"

// lookupFuncs maps the lookups that have a lookup expression to the name of
// its function, for the Go source and the label of an expression.
var lookupFuncs = map[string]string{
	lookupExact:       "Exact",
	lookupIExact:      "IExact",
	lookupGt:          "GreaterThan",
	lookupGte:         "GreaterThanOrEqual",
	lookupLt:          "LessThan",
	lookupLte:         "LessThanOrEqual",
	lookupIn:          "In",
	lookupContains:    "Contains",
	lookupIContains:   "IContains",
	lookupStartsWith:  "StartsWith",
	lookupIStartsWith: "IStartsWith",
	lookupEndsWith:    "EndsWith",
	lookupIEndsWith:   "IEndsWith",
	lookupRange:       "Range",
	lookupIsNull:      "IsNull",
	lookupRegex:       "Regex",
	lookupIRegex:      "IRegex",
	lookupHasKey:      "HasKey",
	lookupHasKeys:     "HasKeys",
	lookupHasAnyKeys:  "HasAnyKeys",
	lookupContainedBy: "ContainedBy",
}

// lookupExpression builds the lookup expression of lookup. lhs is a field
// key or an Expr, or another Go value as a literal; rhs is the value of the
// lookup as Filter takes it.
func lookupExpression(lookup string, lhs, rhs any) Expr {
	l := fieldOrExpr(lhs)
	e := Expr{kind: exprLookup, op: lookup, arg: &l}
	switch r := rhs.(type) {
	case Expr, Cond:
		x := toExpr(r)
		e.right = &x
	case *Expr:
		if r != nil {
			x := *r
			e.right = &x
		}
	default:
		e.value = rhs
	}
	return e
}

// lookupValue returns the value of the lookup expression e as Filter takes
// it.
func (e Expr) lookupValue() any {
	if e.right != nil {
		return *e.right
	}
	return e.value
}

// Exact returns whether lhs equals rhs, Django's Exact lookup as an
// expression. It and the other lookup expressions are the lookups of Filter
// as boolean expressions, the classes of django.db.models.lookups. lhs is a
// field key or an Expr, or another Go value as a literal. rhs is the value
// of the lookup as Filter takes it: an Expr, or a Go value, a string
// included, as a literal. A lookup expression is a condition of Filter,
// Exclude, Q and When, and a value of Annotate, OrderBy and the functions:
//
//	Filter(orm.GreaterThan("year", 1910))
//	Annotate("equal", orm.Exact("year", 1942))
//	Annotate("gte", orm.Q(orm.Exact("year", 1942)).Or(orm.Q(orm.GreaterThan("year", 1942))))
//	OrderBy(orm.LessThan("year", 1910), "year")
//	orm.When{Cond: orm.Q(orm.GreaterThan(orm.F("year"), 1900)), Then: orm.Value("20th")}
//
// Exact with a nil rhs tests for NULL, as Filter does.
func Exact(lhs, rhs any) Expr { return lookupExpression(lookupExact, lhs, rhs) }

// IExact returns whether lhs equals rhs ignoring case, Django's IExact.
func IExact(lhs, rhs any) Expr { return lookupExpression(lookupIExact, lhs, rhs) }

// GreaterThan returns whether lhs is greater than rhs, Django's GreaterThan.
func GreaterThan(lhs, rhs any) Expr { return lookupExpression(lookupGt, lhs, rhs) }

// GreaterThanOrEqual returns whether lhs is greater than or equal to rhs,
// Django's GreaterThanOrEqual.
func GreaterThanOrEqual(lhs, rhs any) Expr { return lookupExpression(lookupGte, lhs, rhs) }

// LessThan returns whether lhs is less than rhs, Django's LessThan.
func LessThan(lhs, rhs any) Expr { return lookupExpression(lookupLt, lhs, rhs) }

// LessThanOrEqual returns whether lhs is less than or equal to rhs, Django's
// LessThanOrEqual.
func LessThanOrEqual(lhs, rhs any) Expr { return lookupExpression(lookupLte, lhs, rhs) }

// In returns whether lhs is one of the values of rhs, a slice or a queryset,
// Django's In. An empty slice matches no row.
func In(lhs, rhs any) Expr { return lookupExpression(lookupIn, lhs, rhs) }

// Contains returns whether lhs contains rhs, Django's Contains. Of a JSON
// value it is Django's DataContains.
func Contains(lhs, rhs any) Expr { return lookupExpression(lookupContains, lhs, rhs) }

// IContains returns whether lhs contains rhs ignoring case, Django's
// IContains.
func IContains(lhs, rhs any) Expr { return lookupExpression(lookupIContains, lhs, rhs) }

// StartsWith returns whether lhs starts with rhs, Django's StartsWith.
func StartsWith(lhs, rhs any) Expr { return lookupExpression(lookupStartsWith, lhs, rhs) }

// IStartsWith returns whether lhs starts with rhs ignoring case, Django's
// IStartsWith.
func IStartsWith(lhs, rhs any) Expr { return lookupExpression(lookupIStartsWith, lhs, rhs) }

// EndsWith returns whether lhs ends with rhs, Django's EndsWith.
func EndsWith(lhs, rhs any) Expr { return lookupExpression(lookupEndsWith, lhs, rhs) }

// IEndsWith returns whether lhs ends with rhs ignoring case, Django's
// IEndsWith.
func IEndsWith(lhs, rhs any) Expr { return lookupExpression(lookupIEndsWith, lhs, rhs) }

// Range returns whether lhs lies between the two values of rhs, both
// included, Django's Range.
func Range(lhs, rhs any) Expr { return lookupExpression(lookupRange, lhs, rhs) }

// IsNull returns whether lhs is NULL when rhs is true, and whether it is not
// when rhs is false, Django's IsNull.
func IsNull(lhs any, rhs bool) Expr { return lookupExpression(lookupIsNull, lhs, rhs) }

// Regex returns whether lhs matches the regular expression rhs, Django's
// Regex.
func Regex(lhs, rhs any) Expr { return lookupExpression(lookupRegex, lhs, rhs) }

// IRegex returns whether lhs matches the regular expression rhs ignoring
// case, Django's IRegex.
func IRegex(lhs, rhs any) Expr { return lookupExpression(lookupIRegex, lhs, rhs) }

// HasKey returns whether the JSON object lhs has the key rhs, Django's
// HasKey.
func HasKey(lhs any, rhs string) Expr { return lookupExpression(lookupHasKey, lhs, rhs) }

// HasKeys returns whether the JSON object lhs has all the keys of rhs,
// Django's HasKeys.
func HasKeys(lhs any, rhs []string) Expr { return lookupExpression(lookupHasKeys, lhs, rhs) }

// HasAnyKeys returns whether the JSON object lhs has any of the keys of rhs,
// Django's HasAnyKeys.
func HasAnyKeys(lhs any, rhs []string) Expr { return lookupExpression(lookupHasAnyKeys, lhs, rhs) }

// ContainedBy returns whether the JSON value rhs contains lhs, Django's
// ContainedBy.
func ContainedBy(lhs, rhs any) Expr { return lookupExpression(lookupContainedBy, lhs, rhs) }

// condExpr returns the condition c as a boolean expression, which Annotate
// and the functions take for a Cond, as Django resolves a Q.
func condExpr(c Cond) Expr { return Expr{kind: exprCond, filter: &c} }

// lookupWhere resolves the lookup expression e to the condition it tests.
func (c *compiler) lookupWhere(e Expr) (*whereNode, error) {
	lhs, err := c.resolveExpr(*e.arg)
	if err != nil {
		return nil, err
	}
	field := annotationField(lhs)
	if col, ok := lhs.(colNode); ok && col.field != nil {
		field = col.field
	}
	pred, err := c.buildPredicate(e.op, lhs, field, e.lookupValue(), nil)
	if err != nil {
		return nil, err
	}
	return &whereNode{conn: connAnd, children: []whereChild{{pred: pred}}}, nil
}

// condValue returns the condition where as a boolean value: TRUE or FALSE
// when it is known to match every row or none, as Django selects a
// FullResultSet or an EmptyResultSet, and else the parenthesized condition.
func condValue(where *whereNode, match matchKind) sqlNode {
	switch match {
	case matchAll:
		return paramNode{value: true, literal: true}
	case matchNone:
		return paramNode{value: false, literal: true}
	}
	return condNode{where: where, paren: true}
}

// lookupLabel names the lookup expression e in the form of Django's repr,
// such as "Exact(F(year), 1942)".
func lookupLabel(e Expr) string {
	rhs := formatCondValue(e.value)
	if e.right != nil {
		rhs = exprLabel(*e.right)
	}
	return fmt.Sprintf("%s(%s, %s)", lookupFuncs[e.op], exprLabel(*e.arg), rhs)
}
