// Package orm provides metadata primitives and query primitives for the Djan-Go-Go ORM.
package orm

import (
	"reflect"
	"slices"
)

// Model is an immutable descriptor for a registered Go struct type.
// All mutation happens during Register; after Freeze the registry and its
// models are read-only by convention (no exported setters exist).
type Model struct {
	app          string
	name         string
	table        string
	fields       []*Field
	pk           *Field
	byName       map[string]*Field
	byAttr       map[string]*Field
	byColumn     map[string]*Field
	goType       reflect.Type
	cacheIndex   []int
	autoCreated  bool
	unmanaged    bool
	tableComment string
	// tablespace is Meta.DBTablespace; defaultTablespace and
	// defaultIndexTablespace are the default tablespaces of the registry
	// when the model was registered.
	tablespace             string
	defaultTablespace      string
	defaultIndexTablespace string
	requiredDBFeatures     []Feature
	requiredDBVendor       string
	m2mFields              []*Field
	byM2MName              map[string]*Field
	byM2MAttr              map[string]*Field
	reverseRels            []*ReverseRelation
	hiddenReverseRels      []*ReverseRelation // hidden reverse relations, for GetFields
	byReverseName          map[string]*ReverseRelation
	byReverseQuery         map[string]*ReverseRelation
	ambiguousReverseName   map[string]bool
	ambiguousReverseQuery  map[string]bool
	privateFields          []*PrivateField
	genericRels            []*GenericRelation
	byGenericQuery         map[string]*GenericRelation
	ordering               []orderTerm
	getLatestBy            []string
	// orderWrt is the field of Meta.OrderWithRespectTo, or orderWrtPrivate
	// the private field it names, and orderField the _order field that
	// holds the order; orderingClash reports that Meta also set an ordering
	// (models.E021).
	orderWrt          *Field
	orderWrtPrivate   *PrivateField
	orderField        *Field
	orderingClash     bool
	selectOnSave      bool
	uniqueTogether    [][]string
	indexes           []Index
	constraints       []Constraint
	verboseName       string
	verboseNamePlural string
	managers          []AnyManager
	defaultManager    AnyManager
	baseManager       AnyManager
	proxyFor          *Model
	concrete          *Model
	// parentLink is the field that links the model to its parent model
	// under multi-table inheritance, or nil.
	parentLink *Field
	// embedded is the model whose struct the struct of the model embeds:
	// the model a proxy model proxies, or the parent model under
	// multi-table inheritance. embedIndex is the index sequence of that
	// struct.
	embedded   *Model
	embedIndex []int
	// mtiParents are the parents of the model under multi-table
	// inheritance in the order of the embedded structs, Django's
	// Options.parents. The first one is the parent of parentLink, embedded
	// and embedIndex.
	mtiParents []mtiParent
	// parts are the tables that hold the fields of a model with parents,
	// the tables of the ancestors first; it is nil for a model of one table.
	parts []tablePart
	// swappable is the setting of Meta.Swappable, and swapped its value
	// when it names another model (see Registry.Swap).
	swappable string
	swapped   string
}

// mtiParent is a parent of a model under multi-table inheritance.
type mtiParent struct {
	// link is the parent link to the parent, link.Rel.Target.
	link *Field
	// embedded is the model whose struct the struct of the child embeds at
	// index: the parent or a proxy of it.
	embedded *Model
	index    []int
	// unbound marks a link that the child does not get, because a field
	// that the child inherits has its name already. Django adds no such
	// automatic parent link and reports models.E006 for it.
	unbound bool
}

// tablePart is the part of a model that one table holds: the table of the
// model itself or of one of its ancestors under multi-table inheritance.
type tablePart struct {
	// model is the model whose table it is.
	model *Model
	// pk is the field of the model whose column is the primary key of the
	// table.
	pk *Field
	// fields are the fields of the model whose columns the table holds, pk
	// included.
	fields []*Field
	// links are the parent links among fields whose struct field is not the
	// one of the key of their parent, with that key. Under diamond
	// inheritance the struct holds two copies of a common ancestor, and the
	// key of the copy that the model reads and writes is copied into them.
	links []keyLink
}

