package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
)

// m2mCoreFilter restricts a QuerySet to rows linked to one owner through an
// M2M intermediate table.
type m2mCoreFilter struct {
	through *Model
	// targetFK is the foreign key of through to the queried model and
	// sourceField the one to the owner.
	targetFK    *Field
	sourceField *Field
	// targetKey is the field of the queried model that targetFK refers to.
	targetKey *Field
	ownerPK   any
	// sticky is the index of the Filter or Exclude call that follows the
	// condition of the manager, which can reuse its join to the through
	// table, as Django's _next_is_sticky makes the core filter and the next
	// filter one: owner.tags.Filter("through__x", 1) reads the through rows
	// of the owner.
	sticky int
}

// manyConfig holds resolved options for M2M mutations.
type manyConfig struct {
	throughDefaults Defaults
	clear           bool
	noBulk          bool
}

// ManyOption configures M2M operations such as AddWith, Set, SetPKs, and Create.
type ManyOption func(*manyConfig)

// ThroughDefaults supplies extra field values when inserting rows into an
// explicit M2M through model, mirroring Django's through_defaults argument.
// Callable values (func() any) are evaluated once per operation.
func ThroughDefaults(defaults Defaults) ManyOption {
	return func(c *manyConfig) { c.throughDefaults = defaults }
}

// SetClear makes Set and SetPKs clear all existing associations before adding
// the new ones, mirroring Django's set(..., clear=True).
func SetClear() ManyOption {
	return func(c *manyConfig) { c.clear = true }
}

// Bulk selects how Set, Remove and Clear of a reverse foreign key or a
// generic relation change the rows. Bulk(false) saves or deletes each
// object instead of running one UPDATE or DELETE, as Django's bulk=False
// does. The default is true.
func Bulk(bulk bool) ManyOption {
	return func(c *manyConfig) { c.noBulk = !bulk }
}

