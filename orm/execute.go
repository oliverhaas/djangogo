package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// CreateTable creates the table for m using the dialect's DDL, along with its
// comments (Meta.TableComment and the db_comment of its fields) on a dialect
// with Features.Comments, its field indexes, Meta.Indexes,
// Meta.UniqueTogether, Meta.Constraints, and any auto-created M2M join tables
// declared on m. The tables that m references
// must exist on PostgreSQL; CreateTables creates several tables in an order
// that works.
func (db *DB) CreateTable(ctx context.Context, m *Model) error {
	return db.createTable(ctx, m, nil, nil)
}

// CreateTables creates the tables of models as CreateTable does, a table
// after the tables it references. On a ForeignKeyDialect, a table that refers
// to a table created later, as in a cycle of foreign keys, is created without
// its foreign keys, which are added once every table exists, as Django's
// schema editor does with its deferred SQL. Tables that exist already are an
// error. A model that Registry.Swap swapped out gets no table, and neither
// does an unmanaged model (Meta.Unmanaged) or one that the database does not
// fit (Meta.RequiredDBVendor and Meta.RequiredDBFeatures), as Django's
// migrate creates none.
// A model outside models that one of them refers to has its table already.
func (db *DB) CreateTables(ctx context.Context, models ...*Model) error {
	order := creationOrder(models)
	pending := make(map[*Model]bool, len(order))
	for _, m := range order {
		pending[m] = true
	}
	var later []deferredFK
	for _, m := range order {
		if m.swapped != "" || m.unmanaged || !SupportsModel(db.dialect, m.requiredDBVendor, m.requiredDBFeatures) {
			continue
		}
		if err := db.createTable(ctx, m, pending, &later); err != nil {
			return err
		}
	}
	// later holds fields only on a ForeignKeyDialect.
	fk, _ := db.dialect.(ForeignKeyDialect)
	for _, l := range later {
		if _, err := db.conn(ctx).ExecContext(ctx, fk.AddForeignKeySQL(l.model, l.field)); err != nil {
			return fmt.Errorf("orm: add foreign key %s.%s: %w", l.model.Table(), l.field.Column, err)
		}
	}
	return nil
}

// deferredFK is a foreign key field together with its model.
type deferredFK struct {
	model *Model
	field *Field
}

// createTable creates the table of m. With pending, which holds the models
// whose tables CreateTables has yet to create, a ForeignKeyDialect creates
// the table without its foreign keys when one refers to one of them, and the
// foreign keys go to later.
func (db *DB) createTable(ctx context.Context, m *Model, pending map[*Model]bool, later *[]deferredFK) error {
	for _, f := range m.LocalFields() {
		// ColumnType leaves out a database default or a generated clause
		// without SQL; report it.
		if _, err := DBDefaultSQL(db.dialect, f); err != nil {
			return fmt.Errorf("orm: create table %s: %w", m.Table(), err)
		}
		if _, err := GeneratedSQL(db.dialect, f); err != nil {
			return fmt.Errorf("orm: create table %s: %w", m.Table(), err)
		}
	}
	defs, stmts, err := db.constraintsDDL(m)
	if err != nil {
		return err
	}
	ddl := db.dialect.CreateTableSQL(m)
	if fk, ok := db.dialect.(ForeignKeyDialect); ok && pending != nil && refersAhead(m, pending) {
		ddl = fk.CreateTableNoForeignKeysSQL(m)
		for _, f := range m.LocalFields() {
			if f.Rel != nil && f.Rel.Target != nil && !f.Rel.NoDBConstraint {
				*later = append(*later, deferredFK{model: m, field: f})
			}
		}
	}
	if len(defs) > 0 {
		// Add the table constraints to the column definitions, before the
		// TABLESPACE clause.
		suffix := ")"
		if clause := TablespaceSQL(db.dialect, m.Tablespace(), false); clause != "" {
			suffix += " " + clause
		}
		ddl = strings.TrimSuffix(ddl, suffix) + ", " + strings.Join(defs, ", ") + suffix
	}
	if _, err := db.conn(ctx).ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("orm: create table %s: %w", m.Table(), err)
	}
	comments, err := commentsSQL(db.dialect, m)
	if err != nil {
		return err
	}
	for _, stmt := range comments {
		if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("orm: create table %s: %w", m.Table(), err)
		}
	}
	if err := db.createTableExtras(ctx, m); err != nil {
		return err
	}
	for _, stmt := range stmts {
		if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("orm: create table %s: %w", m.Table(), err)
		}
	}
	delete(pending, m)
	for _, f := range m.m2mFields {
		// The table of the parent model creates the through table of an
		// inherited field.
		if f.inheritedFrom == nil && f.Rel != nil && f.Rel.AutoCreated && f.Rel.Through != nil {
			if err := db.createTable(ctx, f.Rel.Through, pending, later); err != nil {
				return err
			}
		}
	}
	return nil
}

