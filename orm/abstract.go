package orm

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/internal/reflectutil"
)

// structField is a field of a model struct, or of an abstract base that the
// struct embeds, with the index sequence that leads to it from the model
// struct and its depth, the number of embedded bases on the way.
type structField struct {
	sf    reflect.StructField
	index []int
	depth int
}

// fieldOptions is a Meta whose options of fields (Choices, Validators and
// the others that applyMetaFieldHooks reads) apply to the fields under the
// index sequence under, or to every field when under is nil.
type fieldOptions struct {
	meta  Meta
	under []int
}

// abstractMeta returns the Meta of t when t is the struct of an abstract base
// model: a struct that declares a Meta method that sets Abstract.
func abstractMeta(t reflect.Type) (Meta, bool) {
	if t.Kind() != reflect.Struct || !reflectutil.Declares(t, "Meta") {
		return Meta{}, false
	}
	wm, ok := reflect.New(t).Interface().(withMeta)
	if !ok {
		return Meta{}, false
	}
	meta := wm.Meta()
	return meta, meta.Abstract
}

// modelMeta returns the Meta of the model struct st named name, whose pointer
// is model. A Meta method that st declares gives its Meta. One that Go
// promotes from an abstract base gives the Meta of the base without
// Abstract, as Django installs the Meta of an abstract parent with
// abstract=False on a child without a Meta of its own; inherited reports
// that case. One that Go promotes from a registered model gives no options,
// as Django's child of a concrete model does not inherit its Meta.
func (r *Registry) modelMeta(name string, st reflect.Type, model any) (meta Meta, inherited bool, err error) {
	wm, ok := model.(withMeta)
	if !ok {
		return Meta{}, false, nil
	}
	meta = wm.Meta()
	if reflectutil.Declares(st, "Meta") {
		if meta.Abstract {
			return Meta{}, false, fmt.Errorf(
				"orm: model %s is abstract (Meta.Abstract): embed it in the struct of a model instead of registering it",
				name)
		}
		return meta, false, nil
	}
	if _, ok := r.byType[metaProvider(st)]; ok {
		return Meta{}, false, nil
	}
	meta.Abstract = false
	return meta, true, nil
}

// metaProvider returns the type of the field embedded in st whose Meta
// method Go promotes to st, or nil.
func metaProvider(st reflect.Type) reflect.Type {
	for i := range st.NumField() {
		sf := st.Field(i)
		if !sf.Anonymous {
			continue
		}
		if _, ok := sf.Type.MethodByName("Meta"); ok {
			return sf.Type
		}
		if sf.Type.Kind() != reflect.Pointer {
			if _, ok := reflect.PointerTo(sf.Type).MethodByName("Meta"); ok {
				return sf.Type
			}
		}
	}
	return nil
}

// structLayout is what the struct of a model declares: its fields, those of
// the embedded abstract bases included, the options of fields of the bases,
// inner bases first, the index sequence of its orm.RelCache, and the parent
// model it embeds for multi-table inheritance with the index and the orm tag
// of the embedded struct. more are the further parent models, in the order
// of the embedded structs.
type structLayout struct {
	fields      []structField
	bases       []fieldOptions
	cacheIndex  []int
	parent      *Model
	parentIndex []int
	parentTag   string
	more        []embeddedParent
}

// embeddedParent is a registered model that the struct of a model embeds,
// with the index and the orm tag of the embedded struct.
type embeddedParent struct {
	model *Model
	index []int
	tag   string
}

