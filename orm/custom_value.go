package orm

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// CustomValue is the contract of a custom field value type, the Go
// counterpart of a subclass of a Django model field that converts its
// values (from_db_value, to_python and get_db_prep_value).
//
// A struct field whose type T is no built-in field type, where *T is a
// sql.Scanner and T a driver.Valuer, is a field of a custom value type. The
// tag type= names the base field whose column and options the field has,
// such as type=char;max_length=10 or type=decimal;max_digits=20. The ORM
// stores the result of Value as a value of the base field, NULL for nil.
// It builds the values that it reads, in a model, Values, ValuesList and
// the Max, Min and Sum of the column, with Scan, which gets the value as
// the base field reads it: an int64 for an integer field, a float64, a
// string, a bool, a time.Time, a Decimal, a Date, a Time, a time.Duration,
// a UUID or a []byte. The type=auto tag makes the field an auto primary key,
// whose generated key reaches Scan as an int64.
//
// A named type of a basic kind with these methods, such as type Markup
// string, is a custom value type too. Its base field is the field of its
// kind, and a type= tag can name another.
//
// *T can also implement PreSaver. The forms package builds the form field
// of the base field for a model form, and forms.FormFielder replaces it.
// With checks.DeprecatedField or checks.RemovedField the model checks
// report the fields of the type as deprecated or removed.
type CustomValue interface {
	sql.Scanner
	driver.Valuer
}

// PreSaver is implemented by a custom value type that changes its value
// before a save, Django's Field.pre_save. PreSave gets add true before an
// insert and false before an update, and runs after the auto_now stamps.
// An error stops the save.
type PreSaver interface {
	PreSave(add bool) error
}

// scannerType and valuerType are the reflect types of sql.Scanner and
// driver.Valuer.
var (
	scannerType = reflect.TypeFor[sql.Scanner]()
	valuerType  = reflect.TypeFor[driver.Valuer]()
)

// isCustomValueType reports whether rt, a type that is no built-in field
// type, is a custom value type: *rt is a sql.Scanner and rt a
// driver.Valuer.
func isCustomValueType(rt reflect.Type) bool {
	return reflect.PointerTo(rt).Implements(scannerType) && rt.Implements(valuerType)
}

// customSeedKinds maps the base field of a type= tag to the kind that a
// field of a custom value type starts with. applyTypeTag then sets the kind
// of the tag, as it does for a field of the matching Go type.
var customSeedKinds = map[string]Kind{
	"char":              KindChar,
	"text":              KindChar,
	"slug":              KindChar,
	"email":             KindChar,
	"url":               KindChar,
	"filepath":          KindChar,
	"ip":                KindChar,
	"generic_ip":        KindChar,
	"uuid":              KindUUID,
	"auto":              KindInt,
	"int":               KindInt,
	"smallint":          KindInt,
	"bigint":            KindInt,
	"positive_smallint": KindInt,
	"positive_int":      KindInt,
	"positive_bigint":   KindInt,
	"float":             KindFloat,
	"decimal":           KindDecimal,
	"bool":              KindBool,
	"datetime":          KindDateTime,
	"date":              KindDateTime,
	"time":              KindDateTime,
	"duration":          KindDuration,
	"binary":            KindBinary,
}

// inferCustomKind sets the starting kind of f, a field of custom value type
// rt, from the type= token of its tag.
func inferCustomKind(f *Field, rt reflect.Type, fieldName, tag string) error {
	base := ""
	for tok := range strings.SplitSeq(tag, ";") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(tok), "type="); ok {
			base = name
		}
	}
	if base == "" {
		return fmt.Errorf("orm: field %s: the custom value type %s needs a type= tag that names its base field", fieldName, rt)
	}
	kind, ok := customSeedKinds[base]
	if !ok {
		return fmt.Errorf("orm: field %s: unknown field type %q", fieldName, base)
	}
	f.Kind = kind
	if kind == KindChar {
		f.MaxLength = 255
	}
	f.custom = rt
	return nil
}

// newCustomValue returns the value of custom value type rt that Scan builds
// from base.
func newCustomValue(rt reflect.Type, base any) (any, error) {
	nv := reflect.New(rt)
	if err := nv.Interface().(sql.Scanner).Scan(base); err != nil {
		return nil, err
	}
	return nv.Elem().Interface(), nil
}

// scanCustomInto sets dst, a field of a custom value type or a pointer to
// one, to the value that Scan builds from base. A nil base sets a pointer
// to nil.
func scanCustomInto(dst reflect.Value, base any) error {
	if dst.Kind() == reflect.Pointer {
		if base == nil {
			dst.SetZero()
			return nil
		}
		elem := reflect.New(dst.Type().Elem())
		if err := elem.Interface().(sql.Scanner).Scan(base); err != nil {
			return err
		}
		dst.Set(elem)
		return nil
	}
	return dst.Addr().Interface().(sql.Scanner).Scan(base)
}

