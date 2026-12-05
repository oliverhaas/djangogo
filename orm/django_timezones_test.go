package orm_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
	"github.com/oliverhaas/djangogo/timezone"
)

// The ports of Django's tests/timezones/tests.py. Django's EAT and ICT are
// the fixed offsets of Africa/Nairobi and Asia/Bangkok. A Go time always has
// a location, so the tests of naive datetimes have no Go counterpart.
var (
	tzEAT = timezone.Fixed(3 * time.Hour)
	tzICT = timezone.Fixed(7 * time.Hour)
)

// tzEvent is Django's timezones.Event.
type tzEvent struct {
	ID int64
	Dt time.Time
}

// Meta names the table as Django does, for the raw SQL of the tests.
func (tzEvent) Meta() orm.Meta { return orm.Meta{Table: "timezones_event"} }

// tzMaybeEvent is Django's timezones.MaybeEvent.
type tzMaybeEvent struct {
	ID int64
	Dt *time.Time `orm:"null;blank"`
}

// tzSession is Django's timezones.Session.
type tzSession struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// tzSessionEvent is Django's timezones.SessionEvent.
type tzSessionEvent struct {
	ID      int64
	Dt      time.Time
	Session orm.FK[tzSession] `orm:"on_delete=cascade;related_name=events"`
}

// tzTimestamp is Django's timezones.Timestamp.
type tzTimestamp struct {
	ID      int64
	Created time.Time `orm:"auto_now_add"`
	Updated time.Time `orm:"auto_now"`
}

// tzAllDayEvent is Django's timezones.AllDayEvent.
type tzAllDayEvent struct {
	ID  int64
	Day orm.Date
}

// tzDiary has a date and a time of day that auto_now_add stamps.
type tzDiary struct {
	ID  int64
	Day orm.Date `orm:"auto_now_add"`
	At  orm.Time `orm:"auto_now_add"`
}

// tzModels returns the models of Django's timezones test app.
func tzModels() []any {
	return []any{djangotest.App("timezones",
		&tzEvent{}, &tzMaybeEvent{}, &tzSession{}, &tzSessionEvent{}, &tzTimestamp{}, &tzAllDayEvent{}, &tzDiary{})}
}

// tzNairobi sets Django's settings of NewDatabaseTests for the test:
// TIME_ZONE = "Africa/Nairobi" and USE_TZ = True.
func tzNairobi(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: true}))
}

// tzCount returns the number of rows of qs, counted in ctx.
func tzCount[T any](ctx context.Context, t *testing.T, qs *orm.QuerySet[T]) int64 {
	t.Helper()
	n, err := qs.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	return n
}

