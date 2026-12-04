package orm

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// join is one table of a query's FROM clause: the base table, or a table
// joined to its parent on parent.fromColumn = alias.toColumn.
type join struct {
	alias      string
	model      *Model
	parent     *join // nil for the base table
	fromColumn string
	toColumn   string
	// nullable reports that the join may match no row.
	nullable bool
	// outer selects LEFT OUTER JOIN over INNER JOIN. It is always false for
	// the base table.
	outer bool
	// read reports that the statement reads a column of the table. A join that
	// is only reserved is left out of the FROM clause.
	read bool
	// generic and genericOnParent come from the hop of a generic relation: the
	// ON clause also restricts the content type column, of this table or, with
	// genericOnParent, of the parent's.
	generic         *GenericRelation
	genericOnParent bool
	// filtered is the filtered relation the join follows, and cond its
	// condition resolved against the query, which the ON clause adds. cond
	// is nil for a condition that every row meets.
	filtered *filteredRelation
	cond     *whereNode
}

// joinSet is the set of tables a query reads. A single-valued relation
// traversed by several keys (a filter, an ordering, a select_related) is
// joined once. A multi-valued relation (reverse FK) is reused only within the
// same Filter/Exclude call (controlled by canReuse), matching Django's join
// reuse rules.
type joinSet struct {
	base  *join
	joins []*join // joined tables in creation order, without the base
	// aliases counts the aliases handed out per table name.
	aliases map[string]int
	// aliasPrefix is "T" for main queries. A subquery takes the letter after
	// the prefix of the query it is part of: "U", then "V" and so on, as
	// Django's bump_prefix does.
	aliasPrefix string
	// nextSubAlias is the next numeric suffix when aliasPrefix is not "T".
	nextSubAlias int
	// onFiltered resolves the condition of the join j of a filtered relation
	// when the join is created. reuse holds the multi-valued joins that the
	// condition reuses, nil for any.
	onFiltered func(j *join, reuse map[*join]bool)
	// merge is the scope of the filters of a merged queryset while the
	// compiler resolves them (see mergeScope), nil otherwise.
	merge *mergeScope
}

// newJoinSet returns the join set of a query on model m. The base table is
// aliased by its own name.
func newJoinSet(m *Model) *joinSet {
	return &joinSet{
		base:        &join{alias: m.Table(), model: m},
		aliases:     map[string]int{m.Table(): 1},
		aliasPrefix: "T",
	}
}

// newSubqueryJoinSet returns the join set of a subquery on model m whose
// aliases start with prefix. The base table is aliased prefix and base, such
// as "U0", and every joined table takes the next number, so that no alias
// collides with one of the queries the subquery is part of.
func newSubqueryJoinSet(m *Model, prefix string, base int) *joinSet {
	return &joinSet{
		base:         &join{alias: prefix + strconv.Itoa(base), model: m},
		aliases:      make(map[string]int),
		aliasPrefix:  prefix,
		nextSubAlias: base + 1,
	}
}

// nextAliasPrefix returns the alias prefix of a subquery of a query whose
// prefix is p, in the order of Django's bump_prefix: the next letter, and
// after "Z" the prefixes of one more letter in alphabetical order, so "AA"
// follows "Z", "BA" follows "AZ" and "AAA" follows "ZZ".
func nextAliasPrefix(p string) string {
	b := []byte(p)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 'Z' {
			b[i]++
			return string(b)
		}
		b[i] = 'A'
	}
	return strings.Repeat("A", len(p)+1)
}

// setup follows hops from the base table and returns the join of each hop,
// creating the ones that do not exist yet. A new join is LEFT OUTER when its
// hop is nullable or its parent is LEFT OUTER, and INNER otherwise, as in
// Django's Query.join.
func (js *joinSet) setup(hops []hop, canReuse map[*join]bool) []*join {
	return js.follow(js.base, hops, true, canReuse)
}

// reserve records the joins of hops from parent without reading from them. A
// condition on a foreign-key column is answered by the column itself, but it
// still says something about the relation: the join takes part in the votes
// on the join types, so that a later key which does read the table finds it
// with the right type. This is the join Django creates and then trims.
func (js *joinSet) reserve(parent *join, hops []hop, canReuse map[*join]bool) []*join {
	return js.follow(parent, hops, false, canReuse)
}