// keyLink is a parent link of a table part with the field that holds the
// key of its parent.
type keyLink struct {
	link, key *Field
}

// tableParts returns the tables that hold the fields of m, the tables of
// its ancestors first and its own last.
func (m *Model) tableParts() []tablePart {
	if m.parts != nil {
		return m.parts
	}
	return []tablePart{{model: m.ConcreteModel(), pk: m.pk, fields: m.fields}}
}

// only returns the fields of fields that are columns of the table of p, in
// their order.
func (p tablePart) only(fields []*Field) []*Field {
	var out []*Field
	for _, f := range fields {
		if slices.Contains(p.fields, f) {
			out = append(out, f)
		}
	}
	return out
}

// nonKey returns the columns of the table of p but its primary key.
func (p tablePart) nonKey() []*Field {
	var out []*Field
	for _, f := range p.fields {
		if f != p.pk && !f.PrimaryKey {
			out = append(out, f)
		}
	}
	return out
}

// ownPart returns the part of m that its own table holds.
func (m *Model) ownPart() tablePart {
	parts := m.tableParts()
	return parts[len(parts)-1]
}

// buildParts sets the table parts of m, a model with a parent link. The
// parts are in the order in which Django's _save_parents saves the tables:
// the ancestors of each parent before the parent, the parents in their order,
// and a common ancestor once.
func (m *Model) buildParts() {
	var chain []*Model
	var visit func(cur *Model)
	visit = func(cur *Model) {
		for _, p := range cur.mtiParents {
			if parent := p.link.Rel.Target; !slices.Contains(chain, parent) {
				visit(parent)
			}
		}
		chain = append(chain, cur)
	}
	visit(m.ConcreteModel())
	m.parts = make([]tablePart, len(chain))
	for i, owner := range chain {
		part := tablePart{model: owner}
		for _, f := range m.fields {
			from := f.inheritedFrom
			if from == nil {
				from = m.ConcreteModel()
			}
			if from != owner {
				continue
			}
			part.fields = append(part.fields, f)
			if f.Column == owner.pk.Column {
				part.pk = f
			}
		}
		for _, f := range part.fields {
			if f.Rel == nil || !f.Rel.ParentLink {
				continue
			}
			if key := m.keyOf(f.Rel.Target); key != f && !slices.Equal(key.Index, f.Index) {
				part.links = append(part.links, keyLink{link: f, key: key})
			}
		}
		m.parts[i] = part
	}
}

// syncParentKeys brings the parent links of the struct v, an instance of m,
// in line with the keys of the parents, as Django's _save_parents does. Under
// diamond inheritance the struct holds two copies of a common ancestor: a key
// that is zero takes the value of a link that is set, and then each link
// takes the value of its key.
func (m *Model) syncParentKeys(v reflect.Value) {
	for _, part := range m.tableParts() {
		for _, kl := range part.links {
			key, link := v.FieldByIndex(kl.key.Index), v.FieldByIndex(kl.link.Index)
			if key.Type() == link.Type() && key.IsZero() && !link.IsZero() {
				key.Set(link)
			}
		}
	}
	for _, part := range m.tableParts() {
		part.syncLinks(v)
	}
}

// syncLinks copies the key of each parent of the links of p into the link,
// in v. The INSERT of the table of a parent sets the key.
func (p tablePart) syncLinks(v reflect.Value) {
	for _, kl := range p.links {
		key, link := v.FieldByIndex(kl.key.Index), v.FieldByIndex(kl.link.Index)
		if key.Type() == link.Type() {
			link.Set(key)
		}
	}
}

// ParentLink returns the field that links m to its parent model under
// multi-table inheritance, Django's OneToOneField with parent_link=True, or
// nil when m has no parent model. Its Rel.Target is the parent model. The
// field reads and writes the primary key of the parent, so it has no struct
// field of its own: its Name is the one of the embedded struct of the
// parent.
func (m *Model) ParentLink() *Field { return m.parentLink }

