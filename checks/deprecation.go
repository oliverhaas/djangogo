package checks

import (
	"reflect"

	"github.com/oliverhaas/djangogo/orm"
)

// FieldDetails are the text, the hint and the id of the message about a
// field of a deprecated or removed field type, Django's
// system_check_deprecated_details and system_check_removed_details. An empty
// Msg or ID takes the default, so the zero value is Django's empty dict.
type FieldDetails struct {
	// Msg is the text of the message.
	Msg string
	// Hint is the hint of the message. Empty means no hint.
	Hint string
	// ID is the id of the message.
	ID string
}

// DeprecatedField is implemented by a custom value type (orm.CustomValue)
// that is deprecated, Django's system_check_deprecated_details. The model
// checks report a warning about every field of the type, by default
// "<Type> has been deprecated." with the id fields.WXXX.
type DeprecatedField interface {
	SystemCheckDeprecatedDetails() FieldDetails
}

// RemovedField is implemented by a custom value type (orm.CustomValue) that
// only the old migrations still use, Django's system_check_removed_details.
// The model checks report an error about every field of the type, by
// default "<Type> has been removed except for support in historical
// migrations." with the id fields.EXXX. A type that implements RemovedField
// and DeprecatedField gets the error only.
type RemovedField interface {
	SystemCheckRemovedDetails() FieldDetails
}

// checkDeprecationDetails reports a field of a removed or a deprecated
// custom value type, Django's Field._check_deprecation_details. The default
// text names the Go type, where Django names the field class.
func checkDeprecationDetails(f *orm.Field, obj Option) []Message {
	ct := f.CustomType()
	if ct == nil {
		return nil
	}
	v := reflect.New(ct).Interface()
	if r, ok := v.(RemovedField); ok {
		d := r.SystemCheckRemovedDetails()
		msg := ct.Name() + " has been removed except for support in historical migrations."
		return []Message{Error(detailsOr(d.Msg, msg), Hint(d.Hint), obj, ID(detailsOr(d.ID, "fields.EXXX")))}
	}
	if dep, ok := v.(DeprecatedField); ok {
		d := dep.SystemCheckDeprecatedDetails()
		msg := ct.Name() + " has been deprecated."
		return []Message{Warning(detailsOr(d.Msg, msg), Hint(d.Hint), obj, ID(detailsOr(d.ID, "fields.WXXX")))}
	}
	return nil
}

// detailsOr returns s, or def when s is empty.
func detailsOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
