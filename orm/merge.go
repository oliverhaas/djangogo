package orm

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// filterMerge is a queryset whose filters are joined to those of the query
// by And, Or or Xor, Django's Query.combine. The filters of rhs are
// connected by conn to the filters that come before position at.
type filterMerge struct {
	at   int
	conn connector
	rhs  *query
}

// And returns the rows that both the queryset and other match, Django's
// qs1 & qs2. The filters of other follow those of the queryset as a further
// Filter call does: a multi-valued relation that both sides filter on is
// joined once for each side. The result has the ordering of other, or of
// the queryset when other has none. When one side is None, the result is
// that side. A sliced side is an error. A row holds the owner of the
// RelatedSet manager of either side as the object of its foreign key.
func (qs *QuerySet[T]) And(other *QuerySet[T]) *QuerySet[T] {
	return qs.merge(other, connAnd)
}

// Or returns the rows that the queryset or other matches, Django's
// qs1 | qs2. The filters of other reuse each multi-valued join of the
// queryset once, so that one related row can meet the conditions of both
// sides. The result has the ordering of other, or of the queryset when
// other has none. When one side is None, the result is the other side. A
// sliced side takes part through a pk__in subquery. A row holds the owner
// of the RelatedSet manager of either side as the object of its foreign key.
func (qs *QuerySet[T]) Or(other *QuerySet[T]) *QuerySet[T] {
	return qs.merge(other, connOr)
}

// Xor returns the rows that exactly one of the queryset and other matches,
// Django's qs1 ^ qs2. It is Or with Xor in place of the OR of the filters
// (see Cond.Xor).
func (qs *QuerySet[T]) Xor(other *QuerySet[T]) *QuerySet[T] {
	return qs.merge(other, connXor)
}

// merge is And, Or or Xor by conn.
func (qs *QuerySet[T]) merge(other *QuerySet[T], conn connector) *QuerySet[T] {
	var rhs *query
	if other != nil {
		rhs = other.q
	}
	return &QuerySet[T]{q: qs.q.merge(rhs, conn)}
}

// mergeOps names the QuerySet methods of the connectors, for the errors.
var mergeOps = map[connector]string{connAnd: "And", connOr: "Or", connXor: "Xor"}

// merge returns q with the filters of rhs connected by conn, as Django's
// QuerySet.__and__, __or__ and __xor__ do with Query.combine.
func (q *query) merge(rhs *query, conn connector) *query {
	fail := func(err error) *query {
		cp := q.clone()
		cp.setErr(err)
		return cp
	}
	switch {
	case q.err != nil:
		return q
	case rhs == nil:
		return fail(fmt.Errorf("orm: cannot use %s with a nil queryset", mergeOps[conn]))
	case rhs.err != nil:
		return fail(rhs.err)
	case q.combinator != "" || rhs.combinator != "":
		return fail(fmt.Errorf("orm: cannot use %s with a combined queryset", mergeOps[conn]))
	}
	// The known objects of rhs come along even when a slice turns it into a
	// pk__in subquery, as Django merges those of other before that.
	rhsKnown := rhs.known
	if conn == connAnd {
		switch {
		case rhs.none:
			return rhs
		case q.none:
			return q
		}
	} else {
		switch {
		case q.none:
			return rhs
		case rhs.none:
			return q
		}
		q, rhs = q.pkInIfSliced(), rhs.pkInIfSliced()
	}
	switch {
	case q.model != rhs.model:
		return fail(errors.New("orm: cannot combine queries on two different base models"))
	case q.db != rhs.db:
		return fail(errors.New("orm: cannot combine querysets of different databases"))
	case q.sliced() || rhs.sliced():
		return fail(errors.New("orm: cannot combine queries once a slice has been taken"))
	case q.distinct != rhs.distinct:
		return fail(errors.New("orm: cannot combine a unique query with a non-unique query"))
	case !slices.Equal(q.distinctFields, rhs.distinctFields):
		return fail(errors.New("orm: cannot combine queries with different distinct fields"))
	case conn == connOr && len(q.extra) > 0 && len(rhs.extra) > 0:
		return fail(errors.New("orm: when merging querysets using Or, you cannot have Extra.Select on both sides"))
	}
	cp := q.clone()
	// The Select columns and tables of Extra of rhs join those of q, as in
	// Django's combine.
	for _, e := range rhs.extra {
		if i := slices.IndexFunc(cp.extra, func(x extraSelect) bool { return x.name == e.name }); i >= 0 {
			cp.extra[i] = e
		} else {
			cp.extra = append(cp.extra, e)
		}
	}
	for _, t := range rhs.extraTables {
		if !slices.Contains(cp.extraTables, t) {
			cp.extraTables = append(cp.extraTables, t)
		}
	}
	cp.known = cp.known.merged(rhsKnown)
	cp.merges = append(cp.merges, filterMerge{at: len(q.filters), conn: conn, rhs: rhs})
	if len(rhs.orders) > 0 {
		cp.explicitOrder = true
		cp.orders = slices.Clone(rhs.orders)
	}
	return cp
}

