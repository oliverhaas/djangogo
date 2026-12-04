package templates_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
)

// humanizeNow is the fixed current time of Django's humanize tests,
// 2012-03-09 22:30, here in UTC.
var humanizeNow = time.Date(2012, 3, 9, 22, 30, 0, 0, time.UTC)

// humanizeCases returns the rows of Django's humanize_tester: each input
// rendered through filter, with the output at the same index. Django
// compares with the escaped output, so a want holds the escaped text. A nil
// input renders "" in Djan-Go-Go, where Django renders "None"
// (fidelity/divergences.md, print_none).
func humanizeCases(filter string, inputs []any, wants []string) []renderCase {
	cases := make([]renderCase, len(inputs))
	for i, in := range inputs {
		cases[i] = renderCase{
			name: fmt.Sprintf("%s_%02d_%v", filter, i, in),
			src:  "{% load humanize %}{{ test_content|" + filter + " }}",
			ctx:  map[string]any{"test_content": in},
			want: wants[i],
		}
	}
	return cases
}

// setTimeZone sets the default time zone until the test ends.
func setTimeZone(t *testing.T, loc *time.Location) {
	t.Helper()
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_ordinal
func TestHumanizeOrdinal(t *testing.T) {
	runRenderCases(t, humanizeCases("ordinal",
		[]any{"1", "2", "3", "4", "11", "12", "13", "101", "102", "103", "111", "-0", "-1", "-105", "something else", nil},
		[]string{"1st", "2nd", "3rd", "4th", "11th", "12th", "13th", "101st", "102nd", "103rd", "111th", "0th", "-1", "-105", "something else", ""},
	))
}

// No Go counterpart: tests/humanize_tests/tests.py::HumanizeTests.test_i18n_html_ordinal
// renders French ordinals; i18n is out of scope.

// intcommaInputs are the inputs of Django's test_intcomma and
// test_l10n_intcomma that both share, after the strings with fractions of
// the former.
var intcommaInputs = []any{
	100, -100, 1000, -1000, 10123, -10123, 10311, -10311, 1000000, -1000000,
	1234567.25, -1234567.25,
}

// intcommaWants are the outputs of intcommaInputs.
var intcommaWants = []string{
	"100", "-100", "1,000", "-1,000", "10,123", "-10,123", "10,311", "-10,311",
	"1,000,000", "-1,000,000", "1,234,567.25", "-1,234,567.25",
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_intcomma
func TestHumanizeIntcomma(t *testing.T) {
	inputs := append(append([]any{}, intcommaInputs...),
		"100", "-100", "100.1", "-100.1", "100.13", "-100.13", "1000", "-1000",
		"10123", "-10123", "10311", "-10311", "100000.13", "-100000.13",
		"1000000", "-1000000", "1234567.1234567", "-1234567.1234567",
		orm.MustDecimal("1234567.1234567"), orm.MustDecimal("-1234567.1234567"), nil,
		"１２３４５６７", "-１２３４５６７", "１２３４５６７.１２", "-１２３４５６７.１２",
		"the quick brown fox jumped over the lazy dog",
	)
	wants := append(append([]string{}, intcommaWants...),
		"100", "-100", "100.1", "-100.1", "100.13", "-100.13", "1,000", "-1,000",
		"10,123", "-10,123", "10,311", "-10,311", "100,000.13", "-100,000.13",
		"1,000,000", "-1,000,000", "1,234,567.1234567", "-1,234,567.1234567",
		"1,234,567.1234567", "-1,234,567.1234567", "",
		"1,234,567", "-1,234,567", "1,234,567.12", "-1,234,567.12",
		"the quick brown fox jumped over the lazy dog",
	)
	runRenderCases(t, humanizeCases("intcomma", inputs, wants))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_l10n_intcomma
//
// Only the English half is ported: the German half needs l10n, which is out
// of scope. USE_THOUSAND_SEPARATOR does not change intcomma, which always
// groups.
func TestHumanizeL10nIntcomma(t *testing.T) {
	inputs := append(append([]any{}, intcommaInputs...),
		"100", "-100", "1000", "-1000", "10123", "-10123", "10311", "-10311",
		"1000000", "-1000000", "1234567.1234567", "-1234567.1234567",
		orm.MustDecimal("1234567.1234567"), orm.MustDecimal("-1234567.1234567"), nil,
		"１２３４５６７", "-１２３４５６７", "１２３４５６７.１２", "-１２３４５６７.１２",
		"the quick brown fox jumped over the lazy dog",
	)
	wants := append(append([]string{}, intcommaWants...),
		"100", "-100", "1,000", "-1,000", "10,123", "-10,123", "10,311", "-10,311",
		"1,000,000", "-1,000,000", "1,234,567.1234567", "-1,234,567.1234567",
		"1,234,567.1234567", "-1,234,567.1234567", "",
		"1,234,567", "-1,234,567", "1,234,567.12", "-1,234,567.12",
		"the quick brown fox jumped over the lazy dog",
	)
	runRenderCases(t, humanizeCases("intcomma", inputs, wants))
}

// No Go counterpart: tests/humanize_tests/tests.py::HumanizeTests.test_intcomma_without_number_grouping
// checks Japanese number formatting; l10n is out of scope.

// No Django test exists: intcomma reads a string as Python's Decimal() does,
// with an exponent, underscores and a plus sign, and writes a float as
// Python's str() does.
func TestHumanizeIntcommaDecimalText(t *testing.T) {
	runRenderCases(t, humanizeCases("intcomma",
		[]any{"1.5e6", "-2E3", "1234e-2", "1e-3", "+1234", "1_000_000", " 1234 ", "007.10", ".5", "1234.", 100.0, 1e20, true, "12345 apples"},
		[]string{"1,500,000", "-2,000", "12.34", "0.001", "1,234", "1,000,000", "1,234", "7.10", "0.5", "1,234", "100.0", "100,000,000,000,000,000,000", "1", "12,345 apples"},
	))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_intword
func TestHumanizeIntword(t *testing.T) {
	positive := []string{
		"100", "1000000", "1200000", "1290000", "1000000000", "2000000000",
		"6000000000000", "1300000000000000", "3500000000000000000000",
		"8100000000000000000000000000000000", "1" + strings.Repeat("0", 100),
		"1" + strings.Repeat("0", 104),
	}
	results := []string{
		"100", "1.0 million", "1.2 million", "1.3 million", "1.0 billion",
		"2.0 billion", "6.0 trillion", "1.3 quadrillion", "3.5 sextillion",
		"8.1 decillion", "1.0 googol", "1" + strings.Repeat("0", 104),
	}
	inputs := make([]any, 0, 2*len(positive)+1)
	wants := make([]string, 0, 2*len(positive)+1)
	for i, p := range positive {
		inputs, wants = append(inputs, p), append(wants, results[i])
	}
	for i, p := range positive {
		inputs, wants = append(inputs, "-"+p), append(wants, "-"+results[i])
	}
	inputs, wants = append(inputs, nil), append(wants, "")
	runRenderCases(t, humanizeCases("intword", inputs, wants))
}

// No Go counterpart: tests/humanize_tests/tests.py::HumanizeTests.test_i18n_intcomma
// and tests/humanize_tests/tests.py::HumanizeTests.test_i18n_intword format numbers in German; i18n is out of scope.

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_apnumber
func TestHumanizeApnumber(t *testing.T) {
	var inputs []any
	for x := 1; x <= 10; x++ {
		inputs = append(inputs, fmt.Sprint(x))
	}
	inputs = append(inputs, nil)
	runRenderCases(t, humanizeCases("apnumber", inputs,
		[]string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "10", ""},
	))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_naturalday
func TestHumanizeNaturalday(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	today := orm.NewDate(2012, 3, 9)
	runRenderCases(t, humanizeCases("naturalday",
		[]any{today, orm.NewDate(2012, 3, 8), orm.NewDate(2012, 3, 10), orm.NewDate(2012, 2, 28), "I'm not a date value", nil},
		// The fourth output is defaultfilters.date(someday).
		[]string{"today", "yesterday", "tomorrow", "Feb. 28, 2012", "I&#x27;m not a date value", ""},
	))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_naturalday_tz
func TestHumanizeNaturaldayTZ(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	engine := memEngine(map[string]string{"t": "{{ d|naturalday }}"})
	// render renders midnight of today in the zone offset minutes from UTC.
	render := func(offset int) string {
		t.Helper()
		zone := time.FixedZone("", offset*60)
		got, err := engine.Render("t", map[string]any{"d": time.Date(2012, 3, 9, 0, 0, 0, 0, zone)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// The first can be today or yesterday, the second today or tomorrow.
	one, two := render(-720), render(720)
	// As 24h of difference they will never be the same.
	if one == two {
		t.Errorf("naturalday gave %q for both times, want different days", one)
	}
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_naturalday_uses_localtime
func TestHumanizeNaturaldayUsesLocaltime(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	// America/Chicago is six hours behind UTC before its DST change on
	// March 11th, 2012.
	setTimeZone(t, time.FixedZone("CST", -6*3600))
	// This is 2012-03-08T19:30:00-06:00 in America/Chicago.
	dt := time.Date(2012, 3, 9, 1, 30, 0, 0, time.UTC)
	runRenderCases(t, humanizeCases("naturalday", []any{dt}, []string{"yesterday"}))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_naturaltime
//
// A Go time always has a zone, so the input with a naive tzinfo has no
// counterpart, and Django's second run with USE_TZ expects the same outputs.
func TestHumanizeNaturaltime(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	now := humanizeNow
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	later := now.Add
	const day = 24 * time.Hour
	runRenderCases(t, humanizeCases("naturaltime",
		[]any{
			"test",
			now,
			ago(time.Microsecond),
			ago(time.Second),
			ago(30 * time.Second),
			ago(time.Minute + 30*time.Second),
			ago(2 * time.Minute),
			ago(time.Hour + 30*time.Minute + 30*time.Second),
			ago(23*time.Hour + 50*time.Minute + 50*time.Second),
			ago(day),
			ago(500 * day),
			later(time.Second),
			later(30 * time.Second),
			later(time.Minute + 30*time.Second),
			later(2 * time.Minute),
			later(time.Hour + 30*time.Minute + 30*time.Second),
			later(23*time.Hour + 50*time.Minute + 50*time.Second),
			later(day),
			later(2*day + 6*time.Hour),
			later(500 * day),
			now.In(time.FixedZone("", 3600)),
		},
		[]string{
			"test",
			"now",
			"now",
			"a second ago",
			"30 seconds ago",
			"a minute ago",
			"2 minutes ago",
			"an hour ago",
			"23 hours ago",
			"1 day ago",
			"1 year, 4 months ago",
			"a second from now",
			"30 seconds from now",
			"a minute from now",
			"2 minutes from now",
			"an hour from now",
			"23 hours from now",
			"1 day from now",
			"2 days, 6 hours from now",
			"1 year, 4 months from now",
			"now",
		},
	))
}

// Ported from Django: tests/humanize_tests/tests.py::HumanizeTests.test_naturaltime_as_documented
func TestHumanizeNaturaltimeAsDocumented(t *testing.T) {
	const layout = "02 Jan 2006 15:04:05"
	documentedNow, err := time.Parse(layout, "17 Feb 2007 16:30:00")
	if err != nil {
		t.Fatal(err)
	}
	templates.SetTimeNow(t, func() time.Time { return documentedNow })
	engine := memEngine(map[string]string{"t": "{{ d|naturaltime }}"})
	for _, tc := range []struct{ time, want string }{
		{"17 Feb 2007 16:30:00", "now"},
		{"17 Feb 2007 16:29:31", "29 seconds ago"},
		{"17 Feb 2007 16:29:00", "a minute ago"},
		{"17 Feb 2007 16:25:35", "4 minutes ago"},
		{"17 Feb 2007 15:30:29", "59 minutes ago"},
		{"17 Feb 2007 15:30:01", "59 minutes ago"},
		{"17 Feb 2007 15:30:00", "an hour ago"},
		{"17 Feb 2007 13:31:29", "2 hours ago"},
		{"16 Feb 2007 13:31:29", "1 day, 2 hours ago"},
		{"16 Feb 2007 13:30:01", "1 day, 2 hours ago"},
		{"16 Feb 2007 13:30:00", "1 day, 3 hours ago"},
		{"17 Feb 2007 16:30:30", "30 seconds from now"},
		{"17 Feb 2007 16:30:29", "29 seconds from now"},
		{"17 Feb 2007 16:31:00", "a minute from now"},
		{"17 Feb 2007 16:34:35", "4 minutes from now"},
		{"17 Feb 2007 17:30:29", "an hour from now"},
		{"17 Feb 2007 18:31:29", "2 hours from now"},
		{"18 Feb 2007 16:31:29", "1 day from now"},
		{"26 Feb 2007 18:31:29", "1 week, 2 days from now"},
	} {
		t.Run(tc.time, func(t *testing.T) {
			at, err := time.Parse(layout, tc.time)
			if err != nil {
				t.Fatal(err)
			}
			got, err := engine.Render("t", map[string]any{"d": at})
			if err != nil {
				t.Fatal(err)
			}
			if got = strings.ReplaceAll(got, " ", " "); got != tc.want {
				t.Errorf("naturaltime(%s) = %q, want %q", tc.time, got, tc.want)
			}
		})
	}
}

// No Go counterpart: tests/humanize_tests/tests.py::HumanizeTests.test_inflection_for_timedelta
// checks Czech inflections; i18n is out of scope.

// No Django test exists: naturaltime counts a date from midnight in the
// current time zone.
func TestHumanizeNaturaltimeDate(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	runRenderCases(t, humanizeCases("naturaltime",
		[]any{orm.NewDate(2012, 3, 9), orm.NewDate(2012, 3, 12)},
		[]string{"22 hours ago", "2 days, 1 hour from now"},
	))
}

// No Django test exists: naturalday formats a date that is not today,
// tomorrow or yesterday with its argument.
func TestHumanizeNaturaldayFormat(t *testing.T) {
	templates.SetTimeNow(t, func() time.Time { return humanizeNow })
	runRenderCases(t, []renderCase{
		{name: "argument", src: `{{ d|naturalday:"Y-m-d" }}`, ctx: map[string]any{"d": orm.NewDate(2012, 2, 28)}, want: "2012-02-28"},
		{name: "time", src: "{{ d|naturalday }}", ctx: map[string]any{"d": humanizeNow.Add(-48 * time.Hour)}, want: "March 7, 2012"},
	})
}