// ParentLinks returns the parent links of m under multi-table inheritance,
// one for each parent in the order of the embedded structs, Django's
// Options.parents. The first one is ParentLink. Under diamond inheritance a
// later parent whose automatic link has the name of a field that m inherits
// gets no field of m, as in Django, which reports models.E006 for it; its
// link is still listed.
func (m *Model) ParentLinks() []*Field {
	links := make([]*Field, len(m.mtiParents))
	for i, p := range m.mtiParents {
		links[i] = p.link
	}
	return links
}

// hasParentLink reports whether f is one of the parent links of m.
func (m *Model) hasParentLink(f *Field) bool {
	return slices.ContainsFunc(m.mtiParents, func(p mtiParent) bool { return p.link == f })
}

// Parents returns the ancestors of m under multi-table inheritance, Django's
// Options.get_parent_list and Options.all_parents: the parents in their
// order, then the ancestors of each parent, each model once.
func (m *Model) Parents() []*Model {
	var out []*Model
	for _, p := range m.mtiParents {
		if parent := p.link.Rel.Target; !slices.Contains(out, parent) {
			out = append(out, parent)
		}
	}
	for _, p := range m.mtiParents {
		for _, anc := range p.link.Rel.Target.Parents() {
			if !slices.Contains(out, anc) {
				out = append(out, anc)
			}
		}
	}
	return out
}

// LocalFields returns the fields whose columns the table of m holds,
// Django's Options.local_concrete_fields: the fields of m without the ones
// it inherits from its ancestors under multi-table inheritance. It returns a
// copy.
func (m *Model) LocalFields() []*Field { return slices.Clone(m.ownPart().fields) }

// ancestorHops returns the joins from the table of m to the table of its
// ancestor anc along the parent links, as Django's
// Options.get_path_to_parent does. keyed reports that the parent link of m
// holds the primary key of anc, as every model on the way has its parent
// link as its primary key.
func ancestorHops(m, anc *Model) (hops []hop, keyed bool) {
	if m.ConcreteModel() == anc {
		return nil, true
	}
	path := ancestorPath(m, anc)
	if path == nil {
		for link := m.parentLink; link != nil; link = link.Rel.Target.parentLink {
			parent := link.Rel.Target
			hops = append(hops, hop{fromColumn: link.Column, target: parent, toColumn: parent.pk.Column})
		}
		return hops, false
	}
	keyed = true
	for i, link := range path {
		if i > 0 && path[i-1].Rel.Target.pk != link {
			keyed = false
		}
		parent := link.Rel.Target
		hops = append(hops, hop{fromColumn: link.Column, target: parent, toColumn: parent.pk.Column})
	}
	return hops, keyed
}

// ancestorPath returns the parent links from m to anc, a concrete ancestor of
// m under multi-table inheritance, Django's Options.get_base_chain: the link
// to a parent that is anc, else the path through the first parent that
// leads to anc. It returns nil when anc is no ancestor of m.
func ancestorPath(m, anc *Model) []*Field {
	for _, p := range m.mtiParents {
		if !p.unbound && p.link.Rel.Target == anc {
			return []*Field{p.link}
		}
	}
	for _, p := range m.mtiParents {
		if p.unbound {
			continue
		}
		if rest := ancestorPath(p.link.Rel.Target, anc); rest != nil {
			return append([]*Field{p.link}, rest...)
		}
	}
	return nil
}

// structIndex returns the index sequence of the struct of anc within the
// struct of m, where anc is m, a model that m proxies or an ancestor of m,
// and reports whether the struct of m embeds the one of anc. Of two copies
// of the struct of a common ancestor, it returns the one that Go promotes:
// the one nearer to the struct of m, and of two at the same depth the first.
func (m *Model) structIndex(anc *Model) ([]int, bool) {
	if m == anc {
		return nil, true
	}
	var best []int
	found := false
	for _, e := range m.embeds() {
		idx, ok := e.model.structIndex(anc)
		if !ok {
			continue
		}
		if idx = slices.Concat(e.index, idx); !found || len(idx) < len(best) {
			best, found = idx, true
		}
	}
	return best, found
}

// embed is a model whose struct the struct of another model embeds at
// index.
type embed struct {
	model *Model
	index []int
}

