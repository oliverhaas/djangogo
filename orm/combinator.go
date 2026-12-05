package orm

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Union returns the rows of the queryset and of others without duplicates,
// Django's union(): a UNION of their statements. The querysets select the
// same number of columns of compatible types; others may be querysets of
// other models, or Values querysets. A queryset of None adds no rows.
//
// The result reads the rows as the queryset does: model rows, or the keys of
// its Values. OrderBy, Limit, Offset, Values and ValuesList apply to the
// combined rows; OrderBy names a selected column, and a key that the
// queryset does not select is added to the statement of each combined
// queryset that selects model rows. Count, Exists and Get work as well. The
// other builders return an error: Filter, Exclude, Annotate, Alias, Defer,
// Only, Distinct, SelectRelated and PrefetchRelated, and Update and Delete.
//
// SQLite allows no OrderBy, Limit or Offset on a combined queryset itself,
// and the result then reports an error.
func (qs *QuerySet[T]) Union(others ...AnyQuerySet) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.union(others, false)}
}

// UnionAll is Union that keeps duplicate rows, Django's union(all=True): a
// UNION ALL.
func (qs *QuerySet[T]) UnionAll(others ...AnyQuerySet) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.union(others, true)}
}

// Intersection returns the rows that the queryset and every one of others
// have, Django's intersection(): an INTERSECT of their statements. See Union
// for what the result supports.
func (qs *QuerySet[T]) Intersection(others ...AnyQuerySet) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.intersection(others)}
}

// Difference returns the rows of the queryset that none of others has,
// Django's difference(): an EXCEPT of their statements. See Union for what
// the result supports.
func (qs *QuerySet[T]) Difference(others ...AnyQuerySet) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.difference(others)}
}

// Union is QuerySet.Union for Values rows.
func (vs *ValuesQuerySet) Union(others ...AnyQuerySet) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.union(others, false)}
}

// UnionAll is QuerySet.UnionAll for Values rows.
func (vs *ValuesQuerySet) UnionAll(others ...AnyQuerySet) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.union(others, true)}
}

// Intersection is QuerySet.Intersection for Values rows.
func (vs *ValuesQuerySet) Intersection(others ...AnyQuerySet) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.intersection(others)}
}

// Difference is QuerySet.Difference for Values rows.
func (vs *ValuesQuerySet) Difference(others ...AnyQuerySet) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.difference(others)}
}

// Union is QuerySet.Union for ValuesList rows.
func (vl *ValuesListQuerySet) Union(others ...AnyQuerySet) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.union(others, false)}
}

// UnionAll is QuerySet.UnionAll for ValuesList rows.
func (vl *ValuesListQuerySet) UnionAll(others ...AnyQuerySet) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.union(others, true)}
}

// Intersection is QuerySet.Intersection for ValuesList rows.
func (vl *ValuesListQuerySet) Intersection(others ...AnyQuerySet) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.intersection(others)}
}

// Difference is QuerySet.Difference for ValuesList rows.
func (vl *ValuesListQuerySet) Difference(others ...AnyQuerySet) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.difference(others)}
}

// combinedErr returns the error for the builder op on a combined query, as
// Django's _not_support_combined_queries, and nil on any other query.
func (q *query) combinedErr(op string) error {
	if q.combinator == "" {
		return nil
	}
	return fmt.Errorf("orm: calling QuerySet.%s() after %s() is not supported", op, q.combinator)
}

// withDistinct returns a clone that selects distinct rows, or one row for
// each value of fields. As in Django, a sliced query cannot be made
// distinct.
func (q *query) withDistinct(fields []string) *query {
	cp := q.clone()
	if err := q.combinedErr("distinct"); err != nil {
		cp.setErr(err)
		return cp
	}
	if q.sliced() {
		cp.setErr(errors.New("orm: cannot create distinct fields once a slice has been taken"))
		return cp
	}
	cp.distinct = true
	cp.distinctFields = slices.Clone(fields)
	return cp
}

// queries returns the queries of others. A nil queryset is an error.
func queries(others []AnyQuerySet) ([]*query, error) {
	out := make([]*query, len(others))
	for i, o := range others {
		if o == nil {
			return nil, errors.New("orm: cannot combine a nil queryset")
		}
		out[i] = o.subquery()
	}
	return out, nil
}

