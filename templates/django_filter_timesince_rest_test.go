package templates_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/orm"
)

// sinceTimes are the times of Django's TimezoneTestCase: now, the same
// instant in a fixed zone 3:15 hours east of UTC (now_tz_i) and today's
// date. A time.Time always has a zone, so now and now_tz are the same value.
type sinceTimes struct {
	now, nowTZI time.Time
	today       orm.Date
}

// newSinceTimes returns the times of TimezoneTestCase.setUp.
func newSinceTimes() sinceTimes {
	now := time.Now()
	return sinceTimes{
		now:    now,
		nowTZI: now.In(time.FixedZone("+0315", 195*60)),
		today:  orm.DateFromTime(now),
	}
}

// addDays returns the date n days after d.
func addDays(d orm.Date, n int) orm.Date {
	return orm.DateFromTime(d.Time().AddDate(0, 0, n))
}

// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince04
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince05
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince06
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince07
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince08
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince09
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince10
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince11
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince12
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince13
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince14
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince17
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince18
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince19
// Ported from Django: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince20
// Go: a date is an orm.Date and a timedelta a time.Duration or AddDate.
func TestTimesinceRest(t *testing.T) {
	s := newSinceTimes()
	day := 24 * time.Hour
	may9 := time.Date(2018, 5, 9, 0, 0, 0, 0, time.UTC)
	runRenderCases(t, []renderCase{
		{name: "timesince04", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.now.Add(-2 * day), "b": s.now.Add(-day)}, want: "1 day"},
		{name: "timesince05", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.now.Add(-2*day - time.Minute), "b": s.now.Add(-2 * day)}, want: "1 minute"},
		{name: "timesince06", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.now.Add(-8 * time.Hour), "b": s.now}, want: "8 hours"},
		{name: "timesince07", src: "{{ earlier|timesince }}", ctx: map[string]any{"earlier": s.now.Add(-7 * day)}, want: "1 week"},
		{name: "timesince08", src: "{{ earlier|timesince:now }}", ctx: map[string]any{"now": s.now, "earlier": s.now.Add(-7 * day)}, want: "1 week"},
		{name: "timesince09", src: "{{ later|timesince }}", ctx: map[string]any{"later": s.now.Add(7 * day)}, want: "0 minutes"},
		{name: "timesince10", src: "{{ later|timesince:now }}", ctx: map[string]any{"now": s.now, "later": s.now.Add(7 * day)}, want: "0 minutes"},
		{name: "timesince11", src: "{{ a|timesince }}", ctx: map[string]any{"a": s.now}, want: "0 minutes"},
		{name: "timesince12", src: "{{ a|timesince }}", ctx: map[string]any{"a": s.now}, want: "0 minutes"},
		{name: "timesince13", src: "{{ a|timesince }}", ctx: map[string]any{"a": s.nowTZI}, want: "0 minutes"},
		{name: "timesince14", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.now, "b": s.nowTZI}, want: "0 minutes"},
		{name: "timesince17", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.today, "b": s.today}, want: "0 minutes"},
		{name: "timesince18", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": s.today, "b": addDays(s.today, 1)}, want: "1 day"},
		{name: "timesince19", src: "{{ earlier|timesince }}", ctx: map[string]any{"earlier": addDays(s.today, -358)}, want: "11 months, 3 weeks"},
		{name: "timesince20", src: "{{ a|timesince:b }}", ctx: map[string]any{"a": may9, "b": may9.AddDate(0, 0, 365+364)}, want: "1 year, 11 months"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince15: a time.Time always has a zone; there is no naive datetime to compare with an aware one.
// No Go counterpart: tests/template_tests/filter_tests/test_timesince.py::TimesinceTests.test_timesince16: a time.Time always has a zone; there is no naive datetime to compare with an aware one.

// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil04
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil05
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil06
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil07
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil08
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil09
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil10
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil11
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil12
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil13
// Ported from Django: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_timeuntil14
// Go: a date is an orm.Date and a timedelta a time.Duration or AddDate.
func TestTimeuntilRest(t *testing.T) {
	s := newSinceTimes()
	day := 24 * time.Hour
	runRenderCases(t, []renderCase{
		{name: "timeuntil04", src: "{{ a|timeuntil:b }}", ctx: map[string]any{"a": s.now.Add(-day), "b": s.now.Add(-2 * day)}, want: "1 day"},
		{name: "timeuntil05", src: "{{ a|timeuntil:b }}", ctx: map[string]any{"a": s.now.Add(-2 * day), "b": s.now.Add(-2*day - time.Minute)}, want: "1 minute"},
		{name: "timeuntil06", src: "{{ earlier|timeuntil }}", ctx: map[string]any{"earlier": s.now.Add(-7 * day)}, want: "0 minutes"},
		{name: "timeuntil07", src: "{{ earlier|timeuntil:now }}", ctx: map[string]any{"now": s.now, "earlier": s.now.Add(-7 * day)}, want: "0 minutes"},
		{name: "timeuntil08", src: "{{ later|timeuntil }}", ctx: map[string]any{"later": s.now.Add(7*day + time.Hour)}, want: "1 week"},
		{name: "timeuntil09", src: "{{ later|timeuntil:now }}", ctx: map[string]any{"now": s.now, "later": s.now.Add(7 * day)}, want: "1 week"},
		{name: "timeuntil10", src: "{{ a|timeuntil }}", ctx: map[string]any{"a": s.now}, want: "0 minutes"},
		{name: "timeuntil11", src: "{{ a|timeuntil }}", ctx: map[string]any{"a": s.nowTZI}, want: "0 minutes"},
		{name: "timeuntil12", src: "{{ a|timeuntil:b }}", ctx: map[string]any{"a": s.nowTZI, "b": s.now}, want: "0 minutes"},
		{name: "timeuntil13", src: "{{ a|timeuntil:b }}", ctx: map[string]any{"a": s.today, "b": s.today}, want: "0 minutes"},
		{name: "timeuntil14", src: "{{ a|timeuntil:b }}", ctx: map[string]any{"a": s.today, "b": addDays(s.today, -1)}, want: "1 day"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_naive_aware_type_error: a time.Time always has a zone; there is no naive datetime to compare with an aware one.
// No Go counterpart: tests/template_tests/filter_tests/test_timeuntil.py::TimeuntilTests.test_aware_naive_type_error: a time.Time always has a zone; there is no naive datetime to compare with an aware one.
