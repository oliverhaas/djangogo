package orm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// FilteredRelation is the relation named relation, such as "book" or
// "book__editor", joined to the related rows that meet condition only,
// Django's FilteredRelation. Annotate and Alias take it in place of an
// expression, and the name it gets there addresses the relation in the keys
// of the later calls:
//
//	orm.Query[Author](db).
//		Annotate("book_alice", orm.FilteredRelation("book", orm.Q("book__title__iexact", "poem by alice"))).
//		Filter("book_alice__isnull", false)
//
// The keys of the condition read the related model through the relation
// ("book__title"). The join of the name holds the condition in its ON
// clause, and each name joins the relation once more.
func FilteredRelation(relation string, condition ...Cond) Expr {
	cond := Q().And(condition...)
	e := Expr{kind: exprFilteredRelation, key: relation, filter: &cond}
	if relation == "" {
		e.err = errors.New("orm: relation_name cannot be empty")
	}
	return e
}

// filteredRelation is a FilteredRelation that Annotate or Alias named.
type filteredRelation struct {
	// name is the name that Annotate or Alias gave the relation.
	name string
	// relation is the key of the relation, FilteredRelation's relation_name.
	relation string
	// cond is the condition, whose keys address the relation by name.
	cond Cond
	// hops are the joins of the relation; the last one has filtered set.
	hops []hop
	// m2m and reverse describe the relation as relationPath does.
	m2m     bool
	reverse *ReverseRelation
}

// target returns the related model of fr.
func (fr *filteredRelation) target() *Model {
	return fr.hops[len(fr.hops)-1].target
}

// path returns the relation that the name of fr addresses. It has no local
// column, so that a key that ends on the relation reads its table: the join
// of a filtered relation is never trimmed.
func (fr *filteredRelation) path() *relationPath {
	target := fr.target()
	return &relationPath{
		hops:      fr.hops,
		target:    target,
		targetKey: target.PrimaryKey(),
		m2m:       fr.m2m,
		reverse:   fr.reverse,
	}
}

// addFilteredRelation gives the FilteredRelation e the name name, as
// Django's Query.add_filtered_relation does. The relation must be a key
// without a lookup, and each key of the condition must stay inside the
// relation. The keys that start with the relation then start with name.
func (q *query) addFilteredRelation(name string, e Expr) error {
	if e.err != nil {
		return e.err
	}
	names := pathNames{annotations: q.annotationNames(), filtered: q.filtered}
	p, err := resolvePath(q.model, strings.Split(e.key, lookupSep), names)
	if err != nil {
		return err
	}
	if len(p.rest) > 0 {
		return fmt.Errorf("orm: FilteredRelation's relation_name cannot contain lookups (got '%s')", e.key)
	}
	if !p.relation {
		return fmt.Errorf("orm: FilteredRelation's relation_name must name a relation (got '%s')", e.key)
	}
	if err := q.checkFilteredCondition(e.key, *e.filter, names); err != nil {
		return err
	}
	if condHasQuerySet(*e.filter) {
		return errors.New("orm: Passing a QuerySet within a FilteredRelation is not supported")
	}
	prefix := e.key + lookupSep
	fr := &filteredRelation{
		name:     name,
		relation: e.key,
		cond: e.filter.renamed(func(key string) string {
			if strings.HasPrefix(key, prefix) {
				return name + key[len(e.key):]
			}
			return key
		}, true),
		hops:    slices.Concat(p.hops, p.trimmed),
		m2m:     p.m2m,
		reverse: p.reverse,
	}
	fr.hops[len(fr.hops)-1].filtered = fr
	q.filtered = slices.DeleteFunc(q.filtered, func(o *filteredRelation) bool { return o.name == name })
	q.filtered = append(q.filtered, fr)
	return nil
}

// checkFilteredCondition checks that each key of the condition cond of the
// filtered relation relation follows the relation and goes at most one
// relation further, with the words of Django's add_filtered_relation. A key
// that names an annotation passes.
func (q *query) checkFilteredCondition(relation string, cond Cond, names pathNames) error {
	var keys []string
	cond.renamed(func(key string) string {
		keys = append(keys, key)
		return key
	}, false)
	relParts := strings.Split(relation, lookupSep)
	for _, key := range keys {
		parts := strings.Split(key, lookupSep)
		if namesAnnotation(parts, names.annotations) {
			continue
		}
		p, err := resolvePath(q.model, parts, names)
		if err != nil {
			return err
		}
		fieldParts := parts[:len(parts)-len(p.rest)]
		shift := 1
		if len(p.rest) == 0 {
			shift = 2
		}
		for i := 0; i < len(fieldParts)-shift && i < len(relParts); i++ {
			if fieldParts[i] != relParts[i] {
				return fmt.Errorf("orm: FilteredRelation's condition doesn't support relations outside the '%s' (got '%s')",
					relation, key)
			}
		}
		if len(fieldParts) > len(relParts)+1 {
			return fmt.Errorf("orm: FilteredRelation's condition doesn't support nested relations deeper than "+
				"the relation_name (got '%s' for '%s')", key, relation)
		}
	}
	return nil
}

