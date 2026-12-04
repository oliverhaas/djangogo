package views

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: Django's date views use Python's datetime.strptime,
// which Python tests. This checks the subset that strptimeDate implements
// against the dates Python returns.
func TestStrptimeDate(t *testing.T) {
	for _, tc := range []struct {
		text, format string
		want         orm.Date
	}{
		{"2008__oct__01", "%Y__%b__%d", orm.NewDate(2008, time.October, 1)},
		{"2008__OCT__1", "%Y__%b__%d", orm.NewDate(2008, time.October, 1)},
		{"2008__10__01", "%Y__%m__%d", orm.NewDate(2008, time.October, 1)},
		{"2008__october__ 1", "%Y__%B__%d", orm.NewDate(2008, time.October, 1)},
		{"2008____", "%Y____", orm.NewDate(2008, time.January, 1)},
		{"08__10__01", "%y__%m__%d", orm.NewDate(2008, time.October, 1)},
		{"69__10__01", "%y__%m__%d", orm.NewDate(1969, time.October, 1)},
		// The Sunday of week 39 with weeks from Sunday.
		{"2008__0__39", "%Y__%w__%U", orm.NewDate(2008, time.September, 28)},
		// The Monday of week 39 with weeks from Monday.
		{"2008__1__39", "%Y__%w__%W", orm.NewDate(2008, time.September, 29)},
		// The Monday of ISO week 40.
		{"2008__1__40", "%G__%w__%V", orm.NewDate(2008, time.September, 29)},
		// The Sunday of week 0 is in the year before.
		{"2027__0__00", "%Y__%w__%U", orm.NewDate(2026, time.December, 27)},
	} {
		t.Run(tc.text+" "+tc.format, func(t *testing.T) {
			got, err := strptimeDate(tc.text, tc.format)
			if err != nil {
				t.Fatalf("strptimeDate: %v", err)
			}
			djangotest.AssertEqual(t, got, tc.want)
		})
	}
}

// No Django test exists: the texts and formats that Python's
// datetime.strptime rejects, which the date views answer with a 404.
func TestStrptimeDateErrors(t *testing.T) {
	for _, tc := range []struct{ text, format string }{
		{"2008__foo__01", "%Y__%b__%d"},
		{"2008__feb__30", "%Y__%b__%d"},
		{"20080", "%Y"},
		{"0000", "%Y"},
		{"2008__", "%Y__%"},
		{"x", "%Q"},
		{"2008__1__40", "%Y__%w__%V"},
	} {
		t.Run(tc.text+" "+tc.format, func(t *testing.T) {
			if got, err := strptimeDate(tc.text, tc.format); err == nil {
				t.Errorf("strptimeDate = %v, want an error", got)
			}
		})
	}
}
