package urls_test

import (
	"net/url"
	"testing"
)

// Ported from Django: tests/requests_tests/tests.py::RequestsTests.test_wsgirequest_path_info
// Go: a browser sends the path percent-encoded, and net/http decodes it into
// r.URL.Path. A path that is not UTF-8 keeps its bytes there, and
// r.URL.EscapedPath gives the percent-encoded form that Django keeps in
// request.path.
func TestRequestPathInfo(t *testing.T) {
	// Regression for #19468
	_, path, _, _ := pathsOf("", "/"+url.PathEscape("سلام")+"/")
	if path != "/سلام/" {
		t.Errorf("path = %q, want %q", path, "/سلام/")
	}

	// The URL can be incorrectly encoded in a non-UTF-8 encoding (#26971).
	// It is impossible to decide the (wrong) encoding of the URL, so the
	// escaped path keeps it percent-encoded.
	_, path, _, escaped := pathsOf("", "/caf%E9/")
	if path != "/caf\xe9/" || escaped != "/caf%E9/" {
		t.Errorf("path = %q, escaped = %q, want %q and %q", path, escaped, "/caf\xe9/", "/caf%E9/")
	}
}
