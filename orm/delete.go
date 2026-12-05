package orm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// ErrProtected is matched by *ProtectedError when Delete cannot remove a row
// referenced through an on_delete=protect foreign key, like Django's
// ProtectedError.
var ErrProtected = errors.New("orm: protected foreign key prevents deletion")

// ErrRestricted is matched by *RestrictedError when Delete cannot remove a row
// referenced through an on_delete=restrict foreign key, like Django's
// RestrictedError.
var ErrRestricted = errors.New("orm: restricted foreign key prevents deletion")

// ProtectedError is returned by Delete when rows cannot be deleted because
// they are referenced through on_delete=protect foreign keys. It matches both
// ErrProtected and ErrIntegrity with errors.Is, mirroring Django's
// ProtectedError (a subclass of IntegrityError).
type ProtectedError struct {
	// Message is Django's ProtectedError message.
	Message string
	// ProtectedObjects holds the referencing model struct values blocking
	// deletion.
	ProtectedObjects []any
}

// Error returns Django's ProtectedError message.
func (e *ProtectedError) Error() string { return e.Message }

// Is reports whether target is ErrProtected or ErrIntegrity.
func (e *ProtectedError) Is(target error) bool {
	return target == ErrProtected || target == ErrIntegrity
}

// RestrictedError is returned by Delete when rows cannot be deleted because
// they are referenced through on_delete=restrict foreign keys and are not also
// being deleted via a CASCADE path. It matches both ErrRestricted and
// ErrIntegrity with errors.Is, mirroring Django's RestrictedError.
type RestrictedError struct {
	// Message is Django's RestrictedError message.
	Message string
	// RestrictedObjects holds the referencing model struct values blocking
	// deletion.
	RestrictedObjects []any
}

// Error returns Django's RestrictedError message.
func (e *RestrictedError) Error() string { return e.Message }

// Is reports whether target is ErrRestricted or ErrIntegrity.
func (e *RestrictedError) Is(target error) bool {
	return target == ErrRestricted || target == ErrIntegrity
}

// incomingFK pairs a child model with its FK field that references a target.
type incomingFK struct {
	model *Model
	field *Field
}

// incomingFKs returns every resolved FK in r (including auto-created M2M
// through tables) that points to the table of target, in registration and
// field-declaration order. A FK to a proxy model points to the table of its
// concrete model, and the fields of a proxy model are left out: they are
// those of the concrete model. So are the fields a model inherits from a
// parent under multi-table inheritance.
func incomingFKs(r *Registry, target *Model) []incomingFK {
	var out []incomingFK
	target = target.ConcreteModel()
	for _, m := range r.Models() {
		if m.Proxy() {
			continue
		}
		for _, f := range m.fields {
			if f.inheritedFrom == nil && f.Rel != nil && f.Rel.Target != nil && f.Rel.Target.ConcreteModel() == target {
				out = append(out, incomingFK{model: m, field: f})
			}
		}
	}
	for _, tm := range r.autoThroughModels {
		for _, f := range tm.fields {
			if f.Rel != nil && f.Rel.Target != nil && f.Rel.Target.ConcreteModel() == target {
				out = append(out, incomingFK{model: tm, field: f})
			}
		}
	}
	return out
}

// hasModelDeleteHandlers reports whether any PreDelete or PostDelete handler
// is registered for m.
func hasModelDeleteHandlers(m *Model) bool {
	if m.goType == nil {
		return false
	}
	return signals.has(m.goType, preDelete) || signals.has(m.goType, postDelete)
}

// canFastDelete reports whether the rows of m can be deleted with a DELETE
// statement, without loading them first, as Django's
// Collector.can_fast_delete: m has no delete handlers, no generic relations
// and no incoming foreign keys other than DO_NOTHING ones, and its parent
// link under multi-table inheritance, if any, is from. from is nil for the
// rows of a queryset, and otherwise the CASCADE foreign key of m through
// which their deletion reaches the rows.
func canFastDelete(r *Registry, m *Model, from *Field) bool {
	if from != nil && from.Rel.OnDelete != OnDeleteCascade {
		return false
	}
	if hasModelDeleteHandlers(m) || len(m.genericRels) > 0 {
		return false
	}
	for _, p := range m.ConcreteModel().mtiParents {
		if p.link != from {
			return false
		}
	}
	for _, inc := range incomingFKs(r, m) {
		if inc.field.Rel.OnDelete != OnDeleteDoNothing {
			return false
		}
	}
	return true
}

// fieldUpdate records a pending update of a foreign key on a child table,
// Django's Collector.field_updates: the column of the field gets value (nil
// for NULL) on the rows whose primary key is in pks, or, when byColumn is
// set, on the rows whose foreign key is in pks.
type fieldUpdate struct {
	model    *Model
	field    *Field
	value    any
	byColumn bool
	pks      []any
}

// fastCond is one condition of a fastDelete: the rows whose column holds one
// of vals, the keys of the deleted rows of source.
type fastCond struct {
	source *Model
	column string
	vals   []any
}

// fastDelete records rows of model that Delete removes with DELETE
// statements on their foreign keys, without loading them, Django's
// Collector.fast_deletes: the rows that match any of conds.
type fastDelete struct {
	model *Model
	conds []fastCond
}

// fastDeleteGroup gathers the fast deletes of one collect call by model, as
// Django's model_fast_deletes combines the foreign keys of a model into one
// statement.
type fastDeleteGroup struct {
	order []*Model
	conds map[*Model][]fastCond
}

// add records the rows of m that match cond.
func (g *fastDeleteGroup) add(m *Model, cond fastCond) {
	if g.conds == nil {
		g.conds = make(map[*Model][]fastCond)
	}
	if _, ok := g.conds[m]; !ok {
		g.order = append(g.order, m)
	}
	g.conds[m] = append(g.conds[m], cond)
}

// restrictedEntry records referencing rows discovered along an ON DELETE
// RESTRICT relation, checked once full cascade collection finishes.
type restrictedEntry struct {
	key   string
	child *Model
	pks   []any
}

// deleteCollector mirrors Django's Collector: it walks incoming foreign keys
// to enforce PROTECT and RESTRICT, collect CASCADE dependents, schedule
// SET_NULL, SET_DEFAULT and SET updates, and delete rows in dependency order
// (children before
// parents) while firing PreDelete and PostDelete signals.
type deleteCollector struct {
	db             *DB
	collected      map[*Model][]any
	collectedSet   map[*Model]map[any]bool
	collectedOrder []*Model
	// deps[parent][child] = true means child must be deleted before parent.
	deps         map[*Model]map[*Model]bool
	fieldUpdates []fieldUpdate
	restricted   []restrictedEntry
	fastDeletes  []fastDelete
	// origin is what DeleteOrigin returns in the delete handlers.
	origin any
}

