package orm

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/netip"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/oliverhaas/djangogo/internal/duration"
	"github.com/oliverhaas/djangogo/timezone"
	"github.com/oliverhaas/djangogo/validators"
)

// ToPython converts value, such as a string from the command line or a value
// decoded from JSON, to the Go value of f (Django's Field.to_python). A value
// that does not convert gives a *ValidationError with Django's message. A
// foreign key or one-to-one field converts as the field it refers to, and a
// many-to-many field returns value unchanged. A field of a custom value type
// returns a value of its type.
func (f *Field) ToPython(value any) (any, error) {
	if f.Rel != nil {
		if f.Rel.Kind == RelM2M {
			return value, nil
		}
		if key := f.Rel.TargetKey(); key != nil {
			return key.ToPython(value)
		}
	}
	if f.custom != nil {
		return customToPython(f, value)
	}
	return toPythonKind(f, value)
}

// toPythonKind is ToPython of f, a field that is no relation, by its kind.
func toPythonKind(f *Field, value any) (any, error) {
	switch f.Kind {
	case KindAuto, KindInt, KindSmallInt, KindBigInt,
		KindPositiveSmallInt, KindPositiveInt, KindPositiveBigInt:
		return toPythonInteger(f, value)
	case KindFloat:
		return toPythonFloat(f, value)
	case KindDecimal:
		return toPythonDecimal(f, value)
	case KindBool:
		return toPythonBool(f, value)
	case KindChar, KindText, KindSlug, KindEmail, KindURL, KindFilePath:
		return toPythonChar(value)
	case KindDate:
		return toPythonDate(f, value)
	case KindDateTime:
		return toPythonDateTime(f, value)
	case KindTime:
		return toPythonTime(f, value)
	case KindDuration:
		return toPythonDuration(f, value)
	case KindUUID:
		return toPythonUUID(f, value)
	case KindBinary:
		return toPythonBinary(value)
	case KindGenericIPAddress:
		return toPythonIP(f, value)
	default:
		return value, nil
	}
}

func fieldInvalidError(f *Field, code, fallbackMsg string, value any) error {
	msg := fallbackMsg
	if f != nil {
		if custom := f.ErrorMessage(code); custom != "" {
			msg = custom
		}
	}
	return NewValidationError(msg, code, map[string]any{"value": value})
}

// toPythonInteger implements IntegerField.to_python.
func toPythonInteger(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	const invalidMsg = "“%(value)s” value must be an integer."
	switch v := value.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case uint:
		if uint64(v) > math.MaxInt64 {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
		}
		return int64(v), nil
	case uint64:
		if v > math.MaxInt64 {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
		}
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case bool:
		if v {
			return int64(1), nil
		}
		return int64(0), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v < float64(math.MinInt64) || v >= float64(math.MaxInt64) {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
		}
		return int64(v), nil
	case json.Number:
		if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return n, nil
		}
		if fl, err := strconv.ParseFloat(string(v), 64); err == nil && !math.IsNaN(fl) && !math.IsInf(fl, 0) && fl >= float64(math.MinInt64) && fl < float64(math.MaxInt64) {
			return int64(fl), nil
		}
		return nil, fieldInvalidError(f, "invalid", invalidMsg, string(v))
	case string:
		if n, ok := parsePyInt(v); ok {
			return n, nil
		}
		return nil, fieldInvalidError(f, "invalid", invalidMsg, v)
	default:
		return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
	}
}

// parsePyInt parses s according to Python's int(s) rules (optional whitespace,
// optional sign, Unicode decimal digits, single underscores between digits).
func parsePyInt(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	var b strings.Builder
	prevDigit := false
	for i, r := range s {
		switch {
		case i == 0 && (r == '+' || r == '-'):
			b.WriteRune(r)
		case r == '_' && prevDigit:
			prevDigit = false
		case unicode.Is(unicode.Nd, r):
			b.WriteByte(byte('0' + unicodeDigitValue(r)))
			prevDigit = true
		default:
			return 0, false
		}
	}
	if !prevDigit {
		return 0, false
	}
	n, err := strconv.ParseInt(b.String(), 10, 64)
	return n, err == nil
}

// unicodeDigitValue returns the numeric value (0..9) of a Unicode decimal digit.
func unicodeDigitValue(r rune) int {
	for _, rng := range unicode.Nd.R16 {
		if lo, hi := rune(rng.Lo), rune(rng.Hi); r >= lo && r <= hi {
			return int(r-lo) % 10
		}
	}
	for _, rng := range unicode.Nd.R32 {
		if lo, hi := rune(rng.Lo), rune(rng.Hi); r >= lo && r <= hi {
			return int(r-lo) % 10
		}
	}
	return 0
}

