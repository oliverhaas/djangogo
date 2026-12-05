package migrations

import (
	"fmt"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/orm"
)

// FieldState is the snapshot of one model field as a migration records it. It
// carries what decides the database column and the default used for existing
// rows. Options that only affect forms and the admin (editable, verbose_name,
// help_text, choices) are left out, so changing them needs no migration.
type FieldState struct {
	// Name is the Go struct field name, e.g. "Title".
	Name string
	// Column is the database column, e.g. "title" or "author_id".
	Column string
	// Kind is the logical column type.
	Kind       orm.Kind
	PrimaryKey bool
	Null       bool
	Unique     bool
	// MaxLength is the VARCHAR length of a Char field.
	MaxLength int
	// MaxDigits and DecimalPlaces hold precision and scale for KindDecimal.
	MaxDigits     int
	DecimalPlaces int
	// DBIndex requests a single-column index (the field option "index").
	DBIndex bool
	// Blank mirrors Django's blank=True. A non-null Char or Text field that may
	// be blank gets the empty string for existing rows when it is added.
	Blank bool
	// Default is the field default (int64, bool or string), or nil for none.
	Default any
	// DBDefault is the database default of the column, Django's db_default,
	// or nil for none. Existing rows get it when the field is added.
	DBDefault *orm.Expr
	// Generated is the expression of a generated column, Django's
	// GeneratedField, or nil for an ordinary field. The database computes
	// the column from the other columns of the row.
	Generated *orm.Expr
	// DBPersist reports whether the database stores the generated column
	// (STORED) or computes it on each read (VIRTUAL), Django's db_persist.
	DBPersist bool
	// AutoNow and AutoNowAdd mirror the DateTime options of the same name.
	AutoNow    bool
	AutoNowAdd bool
	// DBComment is the comment of the column, Django's db_comment, or "" for
	// none. A database with comments, PostgreSQL, stores it.
	DBComment string
	// DBTablespace is the tablespace of the index of the column, Django's
	// db_tablespace, or "" for the default one; on a many-to-many field, of
	// the indexes of its auto-created join table.
	DBTablespace string
	// DBCollation is the collation of the column, Django's db_collation, or
	// "" for the default one. A foreign key carries the collation of the key
	// it refers to, as it carries its kind and length.
	DBCollation string
	// DBType is the column type in place of the type of Kind, the tag
	// db_type= (Django's db_type of a field subclass), or "" for the type of
	// the kind. A foreign key carries the type of the key it refers to.
	DBType string
	// RelKind classifies a relation field; orm.RelNone for a scalar field.
	RelKind orm.RelKind
	// RelTo is the label of the referenced model, "app.Model", for a relation.
	RelTo string
	// RelToField is the Go name of the field of the referenced model that a
	// foreign key or one-to-one field refers to under the tag to_field=, or
	// "" for its primary key.
	RelToField string
	// RelOnDelete is the ON DELETE action of a foreign key.
	RelOnDelete orm.OnDelete
	// RelNoDBConstraint reports db_constraint=false: the column of a foreign
	// key gets no FOREIGN KEY constraint, and on an M2M field neither column
	// of the auto-created join table does.
	RelNoDBConstraint bool
	// RelThrough is the label of an explicit M2M through model ("app.Model"),
	// or "" when the join table is auto-created.
	RelThrough string
	// RelThroughFields holds the Go names of the two foreign keys of the
	// through model that through_fields= names: the key to the model of the
	// field and the key to RelTo. Both are "" without through_fields=.
	RelThroughFields [2]string
	// RelDBTable overrides the auto-created M2M join table name when non-empty.
	RelDBTable string
	// RelSymmetrical records whether a self-referential M2M is symmetrical.
	RelSymmetrical bool
	// OrderWrt marks the field of type orm.OrderWrt, the _order field of a
	// model with ModelState.OrderWithRespectTo. AlterOrderWithRespectTo adds
	// and removes it with the option.
	OrderWrt bool
}

// Equal reports whether two field states are identical.
func (f FieldState) Equal(other FieldState) bool {
	if !defaultsEqual(f.Default, other.Default) || !dbDefaultsEqual(f.DBDefault, other.DBDefault) ||
		!dbDefaultsEqual(f.Generated, other.Generated) {
		return false
	}
	f.Default, other.Default = nil, nil
	f.DBDefault, other.DBDefault = nil, nil
	f.Generated, other.Generated = nil, nil
	return f == other
}