// newDeleteCollector returns an empty collector for db.
func newDeleteCollector(db *DB) *deleteCollector {
	return &deleteCollector{
		db:           db,
		collected:    make(map[*Model][]any),
		collectedSet: make(map[*Model]map[any]bool),
		deps:         make(map[*Model]map[*Model]bool),
	}
}

// deleteConfig holds the options of Delete.
type deleteConfig struct {
	keepParents bool
	counts      *map[string]int64
	origin      any
}

// DeleteOption is an optional argument of Delete.
type DeleteOption func(*deleteConfig)

// KeepParents makes Delete keep the rows of the parent models of the deleted
// rows under multi-table inheritance, and the rows related to them, like
// Django's Model.delete(keep_parents=True).
func KeepParents() DeleteOption {
	return func(c *deleteConfig) { c.keepParents = true }
}

// CountDeleted makes a successful Delete set *counts to the number of
// deleted rows of each model, keyed by the label of the model, such as
// "app.Model", like the dictionary that Django's QuerySet.delete returns. A
// model without deleted rows has no entry:
//
//	var counts map[string]int64
//	n, err := orm.Query[Author](db).Delete(ctx, orm.CountDeleted(&counts))
func CountDeleted(counts *map[string]int64) DeleteOption {
	return func(c *deleteConfig) { c.counts = counts }
}

// WithOrigin makes obj the origin of the deletion, which DeleteOrigin returns
// in the PreDelete and PostDelete handlers. Delete one object with the object
// as the origin, as Django's Model.delete does:
//
//	orm.Query[Person](db).Filter("pk", p.ID).Delete(ctx, orm.WithOrigin(p))
func WithOrigin(obj any) DeleteOption {
	return func(c *deleteConfig) { c.origin = obj }
}

// deleteOriginKey is the context key of the origin of a deletion.
type deleteOriginKey struct{}

// DeleteOrigin returns the origin of the deletion in a PreDelete or
// PostDelete handler, the origin argument of Django's pre_delete and
// post_delete signals: the object of WithOrigin, or else the *QuerySet whose
// Delete ran. Outside a deletion it returns nil.
func DeleteOrigin(ctx context.Context) any {
	return ctx.Value(deleteOriginKey{})
}

// deleteWithCollector runs qs.Delete using the collector when incoming
// relations or delete signals require it, and falls back to a single DELETE
// statement on the fast path.
func (qs *QuerySet[T]) deleteWithCollector(ctx context.Context, cfg deleteConfig) (int64, error) {
	if qs.q.err != nil {
		return 0, qs.q.err
	}
	if qs.q.sliced() {
		return 0, errDeleteSliced
	}
	db, m := qs.q.db, qs.q.model
	counts := make(map[string]int64)
	if canFastDelete(db.registry, m, nil) {
		n, err := qs.deleteRows(ctx)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			counts[m.Label()] = n
		}
		if cfg.counts != nil {
			*cfg.counts = counts
		}
		return n, nil
	}

	var total int64
	run := func(txCtx context.Context) error {
		pks, err := qs.q.selectPKs(txCtx)
		if err != nil {
			return err
		}
		if len(pks) == 0 {
			return nil
		}
		col := newDeleteCollector(db)
		col.origin = cfg.origin
		if err := col.collect(txCtx, m, pks, collectMode{failOnRestricted: true, keepParents: cfg.keepParents}); err != nil {
			return err
		}
		n, err := col.execute(txCtx, counts)
		if err != nil {
			// Django collects outside the atomic block of the deletion, so
			// only a failed deletion marks the transaction for rollback.
			db.markForRollbackOnError(txCtx, err)
			return err
		}
		total = n
		return nil
	}

	// Mirror Django's transaction.atomic(savepoint=False): start a transaction
	// when outside one, otherwise reuse the active transaction without adding
	// savepoint queries.
	var err error
	if db.txState(ctx) != nil {
		err = run(ctx)
	} else {
		err = db.Atomic(ctx, run)
	}
	if err != nil {
		return 0, err
	}
	if cfg.counts != nil {
		*cfg.counts = counts
	}
	return total, nil
}

// selectPKs fetches the primary keys of every row matching q.
func (q *query) selectPKs(ctx context.Context) ([]any, error) {
	c, err := q.at(ctx).compile()
	if err != nil {
		return nil, err
	}
	if c.empty {
		return nil, nil
	}
	pk := q.model.PrimaryKey()
	if pk == nil {
		return nil, fmt.Errorf("orm: model %s has no primary key", q.model.Name())
	}
	stmt, err := c.build([]selectItem{{node: c.baseColumn(pk)}}, false)
	if err != nil {
		return nil, err
	}
	w := newSQLWriter(c.d)
	stmt.render(w)
	rows, err := q.db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return nil, fmt.Errorf("orm: delete %s: %w", q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	var pks []any
	for rows.Next() {
		var raw any
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("orm: delete %s: %w", q.model.Name(), err)
		}
		pks = append(pks, normalizePK(pk, raw))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orm: delete %s: %w", q.model.Name(), err)
	}
	return pks, nil
}

// normalizePK converts a scanned primary key value into a comparable Go key so
// PKs read from different queries match reliably in maps.
func normalizePK(pk *Field, v any) any {
	switch pk.Kind {
	case KindAuto, KindInt:
		if n, err := toInt64(v); err == nil {
			return n
		}
	case KindChar, KindText, KindFilePath:
		if b, ok := v.([]byte); ok {
			return string(b)
		}
	}
	return v
}

// addDep records that child must be deleted before parent.
func (c *deleteCollector) addDep(parent, child *Model) {
	if parent == child {
		return
	}
	if c.deps[parent] == nil {
		c.deps[parent] = make(map[*Model]bool)
	}
	c.deps[parent][child] = true
}

// collectMode holds the options of one collect call, the arguments of
// Django's Collector.collect.
type collectMode struct {
	// failOnRestricted reports the rows that RESTRICT keeps at the end of
	// the call.
	failOnRestricted bool
	// parentOnly collects the rows and the rows of their parent models but
	// not the rows related to them, Django's collect_related=False.
	parentOnly bool
	// keepParents keeps the rows of the parent models under multi-table
	// inheritance and the rows related to them.
	keepParents bool
}

