package orm

import (
	"database/sql"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// timeLayouts are the text forms of a timestamp the drivers produce for a
// value without a declared column type, such as MIN(created_at) on SQLite.
var timeLayouts = []string{
	"2006-01-02 15:04:05.999999999 -0700 MST",
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02T15:04:05.999999999-07:00",
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006-01-02",
}

// parseTime parses the text form of a timestamp.
func parseTime(s string) (time.Time, error) {
	// time.Time.String appends the monotonic clock reading, which no layout
	// accepts.
	if i := strings.Index(s, " m="); i >= 0 {
		s = s[:i]
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("orm: cannot parse %q as a time", s)
}

// convertValue converts a value read from the driver to the Go type that
// stands for t: int64, float64, string, bool, or time.Time. NULL stays nil.
// The drivers disagree on the type of a computed column (PostgreSQL returns
// SUM and AVG as text, SQLite returns a timestamp aggregate as text), and the
// conversion gives both the same result. A value of unknown type, such as
// that of RawSQL, keeps its type, with an integer as an int64 and a float as
// a float64.
func convertValue(v any, t valueType) (any, error) {
	if v == nil {
		return nil, nil
	}
	if t == typeBinary || t == typeJSON || t == typeDecimal || t == typeDate ||
		t == typeTimeOfDay || t == typeDuration || t == typeUUID {
		return convertKindValue(v, t)
	}
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	switch t {
	case typeInt:
		return toInt64(v)
	case typeFloat:
		return toFloat64(v)
	case typeString:
		if s, ok := v.(string); ok {
			return s, nil
		}
		return fmt.Sprint(v), nil
	case typeBool:
		return toBool(v)
	case typeTime:
		switch x := v.(type) {
		case time.Time:
			return x.UTC(), nil
		case string:
			t, err := parseTime(x)
			if err != nil {
				return nil, err
			}
			return t.UTC(), nil
		}
		return nil, fmt.Errorf("orm: cannot convert %T to a time", v)
	}
	switch x := v.(type) {
	case int8:
		return int64(x), nil
	case int16:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case int:
		return int64(x), nil
	case float32:
		return float64(x), nil
	}
	return v, nil
}

// toInt64 converts a driver value to an int64. A float or a decimal text
// without a fraction is accepted, since SUM of integers is a numeric on
// PostgreSQL.
func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int32:
		return int64(x), nil
	case int:
		return int64(x), nil
	case float64:
		return int64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case string:
		if n, err := strconv.ParseInt(x, 10, 64); err == nil {
			return n, nil
		}
		f, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return 0, fmt.Errorf("orm: cannot convert %q to an integer", x)
		}
		return int64(f), nil
	default:
		return 0, fmt.Errorf("orm: cannot convert %T to an integer", v)
	}
}

// toFloat64 converts a driver value to a float64.
func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return 0, fmt.Errorf("orm: cannot convert %q to a float", x)
		}
		return f, nil
	default:
		return 0, fmt.Errorf("orm: cannot convert %T to a float", v)
	}
}

// toBool converts a driver value to a bool. SQLite stores a boolean as 0 or 1.
func toBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case int64:
		return x != 0, nil
	case string:
		b, err := strconv.ParseBool(x)
		if err != nil {
			return false, fmt.Errorf("orm: cannot convert %q to a bool", x)
		}
		return b, nil
	default:
		return false, fmt.Errorf("orm: cannot convert %T to a bool", v)
	}
}

// assignScanned writes a value read from the driver into the struct field
// dst, converting between the common SQL and Go representations. NULL leaves
// a plain field at its zero value.
func assignScanned(dst reflect.Value, v any) error {
	if sc, ok := dst.Addr().Interface().(sql.Scanner); ok {
		return sc.Scan(v)
	}
	if v == nil {
		dst.SetZero()
		return nil
	}
	if dst.Type() == timeType {
		t, err := convertValue(v, typeTime)
		if err != nil {
			return err
		}
		dst.Set(reflect.ValueOf(t))
		return nil
	}
	switch dst.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := toInt64(v)
		if err != nil {
			return err
		}
		dst.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		i, err := toInt64(v)
		if err != nil {
			return err
		}
		dst.SetUint(uint64(i))
	case reflect.Float32, reflect.Float64:
		f, err := toFloat64(v)
		if err != nil {
			return err
		}
		dst.SetFloat(f)
	case reflect.Bool:
		b, err := toBool(v)
		if err != nil {
			return err
		}
		dst.SetBool(b)
	case reflect.String:
		switch s := v.(type) {
		case string:
			dst.SetString(s)
		case []byte:
			dst.SetString(string(s))
		default:
			return fmt.Errorf("orm: cannot assign %T into a string field", v)
		}
	default:
		return fmt.Errorf("orm: unsupported destination kind %s", dst.Kind())
	}
	return nil
}

