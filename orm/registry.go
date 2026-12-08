package orm

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Registry holds all registered model descriptors and is safe for concurrent
// reads after Freeze is called.
type Registry struct {
	models            []*Model
	autoThroughModels []*Model
	byType            map[reflect.Type]*Model
	byLabel           map[string]*Model   // keyed by Model.Label()
	byName            map[string][]*Model // keyed by the bare Go type name
	// swaps holds the values of the settings that Meta.Swappable names, as
	// Swap gives them.
	swaps map[string]string
	// throughBindings are the types that RegisterThrough bound to
	// auto-created through models, which Resolve binds again.
	throughBindings []throughBinding
	// defaultTablespace and defaultIndexTablespace are the tablespaces of
	// SetDefaultTablespaces.
	defaultTablespace      string
	defaultIndexTablespace string
	frozen                 bool
}

// NewRegistry returns an empty, unfrozen Registry.
func NewRegistry() *Registry {
	return &Registry{
		byType:  make(map[reflect.Type]*Model),
		byLabel: make(map[string]*Model),
		byName:  make(map[string][]*Model),
	}
}

// SetDefaultTablespaces sets the tablespace of the table of a model without
// Meta.DBTablespace and the tablespace of an index that neither the index
// nor its only field places, Django's DEFAULT_TABLESPACE and
// DEFAULT_INDEX_TABLESPACE. Django reads them when it defines a model class,
// so they apply to the models registered after the call: call it before
// Register. Empty is no tablespace. A database without Features.Tablespaces,
// such as SQLite, ignores them.
func (r *Registry) SetDefaultTablespaces(table, index string) {
	r.defaultTablespace, r.defaultIndexTablespace = table, index
}

// DefaultTablespaces returns the tablespaces of SetDefaultTablespaces.
func (r *Registry) DefaultTablespaces() (table, index string) {
	return r.defaultTablespace, r.defaultIndexTablespace
}

// Register inspects the struct type pointed to by model, builds a Model
// descriptor, and stores it in the registry without an app label. It is
// RegisterApp with an empty app.
//
// model must be a non-nil pointer to a struct.
// Register returns an error if the registry is frozen, if model is not a
// pointer to a struct, if the model has already been registered, if the
// struct contains tag errors, or if no unambiguous primary key can be
// resolved.
func (r *Registry) Register(model any) (*Model, error) {
	return r.RegisterApp("", model)
}

