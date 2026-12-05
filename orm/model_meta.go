package orm

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// LabelLower returns the lowercase registry key ("<app>.<name>", or lowercase
// bare name when registered without an app), matching Django's Options.label_lower.
func (m *Model) LabelLower() string {
	return strings.ToLower(m.Label())
}

// Ordering returns the model's default QuerySet ordering (Meta.Ordering or
// Meta.OrderingExprs) in the form QuerySet.OrderBy takes it, or nil when none
// is set.
func (m *Model) Ordering() []any {
	if len(m.ordering) == 0 {
		return nil
	}
	return orderArgs(m.ordering)
}

// InvalidOrdering returns the keys of Meta.Ordering that name no field,
// related field or lookup, without their "-", as Django's
// Model._check_ordering finds them (models.E015). A key without "__" names
// a field, the attname of a relation, "pk" or a reverse relation, but no
// many-to-many or generic relation. A key with "__" follows relations; a
// part that names no field must be a lookup or a transform of the field
// before it. Expressions and "?" are skipped. The registry of m must be
// resolved.
func (m *Model) InvalidOrdering() []string {
	var out []string
	for _, t := range m.ordering {
		if t.random || t.expr != nil || validOrderingKey(m, t.key) {
			continue
		}
		out = append(out, t.key)
	}
	return out
}

// validOrderingKey reports whether key of Meta.Ordering of m names a field,
// related field or lookup; see InvalidOrdering.
func validOrderingKey(m *Model, key string) bool {
	if !strings.Contains(key, lookupSep) {
		if _, ok := lookupField(m, key); ok {
			return true
		}
		_, m2m := m.byM2MAttr[key]
		_, generic := m.GenericRelation(key)
		_, rel, ok := lookupName(m, key)
		return ok && rel != nil && !m2m && !generic
	}
	cur := m
	var last *Field
	relation, started := false, false
	for part := range strings.SplitSeq(key, lookupSep) {
		if cur != nil {
			if f, rel, ok := lookupName(cur, part); ok {
				last, relation, started = f, rel != nil, true
				cur = nil
				if rel != nil {
					cur = rel.target
				}
				continue
			}
		}
		if !started || !orderingLookup(last, relation, part) {
			return false
		}
	}
	return true
}

// orderingLookup reports whether name is a lookup or a transform of the last
// field that a key of Meta.Ordering reached: f, or a relation when relation
// is set, which takes the lookups Django registers on a ForeignKey and those
// registered on its field.
func orderingLookup(f *Field, relation bool, name string) bool {
	s := lookupScope{relation: relation}
	switch {
	case !relation && f == nil:
		return false
	case !relation:
		if knownLookup(name) {
			return true
		}
		s.field, s.kind = f, f.Kind
	case f != nil && f.Rel != nil && f.Rel.Kind != RelM2M:
		s.field, s.kind = f, preparingField(f).Kind
	}
	return s.hasLookup(name) || s.hasTransform(name)
}

// UniqueTogether returns a deep copy of the model's unique-together field sets
// (Meta.UniqueTogether), using canonical Go struct field names.
func (m *Model) UniqueTogether() [][]string {
	if len(m.uniqueTogether) == 0 {
		return nil
	}
	out := make([][]string, len(m.uniqueTogether))
	for i, set := range m.uniqueTogether {
		out[i] = slices.Clone(set)
	}
	return out
}

// Indexes returns a deep copy of the model's declared Meta.Indexes. Every
// returned Index carries a non-empty Name and canonical Go struct field names
// in Fields (retaining a leading "-" for descending order) and Include.
func (m *Model) Indexes() []Index {
	if len(m.indexes) == 0 {
		return nil
	}
	out := make([]Index, len(m.indexes))
	for i, idx := range m.indexes {
		out[i] = idx.clone()
	}
	return out
}

// VerboseName returns the model's singular human-readable name (Django's
// Meta.verbose_name).
func (m *Model) VerboseName() string { return m.verboseName }

// VerboseNamePlural returns the model's plural human-readable name (Django's
// Meta.verbose_name_plural).
func (m *Model) VerboseNamePlural() string { return m.verboseNamePlural }

// camelCaseToSpaces splits CamelCase into lowercase space-separated words,
// matching Django's django.utils.text.camel_case_to_spaces.
func camelCaseToSpaces(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			prevLower := i > 0 && unicode.IsLower(runes[i-1])
			nextNotUpperOrEnd := i+1 < len(runes) && !unicode.IsUpper(runes[i+1])
			if prevLower || nextNotUpperOrEnd {
				b.WriteByte(' ')
			}
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// localMetaField returns the field of m that the entry name of the Meta
// option named option refers to, with Django's message for a name that m
// lacks (models.E012), for a many-to-many field (models.E013) and for a field
// that m inherits from a parent model (models.E016), as Django's
// _check_local_fields.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func localMetaField(m *Model, option, name string) (*Field, error) {
	f, ok := resolveMetaField(name, m.byName, m.byAttr, m.byColumn)
	switch {
	case ok && f.inheritedFrom != nil:
		return nil, fmt.Errorf("'%s' refers to field '%s' which is not local to model '%s'. "+
			"The field belongs to the parent model %s.", option, name, m.name, f.inheritedFrom.Name())
	case ok:
		return f, nil
	}
	for _, mf := range m.m2mFields {
		if mf.Name == name || mf.Attr == name {
			return nil, fmt.Errorf("'%s' refers to a ManyToManyField '%s', but "+
				"ManyToManyFields are not permitted in '%s'.", option, name, option)
		}
	}
	return nil, fmt.Errorf("'%s' refers to the nonexistent field '%s'.", option, name)
}

