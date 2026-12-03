package httpcache_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
)

// Ported from Django: tests/utils_tests/test_http.py::ETagProcessingTests.test_parsing
func TestDjangoETagParsing(t *testing.T) {
	djangotest.AssertEqual(t,
		httpcache.ParseETags(`"" ,  "etag", "e\\tag", W/"weak"`),
		[]string{`""`, `"etag"`, `"e\\tag"`, `W/"weak"`})
	djangotest.AssertEqual(t, httpcache.ParseETags("*"), []string{"*"})

	// Ignore RFC 2616 ETags that are invalid according to RFC 9110.
	djangotest.AssertEqual(t, httpcache.ParseETags(`"etag", "e\"t\"ag"`), []string{`"etag"`})
}

// Ported from Django: tests/utils_tests/test_http.py::ETagProcessingTests.test_quoting
func TestDjangoETagQuoting(t *testing.T) {
	djangotest.AssertEqual(t, httpcache.QuoteETag("etag"), `"etag"`)       // unquoted
	djangotest.AssertEqual(t, httpcache.QuoteETag(`"etag"`), `"etag"`)     // quoted
	djangotest.AssertEqual(t, httpcache.QuoteETag(`W/"etag"`), `W/"etag"`) // quoted, weak
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_http_date
func TestDjangoHTTPDate(t *testing.T) {
	djangotest.AssertEqual(t, httpcache.HTTPDate(time.Unix(1167616461, 0)), "Mon, 01 Jan 2007 01:54:21 GMT")
}

// mustParseHTTPDate parses date with ParseHTTPDate and fails the test on an
// error.
func mustParseHTTPDate(t *testing.T, date string) time.Time {
	t.Helper()
	parsed, err := httpcache.ParseHTTPDate(date)
	if err != nil {
		t.Fatalf("ParseHTTPDate(%q): %v", date, err)
	}
	return parsed
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_parsing_rfc1123
func TestDjangoParseHTTPDateRFC1123(t *testing.T) {
	djangotest.AssertEqual(t, mustParseHTTPDate(t, "Sun, 06 Nov 1994 08:49:37 GMT"),
		time.Date(1994, 11, 6, 8, 49, 37, 0, time.UTC))
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_parsing_rfc850
//
// Django mocks datetime.now. The Go test replaces the clock of the package.
func TestDjangoParseHTTPDateRFC850(t *testing.T) {
	now1 := time.Date(2019, 11, 6, 8, 49, 37, 0, time.UTC)
	now2 := time.Date(2020, 11, 6, 8, 49, 37, 0, time.UTC)
	now3 := time.Date(2048, 11, 6, 8, 49, 37, 0, time.UTC)
	cases := []struct {
		now      time.Time
		rfc850   string
		expected time.Time
	}{
		{now1, "Tuesday, 31-Dec-69 08:49:37 GMT", time.Date(2069, 12, 31, 8, 49, 37, 0, time.UTC)},
		{now1, "Tuesday, 10-Nov-70 08:49:37 GMT", time.Date(1970, 11, 10, 8, 49, 37, 0, time.UTC)},
		{now1, "Sunday, 06-Nov-94 08:49:37 GMT", time.Date(1994, 11, 6, 8, 49, 37, 0, time.UTC)},
		{now2, "Wednesday, 31-Dec-70 08:49:37 GMT", time.Date(2070, 12, 31, 8, 49, 37, 0, time.UTC)},
		{now2, "Friday, 31-Dec-71 08:49:37 GMT", time.Date(1971, 12, 31, 8, 49, 37, 0, time.UTC)},
		{now3, "Sunday, 31-Dec-00 08:49:37 GMT", time.Date(2000, 12, 31, 8, 49, 37, 0, time.UTC)},
		{now3, "Friday, 31-Dec-99 08:49:37 GMT", time.Date(1999, 12, 31, 8, 49, 37, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.rfc850, func(t *testing.T) {
			calls := 0
			restore := httpcache.SetNow(func() time.Time { calls++; return c.now })
			defer restore()
			djangotest.AssertEqual(t, mustParseHTTPDate(t, c.rfc850), c.expected)
			djangotest.AssertEqual(t, calls, 1)
		})
	}
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_parsing_asctime
func TestDjangoParseHTTPDateAsctime(t *testing.T) {
	djangotest.AssertEqual(t, mustParseHTTPDate(t, "Sun Nov  6 08:49:37 1994"),
		time.Date(1994, 11, 6, 8, 49, 37, 0, time.UTC))
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_parsing_asctime_nonascii_digits
func TestDjangoParseHTTPDateAsctimeNonASCIIDigits(t *testing.T) {
	// Non-ASCII unicode decimals raise an error.
	for _, date := range []string{"Sun Nov  6 08:49:37 １９９４", "Sun Nov １２ 08:49:37 1994"} {
		if _, err := httpcache.ParseHTTPDate(date); err == nil {
			t.Errorf("ParseHTTPDate(%q) parsed", date)
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::HttpDateProcessingTests.test_parsing_year_less_than_70
func TestDjangoParseHTTPDateYearLessThan70(t *testing.T) {
	djangotest.AssertEqual(t, mustParseHTTPDate(t, "Sun Nov  6 08:49:37 0037"),
		time.Date(2037, 11, 6, 8, 49, 37, 0, time.UTC))
}

// TestParseHTTPDateInvalid covers the dates that match a format but do not
// exist, which Django rejects when it builds the datetime.
//
// No Django test exists: Django's tests have no invalid date.
func TestParseHTTPDateInvalid(t *testing.T) {
	for _, date := range []string{
		"Mon, 32 Oct 2010 16:56:23 GMT",
		"Mon, 29 Feb 2011 16:56:23 GMT",
		"Mon, 01 Foo 2011 16:56:23 GMT",
		"Mon, 01 Oct 2011 24:00:00 GMT",
		"Mon, 01 Oct 2011 23:60:00 GMT",
		"Mon, 01 Oct 2011 23:00:60 GMT",
		"Mon, 01 Oct 2011 23:00:00",
	} {
		if _, err := httpcache.ParseHTTPDate(date); err == nil {
			t.Errorf("ParseHTTPDate(%q) parsed", date)
		}
	}
}
