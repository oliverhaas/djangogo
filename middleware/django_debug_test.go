package middleware_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports from Django's
// tests/view_tests/tests/test_debug.py. Django builds an ExceptionReporter for
// a request and an exception, or lets the view raises500 return the technical
// 500 response. Here a view panics inside Recover with Debug on, and the tests
// read the page it answers with. A Python exception class becomes the Go type
// of the panic value.

// cleansedSubstitute is what the page shows in place of a sensitive value
// (SafeExceptionReporterFilter.cleansed_substitute).
const cleansedSubstitute = "********************"

// raises500 is the port of the raises500 view: it panics with value.
func raises500(value any) http.Handler {
	return http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(value)
	})
}

// withJacob gives the requests of view the user "jacob" for the report, the
// User of Django's ExceptionReporterTests.
func withJacob(view http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		view.ServeHTTP(w, middleware.WithReportUser(r, func(context.Context) (string, error) { return "jacob", nil }))
	})
}

// technical500 wraps view in Recover with Debug on and the log discarded.
func technical500(view http.Handler) http.Handler {
	return middleware.Recover(middleware.RecoverOptions{Debug: true, Log: io.Discard})(view)
}

// debugRow is the table row of the debug page for a variable and the Python
// repr of its value, as Django's template renders it.
func debugRow(name, value string) string {
	return "<td>" + name + `</td><td class="code"><pre>&#x27;` + value + "&#x27;</pre></td>"
}

// fileData is the upload of DebugViewTests.test_files.
func fileData() djangotest.Multipart {
	return djangotest.Multipart{
		Values: url.Values{"name": {"Ringo"}},
		Files: files.UploadedFiles{
			"file_data.txt": {files.NewSimpleUploadedFile("file_data.txt", []byte("haha"), "text/plain")},
		},
	}
}

// Go: the values of the form come along, to show the POST section of a
// multipart body.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_files
func TestFiles(t *testing.T) {
	c := djangotest.NewClient(t, technical500(raises500(errors.New("boom"))))
	resp := c.Get("/raises/")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)

	resp = c.Post("/raises/", fileData())
	djangotest.AssertContains(t, resp, "file_data.txt", djangotest.StatusCode(500))
	djangotest.AssertNotContains(t, resp, "haha", djangotest.StatusCode(500))
}

// No Django test exists: the FILES section names each file with its content
// type, on the HTML and on the plain text page, whether the view parsed the
// form or not, and a body of another type gives no POST data.
func TestFilesSection(t *testing.T) {
	parsing := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
		}
		panic("boom")
	})
	row := `<tr><td>file_data.txt</td><td class="code"><pre>&lt;UploadedFile: file_data.txt (text/plain)&gt;</pre></td></tr>`
	for _, view := range []http.Handler{raises500("boom"), parsing} {
		c := djangotest.NewClient(t, technical500(view))
		resp := c.Post("/raises/", fileData())
		djangotest.AssertContains(t, resp, `<h3 id="files-info">FILES</h3>`, djangotest.StatusCode(500))
		djangotest.AssertContains(t, resp, row, djangotest.StatusCode(500), djangotest.HTML())
		djangotest.AssertContains(t, resp, debugRow("name", "Ringo"), djangotest.StatusCode(500), djangotest.HTML())
		resp = c.Post("/raises/", fileData(), plainText)
		djangotest.AssertContains(t, resp,
			"\nFILES:\nfile_data.txt = <UploadedFile: file_data.txt (text/plain)>\n", djangotest.StatusCode(500))
	}

	c := djangotest.NewClient(t, technical500(raises500("boom")))
	resp := c.Post("/raises/", `{"name": "Ringo"}`, djangotest.ContentType("application/json"))
	djangotest.AssertContains(t, resp, "<p>No POST data</p>", djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp, "<p>No FILES data</p>", djangotest.StatusCode(500))
}

