package orm

import (
	"reflect"
	"sync"
)

// absoluteURLer is a model with Django's get_absolute_url.
type absoluteURLer interface {
	GetAbsoluteURL() string
}

// absoluteURLerType is the type of absoluteURLer.
var absoluteURLerType = reflect.TypeFor[absoluteURLer]()

// absoluteURLOverrides maps the Go struct type of a model to the URL
// function that OverrideAbsoluteURLs set for it.
var absoluteURLOverrides sync.Map

// OverrideAbsoluteURLs sets the URL functions of models of r, Django's
// ABSOLUTE_URL_OVERRIDES. A key is the lowercase label of a model, such as
// "auth.user", and its function returns the URL of an instance, which it
// receives as a pointer to the model struct. The function replaces the
// GetAbsoluteURL method of the model, or gives a model without the method a
// URL. A key that names no model of r is ignored, as Django ignores it. The
// overrides are process-wide, as Django's settings are, so AbsoluteURL reads
// them without a registry.
func (r *Registry) OverrideAbsoluteURLs(overrides map[string]func(obj any) string) {
	for _, m := range r.models {
		if fn := overrides[m.LabelLower()]; fn != nil {
			absoluteURLOverrides.Store(m.goType, fn)
		}
	}
}

// AbsoluteURL returns the URL of obj, a model instance or a pointer to one,
// Django's get_absolute_url: the function that OverrideAbsoluteURLs set for
// the model of obj, else the GetAbsoluteURL method of obj or of a pointer to
// it. It reports false when obj has neither.
func AbsoluteURL(obj any) (string, bool) {
	v := reflect.ValueOf(obj)
	if !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
		return "", false
	}
	ptr := v
	if v.Kind() != reflect.Pointer {
		ptr = reflect.New(v.Type())
		ptr.Elem().Set(v)
	}
	if fn, ok := absoluteURLOverrides.Load(ptr.Type().Elem()); ok {
		return fn.(func(any) string)(ptr.Interface()), true
	}
	if u, ok := ptr.Interface().(absoluteURLer); ok {
		return u.GetAbsoluteURL(), true
	}
	return "", false
}

// HasAbsoluteURL reports whether the instances of t, a model struct type or
// a pointer to one, have a URL for AbsoluteURL: a function of
// OverrideAbsoluteURLs or a GetAbsoluteURL method.
func HasAbsoluteURL(t reflect.Type) bool {
	if t == nil {
		return false
	}
	if t.Kind() != reflect.Pointer {
		t = reflect.PointerTo(t)
	}
	if _, ok := absoluteURLOverrides.Load(t.Elem()); ok {
		return true
	}
	return t.Implements(absoluteURLerType)
}