// union implements Union and UnionAll. As in Django, a query of None
// combines the other queries alone, and no others leave q as it is.
func (q *query) union(others []AnyQuerySet, all bool) *query {
	qs, err := queries(others)
	if err != nil {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	if !q.none {
		if len(qs) == 0 {
			return q
		}
		return q.combine("union", all, qs)
	}
	var rest []*query
	for _, o := range qs {
		if !o.none {
			rest = append(rest, o)
		}
	}
	switch {
	case len(rest) == 0:
		return q
	case rest[0].model != q.model || (rest[0].values == nil) != (q.values == nil):
		// The result reads the rows as q does, so q stays the first query;
		// the statement leaves it out, because it matches no row.
		return q.combine("union", all, rest)
	case len(rest) == 1:
		return rest[0]
	default:
		return rest[0].combine("union", all, rest[1:])
	}
}

// intersection implements Intersection: a query of None among them matches
// no row.
func (q *query) intersection(others []AnyQuerySet) *query {
	qs, err := queries(others)
	if err != nil {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	if q.none {
		return q
	}
	if slices.ContainsFunc(qs, func(o *query) bool { return o.none }) {
		return q.setNone()
	}
	return q.combine("intersection", false, qs)
}

// difference implements Difference: a query of None matches no row.
func (q *query) difference(others []AnyQuerySet) *query {
	qs, err := queries(others)
	if err != nil {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	if q.none {
		return q
	}
	return q.combine("difference", false, qs)
}

// combine returns the query that combines q and others with combinator, as
// Django's _combinator_query: a clone of q, which reads the rows, without
// ordering and slice, whose statement is that of the combined queries.
func (q *query) combine(combinator string, all bool, others []*query) *query {
	cp := q.clone()
	cp.none = false
	cp.orders, cp.explicitOrder = nil, true
	cp.limit, cp.offset = -1, 0
	cp.combinator, cp.combinatorAll = combinator, all
	cp.combined = append([]*query{q}, others...)
	for _, o := range others {
		if o.db != q.db {
			cp.setErr(errors.New("orm: cannot combine querysets of different databases"))
			break
		}
	}
	return cp
}

// setOperators are the SQL operators of the combinators.
var setOperators = map[string]string{
	"union":        "UNION",
	"intersection": "INTERSECT",
	"difference":   "EXCEPT",
}

// partMode is what each combined query of a compound statement selects.
type partMode int

const (
	// partRows selects the rows that the query reads: model rows, or the
	// keys of Values.
	partRows partMode = iota
	// partSubquery selects the single column of a subquery: the key of
	// Values, or the primary key.
	partSubquery
	// partExists selects the constant 1, as Django's exists() does for the
	// queries of a union, where a column of the rows cannot change the
	// answer. The other combinators select the rows.
	partExists
)

// compoundStmt is the statement of a combined query and what reading its
// rows needs.
type compoundStmt struct {
	stmt *selectStmt
	// plan and keys read the rows of the first query: plan for model rows,
	// keys for Values.
	plan *rowPlan
	keys []string
	// visible is the number of columns that the first query selects, before
	// the hidden ordering columns.
	visible int
	// refs are the references of the combined queries to the outer query of
	// a subquery.
	refs []outerRef
}

// compoundPart is one combined query of a compound statement.
type compoundPart struct {
	q     *query
	c     *compiler // nil for a combined query of its own
	items []selectItem
	keys  []string
	plan  *rowPlan
	stmt  *selectStmt
	empty bool
	refs  []outerRef
}

// errOrderNotSelected refuses an ordering of a combined query by a column
// that a combined query of Values does not select, in Django's words.
var errOrderNotSelected = errors.New("orm: ORDER BY term does not match any column in the result set")

// compound builds the statement of the combined query q, as part of the
// query of parent, or on its own when parent is nil. mode is what the
// combined queries select, and ordered includes the ordering of q. As
// Django's get_combinator_sql, it leaves out a combined query that matches
// no row from a union, and from a difference after the first query; it
// reports errEmptyResultSet, with the statement, when the result has no row.
//
// The combined queries take the Values of q when they have none. Where the
// dialect cannot order or slice the queries of a compound statement, it
// refuses a combined query with OrderBy, Limit or Offset; the default
// ordering of a model does not count there, as no order of a combined
// query without a slice can matter.
func (q *query) compound(parent *compiler, mode partMode, ordered bool) (*compoundStmt, error) {
	if q.err != nil {
		return nil, q.err
	}
	d := q.db.Dialect()
	slicing := dialectFeatures(d).SlicingOrderingInCompound
	exists := mode == partExists && q.combinator == "union" &&
		!slices.ContainsFunc(q.combined, func(p *query) bool {
			return p.combinator != "" || p.hasAggregates() || p.distinct && p.sliced()
		})
	// fixed reports a combined query that selects what it selects: one of
	// Values, or a combined query itself. Ordering by a column that is not
	// selected cannot add it there.
	fixed := false
	parts := make([]*compoundPart, len(q.combined))
	for i, p := range q.combined {
		if !slicing {
			if p.sliced() {
				return nil, errors.New("orm: LIMIT/OFFSET not allowed in subqueries of compound statements")
			}
			if p.explicitOrder && len(p.orders) > 0 {
				return nil, errors.New("orm: ORDER BY not allowed in subqueries of compound statements")
			}
		}
		fixed = fixed || p.values != nil || p.combinator != ""
		if p.values == nil && q.values != nil {
			p = p.withValues(q.values.keys)
		}
		if p.zone != q.zone {
			cp := *p
			cp.zone = q.zone
			p = &cp
		}
		part, err := p.compoundPart(parent, mode, exists)
		if err != nil {
			return nil, err
		}
		parts[i] = part
	}
	first := parts[0]
	cs := &compoundStmt{plan: first.plan, keys: first.keys, visible: len(first.items)}
	for _, p := range parts {
		cs.refs = append(cs.refs, p.refs...)
	}
	var order []orderItem
	if ordered {
		var err error
		if order, err = q.compoundOrder(parts, fixed); err != nil {
			return nil, err
		}
	}
	for _, p := range parts {
		if p.stmt != nil {
			continue
		}
		s, err := p.c.build(p.items, p.q.sliced())
		if err != nil {
			return nil, err
		}
		s.forUpdate = false
		if mode == partExists && exists {
			s.distinct = false
		}
		p.stmt = s
	}
	cs.stmt = &selectStmt{
		c:      &compiler{q: q, d: d, parent: parent, outerRefs: cs.refs},
		items:  first.items,
		op:     setOperators[q.combinator],
		order:  order,
		limit:  q.limit,
		offset: q.offset,
	}
	if q.combinatorAll {
		cs.stmt.op += " ALL"
	}
	empty := q.none || q.limit == 0
	var elided *selectStmt
	for _, p := range parts {
		if empty {
			break
		}
		if !p.empty {
			cs.stmt.parts = append(cs.stmt.parts, p.stmt)
			continue
		}
		if q.combinator != "union" && (q.combinator != "difference" || len(cs.stmt.parts) == 0) {
			empty = true
			break
		}
		if elided == nil && len(p.stmt.parts) == 0 {
			elided = p.stmt
		}
	}
	if empty || len(cs.stmt.parts) == 0 {
		return cs, errEmptyResultSet
	}
	// As Django does, a sliced union keeps a second query, which matches no
	// row: the slice of the statement cannot follow that of a lone query.
	if len(cs.stmt.parts) == 1 && q.combinator == "union" && q.sliced() && elided != nil {
		elided.never = true
		cs.stmt.parts = append(cs.stmt.parts, elided)
	}
	return cs, nil
}

// compoundPart compiles the combined query q and resolves what it selects.
// exists selects the constant 1 of partExists. A combined query that is
// combined itself builds its compound statement here.
func (q *query) compoundPart(parent *compiler, mode partMode, exists bool) (*compoundPart, error) {
	part := &compoundPart{q: q, empty: q.none}
	if q.combinator != "" {
		if mode == partExists {
			mode = partRows
		}
		cs, err := q.compound(parent, mode, q.sliced())
		switch {
		case errors.Is(err, errEmptyResultSet):
			part.empty = true
		case err != nil:
			return nil, err
		}
		part.stmt, part.items, part.keys, part.plan, part.refs = cs.stmt, cs.stmt.items[:cs.visible], cs.keys, cs.plan, cs.refs
		return part, nil
	}
	c, err := q.compileIn(parent)
	if err != nil {
		return nil, err
	}
	part.c = c
	part.empty = part.empty || c.empty
	switch {
	case exists:
		part.items = []selectItem{{node: rawNode{sql: "1", typ: typeInt}, alias: "a"}}
	case mode == partSubquery:
		part.items, err = c.selectedItems()
	case q.values != nil:
		part.items, part.keys, err = c.valuesItems()
	default:
		part.items, part.plan, err = c.rowsItems()
	}
	if err != nil {
		return nil, err
	}
	part.refs = c.outerRefs
	return part, nil
}

// compoundOrder resolves the ordering of the combined query q, whose terms
// name columns of the statement, by position, as in Django: the key or
// alias of a column of the first query, or a field of its model that it
// selects. Any other term is selected by every combined query as a hidden
// column, "__orderbycol<n>", which fixed refuses. A key that applies
// transforms to an annotation is refused, as in Django.
func (q *query) compoundOrder(parts []*compoundPart, fixed bool) ([]orderItem, error) {
	first := parts[0]
	var out []orderItem
	seen := make(map[int]bool)
	for _, t := range q.orders {
		item := orderItem{desc: t.desc, nullsFirst: t.nullsFirst, nullsLast: t.nullsLast}
		if t.random {
			out = append(out, orderItem{random: true})
			continue
		}
		key, expr := t.key, t.expr
		if expr != nil && expr.kind == exprField {
			key, expr = expr.key, nil
		}
		if expr == nil {
			item.pos = first.position(key, q.model, q.values != nil)
			if item.pos == 0 && first.c != nil {
				if _, ok := first.c.annots[key]; !ok {
					if name, _, ok := strings.Cut(key, lookupSep); ok && first.c.annots[name] != nil {
						return nil, errors.New("orm: ordering combined queries by transforms is not implemented")
					}
				}
			}
		}
		if item.pos == 0 {
			if fixed {
				return nil, errOrderNotSelected
			}
			e := F(key)
			if expr != nil {
				e = *expr
			} else if i := slices.IndexFunc(q.extra, func(x extraSelect) bool { return x.name == key }); i >= 0 {
				// A Select column of Extra that the rows leave out is
				// selected by its SQL, as Django orders by its RawSQL.
				e = RawSQL(q.extra[i].sql, q.extra[i].params...)
			}
			alias := "__orderbycol" + strconv.Itoa(len(first.items)+1)
			for _, p := range parts {
				n, err := p.c.resolveExpr(e)
				if err != nil {
					return nil, err
				}
				p.items = append(p.items, selectItem{node: n, alias: alias})
			}
			item.pos = len(first.items)
		}
		if seen[item.pos] {
			continue
		}
		seen[item.pos] = true
		out = append(out, item)
	}
	return out, nil
}

// position returns the 1-based position of the column of the part that key
// names, or 0 when it selects none: the key of Values, the alias of an
// annotation, or a field of m, the model of the combined query, that the
// part selects from its own table. With values, a field is not found
// through an annotation of another name that selects it, as in Django.
func (p *compoundPart) position(key string, m *Model, values bool) int {
	if i := slices.Index(p.keys, key); i >= 0 {
		return i + 1
	}
	for i, it := range p.items {
		if it.alias == key {
			return i + 1
		}
	}
	f, ok := m.orderingField(key)
	if !ok || p.c == nil || p.q.model != m {
		return 0
	}
	for i, it := range p.items {
		if col, ok := it.node.(colNode); ok && col.join == p.c.joins.base && col.field == f &&
			(it.alias == "" || !values && p.q.values == nil) {
			return i + 1
		}
	}
	return 0
}

// renderCompound writes the statement of a combined query: its combined
// statements joined by the operator, then the ordering and the slice. A
// dialect that can order and slice the combined statements takes each in
// parentheses; on the others, a combined statement that is combined itself
// becomes a derived table. A random ordering, which no compound statement
// takes, orders a derived table of the statement.
func (s *selectStmt) renderCompound(w *sqlWriter) {
	paren := dialectFeatures(w.d).SlicingOrderingInCompound
	random := slices.ContainsFunc(s.order, func(o orderItem) bool { return o.random })
	if random {
		w.write("SELECT * FROM (")
	}
	for i, p := range s.parts {
		if i > 0 {
			w.write(" " + s.op + " ")
		}
		switch {
		case paren:
			w.write("(")
			p.render(w)
			w.write(")")
		case len(p.parts) > 0:
			w.write("SELECT * FROM (")
			p.render(w)
			w.write(")")
		default:
			p.render(w)
		}
	}
	if random {
		w.write(") ")
		w.ident(subqueryAlias)
	}
	s.renderOrder(w)
	renderLimit(w, s.limit, s.offset)
}

// combinedAggregateSQL is aggregateSQL for a combined query. It counts the
// rows of the compound statement, the one aggregate it computes.
func (q *query) combinedAggregateSQL(aggs []annotation) (string, []any, []aggOutput, error) {
	types := make([]aggOutput, len(aggs))
	for i, a := range aggs {
		e := a.expr
		if e.kind != exprAggregate || e.fn != "COUNT" || e.arg == nil || e.arg.kind != exprStar ||
			e.distinct || e.filter != nil {
			return "", nil, nil, errors.New(`orm: Aggregate on a combined queryset supports only Count("*")`)
		}
		types[i] = aggOutput{vtype: typeInt}
	}
	cs, err := q.compound(nil, partRows, q.sliced())
	if err != nil {
		return "", nil, types, err
	}
	w := newSQLWriter(cs.stmt.c.d)
	w.write("SELECT ")
	for i := range aggs {
		if i > 0 {
			w.write(", ")
		}
		w.write("COUNT(*)")
	}
	w.write(" FROM (")
	cs.stmt.render(w)
	w.write(") ")
	w.ident(subqueryAlias)
	return w.String(), w.args, types, nil
}