// used returns the number of joins the statement reads from.
func (js *joinSet) used() int {
	n := 0
	for _, j := range js.joins {
		if j.read {
			n++
		}
	}
	return n
}

// follow returns the join of each hop from parent, creating the missing ones
// and marking them as read when read is set.
func (js *joinSet) follow(parent *join, hops []hop, read bool, canReuse map[*join]bool) []*join {
	out := make([]*join, 0, len(hops))
	for _, h := range hops {
		j := js.find(parent, h, canReuse)
		if j == nil {
			j = &join{
				alias:           js.newAlias(h.target.Table(), h.filtered),
				model:           h.target,
				parent:          parent,
				fromColumn:      h.fromColumn,
				toColumn:        h.toColumn,
				nullable:        h.nullable,
				outer:           h.nullable || parent.outer,
				generic:         h.generic,
				genericOnParent: h.genericOnParent,
				filtered:        h.filtered,
			}
			js.joins = append(js.joins, j)
			if h.filtered != nil && js.onFiltered != nil {
				js.resolveFiltered(j, h.many, canReuse)
			}
		}
		if js.merge != nil {
			js.merge.touch(j)
		}
		if h.many && canReuse != nil {
			canReuse[j] = true
		}
		j.read = j.read || read
		out = append(out, j)
		parent = j
	}
	return out
}

// resolveFiltered resolves the condition of the new join j of a filtered
// relation. The condition reuses j and, of a multi-valued relation, the
// joins that canReuse allows; of any other relation it reuses any join, as
// Django's Query.join resolves a FilteredRelation. A join that the condition
// adds comes before j, whose ON clause reads it.
func (js *joinSet) resolveFiltered(j *join, many bool, canReuse map[*join]bool) {
	var reuse map[*join]bool
	if many && canReuse != nil {
		reuse = maps.Clone(canReuse)
		reuse[j] = true
	}
	n := len(js.joins)
	js.onFiltered(j, reuse)
	if len(js.joins) > n {
		js.joins = append(slices.Delete(js.joins, n-1, n), j)
	}
}

// fieldColumn returns the column of f read from the table of j and the
// joins it reads. A field that the model of j inherits through multi-table
// inheritance is read from the table of the ancestor that holds it, joined
// through the parent links. The primary key of an ancestor is read from the
// first parent link on the way instead when each parent link after it is the
// primary key of its model, as Django trims that join.
func (js *joinSet) fieldColumn(j *join, f *Field, canReuse map[*join]bool) (colNode, []*join) {
	anc := f.inheritedFrom
	if anc == nil || j.model.ConcreteModel() == anc {
		return colNode{join: j, field: f}, nil
	}
	hops, keyed := ancestorHops(j.model, anc)
	if len(hops) == 0 {
		return colNode{join: j, field: f}, nil
	}
	if keyed && f.Column == anc.pk.Column {
		return colNode{join: j, field: ancestorPath(j.model, anc)[0]}, nil
	}
	joins := js.follow(j, hops, true, canReuse)
	return colNode{join: joins[len(joins)-1], field: f}, joins
}

// find returns the existing join for hop h from parent, or nil. A multi-valued
// hop is only reused as mayReuse allows. Of several joins it returns the
// most recent, as Django's Query.join does: an annotation after a second
// Filter on a many-to-many relation reads the join of that Filter.
func (js *joinSet) find(parent *join, h hop, canReuse map[*join]bool) *join {
	for i := len(js.joins) - 1; i >= 0; i-- {
		j := js.joins[i]
		if j.parent == parent && j.model == h.target && j.fromColumn == h.fromColumn && j.toColumn == h.toColumn &&
			j.generic == h.generic && j.genericOnParent == h.genericOnParent && j.filtered == h.filtered {
			if h.many && !js.mayReuse(j, canReuse) {
				continue
			}
			return j
		}
	}
	return nil
}

// mayReuse reports whether a multi-valued hop can reuse the join j: any
// join when canReuse is nil (OrderBy, Values, Annotate), and otherwise one
// of canReuse, the joins of the same Filter call. In the filters of a
// merged queryset the scope of the merge decides.
func (js *joinSet) mayReuse(j *join, canReuse map[*join]bool) bool {
	if js.merge != nil {
		return js.merge.mayReuse(j, canReuse)
	}
	return canReuse == nil || canReuse[j]
}