// toPythonFloat implements FloatField.to_python.
func toPythonFloat(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	const invalidMsg = "“%(value)s” value must be a float."
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		fl, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return fl, nil
	case int64:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case int16:
		return float64(v), nil
	case int8:
		return float64(v), nil
	case uint, uint64, uint32, uint16, uint8:
		fl, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
		return fl, nil
	case json.Number:
		fl, err := strconv.ParseFloat(string(v), 64)
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, string(v))
		}
		return fl, nil
	case string:
		fl, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, v)
		}
		return fl, nil
	default:
		return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
	}
}

// toPythonDecimal implements DecimalField.to_python.
func toPythonDecimal(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	const invalidMsg = "“%(value)s” value must be a decimal number."
	switch v := value.(type) {
	case Decimal:
		return v, nil
	case string:
		d, err := ParseDecimal(v)
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, v)
		}
		return d, nil
	case json.Number:
		d, err := ParseDecimal(string(v))
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, string(v))
		}
		return d, nil
	case int64:
		return DecimalFromInt(v), nil
	case int:
		return DecimalFromInt(int64(v)), nil
	case int32:
		return DecimalFromInt(int64(v)), nil
	case int16:
		return DecimalFromInt(int64(v)), nil
	case int8:
		return DecimalFromInt(int64(v)), nil
	case float64, float32:
		// Round to max_digits significant digits, as Django's
		// DecimalField.context does; without max_digits, to Python's
		// default of 28.
		fl := reflect.ValueOf(v).Float()
		prec := 28
		if f != nil && f.MaxDigits > 0 {
			prec = f.MaxDigits
		}
		d, err := decimalFromFloatPrec(fl, prec)
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", invalidMsg, v)
		}
		return d, nil
	default:
		return nil, fieldInvalidError(f, "invalid", invalidMsg, value)
	}
}

// toPythonBool implements BooleanField.to_python.
func toPythonBool(f *Field, value any) (any, error) {
	nullable := f != nil && f.Null
	if nullable && (value == nil || value == "") {
		return nil, nil
	}
	if !nullable && value == nil {
		return nil, nil
	}
	switch v := value.(type) {
	case bool:
		return v, nil
	case int, int64, int32, int16, int8:
		n := reflect.ValueOf(v).Int()
		if n == 1 {
			return true, nil
		}
		if n == 0 {
			return false, nil
		}
	case json.Number:
		switch string(v) {
		case "1":
			return true, nil
		case "0":
			return false, nil
		}
	case string:
		switch v {
		case "t", "True", "1":
			return true, nil
		case "f", "False", "0":
			return false, nil
		}
	}
	if nullable {
		return nil, fieldInvalidError(f, "invalid_nullable", "“%(value)s” value must be either True, False, or None.", value)
	}
	return nil, fieldInvalidError(f, "invalid", "“%(value)s” value must be either True or False.", value)
}

// toPythonChar implements CharField.to_python and TextField.to_python.
func toPythonChar(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if s, ok := value.(string); ok {
		return s, nil
	}
	return validators.PyString(value), nil
}

