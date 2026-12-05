package orm

import (
	"slices"
	"sort"
	"strings"
)

// resolveSelectRelated resolves the SelectRelated names of the query into the
// relations to load, parents before the relations below them. It follows
// forward FK, forward O2O, and reverse O2O relations, and at the top level the
// filtered relations of the query. The joins are shared with the filters and
// the ordering: a relation that a filter already joins is not joined again.
// mask is the select mask of Defer and Only, which must load each relation,
// as Django's select_related_descend requires.
func (c *compiler) resolveSelectRelated(mask selectMask) ([]relPlan, error) {
	var plans []relPlan
	names := pathNames{filtered: c.q.filtered}
	for _, name := range c.q.selectRelated {
		model := c.q.model
		parent := -1
		cur := mask
		var hops []hop
		for i, part := range strings.Split(name, lookupSep) {
			var (
				f   *Field
				rev *ReverseRelation
				rel *relationPath
				fr  *filteredRelation
			)
			// As in Django, a filtered relation is a name of the top level
			// only.
			if i == 0 {
				fr = names.filteredRelation(part)
			}
			if fr != nil {
				rel = fr.path()
			} else {
				f, rev, rel = selectRelatedStep(model, part)
			}
			if rel == nil {
				// Django names the part that failed, and tells a field that
				// is not a relation from a name that is no field at all.
				problem := "invalid field name(s)"
				if f != nil {
					problem = "non-relational field"
				}
				return nil, &FieldError{
					Model: c.q.model.Name(),
					Message: problem + " given in select_related: '" + part +
						"'. Choices are: " + relationChoices(model, c.q.filtered),
				}
			}
			var (
				key     any = f
				relName string
				keep    *Field
			)
			switch {
			case fr != nil:
				key = fr
				if fr.reverse != nil && fr.reverse.Kind != RelM2M {
					keep = fr.reverse.Field
				}
			case rev != nil:
				key, relName, keep = rev, rev.Name, rev.Field
			default:
				relName = f.Attr
			}
			// A filtered relation that Defer does not name loads every
			// field.
			sub, ok := cur[key]
			if fr == nil && len(cur) > 0 && !ok {
				return nil, &FieldError{
					Model: c.q.model.Name(),
					Message: "Field " + model.Name() + "." + relName +
						" cannot be both deferred and traversed using select_related at the same time.",
				}
			}
			cur = sub
			hops = append(hops, rel.hops...)
			joins := c.joins.setup(hops, nil)
			if c.joinErr != nil {
				return nil, c.joinErr
			}
			j := joins[len(joins)-1]
			idx := -1
			for k, p := range plans {
				if p.join == j {
					idx = k
					break
				}
			}
			if idx < 0 {
				// The object of a reverse one-to-one relation gets the owner
				// on its foreign key, which is loaded then.
				fields, deferred := loadedFields(rel.target, sub, keep)
				if rev != nil && fields != nil && rel.target.hasParentLink(rev.Field) {
					from, _ := loadedFields(c.q.model, mask, c.q.keep...)
					if parent >= 0 {
						from = plans[parent].fields
					}
					fields, deferred = withParentLoaded(rel.target, fields, model, from)
				}
				if err := checkDeferrable(rel.target, deferred); err != nil {
					return nil, err
				}
				if fr != nil {
					if err := checkFilteredCache(model, fr); err != nil {
						return nil, err
					}
				}
				plans = append(plans, relPlan{
					field: f, rev: rev, filtered: fr, join: j, parent: parent,
					fields: fields, deferred: deferred,
				})
				idx = len(plans) - 1
			}
			parent = idx
			model = rel.target
		}
	}
	return plans, nil
}

// withParentLoaded returns the fields of child, a multi-table child that
// select_related reaches from parent through a parent link, to load: fields
// and the fields of child that are the fields from, which the query loads of
// parent, as Django's get_select_from_parent gives the child the columns
// that the query selects of its parent. It returns the attnames of the other
// fields as well. from is nil when the query loads every field of parent.
func withParentLoaded(child *Model, fields []*Field, parent *Model, from []*Field) ([]*Field, []string) {
	if from == nil {
		from = parent.fields
	}
	declaring := func(m *Model, f *Field) *Model {
		if f.inheritedFrom != nil {
			return f.inheritedFrom
		}
		return m.ConcreteModel()
	}
	var loaded []*Field
	var deferred []string
	for _, f := range child.fields {
		if slices.Contains(fields, f) || f.inheritedFrom != nil && slices.ContainsFunc(from, func(g *Field) bool {
			return g.Column == f.Column && declaring(parent, g) == f.inheritedFrom
		}) {
			loaded = append(loaded, f)
		} else {
			deferred = append(deferred, attname(f))
		}
	}
	if len(deferred) == 0 {
		return nil, nil
	}
	return loaded, deferred
}

// relColumn returns the column of the field f of the model that r loads.
// Across a reverse parent link of a multi-table child, a field that the
// child inherits is read from the join of the parent that the relation
// starts at, as Django's get_default_columns with from_parent reads the
// columns of a parent that the query already selects, so the table of the
// parent is not joined a second time. The primary key stays on the table
// of the child, whose NULL tells that the parent has no child.
func (c *compiler) relColumn(r relPlan, f *Field) colNode {
	from, child := r.join.parent, r.join.model
	if from != nil && r.rev != nil && child.hasParentLink(r.rev.Field) && f.inheritedFrom != nil &&
		f != child.pk && f.Column != f.inheritedFrom.pk.Column {
		if p := from.model.ConcreteModel(); p == f.inheritedFrom || slices.Contains(p.Parents(), f.inheritedFrom) {
			return c.fieldColumn(from, f)
		}
	}
	return c.fieldColumn(r.join, f)
}

