package orm

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// ReverseRelation describes the reverse side of a forward FK or O2O relation
// attached to its target model by Registry.Resolve.
type ReverseRelation struct {
	// Name is the reverse accessor name on the target model (Django's
	// accessor_name): related_name if set, otherwise "<model>_set" for FK or
	// "<model>" for O2O (with <model> the lowercased source model name).
	Name string
	// QueryName is the lookup name used in Filter, Exclude, OrderBy, Values,
	// and SelectRelated (Django's related_query_name): related_query_name if
	// set, else related_name if set, else the lowercased source model name.
	QueryName string
	// Kind is the forward relation's kind (RelFK or RelO2O).
	Kind RelKind
	// Source is the model that declares the forward relation field.
	Source *Model
	// Field is the forward relation field on Source.
	Field *Field
	// Hidden reports whether reverse access was suppressed with a related_name
	// ending in "+" (e.g. related_name=+ or related_name=hidden+).
	Hidden bool
}

// ReverseRelations returns a shallow copy of the non-hidden reverse relations
// targeting m, in registration and field-declaration order.
func (m *Model) ReverseRelations() []*ReverseRelation {
	cp := make([]*ReverseRelation, len(m.reverseRels))
	copy(cp, m.reverseRels)
	return cp
}

// ReverseRelation looks up a non-hidden reverse relation targeting m by its
// accessor name (e.g. "article_set", "cities", or "restaurant"). It returns
// false when no unique non-hidden reverse relation carries that name.
func (m *Model) ReverseRelation(name string) (*ReverseRelation, bool) {
	if m.ambiguousReverseName[name] {
		return nil, false
	}
	rev, ok := m.byReverseName[name]
	return rev, ok
}

// lookupReverseAccessor looks up a non-hidden reverse relation by accessor
// name and reports whether the name is ambiguous across multiple incoming FKs.
func (m *Model) lookupReverseAccessor(name string) (rev *ReverseRelation, found, ambiguous bool) {
	if m.ambiguousReverseName[name] {
		return nil, false, true
	}
	rev, ok := m.byReverseName[name]
	return rev, ok, false
}

// lookupInheritedReverseAccessor looks up the reverse relation name of m as
// lookupReverseAccessor does, then the ones of the ancestors of m under
// multi-table inheritance in the order of Model.Parents, as a Python
// subclass inherits the descriptors of its parents.
func (m *Model) lookupInheritedReverseAccessor(name string) (rev *ReverseRelation, found, ambiguous bool) {
	for _, cur := range append([]*Model{m}, m.Parents()...) {
		if rev, found, ambiguous = cur.lookupReverseAccessor(name); found || ambiguous {
			return rev, found, ambiguous
		}
	}
	return nil, false, false
}

// reverseOwnerKey reads the key of owner sv, a value of m, that the rows of
// the reverse relation rev point to: the value of the target key of the
// relation, the primary key of m or the field of the tag to_field=, or for a
// relation of an ancestor the field m inherits it as. It reports whether the
// key is unset.
func reverseOwnerKey(m *Model, sv reflect.Value, rev *ReverseRelation) (any, bool) {
	return fieldKey(m.relatedKeyOf(rev.Field.Rel), sv)
}

// relatedKeyOf returns the field of m that holds the value the column of the
// relation rel holds, for a target of rel that is m, a model m proxies or an
// ancestor of m: the field of the tag to_field= of rel, or the primary key,
// as a field of m.
func (m *Model) relatedKeyOf(rel *Relation) *Field {
	key := rel.targetKey
	if key == nil {
		return m.keyOf(rel.Target)
	}
	anc := rel.Target.ConcreteModel()
	for _, f := range m.fields {
		if f.Column != key.Column {
			continue
		}
		if m.ConcreteModel() == anc || f.inheritedFrom == anc {
			return f
		}
	}
	return key
}

// lookupReverseQuery looks up a reverse relation by its query name (Django's
// related_query_name) for use in filter/order/values/select_related paths.
func (m *Model) lookupReverseQuery(name string) (*ReverseRelation, bool) {
	if m.ambiguousReverseQuery[name] {
		return nil, false
	}
	rev, ok := m.byReverseQuery[name]
	return rev, ok
}

// reverseForField returns the non-hidden reverse relation on m that
// corresponds to forward field f, or nil if none exists.
func (m *Model) reverseForField(f *Field) *ReverseRelation {
	for _, rev := range m.reverseRels {
		if rev.Field == f {
			return rev
		}
	}
	return nil
}

