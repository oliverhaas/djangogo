package middleware_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/middleware"
)

// Ported from Django: tests/utils_tests/test_http.py::IsSameDomainTests.test_good
func TestIsSameDomainGood(t *testing.T) {
	for _, pair := range [][2]string{
		{"example.com", "example.com"},
		{"example.com", ".example.com"},
		{"foo.example.com", ".example.com"},
		{"example.com:8888", "example.com:8888"},
		{"example.com:8888", ".example.com:8888"},
		{"foo.example.com:8888", ".example.com:8888"},
	} {
		if !middleware.IsSameDomain(pair[0], pair[1]) {
			t.Errorf("IsSameDomain(%q, %q) = false, want true", pair[0], pair[1])
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::IsSameDomainTests.test_bad
func TestIsSameDomainBad(t *testing.T) {
	for _, pair := range [][2]string{
		{"example2.com", "example.com"},
		{"foo.example.com", "example.com"},
		{"example.com:9999", "example.com:8888"},
		{"foo.example.com:8888", ""},
	} {
		if middleware.IsSameDomain(pair[0], pair[1]) {
			t.Errorf("IsSameDomain(%q, %q) = true, want false", pair[0], pair[1])
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::ParseHeaderParameterTests.test_basic
//
// Go: there is no None; the empty line covers it.
func TestParseHeaderParametersBasic(t *testing.T) {
	type m = map[string]string
	for _, tc := range []struct {
		header string
		key    string
		params m
	}{
		{"", "", m{}},
		{"text/plain", "text/plain", m{}},
		{"text/vnd.just.made.this.up ; ", "text/vnd.just.made.this.up", m{}},
		{"text/plain;charset=us-ascii", "text/plain", m{"charset": "us-ascii"}},
		{`text/plain ; charset="us-ascii"`, "text/plain", m{"charset": "us-ascii"}},
		{`text/plain ; charset="us-ascii"; another=opt`, "text/plain", m{"charset": "us-ascii", "another": "opt"}},
		{`attachment; filename="silly.txt"`, "attachment", m{"filename": "silly.txt"}},
		{`attachment; filename="strange;name"`, "attachment", m{"filename": "strange;name"}},
		{`attachment; filename="strange;name";size=123;`, "attachment", m{"filename": "strange;name", "size": "123"}},
		{`attachment; filename="strange;name";;;;size=123;;;`, "attachment", m{"filename": "strange;name", "size": "123"}},
		{`form-data; name="files"; filename="fo\"o;bar"`, "form-data", m{"name": "files", "filename": `fo"o;bar`}},
		{`form-data; name="files"; filename="\"fo\"o;b\\ar\""`, "form-data", m{"name": "files", "filename": `"fo"o;b\ar"`}},
	} {
		key, params, err := middleware.ParseHeaderParameters(tc.header, middleware.MaxHeaderLength)
		if err != nil || key != tc.key || !maps.Equal(params, tc.params) {
			t.Errorf("ParseHeaderParameters(%q) = %q, %v, %v, want %q, %v", tc.header, key, params, err, tc.key, tc.params)
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::ParseHeaderParameterTests.test_rfc2231_parsing
func TestParseHeaderParametersRFC2231Parsing(t *testing.T) {
	for line, want := range map[string]string{
		"Content-Type: application/x-stuff; title*=us-ascii'en-us'This%20is%20%2A%2A%2Afun%2A%2A%2A": "This is ***fun***",
		"Content-Type: application/x-stuff; title*=UTF-8''foo-%c3%a4.html":                           "foo-ä.html",
		"Content-Type: application/x-stuff; title*=iso-8859-1''foo-%E4.html":                         "foo-ä.html",
	} {
		_, params, err := middleware.ParseHeaderParameters(line, middleware.MaxHeaderLength)
		if err != nil || params["title"] != want {
			t.Errorf("ParseHeaderParameters(%q) title = %q, %v, want %q", line, params["title"], err, want)
		}
	}
}

// No Django test exists: percent escapes that are invalid in the encoding
// decode to U+FFFD, an unknown encoding is an error, and a value without
// percent escapes needs no encoding, as with Python's urllib.parse.unquote.
func TestParseHeaderParametersRFC2231Decoding(t *testing.T) {
	for line, want := range map[string]string{
		"attachment; filename*=utf-8''a%FFb":    "a�b",
		"attachment; filename*=us-ascii''a%E4b": "a�b",
		"attachment; filename*=utf-8''ä%c3%a4":  "ää",
		"attachment; filename*=bogus''plain":    "plain",
		"attachment; filename*=utf-8''100%":     "100%",
		"attachment; filename*=utf-8''%zz%4":    "%zz%4",
	} {
		_, params, err := middleware.ParseHeaderParameters(line, middleware.MaxHeaderLength)
		if err != nil || params["filename"] != want {
			t.Errorf("ParseHeaderParameters(%q) filename = %q, %v, want %q", line, params["filename"], err, want)
		}
	}
	if _, _, err := middleware.ParseHeaderParameters("attachment; filename*=bogus''a%20b", middleware.MaxHeaderLength); err == nil {
		t.Error("ParseHeaderParameters with an unknown encoding: no error")
	}
}

// Ported from Django: tests/utils_tests/test_http.py::ParseHeaderParameterTests.test_rfc2231_wrong_title
func TestParseHeaderParametersRFC2231WrongTitle(t *testing.T) {
	for line, want := range map[string]string{
		"Content-Type: application/x-stuff; title*='This%20is%20%2A%2A%2Afun%2A%2A%2A": "'This%20is%20%2A%2A%2Afun%2A%2A%2A",
		"Content-Type: application/x-stuff; title*='foo.html":                          "'foo.html",
		"Content-Type: application/x-stuff; title*=bar.html":                           "bar.html",
	} {
		_, params, err := middleware.ParseHeaderParameters(line, middleware.MaxHeaderLength)
		if err != nil || params["title"] != want {
			t.Errorf("ParseHeaderParameters(%q) title = %q, %v, want %q", line, params["title"], err, want)
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::ParseHeaderParameterTests.test_header_max_length
//
// Go: a maxLength of 0 is Django's max_length=None.
func TestParseHeaderParametersHeaderMaxLength(t *testing.T) {
	const base = "Content-Type: application/x-stuff; title*="
	for _, tc := range []struct{ lineLength, maxLength int }{
		{middleware.MaxHeaderLength, middleware.MaxHeaderLength},
		{middleware.MaxHeaderLength, 0},
		{middleware.MaxHeaderLength + 1, 0},
		{100, 100},
	} {
		title := strings.Repeat("x", tc.lineLength-len(base))
		key, params, err := middleware.ParseHeaderParameters(base+title, tc.maxLength)
		if err != nil || key != "content-type: application/x-stuff" || !maps.Equal(params, map[string]string{"title": title}) {
			t.Errorf("ParseHeaderParameters(%d chars, %d) = %q, %d params, %v", tc.lineLength, tc.maxLength, key, len(params), err)
		}
	}
}

// Ported from Django: tests/utils_tests/test_http.py::ParseHeaderParameterTests.test_header_too_long
func TestParseHeaderParametersHeaderTooLong(t *testing.T) {
	for _, tc := range []struct{ lineLength, maxLength int }{
		{middleware.MaxHeaderLength + 1, middleware.MaxHeaderLength},
		{101, 100},
	} {
		if _, _, err := middleware.ParseHeaderParameters(strings.Repeat("x", tc.lineLength), tc.maxLength); err == nil {
			t.Errorf("ParseHeaderParameters(%d chars, %d): no error", tc.lineLength, tc.maxLength)
		}
	}
}