// relTarget is a model whose incoming relations collect follows, with the
// primary keys of its deleted rows.
type relTarget struct {
	model *Model
	pks   []any
}

// parentRows returns the rows of the parent model of t.model under
// multi-table inheritance that link leads to, the rows that the rows of t
// extend: the values of link, a parent link of t.model, read from its table
// unless the link is its primary key.
func (c *deleteCollector) parentRows(ctx context.Context, t relTarget, link *Field) (relTarget, error) {
	m := t.model.ConcreteModel()
	out := relTarget{model: link.Rel.Target, pks: make([]any, 0, len(t.pks))}
	if link == m.pk {
		for _, pk := range t.pks {
			out.pks = append(out.pks, normalizePK(out.model.pk, pk))
		}
		return out, nil
	}
	rows, err := c.fetchColumnsByColumn(ctx, m, []string{link.Column}, m.pk.Column, t.pks)
	if err != nil {
		return relTarget{}, err
	}
	for _, row := range rows {
		out.pks = append(out.pks, normalizePK(out.model.pk, row[0]))
	}
	return out, nil
}

// relTargets returns the models whose incoming relations the deletion of the
// rows pks of model follows: model itself and, under multi-table
// inheritance, its ancestors with the primary keys of the rows that the rows
// extend, as Django's Collector.collect follows the relations of
// get_fields() with those of the parents. The parents of model come first,
// in their order, and a common ancestor of two parents once. With
// parentOnly it returns model and its parents only, with keepParents model
// only.
func (c *deleteCollector) relTargets(ctx context.Context, model *Model, pks []any, mode collectMode) ([]relTarget, error) {
	targets := []relTarget{{model: model, pks: pks}}
	if mode.keepParents {
		return targets, nil
	}
	for i := 0; i < len(targets); i++ {
		for _, p := range targets[i].model.ConcreteModel().mtiParents {
			parentModel := p.link.Rel.Target
			if p.unbound || slices.ContainsFunc(targets, func(t relTarget) bool { return t.model == parentModel }) {
				continue
			}
			parent, err := c.parentRows(ctx, targets[i], p.link)
			if err != nil {
				return nil, err
			}
			targets = append(targets, parent)
		}
		if mode.parentOnly {
			break
		}
	}
	return targets, nil
}

// isParentOf reports whether parent is a parent of model under multi-table
// inheritance, one that model has a parent link to.
func isParentOf(parent, model *Model) bool {
	return slices.ContainsFunc(model.ConcreteModel().mtiParents, func(p mtiParent) bool {
		return !p.unbound && p.link.Rel.Target == parent
	})
}

// collect adds pks of model to the deletion set and recursively inspects
// incoming foreign keys. Under multi-table inheritance it collects the rows
// of the parent models as well, and follows the incoming foreign keys of
// the ancestors for the rows of model, but not their parent links.
func (c *deleteCollector) collect(ctx context.Context, model *Model, pks []any, mode collectMode) error {
	set := c.collectedSet[model]
	if set == nil {
		set = make(map[any]bool, len(pks))
		c.collectedSet[model] = set
		c.collectedOrder = append(c.collectedOrder, model)
	}
	newPKs := make([]any, 0, len(pks))
	for _, pk := range pks {
		if !set[pk] {
			set[pk] = true
			c.collected[model] = append(c.collected[model], pk)
			newPKs = append(newPKs, pk)
		}
	}
	if len(newPKs) == 0 {
		return nil
	}

	targets, err := c.relTargets(ctx, model, newPKs, mode)
	if err != nil {
		return err
	}
	for _, parent := range targets[1:] {
		if !isParentOf(parent.model, model) {
			continue
		}
		// The rows of model are deleted before the rows of the parent,
		// Django's reverse_dependency.
		c.addDep(parent.model, model)
		if err := c.collect(ctx, parent.model, parent.pks, collectMode{parentOnly: true}); err != nil {
			return err
		}
	}
	if mode.parentOnly {
		return nil
	}

	var protectedKeys []string
	protectedByKey := make(map[string][]any)
	addProtected := func(key string, objs []any) {
		if _, seen := protectedByKey[key]; !seen {
			protectedKeys = append(protectedKeys, key)
		}
		protectedByKey[key] = append(protectedByKey[key], objs...)
	}

	var fast fastDeleteGroup
	for i, tg := range targets {
		if err := c.collectIncoming(ctx, tg, i > 0, addProtected, &fast); err != nil {
			return err
		}
	}

	if len(protectedKeys) > 0 {
		var objs []any
		for _, k := range protectedKeys {
			objs = append(objs, protectedByKey[k]...)
		}
		return &ProtectedError{
			Message: fmt.Sprintf(
				"Cannot delete some instances of model '%s' because they are referenced through protected foreign keys: %s.",
				model.Name(), strings.Join(protectedKeys, ", "),
			),
			ProtectedObjects: objs,
		}
	}
	for _, fm := range fast.order {
		c.fastDeletes = append(c.fastDeletes, fastDelete{model: fm, conds: fast.conds[fm]})
	}

	// The rows of a generic relation are deleted with the rows they belong
	// to, like Django's bulk_related_objects. They have no foreign key to the
	// model, so the order of the deletes does not matter.
	for _, gr := range model.genericRels {
		childPKs, err := newQuery(c.db, gr.Related).genericFilter(gr, newPKs).pks(ctx)
		if err != nil {
			return err
		}
		if len(childPKs) == 0 {
			continue
		}
		if err := c.collect(ctx, gr.Related, childPKs, collectMode{}); err != nil {
			return err
		}
	}

	if mode.failOnRestricted && len(c.restricted) > 0 {
		if err := c.collectRestrictedFastDeletes(ctx); err != nil {
			return err
		}
		var restrictedKeys []string
		restrictedByKey := make(map[string][]any)
		for _, entry := range c.restricted {
			deleted := c.collectedSet[entry.child]
			var remaining []any
			for _, pk := range entry.pks {
				if !deleted[pk] {
					remaining = append(remaining, pk)
				}
			}
			if len(remaining) == 0 {
				continue
			}
			objs, err := c.fetchObjectsByColumn(ctx, entry.child, entry.child.PrimaryKey().Column, remaining)
			if err != nil {
				return err
			}
			if _, seen := restrictedByKey[entry.key]; !seen {
				restrictedKeys = append(restrictedKeys, entry.key)
			}
			restrictedByKey[entry.key] = append(restrictedByKey[entry.key], objs...)
		}
		if len(restrictedKeys) > 0 {
			var objs []any
			for _, k := range restrictedKeys {
				objs = append(objs, restrictedByKey[k]...)
			}
			return &RestrictedError{
				Message: fmt.Sprintf(
					"Cannot delete some instances of model '%s' because they are referenced through restricted foreign keys: %s.",
					model.Name(), strings.Join(restrictedKeys, ", "),
				),
				RestrictedObjects: objs,
			}
		}
	}

	return nil
}