// structFields returns the layout of the model struct st named name. It
// descends into the embedded abstract bases, as Django's ModelBase.__new__
// copies the fields of an abstract parent into the child. A field nearer to
// st hides a field of the same Go name further down, of two at the same
// depth the first one wins, and a method that st declares hides a field of a
// base. An embedded registered model is the parent of st.
func (r *Registry) structFields(name string, st reflect.Type) (structLayout, error) {
	var lay structLayout
	var all []structField
	var walk func(t reflect.Type, prefix []int, depth int) error
	walk = func(t reflect.Type, prefix []int, depth int) error {
		for i := range t.NumField() {
			sf := t.Field(i)
			index := append(slices.Clone(prefix), i)
			if sf.Type == relCacheType {
				if lay.cacheIndex == nil {
					lay.cacheIndex = index
				}
				continue
			}
			if sf.Anonymous {
				if bm, ok := r.byType[sf.Type]; ok {
					if err := checkParent(name, bm, lay); err != nil {
						return err
					}
					if lay.parent == nil {
						lay.parent, lay.parentIndex, lay.parentTag = bm, index, sf.Tag.Get("orm")
					} else {
						lay.more = append(lay.more, embeddedParent{model: bm, index: index, tag: sf.Tag.Get("orm")})
					}
					continue
				}
				if meta, ok := abstractMeta(sf.Type); ok {
					if err := walk(sf.Type, index, depth+1); err != nil {
						return err
					}
					lay.bases = append(lay.bases, fieldOptions{meta: meta, under: index})
					continue
				}
				if embedsPlainStruct(sf) {
					return fmt.Errorf(
						"orm: model %s embeds %s, which is neither a registered model nor an abstract base "+
							"(register %s first, or declare a Meta method of %s that sets Abstract)",
						name, sf.Type, sf.Type, sf.Type)
				}
			}
			all = append(all, structField{sf: sf, index: index, depth: depth})
		}
		return nil
	}
	if err := walk(st, nil, 0); err != nil {
		return structLayout{}, err
	}
	// A child without a RelCache of its own uses the one of its parent,
	// whose methods Go promotes to the child. Of two parents, Go promotes
	// the RelCache nearer to the child, and the ORM uses the first one when
	// both are at the same depth.
	if lay.cacheIndex == nil && lay.parent != nil {
		parents := append([]embeddedParent{{model: lay.parent, index: lay.parentIndex}}, lay.more...)
		for _, p := range parents {
			if p.model.cacheIndex == nil {
				continue
			}
			if idx := slices.Concat(p.index, p.model.cacheIndex); lay.cacheIndex == nil || len(idx) < len(lay.cacheIndex) {
				lay.cacheIndex = idx
			}
		}
	}
	winner := make(map[string]int, len(all))
	for i, f := range all {
		if j, ok := winner[f.sf.Name]; !ok || f.depth < all[j].depth {
			winner[f.sf.Name] = i
		}
	}
	for i, f := range all {
		if winner[f.sf.Name] != i || (f.depth > 0 && reflectutil.Declares(st, f.sf.Name)) {
			continue
		}
		lay.fields = append(lay.fields, f)
	}
	return lay, nil
}

// checkParent returns the error for parent, a registered model that the
// struct of the model named name embeds, itself or through an abstract base,
// when lay has the same concrete model as a parent already. Django refuses a
// class that lists one base twice.
func checkParent(name string, parent *Model, lay structLayout) error {
	if lay.parent == nil {
		return nil
	}
	earlier := []*Model{lay.parent}
	for _, p := range lay.more {
		earlier = append(earlier, p.model)
	}
	for _, e := range earlier {
		if e.ConcreteModel() == parent.ConcreteModel() {
			return fmt.Errorf("orm: model %s embeds the models %s and %s of one table: a model cannot be a parent twice",
				name, e.Label(), parent.Label())
		}
	}
	return nil
}

// parentLinkOptions are the options of the orm tag of an embedded parent
// model: the name of an explicit parent link, Django's OneToOneField with
// parent_link=True, and the related names of the link.
type parentLinkOptions struct {
	name             string
	relatedName      string
	relatedQueryName string
}

// parseParentLinkTag returns the options of tag, the orm tag of the struct of
// parent that the model named name embeds. It accepts parent_link=<name>,
// related_name= and related_query_name=.
func parseParentLinkTag(name string, parent *Model, tag string) (parentLinkOptions, error) {
	var opts parentLinkOptions
	for token := range strings.SplitSeq(tag, ";") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		key, value, _ := strings.Cut(token, "=")
		switch key {
		case "parent_link":
			opts.name = value
		case "related_name":
			opts.relatedName = value
		case "related_query_name":
			opts.relatedQueryName = value
		default:
			return opts, fmt.Errorf("orm: model %s: unknown option %q on the embedded parent %s "+
				"(use parent_link=, related_name= or related_query_name=)", name, token, parent.Name())
		}
	}
	if opts.name == "" && (opts.relatedName != "" || opts.relatedQueryName != "") {
		return opts, fmt.Errorf("orm: model %s: the related names of the embedded parent %s need parent_link=<name>",
			name, parent.Name())
	}
	return opts, nil
}

