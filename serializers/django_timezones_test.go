package serializers_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
	"github.com/oliverhaas/djangogo/timezone"
)

// Django runs SerializationTests of tests/timezones/tests.py with TIME_ZONE
// "Africa/Nairobi" (EAT). Django serializes yaml with default_flow_style=None
// and matches the flow mapping {dt: '...'}; the Go yaml serializer writes
// block mappings only, so the tests match the block form of the field.

var (
	// tzSerialEAT is Django's EAT, the fixed zone of Nairobi.
	tzSerialEAT = timezone.Fixed(3 * time.Hour)
	// tzSerialICT is Django's ICT, the fixed zone of Bangkok.
	tzSerialICT = timezone.Fixed(7 * time.Hour)
)

// tzSerialEvent is the Event model of tests/timezones.
type tzSerialEvent struct {
	ID int64
	Dt time.Time
}

// tzSerialNairobi sets TIME_ZONE "Africa/Nairobi" with useTZ.
func tzSerialNairobi(t *testing.T, useTZ bool) {
	t.Helper()
	loc, err := time.LoadLocation("Africa/Nairobi")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	t.Cleanup(timezone.Configure(timezone.Config{Location: loc, UseTZ: useTZ}))
}

// tzSerialRoundTrip serializes an event at dt in format and returns the
// output and the time of the event that deserializing it gives. For the
// python format the output is the value of the field dt.
func tzSerialRoundTrip(ctx context.Context, t *testing.T, db *orm.DB, format string, dt time.Time) (any, time.Time) {
	t.Helper()
	events := []*tzSerialEvent{{Dt: dt}}
	if format == "python" {
		objs, err := serializers.ToObjects(ctx, db, events)
		if err != nil {
			t.Fatal(err)
		}
		for obj, err := range serializers.FromObjects(ctx, db, objectSliceSeq(objs)) {
			if err != nil {
				t.Fatal(err)
			}
			return objs[0].Fields[0].Value, obj.Object.(*tzSerialEvent).Dt
		}
		t.Fatal("no object")
	}
	data, err := serializers.Serialize(ctx, db, format, events)
	if err != nil {
		t.Fatal(err)
	}
	objs, err := collectDeserialized(ctx, db, format, data)
	if err != nil {
		t.Fatal(err)
	}
	return data, objs[0].Object.(*tzSerialEvent).Dt
}

