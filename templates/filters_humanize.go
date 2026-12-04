package templates

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/flosch/pongo2/v6"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
)

// The filters of django.contrib.humanize: ordinal, intcomma, intword,
// apnumber, naturalday and naturaltime. Like every filter of this package
// they are always available, so the {% load humanize %} line of a template
// written for Django does nothing. They give the English text: the
// translations of Django's humanize app are not part of Djan-Go-Go.

// digitValue returns the value of a Unicode decimal digit (category Nd),
// which Python's int() and Decimal() read like an ASCII digit.
func digitValue(r rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	if !unicode.Is(unicode.Nd, r) {
		return 0, false
	}
	// Every range of the table holds whole runs of ten digits, each from
	// zero to nine.
	for _, rg := range unicode.Nd.R16 {
		if lo := rune(rg.Lo); r >= lo && r <= rune(rg.Hi) {
			return int(r-lo) % 10, true
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if lo := rune(rg.Lo); r >= lo && r <= rune(rg.Hi) {
			return int(r-lo) % 10, true
		}
	}
	return 0, false
}

// asciiDigits returns s with its Unicode decimal digits written as ASCII
// digits and every other character as it is.
func asciiDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if d, ok := digitValue(r); ok {
			return rune('0' + d)
		}
		return r
	}, s)
}

// pyIntRe matches the text of an integer that Python's int() reads: a sign
// and digits, with single underscores between them.
var pyIntRe = regexp.MustCompile(`^[+-]?\d(_?\d)*$`)

// pyInt converts a template value like Python's int(), without a limit on
// the size: an integer, a float or an orm.Decimal (both truncated), a boolean
// or a string that holds an integer, which can have white space around it
// and any Unicode decimal digits.
func pyInt(v *pongo2.Value) (*big.Int, bool) {
	switch d := v.Interface().(type) {
	case orm.Decimal:
		return pyIntText(d.FixedString(), true)
	case *orm.Decimal:
		if d != nil {
			return pyIntText(d.FixedString(), true)
		}
		return nil, false
	}
	switch {
	case v.IsBool():
		if v.Bool() {
			return big.NewInt(1), true
		}
		return big.NewInt(0), true
	case v.IsInteger():
		return big.NewInt(int64(v.Integer())), true
	case v.IsFloat():
		f := v.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		n, _ := big.NewFloat(f).Int(nil)
		return n, true
	case v.IsString():
		return pyIntText(v.String(), false)
	}
	return nil, false
}

// pyIntText reads the text of an integer as Python's int() does. With
// truncate, a fraction after a decimal point is dropped.
func pyIntText(s string, truncate bool) (*big.Int, bool) {
	s = asciiDigits(strings.TrimSpace(s))
	if truncate {
		s, _, _ = strings.Cut(s, ".")
	}
	if !pyIntRe.MatchString(s) {
		return nil, false
	}
	return new(big.Int).SetString(strings.ReplaceAll(s, "_", ""), 10)
}

// pyDecimalRe matches the text of a finite number that Python's Decimal()
// reads, in ASCII digits: the sign, the whole part, the fraction and the
// exponent.
var pyDecimalRe = regexp.MustCompile(`^([+-]?)(\d(?:_?\d)*)?(?:\.(\d(?:_?\d)*)?)?(?:[eE]([+-]?\d(?:_?\d)*))?$`)

// maxDecimalDigits is the most digits pyDecimalText writes out, the limit
// above which Django's number_format falls back to scientific notation.
const maxDecimalDigits = 200

// pyDecimalText returns the number in s as Python's "{:f}".format(Decimal(s))
// writes it: the digits of the exponent written out ("1.5e3" is "1500"),
// leading zeros dropped and trailing ones kept ("007.10" is "7.10").
func pyDecimalText(s string) (string, bool) {
	m := pyDecimalRe.FindStringSubmatch(asciiDigits(strings.TrimSpace(s)))
	if m == nil || (m[2] == "" && m[3] == "") {
		return "", false
	}
	sign, frac := m[1], strings.ReplaceAll(m[3], "_", "")
	if sign == "+" {
		sign = ""
	}
	exp := 0
	if m[4] != "" {
		e, err := strconv.Atoi(strings.ReplaceAll(m[4], "_", ""))
		if err != nil {
			return "", false
		}
		exp = e
	}
	exp -= len(frac)
	coef := strings.TrimLeft(strings.ReplaceAll(m[2], "_", "")+frac, "0")
	if coef == "" {
		coef = "0"
	}
	if max(exp, -exp)+len(coef) > maxDecimalDigits {
		return "", false
	}
	switch point := len(coef) + exp; {
	case exp >= 0:
		return sign + coef + strings.Repeat("0", exp), true
	case point > 0:
		return sign + coef[:point] + "." + coef[point:], true
	default:
		return sign + "0." + strings.Repeat("0", -point) + coef, true
	}
}

