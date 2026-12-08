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
	// updateConflicts is set by UpdateConflicts, with the names of its
	// fields.
	updateConflicts bool
	uniqueFields    []string
	updateFields    []string
	// assigned holds the assignments of AssignTo by object, and assignErr
	// the error of an AssignTo without a pointer.
	assigned  map[any][]assignment
	assignErr error
}

// The errors of BulkCreate for its conflict options, Django's ValueErrors of
// bulk_create().
var (
	errConflictsExclusive     = errors.New("orm: IgnoreConflicts and UpdateConflicts are mutually exclusive")
	errUpdateFieldsRequired   = errors.New("orm: fields that will be updated when a row insertion fails on conflicts must be provided")
	errUniqueFieldsRequired   = errors.New("orm: unique fields that can trigger the upsert must be provided")
	errUpdateFieldsConcrete   = errors.New("orm: bulk_create() can only be used with concrete fields in update_fields")
	errUpdateFieldsPrimaryKey = errors.New("orm: bulk_create() cannot be used with primary keys in update_fields")
	errUniqueFieldsConcrete   = errors.New("orm: bulk_create() can only be used with concrete fields in unique_fields")
	errAssignToPointer        = errors.New("orm: AssignTo needs a pointer to one of the objects")
	errAssignToUnknown        = errors.New("orm: AssignTo names an object that is not one of the objects")
)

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

// UpdateConflicts makes BulkCreate update the row that an object conflicts
// with on uniqueFields (ON CONFLICT (...) DO UPDATE SET ...), like Django's
// update_conflicts=True with unique_fields and update_fields. The fields
// named by updateFields take the values of the object, and the other columns
// keep their stored values. A field is named as in Filter, and "pk" names the
// primary key. uniqueFields must match a unique field or constraint of the
// table exactly. The primary keys of the inserted and the updated rows are
// written back.
func UpdateConflicts(uniqueFields []string, updateFields ...string) BulkOption {
	return func(c *bulkConfig) {
		c.updateConflicts = true
		c.uniqueFields = uniqueFields
		c.updateFields = updateFields
	}
}

// AssignTo makes BulkCreate or BulkUpdate write the value of the expression
// value to the column of the field key of obj, one of their objects, in
// place of the value of the struct field, as Django writes an expression
// that a model attribute holds:
//
//	qs.BulkCreate(ctx, objs, orm.AssignTo(objs[1], "created", orm.Now()))
//	qs.BulkUpdate(ctx, objs, []string{"views"}, orm.AssignTo(objs[0], "views", orm.F("views").Add(1)))
//
// The rules of Assign apply. BulkCreate writes the stored value back into the
// struct field; an INSERT cannot read columns, so it refuses F(). BulkUpdate
// writes nothing back, and key must be one of the fields that it updates.
func AssignTo(obj any, key string, value Expr) BulkOption {
	return func(c *bulkConfig) {
		if v := reflect.ValueOf(obj); v.Kind() != reflect.Pointer || v.IsNil() {
			c.assignErr = errAssignToPointer
			return
		}
		if c.assigned == nil {
			c.assigned = make(map[any][]assignment)
		}
		c.assigned[obj] = append(c.assigned[obj], assignment{key: key, value: value})
	}
}

// assignedTo returns the assignments of AssignTo for each of objs, by index,
// or nil without any. It fails when AssignTo names an object that objs does
// not hold.
func assignedTo(cfg *bulkConfig, objs reflect.Value) ([][]assignment, error) {
	if cfg.assignErr != nil {
		return nil, cfg.assignErr
	}
	if len(cfg.assigned) == 0 {
		return nil, nil
	}
	out := make([][]assignment, objs.Len())
	matched := make(map[any]bool, len(cfg.assigned))
	for i := range objs.Len() {
		obj := objs.Index(i).Interface()
		if a, ok := cfg.assigned[obj]; ok {
			out[i] = a
			matched[obj] = true
		}
	}
	if len(matched) != len(cfg.assigned) {
		return nil, errAssignToUnknown
	}
	return out, nil
}