// tzAssertTimes fails the test unless got, compared as instants, is want.
func tzAssertTimes(t *testing.T, got []time.Time, err error, want ...time.Time) {
	t.Helper()
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !slices.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// tzAssertLocation fails the test unless each of times is in loc, as
// Django's aware datetimes of the current time zone are.
func tzAssertLocation(t *testing.T, times []time.Time, loc *time.Location) {
	t.Helper()
	for _, x := range times {
		if x.Location() != loc {
			t.Errorf("%v is in %v, want %v", x, x.Location(), loc)
		}
	}
}

// tzRoundTrip creates an Event of dt and checks that it reads back.
func tzRoundTrip(t *testing.T, db *orm.DB, dt time.Time) {
	t.Helper()
	create(t, db, &tzEvent{Dt: dt})
	event := mustGet(t, orm.Query[tzEvent](db))
	if !event.Dt.Equal(dt) {
		t.Errorf("Dt = %v, want %v", event.Dt, dt)
	}
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_filter_date_field_with_aware_datetime
func TestTimezonesLegacyFilterDateFieldWithAwareDatetime(t *testing.T) {
	t.Cleanup(timezone.Configure(timezone.Config{UseTZ: false}))
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzAllDayEvent{Day: orm.Date{Year: 2011, Month: 9, Day: 1}})
		// This is 2011-09-02T01:30:00+03:00 in EAT.
		dt := time.Date(2011, 9, 1, 22, 30, 0, 0, time.UTC)
		if !mustExists(t, orm.Query[tzAllDayEvent](db).Filter("day__gte", dt)) {
			t.Error("day__gte = 2011-09-01 22:30 UTC matches no row")
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_aware_datetime_in_local_timezone
func TestTimezonesAwareDatetimeInLocalTimezone(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT))
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_aware_datetime_in_local_timezone_with_microsecond
func TestTimezonesAwareDatetimeInLocalTimezoneWithMicrosecond(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 405060000, tzEAT))
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_aware_datetime_in_utc
func TestTimezonesAwareDatetimeInUTC(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzRoundTrip(t, db, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_aware_datetime_in_other_timezone
func TestTimezonesAwareDatetimeInOtherTimezone(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzRoundTrip(t, db, time.Date(2011, 9, 1, 17, 20, 30, 0, tzICT))
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_auto_now_and_auto_now_add
func TestTimezonesAutoNowAndAutoNowAdd(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		now := timezone.Now()
		past := now.Add(-2 * time.Second)
		future := now.Add(2 * time.Second)
		create(t, db, &tzTimestamp{})
		ts := mustGet(t, orm.Query[tzTimestamp](db))
		if !past.Before(ts.Created) || !past.Before(ts.Updated) {
			t.Errorf("created %v, updated %v, want after %v", ts.Created, ts.Updated, past)
		}
		if !future.After(ts.Updated) {
			t.Errorf("updated %v, want before %v", ts.Updated, future)
		}
	})
}

// No Django test exists: Django stamps a DateField with date.today() and a
// TimeField with datetime.now().time(), in TIME_ZONE.
func TestTimezonesAutoNowDateAndTimeInDefaultTimezone(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		db.Now = func() time.Time { return time.Date(2011, 9, 1, 22, 30, 0, 0, time.UTC) }
		d := create(t, db, &tzDiary{})
		if want := (orm.Date{Year: 2011, Month: 9, Day: 2}); d.Day != want {
			t.Errorf("Day = %v, want %v", d.Day, want)
		}
		if want := (orm.Time{Hour: 1, Minute: 30}); d.At != want {
			t.Errorf("At = %v, want %v", d.At, want)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_filter
func TestTimezonesQueryFilter(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		dt1 := time.Date(2011, 9, 1, 12, 20, 30, 0, tzEAT)
		dt2 := time.Date(2011, 9, 1, 14, 20, 30, 0, tzEAT)
		create(t, db, &tzEvent{Dt: dt1})
		create(t, db, &tzEvent{Dt: dt2})
		events := orm.Query[tzEvent](db)
		for _, c := range []struct {
			lookup string
			value  time.Time
			want   int64
		}{
			{"dt__gte", dt1, 2}, {"dt__gt", dt1, 1}, {"dt__gte", dt2, 1}, {"dt__gt", dt2, 0},
		} {
			if got := mustCount(t, events.Filter(c.lookup, c.value)); got != c.want {
				t.Errorf("%s %v: count = %d, want %d", c.lookup, c.value, got, c.want)
			}
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_filter_with_timezones
func TestTimezonesQueryFilterWithTimezones(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		paris, err := time.LoadLocation("Europe/Paris")
		if err != nil {
			t.Fatalf("LoadLocation: %v", err)
		}
		dt := time.Date(2011, 9, 1, 12, 20, 30, 0, paris)
		create(t, db, &tzEvent{Dt: dt})
		next := dt.Add(3 * time.Second)
		prev := dt.Add(-3 * time.Second)
		events := orm.Query[tzEvent](db)
		for _, c := range []struct {
			lookup string
			value  any
			want   int64
		}{
			{"dt__exact", dt, 1},
			{"dt__exact", next, 0},
			{"dt__in", []time.Time{prev, next}, 0},
			{"dt__in", []time.Time{prev, dt, next}, 1},
			{"dt__range", []time.Time{prev, next}, 1},
		} {
			if got := mustCount(t, events.Filter(c.lookup, c.value)); got != c.want {
				t.Errorf("%s %v: count = %d, want %d", c.lookup, c.value, got, c.want)
			}
		}
	})
}

// tzLookupCounts checks the counts of the datetime lookups on Event in ctx.
func tzLookupCounts(ctx context.Context, t *testing.T, db *orm.DB, want map[string]struct {
	value any
	count int64
},
) {
	t.Helper()
	for lookup, w := range want {
		if got := tzCount(ctx, t, orm.Query[tzEvent](db).Filter(lookup, w.value)); got != w.count {
			t.Errorf("%s=%v: count = %d, want %d", lookup, w.value, got, w.count)
		}
	}
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_datetime_lookups
func TestTimezonesQueryDatetimeLookups(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, tzEAT)})
		tzLookupCounts(context.Background(), t, db, map[string]struct {
			value any
			count int64
		}{
			"dt__year":         {2011, 2},
			"dt__month":        {1, 2},
			"dt__day":          {1, 2},
			"dt__week_day":     {7, 2},
			"dt__iso_week_day": {6, 2},
			"dt__hour":         {1, 1},
			"dt__minute":       {30, 2},
			"dt__second":       {0, 2},
		})
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_datetime_lookups_in_other_timezone
func TestTimezonesQueryDatetimeLookupsInOtherTimezone(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, tzEAT)})
		// These two dates fall in the same day in EAT, but in different
		// days, years and months in UTC.
		ctx := timezone.Activate(context.Background(), time.UTC)
		tzLookupCounts(ctx, t, db, map[string]struct {
			value any
			count int64
		}{
			"dt__year":         {2011, 1},
			"dt__month":        {1, 1},
			"dt__day":          {1, 1},
			"dt__week_day":     {7, 1},
			"dt__iso_week_day": {6, 1},
			"dt__hour":         {22, 1},
			"dt__minute":       {30, 2},
			"dt__second":       {0, 2},
		})
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_aggregation
func TestTimezonesQueryAggregation(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 23, 20, 20, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 3, 20, 40, 0, tzEAT)})
		result, err := orm.Query[tzEvent](db).Aggregate(context.Background(), orm.Min("dt"), orm.Max("dt"))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		tzAssertTimes(t, []time.Time{result["dt__min"].(time.Time), result["dt__max"].(time.Time)}, nil,
			time.Date(2011, 9, 1, 3, 20, 40, 0, tzEAT), time.Date(2011, 9, 1, 23, 20, 20, 0, tzEAT))
	})
}

