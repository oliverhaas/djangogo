package orm

import (
	"fmt"
	"reflect"
	"unicode"
	"unicode/utf8"
)

// throughBinding is a struct type that RegisterThrough bound to the
// auto-created through model of a many-to-many field.
type throughBinding struct {
	// row is the struct type of the rows of the join table.
	row reflect.Type
	// owner is the struct type of the model that declares the field, and
	// field the Go name of the field.
	owner reflect.Type
	field string
}

// RegisterThrough binds the struct type of row to the auto-created through
// model of the many-to-many field named field of the model of owner, by its
// Go name or attribute name. In Django, Model.field.through is a model class.
// A Go program needs a type to query a model, so the bound type takes that
// role: GoType and ModelOf return it, Query reads and writes the join table
// with it, and an admin inline edits its rows. The model keeps its name, table
// and verbose names, and AutoCreated still reports true.
//
// row declares the fields of the through model by their Go names, without orm
// tags: ID, an int, int32 or int64, and an orm.FK to each end of the relation,
// named after the two models with the first letter in upper case, or FromX and
// ToX for a field of model X that leads to X. Unexported fields are ignored,
// and an embedded RelCache holds the related rows. row and owner are structs
// or pointers to structs, and owner is a registered model.
//
// RegisterThrough works before and after Resolve. Resolve builds the through
// models anew each time and binds the types again. A swapped model has no
// through model, so its binding is skipped. RegisterThrough returns an error
// if the registry is frozen, field is not a many-to-many field of owner,
// field names an explicit through model, or row is a registered model or is
// bound to another field. The error of a row whose fields do not match comes
// from RegisterThrough after Resolve, else from Resolve.
func (r *Registry) RegisterThrough(row, owner any, field string) error {
	if r.frozen {
		return fmt.Errorf("orm: registry is frozen; cannot register the through type %s", nameOf(row))
	}
	rowType, err := throughStructType(row)
	if err != nil {
		return fmt.Errorf("orm: RegisterThrough: row: %w", err)
	}
	ownerType, err := throughStructType(owner)
	if err != nil {
		return fmt.Errorf("orm: RegisterThrough: owner: %w", err)
	}
	m, ok := r.byType[ownerType]
	if !ok || m.autoCreated {
		return fmt.Errorf("orm: RegisterThrough: no model registered for %s", ownerType)
	}
	f, ok := m.ManyToManyField(field)
	if !ok {
		return fmt.Errorf("orm: RegisterThrough: model %s has no many-to-many field %s", m.Label(), field)
	}
	if f.Rel.ThroughName != "" {
		return fmt.Errorf("orm: RegisterThrough: field %s of model %s names the through model %s; register that model instead",
			f.Name, m.Label(), f.Rel.ThroughName)
	}
	b := throughBinding{row: rowType, owner: ownerType, field: f.Name}
	for _, other := range r.throughBindings {
		switch {
		case other == b:
			return nil
		case other.row == rowType:
			return fmt.Errorf("orm: RegisterThrough: %s is already bound to the through model of field %s of %s",
				rowType, other.field, other.owner)
		case other.owner == ownerType && other.field == f.Name:
			return fmt.Errorf("orm: RegisterThrough: the through model of field %s of model %s is already bound to %s",
				f.Name, m.Label(), other.row)
		}
	}
	if bound, ok := r.byType[rowType]; ok && !bound.autoCreated {
		return fmt.Errorf("orm: RegisterThrough: %s is the registered model %s", rowType, bound.Label())
	}
	// After Resolve the through model exists and gets the type now; before
	// it, Resolve binds the type.
	if f.Rel.Through != nil {
		if err := r.bindThrough(b); err != nil {
			return err
		}
	}
	r.throughBindings = append(r.throughBindings, b)
	return nil
}

// throughStructType returns the struct type of v, a struct or a pointer to a
// struct.
func throughStructType(v any) (reflect.Type, error) {
	t := reflect.TypeOf(v)
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("want a struct or a pointer to a struct, got %T", v)
	}
	return t, nil
}

// unbindThroughs removes the types of the bindings from byType, before
// Resolve builds the through models anew and binds them again.
func (r *Registry) unbindThroughs() {
	for _, b := range r.throughBindings {
		if m, ok := r.byType[b.row]; ok && m.autoCreated {
			delete(r.byType, b.row)
		}
	}
}