// refersAhead reports whether a foreign key constraint of m refers to
// another model in pending.
func refersAhead(m *Model, pending map[*Model]bool) bool {
	for _, f := range m.LocalFields() {
		if f.Rel == nil || f.Rel.Target == nil || f.Rel.NoDBConstraint {
			continue
		}
		if t := f.Rel.Target.ConcreteModel(); t != m && pending[t] {
			return true
		}
	}
	return false
}

// creationOrder sorts models so that a model follows every model its foreign
// keys and auto-created many-to-many tables reference, keeping the given
// order otherwise. The members of a reference cycle, and a model that refers
// to itself, keep the given order among themselves. The concrete models of
// models make up the result; the models they reference outside it are left
// out.
func creationOrder(models []*Model) []*Model {
	in := make(map[*Model]bool, len(models))
	for _, m := range models {
		in[m.ConcreteModel()] = true
	}
	out := make([]*Model, 0, len(models))
	state := make(map[*Model]int, len(models)) // 0 new, 1 visiting, 2 done
	var visit func(m *Model)
	visit = func(m *Model) {
		m = m.ConcreteModel()
		if !in[m] || state[m] != 0 {
			return
		}
		state[m] = 1
		for _, f := range m.LocalFields() {
			if f.Rel != nil && f.Rel.Target != nil {
				visit(f.Rel.Target)
			}
		}
		for _, f := range m.ManyToMany() {
			if f.Rel != nil && f.Rel.AutoCreated && f.Rel.Target != nil {
				visit(f.Rel.Target)
			}
		}
		state[m] = 2
		out = append(out, m)
	}
	for _, m := range models {
		visit(m)
	}
	return out
}

// Annotated is a model row together with the values of the queryset's
// annotations, as returned by AllAnnotated.
type Annotated[T any] struct {
	// Object is the model row.
	Object T
	// Annotations maps each annotation name, and the name of each Select
	// column of Extra, to its value; see Aggregate for the Go types.
	Annotations map[string]any
}

// fetch runs the SELECT of model rows and calls each with every row and its
// annotation values.
func (q *query) fetch(ctx context.Context, each func(row reflect.Value, plan *rowPlan, annots []any)) error {
	return q.fetchWithParent(ctx, func(row reflect.Value, _ any, plan *rowPlan, annots []any) {
		each(row, plan, annots)
	})
}

// fetchWithParent runs the SELECT of model rows and calls each with every row,
// its optional M2M prefetch parent key, the row plan, and annotation values.
func (q *query) fetchWithParent(ctx context.Context, each func(row reflect.Value, parentKey any, plan *rowPlan, annots []any)) error {
	query, args, plan, err := q.at(ctx).selectSQL()
	if errors.Is(err, errEmptyResultSet) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.lockErr(ctx); err != nil {
		return err
	}
	rows, err := q.db.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("orm: query %s: %w", q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		row, parentKey, annots, err := plan.scanWithParent(rows)
		if err != nil {
			return fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
		}
		q.known.apply(row)
		each(row, parentKey, plan, annots)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
	}
	return nil
}