// inheritParent returns the fields that the model named name inherits from
// parent, the model it embeds at index, and the fields of its parent link.
// The inherited fields are copies of the fields of parent with the index
// sequences that lead through the embedded struct. The parent link is
// Django's OneToOneField with parent_link=True, the explicit one that opts
// names or the automatic "<parent>_ptr"; it reads and writes the primary key
// of the embedded parent. Of a proxy parent, the fields and the parent link
// are those of its concrete model.
func inheritParent(parent *Model, index []int, opts parentLinkOptions) (fields, m2m []*Field, link *Field) {
	concrete := parent.ConcreteModel()
	prefix := func(fi []int) []int {
		if fi == nil {
			return nil
		}
		return slices.Concat(index, fi)
	}
	inherit := func(f *Field) *Field {
		cp := *f
		cp.Index = prefix(f.Index)
		if cp.inheritedFrom == nil {
			cp.inheritedFrom = concrete
		}
		return &cp
	}
	for _, f := range parent.fields {
		fields = append(fields, inherit(f))
	}
	for _, f := range parent.m2mFields {
		m2m = append(m2m, inherit(f))
	}
	attr := strings.ToLower(concrete.Name()) + "_ptr"
	if opts.name != "" {
		attr = opts.name
	}
	link = &Field{
		Name:     concrete.Name(),
		Attr:     attr,
		Column:   attr + "_id",
		Kind:     KindInt,
		Unique:   true,
		Index:    prefix(parent.pk.Index),
		Editable: false,
		Rel: &Relation{
			Kind:       RelO2O,
			Column:     attr + "_id",
			OnDelete:   OnDeleteCascade,
			targetType: concrete.goType,
			Target:     concrete,
			ParentLink: true,

			RelatedName:      opts.relatedName,
			RelatedQueryName: opts.relatedQueryName,
		},
	}
	applyFKTargetKind(link, parent.pk)
	return fields, m2m, link
}

// inheritPrivateFields returns copies of the private fields and generic
// relations of parent, the model that the model named name embeds at index,
// as Django's ModelBase copies the private fields of a parent. An inherited
// generic relation has no related query name: its reverse relation is the
// one of parent, as Django's GenericRelation with mti_inherited. A local
// field of the same name as an inherited private field is Django's
// FieldError.
func inheritPrivateFields(name string, parent *Model, index []int, local []*Field, localPrivate []*PrivateField) ([]*PrivateField, []*GenericRelation, error) {
	names := make(map[string]bool, len(local)+len(localPrivate))
	for _, f := range local {
		names[f.Attr] = true
	}
	for _, pf := range localPrivate {
		names[pf.Attr] = true
	}
	private := make([]*PrivateField, 0, len(parent.privateFields))
	for _, pf := range parent.privateFields {
		if names[pf.Attr] {
			return nil, nil, fmt.Errorf("orm: local field '%s' in class '%s' clashes with field of the same name from base class '%s'", //nolint:revive,staticcheck // Django's message
				pf.Attr, name, parent.Name())
		}
		cp := *pf
		cp.Index = slices.Concat(index, pf.Index)
		private = append(private, &cp)
	}
	rels := make([]*GenericRelation, 0, len(parent.genericRels))
	for _, gr := range parent.genericRels {
		cp := *gr
		cp.QueryName = ""
		rels = append(rels, &cp)
	}
	return private, rels, nil
}

// mergeInherited adds to inherited, the fields that a model inherits from
// its earlier parents, the fields more that it inherits from a further
// parent. A field of a common ancestor that inherited holds already, with
// the same key, comes once, as Django's Options._get_fields lists it once
// under diamond inheritance. It keeps its place and takes the struct field
// that Go promotes: the one nearer to the struct of the model, and of two at
// the same depth the first one.
func mergeInherited(inherited, more []*Field, key func(*Field) string) []*Field {
	for _, f := range more {
		i := slices.IndexFunc(inherited, func(g *Field) bool {
			return g.inheritedFrom == f.inheritedFrom && key(g) == key(f)
		})
		if i < 0 {
			inherited = append(inherited, f)
			continue
		}
		if len(f.Index) < len(inherited[i].Index) {
			inherited[i].Index = f.Index
		}
	}
	return inherited
}

// mergePrivateFields adds to inherited the private fields more of a further
// parent, a private field of a common ancestor once, as mergeInherited does.
func mergePrivateFields(inherited, more []*PrivateField) []*PrivateField {
	for _, pf := range more {
		i := slices.IndexFunc(inherited, func(g *PrivateField) bool { return g.Attr == pf.Attr })
		if i < 0 {
			inherited = append(inherited, pf)
			continue
		}
		if len(pf.Index) < len(inherited[i].Index) {
			inherited[i].Index = pf.Index
		}
	}
	return inherited
}