// bindThroughs binds the types of the bindings to the through models that
// resolveM2MRelations built.
func (r *Registry) bindThroughs() error {
	for _, b := range r.throughBindings {
		if err := r.bindThrough(b); err != nil {
			return err
		}
	}
	return nil
}

// bindThrough gives the through model of the field of b the struct type of
// b, and each field of the model the index of its struct field.
func (r *Registry) bindThrough(b throughBinding) error {
	owner, ok := r.byType[b.owner]
	if !ok {
		return fmt.Errorf("orm: RegisterThrough: no model registered for %s", b.owner)
	}
	f, ok := owner.ManyToManyField(b.field)
	if !ok {
		return fmt.Errorf("orm: RegisterThrough: model %s has no many-to-many field %s", owner.Label(), b.field)
	}
	through := f.Rel.Through
	if through == nil {
		// A swapped model has no join table, so the type has no model.
		return nil
	}
	if through.goType != nil && through.goType != b.row {
		// A proxy of the owner shares the field, and so the through model.
		return fmt.Errorf("orm: RegisterThrough: the through model %s is already bound to %s", through.Label(), through.goType)
	}
	if bound, ok := r.byType[b.row]; ok && bound != through {
		return fmt.Errorf("orm: RegisterThrough: %s is already the model %s", b.row, bound.Label())
	}
	indexes, cache, err := matchThroughType(through, b.row)
	if err != nil {
		return err
	}
	through.goType = b.row
	through.cacheIndex = cache
	for _, tf := range through.fields {
		tf.Index = indexes[tf]
		tf.goType = b.row.FieldByIndex(tf.Index).Type
	}
	r.byType[b.row] = through
	return nil
}

// matchThroughType returns the index of the struct field of row for each
// field of the through model, matched by the Go name of the field with the
// first letter in upper case, and the index of an embedded RelCache of row.
// The error names the first difference.
func matchThroughType(through *Model, row reflect.Type) (map[*Field][]int, []int, error) {
	mismatch := func(format string, args ...any) error {
		return fmt.Errorf("orm: RegisterThrough: %s does not match the through model %s: %s",
			row, through.Label(), fmt.Sprintf(format, args...))
	}
	// The foreign keys are named after the models, and the Go name of an
	// unexported model type names no settable struct field.
	byName := make(map[string]*Field, len(through.fields))
	for _, tf := range through.fields {
		byName[exportedName(tf.Name)] = tf
	}
	indexes := make(map[*Field][]int, len(through.fields))
	var cache []int
	for i := range row.NumField() {
		sf := row.Field(i)
		switch {
		case sf.Anonymous && sf.Type == relCacheType:
			cache = sf.Index
			continue
		case !sf.IsExported():
			continue
		case sf.Anonymous:
			return nil, nil, mismatch("it embeds %s", sf.Type)
		}
		tf, ok := byName[sf.Name]
		if !ok {
			return nil, nil, mismatch("the through model has no field %s", sf.Name)
		}
		if _, tagged := sf.Tag.Lookup("orm"); tagged {
			return nil, nil, mismatch("field %s has an orm tag; the fields of a through model take no options", sf.Name)
		}
		if !fitsThroughField(tf, sf.Type) {
			return nil, nil, mismatch("field %s has the type %s, want %s", sf.Name, sf.Type, throughFieldType(tf))
		}
		indexes[tf] = sf.Index
	}
	for _, tf := range through.fields {
		if _, ok := indexes[tf]; !ok {
			return nil, nil, mismatch("it has no field %s of type %s", exportedName(tf.Name), throughFieldType(tf))
		}
	}
	return indexes, cache, nil
}

// fitsThroughField reports whether a struct field of type t holds the field
// tf of a through model: an integer for the primary key, else an orm.FK to
// the model of tf.
func fitsThroughField(tf *Field, t reflect.Type) bool {
	if tf.Rel == nil {
		switch t {
		case reflect.TypeFor[int](), reflect.TypeFor[int32](), reflect.TypeFor[int64]():
			return true
		}
		return false
	}
	rm, ok := reflect.Zero(t).Interface().(relationMarker)
	return ok && rm.relKind() == RelFK && rm.relTarget() == tf.Rel.targetType
}

// throughFieldType returns the Go type that a struct field needs to hold the
// field tf of a through model, for error messages.
func throughFieldType(tf *Field) string {
	if tf.Rel == nil {
		return "int64"
	}
	return "orm.FK[" + tf.Rel.targetType.Name() + "]"
}

// exportedName returns name with its first letter in upper case.
func exportedName(name string) string {
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}