// All runs the query and returns every matching row. The objects named by
// SelectRelated are loaded in the same query, and those named by
// PrefetchRelated are loaded with one batched IN query per level.
func (qs *QuerySet[T]) All(ctx context.Context) ([]T, error) {
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			out := make([]T, len(cached))
			copy(out, cached)
			return out, nil
		}
	}
	var out []T
	err := qs.q.fetch(ctx, func(row reflect.Value, _ *rowPlan, _ []any) {
		out = append(out, row.Interface().(T))
	})
	if err != nil {
		return nil, err
	}
	if len(out) > 0 && len(qs.q.prefetchRelated) > 0 {
		elems := make([]reflect.Value, len(out))
		for i := range out {
			elems[i] = reflect.ValueOf(&out[i]).Elem()
		}
		if err := prefetchRelatedObjects(ctx, qs.q.db, qs.q.model, elems, qs.q.prefetchRelated); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AllAnnotated runs the query and returns every matching row with the values
// of its annotations.
func (qs *QuerySet[T]) AllAnnotated(ctx context.Context) ([]Annotated[T], error) {
	var out []Annotated[T]
	err := qs.q.fetch(ctx, func(row reflect.Value, plan *rowPlan, annots []any) {
		values := make(map[string]any, len(annots))
		for i, name := range plan.annots {
			values[name] = annots[i]
		}
		out = append(out, Annotated[T]{Object: row.Interface().(T), Annotations: values})
	})
	if err != nil {
		return nil, err
	}
	if len(out) > 0 && len(qs.q.prefetchRelated) > 0 {
		elems := make([]reflect.Value, len(out))
		for i := range out {
			elems[i] = reflect.ValueOf(&out[i].Object).Elem()
		}
		if err := prefetchRelatedObjects(ctx, qs.q.db, qs.q.model, elems, qs.q.prefetchRelated); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns the single row matching the queryset, with any arguments
// applied as additional Filter conditions. Its error matches ErrDoesNotExist
// when no row matches and ErrMultipleObjectsReturned when more than one does,
// and carries Django's message for either.
//
// The ordering of the queryset is dropped, as Django's get() drops it: the
// order of at most one row does not matter. A queryset with a limit or an
// offset keeps it, because there it decides which rows are looked at, and so
// does a queryset of Distinct with fields, where it decides which row of
// each value is kept. On a
// queryset of Union, Intersection or Difference, Get takes no arguments, as
// Django's get() refuses filters there.
func (qs *QuerySet[T]) Get(ctx context.Context, args ...any) (T, error) {
	matching, limit := qs.q.getQuery(args)
	rows, err := (&QuerySet[T]{q: matching}).All(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	return singleRow(qs.q.model, rows, limit)
}

// getQuery returns the query that Get runs for the conditions args, and the
// number of rows it reads at most.
func (q *query) getQuery(args []any) (*query, int) {
	matching := q
	switch {
	case q.combinator == "":
		matching = q.filter(args, false)
	case len(args) > 0:
		cp := q.clone()
		cp.setErr(fmt.Errorf("orm: calling QuerySet.get(...) with filters after %s() is not supported",
			q.combinator))
		return cp, maxGetResults
	}
	// The ordering decides the row that Distinct with fields keeps.
	if !matching.sliced() && len(matching.distinctFields) == 0 {
		matching = matching.orderByArgs(nil)
	}
	// A few rows more than one are fetched to say how many matched. A
	// smaller limit of the caller stays: it hides no row from the count.
	if own := matching.limit; own >= 0 && own <= maxGetResults {
		return matching, own + 1
	}
	matching = matching.clone()
	matching.limit = maxGetResults
	return matching, maxGetResults
}

// singleRow returns the one row of rows, the result of the query of
// getQuery, or the error of Get for no row or several.
func singleRow[R any](m *Model, rows []R, limit int) (R, error) {
	var zero R
	switch len(rows) {
	case 0:
		return zero, doesNotExist(m)
	case 1:
		return rows[0], nil
	default:
		return zero, multipleObjects(m, len(rows), limit)
	}
}

// First returns the first row of the queryset, ordered by primary key when
// the queryset has no ordering. It returns ErrDoesNotExist when the queryset
// is empty, where Django's first() returns None.
func (qs *QuerySet[T]) First(ctx context.Context) (T, error) {
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			var zero T
			if len(cached) == 0 {
				return zero, doesNotExist(qs.q.model)
			}
			return cached[0], nil
		}
	}
	q := qs.q
	if len(q.effectiveOrders()) == 0 {
		q = q.orderBy([]string{"pk"})
	}
	return first[T](ctx, q)
}

// Last returns the last row of the queryset: the first row of the reversed
// ordering, with a queryset without an ordering ordered by primary key. It
// returns ErrDoesNotExist when the queryset is empty.
func (qs *QuerySet[T]) Last(ctx context.Context) (T, error) {
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			var zero T
			if len(cached) == 0 {
				return zero, doesNotExist(qs.q.model)
			}
			return cached[len(cached)-1], nil
		}
	}
	return first[T](ctx, qs.q.reversed())
}

