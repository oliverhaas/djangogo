package orm

import (
	"fmt"
	"time"
)

// ConnectionTimeZoneDialect is an optional capability of a Dialect of a
// database without time zones, such as SQLite: a datetime is stored as its
// wall time in the time zone of the connection, without an offset, and read
// back in that zone, Django's DATABASES TIME_ZONE and the timezone of a
// DatabaseWrapper. A nil or UTC zone keeps the default: a datetime is
// written in UTC and read in UTC.
type ConnectionTimeZoneDialect interface {
	ConnectionTimeZone() *time.Location
}

// naiveDateTimeLayout is the text of a datetime without an offset, the form
// of Python's str of a naive datetime.
const naiveDateTimeLayout = "2006-01-02 15:04:05.999999999"

// connectionZone returns the zone that d stores a datetime in, or nil when d
// writes and reads UTC.
func connectionZone(d Dialect) *time.Location {
	cd, ok := d.(ConnectionTimeZoneDialect)
	if !ok {
		return nil
	}
	if loc := cd.ConnectionTimeZone(); loc != nil && loc != time.UTC {
		return loc
	}
	return nil
}

// adaptDateTime returns the parameter of datetime t, Django's
// adapt_datetimefield_value: t in UTC, or the text of its wall time in the
// zone of the connection of d.
func adaptDateTime(d Dialect, t time.Time) any {
	if loc := connectionZone(d); loc != nil {
		return t.In(loc).Format(naiveDateTimeLayout)
	}
	return t.UTC()
}

// readDateTime returns the datetime v read from d in UTC, Django's
// convert_datetimefield_value: a time without an offset, which the driver
// and parseTime return in UTC, is the wall time in the zone of the
// connection of d.
func readDateTime(d Dialect, v any) (time.Time, error) {
	var t time.Time
	switch x := v.(type) {
	case time.Time:
		t = x
	case []byte:
		p, err := parseTime(string(x))
		if err != nil {
			return t, err
		}
		t = p
	case string:
		p, err := parseTime(x)
		if err != nil {
			return t, err
		}
		t = p
	default:
		return t, fmt.Errorf("orm: cannot convert %T to a time", v)
	}
	if loc := connectionZone(d); loc != nil && t.Location() == time.UTC {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
	}
	return t.UTC(), nil
}

// convertResult converts v, read from d, as convertValue does for t, with a
// datetime read in the zone of the connection of d.
func convertResult(d Dialect, v any, t valueType) (any, error) {
	if t != typeTime || v == nil {
		return convertValue(v, t)
	}
	return readDateTime(d, v)
}
