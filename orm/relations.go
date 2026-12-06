package orm

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strconv"
)

// RelKind classifies a relation field.
type RelKind uint8

const (
	// RelNone indicates the field is not a relation.
	RelNone RelKind = iota
	// RelFK indicates a forward foreign key.
	RelFK
	// RelO2O indicates a forward one-to-one relation (unique foreign key).
	RelO2O
	// RelM2M indicates a forward many-to-many relation.
	RelM2M
)

// Relation describes a forward relation on a field.
type Relation struct {
	// Kind classifies the relation (RelFK, RelO2O, or RelM2M).
	Kind RelKind
	// Column is the FK column on this model (e.g. "author_id"), or "" for M2M.
	Column string
	// OnDelete is the referential action when the referenced row is deleted. It
	// defaults to OnDeleteDoNothing (SQL NO ACTION) when on_delete is unset.
	OnDelete OnDelete
	// NoDBConstraint reports the tag db_constraint=false (Django's
	// db_constraint=False): the column gets no FOREIGN KEY constraint, and on
	// an M2M field neither column of the auto-created join table does.
	NoDBConstraint bool
	// ToField is the tag to_field=<name> (Django's to_field): the field of
	// Target that the column holds the value of, by its Go name, attribute
	// name or column. It is "" for the primary key of Target.
	ToField string
	// targetKey is the field of Target that ToField names, set by
	// Registry.Resolve. It is nil when the relation refers to the primary
	// key of Target.
	targetKey *Field
	// RelatedName is the explicit related_name= tag option, or "" for default.
	RelatedName string
	// RelatedQueryName is the explicit related_query_name= tag option, or "" for default.
	RelatedQueryName string
	// To is the tag to= of an AnyFK: the label of the target model, or the
	// name of a setting of Registry.Swap. It is "" for FK, O2O and M2M,
	// whose type names the target.
	To string
	// targetType is the related struct type (e.g. Author), nil for an
	// AnyFK.
	targetType reflect.Type
	// Target is the resolved related model, set by Registry.Resolve.
	Target *Model

	// ThroughName is the explicit through= tag value on an M2M field, or ""
	// when the intermediate table is auto-created.
	ThroughName string
	// ThroughFields holds the optional through_fields= [source, target] pair.
	ThroughFields [2]string
	// throughFieldsSet records whether through_fields= was specified. A
	// name it leaves out stays "" in ThroughFields, and Registry.Resolve
	// refuses that with Django's message (fields.E337).
	throughFieldsSet bool
	// DBTable overrides the auto-created M2M join table name when non-empty.
	DBTable string
	// Symmetrical reports whether a self-referential M2M is symmetrical.
	Symmetrical bool
	// symmetricalSet records whether symmetrical= was explicitly specified.
	symmetricalSet bool
	// AutoCreated reports whether Through was synthesized by Registry.Resolve.
	AutoCreated bool
	// Through is the resolved intermediate model for a RelM2M relation.
	Through *Model
	// SourceField is the FK field on Through pointing to the declaring model.
	SourceField *Field
	// TargetField is the FK field on Through pointing to Target.
	TargetField *Field

	// ParentLink reports that the relation is the one-to-one link of a model
	// to its parent model under multi-table inheritance (Django's
	// parent_link=True).
	ParentLink bool

	// limitChoicesTo returns the condition of Meta.LimitChoicesTo or
	// Meta.LimitChoicesToFunc; it is nil without one.
	limitChoicesTo func() Cond

	// hasSetValue reports that the tag on_delete=set(<value>) gave the
	// value of OnDeleteSet. setRaw is the text of that value and setValue
	// the key that Resolve parses from it, nil for set().
	hasSetValue bool
	setRaw      string
	setValue    any
	// setFunc is the function of Meta.OnDeleteSet, called for each delete
	// that reaches referencing rows.
	setFunc ValueFunc
}

