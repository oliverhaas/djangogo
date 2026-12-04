package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/db_typecasts/tests.py::DBTypeCasts.test_typeCasts
//
// Go: typecast_date and typecast_time are ParseDate and ParseTime. The empty
// string is an error, not None, and Go has no None input. Time keeps
// nanoseconds, so "12:45:30.123456789" is not cut to microseconds. The
// typecast_timestamp cases have no counterpart: the drivers return
// time.Time, and the text form SQLite stores is parsed inside the ORM.
func TestDBTypeCasts(t *testing.T) {
	dates := []struct {
		in   string
		want orm.Date
	}{
		{"2005-08-11", orm.NewDate(2005, 8, 11)},
		{"1990-01-01", orm.NewDate(1990, 1, 1)},
	}
	for _, c := range dates {
		got, err := orm.ParseDate(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseDate(%q) = %v, %v, want %v", c.in, got, err, c.want)
		}
	}
	if _, err := orm.ParseDate(""); err == nil {
		t.Error(`ParseDate("") = nil error, want one`)
	}

	times := []struct {
		in   string
		want orm.Time
	}{
		{"0:00:00", orm.NewTime(0, 0, 0, 0)},
		{"0:30:00", orm.NewTime(0, 30, 0, 0)},
		{"8:50:00", orm.NewTime(8, 50, 0, 0)},
		{"08:50:00", orm.NewTime(8, 50, 0, 0)},
		{"12:00:00", orm.NewTime(12, 0, 0, 0)},
		{"12:30:00", orm.NewTime(12, 30, 0, 0)},
		{"13:00:00", orm.NewTime(13, 0, 0, 0)},
		{"23:59:00", orm.NewTime(23, 59, 0, 0)},
		{"00:00:12", orm.NewTime(0, 0, 12, 0)},
		{"00:00:12.5", orm.NewTime(0, 0, 12, 500000000)},
		{"7:22:13.312", orm.NewTime(7, 22, 13, 312000000)},
		{"12:45:30.126631", orm.NewTime(12, 45, 30, 126631000)},
		{"12:45:30.126630", orm.NewTime(12, 45, 30, 126630000)},
		{"12:45:30.123456789", orm.NewTime(12, 45, 30, 123456789)},
	}
	for _, c := range times {
		got, err := orm.ParseTime(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseTime(%q) = %v, %v, want %v", c.in, got, err, c.want)
		}
	}
	if _, err := orm.ParseTime(""); err == nil {
		t.Error(`ParseTime("") = nil error, want one`)
	}
}
