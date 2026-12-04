package templates

import (
	"strings"
	"testing"
	"time"

	"github.com/flosch/pongo2/v6"

	"github.com/oliverhaas/djangogo/orm"
)

// Django's timesince and timeuntil are the helper timeSince and the filters
// timesince and timeuntil. A Go time always has a location; UTC stands for
// Django's naive datetimes.

// Durations of Django's TimesinceTests.setUp.
const (
	oneMicrosecond = time.Microsecond
	oneSecond      = time.Second
	oneMinute      = time.Minute
	oneHour        = time.Hour
	oneDay         = 24 * time.Hour
	oneWeek        = 7 * oneDay
	oneMonth       = 31 * oneDay
	oneYear        = 366 * oneDay
)

// sinceT is Django's self.t.
var sinceT = time.Date(2007, 8, 14, 13, 46, 0, 0, time.UTC)

// nb writes the no-break space Django puts between a number and its unit
// for each "_" of s.
func nb(s string) string { return strings.ReplaceAll(s, "_", nbsp) }

// checkSince reports when got is not the text want, written with nb.
func checkSince(t *testing.T, got, want string) {
	t.Helper()
	if got != nb(want) {
		t.Errorf("got %q, want %q", got, nb(want))
	}
}

// timesince is Django's timesince(d, now) with its default depth.
func timesince(d, now time.Time) string { return timeSince(d, now, 2) }

// timeuntil is Django's timeuntil(d, now): the time from now until d.
func timeuntil(d, now time.Time) string { return timeSince(now, d, 2) }

