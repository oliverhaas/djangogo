package httpcache

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// etagMatch matches one ETag, strong or weak, as RFC 9110 Appendix A defines
// it (Django's ETAG_MATCH).
var etagMatch = regexp.MustCompile(`^((?:W/)?"[^"]*")$`)

// QuoteETag returns etag when it is a quoted ETag already. Otherwise it wraps
// etag in quotes, which makes it a strong ETag.
func QuoteETag(etag string) string {
	if etagMatch.MatchString(etag) {
		return etag
	}
	return `"` + etag + `"`
}

// ParseETags parses the ETags of an If-None-Match or an If-Match header as RFC
// 9110 defines them. It returns the quoted ETags, or ["*"] when the header
// matches every ETag. An ETag that is not valid is left out.
func ParseETags(header string) []string {
	if strings.TrimSpace(header) == "*" {
		return []string{"*"}
	}
	var etags []string
	for etag := range strings.SplitSeq(header, ",") {
		if m := etagMatch.FindStringSubmatch(strings.TrimSpace(etag)); m != nil {
			etags = append(etags, m[1])
		}
	}
	return etags
}

// HTTPDate formats t as an HTTP date (RFC 9110 Section 5.6.7), such as
// "Mon, 01 Jan 2007 01:54:21 GMT". The fraction of a second is dropped.
func HTTPDate(t time.Time) string {
	return t.UTC().Format(http.TimeFormat)
}

// The parts of the three HTTP date formats. word is Python's \w, which
// matches any Unicode letter or digit.
const (
	word      = `[\p{L}\p{N}_]`
	dateDay   = `(?P<day>[0-9]{2})`
	dateDay2  = `(?P<day>[ 0-9][0-9])`
	dateMonth = `(?P<mon>` + word + `{3})`
	dateYear  = `(?P<year>[0-9]{4})`
	dateYear2 = `(?P<year>[0-9]{2})`
	dateTime  = `(?P<hour>[0-9]{2}):(?P<min>[0-9]{2}):(?P<sec>[0-9]{2})`
)

// httpDateFormats are the three date formats RFC 9110 allows, in the order
// ParseHTTPDate tries them: RFC 1123, RFC 850 and the one of asctime.
var httpDateFormats = []*regexp.Regexp{
	regexp.MustCompile(`^` + word + `{3}, ` + dateDay + ` ` + dateMonth + ` ` + dateYear + ` ` + dateTime + ` GMT$`),
	regexp.MustCompile(`^` + word + `{6,9}, ` + dateDay + `-` + dateMonth + `-` + dateYear2 + ` ` + dateTime + ` GMT$`),
	regexp.MustCompile(`^` + word + `{3} ` + dateMonth + ` ` + dateDay2 + ` ` + dateTime + ` ` + dateYear + `$`),
}

// months are the month abbreviations of the HTTP dates, in lower case.
var months = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}

// now returns the current time. Tests replace it.
var now = time.Now

// ParseHTTPDate parses an HTTP date in any of the three formats RFC 9110
// Section 5.6.7 allows, even if only the first one is still in wide use. It
// returns the time in UTC.
//
// A two-digit year is taken from the current century, unless that puts it
// more than 50 years into the future: then it is taken from the century
// before.
func ParseHTTPDate(date string) (time.Time, error) {
	var (
		m  []string
		re *regexp.Regexp
	)
	for _, re = range httpDateFormats {
		if m = re.FindStringSubmatch(date); m != nil {
			break
		}
	}
	if m == nil {
		return time.Time{}, fmt.Errorf("%q is not in a valid HTTP date format", date)
	}
	group := func(name string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(m[re.SubexpIndex(name)]))
		return n
	}

	year := group("year")
	if year < 100 {
		currentYear := now().UTC().Year()
		currentCentury := currentYear - currentYear%100
		if year-currentYear%100 > 50 {
			// A year that appears to be more than 50 years in the future is
			// taken to be in the past.
			year += currentCentury - 100
		} else {
			year += currentCentury
		}
	}
	month := 0
	for i, name := range months {
		if strings.ToLower(m[re.SubexpIndex("mon")]) == name {
			month = i + 1
		}
	}
	day, hour, minute, sec := group("day"), group("hour"), group("min"), group("sec")
	t := time.Date(year, time.Month(month), day, hour, minute, sec, 0, time.UTC)
	if month == 0 || t.Day() != day || hour > 23 || minute > 59 || sec > 59 {
		return time.Time{}, fmt.Errorf("%q is not a valid date", date)
	}
	return t, nil
}