// intcommaNumber returns the number Django's intcomma formats, in plain
// decimal digits: an integer, a float as Python's str() writes it, an
// orm.Decimal, a boolean as 1 or 0, or a string that Python's Decimal()
// reads.
func intcommaNumber(v *pongo2.Value) (string, bool) {
	switch d := v.Interface().(type) {
	case orm.Decimal:
		return d.FixedString(), true
	case *orm.Decimal:
		if d != nil {
			return d.FixedString(), true
		}
		return "", false
	}
	switch {
	case v.IsBool():
		if v.Bool() {
			return "1", true
		}
		return "0", true
	case v.IsInteger():
		return strconv.Itoa(v.Integer()), true
	case v.IsFloat():
		if s, ok := nonFinite(v); ok {
			return s, true
		}
		f := v.Float()
		s := strconv.FormatFloat(f, 'f', -1, 64)
		// Python writes a whole float below 1e16 with ".0" ("100.0") and a
		// larger one in scientific notation, which Django writes out.
		if !strings.Contains(s, ".") && math.Abs(f) < 1e16 {
			s += ".0"
		}
		return s, true
	case v.IsString():
		return pyDecimalText(v.String())
	}
	return "", false
}

// leadingIntRe matches the integer at the start of a text, which intcomma
// groups in a value that is no number.
var leadingIntRe = regexp.MustCompile(`^-?\p{Nd}+`)

