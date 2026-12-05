package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
)

// errDeleteSliced is returned by Delete on a queryset with a limit or offset.
var errDeleteSliced = errors.New("orm: cannot use 'limit' or 'offset' with delete()")

// errUpdateSliced is returned by Update on a queryset with a limit or offset.
var errUpdateSliced = errors.New("orm: cannot update a query once a slice has been taken")

// deleteSQL returns the DELETE statement for the rows q matches.
func (q *query) deleteSQL() (string, []any, error) {
	c, err := q.compile()
	if err != nil {
		return "", nil, err
	}
	if q.sliced() {
		return "", nil, errDeleteSliced
	}
	if c.empty {
		return "", nil, errEmptyResultSet
	}
	w := newSQLWriter(c.d)
	w.write("DELETE FROM ")
	w.ident(q.model.Table())
	if err := c.renderRestriction(w); err != nil {
		return "", nil, err
	}
	return w.String(), w.args, nil
}

// renderRestriction writes the WHERE clause of an UPDATE or DELETE. Those
// statements cannot join, so a query whose filters span relations, filter
// against windows or read the tables of Extra selects the matching primary
// keys in a subquery instead.
func (c *compiler) renderRestriction(w *sqlWriter) error {
	if c.joins.used() == 0 && !c.q.hasAggregates() && c.qualify.empty() && len(c.q.extraTables) == 0 {
		if !c.where.empty() {
			w.write(" WHERE ")
			c.where.render(w)
		}
		return nil
	}
	pk := c.q.model.PrimaryKey()
	if pk == nil {
		return fmt.Errorf("orm: model %s has no primary key", c.q.model.Name())
	}
	items := []selectItem{{node: c.baseColumn(pk)}}
	sub := &selectStmt{c: c, items: items, limit: -1, groupBy: c.groupBy(items, nil)}
	w.write(" WHERE ")
	w.column(c.q.model.Table(), pk.Column)
	w.write(" IN (")
	sub.render(w)
	w.write(")")
	return nil
}

// errUpdateArgs is returned when the arguments of Update are not alternating
// field keys and values.
var errUpdateArgs = errors.New("orm: Update requires alternating string columns and values")

// updateAssignment is a field that an UPDATE sets and the value it sets.
type updateAssignment struct {
	field *Field
	value sqlNode
}

// relatedUpdate is the UPDATE of the table of an ancestor under multi-table
// inheritance that Update runs for the fields inherited from it, Django's
// related_updates.
type relatedUpdate struct {
	// model is the ancestor.
	model *Model
	// key is the field of the updated model that holds the primary key of
	// model.
	key *Field
	// c compiles the values against model, as Django resolves them against
	// the query of the ancestor.
	c    *compiler
	sets []updateAssignment
}

// updatePlan is what Update runs: the assignments to the table of the model
// and those to the tables of its ancestors.
type updatePlan struct {
	c       *compiler
	local   []updateAssignment
	related []*relatedUpdate
}

// updatePlan resolves the key/value pairs of Update for the rows q matches.
// A value is a plain value or an Expr over the fields of the row being
// updated; a field inherited under multi-table inheritance goes to the
// update of the table of its ancestor.
func (q *query) updatePlan(pairs []any) (*updatePlan, error) {
	c, err := q.compile()
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 || len(pairs)%2 != 0 {
		return nil, errUpdateArgs
	}
	if q.sliced() {
		return nil, errUpdateSliced
	}
	for _, o := range q.orders {
		for _, a := range q.annotations {
			if a.name == o.key && a.expr.containsAggregate() {
				return nil, &FieldError{
					Model:   q.model.Name(),
					Message: "cannot update when ordering by an aggregate: " + a.name,
				}
			}
		}
	}
	plan := &updatePlan{c: c}
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, errUpdateArgs
		}
		f, ok := lookupField(q.model, key)
		if !ok {
			if rel, found := nonConcreteField(q.model, key); found {
				return nil, &FieldError{
					Model:   q.model.Name(),
					Message: "cannot update model field " + rel + " (only concrete fields are permitted)",
				}
			}
			return nil, &FieldError{
				Model:   q.model.Name(),
				Message: "cannot resolve keyword '" + key + "' into field. Choices are: " + fieldChoices(q.model, nil),
			}
		}
		// Omit generated fields, as Django's add_update_fields does.
		if f.Generated != nil {
			continue
		}
		if f.inheritedFrom == nil {
			value, err := c.assignedValue(f, pairs[i+1])
			if err != nil {
				return nil, err
			}
			plan.local = append(plan.local, updateAssignment{field: f, value: value})
			continue
		}
		ru, err := plan.relatedFor(q, f.inheritedFrom)
		if err != nil {
			return nil, err
		}
		value, err := ru.c.assignedValue(f, pairs[i+1])
		if err != nil {
			return nil, err
		}
		ru.sets = append(ru.sets, updateAssignment{field: f, value: value})
	}
	if c.empty || len(plan.local) == 0 && len(plan.related) == 0 {
		return nil, errEmptyResultSet
	}
	return plan, nil
}

