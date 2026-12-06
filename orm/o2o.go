package orm

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"unsafe"
)

// O2O is a forward one-to-one relation to T (a unique foreign key, Django's
// OneToOneField). It stores the related primary key and an optional loaded
// object, and implements sql.Scanner and driver.Valuer so the underlying
// column is read and written by database/sql directly.
//
// An O2O field is automatically marked Unique. It may also be tagged with
// orm:"pk" to serve as the model's primary key.
type O2O[T any] struct {
	key    any
	obj    *T
	loaded bool
	// keyField is the attribute name of the field of T that key holds the
	// value of under the tag to_field=, or "" for the primary key. The ORM
	// sets it on each row it loads or saves.
	keyField string
}

// PK returns the related integer primary key, or 0 when the key is unset or
// not an integer.
func (o O2O[T]) PK() int64 {
	if id, ok := o.key.(int64); ok {
		return id
	}
	return 0
}

// SetPK sets the related integer primary key as SetKey does.
func (o *O2O[T]) SetPK(pk int64) { o.SetKey(pk) }

// Key returns the related primary key, or nil when unset.
func (o O2O[T]) Key() any { return o.key }

// SetKey sets the related primary key. A nil or zero-valued key (0, "", zero
// UUID) marks the relation as unset. A nil key or a key other than the
// current one clears the loaded object; the current key keeps it, as
// Django's assignment of the same value to the _id attribute keeps the
// cached instance.
func (o *O2O[T]) SetKey(key any) {
	if key = normalizeKeyValue(key); !sameKeyValue(o.key, key) {
		o.resetKey(key)
	}
}

// resetKey sets the related primary key and clears any loaded object, also
// for the same key. The ORM passes the key of a row, so "" stays a key;
// SetKey normalizes it to unset first.
func (o *O2O[T]) resetKey(key any) {
	o.key = rowKeyValue(key)
	o.obj = nil
	o.loaded = false
}

// SetObject records both a loaded object and its primary key, of any type
// as for SetKey.
func (o *O2O[T]) SetObject(obj *T, key any) {
	o.obj = obj
	o.key = objectKeyValue(obj != nil, key)
	o.loaded = true
}

// setLoadedObject records a loaded object (*T or nil) and its primary key of
// any type.
func (o *O2O[T]) setLoadedObject(obj any, key any) {
	o.obj, _ = obj.(*T)
	o.key = objectKeyValue(o.obj != nil, key)
	o.loaded = true
}

// setKeyField records the attribute name of the field of T that the key
// holds the value of, "" for the primary key.
func (o *O2O[T]) setKeyField(attr string) { o.keyField = attr }

// Object returns the loaded object and whether it has been loaded.
func (o O2O[T]) Object() (*T, bool) { return o.obj, o.loaded }

// loadedObject returns the loaded object, a *T, and whether it is loaded.
func (o O2O[T]) loadedObject() (any, bool) { return o.obj, o.loaded }

// Scan implements sql.Scanner.
func (o *O2O[T]) Scan(src any) error {
	key, err := scanRelationKey(o.relTarget(), "O2O", src)
	if err != nil {
		return err
	}
	o.key = key
	o.obj = nil
	o.loaded = false
	return nil
}

// Value implements driver.Valuer. It returns nil when the relation is unset,
// otherwise the primary key (calling driver.Valuer when implemented).
func (o O2O[T]) Value() (driver.Value, error) {
	return relationDriverValue(o.key)
}

// relKind reports RelO2O, allowing reflection to detect one-to-one fields.
func (O2O[T]) relKind() RelKind { return RelO2O }

// relTarget reports the related struct type.
func (O2O[T]) relTarget() reflect.Type { var z T; return reflect.TypeOf(z) }