// LimitChoicesTo returns the condition that a row of Target must match to be
// a choice of the relation, Django's get_limit_choices_to(): the Cond of
// Meta.LimitChoicesTo, or what the function of Meta.LimitChoicesToFunc
// returns, called anew each time. Without a limit it is the empty Cond, which
// matches every row.
func (r *Relation) LimitChoicesTo() Cond {
	if r == nil || r.limitChoicesTo == nil {
		return Cond{}
	}
	return r.limitChoicesTo()
}

// OnDelete is the referential action applied when the row a foreign key points
// to is deleted. The delete collector applies it, as Django's Collector does,
// and the FOREIGN KEY constraint carries the ON DELETE clause of Clause.
type OnDelete uint8

const (
	// OnDeleteDoNothing emits no ON DELETE clause (SQL NO ACTION): a delete of a
	// referenced row is left to the database, which rejects it when foreign-key
	// constraints are enforced. It is the default when on_delete is unset and
	// matches Django's DO_NOTHING.
	OnDeleteDoNothing OnDelete = iota
	// OnDeleteCascade deletes the rows that reference the deleted row
	// (ON DELETE CASCADE), matching Django's CASCADE.
	OnDeleteCascade
	// OnDeleteSetNull sets the foreign key to NULL (ON DELETE SET NULL); the
	// column must be nullable. It matches Django's SET_NULL.
	OnDeleteSetNull
	// OnDeleteRestrict rejects the delete while referencing rows exist unless
	// those rows are also being deleted via a CASCADE path, matching Django's
	// RESTRICT.
	OnDeleteRestrict
	// OnDeleteProtect always rejects the delete while referencing rows exist,
	// matching Django's PROTECT.
	OnDeleteProtect
	// OnDeleteSetDefault sets the foreign key to its default (the default=
	// tag or the function of Meta.DefaultFunc), matching Django's
	// SET_DEFAULT. The field must have a default. The delete sets it, not
	// the database.
	OnDeleteSetDefault
	// OnDeleteSet sets the foreign key to a value, matching Django's SET: the
	// value of the tag on_delete=set(<value>), or what the function of
	// Meta.OnDeleteSet returns for the tag on_delete=set. The delete sets
	// it, not the database.
	OnDeleteSet
)

// Clause returns the SQL ON DELETE fragment for od with a leading space, or ""
// for OnDeleteDoNothing, OnDeleteSetDefault and OnDeleteSet (NO ACTION is the
// SQL default, so no clause is emitted).
func (od OnDelete) Clause() string {
	switch od {
	case OnDeleteCascade:
		return " ON DELETE CASCADE"
	case OnDeleteSetNull:
		return " ON DELETE SET NULL"
	case OnDeleteRestrict, OnDeleteProtect:
		return " ON DELETE RESTRICT"
	default:
		return ""
	}
}

// DeferredClause ends every FOREIGN KEY constraint that the dialects and the
// schema editor create, as Django's PostgreSQL and SQLite backends do: the
// database checks a reference when the transaction commits, so a transaction
// can insert rows that refer to each other in any order.
const DeferredClause = " DEFERRABLE INITIALLY DEFERRED"

// String returns the on_delete tag name for od (e.g. "cascade").
func (od OnDelete) String() string {
	switch od {
	case OnDeleteCascade:
		return "cascade"
	case OnDeleteSetNull:
		return "set_null"
	case OnDeleteRestrict:
		return "restrict"
	case OnDeleteProtect:
		return "protect"
	case OnDeleteSetDefault:
		return "set_default"
	case OnDeleteSet:
		return "set"
	default:
		return "do_nothing"
	}
}