// embeds returns the models whose structs the struct of m embeds: the model
// that a proxy proxies, or the parents under multi-table inheritance.
func (m *Model) embeds() []embed {
	if m.proxyFor != nil || len(m.mtiParents) == 0 {
		if m.embedded == nil {
			return nil
		}
		return []embed{{model: m.embedded, index: m.embedIndex}}
	}
	out := make([]embed, len(m.mtiParents))
	for i, p := range m.mtiParents {
		out[i] = embed{model: p.embedded, index: p.index}
	}
	return out
}

// keyOf returns the field of m that holds the primary key of anc: the
// primary key of m, or for an ancestor of m under multi-table inheritance the
// primary key field m inherits from it.
func (m *Model) keyOf(anc *Model) *Field {
	anc = anc.ConcreteModel()
	if m.ConcreteModel() == anc {
		return m.pk
	}
	for _, f := range m.fields {
		if f.inheritedFrom == anc && f.Column == anc.pk.Column {
			return f
		}
	}
	return m.pk
}

// Managed reports whether migrations, the creation of the test tables and
// flush handle the table of m, Django's Options.managed: false for a model
// whose Meta sets Unmanaged, and for the auto-created join table of a
// many-to-many field between two such models.
func (m *Model) Managed() bool { return !m.unmanaged }

// TableComment returns the comment of the table of m (Meta.TableComment,
// Django's Options.db_table_comment), or "".
func (m *Model) TableComment() string { return m.tableComment }

// DBTablespace returns the tablespace that Meta.DBTablespace declares for
// the table of m, or "". Tablespace adds the default of the registry.
func (m *Model) DBTablespace() string { return m.tablespace }

// Tablespace returns the tablespace of the table of m, Django's
// Options.db_tablespace: Meta.DBTablespace, else the default tablespace
// that the registry had when it registered m, else "".
func (m *Model) Tablespace() string {
	if m.tablespace != "" {
		return m.tablespace
	}
	return m.defaultTablespace
}

// IndexTablespace returns the tablespace of an index on fields of m that
// names no tablespace of its own, as Django's schema editor picks it: the
// db_tablespace of the field when the index has one field, else the default
// index tablespace of the registry, else Tablespace. The index of a unique
// column, which CREATE TABLE writes, goes to IndexTablespace of the field.
func (m *Model) IndexTablespace(fields ...*Field) string {
	own := make([]string, len(fields))
	for i, f := range fields {
		own[i] = f.DBTablespace
	}
	return IndexTablespace(own, m.defaultIndexTablespace, m.Tablespace())
}

// RequiredDBFeatures returns the features that a database needs for the
// table of m (Meta.RequiredDBFeatures, Django's
// Options.required_db_features).
func (m *Model) RequiredDBFeatures() []Feature { return slices.Clone(m.requiredDBFeatures) }

// RequiresDBFeature reports whether Meta.RequiredDBFeatures of m names
// feature.
func (m *Model) RequiresDBFeature(feature Feature) bool {
	return slices.Contains(m.requiredDBFeatures, feature)
}

// RequiredDBVendor returns the only backend that gets the table of m
// (Meta.RequiredDBVendor, Django's Options.required_db_vendor), or "".
func (m *Model) RequiredDBVendor() string { return m.requiredDBVendor }

// CanMigrate reports whether a database of the dialect d gets the table of
// m, Django's Options.can_migrate: m is neither a proxy, swapped out nor
// unmanaged, and the database has its RequiredDBVendor and
// RequiredDBFeatures.
func (m *Model) CanMigrate(d Dialect) bool {
	if m.Proxy() || m.swapped != "" || m.unmanaged {
		return false
	}
	return SupportsModel(d, m.requiredDBVendor, m.requiredDBFeatures)
}

// Proxy reports whether m is a proxy model, Django's Options.proxy.
func (m *Model) Proxy() bool { return m.proxyFor != nil }

// ProxyFor returns the model whose struct the proxy model m embeds, Django's
// Options.proxy_for_model, or nil when m is not a proxy model.
func (m *Model) ProxyFor() *Model { return m.proxyFor }

// ConcreteModel returns the model whose table m reads and writes, Django's
// Options.concrete_model: m itself, or for a proxy model the concrete model
// at the end of its chain of proxies.
func (m *Model) ConcreteModel() *Model {
	if m.concrete != nil {
		return m.concrete
	}
	return m
}

