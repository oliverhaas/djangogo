package conf

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"

	"github.com/oliverhaas/djangogo/dispatch"
)

// SettingChange is the argument of SettingChanged: one setting that an
// override changed, as it starts or as it ends.
type SettingChange struct {
	// Setting is the Django name of the setting, the key of Values, such as
	// "SESSION_COOKIE_NAME".
	Setting string
	// Value is the value the setting has from now on: the overriding value
	// when the override starts, the restored one when it ends.
	Value any
	// Enter is true as the override starts and false as it ends.
	Enter bool
}

// SettingChanged is sent by Override for every setting it changes (Django's
// django.test.signals.setting_changed). Code that keeps a value derived from
// a setting connects to it, so a test that overrides the setting sees the
// value change.
var SettingChanged dispatch.Signal[SettingChange]

// Override makes a changed copy of the active settings the active ones, for
// a test (Django's override_settings). change edits the copy; it shares no
// slice or map with the active settings, so it can append to a list setting
// in place. Override then sends SettingChanged with Enter true for every
// setting of Values that differs, in the order of the names. A setting that
// holds functions, such as AbsoluteURLOverrides, counts as changed while it
// holds one, since Go functions do not compare.
//
// restore makes the former settings active again, nothing configured when
// nothing was, and sends SettingChanged with Enter false for the same
// settings, to every receiver also after an error. It returns the errors of
// the receivers joined. It works once; later calls return the same result.
//
// When a receiver fails as the override starts, the receivers after it get
// nothing; Override restores at once, as restore does, and returns the error
// of that receiver and a nil restore. The settings are not overridden then.
//
// The active settings are global, so a test that overrides them must not run
// in parallel with a test that reads them.
func Override(ctx context.Context, change func(*Settings)) (restore func() error, err error) {
	previous := active.Load()
	base := previous
	if base == nil {
		defaults := Defaults()
		defaults.applyDefaults()
		base = &defaults
	}
	next := deepCopy(reflect.ValueOf(base).Elem()).Addr().Interface().(*Settings)
	change(next)
	next = Configure(*next)

	before, after := base.Values(), next.Values()
	var changed []string
	for name, value := range after {
		if !reflect.DeepEqual(before[name], value) {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)

	var (
		once       sync.Once
		restoreErr error
	)
	restore = func() error {
		once.Do(func() {
			active.Store(previous)
			errs := make([]error, 0, len(changed))
			for _, name := range changed {
				errs = append(errs, SettingChanged.SendRobust(ctx, SettingChange{Setting: name, Value: before[name]}))
			}
			restoreErr = errors.Join(errs...)
		})
		return restoreErr
	}
	for _, name := range changed {
		if sendErr := SettingChanged.Send(ctx, SettingChange{Setting: name, Value: after[name], Enter: true}); sendErr != nil {
			// Django raises the error of the start and drops those of the end.
			_ = restore()
			return nil, sendErr
		}
	}
	return restore, nil
}
