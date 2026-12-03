package views_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/views"
)

// The tests of Django's tests/responses/tests.py test the HttpResponse
// object. A Go view writes to an http.ResponseWriter, which has no such
// object, so most of them have no Go counterpart:
//
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_closed
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_write
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_tell
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_setdefault
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_charset_setter
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_change_status_code
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_valid_status_code_string
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_charset_detection
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_response_content_charset
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_repr
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_repr_no_content_type
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_wrap_textiowrapper
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_generator_cache
//
// The server of net/http writes the reason phrase of the status itself, so a
// view cannot set another one:
//
// No Go counterpart: tests/responses/tests.py::HttpResponseBaseTests.test_reason_phrase_setter
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_reason_phrase
//
// http.ResponseWriter.WriteHeader checks the status itself: it panics for a
// code outside 100 to 999.
//
// No Go counterpart: tests/responses/tests.py::HttpResponseTests.test_invalid_status_code

// Go: the status is the WithStatus option of a response, and the reason
// phrase is the http.StatusText of the status.
//
// Ported from Django: tests/responses/tests.py::HttpResponseTests.test_status_code
func TestHTTPResponseStatusCode(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := views.JSONResponse(rec, map[string]any{}, views.WithStatus(http.StatusServiceUnavailable)); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Code, http.StatusServiceUnavailable)
	djangotest.AssertEqual(t, http.StatusText(rec.Code), "Service Unavailable")
}
