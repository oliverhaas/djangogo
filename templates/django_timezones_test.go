package templates_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
)

// The time zones of Django's tests/timezones/tests.py.
var (
	tzEAT = timezone.Fixed(180 * time.Minute) // Africa/Nairobi
	tzICT = timezone.Fixed(420 * time.Minute) // Asia/Bangkok
)

// loadZone returns the zone of the IANA database.
func loadZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// nairobi configures the settings of Django's TemplateTests,
// TIME_ZONE="Africa/Nairobi" and USE_TZ, until the test ends.
func nairobi(t *testing.T, useTZ bool) *time.Location {
	t.Helper()
	loc := loadZone(t, "Africa/Nairobi")
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: useTZ}))
	return loc
}

// noUseTZ turns USE_TZ off until the test ends, as the settings of Django's
// test suite do, so that a time prints in its own location.
func noUseTZ(t *testing.T) {
	t.Helper()
	t.Cleanup(timezone.Configure(timezone.Config{UseTZ: false}))
}

// renderTZ renders src for a request whose current time zone is loc, the
// default time zone for a nil loc.
func renderTZ(t *testing.T, src string, data map[string]any, loc *time.Location) string {
	t.Helper()
	got, err := renderTZErr(src, data, loc)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return got
}

// renderTZErr renders src as renderTZ does and returns the error.
func renderTZErr(src string, data map[string]any, loc *time.Location) (string, error) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if loc != nil {
		r = r.WithContext(timezone.Activate(r.Context(), loc))
	}
	return memEngine(map[string]string{"t": src}).RenderRequest(r, "t", data)
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_localtime_templatetag_and_filters
//
// Django prints {{ dt }} with DATETIME_FORMAT="c"; here the date filter
// with "c" prints it, as it converts a time as {{ dt }} does. A Go time is
// never naive, so the rows of the naive datetime have no counterpart.
func TestTZLocaltimeTemplatetagAndFilters(t *testing.T) {
	datetimes := map[string]time.Time{
		"utc": time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC),
		"eat": time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT),
		"ict": time.Date(2011, 9, 1, 17, 20, 30, 0, tzICT),
	}
	const row = `{{ dt|date:"c" }}|{{ dt|localtime|date:"c" }}|{{ dt|utc|date:"c" }}|{{ dt|timezone:ICT|date:"c" }}`
	tpls := map[string]string{
		"notag": "{% load tz %}" + row,
		"noarg": "{% load tz %}{% localtime %}" + row + "{% endlocaltime %}",
		"on":    "{% load tz %}{% localtime on %}" + row + "{% endlocaltime %}",
		"off":   "{% load tz %}{% localtime off %}" + row + "{% endlocaltime %}",
	}
	iso := func(keys ...string) string {
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = datetimes[k].Format("2006-01-02T15:04:05-07:00")
		}
		return strings.Join(out, "|")
	}
	results := map[string]map[string]string{
		"utc": {"notag": iso("eat", "eat", "utc", "ict"), "noarg": iso("eat", "eat", "utc", "ict"), "on": iso("eat", "eat", "utc", "ict"), "off": iso("utc", "eat", "utc", "ict")},
		"eat": {"notag": iso("eat", "eat", "utc", "ict"), "noarg": iso("eat", "eat", "utc", "ict"), "on": iso("eat", "eat", "utc", "ict"), "off": iso("eat", "eat", "utc", "ict")},
		"ict": {"notag": iso("eat", "eat", "utc", "ict"), "noarg": iso("eat", "eat", "utc", "ict"), "on": iso("eat", "eat", "utc", "ict"), "off": iso("ict", "eat", "utc", "ict")},
	}
	check := func(t *testing.T) {
		t.Helper()
		for k1, dt := range datetimes {
			for k2, src := range tpls {
				got := renderTZ(t, src, map[string]any{"dt": dt, "ICT": tzICT}, nil)
				if want := results[k1][k2]; got != want {
					t.Errorf("%s / %s: %q != %q", k1, k2, got, want)
				}
			}
		}
	}
	t.Run("USE_TZ", func(t *testing.T) {
		nairobi(t, true)
		check(t)
	})
	results["utc"]["notag"] = iso("utc", "eat", "utc", "ict")
	results["ict"]["notag"] = iso("ict", "eat", "utc", "ict")
	t.Run("no USE_TZ", func(t *testing.T) {
		nairobi(t, false)
		check(t)
	})
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_localtime_filters_with_iana
//
// Django makes the naive datetime aware in the default time zone; here the
// time is made in it.
func TestTZLocaltimeFiltersWithIANA(t *testing.T) {
	nairobi(t, true)
	paris := loadZone(t, "Europe/Paris")
	func() {
		defer timezone.Configure(timezone.Config{Location: paris, UseTZ: true})()
		got := renderTZ(t, `{% load tz %}{{ dt|localtime|date:"c" }}|{{ dt|utc|date:"c" }}`,
			map[string]any{"dt": time.Date(2011, 9, 1, 12, 20, 30, 0, paris)}, nil)
		if want := "2011-09-01T12:20:30+02:00|2011-09-01T10:20:30+00:00"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}()
	got := renderTZ(t, `{% load tz %}{{ dt|timezone:tz|date:"c" }}`,
		map[string]any{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, timezone.Default()), "tz": paris}, nil)
	if want := "2011-09-01T12:20:30+02:00"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_localtime_templatetag_invalid_argument
