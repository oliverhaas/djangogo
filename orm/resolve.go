package orm

import (
	"errors"
	"slices"
	"sort"
	"strings"
)

// lookupSep separates the parts of a key: relations, the field, and the lookup.
const lookupSep = "__"

// ErrFieldError is matched by every *FieldError, so a caller can test for an
// unresolvable key with errors.Is.
var ErrFieldError = errors.New("orm: field error")

// FieldError reports a key that does not name a field, relation, annotation,
// or lookup of a model. It is the counterpart of Django's FieldError and keeps
// Django's wording after the model name.
type FieldError struct {
	// Model is the name of the model the key was resolved against.
	Model string
	// Message describes the problem, for example
	// "cannot resolve keyword 'x' into field. Choices are: id, name".
	Message string
}

// Error returns the message prefixed with the package and model name.
func (e *FieldError) Error() string { return "orm: " + e.Model + ": " + e.Message }

// Is reports whether target is ErrFieldError.
func (e *FieldError) Is(target error) bool { return target == ErrFieldError }

// hop is one join of a relation traversal: the rows of the target's table
// whose toColumn equals fromColumn of the table the hop starts from.
type hop struct {
	fromColumn string
	target     *Model
	toColumn   string
	// nullable reports that the hop may match no row, so that a filter must
	// not silently drop the starting row (a nullable foreign key).
	nullable bool
	// many reports that the hop may match several rows: a reverse foreign key,
	// a many-to-many relation or a generic relation.
	many bool
	// generic is set when the hop follows a generic relation. The join then
	// also requires the content type column of the related table to refer to
	// the content type of generic.Model.
	generic *GenericRelation
	// genericOnParent reports that the content type column belongs to the
	// table the hop starts from: the hop leads from the related model back
	// to the model of the generic relation (its related_query_name).
	genericOnParent bool
	// filtered is set on the last hop of a FilteredRelation. Its join is
	// not shared with the plain relation, and its ON clause also holds the
	// condition of filtered.
	filtered *filteredRelation
}

// relationPath describes how a named relation of a model is traversed.
type relationPath struct {
	// hops are the joins from the model to target, in traversal order.
	hops []hop
	// target is the model the relation leads to.
	target *Model
	// local is the field of the starting model whose column already holds the
	// value of targetKey, which is the case for a forward foreign key or O2O.
	// A key that ends on the relation, or on targetKey, then needs no join.
	// It is nil for a reverse or M2M relation.
	local *Field
	// through and throughLocal are set for an M2M relation (forward or reverse),
	// where the first hop reaches the through table and throughLocal already
	// holds the value of targetKey, so a key ending on the relation or on
	// targetKey trims the second hop.
	through      *Model
	throughLocal *Field
	// targetKey is the field of target that local or throughLocal holds the
	// value of: the field of the tag to_field=, or the primary key.
	targetKey *Field
	// m2m reports that this relation traverses a many-to-many relation.
	m2m bool
	// reverse is set when the relation traverses a reverse FK, O2O, or M2M.
	reverse *ReverseRelation
}

// isForwardToOne reports whether k is a forward single-valued relation (FK or O2O).
func isForwardToOne(k RelKind) bool { return k == RelFK || k == RelO2O }

// lookupName resolves one part of a key against model m. It returns the field
// the name addresses, when there is one, and the relation it traverses, when
// it names a relation. A field is addressed by its attribute name ("author"),
// its column ("author_id"), Django's attname for a relation ("<attr>_id"), or
// "pk" for the primary key.
//
// throughHops returns the hops from the table of the model that fk refers
// to into the table of through, the through model that declares or inherits
// fk: one hop when that table holds the column of fk. A through model under
// multi-table inheritance holds an inherited fk in the table of an ancestor:
// the hops then join that table and go down the parent links to the table of
// through, whose rows alone belong to the relation, as the path of Django's
// inherited foreign key does.
func throughHops(through *Model, fk *Field, nullable bool) []hop {
	h := hop{
		fromColumn: fk.Rel.TargetKey().Column,
		target:     through,
		toColumn:   fk.Column,
		nullable:   nullable,
		many:       true,
	}
	anc := fk.inheritedFrom
	if anc == nil || through.ConcreteModel() == anc {
		return []hop{h}
	}
	path := ancestorPath(through, anc)
	if path == nil {
		return []hop{h}
	}
	down := make([]hop, 0, len(path))
	cur := through
	for _, link := range path {
		parent := link.Rel.Target
		down = append(down, hop{fromColumn: parent.pk.Column, target: cur, toColumn: link.Column, nullable: nullable})
		cur = parent
	}
	h.target = anc
	slices.Reverse(down)
	return append([]hop{h}, down...)
}

