package files_test

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
)

// These tests are ports of the body and form tests of
// tests/requests_tests/tests.py::RequestsTests. Django builds a WSGIRequest
// and reads request.POST, request.FILES, request.body and request.read();
// the ports call files.ParseForm, files.ReadBody and r.Body.

// requestBoundary is BOUNDARY of django.test.client, the boundary of
// MULTIPART_CONTENT.
const requestBoundary = "BoUnDaRyStRiNg"

const requestMultipartType = "multipart/form-data; boundary=" + requestBoundary

// jsonPart is _json_payload of RequestsTests: a form field with a
// Content-Type of application/json.
var jsonPart = []string{
	`Content-Disposition: form-data; name="JSON"`,
	"Content-Type: application/json",
	"",
	`{"pk": 1, "model": "store.book", "fields": {"name": "Mostly Harmless", "author": ["Douglas", Adams"]}}`,
}

const jsonValue = `{"pk": 1, "model": "store.book", "fields": {"name": "Mostly Harmless", "author": ["Douglas", Adams"]}}`

// nameValuePost is the multipart body of a form with the field name=value.
func nameValuePost() *http.Request {
	return postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--boundary--",
	))
}

// parseForm returns the values of ParseForm of r and fails the test on an
// error.
func parseForm(t *testing.T, r *http.Request) (url.Values, files.UploadedFiles) {
	t.Helper()
	values, uploads, err := files.ParseForm(r)
	if err != nil {
		t.Fatalf("ParseForm: %v", err)
	}
	return values, uploads
}

// assertValues fails the test when values are not want.
func assertValues(t *testing.T, values, want url.Values) {
	t.Helper()
	if !maps.EqualFunc(values, want, func(a, b []string) bool { return strings.Join(a, "\x00") == strings.Join(b, "\x00") }) {
		t.Fatalf("values = %v, want %v", values, want)
	}
}