// ParseOnDelete maps an on_delete tag value to an OnDelete, erroring on an
// unknown value. The value of set(<value>) is left to the tag parser.
func ParseOnDelete(raw string) (OnDelete, error) {
	switch raw {
	case "cascade":
		return OnDeleteCascade, nil
	case "set_null":
		return OnDeleteSetNull, nil
	case "restrict":
		return OnDeleteRestrict, nil
	case "protect":
		return OnDeleteProtect, nil
	case "do_nothing":
		return OnDeleteDoNothing, nil
	case "set_default":
		return OnDeleteSetDefault, nil
	case "set":
		return OnDeleteSet, nil
	default:
		return OnDeleteDoNothing, fmt.Errorf(
			"invalid on_delete %q: must be cascade, set_null, set_default, set, set(<value>), protect, restrict, or do_nothing", raw)
	}
}

// TargetType returns the Go struct type the relation points to: the T of
// FK[T], O2O[T] or M2M[T]. It is nil for an AnyFK, which names its target by
// the tag to=. Unlike Target, it is set for a target that is not registered.
func (r *Relation) TargetType() reflect.Type {
	return r.targetType
}

// TargetKey returns the field of Target that the column of the relation
// holds the value of: the field of the tag to_field=, or else the primary
// key of Target. It is nil before Registry.Resolve.
func (r *Relation) TargetKey() *Field {
	if r.targetKey != nil {
		return r.targetKey
	}
	if r.Target == nil {
		return nil
	}
	return r.Target.PrimaryKey()
}