// namesAnnotation reports whether a prefix of parts is one of annotations,
// as Django's refs_expression finds one.
func namesAnnotation(parts, annotations []string) bool {
	for i := 1; i <= len(parts); i++ {
		if slices.Contains(annotations, strings.Join(parts[:i], lookupSep)) {
			return true
		}
	}
	return false
}

// condHasQuerySet reports whether a value of c, or of an expression in c,
// is a queryset.
func condHasQuerySet(c Cond) bool {
	for _, ch := range c.children {
		switch {
		case ch.sub != nil:
			if condHasQuerySet(*ch.sub) {
				return true
			}
		case ch.expr != nil:
			if exprHasQuerySet(*ch.expr) {
				return true
			}
		default:
			if valueHasQuerySet(ch.value) {
				return true
			}
		}
	}
	return false
}

// valueHasQuerySet is condHasQuerySet for the value of a condition or a
// When.
func valueHasQuerySet(v any) bool {
	switch x := v.(type) {
	case AnyQuerySet:
		return true
	case Expr:
		return exprHasQuerySet(x)
	case *Expr:
		return x != nil && exprHasQuerySet(*x)
	}
	return false
}

// exprHasQuerySet is condHasQuerySet for the conditions of the When terms
// in e and for the values of its lookup expressions.
func exprHasQuerySet(e Expr) bool {
	if e.kind == exprLookup && valueHasQuerySet(e.value) {
		return true
	}
	for _, x := range []*Expr{e.left, e.right, e.arg, e.def} {
		if x != nil && exprHasQuerySet(*x) {
			return true
		}
	}
	for _, x := range e.args {
		if exprHasQuerySet(x) {
			return true
		}
	}
	for _, w := range e.whens {
		if condHasQuerySet(w.Cond) || valueHasQuerySet(w.Then) {
			return true
		}
	}
	return e.filter != nil && condHasQuerySet(*e.filter)
}

// pathNames returns the names that a key of the query can start with
// besides the fields of its model: the annotations resolved so far and the
// filtered relations.
func (c *compiler) pathNames() pathNames {
	return pathNames{annotations: c.annotNames, filtered: c.q.filtered}
}

// resolveFilteredJoin resolves the condition of the new join j of a filtered
// relation for its ON clause, as Django's FilteredRelation.resolve_expression
// does: a negation across a multi-valued relation stays a join, and no join
// changes its type. reuse holds the multi-valued joins that the condition
// reuses, nil for any. An error is kept in c.joinErr, which column reports.
func (c *compiler) resolveFilteredJoin(j *join, reuse map[*join]bool) {
	if c.joinErr != nil {
		return
	}
	saved, used, noSplit, keep := c.reuse, c.used, c.noSplit, c.keepJoinTypes
	c.reuse, c.used, c.noSplit, c.keepJoinTypes = reuse, nil, true, true
	node, _, err := c.addQ(j.filtered.cond, false)
	c.reuse, c.used, c.noSplit, c.keepJoinTypes = saved, used, noSplit, keep
	if err != nil {
		c.joinErr = err
		return
	}
	switch node.simplify() {
	case matchAll:
	case matchNone:
		j.cond = &whereNode{conn: connAnd, children: []whereChild{{pred: &predicate{empty: true}}}}
	default:
		j.cond = node
	}
}

// filteredExclude resolves the condition key=value under a negation whose
// key crosses a multi-valued relation through a filtered relation, as
// Django's split_exclude does with the filtered relations of the query: as
// the rows of the model that meet the condition in a subquery that joins
// the filtered relations itself. The caller negates the result. A reference
// to a field in value reads the field of the row of the outer query.
func (c *compiler) filteredExclude(key string, value any) (*whereNode, error) {
	if v, ok := value.(Expr); ok {
		switch v.kind {
		case exprOuterRef:
			value = OuterRef(v)
		case exprField:
			value = OuterRef(v.key)
		}
	}
	sub := &query{db: c.q.db, model: c.q.model, limit: -1, filtered: c.q.filtered, zone: c.q.zone}
	sub.filters = []Cond{Q(key, value).And(Q("pk", OuterRef("pk")))}
	return c.buildExprFilter(Exists(sub))
}

// checkFilteredCache checks that m, whose objects SelectRelated gives the
// related object of the filtered relation fr, embeds orm.RelCache, which
// holds that object under the name of fr.
func checkFilteredCache(m *Model, fr *filteredRelation) error {
	if m.cacheIndex == nil {
		return fmt.Errorf("orm: %s must embed orm.RelCache to select the FilteredRelation '%s': "+
			"an object holds the related object there", m.Name(), fr.name)
	}
	return nil
}
