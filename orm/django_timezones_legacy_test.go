package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
)

// The ports of LegacyDatabaseTests and ForcedTimeZoneDatabaseTests of
// Django's tests/timezones/tests.py. Without Settings.UseTZ the ORM writes
// and reads a datetime in UTC, and the transforms read it there. A Go time
// always has a location, so a time in UTC stands in for Django's naive
// datetime: its clock is the value in the database. Django keeps the clock
// of TIME_ZONE in the database instead.

// tzLegacy sets Django's settings of LegacyDatabaseTests for the test:
// TIME_ZONE = "Africa/Nairobi" and USE_TZ = False.
func tzLegacy(t *testing.T) {
	t.Helper()
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: false}))
}

// tzLegacyRoundTrip creates an Event of dt and checks that it reads back as
// the same instant, in UTC.
func tzLegacyRoundTrip(t *testing.T, db *orm.DB, dt time.Time) {
	t.Helper()
	create(t, db, &tzEvent{Dt: dt})
	event := mustGet(t, orm.Query[tzEvent](db))
	if !event.Dt.Equal(dt) {
		t.Errorf("Dt = %v, want %v", event.Dt, dt)
	}
	if event.Dt.Location() != time.UTC {
		t.Errorf("Dt = %v is in %v, want UTC", event.Dt, event.Dt.Location())
	}
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_naive_datetime
//
// Go: a time in UTC stands in for the naive datetime.
func TestTimezonesLegacyNaiveDatetime(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC))
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_naive_datetime_with_microsecond
//
// Go: a time in UTC stands in for the naive datetime.
func TestTimezonesLegacyNaiveDatetimeWithMicrosecond(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 405060000, time.UTC))
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_aware_datetime_in_local_timezone
//
// Go: every backend takes a time with a location, so the test runs on each
// database. The time reads back as the same instant in UTC, the stand-in
// for the naive datetime. Django reads the clock of TIME_ZONE.
func TestTimezonesLegacyAwareDatetimeInLocalTimezone(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 0, tzEAT))
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_aware_datetime_in_local_timezone_with_microsecond
//
// Go: as in TestTimezonesLegacyAwareDatetimeInLocalTimezone.
func TestTimezonesLegacyAwareDatetimeInLocalTimezoneWithMicrosecond(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 13, 20, 30, 405060000, tzEAT))
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_aware_datetime_in_utc
//
// Go: as in TestTimezonesLegacyAwareDatetimeInLocalTimezone.
func TestTimezonesLegacyAwareDatetimeInUTC(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC))
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_aware_datetime_in_other_timezone
//
// Go: as in TestTimezonesLegacyAwareDatetimeInLocalTimezone.
func TestTimezonesLegacyAwareDatetimeInOtherTimezone(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		tzLegacyRoundTrip(t, db, time.Date(2011, 9, 1, 17, 20, 30, 0, tzICT))
	})
}

