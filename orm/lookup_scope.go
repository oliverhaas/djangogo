package orm

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// transformKey names a transform of the values of a kind: the key of the
// lookups of RegisterTransformLookup.
type transformKey struct {
	input Kind
	name  string
}

// fieldTransforms and fieldLookups hold the transforms and lookups of
// Field.RegisterTransform and Field.RegisterLookup by field.
var (
	fieldTransforms registry[*Field, registeredTransform]
	fieldLookups    registry[*Field, func(lhs, rhs any) Expr]
)

// transformLookups holds the lookups of RegisterTransformLookup by transform.
var transformLookups registry[transformKey, func(lhs, rhs any) Expr]

// relationLookups holds the lookups of RegisterRelationLookup.
var relationLookups registry[struct{}, func(lhs, rhs any) Expr]

// RegisterLookup makes fn the lookup name of field f only, Django's
// register_lookup on a field instance:
//
//	f, _ := m.GetField("name")
//	f.(*orm.Field).RegisterLookup("sw", orm.StartsWith)
//
// makes "name__sw" the "startswith" lookup of that field, and of no other
// field of its kind. fn is called as the fn of the package-level
// RegisterLookup is. The lookup takes the place of one of the same name that
// RegisterLookup registered for the kind of f, and of a built-in lookup.
//
// On a foreign key or one-to-one field, the lookup compares the column of
// the field, and a model instance as the value stands for its primary key,
// as Django's related lookups prepare it. A later registration of a name
// takes the place of an earlier one. RegisterLookup returns the function
// that removes the lookup again. It panics on an empty name, a name with
// "__" or a nil fn.
func (f *Field) RegisterLookup(name string, fn func(lhs, rhs any) Expr) (unregister func()) {
	checkRegistration("Field.RegisterLookup", name, fn == nil)
	return fieldLookups.add(f, name, fn)
}

// RegisterTransform makes fn the transform name of field f only, Django's
// register_lookup of a Transform on a field instance. It is the
// package-level RegisterTransform for one field: the transform takes the
// place of one of the same name of the kind of f. On a foreign key or
// one-to-one field, the transform reads the column of the field, the value
// of the primary key of the target:
//
//	f, _ := m.GetField("date")
//	f.(*orm.Field).RegisterTransform("year", orm.ExtractYear)
//
// makes Filter("date__year", 2020) match the rows whose foreign key holds a
// datetime of 2020. The lookups of the value of the transform are those of
// its kind. RegisterTransform returns the function that removes the
// transform again. It panics on an empty name, a name with "__" or a nil fn.
func (f *Field) RegisterTransform(name string, fn func(arg any) Expr) (unregister func()) {
	checkRegistration("Field.RegisterTransform", name, fn == nil)
	return fieldTransforms.add(f, name, registeredTransform{fn: fn})
}

// RegisterBilateralTransform is Field.RegisterTransform for a transform that
// also applies to the value of the lookup, as RegisterBilateralTransform
// registers one for a kind.
func (f *Field) RegisterBilateralTransform(name string, fn func(arg any) Expr) (unregister func()) {
	checkRegistration("Field.RegisterBilateralTransform", name, fn == nil)
	return fieldTransforms.add(f, name, registeredTransform{fn: fn, bilateral: true})
}

// RegisterTransformLookup makes fn the lookup name of the value of the
// transform of kind k named transform, Django's register_lookup on a
// Transform class. After
//
//	orm.RegisterTransform(orm.KindInt, "div3", div3)
//	orm.RegisterTransformLookup(orm.KindInt, "div3", "sw", orm.StartsWith)
//
// "age__div3__sw" is a lookup, and "age__sw" is not. transform is a transform
// of RegisterTransform or a built-in one, such as the "year" of KindDate.
// The lookup takes the place of one of the same name of the kind of the
// value of the transform. RegisterTransformLookup returns the function that
// removes the lookup again. It panics on an empty name, a name with "__" or
// a nil fn.
func RegisterTransformLookup(k Kind, transform, name string, fn func(lhs, rhs any) Expr) (unregister func()) {
	checkRegistration("RegisterTransformLookup", name, fn == nil)
	return transformLookups.add(transformKey{input: k, name: transform}, name, fn)
}