// assertTzSerialization checks the serialized forms of dt, Django's
// assert_python_contains_datetime, assert_json_contains_datetime,
// assert_xml_contains_datetime and assert_yaml_contains_datetime, and the
// deserialized times: dt, and jsonDt for json, which keeps milliseconds.
func assertTzSerialization(t *testing.T, dt time.Time, jsonText, xmlText, yamlText string, jsonDt time.Time) {
	t.Helper()
	models := []any{djangotest.App("timezones", &tzSerialEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()

		value, got := tzSerialRoundTrip(ctx, t, db, "python", dt)
		if v, ok := value.(time.Time); !ok || !v.Equal(dt) {
			t.Errorf("python dt = %v, want %v", value, dt)
		}
		if !got.Equal(dt) {
			t.Errorf("python deserialized dt = %v, want %v", got, dt)
		}

		data, got := tzSerialRoundTrip(ctx, t, db, "json", dt)
		if want := `"fields": {"dt": "` + jsonText + `"}`; !strings.Contains(data.(string), want) {
			t.Errorf("json = %s, want %s in it", data, want)
		}
		if !got.Equal(jsonDt) {
			t.Errorf("json deserialized dt = %v, want %v", got, jsonDt)
		}

		data, got = tzSerialRoundTrip(ctx, t, db, "xml", dt)
		if want := `type="DateTimeField">` + xmlText + `</field>`; !strings.Contains(data.(string), want) {
			t.Errorf("xml = %s, want %s in it", data, want)
		}
		if !got.Equal(dt) {
			t.Errorf("xml deserialized dt = %v, want %v", got, dt)
		}

		data, got = tzSerialRoundTrip(ctx, t, db, "yaml", dt)
		if want := "\n  fields:\n    dt: " + yamlText + "\n"; !strings.Contains(data.(string), want) {
			t.Errorf("yaml = %s, want %q in it", data, want)
		}
		if !got.Equal(dt) {
			t.Errorf("yaml deserialized dt = %v, want %v", got, dt)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_naive_datetime
//
// A time.Time is never naive. Without UseTZ the ORM writes a datetime in
// UTC, so the serializers write it with the offset of UTC, where Django
// writes a naive datetime without one; a value without an offset reads in
// UTC. The yaml form is the plain timestamp with that offset.
func TestTimezonesSerializationNaiveDatetime(t *testing.T) {
	tzSerialNairobi(t, false)
	dt := time.Date(2011, 9, 1, 13, 20, 30, 0, time.UTC)
	assertTzSerialization(t, dt, "2011-09-01T13:20:30Z", "2011-09-01T13:20:30+00:00",
		"2011-09-01 13:20:30+00:00", dt)

	models := []any{djangotest.App("timezones", &tzSerialEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		data := `[{"model": "timezones.tzserialevent", "pk": null, "fields": {"dt": "2011-09-01T13:20:30"}}]`
		objs, err := collectDeserialized(context.Background(), db, "json", data)
		if err != nil {
			t.Fatal(err)
		}
		if got := objs[0].Object.(*tzSerialEvent).Dt; !got.Equal(dt) {
			t.Errorf("dt = %v, want %v", got, dt)
		}
	})
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_naive_datetime_with_microsecond
//
// As TestTimezonesSerializationNaiveDatetime, with the offset of UTC.
func TestTimezonesSerializationNaiveDatetimeWithMicrosecond(t *testing.T) {
	tzSerialNairobi(t, false)
	dt := time.Date(2011, 9, 1, 13, 20, 30, 405060000, time.UTC)
	assertTzSerialization(t, dt, "2011-09-01T13:20:30.405Z", "2011-09-01T13:20:30.405060+00:00",
		"2011-09-01 13:20:30.405060+00:00", time.Date(2011, 9, 1, 13, 20, 30, 405000000, time.UTC))
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_aware_datetime_with_microsecond
func TestTimezonesSerializationAwareDatetimeWithMicrosecond(t *testing.T) {
	tzSerialNairobi(t, true)
	dt := time.Date(2011, 9, 1, 17, 20, 30, 405060000, tzSerialICT)
	assertTzSerialization(t, dt, "2011-09-01T17:20:30.405+07:00", "2011-09-01T17:20:30.405060+07:00",
		"2011-09-01 17:20:30.405060+07:00", time.Date(2011, 9, 1, 17, 20, 30, 405000000, tzSerialICT))
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_aware_datetime_in_utc
func TestTimezonesSerializationAwareDatetimeInUTC(t *testing.T) {
	tzSerialNairobi(t, true)
	dt := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
	assertTzSerialization(t, dt, "2011-09-01T10:20:30Z", "2011-09-01T10:20:30+00:00",
		"2011-09-01 10:20:30+00:00", dt)
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_aware_datetime_in_local_timezone
func TestTimezonesSerializationAwareDatetimeInLocalTimezone(t *testing.T) {
	tzSerialNairobi(t, true)
	dt := time.Date(2011, 9, 1, 13, 20, 30, 0, tzSerialEAT)
	assertTzSerialization(t, dt, "2011-09-01T13:20:30+03:00", "2011-09-01T13:20:30+03:00",
		"2011-09-01 13:20:30+03:00", dt)
}

// Ported from Django: tests/timezones/tests.py::SerializationTests.test_aware_datetime_in_other_timezone
func TestTimezonesSerializationAwareDatetimeInOtherTimezone(t *testing.T) {
	tzSerialNairobi(t, true)
	dt := time.Date(2011, 9, 1, 17, 20, 30, 0, tzSerialICT)
	assertTzSerialization(t, dt, "2011-09-01T17:20:30+07:00", "2011-09-01T17:20:30+07:00",
		"2011-09-01 17:20:30+07:00", dt)
}

// No Django test exists: with UseTZ a value without an offset reads in the
// default time zone, as Django's get_prep_value makes a naive datetime
// aware in it when the object is saved.
func TestTimezonesSerializationNaiveValueInDefaultZone(t *testing.T) {
	tzSerialNairobi(t, true)
	models := []any{djangotest.App("timezones", &tzSerialEvent{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		data := `[{"model": "timezones.tzserialevent", "pk": null, "fields": {"dt": "2011-09-01T13:20:30"}}]`
		objs, err := collectDeserialized(context.Background(), db, "json", data)
		if err != nil {
			t.Fatal(err)
		}
		want := time.Date(2011, 9, 1, 10, 20, 30, 0, time.UTC)
		if got := objs[0].Object.(*tzSerialEvent).Dt; !got.Equal(want) {
			t.Errorf("dt = %v, want %v", got, want)
		}
	})
}