// sameDefinition reports whether two fields differ at most in name and
// column. A renamed field keeps its definition, which is what rename detection
// looks for.
func (f FieldState) sameDefinition(other FieldState) bool {
	if !defaultsEqual(f.Default, other.Default) || !dbDefaultsEqual(f.DBDefault, other.DBDefault) ||
		!dbDefaultsEqual(f.Generated, other.Generated) {
		return false
	}
	f.Name, f.Column, f.Default, f.DBDefault, f.Generated = "", "", nil, nil, nil
	other.Name, other.Column, other.Default, other.DBDefault, other.Generated = "", "", nil, nil, nil
	return f == other
}

// IsRelation reports whether the field is a relation (FK, O2O, or M2M).
func (f FieldState) IsRelation() bool { return f.RelKind != orm.RelNone && f.RelTo != "" }

// IsManyToMany reports whether the field is a many-to-many relation.
func (f FieldState) IsManyToMany() bool { return f.RelKind == orm.RelM2M }

// hasFKConstraint reports whether the column of f carries a FOREIGN KEY
// constraint: f is a foreign key or one-to-one field without
// db_constraint=false.
func (f FieldState) hasFKConstraint() bool {
	return f.IsRelation() && !f.IsManyToMany() && !f.RelNoDBConstraint
}

// IsConcrete reports whether the field corresponds to a column on its model's table.
func (f FieldState) IsConcrete() bool { return f.RelKind != orm.RelM2M }

// HasAutoThrough reports whether f is a many-to-many field with an auto-created
// join table (no explicit through= model).
func (f FieldState) HasAutoThrough() bool { return f.RelKind == orm.RelM2M && f.RelThrough == "" }

// Attr returns the snake_case attribute name, the counterpart of Django's
// field name: "created_at" for CreatedAt, and "_order" for the field of type
// orm.OrderWrt.
func (f FieldState) Attr() string {
	if f.OrderWrt {
		return "_order"
	}
	return naming.SnakeCase(f.Name)
}

// named reports whether name names f in an expression: its Go name or its
// attribute name.
func (f FieldState) named(name string) bool { return name == f.Name || name == f.Attr() }

// fieldStateFromField snapshots an orm field.
func fieldStateFromField(f *orm.Field) FieldState {
	if f.Rel != nil && f.Rel.Kind == orm.RelM2M {
		fs := FieldState{
			Name:              f.Name,
			Blank:             f.Blank,
			RelKind:           orm.RelM2M,
			RelDBTable:        f.Rel.DBTable,
			RelSymmetrical:    f.Rel.Symmetrical,
			RelNoDBConstraint: f.Rel.NoDBConstraint,
			DBTablespace:      f.DBTablespace,
		}
		if f.Rel.Target != nil {
			target := f.Rel.Target.ConcreteModel()
			fs.RelTo = ModelLabel(target.App(), target.Name())
		}
		if !f.Rel.AutoCreated && f.Rel.Through != nil {
			fs.RelThrough = ModelLabel(f.Rel.Through.App(), f.Rel.Through.Name())
			// The tag can name a foreign key by its attribute or column; the
			// state keeps the Go names of the resolved keys.
			if f.Rel.ThroughFields != ([2]string{}) && f.Rel.SourceField != nil && f.Rel.TargetField != nil {
				fs.RelThroughFields = [2]string{f.Rel.SourceField.Name, f.Rel.TargetField.Name}
			}
		}
		return fs
	}
	fs := FieldState{
		Name:          f.Name,
		Column:        f.Column,
		Kind:          f.Kind,
		PrimaryKey:    f.PrimaryKey,
		Null:          f.Null,
		Unique:        f.Unique,
		MaxLength:     f.MaxLength,
		MaxDigits:     f.MaxDigits,
		DecimalPlaces: f.DecimalPlaces,
		DBIndex:       f.DBIndex,
		Blank:         f.Blank,
		AutoNow:       f.AutoNow,
		AutoNowAdd:    f.AutoNowAdd,
		DBComment:     f.DBComment,
		DBTablespace:  f.DBTablespace,
		DBCollation:   f.DBCollation,
		DBType:        f.DBType,
		OrderWrt:      f.IsOrderWrt(),
	}
	if f.HasDefault {
		fs.Default = f.Default
	}
	if f.DBDefault != nil {
		fs.DBDefault = new(*f.DBDefault)
	}
	if f.Generated != nil {
		fs.Generated, fs.DBPersist = new(*f.Generated), f.DBPersist
	}
	if f.Rel != nil {
		fs.RelKind = f.Rel.Kind
		fs.RelOnDelete = f.Rel.OnDelete
		fs.RelNoDBConstraint = f.Rel.NoDBConstraint
		if f.Rel.Target != nil {
			target := f.Rel.Target.ConcreteModel()
			fs.RelTo = ModelLabel(target.App(), target.Name())
			if key := f.Rel.TargetKey(); key != nil && !key.PrimaryKey {
				fs.RelToField = key.Name
			}
		}
	}
	return fs
}