// FK is a forward foreign key to T. It stores the related primary key and an
// optional loaded object. It implements sql.Scanner and driver.Valuer so the FK
// column is read and written by database/sql directly.
type FK[T any] struct {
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
func (f FK[T]) PK() int64 {
	if id, ok := f.key.(int64); ok {
		return id
	}
	return 0
}

// SetPK sets the related integer primary key as SetKey does.
func (f *FK[T]) SetPK(pk int64) { f.SetKey(pk) }

// Key returns the related primary key, or nil when unset.
func (f FK[T]) Key() any { return f.key }

// SetKey sets the related primary key. A nil or zero-valued key (0, "", zero
// UUID) marks the relation as unset; SetObject refers to an object whose
// text primary key is "". A nil key or a key other than the
// current one clears the loaded object; the current key keeps it, as
// Django's assignment of the same value to the _id attribute keeps the
// cached instance.
func (f *FK[T]) SetKey(key any) {
	if key = normalizeKeyValue(key); !sameKeyValue(f.key, key) {
		f.resetKey(key)
	}
}

// resetKey sets the related primary key and clears any loaded object, also
// for the same key. The ORM passes the key of a row, so "" stays a key;
// SetKey normalizes it to unset first.
func (f *FK[T]) resetKey(key any) {
	f.key = rowKeyValue(key)
	f.obj = nil
	f.loaded = false
}

// SetObject records both a loaded object and its primary key, of any type
// as for SetKey. With an object, the key "" refers to it, as Django's empty
// text primary key.
func (f *FK[T]) SetObject(obj *T, key any) {
	f.obj = obj
	f.key = objectKeyValue(obj != nil, key)
	f.loaded = true
}

// setLoadedObject records a loaded object (*T or nil) and its primary key of
// any type.
func (f *FK[T]) setLoadedObject(obj any, key any) {
	f.obj, _ = obj.(*T)
	f.key = objectKeyValue(f.obj != nil, key)
	f.loaded = true
}

// setKeyField records the attribute name of the field of T that the key
// holds the value of, "" for the primary key.
func (f *FK[T]) setKeyField(attr string) { f.keyField = attr }

// Object returns the loaded object and whether it has been loaded.
func (f FK[T]) Object() (*T, bool) { return f.obj, f.loaded }

// loadedObject returns the loaded object, a *T, and whether it is loaded.
func (f FK[T]) loadedObject() (any, bool) { return f.obj, f.loaded }

// Scan implements sql.Scanner.
func (f *FK[T]) Scan(src any) error {
	key, err := scanRelationKey(f.relTarget(), "FK", src)
	if err != nil {
		return err
	}
	f.key = key
	f.obj = nil
	f.loaded = false
	return nil
}

// Value implements driver.Valuer. It returns nil when the FK is unset,
// otherwise the primary key (calling driver.Valuer when implemented).
func (f FK[T]) Value() (driver.Value, error) {
	return relationDriverValue(f.key)
}

// relKind reports the relation kind, allowing reflection to detect relation fields.
func (FK[T]) relKind() RelKind { return RelFK }

// relTarget reports the related struct type.
func (FK[T]) relTarget() reflect.Type { var z T; return reflect.TypeOf(z) }

// relationMarker is implemented by relation field types (e.g. FK[T]) so that
// reflection can detect them without knowing the concrete type parameter.
type relationMarker interface {
	relKind() RelKind
	relTarget() reflect.Type
}

// RelatedObjects returns a QuerySet of Child rows whose FK column equals
// parentPK. fkColumn is the FK column on Child (e.g. "author_id"). It documents
// the reverse-FK pattern; callers may equivalently write
// Query[Child](db).Filter(fkColumn, parentPK).
func RelatedObjects[Child any](db *DB, fkColumn string, parentPK int64) *QuerySet[Child] {
	return Query[Child](db).Filter(fkColumn, parentPK)
}

// Fetch loads the related object. If it is already loaded it is returned
// directly; otherwise it is fetched via BaseQuery[T](db).Get on the stored key. Any
// error (including ErrDoesNotExist) is propagated.
//
// Under the tag to_field=, the key is the value of that field of T. Fetch
// knows this only for an FK of a row that the ORM loaded or saved; on an FK
// that the code built and never saved, it looks the key up as a primary
// key.
func (f *FK[T]) Fetch(ctx context.Context, db *DB) (*T, error) {
	if f.loaded {
		if f.obj == nil {
			var zero T
			if m, ok := db.Registry().ModelOf(zero); ok {
				return nil, doesNotExist(m)
			}
			return nil, ErrDoesNotExist
		}
		return f.obj, nil
	}
	if f.key == nil {
		var zero T
		if m, ok := db.Registry().ModelOf(zero); ok {
			return nil, doesNotExist(m)
		}
		return nil, ErrDoesNotExist
	}
	v, err := BaseQuery[T](db).Get(ctx, keyLookup(f.keyField), f.key)
	if err != nil {
		return nil, err
	}
	f.obj = &v
	f.loaded = true
	return &v, nil
}

// keyLookup returns the lookup of the field of attribute name attr, the
// key field of a relation, "pk" for "".
func keyLookup(attr string) string {
	if attr == "" {
		return "pk"
	}
	return attr
}

// PKsOf returns the integer primary-key values of parents, read by reflection
// from each parent's primary-key field. It returns an error when no model is
// registered for T or the model has no integer primary key.
func PKsOf[T any](db *DB, parents []T) ([]int64, error) {
	if len(parents) == 0 {
		return nil, nil
	}
	var zero T
	m, ok := db.Registry().ModelOf(zero)
	if !ok {
		return nil, fmt.Errorf("orm: PKsOf: no model registered for %T", zero)
	}
	pk := m.PrimaryKey()
	if pk == nil {
		return nil, fmt.Errorf("orm: PKsOf: model %s has no primary key", m.Name())
	}
	pks := make([]int64, len(parents))
	for i := range parents {
		val, _, err := extractModelPK(m, reflect.ValueOf(parents[i]))
		if err != nil {
			return nil, fmt.Errorf("orm: PKsOf: %w", err)
		}
		id, ok := val.(int64)
		if !ok && val != nil {
			return nil, fmt.Errorf("orm: PKsOf: model %s primary key %s is not an integer", m.Name(), pk.Name)
		}
		pks[i] = id
	}
	return pks, nil
}

// sameKeyValue reports whether the normalized keys a and b are both set, of
// one comparable type and equal.
func sameKeyValue(a, b any) bool {
	if a == nil || b == nil {
		return false
	}
	t := reflect.TypeOf(a)
	return t == reflect.TypeOf(b) && t.Comparable() && a == b
}

// normalizeKeyValue normalizes a primary key or foreign key value into a
// comparable canonical Go value (int64 for integers, string for []byte),
// returning nil when v is nil or the zero value of its type.
func normalizeKeyValue(v any) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		if len(b) == 0 {
			return nil
		}
		return string(b)
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() || rv.IsZero() {
		return nil
	}
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(rv.Uint())
	case reflect.String:
		return rv.String()
	default:
		return rv.Interface()
	}
}

