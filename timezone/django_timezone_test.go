package timezone_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/timezone"
)

// The time zones of Django's tests/utils_tests/test_timezone.py.
var (
	eat = timezone.Fixed(180 * time.Minute) // Africa/Nairobi
	ict = timezone.Fixed(420 * time.Minute) // Asia/Bangkok
)

// load returns the zone name of the IANA database.
func load(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// chicago configures America/Chicago as the default time zone, the
// TIME_ZONE of Django's test settings.
func chicago(t *testing.T) *time.Location {
	t.Helper()
	loc := load(t, "America/Chicago")
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
	return loc
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_now
func TestNow(t *testing.T) {
	loc := load(t, "America/Chicago")
	restore := timezone.Configure(timezone.Config{Location: loc, UseTZ: true})
	if got := timezone.Now().Location(); got != time.UTC {
		t.Errorf("USE_TZ=True: got %v, want UTC", got)
	}
	restore()
	restore = timezone.Configure(timezone.Config{Location: loc, UseTZ: false})
	defer restore()
	if got := timezone.Now().Location(); got != loc {
		t.Errorf("USE_TZ=False: got %v, want %v", got, loc)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_localdate
//
// Localtime(ctx, t).Date() gives the date of Django's localdate. A
// time.Time is never naive, so the first assertions have no counterpart.
func TestLocaldate(t *testing.T) {
	aware := time.Date(2015, 1, 1, 0, 0, 1, 0, ict)
	ctx := timezone.Activate(context.Background(), eat)
	if y, m, d := timezone.Localtime(ctx, aware).Date(); y != 2014 || m != time.December || d != 31 {
		t.Errorf("got %d-%d-%d, want 2014-12-31", y, m, d)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_override
// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_override_decorator
func TestOverride(t *testing.T) {
	def := chicago(t)
	ctx := timezone.Activate(context.Background(), ict)
	if got := timezone.Current(timezone.Activate(ctx, eat)); got != eat {
		t.Errorf("override(EAT): got %v", got)
	}
	if got := timezone.Current(ctx); got != ict {
		t.Errorf("after override(EAT): got %v", got)
	}
	if got := timezone.Current(timezone.Activate(ctx, nil)); got != def {
		t.Errorf("override(None): got %v", got)
	}
	ctx = timezone.Deactivate(ctx)
	if got := timezone.Current(timezone.Activate(ctx, eat)); got != eat {
		t.Errorf("deactivated, override(EAT): got %v", got)
	}
	if got := timezone.Current(ctx); got != def {
		t.Errorf("deactivated: got %v", got)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_override_string_tz
func TestOverrideStringTZ(t *testing.T) {
	ctx := timezone.Activate(context.Background(), load(t, "Asia/Bangkok"))
	if got := timezone.CurrentName(ctx); got != "Asia/Bangkok" {
		t.Errorf("got %q", got)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_override_fixed_offset
func TestOverrideFixedOffset(t *testing.T) {
	ctx := timezone.Activate(context.Background(), time.FixedZone("tzname", 0))
	if got := timezone.CurrentName(ctx); got != "tzname" {
		t.Errorf("got %q", got)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_aware
//
// A time.Time is never naive, so MakeAware has no error for an aware time.
func TestMakeAware(t *testing.T) {
	got := timezone.MakeAware(time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC), eat)
	if want := time.Date(2011, 9, 1, 13, 20, 30, 0, eat); !got.Equal(want) || got.Location() != eat {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_aware2
func TestMakeAware2(t *testing.T) {
	got := timezone.MakeAware(time.Date(2011, 9, 1, 12, 20, 30, 0, time.UTC), load(t, "Europe/Paris"))
	if want := time.Date(2011, 9, 1, 12, 20, 30, 0, time.FixedZone("CEST", 2*3600)); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_aware_zoneinfo_ambiguous
//
// A time.Time has no fold, so MakeAware gives the time of fold 0, the first
// of the two.
func TestMakeAwareZoneinfoAmbiguous(t *testing.T) {
	// 2:30 happens twice, once before DST ends and once after.
	got := timezone.MakeAware(time.Date(2015, 10, 25, 2, 30, 0, 0, time.UTC), load(t, "Europe/Paris"))
	if want := time.Date(2015, 10, 25, 0, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, offset := got.Zone(); offset != 2*3600 {
		t.Errorf("offset = %d, want %d", offset, 2*3600)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_aware_zoneinfo_non_existent
//
// A time.Time has no fold, so MakeAware gives the time of fold 0, read with
// the offset before the change. Its clock time in the zone is the clock
// time that exists, an hour later.
func TestMakeAwareZoneinfoNonExistent(t *testing.T) {
	// 2:30 never happened due to DST.
	got := timezone.MakeAware(time.Date(2015, 3, 29, 2, 30, 0, 0, time.UTC), load(t, "Europe/Paris"))
	if want := time.Date(2015, 3, 29, 1, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_get_timezone_name
//
// Name gives the name of the location. The fixed offsets without a name
// of Python's datetime.timezone have no counterpart; the database name of
// a fixed offset is the business of the ORM.
func TestGetTimezoneName(t *testing.T) {
	tests := []struct {
		loc  *time.Location
		want string
	}{
		{time.FixedZone("Etc/GMT-10", 10*3600), "Etc/GMT-10"},
		{load(t, "Europe/Madrid"), "Europe/Madrid"},
		{timezone.Fixed(10 * time.Hour), "+1000"},
	}
	for _, tt := range tests {
		if got := timezone.Name(tt.loc); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_get_default_timezone
func TestGetDefaultTimezone(t *testing.T) {
	chicago(t)
	if got := timezone.DefaultName(); got != "America/Chicago" {
		t.Errorf("got %q", got)
	}
}

// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_fixedoffset_timedelta
// Ported from Django: tests/utils_tests/test_timezone.py::TimezoneTests.test_fixedoffset_negative_timedelta
func TestFixedOffset(t *testing.T) {
	for _, delta := range []time.Duration{time.Hour, -2 * time.Hour} {
		if _, offset := time.Date(2020, 1, 1, 0, 0, 0, 0, timezone.Fixed(delta)).Zone(); offset != int(delta/time.Second) {
			t.Errorf("%v: got offset %d", delta, offset)
		}
	}
}

// No Django test exists: get_fixed_timezone names the zone by its offset.
func TestFixedName(t *testing.T) {
	tests := []struct {
		offset time.Duration
		want   string
	}{
		{0, "+0000"},
		{330 * time.Minute, "+0530"},
		{-300 * time.Minute, "-0500"},
	}
	for _, tt := range tests {
		if got := timezone.Name(timezone.Fixed(tt.offset)); got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.offset, got, tt.want)
		}
	}
}

// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_default_timezone_is_zoneinfo: checks the Python type of the time zone.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_activate_invalid_timezone: Activate takes a *time.Location, and nil is the default time zone.
//
// A time.Time always has a location, so there are no naive times: is_aware,
// is_naive and make_naive have no Go function. t.In(loc) gives the clock
// time in loc that make_naive returns, and MakeAware takes the location that
// Django's make_aware reads from the current time zone.
//
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_is_aware: no naive time.Time.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_is_naive: no naive time.Time.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_naive: no naive time.Time.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_naive_no_tz: no naive time.Time.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_aware_no_tz: MakeAware has no default location.
// No Go counterpart: tests/utils_tests/test_timezone.py::TimezoneTests.test_make_naive_zoneinfo: no naive time.Time, and no fold.