// collectRestrictedFastDeletes collects the rows of the fast deletes of the
// models with restricted rows, so that the check of the restricted rows
// sees the rows that the deletion removes anyway, as Django's
// clear_restricted_objects_from_queryset checks them against the fast
// deletes.
func (c *deleteCollector) collectRestrictedFastDeletes(ctx context.Context) error {
	restricted := make(map[*Model]bool, len(c.restricted))
	for _, entry := range c.restricted {
		restricted[entry.child] = true
	}
	var keep, moved []fastDelete
	for _, fd := range c.fastDeletes {
		if restricted[fd.model] {
			moved = append(moved, fd)
		} else {
			keep = append(keep, fd)
		}
	}
	c.fastDeletes = keep
	for _, fd := range moved {
		for _, cond := range fd.conds {
			pks, err := c.fetchPKsByColumn(ctx, fd.model, cond.column, cond.vals)
			if err != nil {
				return err
			}
			if len(pks) == 0 {
				continue
			}
			c.addDep(cond.source, fd.model)
			if err := c.collect(ctx, fd.model, pks, collectMode{}); err != nil {
				return err
			}
		}
	}
	return nil
}

// collectIncoming follows the incoming foreign keys of tg.model for its rows
// tg.pks: it collects the rows that CASCADE reaches, or adds them to fast
// when they can be deleted without loading them, schedules the SET_NULL
// updates, records the rows that RESTRICT keeps and passes the rows that
// PROTECT keeps to addProtected. For an ancestor it leaves out the parent
// links, as Django's Options.get_fields leaves out the parent links of the
// parents.
func (c *deleteCollector) collectIncoming(ctx context.Context, tg relTarget, ancestor bool, addProtected func(key string, objs []any), fast *fastDeleteGroup) error {
	keyValues := make(map[*Field][]any)
	for _, inc := range incomingFKs(c.db.registry, tg.model) {
		if ancestor && inc.field.Rel.ParentLink {
			continue
		}
		if inc.field.Rel.OnDelete == OnDeleteDoNothing {
			continue
		}
		key := fmt.Sprintf("'%s.%s'", inc.model.Name(), inc.field.Attr)
		// vals are the values of the column of the rows tg.pks: their
		// primary keys, or the values of the to_field= field.
		vals := tg.pks
		if tk := inc.field.Rel.targetKey; tk != nil {
			var ok bool
			if vals, ok = keyValues[tk]; !ok {
				var err error
				if vals, err = c.targetKeyValues(ctx, tg, tk); err != nil {
					return err
				}
				keyValues[tk] = vals
			}
			if len(vals) == 0 {
				continue
			}
		}
		switch inc.field.Rel.OnDelete {
		case OnDeleteProtect:
			objs, err := c.fetchObjectsByColumn(ctx, inc.model, inc.field.Column, vals)
			if err != nil {
				return err
			}
			if len(objs) > 0 {
				addProtected(key, objs)
			}
		case OnDeleteRestrict:
			childPKs, err := c.fetchPKsByColumn(ctx, inc.model, inc.field.Column, vals)
			if err != nil {
				return err
			}
			if len(childPKs) > 0 {
				c.addDep(tg.model, inc.model)
				c.restricted = append(c.restricted, restrictedEntry{
					key:   key,
					child: inc.model,
					pks:   childPKs,
				})
			}
		case OnDeleteSetNull:
			c.fieldUpdates = append(c.fieldUpdates, fieldUpdate{
				model: inc.model, field: inc.field, byColumn: true, pks: vals,
			})
		case OnDeleteSet, OnDeleteSetDefault:
			if err := c.collectSet(ctx, inc, vals); err != nil {
				return err
			}
		case OnDeleteCascade:
			if canFastDelete(c.db.registry, inc.model, inc.field) {
				fast.add(inc.model, fastCond{source: tg.model, column: inc.field.Column, vals: vals})
				continue
			}
			childPKs, err := c.fetchPKsByColumn(ctx, inc.model, inc.field.Column, vals)
			if err != nil {
				return err
			}
			if len(childPKs) == 0 {
				continue
			}
			c.addDep(tg.model, inc.model)
			if err := c.collect(ctx, inc.model, childPKs, collectMode{}); err != nil {
				var pe *ProtectedError
				if errors.As(err, &pe) {
					addProtected(key, pe.ProtectedObjects)
					continue
				}
				return err
			}
		}
	}
	return nil
}

// targetKeyValues returns the values of the field key, the to_field= field
// of a foreign key to tg.model, of the rows tg.pks that are not NULL, as
// the column of the foreign key holds them.
func (c *deleteCollector) targetKeyValues(ctx context.Context, tg relTarget, key *Field) ([]any, error) {
	rows, err := c.fetchColumnsByColumn(ctx, tg.model, []string{key.Column}, tg.model.PrimaryKey().Column, tg.pks)
	if err != nil {
		return nil, err
	}
	root := targetRootKey(key)
	vals := make([]any, 0, len(rows))
	for _, row := range rows {
		v, err := scanKeyForField(root, row[0])
		if err != nil {
			return nil, fmt.Errorf("orm: delete collect %s: %w", tg.model.Name(), err)
		}
		if v != nil {
			vals = append(vals, v)
		}
	}
	return vals, nil
}

