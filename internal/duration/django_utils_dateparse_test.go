package duration_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/internal/duration"
)

// durationCase is one source string of Django's DurationParseTests and the
// duration it parses to; ok is false where parse_duration returns None.
type durationCase struct {
	source string
	want   time.Duration
	ok     bool
}

// checkParseDurations checks duration.Parse for each case.
func checkParseDurations(t *testing.T, cases []durationCase) {
	t.Helper()
	for _, c := range cases {
		got, ok, overflow := duration.Parse(c.source)
		if overflow || ok != c.ok || got != c.want {
			t.Errorf("Parse(%q) = (%v, ok=%v, overflow=%v), want (%v, ok=%v)", c.source, got, ok, overflow, c.want, c.ok)
		}
	}
}

// valid is a case that parses to d.
func valid(source string, d time.Duration) durationCase { return durationCase{source, d, true} }

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_parse_python_format
// Go: the sources are the str() of Django's timedeltas.
func TestParseDurationPythonFormat(t *testing.T) {
	const day = 24 * time.Hour
	checkParseDurations(t, []durationCase{
		// Fractions of seconds.
		valid("4 days, 0:15:30.100000", 4*day+15*time.Minute+30*time.Second+100*time.Millisecond),
		// Hours, minutes, seconds.
		valid("10:15:30", 10*time.Hour+15*time.Minute+30*time.Second),
		// Multiple days.
		valid("4 days, 0:15:30", 4*day+15*time.Minute+30*time.Second),
		// A single day.
		valid("1 day, 0:00:00", day),
		// Negative durations.
		valid("-4 days, 0:15:30", -4*day+15*time.Minute+30*time.Second),
		// Minutes and seconds.
		valid("0:15:30", 15*time.Minute+30*time.Second),
		// Seconds.
		valid("0:00:30", 30*time.Second),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_parse_postgresql_format
func TestParseDurationPostgreSQLFormat(t *testing.T) {
	const day = 24 * time.Hour
	checkParseDurations(t, []durationCase{
		valid("1 day", day),
		valid("-1 day", -day),
		valid("1 day 0:00:01", day+time.Second),
		valid("1 day -0:00:01", day-time.Second),
		valid("-1 day -0:00:01", -day-time.Second),
		valid("-1 day +0:00:01", -day+time.Second),
		valid("4 days 0:15:30.1", 4*day+15*time.Minute+30*time.Second+100*time.Millisecond),
		valid("4 days 0:15:30.0001", 4*day+15*time.Minute+30*time.Second+100*time.Microsecond),
		valid("-4 days -15:00:30", -4*day-15*time.Hour-30*time.Second),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_seconds
func TestParseDurationSeconds(t *testing.T) {
	checkParseDurations(t, []durationCase{valid("30", 30*time.Second)})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_minutes_seconds
func TestParseDurationMinutesSeconds(t *testing.T) {
	checkParseDurations(t, []durationCase{
		valid("15:30", 15*time.Minute+30*time.Second),
		valid("5:30", 5*time.Minute+30*time.Second),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_hours_minutes_seconds
func TestParseDurationHoursMinutesSeconds(t *testing.T) {
	checkParseDurations(t, []durationCase{
		valid("10:15:30", 10*time.Hour+15*time.Minute+30*time.Second),
		valid("1:15:30", time.Hour+15*time.Minute+30*time.Second),
		valid("100:200:300", 100*time.Hour+200*time.Minute+300*time.Second),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_days
func TestParseDurationDays(t *testing.T) {
	const day = 24 * time.Hour
	checkParseDurations(t, []durationCase{
		valid("4 15:30", 4*day+15*time.Minute+30*time.Second),
		valid("4 10:15:30", 4*day+10*time.Hour+15*time.Minute+30*time.Second),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_fractions_of_seconds
func TestParseDurationFractionsOfSeconds(t *testing.T) {
	base := 15*time.Minute + 30*time.Second
	checkParseDurations(t, []durationCase{
		valid("15:30.1", base+100*time.Millisecond),
		valid("15:30.01", base+10*time.Millisecond),
		valid("15:30.001", base+time.Millisecond),
		valid("15:30.0001", base+100*time.Microsecond),
		valid("15:30.00001", base+10*time.Microsecond),
		valid("15:30.000001", base+time.Microsecond),
		valid("15:30,000001", base+time.Microsecond),
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_negative
func TestParseDurationNegative(t *testing.T) {
	const day = 24 * time.Hour
	checkParseDurations(t, []durationCase{
		valid("-4 15:30", -4*day+15*time.Minute+30*time.Second),
		valid("-172800", -2*day),
		valid("-15:30", -15*time.Minute-30*time.Second),
		valid("-1:15:30", -time.Hour-15*time.Minute-30*time.Second),
		valid("-30.1", -30*time.Second-100*time.Millisecond),
		valid("-30,1", -30*time.Second-100*time.Millisecond),
		valid("-00:01:01", -time.Minute-time.Second),
		valid("-01:01", -61*time.Second),
		{source: "-01:-01"},
	})
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DurationParseTests.test_iso_8601
func TestParseDurationISO8601(t *testing.T) {
	const day = 24 * time.Hour
	checkParseDurations(t, []durationCase{
		{source: "P4Y"},
		{source: "P4M"},
		{source: "P4W"},
		valid("P4D", 4*day),
		valid("-P1D", -day),
		valid("P0.5D", 12*time.Hour),
		valid("P0,5D", 12*time.Hour),
		valid("-P0.5D", -12*time.Hour),
		valid("-P0,5D", -12*time.Hour),
		valid("PT5H", 5*time.Hour),
		valid("-PT5H", -5*time.Hour),
		valid("PT5M", 5*time.Minute),
		valid("-PT5M", -5*time.Minute),
		valid("PT5S", 5*time.Second),
		valid("-PT5S", -5*time.Second),
		valid("PT0.000005S", 5*time.Microsecond),
		valid("PT0,000005S", 5*time.Microsecond),
		valid("-PT0.000005S", -5*time.Microsecond),
		valid("-PT0,000005S", -5*time.Microsecond),
		valid("-P4DT1H", -4*day-time.Hour),
		// Invalid separators for decimal fractions.
		{source: "P3(3D"},
		{source: "PT3)3H"},
		{source: "PT3|3M"},
		{source: "PT3/3S"},
	})
}

// TestParseDurationEmpty checks that the empty string is no duration.
// No Django test exists: Django's postgres_interval_re matches "" and
// parse_duration returns a zero timedelta; Go keeps "" invalid.
func TestParseDurationEmpty(t *testing.T) {
	checkParseDurations(t, []durationCase{{source: ""}})
}
