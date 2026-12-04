package duration_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/internal/duration"
)

// The durations of Django's utils_tests/test_duration.py.
const (
	simple       = time.Hour + 3*time.Minute + 5*time.Second
	days         = 24*time.Hour + simple
	microseconds = simple + 12345*time.Microsecond
	// negative is Python's timedelta(days=-1, hours=1, minutes=3, seconds=5).
	negative = -24*time.Hour + simple
)

// Ported from Django: tests/utils_tests/test_duration.py::TestDurationString.test_simple
// Ported from Django: tests/utils_tests/test_duration.py::TestDurationString.test_days
// Ported from Django: tests/utils_tests/test_duration.py::TestDurationString.test_microseconds
// Ported from Django: tests/utils_tests/test_duration.py::TestDurationString.test_negative
func TestDurationString(t *testing.T) {
	cases := []struct {
		name string
		d    time.Duration
		want string
	}{
		{"test_simple", simple, "01:03:05"},
		{"test_days", days, "1 01:03:05"},
		{"test_microseconds", microseconds, "01:03:05.012345"},
		{"test_negative", negative, "-1 01:03:05"},
	}
	for _, tc := range cases {
		if got := duration.String(tc.d); got != tc.want {
			t.Errorf("%s: String(%v) = %q, want %q", tc.name, tc.d, got, tc.want)
		}
	}
}

// TestDurationStringNegativeRoundtrip formats negative durations of more and
// less than a day and parses them back. No Django test exists: Django's
// duration_string gets the day count from timedelta, which floors it.
func TestDurationStringNegativeRoundtrip(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{-days, "-2 22:56:55"},
		{-time.Second, "-1 23:59:59"},
		{-time.Microsecond, "-1 23:59:59.999999"},
		{-24 * time.Hour, "-1 00:00:00"},
	}
	for _, tc := range cases {
		s := duration.String(tc.d)
		if s != tc.want {
			t.Errorf("String(%v) = %q, want %q", tc.d, s, tc.want)
		}
		if got, ok, overflow := duration.Parse(s); !ok || overflow || got != tc.d {
			t.Errorf("Parse(%q) = (%v, %v, %v), want (%v, true, false)", s, got, ok, overflow, tc.d)
		}
	}
}

// Ported from Django: tests/utils_tests/test_duration.py::TestParseDurationRoundtrip.test_simple
// Ported from Django: tests/utils_tests/test_duration.py::TestParseDurationRoundtrip.test_days
// Ported from Django: tests/utils_tests/test_duration.py::TestParseDurationRoundtrip.test_microseconds
// Ported from Django: tests/utils_tests/test_duration.py::TestParseDurationRoundtrip.test_negative
func TestParseDurationRoundtrip(t *testing.T) {
	for _, d := range []time.Duration{simple, days, microseconds, negative} {
		got, ok, overflow := duration.Parse(duration.String(d))
		if !ok || overflow || got != d {
			t.Errorf("Parse(String(%v)) = (%v, %v, %v), want (%v, true, false)", d, got, ok, overflow, d)
		}
	}
}

// TestParseDurationInvalid checks the results of Parse for an unknown
// spelling and for a value out of range. No Django test exists: Django's
// parse_duration returns None, and timedelta raises OverflowError.
func TestParseDurationInvalid(t *testing.T) {
	if _, ok, _ := duration.Parse("not_a_duration"); ok {
		t.Error("Parse(not_a_duration) ok = true, want false")
	}
	if _, ok, overflow := duration.Parse("1000000000 00:00:00"); !ok || !overflow {
		t.Errorf("Parse(overflow) = (ok=%v, overflow=%v), want (true, true)", ok, overflow)
	}
}

// Ported from Django: tests/utils_tests/test_duration.py::TestISODurationString.test_simple
// Ported from Django: tests/utils_tests/test_duration.py::TestISODurationString.test_days
// Ported from Django: tests/utils_tests/test_duration.py::TestISODurationString.test_microseconds
// Ported from Django: tests/utils_tests/test_duration.py::TestISODurationString.test_negative
func TestISODurationString(t *testing.T) {
	cases := []struct {
		name string
		d    time.Duration
		want string
	}{
		{"test_simple", simple, "P0DT01H03M05S"},
		{"test_days", days, "P1DT01H03M05S"},
		{"test_microseconds", microseconds, "P0DT01H03M05.012345S"},
		{"test_negative", -days, "-P1DT01H03M05S"},
	}
	for _, tc := range cases {
		if got := duration.ISOString(tc.d); got != tc.want {
			t.Errorf("%s: ISOString(%v) = %q, want %q", tc.name, tc.d, got, tc.want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_duration.py::TestParseISODurationRoundtrip.test_simple
// Ported from Django: tests/utils_tests/test_duration.py::TestParseISODurationRoundtrip.test_days
// Ported from Django: tests/utils_tests/test_duration.py::TestParseISODurationRoundtrip.test_microseconds
// Ported from Django: tests/utils_tests/test_duration.py::TestParseISODurationRoundtrip.test_negative
func TestParseISODurationRoundtrip(t *testing.T) {
	for _, d := range []time.Duration{simple, days, microseconds, negative} {
		got, ok, overflow := duration.Parse(duration.ISOString(d))
		if !ok || overflow || got != d {
			t.Errorf("Parse(ISOString(%v)) = (%v, %v, %v), want (%v, true, false)", d, got, ok, overflow, d)
		}
	}
}