// selectRelatedStep finds the forward FK/O2O or reverse O2O relation of m
// named by name. A reverse FK is multi-valued and is rejected (returning
// nil, nil, nil). When name addresses a plain non-relational field of m, f is
// returned with a nil path so the caller distinguishes non-relational from
// invalid field names.
func selectRelatedStep(m *Model, name string) (*Field, *ReverseRelation, *relationPath) {
	f, rel, ok := lookupName(m, name)
	if !ok {
		if byName, found := m.byName[name]; found {
			f, rel, ok = lookupName(m, byName.Attr)
		}
	}
	if ok {
		if rel != nil && rel.local != nil {
			return f, nil, rel
		}
		if rel != nil && rel.reverse != nil {
			if rel.reverse.Kind == RelO2O && !rel.reverse.Hidden {
				return nil, rel.reverse, rel
			}
			return nil, nil, nil
		}
		return f, nil, nil
	}
	// Also accept reverse O2O accessor Name when it differs from QueryName.
	if rev, found, _ := m.lookupReverseAccessor(name); found && rev.Kind == RelO2O && !rev.Hidden &&
		m.PrimaryKey() != nil && rev.Source.PrimaryKey() != nil {
		return nil, rev, &relationPath{
			hops: []hop{{
				fromColumn: rev.Field.Rel.TargetKey().Column,
				target:     rev.Source,
				toColumn:   rev.Field.Column,
				nullable:   true,
			}},
			target:  rev.Source,
			reverse: rev,
		}
	}
	return nil, nil, nil
}

// relationChoices lists the forward FK/O2O fields and reverse O2O relations of
// m, and then the names of the filtered relations, for a select_related error
// message, or "(none)" as Django writes it.
func relationChoices(m *Model, filtered []*filteredRelation) string {
	seen := make(map[string]bool)
	for _, f := range m.fields {
		if f.Rel != nil && isForwardToOne(f.Rel.Kind) {
			seen[f.Attr] = true
		}
	}
	for _, rev := range m.reverseRels {
		if rev.Kind == RelO2O && !rev.Hidden {
			seen[rev.Name] = true
		}
	}
	names := make([]string, 0, len(seen)+len(filtered))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, fr := range filtered {
		names = append(names, fr.name)
	}
	if len(names) == 0 {
		return "(none)"
	}
	return strings.Join(names, ", ")
}

// rowsStmt returns the SELECT of model rows for the query and the plan to
// scan its result. The annotations are selected after the model's columns.
func (q *query) rowsStmt() (*selectStmt, *rowPlan, error) {
	if q.combinator != "" {
		cs, err := q.compound(nil, partRows, true)
		if err != nil {
			return nil, nil, err
		}
		cs.plan.ncols = len(cs.stmt.items)
		return cs.stmt, cs.plan, nil
	}
	c, err := q.compile()
	if err != nil {
		return nil, nil, err
	}
	items, plan, err := c.rowsItems()
	if err != nil {
		return nil, nil, err
	}
	lockOf, err := c.lockTables(plan.rels)
	if err != nil {
		return nil, nil, err
	}
	stmt, err := c.build(items, true)
	if err != nil {
		return nil, nil, err
	}
	stmt.lockOf = lockOf
	if c.empty {
		return nil, nil, errEmptyResultSet
	}
	plan.ncols = len(stmt.items)
	return stmt, plan, nil
}

// rowsItems returns the SELECT list of model rows for the query of c and the
// plan to scan it, without the count of its columns, which the ordering can
// still add to.
func (c *compiler) rowsItems() ([]selectItem, *rowPlan, error) {
	q := c.q
	plan := &rowPlan{dialect: c.d, model: q.model}
	items := make([]selectItem, 0, len(q.model.fields)+1)
	if c.m2mPrefetchCol != nil && q.m2mPrefetch != nil {
		srcFK := q.m2mPrefetch.sourceFK
		items = append(items, selectItem{
			node:  *c.m2mPrefetchCol,
			alias: "_prefetch_related_val_" + srcFK.Column,
		})
		plan.prefetchParentField = q.m2mPrefetch.parentPKField
	}
	mask, err := q.selectMask()
	if err != nil {
		return nil, nil, err
	}
	plan.fields, plan.deferred = loadedFields(q.model, mask, q.keep...)
	if !q.refresh {
		if err := checkDeferrable(q.model, plan.deferred); err != nil {
			return nil, nil, err
		}
	}
	for _, f := range plan.loaded() {
		items = append(items, selectItem{node: c.baseColumn(f)})
	}
	plan.rels, err = c.resolveSelectRelated(mask)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range plan.rels {
		for _, f := range r.loaded() {
			items = append(items, selectItem{node: c.relColumn(r, f)})
		}
	}
	// The Select columns of Extra come before the annotations, and the
	// rows carry both in AllAnnotated.
	for _, name := range c.extraNames {
		n := c.extras[name]
		items = append(items, selectItem{node: n, alias: name})
		plan.annots = append(plan.annots, name)
		plan.annotTypes = append(plan.annotTypes, n.vtype())
	}
	for _, name := range c.selectedAnnots(c.annotNames) {
		n := c.annots[name]
		items = append(items, selectItem{node: n, alias: name})
		plan.annots = append(plan.annots, name)
		plan.annotTypes = append(plan.annotTypes, n.vtype())
	}
	return items, plan, nil
}

// selectSQL returns the SELECT of model rows as text and arguments.
func (q *query) selectSQL() (string, []any, *rowPlan, error) {
	stmt, plan, err := q.rowsStmt()
	if err != nil {
		return "", nil, nil, err
	}
	w := newSQLWriter(q.db.Dialect())
	stmt.render(w)
	plan.alias = q.db.Alias()
	return w.String(), w.args, plan, nil
}