// Fetch loads the related object. If it is already loaded it is returned
// directly without querying the database; otherwise it is fetched via
// BaseQuery[T](db).Get on the stored primary key. An unset O2O returns
// ErrDoesNotExist without querying the database. The tag to_field= works as
// for FK.Fetch.
func (o *O2O[T]) Fetch(ctx context.Context, db *DB) (*T, error) {
	if o.loaded {
		if o.obj == nil {
			var zero T
			if m, ok := db.Registry().ModelOf(zero); ok {
				return nil, doesNotExist(m)
			}
			return nil, ErrDoesNotExist
		}
		return o.obj, nil
	}
	if o.key == nil {
		var zero T
		if m, ok := db.Registry().ModelOf(zero); ok {
			return nil, doesNotExist(m)
		}
		return nil, ErrDoesNotExist
	}
	v, err := BaseQuery[T](db).Get(ctx, keyLookup(o.keyField), o.key)
	if err != nil {
		return nil, err
	}
	o.obj = &v
	o.loaded = true
	return &v, nil
}

// RelatedOne returns the single Child object pointing to owner through the
// reverse one-to-one relation named name (the related_name tag, or the
// lowercased Child model name by default), among the rows of the base
// manager of Child.
//
// When owner embeds orm.RelCache and the relation was loaded via SelectRelated
// or a previous RelatedOne call, the cached object (or cached ErrDoesNotExist)
// is returned without querying the database. An unsaved owner (zero primary
// key) returns an error matching ErrDoesNotExist without querying the database.
// On a missing reverse row, the returned error matches ErrDoesNotExist and
// carries Django's "<Owner> has no <name>." message.
func RelatedOne[Child any](ctx context.Context, db *DB, owner any, name string) (*Child, error) {
	ownerModel, ownerVal, ownerPtr, err := inspectOwner(db.Registry(), owner)
	if err != nil {
		return nil, err
	}
	rev, err := lookupReverseForChild[Child](ownerModel, name, RelO2O)
	if err != nil {
		return nil, err
	}
	ownerPK, zero := reverseOwnerKey(ownerModel, ownerVal, rev)
	if zero {
		return nil, relatedDoesNotExist(ownerModel, rev.Name)
	}
	if cached, missing, ok := getReverseOneCache(ownerModel, ownerVal, rev.Name); ok {
		if missing {
			return nil, relatedDoesNotExist(ownerModel, rev.Name)
		}
		if ptr, ok := cached.(*Child); ok {
			return ptr, nil
		}
	}
	child, err := BaseQuery[Child](db).Get(ctx, attname(rev.Field), ownerPK)
	if err != nil {
		if errors.Is(err, ErrDoesNotExist) {
			setReverseOneCacheModel(ownerModel, ownerVal, rev.Name, nil, rev.Source, true)
			return nil, relatedDoesNotExist(ownerModel, rev.Name)
		}
		return nil, err
	}
	childPtr := &child
	setReverseOneCacheModel(ownerModel, ownerVal, rev.Name, childPtr, rev.Source, false)
	// Cache the back-reference on child's forward O2O field so
	// child.<field>.Fetch requires no query.
	if !ownerPtr.IsValid() {
		cp := reflect.New(ownerModel.goType)
		cp.Elem().Set(ownerVal)
		ownerPtr = cp
	}
	childVal := reflect.ValueOf(childPtr).Elem()
	if back := ownerAs(ownerModel, ownerPtr, rev.Field.Rel.Target); back.IsValid() {
		setForwardObject(childVal, rev.Field, back, ownerPK)
	}
	if rev.Field.Rel.ParentLink {
		shareParentRelations(ownerModel, ownerVal, rev.Source, childVal)
	}
	return childPtr, nil
}

// relationObject is implemented by FK[T] and O2O[T] to read the related key
// and the loaded object.
type relationObject interface {
	Key() any
	loadedObject() (obj any, loaded bool)
}

// ownerAs returns a pointer to the struct of model target within the object
// that ptr points to, a value of m, or an invalid value when the struct of m
// does not embed the one of target.
func ownerAs(m *Model, ptr reflect.Value, target *Model) reflect.Value {
	idx, ok := m.structIndex(target)
	if !ok {
		return reflect.Value{}
	}
	f := ptr.Elem().FieldByIndex(idx)
	// Reflection makes an embedded struct of an unexported type read-only,
	// while its address is that of an object of target all the same.
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr()))
}

