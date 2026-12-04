package orm

import (
	"reflect"
	"slices"
)

// FieldFlags holds the attributes of Django's field attribute reference for
// an entry of Model.GetFields.
type FieldFlags struct {
	// Name is the name Model.GetField finds the entry by, Django's name: the
	// attribute name of a field, or the query name of a reverse relation.
	Name string
	// Concrete reports that the entry has a column, Django's concrete.
	Concrete bool
	// Editable reports that a model form shows the entry, Django's editable.
	Editable bool
	// Hidden reports a reverse relation that has no accessor, Django's
	// hidden: one whose related_name ends in "+", or one of an auto-created
	// join table or a symmetrical many-to-many field.
	Hidden bool
	// AutoCreated reports an entry the registry created, Django's
	// auto_created: a reverse relation or the parent link of a model with a
	// parent.
	AutoCreated bool
	// IsRelation reports an entry that leads to rows of a model, Django's
	// is_relation. Exactly one of ManyToMany, ManyToOne, OneToMany and
	// OneToOne is true for a relation.
	IsRelation bool
	// ManyToMany reports a many-to-many field or its reverse relation.
	ManyToMany bool
	// ManyToOne reports a foreign key or a generic foreign key.
	ManyToOne bool
	// OneToMany reports the reverse relation of a foreign key, or a generic
	// relation.
	OneToMany bool
	// OneToOne reports a one-to-one field or its reverse relation.
	OneToOne bool
	// Null reports that the entry can hold no value, Django's null. It is
	// true for a reverse relation and a generic relation, and false for a
	// many-to-many field.
	Null bool
	// Model is the model the entry belongs to, Django's model: the model that
	// declares a field, the ancestor for a field inherited under multi-table
	// inheritance, or the target of the forward relation for a reverse
	// relation.
	Model *Model
	// RelatedModel is the model a relation leads to, Django's related_model:
	// the target of a field, the model that declares the forward relation of
	// a reverse relation, or nil for a generic foreign key and a field that
	// is no relation.
	RelatedModel *Model
}

// MetaField is an entry of Model.GetFields, Django's field of the Model
// _meta API: a *Field, a *ReverseRelation, a *PrivateField or a
// *GenericRelation.
type MetaField interface {
	// Flags returns the attributes of the entry.
	Flags() FieldFlags
}

// Flags returns the attributes of f.
func (f *Field) Flags() FieldFlags {
	flags := FieldFlags{
		Name:     f.Attr,
		Concrete: true,
		Editable: f.Editable,
		Null:     f.Null,
		Model:    f.owner,
	}
	if f.inheritedFrom != nil {
		flags.Model = f.inheritedFrom
	}
	if f.Rel == nil {
		return flags
	}
	flags.IsRelation = true
	flags.RelatedModel = f.Rel.Target
	flags.AutoCreated = f.Rel.ParentLink
	switch f.Rel.Kind {
	case RelM2M:
		flags.Concrete, flags.Null, flags.ManyToMany = false, false, true
	case RelO2O:
		flags.OneToOne = true
	default:
		flags.ManyToOne = true
	}
	return flags
}

// Flags returns the attributes of rev.
func (rev *ReverseRelation) Flags() FieldFlags {
	flags := FieldFlags{
		Name:         rev.QueryName,
		Hidden:       rev.Hidden,
		AutoCreated:  true,
		IsRelation:   true,
		Null:         true,
		Model:        rev.Field.Rel.Target,
		RelatedModel: rev.Source,
	}
	switch rev.Kind {
	case RelM2M:
		flags.ManyToMany = true
	case RelO2O:
		flags.OneToOne = true
	default:
		flags.OneToMany = true
	}
	return flags
}

// Flags returns the attributes of pf. A private field whose type implements
// ObjectHolder, such as contenttypes.GenericForeignKey, is a many-to-one
// relation to a model it does not name.
func (pf *PrivateField) Flags() FieldFlags {
	_, holder := reflect.Zero(pf.Type).Interface().(ObjectHolder)
	return FieldFlags{
		Name:       pf.Attr,
		IsRelation: holder,
		ManyToOne:  holder,
		Model:      pf.owner,
	}
}