// RegisterApp is Register for a model that belongs to the app labeled app
// (Django's app_label, e.g. "blog"). The label scopes the model: its registry
// key becomes "<app>.<Name>", so two apps may each declare a model with the same
// Go type name, and its default table name becomes "<app>_<name>" (Django's
// "blog_post") instead of the bare lowercased type name. A Meta().Table override
// still wins. An empty app behaves exactly like Register.
func (r *Registry) RegisterApp(app string, model any) (*Model, error) {
	// Step 1: reject if frozen.
	if r.frozen {
		name := nameOf(model)
		return nil, fmt.Errorf("orm: registry is frozen; cannot register %s", name)
	}

	// Step 2: validate that model is a non-nil pointer to a struct.
	rv := reflect.ValueOf(model)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return nil, fmt.Errorf("orm: Register requires a non-nil pointer to a struct, got %T", model)
	}
	rt := rv.Type()
	st := rt.Elem()
	if st.Kind() != reflect.Struct {
		return nil, fmt.Errorf("orm: Register requires a non-nil pointer to a struct, got %T", model)
	}
	name := structName(st)

	// Step 3: duplicate check. A Go type is registered at most once, and a label
	// ("<app>.<Name>", or the bare name without an app) is unique.
	label := name
	if app != "" {
		label = app + "." + name
	}
	if _, exists := r.byType[st]; exists {
		return nil, fmt.Errorf("orm: model %s already registered", label)
	}
	if err := r.conflict(app, name, st); err != nil {
		return nil, err
	}
	meta, inherited, err := r.modelMeta(name, st, model)
	if err != nil {
		return nil, err
	}
	if meta.Proxy {
		return r.registerProxy(app, label, st, meta)
	}

	// Step 4: collect concrete fields and many-to-many fields, those of the
	// embedded abstract bases included.
	lay, err := r.structFields(name, st)
	if err != nil {
		return nil, err
	}
	var fields []*Field
	var m2mFields []*Field
	var privateFields []*PrivateField
	var genericRels []*GenericRelation
	for _, s := range lay.fields {
		pf, gr, private, err := parsePrivateField(s.sf, s.index)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s: %w", name, err)
		}
		if private {
			privateFields = append(privateFields, pf)
			if gr != nil {
				genericRels = append(genericRels, gr)
			}
			continue
		}
		f, keep, err := parseStructField(s.sf, s.index)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s: %w", name, err)
		}
		if keep {
			if f.Rel != nil && f.Rel.Kind == RelM2M {
				m2mFields = append(m2mFields, f)
			} else {
				fields = append(fields, f)
			}
		}
	}
	defaultRelatedNames(meta.DefaultRelatedName, slices.Concat(fields, m2mFields))
	expandRelatedNames(app, name, slices.Concat(fields, m2mFields), genericRels)
	declared := fields

	// Under multi-table inheritance the model gets the fields of its parents
	// first, then the parent links, as Django's Options.fields lists them.
	// Under diamond inheritance the fields of a common ancestor come once.
	var parentLink *Field
	var mtiParents []mtiParent
	if lay.parent != nil {
		parents := append([]embeddedParent{{model: lay.parent, index: lay.parentIndex, tag: lay.parentTag}}, lay.more...)
		var inherited, inheritedM2M, links []*Field
		var inheritedPrivate []*PrivateField
		var inheritedRels []*GenericRelation
		for i, ep := range parents {
			opts, err := parseParentLinkTag(name, ep.model, ep.tag)
			if err != nil {
				return nil, err
			}
			parentFields, parentM2M, link := inheritParent(ep.model, ep.index, opts)
			defaultRelatedNames(meta.DefaultRelatedName, []*Field{link})
			expandRelatedNames(app, name, []*Field{link}, nil)
			lost, err := clashesWithParent(name, ep.model, ep.index,
				slices.Concat(fields, m2mFields), slices.Concat(parentFields, parentM2M), link)
			if err != nil {
				return nil, err
			}
			hidden := func(f *Field) bool { return lost[f] }
			declared = slices.DeleteFunc(declared, hidden)
			fields = declared
			m2mFields = slices.DeleteFunc(m2mFields, hidden)
			private, rels, err := inheritPrivateFields(name, ep.model, ep.index,
				slices.Concat(fields, m2mFields), privateFields)
			if err != nil {
				return nil, err
			}
			p := mtiParent{link: link, embedded: ep.model, index: ep.index}
			if i == 0 {
				parentLink = link
				inherited, inheritedM2M, links = parentFields, parentM2M, []*Field{link}
				inheritedPrivate, inheritedRels = private, rels
			} else {
				inherited = mergeInherited(inherited, parentFields, func(f *Field) string { return f.Column })
				inheritedM2M = mergeInherited(inheritedM2M, parentM2M, func(f *Field) string { return f.Attr })
				// Django adds no automatic parent link whose name the class
				// has already, and models.E006 reports it.
				if opts.name == "" && slices.ContainsFunc(slices.Concat(inherited, inheritedM2M),
					func(f *Field) bool { return f.Attr == link.Attr }) {
					p.unbound = true
				} else {
					links = append(links, link)
				}
				inheritedPrivate = mergePrivateFields(inheritedPrivate, private)
				inheritedRels = mergeGenericRelations(inheritedRels, rels)
			}
			mtiParents = append(mtiParents, p)
		}
		fields = slices.Concat(inherited, links, fields)
		m2mFields = slices.Concat(inheritedM2M, m2mFields)
		privateFields = slices.Concat(inheritedPrivate, privateFields)
		genericRels = slices.Concat(inheritedRels, genericRels)
	}
	// Of two parents, the fields of different ancestors can share a name, a
	// Go name or a column: the first one wins and models.E005 reports the
	// clash.
	shared := func(f, other *Field) bool {
		return len(mtiParents) > 1 && f.inheritedFrom != nil && other.inheritedFrom != nil
	}

	// Step 5: resolve table name. The default is Django's "<app>_<model>" for a
	// model registered under an app, and the bare lowercased type name otherwise.
	table := strings.ToLower(name)
	if app != "" {
		table = app + "_" + table
	}
	if meta.Table != "" {
		table = meta.Table
	}

	// Step 6: primary key resolution. A model with a parent has the parent
	// link as its primary key unless it declares one.
	var pkField *Field
	var pkCount int
	for _, f := range declared {
		if f.PrimaryKey {
			pkCount++
			pkField = f
		}
	}
	if pkCount > 1 {
		// Two integer pk fields without a type= tag are two AutoFields, which
		// Django refuses before it counts the primary keys.
		autos := 0
		for _, f := range declared {
			if f.PrimaryKey && f.Kind == KindInt && f.Rel == nil && !f.explicitType {
				autos++
			}
		}
		if autos > 1 {
			label := name
			if app != "" {
				label = app + "." + name
			}
			return nil, fmt.Errorf("orm: Model %s can't have more than one auto-generated field.", label) //nolint:revive,staticcheck // Django's message
		}
		return nil, fmt.Errorf("orm: model %s: the model cannot have more than one field with 'primary_key=True'", name) //nolint:revive,staticcheck // Django's message
	}
	if pkCount == 0 && parentLink != nil {
		pkField = parentLink
	}
	if pkField == nil {
		// Auto-promote an integer field named exactly "ID".
		for _, f := range declared {
			if f.Name == "ID" && (f.Kind == KindInt || f.Kind == KindAuto) {
				pkField = f
				break
			}
		}
		if pkField == nil {
			return nil, fmt.Errorf(
				"orm: model %s has no primary key (add an integer ID field or tag a field with pk)",
				name,
			)
		}
	}
	// Promote the pk field. Relation primary keys (O2O) and fields tagged pk
	// with an explicit type= tag keep their declared kind rather than
	// becoming autoincrementing KindAuto columns.
	explicitPK := pkCount == 1 && pkField.explicitType
	pkField.PrimaryKey = true
	if pkField.Kind == KindInt && pkField.Rel == nil && !explicitPK {
		pkField.Kind = KindAuto
	}
	if pkField.Kind == KindAuto && pkField.HasDefault {
		return nil, fmt.Errorf("orm: model %s: primary key %s cannot have a default", name, pkField.Name)
	}

	// Step 7: build lookup maps and check for duplicate column names.
	byName := make(map[string]*Field, len(fields))
	byAttr := make(map[string]*Field, len(fields))
	byColumn := make(map[string]*Field, len(fields))
	// used maps the attribute names and the attnames of the fields to them:
	// a field whose attribute name or attname is the attname of another
	// field clashes with it, as Django's models.E006. Two fields of one
	// attribute name fail below.
	used := make(map[string]*Field, 2*len(fields))
	for _, f := range fields {
		clash := used[f.Attr]
		if clash == nil {
			clash = used[attname(f)]
		}
		if clash != nil && clash.Attr != f.Attr && !shared(f, clash) {
			from := strings.ToLower(label)
			if clash.inheritedFrom != nil {
				from = clash.inheritedFrom.LabelLower()
			}
			return nil, fmt.Errorf("orm: model %s: the field '%s' clashes with the field '%s' from model '%s'", //nolint:revive,staticcheck // Django's message
				name, f.Attr, clash.Attr, from)
		}
		if clash != nil && shared(f, clash) {
			if used[f.Attr] == nil {
				used[f.Attr] = f
			}
			if used[attname(f)] == nil {
				used[attname(f)] = f
			}
		} else {
			used[f.Attr], used[attname(f)] = f, f
		}
		if other, dup := byName[f.Name]; !dup || !shared(f, other) {
			byName[f.Name] = f
		}
		if other, dup := byAttr[f.Attr]; dup {
			if !shared(f, other) {
				return nil, fmt.Errorf("orm: model %s: fields %s and %s share the attribute name %s", name, other.Name, f.Name, f.Attr)
			}
		} else {
			byAttr[f.Attr] = f
		}
		if other, dup := byColumn[f.Column]; dup {
			if !shared(f, other) {
				return nil, fmt.Errorf("orm: model %s has duplicate column %s", name, f.Column)
			}
		} else {
			byColumn[f.Column] = f
		}
	}
	byM2MName := make(map[string]*Field, len(m2mFields))
	byM2MAttr := make(map[string]*Field, len(m2mFields))
	for _, f := range m2mFields {
		if other, dup := byAttr[f.Attr]; dup && !shared(f, other) {
			return nil, fmt.Errorf("orm: model %s: fields %s and %s share the attribute name %s", name, other.Name, f.Name, f.Attr)
		}
		if other, dup := byM2MAttr[f.Attr]; dup {
			if !shared(f, other) {
				return nil, fmt.Errorf("orm: model %s: fields %s and %s share the attribute name %s", name, other.Name, f.Name, f.Attr)
			}
			continue
		}
		byM2MName[f.Name] = f
		byM2MAttr[f.Attr] = f
	}
	for _, pf := range privateFields {
		if other, dup := byAttr[pf.Attr]; dup {
			return nil, fmt.Errorf("orm: model %s: fields %s and %s share the attribute name %s", name, other.Name, pf.Name, pf.Attr)
		}
		if other, dup := byM2MAttr[pf.Attr]; dup {
			return nil, fmt.Errorf("orm: model %s: fields %s and %s share the attribute name %s", name, other.Name, pf.Name, pf.Attr)
		}
	}

	// Apply model-declared field choices (legacy Choices() hook).
	if err := applyWithChoices(name, byName, byAttr, byColumn, model); err != nil {
		return nil, err
	}

	// Step 8: construct and store the Model.
	m := &Model{
		app:        app,
		name:       name,
		table:      table,
		fields:     fields,
		pk:         pkField,
		byName:     byName,
		byAttr:     byAttr,
		byColumn:   byColumn,
		m2mFields:  m2mFields,
		byM2MName:  byM2MName,
		byM2MAttr:  byM2MAttr,
		goType:     st,
		cacheIndex: lay.cacheIndex,
		parentLink: parentLink,
		embedded:   lay.parent,
		embedIndex: lay.parentIndex,
		mtiParents: mtiParents,

		privateFields: privateFields,
		genericRels:   genericRels,

		defaultTablespace:      r.defaultTablespace,
		defaultIndexTablespace: r.defaultIndexTablespace,
	}
	for _, f := range slices.Concat(fields, m2mFields) {
		if f.inheritedFrom == nil {
			f.owner = m
		}
	}
	for _, p := range mtiParents {
		if p.unbound {
			p.link.owner = m
		}
	}
	options := lay.bases
	if !inherited {
		options = append(options, fieldOptions{meta: meta})
	}
	if err := applyModelMeta(m, meta, options); err != nil {
		return nil, err
	}
	if parentLink != nil {
		// A child takes the ordering and the get_latest_by of its parent
		// unless it declares them, as Django's ModelBase.__new__ does.
		if m.ordering == nil {
			m.ordering = lay.parent.ordering
		}
		if m.getLatestBy == nil {
			m.getLatestBy = lay.parent.getLatestBy
		}
		m.buildParts()
	}
	// After the ordering of a parent, which clashes with
	// Meta.OrderWithRespectTo as in Django.
	if err := resolveOrderWrt(m, meta); err != nil {
		return nil, err
	}
	if err := resolveUniqueFor(m); err != nil {
		return nil, err
	}
	m.swapped = r.swappedFor(m)
	r.models = append(r.models, m)
	r.byType[st] = m
	r.byLabel[label] = m
	r.byName[name] = append(r.byName[name], m)
	return m, nil
}

