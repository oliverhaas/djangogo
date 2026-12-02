package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
)

// bulkConfig collects the options of BulkCreate and BulkUpdate.
type bulkConfig struct {
	// batchSize is the requested number of rows per statement, zero when
	// BatchSize was not given.
	batchSize       int
	batchSizeErr    error
	ignoreConflicts bool
}

// errBatchSize is returned for a batch size below one. It is Django's "Batch
// size must be a positive integer."
var errBatchSize = errors.New("orm: batch size must be a positive integer")

// BulkOption is an optional argument of BulkCreate and BulkUpdate.
type BulkOption func(*bulkConfig)

// BatchSize caps the number of rows BulkCreate writes per INSERT statement,
// and the number of objects BulkUpdate writes per UPDATE statement, like
// Django's batch_size. A size below one is an error.
func BatchSize(n int) BulkOption {
	return func(c *bulkConfig) {
		c.batchSize = n
		if n < 1 {
			c.batchSizeErr = errBatchSize
		}
	}
}

// IgnoreConflicts makes BulkCreate skip the rows that violate a constraint
// (ON CONFLICT DO NOTHING), like Django's ignore_conflicts=True. The primary
// keys of the objects are then not written back.
func IgnoreConflicts() BulkOption {
	return func(c *bulkConfig) { c.ignoreConflicts = true }
}

// BulkCreate inserts the objects with one multi-row INSERT, like Django's
// bulk_create(). Defaults are applied and auto_now and auto_now_add fields
// are stamped, but no save signal is fired. The generated primary keys are
// written back into the objects on a dialect that can return them (SQLite and
// PostgreSQL both can).
//
// The objects are split over several statements when the dialect caps the
// parameters of one statement, when BatchSize is given, or when only some of
// them carry a primary key. A model with no column but its generated key is
// written one row per statement. Several statements run in one transaction.
func (qs *QuerySet[T]) BulkCreate(ctx context.Context, objs []*T, opts ...BulkOption) error {
	qs = qs.forWrite()
	if qs.q.err != nil {
		return qs.q.err
	}
	cfg := &bulkConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.batchSizeErr != nil {
		return cfg.batchSizeErr
	}
	if len(objs) == 0 {
		return nil
	}
	db, m := qs.q.db, qs.q.model
	if m.parentLink != nil {
		return fmt.Errorf("orm: bulk create %s: can't bulk create a multi-table inherited model", m.Name())
	}
	pk := m.PrimaryKey()
	auto := pk != nil && pk.Kind == KindAuto
	now := db.now()

	// A statement either names the primary key column or leaves it out, so the
	// objects that carry a key and those that do not are inserted separately.
	var withPK, withoutPK []reflect.Value
	for i, obj := range objs {
		if obj == nil {
			return fmt.Errorf("orm: bulk create %s: object %d is nil", m.Name(), i)
		}
		v := reflect.ValueOf(obj).Elem()
		if err := syncLoadedRelations(db.Registry(), m, v, "bulk_create"); err != nil {
			return err
		}
		if err := checkInsertDeferred(m, v); err != nil {
			return err
		}
		if err := applyDefaults(ctx, v, m.fields); err != nil {
			return err
		}
		applyAutoNowOnCreate(v, m.fields, now)
		if err := commitFiles(m, v, m.fields); err != nil {
			return err
		}
		if auto && v.FieldByIndex(pk.Index).IsZero() {
			withoutPK = append(withoutPK, v)
		} else {
			withPK = append(withPK, v)
		}
	}

	var batches [][]reflect.Value
	for i, group := range [][]reflect.Value{withPK, withoutPK} {
		// The second group leaves the key column to the database.
		columns := len(m.fields) - i
		// A row without columns is written as DEFAULT VALUES, one per statement.
		size := 1
		if columns > 0 {
			size = batchRows(db.dialect, columns, cfg.batchSize, len(group))
		}
		for start := 0; start < len(group); start += size {
			batches = append(batches, group[start:min(start+size, len(group))])
		}
	}
	run := func(ctx context.Context) error {
		for _, batch := range batches {
			if err := db.insert(ctx, m, m.ownPart(), batch, cfg.ignoreConflicts, nil); err != nil {
				return err
			}
		}
		return nil
	}
	// One statement is atomic by itself. Inside a transaction a failure marks
	// it for rollback, as with Django's atomic(savepoint=False).
	if db.txState(ctx) == nil && len(batches) == 1 {
		return run(ctx)
	}
	return db.Atomic(ctx, run, WithoutSavepoint())
}