// RegisterRelationLookup makes fn a lookup of every foreign key and
// one-to-one field, Django's register_lookup on ForeignObject or ForeignKey,
// in a key that ends on the field, such as "author__rmt". A key that ends on
// a reverse or many-to-many relation keeps the built-in lookups.
// The lookup compares the column of the field, and a model instance as the
// value stands for its primary key. A relation takes no lookup of
// RegisterLookup, as Django's ForeignObject ignores the lookups of Field.
// RegisterRelationLookup returns the function that removes the lookup
// again. It panics on an empty name, a name with "__" or a nil fn.
func RegisterRelationLookup(name string, fn func(lhs, rhs any) Expr) (unregister func()) {
	checkRegistration("RegisterRelationLookup", name, fn == nil)
	return relationLookups.add(struct{}{}, name, fn)
}

// checkRegistration panics for a registration of caller with an empty name,
// a name with "__", or no function.
func checkRegistration(caller, name string, noFunc bool) {
	if name == "" || strings.Contains(name, lookupSep) || noFunc {
		panic(fmt.Sprintf("orm: %s needs a name without %q and a function", caller, lookupSep))
	}
}

// lookupScope is where the next part of a key finds its lookups and
// transforms, as Django asks the expression before it for get_lookup and
// get_transform: the value of a field, of a transform, or of an annotation,
// which has a kind only.
type lookupScope struct {
	// kind is the kind of the value.
	kind Kind
	// field is the field whose value it is, nil after a transform and for an
	// annotation.
	field *Field
	// relation is set for a key that ends on a relation, which takes the
	// lookups of a relation only, as Django's ForeignObject has its own.
	relation bool
	// after is the transform whose value it is, the zero value for none.
	after transformKey
	// class is the Django field class of the value for error messages, ""
	// for the class of kind.
	class string
}

// kindScope returns the scope of a value of kind k, such as an annotation.
func kindScope(k Kind) lookupScope { return lookupScope{kind: k} }

// pathScope returns the scope of the value of the field that p ends on, in
// an expression: a forward relation reads its column, the value of the
// primary key of the target, as resolveFieldPath reads it.
func pathScope(p fieldPath) lookupScope {
	if p.field == nil {
		return lookupScope{}
	}
	kind := p.field.Kind
	if len(p.rest) > 0 && p.forwardKey() {
		kind = p.valueKind()
	}
	return lookupScope{kind: kind, field: p.field}
}

// filterScope returns the scope of the lookups of a filter on p: the scope
// of a relation for a key that ends on one, which has the field of a forward
// relation. The column of a foreign key named by its attribute, such as
// "author_id", has the lookups of the kind of its field.
func filterScope(p *fieldPath) lookupScope {
	switch {
	case p.relation:
		s := lookupScope{relation: true, class: relationFieldName(p)}
		if p.forwardKey() {
			s.kind, s.field = p.valueKind(), p.field
		}
		return s
	case p.field.Rel != nil:
		return kindScope(p.field.Kind)
	}
	return lookupScope{kind: p.field.Kind, field: p.field}
}

// className returns the Django field class of the value, for error messages.
func (s lookupScope) className() string {
	if s.class != "" {
		return s.class
	}
	return s.kind.FieldClassName()
}

// transformOf returns the transform name of the value: one of the field,
// or else one of the kind. A relation has the transforms of its field only.
func (s lookupScope) transformOf(name string) (registeredTransform, bool) {
	if s.field != nil {
		if rt, ok := fieldTransforms.get(s.field, name); ok {
			return rt, true
		}
	}
	if s.relation {
		return registeredTransform{}, false
	}
	return transformRegistry.get(s.kind, name)
}

