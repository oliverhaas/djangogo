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

// structFields returns the fields of the model struct st named name, the
// options of fields of the abstract bases it embeds, inner bases first, and
// the index sequence of its orm.RelCache. It descends into the embedded
// abstract bases, as Django's ModelBase.__new__ copies the fields of an
// abstract parent into the child. A field nearer to st hides a field of the
// same Go name further down, of two at the same depth the first one wins,
// and a method that st declares hides a field of a base.
func (r *Registry) structFields(name string, st reflect.Type) ([]structField, []fieldOptions, []int, error) {
	var all []structField
	var bases []fieldOptions
	var cacheIndex []int
	var walk func(t reflect.Type, prefix []int, depth int) error
	walk = func(t reflect.Type, prefix []int, depth int) error {
		for i := range t.NumField() {
			sf := t.Field(i)
			index := append(slices.Clone(prefix), i)
			if sf.Type == relCacheType {
				if cacheIndex == nil {
					cacheIndex = index
				}
				continue
			}
			if sf.Anonymous {
				if bm, ok := r.byType[sf.Type]; ok {
					return fmt.Errorf(
						"orm: model %s embeds the model %s: multi-table inheritance is not supported; "+
							"for a proxy model declare a Meta method of %s that sets Proxy",
						name, bm.Label(), name)
				}
				if meta, ok := abstractMeta(sf.Type); ok {
					if err := walk(sf.Type, index, depth+1); err != nil {
						return err
					}
					bases = append(bases, fieldOptions{meta: meta, under: index})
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
		return nil, nil, nil, err
	}
	winner := make(map[string]int, len(all))
	for i, f := range all {
		if j, ok := winner[f.sf.Name]; !ok || f.depth < all[j].depth {
			winner[f.sf.Name] = i
		}
	}
	var out []structField
	for i, f := range all {
		if winner[f.sf.Name] != i || (f.depth > 0 && reflectutil.Declares(st, f.sf.Name)) {
			continue
		}
		out = append(out, f)
	}
	return out, bases, cacheIndex, nil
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
