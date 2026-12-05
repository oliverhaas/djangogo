package orm

import (
	"context"
	"fmt"
	"reflect"
)

// LabeledRows returns the (primary key, label) pairs for every row of model m,
// ordered by primary key. Each label is orm.LabelContext of the scanned row, so
// a model with a String() or a ContextLabeler method drives the displayed text. It is the data source for a
// foreign-key <select> in forms and the admin changelist's FK column.
func LabeledRows(ctx context.Context, db *DB, m *Model) ([][2]string, error) {
	return labeledRows(ctx, newQuery(db, m).orderBy([]string{"pk"}), nil, Cond{}, nil)
}

// labelRows returns the (key, label) pairs of objs, pointers to instances of
// m, with the value of the field key. Call it after the rows are closed: a
// ContextLabeler may query the database on the same connection.
func labelRows(ctx context.Context, db *DB, m *Model, key *Field, objs []reflect.Value) ([][2]string, error) {
	if len(objs) > 1 && m.goType != nil {
		if p, ok := reflect.New(m.goType).Interface().(LabelPreparer); ok {
			rows := make([]any, len(objs))
			for i, obj := range objs {
				rows[i] = obj.Interface()
			}
			if err := p.PrepareLabels(ctx, db, rows); err != nil {
				return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
			}
		}
	}
	out := make([][2]string, 0, len(objs))
	for _, obj := range objs {
		label, err := LabelContext(ctx, db, m, obj.Interface())
		if err != nil {
			return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
		}
		out = append(out, [2]string{keyText(obj.Elem().FieldByIndex(key.Index)), label})
	}
	return out, nil
}

// keyText returns fv, the value of a key field, as text: the key of a
// relation, the pointed-to value of a pointer and "" for a nil pointer.
func keyText(fv reflect.Value) string {
	if k, ok := fv.Interface().(interface{ Key() any }); ok {
		if v := k.Key(); v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return ""
		}
		fv = fv.Elem()
	}
	return fmt.Sprint(fv.Interface())
}

// LabeledRowsOrdered returns (primary key, label) pairs for the rows of the
// default manager of m, as Django's choices read _default_manager, ordered
// by ordering, which holds terms as QuerySet.OrderBy takes them (or
// m.Ordering() when ordering is empty, falling back to primary key). When
// pks is non-nil, only rows whose primary key is in pks are returned.
func LabeledRowsOrdered(ctx context.Context, db *DB, m *Model, ordering []any, pks []any) ([][2]string, error) {
	return LabeledRowsWhere(ctx, db, m, Cond{}, ordering, pks)
}

// LabeledRowsWhere is LabeledRowsOrdered for the rows of m that match where,
// such as the LimitChoicesTo of a relation to m. A row that matches through
// several related rows is returned once.
func LabeledRowsWhere(ctx context.Context, db *DB, m *Model, where Cond, ordering []any, pks []any) ([][2]string, error) {
	q := managerQuery(db, m, m.DefaultManager())
	if len(ordering) > 0 {
		q = q.orderByArgs(ordering)
	}
	return labeledRows(ctx, q, nil, where, pks)
}

// LabeledKeyRows is LabeledRowsWhere with the value of the field key of m in
// place of the primary key, as the options of a foreign key with to_field
// submit it. When keys is not nil, only the rows whose key is in keys are
// returned. A nil key is the primary key.
func LabeledKeyRows(ctx context.Context, db *DB, m *Model, key *Field, where Cond, ordering []any, keys []any) ([][2]string, error) {
	q := managerQuery(db, m, m.DefaultManager())
	if len(ordering) > 0 {
		q = q.orderByArgs(ordering)
	}
	return labeledRows(ctx, q, key, where, keys)
}

// LabeledQuerySetRows is LabeledKeyRows for the rows of qs, a queryset of
// the rows of m, such as the queryset of a ModelChoiceField. The rows come in
// the ordering of qs, else in m.Ordering(), else by primary key. It fails
// when qs is a queryset of another model or of Values.
func LabeledQuerySetRows(ctx context.Context, m *Model, qs AnyQuerySet, key *Field, where Cond, keys []any) ([][2]string, error) {
	var q *query
	if qs != nil {
		q = qs.subquery()
	}
	if q == nil || q.model != m || q.values != nil {
		return nil, fmt.Errorf("orm: labeled rows %s: the queryset does not select rows of %s", m.Name(), m.Name())
	}
	return labeledRows(ctx, q, key, where, keys)
}