// resolveReverseRelations populates reverse relation metadata on every target
// model in r. Existing reverse metadata is cleared first so Resolve remains
// idempotent.
//
// As in Django, whose relation tree holds concrete models only, a relation
// to a proxy model is a reverse relation of the concrete model, and every
// proxy model shares the reverse relations of its concrete model. The fields
// of a proxy model add none.
func (r *Registry) resolveReverseRelations() {
	for _, m := range r.models {
		m.reverseRels = nil
		m.hiddenReverseRels = nil
		m.byReverseName = make(map[string]*ReverseRelation)
		m.byReverseQuery = make(map[string]*ReverseRelation)
		m.ambiguousReverseName = make(map[string]bool)
		m.ambiguousReverseQuery = make(map[string]bool)
	}
	for _, src := range r.models {
		if src.Proxy() || src.swapped != "" {
			// Django's relation tree reads the models of get_models, which
			// leaves the swapped models out.
			continue
		}
		lowerSrc := strings.ToLower(src.name)
		registerReverse := func(f *Field) {
			if f.Rel == nil || f.Rel.Target == nil {
				return
			}
			target := f.Rel.Target.ConcreteModel()
			// Symmetrical self-referential M2M fields expose no reverse accessor
			// or reverse query name, matching Django's hidden internal reverse
			// named "<name>_rel_+".
			if f.Rel.Kind == RelM2M && f.Rel.Symmetrical {
				name := f.Attr + "_rel_+"
				target.hiddenReverseRels = append(target.hiddenReverseRels, &ReverseRelation{
					Name: name, QueryName: name, Kind: RelM2M, Source: src, Field: f, Hidden: true,
				})
				return
			}
			hidden := strings.HasSuffix(f.Rel.RelatedName, "+")

			accessorName := f.Rel.RelatedName
			if accessorName == "" {
				if f.Rel.Kind == RelO2O {
					accessorName = lowerSrc
				} else {
					accessorName = lowerSrc + "_set"
				}
			}
			queryName := f.Rel.RelatedQueryName
			if queryName == "" {
				if f.Rel.RelatedName != "" {
					queryName = f.Rel.RelatedName
				} else {
					queryName = lowerSrc
				}
			}
			// Django names the hidden reverse relation of a many-to-many field
			// "_<app>_<model>_<name>_+", unique per field.
			if hidden && f.Rel.Kind == RelM2M {
				accessorName = "_" + src.app + "_" + lowerSrc + "_" + f.Attr + "_+"
				if f.Rel.RelatedQueryName == "" {
					queryName = accessorName
				}
			}

			rev := &ReverseRelation{
				Name:      accessorName,
				QueryName: queryName,
				Kind:      f.Rel.Kind,
				Source:    src,
				Field:     f,
				Hidden:    hidden,
			}

			if !hidden {
				target.reverseRels = append(target.reverseRels, rev)
				if _, dup := target.byReverseName[accessorName]; dup || target.ambiguousReverseName[accessorName] {
					delete(target.byReverseName, accessorName)
					target.ambiguousReverseName[accessorName] = true
				} else {
					target.byReverseName[accessorName] = rev
				}
			} else {
				target.hiddenReverseRels = append(target.hiddenReverseRels, rev)
			}

			if !hidden || f.Rel.RelatedQueryName != "" {
				if _, dup := target.byReverseQuery[queryName]; dup || target.ambiguousReverseQuery[queryName] {
					delete(target.byReverseQuery, queryName)
					target.ambiguousReverseQuery[queryName] = true
				} else {
					target.byReverseQuery[queryName] = rev
				}
			}
		}
		// An inherited field is a reverse relation of the parent that
		// declares it.
		for _, f := range src.fields {
			if f.inheritedFrom == nil {
				registerReverse(f)
			}
		}
		for _, f := range src.m2mFields {
			if f.inheritedFrom == nil {
				registerReverse(f)
			}
		}
	}
	// The foreign keys of an auto-created join table are hidden reverse
	// relations named "<join model>+", as Django names them.
	for _, through := range r.autoThroughModels {
		for _, f := range through.fields {
			if f.Rel == nil || f.Rel.Target == nil {
				continue
			}
			target := f.Rel.Target.ConcreteModel()
			target.hiddenReverseRels = append(target.hiddenReverseRels, &ReverseRelation{
				Name: through.name + "+", QueryName: through.name + "+", Kind: RelFK,
				Source: through, Field: f, Hidden: true,
			})
		}
	}
	for _, m := range r.models {
		if c := m.ConcreteModel(); c != m {
			m.reverseRels = c.reverseRels
			m.hiddenReverseRels = c.hiddenReverseRels
			m.byReverseName = c.byReverseName
			m.byReverseQuery = c.byReverseQuery
			m.ambiguousReverseName = c.ambiguousReverseName
			m.ambiguousReverseQuery = c.ambiguousReverseQuery
		}
	}
}

