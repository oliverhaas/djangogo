package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

// The errors of BulkUpdate for its arguments, Django's ValueErrors of
// bulk_update().
var (
	errBulkUpdateNoFields   = errors.New("orm: field names must be given to bulk_update()")
	errBulkUpdateUnsaved    = errors.New("orm: all bulk_update() objects must have a primary key set")
	errBulkUpdateConcrete   = errors.New("orm: bulk_update() can only be used with concrete fields")
	errBulkUpdatePrimaryKey = errors.New("orm: bulk_update() cannot be used with primary key fields")
	errBulkUpdateConflicts  = errors.New("orm: bulk_update() does not take IgnoreConflicts")
)

// BulkUpdate writes the fields named by fields of each of objs to its row,
// Django's bulk_update(), and returns the number of rows the statements
// matched. One UPDATE sets each field of a batch of objects to a CASE over
// their primary keys:
//
//	UPDATE "note" SET "note" = CASE WHEN "id" = 1 THEN 'a' WHEN "id" = 2 THEN 'b' ELSE NULL END
//	WHERE "id" IN (1, 2)
//
// A field is named as in Filter, by its attribute or column name, and a
// relation also by its attname with "_id". Like Update, BulkUpdate stamps no
// auto_now field and fires no save signal, and a generated field is left to
// the database. The filters of qs restrict the rows it writes.
//
// The objects are split over several statements when the dialect caps the
// parameters of one statement or when BatchSize is given. Several statements
// run in one transaction. An object passed twice in one statement counts
// once. Every object needs a primary key; a relation field to an unsaved
// object is an error. IgnoreConflicts is an error.
func (qs *QuerySet[T]) BulkUpdate(ctx context.Context, objs []*T, fields []string, opts ...BulkOption) (int64, error) {
	qs = qs.forWrite()
	if qs.q.err != nil {
		return 0, qs.q.err
	}
	cfg := &bulkConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	switch {
	case cfg.batchSizeErr != nil:
		return 0, cfg.batchSizeErr
	case cfg.ignoreConflicts:
		return 0, errBulkUpdateConflicts
	case len(fields) == 0:
		return 0, errBulkUpdateNoFields
	}
	db, m := qs.q.db, qs.q.model
	pk := m.PrimaryKey()
	if pk == nil {
		return 0, fmt.Errorf("orm: model %s has no primary key", m.Name())
	}
	values := make([]reflect.Value, len(objs))
	for i, obj := range objs {
		if obj == nil {
			return 0, fmt.Errorf("orm: bulk update %s: object %d is nil", m.Name(), i)
		}
		values[i] = reflect.ValueOf(obj).Elem()
		if pkFieldIsZero(pk, values[i].FieldByIndex(pk.Index)) && !rawPKAlwaysSet(pk) {
			return 0, errBulkUpdateUnsaved
		}
	}
	targets, err := bulkUpdateFields(m, fields)
	if err != nil {
		return 0, err
	}
	if len(objs) == 0 {
		return 0, nil
	}
	only := func(f *Field) bool { return slices.Contains(targets, f) }
	for _, v := range values {
		if err := syncRelationsOf(db.Registry(), m, v, "bulk_update", only); err != nil {
			return 0, err
		}
	}

	// A row binds its key in the IN list and, for each field, its key and
	// its value in the CASE.
	size := batchRows(db.dialect, 1+2*len(targets), cfg.batchSize, len(values))
	cast := dialectFeatures(db.dialect).CastCaseInUpdates
	type batch struct {
		keys  []any
		pairs []any
	}
	var batches []batch
	for start := 0; start < len(values); start += size {
		rows := values[start:min(start+size, len(values))]
		b := batch{keys: make([]any, len(rows)), pairs: make([]any, 0, 2*len(targets))}
		for i, v := range rows {
			b.keys[i], _ = fieldKey(pk, v)
		}
		for _, f := range targets {
			whens := make([]When, len(rows))
			for i, v := range rows {
				value, err := boundValue(db.Registry(), db.dialect, f, v.FieldByIndex(f.Index).Interface())
				if err != nil {
					return 0, fmt.Errorf("orm: bulk update %s: field %s: %w", m.Name(), f.Attr, err)
				}
				var n sqlNode = paramNode{value: value}
				if cast {
					// The server infers no type for a parameter that is the
					// value of a CASE.
					n = castNode{node: n, typ: castType(db.dialect, f)}
				}
				whens[i] = When{Cond: Q("pk", b.keys[i]), Then: Expr{kind: exprNode, node: n}}
			}
			b.pairs = append(b.pairs, f.Attr, Case(whens...))
		}
		batches = append(batches, b)
	}
	var total int64
	run := func(ctx context.Context) error {
		for _, b := range batches {
			n, err := qs.Filter("pk__in", b.keys).q.update(ctx, b.pairs)
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	}
	// One statement is atomic by itself. A field of a parent model under
	// multi-table inheritance needs a statement for the table of the
	// parent as well.
	spans := slices.ContainsFunc(targets, func(f *Field) bool { return f.inheritedFrom != nil })
	if db.txState(ctx) == nil && len(batches) == 1 && !spans {
		err = run(ctx)
	} else {
		err = db.Atomic(ctx, run, WithoutSavepoint())
	}
	if err != nil {
		return 0, err
	}
	return total, nil
}

// bulkUpdateFields resolves the names that BulkUpdate is given to the fields
// of m, in the order of Django's bulk_update(): every name must name a field,
// then every field must be concrete, then none may be a primary key, of m or
// of an ancestor.
func bulkUpdateFields(m *Model, names []string) ([]*Field, error) {
	fields := make([]*Field, 0, len(names))
	concrete := true
	for _, name := range names {
		f, ok := lookupField(m, name)
		if ok {
			fields = append(fields, f)
			continue
		}
		if _, found := nonConcreteField(m, name); !found {
			return nil, &FieldError{Model: m.Name(), Message: "has no field named '" + name + "'"}
		}
		concrete = false
	}
	if !concrete {
		return nil, errBulkUpdateConcrete
	}
	for _, f := range fields {
		if f == m.pk || f.PrimaryKey {
			return nil, errBulkUpdatePrimaryKey
		}
		for _, p := range m.Parents() {
			if f.inheritedFrom == p && p.pk != nil && f.Column == p.pk.Column {
				return nil, errBulkUpdatePrimaryKey
			}
		}
	}
	return fields, nil
}
