package admin

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/oliverhaas/djangogo/internal/reflectutil"
	"github.com/oliverhaas/djangogo/orm"
)

// AlreadyRegistered is the panic value of Register for a model that the
// site has already, Django's AlreadyRegistered.
type AlreadyRegistered struct {
	// Msg is Django's message, for example "The model Person is already
	// registered in app 'shop'."
	Msg string
}

// Error returns the message.
func (e *AlreadyRegistered) Error() string { return e.Msg }

// NotRegistered is the error of Unregister and GetModelAdmin for a model that
// the site does not have, Django's NotRegistered.
type NotRegistered struct {
	// Msg is Django's message, for example "The model Person is not
	// registered".
	Msg string
}

// Error returns the message.
func (e *NotRegistered) Error() string { return e.Msg }

// Unregister removes model T from site, Django's AdminSite.unregister. It
// returns a *NotRegistered error when site does not have T.
func Unregister[T any](site *AdminSite) error {
	e := entryOf[T](site)
	if e == nil {
		return &NotRegistered{Msg: fmt.Sprintf("The model %s is not registered", reflect.TypeFor[T]().Name())}
	}
	delete(site.byKey, entryKey{app: e.app, slug: e.slug})
	site.entries = slices.DeleteFunc(site.entries, func(x *entry) bool { return x == e })
	site.invalidateReverseRouter()
	return nil
}

// IsRegistered reports whether site has model T, Django's
// AdminSite.is_registered.
func IsRegistered[T any](site *AdminSite) bool {
	return entryOf[T](site) != nil
}

// GetModelAdmin returns the ModelAdmin that model T is registered with on
// site, Django's AdminSite.get_model_admin. It returns a *NotRegistered error
// when site does not have T.
func GetModelAdmin[T any](site *AdminSite) (ModelAdmin, error) {
	e := entryOf[T](site)
	if e == nil {
		return ModelAdmin{}, &NotRegistered{Msg: fmt.Sprintf("The model %s is not registered.", reflect.TypeFor[T]().Name())}
	}
	return e.admin, nil
}

// entryOf returns the entry of model T on site, or nil when site does not
// have T.
func entryOf[T any](site *AdminSite) *entry {
	var zero T
	m, ok := site.db.Registry().ModelOf(zero)
	if !ok {
		return nil
	}
	return site.entryByModel(m)
}

// isAbstractModel reports whether t is the struct of an abstract base
// model: a struct that declares a Meta method that sets Abstract.
func isAbstractModel(t reflect.Type) bool {
	if t.Kind() != reflect.Struct || !reflectutil.Declares(t, "Meta") {
		return false
	}
	wm, ok := reflect.New(t).Interface().(interface{ Meta() orm.Meta })
	return ok && wm.Meta().Abstract
}