// hasTransform reports whether name is a transform of the value.
func (s lookupScope) hasTransform(name string) bool {
	if _, ok := s.transformOf(name); ok {
		return true
	}
	return !s.relation && hasTransform(s.kind, name)
}

// next returns the scope of the value of transform name of the value. The
// value of a transform whose value has the field of its argument, such as
// Lower, keeps the field and its lookups, as a Django Transform without an
// output_field takes the field of the expression it transforms.
func (s lookupScope) next(name string) lookupScope {
	after := transformKey{input: s.kind, name: name}
	rt, ok := s.transformOf(name)
	if !ok {
		return lookupScope{kind: outputOf(s.kind, name), after: after}
	}
	out := lookupScope{kind: rt.fn(Expr{kind: exprNode}).outputKind(s.kind), after: after}
	if keepsField(rt.fn) {
		out.field, out.relation, out.class = s.field, s.relation, s.class
	}
	return out
}

// keepsField reports whether the value of transform fn has the field of its
// argument: whether the kind of its value is the kind of its argument,
// whatever that kind is.
func keepsField(fn func(arg any) Expr) bool {
	const probe Kind = math.MaxUint8 // the kind of no field
	return fn(Expr{kind: exprNode}).outputKind(probe) == probe
}

// through returns the scope of the value of the transforms names, applied
// in turn.
func (s lookupScope) through(names []string) lookupScope {
	for _, name := range names {
		s = s.next(name)
	}
	return s
}

// validTransforms reports whether names is a chain of transforms of the
// value, each one a transform of the value before it.
func (s lookupScope) validTransforms(names []string) bool {
	for _, name := range names {
		if !s.hasTransform(name) {
			return false
		}
		s = s.next(name)
	}
	return true
}

// registeredLookup returns the registered lookup name of the value: one of
// the transform before it, of the field, or else one of a relation or of the
// kind, as Django looks in the lookups of a transform first, then in those of
// the field instance, and then in those of its class.
func (s lookupScope) registeredLookup(name string) (func(lhs, rhs any) Expr, bool) {
	if s.after.name != "" {
		if fn, ok := transformLookups.get(s.after, name); ok {
			return fn, true
		}
	}
	if s.field != nil {
		if fn, ok := fieldLookups.get(s.field, name); ok {
			return fn, true
		}
	}
	switch {
	case !s.relation:
		return lookupRegistry.get(s.kind, name)
	case s.field != nil:
		return relationLookups.get(struct{}{}, name)
	}
	return nil, false
}

// lookups returns the names of the lookups of the value, each once.
func (s lookupScope) lookups() []string {
	var names []string
	switch {
	case !s.relation:
		names = lookupsOf(s.kind)
	case s.field != nil:
		names = appendNew(relationLookupNames, relationLookups.names(struct{}{}))
	default:
		names = relationLookupNames
	}
	if s.after.name != "" {
		names = appendNew(names, transformLookups.names(s.after))
	}
	if s.field != nil {
		names = appendNew(names, fieldLookups.names(s.field))
	}
	return names
}

// transforms returns the names of the transforms of the value, each once.
func (s lookupScope) transforms() []string {
	var names []string
	if !s.relation {
		names = transformsOf(s.kind)
	}
	if s.field != nil {
		names = appendNew(names, fieldTransforms.names(s.field))
	}
	return names
}

// hasLookup reports whether name is a lookup of the value.
func (s lookupScope) hasLookup(name string) bool {
	return slices.Contains(s.lookups(), name)
}

// candidates returns the names Django's get_lookups() lists for the value,
// which "perhaps you meant" suggestions are chosen from.
func (s lookupScope) candidates() []string {
	return slices.Concat(s.lookups(), s.transforms())
}

// appendNew appends the names of add that names lacks to a copy of names.
func appendNew(names, add []string) []string {
	for _, name := range add {
		if !slices.Contains(names, name) {
			names = append(slices.Clip(names), name)
		}
	}
	return names
}