// conflict returns Django's error for a model named name in app when the app
// has a model of another Go type with the same name in any case. The model
// name is the lowercased name that Django keys the models of an app by, and
// that a default table name and GetModel use.
func (r *Registry) conflict(app, name string, st reflect.Type) error {
	for _, m := range r.models {
		if m.app != app || !strings.EqualFold(m.name, name) {
			continue
		}
		where := ""
		if app != "" {
			where = fmt.Sprintf(" in application '%s'", app)
		}
		return fmt.Errorf("orm: Conflicting '%s' models%s: %v and %v", strings.ToLower(name), where, m.goType, st)
	}
	return nil
}

// Models returns the registered models in registration order, without the
// models that Swap swapped out (Django's apps.get_models). The returned slice
// is a copy; the *Model values are read-only.
func (r *Registry) Models() []*Model {
	cp := make([]*Model, 0, len(r.models))
	for _, m := range r.models {
		if m.swapped == "" {
			cp = append(cp, m)
		}
	}
	return cp
}

// Resolve links every relation field to its target model. Call it after all
// models are registered and before Freeze. It returns an error if a relation
// references a model that was never registered. Resolve is idempotent.
func (r *Registry) Resolve() error {
	r.unbindThroughs()
	for _, m := range r.models {
		for _, f := range m.fields {
			if f.Rel == nil {
				continue
			}
			if f.Rel.targetType == nil {
				tm, err := r.modelForTo(m, f)
				if err != nil {
					return err
				}
				f.Rel.Target = tm
			} else {
				tm, ok := r.byType[f.Rel.targetType]
				if !ok {
					return fmt.Errorf(
						"orm: model %s field %s references unregistered model %s",
						m.name, f.Name, f.Rel.targetType,
					)
				}
				f.Rel.Target = tm
			}
			if err := resolveToField(m, f); err != nil {
				return err
			}
		}
	}
	for _, m := range r.models {
		for _, f := range m.fields {
			if f.Rel == nil {
				continue
			}
			root := targetRootKey(f)
			if root != nil && root.Rel != nil {
				return fmt.Errorf("orm: model %s field %s: Cannot resolve output_field: "+
					"its target key is a relation that refers back to it", m.name, f.Name)
			}
			applyFKTargetKind(f, root)
			if err := parseRelationKeys(m, f); err != nil {
				return err
			}
		}
	}
	if err := r.resolveM2MRelations(); err != nil {
		return err
	}
	r.resolveReverseRelations()
	return r.resolvePrivateFields()
}