// Name returns the Go struct type name (e.g. "Author").
func (m *Model) Name() string { return m.name }

// App returns the label of the app the model was registered under (Django's
// app_label, e.g. "blog"), or "" when it was registered without one.
func (m *Model) App() string { return m.app }

// Label returns the model's registry key: "<app>.<Name>" (e.g. "blog.Post") for
// a model registered under an app, and the bare Name otherwise. It is unique
// within a Registry.
func (m *Model) Label() string {
	if m.app == "" {
		return m.name
	}
	return m.app + "." + m.name
}

// Table returns the database table name.
func (m *Model) Table() string { return m.table }

// Fields returns a shallow copy of the model's field slice.
// Callers may reorder or append to the returned slice without affecting the Model.
// The *Field values themselves must be treated as read-only.
func (m *Model) Fields() []*Field {
	cp := make([]*Field, len(m.fields))
	copy(cp, m.fields)
	return cp
}

// PrimaryKey returns the primary-key field, or nil if none was resolved.
func (m *Model) PrimaryKey() *Field { return m.pk }

// PKOf returns the primary key of instance, a struct of m or a pointer to
// one (Django's obj.pk): an int64 for an integer key, the key of the related
// row for a key that is a relation, else the value of the field. The second
// result is false when the key is unset, as for a row that is not saved, or
// when instance is not an instance of m. The zero value of a key that is no
// auto field, relation or pointer and has no default is a key of its own,
// as Django's IntegerField primary key of 0.
func (m *Model) PKOf(instance any) (any, bool) {
	v := reflect.ValueOf(instance)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if m.pk == nil || v.Kind() != reflect.Struct || v.Type() != m.goType {
		return nil, false
	}
	key, _ := fieldKey(m.pk, v)
	return key, !pkUnset(m.pk, v.FieldByIndex(m.pk.Index))
}

// Relations returns the model's relation fields (those with a non-nil Rel) in
// field-declaration order.
func (m *Model) Relations() []*Field {
	var rels []*Field
	for _, f := range m.fields {
		if f.Rel != nil {
			rels = append(rels, f)
		}
	}
	return rels
}

// FieldByName looks up a field by its Go struct name.
func (m *Model) FieldByName(name string) (*Field, bool) {
	f, ok := m.byName[name]
	return f, ok
}

// FieldByAttr looks up a field by its snake_case attribute name (Field.Attr),
// e.g. "created_at" or, for a foreign key, "author".
func (m *Model) FieldByAttr(attr string) (*Field, bool) {
	f, ok := m.byAttr[attr]
	return f, ok
}

// FieldByColumn looks up a field by its database column name, e.g. "author_id".
func (m *Model) FieldByColumn(column string) (*Field, bool) {
	f, ok := m.byColumn[column]
	return f, ok
}

// Columns returns the database column names in field-declaration order.
func (m *Model) Columns() []string {
	cols := make([]string, len(m.fields))
	for i, f := range m.fields {
		cols[i] = f.Column
	}
	return cols
}

// GoType returns the reflect.Type of the underlying Go struct (not a pointer).
// For an auto-created M2M through model it is the type that
// Registry.RegisterThrough bound, or nil.
func (m *Model) GoType() reflect.Type { return m.goType }

// AutoCreated reports whether m is a synthetic intermediate model generated
// automatically for a many-to-many field without an explicit through= model.
func (m *Model) AutoCreated() bool { return m.autoCreated }

// ManyToMany returns a shallow copy of the forward many-to-many fields
// declared on m, in field-declaration order.
func (m *Model) ManyToMany() []*Field {
	if len(m.m2mFields) == 0 {
		return nil
	}
	cp := make([]*Field, len(m.m2mFields))
	copy(cp, m.m2mFields)
	return cp
}

// ManyToManyField looks up a declared forward many-to-many field on m by its
// snake_case attribute name (e.g. "publications") or Go struct field name
// (e.g. "Publications").
func (m *Model) ManyToManyField(name string) (*Field, bool) {
	if f, ok := m.byM2MAttr[name]; ok {
		return f, true
	}
	f, ok := m.byM2MName[name]
	return f, ok
}