// m2mHops returns the hops of a many-to-many relation through the model
// through: from the model that in refers to into the table of through, and
// out of it along out, to the model that out refers to. An out that through
// inherits under multi-table inheritance first joins the table of the
// ancestor that holds its column.
func m2mHops(through *Model, in, out *Field) []hop {
	hops := throughHops(through, in, true)
	if anc := out.inheritedFrom; anc != nil && through.ConcreteModel() != anc {
		up, _ := ancestorHops(through, anc)
		for i := range up {
			up[i].nullable = true
		}
		hops = append(hops, up...)
	}
	return append(hops, hop{
		fromColumn: out.Column,
		target:     out.Rel.Target,
		toColumn:   out.Rel.TargetKey().Column,
		nullable:   out.Null,
	})
}

// Forward M2M fields and reverse relations (reverse FK, O2O, and M2M) are
// matched when no concrete field of m carries name.
func lookupName(m *Model, name string) (*Field, *relationPath, bool) {
	if f, ok := lookupField(m, name); ok {
		if f.Rel == nil || !isForwardToOne(f.Rel.Kind) || f.Rel.Target == nil || f.Rel.Target.PrimaryKey() == nil {
			return f, nil, true
		}
		// The column of an inherited relation is in the table of the
		// ancestor that declares it.
		hops := []hop{{
			fromColumn: f.Column,
			target:     f.Rel.Target,
			toColumn:   f.Rel.TargetKey().Column,
			nullable:   f.Null,
		}}
		if f.inheritedFrom != nil {
			up, _ := ancestorHops(m, f.inheritedFrom)
			hops = append(up, hops...)
		}
		return f, &relationPath{
			hops:      hops,
			target:    f.Rel.Target,
			local:     f,
			targetKey: f.Rel.TargetKey(),
		}, true
	}
	if f, ok := m.byM2MAttr[name]; ok && f.inheritedFrom == nil && m.PrimaryKey() != nil &&
		f.Rel != nil && f.Rel.Target != nil && f.Rel.Target.PrimaryKey() != nil &&
		f.Rel.Through != nil && f.Rel.SourceField != nil && f.Rel.TargetField != nil {
		return nil, &relationPath{
			hops:         m2mHops(f.Rel.Through, f.Rel.SourceField, f.Rel.TargetField),
			target:       f.Rel.Target,
			through:      f.Rel.Through,
			throughLocal: f.Rel.TargetField,
			targetKey:    f.Rel.TargetField.Rel.TargetKey(),
			m2m:          true,
		}, true
	}
	if rev, ok := m.lookupReverseQuery(name); ok && m.PrimaryKey() != nil && rev.Source.PrimaryKey() != nil {
		if rev.Kind == RelM2M {
			rel := rev.Field.Rel
			if rel != nil && rel.Through != nil && rel.SourceField != nil && rel.TargetField != nil {
				return nil, &relationPath{
					hops:         m2mHops(rel.Through, rel.TargetField, rel.SourceField),
					target:       rev.Source,
					through:      rel.Through,
					throughLocal: rel.SourceField,
					targetKey:    rel.SourceField.Rel.TargetKey(),
					m2m:          true,
					reverse:      rev,
				}, true
			}
			return nil, nil, false
		}
		return nil, &relationPath{
			hops: []hop{{
				fromColumn: rev.Field.Rel.TargetKey().Column,
				target:     rev.Source,
				toColumn:   rev.Field.Column,
				nullable:   true,
				many:       rev.Kind == RelFK,
			}},
			target:  rev.Source,
			reverse: rev,
		}, true
	}
	if gr, ok := m.GenericRelation(name); ok && gr.Related != nil {
		return nil, genericPath(gr), true
	}
	if gr, ok := m.byGenericQuery[name]; ok {
		return nil, genericQueryPath(gr), true
	}
	return lookupParent(m, name)
}

