package middleware_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/middleware"
)

// mustMediaType parses raw, the counterpart of Django's MediaType(raw).
func mustMediaType(t *testing.T, raw string) middleware.MediaType {
	t.Helper()
	mt, err := middleware.ParseMediaType(raw)
	if err != nil {
		t.Fatalf("ParseMediaType(%q): %v", raw, err)
	}
	return mt
}

// acceptRequest returns a GET request with the given Accept header, the
// counterpart of request.META["HTTP_ACCEPT"] = accept.
func acceptRequest(accept string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept", accept)
	return r
}

// mediaTypeStrings returns the text of each media type, the counterpart of
// [str(accepted_type) for accepted_type in ...].
func mediaTypeStrings(types []middleware.MediaType) []string {
	out := make([]string, 0, len(types))
	for _, mt := range types {
		out = append(out, mt.String())
	}
	return out
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_empty
//
// Go: there is no None, and no repr; String covers the text of repr.
func TestMediaTypeEmpty(t *testing.T) {
	for _, raw := range []string{"", "  "} {
		if got := mustMediaType(t, raw).String(); got != "" {
			t.Errorf("ParseMediaType(%q).String() = %q, want empty", raw, got)
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_str
func TestMediaTypeStr(t *testing.T) {
	for raw, want := range map[string]string{
		"*/*; q=0.8":                       "*/*; q=0.8",
		"application/xml":                  "application/xml",
		"application/xml;type=madeup;q=42": "application/xml; type=madeup; q=42",
	} {
		if got := mustMediaType(t, raw).String(); got != want {
			t.Errorf("ParseMediaType(%q).String() = %q, want %q", raw, got, want)
		}
	}
}

// No Go counterpart: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_repr:
// Go has no repr. MediaType.String gives the text that repr wraps.

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_match
func TestMediaTypeMatch(t *testing.T) {
	for _, pair := range [][2]string{
		{"*/*; q=0.8", "*/*"},
		{"*/*", "application/json"},
		{" */* ", "application/json"},
		{"application/*", "application/json"},
		{"application/*", "application/*"},
		{"application/xml", "application/xml"},
		{" application/xml ", "application/xml"},
		{"application/xml", " application/xml "},
		{"text/vcard; version=4.0", "text/vcard; version=4.0"},
		{"text/vcard; version=4.0; q=0.7", "text/vcard; version=4.0"},
		{"text/vcard; version=4.0", "text/vcard"},
	} {
		if !mustMediaType(t, pair[0]).Match(mustMediaType(t, pair[1])) {
			t.Errorf("ParseMediaType(%q).Match(%q) = false, want true", pair[0], pair[1])
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_no_match
//
// Go: Match takes a MediaType, so the None case is the empty media type.
func TestMediaTypeNoMatch(t *testing.T) {
	for _, pair := range [][2]string{
		// other is empty.
		{"*/*", ""},
		// other is malformed.
		{"*/*", "; q=0.8"},
		// main_type is empty.
		{"/*", "*/*"},
		// other.main_type is empty.
		{"*/*", "/*"},
		// main sub_type is empty.
		{"application", "application/*"},
		// other.sub_type is empty.
		{"application/*", "application"},
		// All main and sub types are defined, but there is no match.
		{"application/xml", "application/html"},
		{"text/vcard; version=4.0", "text/vcard; version=3.0"},
		{"text/vcard; q=0.7", "text/vcard; version=3.0"},
		{"text/vcard", "text/vcard; version=3.0"},
	} {
		if mustMediaType(t, pair[0]).Match(mustMediaType(t, pair[1])) {
			t.Errorf("ParseMediaType(%q).Match(%q) = true, want false", pair[0], pair[1])
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_params
func TestMediaTypeParams(t *testing.T) {
	type m = map[string]string
	for _, tc := range []struct {
		raw                 string
		params, rangeParams m
	}{
		{"text/plain", m{}, m{}},
		{"text/plain;q=0.7", m{"q": "0.7"}, m{}},
		{"text/plain;q=1.5", m{"q": "1.5"}, m{}},
		{"text/plain;q=xyz", m{"q": "xyz"}, m{}},
		{"text/plain;q=0.1234", m{"q": "0.1234"}, m{}},
		{"text/plain;version=2", m{"version": "2"}, m{"version": "2"}},
		{"text/plain;version=2;q=0.8", m{"version": "2", "q": "0.8"}, m{"version": "2"}},
		{"text/plain;q=0.8;version=2", m{"q": "0.8", "version": "2"}, m{"version": "2"}},
		{"text/plain; charset=UTF-8; q=0.3", m{"charset": "UTF-8", "q": "0.3"}, m{"charset": "UTF-8"}},
		{"text/plain ; q = 0.5 ; version = 3.0", m{"q": "0.5", "version": "3.0"}, m{"version": "3.0"}},
		{"text/plain; format=flowed", m{"format": "flowed"}, m{"format": "flowed"}},
		{"text/plain; format=flowed; q=0.4", m{"format": "flowed", "q": "0.4"}, m{"format": "flowed"}},
		{"text/*;q=0.2", m{"q": "0.2"}, m{}},
		{"*/json;q=0.9", m{"q": "0.9"}, m{}},
		{"application/json;q=0.9999", m{"q": "0.9999"}, m{}},
		{"text/html;q=0.0001", m{"q": "0.0001"}, m{}},
		{"text/html;q=0", m{"q": "0"}, m{}},
		{"text/html;q=0.", m{"q": "0."}, m{}},
		{"text/html;q=.8", m{"q": ".8"}, m{}},
		{"text/html;q= 0.9", m{"q": "0.9"}, m{}},
		{`text/html ; q = "0.6"`, m{"q": "0.6"}, m{}},
	} {
		mt := mustMediaType(t, tc.raw)
		if !maps.Equal(mt.Params, tc.params) {
			t.Errorf("ParseMediaType(%q).Params = %v, want %v", tc.raw, mt.Params, tc.params)
		}
		if got := mt.RangeParams(); !maps.Equal(got, tc.rangeParams) {
			t.Errorf("ParseMediaType(%q).RangeParams() = %v, want %v", tc.raw, got, tc.rangeParams)
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_quality
func TestMediaTypeQuality(t *testing.T) {
	for raw, want := range map[string]float64{
		"*/*; q=0.8":     0.8,
		"*/*; q=0.0001":  0,
		"*/*; q=0.12345": 0.123,
		"*/*; q=0.1":     0.1,
		"*/*; q=-1":      1,
		"*/*; q=2":       1,
		"*/*; q=h":       1,
		"*/*; q=inf":     1,
		"*/*; q=0":       0,
		"*/*":            1,
	} {
		if got := mustMediaType(t, raw).Quality(); got != want {
			t.Errorf("ParseMediaType(%q).Quality() = %v, want %v", raw, got, want)
		}
	}
}

// No Django test exists: Quality rounds an exact tie to the even digit, as
// Python's round does, and reads the text as Python's float does: digits
// separated by single underscores, and no hexadecimal floats.
func TestMediaTypeQualityRounding(t *testing.T) {
	for raw, want := range map[string]float64{
		"*/*; q=0.0625":  0.062,
		"*/*; q=0.1875":  0.188,
		"*/*; q=0x1p-2":  1,
		"*/*; q=1_0":     1,
		"*/*; q=0.000_5": 0.001,
		"*/*; q=1__0":    1,
		"*/*; q=_1":      1,
	} {
		if got := mustMediaType(t, raw).Quality(); got != want {
			t.Errorf("ParseMediaType(%q).Quality() = %v, want %v", raw, got, want)
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::MediaTypeTests.test_specificity
func TestMediaTypeSpecificity(t *testing.T) {
	for raw, want := range map[string]int{
		"*/*":                 0,
		"*/*;q=0.5":           0,
		"text/*":              1,
		"text/*;q=0.5":        1,
		"text/html":           2,
		"text/html;q=1":       2,
		"text/html;q=0.5":     2,
		"text/html;version=5": 3,
	} {
		if got := mustMediaType(t, raw).Specificity(); got != want {
			t.Errorf("ParseMediaType(%q).Specificity() = %d, want %d", raw, got, want)
		}
	}
}

// assertTypes fails the test when the text of the media types is not want.
func assertTypes(t *testing.T, what string, got []middleware.MediaType, want []string) {
	t.Helper()
	if got := mediaTypeStrings(got); !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

// assertPreferred fails the test when PreferredType of types is not want; an
// empty want stands for Django's None.
func assertPreferred(t *testing.T, r *http.Request, types []string, want string) {
	t.Helper()
	got, ok := middleware.PreferredType(r, types)
	if ok != (want != "") || got != want {
		t.Errorf("PreferredType(%q) = %q, %v, want %q", types, got, ok, want)
	}
}

// assertAcceptedQuality fails the test when the accepted type that matches
// mediaType is missing or does not have the quality want.
func assertAcceptedQuality(t *testing.T, r *http.Request, mediaType string, want float64) {
	t.Helper()
	accepted, ok := middleware.AcceptedType(r, mediaType)
	if !ok {
		t.Errorf("AcceptedType(%q): no match", mediaType)
		return
	}
	if got := accepted.Quality(); got != want {
		t.Errorf("AcceptedType(%q).Quality() = %v, want %v", mediaType, got, want)
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_no_headers
func TestAcceptHeaderNoHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), []string{"*/*"})
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_accept_headers
func TestAcceptHeaderAcceptHeaders(t *testing.T) {
	r := acceptRequest("text/*,text/html, application/xhtml+xml,application/xml ;q=0.9,*/*;q=0.8,")
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), []string{
		"text/html",
		"application/xhtml+xml",
		"text/*",
		"application/xml; q=0.9",
		"*/*; q=0.8",
	})
	assertTypes(t, "AcceptedTypesByPrecedence", middleware.AcceptedTypesByPrecedence(r), []string{
		"text/html",
		"application/xhtml+xml",
		"application/xml; q=0.9",
		"text/*",
		"*/*; q=0.8",
	})
}

// No Django test exists: a request with several Accept headers accepts the
// types of all of them, as Django reads the headers joined by commas.
func TestAcceptHeaderRepeated(t *testing.T) {
	r := acceptRequest("text/plain;q=0.5")
	r.Header.Add("Accept", "application/json")
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), []string{"application/json", "text/plain; q=0.5"})
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_zero_quality
func TestAcceptHeaderZeroQuality(t *testing.T) {
	r := acceptRequest("text/*;q=0,text/html")
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), []string{"text/html"})
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_precedence
func TestAcceptHeaderPrecedence(t *testing.T) {
	r := acceptRequest("text/*, text/plain, text/plain;format=flowed, */*")
	assertTypes(t, "AcceptedTypesByPrecedence", middleware.AcceptedTypesByPrecedence(r), []string{
		"text/plain; format=flowed",
		"text/plain",
		"text/*",
		"*/*",
	})
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_request_accepts_any
func TestAcceptHeaderRequestAcceptsAny(t *testing.T) {
	r := acceptRequest("*/*")
	if !middleware.Accepts(r, "application/json") {
		t.Error(`Accepts("application/json") = false, want true`)
	}
	assertPreferred(t, r, nil, "")
	assertPreferred(t, r, []string{"application/json", "text/plain"}, "application/json")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_request_accepts_none
func TestAcceptHeaderRequestAcceptsNone(t *testing.T) {
	r := acceptRequest("")
	if middleware.Accepts(r, "application/json") {
		t.Error(`Accepts("application/json") = true, want false`)
	}
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), []string{})
	assertPreferred(t, r, []string{"application/json", "text/plain"}, "")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_request_accepts_some
func TestAcceptHeaderRequestAcceptsSome(t *testing.T) {
	r := acceptRequest("text/html,application/xhtml+xml,application/xml;q=0.9")
	for mediaType, want := range map[string]bool{
		"text/html":             true,
		"application/xhtml+xml": true,
		"application/xml":       true,
		"application/json":      false,
	} {
		if got := middleware.Accepts(r, mediaType); got != want {
			t.Errorf("Accepts(%q) = %v, want %v", mediaType, got, want)
		}
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_accept_header_priority
func TestAcceptHeaderPriority(t *testing.T) {
	r := acceptRequest("text/html,application/xml;q=0.9,*/*;q=0.1,text/*;q=0.5")
	for _, tc := range []struct {
		types []string
		want  string
	}{
		{[]string{"text/html", "application/xml"}, "text/html"},
		{[]string{"application/xml", "application/json"}, "application/xml"},
		{[]string{"application/json"}, "application/json"},
		{[]string{"application/json", "text/plain"}, "text/plain"},
	} {
		assertPreferred(t, r, tc.types, tc.want)
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_accept_header_priority_overlapping_mime
func TestAcceptHeaderPriorityOverlappingMime(t *testing.T) {
	r := acceptRequest("text/*;q=0.8,text/html;q=0.8")
	want := []string{"text/html; q=0.8", "text/*; q=0.8"}
	assertTypes(t, "AcceptedTypes", middleware.AcceptedTypes(r), want)
	assertTypes(t, "AcceptedTypesByPrecedence", middleware.AcceptedTypesByPrecedence(r), want)
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_no_matching_accepted_type
func TestAcceptHeaderNoMatchingAcceptedType(t *testing.T) {
	assertPreferred(t, acceptRequest("text/html"), []string{"application/json", "text/plain"}, "")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_accept_with_param
func TestAcceptHeaderAcceptWithParam(t *testing.T) {
	r := acceptRequest("text/vcard; version=3.0, text/html;q=0.5")
	for _, tc := range []struct {
		types []string
		want  string
	}{
		{
			[]string{"text/vcard; version=4.0", "text/vcard; version=3.0", "text/vcard", "text/directory"},
			"text/vcard; version=3.0",
		},
		{[]string{"text/vcard; version=4.0", "text/vcard", "text/directory"}, ""},
		{[]string{"text/vcard; version=4.0", "text/html"}, "text/html"},
	} {
		assertPreferred(t, r, tc.types, tc.want)
	}
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_quality_for_media_type_rfc7231
func TestAcceptHeaderQualityForMediaTypeRFC7231(t *testing.T) {
	r := acceptRequest("text/*;q=0.3,text/html;q=0.7,text/html;level=1,text/html;level=2;q=0.4,*/*;q=0.5")
	for _, tc := range []struct {
		mediaType string
		quality   float64
	}{
		{"text/html;level=1", 1},
		{"text/html", 0.7},
		{"text/plain", 0.3},
		{"image/jpeg", 0.5},
		{"text/html;level=2", 0.4},
		{"text/html;level=3", 0.7},
	} {
		assertAcceptedQuality(t, r, tc.mediaType, tc.quality)
	}
	assertPreferred(t, r, []string{"text/html", "text/html; level=1"}, "text/html; level=1")
	assertPreferred(t, r, []string{"text/html; level=2", "text/html; level=3"}, "text/html; level=3")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_quality_for_media_type_rfc9110
func TestAcceptHeaderQualityForMediaTypeRFC9110(t *testing.T) {
	r := acceptRequest("text/*;q=0.3, text/plain;q=0.7, text/plain;format=flowed, text/plain;format=fixed;q=0.4, */*;q=0.5")
	for _, tc := range []struct {
		mediaType string
		quality   float64
	}{
		{"text/plain;format=flowed", 1},
		{"text/plain", 0.7},
		{"text/html", 0.3},
		{"image/jpeg", 0.5},
		{"text/plain;format=fixed", 0.4},
		{"text/html;level=3", 0.3}, // https://www.rfc-editor.org/errata/eid7138
	} {
		assertAcceptedQuality(t, r, tc.mediaType, tc.quality)
	}
	assertPreferred(t, r, []string{"text/plain", "text/plain; format=flowed"}, "text/plain; format=flowed")
	assertPreferred(t, r, []string{"text/html", "image/jpeg"}, "image/jpeg")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_quality_breaks_specificity
func TestAcceptHeaderQualityBreaksSpecificity(t *testing.T) {
	r := acceptRequest("text/plain;q=0.5,text/html")
	for mediaType, want := range map[string]float64{"text/plain": 0.5, "text/html": 1} {
		accepted, _ := middleware.AcceptedType(r, mediaType)
		if accepted.Quality() != want || accepted.Specificity() != 2 {
			t.Errorf("AcceptedType(%q) = quality %v, specificity %d, want %v, 2",
				mediaType, accepted.Quality(), accepted.Specificity(), want)
		}
	}
	assertPreferred(t, r, []string{"text/html", "text/plain"}, "text/html")
}

// Ported from Django: tests/requests_tests/test_accept_header.py::AcceptHeaderTests.test_quality_over_specificity
func TestAcceptHeaderQualityOverSpecificity(t *testing.T) {
	r := acceptRequest("text/*,image/jpeg")
	for mediaType, want := range map[string]int{"text/plain": 1, "image/jpeg": 2} {
		accepted, _ := middleware.AcceptedType(r, mediaType)
		if accepted.Quality() != 1 || accepted.Specificity() != want {
			t.Errorf("AcceptedType(%q) = quality %v, specificity %d, want 1, %d",
				mediaType, accepted.Quality(), accepted.Specificity(), want)
		}
	}
	assertPreferred(t, r, []string{"text/plain", "image/jpeg"}, "image/jpeg")
}