// newAlias returns the alias for a new use of table. For main queries, the
// first use is the table name itself, or the name of the filtered relation
// fr the join follows, and a later one is "T<n>" with n the position among
// all aliases of the query, matching Django's naming. In a subquery every
// table receives a fresh numbered alias, such as "U1".
func (js *joinSet) newAlias(table string, fr *filteredRelation) string {
	if js.aliasPrefix != "T" {
		alias := js.aliasPrefix + strconv.Itoa(js.nextSubAlias)
		js.nextSubAlias++
		return alias
	}
	js.aliases[table]++
	if js.aliases[table] == 1 {
		if fr != nil {
			return fr.name
		}
		return table
	}
	return "T" + strconv.Itoa(len(js.joins)+2)
}

// innerJoins returns the joins that are currently INNER. In the filters of
// a merged queryset it returns those that the filters use, the joins of
// Django's query of their own.
func (js *joinSet) innerJoins() []*join {
	var out []*join
	for _, j := range js.joins {
		if !j.outer && (js.merge == nil || js.merge.touched[j]) {
			out = append(out, j)
		}
	}
	return out
}

// promote turns the given joins into LEFT OUTER joins where that can change
// the result: a join is promoted when it is nullable or hangs off an outer
// join. Promoting a join re-examines the joins that hang off it. It ports
// Django's Query.promote_joins.
func (js *joinSet) promote(joins []*join) {
	queue := append([]*join(nil), joins...)
	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		if j.parent == nil || j.outer {
			continue
		}
		if !j.nullable && !j.parent.outer {
			continue
		}
		j.outer = true
		for _, child := range js.joins {
			if child.parent == j {
				queue = append(queue, child)
			}
		}
	}
}

// demote turns the given joins back into INNER joins, and with each one the
// chain of outer joins leading to it: a row can only satisfy a condition on a
// joined table when every join on the way matched. It ports Django's
// Query.demote_joins.
func (js *joinSet) demote(joins []*join) {
	queue := append([]*join(nil), joins...)
	for len(queue) > 0 {
		j := queue[0]
		queue = queue[1:]
		if !j.outer {
			continue
		}
		j.outer = false
		if j.parent != nil && j.parent.parent != nil {
			queue = append(queue, j.parent)
		}
	}
}

// joinPromoter decides the type of the joins used by the children of one
// condition node, porting Django's JoinPromoter. Each child votes for the
// joins it needs to be INNER. Under AND a single vote is enough; under OR a
// join may only be INNER when every child needs it, because a row must still
// be found through the other branch when the join matches nothing. Under
// XOR the votes change no join.
type joinPromoter struct {
	effective connector
	children  int
	votes     map[*join]int
	order     []*join // voted joins in first-vote order, for determinism
}

// newJoinPromoter returns the promoter for a node with n children combined by
// conn. A negated node swaps AND and OR, by De Morgan's laws, and counts a
// negated XOR as AND, as Django does.
func newJoinPromoter(conn connector, n int, negated bool) *joinPromoter {
	effective := conn
	if negated {
		effective = connAnd
		if conn == connAnd {
			effective = connOr
		}
	}
	return &joinPromoter{effective: effective, children: n, votes: make(map[*join]int)}
}

// addVotes records that one child needs each of joins to be INNER.
func (p *joinPromoter) addVotes(joins []*join) {
	seen := make(map[*join]bool, len(joins))
	for _, j := range joins {
		if j.parent == nil || seen[j] {
			continue
		}
		seen[j] = true
		if _, ok := p.votes[j]; !ok {
			p.order = append(p.order, j)
		}
		p.votes[j]++
	}
}

// update applies the votes to the join set and returns the joins that are
// required to be INNER, which the caller passes on as its own vote.
func (p *joinPromoter) update(js *joinSet) []*join {
	var toPromote, toDemote []*join
	for _, j := range p.order {
		votes := p.votes[j]
		or := p.effective == connOr
		if or && votes < p.children {
			toPromote = append(toPromote, j)
		}
		if p.effective == connAnd || or && votes == p.children {
			toDemote = append(toDemote, j)
		}
	}
	js.promote(toPromote)
	js.demote(toDemote)
	return toDemote
}
