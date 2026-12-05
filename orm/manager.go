package orm

import (
	"fmt"
	"reflect"
)

// Manager is a named starting point for the querysets of model T, Django's
// models.Manager declared on a model. A manager made with a get function
// starts every queryset from that function, Django's get_queryset override:
//
//	var FunPeople = orm.NewManager("fun_people",
//		func(qs *orm.QuerySet[Person]) *orm.QuerySet[Person] {
//			return qs.Filter("fun", true)
//		})
//
// A model lists its managers in Meta.Managers. The related managers of the
// model's relations (RelatedSet, Many and GenericSet) start from its default
// manager, and FK.Fetch, RelatedOne and the prefetch of a forward relation
// from its base manager. Query[T] ignores the managers.
//
// For a manager method, Django's PersonManager.get_fun_people, embed the
// manager in a struct of its own and add the method there.
type Manager[T any] struct {
	name string
	get  func(*QuerySet[T]) *QuerySet[T]
}

// NewManager returns the manager named name of model T. get returns the
// queryset of the manager from every row of T; nil makes a plain manager,
// Django's models.Manager().
func NewManager[T any](name string, get func(*QuerySet[T]) *QuerySet[T]) *Manager[T] {
	return &Manager[T]{name: name, get: get}
}

// Name returns the name of the manager, the attribute name of a Django
// manager.
func (m *Manager[T]) Name() string { return m.name }

// Query starts a new QuerySet of the rows of the manager on db.
func (m *Manager[T]) Query(db *DB) *QuerySet[T] {
	qs := Query[T](db)
	if qs.q.err != nil {
		return qs
	}
	return &QuerySet[T]{q: m.apply(qs.q)}
}

// modelType returns the Go struct type of the model the manager is for.
func (m *Manager[T]) modelType() reflect.Type { return reflect.TypeFor[T]() }

// plain reports a manager without a get function.
func (m *Manager[T]) plain() bool { return m.get == nil }

// apply returns the queryset of the manager that starts from q.
func (m *Manager[T]) apply(q *query) *query {
	if m.get == nil {
		return q
	}
	qs := m.get(&QuerySet[T]{q: q})
	if qs == nil {
		cp := q.clone()
		cp.setErr(fmt.Errorf("orm: manager %q returned no QuerySet", m.name))
		return cp
	}
	return qs.q
}

// AnyManager is a Manager of any model, the element type of Meta.Managers.
type AnyManager interface {
	// Name returns the name of the manager.
	Name() string
	modelType() reflect.Type
	plain() bool
	apply(q *query) *query
}

// plainManager is the manager of a model that declares none, Django's
// automatic objects manager, and the base manager of a model without
// Meta.BaseManager, Django's _base_manager.
type plainManager struct {
	name string
	typ  reflect.Type
}

// Name returns the name of the manager.
func (m plainManager) Name() string { return m.name }

// modelType returns the Go struct type of the model of the manager.
func (m plainManager) modelType() reflect.Type { return m.typ }

// plain reports true: the manager has no get function.
func (plainManager) plain() bool { return true }

// apply returns q unchanged.
func (plainManager) apply(q *query) *query { return q }

// Managers returns the managers of m in declaration order, Django's
// Options.managers. A model without Meta.Managers has one plain manager
// named "objects".
func (m *Model) Managers() []AnyManager {
	if len(m.managers) == 0 {
		return []AnyManager{plainManager{name: "objects", typ: m.goType}}
	}
	return append([]AnyManager(nil), m.managers...)
}

// Manager returns the manager of m named name.
func (m *Model) Manager(name string) (AnyManager, bool) {
	for _, mgr := range m.Managers() {
		if mgr.Name() == name {
			return mgr, true
		}
	}
	return nil, false
}

// DefaultManager returns the default manager of m, Django's
// _default_manager: the manager that Meta.DefaultManager names, or else the
// first manager of Meta.Managers.
func (m *Model) DefaultManager() AnyManager {
	if m.defaultManager != nil {
		return m.defaultManager
	}
	return m.Managers()[0]
}

// BaseManager returns the base manager of m, Django's _base_manager: the
// manager that Meta.BaseManager names, or else a plain manager.
func (m *Model) BaseManager() AnyManager {
	if m.baseManager != nil {
		return m.baseManager
	}
	return plainManager{name: "_base_manager", typ: m.goType}
}

// DefaultQuery starts a new QuerySet for model T from its default manager,
// Django's Model._default_manager.
func DefaultQuery[T any](db *DB) *QuerySet[T] {
	qs := Query[T](db)
	if qs.q.err != nil {
		return qs
	}
	return &QuerySet[T]{q: qs.q.model.DefaultManager().apply(qs.q)}
}

