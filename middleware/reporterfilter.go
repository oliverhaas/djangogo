package middleware

import (
	"fmt"
	"net/http"
	"reflect"
	"regexp"
)

// defaultHiddenSettings is SafeExceptionReporterFilter.hidden_settings: a
// name it matches hints at a secret, and its value is not shown.
var defaultHiddenSettings = regexp.MustCompile(`(?i)API|AUTH|TOKEN|KEY|SECRET|PASS|SIGNATURE|HTTP_COOKIE`)

// maxCleanseDepth bounds how deep CleanseSetting descends into a value, so
// that a value that refers to itself through a pointer ends.
const maxCleanseDepth = 16

// ExceptionReporterFilter hides sensitive values in the technical 500 report,
// Django's SafeExceptionReporterFilter. The report shows the substitute in
// place of the value of each setting, GET or POST parameter, cookie and
// request header whose name HiddenSettings matches. The zero value is
// Django's default filter. Set RecoverOptions.Filter to use another one, as
// Django's DEFAULT_EXCEPTION_REPORTER_FILTER setting names a subclass, or
// WithExceptionReporterFilter for the report of one request.
type ExceptionReporterFilter struct {
	// CleansedSubstitute replaces a hidden value (cleansed_substitute).
	// Empty means "********************".
	CleansedSubstitute string
	// HiddenSettings matches the names whose values are hidden
	// (hidden_settings). Nil means the names that contain API, AUTH, TOKEN,
	// KEY, SECRET, PASS, SIGNATURE or HTTP_COOKIE in any case.
	HiddenSettings *regexp.Regexp
	// IsActive reports whether the report of the request r hides the POST
	// values that SensitivePostParameters marks (is_active). Nil means
	// active without the Debug option of Recover, as Django's filter is
	// active while DEBUG is False.
	IsActive func(r *http.Request) bool
}

// hidden reports whether the value of name is hidden. The empty name, of an
// element of a list or of a map key that is not a string, is never hidden.
func (f ExceptionReporterFilter) hidden(name string) bool {
	if name == "" {
		return false
	}
	re := f.HiddenSettings
	if re == nil {
		re = defaultHiddenSettings
	}
	return re.MatchString(name)
}

// substitute returns the text that replaces a hidden value.
func (f ExceptionReporterFilter) substitute() string {
	if f.CleansedSubstitute == "" {
		return cleansedSubstitute
	}
	return f.CleansedSubstitute
}

// CleanseSetting returns the value of the setting key with its sensitive
// parts replaced by the substitute, Django's cleanse_setting. It returns the
// substitute when HiddenSettings matches key. Otherwise a map is returned as
// a new map with each entry cleansed under its key: a map[string]any when the
// keys are strings, else a map[any]any where only the string keys are
// matched. A slice or an array of maps, slices, structs, pointers or
// interfaces is returned as a []any with each element cleansed under the
// empty key, which matches nothing. A struct is returned as a map[string]any
// of its exported fields, each cleansed under its field name; its unexported
// fields are left out. A pointer is cleansed as what it points to. Any other
// value is returned as it is, and so is a value that formats itself (a
// fmt.Stringer or an error). A function is never called.
//
// Go: Django recurses into dicts, lists and tuples, the containers of its
// settings. The settings of Go are structs as well, as conf.Database, whose
// Password field is hidden the same way. A value deeper than 16 levels is
// replaced by the substitute, so that a value that refers to itself ends.
func (f ExceptionReporterFilter) CleanseSetting(key string, value any) any {
	if f.hidden(key) {
		return f.substitute()
	}
	return f.cleanse(value, 0)
}

// cleanse returns value with the sensitive parts of its maps, slices and
// structs replaced. depth counts the containers around value.
func (f ExceptionReporterFilter) cleanse(value any, depth int) any {
	switch value.(type) {
	case nil, fmt.Stringer, error:
		return value
	}
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return value
		}
		v = v.Elem()
	}
	if !isContainer(v.Kind()) {
		return value
	}
	if depth >= maxCleanseDepth {
		return f.substitute()
	}
	switch v.Kind() {
	case reflect.Map:
		return f.cleanseMap(v, depth)
	case reflect.Slice, reflect.Array:
		if !isContainer(v.Type().Elem().Kind()) && v.Type().Elem().Kind() != reflect.Interface &&
			v.Type().Elem().Kind() != reflect.Pointer {
			// A list of plain values has nothing to hide under the
			// empty key.
			return value
		}
		out := make([]any, v.Len())
		for i := range v.Len() {
			out[i] = f.cleanseEntry("", v.Index(i), depth)
		}
		return out
	default:
		t := v.Type()
		out := make(map[string]any, t.NumField())
		for i := range t.NumField() {
			field := t.Field(i)
			if field.IsExported() {
				out[field.Name] = f.cleanseEntry(field.Name, v.Field(i), depth)
			}
		}
		return out
	}
}

// cleanseMap returns the entries of the map v, each cleansed under its key.
func (f ExceptionReporterFilter) cleanseMap(v reflect.Value, depth int) any {
	if v.Type().Key().Kind() == reflect.String {
		out := make(map[string]any, v.Len())
		for iter := v.MapRange(); iter.Next(); {
			key := iter.Key().String()
			out[key] = f.cleanseEntry(key, iter.Value(), depth)
		}
		return out
	}
	out := make(map[any]any, v.Len())
	for iter := v.MapRange(); iter.Next(); {
		// Like Django's cleanse_setting, a key that is not a string is
		// never sensitive.
		key, _ := iter.Key().Interface().(string)
		out[iter.Key().Interface()] = f.cleanseEntry(key, iter.Value(), depth)
	}
	return out
}

// cleanseEntry returns the cleansed value of an entry of a container under
// name: the substitute when name is hidden.
func (f ExceptionReporterFilter) cleanseEntry(name string, v reflect.Value, depth int) any {
	if f.hidden(name) {
		return f.substitute()
	}
	return f.cleanse(v.Interface(), depth+1)
}

// isContainer reports whether a value of kind k holds other values that
// CleanseSetting looks into.
func isContainer(k reflect.Kind) bool {
	return k == reflect.Map || k == reflect.Slice || k == reflect.Array || k == reflect.Struct
}

// SafeSettings returns the settings with the value of each one cleansed under
// its name (see CleanseSetting), Django's get_safe_settings. The technical
// 500 report shows them in its section "Settings".
func (f ExceptionReporterFilter) SafeSettings(settings map[string]any) map[string]any {
	out := make(map[string]any, len(settings))
	for name, value := range settings {
		out[name] = f.CleanseSetting(name, value)
	}
	return out
}

// settingRepr formats the value of a setting for the report: a string as its
// Python repr, as Django's pprint shows it, a function by its type, as it is
// never called, and any other value with %v.
func settingRepr(value any) string {
	if s, ok := value.(string); ok {
		return pyRepr(s)
	}
	if value != nil && reflect.TypeOf(value).Kind() == reflect.Func {
		return fmt.Sprintf("%T", value)
	}
	return fmt.Sprintf("%v", value)
}
