package forms

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/internal/duration"
	"github.com/oliverhaas/djangogo/timezone"
)

// strftimeLayouts maps the strftime directives a form uses to Go layout
// elements. The numeric elements are the unpadded ones, which parse both "5"
// and "05" as strptime does; formatting pads them where strftime would.
var strftimeLayouts = map[byte]string{
	'Y': "2006", 'y': "06", 'm': "01", 'd': "02", 'H': "15", 'I': "03", 'M': "04", 'S': "05",
	'f': "000000", 'b': "Jan", 'B': "January", 'a': "Mon", 'A': "Monday", 'p': "PM",
	'z': "-0700", 'Z': "MST", '%': "%",
}

// goLayout converts a strftime format to a Go layout. A format without "%" is
// taken to be a Go layout already.
func goLayout(format string) string {
	if !strings.Contains(format, "%") {
		return format
	}
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		if layout, ok := strftimeLayouts[format[i]]; ok {
			b.WriteString(layout)
		} else {
			b.WriteString("%" + string(format[i]))
		}
	}
	return b.String()
}

// parseLayout is goLayout for parsing: the padded numeric elements become the
// unpadded ones, so that "1/2/2006" parses under "%m/%d/%Y" and "2:30 PM"
// under "%I:%M %p", as strptime allows.
func parseLayout(format string) string {
	layout := goLayout(format)
	if !strings.Contains(format, "%") {
		return layout
	}
	// ".999999" takes any number of fractional digits, as %f takes one to six.
	return strings.NewReplacer("01", "1", "02", "2", "03", "3", "15", "15", "04", "4", "05", "5", "2006", "2006",
		"000000", "999999").Replace(layout)
}

