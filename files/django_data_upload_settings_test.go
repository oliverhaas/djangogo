package files_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
)

// These tests are ports of tests/requests_tests/test_data_upload_settings.py.
// Django builds a WSGIRequest and calls request._load_post_and_files, the
// parsing behind request.POST and request.FILES; the ports call
// files.ParseForm. A limit of 0 is Django's None.

// uploadLimits sets the DATA_UPLOAD_* limits for the test, the counterpart
// of self.settings(DATA_UPLOAD_...=...); a negative value keeps the default.
func uploadLimits(t *testing.T, memorySize int64, numberFields, numberFiles int) {
	t.Helper()
	cfg := files.CurrentConfig()
	if memorySize >= 0 {
		cfg.DataUploadMaxMemorySize = memorySize
	}
	if numberFields >= 0 {
		cfg.DataUploadMaxNumberFields = numberFields
	}
	if numberFiles >= 0 {
		cfg.DataUploadMaxNumberFiles = numberFiles
	}
	t.Cleanup(files.Configure(cfg))
}

// postRequest returns a POST request with the body and its Content-Type.
func postRequest(contentType, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	return r
}

// multipartBody joins the lines of a multipart body with CRLF, as Django's
// tests build it.
func multipartBody(lines ...string) string {
	return strings.Join(lines, "\r\n")
}

const multipartType = "multipart/form-data; boundary=boundary"

// assertParseForm fails the test when ParseForm of r does not give the error
// want, nil for none.
func assertParseForm(t *testing.T, r *http.Request, want error) {
	t.Helper()
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, want) {
		t.Fatalf("ParseForm: error %v, want %v", err, want)
	}
}