// tzMinDts returns the dt annotation of each session, Django's
// transform=lambda d: d.dt.
func tzMinDts(t *testing.T, qs *orm.QuerySet[tzSession]) []time.Time {
	t.Helper()
	rows, err := qs.AllAnnotated(context.Background())
	if err != nil {
		t.Fatalf("AllAnnotated: %v", err)
	}
	out := make([]time.Time, len(rows))
	for i, r := range rows {
		out[i], _ = r.Annotations["dt"].(time.Time)
	}
	return out
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_annotation
func TestTimezonesQueryAnnotation(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		morning := create(t, db, &tzSession{Name: "morning"})
		afternoon := create(t, db, &tzSession{Name: "afternoon"})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 23, 20, 20, 0, tzEAT), Session: fkTo[tzSession](afternoon.ID)})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT), Session: fkTo[tzSession](afternoon.ID)})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 3, 20, 40, 0, tzEAT), Session: fkTo[tzSession](morning.ID)})
		morningMin := time.Date(2011, 9, 1, 3, 20, 40, 0, tzEAT)
		afternoonMin := time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT)
		sessions := orm.Query[tzSession](db).Annotate("dt", orm.Min("events__dt"))
		tzAssertTimes(t, tzMinDts(t, sessions.OrderBy("dt")), nil, morningMin, afternoonMin)
		tzAssertTimes(t, tzMinDts(t, sessions.Filter("dt__lt", afternoonMin)), nil, morningMin)
		tzAssertTimes(t, tzMinDts(t, sessions.Filter("dt__gte", afternoonMin)), nil, afternoonMin)
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_datetimes
func TestTimezonesQueryDatetimes(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, tzEAT)})
		events := orm.Query[tzEvent](db)
		at := func(h, m int) time.Time { return time.Date(2011, 1, 1, h, m, 0, 0, tzEAT) }
		for _, c := range []struct {
			kind string
			want []time.Time
		}{
			{"year", []time.Time{at(0, 0)}},
			{"month", []time.Time{at(0, 0)}},
			{"day", []time.Time{at(0, 0)}},
			{"hour", []time.Time{at(1, 0), at(4, 0)}},
			{"minute", []time.Time{at(1, 30), at(4, 30)}},
			{"second", []time.Time{at(1, 30), at(4, 30)}},
		} {
			got, err := events.DateTimes(ctx, "dt", c.kind, "ASC")
			tzAssertTimes(t, got, err, c.want...)
			tzAssertLocation(t, got, timezone.Default())
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_datetimes_in_other_timezone
func TestTimezonesQueryDatetimesInOtherTimezone(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, tzEAT)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, tzEAT)})
		ctx := timezone.Activate(context.Background(), time.UTC)
		events := orm.Query[tzEvent](db)
		utc := func(y int, mo time.Month, d, h, m int) time.Time { return time.Date(y, mo, d, h, m, 0, 0, time.UTC) }
		for _, c := range []struct {
			kind string
			want []time.Time
		}{
			{"year", []time.Time{utc(2010, 1, 1, 0, 0), utc(2011, 1, 1, 0, 0)}},
			{"month", []time.Time{utc(2010, 12, 1, 0, 0), utc(2011, 1, 1, 0, 0)}},
			{"day", []time.Time{utc(2010, 12, 31, 0, 0), utc(2011, 1, 1, 0, 0)}},
			{"hour", []time.Time{utc(2010, 12, 31, 22, 0), utc(2011, 1, 1, 1, 0)}},
			{"minute", []time.Time{utc(2010, 12, 31, 22, 30), utc(2011, 1, 1, 1, 30)}},
			{"second", []time.Time{utc(2010, 12, 31, 22, 30), utc(2011, 1, 1, 1, 30)}},
		} {
			got, err := events.DateTimes(ctx, "dt", c.kind, "ASC")
			tzAssertTimes(t, got, err, c.want...)
			tzAssertLocation(t, got, time.UTC)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_raw_sql
func TestTimezonesRawSQL(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT)
		event := create(t, db, &tzEvent{Dt: dt})
		got := rawAll(t, orm.Raw[tzEvent](db, "SELECT * FROM timezones_event WHERE dt = ?", dt))
		if len(got) != 1 || got[0].ID != event.ID {
			t.Errorf("raw rows = %v, want the event %d", got, event.ID)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_filter_date_field_with_aware_datetime
func TestTimezonesFilterDateFieldWithAwareDatetime(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzAllDayEvent{Day: orm.Date{Year: 2011, Month: 9, Day: 1}})
		// This is 2011-09-02T01:30:00+03:00 in EAT.
		dt := time.Date(2011, 9, 1, 22, 30, 0, 0, time.UTC)
		if mustExists(t, orm.Query[tzAllDayEvent](db).Filter("day__gte", dt)) {
			t.Error("day__gte = 2011-09-02 in EAT matches the event of 2011-09-01")
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_null_datetime
func TestTimezonesNullDatetime(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		e := create(t, db, &tzMaybeEvent{})
		if e.Dt != nil {
			t.Errorf("Dt = %v, want nil", *e.Dt)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_update_with_timedelta
func TestTimezonesUpdateWithTimedelta(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		initial := timezone.Now().Truncate(time.Second)
		event := create(t, db, &tzEvent{Dt: initial})
		if _, err := orm.Query[tzEvent](db).Update(ctx, "dt", orm.F("dt").Add(orm.Value(2*time.Hour))); err != nil {
			t.Fatalf("Update: %v", err)
		}
		got := mustGet(t, orm.Query[tzEvent](db), "pk", event.ID)
		if want := initial.Add(2 * time.Hour); !got.Dt.Equal(want) {
			t.Errorf("Dt = %v, want %v", got.Dt, want)
		}
	})
}

// tzConnection returns a handle on the database of db whose connection has
// the time zone name, Django's override_database_connection_timezone: on
// SQLite a handle with the dialect of that zone. On PostgreSQL, where the
// time zone of a connection changes no datetime the ORM reads or writes,
// it is db.
func tzConnection(t *testing.T, db *orm.DB, name string) *orm.DB {
	t.Helper()
	if db.Dialect().Name() != "sqlite" {
		return db
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	return orm.NewDB(db.SQL(), sqlite.Dialect{TimeZone: loc}, db.Registry())
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_query_convert_timezones
func TestTimezonesQueryConvertTimezones(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Connection timezone is equal to the current timezone, datetime
		// shouldn't be converted.
		nairobi := tzConnection(t, db, "Africa/Nairobi")
		eventDatetime := time.Date(2016, 1, 2, 23, 10, 11, 123000, tzEAT)
		event := create(t, nairobi, &tzEvent{Dt: eventDatetime})
		first, err := orm.Query[tzEvent](nairobi).Filter("dt__date", orm.Date{Year: 2016, Month: 1, Day: 2}).First(ctx)
		if err != nil || first.ID != event.ID {
			t.Errorf("dt__date = 2016-01-02: got %v, %v, want the event %d", first, err, event.ID)
		}
		// Connection timezone is not equal to the current timezone, datetime
		// should be converted (-4h).
		bangkok := tzConnection(t, db, "Asia/Bangkok")
		eventDatetime = time.Date(2016, 1, 2, 3, 10, 11, 0, tzICT)
		event = create(t, bangkok, &tzEvent{Dt: eventDatetime})
		first, err = orm.Query[tzEvent](bangkok).Filter("dt__date", orm.Date{Year: 2016, Month: 1, Day: 1}).First(ctx)
		if err != nil || first.ID != event.ID {
			t.Errorf("dt__date = 2016-01-01: got %v, %v, want the event %d", first, err, event.ID)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::NewDatabaseTests.test_cursor_explicit_time_zone
// Go: pgx reads a timestamp with time zone as an instant in the local zone
// of the process, so the test reads the zone of the session from the text of
// CURRENT_TIMESTAMP and from current_setting('TimeZone'). The test runs on
// PostgreSQL only, Django's supports_timezones.
func TestTimezonesCursorExplicitTimeZone(t *testing.T) {
	dsn := os.Getenv(djangotest.PostgresDSNEnv)
	if dsn == "" {
		t.Skipf("%s not set; skipping PostgreSQL test", djangotest.PostgresDSNEnv)
	}
	pool, err := postgres.Open(dsn, postgres.TimeZone("Europe/Paris"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	var (
		now        time.Time
		text, name string
	)
	err = pool.QueryRowContext(context.Background(),
		"SELECT CURRENT_TIMESTAMP, CURRENT_TIMESTAMP::text, current_setting('TimeZone')").Scan(&now, &text, &name)
	if err != nil {
		t.Fatalf("SELECT CURRENT_TIMESTAMP: %v", err)
	}
	djangotest.AssertEqual(t, name, "Europe/Paris")
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	if offset := now.In(paris).Format("-07"); !strings.HasSuffix(text, offset) {
		t.Errorf("CURRENT_TIMESTAMP is %q, want the offset %s of Europe/Paris", text, offset)
	}
}

// tzSkipWithTimeZones skips the test on a database with time zones,
// Django's ForcedTimeZoneDatabaseTests.setUpClass with supports_timezones:
// it runs on SQLite only.
func tzSkipWithTimeZones(t *testing.T, db *orm.DB) {
	t.Helper()
	if db.Dialect().Name() != "sqlite" {
		t.Skip("Database has feature(s) supports_timezones")
	}
}

// Ported from Django: tests/timezones/tests.py::ForcedTimeZoneDatabaseTests.test_read_datetime
// Go: a second handle on the same database reads with the connection time
// zone; the test database commits every statement, as a
// TransactionTestCase does.
func TestTimezonesForcedReadDatetime(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzSkipWithTimeZones(t, db)
		fakeDt := time.Date(2011, 9, 1, 17, 20, 30, 0, time.UTC)
		create(t, db, &tzEvent{Dt: fakeDt})

		event := mustGet(t, orm.Query[tzEvent](tzConnection(t, db, "Asia/Bangkok")))
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		if !event.Dt.Equal(dt) {
			t.Errorf("Dt = %v, want %v", event.Dt, dt)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::ForcedTimeZoneDatabaseTests.test_write_datetime
func TestTimezonesForcedWriteDatetime(t *testing.T) {
	tzNairobi(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzSkipWithTimeZones(t, db)
		dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		create(t, tzConnection(t, db, "Asia/Bangkok"), &tzEvent{Dt: dt})

		event := mustGet(t, orm.Query[tzEvent](db))
		fakeDt := time.Date(2011, 9, 1, 17, 20, 30, 0, time.UTC)
		if !event.Dt.Equal(fakeDt) {
			t.Errorf("Dt = %v, want %v", event.Dt, fakeDt)
		}
	})
}

// No Django test exists: with a connection time zone, SQLite stores the wall
// time there without an offset, and the lookups, Trunc, the arithmetic of
// Update, aggregates and Values read it in that zone.
func TestTimezonesConnectionTimeZoneQueries(t *testing.T) {
	tzNairobi(t)
	db := tzConnection(t, djangotest.NewDB(t, tzModels()...), "Asia/Bangkok")
	ctx := context.Background()
	// 2011-09-01 23:30 in Bangkok is 2011-09-01 19:30 in Nairobi.
	dt := time.Date(2011, 9, 1, 16, 30, 0, 500000000, time.UTC)
	event := create(t, db, &tzEvent{Dt: dt})
	var stored string
	if err := db.SQL().QueryRowContext(ctx, "SELECT CAST(dt AS TEXT) FROM timezones_event").Scan(&stored); err != nil {
		t.Fatalf("SELECT dt: %v", err)
	}
	djangotest.AssertEqual(t, stored, "2011-09-01 23:30:00.5")
	djangotest.AssertEqual(t, mustCount(t, orm.Query[tzEvent](db).Filter("dt", dt)), int64(1))
	djangotest.AssertEqual(t, mustCount(t, orm.Query[tzEvent](db).Filter("dt__date", orm.Date{Year: 2011, Month: 9, Day: 1})), int64(1))
	djangotest.AssertEqual(t, mustCount(t, orm.Query[tzEvent](db).Filter("dt__hour", 19)), int64(1))
	bangkok := timezone.Activate(ctx, tzICT)
	n, err := orm.Query[tzEvent](db).Filter("dt__hour", 23).Count(bangkok)
	if err != nil || n != 1 {
		t.Errorf("dt__hour = 23 in Bangkok: got %d, %v, want 1", n, err)
	}

	// The datetime moves by two hours, past midnight in Bangkok.
	if _, err := orm.Query[tzEvent](db).Update(ctx, "dt", orm.F("dt").Add(orm.Value(2*time.Hour))); err != nil {
		t.Fatalf("Update: %v", err)
	}
	moved := dt.Add(2 * time.Hour)
	tzAssertTimes(t, []time.Time{mustGet(t, orm.Query[tzEvent](db), "pk", event.ID).Dt}, nil, moved)
	djangotest.AssertEqual(t, mustCount(t, orm.Query[tzEvent](db).Filter("dt", moved)), int64(1))
	n, err = orm.Query[tzEvent](db).Filter("dt__date", orm.Date{Year: 2011, Month: 9, Day: 2}).Count(bangkok)
	if err != nil || n != 1 {
		t.Errorf("dt__date = 2011-09-02 in Bangkok: got %d, %v, want 1", n, err)
	}

	result, err := orm.Query[tzEvent](db).Aggregate(ctx, orm.Min("dt"))
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	tzAssertTimes(t, []time.Time{result["dt__min"].(time.Time)}, nil, moved)
	rows, err := orm.Query[tzEvent](db).Annotate("day", orm.Trunc("dt", "day")).Values("dt", "day").All(bangkok)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Values: %v, %v", rows, err)
	}
	tzAssertTimes(t, []time.Time{rows[0]["dt"].(time.Time), rows[0]["day"].(time.Time)}, nil,
		moved, time.Date(2011, 9, 2, 0, 0, 0, 0, tzICT))
}

// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_aware_time_unsupported
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_naive_datetime
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_datetime_from_date
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_filter_unbound_datetime_with_naive_date
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_naive_datetime_with_microsecond
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_query_filter_with_naive_datetime
//
// A Go time.Time always has a location and orm.TimeOfDay has none, so a
// naive datetime and an aware time of day do not exist.
//
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_cursor_execute_accepts_aware_datetime
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_cursor_execute_accepts_naive_datetime
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_cursor_execute_returns_aware_datetime
// No Go counterpart: tests/timezones/tests.py::NewDatabaseTests.test_cursor_execute_returns_naive_datetime
//
// The ORM has no cursor of its own; database/sql passes a time.Time to the
// driver as it is.
