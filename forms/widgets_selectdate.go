package forms

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Months are the options of the month select of a SelectDateWidget, Django's
// django.utils.dates.MONTHS.
var Months = []Choice{
	{Value: "1", Label: "January"},
	{Value: "2", Label: "February"},
	{Value: "3", Label: "March"},
	{Value: "4", Label: "April"},
	{Value: "5", Label: "May"},
	{Value: "6", Label: "June"},
	{Value: "7", Label: "July"},
	{Value: "8", Label: "August"},
	{Value: "9", Label: "September"},
	{Value: "10", Label: "October"},
	{Value: "11", Label: "November"},
	{Value: "12", Label: "December"},
}

// selectDateRE matches a date that SelectDateWidget shows, Django's
// SelectDateWidget.date_re: a zero stands for a part that is not selected.
var selectDateRE = regexp.MustCompile(`^(\d{4}|0)-(\d\d?)-(\d\d?)$`)

// SelectDateWidget renders a date as three <select> boxes for the month, the
// day and the year, Django's SelectDateWidget. The selects are named
// <name>_year, <name>_month and <name>_day and have the ids id_<name>_year,
// id_<name>_month and id_<name>_day. An optional field gets an empty option
// in each select.
type SelectDateWidget struct {
	widgetDefaults
	// Attrs are the HTML attributes of the three selects.
	Attrs Attrs
	// Years are the options of the year select; empty means the current
	// year and the nine years after it.
	Years []int
	// Months are the options of the month select; nil means Months.
	Months []Choice
	// EmptyLabel is the label of the empty options, "---" when empty.
	EmptyLabel string
	// EmptyLabels are the labels of the empty options of the year, the month
	// and the day select, Django's empty_label tuple. A label that is set
	// replaces EmptyLabel for its select.
	EmptyLabels [3]string
	// DateFormat is a date format of Django's date filter whose year, month
	// and day characters give the order of the selects; empty means
	// DATE_FORMAT, "N j, Y". The order replaces the one of a locale.
	DateFormat string
	// InputFormat is the strftime format of the date that ValueFromData
	// returns and that FormatValue reads, Django's first DATE_INPUT_FORMATS;
	// empty means "%Y-%m-%d". A DateField parses the date when the format is
	// among its InputFormats.
	InputFormat string
	// IsRequired leaves out the empty options. A bound field sets it from
	// its field, Django's is_required.
	IsRequired bool
}

// Render implements Widget.
func (w SelectDateWidget) Render(name string, value any, attrs Attrs) string {
	final := mergeAttrs(w.Attrs, attrs)
	year, month, day := w.FormatValue(value)
	var b strings.Builder
	for _, part := range w.order() {
		var choices []Choice
		var selected int
		switch part {
		case "year":
			for _, y := range w.years() {
				s := strconv.Itoa(y)
				choices = append(choices, Choice{Value: s, Label: s})
			}
			selected = year
		case "month":
			choices = w.Months
			if choices == nil {
				choices = Months
			}
			selected = month
		default:
			for d := 1; d <= 31; d++ {
				s := strconv.Itoa(d)
				choices = append(choices, Choice{Value: s, Label: s})
			}
			selected = day
		}
		if !w.IsRequired {
			choices = append([]Choice{{Value: "", Label: w.emptyLabel(part)}}, choices...)
		}
		var v any = ""
		if selected != 0 {
			v = strconv.Itoa(selected)
		}
		subName := name + "_" + part
		b.WriteString(renderSelect(subName, choices, v, false, nil, final, Attrs{"id": "id_" + subName}))
	}
	return b.String()
}

// years returns the options of the year select.
func (w SelectDateWidget) years() []int {
	if len(w.Years) > 0 {
		return w.Years
	}
	this := time.Now().Year()
	out := make([]int, 10)
	for i := range out {
		out[i] = this + i
	}
	return out
}

// emptyLabel returns the label of the empty option of the select of part.
func (w SelectDateWidget) emptyLabel(part string) string {
	i := map[string]int{"year": 0, "month": 1, "day": 2}[part]
	switch {
	case w.EmptyLabels[i] != "":
		return w.EmptyLabels[i]
	case w.EmptyLabel != "":
		return w.EmptyLabel
	default:
		return "---"
	}
}

