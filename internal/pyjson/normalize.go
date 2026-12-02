package pyjson

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"unicode/utf8"
)

// Normalize converts v into JSON values (Django's normalize_json): nil, bool,
// string, the numbers, json.Number, []any, map[string]any and Object. A value
// of a named basic type becomes its basic type, a []byte of valid UTF-8 a
// string, any other slice or array an []any and a map a map[string]any.
// Numeric and boolean map keys become their JSON text, as json.dumps writes
// them. Any other type, such as a struct, a pointer or a time.Time, is an
// error.
func Normalize(v any) (any, error) {
	switch val := v.(type) {
	case nil, bool, string, json.Number,
		int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr, float32, float64:
		return val, nil
	case Object:
		out := make(Object, len(val))
		for i, m := range val {
			n, err := Normalize(m.Value)
			if err != nil {
				return nil, err
			}
			out[i] = Member{Key: m.Key, Value: n}
		}
		return out, nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return rv.Convert(basicTypes[rv.Kind()]).Interface(), nil
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			b := rv.Bytes()
			if !utf8.Valid(b) {
				return nil, fmt.Errorf("Unsupported value: %T", v) //nolint:staticcheck // Django's message
			}
			return string(b), nil
		}
		return normalizeList(rv)
	case reflect.Array:
		return normalizeList(rv)
	case reflect.Map:
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			key, err := normalizeKey(iter.Key())
			if err != nil {
				return nil, err
			}
			n, err := Normalize(iter.Value().Interface())
			if err != nil {
				return nil, err
			}
			out[key] = n
		}
		return out, nil
	}
	return nil, fmt.Errorf("Unsupported type: %T", v) //nolint:staticcheck // Django's message
}

// basicTypes maps each numeric kind to its predeclared type.
var basicTypes = map[reflect.Kind]reflect.Type{
	reflect.Int: reflect.TypeFor[int](), reflect.Int8: reflect.TypeFor[int8](),
	reflect.Int16: reflect.TypeFor[int16](), reflect.Int32: reflect.TypeFor[int32](),
	reflect.Int64: reflect.TypeFor[int64](), reflect.Uint: reflect.TypeFor[uint](),
	reflect.Uint8: reflect.TypeFor[uint8](), reflect.Uint16: reflect.TypeFor[uint16](),
	reflect.Uint32: reflect.TypeFor[uint32](), reflect.Uint64: reflect.TypeFor[uint64](),
	reflect.Uintptr: reflect.TypeFor[uintptr](), reflect.Float32: reflect.TypeFor[float32](),
	reflect.Float64: reflect.TypeFor[float64](),
}

// normalizeList normalizes the elements of a slice or an array into an []any.
func normalizeList(rv reflect.Value) (any, error) {
	out := make([]any, rv.Len())
	for i := range out {
		n, err := Normalize(rv.Index(i).Interface())
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

// normalizeKey returns the JSON object key of a map key: a string as it is,
// a number or a bool as json.dumps writes it.
func normalizeKey(k reflect.Value) (string, error) {
	switch k.Kind() {
	case reflect.String:
		return k.String(), nil
	case reflect.Bool:
		return strconv.FormatBool(k.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(k.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		return FormatFloat(k.Float()), nil
	case reflect.Interface:
		if k.IsNil() {
			return "null", nil
		}
		return normalizeKey(k.Elem())
	}
	return "", fmt.Errorf("Unsupported type: %s", k.Type()) //nolint:staticcheck // Django's message
}

// Clone returns a deep copy of a value that Normalize returned, which shares
// no slice or map with it.
func Clone(v any) any {
	switch val := v.(type) {
	case []any:
		out := make([]any, len(val))
		for i, e := range val {
			out[i] = Clone(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, e := range val {
			out[k] = Clone(e)
		}
		return out
	case Object:
		out := make(Object, len(val))
		for i, m := range val {
			out[i] = Member{Key: m.Key, Value: Clone(m.Value)}
		}
		return out
	}
	return v
}