// Default input formats, Django's DATE_INPUT_FORMATS, TIME_INPUT_FORMATS and
// DATETIME_INPUT_FORMATS for the "en" locale. Fractional seconds need no
// format of their own: Go parses them after any seconds element.
var (
	dateInputFormats = []string{
		"%Y-%m-%d", "%m/%d/%Y", "%m/%d/%y", "%b %d %Y", "%b %d, %Y", "%d %b %Y", "%d %b, %Y",
		"%B %d %Y", "%B %d, %Y", "%d %B %Y", "%d %B, %Y",
	}
	timeInputFormats = []string{"%H:%M:%S", "%H:%M"}
	// A DateTimeField also accepts the date formats, as Django's
	// DateTimeFormatsIterator yields both lists.
	dateTimeInputFormats = append([]string{
		"%Y-%m-%d %H:%M:%S", "%Y-%m-%d %H:%M", "%m/%d/%Y %H:%M:%S", "%m/%d/%Y %H:%M",
		"%m/%d/%y %H:%M:%S", "%m/%d/%y %H:%M",
	}, dateInputFormats...)
	// isoDateTimeRE is Django's datetime_re, extended by the date-only form
	// that Python's datetime.fromisoformat accepts.
	isoDateTimeRE = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})(?:[T ](\d{1,2}):(\d{1,2})` +
		`(?::(\d{1,2})(?:[.,](\d{1,6})\d{0,6})?)?\s*(Z|[+-]\d{2}(?::?\d{2})?)?)?$`)
)

// parseISODateTime parses an ISO 8601 date and time, Django's parse_datetime.
// A value without an offset is read as UTC; offset reports whether it has
// one.
func parseISODateTime(s string) (t time.Time, offset, ok bool) {
	m := isoDateTimeRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false, false
	}
	num := func(i int) int {
		n, _ := strconv.Atoi(m[i])
		return n
	}
	nanos := 0
	if m[7] != "" {
		nanos, _ = strconv.Atoi((m[7] + "00000000")[:9])
	}
	loc := time.UTC
	if tz := m[8]; tz != "" && tz != "Z" {
		digits := strings.ReplaceAll(tz[1:], ":", "")
		hours, _ := strconv.Atoi(digits[:2])
		minutes := 0
		if len(digits) == 4 {
			minutes, _ = strconv.Atoi(digits[2:])
		}
		offset := hours*3600 + minutes*60
		if tz[0] == '-' {
			offset = -offset
		}
		loc = time.FixedZone("", offset)
	}
	year, month, day, hour, minute, second := num(1), num(2), num(3), num(4), num(5), num(6)
	t = time.Date(year, time.Month(month), day, hour, minute, second, nanos, loc)
	// time.Date normalizes out-of-range parts (February 30 becomes March 2);
	// Python rejects them.
	if t.Month() != time.Month(month) || t.Day() != day || t.Hour() != hour || t.Minute() != minute ||
		t.Second() != second {
		return time.Time{}, false, false
	}
	return t, m[8] != "", true
}

// parseTemporal tries each format in turn and returns the first time that
// parses, in UTC unless the value carries an offset.
func parseTemporal(s string, formats []string) (time.Time, bool) {
	t, _, ok := parseTemporalOffset(s, formats)
	return t, ok
}

// parseTemporalOffset is parseTemporal that also reports whether the format
// that parsed s reads an offset or a zone, %z or %Z.
func parseTemporalOffset(s string, formats []string) (t time.Time, offset, ok bool) {
	for _, format := range formats {
		if t, err := time.Parse(parseLayout(format), s); err == nil {
			return t, strings.Contains(format, "%z") || strings.Contains(format, "%Z"), true
		}
	}
	return time.Time{}, false, false
}

// zoned is the time zone part of the date and time fields: the current time
// zone of the context of the form reads a value without an offset and shows
// a time. Without timezone UseTZ the zone is UTC.
type zoned struct {
	ctx context.Context
}

// location returns the current time zone of the field.
func (z zoned) location() *time.Location {
	if !timezone.CurrentConfig().UseTZ {
		return time.UTC
	}
	ctx := z.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return timezone.Current(ctx)
}

// fromCurrentZone returns the time that the clock time of t names in the
// current time zone, Django's from_current_timezone. A clock time that a
// change to daylight saving time skips or repeats is an error. Without
// timezone UseTZ t stays as it is.
func (z zoned) fromCurrentZone(t time.Time) (time.Time, error) {
	if !timezone.CurrentConfig().UseTZ {
		return t, nil
	}
	loc := z.location()
	aware := timezone.MakeAware(t, loc)
	if ambiguousOrImaginary(t, aware) {
		return time.Time{}, NewValidationError("%(datetime)s couldn’t be interpreted in time zone "+
			"%(current_timezone)s; it may be ambiguous or it may not exist.", "ambiguous_timezone",
			map[string]any{"datetime": formatDateTime(t), "current_timezone": timezone.Name(loc)})
	}
	return aware, nil
}

// toCurrentZone returns a time.Time in the current time zone, Django's
// to_current_timezone, and any other value unchanged.
func (z zoned) toCurrentZone(value any) any {
	if t, ok := value.(time.Time); ok {
		return t.In(z.location())
	}
	return value
}

// ambiguousOrImaginary reports whether the clock time of wall names no time or
// two times in the location of aware, the time that time.Date gave for it.
func ambiguousOrImaginary(wall, aware time.Time) bool {
	if !sameClock(wall, aware) {
		return true
	}
	_, offset := aware.Zone()
	for _, probe := range [...]time.Time{aware.Add(-24 * time.Hour), aware.Add(24 * time.Hour)} {
		_, other := probe.Zone()
		if other == offset {
			continue
		}
		at := wall.Add(-time.Duration(other) * time.Second).In(aware.Location())
		if sameClock(wall, at) {
			return true
		}
	}
	return false
}

// sameClock reports whether a and b show the same date and clock time, each
// in its own location.
func sameClock(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	ah, amin, as := a.Clock()
	bh, bmin, bs := b.Clock()
	return ay == by && am == bm && ad == bd && ah == bh && amin == bmin && as == bs &&
		a.Nanosecond() == b.Nanosecond()
}

// formatDateTime renders t as Python's str(datetime) does.
func formatDateTime(t time.Time) string {
	layout := "2006-01-02 15:04:05"
	if t.Nanosecond() != 0 {
		layout += ".000000"
	}
	if t.Location() != time.UTC {
		layout += "-07:00"
	}
	return t.Format(layout)
}

// temporalField is the common part of the date and time fields.
type temporalField struct {
	BaseField
	// InputFormats are the accepted layouts, tried in order.
	InputFormats []string
}

// parse converts a submitted value with the field's formats.
func (f *temporalField) parse(value any) (any, error) {
	if isEmpty(value) {
		return nil, nil
	}
	if t, ok := value.(time.Time); ok {
		return t, nil
	}
	if t, ok := parseTemporal(strings.TrimSpace(pyString(value)), f.InputFormats); ok {
		return t, nil
	}
	return nil, f.Error("invalid")
}

// temporalValidators returns the validators of the min and max options.
func temporalValidators(o *fieldOptions) []Validator {
	var out []Validator
	if o.maxValue != nil {
		out = append(out, MaxValueValidator(o.maxValue))
	}
	if o.minValue != nil {
		out = append(out, MinValueValidator(o.minValue))
	}
	return out
}

// formatsOr returns the configured input formats or the defaults.
func formatsOr(o *fieldOptions, defaults []string) []string {
	if len(o.inputFormats) > 0 {
		return o.inputFormats
	}
	return defaults
}

// DateField is a date field; its cleaned value is a time.Time at midnight UTC,
// or nil when empty.
type DateField struct {
	temporalField
}

// NewDateField returns a DateField. It reads the options InputFormats,
// MinValue and MaxValue beside the common ones.
func NewDateField(opts ...FieldOption) *DateField {
	o := collectOptions(opts)
	f := &DateField{}
	f.InputFormats = formatsOr(o, dateInputFormats)
	f.init(f, DateInput{}, map[string]string{"invalid": "Enter a valid date."}, o)
	f.Validators = append(temporalValidators(o), f.Validators...)
	return f
}

// ToGo parses a date; the time of day of a time.Time is dropped.
func (f *DateField) ToGo(value any) (any, error) {
	v, err := f.parse(value)
	if t, ok := v.(time.Time); ok {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	return v, err
}

// TimeField is a time-of-day field; its cleaned value is a time.Time on
// January 1 of year 0 in UTC, or nil when empty.
type TimeField struct {
	temporalField
}

// NewTimeField returns a TimeField. It reads the option InputFormats beside
// the common ones.
func NewTimeField(opts ...FieldOption) *TimeField {
	o := collectOptions(opts)
	f := &TimeField{}
	f.InputFormats = formatsOr(o, timeInputFormats)
	f.init(f, TimeInput{}, map[string]string{"invalid": "Enter a valid time."}, o)
	return f
}

// ToGo parses a time of day; the date of a time.Time is dropped.
func (f *TimeField) ToGo(value any) (any, error) {
	v, err := f.parse(value)
	if t, ok := v.(time.Time); ok {
		return time.Date(0, 1, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC), nil
	}
	return v, err
}

// DateTimeField is a date and time field; its cleaned value is a time.Time, or
// nil when empty. A value without an offset is read in the current time zone
// of the context of the form, and a time shows in it. Without timezone UseTZ
// the zone is UTC.
type DateTimeField struct {
	temporalField
	zoned
}

// NewDateTimeField returns a DateTimeField. It reads the options InputFormats,
// MinValue and MaxValue beside the common ones.
func NewDateTimeField(opts ...FieldOption) *DateTimeField {
	o := collectOptions(opts)
	f := &DateTimeField{}
	f.InputFormats = formatsOr(o, dateTimeInputFormats)
	f.init(f, DateTimeInput{}, map[string]string{"invalid": "Enter a valid date/time."}, o)
	f.Validators = append(temporalValidators(o), f.Validators...)
	return f
}

// WithContext implements ContextField: it returns a copy whose current time
// zone is the one of ctx.
func (f *DateTimeField) WithContext(ctx context.Context) (Field, error) {
	clone := *f
	clone.self = &clone
	clone.ctx = ctx
	return &clone, nil
}

// PrepareValue shows a time.Time in the current time zone, Django's
// to_current_timezone.
func (f *DateTimeField) PrepareValue(value any) any { return f.toCurrentZone(value) }

// ToGo parses a date and time. ISO 8601 is tried first, as the values of a
// datetime-local input and of an API client have that form. A time.Time is
// kept as it is.
func (f *DateTimeField) ToGo(value any) (any, error) {
	if isEmpty(value) {
		return nil, nil
	}
	if t, ok := value.(time.Time); ok {
		return t, nil
	}
	s := strings.TrimSpace(pyString(value))
	t, offset, ok := parseISODateTime(s)
	if !ok {
		t, offset, ok = parseTemporalOffset(s, f.InputFormats)
	}
	if !ok {
		return nil, f.Error("invalid")
	}
	if offset {
		return t, nil
	}
	return f.fromCurrentZone(t)
}

// DurationField is a duration field; its cleaned value is a time.Duration, or
// nil when empty. It accepts Django's format "[days] [[hours:]minutes:]seconds"
// and ISO 8601 durations such as "P1DT2H".
type DurationField struct {
	BaseField
}

// NewDurationField returns a DurationField.
func NewDurationField(opts ...FieldOption) *DurationField {
	f := &DurationField{}
	f.init(f, TextInput{}, map[string]string{
		"invalid":  "Enter a valid duration.",
		"overflow": "The number of days must be between %(min_days)s and %(max_days)s.",
	}, collectOptions(opts))
	return f
}

// PrepareValue formats a time.Duration for display.
func (f *DurationField) PrepareValue(value any) any {
	if d, ok := value.(time.Duration); ok {
		return duration.String(d)
	}
	return value
}

// ToGo parses a duration.
func (f *DurationField) ToGo(value any) (any, error) {
	if isEmpty(value) {
		return nil, nil
	}
	if d, ok := value.(time.Duration); ok {
		return d, nil
	}
	d, ok, overflow := duration.Parse(strings.TrimSpace(pyString(value)))
	switch {
	case overflow:
		maxDays := int64(time.Duration(math.MaxInt64) / (24 * time.Hour))
		return nil, f.Error("overflow", map[string]any{"min_days": -maxDays, "max_days": maxDays})
	case !ok:
		return nil, f.Error("invalid")
	}
	return d, nil
}