// resolveToField sets the target key of the relation field f of m from its
// tag to_field=, which names a field of the target by its Go name, attribute
// name or column. A to_field that names the primary key leaves the relation
// on the primary key. The target key must be a concrete field of the table
// of the target: a field that the target inherits from a parent model is
// refused.
func resolveToField(m *Model, f *Field) error {
	f.Rel.targetKey = nil
	if f.Rel.ToField == "" {
		return nil
	}
	tm := f.Rel.Target
	key, ok := resolveMetaField(f.Rel.ToField, tm.byName, tm.byAttr, tm.byColumn)
	if !ok {
		//nolint:revive,staticcheck // Django's message
		return fmt.Errorf("orm: model %s field %s: The to_field '%s' doesn't exist on the related model '%s'.",
			m.name, f.Name, f.Rel.ToField, tm.Label())
	}
	if key.inheritedFrom != nil {
		//nolint:revive,staticcheck // Django's message
		return fmt.Errorf("orm: '%s.%s' refers to field '%s' which is not local to model '%s'.",
			m.Label(), f.Attr, key.Attr, tm.Label())
	}
	if key != tm.PrimaryKey() {
		f.Rel.targetKey = key
	}
	return nil
}

// parseRelationKeys parses the default= tag and the value of the tag
// on_delete=set(<value>) of the relation field f of m as keys of the
// target, the values of its target key. An empty text stands for NULL.
func parseRelationKeys(m *Model, f *Field) error {
	parse := func(option, raw string) (any, error) {
		if raw == "" {
			return nil, nil
		}
		root := targetRootKey(f)
		if root == nil {
			return nil, fmt.Errorf("orm: model %s field %s: %s: model %s has no primary key",
				m.name, f.Name, option, f.Rel.Target.name)
		}
		key, err := parseKey(root, raw, "key of "+f.Rel.Target.name)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s field %s: %s: %w", m.name, f.Name, option, err)
		}
		return key, nil
	}
	if f.HasDefault && f.DefaultFunc == nil {
		key, err := parse("default", f.defaultRaw)
		if err != nil {
			return err
		}
		f.Default = key
	}
	if f.hasDBDefaultRaw {
		if f.dbDefaultRaw == "" {
			return fmt.Errorf("orm: model %s field %s: db_default must not be empty", m.name, f.Name)
		}
		key, err := parse("db_default", f.dbDefaultRaw)
		if err != nil {
			return err
		}
		e := Value(key)
		f.DBDefault = &e
	}
	if f.Rel.hasSetValue {
		key, err := parse("on_delete=set", f.Rel.setRaw)
		if err != nil {
			return err
		}
		f.Rel.setValue = key
	}
	return nil
}