// Index is a named index of a model: orm.Index with a Name and the Go field
// names of the model state in Fields and Include.
type Index = orm.Index

// cloneIndex returns a copy of idx that shares no slice with it.
func cloneIndex(idx Index) Index {
	idx.Fields = slices.Clone(idx.Fields)
	idx.Expressions = slices.Clone(idx.Expressions)
	idx.Include = slices.Clone(idx.Include)
	idx.OpClasses = slices.Clone(idx.OpClasses)
	return idx
}

// ModelState is the snapshot of one model: its app, table, fields, indexes and
// unique-together sets.
type ModelState struct {
	// App is the app label the model belongs to.
	App string
	// Name is the Go type name, e.g. "Post".
	Name string
	// Table is the database table.
	Table string
	// Fields holds the fields in declaration order.
	Fields []FieldState
	// Indexes holds the model-level indexes.
	Indexes []Index
	// UniqueTogether holds sets of Go field names that must be unique together.
	UniqueTogether [][]string
	// Constraints holds the check and unique constraints of Meta.Constraints.
	Constraints []orm.Constraint
	// Unmanaged marks a model whose table the database owns (Meta.Unmanaged,
	// Django's managed=False): the operations on the model change the state
	// only.
	Unmanaged bool
	// TableComment is the comment of the table (Meta.TableComment, Django's
	// db_table_comment), or "" for none. A database with comments,
	// PostgreSQL, stores it.
	TableComment string
	// DBTablespace is the tablespace of the table (Meta.DBTablespace,
	// Django's db_tablespace option), or "" for the default tablespace of
	// the models of the database. Only PostgreSQL has tablespaces.
	DBTablespace string
	// OrderWithRespectTo is the Go name of the field that
	// Meta.OrderWithRespectTo names, Django's order_with_respect_to option,
	// or "" for none. The model then has a field of type orm.OrderWrt.
	OrderWithRespectTo string
	// RequiredDBFeatures and RequiredDBVendor are Meta.RequiredDBFeatures
	// and Meta.RequiredDBVendor: a database without the features, or of
	// another backend, gets no table of the model.
	RequiredDBFeatures []orm.Feature
	RequiredDBVendor   string
}

// Label returns "app.Name".
func (m *ModelState) Label() string { return ModelLabel(m.App, m.Name) }

// FieldByName returns the field with the given Go name.
func (m *ModelState) FieldByName(name string) (*FieldState, bool) {
	for i := range m.Fields {
		if m.Fields[i].Name == name {
			return &m.Fields[i], true
		}
	}
	return nil, false
}

// PrimaryKey returns the primary-key field, or nil when the model has none.
func (m *ModelState) PrimaryKey() *FieldState {
	for i := range m.Fields {
		if m.Fields[i].PrimaryKey {
			return &m.Fields[i]
		}
	}
	return nil
}

// ConstraintByName returns the constraint with the given name.
func (m *ModelState) ConstraintByName(name string) (orm.Constraint, bool) {
	for _, c := range m.Constraints {
		if c.ConstraintName() == name {
			return c, true
		}
	}
	return nil, false
}

// constraintNames returns the names of the constraints of Meta.Constraints.
func (m *ModelState) constraintNames() []string {
	names := make([]string, len(m.Constraints))
	for i, c := range m.Constraints {
		names[i] = c.ConstraintName()
	}
	return names
}

// orderField returns the field of type orm.OrderWrt, or nil when the model
// has none.
func (m *ModelState) orderField() *FieldState {
	for i := range m.Fields {
		if m.Fields[i].OrderWrt {
			return &m.Fields[i]
		}
	}
	return nil
}

// IndexByName returns the model-level index with the given name.
func (m *ModelState) IndexByName(name string) (*Index, bool) {
	for i := range m.Indexes {
		if m.Indexes[i].Name == name {
			return &m.Indexes[i], true
		}
	}
	return nil, false
}

// checkIndexFields reports an index field name, which may carry a leading
// "-" for descending order, that the model lacks.
func (m *ModelState) checkIndexFields(fields []string) error {
	for _, raw := range fields {
		name := strings.TrimPrefix(raw, "-")
		if _, ok := m.FieldByName(name); !ok {
			return fmt.Errorf("migrations: %s has no field named %q", m.Label(), name)
		}
	}
	return nil
}