// No Django test exists: the URL of the request on the technical 500 page has
// the scheme that IsSecure reports, as Django's request.scheme follows
// SECURE_PROXY_SSL_HEADER, and the host of the X-Forwarded-Host header with
// UseXForwardedHost, as Django's _get_raw_host does with
// USE_X_FORWARDED_HOST.
func TestTechnical500RequestURLBehindProxy(t *testing.T) {
	proxy := []string{"HTTP_X_FORWARDED_PROTO", "https"}
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:    true,
		Log:      io.Discard,
		IsSecure: func(r *http.Request) bool { return middleware.IsSecure(r, proxy) },
		// Recover is outside AllowedHosts, as in the default stack.
		UseXForwardedHost: true,
	})(middleware.AllowedHosts(middleware.AllowedHostsOptions{
		AllowedHosts:      []string{"example.com"},
		UseXForwardedHost: true,
	})(raises500("boom")))
	c := djangotest.NewClient(t, handler)
	proto := djangotest.Header("X-Forwarded-Proto", "https")
	host := djangotest.Header("X-Forwarded-Host", "example.com")
	resp := c.Get("/raises/?a=1", proto, host)
	djangotest.AssertContains(t, resp, `<th scope="row">Request URL:</th><td>https://example.com/raises/?a=1</td>`,
		djangotest.StatusCode(500), djangotest.HTML())
	resp = c.Get("/raises/?a=1", proto, host, plainText)
	djangotest.AssertContains(t, resp, "\nRequest URL: https://example.com/raises/?a=1\n", djangotest.StatusCode(500))
}

// TestTechnical500 checks the three landmarks of the technical 500 page and
// the row "Raised during", on the HTML page and on the plain text page.
// Recover knows no resolver: the name of the view comes from its ViewName
// option, as an application sets it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_technical_500
func TestTechnical500(t *testing.T) {
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:    true,
		Log:      io.Discard,
		ViewName: func(*http.Request) string { return "view_tests.views.raises500" },
	})(raises500(errors.New("boom")))
	c := djangotest.NewClient(t, handler)
	resp := c.Get("/raises500/")
	djangotest.AssertContains(t, resp, `<header id="summary">`, djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp, `<main id="info">`, djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp, `<footer id="explanation">`, djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp,
		`<th scope="row">Raised during:</th><td>view_tests.views.raises500</td>`,
		djangotest.StatusCode(500), djangotest.HTML())
	resp = c.Get("/raises500/", plainText)
	djangotest.AssertContains(t, resp, "Raised during: view_tests.views.raises500", djangotest.StatusCode(500))
}

// TestSafestringInException checks that markup in the panic value is escaped
// everywhere it is shown: below the heading, in the summary table, and at the
// top of the traceback.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::DebugViewTests.test_safestring_in_exception
func TestSafestringInException(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("<script>alert(1);</script>"))).Get("/safestring_exception/")
	djangotest.AssertNotContains(t, resp, "<script>alert(1);</script>", djangotest.StatusCode(500))
	djangotest.AssertContains(t, resp, "&lt;script&gt;alert(1);&lt;/script&gt;",
		djangotest.Count(3), djangotest.StatusCode(500))
}

// TestRequestAndException checks that a simple exception report can be
// generated. The Go type of an errors.New value stands for ValueError.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_request_and_exception
func TestRequestAndException(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(withJacob(raises500(errors.New("Can't find my keys"))))).Get("/test_view/")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	html := resp.Content()
	djangotest.AssertInHTML(t, "<h1>*errors.errorString at /test_view/</h1>", html)
	for _, want := range []string{
		`<pre class="exception_value">Can&#x27;t find my keys</pre>`,
		`<th scope="row">Request Method:</th>`,
		`<th scope="row">Request URL:</th>`,
		`<h3 id="user-info">USER</h3>`,
		"<p>jacob</p>",
		`<th scope="row">Exception Type:</th>`,
		`<th scope="row">Exception Value:</th>`,
		"<h2>Traceback ",
		"<h2>Request information</h2>",
		"<p>No POST data</p>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the debug page lacks %q", want)
		}
	}
	if strings.Contains(html, "<p>Request data not supplied</p>") {
		t.Error("the debug page says the request data was not supplied")
	}
}

// TestDisallowedHost checks that an exception report can be generated even for
// a disallowed host: the page shows the host as the client sent it.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_disallowed_host
func TestDisallowedHost(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("boom"))).Get("/", djangotest.Header("Host", "evil.com"))
	djangotest.AssertContains(t, resp, "http://evil.com/", djangotest.StatusCode(500))
}

// TestRequestWithItemsKey checks that an exception report can be generated for
// requests with "items" in the GET, POST, or COOKIES data. The FILES case is
// left out: the page has no section for uploaded files.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_request_with_items_key
func TestRequestWithItemsKey(t *testing.T) {
	value := debugRow("items", "Oops")
	handler := technical500(raises500("boom"))

	// GET
	resp := djangotest.NewClient(t, handler).Get("/test_view/?items=Oops")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	djangotest.AssertInHTML(t, value, resp.Content())

	// POST
	resp = djangotest.NewClient(t, handler).Post("/test_view/", url.Values{"items": {"Oops"}})
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	djangotest.AssertInHTML(t, value, resp.Content())

	// COOKIES
	c := djangotest.NewClient(t, handler)
	c.SetCookie(&http.Cookie{Name: "items", Value: "Oops"})
	resp = c.Get("/test_view/")
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	djangotest.AssertInHTML(t, value, resp.Content())
}