// errNoLatestBy is the error of Earliest and Latest without fields on a
// model without Meta.GetLatestBy, Django's ValueError.
var errNoLatestBy = errors.New("orm: Earliest and Latest require either fields as arguments " +
	"or GetLatestBy in the Meta of the model")

// errChangeSliced refuses to change the ordering of a sliced query, as
// Django raises a TypeError.
var errChangeSliced = errors.New("orm: cannot change a query once a slice has been taken")

// Earliest returns the first row in the order of fields, Django's
// earliest(): keys, "-" and a key, or expressions, as OrderBy takes them.
// Without fields it orders by the fields of Meta.GetLatestBy. The ordering
// replaces the one of the queryset. The error matches ErrDoesNotExist when
// the queryset is empty. A sliced queryset is an error.
func (qs *QuerySet[T]) Earliest(ctx context.Context, fields ...any) (T, error) {
	q, err := qs.q.earliest(fields)
	if err != nil {
		var zero T
		return zero, err
	}
	return first[T](ctx, q)
}

// Latest returns the last row in the order of fields, Django's latest():
// the first row in the reverse order. It takes the fields of Earliest and
// orders by Meta.GetLatestBy without them.
func (qs *QuerySet[T]) Latest(ctx context.Context, fields ...any) (T, error) {
	q, err := qs.q.earliest(fields)
	if err != nil {
		var zero T
		return zero, err
	}
	return first[T](ctx, q.reversed())
}

// earliest returns q ordered for Earliest: by fields, or else by the
// GetLatestBy fields of the model.
func (q *query) earliest(fields []any) (*query, error) {
	if q.err != nil {
		return nil, q.err
	}
	if q.sliced() {
		return nil, errChangeSliced
	}
	if len(fields) == 0 {
		if len(q.model.getLatestBy) == 0 {
			return nil, errNoLatestBy
		}
		for _, name := range q.model.getLatestBy {
			fields = append(fields, name)
		}
	}
	return q.orderByArgs(nil).orderByArgs(fields), nil
}

// first returns the first row of q.
func first[T any](ctx context.Context, q *query) (T, error) {
	var zero T
	cp := q.clone()
	cp.limit = 1
	rows, err := (&QuerySet[T]{q: cp}).All(ctx)
	if err != nil {
		return zero, err
	}
	if len(rows) == 0 {
		return zero, doesNotExist(q.model)
	}
	return rows[0], nil
}

// Count returns the number of rows matching the queryset, with one COUNT(*)
// query.
func (qs *QuerySet[T]) Count(ctx context.Context) (int64, error) {
	if qs.q.err != nil {
		return 0, qs.q.err
	}
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			return int64(len(cached)), nil
		}
	}
	return qs.q.count(ctx)
}