// collectSet schedules the update of the foreign key inc.field of the rows
// of inc.model that refer to the rows pks, for on_delete=set and
// on_delete=set_default. A constant of on_delete=set(<value>) updates them
// without a query first, as Django's SET(value) with lazy_sub_objs. Any
// other value is computed only when rows refer to pks, as Django fetches
// the sub objects and calls the on_delete handler only for some.
func (c *deleteCollector) collectSet(ctx context.Context, inc incomingFK, pks []any) error {
	rel := inc.field.Rel
	if rel.OnDelete == OnDeleteSet && rel.hasSetValue {
		c.fieldUpdates = append(c.fieldUpdates, fieldUpdate{
			model: inc.model, field: inc.field, value: rel.setValue, byColumn: true, pks: pks,
		})
		return nil
	}
	childPKs, err := c.fetchPKsByColumn(ctx, inc.model, inc.field.Column, pks)
	if err != nil || len(childPKs) == 0 {
		return err
	}
	var value any
	if rel.OnDelete == OnDeleteSet {
		v, err := rel.setFunc(ctx)
		if err != nil {
			return fmt.Errorf("orm: delete: on_delete=set of %s.%s: %w", inc.model.Name(), inc.field.Name, err)
		}
		value = relationKey(rel, v)
	} else if value, err = inc.field.DefaultValue(ctx); err != nil {
		return fmt.Errorf("orm: delete: on_delete=set_default of %s.%s: %w", inc.model.Name(), inc.field.Name, err)
	}
	c.fieldUpdates = append(c.fieldUpdates, fieldUpdate{
		model: inc.model, field: inc.field, value: value, pks: childPKs,
	})
	return nil
}

// sortModels orders the collected models so that the rows of each model are
// deleted after the rows that depend on them, as Django's Collector.sort
// does: each pass takes, in collection order, the models whose dependencies
// are taken. When a cycle stops the passes, the other models follow in
// collection order.
func (c *deleteCollector) sortModels() []*Model {
	sorted := make([]*Model, 0, len(c.collectedOrder))
	done := make(map[*Model]bool, len(c.collectedOrder))
	ready := func(m *Model) bool {
		for dep := range c.deps[m] {
			if !done[dep] && c.collectedSet[dep] != nil {
				return false
			}
		}
		return true
	}
	for len(sorted) < len(c.collectedOrder) {
		found := false
		for _, m := range c.collectedOrder {
			if !done[m] && ready(m) {
				sorted = append(sorted, m)
				done[m] = true
				found = true
			}
		}
		if !found {
			break
		}
	}
	for _, m := range c.collectedOrder {
		if !done[m] {
			sorted = append(sorted, m)
		}
	}
	return sorted
}

// comparePKs orders primary keys as Django sorts the collected rows of a
// model: numbers by value, text by code points, other values by their text.
func comparePKs(a, b any) int {
	switch x := a.(type) {
	case int64:
		if y, ok := b.(int64); ok {
			return cmp.Compare(x, y)
		}
	case string:
		if y, ok := b.(string); ok {
			return strings.Compare(x, y)
		}
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

// execute fires PreDelete signals, runs the fast deletes, applies SET_NULL
// updates, deletes each collected model in dependency order, and fires
// PostDelete signals, in the order of Django's Collector.delete. It adds the
// number of deleted rows of each model to counts and returns their sum.
func (c *deleteCollector) execute(ctx context.Context, counts map[string]int64) (int64, error) {
	sorted := c.sortModels()

	// Load full model instances for models that have PreDelete or PostDelete
	// handlers before any row is modified or removed. Django sends
	// pre_delete for them in the order of their primary keys and
	// post_delete in the reverse order.
	loaded := make(map[*Model][]reflect.Value)
	for _, m := range sorted {
		if !hasModelDeleteHandlers(m) {
			continue
		}
		vals, err := c.fetchReflectByPK(ctx, m, c.collected[m])
		if err != nil {
			return 0, err
		}
		pk := m.PrimaryKey()
		slices.SortFunc(vals, func(a, b reflect.Value) int {
			return comparePKs(normalizePK(pk, a.FieldByIndex(pk.Index).Interface()),
				normalizePK(pk, b.FieldByIndex(pk.Index).Interface()))
		})
		loaded[m] = vals
	}

	sigCtx := context.WithValue(withUsing(ctx, c.db), deleteOriginKey{}, c.origin)
	for _, m := range sorted {
		if !signals.has(m.goType, preDelete) {
			continue
		}
		if err := fireModelSignal(sigCtx, m.goType, preDelete, loaded[m]); err != nil {
			return 0, err
		}
	}

	var total int64
	for _, fd := range c.fastDeletes {
		n, err := c.execFastDelete(ctx, fd)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			total += n
			counts[fd.model.Label()] += n
		}
	}

	for _, upd := range c.fieldUpdates {
		if err := c.execFieldUpdate(ctx, upd); err != nil {
			return 0, err
		}
	}

	for _, m := range sorted {
		pks := c.collected[m]
		if len(pks) == 0 {
			continue
		}
		// Null out nullable self-referential RESTRICT FKs on rows being deleted
		// so row-by-row FK checks on SQLite do not reject deleting a parent row
		// before its child in the same table.
		for _, f := range m.ownPart().fields {
			if f.Rel != nil && f.Rel.Target == m && f.Null && f.Rel.OnDelete == OnDeleteRestrict {
				if err := c.execSetNullByPK(ctx, m, f.Column, pks); err != nil {
					return 0, err
				}
			}
		}
		n, err := c.execDeleteByPK(ctx, m, pks)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			total += n
			counts[m.Label()] += n
		}
		if signals.has(m.goType, postDelete) {
			slices.Reverse(loaded[m])
			if err := fireModelSignal(sigCtx, m.goType, postDelete, loaded[m]); err != nil {
				return 0, err
			}
		}
	}

	return total, nil
}

// fireModelSignal invokes all signal handlers registered for t and kind on
// each addressable struct value in vals.
func fireModelSignal(ctx context.Context, t reflect.Type, kind signalKind, vals []reflect.Value) error {
	entries := signals.snapshot(t, kind)
	if len(entries) == 0 {
		return nil
	}
	for i := range vals {
		ptr := vals[i].Addr().Interface()
		for _, e := range entries {
			if err := e.fn(ctx, ptr); err != nil {
				return err
			}
		}
	}
	return nil
}

// batchSize returns the maximum number of IN parameters per statement for db.
func (c *deleteCollector) batchSize() int {
	if limit := dialectFeatures(c.db.dialect).MaxQueryParams; limit > 0 {
		return limit
	}
	return 1000
}

// nestDeleted returns the DeleteNode of key with its children from edges,
// Django's NestedObjects._nested(): a key already in seen yields nothing, so
// each row appears once. A row that was not loaded, the row of an
// auto-created through model, yields nothing either.
func nestDeleted(key deleteKey, edges map[deleteKey][]deleteKey, loaded map[deleteKey]any, seen map[deleteKey]bool) []DeleteNode {
	if seen[key] {
		return nil
	}
	seen[key] = true
	obj, ok := loaded[key]
	if !ok {
		return nil
	}
	var children []DeleteNode
	for _, child := range edges[key] {
		children = append(children, nestDeleted(child, edges, loaded, seen)...)
	}
	return []DeleteNode{{Model: key.model, Object: obj, Children: children}}
}

