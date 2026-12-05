package orm

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// compiler turns one query into SQL. Compiling has two phases. The first
// resolves keys into columns, which creates the joins and settles their types;
// the second renders the statement in textual order, binding arguments as they
// are written. The split is needed because a join created late (by an ORDER BY
// key, for example) appears early in the text, in the FROM clause.
type compiler struct {
	q     *query
	d     Dialect
	joins *joinSet
	// annots holds the resolved annotations by name; annotNames keeps their
	// order. resolved is the number of the query's annotations resolved so
	// far.
	annots     map[string]sqlNode
	annotNames []string
	resolved   int
	// aliases holds the names whose latest annotation is one of Alias,
	// which the rows do not select.
	aliases map[string]bool
	// annotKinds holds the kinds of the annotations that resolveAnnotations
	// resolved, by name, as annotationKind gives them.
	annotKinds map[string]Kind
	// used collects the joins touched while one filter condition is resolved.
	used []*join
	// reuse tracks multi-valued joins reusable within the current Filter call;
	// nil outside Filter/Exclude (OrderBy, Values, Annotate, SelectRelated).
	reuse map[*join]bool
	// noSplit keeps a negated condition across a multi-valued relation a
	// join, as Django's split_subq=False does for the condition of an
	// aggregate's Filter.
	noSplit bool
	// keepJoinTypes keeps the type of each join while the condition of a
	// filtered relation is resolved, as Django's update_join_types=False.
	keepJoinTypes bool
	// joinErr is the first error of the condition of a filtered relation,
	// which is resolved when its join is created; column reports it.
	joinErr error
	// where, having and qualify are the resolved filter conditions:
	// qualify holds those against windows, which filter the rows of the
	// query after they are computed.
	where, having, qualify *whereNode
	// empty reports that the filters can match no row. The statement builders
	// then return errEmptyResultSet, after they validated the rest of the query.
	empty bool
	// m2mPrefetchCol is the column of the foreign key of the through model
	// to the parent in an M2M prefetch query, which rowsStmt selects and a
	// sliced prefetch partitions by.
	m2mPrefetchCol *colNode
	// parent is the compiler of the query that this one is a subquery of, nil
	// for a query of its own. outerRefs are the references to it, which a
	// GROUP BY of the parent needs.
	parent    *compiler
	outerRefs []outerRef
	// groupKeys are the resolved valuesSpec.groupKeys.
	groupKeys []sqlNode
	// zone is the current time zone of the query, query.zone, which a
	// subquery takes from its parent. Nil is UTC.
	zone *time.Location
	// extras holds the resolved Select columns of Extra by name, and
	// extraNames their names in order.
	extras     map[string]sqlNode
	extraNames []string
}

// compile runs the first phase for q: it resolves the annotations and the
// filters in call order.
func (q *query) compile() (*compiler, error) { return q.compileIn(nil) }

// compileIn runs the first phase for q as a subquery of the query of parent,
// whose fields OuterRef reads, or for a query of its own when parent is nil.
// The tables of a subquery take aliases with the prefix after the one of
// parent.
func (q *query) compileIn(parent *compiler) (*compiler, error) {
	if q.err != nil {
		return nil, q.err
	}
	js := newJoinSet(q.model)
	zone := q.zone
	if parent != nil {
		js = newSubqueryJoinSet(q.model, nextAliasPrefix(parent.joins.aliasPrefix), 0)
		zone = parent.zone
	}
	c := &compiler{
		q:      q,
		d:      q.db.Dialect(),
		joins:  js,
		annots: make(map[string]sqlNode, len(q.annotations)),
		parent: parent,
		zone:   zone,
	}
	js.onFiltered = c.resolveFilteredJoin
	if err := c.addFilters(); err != nil {
		return nil, err
	}
	if q.prefetchSlice != nil && !c.empty {
		if err := c.addPrefetchSlice(); err != nil {
			return nil, err
		}
	}
	if err := c.resolveAnnotations(len(q.filters), len(q.merges)); err != nil {
		return nil, err
	}
	if err := c.resolveExtra(); err != nil {
		return nil, err
	}
	if q.values != nil && q.values.groups {
		for _, key := range q.values.groupKeys {
			n, err := c.resolveExpr(F(key))
			if err != nil {
				return nil, err
			}
			c.groupKeys = append(c.groupKeys, n)
		}
	}
	// A limit of zero rows matches nothing, whatever the filters say.
	c.empty = c.empty || q.limit == 0
	return c, nil
}

// resolveAnnotations resolves the annotations that were added before the
// given numbers of Filter and Exclude calls and of merges by And, Or and
// Xor, and are not resolved yet. An annotation of a name that is annotated
// already replaces the earlier one in its place, and reads it by that name,
// as Django's annotate does.
func (c *compiler) resolveAnnotations(filters, merges int) error {
	for _, a := range c.q.annotations[c.resolved:] {
		if a.filters > filters || a.merges > merges {
			return nil
		}
		n, err := c.resolveExpr(a.expr)
		if err != nil {
			return err
		}
		if _, ok := c.annots[a.name]; !ok {
			c.annotNames = append(c.annotNames, a.name)
		}
		if c.annotKinds == nil {
			c.annotKinds = map[string]Kind{}
		}
		c.annotKinds[a.name] = c.annotationKind(a.expr, n)
		c.annots[a.name] = n
		if !a.alias {
			if err := c.checkOutputType(n); err != nil {
				return err
			}
		}
		if a.alias {
			if c.aliases == nil {
				c.aliases = map[string]bool{}
			}
			c.aliases[a.name] = true
		} else {
			delete(c.aliases, a.name)
		}
		c.resolved++
	}
	return nil
}

// selectedAnnots returns the names of names that the rows select: all but
// those of Alias.
func (c *compiler) selectedAnnots(names []string) []string {
	if len(c.aliases) == 0 {
		return names
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !c.aliases[name] {
			out = append(out, name)
		}
	}
	return out
}

// column returns the column a resolved path ends on, joining the tables on
// the way. The error is one of the condition of a filtered relation that a
// new join follows.
func (c *compiler) column(p fieldPath) (colNode, error) {
	joins := c.joins.setup(p.hops, c.reuse)
	c.used = append(c.used, joins...)
	j := c.joins.base
	if len(joins) > 0 {
		j = joins[len(joins)-1]
	}
	c.used = append(c.used, c.joins.reserve(j, p.trimmed, c.reuse)...)
	if c.joinErr != nil {
		return colNode{}, c.joinErr
	}
	if j == c.joins.base {
		if v := c.q.against[p.field]; v != nil {
			return colNode{join: j, field: p.field, value: v}, nil
		}
	}
	return c.fieldColumn(j, p.field), nil
}

// baseColumn returns field f of the query's own table.
func (c *compiler) baseColumn(f *Field) colNode {
	return c.fieldColumn(c.joins.base, f)
}

// fieldColumn returns the column of f read from the table of j, joining
// the tables of joinSet.fieldColumn.
func (c *compiler) fieldColumn(j *join, f *Field) colNode {
	col, joins := c.joins.fieldColumn(j, f, c.reuse)
	c.used = append(c.used, joins...)
	return col
}

