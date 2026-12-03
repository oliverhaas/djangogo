package views_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/views"
)

// httpwrappersRedirectors are Django's HttpResponseRedirect and
// HttpResponsePermanentRedirect.
var httpwrappersRedirectors = map[string]views.Redirector{
	"HttpResponseRedirect":          {},
	"HttpResponsePermanentRedirect": {Permanent: true},
}

// redirectToURL answers a GET request with rd.ToURL(target) and returns the
// recorder and the error.
func redirectToURL(rd views.Redirector, target string) (*httptest.ResponseRecorder, error) {
	rec := httptest.NewRecorder()
	err := rd.ToURL(rec, httptest.NewRequest(http.MethodGet, "/", nil), target)
	return rec, err
}

// Ported from Django: tests/httpwrappers/tests.py::HttpResponseTests.test_redirect_url_max_length
func TestHTTPResponseRedirectURLMaxLength(t *testing.T) {
	baseURL := "https://example.com/"
	for _, length := range []int{views.MaxURLRedirectLength - 1, views.MaxURLRedirectLength} {
		longURL := baseURL + strings.Repeat("x", length-len(baseURL))
		for name, rd := range httpwrappersRedirectors {
			rec, err := redirectToURL(rd, longURL)
			if err != nil {
				t.Fatalf("%s of %d characters: %v", name, length, err)
			}
			djangotest.AssertEqual(t, rec.Header().Get("Location"), longURL)
		}
	}
}

// Ported from Django: tests/httpwrappers/tests.py::HttpResponseTests.test_unsafe_redirect
func TestHTTPResponseUnsafeRedirect(t *testing.T) {
	badURLs := []string{
		`data:text/html,<script>window.alert("xss")</script>`,
		"mailto:test@example.com",
		"file:///etc/passwd",
		strings.Repeat("é", views.MaxURLRedirectLength+1),
	}
	for _, url := range badURLs {
		for name, rd := range httpwrappersRedirectors {
			_, err := redirectToURL(rd, url)
			if !errors.Is(err, views.ErrDisallowedRedirect) {
				t.Errorf("%s(%.40q) error = %v, want a disallowed redirect", name, url, err)
			}
		}
	}
}

// Go: the body is written after the redirect, as for any response.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_redirect
func TestHTTPResponseSubclassesRedirect(t *testing.T) {
	rec, err := redirectToURL(views.Redirector{}, "/redirected/")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Code, http.StatusFound)
	djangotest.AssertEqual(t, rec.Header().Get("Location"), "/redirected/")

	rec, err = redirectToURL(views.Redirector{}, "/redirected/")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = rec.WriteString("The resource has temporarily moved")
	djangotest.AssertEqual(t, rec.Code, http.StatusFound)
	if !strings.Contains(rec.Body.String(), "The resource has temporarily moved") {
		t.Errorf("body = %q, want the content", rec.Body.String())
	}
}

// lazyString is a fmt.Stringer, the counterpart of Django's lazystr.
type lazyString func() string

// String calls the function.
func (s lazyString) String() string { return s() }

// Go: Redirector.To takes a fmt.Stringer; ToURL takes a string.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_redirect_lazy
func TestHTTPResponseSubclassesRedirectLazy(t *testing.T) {
	rec := httptest.NewRecorder()
	target := lazyString(func() string { return "/redirected/" })
	if err := (views.Redirector{}).To(rec, httptest.NewRequest(http.MethodGet, "/", nil), target); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Header().Get("Location"), "/redirected/")
}

// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_redirect_modifiers
func TestHTTPResponseSubclassesRedirectModifiers(t *testing.T) {
	cases := []struct {
		rd             views.Redirector
		content        string
		wantStatusCode int
	}{
		{views.Redirector{}, "Moved temporarily", http.StatusFound},
		{views.Redirector{PreserveRequest: true}, "Moved temporarily preserve method", http.StatusTemporaryRedirect},
		{views.Redirector{Permanent: true}, "Moved permanently", http.StatusMovedPermanently},
		{views.Redirector{Permanent: true, PreserveRequest: true}, "Moved permanently preserve method", http.StatusPermanentRedirect},
	}
	for _, c := range cases {
		rec, err := redirectToURL(c.rd, "/redirected/")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = rec.WriteString(c.content)
		djangotest.AssertEqual(t, rec.Code, c.wantStatusCode)
		djangotest.AssertEqual(t, rec.Body.String(), c.content)
		djangotest.AssertEqual(t, rec.Header().Get("Location"), "/redirected/")
	}
}

// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_redirect_repr
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_invalid_redirect_repr
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_not_modified_repr
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_not_allowed_repr
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_not_allowed_repr_no_content_type
func TestHTTPResponseSubclassesRepr(t *testing.T) {
	t.Skip("a response is written to an http.ResponseWriter; there is no response object to show")
}

// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_not_modified
func TestHTTPResponseSubclassesNotModified(t *testing.T) {
	t.Skip("write http.StatusNotModified; net/http refuses a body for it")
}

// Go: the body is written after the response head, as for any response.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseSubclassesTests.test_not_allowed
func TestHTTPResponseSubclassesNotAllowed(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	views.NotAllowed(rec, request, http.MethodGet)
	djangotest.AssertEqual(t, rec.Code, http.StatusMethodNotAllowed)
	djangotest.AssertEqual(t, rec.Header().Get("Allow"), "GET")

	rec = httptest.NewRecorder()
	views.NotAllowed(rec, request, http.MethodGet)
	_, _ = rec.WriteString("Only the GET method is allowed")
	djangotest.AssertEqual(t, rec.Code, http.StatusMethodNotAllowed)
	if !strings.Contains(rec.Body.String(), "Only the GET method is allowed") {
		t.Errorf("body = %q, want the content", rec.Body.String())
	}
}

// jsonResponse writes v with views.JSONResponse and returns the body.
func jsonResponse(t *testing.T, v any, opts ...views.ResponseOption) string {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := views.JSONResponse(rec, v, opts...); err != nil {
		t.Fatal(err)
	}
	return rec.Body.String()
}

// jsonLoads decodes the JSON of body.
func jsonLoads(t *testing.T, body string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return v
}

// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_non_ascii
func TestJSONResponseNonASCII(t *testing.T) {
	data := map[string]any{"key": "łóżko"}
	djangotest.AssertJSONEqual(t, jsonResponse(t, data), data)
}

// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_raises_type_error_with_default_setting
func TestJSONResponseRaisesTypeErrorWithDefaultSetting(t *testing.T) {
	t.Skip("JSONResponse has no safe switch: the type of the value is checked by the compiler")
}

// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_text
func TestJSONResponseText(t *testing.T) {
	djangotest.AssertEqual(t, jsonLoads(t, jsonResponse(t, "foobar")), any("foobar"))
}

// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_list
func TestJSONResponseList(t *testing.T) {
	djangotest.AssertJSONEqual(t, jsonResponse(t, []string{"foo", "bar"}), []any{"foo", "bar"})
}

// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_uuid
func TestJSONResponseUUID(t *testing.T) {
	u := orm.NewUUID()
	djangotest.AssertEqual(t, jsonLoads(t, jsonResponse(t, u)), any(u.String()))
}

// fooBarJSON encodes as {"foo": "bar"}, whatever it holds.
type fooBarJSON struct{}

// MarshalJSON returns {"foo": "bar"}.
func (fooBarJSON) MarshalJSON() ([]byte, error) { return []byte(`{"foo": "bar"}`), nil }

// Go: encoding/json has no encoder class; a value that implements
// json.Marshaler chooses its own encoding.
//
// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_custom_encoder
func TestJSONResponseCustomEncoder(t *testing.T) {
	djangotest.AssertJSONEqual(t, jsonResponse(t, fooBarJSON{}), map[string]any{"foo": "bar"})
}

// Go: views.WithJSONIndent is the indent of Django's json_dumps_params.
//
// Ported from Django: tests/httpwrappers/tests.py::JsonResponseTests.test_json_response_passing_arguments_to_json_dumps
func TestJSONResponsePassingArgumentsToJSONDumps(t *testing.T) {
	body := jsonResponse(t, map[string]any{"foo": "bar"}, views.WithJSONIndent("  "))
	djangotest.AssertEqual(t, body, "{\n  \"foo\": \"bar\"\n}")
}