// TestGetRawInsecureURI checks the request URL the page shows: the scheme, the
// host as the client sent it, and the request target, none of them validated.
// Django reads it from the private method _get_raw_insecure_uri; here it is the
// "Request URL" row. Django's RequestFactory takes two of the four slashes of
// the first URL for an empty authority, while a Go request keeps the target as
// it was sent, so the first expected value has all four.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterTests.test_get_raw_insecure_uri
func TestGetRawInsecureURI(t *testing.T) {
	handler := technical500(raises500("boom"))
	for _, tc := range []struct{ url, expected string }{
		{"////absolute-uri", "http://evil.com////absolute-uri"},
		{"/?foo=bar", "http://evil.com/?foo=bar"},
		{"/path/with:colons", "http://evil.com/path/with:colons"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			resp := djangotest.NewClient(t, handler, djangotest.WithHost("evil.com")).Get(tc.url)
			djangotest.AssertContains(t, resp,
				`<th scope="row">Request URL:</th><td>`+tc.expected+"</td>",
				djangotest.StatusCode(500), djangotest.HTML())
		})
	}
}

// TestCleanseSettingBasic checks through the page what Django checks on
// SafeExceptionReporterFilter.cleanse_setting: an ordinary name keeps its
// value, and a sensitive name shows the substitute.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_setting_basic
func TestCleanseSettingBasic(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("boom"))).Get("/",
		djangotest.Query(url.Values{"TEST": {"TEST"}, "PASSWORD": {"super_secret"}}))
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	html := resp.Content()
	djangotest.AssertInHTML(t, debugRow("TEST", "TEST"), html)
	djangotest.AssertInHTML(t, debugRow("PASSWORD", cleansedSubstitute), html)
	djangotest.AssertNotContains(t, resp, "super_secret", djangotest.StatusCode(500))
}

// TestCleanseSettingIgnoreCase checks that a sensitive name is recognized in
// any case.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_setting_ignore_case
func TestCleanseSettingIgnoreCase(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("boom"))).Get("/",
		djangotest.Query(url.Values{"password": {"super_secret"}}))
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	djangotest.AssertInHTML(t, debugRow("password", cleansedSubstitute), resp.Content())
	djangotest.AssertNotContains(t, resp, "super_secret", djangotest.StatusCode(500))
}

// TestRequestMetaFiltering checks that the values of request headers with a
// sensitive name are cleansed, and the Cookie header with them. Django reads
// the cleansed META from get_safe_request_meta; here the rows of the request
// headers table are read. A Go header is shown under its canonical name, so
// HTTP_API_URL is the header Api-Url.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_request_meta_filtering
func TestRequestMetaFiltering(t *testing.T) {
	headers := []string{
		"Api-Url",
		"A-Signature-Value",
		"My-Key",
		"Password",
		"Secret-Value",
		"Some-Token",
		"The-Auth",
	}
	opts := make([]djangotest.RequestOption, 0, len(headers))
	for _, header := range headers {
		opts = append(opts, djangotest.Header(header, "super secret"))
	}
	c := djangotest.NewClient(t, technical500(raises500("boom")))
	c.SetCookie(&http.Cookie{Name: "flavor", Value: "oatmeal"})
	resp := c.Get("/", opts...)
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)

	html := resp.Content()
	for _, header := range headers {
		t.Run(header, func(t *testing.T) {
			djangotest.AssertInHTML(t, debugRow(header, cleansedSubstitute), html)
		})
	}
	djangotest.AssertInHTML(t, debugRow("Cookie", cleansedSubstitute), html)
	djangotest.AssertNotContains(t, resp, "super secret", djangotest.StatusCode(500))
}

// TestExceptionReportUsesMetaFiltering checks that the page applies the
// filtering of request headers, and so does the plain text page that a
// client accepting application/json gets.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_exception_report_uses_meta_filtering
func TestExceptionReportUsesMetaFiltering(t *testing.T) {
	c := djangotest.NewClient(t, technical500(raises500("boom")))
	resp := c.Get("/raises500/", djangotest.Header("Secret-Header", "super_secret"))
	djangotest.AssertNotContains(t, resp, "super_secret", djangotest.StatusCode(500))
	resp = c.Get("/raises500/", djangotest.Header("Secret-Header", "super_secret"),
		djangotest.Header("Accept", "application/json"))
	djangotest.AssertNotContains(t, resp, "super_secret", djangotest.StatusCode(500))
	if got := resp.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want the plain text page", got)
	}
}

