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

// Django's QueryDict is url.Values in Go: request.GET is r.URL.Query() and
// request.POST the url.Values of files.ParseForm. Where Django reads one
// value of a repeated key, djangogo reads the last one too (the widgets of
// package forms, request.GET in templates).
//
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_create_with_no_args: tests the constructor of the MultiValueDict; url.ParseQuery("") is an empty url.Values
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_missing_key: KeyError of __getitem__; url.Values.Get returns the empty string
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_immutability: a url.Values is a map and has no immutable mode
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_immutable_get_with_default: dict.get with a default argument
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_immutable_basic_operations: the dict API of QueryDict (getlist, items, lists, len); url.Values is a standard map
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_single_key_value: the dict API and immutability of QueryDict; url.Values is a standard map
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_urlencode: QueryDict.urlencode(safe=...); url.Values.Encode has no safe characters and djangogo does not wrap it
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_urlencode_int: a non-string value in a QueryDict; url.Values holds strings only
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_mutable_copy: QueryDict.copy returns a mutable dict; a url.Values is always mutable
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_mutable_delete: del of a key of a mutable QueryDict; url.Values.Del
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_basic_mutable_operations: the MultiValueDict API (setlist, appendlist, pop, setdefault, clear); url.Values is a standard map
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_multiple_keys: the dict API and immutability of QueryDict; url.Values is a standard map
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_pickle: pickling
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_update_from_querydict: MultiValueDict.update; url.Values is a standard map
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_non_default_encoding: djangogo reads request data as UTF-8 and refuses a form body in another charset (files.ErrNonUTF8Form)
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_querydict_fromkeys: the fromkeys class method of Python's dict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_with_nonempty_value: the fromkeys class method of Python's dict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_is_immutable_by_default: the fromkeys class method and the immutable mode of QueryDict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_mutable_override: the fromkeys class method and the immutable mode of QueryDict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_duplicates_in_fromkeys_iterable: the fromkeys class method of Python's dict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_with_nondefault_encoding: request data are UTF-8 (see test_non_default_encoding)
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_empty_iterable: the fromkeys class method of Python's dict
// No Go counterpart: tests/httpwrappers/tests.py::QueryDictTests.test_fromkeys_noniterable: a TypeError for a non-iterable argument; Go checks the type at compile time

// A djangogo view writes its response to an http.ResponseWriter. There is no
// HttpResponse object whose content can be assigned, iterated or read back,
// and the headers are an http.Header.
//
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_headers_type: header values are Go strings written as they are; there are no bytes values and no MIME encoding of non-Latin-1 text
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_dict_behavior: http.Header.Get returns the empty string for a missing header
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_non_string_content: http.ResponseWriter.Write takes bytes
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_memoryview_content: http.ResponseWriter.Write takes bytes
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_iter_content: there is no content attribute that takes an iterable
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_iterator_isnt_rewound: a response is not iterated
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_lazy_content: lazy strings are a Python feature
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_file_interface: the response is the io.Writer; there is no tell
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_stream_interface: the response is the io.Writer; there is no getvalue or writelines
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_header_deletion: http.Header.Del of a missing header does nothing
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_instantiate_with_headers: http.Header canonicalizes the case of names
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_content_type: WithContentType sets the type of Render and JSONResponse (see RenderTests.test_render_with_content_type in django_shortcuts_test.go)
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_content_type_headers: there is no headers argument; a view sets w.Header() itself
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_content_type_mutually_exclusive: there is no headers argument to conflict with WithContentType
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_text_updates_when_content_updates: there is no content attribute; djangotest.Response.Content is the body the client received
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseTests.test_text_charset: the body is bytes; djangotest.Response.Content does not decode a charset
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseHeadersTestCase.test_headers: the dict API of HttpResponse; the headers are an http.Header
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseHeadersTestCase.test_headers_as_iterable_of_tuple_pairs: there is no headers argument
// No Go counterpart: tests/httpwrappers/tests.py::HttpResponseHeadersTestCase.test_headers_bytestring: header values are Go strings; there are no bytes values

// A streaming response is a handler that writes chunks to the
// http.ResponseWriter and flushes them with http.ResponseController.
//
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_streaming_response: there is no response object with streaming_content
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_repr: Python repr
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_async_streaming_response: async iterators
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_async_streaming_response_warning: async iterators
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_sync_streaming_response_warning: async iterators
// No Go counterpart: tests/httpwrappers/tests.py::StreamingHttpResponseTests.test_text_attribute_error: there is no response object with a text attribute

// serveHeaders answers one GET request through a real HTTP server with a
// handler that sets the headers with set, and returns the response the
// client received. Unlike httptest.ResponseRecorder, the server writes the
// headers to the wire.
func serveHeaders(t *testing.T, set func(h http.Header)) *http.Response {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		set(w.Header())
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}