// No Go counterpart: tests/timezones/tests.py::LegacyDatabaseTests.test_aware_datetime_unsupported: every backend takes a time with a location, and the ORM writes it in UTC. No backend rejects an aware datetime.

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_auto_now_and_auto_now_add
//
// Go: timezone.Now gives the time in TIME_ZONE without Settings.UseTZ, as
// Django's datetime.now does. The times compare as instants.
func TestTimezonesLegacyAutoNowAndAutoNowAdd(t *testing.T) {
	tzLegacy(t)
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

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_query_filter
func TestTimezonesLegacyQueryFilter(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		dt1 := time.Date(2011, 9, 1, 12, 20, 30, 0, time.UTC)
		dt2 := time.Date(2011, 9, 1, 14, 20, 30, 0, time.UTC)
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

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_query_datetime_lookups
//
// Go: the transforms read the clock in UTC, the clock of the stand-in for
// the naive datetime.
func TestTimezonesLegacyQueryDatetimeLookups(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, time.UTC)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, time.UTC)})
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

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_query_aggregation
func TestTimezonesLegacyQueryAggregation(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 23, 20, 20, 0, time.UTC)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 9, 1, 3, 20, 40, 0, time.UTC)})
		result, err := orm.Query[tzEvent](db).Aggregate(context.Background(), orm.Min("dt"), orm.Max("dt"))
		if err != nil {
			t.Fatalf("Aggregate: %v", err)
		}
		got := []time.Time{result["dt__min"].(time.Time), result["dt__max"].(time.Time)}
		tzAssertTimes(t, got, nil,
			time.Date(2011, 9, 1, 3, 20, 40, 0, time.UTC), time.Date(2011, 9, 1, 23, 20, 20, 0, time.UTC))
		tzAssertLocation(t, got, time.UTC)
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_query_annotation
func TestTimezonesLegacyQueryAnnotation(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		morning := create(t, db, &tzSession{Name: "morning"})
		afternoon := create(t, db, &tzSession{Name: "afternoon"})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 23, 20, 20, 0, time.UTC), Session: fkTo[tzSession](afternoon.ID)})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC), Session: fkTo[tzSession](afternoon.ID)})
		create(t, db, &tzSessionEvent{Dt: time.Date(2011, 9, 1, 3, 20, 40, 0, time.UTC), Session: fkTo[tzSession](morning.ID)})
		morningMin := time.Date(2011, 9, 1, 3, 20, 40, 0, time.UTC)
		afternoonMin := time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC)
		sessions := orm.Query[tzSession](db).Annotate("dt", orm.Min("events__dt"))
		tzAssertTimes(t, tzMinDts(t, sessions.OrderBy("dt")), nil, morningMin, afternoonMin)
		tzAssertTimes(t, tzMinDts(t, sessions.Filter("dt__lt", afternoonMin)), nil, morningMin)
		tzAssertTimes(t, tzMinDts(t, sessions.Filter("dt__gte", afternoonMin)), nil, afternoonMin)
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_query_datetimes
//
// Go: DateTimes truncates in UTC without Settings.UseTZ, so the values are
// in UTC, the stand-in for the naive datetimes.
func TestTimezonesLegacyQueryDatetimes(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 1, 30, 0, 0, time.UTC)})
		create(t, db, &tzEvent{Dt: time.Date(2011, 1, 1, 4, 30, 0, 0, time.UTC)})
		events := orm.Query[tzEvent](db)
		at := func(h, m int) time.Time { return time.Date(2011, 1, 1, h, m, 0, 0, time.UTC) }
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
			tzAssertLocation(t, got, time.UTC)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::LegacyDatabaseTests.test_raw_sql
func TestTimezonesLegacyRawSQL(t *testing.T) {
	tzLegacy(t)
	djangotest.EachDB(t, tzModels(), func(t *testing.T, db *orm.DB) {
		dt := time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC)
		event := create(t, db, &tzEvent{Dt: dt})
		got := rawAll(t, orm.Raw[tzEvent](db, "SELECT * FROM timezones_event WHERE dt = ?", dt))
		if len(got) != 1 || got[0].ID != event.ID {
			t.Errorf("raw rows = %v, want the event %d", got, event.ID)
		}
	})
}

// No Go counterpart: tests/timezones/tests.py::LegacyDatabaseTests.test_cursor_execute_accepts_naive_datetime
// No Go counterpart: tests/timezones/tests.py::LegacyDatabaseTests.test_cursor_execute_returns_naive_datetime
//
// The ORM has no cursor of its own; database/sql passes a time.Time to the
// driver as it is. The tests of NewDatabaseTests have no Go counterpart for
// the same reason.
//
// No Go counterpart: tests/timezones/tests.py::ForcedTimeZoneDatabaseTests.test_read_datetime
// No Go counterpart: tests/timezones/tests.py::ForcedTimeZoneDatabaseTests.test_write_datetime
//
// The tests set the TIME_ZONE option of a database connection. A connection
// has no TIME_ZONE of its own: the ORM writes and reads UTC.