// Flags returns the attributes of gr.
func (gr *GenericRelation) Flags() FieldFlags {
	return FieldFlags{
		Name:         gr.Name,
		IsRelation:   true,
		OneToMany:    true,
		Null:         true,
		Model:        gr.Model,
		RelatedModel: gr.Related,
	}
}

// FieldsOption configures Model.GetFields.
type FieldsOption func(*fieldsOptions)

// fieldsOptions holds the options of Model.GetFields.
type fieldsOptions struct {
	parents bool
	hidden  bool
}

// IncludeParents sets whether Model.GetFields returns the entries a model
// inherits from its ancestors under multi-table inheritance, Django's
// include_parents. It is true by default. A proxy model returns the entries of
// its concrete model either way.
func IncludeParents(include bool) FieldsOption {
	return func(o *fieldsOptions) { o.parents = include }
}

// IncludeHidden sets whether Model.GetFields returns the hidden reverse
// relations, Django's include_hidden. It is false by default.
func IncludeHidden(include bool) FieldsOption {
	return func(o *fieldsOptions) { o.hidden = include }
}

// GetFields returns the fields of m and the relations that lead to m, Django's
// Options.get_fields: the reverse relations, the fields, the many-to-many
// fields and the private fields, with a generic relation as a
// *GenericRelation. The parent link reverse relations of the ancestors of m
// are left out.
func (m *Model) GetFields(opts ...FieldsOption) []MetaField {
	o := fieldsOptions{parents: true}
	for _, opt := range opts {
		opt(&o)
	}
	var out []MetaField
	c := m.ConcreteModel()
	if o.parents {
		// The ancestors come in the order of their tables, a common
		// ancestor of two parents once, as Django's Options._get_fields
		// lists them.
		parts := c.tableParts()
		for _, part := range parts[:len(parts)-1] {
			for _, rev := range part.model.reverseEntries(o.hidden) {
				if !rev.Field.Rel.ParentLink {
					out = append(out, rev)
				}
			}
		}
	}
	for _, rev := range c.reverseEntries(o.hidden) {
		out = append(out, rev)
	}
	for _, f := range m.fields {
		if o.parents || f.inheritedFrom == nil {
			out = append(out, f)
		}
	}
	for _, f := range m.m2mFields {
		if o.parents || f.inheritedFrom == nil {
			out = append(out, f)
		}
	}
	for _, pf := range m.privateFields {
		if gr, ok := m.GenericRelation(pf.Attr); ok {
			out = append(out, gr)
		} else {
			out = append(out, pf)
		}
	}
	return out
}

// reverseEntries returns the reverse relations of m, the concrete model, with
// the hidden ones when hidden is true.
func (m *Model) reverseEntries(hidden bool) []*ReverseRelation {
	if !hidden {
		return m.reverseRels
	}
	return append(slices.Clone(m.reverseRels), m.hiddenReverseRels...)
}

// GetField returns the entry of GetFields named name, Django's
// Options.get_field: a field, many-to-many field or private field by its
// attribute name or, for a foreign key, the name of its column attribute;
// else a reverse relation, hidden or not, by its query name. The error
// matches ErrFieldError when m has no such entry.
func (m *Model) GetField(name string) (MetaField, error) {
	entries := m.GetFields(IncludeHidden(true))
	for _, e := range entries {
		switch e := e.(type) {
		case *Field:
			if e.Attr == name || (e.Rel != nil && e.Rel.Kind != RelM2M && attname(e) == name) {
				return e, nil
			}
		case *PrivateField:
			if e.Attr == name {
				return e, nil
			}
		case *GenericRelation:
			if e.Name == name {
				return e, nil
			}
		}
	}
	for _, e := range entries {
		if rev, ok := e.(*ReverseRelation); ok && rev.QueryName == name {
			return rev, nil
		}
	}
	return nil, &FieldError{Model: m.Name(), Message: "has no field named '" + name + "'"}
}