// readAll reads r.Body to the end.
func readAll(t *testing.T, r *http.Request) string {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// explodingReader fails every read, as ExplodingBytesIO of Django's tests.
type explodingReader struct{}

var errKaboom = errors.New("kaboom!") //nolint:revive,staticcheck // Django's message

func (explodingReader) Read([]byte) (int, error) { return 0, errKaboom }

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_read_after_value
func TestRequestReadAfterValue(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded", "name=value")
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
	body, err := files.ReadBody(r)
	if err != nil || string(body) != "name=value" {
		t.Fatalf("ReadBody = %q, %v", body, err)
	}
	if got := readAll(t, r); got != "name=value" {
		t.Fatalf("r.Body = %q", got)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_value_after_read:
// net/http does not record that a handler read from r.Body, so ParseForm and
// ReadBody cannot tell; they read what is left.

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_non_ascii_POST
func TestRequestNonASCIIPost(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded", url.Values{"key": {"España"}}.Encode())
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"key": {"España"}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_non_utf8_charset_POST_bad_request
//
// Go: ParseForm returns request.POST and request.FILES together, so one call
// stands for both.
func TestRequestNonUTF8CharsetPostBadRequest(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded; charset=iso-8859-1", "key=Espa%F1a")
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, files.ErrNonUTF8Form) {
		t.Fatalf("ParseForm: error %v, want ErrNonUTF8Form", err)
	}
	want := "HTTP requests with the 'application/x-www-form-urlencoded' content type must be UTF-8 encoded."
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err, want)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_utf8_charset_POST
func TestRequestUTF8CharsetPost(t *testing.T) {
	for _, charset := range []string{"utf-8", "UTF-8"} {
		t.Run(charset, func(t *testing.T) {
			r := postRequest("application/x-www-form-urlencoded; charset="+charset, url.Values{"key": {"España"}}.Encode())
			values, _ := parseForm(t, r)
			assertValues(t, values, url.Values{"key": {"España"}})
		})
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_body_after_POST_multipart_form_data
func TestRequestBodyAfterPostMultipartFormData(t *testing.T) {
	r := nameValuePost()
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
	if _, err := files.ReadBody(r); !errors.Is(err, files.ErrRawPostData) {
		t.Fatalf("ReadBody: error %v, want ErrRawPostData", err)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_malformed_multipart_header
//
// Go: mime/multipart reads a part header with a space before the colon,
// such as "Content-Disposition : form-data", as a header of another name,
// so that part has no field name and gives no value. RFC 9112 forbids the
// space, and only the header without spaces is ported.
func TestRequestMalformedMultipartHeader(t *testing.T) {
	r := postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition:form-data; name="name"`,
		"",
		"value",
		"--boundary--",
	))
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_body_after_POST_multipart_related
func TestRequestBodyAfterPostMultipartRelated(t *testing.T) {
	payload := multipartBody(
		"--boundary",
		`Content-ID: id; name="name"`,
		"",
		"value",
		"--boundary--",
	)
	r := postRequest("multipart/related; boundary=boundary", payload)
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{})
	body, err := files.ReadBody(r)
	if err != nil || string(body) != payload {
		t.Fatalf("ReadBody = %q, %v", body, err)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_with_content_length_zero
//
// Go: net/http gives a request with a Content-Length of 0 an empty body,
// http.NoBody, whatever the client sends after the headers.
func TestRequestPostMultipartWithContentLengthZero(t *testing.T) {
	r := nameValuePost()
	r.ContentLength = 0
	r.Body = http.NoBody
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{})
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_handler_error:
// Go has no upload handlers; net/http parses the multipart body.

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_handler_parses_input:
// see test_POST_multipart_handler_error.

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_request_methods_with_content
//
// Go: the url-encoded body of a PUT request is parsed, as net/http parses
// it, so only GET and DELETE are ported.
func TestRequestMethodsWithContent(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			r := httptest.NewRequest(method, "/", strings.NewReader(url.Values{"key": {"value"}}.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			values, _ := parseForm(t, r)
			assertValues(t, values, url.Values{})
		})
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_content_type_json
func TestRequestPostContentTypeJSON(t *testing.T) {
	r := postRequest("application/json", strings.Join([]string{
		`{"pk": 1, "model": "store.book", "fields": {"name": "Mostly Ha`,
		`rmless", "author": ["Douglas", Adams"]}}`,
	}, "\r\n"))
	values, uploads := parseForm(t, r)
	assertValues(t, values, url.Values{})
	if len(uploads) != 0 {
		t.Fatalf("files = %v, want none", uploads)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_form_data_json
func TestRequestPostFormDataJSON(t *testing.T) {
	r := postRequest(requestMultipartType, multipartBody(append(append(
		[]string{"--" + requestBoundary}, jsonPart...), "--"+requestBoundary+"--")...))
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"JSON": {jsonValue}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_json
func TestRequestPostMultipartJSON(t *testing.T) {
	lines := []string{
		"--" + requestBoundary,
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--" + requestBoundary,
	}
	lines = append(append(lines, jsonPart...), "--"+requestBoundary+"--")
	values, _ := parseForm(t, postRequest(requestMultipartType, multipartBody(lines...)))
	assertValues(t, values, url.Values{"name": {"value"}, "JSON": {jsonValue}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_json_csv
func TestRequestPostMultipartJSONCSV(t *testing.T) {
	lines := make([]string, 0, 11+len(jsonPart))
	lines = append(lines,
		"--"+requestBoundary,
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--"+requestBoundary,
	)
	lines = append(lines, jsonPart...)
	lines = append(lines,
		"--"+requestBoundary,
		`Content-Disposition: form-data; name="CSV"`,
		"Content-Type: text/csv",
		"",
		"Framework,ID.Django,1.Flask,2.",
		"--"+requestBoundary+"--",
	)
	values, _ := parseForm(t, postRequest(requestMultipartType, multipartBody(lines...)))
	assertValues(t, values, url.Values{
		"name": {"value"},
		"JSON": {jsonValue},
		"CSV":  {"Framework,ID.Django,1.Flask,2."},
	})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_multipart_with_file
//
// Go: InMemoryUploadedFile is an UploadedFile without a TemporaryFilePath.
func TestRequestPostMultipartWithFile(t *testing.T) {
	lines := make([]string, 0, 13+len(jsonPart))
	lines = append(lines,
		"--"+requestBoundary,
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--"+requestBoundary,
	)
	lines = append(lines, jsonPart...)
	lines = append(lines,
		"--"+requestBoundary,
		`Content-Disposition: form-data; name="File"; filename="test.csv"`,
		"Content-Type: application/octet-stream",
		"",
		"Framework,ID",
		"Django,1",
		"Flask,2",
		"--"+requestBoundary+"--",
	)
	values, uploads := parseForm(t, postRequest(requestMultipartType, multipartBody(lines...)))
	assertValues(t, values, url.Values{"name": {"value"}, "JSON": {jsonValue}})
	if len(uploads) != 1 || len(uploads["File"]) != 1 {
		t.Fatalf("files = %v, want one under File", uploads)
	}
	if path := uploads["File"][0].TemporaryFilePath(); path != "" {
		t.Fatalf("File is on disk at %q, want it in memory", path)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_base64_invalid_encoding,
// tests/requests_tests/tests.py::RequestsTests.test_multipart_post_field_with_base64: RFC 7578 forbids
// Content-Transfer-Encoding in multipart/form-data, and mime/multipart does
// not decode it (see test_base64_upload in tests/file_uploads).

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_multipart_post_field_with_invalid_base64
//
// Go: the value stays as it is sent, as Django keeps a value that is not
// valid base64.
func TestRequestMultipartPostFieldWithInvalidBase64(t *testing.T) {
	r := postRequest(requestMultipartType, multipartBody(
		"--"+requestBoundary,
		`Content-Disposition: form-data; name="name"`,
		"Content-Transfer-Encoding: base64",
		"",
		"123",
		"--"+requestBoundary+"--",
		"",
	))
	if _, err := files.ReadBody(r); err != nil {
		t.Fatal(err)
	}
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"123"}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_binary_only
func TestRequestPostBinaryOnly(t *testing.T) {
	payload := "\r\n\x01\x00\x00\x00ab\x00\x00\xcd\xcc,@"
	for _, contentType := range []string{"application/octet-stream", ""} {
		t.Run(contentType, func(t *testing.T) {
			r := postRequest(contentType, payload)
			values, uploads := parseForm(t, r)
			assertValues(t, values, url.Values{})
			if len(uploads) != 0 {
				t.Fatalf("files = %v, want none", uploads)
			}
			body, err := files.ReadBody(r)
			if err != nil || string(body) != payload {
				t.Fatalf("ReadBody = %q, %v", body, err)
			}
		})
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_read_by_lines,
// tests/requests_tests/tests.py::RequestsTests.test_stream_read,
// tests/requests_tests/tests.py::RequestsTests.test_stream_readline,
// tests/requests_tests/tests.py::RequestsTests.test_limited_stream: r.Body is
// the stream, an io.Reader that net/http limits to the Content-Length, and
// bufio reads it by lines.

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_after_body_read
func TestRequestPostAfterBodyRead(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded", "name=value")
	if _, err := files.ReadBody(r); err != nil {
		t.Fatal(err)
	}
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_after_body_read_and_stream_read
func TestRequestPostAfterBodyReadAndStreamRead(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded", "name=value")
	if _, err := files.ReadBody(r); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := io.ReadFull(r.Body, b); err != nil || string(b) != "n" {
		t.Fatalf("r.Body read %q, %v", b, err)
	}
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_after_body_read_and_stream_read_multipart
func TestRequestPostAfterBodyReadAndStreamReadMultipart(t *testing.T) {
	r := nameValuePost()
	if _, err := files.ReadBody(r); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 13)
	if _, err := io.ReadFull(r.Body, b); err != nil || string(b) != "--boundary\r\nC" {
		t.Fatalf("r.Body read %q, %v", b, err)
	}
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
	body, err := files.ReadBody(r)
	if err != nil || !strings.HasPrefix(string(body), "--boundary\r\n") {
		t.Fatalf("ReadBody after ParseForm = %q, %v", body, err)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_POST_immutable_for_multipart:
// url.Values is a map without a read-only mode.

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_multipart_without_boundary
//
// Go: the error wraps net/http's http.ErrMissingBoundary.
func TestRequestMultipartWithoutBoundary(t *testing.T) {
	r := postRequest("multipart/form-data;", "")
	if _, _, err := files.ParseForm(r); !errors.Is(err, files.ErrMultiPartParser) || !errors.Is(err, http.ErrMissingBoundary) {
		t.Fatalf("ParseForm: error %v, want ErrMultiPartParser wrapping http.ErrMissingBoundary", err)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_multipart_non_ascii_content_type
//
// Go: the error wraps that of mime.ParseMediaType.
func TestRequestMultipartNonASCIIContentType(t *testing.T) {
	r := postRequest("multipart/form-data; boundary = \xe0", "")
	if _, _, err := files.ParseForm(r); !errors.Is(err, files.ErrMultiPartParser) {
		t.Fatalf("ParseForm: error %v, want ErrMultiPartParser", err)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_multipart_with_header_fields_too_large:
// mime/multipart holds the headers of a part to its own limit of 10 MiB, not
// to Django's MAX_TOTAL_HEADER_SIZE of 1 KiB.

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_POST_connection_error
func TestRequestPostConnectionError(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", explodingReader{})
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ContentLength = int64(len("name=value"))
	_, err := files.ReadBody(r)
	if !errors.Is(err, files.ErrUnreadablePost) || !errors.Is(err, errKaboom) {
		t.Fatalf("ReadBody: error %v, want ErrUnreadablePost wrapping kaboom!", err)
	}
}

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_FILES_connection_error
func TestRequestFilesConnectionError(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", explodingReader{})
	r.Header.Set("Content-Type", "multipart/form-data; boundary=foo_")
	r.ContentLength = 1
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, files.ErrUnreadablePost) || !errors.Is(err, errKaboom) {
		t.Fatalf("ParseForm: error %v, want ErrUnreadablePost wrapping kaboom!", err)
	}
}

// No Go counterpart: tests/requests_tests/tests.py::RequestsTests.test_set_encoding_clears_POST,
// tests/requests_tests/tests.py::RequestsTests.test_set_encoding_clears_GET: there is no request.encoding; form values
// and the query string are read as UTF-8.

// No Django test exists: a JSON body stays readable after ParseForm, and
// ParseForm of a url-encoded body twice gives the same values.
func TestRequestParseFormTwice(t *testing.T) {
	r := postRequest("application/json", `{"a": 1}`)
	parseForm(t, r)
	body, err := files.ReadBody(r)
	if err != nil || string(body) != `{"a": 1}` {
		t.Fatalf("ReadBody = %q, %v", body, err)
	}

	r = postRequest("application/x-www-form-urlencoded", "name=value")
	parseForm(t, r)
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
}

// No Django test exists: a body that net/http parsed as url-encoded data
// before cannot be read again.
func TestRequestReadBodyAfterNetHTTPParse(t *testing.T) {
	r := postRequest("application/x-www-form-urlencoded", "name=value")
	_ = r.PostFormValue("name")
	if _, err := files.ReadBody(r); !errors.Is(err, files.ErrRawPostData) {
		t.Fatalf("ReadBody: error %v, want ErrRawPostData", err)
	}
	values, _ := parseForm(t, r)
	assertValues(t, values, url.Values{"name": {"value"}})
}