// groupRunes inserts a comma between every three characters of digits,
// counted from the right.
func groupRunes(digits string) string {
	runes := []rune(digits)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 && (len(runes)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// filterIntcomma implements humanize's intcomma: a number with a comma
// between every three digits before the decimal point ("4,500,000.25"). A
// string is read as Python's Decimal() reads it, so it can use any Unicode
// decimal digits. For another value, the integer its text starts with is
// grouped and the rest is kept ("12,345 apples").
func filterIntcomma(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	if number, ok := intcommaNumber(in); ok {
		sign := ""
		if strings.HasPrefix(number, "-") {
			sign, number = "-", number[1:]
		}
		whole, frac, hasFrac := strings.Cut(number, ".")
		out := sign + groupRunes(whole)
		if hasFrac {
			out += "." + frac
		}
		return pongo2.AsSafeValue(out), nil
	}
	text := in.String()
	loc := leadingIntRe.FindStringIndex(text)
	if loc == nil {
		return pongo2.AsValue(text), nil
	}
	prefix := text[:loc[1]]
	sign := ""
	if strings.HasPrefix(prefix, "-") {
		sign, prefix = "-", prefix[1:]
	}
	return pongo2.AsValue(sign + groupRunes(prefix) + text[loc[1]:]), nil
}

// filterOrdinal implements humanize's ordinal: an integer that is not
// negative with its English ordinal suffix ("1st", "2nd", "11th"). A negative
// integer is given back as it is, and so is a value that is no integer.
func filterOrdinal(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	n, ok := pyInt(in)
	if !ok {
		return in, nil
	}
	if n.Sign() < 0 {
		return pongo2.AsValue(n.String()), nil
	}
	suffix := "th"
	if rem := new(big.Int).Mod(n, big.NewInt(100)).Int64(); rem < 11 || rem > 13 {
		switch rem % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return pongo2.AsSafeValue(n.String() + suffix), nil
}

// intwordUnits are the units of intword with the power of ten they stand
// for, smallest first.
var intwordUnits = [...]struct {
	exponent int64
	name     string
}{
	{6, "million"},
	{9, "billion"},
	{12, "trillion"},
	{15, "quadrillion"},
	{18, "quintillion"},
	{21, "sextillion"},
	{24, "septillion"},
	{27, "octillion"},
	{30, "nonillion"},
	{33, "decillion"},
	{100, "googol"},
}

// filterIntword implements humanize's intword: an integer of a million or
// more in words, with one decimal place ("1.2 million", "3.5 sextillion").
// A smaller integer, and one of a thousand googol or more, is given as its
// digits; a value that is no integer is given back as it is.
func filterIntword(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	n, ok := pyInt(in)
	if !ok {
		return in, nil
	}
	abs := new(big.Int).Abs(n)
	if abs.Cmp(big.NewInt(1_000_000)) < 0 {
		return pongo2.AsValue(n.String()), nil
	}
	thousand := big.NewInt(1000)
	for _, unit := range intwordUnits {
		large := new(big.Int).Exp(big.NewInt(10), big.NewInt(unit.exponent), nil)
		if abs.Cmp(new(big.Int).Mul(large, thousand)) < 0 {
			// Django divides as Python does, into the nearest float, and
			// formats it with floatformat.
			f, _ := new(big.Rat).SetFrac(n, large).Float64()
			value, err := filterFloatformat(pongo2.AsValue(f), pongo2.AsValue(1))
			if err != nil {
				return nil, err
			}
			return pongo2.AsValue(value.String() + " " + unit.name), nil
		}
	}
	return pongo2.AsValue(n.String()), nil
}

// apNumbers are the words of apnumber for one to nine.
var apNumbers = [...]string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// filterApnumber implements humanize's apnumber: the integers from one to
// nine in words, as the Associated Press style writes them. Another integer
// is given as its digits, and a value that is no integer as it is.
func filterApnumber(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	n, ok := pyInt(in)
	if !ok {
		return in, nil
	}
	if !n.IsInt64() || n.Int64() < 1 || n.Int64() > 9 {
		return pongo2.AsValue(n.String()), nil
	}
	return pongo2.AsSafeValue(apNumbers[n.Int64()-1]), nil
}

// calendarDay returns the date of t at midnight UTC, for counting days.
func calendarDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// filterNaturalday implements humanize's naturalday: "today", "tomorrow" or
// "yesterday" for a date or a time on one of these days, and otherwise the
// date in the format of the argument or DATE_FORMAT, as the date filter
// writes it. A time is compared in the current time zone and a date in the
// default one, as Django compares them; a value that is no date is given
// back as it is.
func filterNaturalday(in, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	t, hasDate, hasTime, _, ok := asDateOrTime(in)
	if !ok || !hasDate {
		return in, nil
	}
	loc := timezone.Default()
	if hasTime {
		loc = t.Location()
	}
	day := calendarDay(t)
	switch day.Sub(calendarDay(timeNow().In(loc))) / (24 * time.Hour) {
	case 0:
		return pongo2.AsValue("today"), nil
	case 1:
		return pongo2.AsValue("tomorrow"), nil
	case -1:
		return pongo2.AsValue("yesterday"), nil
	}
	format := "DATE_FORMAT"
	if !param.IsNil() && param.String() != "" {
		format = param.String()
	}
	// Django formats the day as a date, so a time specifier is an error.
	if err := checkDateFormat(format); err != nil {
		return nil, filterError("naturalday", err)
	}
	return pongo2.AsValue(formatDateOpts(day, format, true, false, false)), nil
}

// naturalCount is one of the texts of naturaltime for a time less than a day
// away: the text for one unit and the unit for more.
type naturalCount struct {
	one, many string
}

// naturalPast and naturalFuture are the texts of naturaltime for seconds,
// minutes and hours.
var (
	naturalPast   = [...]naturalCount{{"a second ago", "seconds ago"}, {"a minute ago", "minutes ago"}, {"an hour ago", "hours ago"}}
	naturalFuture = [...]naturalCount{{"a second from now", "seconds from now"}, {"a minute from now", "minutes from now"}, {"an hour from now", "hours from now"}}
)

// naturalTime describes t relative to now as humanize's naturaltime does.
func naturalTime(t, now time.Time) string {
	past := t.Before(now)
	from, to := now, t
	if past {
		from, to = t, now
	}
	seconds := to.Unix() - from.Unix()
	if to.Nanosecond() < from.Nanosecond() {
		seconds--
	}
	if seconds >= 24*3600 {
		if past {
			return timeSince(t, now, 2) + " ago"
		}
		return timeSince(now, t, 2) + " from now"
	}
	texts := naturalFuture
	if past {
		texts = naturalPast
	}
	var text naturalCount
	count := seconds
	switch {
	case seconds == 0:
		return "now"
	case seconds < 60:
		text = texts[0]
	case seconds < 3600:
		text, count = texts[1], seconds/60
	default:
		text, count = texts[2], seconds/3600
	}
	if count == 1 {
		return text.one
	}
	return strconv.FormatInt(count, 10) + nbsp + text.many
}

// filterNaturaltime implements humanize's naturaltime: how long ago or from
// now a time is, in seconds, minutes or hours ("30 seconds ago", "an hour
// from now") for less than a day and as timesince writes it for more ("1
// day, 2 hours ago"). A date counts from midnight in the default time zone;
// a value that is no date or time is given back as it is.
func filterNaturaltime(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	t, hasDate, hasTime, _, ok := asDateOrTime(in)
	if !ok || !hasDate {
		return in, nil
	}
	if !hasTime {
		t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, timezone.Default())
	}
	return pongo2.AsValue(naturalTime(t, timeNow())), nil
}