// lookupParent resolves name against the parents of m under multi-table
// inheritance, in their order, for the relations of a parent that m holds no
// field of: the reverse and generic relations and the many-to-many fields of
// the parent. The relation then starts with the join to the parent. The
// reverse relation of a parent link of the parent is no relation of m, as in
// Django's Options._get_fields.
func lookupParent(m *Model, name string) (*Field, *relationPath, bool) {
	for _, p := range m.mtiParents {
		if p.unbound {
			continue
		}
		if f, rel, ok := lookupParentVia(p.link, name); ok {
			return f, rel, true
		}
	}
	return nil, nil, false
}

// lookupParentVia is lookupParent for the parent that link leads to.
func lookupParentVia(link *Field, name string) (*Field, *relationPath, bool) {
	parent := link.Rel.Target
	f, rel, ok := lookupName(parent, name)
	if !ok || rel == nil || rel.local != nil {
		return nil, nil, false
	}
	if rel.reverse != nil && rel.reverse.Field.Rel != nil && rel.reverse.Field.Rel.ParentLink {
		return nil, nil, false
	}
	up := hop{fromColumn: link.Column, target: parent, toColumn: parent.pk.Column}
	out := *rel
	out.hops = append([]hop{up}, rel.hops...)
	return f, &out, true
}

// lookupField finds the field of m addressed by name: "pk", an attribute
// name or a relation's attname, as Django's Options.get_field. A column name
// addresses no field.
func lookupField(m *Model, name string) (*Field, bool) {
	if name == "pk" {
		return m.pk, m.pk != nil
	}
	if f, ok := m.byAttr[name]; ok {
		return f, true
	}
	if attr, ok := strings.CutSuffix(name, "_id"); ok {
		if f, found := m.byAttr[attr]; found && f.Rel != nil {
			return f, true
		}
	}
	return nil, false
}

// attname returns Django's attname of f: the attribute name, with "_id"
// appended for a relation. It is the key of a field in Values() rows.
func attname(f *Field) string {
	if f.Rel != nil {
		return f.Attr + "_id"
	}
	return f.Attr
}

// pathNames holds what the first part of a key can name besides a field of
// the model: an annotation, which a FieldError lists among the choices, or a
// filtered relation.
type pathNames struct {
	annotations []string
	filtered    []*filteredRelation
	// extra holds the names of the Select columns of Extra, which only the
	// choices of the error of a Values key list.
	extra []string
}

// choices returns the names of n for the choices of a FieldError.
func (n pathNames) choices() []string {
	out := slices.Concat(n.annotations, n.extra)
	for _, fr := range n.filtered {
		out = append(out, fr.name)
	}
	return out
}

// filteredRelation returns the filtered relation named name, or nil.
func (n pathNames) filteredRelation(name string) *filteredRelation {
	for _, fr := range n.filtered {
		if fr.name == name {
			return fr
		}
	}
	return nil
}

