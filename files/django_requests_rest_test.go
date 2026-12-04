package files_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_httprequest
// Go: an http.Request stands in for HttpRequest. Its query, its form values,
// its cookies, its headers (the HTTP_ keys of META) and its uploaded files
// start empty.
func TestRequestEmpty(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	values, uploads := parseForm(t, r)
	assertValues(t, r.URL.Query(), url.Values{})
	assertValues(t, values, url.Values{})
	if cookies := r.Cookies(); len(cookies) != 0 {
		t.Errorf("cookies = %v, want none", cookies)
	}
	if len(r.Header) != 0 {
		t.Errorf("header = %v, want none", r.Header)
	}

	// The query and the form values encode to "".
	if got := r.URL.Query().Encode(); got != "" {
		t.Errorf("query = %q", got)
	}
	if got := values.Encode(); got != "" {
		t.Errorf("form = %q", got)
	}

	// The uploaded files are by field name.
	if got := uploads["foo"]; len(got) != 0 {
		t.Errorf("files = %v, want none", got)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_httprequest_repr,
// tests/requests_tests/tests.py::RequestsTests.test_httprequest_repr_invalid_method_and_path,
// tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_repr:
// an http.Request has no repr.
//
// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest:
// there is no WSGI environ to build a request from; net/http reads the
// request line and the headers, and it refuses the path "bogus", which does
// not start with a slash.
//
// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_script_url_double_slashes:
// SCRIPT_URL is a variable of Apache's mod_rewrite in the WSGI environ. A Go
// server takes the script name from urls.WithScriptName or FORCE_SCRIPT_NAME.
//
// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_copy,
// tests/requests_tests/tests.py::RequestsTests.test_copy,
// tests/requests_tests/tests.py::RequestsTests.test_deepcopy:
// these test Python's copy module on a request. An http.Request is copied
// with r.Clone or r.WithContext, which net/http tests.
//
// No Go counterpart: tests/requests_tests/tests.py::RequestHeadersTests.test_base_request_headers,
// tests/requests_tests/tests.py::RequestHeadersTests.test_wsgi_request_headers,
// tests/requests_tests/tests.py::RequestHeadersTests.test_wsgi_request_headers_getitem,
// tests/requests_tests/tests.py::RequestHeadersTests.test_wsgi_request_headers_get,
// tests/requests_tests/tests.py::HttpHeadersTests.test_basic,
// tests/requests_tests/tests.py::HttpHeadersTests.test_parse_header_name:
// the headers of a request are net/http's http.Header, which net/http fills
// as it reads the request and looks up without regard to case. There is no
// environ with HTTP_ keys to convert, and no HttpHeaders class.