// resolveExpr binds an expression to the query: field references become
// columns (or the annotation of that name) and literals become parameters.
func (c *compiler) resolveExpr(e Expr) (sqlNode, error) {
	if e.err != nil {
		return nil, e.err
	}
	if e.kind == exprFilteredRelation {
		return nil, errors.New("orm: FilteredRelation is only valid in Annotate and Alias")
	}
	if e.kind == exprOrderBy {
		return nil, errOrderByExpr
	}
	if e.distinct && e.kind != exprAggregate {
		return nil, errors.New("orm: Distinct applies to aggregates only")
	}
	if e.filter != nil && e.kind != exprAggregate && e.kind != exprCond {
		return nil, errors.New("orm: Filter applies to aggregates only")
	}
	if e.def != nil && e.kind != exprCase && e.kind != exprAggregate &&
		(e.kind != exprWindowFunc || (e.fn != fnLag && e.fn != fnLead)) {
		return nil, errors.New("orm: Default applies to Case, aggregates, Lag and Lead only")
	}
	if e.order != nil && e.kind != exprAggregate && e.kind != exprWindow {
		return nil, errors.New("orm: OrderBy applies to aggregates and windows only")
	}
	if (e.partition != nil || e.frame != nil) && e.kind != exprWindow {
		return nil, errors.New("orm: PartitionBy and Frame apply to windows only")
	}
	if e.hasOutput && e.kind != exprRawSQL && (e.kind != exprCall || !slices.Contains([]string{fnFunc, fnTrunc, fnTruncDate, fnTruncTime}, e.fn)) {
		return nil, errors.New("orm: Output applies to Func, RawSQL and the Trunc functions only")
	}
	if e.setReturning && (e.kind != exprCall || e.fn != fnFunc) {
		return nil, errors.New("orm: SetReturning applies to Func only")
	}
	if e.zone != nil && (e.kind != exprCall || !slices.Contains([]string{fnExtract, fnTrunc, fnTruncDate, fnTruncTime}, e.fn)) {
		return nil, errors.New("orm: In applies to Extract and Trunc only")
	}
	switch e.kind {
	case exprField:
		if n, ok := c.annots[e.key]; ok {
			return n, nil
		}
		if n, ok, err := c.annotationTransform(e.key); ok || err != nil {
			return n, err
		}
		p, err := resolveFieldPath(c.q.model, e.key, c.pathNames())
		if err != nil {
			return nil, err
		}
		return c.keyNode(p)
	case exprValue:
		switch e.value.(type) {
		case Decimal, Date, Time, UUID:
			// Keep the Go type, which gives the type of the value. The
			// driver binds it by its Value method.
			return paramNode{value: e.value, literal: true}, nil
		}
		v, err := plainValue(c.q.db.Registry(), nil, e.value)
		if err != nil {
			return nil, err
		}
		return paramNode{value: v, literal: v != nil}, nil
	case exprBinary:
		left, err := c.resolveExpr(*e.left)
		if err != nil {
			return nil, err
		}
		right, err := c.resolveExpr(*e.right)
		if err != nil {
			return nil, err
		}
		n := binaryNode{op: e.op, left: left, right: right}
		if err := c.setTemporalTemplate(&n); err != nil {
			return nil, err
		}
		return n, nil
	case exprAggregate:
		return c.resolveAggregate(e)
	case exprFunc:
		arg, err := c.resolveExpr(*e.arg)
		if err != nil {
			return nil, err
		}
		typ := arg.vtype()
		switch {
		case e.typed:
			typ = fieldValueType(&Field{Kind: e.output})
		case e.numeric:
			typ = numericType(typ)
		}
		return funcNode{fn: e.fn, arg: arg, typ: typ}, nil
	case exprNode:
		return e.node, nil
	case exprCall:
		if e.fn == fnFunc {
			return c.resolveFunc(e)
		}
		return c.resolveCall(e)
	case exprRawSQL:
		return c.resolveRawSQL(e)
	case exprCast:
		arg, err := c.resolveExpr(*e.arg)
		if err != nil {
			return nil, err
		}
		return convertNode{inner: arg, to: e.castTo, input: valueKind(arg.vtype())}, nil
	case exprWrap:
		var arg sqlNode
		var err error
		if e.castTo.Kind == KindJSON && e.arg.kind == exprValue {
			// A nil value is JSON null, not SQL NULL, as Django's
			// Value(None, JSONField()).
			arg = paramNode{value: "null"}
			if e.arg.value != nil {
				arg, err = c.prepValue(jsonField, e.arg.value, nil)
			}
		} else {
			arg, err = c.resolveExpr(*e.arg)
		}
		if err != nil {
			return nil, err
		}
		// Django groups by the wrapper of a condition as a whole, since the
		// condition, a WhereNode, is no expression.
		_, cond := arg.(condNode)
		return typedNode{node: arg, typ: fieldValueType(e.castTo), whole: cond && e.arg.kind == exprCond}, nil
	case exprCase:
		return c.resolveCase(e)
	case exprLookup:
		where, err := c.lookupWhere(e)
		if err != nil {
			return nil, err
		}
		return condValue(where, where.simplify()), nil
	case exprCond:
		where, match, err := c.condition(e.filter)
		if err != nil {
			return nil, err
		}
		return condValue(where, match), nil
	case exprNot:
		arg, err := c.resolveExpr(*e.arg)
		if err != nil {
			return nil, err
		}
		if arg.vtype() != typeBool {
			return nil, errNegateNonConditional
		}
		return notNode{inner: arg}, nil
	case exprSubquery:
		return c.resolveSubquery(e)
	case exprOuterRef:
		return c.resolveOuterRef(e)
	case exprWindow:
		return c.resolveWindow(e)
	case exprWindowFunc:
		return nil, fmt.Errorf("orm: %s is only valid as the source of a Window", windowFuncName(e.fn))
	case exprKeyTransform:
		arg, err := c.resolveExpr(*e.arg)
		if err != nil {
			return nil, err
		}
		return c.keyTransform(arg, e.key, e.typed)
	case exprStar:
		return nil, errors.New(`orm: "*" is only valid as the argument of Count`)
	default:
		return nil, errors.New("orm: empty expression")
	}
}

// errNegateNonConditional refuses the negation of an expression that is not
// boolean, as Django's NegatedExpression does.
var errNegateNonConditional = errors.New("orm: cannot negate non-conditional expressions")

// setTemporalTemplate gives n the SQL of the dialect for the combination of a
// duration with a value of another type, or for the difference of two dates,
// two datetimes or two times of day, as Django's CombinedExpression becomes a
// DurationExpression or a TemporalSubtraction. A side of unknown type counts
// as another type than a duration. On a dialect whose duration arithmetic is
// a function, a product or a quotient of a duration with a value that is not
// a number is an error, as in Django's DurationExpression.as_sqlite.
func (c *compiler) setTemporalTemplate(n *binaryNode) error {
	td, ok := c.d.(TemporalDialect)
	if !ok {
		return nil
	}
	left, right := n.left.vtype(), n.right.vtype()
	switch {
	case (left == typeDuration || right == typeDuration) && left != right:
		tmpl, err := td.DurationSQL(n.op)
		if err != nil || tmpl == "" {
			return err
		}
		numeric := func(t valueType) bool {
			return t == typeInt || t == typeFloat || t == typeDecimal || t == typeDuration
		}
		if (n.op == "*" || n.op == "/") && left != typeUnknown && right != typeUnknown &&
			(!numeric(left) || !numeric(right)) {
			return fmt.Errorf("orm: invalid arguments for operator %s", n.op)
		}
		n.tmpl = tmpl
	case n.op == "-" && left == right && (left == typeDate || left == typeTime || left == typeTimeOfDay):
		n.tmpl = td.SubtractTemporalSQL(valueKind(left))
	}
	return nil
}