// inspectOwner resolves owner (a struct value or non-nil pointer to a struct)
// to its registered *Model, struct reflect.Value, and pointer reflect.Value
// (invalid when owner was passed by value).
func inspectOwner(reg *Registry, owner any) (*Model, reflect.Value, reflect.Value, error) {
	if owner == nil {
		return nil, reflect.Value{}, reflect.Value{}, fmt.Errorf("orm: related owner must not be nil")
	}
	rv := reflect.ValueOf(owner)
	var ptrVal reflect.Value
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, reflect.Value{}, reflect.Value{}, fmt.Errorf("orm: related owner must not be a nil pointer")
		}
		ptrVal = rv
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil, reflect.Value{}, reflect.Value{}, fmt.Errorf("orm: related owner must be a model struct or pointer, got %T", owner)
	}
	m, ok := reg.ModelOf(owner)
	if !ok {
		return nil, reflect.Value{}, reflect.Value{}, fmt.Errorf("orm: no model registered for %T", owner)
	}
	return m, rv, ptrVal, nil
}

// lookupReverseForChild finds the reverse relation name on ownerModel and
// verifies that its kind matches wantKind (when non-zero) and its source model
// matches Child.
func lookupReverseForChild[Child any](ownerModel *Model, name string, wantKind RelKind) (*ReverseRelation, error) {
	rev, found, ambiguous := ownerModel.lookupInheritedReverseAccessor(name)
	if ambiguous {
		return nil, fmt.Errorf("orm: reverse relation %s.%s is ambiguous; set related_name to disambiguate", ownerModel.Name(), name)
	}
	if !found {
		return nil, &FieldError{
			Model:   ownerModel.Name(),
			Message: "cannot resolve reverse relation '" + name + "'",
		}
	}
	if wantKind != RelNone && rev.Kind != wantKind {
		return nil, fmt.Errorf("orm: reverse relation %s.%s has kind %d, want %d", ownerModel.Name(), name, rev.Kind, wantKind)
	}
	childType := reflect.TypeFor[Child]()
	if childType != rev.Source.goType {
		return nil, fmt.Errorf("orm: reverse relation %s.%s targets %s, got %s", ownerModel.Name(), name, rev.Source.Name(), childType)
	}
	return rev, nil
}

// Related returns a QuerySet of Child rows related to owner via the reverse
// FK relation, forward/reverse M2M relation or generic relation named name
// (the field attribute, related_name tag, or "<child>_set" by default). The
// related_query_name of a generic relation names the rows of the model that
// declares it whose relation holds owner.
//
// owner may be a model struct value or pointer. Any lookup error (unknown or
// hidden relation name, wrong Child type, or an unsaved owner with a zero
// primary key) is recorded on the returned QuerySet and reported when it runs.
func Related[Child any](db *DB, owner any, name string) *QuerySet[Child] {
	if owner != nil {
		if ownerModel, ok := db.Registry().ModelOf(owner); ok {
			if _, isM2M := ownerModel.ManyToManyField(name); isM2M {
				return Many[Child](db, owner, name).QuerySet()
			}
			if rev, found, _ := ownerModel.lookupInheritedReverseAccessor(name); found && rev.Kind == RelM2M {
				return Many[Child](db, owner, name).QuerySet()
			}
			if _, isGeneric := ownerModel.GenericRelation(name); isGeneric {
				return GenericSet[Child](db, owner, name).QuerySet()
			}
			if gr, ok := ownerModel.byGenericQuery[name]; ok {
				return genericOwners[Child](db, owner, gr)
			}
		}
	}
	return RelatedSet[Child](db, owner, name).QuerySet()
}

// RelatedManager manages the reverse foreign-key set of Child rows belonging
// to one owner instance, mirroring Django's RelatedManager (all, filter,
// create, add, remove, clear, set). Construct one with RelatedSet. It reads
// and removes the rows of the default manager of Child; WithManager picks
// another manager.
//
// On a handle made by Routing, each queryset of the manager asks the routers
// for the database of Child with the hint "instance", the owner, as Django's
// related managers add the hint to their querysets. Create, GetOrCreate,
// UpdateOrCreate, Add, Remove, Clear and Set run on the database that the
// routers choose for a write of Child with that hint.
type RelatedManager[Child any] struct {
	db         *DB
	hints      Hints
	ownerModel *Model
	ownerVal   reflect.Value
	ownerPtr   reflect.Value
	// ownerPK is the key of the owner that the rows of the relation hold:
	// its primary key, or the value of the field of the tag to_field=.
	ownerPK any
	// keyErr is the error of a write when the owner has no value for the
	// field of the tag to_field=; reads then return no rows.
	keyErr  error
	rev     *ReverseRelation
	manager AnyManager
	// named reports a manager that WithManager picked, which never reads
	// the result that PrefetchRelated cached through the default manager.
	named bool
	err   error
}