// TestCleanseSessionCookieValue checks that the value of the session cookie is
// never shown. The setting SESSION_COOKIE_NAME is the option SessionCookieName.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::ExceptionReporterFilterTests.test_cleanse_session_cookie_value
func TestCleanseSessionCookieValue(t *testing.T) {
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:             true,
		Log:               io.Discard,
		SessionCookieName: "djangosession",
	})(raises500("boom"))
	c := djangotest.NewClient(t, handler)
	c.SetCookie(&http.Cookie{Name: "djangosession", Value: "should not be displayed"})
	resp := c.Get("/raises500/")
	djangotest.AssertNotContains(t, resp, "should not be displayed", djangotest.StatusCode(500))
}

// plainText is the Accept header of a client that asks for the plain text
// page.
var plainText = djangotest.Header("Accept", "text/plain")

// Go: the traceback is a Go stack, most recent call first.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_request_and_exception
func TestPlainTextRequestAndException(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(withJacob(raises500(errors.New("Can't find my keys"))))).Get("/test_view/", plainText)
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	text := resp.Content()
	for _, want := range []string{
		"*errors.errorString at /test_view/",
		"Can't find my keys",
		"Request Method:",
		"Request URL:",
		"USER: jacob",
		"Exception Type:",
		"Exception Value:",
		"Traceback (most recent call first):",
		"Request information:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the plain text page lacks %q", want)
		}
	}
	if strings.Contains(text, "Request data not supplied") {
		t.Error("the plain text page says the request data was not supplied")
	}
}

// The FILES case is left out, as in TestRequestWithItemsKey.
//
// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_request_with_items_key
func TestPlainTextRequestWithItemsKey(t *testing.T) {
	handler := technical500(raises500("boom"))

	// GET
	resp := djangotest.NewClient(t, handler).Get("/test_view/?items=Oops", plainText)
	djangotest.AssertContains(t, resp, "items = 'Oops'", djangotest.StatusCode(500))

	// POST
	resp = djangotest.NewClient(t, handler).Post("/test_view/", url.Values{"items": {"Oops"}}, plainText)
	djangotest.AssertContains(t, resp, "items = 'Oops'", djangotest.StatusCode(500))

	// COOKIES
	c := djangotest.NewClient(t, handler)
	c.SetCookie(&http.Cookie{Name: "items", Value: "Oops"})
	djangotest.AssertContains(t, c.Get("/test_view/", plainText), "items = 'Oops'", djangotest.StatusCode(500))
}

// Ported from Django: tests/view_tests/tests/test_debug.py::PlainTextReportTests.test_disallowed_host
func TestPlainTextDisallowedHost(t *testing.T) {
	resp := djangotest.NewClient(t, technical500(raises500("boom"))).Get("/",
		djangotest.Header("Host", "evil.com"), plainText)
	djangotest.AssertContains(t, resp, "http://evil.com/", djangotest.StatusCode(500))
}

// No Django test exists: TechnicalErrorPage writes the page of an error with
// its status, its type and the view, takes the session cookie name of the
// Recover around it, and drops its own frames from the traceback.
func TestTechnicalErrorPage(t *testing.T) {
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{
			Err:      errors.New("Malformed request syntax"),
			Type:     "BadRequest",
			Status:   http.StatusBadRequest,
			ViewName: "example.com/app.view",
		})
	})
	handler := middleware.Recover(middleware.RecoverOptions{
		Debug:             true,
		Log:               io.Discard,
		SessionCookieName: "djangosession",
	})(view)
	c := djangotest.NewClient(t, handler)
	c.SetCookie(&http.Cookie{Name: "djangosession", Value: "should not be displayed"})
	resp := c.Get("/view/")
	badRequest := djangotest.StatusCode(http.StatusBadRequest)
	djangotest.AssertContains(t, resp, "<h1>BadRequest at /view/</h1>", badRequest, djangotest.HTML())
	djangotest.AssertContains(t, resp,
		`<th scope="row">Raised during:</th><td>example.com/app.view</td>`, badRequest, djangotest.HTML())
	djangotest.AssertContains(t, resp, "error: BadRequest: Malformed request syntax", badRequest)
	djangotest.AssertNotContains(t, resp, "should not be displayed", badRequest)
	djangotest.AssertNotContains(t, resp, "middleware.TechnicalErrorPage(", badRequest)
	djangotest.AssertNotContains(t, resp, "runtime/debug.Stack(", badRequest)
	if got := resp.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want the HTML page", got)
	}
}