// filterResult runs filter on in with param and returns the text.
func filterResult(t *testing.T, filter pongo2.FilterFunction, in, param any) string {
	t.Helper()
	out, err := filter(pongo2.AsValue(in), pongo2.AsValue(param))
	if err != nil {
		t.Fatalf("filter error: %v", err)
	}
	return out.String()
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_equal_datetimes
func TestTimesinceEqualDatetimes(t *testing.T) {
	checkSince(t, timesince(sinceT, sinceT), "0_minutes")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_ignore_microseconds_and_seconds
func TestTimesinceIgnoreMicrosecondsAndSeconds(t *testing.T) {
	checkSince(t, timesince(sinceT, sinceT.Add(oneMicrosecond)), "0_minutes")
	checkSince(t, timesince(sinceT, sinceT.Add(oneSecond)), "0_minutes")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_other_units
func TestTimesinceOtherUnits(t *testing.T) {
	checkSince(t, timesince(sinceT, sinceT.Add(oneMinute)), "1_minute")
	checkSince(t, timesince(sinceT, sinceT.Add(oneHour)), "1_hour")
	checkSince(t, timesince(sinceT, sinceT.Add(oneDay)), "1_day")
	checkSince(t, timesince(sinceT, sinceT.Add(oneWeek)), "1_week")
	checkSince(t, timesince(sinceT, sinceT.Add(oneMonth)), "1_month")
	checkSince(t, timesince(sinceT, sinceT.Add(oneYear)), "1_year")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_multiple_units
func TestTimesinceMultipleUnits(t *testing.T) {
	checkSince(t, timesince(sinceT, sinceT.Add(2*oneDay+6*oneHour)), "2_days, 6_hours")
	checkSince(t, timesince(sinceT, sinceT.Add(2*oneWeek+2*oneDay)), "2_weeks, 2_days")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_display_first_unit
func TestTimesinceDisplayFirstUnit(t *testing.T) {
	checkSince(t, timesince(sinceT, sinceT.Add(2*oneWeek+3*oneHour+4*oneMinute)), "2_weeks")
	checkSince(t, timesince(sinceT, sinceT.Add(4*oneDay+5*oneMinute)), "4_days")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_display_second_before_first
func TestTimesinceDisplaySecondBeforeFirst(t *testing.T) {
	for _, d := range []time.Duration{
		oneMicrosecond, oneSecond, oneMinute, oneHour, oneDay, oneWeek, oneMonth, oneYear,
		2*oneDay + 6*oneHour, 2*oneWeek + 2*oneDay,
		2*oneWeek + 3*oneHour + 4*oneMinute, 4*oneDay + 5*oneMinute,
	} {
		checkSince(t, timesince(sinceT, sinceT.Add(-d)), "0_minutes")
	}
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_different_timezones
func TestTimesinceDifferentTimezones(t *testing.T) {
	now := time.Now()
	nowTZ := now.In(time.Local)
	nowTZI := nowTZ.In(time.FixedZone("", 195*60))

	checkSince(t, timesince(now, time.Now()), "0_minutes")
	checkSince(t, timesince(nowTZ, time.Now()), "0_minutes")
	checkSince(t, timesince(nowTZI, time.Now()), "0_minutes")
	checkSince(t, timesince(nowTZ, nowTZI), "0_minutes")
	checkSince(t, timeuntil(now, time.Now()), "0_minutes")
	checkSince(t, timeuntil(nowTZ, time.Now()), "0_minutes")
	checkSince(t, timeuntil(nowTZI, time.Now()), "0_minutes")
	checkSince(t, timeuntil(nowTZ, nowTZI), "0_minutes")
}

// today returns the current date as an orm.Date shifted by days.
func today(days int) orm.Date {
	now := time.Now().UTC().AddDate(0, 0, days)
	return orm.NewDate(now.Year(), now.Month(), now.Day())
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_date_objects
//
// Go: the filters take the date objects.
func TestTimesinceDateObjects(t *testing.T) {
	checkSince(t, filterResult(t, filterTimesince, today(1), nil), "0_minutes")
	checkSince(t, filterResult(t, filterTimeuntil, today(-1), nil), "0_minutes")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_both_date_objects
//
// Go: the filters take the date objects.
func TestTimesinceBothDateObjects(t *testing.T) {
	checkSince(t, filterResult(t, filterTimeuntil, today(1), today(0)), "1_day")
	checkSince(t, filterResult(t, filterTimeuntil, today(-1), today(0)), "0_minutes")
	checkSince(t, filterResult(t, filterTimeuntil, today(7), today(0)), "1_week")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_leap_year
//
// Go: the filters take the date objects.
func TestTimesinceLeapYear(t *testing.T) {
	startDate := orm.NewDate(2016, 12, 25)
	checkSince(t, filterResult(t, filterTimeuntil, orm.NewDate(2017, 1, 1), startDate), "1_week")
	checkSince(t, filterResult(t, filterTimesince, startDate, orm.NewDate(2017, 1, 1)), "1_week")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_leap_year_new_years_eve
//
// Go: the filters take the date and the time.
func TestTimesinceLeapYearNewYearsEve(t *testing.T) {
	now := time.Date(2016, 12, 31, 18, 0, 0, 0, time.UTC)
	checkSince(t, filterResult(t, filterTimesince, orm.NewDate(2017, 1, 1), now), "0_minutes")
	checkSince(t, filterResult(t, filterTimeuntil, orm.NewDate(2016, 12, 30), now), "0_minutes")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_thousand_years_ago
func TestTimesinceThousandYearsAgo(t *testing.T) {
	past := sinceT.AddDate(-1000, 0, 0)
	checkSince(t, timesince(past, sinceT), "1000_years")
	checkSince(t, timeuntil(sinceT, past), "1000_years")
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_depth
func TestTimesinceDepth(t *testing.T) {
	value := sinceT.Add(oneYear + oneMonth + oneWeek + oneDay + oneHour)
	tests := []struct {
		value    time.Time
		depth    int
		expected string
	}{
		{value, 1, "1_year"},
		{value, 2, "1_year, 1_month"},
		{value, 3, "1_year, 1_month, 1_week"},
		{value, 4, "1_year, 1_month, 1_week, 1_day"},
		{value, 5, "1_year, 1_month, 1_week, 1_day, 1_hour"},
		{value, 6, "1_year, 1_month, 1_week, 1_day, 1_hour"},
		{sinceT.Add(oneHour), 5, "1_hour"},
		{sinceT.Add(4 * oneMinute), 3, "4_minutes"},
		{sinceT.Add(oneHour + oneMinute), 1, "1_hour"},
		{sinceT.Add(oneDay + oneHour), 1, "1_day"},
		{sinceT.Add(oneWeek + oneDay), 1, "1_week"},
		{sinceT.Add(oneMonth + oneWeek), 1, "1_month"},
		{sinceT.Add(oneYear + oneMonth), 1, "1_year"},
		{sinceT.Add(oneYear + oneWeek + oneDay), 3, "1_year"},
	}
	for _, test := range tests {
		// Django's timeuntil(value, self.t, depth) is the same call.
		checkSince(t, timeSince(sinceT, test.value, test.depth), test.expected)
	}
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_months_edge
func TestTimesinceMonthsEdge(t *testing.T) {
	start := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
	date := func(month time.Month, day int) time.Time { return time.Date(2022, month, day, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		value    time.Time
		expected string
	}{
		{date(1, 31), "4_weeks, 2_days"},
		{date(2, 1), "1_month"},
		{date(2, 28), "1_month, 3_weeks"},
		{date(3, 1), "2_months"},
		{date(3, 31), "2_months, 4_weeks"},
		{date(4, 1), "3_months"},
		{date(4, 30), "3_months, 4_weeks"},
		{date(5, 1), "4_months"},
		{date(5, 31), "4_months, 4_weeks"},
		{date(6, 1), "5_months"},
		{date(6, 30), "5_months, 4_weeks"},
		{date(7, 1), "6_months"},
		{date(7, 31), "6_months, 4_weeks"},
		{date(8, 1), "7_months"},
		{date(8, 31), "7_months, 4_weeks"},
		{date(9, 1), "8_months"},
		{date(9, 30), "8_months, 4_weeks"},
		{date(10, 1), "9_months"},
		{date(10, 31), "9_months, 4_weeks"},
		{date(11, 1), "10_months"},
		{date(11, 30), "10_months, 4_weeks"},
		{date(12, 1), "11_months"},
		{date(12, 31), "11_months, 4_weeks"},
	}
	for _, test := range tests {
		checkSince(t, timesince(start, test.value), test.expected)
	}
}

// kathmandu is Asia/Kathmandu, UTC+05:45, without the time zone database.
var kathmandu = time.FixedZone("+0545", 5*3600+45*60)

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_less_than_a_day_with_zoneinfo
func TestTimesinceLessThanADayWithZoneinfo(t *testing.T) {
	nowWithZoneinfo := time.Now().In(kathmandu)
	tests := []struct {
		value    time.Time
		expected string
	}{
		{nowWithZoneinfo, "0_minutes"},
		{nowWithZoneinfo.Add(-oneMicrosecond), "0_minutes"},
		{nowWithZoneinfo.Add(-oneSecond), "0_minutes"},
		{nowWithZoneinfo.Add(-oneMinute), "1_minute"},
		{nowWithZoneinfo.Add(-oneHour), "1_hour"},
	}
	for _, test := range tests {
		checkSince(t, filterResult(t, filterTimesince, test.value, nil), test.expected)
	}
}

// Ported from Django: tests/utils_tests/test_timesince.py::TimesinceTests.test_less_than_a_day_cross_day_with_zoneinfo
func TestTimesinceLessThanADayCrossDayWithZoneinfo(t *testing.T) {
	nowWithZoneinfo := time.Date(2023, 4, 14, 1, 30, 30, 0, kathmandu)
	nowUTC := nowWithZoneinfo.UTC()
	tests := []struct {
		value    time.Time
		expected string
	}{
		{nowWithZoneinfo, "0_minutes"},
		{nowWithZoneinfo.Add(-oneMicrosecond), "0_minutes"},
		{nowWithZoneinfo.Add(-oneSecond), "0_minutes"},
		{nowWithZoneinfo.Add(-oneMinute), "1_minute"},
		{nowWithZoneinfo.Add(-oneHour), "1_hour"},
	}
	for _, test := range tests {
		checkSince(t, timesince(test.value, nowUTC), test.expected)
	}
}

// No Go counterpart: tests/utils_tests/test_timesince.py::TimesinceTests.test_second_before_equal_first_humanize_time_strings: translated time strings; i18n is out of scope
// No Go counterpart: tests/utils_tests/test_timesince.py::TimesinceTests.test_naive_datetime_with_tzinfo_attribute: a Python tzinfo whose utcoffset is None; a Go time always has an offset
// No Go counterpart: tests/utils_tests/test_timesince.py::TimesinceTests.test_depth_invalid: depth is not public in Go; the filters pass Django's default of 2