// RelatedSet returns a RelatedManager for the reverse foreign-key relation
// named name on owner (the related_name tag, or "<child>_set" by default).
func RelatedSet[Child any](db *DB, owner any, name string) *RelatedManager[Child] {
	mgr := &RelatedManager[Child]{db: db, hints: Hints{"instance": owner}}
	ownerModel, ownerVal, ownerPtr, err := inspectOwner(db.Registry(), owner)
	if err != nil {
		mgr.err = err
		return mgr
	}
	rev, err := lookupReverseForChild[Child](ownerModel, name, RelNone)
	if err != nil {
		mgr.err = err
		return mgr
	}
	// Django requires the primary key even of a relation with to_field=.
	if _, zero := fieldKey(ownerModel.keyOf(rev.Field.Rel.Target), ownerVal); zero {
		mgr.err = fmt.Errorf(
			"orm: '%s' instance needs to have a primary key value before this relationship can be used",
			ownerModel.Name(),
		)
		return mgr
	}
	key, zero := reverseOwnerKey(ownerModel, ownerVal, rev)
	if zero {
		mgr.keyErr = fmt.Errorf(
			"orm: \"<%s: %s>\" needs to have a value for field \"%s\" before this relationship can be used",
			ownerModel.Name(), Label(ownerModel, ownerVal.Interface()), rev.Field.Rel.TargetKey().Attr,
		)
	}
	mgr.ownerModel = ownerModel
	mgr.ownerVal = ownerVal
	if ownerPtr.IsValid() {
		mgr.ownerPtr = ownerAs(ownerModel, ownerPtr, rev.Field.Rel.Target)
	}
	mgr.ownerPK = key
	mgr.rev = rev
	mgr.manager = rev.Source.DefaultManager()
	return mgr
}

// WithManager returns a copy of m that starts from the manager of Child
// named name instead of the default manager, Django's
// owner.<relation>(manager=name).
func (m *RelatedManager[Child]) WithManager(name string) *RelatedManager[Child] {
	cp := *m
	if cp.err == nil {
		cp.manager, cp.err = lookupManager(m.rev.Source, name)
		cp.named = true
	}
	return &cp
}

// managerSet returns every row of the manager of m, not only the rows of the
// owner.
func (m *RelatedManager[Child]) managerSet() *QuerySet[Child] {
	return m.managerSetOn(m.db)
}

// managerSetOn is managerSet on db, Django's using(db) of a related manager.
func (m *RelatedManager[Child]) managerSetOn(db *DB) *QuerySet[Child] {
	return &QuerySet[Child]{q: hintedManagerQuery(db, m.rev.Source, m.manager, m.hints)}
}

// writeDB returns the database of a write through m, Django's
// router.db_for_write(self.model, instance=self.instance).
func (m *RelatedManager[Child]) writeDB() (*DB, error) {
	return m.db.route(m.rev.Source, true, m.hints)
}

// clearPrefetch removes any cached prefetch result for this relation on the
// manager's owner instance.
func (m *RelatedManager[Child]) clearPrefetch() {
	if m.ownerModel != nil && m.rev != nil && m.ownerVal.IsValid() {
		clearPrefetchListCache(m.ownerModel, m.ownerVal, m.rev.Name)
	}
}

// QuerySet returns a QuerySet restricted to Child rows pointing to the owner.
// When the owner has a prefetched result cached for this relation, terminal
// reads on the returned QuerySet (All, Count, Exists, First, Last) read from
// the cache without querying; any further chaining (Filter, Exclude, OrderBy,
// etc.) clears the cache and queries the database.
func (m *RelatedManager[Child]) QuerySet() *QuerySet[Child] {
	if m.err != nil {
		var zero Child
		model, _ := m.db.Registry().ModelOf(zero)
		q := newQuery(m.db, model)
		q.setErr(m.err)
		return &QuerySet[Child]{q: q}
	}
	if m.keyErr != nil {
		return m.managerSet().None()
	}
	qs := m.managerSet().Filter(attname(m.rev.Field), m.ownerPK)
	if m.ownerPtr.IsValid() {
		qs.q.known = knownObjects{{field: m.rev.Field, key: m.ownerPK, ptr: m.ownerPtr}}
	}
	if m.named {
		return qs
	}
	if items, _, ok := getPrefetchListCache(m.ownerModel, m.ownerVal, m.rev.Name); ok {
		qs.q.prefetchedList = items
	}
	return qs
}

