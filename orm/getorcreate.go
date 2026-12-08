package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Defaults holds the field values GetOrCreate and UpdateOrCreate use beyond
// the lookup: a map from field key to value, like Django's defaults argument.
// A value of type func() any is called when it is needed.
type Defaults map[string]any

// CreateDefaults holds the field values that UpdateOrCreate uses instead of
// its defaults when it creates the row, like Django's create_defaults
// argument. Pass it among the conditions:
//
//	orm.Query[Person](db).UpdateOrCreate(ctx, orm.Defaults{"seen": now},
//		orm.CreateDefaults{"seen": now, "first_seen": now}, "name", "Ada")
//
// Without a CreateDefaults, or with a nil one, a created row takes the
// defaults, as in Django. A value of type func() any is called when it is
// needed.
type CreateDefaults map[string]any

// GetOrCreate returns the row matching the conditions, or creates it when
// there is none, like Django's get_or_create(). It reports whether the row
// was created. The conditions take the form of Filter; a new row is built
// from the plain key/value conditions (the keys without a lookup or relation
// hop) and from defaults.
//
//	author, created, err := orm.Query[Author](db).GetOrCreate(ctx,
//		orm.Defaults{"age": 30}, "name", "Ada")
//
// Two callers may both find no row and both try to create it. The create
// therefore runs in its own Atomic block, and when it fails on a constraint
// the lookup is repeated: the loser of the race returns the winner's row.
// This needs a unique constraint on the lookup fields, as in Django. Any
// other failure, and a constraint violation that the lookup does not explain,
// is returned as it is.
func (qs *QuerySet[T]) GetOrCreate(ctx context.Context, defaults Defaults, args ...any) (T, bool, error) {
	var out T
	created, err := qs.q.getOrCreate(ctx, defaults, args, elemOf(&out))
	return out, created, err
}

// getOrCreate sets dst, a value of the Go type of the model, to the row of
// GetOrCreate and reports whether it was created. It leaves dst alone on an
// error.
func (q *query) getOrCreate(ctx context.Context, defaults Defaults, args []any, dst reflect.Value) (bool, error) {
	q = q.forWrite()
	err := q.getRow(ctx, args, dst)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, ErrDoesNotExist) {
		return false, err
	}
	fresh := reflect.New(dst.Type()).Elem()
	if err := q.populate(ctx, fresh, args, defaults); err != nil {
		return false, err
	}
	createErr := q.db.Atomic(ctx, func(ctx context.Context) error {
		return q.create(ctx, fresh.Addr().Interface(), nil)
	})
	if createErr == nil {
		dst.Set(fresh)
		return true, nil
	}
	if errors.Is(createErr, ErrIntegrity) && q.getRow(ctx, args, dst) == nil {
		return false, nil
	}
	return false, createErr
}

// UpdateOrCreate updates the row matching the conditions with defaults, or
// creates it from the conditions and defaults when there is none, like
// Django's update_or_create(). A CreateDefaults among the conditions replaces
// defaults for the create. It reports whether the row was created. The whole
// operation runs in one Atomic block, with the row locked where the dialect
// supports it. An update goes through Save, restricted to the fields in
// defaults and the auto_now fields, and fires the save signals. When defaults
// name a private field, such as a generic foreign key, the update writes
// every field, as in Django.
func (qs *QuerySet[T]) UpdateOrCreate(ctx context.Context, defaults Defaults, args ...any) (T, bool, error) {
	var out T
	created, err := qs.q.updateOrCreate(ctx, defaults, args, elemOf(&out))
	return out, created, err
}

// updateOrCreate sets dst, a value of the Go type of the model, to the row
// of UpdateOrCreate and reports whether it was created. It leaves dst alone
// on an error.
func (q *query) updateOrCreate(ctx context.Context, defaults Defaults, args []any, dst reflect.Value) (bool, error) {
	q = q.forWrite()
	args, createDefaults := splitCreateDefaults(defaults, args)
	out := reflect.New(dst.Type()).Elem()
	var created bool
	err := q.db.Atomic(ctx, func(ctx context.Context) error {
		var err error
		created, err = q.selectForUpdate(nil).getOrCreate(ctx, createDefaults, args, out)
		if err != nil || created {
			return err
		}
		opts, ok, err := applyUpdateDefaults(ctx, q.db, q.model, out.Addr().Interface(), defaults)
		if err != nil || !ok {
			return err
		}
		return q.save(ctx, out.Addr().Interface(), opts)
	})
	if err != nil {
		return false, err
	}
	dst.Set(out)
	return created, nil
}

// splitCreateDefaults removes a CreateDefaults from the conditions args and
// returns the defaults of a create: the CreateDefaults when args hold a
// non-nil one, defaults otherwise.
func splitCreateDefaults(defaults Defaults, args []any) ([]any, Defaults) {
	conditions := make([]any, 0, len(args))
	createDefaults := defaults
	for i := 0; i < len(args); i++ {
		switch a := args[i].(type) {
		case string:
			// A key and its value, which may be of any type.
			conditions = append(conditions, a)
			if i+1 < len(args) {
				i++
				conditions = append(conditions, args[i])
			}
		case CreateDefaults:
			if a != nil {
				createDefaults = Defaults(a)
			}
		default:
			conditions = append(conditions, a)
		}
	}
	return conditions, createDefaults
}