// labeledRows returns the (key, label) pairs of the rows of q that match
// where, for LabeledRowsWhere, LabeledKeyRows and LabeledQuerySetRows, with
// the value of the field key, the primary key when key is nil. When keys is
// not nil, only the rows whose key is in keys are returned.
func labeledRows(ctx context.Context, q *query, key *Field, where Cond, keys []any) ([][2]string, error) {
	db, m := q.db, q.model
	if m.PrimaryKey() == nil {
		return nil, fmt.Errorf("orm: model %s has no primary key", m.Name())
	}
	lookup := "pk"
	if key == nil || key == m.PrimaryKey() {
		key = m.PrimaryKey()
	} else {
		lookup = key.Attr
	}
	if keys != nil && len(keys) == 0 {
		return nil, nil
	}
	if keys != nil {
		q = q.filter([]any{lookup + "__in", keys}, false)
	}
	if !where.empty() || where.err != nil {
		q = q.filter([]any{"pk__in", newQuery(db, m).filter([]any{where}, false)}, false)
	}
	if !q.explicitOrder && len(m.Ordering()) == 0 {
		q = q.orderBy([]string{"pk"})
	}
	c, err := q.at(ctx).compile()
	if err != nil {
		return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
	}
	if c.empty {
		return nil, nil
	}
	items := make([]selectItem, len(m.fields))
	for i, f := range m.fields {
		items[i] = selectItem{node: c.baseColumn(f)}
	}
	stmt, err := c.build(items, true)
	if err != nil {
		return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
	}
	w := newSQLWriter(c.d)
	stmt.render(w)
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()

	plan := &rowPlan{alias: db.Alias(), model: m, ncols: len(m.fields)}
	var objs []reflect.Value
	for rows.Next() {
		elem, _, err := plan.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
		}
		objs = append(objs, elem.Addr())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orm: labeled rows %s: %w", m.Name(), err)
	}
	_ = rows.Close()
	return labelRows(ctx, db, m, key, objs)
}

// DistinctValues returns the distinct values of the field key over the rows
// of the default manager of model m, ordered by key. It is
// DefaultQuery[T](db).ValuesList(key).Distinct().OrderBy(key).Flat(ctx) for
// code that knows the model only at run time, such as the admin's
// AllValuesFieldListFilter on a field of a related model.
func DistinctValues(ctx context.Context, db *DB, m *Model, key string) ([]any, error) {
	vl := &ValuesListQuerySet{q: managerQuery(db, m, m.DefaultManager()).withValues([]string{key})}
	return vl.Distinct().OrderBy(key).Flat(ctx)
}

// GetByPK returns the row of the base manager of model m whose primary key
// is pk, as a pointer to a new instance of m, or ErrDoesNotExist. It is
// BaseQuery[T](db).Get(ctx, "pk", pk) for code that knows the model only at
// run time, such as Django's ContentType.get_object_for_this_type.
func GetByPK(ctx context.Context, db *DB, m *Model, pk any) (any, error) {
	db, err := db.route(m, false, nil)
	if err != nil {
		return nil, err
	}
	pkf := m.PrimaryKey()
	if pkf == nil {
		return nil, fmt.Errorf("orm: model %s has no primary key", m.Name())
	}
	if mgr := m.BaseManager(); !mgr.plain() || m.parentLink != nil {
		return getByPKManager(ctx, db, m, mgr, pk)
	}
	w := newSQLWriter(db.dialect)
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
	w.ident(pkf.Column)
	w.write(" = ")
	w.param(pk)
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return nil, fmt.Errorf("orm: get %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("orm: get %s: %w", m.Name(), err)
		}
		return nil, fmt.Errorf("%s: %w", m.Name(), ErrDoesNotExist)
	}
	plan := &rowPlan{alias: db.Alias(), model: m, ncols: len(m.fields)}
	elem, _, err := plan.scan(rows)
	if err != nil {
		return nil, fmt.Errorf("orm: get %s: %w", m.Name(), err)
	}
	return elem.Addr().Interface(), nil
}

// getByPKManager is GetByPK for a base manager that is not plain or a model
// with parents under multi-table inheritance: it reads the row through the
// queryset of mgr.
func getByPKManager(ctx context.Context, db *DB, m *Model, mgr AnyManager, pk any) (any, error) {
	objs, err := (&ModelQuerySet{q: managerQuery(db, m, mgr)}).Filter("pk", pk).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("orm: get %s: %w", m.Name(), err)
	}
	if len(objs) == 0 {
		return nil, fmt.Errorf("%s: %w", m.Name(), ErrDoesNotExist)
	}
	return objs[0], nil
}