// rowKeyValue normalizes key as normalizeKeyValue does, but keeps the empty
// text key "": the key of a row or of an object, as Django's text primary
// key "" is a key of its own. SetKey, SetPK and SetObject without an object
// take "" for unset.
func rowKeyValue(key any) any {
	if s, ok := key.(string); ok && s == "" {
		return ""
	}
	return normalizeKeyValue(key)
}

// objectKeyValue is rowKeyValue for a relation with an object (hasObj) and
// normalizeKeyValue for one without.
func objectKeyValue(hasObj bool, key any) any {
	if hasObj {
		return rowKeyValue(key)
	}
	return normalizeKeyValue(key)
}

// relationDriverValue converts a relation key to a driver.Value, returning nil
// when the key is unset and calling driver.Valuer when implemented. The key
// "" of SetObject or of a loaded row stays "".
func relationDriverValue(key any) (driver.Value, error) {
	if s, ok := key.(string); ok && s == "" {
		return "", nil
	}
	key = normalizeKeyValue(key)
	if key == nil {
		return nil, nil
	}
	if valuer, ok := key.(driver.Valuer); ok {
		return valuer.Value()
	}
	return key, nil
}

// scanRelationKey converts a database/sql scan source into a relation key for a
// relation targeting targetType. Integer sources and non-text targets keep
// int64 parsing; text targets store a string for []byte and string sources,
// also the empty text key "", which only NULL leaves unset.
func scanRelationKey(targetType reflect.Type, typeName string, src any) (any, error) {
	switch v := src.(type) {
	case nil:
		return nil, nil
	case int64:
		return normalizeKeyValue(v), nil
	case int:
		return normalizeKeyValue(int64(v)), nil
	case int32:
		return normalizeKeyValue(int64(v)), nil
	case UUID:
		return normalizeKeyValue(v), nil
	case []byte:
		if targetKeyIsText(targetType) {
			return string(v), nil
		}
		n, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("orm: %s.Scan: cannot parse %q as int64: %w", typeName, v, err)
		}
		return normalizeKeyValue(n), nil
	case string:
		if targetKeyIsText(targetType) {
			return v, nil
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("orm: %s.Scan: cannot parse %q as int64: %w", typeName, v, err)
		}
		return normalizeKeyValue(n), nil
	default:
		return nil, fmt.Errorf("orm: %s.Scan: unsupported source type %T", typeName, src)
	}
}

// targetKeyIsText reports whether the primary key field of struct type rt is a
// text field (string without type=uuid).
func targetKeyIsText(rt reflect.Type) bool {
	for range 8 {
		if rt == nil || rt.Kind() != reflect.Struct {
			return false
		}
		var pkField *reflect.StructField
		var idField *reflect.StructField
		for i := range rt.NumField() {
			sf := rt.Field(i)
			if sf.PkgPath != "" {
				continue
			}
			tag := sf.Tag.Get("orm")
			if tag == "-" {
				continue
			}
			if tagHasToken(tag, "pk") {
				pkField = &sf
				break
			}
			if sf.Name == "ID" {
				idField = &sf
			}
		}
		if pkField == nil {
			pkField = idField
		}
		if pkField == nil {
			return false
		}
		if rm, ok := reflect.Zero(pkField.Type).Interface().(relationMarker); ok {
			rt = rm.relTarget()
			continue
		}
		ft := pkField.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		return ft.Kind() == reflect.String && !tagHasToken(pkField.Tag.Get("orm"), "type=uuid")
	}
	return false
}