// mergeGenericRelations adds to inherited the generic relations more of a
// further parent, a generic relation of a common ancestor once.
func mergeGenericRelations(inherited, more []*GenericRelation) []*GenericRelation {
	for _, gr := range more {
		if !slices.ContainsFunc(inherited, func(g *GenericRelation) bool { return g.Model == gr.Model && g.Name == gr.Name }) {
			inherited = append(inherited, gr)
		}
	}
	return inherited
}

// clashesWithParent checks the fields local of the model named name against
// the fields inherited from parent, the model it embeds at parentIndex, and
// against link, its parent link. Of a local field of an embedded abstract
// base and an inherited field of the same name, the one nearer to the model
// struct wins and of two at the same depth the first one, as of two bases
// in Django the first one; it returns the local fields that lose. Any
// other clash is an error: Django's FieldError for a field the struct
// declares itself and its parent declares too, where parent is embedded
// directly, or its check models.E006, which registration reports as well.
func clashesWithParent(name string, parent *Model, parentIndex []int, local, inherited []*Field, link *Field) (map[*Field]bool, error) {
	parent = parent.ConcreteModel()
	attrs := make(map[string]*Field, len(inherited))
	for _, f := range inherited {
		attrs[f.Attr] = f
	}
	var lost map[*Field]bool
	for _, f := range local {
		pf, ok := attrs[f.Attr]
		if !ok {
			continue
		}
		if len(pf.Index) < len(f.Index) || len(pf.Index) == len(f.Index) && slices.Compare(pf.Index, f.Index) < 0 {
			if lost == nil {
				lost = make(map[*Field]bool)
			}
			lost[f] = true
			continue
		}
		if len(f.Index) == 1 && len(parentIndex) == 1 && pf.inheritedFrom == parent {
			return nil, fmt.Errorf("orm: local field '%s' in class '%s' clashes with field of the same name from base class '%s'", //nolint:revive,staticcheck // Django's message
				f.Attr, name, parent.Name())
		}
		return nil, fmt.Errorf("orm: model %s: the field '%s' clashes with the field '%s' from model '%s'", //nolint:revive,staticcheck // Django's message
			name, f.Attr, pf.Attr, pf.inheritedFrom.LabelLower())
	}
	for _, f := range local {
		if f.Attr == link.Attr && !lost[f] && link.Attr != strings.ToLower(parent.ConcreteModel().Name())+"_ptr" {
			return nil, fmt.Errorf("orm: model %s: the field '%s' clashes with the parent link '%s' to '%s'",
				name, f.Attr, link.Attr, parent.Name())
		}
		if f.Attr == link.Attr && !lost[f] {
			return nil, fmt.Errorf("orm: auto-generated field '%s' in class '%s' for parent_link to base class '%s' clashes with declared field of the same name", //nolint:revive,staticcheck // Django's message
				link.Attr, name, parent.Name())
		}
	}
	return lost, nil
}

// embedsPlainStruct reports whether sf, an embedded field, is a struct that
// declares no field of a model: no relation, no private field and no JSON
// column.
func embedsPlainStruct(sf reflect.StructField) bool {
	if sf.Type.Kind() != reflect.Struct || sf.Type.Implements(privateFieldIface) || tagHasToken(sf.Tag.Get("orm"), "type=json") {
		return false
	}
	_, rel := reflect.Zero(sf.Type).Interface().(relationMarker)
	return !rel
}

// defaultRelatedNames gives each relation of fields without a related name
// the related name name, Django's Meta.default_related_name.
func defaultRelatedNames(name string, fields []*Field) {
	if name == "" {
		return
	}
	for _, f := range fields {
		if f.Rel != nil && f.Rel.RelatedName == "" {
			f.Rel.RelatedName = name
		}
	}
}

// expandRelatedNames replaces "%(class)s", "%(model_name)s" and
// "%(app_label)s" in the related names of the relations of the model named
// name in the app app, as Django's RelatedField.contribute_to_class does.
// related_query_name knows no "%(model_name)s", as in Django.
func expandRelatedNames(app, name string, fields []*Field, genericRels []*GenericRelation) {
	class, label := strings.ToLower(name), strings.ToLower(app)
	related := strings.NewReplacer("%(class)s", class, "%(model_name)s", class, "%(app_label)s", label)
	query := strings.NewReplacer("%(class)s", class, "%(app_label)s", label)
	for _, f := range fields {
		if f.Rel == nil {
			continue
		}
		f.Rel.RelatedName = related.Replace(f.Rel.RelatedName)
		f.Rel.RelatedQueryName = query.Replace(f.Rel.RelatedQueryName)
	}
	for _, gr := range genericRels {
		gr.QueryName = query.Replace(gr.QueryName)
	}
}