var (
	dateRE     = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	timeRE     = regexp.MustCompile(`^(\d{1,2}):(\d{1,2})(?::(\d{1,2})(?:[.,](\d{1,6})\d{0,6})?)?$`)
	dateTimeRE = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})[T ](\d{1,2}):(\d{1,2})(?::(\d{1,2})(?:[.,](\d{1,6})\d{0,6})?)?\s*(Z|[+-]\d{2}(?::?\d{2})?)?$`)

	// isoBasicDateRE and isoTimeRE are the forms of Python's
	// date.fromisoformat and time.fromisoformat that date_re and time_re do
	// not read. parse_date and parse_time try fromisoformat first.
	isoBasicDateRE = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	isoTimeRE      = regexp.MustCompile(`^(\d{2})(?:(:?)(\d{2})(?:(:?)(\d{2})(?:[.,](\d+))?)?)?(?:Z|([+-])(\d{2})(?::?(\d{2}))?)?$`)
)

// toPythonDate implements DateField.to_python.
func toPythonDate(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch v := value.(type) {
	case Date:
		return v, nil
	case time.Time:
		return dateOfTime(v), nil
	case string:
		d, wellFormatted, validDate := parseDateString(v)
		if validDate {
			return d, nil
		}
		if wellFormatted {
			return nil, fieldInvalidError(
				f,
				"invalid_date",
				"“%(value)s” value has the correct format (YYYY-MM-DD) but it is an invalid date.",
				v,
			)
		}
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid date format. It must be in YYYY-MM-DD format.",
			v,
		)
	default:
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid date format. It must be in YYYY-MM-DD format.",
			value,
		)
	}
}

// parseDateString parses s as Django's parse_date does, distinguishing format
// errors from out-of-range calendar dates. Python's date.fromisoformat, which
// parse_date tries first, also reads the basic form YYYYMMDD; an invalid
// basic date falls through to date_re, which does not match it. The ISO week
// forms of fromisoformat are not read.
func parseDateString(s string) (d Date, wellFormatted, validDate bool) {
	if m := isoBasicDateRE.FindStringSubmatch(s); m != nil {
		if basic, ok := dateOfParts(m[1], m[2], m[3]); ok {
			return basic, true, true
		}
	}
	m := dateRE.FindStringSubmatch(s)
	if m == nil {
		return Date{}, false, false
	}
	d, validDate = dateOfParts(m[1], m[2], m[3])
	return d, true, validDate
}

// dateOfParts builds the date of the year, month and day digits; ok is false
// for a date that does not exist.
func dateOfParts(y, mo, da string) (d Date, ok bool) {
	year, _ := strconv.Atoi(y)
	month, _ := strconv.Atoi(mo)
	day, _ := strconv.Atoi(da)
	if year < 1 || month < 1 || month > 12 || day < 1 || day > 31 {
		return Date{}, false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return Date{}, false
	}
	return NewDate(year, time.Month(month), day), true
}

// toPythonDateTime implements DateTimeField.to_python.
func toPythonDateTime(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case Date:
		return naiveDateTime(v.Time()), nil
	case string:
		if t, wellFormatted, validDT := parseDateTimeString(v); wellFormatted {
			if validDT {
				return t, nil
			}
			return nil, fieldInvalidError(
				f,
				"invalid_datetime",
				"“%(value)s” value has the correct format (YYYY-MM-DD HH:MM[:ss[.uuuuuu]][TZ]) but it is an invalid date/time.",
				v,
			)
		}
		if d, wellFormatted, validDate := parseDateString(v); wellFormatted {
			if validDate {
				return naiveDateTime(d.Time()), nil
			}
			return nil, fieldInvalidError(
				f,
				"invalid_date",
				"“%(value)s” value has the correct format (YYYY-MM-DD) but it is an invalid date.",
				v,
			)
		}
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid format. It must be in YYYY-MM-DD HH:MM[:ss[.uuuuuu]][TZ] format.",
			v,
		)
	default:
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid format. It must be in YYYY-MM-DD HH:MM[:ss[.uuuuuu]][TZ] format.",
			value,
		)
	}
}

// naiveDateTime returns the time that the date and the clock time of t, a
// value without an offset, name: in the default time zone with
// Settings.UseTZ, as Django's get_prep_value makes a naive datetime aware,
// and in UTC, the time zone the ORM writes, without it.
func naiveDateTime(t time.Time) time.Time {
	if !timezone.CurrentConfig().UseTZ {
		return t
	}
	return timezone.MakeAware(t, timezone.Default())
}

// parseDateTimeString parses s with Django's datetime_re, distinguishing format
// errors from out-of-range calendar or clock components. A value with an
// offset keeps it, and one without is read by naiveDateTime.
func parseDateTimeString(s string) (t time.Time, wellFormatted, validDT bool) {
	m := dateTimeRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false, false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	second := 0
	if m[6] != "" {
		second, _ = strconv.Atoi(m[6])
	}
	nanos := 0
	if m[7] != "" {
		padded := (m[7] + "000000")[:6]
		micros, _ := strconv.Atoi(padded)
		nanos = micros * 1000
	}
	if year < 1 || month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 || second > 59 {
		return time.Time{}, true, false
	}
	loc := time.UTC
	if tz := m[8]; tz != "" && tz != "Z" {
		digits := strings.ReplaceAll(tz[1:], ":", "")
		tzHours, _ := strconv.Atoi(digits[:2])
		tzMins := 0
		if len(digits) == 4 {
			tzMins, _ = strconv.Atoi(digits[2:])
		}
		if tzHours > 23 || tzMins > 59 {
			return time.Time{}, true, false
		}
		offset := tzHours*3600 + tzMins*60
		if tz[0] == '-' {
			offset = -offset
		}
		if offset != 0 {
			loc = timezone.Fixed(time.Duration(offset) * time.Second)
		}
	}
	constructed := time.Date(year, time.Month(month), day, hour, minute, second, nanos, loc)
	if constructed.Year() != year || int(constructed.Month()) != month || constructed.Day() != day {
		return time.Time{}, true, false
	}
	if m[8] == "" {
		constructed = naiveDateTime(constructed)
	}
	return constructed, true, true
}

// toPythonTime implements TimeField.to_python.
func toPythonTime(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch v := value.(type) {
	case Time:
		return v, nil
	case time.Time:
		return TimeFromTime(v), nil
	case string:
		tm, wellFormatted, validTime := parseTimeString(v)
		if validTime {
			return tm, nil
		}
		if wellFormatted {
			return nil, fieldInvalidError(
				f,
				"invalid_time",
				"“%(value)s” value has the correct format (HH:MM[:ss[.uuuuuu]]) but it is an invalid time.",
				v,
			)
		}
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid format. It must be in HH:MM[:ss[.uuuuuu]] format.",
			v,
		)
	default:
		return nil, fieldInvalidError(
			f,
			"invalid",
			"“%(value)s” value has an invalid format. It must be in HH:MM[:ss[.uuuuuu]] format.",
			value,
		)
	}
}

// parseTimeString parses s as Django's parse_time does, distinguishing format
// errors from out-of-range hour, minute, or second values. parse_time tries
// Python's time.fromisoformat first, then time_re.
func parseTimeString(s string) (tm Time, wellFormatted, validTime bool) {
	if t, ok := parseISOTime(s); ok {
		return t, true, true
	}
	m := timeRE.FindStringSubmatch(s)
	if m == nil {
		return Time{}, false, false
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	second := 0
	if m[3] != "" {
		second, _ = strconv.Atoi(m[3])
	}
	nanos := 0
	if m[4] != "" {
		padded := (m[4] + "000000")[:6]
		micros, _ := strconv.Atoi(padded)
		nanos = micros * 1000
	}
	if hour > 23 || minute > 59 || second > 59 {
		return Time{}, true, false
	}
	return NewTime(hour, minute, second, nanos), true, true
}

// parseISOTime reads s as Python's time.fromisoformat does: HH[:MM[:SS[.f]]]
// or the basic HH[MM[SS[.f]]], then an optional UTC offset, which parse_time
// drops. ok is false where fromisoformat raises ValueError, so that
// parse_time falls back to time_re.
func parseISOTime(s string) (tm Time, ok bool) {
	m := isoTimeRE.FindStringSubmatch(s)
	// The separator after the minutes matches the one after the hour.
	if m == nil || m[5] != "" && m[2] != m[4] {
		return Time{}, false
	}
	atoi := func(s string) int {
		n, _ := strconv.Atoi(s)
		return n
	}
	hour, minute, second := atoi(m[1]), atoi(m[3]), atoi(m[5])
	if hour > 23 || minute > 59 || second > 59 {
		return Time{}, false
	}
	nanos := 0
	if frac := m[6]; frac != "" {
		// fromisoformat reads the first six digits.
		nanos = atoi((frac + "000000")[:6]) * 1000
	}
	// Python's timezone takes an offset strictly between -24 and 24 hours.
	if m[7] != "" && atoi(m[8])*60+atoi(m[9]) >= 24*60 {
		return Time{}, false
	}
	return NewTime(hour, minute, second, nanos), true
}

// toPythonDuration implements DurationField.to_python.
func toPythonDuration(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if d, ok := value.(time.Duration); ok {
		return d, nil
	}
	if s, ok := value.(string); ok {
		if d, ok, overflow := duration.Parse(s); ok && !overflow {
			return d, nil
		}
	}
	return nil, fieldInvalidError(
		f,
		"invalid",
		"“%(value)s” value has an invalid format. It must be in [DD] [[HH:]MM:]ss[.uuuuuu] format.",
		value,
	)
}

// toPythonUUID implements UUIDField.to_python.
func toPythonUUID(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if u, ok := value.(UUID); ok {
		return u, nil
	}
	if u, ok, err := uuidFromInt(value); ok {
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", "“%(value)s” is not a valid UUID.", value)
		}
		return u, nil
	}
	if s, ok := value.(string); ok {
		u, err := ParseUUID(s)
		if err != nil {
			return nil, fieldInvalidError(f, "invalid", "“%(value)s” is not a valid UUID.", s)
		}
		return u, nil
	}
	return nil, fieldInvalidError(f, "invalid", "“%(value)s” is not a valid UUID.", value)
}

// toPythonBinary implements BinaryField.to_python, decoding base64 strings into
// []byte.
func toPythonBinary(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if b, ok := value.([]byte); ok {
		return b, nil
	}
	if s, ok := value.(string); ok {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	return nil, fmt.Errorf("cannot convert %T to []byte", value)
}

// toPythonIP implements GenericIPAddressField.to_python.
func toPythonIP(f *Field, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	if addr, ok := value.(netip.Addr); ok {
		return addr.String(), nil
	}
	s := strings.TrimSpace(validators.PyString(value))
	if strings.Contains(s, ":") {
		addr, err := netip.ParseAddr(s)
		if err != nil || addr.Zone() != "" || !addr.Is6() {
			return nil, fieldInvalidError(f, "invalid", "This is not a valid IPv6 address.", s)
		}
		if addr.Is4In6() {
			if f != nil && f.UnpackIPv4 {
				return addr.Unmap().String(), nil
			}
			return "::ffff:" + addr.Unmap().String(), nil
		}
		return addr.String(), nil
	}
	return s, nil
}