// applyFKTargetKind sets the column kind and type attributes of a foreign
// key or one-to-one field f from its target model's primary key pk, matching
// Django's ForeignKey.db_type / Field.rel_db_type, with the db_type of the
// key, and the collation, as ForeignKey.db_parameters.
func applyFKTargetKind(f, pk *Field) {
	if pk == nil {
		return
	}
	f.Kind = fkKindForPK(pk)
	f.MaxLength = pk.MaxLength
	f.MaxDigits = pk.MaxDigits
	f.DecimalPlaces = pk.DecimalPlaces
	f.DBCollation = pk.DBCollation
	f.DBType = pk.DBType
	f.Protocol = pk.Protocol
	f.UnpackIPv4 = pk.UnpackIPv4
	f.AllowUnicode = pk.AllowUnicode
}

// Freeze marks the registry as read-only. After Freeze, Register will return
// an error.
func (r *Registry) Freeze() { r.frozen = true }

// Get returns the Model registered under name, which is either a label
// ("blog.Post") or a bare Go type name ("Post"). A bare name resolves only when
// exactly one registered model carries it; when two apps declare the same type
// name it is ambiguous and Get reports false, so use the label.
func (r *Registry) Get(name string) (*Model, bool) {
	if m, ok := r.byLabel[name]; ok {
		return m, true
	}
	if ms := r.byName[name]; len(ms) == 1 {
		return ms[0], true
	}
	return nil, false
}