// order returns "year", "month" and "day" in the order of the date format,
// Django's SelectDateWidget._parse_date_fmt.
func (w SelectDateWidget) order() []string {
	format := w.DateFormat
	if format == "" {
		format = "N j, Y"
	}
	var out []string
	escaped := false
	for _, c := range format {
		switch {
		case escaped:
			escaped = false
		case c == '\\':
			escaped = true
		case strings.ContainsRune("Yy", c):
			out = append(out, "year")
		case strings.ContainsRune("bEFMmNn", c):
			out = append(out, "month")
		case strings.ContainsRune("dj", c):
			out = append(out, "day")
		}
	}
	return out
}

// FormatValue returns the year, the month and the day that the selects show
// for value, Django's SelectDateWidget.format_value: the parts of a
// time.Time, of a string "YYYY-M-D" whose parts are numbers, so that an
// invalid date such as February 31 shows as submitted, or of a string in
// InputFormat. A zero part, and every part of any other value, shows the
// empty option.
func (w SelectDateWidget) FormatValue(value any) (year, month, day int) {
	switch v := value.(type) {
	case time.Time:
		return v.Year(), int(v.Month()), v.Day()
	case string:
		if m := selectDateRE.FindStringSubmatch(v); m != nil {
			year, _ = strconv.Atoi(m[1])
			month, _ = strconv.Atoi(m[2])
			day, _ = strconv.Atoi(m[3])
			return year, month, day
		}
		if t, err := time.Parse(parseLayout(w.inputFormat()), v); err == nil {
			return t.Year(), int(t.Month()), t.Day()
		}
	}
	return 0, 0, 0
}

// inputFormat returns InputFormat or its default.
func (w SelectDateWidget) inputFormat() string {
	if w.InputFormat == "" {
		return "%Y-%m-%d"
	}
	return w.InputFormat
}

// ValueFromData returns the date that the three selects submitted in
// InputFormat, nil when all three are empty, and the value submitted under
// name itself when one of them is missing, such as from a hidden input. An
// invalid date comes back as "<year>-<month>-<day>" with 0 for an empty
// part, and a part too large for a date as "0-0-0", so that DateField
// rejects it.
func (w SelectDateWidget) ValueFromData(data url.Values, name string) any {
	y, m, d := lastValue(data, name+"_year"), lastValue(data, name+"_month"), lastValue(data, name+"_day")
	if y == "" && m == "" && d == "" {
		return nil
	}
	if y == nil || m == nil || d == nil {
		return lastValue(data, name)
	}
	parts := [3]string{y.(string), m.(string), d.(string)}
	var nums [3]int
	overflow := false
	for i, s := range parts {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		if errors.Is(err, strconv.ErrRange) {
			overflow = true
			continue
		}
		if err != nil {
			return pseudoISODate(parts)
		}
		nums[i] = int(n)
	}
	if overflow {
		return "0-0-0"
	}
	year, month, day := nums[0], nums[1], nums[2]
	if year < 1 || year > 9999 || month < 1 || month > 12 || day < 1 ||
		day > time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return pseudoISODate(parts)
	}
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Format(goLayout(w.inputFormat()))
}

// pseudoISODate joins the submitted parts of a date with "-", with 0 for an
// empty part.
func pseudoISODate(parts [3]string) string {
	for i, s := range parts {
		if s == "" {
			parts[i] = "0"
		}
	}
	return strings.Join(parts[:], "-")
}

// ValueOmittedFromData reports whether the data holds none of the three
// selects.
func (SelectDateWidget) ValueOmittedFromData(data url.Values, name string) bool {
	for _, part := range []string{"year", "month", "day"} {
		if _, ok := data[name+"_"+part]; ok {
			return false
		}
	}
	return true
}

// IDForLabel returns the id of the first select, or "" for an empty id.
func (w SelectDateWidget) IDForLabel(id string) string {
	if id == "" {
		return ""
	}
	if order := w.order(); len(order) > 0 {
		return id + "_" + order[0]
	}
	return id + "_month"
}

// UseFieldset reports true: the three selects belong in a <fieldset>.
func (SelectDateWidget) UseFieldset() bool { return true }

// Attributes implements Widget.
func (w SelectDateWidget) Attributes() Attrs { return w.Attrs }

// WithFieldState implements FieldStateWidget: IsRequired from the field.
func (w SelectDateWidget) WithFieldState(required bool, _ url.Values, _ string) Widget {
	w.IsRequired = required
	return w
}
