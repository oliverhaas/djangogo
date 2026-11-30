// Package timezone ports django.utils.timezone: the default time zone of
// the settings, the current time zone of a request and the conversions
// between them.
//
// Django keeps the current time zone in a thread-local variable. Here a
// context.Context carries it: Activate returns a context whose current
// time zone is the given one, and the template engine reads the current
// time zone from the context of the request. A middleware of the project
// activates the time zone of a user:
//
//	func userTimeZone(next http.Handler) http.Handler {
//		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
//			if loc, err := time.LoadLocation(preferredZone(r)); err == nil {
//				r = r.WithContext(timezone.Activate(r.Context(), loc))
//			}
//			next.ServeHTTP(w, r)
//		})
//	}
package timezone

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

// Config holds the time zone settings.
type Config struct {
	// Location is the default time zone, the TIME_ZONE setting. Nil is UTC.
	Location *time.Location
	// UseTZ is the USE_TZ setting: Now returns UTC and templates show a
	// time in the current time zone. Without it Now returns the time in
	// Location and templates show a time in its own location.
	UseTZ bool
}

// current is the active configuration, replaced as a whole.
var current atomic.Pointer[Config]

// Configure replaces the configuration and returns a function that puts the
// previous one back. The application calls it with TimeZone and UseTZ of
// its settings. A test that changes the configuration defers the restore
// function and must not run in parallel with other tests.
func Configure(cfg Config) (restore func()) {
	next := cfg
	prev := current.Swap(&next)
	return func() { current.Store(prev) }
}

// CurrentConfig returns the configuration passed to Configure. Before the
// first call it is UTC with UseTZ, the defaults of the settings.
func CurrentConfig() Config {
	if cfg := current.Load(); cfg != nil {
		return *cfg
	}
	return Config{Location: time.UTC, UseTZ: true}
}

// Default returns the default time zone, Django's get_default_timezone.
func Default() *time.Location {
	if loc := CurrentConfig().Location; loc != nil {
		return loc
	}
	return time.UTC
}

// DefaultName returns the name of the default time zone, Django's
// get_default_timezone_name.
func DefaultName() string { return Name(Default()) }

// activeKey is the context key of the activated time zone.
type activeKey struct{}

// Activate returns a copy of ctx whose current time zone is loc, Django's
// activate and override. A nil loc gives the default time zone, as
// Django's override(None).
func Activate(ctx context.Context, loc *time.Location) context.Context {
	return context.WithValue(ctx, activeKey{}, loc)
}

// Deactivate returns a copy of ctx whose current time zone is the default
// one, Django's deactivate.
func Deactivate(ctx context.Context) context.Context { return Activate(ctx, nil) }

// Current returns the current time zone of ctx, Django's
// get_current_timezone: the time zone that Activate set, or the default
// one.
func Current(ctx context.Context) *time.Location {
	if loc, _ := ctx.Value(activeKey{}).(*time.Location); loc != nil {
		return loc
	}
	return Default()
}

// CurrentName returns the name of the current time zone of ctx, Django's
// get_current_timezone_name.
func CurrentName(ctx context.Context) string { return Name(Current(ctx)) }

// Name returns the name of loc, the name of a zone of the IANA database or
// the name given to time.FixedZone.
func Name(loc *time.Location) string { return loc.String() }

// Fixed returns a time zone with the fixed offset from UTC, Django's
// get_fixed_timezone. Its name is the offset, such as "+0530" or "-0300".
// The offset is cut to whole minutes.
func Fixed(offset time.Duration) *time.Location {
	minutes := int(offset / time.Minute)
	sign := "+"
	if minutes < 0 {
		sign = "-"
	}
	abs := max(minutes, -minutes)
	return time.FixedZone(fmt.Sprintf("%s%02d%02d", sign, abs/60, abs%60), minutes*60)
}

// Now returns the current time, Django's now: in UTC with UseTZ, and in the
// default time zone without it.
func Now() time.Time {
	if CurrentConfig().UseTZ {
		return time.Now().UTC()
	}
	return time.Now().In(Default())
}

// Localtime returns t in the current time zone of ctx, Django's localtime.
func Localtime(ctx context.Context, t time.Time) time.Time { return t.In(Current(ctx)) }

// MakeAware returns the time that the date and the clock time of t name in
// loc, Django's make_aware. The location of t is ignored. A clock time
// that a change to daylight saving time skips or repeats gets the offset
// before the change, as a Python datetime with fold 0 does: the first of
// two repeated times, and a skipped time read with the old offset. A
// skipped midnight so stays on its day, where time.Date moves it to the
// day before.
func MakeAware(t time.Time, loc *time.Location) time.Time {
	wall := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	// Changes of the offset are months apart, so the offset a day before is
	// the one before a change at wall.
	_, before := wall.Add(-24 * time.Hour).In(loc).Zone()
	first := wall.Add(-time.Duration(before) * time.Second).In(loc)
	if clockOf(first).Equal(clockOf(wall)) {
		return first
	}
	if aware := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(),
		wall.Second(), wall.Nanosecond(), loc); clockOf(aware).Equal(clockOf(wall)) {
		return aware
	}
	return first
}

// clockOf returns the date and the clock time of t in its own location.
func clockOf(t time.Time) time.Time {
	y, m, d := t.Date()
	h, mi, s := t.Clock()
	return time.Date(y, m, d, h, mi, s, t.Nanosecond(), time.UTC)
}