// batchRows returns the number of rows per INSERT for rows of ncols columns:
// the requested batch size, lowered to what the dialect's parameter cap
// allows, or all n rows when nothing limits the statement.
func batchRows(d Dialect, ncols, requested, n int) int {
	size := n
	if maxParams := dialectFeatures(d).MaxQueryParams; maxParams > 0 && ncols > 0 {
		size = min(size, max(maxParams/ncols, 1))
	}
	if requested > 0 {
		size = min(size, requested)
	}
	return max(size, 1)
}

// InBulk returns the rows of qs whose primary key is in pks, as a map from
// primary key to row, like Django's in_bulk(). It runs no query when pks is
// empty, and otherwise one query per chunk of keys that fits the dialect's cap
// on the parameters of a statement. A queryset with a limit or offset is an
// error.
//
//	byID, err := orm.InBulk(ctx, orm.Query[Article](db), []int64{1, 2, 3})
func InBulk[K comparable, T any](ctx context.Context, qs *QuerySet[T], pks []K) (map[K]T, error) {
	return InBulkBy(ctx, qs, "pk", pks)
}

// InBulkBy is InBulk for a unique field other than the primary key, Django's
// in_bulk(field_name=...): it returns the rows of qs whose field holds one of
// values, as a map from that value to the row. The field must be unique on
// its own: the primary key, a unique field, the only field of a unique
// constraint without a condition, or the only field of Distinct(fields...).
// A foreign key maps by the key of the related row.
//
//	bySlug, err := orm.InBulkBy(ctx, orm.Query[Article](db), "slug", []string{"a1", "a2"})
func InBulkBy[K comparable, T any](ctx context.Context, qs *QuerySet[T], field string, values []K) (map[K]T, error) {
	if qs.q.err != nil {
		return nil, qs.q.err
	}
	if qs.q.sliced() {
		return nil, errors.New("orm: cannot use 'limit' or 'offset' with in_bulk()")
	}
	m := qs.q.model
	f, ok := lookupField(m, field)
	switch {
	case !ok && field == "pk":
		return nil, fmt.Errorf("orm: model %s has no primary key", m.Name())
	case !ok:
		return nil, &FieldError{Model: m.Name(), Message: "has no field named '" + field + "'"}
	case field != "pk" && !m.IsUniqueTarget(f) && !slices.Equal(qs.q.distinctFields, []string{field}):
		return nil, fmt.Errorf("orm: in_bulk()'s field_name must be a unique field but '%s' isn't", field)
	}
	out := make(map[K]T, len(values))
	if len(values) == 0 {
		return out, nil
	}
	size := len(values)
	if maxParams := dialectFeatures(qs.q.db.dialect).MaxQueryParams; maxParams > 0 {
		size = min(size, maxParams)
	}
	for start := 0; start < len(values); start += size {
		rows, err := qs.Filter(field+"__in", values[start:min(start+size, len(values))]).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key, err := bulkKey[K](reflect.ValueOf(row).FieldByIndex(f.Index))
			if err != nil {
				return nil, fmt.Errorf("orm: InBulk %s: %w", m.Name(), err)
			}
			out[key] = row
		}
	}
	return out, nil
}

// bulkKey returns v, the value of a field of a row of InBulkBy, as a key of
// type K: the value a pointer points to, and the related key of a foreign
// key.
func bulkKey[K comparable](v reflect.Value) (K, error) {
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	value := v.Interface()
	if keyed, ok := value.(interface{ Key() any }); ok {
		value = keyed.Key()
	}
	return convertTo[K](value)
}