// Exists reports whether any row matches the queryset, with a SELECT
// EXISTS(...) that stops at the first match.
func (qs *QuerySet[T]) Exists(ctx context.Context) (bool, error) {
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			return len(cached) > 0, nil
		}
	}
	query, args, err := qs.q.at(ctx).existsSQL()
	if errors.Is(err, errEmptyResultSet) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := qs.q.db.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("orm: exists %s: %w", qs.q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	var exists bool
	if rows.Next() {
		if err := rows.Scan(&exists); err != nil {
			return false, fmt.Errorf("orm: exists %s: %w", qs.q.model.Name(), err)
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("orm: exists %s: %w", qs.q.model.Name(), err)
	}
	return exists, nil
}

// Contains reports whether the queryset holds obj, a saved instance of a
// model, Django's QuerySet.contains(obj). An instance of another concrete
// model is never held, and needs no query; a proxy and its concrete model
// hold the same rows. On a relation with loaded rows, such as one that
// PrefetchRelated filled, Contains looks at those rows; otherwise it runs
// one EXISTS query.
func (qs *QuerySet[T]) Contains(ctx context.Context, obj any) (bool, error) {
	if err := qs.q.combinedErr("contains"); err != nil {
		return false, err
	}
	m, ok := qs.q.db.Registry().ModelOf(obj)
	if !ok {
		return false, errors.New("orm: 'obj' must be a model instance.") //nolint:revive,staticcheck // Django's message
	}
	if m.ConcreteModel() != qs.q.model.ConcreteModel() {
		return false, nil
	}
	pk, ok := m.PKOf(obj)
	if !ok {
		return false, errors.New("orm: QuerySet.contains() cannot be used on unsaved objects.") //nolint:revive,staticcheck // Django's message
	}
	if qs.q.prefetchedList != nil {
		if cached, ok := qs.q.prefetchedList.([]T); ok {
			want := treeKey(m.PrimaryKey(), pk)
			for i := range cached {
				if key, ok := qs.q.model.PKOf(&cached[i]); ok && treeKey(qs.q.model.PrimaryKey(), key) == want {
					return true, nil
				}
			}
			return false, nil
		}
	}
	return qs.Filter("pk", pk).Exists(ctx)
}

// Update sets the given fields on every row matching the queryset, in one
// UPDATE statement, and returns the number of rows matched. The arguments are
// alternating field keys and values:
//
//	Update(ctx, "age", 30)
//	Update(ctx, "views", orm.F("views").Add(1))
//	Update(ctx, "author", author)
//
// It is the counterpart of Django's QuerySet.update(): it writes exactly the
// fields it is given, so it does not stamp auto_now fields, and it fires no
// save signals. To save one object with those, use Save. A value may be an
// Expr over the fields of the row; an expression that spans a relation is an
// error. Update on a queryset with a Limit or Offset is an error.
func (qs *QuerySet[T]) Update(ctx context.Context, assignments ...any) (int64, error) {
	return qs.q.forWrite().update(ctx, assignments)
}

// update runs the UPDATE of Update and its counterparts on the values
// querysets.
func (q *query) update(ctx context.Context, assignments []any) (int64, error) {
	if err := q.combinedErr("update"); err != nil {
		return 0, err
	}
	q = q.at(ctx)
	plan, err := q.updatePlan(assignments)
	if errors.Is(err, errEmptyResultSet) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if len(plan.related) > 0 {
		return plan.execRelated(ctx, q)
	}
	query, args, err := plan.sql(q)
	if err != nil {
		return 0, err
	}
	result, err := q.db.conn(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		err = fmt.Errorf("orm: update %s: %w", q.model.Name(), err)
		q.db.markForRollbackOnError(ctx, err)
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("orm: update %s: rows affected: %w", q.model.Name(), err)
	}
	return affected, nil
}

// Delete removes every row matching the queryset and returns the total number
// of rows deleted (including cascaded dependents). Delete on a queryset with a
// Limit or Offset is an error.
//
// When incoming foreign keys or PreDelete/PostDelete handlers exist, Delete
// uses a collector that enforces on_delete=protect (ErrProtected),
// on_delete=restrict (ErrRestricted), on_delete=set_null, and
// on_delete=cascade in dependency order, firing PreDelete and PostDelete
// handlers on the affected models. Otherwise it runs a single DELETE statement.
// DeleteOrigin in a handler returns qs, or the object of WithOrigin.
//
// Under multi-table inheritance the rows of the parent models are deleted
// with the rows of a child model, unless KeepParents is given, and the
// deletion of a row of a parent model cascades to the rows of its child
// models through their parent links.
//
// CountDeleted reports the number of deleted rows of each model.
func (qs *QuerySet[T]) Delete(ctx context.Context, opts ...DeleteOption) (int64, error) {
	if err := qs.q.combinedErr("delete"); err != nil {
		return 0, err
	}
	if len(qs.q.distinctFields) > 0 {
		return 0, errors.New("orm: cannot call delete() after .distinct(*fields)")
	}
	var cfg deleteConfig
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.origin == nil {
		cfg.origin = qs
	} else {
		// Django's Model.delete asks the routers with the hint "instance".
		qs = qs.withInstance(cfg.origin)
	}
	return qs.forWrite().deleteWithCollector(ctx, cfg)
}

// deleteRows runs the DELETE and returns the number of rows affected.
func (qs *QuerySet[T]) deleteRows(ctx context.Context) (int64, error) {
	query, args, err := qs.q.at(ctx).deleteSQL()
	if errors.Is(err, errEmptyResultSet) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	result, err := qs.q.db.conn(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		err = fmt.Errorf("orm: delete %s: %w", qs.q.model.Name(), err)
		qs.q.db.markForRollbackOnError(ctx, err)
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("orm: delete %s: rows affected: %w", qs.q.model.Name(), err)
	}
	return affected, nil
}