// columns resolves Go field names to their database columns.
func (m *ModelState) columns(fields []string) ([]string, error) {
	out := make([]string, len(fields))
	for i, name := range fields {
		f, ok := m.FieldByName(name)
		if !ok {
			return nil, fmt.Errorf("migrations: %s has no field named %q", m.Label(), name)
		}
		out[i] = f.Column
	}
	return out, nil
}

// clone returns a deep copy.
func (m *ModelState) clone() *ModelState {
	out := *m
	out.Fields = slices.Clone(m.Fields)
	out.Indexes = cloneIndexes(m.Indexes)
	out.UniqueTogether = cloneFieldSets(m.UniqueTogether)
	out.Constraints = slices.Clone(m.Constraints)
	out.RequiredDBFeatures = slices.Clone(m.RequiredDBFeatures)
	return &out
}

// cloneFieldSets deep-copies a list of field-name sets.
func cloneFieldSets(sets [][]string) [][]string {
	if len(sets) == 0 {
		return nil
	}
	out := make([][]string, len(sets))
	for i, s := range sets {
		out[i] = slices.Clone(s)
	}
	return out
}

// ModelLabel joins an app label and a model name into "app.Model".
func ModelLabel(app, name string) string { return app + "." + name }

// splitLabel splits "app.Model" into its parts.
func splitLabel(label string) (app, name string) {
	i := strings.LastIndex(label, ".")
	if i < 0 {
		return "", label
	}
	return label[:i], label[i+1:]
}

// ProjectState is the set of all model states at one point of the migration
// history, the counterpart of Django's ProjectState.
type ProjectState struct {
	// Models maps the label "app.Model" to the model state.
	Models map[string]*ModelState
	// Order holds the labels in creation order.
	Order []string
}

// NewProjectState returns an empty state.
func NewProjectState() *ProjectState {
	return &ProjectState{Models: map[string]*ModelState{}}
}

// Model returns the state of the model name in app.
func (ps *ProjectState) Model(app, name string) (*ModelState, bool) {
	ms, ok := ps.Models[ModelLabel(app, name)]
	return ms, ok
}

// mustModel returns the model or an error that names it.
func (ps *ProjectState) mustModel(app, name string) (*ModelState, error) {
	ms, ok := ps.Model(app, name)
	if !ok {
		return nil, fmt.Errorf("migrations: model %s not found in the migration state", ModelLabel(app, name))
	}
	return ms, nil
}

// AddModel adds or replaces a model state.
func (ps *ProjectState) AddModel(ms *ModelState) {
	label := ms.Label()
	if _, ok := ps.Models[label]; !ok {
		ps.Order = append(ps.Order, label)
	}
	ps.Models[label] = ms
}

// RemoveModel removes the model name of app.
func (ps *ProjectState) RemoveModel(app, name string) {
	label := ModelLabel(app, name)
	delete(ps.Models, label)
	if i := slices.Index(ps.Order, label); i >= 0 {
		ps.Order = slices.Delete(ps.Order, i, i+1)
	}
}

// Clone returns a deep copy.
func (ps *ProjectState) Clone() *ProjectState {
	out := &ProjectState{
		Models: make(map[string]*ModelState, len(ps.Models)),
		Order:  slices.Clone(ps.Order),
	}
	for label, ms := range ps.Models {
		out.Models[label] = ms.clone()
	}
	return out
}

// Apps returns the sorted app labels that have at least one model.
func (ps *ProjectState) Apps() []string {
	var out []string
	for _, ms := range ps.Models {
		if !slices.Contains(out, ms.App) {
			out = append(out, ms.App)
		}
	}
	slices.Sort(out)
	return out
}

// relatedTo returns the model a relation field points to.
func (ps *ProjectState) relatedTo(f FieldState) (*ModelState, error) {
	ms, ok := ps.Models[f.RelTo]
	if !ok {
		return nil, fmt.Errorf("migrations: field %s refers to model %s, which is not in the migration state",
			f.Name, f.RelTo)
	}
	return ms, nil
}

// relatedKey returns the model a foreign key or one-to-one field f points
// to and the field of it that the column of f refers to: the field that
// RelToField names, or the primary key.
func (ps *ProjectState) relatedKey(f FieldState) (*ModelState, *FieldState, error) {
	target, err := ps.relatedTo(f)
	if err != nil {
		return nil, nil, err
	}
	if f.RelToField == "" {
		pk := target.PrimaryKey()
		if pk == nil {
			return nil, nil, fmt.Errorf("migrations: model %s has no primary key to refer to", target.Label())
		}
		return target, pk, nil
	}
	key, ok := target.FieldByName(f.RelToField)
	if !ok {
		return nil, nil, fmt.Errorf("migrations: field %s refers to field %s of model %s, which is not in the migration state",
			f.Name, f.RelToField, target.Label())
	}
	return target, key, nil
}