// fetchPKsByColumn returns the primary keys of the rows of m where col IN values.
func (c *deleteCollector) fetchPKsByColumn(ctx context.Context, m *Model, col string, values []any) ([]any, error) {
	pk := m.PrimaryKey()
	if pk == nil {
		return nil, fmt.Errorf("orm: model %s has no primary key", m.Name())
	}
	rows, err := c.fetchColumnsByColumn(ctx, m, []string{pk.Column}, col, values)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(rows))
	for i, row := range rows {
		out[i] = normalizePK(pk, row[0])
	}
	return out, nil
}

// fetchColumnsByColumn returns the raw values of the columns cols of the rows
// of m where col IN values, one slice per row. It queries in batches of the
// dialect's parameter limit.
func (c *deleteCollector) fetchColumnsByColumn(ctx context.Context, m *Model, cols []string, col string, values []any) ([][]any, error) {
	d := c.db.dialect
	bs := c.batchSize()
	var out [][]any
	for start := 0; start < len(values); start += bs {
		chunk := values[start:min(start+bs, len(values))]
		w := newSQLWriter(d)
		w.write("SELECT ")
		for i, sc := range cols {
			if i > 0 {
				w.write(", ")
			}
			w.ident(sc)
		}
		w.write(" FROM ")
		w.ident(m.Table())
		w.write(" WHERE ")
		w.ident(col)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		rows, err := c.db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
		if err != nil {
			return nil, fmt.Errorf("orm: delete collect %s: %w", m.Name(), err)
		}
		for rows.Next() {
			raw := make([]any, len(cols))
			dest := make([]any, len(cols))
			for i := range raw {
				dest[i] = &raw[i]
			}
			if err := rows.Scan(dest...); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("orm: delete collect %s: %w", m.Name(), err)
			}
			out = append(out, raw)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("orm: delete collect %s: %w", m.Name(), err)
		}
		_ = rows.Close()
	}
	return out, nil
}

// fetchReflectByColumn loads addressable struct values of m where col IN values.
func (c *deleteCollector) fetchReflectByColumn(ctx context.Context, m *Model, col string, values []any) ([]reflect.Value, error) {
	if len(m.tableParts()) > 1 {
		return c.fetchReflectJoined(ctx, m, col, values)
	}
	d := c.db.dialect
	bs := c.batchSize()
	plan := &rowPlan{alias: c.db.Alias(), model: m, ncols: len(m.fields)}
	var out []reflect.Value
	for start := 0; start < len(values); start += bs {
		chunk := values[start:min(start+bs, len(values))]
		w := newSQLWriter(d)
		w.write("SELECT ")
		for i, f := range m.fields {
			if i > 0 {
				w.write(", ")
			}
			w.ident(f.Column)
		}
		w.write(" FROM ")
		w.ident(m.Table())
		w.write(" WHERE ")
		w.ident(col)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		rows, err := c.db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
		if err != nil {
			return nil, fmt.Errorf("orm: delete load %s: %w", m.Name(), err)
		}
		for rows.Next() {
			elem, _, err := plan.scan(rows)
			if err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("orm: delete load %s: %w", m.Name(), err)
			}
			out = append(out, elem)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("orm: delete load %s: %w", m.Name(), err)
		}
		_ = rows.Close()
	}
	return out, nil
}

// fetchReflectJoined loads the struct values of m, a model with parents under
// multi-table inheritance, where col, a column of its own table, IN values.
// A query of m joins the tables of the ancestors, which hold the fields that
// m inherits.
func (c *deleteCollector) fetchReflectJoined(ctx context.Context, m *Model, col string, values []any) ([]reflect.Value, error) {
	key := "pk"
	if pk := m.PrimaryKey(); pk == nil || pk.Column != col {
		i := slices.IndexFunc(m.ownPart().fields, func(f *Field) bool { return f.Column == col })
		if i < 0 {
			return nil, fmt.Errorf("orm: delete load %s: no column %s", m.Name(), col)
		}
		key = m.ownPart().fields[i].Attr
	}
	bs := c.batchSize()
	var out []reflect.Value
	for start := 0; start < len(values); start += bs {
		chunk := values[start:min(start+bs, len(values))]
		q := newQuery(c.db, m).filter([]any{key + "__in", chunk}, false)
		err := q.fetch(ctx, func(row reflect.Value, _ *rowPlan, _ []any) {
			out = append(out, row)
		})
		if err != nil {
			return nil, fmt.Errorf("orm: delete load %s: %w", m.Name(), err)
		}
	}
	return out, nil
}

// fetchReflectByPK loads addressable struct values of m for the given PKs.
func (c *deleteCollector) fetchReflectByPK(ctx context.Context, m *Model, pks []any) ([]reflect.Value, error) {
	return c.fetchReflectByColumn(ctx, m, m.PrimaryKey().Column, pks)
}

// fetchObjectsByColumn loads struct values of m as []any where col IN values.
func (c *deleteCollector) fetchObjectsByColumn(ctx context.Context, m *Model, col string, values []any) ([]any, error) {
	vals, err := c.fetchReflectByColumn(ctx, m, col, values)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(vals))
	for i, v := range vals {
		out[i] = v.Interface()
	}
	return out, nil
}

// execFieldUpdate sets the column of upd.field to upd.value on upd.model for
// the rows that upd selects, in batches.
func (c *deleteCollector) execFieldUpdate(ctx context.Context, upd fieldUpdate) error {
	d := c.db.dialect
	value, err := bindField(d, upd.field, upd.value)
	if err != nil {
		return fmt.Errorf("orm: delete %s %s.%s: %w", upd.field.Rel.OnDelete, upd.model.Name(), upd.field.Column, err)
	}
	where := upd.model.PrimaryKey().Column
	if upd.byColumn {
		where = upd.field.Column
	}
	bs := c.batchSize()
	for start := 0; start < len(upd.pks); start += bs {
		chunk := upd.pks[start:min(start+bs, len(upd.pks))]
		w := newSQLWriter(d)
		w.write("UPDATE ")
		w.ident(upd.model.Table())
		w.write(" SET ")
		w.ident(upd.field.Column)
		w.write(" = ")
		if value == nil {
			w.write("NULL")
		} else {
			w.param(value)
		}
		w.write(" WHERE ")
		w.ident(where)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		if _, err := c.db.conn(ctx).ExecContext(ctx, w.String(), w.args...); err != nil {
			return fmt.Errorf("orm: delete %s %s.%s: %w", upd.field.Rel.OnDelete, upd.model.Name(), upd.field.Column, err)
		}
	}
	return nil
}