// formPostRequest is the request of DataUploadMaxMemorySizeFormPostTests.
func formPostRequest() *http.Request {
	return postRequest("application/x-www-form-urlencoded", "a=1&a=2&a=3\r\n")
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeFormPostTests.test_size_exceeded
func TestDataUploadMaxMemorySizeFormPostSizeExceeded(t *testing.T) {
	uploadLimits(t, 12, -1, -1)
	r := formPostRequest()
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, files.ErrRequestDataTooBig) || err.Error() != "Request body exceeded settings.DATA_UPLOAD_MAX_MEMORY_SIZE." {
		t.Fatalf("ParseForm: error %v, want ErrRequestDataTooBig", err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeFormPostTests.test_size_not_exceeded
func TestDataUploadMaxMemorySizeFormPostSizeNotExceeded(t *testing.T) {
	uploadLimits(t, 13, -1, -1)
	assertParseForm(t, formPostRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeFormPostTests.test_no_limit
func TestDataUploadMaxMemorySizeFormPostNoLimit(t *testing.T) {
	uploadLimits(t, 0, -1, -1)
	assertParseForm(t, formPostRequest(), nil)
}

// No Django test exists: a url-encoded body without a Content-Length is
// held to the limit as it is read.
func TestDataUploadMaxMemorySizeFormPostChunked(t *testing.T) {
	uploadLimits(t, 12, -1, -1)
	r := formPostRequest()
	r.ContentLength = -1
	assertParseForm(t, r, files.ErrRequestDataTooBig)

	uploadLimits(t, 13, -1, -1)
	r = formPostRequest()
	r.ContentLength = -1
	assertParseForm(t, r, nil)
}

// multipartFieldRequest is the request of
// DataUploadMaxMemorySizeMultipartPostTests.
func multipartFieldRequest() *http.Request {
	return postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition: form-data; name="name"`,
		"",
		"value",
		"--boundary--",
	))
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeMultipartPostTests.test_size_exceeded
func TestDataUploadMaxMemorySizeMultipartPostSizeExceeded(t *testing.T) {
	uploadLimits(t, 10, -1, -1)
	assertParseForm(t, multipartFieldRequest(), files.ErrRequestDataTooBig)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeMultipartPostTests.test_size_not_exceeded
func TestDataUploadMaxMemorySizeMultipartPostSizeNotExceeded(t *testing.T) {
	uploadLimits(t, 11, -1, -1)
	assertParseForm(t, multipartFieldRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeMultipartPostTests.test_no_limit
func TestDataUploadMaxMemorySizeMultipartPostNoLimit(t *testing.T) {
	uploadLimits(t, 0, -1, -1)
	assertParseForm(t, multipartFieldRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeMultipartPostTests.test_file_passes
func TestDataUploadMaxMemorySizeMultipartPostFilePasses(t *testing.T) {
	uploadLimits(t, 1, -1, -1)
	r := postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition: form-data; name="file1"; filename="test.file"`,
		"",
		"value",
		"--boundary--",
	))
	_, uploaded, err := files.ParseForm(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := uploaded["file1"]; !ok {
		t.Fatal("Upload file not present")
	}
}

// getBodyRequest is the request of DataUploadMaxMemorySizeGetTests: a GET
// request with a Content-Length of 3.
func getBodyRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", strings.NewReader("abc"))
	r.ContentLength = 3
	return r
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeGetTests.test_data_upload_max_memory_size_exceeded
func TestDataUploadMaxMemorySizeGetExceeded(t *testing.T) {
	uploadLimits(t, 2, -1, -1)
	if _, err := files.ReadBody(getBodyRequest()); !errors.Is(err, files.ErrRequestDataTooBig) {
		t.Fatalf("ReadBody: error %v, want ErrRequestDataTooBig", err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeGetTests.test_size_not_exceeded
func TestDataUploadMaxMemorySizeGetSizeNotExceeded(t *testing.T) {
	uploadLimits(t, 3, -1, -1)
	if _, err := files.ReadBody(getBodyRequest()); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeGetTests.test_no_limit
func TestDataUploadMaxMemorySizeGetNoLimit(t *testing.T) {
	uploadLimits(t, 0, -1, -1)
	if _, err := files.ReadBody(getBodyRequest()); err != nil {
		t.Fatal(err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxMemorySizeGetTests.test_empty_content_length
//
// Go: an unknown Content-Length is -1.
func TestDataUploadMaxMemorySizeGetEmptyContentLength(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	r.ContentLength = -1
	if _, err := files.ReadBody(r); err != nil {
		t.Fatal(err)
	}
}

// No Django test exists: a body without a Content-Length is held to the
// limit as it is read, and ReadBody leaves the body in place for a second
// read, as Django keeps request.body.
func TestReadBodyChunkedAndReread(t *testing.T) {
	uploadLimits(t, 2, -1, -1)
	r := getBodyRequest()
	r.ContentLength = -1
	if _, err := files.ReadBody(r); !errors.Is(err, files.ErrRequestDataTooBig) {
		t.Fatalf("ReadBody: error %v, want ErrRequestDataTooBig", err)
	}

	uploadLimits(t, 0, -1, -1)
	r = formPostRequest()
	body, err := files.ReadBody(r)
	if err != nil || string(body) != "a=1&a=2&a=3\r\n" {
		t.Fatalf("ReadBody = %q, %v", body, err)
	}
	data, _, err := files.ParseForm(r)
	if err != nil || len(data["a"]) != 3 {
		t.Fatalf("ParseForm after ReadBody = %v, %v", data, err)
	}
}

// No Go counterpart: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsGet.test_get_max_fields_exceeded:
// the query string is r.URL.Query(), which net/http parses without a limit
// on the fields. The request line is held to http.Server.MaxHeaderBytes,
// and Go's maps resist the hash flooding that the limit guards against.

// No Go counterpart: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsGet.test_get_max_fields_not_exceeded:
// see test_get_max_fields_exceeded.

// multipartFieldsRequest is the request of
// DataUploadMaxNumberOfFieldsMultipartPost.
func multipartFieldsRequest() *http.Request {
	return postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition: form-data; name="name1"`,
		"",
		"value1",
		"--boundary",
		`Content-Disposition: form-data; name="name2"`,
		"",
		"value2",
		"--boundary--",
	))
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsMultipartPost.test_number_exceeded
func TestDataUploadMaxNumberOfFieldsMultipartPostNumberExceeded(t *testing.T) {
	uploadLimits(t, -1, 1, -1)
	r := multipartFieldsRequest()
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, files.ErrTooManyFieldsSent) ||
		err.Error() != "The number of GET/POST parameters exceeded settings.DATA_UPLOAD_MAX_NUMBER_FIELDS." {
		t.Fatalf("ParseForm: error %v, want ErrTooManyFieldsSent", err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsMultipartPost.test_number_not_exceeded
func TestDataUploadMaxNumberOfFieldsMultipartPostNumberNotExceeded(t *testing.T) {
	uploadLimits(t, -1, 2, -1)
	assertParseForm(t, multipartFieldsRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsMultipartPost.test_no_limit
func TestDataUploadMaxNumberOfFieldsMultipartPostNoLimit(t *testing.T) {
	uploadLimits(t, -1, 0, -1)
	assertParseForm(t, multipartFieldsRequest(), nil)
}

// multipartFilesRequest is the request of
// DataUploadMaxNumberOfFilesMultipartPost.
func multipartFilesRequest() *http.Request {
	return postRequest(multipartType, multipartBody(
		"--boundary",
		`Content-Disposition: form-data; name="name1"; filename="name1.txt"`,
		"",
		"value1",
		"--boundary",
		`Content-Disposition: form-data; name="name2"; filename="name2.txt"`,
		"",
		"value2",
		"--boundary--",
	))
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFilesMultipartPost.test_number_exceeded
func TestDataUploadMaxNumberOfFilesMultipartPostNumberExceeded(t *testing.T) {
	uploadLimits(t, -1, -1, 1)
	r := multipartFilesRequest()
	_, _, err := files.ParseForm(r)
	if !errors.Is(err, files.ErrTooManyFilesSent) ||
		err.Error() != "The number of files exceeded settings.DATA_UPLOAD_MAX_NUMBER_FILES." {
		t.Fatalf("ParseForm: error %v, want ErrTooManyFilesSent", err)
	}
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFilesMultipartPost.test_number_not_exceeded
func TestDataUploadMaxNumberOfFilesMultipartPostNumberNotExceeded(t *testing.T) {
	uploadLimits(t, -1, -1, 2)
	assertParseForm(t, multipartFilesRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFilesMultipartPost.test_no_limit
func TestDataUploadMaxNumberOfFilesMultipartPostNoLimit(t *testing.T) {
	uploadLimits(t, -1, -1, 0)
	assertParseForm(t, multipartFilesRequest(), nil)
}

// formFieldsRequest is the request of DataUploadMaxNumberOfFieldsFormPost.
func formFieldsRequest() *http.Request {
	return postRequest("application/x-www-form-urlencoded", "a=1&a=2&a=3\r\n")
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsFormPost.test_number_exceeded
func TestDataUploadMaxNumberOfFieldsFormPostNumberExceeded(t *testing.T) {
	uploadLimits(t, -1, 2, -1)
	assertParseForm(t, formFieldsRequest(), files.ErrTooManyFieldsSent)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsFormPost.test_number_not_exceeded
func TestDataUploadMaxNumberOfFieldsFormPostNumberNotExceeded(t *testing.T) {
	uploadLimits(t, -1, 3, -1)
	assertParseForm(t, formFieldsRequest(), nil)
}

// Ported from Django: tests/requests_tests/test_data_upload_settings.py::DataUploadMaxNumberOfFieldsFormPost.test_no_limit
func TestDataUploadMaxNumberOfFieldsFormPostNoLimit(t *testing.T) {
	uploadLimits(t, -1, 0, -1)
	assertParseForm(t, formFieldsRequest(), nil)
}

// No Django test exists: a body that net/http parsed before ParseForm, as
// for the csrf middleware, is held to the limits too.
func TestDataUploadLimitsAfterEarlierParse(t *testing.T) {
	uploadLimits(t, -1, 1, -1)
	r := multipartFieldsRequest()
	_ = r.PostFormValue("name1")
	assertParseForm(t, r, files.ErrTooManyFieldsSent)
}

// No Django test exists: the defaults are Django's.
func TestDataUploadDefaults(t *testing.T) {
	cfg := files.DefaultConfig()
	if cfg.DataUploadMaxMemorySize != 2621440 || cfg.DataUploadMaxNumberFields != 1000 || cfg.DataUploadMaxNumberFiles != 100 {
		t.Fatalf("DefaultConfig limits = %d, %d, %d, want 2621440, 1000, 100",
			cfg.DataUploadMaxMemorySize, cfg.DataUploadMaxNumberFields, cfg.DataUploadMaxNumberFiles)
	}
}