// relatedFor returns the update of the table of anc, an ancestor of the
// model of q, adding it on first use.
func (p *updatePlan) relatedFor(q *query, anc *Model) (*relatedUpdate, error) {
	for _, ru := range p.related {
		if ru.model == anc {
			return ru, nil
		}
	}
	ac, err := newQuery(q.db, anc).compile()
	if err != nil {
		return nil, err
	}
	ru := &relatedUpdate{model: anc, key: q.model.keyOf(anc), c: ac}
	p.related = append(p.related, ru)
	return ru, nil
}

// updateSQL returns the UPDATE statement that applies the key/value pairs to
// the rows q matches. It is an error when the pairs set fields inherited
// under multi-table inheritance, which need one statement per table.
func (q *query) updateSQL(pairs []any) (string, []any, error) {
	plan, err := q.updatePlan(pairs)
	if err != nil {
		return "", nil, err
	}
	return plan.sql(q)
}

// sql returns the UPDATE statement of p, which sets fields of the table of
// the model of q only.
func (p *updatePlan) sql(q *query) (string, []any, error) {
	if len(p.related) > 0 {
		return "", nil, fmt.Errorf("orm: update %s: the fields of the parent models need one statement per table", q.model.Name())
	}
	w := newSQLWriter(p.c.d)
	w.write("UPDATE ")
	w.ident(q.model.Table())
	w.write(" SET ")
	renderSets(w, p.local)
	if err := p.c.renderRestriction(w); err != nil {
		return "", nil, err
	}
	return w.String(), w.args, nil
}

// renderSets writes the assignments of an UPDATE.
func renderSets(w *sqlWriter, sets []updateAssignment) {
	for i, a := range sets {
		if i > 0 {
			w.write(", ")
		}
		w.ident(a.field.Column)
		w.write(" = ")
		a.value.render(w)
	}
}

// execRelated runs an update whose assignments span the tables of a model
// and its ancestors, as Django's SQLUpdateCompiler does: it selects the
// primary keys of the matching rows first, with those of the ancestors whose
// primary key the model does not share, and then updates each table for
// those rows. It returns the number of rows of the model's table that the
// update matched, or when it sets no field of that table the number of the
// first ancestor update that matched rows.
func (p *updatePlan) execRelated(ctx context.Context, q *query) (int64, error) {
	c := p.c
	pk := q.model.PrimaryKey()
	items := []selectItem{{node: c.baseColumn(pk)}}
	index := make([]int, len(p.related))
	cm := q.model.ConcreteModel()
	for i, ru := range p.related {
		// The primary key of the model is the one of the ancestor when
		// every parent link on the way is a primary key.
		link := cm.parentLink
		if path := ancestorPath(cm, ru.model); len(path) > 0 {
			link = path[0]
		}
		if _, keyed := ancestorHops(cm, ru.model); keyed && cm.pk == link {
			continue
		}
		index[i] = len(items)
		items = append(items, selectItem{node: c.baseColumn(ru.key)})
	}
	stmt, err := c.build(items, false)
	if err != nil {
		return 0, err
	}
	w := newSQLWriter(c.d)
	stmt.render(w)
	rows, err := q.db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		err = fmt.Errorf("orm: update %s: %w", q.model.Name(), err)
		q.db.markForRollbackOnError(ctx, err)
		return 0, err
	}
	var keys [][]any
	for rows.Next() {
		raw := make([]any, len(items))
		dest := make([]any, len(raw))
		for i := range raw {
			dest[i] = &raw[i]
		}
		if err := rows.Scan(dest...); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("orm: update %s: %w", q.model.Name(), err)
		}
		keys = append(keys, raw)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("orm: update %s: %w", q.model.Name(), err)
	}
	if len(keys) == 0 {
		return 0, nil
	}
	column := func(i int) []any {
		out := make([]any, len(keys))
		for j, row := range keys {
			out[j] = row[i]
		}
		return out
	}
	var count int64
	matched := false
	if len(p.local) > 0 {
		n, err := execUpdateByKeys(ctx, q.db, c.d, q.model, pk, p.local, column(0))
		if err != nil {
			return 0, err
		}
		count, matched = n, true
	}
	for i, ru := range p.related {
		n, err := execUpdateByKeys(ctx, q.db, ru.c.d, ru.model, ru.model.PrimaryKey(), ru.sets, column(index[i]))
		if err != nil {
			return 0, err
		}
		if !matched && n > 0 {
			count, matched = n, true
		}
	}
	return count, nil
}