// customBaseValue converts v, read from the column of f, a field of a
// custom value type, to the value of the base field that Scan gets.
func customBaseValue(d Dialect, f *Field, v any) (any, error) {
	base, err := convertValue(v, fieldValueType(f))
	if err != nil || base == nil {
		return base, err
	}
	switch x := base.(type) {
	case Decimal:
		// Re-quantize as a decimal field does on SQLite.
		if f.MaxDigits > 0 && d != nil && d.Name() == "sqlite" {
			return x.Quantize(f.DecimalPlaces), nil
		}
	case time.Time:
		// Read in UTC, as a date and time field does.
		return x.UTC(), nil
	}
	return base, nil
}

// customValueOf returns the driver value of v, a value of the custom value
// type of field f or of the key that f relates to, and reports whether v
// was one.
func customValueOf(f *Field, v any) (any, bool, error) {
	root := targetRootKey(f)
	if root == nil || root.custom == nil || reflect.TypeOf(v) != root.custom {
		return nil, false, nil
	}
	dv, err := v.(driver.Valuer).Value()
	return dv, true, err
}

// customTypeOf returns the custom value type that the values of node n
// have: that of the column of a field of one, or of a relation to its key,
// and of the Max, Min or Sum of such a column, as the output field of
// Django's aggregate is its source field. It returns nil for any other.
func customTypeOf(n sqlNode) reflect.Type {
	switch x := n.(type) {
	case colNode:
		if x.field != nil {
			if root := targetRootKey(x.field); root != nil {
				return root.custom
			}
		}
	case aggNode:
		switch x.fn {
		case "MAX", "MIN", "SUM":
			if x.arg != nil {
				return customTypeOf(x.arg)
			}
		}
	}
	return nil
}

// convertNodeValue converts v, read from the column of node n, as
// convertValue does for the type of n, and builds the custom value of n, if
// n has one.
func convertNodeValue(v any, n sqlNode) (any, error) {
	out, err := convertValue(v, n.vtype())
	if err != nil || out == nil {
		return out, err
	}
	if rt := customTypeOf(n); rt != nil {
		return newCustomValue(rt, out)
	}
	return out, nil
}

// applyPreSave calls PreSave(add) of the value of each field of fields of
// v that has a custom value type with the method, as Django calls
// Field.pre_save before it writes the field. An update skips the primary
// key, which it does not write.
func applyPreSave(v reflect.Value, fields []*Field, add bool) error {
	for _, f := range fields {
		if f.custom == nil || f.Index == nil || !add && f.PrimaryKey {
			continue
		}
		fv := v.FieldByIndex(f.Index)
		if fv.Kind() == reflect.Pointer {
			if fv.IsNil() {
				continue
			}
			fv = fv.Elem()
		}
		if p, ok := fv.Addr().Interface().(PreSaver); ok {
			if err := p.PreSave(add); err != nil {
				return fmt.Errorf("orm: field %s: %w", f.Name, err)
			}
		}
	}
	return nil
}

// CustomType returns the Go type of the values of f, a field of a custom
// value type, and nil for any other field. See CustomValue.
func (f *Field) CustomType() reflect.Type { return f.custom }

// BaseValue returns v, a value of the custom value type of f, as the value
// of the base field of f: the result of Value read as the base field reads
// its column, nil for NULL. Any other v returns as it is.
func (f *Field) BaseValue(v any) (any, error) {
	if f.custom == nil || reflect.TypeOf(v) != f.custom {
		return v, nil
	}
	dv, err := v.(driver.Valuer).Value()
	if err != nil || dv == nil {
		return nil, err
	}
	return convertValue(dv, fieldValueType(f))
}

// customToPython is ToPython of f, a field of a custom value type, as the
// to_python of a Django field subclass returns its own type: a value of
// the type returns as it is, and any other converts as for the base field,
// then Scan builds the value of the type from it.
func customToPython(f *Field, value any) (any, error) {
	if value == nil || reflect.TypeOf(value) == f.custom {
		return value, nil
	}
	base, err := toPythonKind(f, value)
	if err != nil || base == nil {
		return base, err
	}
	return newCustomValue(f.custom, base)
}

// BaseType returns the Go type of the values of the base field of f, a field
// of a custom value type, as BaseValue returns them and Scan gets them, and
// nil for any other field.
func (f *Field) BaseType() reflect.Type {
	if f.custom == nil {
		return nil
	}
	return valueGoTypes[fieldValueType(f)]
}

// valueGoTypes maps a value type to the Go type of the values that
// convertValue returns for it.
var valueGoTypes = map[valueType]reflect.Type{
	typeInt:       reflect.TypeFor[int64](),
	typeFloat:     reflect.TypeFor[float64](),
	typeString:    reflect.TypeFor[string](),
	typeBool:      reflect.TypeFor[bool](),
	typeTime:      timeType,
	typeDecimal:   decimalType,
	typeDate:      dateType,
	typeTimeOfDay: timeOfDayType,
	typeDuration:  durationType,
	typeUUID:      uuidType,
	typeJSON:      jsonRawMessageType,
	typeBinary:    byteSliceType,
}