// combinedType returns the type of left op right by Django's table of
// combinations (_connector_combinations): numbers of one type, an integer
// with a float or a decimal, the bitwise operators on integers, two
// durations, and the dates, times of day and durations of temporalResult.
// ok is false for a combination that the table does not hold, such as text
// and a date, or a float and a decimal.
func combinedType(op string, left, right valueType) (valueType, bool) {
	if t, ok := temporalResult(op, left, right); ok {
		return t, true
	}
	numeric := func(t valueType) bool { return t == typeInt || t == typeFloat || t == typeDecimal }
	switch op {
	case "+", "-", "*", "/", "%":
		switch {
		case left == right && numeric(left):
			return left, true
		case left == typeDuration && right == typeDuration && (op == "+" || op == "-"):
			return typeDuration, true
		case left == typeInt && numeric(right):
			return right, true
		case right == typeInt && numeric(left):
			return left, true
		}
	case opPow:
		if left == right && numeric(left) {
			return left, true
		}
	case "&", "|", opBitXor, opShiftLeft, opShiftRight:
		if left == typeInt && right == typeInt {
			return typeInt, true
		}
	}
	return typeUnknown, false
}

// checkOutputType returns Django's FieldError for an arithmetic expression
// of n whose operand types combinedType does not combine. Django resolves
// the type of an expression where the query reads its value, a selected
// annotation or an aggregate, and not in an update or a filter. An operand
// of unknown type, such as Value(nil), passes. An ExpressionWrapper or a
// Cast sets the type and ends the search.
func (c *compiler) checkOutputType(n sqlNode) error {
	switch n := n.(type) {
	case binaryNode:
		for _, side := range []sqlNode{n.left, n.right} {
			if err := c.checkOutputType(side); err != nil {
				return err
			}
		}
		left, right := n.left.vtype(), n.right.vtype()
		if left == typeUnknown || right == typeUnknown {
			return nil
		}
		if _, ok := combinedType(n.op, left, right); ok {
			return nil
		}
		return &FieldError{Model: c.q.model.Name(), Message: fmt.Sprintf(
			"Cannot infer type of '%s' expression involving these types: %s, %s. You must set output_field.",
			n.op, outputClass(n.left), outputClass(n.right))}
	case aggNode:
		// An aggregate other than Count takes the type of its argument.
		if n.arg != nil && n.fn != "COUNT" {
			return c.checkOutputType(n.arg)
		}
	}
	return nil
}

// outputClass returns the name of the Django field class of the value of n
// for the message of checkOutputType: the class of the field of a column or
// of the argument of Sum, Min or Max, and otherwise the class that Django
// gives a value of the type, such as IntegerField for an integer and
// CharField for text.
func outputClass(n sqlNode) string {
	switch n := n.(type) {
	case colNode:
		if n.field.Rel == nil {
			return n.field.Kind.FieldClassName()
		}
	case aggNode:
		if n.arg != nil && (n.fn == "SUM" || n.fn == "MIN" || n.fn == "MAX") {
			return outputClass(n.arg)
		}
	}
	switch t := n.vtype(); t {
	case typeInt:
		return "IntegerField"
	case typeString:
		return "CharField"
	default:
		return valueKind(t).FieldClassName()
	}
}

// errStarFilter refuses Count("*") with a filter, as Django does.
var errStarFilter = errors.New("orm: Star cannot be used with filter. Please specify a field.") //nolint:revive,staticcheck // Django's message

// resolveAggregate binds an aggregate call. An aggregate of an aggregate is
// refused here; Aggregate computes one over an annotated queryset through a
// subquery instead. An aggregate with a Default is COALESCE(aggregate,
// default) with the type of the aggregate, as Django wraps it in Coalesce.
func (c *compiler) resolveAggregate(e Expr) (sqlNode, error) {
	if err := checkAggregate(e); err != nil {
		return nil, err
	}
	if e.arg.kind == exprStar {
		if err := checkStar(e); err != nil {
			return nil, err
		}
		return c.aggregateDefault(e, aggNode{fn: e.fn})
	}
	arg, err := c.resolveExpr(*e.arg)
	if err != nil {
		return nil, err
	}
	if arg.aggregate() {
		return nil, c.aggregateOfAggregate(e)
	}
	if err := c.checkTextDateAggregate(e.fn, arg); err != nil {
		return nil, err
	}
	agg := aggNode{fn: e.fn, arg: arg, distinct: e.distinct}
	if agg.extra, err = c.resolveAggregateArgs(e); err != nil {
		return nil, err
	}
	if agg.order, err = c.aggregateOrder(e.order); err != nil {
		return nil, err
	}
	var n sqlNode = agg
	where, match, err := c.condition(e.filter)
	switch {
	case err != nil:
		return nil, err
	case match == matchNone:
		n = emptyAggNode{agg: agg}
	case match == matchSome:
		agg.filter = condNode{where: where}
		n = agg
	}
	return c.aggregateDefault(e, n)
}

// errTextDateAggregate is the error of Sum, Avg, StdDev or Variance of a date,
// a time or a datetime on SQLite.
var errTextDateAggregate = errors.New("orm: You cannot use Sum, Avg, StdDev, and Variance aggregations on date/time fields in sqlite3 since date/time is saved as text.") //nolint:revive,staticcheck // The texts are Django's messages.

// checkTextDateAggregate refuses Sum, Avg, StdDev and Variance of a date, a
// time or a datetime on SQLite, as Django's check_expression_support does.
// SQLite stores these values as text, so the result would have no meaning.
func (c *compiler) checkTextDateAggregate(fn string, arg sqlNode) error {
	if c.d.Name() != "sqlite" {
		return nil
	}
	switch fn {
	case "SUM", "AVG", "STDDEV_POP", "STDDEV_SAMP", "VAR_POP", "VAR_SAMP":
	default:
		return nil
	}
	switch arg.vtype() {
	case typeDate, typeTime, typeTimeOfDay:
		return errTextDateAggregate
	}
	return nil
}

// checkStar refuses an aggregate of "*" other than a plain Count.
func checkStar(e Expr) error {
	if e.filter != nil {
		return errStarFilter
	}
	if e.fn != "COUNT" || e.distinct {
		return errors.New(`orm: "*" is only valid as the argument of a plain Count`)
	}
	return nil
}

// checkAggregate refuses what Django's Aggregate.__init__ refuses: a Default
// of Count, Distinct on an aggregate other than Count, Sum, Avg and
// StringAgg, and an OrderBy of an aggregate other than StringAgg.
func checkAggregate(e Expr) error {
	name := aggregateName(e.fn)
	switch {
	case e.def != nil && e.fn == "COUNT":
		return fmt.Errorf("orm: %s does not allow default", name)
	case e.distinct && !slices.Contains([]string{"COUNT", "SUM", "AVG", fnStringAgg}, e.fn):
		return fmt.Errorf("orm: %s does not allow distinct", name)
	case len(e.order) > 0 && e.fn != fnStringAgg:
		return fmt.Errorf("orm: %s does not allow order_by", name)
	}
	return nil
}

