package conf

import (
	"errors"
	"reflect"
)

// Values returns the settings by their Django names, as Django's diffsettings
// reads the settings module. A field of Settings is keyed by its env tag, or by
// the upper snake case of its name when it has none: Databases is DATABASES,
// Templates is TEMPLATES. Database is left out, since it is the "default"
// entry of DATABASES. The values are not copies.
func (s *Settings) Values() map[string]any {
	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	values := make(map[string]any, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Name == "Database" {
			continue
		}
		name := f.Tag.Get("env")
		if name == "" || name == "-" {
			name = envName(f.Name)
		}
		values[name] = v.Field(i).Interface()
	}
	return values
}

// Namespace returns the value of the namespace name as Get does, for a caller
// that does not know its type.
func (s *Settings) Namespace(name string) (any, error) {
	ns, err := lookupNamespace(name)
	if err != nil {
		return nil, err
	}
	value, errs := s.resolveNamespace(name, ns)
	return value.Interface(), errors.Join(errs...)
}
