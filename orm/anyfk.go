package orm

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"
)

// AnyFK is a forward foreign key to the model that the tag to= names, for a
// model that cannot name the Go type of its target. The value of to= is the
// label "app_label.ModelName" of a model, or the name of a setting that
// Registry.Swap gives a value, as Django's
// ForeignKey(settings.AUTH_USER_MODEL). A setting without a value names the
// model whose Meta.Swappable names the setting, the default model. The
// loaded object is a pointer to the struct of the target model.
//
// AnyFK takes the same tag options as FK, and to= is required:
//
//	User orm.AnyFK `orm:"to=AUTH_USER_MODEL;on_delete=cascade"`
type AnyFK struct {
	key    any
	obj    any
	loaded bool
	// keyField is the attribute name of the field of the target that key
	// holds the value of under the tag to_field=, or "" for the primary key.
	keyField string
	// target is the model of the relation. The ORM sets it on each row it
	// loads or saves.
	target *Model
}

// PK returns the related integer primary key, or 0 when the key is unset or
// not an integer.
func (f AnyFK) PK() int64 {
	if id, ok := f.key.(int64); ok {
		return id
	}
	return 0
}

// SetPK sets the related integer primary key as SetKey does.
func (f *AnyFK) SetPK(pk int64) { f.SetKey(pk) }

// Key returns the related primary key, or nil when unset.
func (f AnyFK) Key() any { return f.key }

// SetKey sets the related primary key. A nil or zero-valued key (0, "", zero
// UUID) marks the relation as unset. A nil key or a key other than the
// current one clears the loaded object; the current key keeps it, as
// Django's assignment of the same value to the _id attribute keeps the
// cached instance.
func (f *AnyFK) SetKey(key any) {
	if key = normalizeKeyValue(key); !sameKeyValue(f.key, key) {
		f.resetKey(key)
	}
}

// resetKey sets the related primary key and clears any loaded object, also
// for the same key.
func (f *AnyFK) resetKey(key any) {
	f.key = normalizeKeyValue(key)
	f.obj = nil
	f.loaded = false
}

// SetObject records both a loaded object, a pointer to a struct of the target
// model, and its primary key, of any type as for SetKey.
func (f *AnyFK) SetObject(obj, key any) {
	f.obj = obj
	f.key = normalizeKeyValue(key)
	f.loaded = true
}

// setLoadedObject records a loaded object (a pointer to a struct of the
// target model, or nil) and its primary key of any type.
func (f *AnyFK) setLoadedObject(obj, key any) {
	f.obj = obj
	if v := reflect.ValueOf(obj); obj != nil && v.Kind() == reflect.Pointer && v.IsNil() {
		f.obj = nil
	}
	f.key = normalizeKeyValue(key)
	f.loaded = true
}

// setKeyField records the attribute name of the field of the target that the
// key holds the value of, "" for the primary key.
func (f *AnyFK) setKeyField(attr string) { f.keyField = attr }

// Object returns the loaded object, a pointer to a struct of the target model,
// and whether it has been loaded.
func (f AnyFK) Object() (any, bool) { return f.obj, f.loaded }

// loadedObject returns the loaded object and whether it is loaded.
func (f AnyFK) loadedObject() (any, bool) { return f.obj, f.loaded }

// Scan implements sql.Scanner. A text key that reads as an integer becomes an
// int64, as the type of the target is not known here; the ORM itself reads
// the column by the key field of the target.
func (f *AnyFK) Scan(src any) error {
	key, err := scanRelationKey(nil, "AnyFK", src)
	if err != nil {
		if s, ok := textSource(src); ok {
			key, err = normalizeKeyValue(s), nil
		}
	}
	if err != nil {
		return err
	}
	f.key = key
	f.obj = nil
	f.loaded = false
	return nil
}

// textSource returns src as a string when it is text.
func textSource(src any) (string, bool) {
	switch v := src.(type) {
	case string:
		return v, true
	case []byte:
		return string(v), true
	}
	return "", false
}

// Value implements driver.Valuer. It returns nil when the AnyFK is unset,
// otherwise the primary key (calling driver.Valuer when implemented).
func (f AnyFK) Value() (driver.Value, error) {
	return relationDriverValue(f.key)
}

// relKind reports the relation kind.
func (AnyFK) relKind() RelKind { return RelFK }

// relTarget reports no struct type: the tag to= names the target.
func (AnyFK) relTarget() reflect.Type { return nil }

// Fetch loads the related object through the base manager of the target and
// returns a pointer to it. An object that is already loaded is returned
// directly. Any error, ErrDoesNotExist among them, is returned.
//
// Fetch knows the target model only on an AnyFK of a row that the ORM loaded
// or saved; on an AnyFK that the code built and never saved, it returns an
// error.
func (f *AnyFK) Fetch(ctx context.Context, db *DB) (any, error) {
	if f.loaded {
		if f.obj == nil {
			if f.target != nil {
				return nil, doesNotExist(f.target)
			}
			return nil, ErrDoesNotExist
		}
		return f.obj, nil
	}
	if f.target == nil {
		return nil, fmt.Errorf("orm: AnyFK.Fetch: the target model is not known before the row is loaded or saved")
	}
	if f.key == nil {
		return nil, doesNotExist(f.target)
	}
	m := f.target
	objs, err := (&ModelQuerySet{q: managerQuery(db, m, m.BaseManager())}).
		Filter(keyLookup(f.keyField), f.key).All(ctx)
	if err != nil {
		return nil, err
	}
	if len(objs) == 0 {
		return nil, doesNotExist(m)
	}
	f.obj = objs[0]
	f.loaded = true
	return f.obj, nil
}

// stampRelation records on loader, the value of the relation field f, the
// field of the target that its key holds the value of, and on an AnyFK the
// target model.
func stampRelation(loader relationLoader, f *Field) {
	loader.setKeyField(keyFieldAttr(f))
	if a, ok := loader.(*AnyFK); ok && f.Rel != nil {
		a.target = f.Rel.Target
	}
}

// modelForTo returns the model that the tag to= of the relation field f of m
// names: a model by its label, or the model that the value of a setting
// names, or without a value the model whose Meta.Swappable names the
// setting.
func (r *Registry) modelForTo(m *Model, f *Field) (*Model, error) {
	to := f.Rel.To
	if strings.Contains(to, ".") {
		tm, err := r.GetModel(to)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s field %s: to=%s: %w", m.name, f.Name, to, err)
		}
		return tm, nil
	}
	if label, ok := r.swaps[to]; ok {
		tm, err := r.GetModel(label)
		if err != nil {
			return nil, fmt.Errorf("orm: model %s field %s: the setting %s: %w", m.name, f.Name, to, err)
		}
		return tm, nil
	}
	for _, tm := range r.models {
		if tm.swappable == to && tm.swapped == "" {
			return tm, nil
		}
	}
	return nil, fmt.Errorf("orm: model %s field %s: to=%s: the setting has no value and no model is swappable by it",
		m.name, f.Name, to)
}

// unwrapInterface returns the value inside v when v is an interface, as the
// object that the Object method of an AnyFK returns, and v otherwise.
func unwrapInterface(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Interface {
		return v.Elem()
	}
	return v
}
