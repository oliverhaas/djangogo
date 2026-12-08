package admin_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
)

// Django runs AdminTests of tests/timezones/tests.py with TIME_ZONE
// "Africa/Nairobi" (EAT), USE_TZ = True and DATETIME_FORMAT "c". The admin
// has no DATETIME_FORMAT setting, so the tests expect the default format of
// the converted time. A timezone.override around a request of the test
// client is the djangotest.Context option with a context of
// timezone.Activate.

var (
	// adminEAT is Django's EAT, the fixed zone of Nairobi.
	adminEAT = timezone.Fixed(3 * time.Hour)
	// adminICT is Django's ICT, the fixed zone of Bangkok.
	adminICT = timezone.Fixed(7 * time.Hour)
)

// Event is the Event model of tests/timezones.
type Event struct {
	ID int64
	Dt time.Time
}

// Timestamp is the Timestamp model of tests/timezones.
type Timestamp struct {
	ID      int64
	Created time.Time `orm:"auto_now_add"`
	Updated time.Time `orm:"auto_now"`
}

// adminTimezonesEnv configures TIME_ZONE "Africa/Nairobi" with USE_TZ and
// returns the admin of tests/timezones/admin.py with a superuser logged in.
func adminTimezonesEnv(t *testing.T, db *orm.DB) *adminTestEnv {
	t.Helper()
	env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
		admin.Register[Event](site, admin.ModelAdmin{ListDisplay: []string{"dt"}})
		admin.Register[Timestamp](site, admin.ModelAdmin{ReadonlyFields: []string{"created", "updated"}})
	})
	env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
	return env
}

// adminTimezonesModels returns the models of the ported admin tests.
func adminTimezonesModels() []any {
	return []any{
		auth.App{},
		contenttypes.App{},
		admin.App{},
		djangotest.App("timezones", &Event{}, &Timestamp{}),
	}
}

// adminTimezonesNairobi sets TIME_ZONE "Africa/Nairobi" with USE_TZ.
func adminTimezonesNairobi(t *testing.T) {
	t.Helper()
	t.Cleanup(timezone.Configure(timezone.Config{Location: loadZone(t, "Africa/Nairobi"), UseTZ: true}))
}

// localized returns t as the admin shows a datetime in the time zone loc.
func localized(t *testing.T, tm time.Time, loc *time.Location) string {
	t.Helper()
	s, ok := templates.Localize(tm.In(loc))
	if !ok {
		t.Fatalf("Localize(%v) failed", tm)
	}
	return s
}

// Ported from Django: tests/timezones/tests.py::AdminTests.test_changelist
// Ported from Django: tests/timezones/tests.py::AdminTests.test_changelist_in_other_timezone
func TestTimezonesAdminChangelist(t *testing.T) {
	adminTimezonesNairobi(t)
	djangotest.EachDB(t, adminTimezonesModels(), func(t *testing.T, db *orm.DB) {
		env := adminTimezonesEnv(t, db)
		e := mustCreate(t, db, &Event{Dt: time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)})
		changelist := mustReverse(t, env.router, "admin:timezones_event_changelist")

		resp := env.client.Get(changelist)
		djangotest.AssertContains(t, resp, localized(t, e.Dt, adminEAT))

		ctx := timezone.Activate(context.Background(), adminICT)
		resp = env.client.Get(changelist, djangotest.Context(ctx))
		djangotest.AssertContains(t, resp, localized(t, e.Dt, adminICT))
	})
}

// Ported from Django: tests/timezones/tests.py::AdminTests.test_change_editable
// Ported from Django: tests/timezones/tests.py::AdminTests.test_change_editable_in_other_timezone
func TestTimezonesAdminChangeEditable(t *testing.T) {
	adminTimezonesNairobi(t)
	djangotest.EachDB(t, adminTimezonesModels(), func(t *testing.T, db *orm.DB) {
		env := adminTimezonesEnv(t, db)
		e := mustCreate(t, db, &Event{Dt: time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)})
		change := mustReverse(t, env.router, "admin:timezones_event_change", fmt.Sprint(e.ID))

		resp := env.client.Get(change)
		djangotest.AssertContains(t, resp, e.Dt.In(adminEAT).Format(time.DateOnly))
		djangotest.AssertContains(t, resp, e.Dt.In(adminEAT).Format(time.TimeOnly))

		ctx := timezone.Activate(context.Background(), adminICT)
		resp = env.client.Get(change, djangotest.Context(ctx))
		djangotest.AssertContains(t, resp, e.Dt.In(adminICT).Format(time.DateOnly))
		djangotest.AssertContains(t, resp, e.Dt.In(adminICT).Format(time.TimeOnly))
	})
}

// Ported from Django: tests/timezones/tests.py::AdminTests.test_change_readonly
// Ported from Django: tests/timezones/tests.py::AdminTests.test_change_readonly_in_other_timezone
func TestTimezonesAdminChangeReadonly(t *testing.T) {
	adminTimezonesNairobi(t)
	djangotest.EachDB(t, adminTimezonesModels(), func(t *testing.T, db *orm.DB) {
		env := adminTimezonesEnv(t, db)
		ts := mustCreate(t, db, &Timestamp{})
		change := mustReverse(t, env.router, "admin:timezones_timestamp_change", fmt.Sprint(ts.ID))

		resp := env.client.Get(change)
		djangotest.AssertContains(t, resp, localized(t, ts.Created, adminEAT))

		ctx := timezone.Activate(context.Background(), adminICT)
		resp = env.client.Get(change, djangotest.Context(ctx))
		djangotest.AssertContains(t, resp, localized(t, ts.Created, adminICT))
	})
}
