package urls_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// Django's urlencode accepts Python mappings, pairs, sequences, bytes and
// generators. The Go counterpart is url.Values.Encode of the standard
// library: its values are strings, so the conversions and the None error of
// these tests do not exist.
//
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_tuples: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_containing_sequence_not_doseq: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_containing_tuple_not_doseq: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_custom_iterable_not_doseq: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_containing_sequence_doseq: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_containing_empty_sequence_doseq: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_multivaluedict: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_with_bytes_values: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_with_sequence_of_bytes: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_dict_with_bytearray: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_generator: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_none: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_none_in_sequence: url.Values.Encode of the standard library
// No Go counterpart: tests/utils_tests/test_http.py::URLEncodeTests.test_none_in_generator: url.Values.Encode of the standard library

// Ported from Django: tests/utils_tests/test_http.py::EscapeLeadingSlashesTests.test
func TestEscapeLeadingSlashes(t *testing.T) {
	for _, tc := range []struct{ url, want string }{
		{"//example.com", "/%2Fexample.com"},
		{"//", "/%2F"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			djangotest.AssertEqual(t, urls.EscapeLeadingSlashes(tc.url), tc.want)
		})
	}
}