// pkInIfSliced returns q, or for a sliced q a query of all rows of its
// model filtered on pk__in the primary keys of q, as Django's __or__ turns a
// queryset that cannot filter any more into
// model._base_manager.filter(pk__in=qs.values("pk")).
func (q *query) pkInIfSliced() *query {
	if !q.sliced() {
		return q
	}
	return newQuery(q.db, q.model).filter([]any{Q("pk__in", q.withValues([]string{"pk"}))}, false)
}

// mergeScope tracks the joins of the filters of a merged queryset while the
// compiler resolves them. Django resolves those filters in a query of their
// own and then adds its joins to the query; the compiler resolves them in
// the join set of the query, and mergeScope makes the reuse of the joins and
// their types come out as Django's do.
type mergeScope struct {
	// outer is the scope of the merged queryset that this one is merged
	// into, nil for a merge into the query itself.
	outer *mergeScope
	// reusable holds the joins that a multi-valued hop of the filters can
	// reuse, each once: under Or and Xor, those of the query before the
	// merge, as Django's combine reuses each alias of the query once; under
	// And none.
	reusable map[*join]bool
	// touched holds the joins that the filters created or reused, which make
	// up the joins of Django's query of their own.
	touched map[*join]bool
}

// touch records that the filters of the merged queryset use j, which no
// other join of them reuses through reusable any more.
func (s *mergeScope) touch(j *join) {
	s.touched[j] = true
	for o := s; o != nil; o = o.outer {
		delete(o.reusable, j)
	}
}

// mayReuse reports whether a multi-valued hop of the merged filters can
// reuse j: a join that they use already, within the Filter call that
// canReuse tracks or anywhere when canReuse is nil, or a reusable join.
func (s *mergeScope) mayReuse(j *join, canReuse map[*join]bool) bool {
	if canReuse != nil && canReuse[j] || canReuse == nil && s.touched[j] {
		return true
	}
	for o := s; o != nil; o = o.outer {
		if o.reusable[j] {
			return true
		}
	}
	return false
}

// mergeFilters resolves the filters of the merged queryset m.rhs and
// connects them to root by m.conn, as Django's Query.combine. The types of
// the joins come from the votes of both sides, by Django's JoinPromoter for
// two children.
func (c *compiler) mergeFilters(root *whereNode, m filterMerge) (*whereNode, error) {
	js := c.joins
	outer := js.merge
	scope := &mergeScope{outer: outer, reusable: map[*join]bool{}, touched: map[*join]bool{}}
	var lhsInner []*join
	for _, j := range js.joins {
		if outer != nil && !outer.touched[j] {
			continue
		}
		if !j.outer {
			lhsInner = append(lhsInner, j)
		}
		if m.conn != connAnd {
			scope.reusable[j] = true
		}
	}
	// The filters see each join with the type that a query of their own
	// gives it when it creates it; the types of the query come back after.
	before := make(map[*join]bool, len(js.joins))
	for _, j := range js.joins {
		before[j] = j.outer
	}
	for _, j := range js.joins {
		j.outer = freshOuter(j)
	}

	q, annots, names, resolved, aliases, kinds := c.q, c.annots, c.annotNames, c.resolved, c.aliases, c.annotKinds
	c.q, c.annots, c.annotNames, c.resolved, c.aliases, c.annotKinds = m.rhs, map[string]sqlNode{}, nil, 0, nil, nil
	js.merge = scope
	rhsRoot, err := c.filterTree()
	c.q, c.annots, c.annotNames, c.resolved, c.aliases, c.annotKinds = q, annots, names, resolved, aliases, kinds
	js.merge = outer
	if err != nil {
		return nil, err
	}

	// A join of the query that the filters reuse votes with the type the
	// filters gave it. A join they added takes the type that Django's
	// Query.join gives it when combine adds it, after the parent, and votes
	// when that is INNER.
	var rhsInner []*join
	for _, j := range js.joins {
		if _, ok := before[j]; ok && scope.touched[j] && !j.outer {
			rhsInner = append(rhsInner, j)
		}
	}
	for _, j := range js.joins {
		if o, ok := before[j]; ok {
			j.outer = o
			continue
		}
		j.outer = j.nullable || j.parent.outer
		if !j.outer {
			rhsInner = append(rhsInner, j)
		}
	}
	if outer != nil {
		maps.Copy(outer.touched, scope.touched)
	}
	promoter := newJoinPromoter(m.conn, 2, false)
	promoter.addVotes(lhsInner)
	promoter.addVotes(rhsInner)
	promoter.update(js)

	if root.conn != m.conn {
		root = &whereNode{conn: m.conn, children: []whereChild{{node: root}}}
	}
	if rhsRoot.empty() {
		// A queryset without filters matches every row, which simplify
		// tells from the empty node.
		root.children = append(root.children, whereChild{node: &whereNode{conn: connAnd}})
	} else {
		root.add(rhsRoot)
	}
	return root, nil
}

// freshOuter reports whether a query of its own creates j as a LEFT OUTER
// join: when its hop is nullable or its parent is LEFT OUTER, as Django's
// Query.join decides.
func freshOuter(j *join) bool {
	if j.parent == nil {
		return false
	}
	return j.nullable || freshOuter(j.parent)
}