// fieldTarget returns the Scan destination for field f of the struct elem.
func fieldTarget(d Dialect, elem reflect.Value, f *Field) any {
	return fieldScanner{dialect: d, field: f, dst: elem.FieldByIndex(f.Index)}
}

// relPlan describes one relation loaded by SelectRelated: either a forward
// FK/O2O field (field != nil) or a reverse O2O relation (rev != nil), the join
// its columns come from, and the plan of the object that owns the relation.
type relPlan struct {
	field *Field
	rev   *ReverseRelation
	// filtered is the filtered relation the plan loads, whose object the
	// owner holds under its name; field and rev are nil then.
	filtered *filteredRelation
	join     *join
	parent   int // index of the owning plan, or -1 for the row itself
	// fields are the fields of the related model to load, nil for all of
	// them, and deferred the attnames of the others.
	fields   []*Field
	deferred []string
}

// loaded returns the fields of the related model that the plan loads.
func (r *relPlan) loaded() []*Field {
	if r.fields != nil {
		return r.fields
	}
	return r.join.model.fields
}

// rowPlan describes the columns of a SELECT of model rows, in order: the
// model's own fields, the fields of each select_related target, the
// annotations, and any hidden ordering columns.
type rowPlan struct {
	dialect Dialect
	// alias is the alias of the database of the rows, which each object
	// records as its state.
	alias               string
	model               *Model
	prefetchParentField *Field
	// fields are the fields of the model to load, nil for all of them, and
	// deferred the attnames of the others, which each object records.
	fields     []*Field
	deferred   []string
	rels       []relPlan
	annots     []string
	annotTypes []valueType
	ncols      int
}

// loaded returns the fields of the model that the plan loads.
func (p *rowPlan) loaded() []*Field {
	if p.fields != nil {
		return p.fields
	}
	return p.model.fields
}

// scan reads the current row. It returns the model struct, addressable, and
// the annotation values in plan order.
func (p *rowPlan) scan(rows *sql.Rows) (reflect.Value, []any, error) {
	elem, _, annots, err := p.scanWithParent(rows)
	return elem, annots, err
}

// scanWithParent reads the current row together with the optional M2M prefetch
// parent primary key column.
func (p *rowPlan) scanWithParent(rows *sql.Rows) (reflect.Value, any, []any, error) {
	elem := reflect.New(p.model.goType).Elem()
	targets := make([]any, 0, p.ncols)
	var rawParentKey any
	if p.prefetchParentField != nil {
		targets = append(targets, &rawParentKey)
	}
	for _, f := range p.loaded() {
		targets = append(targets, fieldTarget(p.dialect, elem, f))
	}
	holders := make([][]any, len(p.rels))
	for i := range p.rels {
		holders[i] = make([]any, len(p.rels[i].loaded()))
		for k := range holders[i] {
			targets = append(targets, &holders[i][k])
		}
	}
	annots := make([]any, len(p.annots))
	for i := range annots {
		targets = append(targets, &annots[i])
	}
	for len(targets) < p.ncols {
		targets = append(targets, new(any))
	}
	if err := rows.Scan(targets...); err != nil {
		return elem, nil, nil, err
	}
	if err := p.attach(elem, holders); err != nil {
		return elem, nil, nil, err
	}
	if p.deferred != nil {
		setDeferred(p.model, elem, p.deferred)
	}
	setSaved(p.model, elem, p.alias)
	for i, t := range p.annotTypes {
		v, err := convertValue(annots[i], t)
		if err != nil {
			return elem, nil, nil, err
		}
		annots[i] = v
	}
	var parentKey any
	if p.prefetchParentField != nil {
		var err error
		parentKey, err = convertPrefetchParentKey(p.prefetchParentField, rawParentKey)
		if err != nil {
			return elem, nil, nil, err
		}
	}
	return elem, parentKey, annots, nil
}