// AppModels returns the models registered under the app labeled app, in
// registration order.
func (r *Registry) AppModels(app string) []*Model {
	var out []*Model
	for _, m := range r.models {
		if m.app == app {
			out = append(out, m)
		}
	}
	return out
}

// ModelOf returns the Model for the concrete type of v: a registered model,
// or the through model that RegisterThrough bound the type to.
// If v is a pointer its element type is used.
// It returns false if no model has been registered for that type.
func (r *Registry) ModelOf(v any) (*Model, bool) {
	t := reflect.TypeOf(v)
	if t == nil {
		return nil, false
	}
	return r.modelOfType(t)
}

// modelOfType is ModelOf for the Go type t of a value.
func (r *Registry) modelOfType(t reflect.Type) (*Model, bool) {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	m, ok := r.byType[t]
	return m, ok
}

// nameOf returns a best-effort string representation of v for error messages.
func nameOf(v any) string {
	if v == nil {
		return "<nil>"
	}
	t := reflect.TypeOf(v)
	if t.Kind() == reflect.Pointer {
		if t.Elem().Kind() == reflect.Struct {
			return structName(t.Elem())
		}
	}
	return fmt.Sprintf("%T", v)
}

// structName returns the name of the struct type t without the type arguments
// of a generic type: an instance of GenericModel[T] is named GenericModel, as
// Django names a model that subclasses typing.Generic after its class.
func structName(t reflect.Type) string {
	name, _, _ := strings.Cut(t.Name(), "[")
	return name
}
