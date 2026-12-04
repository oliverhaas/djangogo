package templates

import (
	"strconv"
	"testing"
	"time"

	"github.com/flosch/pongo2/v6"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
)

// Django's dateformat.format is formatDate for a datetime, and
// formatDateOpts without the time for a date and without the date for a time.
// A Go time always has a zone: a time in Europe/Copenhagen stands for
// Django's naive datetime under TIME_ZONE="Europe/Copenhagen".

// copenhagen returns the zone Django's DateFormatTests use, and makes it the
// default zone until the test ends.
func copenhagen(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Copenhagen")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
	return loc
}

// formatDay is Django's format for a date object.
func formatDay(d orm.Date, format string) string {
	return formatDateOpts(d.Time(), format, true, false, false)
}

// formatClock is Django's time_format for a time object.
func formatClock(hour, minute int, format string) string {
	return formatDateOpts(timeOfDayAsTime(orm.Time{Hour: hour, Minute: minute}), format, false, true, false)
}

// checkFormat reports when got is not want.
func checkFormat(t *testing.T, format, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("format %q: got %q, want %q", format, got, want)
	}
}

// fromTimestamp is Python's datetime.fromtimestamp(int(s), loc).
func fromTimestamp(t *testing.T, s string, loc *time.Location) time.Time {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(n, 0).In(loc)
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_date
//
// Go: a date is midnight UTC.
func TestDateFormatDate(t *testing.T) {
	d := orm.NewDate(2009, 5, 16)
	got := fromTimestamp(t, formatDay(d, "U"), time.UTC)
	if day := orm.NewDate(got.Year(), got.Month(), got.Day()); day != d {
		t.Errorf("got %v, want %v", day, d)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_naive_datetime
func TestDateFormatNaiveDatetime(t *testing.T) {
	cph := copenhagen(t)
	dt := time.Date(2009, 5, 16, 5, 30, 30, 0, cph)
	if got := fromTimestamp(t, formatDate(dt, "U"), cph); !got.Equal(dt) {
		t.Errorf("got %v, want %v", got, dt)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_datetime_with_local_tzinfo
func TestDateFormatDatetimeWithLocalTzinfo(t *testing.T) {
	ltz := copenhagen(t)
	dt := time.Date(2009, 5, 16, 5, 30, 30, 0, ltz)
	got := fromTimestamp(t, formatDate(dt, "U"), ltz)
	if !got.Equal(dt) || got.Format(time.DateTime) != dt.Format(time.DateTime) {
		t.Errorf("got %v, want %v", got, dt)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_datetime_with_tzinfo
func TestDateFormatDatetimeWithTzinfo(t *testing.T) {
	ltz := copenhagen(t)
	tz := timezone.Fixed(-510 * time.Minute)
	dt := time.Date(2009, 5, 16, 5, 30, 30, 0, ltz)
	for _, loc := range []*time.Location{tz, ltz} {
		got := fromTimestamp(t, formatDate(dt, "U"), loc)
		if !got.Equal(dt) {
			t.Errorf("got %v, want %v", got, dt)
		}
		// The wall clock in loc.
		if got.Format(time.DateTime) != dt.In(loc).Format(time.DateTime) {
			t.Errorf("got %v, want %v", got, dt.In(loc))
		}
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_epoch
func TestDateFormatEpoch(t *testing.T) {
	udt := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	checkFormat(t, "U", formatDate(udt, "U"), "0")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_empty_format
func TestDateFormatEmptyFormat(t *testing.T) {
	myBirthday := time.Date(1979, 7, 8, 22, 0, 0, 0, time.UTC)
	checkFormat(t, "", formatDate(myBirthday, ""), "")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_am_pm
func TestDateFormatAmPm(t *testing.T) {
	checkFormat(t, "a", formatClock(7, 0, "a"), "a.m.")
	checkFormat(t, "a", formatClock(19, 0, "a"), "p.m.")
	checkFormat(t, "A", formatClock(7, 0, "A"), "AM")
	checkFormat(t, "A", formatClock(19, 0, "A"), "PM")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_microsecond
func TestDateFormatMicrosecond(t *testing.T) {
	// Regression test for #18951
	dt := time.Date(2009, 5, 16, 0, 0, 0, 123*1000, time.UTC)
	checkFormat(t, "u", formatDate(dt, "u"), "000123")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_date_formats
func TestDateFormatDateFormats(t *testing.T) {
	// Specifiers 'I', 'r', and 'U' are covered in test_timezones().
	myBirthday := time.Date(1979, 7, 8, 22, 0, 0, 0, time.UTC)
	for _, c := range []struct{ specifier, expected string }{
		{"b", "jul"},
		{"d", "08"},
		{"D", "Sun"},
		{"E", "July"},
		{"F", "July"},
		{"j", "8"},
		{"l", "Sunday"},
		{"L", "False"},
		{"m", "07"},
		{"M", "Jul"},
		{"n", "7"},
		{"N", "July"},
		{"o", "1979"},
		{"S", "th"},
		{"t", "31"},
		{"w", "0"},
		{"W", "27"},
		{"y", "79"},
		{"Y", "1979"},
		{"z", "189"},
	} {
		checkFormat(t, c.specifier, formatDate(myBirthday, c.specifier), c.expected)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_date_formats_c_format
//
// Go: the time is aware, so "c" ends in its offset as for an aware datetime
// in Django.
func TestDateFormatDateFormatsCFormat(t *testing.T) {
	timestamp := time.Date(2008, 5, 19, 11, 45, 23, 123456*1000, time.UTC)
	checkFormat(t, "c", formatDate(timestamp, "c"), "2008-05-19T11:45:23.123456+00:00")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_time_formats
func TestDateFormatTimeFormats(t *testing.T) {
	// Specifiers 'I', 'r', and 'U' are covered in test_timezones().
	myBirthday := time.Date(1979, 7, 8, 22, 0, 0, 0, time.UTC)
	for _, c := range []struct{ specifier, expected string }{
		{"a", "p.m."},
		{"A", "PM"},
		{"f", "10"},
		{"g", "10"},
		{"G", "22"},
		{"h", "10"},
		{"H", "22"},
		{"i", "00"},
		{"P", "10 p.m."},
		{"s", "00"},
		{"u", "000000"},
	} {
		checkFormat(t, c.specifier, formatDate(myBirthday, c.specifier), c.expected)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_dateformat
func TestDateFormatDateformat(t *testing.T) {
	myBirthday := time.Date(1979, 7, 8, 22, 0, 0, 0, time.UTC)
	checkFormat(t, `Y z \C\E\T`, formatDate(myBirthday, `Y z \C\E\T`), "1979 189 CET")
	checkFormat(t, `jS \o\f F`, formatDate(myBirthday, `jS \o\f F`), "8th of July")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_futuredates
func TestDateFormatFuturedates(t *testing.T) {
	theFuture := time.Date(2100, 10, 25, 0, 0, 0, 0, time.UTC)
	checkFormat(t, "Y", formatDate(theFuture, "Y"), "2100")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_day_of_year_leap
func TestDateFormatDayOfYearLeap(t *testing.T) {
	checkFormat(t, "z", formatDate(time.Date(2000, 12, 31, 0, 0, 0, 0, time.UTC), "z"), "366")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_timezones
//
// Go: "e" of the naive my_birthday is left out: Django gives "" for a naive
// datetime, and a Go time always has its zone name.
func TestDateFormatTimezones(t *testing.T) {
	cph := copenhagen(t)
	myBirthday := time.Date(1979, 7, 8, 22, 0, 0, 0, cph)
	summertime := time.Date(2005, 10, 30, 1, 0, 0, 0, cph)
	wintertime := time.Date(2005, 10, 30, 4, 0, 0, 0, cph)

	// 3h30m to the west of UTC
	tz := timezone.Fixed(-210 * time.Minute)
	awareDT := time.Date(2009, 5, 16, 5, 30, 30, 0, tz)

	for _, c := range []struct{ specifier, expected string }{
		{"O", "+0100"},
		{"r", "Sun, 08 Jul 1979 22:00:00 +0100"},
		{"T", "CET"},
		{"U", "300315600"},
		{"Z", "3600"},
	} {
		checkFormat(t, c.specifier, formatDate(myBirthday, c.specifier), c.expected)
	}

	checkFormat(t, "e", formatDate(awareDT, "e"), "-0330")
	checkFormat(t, "r", formatDate(awareDT, "r"), "Sat, 16 May 2009 05:30:30 -0330")

	checkFormat(t, "I", formatDate(summertime, "I"), "1")
	checkFormat(t, "O", formatDate(summertime, "O"), "+0200")

	checkFormat(t, "I", formatDate(wintertime, "I"), "0")
	checkFormat(t, "O", formatDate(wintertime, "O"), "+0100")

	for _, specifier := range []string{"e", "O", "T", "Z"} {
		checkFormat(t, specifier, formatClock(12, 0, specifier), "")
	}

	// Ticket #16924 -- We don't need timezone support to test this
	checkFormat(t, "O", formatDate(awareDT, "O"), "-0330")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_e_format_with_named_time_zone
func TestDateFormatEFormatWithNamedTimeZone(t *testing.T) {
	dt := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	checkFormat(t, "e", formatDate(dt, "e"), "UTC")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_P_format
func TestDateFormatPFormat(t *testing.T) {
	for _, c := range []struct {
		expected     string
		hour, minute int
	}{
		{"midnight", 0, 0},
		{"noon", 12, 0},
		{"4 a.m.", 4, 0},
		{"8:30 a.m.", 8, 30},
		{"4 p.m.", 16, 0},
		{"8:30 p.m.", 20, 30},
	} {
		checkFormat(t, "P", formatClock(c.hour, c.minute, "P"), c.expected)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_r_format_with_date
func TestDateFormatRFormatWithDate(t *testing.T) {
	copenhagen(t)
	// Assume midnight in default timezone if datetime.date provided.
	checkFormat(t, "r", formatDay(orm.NewDate(2022, 7, 1), "r"), "Fri, 01 Jul 2022 00:00:00 +0200")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_S_format
func TestDateFormatSFormat(t *testing.T) {
	expected := func(day int) string {
		switch day {
		case 1, 21, 31:
			return "st"
		case 2, 22:
			return "nd"
		case 3, 23:
			return "rd"
		}
		return "th"
	}
	for day := 1; day <= 31; day++ {
		checkFormat(t, "S", formatDay(orm.NewDate(1970, 1, day), "S"), expected(day))
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_y_format_year_before_1000
func TestDateFormatYFormatYearBefore1000(t *testing.T) {
	for _, c := range []struct {
		year         int
		expectedDate string
	}{
		{476, "76"},
		{42, "42"},
		{4, "04"},
	} {
		checkFormat(t, "y", formatDate(time.Date(c.year, 9, 8, 5, 0, 0, 0, time.UTC), "y"), c.expectedDate)
	}
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_Y_format_year_before_1000
func TestDateFormatUpperYFormatYearBefore1000(t *testing.T) {
	checkFormat(t, "Y", formatDate(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), "Y"), "0001")
	checkFormat(t, "Y", formatDate(time.Date(999, 1, 1, 0, 0, 0, 0, time.UTC), "Y"), "0999")
}

// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_twelve_hour_format
func TestDateFormatTwelveHourFormat(t *testing.T) {
	for _, c := range []struct {
		hour                 int
		gExpected, hExpected string
	}{
		{0, "12", "12"},
		{1, "1", "01"},
		{11, "11", "11"},
		{12, "12", "12"},
		{13, "1", "01"},
		{23, "11", "11"},
	} {
		dt := time.Date(2000, 1, 1, c.hour, 0, 0, 0, time.UTC)
		checkFormat(t, "g", formatDate(dt, "g"), c.gExpected)
		checkFormat(t, "h", formatDate(dt, "h"), c.hExpected)
	}
}

// No Go counterpart: tests/utils_tests/test_dateformat.py::DateFormatTests.test_naive_ambiguous_datetime: a Go time always has an offset; there is no ambiguous naive datetime
// No Go counterpart: tests/utils_tests/test_dateformat.py::DateFormatTests.test_e_format_with_time_zone_with_unimplemented_tzname: a Python tzinfo without tzname; a Go location always has a zone name
// No Go counterpart: tests/utils_tests/test_dateformat.py::DateFormatTests.test_r_format_with_non_en_locale: translations are out of scope; "r" is always English
// Ported from Django: tests/utils_tests/test_dateformat.py::DateFormatTests.test_invalid_time_format_specifiers
//
// Go: the error comes from the date filter, where a date is formatted.
func TestDateFormatInvalidTimeFormatSpecifiers(t *testing.T) {
	myBirthday := pongo2.AsValue(orm.NewDate(1984, 8, 7))
	for _, specifier := range []string{"a", "A", "f", "g", "G", "h", "H", "i", "P", "s", "u"} {
		want := "The format for date objects may not contain time-related format specifiers (found '" + specifier + "')."
		_, err := filterDate(myBirthday, pongo2.AsValue(specifier))
		if err == nil || err.OrigError == nil || err.OrigError.Error() != want {
			t.Errorf("%s: error = %v, want %q", specifier, err, want)
		}
	}
}
