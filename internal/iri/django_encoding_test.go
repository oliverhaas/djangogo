package iri_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/internal/iri"
)

// Ported from Django: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_iri_to_uri
// without the lazy string: Go has no lazy object.
func TestIRIToURI(t *testing.T) {
	cases := []struct{ iri, uri string }{
		// Valid UTF-8 sequences are encoded.
		{"red%09rosé#red", "red%09ros%C3%A9#red"},
		{"/blog/for/Jürgen Münster/", "/blog/for/J%C3%BCrgen%20M%C3%BCnster/"},
		{"locations/" + url.QueryEscape("Paris & Orléans"), "locations/Paris+%26+Orl%C3%A9ans"},
		// Reserved chars remain unescaped.
		{"%&", "%&"},
		{"red&♥ros%#red", "red&%E2%99%A5ros%#red"},
	}
	for _, c := range cases {
		t.Run(c.iri, func(t *testing.T) {
			djangotest.AssertEqual(t, iri.ToURI(c.iri), c.uri)
			// Test idempotency.
			djangotest.AssertEqual(t, iri.ToURI(iri.ToURI(c.iri)), c.uri)
		})
	}
}

// Ported from Django: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_escape_uri_path
func TestEscapeURIPath(t *testing.T) {
	cases := []struct{ uri, want string }{
		{
			"/;some/=awful/?path/:with/@lots/&of/+awful/chars",
			"/%3Bsome/%3Dawful/%3Fpath/:with/@lots/&of/+awful/chars",
		},
		{"/foo#bar", "/foo%23bar"},
		{"/foo?bar", "/foo%3Fbar"},
	}
	for _, c := range cases {
		t.Run(c.uri, func(t *testing.T) {
			djangotest.AssertEqual(t, iri.EscapeURIPath(c.uri), c.want)
		})
	}
}

// force_str, force_bytes, smart_str and smart_bytes convert Python objects,
// lazy strings and bytes to text or bytes. A Go string is the text and the
// bytes at once, and fmt formats a value as text.
//
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_str_exception: Python's __str__ protocol
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_str_lazy: no lazy object
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_str_DjangoUnicodeDecodeError: a Go string is not decoded
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_bytes_exception: Python's str and bytes conversion
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_bytes_strings_only: Python's str and bytes conversion
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_bytes_encoding: Python's codecs; Go text is UTF-8
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_force_bytes_memory_view: Python's memoryview
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_smart_bytes: Python's str and bytes conversion
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_smart_str: Python's str and bytes conversion
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_get_default_encoding: Python's locale encoding; Go text is UTF-8
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_repercent_broken_unicode_recursion_error: Python's recursion limit; the Go path quoting loops over the bytes
// No Go counterpart: tests/utils_tests/test_encoding.py::TestEncodingUtils.test_repercent_broken_unicode_small_fragments: mocks Python's quote to see the decoded fragments
// No Go counterpart: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_uri_to_iri: no feature uses uri_to_iri; Django offers it to users only
// No Go counterpart: tests/utils_tests/test_encoding.py::TestRFC3987IEncodingUtils.test_complementarity: no feature uses uri_to_iri; Django offers it to users only