// knownRelated is an object that the rows of a query relate to through
// field, Django's _known_related_objects of a reverse manager. A loaded row
// whose field holds key gets ptr as its loaded object, so reading the
// relation runs no query and returns the object the manager came from.
type knownRelated struct {
	field *Field
	key   any
	ptr   reflect.Value
}

// sameKey reports whether k is the object of field with key.
func (k *knownRelated) sameKey(field *Field, key any) bool {
	return k.field == field && sameKeyValue(key, k.key)
}

// knownObjects are the objects that the rows of a query relate to, Django's
// _known_related_objects. And, Or and Xor merge those of both querysets, so
// a field can have an object for each of several keys.
type knownObjects []knownRelated

// apply sets the known objects on row, a value of the model of their fields.
func (ks knownObjects) apply(row reflect.Value) {
	for i := range ks {
		ks[i].apply(row)
	}
}

// merged returns the known objects of ks and other. An object of other
// replaces the one of ks with the same field and key, as Django's
// _merge_known_related_objects updates the objects of each field.
func (ks knownObjects) merged(other knownObjects) knownObjects {
	if len(other) == 0 {
		return ks
	}
	out := make(knownObjects, 0, len(ks)+len(other))
	for _, k := range ks {
		if !slices.ContainsFunc(other, func(o knownRelated) bool { return o.sameKey(k.field, k.key) }) {
			out = append(out, k)
		}
	}
	return append(out, other...)
}

// apply sets the known object on row, a value of the model of the field,
// when the field holds the key and has no loaded object yet, such as one
// that SelectRelated or another known object loaded.
func (k *knownRelated) apply(row reflect.Value) {
	if isForwardLoaded(row, k.field) {
		return
	}
	key, ok := extractForwardFKKey(row, k.field)
	if !ok || !k.sameKey(k.field, key) {
		return
	}
	setForwardObject(row, k.field, k.ptr, k.key)
}

// All returns every Child row belonging to the owner.
func (m *RelatedManager[Child]) All(ctx context.Context) ([]Child, error) {
	return m.QuerySet().All(ctx)
}

// Filter returns a QuerySet of related Child rows further restricted by args.
func (m *RelatedManager[Child]) Filter(args ...any) *QuerySet[Child] {
	return m.QuerySet().Filter(args...)
}

// Exclude returns a QuerySet of related Child rows excluding rows matching args.
func (m *RelatedManager[Child]) Exclude(args ...any) *QuerySet[Child] {
	return m.QuerySet().Exclude(args...)
}

// OrderBy returns a QuerySet of related Child rows ordered by terms; see
// QuerySet.OrderBy.
func (m *RelatedManager[Child]) OrderBy(terms ...any) *QuerySet[Child] {
	return m.QuerySet().OrderBy(terms...)
}

// Get returns the single related Child row matching args.
func (m *RelatedManager[Child]) Get(ctx context.Context, args ...any) (Child, error) {
	return m.QuerySet().Get(ctx, args...)
}

// First returns the first related Child row.
func (m *RelatedManager[Child]) First(ctx context.Context) (Child, error) {
	return m.QuerySet().First(ctx)
}

// Count returns the number of related Child rows.
func (m *RelatedManager[Child]) Count(ctx context.Context) (int64, error) {
	return m.QuerySet().Count(ctx)
}

// Exists reports whether any related Child row exists.
func (m *RelatedManager[Child]) Exists(ctx context.Context) (bool, error) {
	return m.QuerySet().Exists(ctx)
}

// writeErr returns the error of a write through m: the error of its
// construction, or that the owner has no value for the field of the tag
// to_field=.
func (m *RelatedManager[Child]) writeErr() error {
	if m.err != nil {
		return m.err
	}
	return m.keyErr
}

// owner returns the owner of m, a pointer to it when the related manager
// got one.
func (m *RelatedManager[Child]) owner() any {
	if m.ownerVal.CanAddr() {
		return m.ownerVal.Addr().Interface()
	}
	return m.ownerVal.Interface()
}

// allowRelation asks the routers of the database whether each of objs can
// hold the owner, as Django's assignment of the foreign key of an object
// asks router.allow_relation with the owner first. As that assignment, it
// first gives an unsaved object and an unsaved owner the database of a
// write next to the other.
func (m *RelatedManager[Child]) allowRelation(objs []*Child) error {
	router := m.db.Router()
	owner := m.owner()
	for _, obj := range objs {
		if obj == nil {
			continue
		}
		assignStateDB(m.rev.Source, obj, router.DBForWrite(m.rev.Source, Hints{"instance": owner}))
		assignStateDB(m.ownerModel, owner, router.DBForWrite(m.ownerModel, Hints{"instance": obj}))
		if !router.AllowRelation(owner, obj, nil) {
			return fmt.Errorf("orm: Cannot assign \"<%s: %s>\": the current database router prevents this relation.", m.ownerModel.Name(), Label(m.ownerModel, owner)) //nolint:revive,staticcheck // The texts are Django's messages.
		}
	}
	return nil
}