// aggregateOfAggregate returns the error of an aggregate whose argument holds
// an aggregate, in Django's wording: Cannot compute Avg('n'): 'n' is an
// aggregate.
func (c *compiler) aggregateOfAggregate(e Expr) error {
	name := "its argument"
	if e.arg.kind == exprField {
		name = "'" + e.arg.key + "'"
	}
	return &FieldError{
		Model:   c.q.model.Name(),
		Message: fmt.Sprintf("cannot compute %s(%s): %s is an aggregate", aggregateName(e.fn), name, name),
	}
}

// resolveAggregateArgs binds the arguments of an aggregate after the first:
// the delimiter of a StringAgg. SQLite takes DISTINCT only in an aggregate of
// one argument, and Django refuses it there.
func (c *compiler) resolveAggregateArgs(e Expr) ([]sqlNode, error) {
	if len(e.args) == 0 {
		return nil, nil
	}
	if e.distinct && c.d.Name() == "sqlite" {
		return nil, fmt.Errorf("orm: %s does not support distinct with multiple expressions on this database backend",
			aggregateName(e.fn))
	}
	out := make([]sqlNode, len(e.args))
	for i, a := range e.args {
		n, err := c.resolveExpr(a)
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

// aggregateOrder binds the terms of an aggregate's OrderBy, Django's
// AggregateOrderBy: a key, "-" and a key, an Expr or an OrderExpr. A key is
// the column or annotation it names; the default ordering of a related model
// does not apply.
func (c *compiler) aggregateOrder(terms []any) ([]orderItem, error) {
	if len(terms) == 0 {
		return nil, nil
	}
	parsed, err := parseOrderArgs(terms)
	if err != nil {
		return nil, err
	}
	out := make([]orderItem, len(parsed))
	for i, t := range parsed {
		x := F(t.key)
		if t.expr != nil {
			x = *t.expr
		} else if t.random {
			return nil, errors.New(`orm: "?" cannot order the values of an aggregate`)
		}
		n, err := c.resolveExpr(x)
		if err != nil {
			return nil, err
		}
		out[i] = orderItem{node: n, desc: t.desc, nullsFirst: t.nullsFirst, nullsLast: t.nullsLast}
	}
	return out, nil
}

// aggregateDefault returns the aggregate n of e, wrapped in COALESCE with the
// Default of e when it has one.
func (c *compiler) aggregateDefault(e Expr, n sqlNode) (sqlNode, error) {
	if e.def == nil {
		return n, nil
	}
	d, err := c.resolveExpr(*e.def)
	if err != nil {
		return nil, err
	}
	return typedNode{node: callNode{fn: "COALESCE", args: []sqlNode{n, d}}, typ: n.vtype()}, nil
}

// condition resolves the condition of an aggregate's Filter or of a When and
// reports what it is known to match. A condition that every row meets leaves
// an aggregate plain, and one that no row meets makes it the value of the
// aggregate over no rows, as Django compiles AggregateFilter. The condition
// reuses any join of the query, and the joins it needs become LEFT OUTER, so
// that it removes no row of the query. A negated condition across a
// multi-valued relation stays a join. Django's Q.resolve_expression does both.
func (c *compiler) condition(cond *Cond) (*whereNode, matchKind, error) {
	if cond == nil {
		return nil, matchAll, nil
	}
	if cond.err != nil {
		return nil, matchSome, cond.err
	}
	reuse, used, noSplit, keep := c.reuse, c.used, c.noSplit, c.keepJoinTypes
	c.reuse, c.used, c.noSplit, c.keepJoinTypes = nil, nil, true, false
	where, inner, err := c.addQ(*cond, false, false)
	c.reuse, c.used, c.noSplit, c.keepJoinTypes = reuse, used, noSplit, keep
	if err != nil {
		return nil, matchSome, err
	}
	c.joins.promote(inner)
	return where, where.simplify(), nil
}

// selectItem is one entry of a SELECT list, with an optional output alias.
type selectItem struct {
	node  sqlNode
	alias string
}

// orderItem is one resolved ORDER BY term. alias is set when the term is a
// selected expression, which is then ordered by its position in the SELECT
// list. pos is the 1-based position of the column that orders a combined
// query, 0 for any other term.
type orderItem struct {
	node       sqlNode
	alias      string
	pos        int
	desc       bool
	random     bool
	nullsFirst bool
	nullsLast  bool
}

// selectStmt is a resolved SELECT statement, ready to render.
type selectStmt struct {
	c        *compiler
	items    []selectItem
	distinct bool
	// distinctOn are the expressions of DISTINCT ON (...), written when
	// distinct is set.
	distinctOn []sqlNode
	groupBy    []sqlNode
	order      []orderItem
	limit      int // -1 means no limit
	offset     int
	// forUpdate locks the rows with the options of lock, and lockOf are
	// the aliases of the tables of LockOf.
	forUpdate bool
	lock      lockConfig
	lockOf    []string
	// parts are the statements of the queries that a combined query
	// combines with the set operator op, such as "UNION ALL". items are
	// then those of the first part.
	parts []*selectStmt
	op    string
	// never writes a condition that no row meets in place of the WHERE
	// clause: the statement of a combined query that matches no row, which
	// the statement of a sliced union keeps.
	never bool
	// visible, when set, is the count of leading items that the statement
	// returns: it selects them from itself as a derived table.
	visible int
}

// build assembles the SELECT of items with the query's DISTINCT, GROUP BY,
// slice, and locking. The ordering is included when ordered is set; a
// statement whose row order cannot matter leaves it out.
func (c *compiler) build(items []selectItem, ordered bool) (*selectStmt, error) {
	s := &selectStmt{
		c:         c,
		items:     items,
		distinct:  c.q.distinct,
		limit:     c.q.limit,
		offset:    c.q.offset,
		forUpdate: c.q.forUpdate,
		lock:      c.q.lock,
	}
	if ordered {
		order, err := c.resolveOrder(items)
		if err != nil {
			return nil, err
		}
		s.order = order
		if s.distinct && len(c.q.distinctFields) == 0 {
			s.items = c.withOrderColumns(s.items, order)
			s.orderByPosition()
		}
	}
	if s.distinct && len(c.q.distinctFields) > 0 {
		on, err := c.distinctOn(s.items)
		if err != nil {
			return nil, err
		}
		s.distinctOn = on
	}
	s.groupBy = c.groupBy(s.items, s.order)
	if s.distinctOn != nil && s.groupBy != nil {
		return nil, errors.New("orm: annotate() + distinct(fields) is not implemented")
	}
	return s, nil
}

// selectableNames returns the names of the annotations that the rows
// select, which are not those of Alias, and of the filtered relations: the
// choices of an error about a field that the rows cannot select.
func (c *compiler) selectableNames() []string {
	var out []string
	for _, a := range c.q.annotations {
		if !a.alias && !slices.Contains(out, a.name) {
			out = append(out, a.name)
		}
	}
	for _, fr := range c.q.filtered {
		out = append(out, fr.name)
	}
	return out
}

// distinctOn resolves the fields of Distinct(fields...) for the statement
// that selects items, as Django's get_distinct does. A field is a key, which
// can span relations and end in transforms, and a relation stands for its
// key column. An annotation that items select is written by its alias, and
// any other annotation as its expression. An annotation of Alias is no
// field, as in Django.
func (c *compiler) distinctOn(items []selectItem) ([]sqlNode, error) {
	if !dialectFeatures(c.d).DistinctOnFields {
		return nil, errors.New("orm: DISTINCT ON fields is not supported by this database backend")
	}
	out := make([]sqlNode, 0, len(c.q.distinctFields))
	for _, name := range c.q.distinctFields {
		if slices.ContainsFunc(c.q.annotations, func(a annotation) bool { return a.alias && a.name == name }) {
			return nil, &FieldError{
				Model: c.q.model.Name(),
				Message: "cannot resolve keyword '" + name + "' into field. Choices are: " +
					fieldChoices(c.q.model, c.selectableNames()),
			}
		}
		if n, ok := c.annots[name]; ok && slices.ContainsFunc(items, func(it selectItem) bool { return it.alias == name }) {
			out = append(out, refNode{alias: name, typ: n.vtype()})
			continue
		}
		n, err := c.resolveExpr(F(name))
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// resolveOrder resolves the ORDER BY terms. A term is an annotation name, a
// field key, which may span relations, or an expression. A relation addressed
// by its attribute name (not "<attr>_id") inherits the target model's default
// ordering, as in Django. An expression is ordered by once: its first term
// wins, because a later one could never matter.
func (c *compiler) resolveOrder(items []selectItem) ([]orderItem, error) {
	selected := make(map[string]string, 2*len(items))
	for _, it := range items {
		if it.alias != "" {
			selected[it.alias] = it.alias
			if key := selectedExprKey(c.d, it.node); selected[key] == "" {
				selected[key] = it.alias
			}
		}
	}
	terms := c.q.effectiveOrders()
	out := make([]orderItem, 0, len(terms))
	seen := make(map[string]bool, len(terms))
	stack := map[*Model]bool{}
	for _, t := range terms {
		var err error
		out, err = c.appendOrderTerm(out, t, selected, seen, stack)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// selectedExprKey returns the key under which resolveOrder records the
// expression of a selected item with an alias, apart from the alias itself.
func selectedExprKey(d Dialect, n sqlNode) string { return "expr " + nodeKey(d, n) }

// appendOrderTerm resolves one orderTerm, expanding a related model's default
// Meta.Ordering when the key ends on a relation attribute rather than its "_id"
// column. selected maps the alias of each selected item that has one, and the
// selectedExprKey of its expression, to the alias: a term on a selected
// expression is ordered by its position, as in Django. stack
// tracks the models on the active expansion chain, while sibling branches
// can reference the same model: a default ordering that reaches a model of
// the chain again would expand without end, and fails with Django's
// FieldError.
func (c *compiler) appendOrderTerm(out []orderItem, t orderTerm, selected map[string]string, seen map[string]bool, stack map[*Model]bool) ([]orderItem, error) {
	if t.random {
		return append(out, orderItem{random: true}), nil
	}
	if t.expr != nil {
		return c.appendOrderExpr(out, t, selected, seen)
	}
	item := orderItem{desc: t.desc}
	// An annotation is identified by its name: two of them may differ
	// only in a bound value, which the SQL text does not show.
	key := "annotation " + t.key
	if n, ok := c.annots[t.key]; ok {
		item.node = n
		if selected[t.key] != "" {
			item.alias = t.key
		}
	} else if t.extra && strings.Contains(t.key, ".") {
		item.node = c.extraOrderNode(t.key)
		key = nodeKey(c.d, item.node)
	} else if n, ok := c.extras[t.key]; ok {
		// A Select column of Extra is ordered by its alias when the
		// statement selects it, and by its SQL otherwise.
		item.node = n
		key = "extra " + t.key
		if selected[t.key] != "" {
			item.alias = t.key
		}
	} else if n, ok, err := c.annotationTransform(t.key); ok || err != nil {
		if err != nil {
			return nil, err
		}
		item.node = n
		key = nodeKey(c.d, n)
	} else {
		p, err := resolveFieldPath(c.q.model, t.key, c.pathNames())
		if err != nil {
			return nil, err
		}
		if target := relatedOrderingTarget(t.key, p); target != nil {
			if stack[target] {
				return nil, &FieldError{Model: c.q.model.Name(), Message: "Infinite loop caused by ordering."}
			}
			stack[target] = true
			for _, sub := range target.ordering {
				out, err = c.appendOrderTerm(out, relatedOrderTerm(t, sub), selected, seen, stack)
				if err != nil {
					delete(stack, target)
					return nil, err
				}
			}
			delete(stack, target)
			return out, nil
		}
		item.node, err = c.keyNode(p)
		if err != nil {
			return nil, err
		}
		key = nodeKey(c.d, item.node)
		item.alias = selected[selectedExprKey(c.d, item.node)]
	}
	if seen[key] {
		return out, nil
	}
	seen[key] = true
	return append(out, item), nil
}

// annotationTransform resolves a key that names an annotation followed by
// transforms of its value, such as "sum_pages__mod100", as Django's
// names_to_path reads an annotation as a field. It reports false for a key
// that does not start with an annotation or goes on with a name that is not a
// transform, so that the key resolves as a field path.
func (c *compiler) annotationTransform(key string) (sqlNode, bool, error) {
	parts := strings.Split(key, lookupSep)
	for i := len(parts) - 1; i >= 1; i-- {
		name := strings.Join(parts[:i], lookupSep)
		n, ok := c.annots[name]
		if !ok {
			continue
		}
		kind := c.annotKind(name, n)
		if !validTransforms(kind, parts[i:]) {
			return nil, false, nil
		}
		for _, t := range parts[i:] {
			var err error
			if n, err = c.transform(n, kind, t); err != nil {
				return nil, true, err
			}
			kind = outputOf(kind, t)
		}
		return n, true, nil
	}
	return nil, false, nil
}

// annotKind returns the kind of the value of the annotation name, resolved
// to n.
func (c *compiler) annotKind(name string, n sqlNode) Kind {
	if k, ok := c.annotKinds[name]; ok {
		return k
	}
	return valueKind(n.vtype())
}

// annotationKind returns the kind of the value of annotation expression e,
// resolved to n: the kind of Django's output_field, such as KindChar for
// Left("name", 1) and the kind of the field for Reverse("name"). It falls
// back on the kind of the type of n where the two disagree, such as for Avg,
// whose value is a float.
func (c *compiler) annotationKind(e Expr, n sqlNode) Kind {
	fallback := valueKind(n.vtype())
	input, ok := c.sourceKind(e)
	if !ok {
		input = fallback
	}
	if k := e.outputKind(input); fieldValueType(&Field{Kind: k}) == n.vtype() {
		return k
	}
	return fallback
}

// sourceKind returns the kind of the field or annotation that e reads
// through its first arguments, such as the kind of "name" for
// Left("name", 1), or false when e reads none.
func (c *compiler) sourceKind(e Expr) (Kind, bool) {
	switch e.kind {
	case exprField:
		if n, ok := c.annots[e.key]; ok {
			return c.annotKind(e.key, n), true
		}
		p, err := resolveFieldPath(c.q.model, e.key, c.pathNames())
		if err != nil || p.field == nil || !validTransforms(p.field.Kind, p.rest) {
			return 0, false
		}
		kind := p.field.Kind
		for _, t := range p.rest {
			kind = outputOf(kind, t)
		}
		return kind, true
	case exprFunc, exprCast, exprWrap:
		if e.arg != nil {
			return c.sourceKind(*e.arg)
		}
	case exprCall, exprWindowFunc:
		if len(e.args) > 0 {
			return c.sourceKind(e.args[0])
		}
	case exprWindow:
		return c.sourceKind(*e.arg)
	case exprSubquery:
		if e.sub != nil && !e.exists {
			return e.sub.selectedKind()
		}
	}
	return 0, false
}

// relatedOrderTerm returns the term sub of the default ordering of the model
// that t orders by, as read from the model of t. A key is prefixed with the
// key of t, and its direction is flipped when t is descending. An expression
// reads its fields through the relation. An expression with a direction, an
// OrderExpr, keeps it, and any other takes the direction of t, as in Django.
func relatedOrderTerm(t, sub orderTerm) orderTerm {
	switch {
	case sub.random:
		return sub
	case sub.expr != nil:
		e := sub.expr.renamed(func(key string) string { return t.key + lookupSep + key }, false)
		if sub.directed {
			sub.expr = &e
			return sub
		}
		return orderTerm{expr: &e, desc: t.desc}
	default:
		return orderTerm{key: t.key + lookupSep + sub.key, desc: t.desc != sub.desc}
	}
}

// appendOrderExpr resolves an orderTerm of an expression. F of an annotation
// name orders by the annotation, and an expression that is selected under an
// alias is ordered by its position. F of a relation orders by its column, not by
// the default ordering of the related model, as in Django.
func (c *compiler) appendOrderExpr(out []orderItem, t orderTerm, selected map[string]string, seen map[string]bool) ([]orderItem, error) {
	item := orderItem{desc: t.desc, nullsFirst: t.nullsFirst, nullsLast: t.nullsLast}
	var key string
	if n, ok := c.annots[t.expr.key]; ok && t.expr.kind == exprField {
		item.node = n
		item.alias = selected[t.expr.key]
		key = "annotation " + t.expr.key
	} else {
		n, err := c.resolveExpr(*t.expr)
		if err != nil {
			return nil, err
		}
		item.node = n
		key = nodeKey(c.d, n)
		item.alias = selected[selectedExprKey(c.d, n)]
	}
	if seen[key] {
		return out, nil
	}
	seen[key] = true
	return append(out, item), nil
}

// relatedOrderingTarget returns the related target model whose Meta.Ordering
// should be inherited for ordering key, or nil when key addresses a plain
// field, a relation's "_id" attname/column, or a target without Meta.Ordering.
// The key "pk" orders by the primary key even where it is a relation, the
// parent link of a model with a parent model, as in Django's
// find_ordering_name.
func relatedOrderingTarget(key string, p fieldPath) *Model {
	if !p.relation || key == "pk" || len(p.rest) > 0 {
		return nil
	}
	if p.targetModel != nil {
		if len(p.targetModel.ordering) == 0 {
			return nil
		}
		return p.targetModel
	}
	if p.reverse != nil {
		if len(p.model.ordering) == 0 {
			return nil
		}
		return p.model
	}
	if p.field == nil || p.field.Rel == nil || p.field.Rel.Target == nil {
		return nil
	}
	if len(p.field.Rel.Target.ordering) == 0 {
		return nil
	}
	last := key
	if i := strings.LastIndex(key, lookupSep); i >= 0 {
		last = key[i+len(lookupSep):]
	}
	if last == attname(p.field) || last == p.field.Column {
		return nil
	}
	return p.field.Rel.Target
}

// withOrderColumns appends the ORDER BY expressions that are not selected.
// SELECT DISTINCT may only be ordered by selected expressions, so they are
// added to the list, as Django adds them; the callers ignore the extra
// columns when they scan.
func (c *compiler) withOrderColumns(items []selectItem, order []orderItem) []selectItem {
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		seen[nodeKey(c.d, it.node)] = true
	}
	for _, o := range order {
		if o.random || o.alias != "" {
			continue
		}
		key := nodeKey(c.d, o.node)
		if !seen[key] {
			seen[key] = true
			items = append(items, selectItem{node: o.node})
		}
	}
	return items
}

// orderByPosition makes each ordering expression of a DISTINCT statement
// that binds parameters refer to its column of the SELECT list by position.
// PostgreSQL needs each ORDER BY expression of a SELECT DISTINCT in the
// SELECT list and matches it by its text, and an expression written twice
// binds its parameters twice, under different placeholders.
func (s *selectStmt) orderByPosition() {
	for i, o := range s.order {
		if o.random || o.alias != "" || o.pos > 0 {
			continue
		}
		w := newSQLWriter(s.c.d)
		o.node.render(w)
		if len(w.args) == 0 {
			continue
		}
		key := nodeKey(s.c.d, o.node)
		for j, it := range s.items {
			if nodeKey(s.c.d, it.node) == key {
				s.order[i].pos = j + 1
				break
			}
		}
	}
}

// groupBy returns the GROUP BY columns of a statement, or nil when the query
// has no aggregate annotation. A query that called Values before annotating
// groups by the values columns (Django's values().annotate() idiom), and by
// the keys of an earlier Values that grouped (valuesSpec.groupKeys); any other
// query groups by every column of its own table, so that each row stays one
// group. The columns of the remaining selected and ordering expressions, and
// those that the HAVING clause reads outside its aggregates, are added
// because PostgreSQL requires them.
//
// A database with Features.GroupBySelectedPKs groups a table by its primary
// key alone, as Django's collapse_group_by does: the other columns of a
// table whose primary key is grouped are left out, unless the HAVING clause
// reads them or the table is that of an unmanaged model.
//
// An expression that is selected with an alias is grouped by its position in
// the SELECT list, as Django does. PostgreSQL matches a grouped expression by
// its text, and a transform written twice binds its parameters twice, under
// different placeholders.
func (c *compiler) groupBy(items []selectItem, order []orderItem) []sqlNode {
	if !c.q.hasAggregates() {
		return nil
	}
	var exprs []sqlNode
	seen := make(map[string]bool)
	addCols := func(cols []sqlNode) {
		for _, col := range cols {
			if key := nodeKey(c.d, col); !seen[key] {
				seen[key] = true
				exprs = append(exprs, col)
			}
		}
	}
	grouped := c.q.values != nil && c.q.values.groups
	add := func(n sqlNode) {
		// Values groups by a subquery that reads the outer query as a
		// whole, as Django's set_group_by groups by a reference to it.
		if sq, ok := n.(subqueryNode); ok && grouped && len(sq.refs) > 0 {
			addCols([]sqlNode{sq})
			return
		}
		addCols(columnsOf(n))
	}
	if !grouped {
		for _, f := range c.q.model.fields {
			add(c.baseColumn(f))
		}
	}
	for _, n := range c.groupKeys {
		add(n)
	}
	for _, it := range items {
		add(it.node)
	}
	for _, o := range order {
		if !o.random {
			add(o.node)
		}
	}
	having := make(map[string]bool)
	for _, n := range c.having.operands() {
		for _, col := range columnsOf(n) {
			having[nodeKey(c.d, col)] = true
		}
		add(n)
	}
	if dialectFeatures(c.d).GroupBySelectedPKs {
		exprs = c.collapseGroupBy(exprs, having)
	}
	positions := make(map[string]int)
	for i, it := range items {
		if it.alias == "" {
			continue
		}
		if key := nodeKey(c.d, it.node); positions[key] == 0 {
			positions[key] = i + 1
		}
	}
	out := make([]sqlNode, len(exprs))
	for i, n := range exprs {
		if pos := positions[nodeKey(c.d, n)]; pos > 0 {
			out[i] = rawNode{sql: strconv.Itoa(pos)}
			continue
		}
		out[i] = n
	}
	return out
}

// collapseGroupBy leaves out of the GROUP BY expressions exprs the columns
// of each table whose primary key they hold, except the columns that the
// HAVING clause reads, whose keys having holds, and the tables of unmanaged
// models, as Django's collapse_group_by does.
func (c *compiler) collapseGroupBy(exprs []sqlNode, having map[string]bool) []sqlNode {
	tables := make(map[*join]bool)
	for _, n := range exprs {
		if col, ok := n.(colNode); ok && col.value == nil && col.field.PrimaryKey && col.join.model.Managed() {
			tables[col.join] = true
		}
	}
	if len(tables) == 0 {
		return exprs
	}
	out := exprs[:0:0]
	for _, n := range exprs {
		col, ok := n.(colNode)
		if ok && col.value == nil && tables[col.join] && !col.field.PrimaryKey && !having[nodeKey(c.d, n)] {
			continue
		}
		out = append(out, n)
	}
	return out
}

// columnsOf returns the columns a non-aggregate expression reads, which are
// what a GROUP BY must list for it. The arguments of an aggregate are not
// grouped.
func columnsOf(n sqlNode) []sqlNode {
	switch v := n.(type) {
	case colNode:
		return []sqlNode{v}
	case binaryNode:
		// Django groups by the expression as a whole: grouping pages % 10 by
		// pages would split a group into one group per page count. A window
		// cannot be grouped by, so an expression that holds one is grouped
		// by its parts.
		if !v.aggregate() && !containsOver(v) {
			return []sqlNode{v}
		}
		return append(columnsOf(v.left), columnsOf(v.right)...)
	case transformNode:
		// Django groups by the transform itself: grouping by its column would
		// split a group such as one year into one group per value.
		return []sqlNode{v}
	case funcNode:
		if v.aggregate() || containsOver(v) {
			return columnsOf(v.arg)
		}
		return []sqlNode{v}
	case rawSQLNode:
		// Django groups by RawSQL as a whole.
		return []sqlNode{v}
	case callNode, concatNode, convertNode, caseNode, truncNode, jsonKeyNode:
		// Django groups by a function, a Case or a key transform as a whole,
		// and by the columns of its parts when it holds an aggregate or a
		// window.
		if !n.aggregate() && !containsOver(n) {
			return []sqlNode{n}
		}
		var out []sqlNode
		for _, p := range nodeParts(n) {
			out = append(out, columnsOf(p)...)
		}
		return out
	case condNode:
		var out []sqlNode
		for _, p := range v.where.operands() {
			out = append(out, columnsOf(p)...)
		}
		return out
	case typedNode:
		if v.whole && !v.aggregate() && !containsOver(v) {
			return []sqlNode{v}
		}
		return columnsOf(v.node)
	case notNode:
		return columnsOf(v.inner)
	case windowNode:
		// A window is grouped by its partition and order terms, as Django's
		// Window.get_group_by_cols does, not by its source.
		var out []sqlNode
		for _, p := range v.partition {
			out = append(out, columnsOf(p)...)
		}
		for _, o := range v.order {
			out = append(out, columnsOf(o.node)...)
		}
		return out
	case subqueryNode:
		// A subquery is grouped by the columns of the outer query it reads,
		// or as a whole when one of them crosses a relation, as Django's
		// Query.get_group_by_cols does.
		var out []sqlNode
		for _, r := range v.refs {
			if r.multi {
				return []sqlNode{v}
			}
			out = append(out, columnsOf(r.node)...)
		}
		return out
	default:
		// An OuterRef is a value of the outer query, which this query does
		// not group by.
		return nil
	}
}

// render writes the statement, wrapped in the statements that filter its
// rows when the query filters against windows.
func (s *selectStmt) render(w *sqlWriter) {
	if s.visible > 0 {
		s.renderVisible(w)
		return
	}
	if len(s.parts) > 0 {
		s.renderCompound(w)
		return
	}
	if !s.never && !s.c.qualify.empty() {
		s.renderQualify(w)
		return
	}
	s.renderSelect(w)
}

// renderVisible writes the statement as a derived table and selects its
// visible columns from it, as Django's SQLCompiler.as_sql does for a
// subquery whose DISTINCT selects the ordering expressions as well.
func (s *selectStmt) renderVisible(w *sqlWriter) {
	w.write("SELECT ")
	for i, it := range s.items[:s.visible] {
		if i > 0 {
			w.write(", ")
		}
		column := it.alias
		if col, ok := it.node.(colNode); ok && column == "" {
			column = col.field.Column
		}
		w.column(subqueryAlias, column)
	}
	inner := *s
	inner.visible = 0
	w.write(" FROM (")
	inner.render(w)
	w.write(") ")
	w.ident(subqueryAlias)
}

// renderSelect writes the statement without the conditions against windows.
func (s *selectStmt) renderSelect(w *sqlWriter) {
	c := s.c
	w.write("SELECT ")
	if s.distinct {
		w.write("DISTINCT ")
		if len(s.distinctOn) > 0 {
			w.write("ON (")
			for i, n := range s.distinctOn {
				if i > 0 {
					w.write(", ")
				}
				n.render(w)
			}
			w.write(") ")
		}
	}
	for i, it := range s.items {
		if i > 0 {
			w.write(", ")
		}
		it.node.render(w)
		if it.alias != "" {
			w.write(" AS ")
			w.ident(it.alias)
		}
	}
	w.write(" FROM ")
	c.renderFrom(w)
	switch {
	case s.never:
		w.write(" WHERE 0 = 1")
	case !c.where.empty():
		w.write(" WHERE ")
		c.where.render(w)
	}
	if len(s.groupBy) > 0 {
		w.write(" GROUP BY ")
		for i, n := range s.groupBy {
			if i > 0 {
				w.write(", ")
			}
			n.render(w)
		}
	}
	if !c.having.empty() {
		w.write(" HAVING ")
		c.having.render(w)
	}
	s.renderOrder(w)
	renderLimit(w, s.limit, s.offset)
	if s.forUpdate && dialectFeatures(c.d).SelectForUpdate {
		s.renderLock(w)
	}
}

// position returns the 1-based position of the item selected under alias, or
// 0 when no item has it.
func (s *selectStmt) position(alias string) int {
	for i, it := range s.items {
		if it.alias == alias {
			return i + 1
		}
	}
	return 0
}

// renderOrder writes the ORDER BY clause, if any.
func (s *selectStmt) renderOrder(w *sqlWriter) {
	for i, o := range s.order {
		if i == 0 {
			w.write(" ORDER BY ")
		} else {
			w.write(", ")
		}
		switch {
		case o.random:
			w.write("RANDOM()")
			continue
		case o.pos > 0:
			w.write(strconv.Itoa(o.pos))
		case o.alias != "" && s.position(o.alias) > 0:
			// Django orders by the position (PositionRef): a column
			// of SelectRelated can share the alias.
			w.write(strconv.Itoa(s.position(o.alias)))
		case o.alias != "":
			w.ident(o.alias)
		default:
			o.node.render(w)
		}
		writeDirection(w, o.desc, o.nullsFirst, o.nullsLast)
	}
}

// writeDirection writes the direction of an ordered expression, " ASC" or
// " DESC", and " NULLS FIRST" or " NULLS LAST" when one is set.
func writeDirection(w *sqlWriter, desc, nullsFirst, nullsLast bool) {
	if desc {
		w.write(" DESC")
	} else {
		w.write(" ASC")
	}
	switch {
	case nullsLast:
		w.write(" NULLS LAST")
	case nullsFirst:
		w.write(" NULLS FIRST")
	}
}

// renderFrom writes the base table and the joins, in creation order, which
// always puts a table after the one it is joined to.
func (c *compiler) renderFrom(w *sqlWriter) {
	w.ident(c.joins.base.model.Table())
	if c.joins.base.alias != c.joins.base.model.Table() {
		w.write(" ")
		w.ident(c.joins.base.alias)
	}
	for _, j := range c.joins.joins {
		if !j.read {
			continue
		}
		if j.outer {
			w.write(" LEFT OUTER JOIN ")
		} else {
			w.write(" INNER JOIN ")
		}
		w.ident(j.model.Table())
		if j.alias != j.model.Table() {
			w.write(" ")
			w.ident(j.alias)
		}
		w.write(" ON (")
		w.column(j.parent.alias, j.fromColumn)
		w.write(" = ")
		if typ := genericCastType(w.d, j.generic, j.genericOnParent); typ != "" {
			w.write("CAST(")
			w.column(j.alias, j.toColumn)
			w.write(" AS " + typ + ")")
		} else {
			w.column(j.alias, j.toColumn)
		}
		if j.generic != nil {
			ctAlias := j.alias
			if j.genericOnParent {
				ctAlias = j.parent.alias
			}
			w.write(" AND ")
			renderContentTypeRestriction(w, ctAlias, j.generic)
		}
		if j.cond != nil {
			w.write(" AND (")
			j.cond.render(w)
			w.write(")")
		}
		w.write(")")
	}
	c.renderExtraTables(w)
}

// genericCastType returns the type that the far column of a hop of the
// generic relation gr is cast to when it is compared with the near one, or ""
// when it is compared as it is. The hop goes from the primary key to the
// object id, or back with onParent. Only a generic relation compares columns
// of different types, and only a dialect with CastJoinColumns needs the cast.
func genericCastType(d Dialect, gr *GenericRelation, onParent bool) string {
	if gr == nil || !dialectFeatures(d).CastJoinColumns {
		return ""
	}
	from, to := gr.Model.pk, gr.ObjectID
	if onParent {
		from, to = to, from
	}
	if typ := castType(d, from); typ != castType(d, to) {
		return typ
	}
	return ""
}

// castType returns the column type of f without the column constraints and
// the database default, the type that a CAST to the type of f names. An auto primary key casts to its
// integer type.
func castType(d Dialect, f *Field) string {
	bare := *f
	bare.Column, bare.Null, bare.Unique, bare.PrimaryKey = "", true, false, false
	bare.DBDefault, bare.Generated = nil, nil
	if bare.Kind == KindAuto {
		bare.Kind = KindBigInt
	}
	return d.ColumnType(&bare)
}

// renderLimit writes the LIMIT and OFFSET clauses. An offset without a limit
// needs a stand-in limit on a dialect that cannot write OFFSET alone.
func renderLimit(w *sqlWriter, limit, offset int) {
	switch {
	case limit >= 0:
		w.write(" LIMIT " + strconv.Itoa(limit))
		if offset > 0 {
			w.write(" OFFSET " + strconv.Itoa(offset))
		}
	case offset > 0:
		if noLimit := dialectFeatures(w.d).NoLimitValue; noLimit != "" {
			w.write(" LIMIT " + noLimit)
		}
		w.write(" OFFSET " + strconv.Itoa(offset))
	}
}

// sliced reports whether the query has a limit or an offset.
func (q *query) sliced() bool { return q.limit >= 0 || q.offset > 0 }

// subselect returns the statement of q as a subquery of the query of parent,
// and the references of q to that query. It selects the single Values column,
// or the primary key of a queryset of model rows. lookup names the lookup
// whose value q is in the error for a queryset that selects several columns,
// and is empty for a Subquery. A query that can match no row returns its
// statement with errEmptyResultSet.
func (q *query) subselect(parent *compiler, lookup string) (*selectStmt, []outerRef, error) {
	if q.combinator != "" {
		cs, err := q.compound(parent, partSubquery, q.sliced())
		if cs == nil {
			return nil, nil, err
		}
		if err := checkSelected(lookup, cs.visible); err != nil {
			return nil, nil, err
		}
		return cs.stmt, cs.refs, err
	}
	c, err := q.compileIn(parent)
	if err != nil {
		return nil, nil, err
	}
	items, err := c.selectedItems()
	if err != nil {
		return nil, nil, err
	}
	if err := checkSelected(lookup, len(items)); err != nil {
		return nil, nil, err
	}
	// The order of a subquery only matters when it is sliced, when it
	// decides which row of each value of the fields of Distinct is kept, or
	// when it decides the order in which SelectForUpdate locks the rows.
	lockOf, err := c.lockTables(nil)
	if err != nil {
		return nil, nil, err
	}
	s, err := c.build(items, q.sliced() || len(q.distinctFields) > 0 || q.forUpdate)
	if err != nil {
		return nil, nil, err
	}
	if len(s.items) > len(items) {
		// The DISTINCT selects the ordering expressions too: the derived
		// table reads its columns by name.
		for i := range items {
			if _, ok := s.items[i].node.(colNode); !ok && s.items[i].alias == "" {
				s.items[i].alias = "__col" + strconv.Itoa(i+1)
			}
		}
		s.visible = len(items)
	}
	s.lockOf = lockOf
	if c.empty {
		return s, c.outerRefs, errEmptyResultSet
	}
	return s, c.outerRefs, nil
}

// checkSelected refuses a subquery that selects n columns, not one. lookup is
// as for subselect.
func checkSelected(lookup string, n int) error {
	switch {
	case n == 1:
		return nil
	case lookup == "":
		return fmt.Errorf("orm: the QuerySet of a Subquery must have 1 selected field (received %d)", n)
	default:
		return fmt.Errorf("orm: the QuerySet value for the %s lookup must have 1 selected fields (received %d)",
			lookup, n)
	}
}

// existsSQL returns the statement that reports whether q matches any row.
func (q *query) existsSQL() (string, []any, error) {
	c, s, err := q.existsStmt(nil)
	if err != nil {
		return "", nil, err
	}
	w := newSQLWriter(c.d)
	w.write("SELECT EXISTS(")
	s.render(w)
	w.write(")")
	return w.String(), w.args, nil
}