// execSetNullByPK sets col = NULL on m for rows with pk IN pks.
func (c *deleteCollector) execSetNullByPK(ctx context.Context, m *Model, col string, pks []any) error {
	d := c.db.dialect
	bs := c.batchSize()
	pkCol := m.PrimaryKey().Column
	for start := 0; start < len(pks); start += bs {
		chunk := pks[start:min(start+bs, len(pks))]
		w := newSQLWriter(d)
		w.write("UPDATE ")
		w.ident(m.Table())
		w.write(" SET ")
		w.ident(col)
		w.write(" = NULL WHERE ")
		w.ident(pkCol)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		if _, err := c.db.conn(ctx).ExecContext(ctx, w.String(), w.args...); err != nil {
			return fmt.Errorf("orm: delete clear %s.%s: %w", m.Name(), col, err)
		}
	}
	return nil
}

// execDeleteByPK deletes rows of m with pk IN pks in dialect-sized batches.
func (c *deleteCollector) execDeleteByPK(ctx context.Context, m *Model, pks []any) (int64, error) {
	d := c.db.dialect
	bs := c.batchSize()
	pkCol := m.PrimaryKey().Column
	var total int64
	for start := 0; start < len(pks); start += bs {
		chunk := pks[start:min(start+bs, len(pks))]
		w := newSQLWriter(d)
		w.write("DELETE FROM ")
		w.ident(m.Table())
		w.write(" WHERE ")
		w.ident(pkCol)
		w.write(" IN (")
		for i, v := range chunk {
			if i > 0 {
				w.write(", ")
			}
			w.param(v)
		}
		w.write(")")
		res, err := c.db.conn(ctx).ExecContext(ctx, w.String(), w.args...)
		if err != nil {
			return 0, fmt.Errorf("orm: delete %s: %w", m.Name(), err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("orm: delete %s: rows affected: %w", m.Name(), err)
		}
		total += n
	}
	return total, nil
}

// execFastDelete runs the DELETE statements of fd and returns the number of
// deleted rows. One statement combines the conditions of fd with OR, and
// each statement takes at most the parameter limit of the database, as
// Django's get_del_batches splits the rows by bulk_batch_size.
func (c *deleteCollector) execFastDelete(ctx context.Context, fd fastDelete) (int64, error) {
	bs := max(c.batchSize()/len(fd.conds), 1)
	var total int64
	for start := 0; ; start += bs {
		w := newSQLWriter(c.db.dialect)
		w.write("DELETE FROM ")
		w.ident(fd.model.Table())
		w.write(" WHERE ")
		n := 0
		for _, cond := range fd.conds {
			if start >= len(cond.vals) {
				continue
			}
			if n > 0 {
				w.write(" OR ")
			}
			n++
			w.ident(cond.column)
			w.write(" IN (")
			for i, v := range cond.vals[start:min(start+bs, len(cond.vals))] {
				if i > 0 {
					w.write(", ")
				}
				w.param(v)
			}
			w.write(")")
		}
		if n == 0 {
			return total, nil
		}
		res, err := c.db.conn(ctx).ExecContext(ctx, w.String(), w.args...)
		if err != nil {
			return 0, fmt.Errorf("orm: delete %s: %w", fd.model.Name(), err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("orm: delete %s: rows affected: %w", fd.model.Name(), err)
		}
		total += affected
	}
}

// DeleteModelGroup holds one model and the instances (as *T pointers) that
// would be deleted as part of a DeletePlan.
type DeleteModelGroup struct {
	Model   *Model
	Objects []any
}

// DeletePlan is the read-only preview of a cascading deletion produced by
// CollectDelete. Groups lists each affected model and its objects in
// collection order; Protected lists any referencing objects that block
// deletion via ON DELETE PROTECT or ON DELETE RESTRICT. Tree holds the same
// objects as Groups, nested under the objects whose deletion cascades to them.
type DeletePlan struct {
	Groups    []DeleteModelGroup
	Protected []DeleteModelGroup
	Tree      []DeleteNode
}

// DeleteNode is one object of a DeletePlan's Tree with the objects that its
// deletion cascades to, Django's NestedObjects.nested(). An object that more
// than one deleted object reaches is listed once, under the first of them.
type DeleteNode struct {
	// Model is the model of Object.
	Model *Model
	// Object is the instance as a *T pointer.
	Object any
	// Children lists the objects deleted because of Object.
	Children []DeleteNode
}

// deleteKey identifies one collected row of a DeletePlan by its model and
// the treeKey of its primary key.
type deleteKey struct {
	model *Model
	pk    any
}

// treeKey returns primary key v of the field pk in one comparable form,
// whether v comes from a database row or from a loaded struct.
func treeKey(pk *Field, v any) any {
	v = normalizePK(pk, v)
	switch x := v.(type) {
	case []byte:
		return string(x)
	case fmt.Stringer:
		return x.String()
	}
	return v
}

// CollectDelete inspects the database to compute which objects would be
// cascade-deleted and which objects would block deletion if rows of m with
// primary keys pks were deleted. It does not modify the database.
func CollectDelete(ctx context.Context, db *DB, m *Model, pks []any) (*DeletePlan, error) {
	plan := &DeletePlan{}
	if m == nil || m.PrimaryKey() == nil || len(pks) == 0 {
		return plan, nil
	}
	// Django's admin collects on the database for a write of the model.
	db, err := db.route(m, true, nil)
	if err != nil {
		return nil, err
	}
	pkField := m.PrimaryKey()
	normPKs := make([]any, 0, len(pks))
	for _, pk := range pks {
		normPKs = append(normPKs, normalizePK(pkField, pk))
	}

	col := newDeleteCollector(db)
	protectedOrder := make([]*Model, 0)
	protectedSet := make(map[*Model]map[any]bool)
	protectedPKs := make(map[*Model][]any)
	addProtected := func(pm *Model, ppks []any) {
		if len(ppks) == 0 {
			return
		}
		set := protectedSet[pm]
		if set == nil {
			set = make(map[any]bool, len(ppks))
			protectedSet[pm] = set
			protectedOrder = append(protectedOrder, pm)
		}
		for _, pk := range ppks {
			if !set[pk] {
				set[pk] = true
				protectedPKs[pm] = append(protectedPKs[pm], pk)
			}
		}
	}

	// edges maps each collected row to the rows that its deletion cascades to,
	// in collection order, as Django's NestedObjects.add_edge records them.
	edges := make(map[deleteKey][]deleteKey)

	// roots are the rows at the top of the Tree: the rows of m, then the
	// rows of the parent models of collected rows, as Django's
	// NestedObjects.collect adds them without a source.
	roots := make([]deleteKey, 0, len(normPKs))
	for _, pk := range normPKs {
		roots = append(roots, deleteKey{m, treeKey(pkField, pk)})
	}

	var walk func(model *Model, ids []any, mode collectMode) error
	walk = func(model *Model, ids []any, mode collectMode) error {
		set := col.collectedSet[model]
		if set == nil {
			set = make(map[any]bool, len(ids))
			col.collectedSet[model] = set
			col.collectedOrder = append(col.collectedOrder, model)
		}
		newPKs := make([]any, 0, len(ids))
		for _, pk := range ids {
			if !set[pk] {
				set[pk] = true
				col.collected[model] = append(col.collected[model], pk)
				newPKs = append(newPKs, pk)
			}
		}
		if len(newPKs) == 0 {
			return nil
		}
		targets, err := col.relTargets(ctx, model, newPKs, mode)
		if err != nil {
			return err
		}
		for _, parent := range targets[1:] {
			if !isParentOf(parent.model, model) {
				continue
			}
			for _, pk := range parent.pks {
				roots = append(roots, deleteKey{parent.model, treeKey(parent.model.pk, pk)})
			}
			if err := walk(parent.model, parent.pks, collectMode{parentOnly: true}); err != nil {
				return err
			}
		}
		if mode.parentOnly {
			return nil
		}
		for i, tg := range targets {
			for _, inc := range incomingFKs(db.registry, tg.model) {
				if i > 0 && inc.field.Rel.ParentLink {
					continue
				}
				switch inc.field.Rel.OnDelete {
				case OnDeleteDoNothing, OnDeleteSetNull, OnDeleteSetDefault, OnDeleteSet:
					continue
				case OnDeleteProtect:
					childPKs, err := col.fetchPKsByColumn(ctx, inc.model, inc.field.Column, tg.pks)
					if err != nil {
						return err
					}
					addProtected(inc.model, childPKs)
				case OnDeleteRestrict:
					childPKs, err := col.fetchPKsByColumn(ctx, inc.model, inc.field.Column, tg.pks)
					if err != nil {
						return err
					}
					if len(childPKs) > 0 {
						col.restricted = append(col.restricted, restrictedEntry{
							child: inc.model,
							pks:   childPKs,
						})
					}
				case OnDeleteCascade:
					childPK := inc.model.PrimaryKey()
					if childPK == nil {
						return fmt.Errorf("orm: model %s has no primary key", inc.model.Name())
					}
					rows, err := col.fetchColumnsByColumn(ctx, inc.model,
						[]string{childPK.Column, inc.field.Column}, inc.field.Column, tg.pks)
					if err != nil {
						return err
					}
					if len(rows) == 0 {
						continue
					}
					childPKs := make([]any, len(rows))
					for i, row := range rows {
						childPKs[i] = normalizePK(childPK, row[0])
						parent := deleteKey{tg.model, treeKey(tg.model.PrimaryKey(), row[1])}
						edges[parent] = append(edges[parent], deleteKey{inc.model, treeKey(childPK, row[0])})
					}
					if err := walk(inc.model, childPKs, collectMode{}); err != nil {
						return err
					}
				}
			}
		}
		// The rows of a generic relation are deleted with the rows they
		// belong to. Django's NestedObjects collects them without a source,
		// so they are roots of the tree.
		for _, gr := range model.genericRels {
			raw, err := newQuery(db, gr.Related).genericFilter(gr, newPKs).pks(ctx)
			if err != nil {
				return err
			}
			if len(raw) == 0 {
				continue
			}
			relPK := gr.Related.PrimaryKey()
			childPKs := make([]any, len(raw))
			for i, pk := range raw {
				childPKs[i] = normalizePK(relPK, pk)
				roots = append(roots, deleteKey{gr.Related, treeKey(relPK, pk)})
			}
			if err := walk(gr.Related, childPKs, collectMode{}); err != nil {
				return err
			}
		}
		return nil
	}

	if err := walk(m, normPKs, collectMode{}); err != nil {
		return nil, err
	}

	for _, entry := range col.restricted {
		deleted := col.collectedSet[entry.child]
		var remaining []any
		for _, pk := range entry.pks {
			if !deleted[pk] {
				remaining = append(remaining, pk)
			}
		}
		addProtected(entry.child, remaining)
	}

	loaded := make(map[deleteKey]any)
	for _, gm := range col.collectedOrder {
		if gm.AutoCreated() || gm.goType == nil {
			continue
		}
		vals, err := col.fetchReflectByPK(ctx, gm, col.collected[gm])
		if err != nil {
			return nil, err
		}
		if len(vals) == 0 {
			continue
		}
		gpk := gm.PrimaryKey()
		objs := make([]any, len(vals))
		for i := range vals {
			objs[i] = vals[i].Addr().Interface()
			loaded[deleteKey{gm, treeKey(gpk, vals[i].FieldByIndex(gpk.Index).Interface())}] = objs[i]
		}
		plan.Groups = append(plan.Groups, DeleteModelGroup{
			Model:   gm,
			Objects: objs,
		})
	}
	seen := make(map[deleteKey]bool)
	for _, root := range roots {
		plan.Tree = append(plan.Tree, nestDeleted(root, edges, loaded, seen)...)
	}

	for _, pm := range protectedOrder {
		if pm.AutoCreated() || pm.goType == nil {
			continue
		}
		vals, err := col.fetchReflectByPK(ctx, pm, protectedPKs[pm])
		if err != nil {
			return nil, err
		}
		if len(vals) == 0 {
			continue
		}
		objs := make([]any, len(vals))
		for i := range vals {
			objs[i] = vals[i].Addr().Interface()
		}
		plan.Protected = append(plan.Protected, DeleteModelGroup{
			Model:   pm,
			Objects: objs,
		})
	}

	return plan, nil
}