// Create sets obj's foreign key to the owner and inserts obj. It returns an
// error when the routers do not allow the relation; see
// ConnectionRouter.AllowRelation.
func (m *RelatedManager[Child]) Create(ctx context.Context, obj *Child) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	if obj == nil {
		return fmt.Errorf("orm: related Create requires a non-nil object")
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	if err := m.allowRelation([]*Child{obj}); err != nil {
		return err
	}
	elem := reflect.ValueOf(obj).Elem()
	if m.ownerPtr.IsValid() {
		setForwardObject(elem, m.rev.Field, m.ownerPtr, m.ownerPK)
	} else {
		setForwardKey(elem, m.rev.Field, m.ownerPK)
	}
	if err := Query[Child](db).Create(ctx, obj); err != nil {
		return err
	}
	m.clearPrefetch()
	return nil
}

// GetOrCreate returns the related Child row matching args, or creates it with
// its foreign key set to the owner, like Django's get_or_create() on a
// related manager. It works as QuerySet.GetOrCreate.
func (m *RelatedManager[Child]) GetOrCreate(ctx context.Context, defaults Defaults, args ...any) (Child, bool, error) {
	if err := m.writeErr(); err != nil {
		var zero Child
		return zero, false, err
	}
	db, err := m.writeDB()
	if err != nil {
		var zero Child
		return zero, false, err
	}
	m.clearPrefetch()
	return m.managerSetOn(db).GetOrCreate(ctx, defaults, m.ownerArgs(args)...)
}

// UpdateOrCreate updates the related Child row matching args with defaults,
// or creates it with its foreign key set to the owner, like Django's
// update_or_create() on a related manager. It works as
// QuerySet.UpdateOrCreate, CreateDefaults included.
func (m *RelatedManager[Child]) UpdateOrCreate(ctx context.Context, defaults Defaults, args ...any) (Child, bool, error) {
	if err := m.writeErr(); err != nil {
		var zero Child
		return zero, false, err
	}
	db, err := m.writeDB()
	if err != nil {
		var zero Child
		return zero, false, err
	}
	m.clearPrefetch()
	return m.managerSetOn(db).UpdateOrCreate(ctx, defaults, m.ownerArgs(args)...)
}

// ownerArgs returns the conditions args followed by the condition on the
// foreign key to the owner, which also sets the key of a created row. The
// caller's slice is left unchanged.
func (m *RelatedManager[Child]) ownerArgs(args []any) []any {
	return append(slices.Clip(args), m.rev.Field.Attr, m.ownerPK)
}

// Add associates saved Child objects with the owner in a single UPDATE, like
// Django's RelatedManager.add(bulk=True). Passing an unsaved object (zero
// primary key, or one that records that it is not saved or is in another
// database, see State) returns an error; use AddSave or save the object
// first. So does an object that the routers do not allow to hold the owner.
func (m *RelatedManager[Child]) Add(ctx context.Context, objs ...*Child) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	if len(objs) == 0 {
		return nil
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	if err := m.allowRelation(objs); err != nil {
		return err
	}
	pks, err := collectSavedPKs(m.rev.Source, objs)
	if err != nil {
		return err
	}
	if err := checkAddSaved(m.rev.Source, objs, db.Alias()); err != nil {
		return err
	}
	base := &QuerySet[Child]{q: managerQuery(db, m.rev.Source, m.rev.Source.BaseManager())}
	if _, err := base.Filter("pk__in", pks).Update(ctx, attname(m.rev.Field), m.ownerPK); err != nil {
		return err
	}
	for _, obj := range objs {
		elem := reflect.ValueOf(obj).Elem()
		if m.ownerPtr.IsValid() {
			setForwardObject(elem, m.rev.Field, m.ownerPtr, m.ownerPK)
		} else {
			setForwardKey(elem, m.rev.Field, m.ownerPK)
		}
	}
	m.clearPrefetch()
	return nil
}