func TestTZLocaltimeTemplatetagInvalidArgument(t *testing.T) {
	if _, err := renderTZErr("{% load tz %}{% localtime foo %}{% endlocaltime %}", nil, nil); err == nil {
		t.Fatal("want a syntax error")
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_localtime_filters_do_not_raise_exceptions
//
// None prints as an empty string, see fidelity/divergences.md.
func TestTZLocaltimeFiltersDoNotRaiseExceptions(t *testing.T) {
	nairobi(t, true)
	const src = "{% load tz %}{{ dt }}|{{ dt|localtime }}|{{ dt|utc }}|{{ dt|timezone:tz }}"
	tests := []struct {
		src  string
		data map[string]any
		want string
	}{
		// A bad datetime value.
		{src, map[string]any{"dt": nil, "tz": tzICT}, "|||"},
		{src, map[string]any{"dt": "not a date", "tz": tzICT}, "not a date|||"},
		// A bad time zone value.
		{"{% load tz %}{{ dt|timezone:tz }}", map[string]any{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT), "tz": nil}, ""},
		{"{% load tz %}{{ dt|timezone:tz }}", map[string]any{"dt": time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT), "tz": "not a tz"}, ""},
	}
	for _, tt := range tests {
		if got := renderTZ(t, tt.src, tt.data, nil); got != tt.want {
			t.Errorf("%s with %v: got %q, want %q", tt.src, tt.data, got, tt.want)
		}
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_timezone_templatetag
func TestTZTimezoneTemplatetag(t *testing.T) {
	nairobi(t, true)
	src := `{% load tz %}{{ dt|date:"c" }}|{% timezone tz1 %}{{ dt|date:"c" }}|` +
		`{% timezone tz2 %}{{ dt|date:"c" }}{% endtimezone %}{% endtimezone %}`
	got := renderTZ(t, src, map[string]any{"dt": time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC), "tz1": tzICT, "tz2": nil}, nil)
	if want := "2011-09-01T13:20:30+03:00|2011-09-01T17:20:30+07:00|2011-09-01T13:20:30+03:00"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_timezone_templatetag_with_iana
func TestTZTimezoneTemplatetagWithIANA(t *testing.T) {
	nairobi(t, true)
	const src = `{% load tz %}{% timezone tz %}{{ dt|date:"c" }}{% endtimezone %}`
	dt := time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT)
	for _, tz := range []any{loadZone(t, "Europe/Paris"), "Europe/Paris"} {
		if got := renderTZ(t, src, map[string]any{"dt": dt, "tz": tz}, nil); got != "2011-09-01T12:20:30+02:00" {
			t.Errorf("%v: got %q", tz, got)
		}
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_get_current_timezone_templatetag
func TestTZGetCurrentTimezoneTemplatetag(t *testing.T) {
	nairobi(t, true)
	const src = "{% load tz %}{% get_current_timezone as time_zone %}{{ time_zone }}"
	if got := renderTZ(t, src, nil, nil); got != "Africa/Nairobi" {
		t.Errorf("got %q", got)
	}
	if got := renderTZ(t, src, nil, time.UTC); got != "UTC" {
		t.Errorf("override(UTC): got %q", got)
	}
	const nested = "{% load tz %}{% timezone tz %}{% get_current_timezone as time_zone %}{% endtimezone %}{{ time_zone }}"
	for _, loc := range []*time.Location{nil, time.UTC} {
		if got := renderTZ(t, nested, map[string]any{"tz": tzICT}, loc); got != "+0700" {
			t.Errorf("%v: got %q", loc, got)
		}
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_get_current_timezone_templatetag_with_iana
func TestTZGetCurrentTimezoneTemplatetagWithIANA(t *testing.T) {
	nairobi(t, true)
	got := renderTZ(t, "{% load tz %}{% get_current_timezone as time_zone %}{{ time_zone }}", nil, loadZone(t, "Europe/Paris"))
	if got != "Europe/Paris" {
		t.Errorf("got %q", got)
	}
	got = renderTZ(t, "{% load tz %}{% timezone 'Europe/Paris' %}{% get_current_timezone as time_zone %}{% endtimezone %}{{ time_zone }}", nil, nil)
	if got != "Europe/Paris" {
		t.Errorf("got %q", got)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_get_current_timezone_templatetag_invalid_argument
func TestTZGetCurrentTimezoneTemplatetagInvalidArgument(t *testing.T) {
	_, err := renderTZErr("{% load tz %}{% get_current_timezone %}", nil, nil)
	const msg = "'get_current_timezone' requires 'as variable' (got ['get_current_timezone'])"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("got %v, want %q", err, msg)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_tz_template_context_processor
func TestTZTemplateContextProcessor(t *testing.T) {
	nairobi(t, true)
	engine := memEngine(map[string]string{"t": "{{ TIME_ZONE }}"})
	if got, err := engine.Render("t", nil); err != nil || got != "" {
		t.Errorf("Render: got %q, %v", got, err)
	}
	engine.AddContextProcessor(templates.TimeZoneProcessor)
	got, err := engine.RenderRequest(httptest.NewRequest(http.MethodGet, "/", nil), "t", nil)
	if err != nil || got != "Africa/Nairobi" {
		t.Errorf("RenderRequest: got %q, %v", got, err)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_date_and_time_template_filters
func TestTZDateAndTimeTemplateFilters(t *testing.T) {
	nairobi(t, true)
	const src = "{{ dt|date:'Y-m-d' }} at {{ dt|time:'H:i:s' }}"
	data := map[string]any{"dt": time.Date(2011, 9, 1, 20, 20, 20, 0, time.UTC)}
	if got := renderTZ(t, src, data, nil); got != "2011-09-01 at 23:20:20" {
		t.Errorf("got %q", got)
	}
	if got := renderTZ(t, src, data, tzICT); got != "2011-09-02 at 03:20:20" {
		t.Errorf("override(ICT): got %q", got)
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_date_and_time_template_filters_honor_localtime
func TestTZDateAndTimeTemplateFiltersHonorLocaltime(t *testing.T) {
	nairobi(t, true)
	const src = "{% load tz %}{% localtime off %}{{ dt|date:'Y-m-d' }} at {{ dt|time:'H:i:s' }}{% endlocaltime %}"
	data := map[string]any{"dt": time.Date(2011, 9, 1, 20, 20, 20, 0, time.UTC)}
	for _, loc := range []*time.Location{nil, tzICT} {
		if got := renderTZ(t, src, data, loc); got != "2011-09-01 at 20:20:20" {
			t.Errorf("%v: got %q", loc, got)
		}
	}
}

// Ported from Django: tests/timezones/tests.py::TemplateTests.test_now_template_tag_uses_current_time_zone
func TestTZNowTemplateTagUsesCurrentTimeZone(t *testing.T) {
	nairobi(t, true)
	if got := renderTZ(t, `{% now "O" %}`, nil, nil); got != "+0300" {
		t.Errorf("got %q", got)
	}
	if got := renderTZ(t, `{% now "O" %}`, nil, tzICT); got != "+0700" {
		t.Errorf("override(ICT): got %q", got)
	}
}

// No Django test exists: {{ dt }} prints a time in the current time zone, or
// in its own location under {% localtime off %}.
func TestTZVariableInCurrentTimeZone(t *testing.T) {
	nairobi(t, true)
	data := map[string]any{"dt": time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)}
	got := renderTZ(t, "{{ dt }}|{% localtime off %}{{ dt }}{% endlocaltime %}", data, nil)
	if want := "Sept. 1, 2011, 1:20 p.m.|Sept. 1, 2011, 10:20 a.m."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// No Go counterpart: the naive datetime of
// tests/timezones/tests.py::TemplateTests.test_localtime_templatetag_and_filters,
// a time.Time always has a location.