// attach builds the select_related objects from their scanned columns and
// stores each on its forward relation field or reverse O2O RelCache. A
// relation whose primary key is NULL matched no row: a forward relation stays
// unloaded, a reverse O2O records a missing entry in RelCache (so RelatedOne
// returns ErrDoesNotExist without querying), and everything below it is
// skipped.
func (p *rowPlan) attach(elem reflect.Value, holders [][]any) error {
	objs := make([]reflect.Value, len(p.rels))
	// shares holds the children reached from their parents through a parent
	// link, which take the loaded relations of the parent once every
	// relation of the row is attached.
	type share struct {
		ownerModel, child *Model
		owner, childVal   reflect.Value
	}
	var shares []share
	for i := range p.rels {
		r := &p.rels[i]
		owner := elem
		ownerModel := p.model
		if r.parent >= 0 {
			if !objs[r.parent].IsValid() {
				continue
			}
			owner = objs[r.parent].Elem()
			ownerModel = p.rels[r.parent].join.model
		}
		target := r.join.model
		fields := r.loaded()
		var pk any
		for k, f := range fields {
			if f == target.pk {
				pk = holders[i][k]
			}
		}
		if pk == nil {
			switch {
			case r.filtered != nil:
				setReverseOneCacheModel(ownerModel, owner, r.filtered.name, nil, target, true)
			case r.rev != nil:
				setReverseOneCacheModel(ownerModel, owner, r.rev.Name, nil, target, true)
			}
			continue
		}
		pkKey, err := scanKeyForField(targetRootKey(target.pk), pk)
		if err != nil {
			return err
		}
		obj := reflect.New(target.goType)
		for k, f := range fields {
			if err := assignFieldScanned(p.dialect, f, obj.Elem().FieldByIndex(f.Index), holders[i][k]); err != nil {
				return fmt.Errorf("field %s.%s: %w", target.Name(), f.Name, err)
			}
		}
		if r.deferred != nil {
			setDeferred(target, obj.Elem(), r.deferred)
		}
		setSaved(target, obj.Elem(), p.alias)
		if r.filtered != nil {
			// The owner holds the object under the name of the filtered
			// relation.
			setReverseOneCacheModel(ownerModel, owner, r.filtered.name, obj.Interface(), target, false)
			if len(r.filtered.hops) == 1 {
				setFilteredBackReference(ownerModel, owner, r.filtered, obj)
			}
			objs[i] = obj
			continue
		}
		if r.rev != nil {
			setReverseOneCacheModel(ownerModel, owner, r.rev.Name, obj.Interface(), target, false)
			// Cache the back-reference on obj's forward O2O field so
			// obj.<field>.Fetch requires no query.
			setBackReference(ownerModel, owner, r.rev, obj)
			if r.rev.Field.Rel.ParentLink {
				shares = append(shares, share{ownerModel, target, owner, obj.Elem()})
			}
			objs[i] = obj
			continue
		}
		if r.field.Rel != nil && r.field.Rel.targetKey != nil {
			// The foreign key holds the value of its to_field= field.
			pkKey, _ = fieldKey(target.relatedKeyOf(r.field.Rel), obj.Elem())
		}
		setForwardObject(owner, r.field, obj, pkKey)
		// For a forward O2O, also cache the owning object on target's reverse
		// RelCache so following forward then back requires no query.
		if r.field.Rel != nil && r.field.Rel.Kind == RelO2O {
			if backRev := target.reverseForField(r.field); backRev != nil && !backRev.Hidden {
				setReverseOneCacheModel(target, obj.Elem(), backRev.Name, owner.Addr().Interface(), ownerModel, false)
			}
		}
		objs[i] = obj
	}
	for _, sh := range shares {
		shareParentRelations(sh.ownerModel, sh.owner, sh.child, sh.childVal)
	}
	return nil
}

// setFilteredBackReference gives obj, the related object of the filtered
// relation fr of owner, the owner on the other side of the relation, as
// Django's local_setter does for a filtered relation of one join: the object
// of a reverse relation holds the owner on its foreign key, and the object
// of a forward one-to-one relation holds the owner as its reverse one.
func setFilteredBackReference(ownerModel *Model, owner reflect.Value, fr *filteredRelation, obj reflect.Value) {
	switch {
	case fr.reverse != nil && fr.reverse.Kind != RelM2M:
		setBackReference(ownerModel, owner, fr.reverse, obj)
	case fr.forward != nil && fr.forward.Rel.Kind == RelO2O:
		target := fr.target()
		if backRev := target.reverseForField(fr.forward); backRev != nil && !backRev.Hidden {
			setReverseOneCacheModel(target, obj.Elem(), backRev.Name, owner.Addr().Interface(), ownerModel, false)
		}
	}
}

// setBackReference gives obj, the related object of the reverse relation rev
// of owner, the owner as the object of its foreign key, so that reading it
// back runs no query. It does nothing when rev is no relation of the owner,
// as for a filtered relation that ends on the reverse relation of a model it
// joins on the way.
func setBackReference(ownerModel *Model, owner reflect.Value, rev *ReverseRelation, obj reflect.Value) {
	back := ownerAs(ownerModel, owner.Addr(), rev.Field.Rel.Target)
	if !back.IsValid() {
		return
	}
	if ownerPK, zero := reverseOwnerKey(ownerModel, owner, rev); !zero {
		setForwardObject(obj.Elem(), rev.Field, back, ownerPK)
	}
}