// Go: net/http never folds a header value over several lines, which is what
// Python's email package did with long values. The values arrive as they
// were set.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseTests.test_long_line
func TestHTTPResponseLongLine(t *testing.T) {
	for _, value := range []string{
		`attachment; filename="zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz a` + "̈" + `"`,
		`attachment; filename="EdelRot_Blu` + "̈" + `te (3)-0.JPG"`,
	} {
		resp := serveHeaders(t, func(h http.Header) { h.Set("Content-Disposition", value) })
		djangotest.AssertEqual(t, resp.Header.Values("Content-Disposition"), []string{value})
	}
}

// assertNoHeaderInjection checks that a header set with a CR or LF in its
// name or value reaches the client as no header at all or as one header
// without the line break, and that no second header was smuggled in.
func assertNoHeaderInjection(t *testing.T, key, value string) {
	t.Helper()
	resp := serveHeaders(t, func(h http.Header) { h[key] = []string{value} })
	for name, values := range resp.Header {
		for _, v := range values {
			if strings.ContainsAny(name+v, "\r\n") {
				t.Errorf("header %q: %q kept a line break", name, v)
			}
		}
	}
	for _, smuggled := range []string{"Str", "Other"} {
		if _, ok := resp.Header[smuggled]; ok {
			t.Errorf("header %q: %q injected the header %s", key, value, smuggled)
		}
	}
}

// Go: there is no BadHeaderError. When net/http writes the response it drops
// a header whose name is not a token and turns a CR or LF in a value into a
// space, so a line break cannot start a new header. The handler sees no
// error.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseTests.test_newlines_in_headers
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseHeadersTestCase.test_newlines_in_headers
func TestHTTPResponseNewlinesInHeaders(t *testing.T) {
	assertNoHeaderInjection(t, "test\rstr", "test")
	assertNoHeaderInjection(t, "test\nstr", "test")
	resp := serveHeaders(t, func(h http.Header) { h["Test"] = []string{"a\r\nStr: b"} })
	djangotest.AssertEqual(t, resp.Header.Get("Test"), "a  Str: b")
}

// Go: header names and values are Go strings, so the bytes pairs of Django
// are the same strings. See TestHTTPResponseNewlinesInHeaders.
//
// Ported from Django: tests/httpwrappers/tests.py::HttpResponseTests.test_encoded_with_newlines_in_headers
func TestHTTPResponseEncodedWithNewlinesInHeaders(t *testing.T) {
	for _, pair := range [][2]string{
		{"†\nother", "test"},
		{"test", "†\nother"},
	} {
		assertNoHeaderInjection(t, pair[0], pair[1])
	}
}

// closeRecorder is a file that records whether it was closed.
type closeRecorder struct {
	*strings.Reader
	closed bool
}

// Close records the call.
func (c *closeRecorder) Close() error {
	c.closed = true
	return nil
}

// Go: a file is served with FileResponse, which closes it when the body is
// written, as Django closes the file with the response. There is no response
// object whose content could be replaced by a second file.
//
// Ported from Django: tests/httpwrappers/tests.py::FileCloseTests.test_response
// Ported from Django: tests/httpwrappers/tests.py::FileCloseTests.test_streaming_response
func TestFileCloseResponse(t *testing.T) {
	file1 := &closeRecorder{Reader: strings.NewReader("abc\n")}
	rec := httptest.NewRecorder()
	if err := views.FileResponse(rec, file1); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, file1.closed, true)
	djangotest.AssertEqual(t, rec.Body.String(), "abc\n")
}

// requestCookies returns the cookies a djangogo handler reads from a request
// with the given Cookie header. Every package reads them with
// http.Request.Cookie, which returns the first cookie of a name, where
// Django's parse_cookie fills request.COOKIES.
func requestCookies(header string) map[string]string {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Cookie", header)
	out := map[string]string{}
	for _, c := range r.Cookies() {
		if _, ok := out[c.Name]; !ok {
			out[c.Name] = c.Value
		}
	}
	return out
}

// Go: a cookie value holds no semicolon. SetCookie refuses the value instead
// of writing it with octal escapes, which net/http would not read back, so
// no Set-Cookie header carries the semicolon or the comma.
//
// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_encode
//
// Semicolons and commas are encoded.
func TestCookieEncode(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := views.SetCookie(rec, &http.Cookie{Name: "test", Value: "An,awkward;value"}); err == nil {
		t.Fatal("SetCookie accepted a value with a semicolon")
	}
	djangotest.AssertEqual(t, rec.Header().Values("Set-Cookie"), []string(nil))
}

// No Go counterpart: tests/httpwrappers/tests.py::CookieTests.test_decode: the
// value cannot be set (see TestCookieEncode), and net/http does not decode the
// octal escapes of Python's SimpleCookie.

// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_nonstandard_keys
//
// A single non-standard cookie name doesn't affect all cookies (#13007).
func TestCookieNonstandardKeys(t *testing.T) {
	if _, ok := requestCookies("good_cookie=yes;bad:cookie=yes")["good_cookie"]; !ok {
		t.Error("good_cookie is missing")
	}
}

// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_repeated_nonstandard_keys
//
// A repeated non-standard name doesn't affect all cookies (#15852).
func TestCookieRepeatedNonstandardKeys(t *testing.T) {
	if _, ok := requestCookies("a:=b; a:=c; good_cookie=yes")["good_cookie"]; !ok {
		t.Error("good_cookie is missing")
	}
}

// Go: net/http follows RFC 6265 where parse_cookie follows document.cookie.
// It skips a cookie whose name is not a token, such as "key:term", or whose
// value has a character outside the cookie octets, such as a backslash, and
// keeps the cookies around it.
//
// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_python_cookies
func TestCookiePythonCookies(t *testing.T) {
	djangotest.AssertEqual(t, requestCookies("chips=ahoy; vienna=finger"),
		map[string]string{"chips": "ahoy", "vienna": "finger"})
	// Django: {"keebler": '"E=mc2', "L": '\\"Loves\\"', "fudge": "\\012", "": '"'}.
	djangotest.AssertEqual(t, requestCookies(`keebler="E=mc2; L=\"Loves\"; fudge=\012;"`),
		map[string]string{})
	// Illegal cookies that have an '=' char in an unquoted value.
	djangotest.AssertEqual(t, requestCookies("keebler=E=mc2"), map[string]string{"keebler": "E=mc2"})
	// Django keeps a cookie with ':' in its name.
	djangotest.AssertEqual(t, requestCookies("key:term=value:term"), map[string]string{})
	// Cookies with '[' and ']'.
	djangotest.AssertEqual(t, requestCookies("a=b; c=[; d=r; f=h"),
		map[string]string{"a": "b", "c": "[", "d": "r", "f": "h"})
}

// Go: the first cookie of a name wins. A browser sends the cookie with the
// longest path first (RFC 6265, section 5.4), so the first one belongs to the
// page; parse_cookie keeps the last.
//
// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_cookie_edgecases
func TestCookieEdgecases(t *testing.T) {
	// Cookies that RFC 6265 allows.
	djangotest.AssertEqual(t, requestCookies("a=b; Domain=example.com"),
		map[string]string{"a": "b", "Domain": "example.com"})
	djangotest.AssertEqual(t, requestCookies("a=b; h=i; a=c"), map[string]string{"a": "b", "h": "i"})
}

// Go: net/http drops what RFC 6265 forbids and parse_cookie keeps: chunks
// without a name, names with spaces or separators, and values with a double
// quote or a character outside ASCII. The valid cookies around them stay.
//
// Ported from Django: tests/httpwrappers/tests.py::CookieTests.test_invalid_cookies
//
// Cookie strings that go against RFC 6265 but browsers will send if set via
// document.cookie.
func TestCookieInvalidCookies(t *testing.T) {
	// Chunks without an equals sign appear as unnamed values per
	// https://bugzilla.mozilla.org/show_bug.cgi?id=169091
	if _, ok := requestCookies("abc=def; unnamed; django_language=en")["django_language"]; !ok {
		t.Error("django_language is missing")
	}
	// Django: {"a": "b", "": '"', "c": "d"}.
	djangotest.AssertEqual(t, requestCookies(`a=b; "; c=d`), map[string]string{"a": "b", "c": "d"})
	// Django: {"a b c": "d e = f", "gh": "i"}.
	djangotest.AssertEqual(t, requestCookies("a b c=d e = f; gh=i"), map[string]string{"gh": "i"})
	// Django: {"a   b,c<>@:/[]?{}": 'd  "  =e,f g'}.
	djangotest.AssertEqual(t, requestCookies(`a   b,c<>@:/[]?{}=d  "  =e,f g`), map[string]string{})
	// Django: {"saint": "André Bessette"}.
	djangotest.AssertEqual(t, requestCookies("saint=André Bessette"), map[string]string{})
	// Django: {"": "b", "c": ""}.
	djangotest.AssertEqual(t, requestCookies("  =  b  ;  ;  =  ;   c  =  ;  "), map[string]string{"c": ""})
}

// Python's SimpleCookie is http.Cookie in Go: views.SetCookie writes one and
// djangotest.Response.Cookies reads them back.
//
// No Go counterpart: tests/httpwrappers/tests.py::CookieTests.test_samesite: parses a Set-Cookie line with Python's SimpleCookie; the SameSite of a response cookie is tested by the SetCookie ports
// No Go counterpart: tests/httpwrappers/tests.py::CookieTests.test_httponly_after_load: the morsel API of Python's SimpleCookie
// No Go counterpart: tests/httpwrappers/tests.py::CookieTests.test_load_dict: the load method of Python's SimpleCookie
// No Go counterpart: tests/httpwrappers/tests.py::CookieTests.test_pickle: pickling