// shareParentRelations gives child, a value of the model child that a parent
// link of owner reached, the objects that owner, a value of m, has loaded
// on the relations they both inherit, as Django's
// ForwardManyToOneDescriptor reads the object cached on an ancestor. The
// cache of owner becomes the ancestor of the cache of child, which the
// many-to-many managers of child read as Django's
// ManyRelatedManager.get_prefetch_cache does.
func shareParentRelations(m *Model, owner reflect.Value, child *Model, childVal reflect.Value) {
	linkAncestorCache(m, owner, child, childVal)
	declaring := func(model *Model, f *Field) *Model {
		if f.inheritedFrom != nil {
			return f.inheritedFrom
		}
		return model.ConcreteModel()
	}
	for _, f := range child.fields {
		if f.Rel == nil || f.Rel.ParentLink || !isForwardToOne(f.Rel.Kind) || f.inheritedFrom == nil {
			continue
		}
		g, ok := m.byAttr[f.Attr]
		if !ok || declaring(m, g) != f.inheritedFrom {
			continue
		}
		src, ok := owner.FieldByIndex(g.Index).Interface().(relationObject)
		if !ok {
			continue
		}
		obj, loaded := src.loadedObject()
		dst, ok := childVal.FieldByIndex(f.Index).Addr().Interface().(relationLoader)
		if !ok || !loaded {
			continue
		}
		if cur, ok := childVal.FieldByIndex(f.Index).Interface().(relationObject); ok && cur.Key() == src.Key() {
			dst.setLoadedObject(obj, src.Key())
		}
	}
}

// shareWithCachedChildren gives the children that reached sv, a value of m,
// through a parent link and that the cache of sv holds, the objects sv has
// loaded on the relations they inherit, down the whole chain of cached
// children, as Django's ForwardManyToOneDescriptor finds an object cached on
// an ancestor.
func shareWithCachedChildren(m *Model, sv reflect.Value) {
	c := getRelCache(m, sv, false)
	if c == nil {
		return
	}
	for _, rev := range m.reverseRels {
		if rev.Kind != RelO2O || !rev.Field.Rel.ParentLink {
			continue
		}
		e, ok := c.ones[rev.Name]
		if !ok || e.missing || e.obj == nil {
			continue
		}
		childVal := reflect.ValueOf(e.obj).Elem()
		shareParentRelations(m, sv, rev.Source, childVal)
		shareWithCachedChildren(rev.Source, childVal)
	}
}

// relationLoader is implemented by *FK[T], *O2O[T] and *AnyFK to set a key or
// a loaded object with a key of any type.
type relationLoader interface {
	resetKey(key any)
	setLoadedObject(obj any, key any)
	setKeyField(attr string)
}

// setForwardObject records targetPtr and targetKey as the loaded object on the
// relation field f of struct value elem, and the to_field= field the key is
// the value of.
func setForwardObject(elem reflect.Value, f *Field, targetPtr reflect.Value, targetKey any) {
	if f.Rel != nil && f.Rel.ParentLink {
		// The parent link is the primary key of the embedded parent
		// struct, which holds the parent itself.
		return
	}
	var obj any
	if targetPtr.IsValid() {
		obj = targetPtr.Interface()
	}
	if loader, ok := elem.FieldByIndex(f.Index).Addr().Interface().(relationLoader); ok {
		loader.setLoadedObject(obj, targetKey)
		stampRelation(loader, f)
	}
}

// keyFieldAttr returns the attribute name of the to_field= field of the
// relation field f, or "" when the relation refers to the primary key.
func keyFieldAttr(f *Field) string {
	if f.Rel == nil || f.Rel.targetKey == nil {
		return ""
	}
	return f.Rel.targetKey.Attr
}

// setForwardKey sets the key on the relation field f of struct value elem,
// with the to_field= field the key is the value of, and clears any loaded
// object.
func setForwardKey(elem reflect.Value, f *Field, key any) {
	if loader, ok := elem.FieldByIndex(f.Index).Addr().Interface().(relationLoader); ok {
		loader.resetKey(key)
		stampRelation(loader, f)
	}
}