// AddSave associates each Child object with the owner and saves it
// individually, allowing unsaved objects (Django's add(..., bulk=False)).
// It saves none when the routers do not allow one of the relations.
func (m *RelatedManager[Child]) AddSave(ctx context.Context, objs ...*Child) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	if err := m.allowRelation(objs); err != nil {
		return err
	}
	// As Django, the saves run in a transaction on the database of the
	// write, and each save asks the routers for the database of its object.
	err = db.Atomic(ctx, func(txCtx context.Context) error {
		for _, obj := range objs {
			if obj == nil {
				return fmt.Errorf("orm: related AddSave requires non-nil objects")
			}
			elem := reflect.ValueOf(obj).Elem()
			if m.ownerPtr.IsValid() {
				setForwardObject(elem, m.rev.Field, m.ownerPtr, m.ownerPK)
			} else {
				setForwardKey(elem, m.rev.Field, m.ownerPK)
			}
			if err := Query[Child](m.db).Save(txCtx, obj); err != nil {
				return err
			}
		}
		return nil
	}, WithoutSavepoint())
	if err != nil {
		return err
	}
	if len(objs) > 0 {
		m.clearPrefetch()
	}
	return nil
}

// Remove disassociates the given Child objects from the owner by setting their
// foreign key to NULL. It returns an error when the foreign key is not
// nullable, and an error matching ErrDoesNotExist when an object does not
// hold the owner, as Django's remove() reads the key of each object. Only
// the rows of the manager are removed: Remove through a manager that filters
// rows leaves the other rows in place.
func (m *RelatedManager[Child]) Remove(ctx context.Context, objs ...*Child) error {
	return m.RemoveWith(ctx, objs)
}

// RemoveWith is Remove with options. Bulk(false) saves each row with its
// foreign key set to NULL instead of running one UPDATE, Django's
// remove(..., bulk=False), so that the save signals fire for each row.
func (m *RelatedManager[Child]) RemoveWith(ctx context.Context, objs []*Child, opts ...ManyOption) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	if !m.rev.Field.Null {
		return fmt.Errorf("orm: cannot remove from non-nullable foreign key %s.%s", m.rev.Source.Name(), m.rev.Field.Attr)
	}
	if len(objs) == 0 {
		return nil
	}
	if err := m.checkRelated(objs); err != nil {
		return err
	}
	pks, err := collectSavedPKs(m.rev.Source, objs)
	if err != nil {
		return err
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	qs := m.managerSetOn(db).Filter(attname(m.rev.Field), m.ownerPK, "pk__in", pks)
	removed, err := m.detach(ctx, db, qs, parseManyConfig(opts), pks)
	if err != nil {
		return err
	}
	pkField := m.rev.Source.PrimaryKey()
	gone := make(map[any]bool, len(removed))
	for _, pk := range removed {
		gone[normalizePK(pkField, pk)] = true
	}
	for i, obj := range objs {
		if gone[normalizePK(pkField, pks[i])] {
			setForwardKey(reflect.ValueOf(obj).Elem(), m.rev.Field, nil)
		}
	}
	return nil
}

// checkRelated returns an error matching ErrDoesNotExist for the first of
// objs whose foreign key does not hold the owner (Django's "<obj> is not
// related to <owner>.").
func (m *RelatedManager[Child]) checkRelated(objs []*Child) error {
	want := normalizeKeyValue(m.ownerPK)
	for _, obj := range objs {
		if obj == nil {
			continue
		}
		elem := reflect.ValueOf(obj).Elem()
		if rel, ok := elem.FieldByIndex(m.rev.Field.Index).Interface().(relationObject); ok && normalizeKeyValue(rel.Key()) == want {
			continue
		}
		return &lookupError{
			msg: fmt.Sprintf("orm: <%s: %s> is not related to <%s: %s>.",
				m.rev.Source.Name(), Label(m.rev.Source, obj),
				m.ownerModel.Name(), Label(m.ownerModel, m.ownerVal.Interface())),
			sentinel: ErrDoesNotExist,
		}
	}
	return nil
}

// Clear disassociates all Child rows belonging to the owner by setting their
// foreign key to NULL. It returns an error when the foreign key is not
// nullable. Only the rows of the manager are cleared.
func (m *RelatedManager[Child]) Clear(ctx context.Context) error {
	return m.ClearWith(ctx)
}

// ClearWith is Clear with options. Bulk(false) saves each row with its
// foreign key set to NULL instead of running one UPDATE, Django's
// clear(bulk=False).
func (m *RelatedManager[Child]) ClearWith(ctx context.Context, opts ...ManyOption) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	if !m.rev.Field.Null {
		return fmt.Errorf("orm: cannot clear non-nullable foreign key %s.%s", m.rev.Source.Name(), m.rev.Field.Attr)
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	_, err = m.detach(ctx, db, m.managerSetOn(db).Filter(attname(m.rev.Field), m.ownerPK), parseManyConfig(opts), nil)
	return err
}