// execUpdateByKeys runs UPDATE of the table of m with sets for the rows whose
// primary key pk is one of keys, in batches of the parameter limit of the
// dialect.
func execUpdateByKeys(ctx context.Context, db *DB, d Dialect, m *Model, pk *Field, sets []updateAssignment, keys []any) (int64, error) {
	scratch := newSQLWriter(d)
	renderSets(scratch, sets)
	bs := len(keys)
	if limit := dialectFeatures(d).MaxQueryParams; limit > 0 {
		bs = max(limit-len(scratch.args), 1)
	}
	var total int64
	for start := 0; start < len(keys); start += bs {
		chunk := keys[start:min(start+bs, len(keys))]
		w := newSQLWriter(d)
		w.write("UPDATE ")
		w.ident(m.Table())
		w.write(" SET ")
		renderSets(w, sets)
		w.write(" WHERE ")
		w.column(m.Table(), pk.Column)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		res, err := db.conn(ctx).ExecContext(ctx, w.String(), w.args...)
		if err != nil {
			err = fmt.Errorf("orm: update %s: %w", m.Name(), err)
			db.markForRollbackOnError(ctx, err)
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("orm: update %s: rows affected: %w", m.Name(), err)
		}
		total += n
	}
	return total, nil
}

// nonConcreteField describes the many-to-many field or the reverse relation of
// m that key names, in the form of Django's repr in its FieldError: a field
// as <ManyToManyField: tags>, a reverse relation as <ManyToOneRel:
// app.model> with the model that declares the relation. It reports false
// when key names neither.
func nonConcreteField(m *Model, key string) (string, bool) {
	if f, ok := m.ManyToManyField(key); ok {
		return "<ManyToManyField: " + f.Attr + ">", true
	}
	rev, ok := m.lookupReverseQuery(key)
	if !ok {
		return "", false
	}
	kind := "ManyToOneRel"
	switch rev.Kind {
	case RelO2O:
		kind = "OneToOneRel"
	case RelM2M:
		kind = "ManyToManyRel"
	}
	return "<" + kind + ": " + rev.Source.LabelLower() + ">", true
}

// boundValue returns the parameter that an UPDATE binds for value, a Go
// value of field f such as a related object or the key of one.
func boundValue(reg *Registry, d Dialect, f *Field, value any) (any, error) {
	if err := unsavedInstance(reg, value); err != nil {
		return nil, err
	}
	v, err := plainValue(reg, f, value)
	if err != nil {
		return nil, err
	}
	return bindField(d, f, v)
}

// unsavedInstance returns Django's error for value when it is an instance
// of a model without a primary key, which an UPDATE cannot assign, and nil
// otherwise.
func unsavedInstance(reg *Registry, value any) error {
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	m, ok := reg.ModelOf(value)
	if !ok {
		return nil
	}
	if _, zero, err := extractModelPK(m, rv); err == nil && zero {
		return fmt.Errorf("orm: Unsaved model instance <%s: %s> cannot be used in an ORM query.", //nolint:revive,staticcheck // Django's message
			m.Name(), Label(m, value))
	}
	return nil
}

// assignedValue resolves the value an UPDATE assigns to field f. An
// expression may only read the row that is updated: the statement has no
// joins, and an aggregate has no place in it.
func (c *compiler) assignedValue(f *Field, value any) (sqlNode, error) {
	var expr *Expr
	switch e := value.(type) {
	case Expr:
		expr = &e
	case *Expr:
		expr = e
	}
	if expr == nil {
		bound, err := boundValue(c.q.db.Registry(), c.d, f, value)
		if err != nil {
			return nil, err
		}
		return paramNode{value: bound}, nil
	}
	n, err := c.resolveExpr(*expr)
	if err != nil {
		return nil, err
	}
	if readsJoin(n) {
		return nil, &FieldError{Model: c.q.model.Name(), Message: errJoinedRef.Error()}
	}
	if n.aggregate() {
		return nil, &FieldError{Model: c.q.model.Name(), Message: "aggregate functions are not allowed in this query"}
	}
	if containsOver(n) {
		return nil, &FieldError{
			Model:   c.q.model.Name(),
			Message: fmt.Sprintf("window expressions are not allowed in this query (%s=%s)", f.Attr, exprClassName(*expr)),
		}
	}
	return n, nil
}