// applyUpdateDefaults sets the fields of obj, an instance of m, named in
// defaults, and returns the options of the Save that writes them: the fields
// in defaults and the auto_now fields, or every field when defaults name a
// private field. It reports false when there is nothing to save.
func applyUpdateDefaults(ctx context.Context, db *DB, m *Model, obj any, defaults Defaults) ([]SaveOption, bool, error) {
	keys := sortedKeys(defaults)
	elem := reflect.ValueOf(obj).Elem()
	full := false
	for _, key := range keys {
		if err := setAttr(ctx, db, m, elem, key, defaults[key]); err != nil {
			return nil, false, err
		}
		if _, ok := m.PrivateField(key); ok {
			full = true
		}
	}
	if full {
		return nil, true, nil
	}
	for _, f := range m.fields {
		if f.AutoNow {
			keys = append(keys, f.Attr)
		}
	}
	if len(keys) == 0 {
		return nil, false, nil
	}
	return []SaveOption{UpdateFields(keys...)}, true, nil
}

// sortedKeys returns the keys of d in sorted order, so that the statements
// built from it are the same on every run.
func sortedKeys(d Defaults) []string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// populate fills a new object from the plain key/value conditions in args and
// from defaults, which win over the conditions. Conditions that are Q objects,
// span a relation, or carry a lookup only take part in the lookup, as in
// Django.
func (q *query) populate(ctx context.Context, elem reflect.Value, args []any, defaults Defaults) error {
	m, db := q.model, q.db
	for i := 0; i < len(args); i++ {
		key, ok := args[i].(string)
		if !ok {
			continue
		}
		i++
		if i >= len(args) || strings.Contains(key, lookupSep) {
			continue
		}
		if err := setAttr(ctx, db, m, elem, key, args[i]); err != nil {
			return err
		}
	}
	for _, key := range sortedKeys(defaults) {
		if err := setAttr(ctx, db, m, elem, key, defaults[key]); err != nil {
			return err
		}
	}
	return nil
}

// setAttr sets the field of the struct elem named by key to value. A foreign
// key takes a primary key, an orm.FK[T], or a model instance. A private field
// takes what its PrivateFieldAssigner accepts, e.g. a model instance for a
// generic foreign key.
func setAttr(ctx context.Context, db *DB, m *Model, elem reflect.Value, key string, value any) error {
	if pf, ok := m.PrivateField(key); ok {
		assigner, ok := reflect.Zero(pf.Type).Interface().(PrivateFieldAssigner)
		if !ok {
			return fmt.Errorf("orm: field %s.%s cannot be assigned", m.Name(), pf.Name)
		}
		if fn, ok := value.(func() any); ok {
			value = fn()
		}
		return assigner.AssignPrivateField(ctx, db, m, pf, elem.Addr().Interface(), value)
	}
	reg := db.Registry()
	f, ok := lookupField(m, key)
	if !ok {
		return &FieldError{Model: m.Name(), Message: "invalid field name(s) for model " + m.Name() + ": '" + key + "'."}
	}
	if fn, ok := value.(func() any); ok {
		value = fn()
	}
	fv := elem.FieldByIndex(f.Index)
	if value != nil && reflect.TypeOf(value) == fv.Type() {
		fv.Set(reflect.ValueOf(value))
		return nil
	}
	if f.Rel != nil {
		if value != nil && f.Rel.Target != nil {
			rv := reflect.ValueOf(value)
			if rv.Type() == reflect.PointerTo(f.Rel.Target.goType) {
				if rv.IsNil() {
					setForwardKey(elem, f, nil)
					return nil
				}
				pk, zero, err := extractModelPK(f.Rel.Target, rv.Elem())
				if err != nil {
					return err
				}
				if zero {
					return errors.New("orm: model instances passed to related filters must be saved")
				}
				if f.Rel.targetKey != nil {
					pk, _ = fieldKey(f.Rel.Target.relatedKeyOf(f.Rel), rv.Elem())
				}
				setForwardObject(elem, f, rv, pk)
				return nil
			}
		}
		v, err := plainValue(reg, f, value)
		if err != nil {
			return err
		}
		key, err := scanKeyForField(targetRootKey(f), v)
		if err != nil {
			return err
		}
		setForwardKey(elem, f, key)
		return nil
	}
	if value == nil {
		fv.SetZero()
		return nil
	}
	rv := reflect.ValueOf(value)
	if fv.Kind() == reflect.Pointer && rv.Kind() != reflect.Pointer {
		// A nullable field takes its plain value.
		ptr := reflect.New(fv.Type().Elem())
		if err := assignValue(ptr.Elem(), rv); err != nil {
			return fmt.Errorf("orm: cannot assign a %T value to field %s.%s", value, m.Name(), f.Name)
		}
		fv.Set(ptr)
		return nil
	}
	if err := assignValue(fv, rv); err != nil {
		return fmt.Errorf("orm: cannot assign a %T value to field %s.%s", value, m.Name(), f.Name)
	}
	return nil
}

// assignValue sets fv to rv, converting between numeric kinds and between
// types of the same kind.
func assignValue(fv, rv reflect.Value) error {
	switch {
	case rv.Type().AssignableTo(fv.Type()):
		fv.Set(rv)
	case isNumeric(rv.Kind()) && isNumeric(fv.Kind()),
		rv.Kind() == fv.Kind() && rv.Type().ConvertibleTo(fv.Type()):
		fv.Set(rv.Convert(fv.Type()))
	default:
		return errors.New("orm: incompatible value")
	}
	return nil
}