// resolveMetaField resolves a field reference from Meta.UniqueTogether or
// Meta.Indexes by Go struct name, attribute name, column name, or "<attr>_id".
func resolveMetaField(name string, byName, byAttr, byColumn map[string]*Field) (*Field, bool) {
	if f, ok := byName[name]; ok {
		return f, true
	}
	if f, ok := byAttr[name]; ok {
		return f, true
	}
	if f, ok := byColumn[name]; ok {
		return f, true
	}
	if attr, ok := strings.CutSuffix(name, "_id"); ok {
		if f, found := byAttr[attr]; found && f.Rel != nil {
			return f, true
		}
	}
	return nil, false
}

// applyModelMeta validates and populates the Meta options on m during
// registration. The options of fields come from options instead of meta, in
// order, so that those of the embedded abstract bases apply as well.
func applyModelMeta(m *Model, meta Meta, options []fieldOptions) error {
	m.swappable = meta.Swappable
	m.unmanaged = meta.Unmanaged
	m.tableComment = meta.TableComment
	m.tablespace = meta.DBTablespace
	m.requiredDBFeatures = slices.Clone(meta.RequiredDBFeatures)
	m.requiredDBVendor = meta.RequiredDBVendor
	m.verboseName = meta.VerboseName
	if m.verboseName == "" {
		m.verboseName = camelCaseToSpaces(m.name)
	}
	m.verboseNamePlural = meta.VerboseNamePlural
	if m.verboseNamePlural == "" {
		m.verboseNamePlural = m.verboseName + "s"
	}

	if len(meta.Ordering) > 0 && len(meta.OrderingExprs) > 0 {
		return fmt.Errorf("orm: model %s: set Meta.Ordering or Meta.OrderingExprs, not both", m.name)
	}
	ordering := make([]any, 0, len(meta.Ordering)+len(meta.OrderingExprs))
	for _, term := range meta.Ordering {
		ordering = append(ordering, term)
	}
	ordering = append(ordering, meta.OrderingExprs...)
	for _, term := range ordering {
		if term == "" {
			return fmt.Errorf("orm: model %s: Meta.Ordering contains an empty entry", m.name)
		}
	}
	if len(ordering) > 0 {
		terms, err := parseOrderArgs(ordering)
		if err != nil {
			return fmt.Errorf("orm: model %s: Meta.OrderingExprs: %w", m.name, err)
		}
		m.ordering = terms
	}
	m.getLatestBy = slices.Clone(meta.GetLatestBy)
	m.selectOnSave = meta.SelectOnSave

	if len(meta.UniqueTogether) > 0 {
		m.uniqueTogether = make([][]string, len(meta.UniqueTogether))
		for i, set := range meta.UniqueTogether {
			if len(set) == 0 {
				return fmt.Errorf("orm: model %s: Meta.UniqueTogether contains an empty field set", m.name)
			}
			norm := make([]string, len(set))
			for j, ref := range set {
				f, err := localMetaField(m, "unique_together", ref)
				if err != nil {
					return fmt.Errorf("orm: model %s: %w", m.name, err)
				}
				norm[j] = f.Name
			}
			m.uniqueTogether[i] = norm
		}
	}

	if len(meta.Indexes) > 0 {
		seenNames := make(map[string]bool, len(meta.Indexes))
		m.indexes = make([]Index, len(meta.Indexes))
		for i, idx := range meta.Indexes {
			idx.Name = strings.NewReplacer(
				"%(app_label)s", strings.ToLower(m.app),
				"%(class)s", strings.ToLower(m.name),
			).Replace(idx.Name)
			prepared, err := idx.prepare(m)
			if err != nil {
				return fmt.Errorf("orm: model %s: %w", m.name, err)
			}
			if seenNames[prepared.Name] {
				return fmt.Errorf("orm: index name '%s' is not unique for model %s", prepared.Name, m.Label())
			}
			seenNames[prepared.Name] = true
			m.indexes[i] = prepared
		}
	}

	if err := applyConstraints(m, meta.Constraints); err != nil {
		return err
	}

	for _, o := range options {
		if err := applyMetaFieldHooks(m, o.meta, o.under); err != nil {
			return err
		}
	}
	if err := resolveDimensionFields(m); err != nil {
		return err
	}
	if err := checkOnDeleteValues(m); err != nil {
		return err
	}
	if err := checkGeneratedFields(m); err != nil {
		return err
	}

	return applyManagers(m, meta)
}

// IsUniqueTarget reports whether the values of f, a field of m, are unique
// on their own, as a foreign key to_field= target needs: f is the primary key
// or unique, or a unique_together set or a UniqueConstraint without a
// condition and without expressions holds f alone (Django's
// _check_unique_target).
func (m *Model) IsUniqueTarget(f *Field) bool {
	if f.PrimaryKey || f.Unique {
		return true
	}
	sets := slices.Clone(m.uniqueTogether)
	for _, c := range m.constraints {
		if u, ok := c.(UniqueConstraint); ok && len(u.Expressions) == 0 && u.Condition.empty() {
			sets = append(sets, u.Fields)
		}
	}
	for _, set := range sets {
		if len(set) == 1 && set[0] == f.Name {
			return true
		}
	}
	return false
}