// BaseQuery starts a new QuerySet for model T from its base manager, Django's
// Model._base_manager.
func BaseQuery[T any](db *DB) *QuerySet[T] {
	qs := Query[T](db)
	if qs.q.err != nil {
		return qs
	}
	return &QuerySet[T]{q: qs.q.model.BaseManager().apply(qs.q)}
}

// ManagerQuery starts a new QuerySet for model T from its manager named name,
// Django's Model.<name>. It reaches the managers that a proxy model takes
// from the model it embeds, whose Query method returns rows of that model. A
// name that T has no manager for is reported when the queryset runs.
func ManagerQuery[T any](db *DB, name string) *QuerySet[T] {
	qs := Query[T](db)
	if qs.q.err != nil {
		return qs
	}
	mgr, err := lookupManager(qs.q.model, name)
	if err != nil {
		cp := qs.q.clone()
		cp.setErr(err)
		return &QuerySet[T]{q: cp}
	}
	return &QuerySet[T]{q: mgr.apply(qs.q)}
}

// DefaultQueryModel starts a ModelQuerySet of model m from its default
// manager. It is DefaultQuery[T](db) for code that knows the model only at
// run time.
func DefaultQueryModel(db *DB, m *Model) *ModelQuerySet {
	qs := QueryModel(db, m)
	if qs.q.err != nil {
		return qs
	}
	return &ModelQuerySet{q: m.DefaultManager().apply(qs.q)}
}

// BaseQueryModel starts a ModelQuerySet of model m from its base manager. It
// is BaseQuery[T](db) for code that knows the model only at run time.
func BaseQueryModel(db *DB, m *Model) *ModelQuerySet {
	qs := QueryModel(db, m)
	if qs.q.err != nil {
		return qs
	}
	return &ModelQuerySet{q: m.BaseManager().apply(qs.q)}
}

// managerQuery returns the empty query of model m on db started from the
// manager mgr.
func managerQuery(db *DB, m *Model, mgr AnyManager) *query {
	return mgr.apply(newQuery(db, m))
}

// hintedManagerQuery is managerQuery for a queryset whose routers get
// hints.
func hintedManagerQuery(db *DB, m *Model, mgr AnyManager, hints Hints) *query {
	return mgr.apply(newHintedQuery(db, m, hints))
}

// hasFilters reports whether q restricts the rows, Django's
// Query.has_filters: a Filter or Exclude call, a merge by And, Or or Xor,
// or None.
func (q *query) hasFilters() bool {
	return len(q.filters) > 0 || len(q.merges) > 0 || q.none
}

// lookupManager returns the manager of m named name, or an error that names
// the model, as Django's getattr(model, manager) raises AttributeError.
func lookupManager(m *Model, name string) (AnyManager, error) {
	mgr, ok := m.Manager(name)
	if !ok {
		return nil, fmt.Errorf("orm: %s has no manager named %q", m.Name(), name)
	}
	return mgr, nil
}

// applyManagers validates Meta.Managers, Meta.DefaultManager and
// Meta.BaseManager and stores them on m.
func applyManagers(m *Model, meta Meta) error {
	seen := make(map[string]bool, len(meta.Managers))
	for _, mgr := range meta.Managers {
		if mgr == nil {
			return fmt.Errorf("orm: model %s: Meta.Managers contains a nil manager", m.name)
		}
		name := mgr.Name()
		if name == "" {
			return fmt.Errorf("orm: model %s: a manager in Meta.Managers has no name", m.name)
		}
		if seen[name] {
			return fmt.Errorf("orm: model %s: duplicate manager name %q", m.name, name)
		}
		seen[name] = true
		if mgr.modelType() != m.goType {
			return fmt.Errorf("orm: model %s: manager %q is a manager of %s", m.name, name, mgr.modelType())
		}
	}
	m.managers = append([]AnyManager(nil), meta.Managers...)
	if base := m.proxyFor; base != nil {
		// A proxy model takes the managers of its base whose names it does not
		// declare, and the default manager of the base when it declares no
		// manager, as Django's Options.managers and default_manager do.
		for _, mgr := range base.Managers() {
			if !seen[mgr.Name()] {
				m.managers = append(m.managers, mgr)
			}
		}
		if len(meta.Managers) == 0 {
			m.defaultManager = base.defaultManager
		}
		m.baseManager = base.baseManager
	}
	if meta.DefaultManager != "" {
		mgr, ok := m.Manager(meta.DefaultManager)
		if !ok {
			return fmt.Errorf("orm: model %s: Meta.DefaultManager: no manager named %q", m.name, meta.DefaultManager)
		}
		m.defaultManager = mgr
	}
	if meta.BaseManager != "" {
		mgr, ok := m.Manager(meta.BaseManager)
		if !ok {
			return fmt.Errorf("orm: model %s: Meta.BaseManager: no manager named %q", m.name, meta.BaseManager)
		}
		m.baseManager = mgr
	}
	return nil
}