// referringKeys returns every foreign key and one-to-one field whose column
// refers to the field named name of the model label: by its RelToField, or
// as the primary key when pk is set and the field has no RelToField.
func (ps *ProjectState) referringKeys(label, name string, pk bool) []fieldRef {
	var out []fieldRef
	for _, ref := range ps.referencing(label) {
		f := ref.field
		if f.IsManyToMany() || f.RelTo != label {
			continue
		}
		if f.RelToField == name || (pk && f.RelToField == "") {
			out = append(out, ref)
		}
	}
	return out
}

// retypeReferringKeys gives every foreign key whose column refers to the
// field key of the model label the column type of key, and follows the chain
// to the foreign keys that refer to such a foreign key in turn.
func (ps *ProjectState) retypeReferringKeys(label string, key FieldState) {
	for _, ref := range ps.referringKeys(label, key.Name, key.PrimaryKey) {
		f := ref.field
		kind := fkKindForPK(&key)
		if f.Kind == kind && f.MaxLength == key.MaxLength && f.MaxDigits == key.MaxDigits &&
			f.DecimalPlaces == key.DecimalPlaces && f.DBCollation == key.DBCollation && f.DBType == key.DBType {
			continue
		}
		f.Kind = kind
		f.MaxLength, f.MaxDigits, f.DecimalPlaces = key.MaxLength, key.MaxDigits, key.DecimalPlaces
		f.DBCollation, f.DBType = key.DBCollation, key.DBType
		if f.PrimaryKey || f.Unique {
			ps.retypeReferringKeys(ref.model.Label(), *f)
		}
	}
}

// referencing returns every (model, field) whose relation points to label
// either as its target or as its explicit M2M through model.
func (ps *ProjectState) referencing(label string) []fieldRef {
	var out []fieldRef
	for _, l := range ps.Order {
		ms := ps.Models[l]
		for i := range ms.Fields {
			f := &ms.Fields[i]
			if f.IsRelation() && (f.RelTo == label || f.RelThrough == label) {
				out = append(out, fieldRef{model: ms, field: f})
			}
		}
	}
	return out
}

// fieldRef names one field of one model.
type fieldRef struct {
	model *ModelState
	field *FieldState
}

// StateFromRegistry snapshots every model of r, including its M2M fields and
// its Meta.Indexes, Meta.UniqueTogether, Meta.Constraints and
// Meta.OrderWithRespectTo options. Models keep their registration order.
func StateFromRegistry(r *orm.Registry) *ProjectState {
	ps := NewProjectState()
	for _, m := range r.Models() {
		if m.Proxy() {
			// A proxy model has no table of its own; a relation to it is a
			// relation to its concrete model.
			continue
		}
		// The table of a model with a parent model holds its local fields:
		// the inherited ones are columns of the table of the parent.
		raw := m.LocalFields()
		m2m := m.ManyToMany()
		fields := make([]FieldState, 0, len(raw)+len(m2m))
		for _, f := range raw {
			fields = append(fields, fieldStateFromField(f))
		}
		for _, f := range m2m {
			if f.InheritedFrom() == nil {
				fields = append(fields, fieldStateFromField(f))
			}
		}
		var orderWrt string
		if f := m.OrderWithRespectTo(); f != nil {
			orderWrt = f.Name
		} else if pf := m.OrderWithRespectToPrivate(); pf != nil {
			orderWrt = pf.Name
		}
		ps.AddModel(&ModelState{
			App:                m.App(),
			Name:               m.Name(),
			Table:              m.Table(),
			Fields:             fields,
			Indexes:            m.Indexes(),
			UniqueTogether:     m.UniqueTogether(),
			Constraints:        m.Constraints(),
			Unmanaged:          !m.Managed(),
			TableComment:       m.TableComment(),
			DBTablespace:       m.DBTablespace(),
			OrderWithRespectTo: orderWrt,
			RequiredDBFeatures: m.RequiredDBFeatures(),
			RequiredDBVendor:   m.RequiredDBVendor(),
		})
	}
	return ps
}

// StateFromMigrations replays the operations of migs, in slice order, onto an
// empty state. Use Graph.MakeState when the migrations of several apps depend
// on each other.
func StateFromMigrations(migs []Migration) (*ProjectState, error) {
	ps := NewProjectState()
	for i := range migs {
		if err := migs[i].MutateState(ps); err != nil {
			return nil, err
		}
	}
	return ps, nil
}