// detach sets the foreign key of the rows of qs, a queryset on db, to NULL,
// Django's RelatedManager._clear, and returns the primary keys of those
// rows. A plain manager runs one UPDATE and returns pks unchanged. A manager
// that changes the queryset first reads the keys of its rows, and
// cfg.noBulk saves each row instead.
func (m *RelatedManager[Child]) detach(ctx context.Context, db *DB, qs *QuerySet[Child], cfg manyConfig, pks []any) ([]any, error) {
	defer m.clearPrefetch()
	if cfg.noBulk {
		var keys []any
		err := db.Atomic(ctx, func(txCtx context.Context) error {
			rows, err := qs.All(txCtx)
			if err != nil {
				return err
			}
			for i := range rows {
				elem := reflect.ValueOf(&rows[i]).Elem()
				setForwardKey(elem, m.rev.Field, nil)
				if err := Query[Child](m.db).Save(txCtx, &rows[i], UpdateFields(m.rev.Field.Attr)); err != nil {
					return err
				}
				keys = append(keys, elem.FieldByIndex(m.rev.Source.PrimaryKey().Index).Interface())
			}
			return nil
		}, WithoutSavepoint())
		return keys, err
	}
	if !m.manager.plain() {
		keys, err := qs.q.pks(ctx)
		if err != nil || len(keys) == 0 {
			return nil, err
		}
		pks, qs = keys, Query[Child](db).Filter("pk__in", keys)
	}
	if _, err := qs.Update(ctx, attname(m.rev.Field), nil); err != nil {
		return nil, err
	}
	return pks, nil
}

// Set replaces the set of Child objects associated with the owner, matching
// Django's RelatedManager.set(). For a nullable foreign key, existing members
// not in objs have their foreign key set to NULL before objs are added. For a
// non-nullable foreign key, existing members cannot be nulled and remain while
// objs are moved to the owner.
//
// SetClear() first clears every member, as Django's set(..., clear=True).
// Bulk(false) saves each row instead of running one UPDATE, as Django's
// set(..., bulk=False): a cleared or removed row is saved with its foreign
// key set to NULL, and an added object goes through AddSave.
func (m *RelatedManager[Child]) Set(ctx context.Context, objs []*Child, opts ...ManyOption) error {
	if err := m.writeErr(); err != nil {
		return err
	}
	if err := m.allowRelation(objs); err != nil {
		return err
	}
	cfg := parseManyConfig(opts)
	add := m.Add
	if cfg.noBulk {
		add = m.AddSave
	}
	var pks []any
	if !cfg.clear {
		var err error
		if pks, err = collectSavedPKs(m.rev.Source, objs); err != nil {
			return err
		}
	}
	db, err := m.writeDB()
	if err != nil {
		return err
	}
	err = db.Atomic(ctx, func(txCtx context.Context) error {
		if m.rev.Field.Null {
			qs := m.managerSetOn(db).Filter(attname(m.rev.Field), m.ownerPK)
			if len(pks) > 0 {
				qs = qs.Exclude("pk__in", pks)
			}
			if _, err := m.detach(txCtx, db, qs, cfg, nil); err != nil {
				return err
			}
		}
		if len(objs) > 0 {
			return add(txCtx, objs...)
		}
		return nil
	}, WithoutSavepoint())
	if err != nil {
		return err
	}
	m.clearPrefetch()
	return nil
}

// collectSavedPKs extracts the primary keys of objs and errors if any element
// is nil or unsaved (zero primary key).
func collectSavedPKs[Child any](model *Model, objs []*Child) ([]any, error) {
	pks := make([]any, len(objs))
	for i, obj := range objs {
		if obj == nil {
			return nil, fmt.Errorf("orm: related operation requires non-nil %s instances", model.Name())
		}
		pk, zero, err := extractModelPK(model, reflect.ValueOf(obj).Elem())
		if err != nil {
			return nil, err
		}
		if zero {
			return nil, unsavedAddError(model, obj)
		}
		pks[i] = pk
	}
	return pks, nil
}

// unsavedAddError is Django's error of add(bulk=True) for obj, an instance of
// model that is not saved; AddSave is Go's bulk=False.
func unsavedAddError(model *Model, obj any) error {
	return fmt.Errorf("orm: <%s: %s> instance isn't saved. Use AddSave or save the object first.", model.Name(), Label(model, obj)) //nolint:revive,staticcheck // Django's message
}

// checkAddSaved returns the error of add(bulk=True) for the first of objs
// that records that it is not saved or that it is in another database than
// db, as Django's add checks _state.adding and _state.db.
func checkAddSaved[Child any](model *Model, objs []*Child, db string) error {
	for _, obj := range objs {
		if s, ok := State(obj); ok && (s.Adding || s.DB != db) {
			return unsavedAddError(model, obj)
		}
	}
	return nil
}