// fieldChoices lists the keys that address a field or reverse relation of m,
// sorted, for the "Choices are" part of a FieldError. extra names
// (annotations) are included.
func fieldChoices(m *Model, extra []string) string {
	seen := make(map[string]bool)
	for _, f := range m.fields {
		seen[f.Attr] = true
		seen[attname(f)] = true
	}
	for _, f := range m.m2mFields {
		seen[f.Attr] = true
	}
	for _, rev := range m.reverseRels {
		if !rev.Hidden {
			seen[rev.QueryName] = true
		}
	}
	for _, pf := range m.privateFields {
		seen[pf.Attr] = true
	}
	for name := range m.byGenericQuery {
		seen[name] = true
	}
	for _, parent := range m.Parents() {
		for _, rev := range parent.reverseRels {
			if !rev.Hidden && (rev.Field.Rel == nil || !rev.Field.Rel.ParentLink) {
				seen[rev.QueryName] = true
			}
		}
		for name := range parent.byGenericQuery {
			seen[name] = true
		}
	}
	for _, name := range extra {
		seen[name] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// fieldPath is a key resolved against a model: the joins to follow, the
// column the key ends on, and the parts that named no field.
type fieldPath struct {
	// hops are the joins from the starting model to the model owning field.
	hops []hop
	// field is the column the key addresses.
	field *Field
	// model owns field.
	model *Model
	// targetModel is set when an M2M relation trimmed its second hop, recording
	// the logical target model of the relation.
	targetModel *Model
	// rest holds the trailing parts that are not fields: the lookup.
	rest []string
	// relation reports that the key ended on a relation rather than on a
	// plain field.
	relation bool
	// m2m reports that the key ended on a many-to-many relation.
	m2m bool
	// reverse is set when the key ended on a reverse relation.
	reverse *ReverseRelation
	// keyWasPK reports that the final resolved segment was literally "pk".
	keyWasPK bool
	// trimmed holds the hops of a trailing relation whose join is not needed,
	// because field already holds the key of its target.
	trimmed []hop
}

// forwardKey reports whether the key ended on a forward foreign key or
// one-to-one relation that is answered from its local column.
func (p fieldPath) forwardKey() bool {
	return p.relation && p.targetModel == nil && p.reverse == nil &&
		p.field != nil && p.field.Rel != nil && p.field.Rel.Target != nil
}

// valueKind returns the kind of the value of the column of p: the kind of
// its field, or for a forward relation the kind of the field of the target
// that the column holds, as Django's ForeignKey.get_col reads the column
// with the target field.
func (p fieldPath) valueKind() Kind { return preparingField(p.field).Kind }

// expectedModel returns the model type expected when a model instance is passed
// as the filter value for this path, or nil when no model check applies.
func (p fieldPath) expectedModel() *Model {
	if p.targetModel != nil {
		return p.targetModel
	}
	if p.reverse != nil {
		return p.model
	}
	if p.keyWasPK {
		return p.model
	}
	if p.field != nil && p.field.Rel != nil && p.field.Rel.Target != nil {
		return p.field.Rel.Target
	}
	if p.field != nil && p.field.PrimaryKey {
		return p.model
	}
	return nil
}

// resolvePath walks the parts of a key from model m, following relations for
// as long as the next part names a field of the model reached, the way
// Django's Query.names_to_path does. The first part must resolve, to a field
// or to a filtered relation of names; the choices of the error when it does
// not include the names.
//
// A key that ends on a forward foreign key, or on the primary key of its
// target, is answered from the local foreign-key column without a join. A
// filtered relation is never answered that way, because its join holds its
// condition.
func resolvePath(m *Model, parts []string, names pathNames) (fieldPath, error) {
	p := fieldPath{model: m}
	var pending *relationPath
	var pendingWasPK bool
	for i, name := range parts {
		scope := p.model
		if pending != nil {
			scope = pending.target
		}
		f, rel, ok := lookupName(scope, name)
		if !ok && i == 0 {
			if fr := names.filteredRelation(name); fr != nil {
				pending = fr.path()
				continue
			}
		}
		if !ok {
			if _, private := scope.PrivateField(name); private {
				return p, &FieldError{
					Model: m.Name(),
					Message: "Field '" + name + "' does not generate an automatic reverse relation and " +
						"therefore cannot be used for reverse querying. If it is a GenericForeignKey, " +
						"consider adding a GenericRelation.",
				}
			}
			if i == 0 {
				return p, &FieldError{
					Model:   m.Name(),
					Message: "cannot resolve keyword '" + name + "' into field. Choices are: " + fieldChoices(m, names.choices()),
				}
			}
			p.rest = parts[i:]
			break
		}
		if pending != nil {
			if pending.local != nil && rel == nil && f == pending.targetKey {
				// "author__id" is the local "author_id" column.
				p.field = pending.local
				p.trimmed = pending.hops
				p.rest = parts[i+1:]
				return p, nil
			}
			if pending.throughLocal != nil && rel == nil && f == pending.targetKey {
				// "publications__id" is the through table's "publication_id" column.
				p.hops = append(p.hops, pending.hops[:len(pending.hops)-1]...)
				p.field = pending.throughLocal
				p.model = pending.through
				p.targetModel = pending.target
				p.m2m = pending.m2m
				p.reverse = pending.reverse
				p.keyWasPK = name == "pk"
				p.trimmed = pending.hops[len(pending.hops)-1:]
				p.rest = parts[i+1:]
				return p, nil
			}
			p.hops = append(p.hops, pending.hops...)
			p.model = pending.target
			pending = nil
		}
		if rel != nil {
			pending = rel
			pendingWasPK = name == "pk"
			continue
		}
		p.field = f
		p.keyWasPK = name == "pk"
		p.rest = parts[i+1:]
		return p, nil
	}
	if pending == nil {
		return p, &FieldError{Model: m.Name(), Message: "cannot resolve an empty keyword into field"}
	}
	// The key ended on a relation.
	p.relation = true
	p.keyWasPK = pendingWasPK
	if pending.local != nil {
		p.field = pending.local
		p.trimmed = pending.hops
		return p, nil
	}
	if pending.throughLocal != nil {
		p.hops = append(p.hops, pending.hops[:len(pending.hops)-1]...)
		p.model = pending.through
		p.field = pending.throughLocal
		p.targetModel = pending.target
		p.m2m = pending.m2m
		p.reverse = pending.reverse
		p.trimmed = pending.hops[len(pending.hops)-1:]
		return p, nil
	}
	p.hops = append(p.hops, pending.hops...)
	p.model = pending.target
	p.field = pending.target.PrimaryKey()
	p.reverse = pending.reverse
	return p, nil
}

// resolveFieldPath resolves a key that must name a field, optionally followed
// by transforms ("pub_date__year"), as in OrderBy, Values, and F. Any other
// trailing part is an error, worded as Django words it.
func resolveFieldPath(m *Model, key string, names pathNames) (fieldPath, error) {
	p, err := resolvePath(m, strings.Split(key, lookupSep), names)
	if err != nil {
		return p, err
	}
	if len(p.rest) == 0 || (!p.relation && validTransforms(p.field.Kind, p.rest)) {
		return p, nil
	}
	// A transform after a forward relation reads its column, as Django trims
	// the join and transforms the foreign key: "date__month".
	if p.forwardKey() && validTransforms(p.valueKind(), p.rest) {
		return p, nil
	}
	if p.relation {
		target := p.model
		if p.targetModel != nil {
			target = p.targetModel
		} else if p.reverse == nil {
			if rel := p.field.Rel; rel != nil && rel.Target != nil {
				target = rel.Target
			}
		}
		return p, &FieldError{
			Model:   m.Name(),
			Message: "cannot resolve keyword '" + p.rest[0] + "' into field. Choices are: " + fieldChoices(target, nil),
		}
	}
	return p, &FieldError{
		Model:   m.Name(),
		Message: "cannot resolve keyword '" + p.rest[0] + "' into field. Join on '" + p.field.Attr + "' not permitted.",
	}
}

// LookupPathInfo describes the result of resolving a "__"-separated field,
// relation, or lookup path against a Model.
type LookupPathInfo struct {
	// Field is the terminal concrete field addressed by the path, or the
	// declared M2M field when the path ends on a forward many-to-many relation.
	Field *Field
	// Model is the model that owns Field.
	Model *Model
	// TargetModel is the logical target model when the path ends on a relation
	// (or on a forward relation's primary key).
	TargetModel *Model
	// Lookup is the trailing ORM lookup name (such as "exact" or "icontains"),
	// or "" when no explicit lookup was given.
	Lookup string
	// IsRelation reports whether the path ended on a relation rather than a
	// scalar field.
	IsRelation bool
	// IsM2M reports whether the path ended on a forward or reverse M2M relation.
	IsM2M bool
	// Reverse is set when the path ended on a reverse relation.
	Reverse *ReverseRelation
	// SpawnsDuplicates reports whether any join hop along the path traverses a
	// multi-valued relation (reverse FK, forward M2M, or reverse M2M).
	SpawnsDuplicates bool
	// RelationParts holds the path segments up to and including the terminal
	// relation or field, excluding any trailing lookup.
	RelationParts []string
}

// ResolveLookupPath resolves lookupPath against m using the ORM's relation path
// resolver. It returns false when the path cannot be resolved or carries an
// unknown trailing lookup.
func ResolveLookupPath(m *Model, lookupPath string) (LookupPathInfo, bool) {
	if m == nil || lookupPath == "" {
		return LookupPathInfo{}, false
	}
	parts := strings.Split(lookupPath, lookupSep)
	p, err := resolvePath(m, parts, pathNames{})
	if err != nil {
		return LookupPathInfo{}, false
	}
	var lookup string
	switch len(p.rest) {
	case 0:
	case 1:
		if !knownLookup(p.rest[0]) && !registeredLookup(p, p.rest[0]) {
			return LookupPathInfo{}, false
		}
		lookup = p.rest[0]
	default:
		return LookupPathInfo{}, false
	}

	spawns := false
	for _, h := range p.hops {
		if h.many {
			spawns = true
			break
		}
	}
	if !spawns {
		for _, h := range p.trimmed {
			if h.many {
				spawns = true
				break
			}
		}
	}

	relParts := parts[:len(parts)-len(p.rest)]
	info := LookupPathInfo{
		Field:            p.field,
		Model:            p.model,
		TargetModel:      p.targetModel,
		Lookup:           lookup,
		IsRelation:       p.relation,
		IsM2M:            p.m2m,
		Reverse:          p.reverse,
		SpawnsDuplicates: spawns,
		RelationParts:    relParts,
	}

	// Populate TargetModel for forward FK/O2O and reverse relations, and
	// surface the declared M2M field (for verbose names) on forward M2M paths.
	switch {
	case p.reverse != nil:
		info.TargetModel = p.reverse.Source
	case p.m2m && len(relParts) > 0:
		owner := m
		for _, seg := range relParts[:len(relParts)-1] {
			_, rel, ok := lookupName(owner, seg)
			if !ok || rel == nil {
				owner = nil
				break
			}
			owner = rel.target
		}
		if owner != nil {
			if mf, ok := owner.byM2MAttr[relParts[len(relParts)-1]]; ok {
				info.Field = mf
				info.Model = owner
			}
		}
	case p.field != nil && p.field.Rel != nil && p.field.Rel.Target != nil:
		info.TargetModel = p.field.Rel.Target
	}

	return info, true
}

// registeredLookup reports whether RegisterLookup registered name for the
// kind of the scalar field that p ends on.
func registeredLookup(p fieldPath, name string) bool {
	if p.relation || p.field == nil {
		return false
	}
	_, ok := lookupRegistry.get(p.field.Kind, name)
	return ok
}

// LookupSpawnsDuplicates reports whether filtering by lookupPath on model m
// traverses any multi-valued relation (reverse FK or M2M) and can therefore
// produce duplicate rows without DISTINCT, matching Django's
// lookup_spawns_duplicates.
func LookupSpawnsDuplicates(m *Model, lookupPath string) bool {
	info, ok := ResolveLookupPath(m, lookupPath)
	return ok && info.SpawnsDuplicates
}