// bulkConflict returns the conflict clause that the options of BulkCreate
// ask for, or nil for none. It resolves the field names, then checks the
// options as Django's _check_bulk_create_options does.
func bulkConflict(m *Model, cfg *bulkConfig) (*conflictClause, error) {
	unique, uniqueConcrete, err := namedFields(m, cfg.uniqueFields)
	if err != nil {
		return nil, err
	}
	update, updateConcrete, err := namedFields(m, cfg.updateFields)
	if err != nil {
		return nil, err
	}
	switch {
	case cfg.ignoreConflicts && cfg.updateConflicts:
		return nil, errConflictsExclusive
	case cfg.ignoreConflicts:
		return &conflictClause{ignore: true}, nil
	case !cfg.updateConflicts:
		return nil, nil
	case len(cfg.updateFields) == 0:
		return nil, errUpdateFieldsRequired
	case len(cfg.uniqueFields) == 0:
		return nil, errUniqueFieldsRequired
	case !updateConcrete:
		return nil, errUpdateFieldsConcrete
	case slices.ContainsFunc(update, func(f *Field) bool { return f == m.pk || f.PrimaryKey }):
		return nil, errUpdateFieldsPrimaryKey
	case !uniqueConcrete:
		return nil, errUniqueFieldsConcrete
	}
	return &conflictClause{unique: unique, update: update}, nil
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
	return qs.q.bulkCreate(ctx, sliceValue(objs), opts)
}

// bulkCreate is BulkCreate of objs, a slice of pointers to instances of the
// model of q.
func (q *query) bulkCreate(ctx context.Context, objs reflect.Value, opts []BulkOption) error {
	q = q.forWrite()
	if q.err != nil {
		return q.err
	}
	cfg := &bulkConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	if cfg.batchSizeErr != nil {
		return cfg.batchSizeErr
	}
	db, m := q.db, q.model
	if m.parentLink != nil {
		return fmt.Errorf("orm: bulk create %s: can't bulk create a multi-table inherited model", m.Name())
	}
	if objs.Len() == 0 {
		return nil
	}
	conflict, err := bulkConflict(m, cfg)
	if err != nil {
		return err
	}
	assigned, err := assignedTo(cfg, objs)
	if err != nil {
		return err
	}
	// rowExprs holds the resolved expressions of AssignTo by object.
	rowExprs := make(map[any]map[*Field]sqlNode)
	pk := m.PrimaryKey()
	auto := pk != nil && pk.Kind == KindAuto
	now := db.now()

	// A statement either names the primary key column or leaves it out, so the
	// objects that carry a key and those that do not are inserted separately.
	var withPK, withoutPK []reflect.Value
	// rows holds the objects in the order of objs, for assignBulkOrders.
	rows := make([]reflect.Value, 0, objs.Len())
	for i := range objs.Len() {
		obj := objs.Index(i)
		if obj.IsNil() {
			return fmt.Errorf("orm: bulk create %s: object %d is nil", m.Name(), i)
		}
		v := obj.Elem()
		if err := syncLoadedRelations(db, m, v, "bulk_create"); err != nil {
			return err
		}
		if err := checkInsertDeferred(m, v); err != nil {
			return err
		}
		if err := applyDefaults(ctx, v, m.fields); err != nil {
			return err
		}
		applyAutoNowOnCreate(v, m.fields, now)
		if err := applyPreSave(v, m.fields, true); err != nil {
			return err
		}
		if err := commitFiles(m, v, m.fields); err != nil {
			return err
		}
		if assigned != nil && assigned[i] != nil {
			exprs, err := assignedNodes(db, m, assigned[i], nil)
			if err != nil {
				return err
			}
			rowExprs[obj.Interface()] = exprs
		}
		rows = append(rows, v)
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
		if err := db.assignBulkOrders(ctx, m, rows); err != nil {
			return err
		}
		for _, batch := range batches {
			var exprs insertExprs
			if len(rowExprs) > 0 {
				exprs = make(insertExprs, len(batch))
				for i, v := range batch {
					exprs[i] = rowExprs[v.Addr().Interface()]
				}
			}
			if err := db.insert(ctx, m, m.ownPart(), batch, conflict, exprs); err != nil {
				return err
			}
		}
		return nil
	}
	// One statement is atomic by itself. Inside a transaction a failure marks
	// it for rollback, as with Django's atomic(savepoint=False).
	if db.txState(ctx) == nil && len(batches) == 1 && m.ConcreteModel().orderField == nil {
		err = run(ctx)
	} else {
		err = db.Atomic(ctx, run, WithoutSavepoint())
	}
	if err != nil {
		return err
	}
	for _, v := range rows {
		setSaved(m, v, db.Alias())
	}
	return nil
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
