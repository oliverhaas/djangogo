package orm

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/timezone"
)

// parseDateString, parseTimeString and parseDateTimeString are Django's
// parse_date, parse_time and parse_datetime. Where Django returns None they
// report a value that is not well formatted, and where Django raises
// ValueError they report a well formatted value that is not valid.

// Ported from Django: tests/utils_tests/test_dateparse.py::DateParseTests.test_parse_date
func TestParseDate(t *testing.T) {
	// Valid inputs.
	for source, want := range map[string]Date{
		"2012-04-23": NewDate(2012, time.April, 23),
		"2012-4-9":   NewDate(2012, time.April, 9),
		"20120423":   NewDate(2012, time.April, 23),
	} {
		if got, _, ok := parseDateString(source); !ok || got != want {
			t.Errorf("parse_date(%q) = (%v, %v), want %v", source, got, ok, want)
		}
	}
	// Invalid inputs.
	if _, wellFormatted, _ := parseDateString("2012423"); wellFormatted {
		t.Error(`parse_date("2012423") is well formatted, want None`)
	}
	if _, wellFormatted, ok := parseDateString("2012-04-56"); !wellFormatted || ok {
		t.Errorf(`parse_date("2012-04-56") = (wellFormatted=%v, ok=%v), want ValueError`, wellFormatted, ok)
	}
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DateParseTests.test_parse_time
func TestParseTime(t *testing.T) {
	// Valid inputs.
	for source, want := range map[string]Time{
		"09:15:00":     NewTime(9, 15, 0, 0),
		"091500":       NewTime(9, 15, 0, 0),
		"10:10":        NewTime(10, 10, 0, 0),
		"10:20:30.400": NewTime(10, 20, 30, 400_000_000),
		"10:20:30,400": NewTime(10, 20, 30, 400_000_000),
		"4:8:16":       NewTime(4, 8, 16, 0),
		// Time zone offset is ignored.
		"00:05:23+04:00": NewTime(0, 5, 23, 0),
	} {
		if got, _, ok := parseTimeString(source); !ok || got != want {
			t.Errorf("parse_time(%q) = (%v, %v), want %v", source, got, ok, want)
		}
	}
	// Invalid inputs.
	for _, source := range []string{"00:05:", "00:05:23,", "00:05:23+", "00:05:23+25:00", "4:18:101", "91500"} {
		if got, wellFormatted, _ := parseTimeString(source); wellFormatted {
			t.Errorf("parse_time(%q) = %v, want None", source, got)
		}
	}
	if _, wellFormatted, ok := parseTimeString("09:15:90"); !wellFormatted || ok {
		t.Errorf(`parse_time("09:15:90") = (wellFormatted=%v, ok=%v), want ValueError`, wellFormatted, ok)
	}
}

// Ported from Django: tests/utils_tests/test_dateparse.py::DateParseTests.test_parse_datetime
// Go: parseDateTimeString is the datetime_re half of parse_datetime; a date
// alone, which Python's datetime.fromisoformat reads, is the parseDateString
// fallback of DateTimeField.to_python. A value without an offset is naive,
// in UTC without USE_TZ.
func TestParseDateTime(t *testing.T) {
	defer timezone.Configure(timezone.Config{Location: time.UTC})()
	fixed := func(minutes int) *time.Location { return timezone.Fixed(time.Duration(minutes) * time.Minute) }
	validInputs := []struct {
		source string
		want   time.Time
	}{
		{"2012-04-23T09:15:00", time.Date(2012, 4, 23, 9, 15, 0, 0, time.UTC)},
		{"2012-4-9 4:8:16", time.Date(2012, 4, 9, 4, 8, 16, 0, time.UTC)},
		{"2012-04-23T09:15:00Z", time.Date(2012, 4, 23, 9, 15, 0, 0, fixed(0))},
		{"2012-4-9 4:8:16-0320", time.Date(2012, 4, 9, 4, 8, 16, 0, fixed(-200))},
		{"2012-04-23T10:20:30.400+02:30", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(150))},
		{"2012-04-23T10:20:30.400+02", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(120))},
		{"2012-04-23T10:20:30.400-02", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(-120))},
		{"2012-04-23T10:20:30,400-02", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(-120))},
		{"2012-04-23T10:20:30.400 +0230", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(150))},
		{"2012-04-23T10:20:30,400 +00", time.Date(2012, 4, 23, 10, 20, 30, 400_000_000, fixed(0))},
		{"2012-04-23T10:20:30   -02", time.Date(2012, 4, 23, 10, 20, 30, 0, fixed(-120))},
	}
	for _, c := range validInputs {
		got, _, ok := parseDateTimeString(c.source)
		_, gotOffset := got.Zone()
		_, wantOffset := c.want.Zone()
		if !ok || !got.Equal(c.want) || gotOffset != wantOffset {
			t.Errorf("parse_datetime(%q) = (%v, %v), want %v", c.source, got, ok, c.want)
		}
	}
	if d, _, ok := parseDateString("2012-04-23"); !ok || d != NewDate(2012, time.April, 23) {
		t.Errorf(`parse_datetime("2012-04-23") = (%v, %v), want 2012-04-23 00:00`, d, ok)
	}

	// Invalid inputs.
	if _, wellFormatted, _ := parseDateTimeString("20120423091500"); wellFormatted {
		t.Error(`parse_datetime("20120423091500") is well formatted, want None`)
	}
	if _, wellFormatted, _ := parseDateString("20120423091500"); wellFormatted {
		t.Error(`parse_date("20120423091500") is well formatted, want None`)
	}
	if _, wellFormatted, ok := parseDateTimeString("2012-04-56T09:15:90"); !wellFormatted || ok {
		t.Errorf(`parse_datetime("2012-04-56T09:15:90") = (wellFormatted=%v, ok=%v), want ValueError`, wellFormatted, ok)
	}
}