// parseManyConfig applies opts into a manyConfig.
func parseManyConfig(opts []ManyOption) manyConfig {
	var cfg manyConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// manyCore holds the non-generic state shared by ManyManager[T] and the
// reflection helpers ManyValues / SetManyPKs.
type manyCore struct {
	db *DB
	// hints are the hints of the routing questions of c: "instance", the
	// owner, as Django's related managers pass.
	hints         Hints
	ownerModel    *Model
	ownerVal      reflect.Value
	ownerInstance any // pointer to owner struct
	// ownerPK is the value of the field of the owner that sourceFK refers
	// to: the primary key, or the field of its to_field.
	ownerPK        any
	cacheName      string
	declaringModel *Model
	field          *Field
	targetModel    *Model
	through        *Model
	sourceFK       *Field // FK on through pointing to ownerModel
	targetFK       *Field // FK on through pointing to targetModel
	// targetKey is the field of targetModel that targetFK refers to. The
	// target keys that the operations of c take and pass to the signals
	// are values of it, Django's target_field.get_foreign_related_value.
	targetKey   *Field
	reverse     bool
	symmetrical bool
	// manager is the manager of the target model that the relation reads
	// and removes rows through, the default manager unless WithManager
	// named another.
	manager AnyManager
	// named reports a manager that WithManager picked, which never reads
	// the result that PrefetchRelated cached through the default manager.
	named bool
	err   error
}

// managerRows returns the query of every row of the manager of c, not only
// the rows related to the owner.
func (c *manyCore) managerRows() *query {
	return hintedManagerQuery(c.db, c.targetModel, c.manager, c.hints)
}

// on returns c running on db, Django's using(db) of a related manager.
func (c *manyCore) on(db *DB) *manyCore {
	if db == c.db {
		return c
	}
	cp := *c
	cp.db = db
	return &cp
}

// routed returns c on the database that the routers choose for m with the
// hints of c, for a write when write is set: Django's
// router.db_for_write(m, instance=self.instance) and db_for_read.
func (c *manyCore) routed(m *Model, write bool) (*manyCore, error) {
	db, err := c.db.route(m, write, c.hints)
	if err != nil {
		return nil, err
	}
	return c.on(db), nil
}

// ownerRows returns the query of the rows of the manager of c that are
// related to the owner.
func (c *manyCore) ownerRows() *query {
	q := c.managerRows().clone()
	q.m2mFilter = &m2mCoreFilter{
		through:     c.through,
		targetFK:    c.targetFK,
		sourceField: c.sourceFK,
		targetKey:   c.targetKey,
		ownerPK:     c.ownerPK,
		sticky:      len(q.filters),
	}
	return q
}

// keyLookup returns the filter of the target keys in keys.
func (c *manyCore) keyLookup(keys []any) []any {
	return []any{c.targetKey.Attr + "__in", keys}
}

// managerKeys returns the target keys of the rows of q, normalized and
// without duplicates, for a manager that filters rows.
func (c *manyCore) managerKeys(ctx context.Context, q *query) ([]any, error) {
	raw, err := (&ValuesListQuerySet{q: q.withValues([]string{c.targetKey.Attr})}).Flat(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[any]bool, len(raw))
	out := make([]any, 0, len(raw))
	for _, pk := range raw {
		pk = normalizePK(c.targetKey, pk)
		if !seen[pk] {
			seen[pk] = true
			out = append(out, pk)
		}
	}
	return out, nil
}

// clearPrefetch removes any cached prefetch list for this M2M relation on the
// owner instance and on the ancestors that reached it through a parent link.
func (c *manyCore) clearPrefetch() {
	if c.ownerModel != nil && c.cacheName != "" && c.ownerVal.IsValid() {
		clearAncestorPrefetchListCache(c.ownerModel, c.ownerVal, c.cacheName)
	}
}

// newManyCore builds a manyCore by resolving forward or reverse M2M name on owner.
func newManyCore(db *DB, owner any, name string, wantTarget reflect.Type) manyCore {
	core := manyCore{db: db, hints: Hints{"instance": owner}}
	ownerModel, ownerVal, ownerPtr, err := inspectOwner(db.Registry(), owner)
	if err != nil {
		core.err = err
		return core
	}
	if !ownerPtr.IsValid() {
		cp := reflect.New(ownerModel.goType)
		cp.Elem().Set(ownerVal)
		ownerPtr = cp
	}

	var (
		declaring *Model
		field     *Field
		target    *Model
		sourceFK  *Field
		targetFK  *Field
		cacheName string
		reverse   bool
	)

	if f, ok := ownerModel.ManyToManyField(name); ok && f.Rel != nil && f.Rel.Target != nil && f.Rel.Through != nil {
		declaring = ownerModel
		if f.inheritedFrom != nil {
			// A field of a parent is declared there, so the listeners of
			// the parent's field hear the children, as Django's receivers
			// of the shared through model do.
			declaring = f.inheritedFrom
		}
		field = f
		target = f.Rel.Target
		sourceFK = f.Rel.SourceField
		targetFK = f.Rel.TargetField
		cacheName = f.Attr
		reverse = false
	} else {
		rev, found, ambiguous := ownerModel.lookupInheritedReverseAccessor(name)
		if ambiguous {
			core.err = fmt.Errorf("orm: reverse relation %s.%s is ambiguous; set related_name to disambiguate", ownerModel.Name(), name)
			return core
		}
		if !found || rev.Kind != RelM2M || rev.Field == nil || rev.Field.Rel == nil || rev.Field.Rel.Through == nil {
			core.err = &FieldError{
				Model:   ownerModel.Name(),
				Message: "cannot resolve many-to-many relation '" + name + "'",
			}
			return core
		}
		declaring = rev.Source
		field = rev.Field
		target = rev.Source
		sourceFK = rev.Field.Rel.TargetField
		targetFK = rev.Field.Rel.SourceField
		cacheName = rev.Name
		reverse = true
	}

	if wantTarget != nil && wantTarget != target.goType {
		core.err = fmt.Errorf("orm: many-to-many relation %s.%s targets %s, got %s", ownerModel.Name(), name, target.Name(), wantTarget)
		return core
	}

	// The through table refers to the primary key of the model that
	// declares the relation, which for an owner with parent models is the
	// key of a parent, or to the field of the to_field of sourceFK, Django's
	// related_val.
	ownerKey := ownerModel.relatedKeyOf(sourceFK.Rel)
	ownerPK, zero := fieldKey(ownerKey, ownerVal)
	if zero {
		core.err = fmt.Errorf(
			"orm: \"<%s: %s>\" needs to have a value for field \"%s\" before this many-to-many relationship can be used",
			ownerModel.Name(), Label(ownerModel, ownerVal.Interface()), ownerKey.Attr,
		)
		return core
	}
	// Django requires the primary key even of a relation with to_field=.
	if _, zero := fieldKey(ownerModel.PrimaryKey(), ownerVal); zero {
		core.err = fmt.Errorf(
			"orm: '%s' instance needs to have a primary key value before a many-to-many relationship can be used",
			ownerModel.Name(),
		)
		return core
	}

	core.ownerModel = ownerModel
	core.ownerVal = ownerVal
	core.ownerInstance = ownerPtr.Interface()
	core.ownerPK = ownerPK
	core.cacheName = cacheName
	core.declaringModel = declaring
	core.field = field
	core.targetModel = target
	core.through = field.Rel.Through
	core.sourceFK = sourceFK
	core.targetFK = targetFK
	core.targetKey = target.relatedKeyOf(targetFK.Rel)
	core.reverse = reverse
	core.symmetrical = field.Rel.Symmetrical
	core.manager = target.DefaultManager()
	return core
}

// newDynamicManyManager builds a manyCore directly from a forward M2M *Field.
func newDynamicManyManager(db *DB, owner any, f *Field) (*manyCore, error) {
	core := newManyCore(db, owner, f.Attr, nil)
	if core.err != nil {
		return nil, core.err
	}
	return &core, nil
}

// ManyManager manages one side (forward or reverse) of a many-to-many relation
// for a single owner instance, mirroring Django's ManyRelatedManager. Construct
// one with Many.
type ManyManager[T any] struct {
	core manyCore
}

// Many returns a ManyManager for the many-to-many relation named name on owner.
// On the forward side, name is the M2M field's attribute or Go struct name
// (e.g. "publications" or "Publications"). On the reverse side, name is the
// related_name tag or "<source>_set" by default.
//
// Any resolution error (unknown relation, wrong T type, or unsaved owner) is
// recorded on the manager and reported when a query or mutation executes.
func Many[T any](db *DB, owner any, name string) *ManyManager[T] {
	return &ManyManager[T]{core: newManyCore(db, owner, name, reflect.TypeFor[T]())}
}

// WithManager returns a copy of m that starts from the manager of T named
// name instead of the default manager of T, Django's
// owner.<relation>(manager=name).
func (m *ManyManager[T]) WithManager(name string) *ManyManager[T] {
	cp := &ManyManager[T]{core: m.core}
	if cp.core.err == nil {
		cp.core.manager, cp.core.err = lookupManager(m.core.targetModel, name)
		cp.core.named = true
	}
	return cp
}

// QuerySet returns a QuerySet of T rows currently related to the owner,
// among the rows of the default manager of T.
func (m *ManyManager[T]) QuerySet() *QuerySet[T] {
	if m.core.err != nil {
		var zero T
		model, _ := m.core.db.Registry().ModelOf(zero)
		q := newQuery(m.core.db, model)
		q.setErr(m.core.err)
		return &QuerySet[T]{q: q}
	}
	cp := m.core.ownerRows()
	if m.core.named {
		return &QuerySet[T]{q: cp}
	}
	if items, _, ok := getAncestorPrefetchListCache(m.core.ownerModel, m.core.ownerVal, m.core.cacheName); ok {
		cp.prefetchedList = items
	}
	return &QuerySet[T]{q: cp}
}

// All returns every T row related to the owner.
func (m *ManyManager[T]) All(ctx context.Context) ([]T, error) {
	return m.QuerySet().All(ctx)
}

// Filter returns a QuerySet of related T rows further restricted by args.
func (m *ManyManager[T]) Filter(args ...any) *QuerySet[T] {
	return m.QuerySet().Filter(args...)
}

// Exclude returns a QuerySet of related T rows excluding rows matching args.
func (m *ManyManager[T]) Exclude(args ...any) *QuerySet[T] {
	return m.QuerySet().Exclude(args...)
}

// OrderBy returns a QuerySet of related T rows ordered by terms; see
// QuerySet.OrderBy.
func (m *ManyManager[T]) OrderBy(terms ...any) *QuerySet[T] {
	return m.QuerySet().OrderBy(terms...)
}

// Get returns the single related T row matching args.
func (m *ManyManager[T]) Get(ctx context.Context, args ...any) (T, error) {
	return m.QuerySet().Get(ctx, args...)
}

// First returns the first related T row.
func (m *ManyManager[T]) First(ctx context.Context) (T, error) {
	return m.QuerySet().First(ctx)
}

// Count returns the number of related T rows, reading from the prefetch cache
// when populated and otherwise querying the through table directly without
// joining the target table (matching Django's optimization). A manager that
// is not plain, or a target foreign key with db_constraint=false, whose
// through rows can name missing rows, counts the rows of its queryset
// instead.
func (m *ManyManager[T]) Count(ctx context.Context) (int64, error) {
	if m.core.err != nil {
		return 0, m.core.err
	}
	if !m.core.manager.plain() || m.core.named || m.core.targetFK.Rel.NoDBConstraint {
		return m.QuerySet().Count(ctx)
	}
	if items, _, ok := getAncestorPrefetchListCache(m.core.ownerModel, m.core.ownerVal, m.core.cacheName); ok {
		if slice, ok := items.([]T); ok {
			return int64(len(slice)), nil
		}
	}
	// As Django's constrained_target, the count reads the through table on
	// the database of a read of the through model.
	c, err := m.core.routed(m.core.through, false)
	if err != nil {
		return 0, err
	}
	d := c.db.dialect
	w := newSQLWriter(d)
	w.write("SELECT COUNT(*) FROM ")
	w.ident(m.core.through.Table())
	w.write(" WHERE ")
	w.ident(m.core.sourceFK.Column)
	w.write(" = ")
	arg, err := bindField(d, c.sourceFK, c.ownerPK)
	if err != nil {
		return 0, err
	}
	w.param(arg)
	if m.core.targetFK.Null {
		w.write(" AND ")
		w.ident(m.core.targetFK.Column)
		w.write(" IS NOT NULL")
	}
	var count int64
	if err := scanOne(ctx, c.db.conn(ctx), w.String(), w.args, &count); err != nil {
		return 0, fmt.Errorf("orm: M2M count %s.%s: %w", m.core.ownerModel.Name(), m.core.field.Attr, err)
	}
	return count, nil
}

// Exists reports whether any T row is related to the owner, reading from the
// prefetch cache when populated and otherwise querying the through table
// directly without joining the target table. A manager that is not plain, or
// a target foreign key with db_constraint=false, checks the rows of its
// queryset instead.
func (m *ManyManager[T]) Exists(ctx context.Context) (bool, error) {
	if m.core.err != nil {
		return false, m.core.err
	}
	if !m.core.manager.plain() || m.core.named || m.core.targetFK.Rel.NoDBConstraint {
		return m.QuerySet().Exists(ctx)
	}
	if items, _, ok := getAncestorPrefetchListCache(m.core.ownerModel, m.core.ownerVal, m.core.cacheName); ok {
		if slice, ok := items.([]T); ok {
			return len(slice) > 0, nil
		}
	}
	c, err := m.core.routed(m.core.through, false)
	if err != nil {
		return false, err
	}
	d := c.db.dialect
	w := newSQLWriter(d)
	w.write("SELECT EXISTS(SELECT 1 FROM ")
	w.ident(m.core.through.Table())
	w.write(" WHERE ")
	w.ident(m.core.sourceFK.Column)
	w.write(" = ")
	arg, err := bindField(d, c.sourceFK, c.ownerPK)
	if err != nil {
		return false, err
	}
	w.param(arg)
	if m.core.targetFK.Null {
		w.write(" AND ")
		w.ident(m.core.targetFK.Column)
		w.write(" IS NOT NULL")
	}
	w.write(" LIMIT 1)")
	var exists bool
	if err := scanOne(ctx, c.db.conn(ctx), w.String(), w.args, &exists); err != nil {
		return false, fmt.Errorf("orm: M2M exists %s.%s: %w", m.core.ownerModel.Name(), m.core.field.Attr, err)
	}
	return exists, nil
}

// Add associates saved T instances with the owner.
func (m *ManyManager[T]) Add(ctx context.Context, objs ...*T) error {
	return m.AddWith(ctx, objs)
}

// allowRelation asks the routers of the database whether each of objs can
// be related to the owner, as Django's ManyRelatedManager asks
// router.allow_relation with the object first. Without a router opinion
// the objects must record the database of the owner; see
// ConnectionRouter.AllowRelation.
func (m *ManyManager[T]) allowRelation(objs []*T) error {
	router := m.core.db.Router()
	owner := m.core.ownerInstance
	for _, obj := range objs {
		if obj != nil && !router.AllowRelation(obj, owner, nil) {
			return fmt.Errorf("orm: Cannot add \"<%s: %s>\": instance is on database \"%s\", value is on database \"%s\"", //nolint:revive,staticcheck // Django's message
				m.core.targetModel.Name(), Label(m.core.targetModel, obj), stateDBText(owner), stateDBText(obj))
		}
	}
	return nil
}

// AddWith associates saved T instances with the owner, applying opts such as
// ThroughDefaults for explicit through models. It returns an error when the
// routers do not allow one of the relations; see
// ConnectionRouter.AllowRelation.
func (m *ManyManager[T]) AddWith(ctx context.Context, objs []*T, opts ...ManyOption) error {
	if m.core.err != nil {
		return m.core.err
	}
	if err := m.allowRelation(objs); err != nil {
		return err
	}
	pks, err := extractObjKeys(m.core.targetModel, m.core.targetKey, m.core.targetFK, objs)
	if err != nil {
		return err
	}
	return m.core.addPKs(ctx, pks, opts...)
}

// AddPKs associates targets identified by primary key values with the owner.
func (m *ManyManager[T]) AddPKs(ctx context.Context, pks ...any) error {
	return m.core.addPKs(ctx, pks)
}

// AddPKsWith associates targets identified by primary key values with the
// owner, applying opts such as ThroughDefaults.
func (m *ManyManager[T]) AddPKsWith(ctx context.Context, pks []any, opts ...ManyOption) error {
	return m.core.addPKs(ctx, pks, opts...)
}

// Remove disassociates the given T instances from the owner.
func (m *ManyManager[T]) Remove(ctx context.Context, objs ...*T) error {
	if m.core.err != nil {
		return m.core.err
	}
	pks, err := extractObjKeys(m.core.targetModel, m.core.targetKey, m.core.targetFK, objs)
	if err != nil {
		return err
	}
	return m.core.removePKs(ctx, pks)
}

// RemovePKs disassociates targets identified by primary key values from the owner.
func (m *ManyManager[T]) RemovePKs(ctx context.Context, pks ...any) error {
	return m.core.removePKs(ctx, pks)
}

// Clear removes all associations for the owner.
func (m *ManyManager[T]) Clear(ctx context.Context) error {
	return m.core.clear(ctx)
}

// Set replaces the owner's related T set with objs. By default it diffs the
// existing set against objs (removing absent items and adding missing ones);
// pass SetClear() to clear all existing associations before adding objs.
func (m *ManyManager[T]) Set(ctx context.Context, objs []*T, opts ...ManyOption) error {
	if m.core.err != nil {
		return m.core.err
	}
	if err := m.allowRelation(objs); err != nil {
		return err
	}
	pks, err := extractObjKeys(m.core.targetModel, m.core.targetKey, m.core.targetFK, objs)
	if err != nil {
		return err
	}
	return m.core.setPKs(ctx, pks, opts...)
}

// SetPKs replaces the owner's related T set with the targets identified by pks.
func (m *ManyManager[T]) SetPKs(ctx context.Context, pks []any, opts ...ManyOption) error {
	return m.core.setPKs(ctx, pks, opts...)
}

// Create inserts obj as a new T row and associates it with the owner in a
// single transaction. Pass ThroughDefaults(...) for explicit through models.
func (m *ManyManager[T]) Create(ctx context.Context, obj *T, opts ...ManyOption) error {
	if m.core.err != nil {
		return m.core.err
	}
	if obj == nil {
		return fmt.Errorf("orm: M2M Create requires a non-nil object")
	}
	db, err := m.ownerWriteDB()
	if err != nil {
		return err
	}
	return runInTx(ctx, db, func(txCtx context.Context) error {
		if err := Query[T](db).Create(txCtx, obj); err != nil {
			return err
		}
		return m.AddWith(txCtx, []*T{obj}, opts...)
	})
}

// GetOrCreate finds a related T row matching args, or creates and associates
// one if none exists. Any ManyOption values in args (such as ThroughDefaults)
// are extracted and applied when adding the association.
func (m *ManyManager[T]) GetOrCreate(ctx context.Context, defaults Defaults, args ...any) (T, bool, error) {
	var zero T
	if m.core.err != nil {
		return zero, false, m.core.err
	}
	filterArgs, opts := splitManyOptions(args)
	db, err := m.ownerWriteDB()
	if err != nil {
		return zero, false, err
	}
	var (
		obj     T
		created bool
	)
	err = runInTx(ctx, db, func(txCtx context.Context) error {
		existing, err := (&ManyManager[T]{core: *m.core.on(db)}).QuerySet().Get(txCtx, filterArgs...)
		if err == nil {
			obj = existing
			return nil
		}
		if !errors.Is(err, ErrDoesNotExist) {
			return err
		}
		var fresh T
		if err := Query[T](db).q.populate(txCtx, elemOf(&fresh), filterArgs, defaults); err != nil {
			return err
		}
		if err := Query[T](db).Create(txCtx, &fresh); err != nil {
			return err
		}
		if err := m.AddWith(txCtx, []*T{&fresh}, opts...); err != nil {
			return err
		}
		obj = fresh
		created = true
		return nil
	})
	if err != nil {
		return zero, false, err
	}
	return obj, created, nil
}

// UpdateOrCreate updates the related T row matching args with defaults, or
// creates and associates one if none exists. A CreateDefaults in args
// replaces defaults for the create, as in QuerySet.UpdateOrCreate. Any
// ManyOption values in args (such as ThroughDefaults) are applied when
// creating the association.
func (m *ManyManager[T]) UpdateOrCreate(ctx context.Context, defaults Defaults, args ...any) (T, bool, error) {
	var zero T
	if m.core.err != nil {
		return zero, false, m.core.err
	}
	filterArgs, opts := splitManyOptions(args)
	filterArgs, createDefaults := splitCreateDefaults(defaults, filterArgs)
	db, err := m.ownerWriteDB()
	if err != nil {
		return zero, false, err
	}
	var (
		obj     T
		created bool
	)
	err = runInTx(ctx, db, func(txCtx context.Context) error {
		got, isNew, err := m.GetOrCreate(txCtx, createDefaults, append(filterArgs, toAnyOptions(opts)...)...)
		if err != nil {
			return err
		}
		obj, created = got, isNew
		if created {
			return nil
		}
		opts, ok, err := applyUpdateDefaults(txCtx, db, m.core.targetModel, &obj, defaults)
		if err != nil || !ok {
			return err
		}
		return Query[T](db).Save(txCtx, &obj, opts...)
	})
	if err != nil {
		return zero, false, err
	}
	return obj, created, nil
}

// ownerWriteDB returns the database of Create, GetOrCreate and
// UpdateOrCreate, Django's router.db_for_write(self.instance.__class__,
// instance=self.instance). The association runs on the database of a write
// of the through model, as Add.
func (m *ManyManager[T]) ownerWriteDB() (*DB, error) {
	return m.core.db.route(m.core.ownerModel, true, m.core.hints)
}

// splitManyOptions separates ManyOption values from QuerySet filter args.
func splitManyOptions(args []any) (filterArgs []any, opts []ManyOption) {
	for _, a := range args {
		if opt, ok := a.(ManyOption); ok {
			opts = append(opts, opt)
		} else {
			filterArgs = append(filterArgs, a)
		}
	}
	return filterArgs, opts
}

// toAnyOptions wraps opts as []any for forwarding to variadic functions.
func toAnyOptions(opts []ManyOption) []any {
	out := make([]any, len(opts))
	for i, o := range opts {
		out[i] = o
	}
	return out
}

// extractObjKeys extracts the values of the field key, the target key of an
// M2M relation, from saved *T pointers. throughFK is the foreign key of the
// through model to model.
func extractObjKeys[T any](model *Model, key, throughFK *Field, objs []*T) ([]any, error) {
	keys := make([]any, len(objs))
	for i, obj := range objs {
		if obj == nil {
			return nil, fmt.Errorf("orm: M2M operation requires non-nil %s instances", model.Name())
		}
		sv := reflect.ValueOf(obj).Elem()
		val, zero := fieldKey(key, sv)
		switch {
		case key.PrimaryKey && zero:
			return nil, fmt.Errorf("orm: %s instance isn't saved; save it before adding to an M2M relation", model.Name())
		case val == nil:
			return nil, cannotAddNone(model, sv, throughFK)
		}
		keys[i] = val
	}
	return keys, nil
}
