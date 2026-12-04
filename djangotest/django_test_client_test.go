package djangotest_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/oliverhaas/djangogo/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/sessions"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's tests/test_client/tests.py. They
// run the Go test client against the Go port of the same views (see
// django_views_test.go). The async tests have no Go counterpart; the form
// tests are ported with the forms package.

// send issues a request through the client method named like the Django one,
// the counterpart of getattr(self.client, method)(path, data=data, ...). As in
// Django, GET and HEAD carry data in the query string; OPTIONS and TRACE carry
// none here.
func send(c *djangotest.Client, method, path string, data url.Values, opts ...djangotest.RequestOption) *djangotest.Response {
	switch method {
	case "get":
		return c.Get(path, append(opts, djangotest.Query(data))...)
	case "head":
		return c.Head(path, append(opts, djangotest.Query(data))...)
	case "options":
		return c.Options(path, opts...)
	case "trace":
		return c.Trace(path, opts...)
	case "post":
		return c.Post(path, data, opts...)
	case "put":
		return c.Put(path, data, opts...)
	case "patch":
		return c.Patch(path, data, opts...)
	case "delete":
		return c.Delete(path, data, opts...)
	}
	panic("send: unknown method " + method)
}

// contextValue returns response.context[key], failing the test when the key is
// missing.
func contextValue(t *testing.T, resp *djangotest.Response, key string) any {
	t.Helper()
	v, ok := resp.Context(key)
	if !ok {
		t.Fatalf("context has no %q; rendered templates: %v", key, resp.TemplateNames())
	}
	return v
}

// contextUsername returns response.context["user"].username.
func contextUsername(t *testing.T, resp *djangotest.Response) string {
	t.Helper()
	user, ok := contextValue(t, resp, "user").(*auth.User)
	if !ok || user == nil {
		t.Fatalf("context user is %#v, want a *auth.User", contextValue(t, resp, "user"))
	}
	return user.Username
}

// TestGetView GETs a view.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_get_view
func TestGetView(t *testing.T) {
	c := newSite(t, false).client(t)
	// The data is ignored; the request must still not crash the system.
	resp := c.Get("/get_view/", djangotest.Query(url.Values{"var": {"ò"}}))

	djangotest.AssertContains(t, resp, "This is a test")
	djangotest.AssertEqual(t, contextValue(t, resp, "var"), any("ò"))
	djangotest.AssertEqual(t, resp.Templates[0].Name, "GET Template")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_query_string_encoding
func TestQueryStringEncoding(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/get_view/?var=1�")
	djangotest.AssertEqual(t, contextValue(t, resp, "var"), any("1�"))
}

// TestGetPostView GETs a view that normally expects POSTs.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_get_post_view
func TestGetPostView(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/post_view/")

	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Templates[0].Name, "Empty GET Template")
	djangotest.AssertTemplateUsed(t, resp, "Empty GET Template")
	djangotest.AssertTemplateNotUsed(t, resp, "Empty POST Template")
}

// TestEmptyPost POSTs an empty dictionary to a view.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_empty_post
func TestEmptyPost(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Post("/post_view/", url.Values{})

	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Templates[0].Name, "Empty POST Template")
	djangotest.AssertTemplateNotUsed(t, resp, "Empty GET Template")
	djangotest.AssertTemplateUsed(t, resp, "Empty POST Template")
}

// TestPost POSTs some data to a view.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_post
func TestPost(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Post("/post_view/", url.Values{"value": {"37"}})

	djangotest.AssertContains(t, resp, "Data received")
	djangotest.AssertEqual(t, contextValue(t, resp, "data"), any("37"))
	djangotest.AssertEqual(t, resp.Templates[0].Name, "POST Template")
}

// TestJSONSerialization checks that the test client serializes JSON data. The
// expected values are what encoding/json decodes them to: a JSON number
// arrives as a float64.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_json_serialization
func TestJSONSerialization(t *testing.T) {
	c := newSite(t, false).client(t)
	cases := []struct {
		data     any
		expected any
	}{
		{map[string]int{"value": 37}, map[string]any{"value": float64(37)}},
		{[]any{37, true}, []any{float64(37), true}},
		{[2]any{37, false}, []any{float64(37), false}},
	}
	methods := map[string]func(string, any, ...djangotest.RequestOption) *djangotest.Response{
		"POST": c.Post, "PUT": c.Put, "PATCH": c.Patch, "DELETE": c.Delete,
	}
	for method, call := range methods {
		for i, tc := range cases {
			t.Run(method+"/"+strconv.Itoa(i), func(t *testing.T) {
				resp := call("/json_view/", tc.data, djangotest.ContentType(djangotest.JSONContentType))
				djangotest.AssertContains(t, resp, "Viewing "+method+" page.")
				djangotest.AssertEqual(t, contextValue(t, resp, "data"), tc.expected)
			})
		}
	}
}

// TestPut sends a PUT request. Django passes a dict, which its client sends as
// the dict's repr under the default content type; the port sends that string.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_put
func TestPut(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Put("/put_view/", "{'foo': 'bar'}")

	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Templates[0].Name, "PUT Template")
	djangotest.AssertEqual(t, contextValue(t, resp, "data"), any("{'foo': 'bar'}"))
	djangotest.AssertEqual(t, contextValue(t, resp, "content_length"), any("14"))
}

// TestTrace TRACEs a view.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_trace
func TestTrace(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Trace("/trace_view/")

	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextValue(t, resp, "method"), any("TRACE"))
	djangotest.AssertEqual(t, resp.Templates[0].Name, "TRACE Template")
}

// TestResponseHeaders checks the value of HTTP headers returned in a response.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_headers
func TestResponseHeaders(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/header_view/")
	djangotest.AssertEqual(t, resp.Header.Get("X-DJANGO-TEST"), "Slartibartfast")
}

// TestResponseAttachedRequest checks that the returned response carries the
// originating request. Django attaches a WSGI environ dict and a WSGIRequest;
// here it is the *http.Request the handler was called with.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_attached_request
func TestResponseAttachedRequest(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/header_view/")

	if resp.Request == nil {
		t.Fatal("response has no request")
	}
	djangotest.AssertEqual(t, resp.Request.Method, http.MethodGet)
	djangotest.AssertEqual(t, resp.Request.URL.Path, "/header_view/")
	djangotest.AssertEqual(t, resp.Request.Host, djangotest.DefaultHost)
	if resp.Client() != c {
		t.Error("response does not name the client that produced it")
	}
}

// TestRawPost POSTs raw data (with a content type) to a view.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_raw_post
func TestRawPost(t *testing.T) {
	c := newSite(t, false).client(t)
	testDoc := `<?xml version="1.0" encoding="utf-8"?>
        <library><book><title>Blink</title><author>Malcolm Gladwell</author></book>
        </library>
        `
	resp := c.Post("/raw_post_view/", testDoc, djangotest.ContentType("text/xml"))

	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Templates[0].Name, "Book template")
	djangotest.AssertEqual(t, resp.Content(), "Blink - Malcolm Gladwell")
}

// TestInsecure GETs a URL through http. Django also checks the server port,
// which a Go handler has no counterpart for.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_insecure
func TestInsecure(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/secure_view/")
	djangotest.AssertEqual(t, resp.Header.Get(secureHeader), "false")
}

// TestSecure GETs a URL through https.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_secure
func TestSecure(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/secure_view/", djangotest.Secure())
	djangotest.AssertEqual(t, resp.Header.Get(secureHeader), "true")
}

// TestRedirect GETs a URL that redirects elsewhere.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect
func TestRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_view/")
	djangotest.AssertRedirects(t, resp, "/get_view/")
}

// TestRedirectWithQuery GETs a URL that redirects with given GET parameters.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_with_query
func TestRedirectWithQuery(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_view/", djangotest.Query(url.Values{"var": {"value"}}))
	djangotest.AssertRedirects(t, resp, "/get_view/?var=value")
}

// TestRedirectWithQueryOrdering checks that AssertRedirects ignores the order
// of query string parameters.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_with_query_ordering
func TestRedirectWithQueryOrdering(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_view/", djangotest.Query(url.Values{"var": {"value"}, "foo": {"bar"}}))
	djangotest.AssertRedirects(t, resp, "/get_view/?var=value&foo=bar")
	djangotest.AssertRedirects(t, resp, "/get_view/?foo=bar&var=value")
}

// TestPermanentRedirect GETs a URL that redirects permanently elsewhere.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_permanent_redirect
func TestPermanentRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/permanent_redirect_view/")
	djangotest.AssertRedirects(t, resp, "/get_view/", djangotest.StatusCode(301))
}

// TestTemporaryRedirect GETs a URL that does a non-permanent redirect.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_temporary_redirect
func TestTemporaryRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/temporary_redirect_view/")
	djangotest.AssertRedirects(t, resp, "/get_view/", djangotest.StatusCode(302))
}

// TestRedirectToStrangeLocation GETs a URL that redirects to a non-200 page.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_to_strange_location
func TestRedirectToStrangeLocation(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/double_redirect_view/")
	// The response was a 302, and the attempt to get the redirection location
	// returned 301 when retrieved.
	djangotest.AssertRedirects(t, resp, "/permanent_redirect_view/", djangotest.TargetStatusCode(301))
}

// TestFollowRedirect checks that a URL that redirects can be followed to
// termination.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_redirect
func TestFollowRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/double_redirect_view/", djangotest.Follow())
	djangotest.AssertRedirects(t, resp, "/get_view/", djangotest.StatusCode(302), djangotest.TargetStatusCode(200))
	djangotest.AssertEqual(t, len(resp.RedirectChain), 2)
}

// TestFollowRelativeRedirect checks that a URL with a relative redirect can be
// followed.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_relative_redirect
func TestFollowRelativeRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/accounts/", djangotest.Follow())
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Request.URL.Path, "/accounts/login/")
}

// TestFollowRelativeRedirectNoTrailingSlash checks that a URL with a relative
// redirect with no trailing slash can be followed.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_relative_redirect_no_trailing_slash
func TestFollowRelativeRedirectNoTrailingSlash(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/accounts/no_trailing_slash", djangotest.Follow())
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Request.URL.Path, "/accounts/login/")
}

// TestRedirectToQuerystringOnly checks that a URL that consists of a
// querystring only can be followed.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_to_querystring_only
func TestRedirectToQuerystringOnly(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Post("/post_then_get_view/", nil, djangotest.Follow())
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Request.URL.Path, "/post_then_get_view/")
	djangotest.AssertEqual(t, resp.Content(), "The value of success is true.")
}

// allMethods are the client methods Django's tests iterate over.
var allMethods = []string{"get", "post", "head", "options", "put", "patch", "delete", "trace"}

// redirectCodes are the redirects that preserve the request method.
var redirectCodes = []int{307, 308}

// TestFollow307And308Redirect checks that a 307 or 308 redirect preserves the
// request method after the redirect.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_redirect
func TestFollow307And308Redirect(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, method := range allMethods {
		for _, code := range redirectCodes {
			t.Run(method+"/"+strconv.Itoa(code), func(t *testing.T) {
				path := "/redirect_view_" + strconv.Itoa(code) + "/"
				resp := send(c, method, path, url.Values{"value": {"test"}}, djangotest.Follow())
				djangotest.AssertStatus(t, resp, 200)
				djangotest.AssertEqual(t, resp.Request.URL.Path, "/post_view/")
				djangotest.AssertEqual(t, resp.Request.Method, methodName(method))
			})
		}
	}
}

// methodName returns the HTTP method of a client method name.
func methodName(clientMethod string) string {
	return map[string]string{
		"get": http.MethodGet, "post": http.MethodPost, "head": http.MethodHead,
		"options": http.MethodOptions, "put": http.MethodPut, "patch": http.MethodPatch,
		"delete": http.MethodDelete, "trace": http.MethodTrace,
	}[clientMethod]
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_preserves_query_string
func TestFollow307And308PreservesQueryString(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, method := range []string{"post", "options", "put", "patch", "delete", "trace"} {
		for _, code := range redirectCodes {
			t.Run(method+"/"+strconv.Itoa(code), func(t *testing.T) {
				path := "/redirect_view_" + strconv.Itoa(code) + "_query_string/"
				resp := send(c, method, path, url.Values{"value": {"test"}}, djangotest.Follow())
				djangotest.AssertRedirects(t, resp, "/post_view/?hello=world", djangotest.StatusCode(code))
				djangotest.AssertEqual(t, resp.Request.URL.RawQuery, "hello=world")
			})
		}
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_get_head_query_string
func TestFollow307And308GetHeadQueryString(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, method := range []string{"get", "head"} {
		for _, code := range redirectCodes {
			t.Run(method+"/"+strconv.Itoa(code), func(t *testing.T) {
				path := "/redirect_view_" + strconv.Itoa(code) + "_query_string/"
				resp := send(c, method, path, url.Values{"value": {"test"}}, djangotest.Follow())
				djangotest.AssertRedirects(t, resp, "/post_view/?hello=world", djangotest.StatusCode(code))
				djangotest.AssertEqual(t, resp.Request.URL.RawQuery, "value=test")
			})
		}
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_preserves_post_data
func TestFollow307And308PreservesPostData(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, code := range redirectCodes {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			path := "/redirect_view_" + strconv.Itoa(code) + "/"
			resp := c.Post(path, url.Values{"value": {"test"}}, djangotest.Follow())
			djangotest.AssertContains(t, resp, "test is the value")
		})
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_preserves_put_body
func TestFollow307And308PreservesPutBody(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, code := range redirectCodes {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			path := "/redirect_view_" + strconv.Itoa(code) + "/?to=/put_view/"
			resp := c.Put(path, "a=b", djangotest.Follow())
			djangotest.AssertContains(t, resp, "a=b is the body")
		})
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_307_and_308_preserves_get_params
func TestFollow307And308PreservesGetParams(t *testing.T) {
	c := newSite(t, false).client(t)
	data := url.Values{"var": {"30"}, "to": {"/get_view/"}}
	for _, code := range redirectCodes {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			path := "/redirect_view_" + strconv.Itoa(code) + "/"
			resp := c.Get(path, djangotest.Query(data), djangotest.Follow())
			djangotest.AssertContains(t, resp, "30 is the value")
		})
	}
}

// TestRedirectHTTP GETs a URL that redirects to an HTTP URI.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_http
func TestRedirectHTTP(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/http_redirect_view/", djangotest.Follow())
	djangotest.AssertEqual(t, resp.Header.Get(secureHeader), "false")
}

// TestRedirectHTTPS GETs a URL that redirects to an HTTPS URI.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_https
func TestRedirectHTTPS(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/https_redirect_view/", djangotest.Follow())
	djangotest.AssertEqual(t, resp.Header.Get(secureHeader), "true")
}

// TestNotfoundResponse GETs a URL that responds as "404: Not Found".
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_notfound_response
func TestNotfoundResponse(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/bad_view/")
	djangotest.AssertContains(t, resp, "MAGIC", djangotest.StatusCode(404))
}

// TestUnknownPage GETs an invalid URL.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_unknown_page
func TestUnknownPage(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/unknown_view/")
	djangotest.AssertStatus(t, resp, 404)
}

// TestURLParameters makes sure that URL ;-parameters are not stripped.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_url_parameters
func TestURLParameters(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/unknown_view/;some-parameter")
	// The path of the request includes it (ignore that it's a 404).
	djangotest.AssertEqual(t, resp.Request.URL.Path, "/unknown_view/;some-parameter")
}

// TestViewWithLogin requests a page that is protected with LoginRequired.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_login
func TestViewWithLogin(t *testing.T) {
	viewWithLogin(t, newSite(t, false))
}

// viewWithLogin is the body of ClientTest.test_view_with_login, which other
// tests repeat with other settings.
func viewWithLogin(t *testing.T, s *site) {
	t.Helper()
	s.createUsers(t)
	c := s.client(t)

	// Get the page without logging in. Should result in 302.
	resp := c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")

	// Log in.
	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	// Request a page that requires a login.
	resp = c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// TestViewWithForceLogin requests a page that is protected with LoginRequired
// after logging in without credentials.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_force_login
func TestViewWithForceLogin(t *testing.T) {
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	// Get the page without logging in. Should result in 302.
	resp := c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")

	// Log in.
	c.ForceLogin(u.active)

	// Request a page that requires a login.
	resp = c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// TestViewWithBadLogin requests a page that is protected with LoginRequired,
// but uses bad credentials.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_bad_login
func TestViewWithBadLogin(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	if c.Login("otheruser", "nopassword") {
		t.Error("logged in with bad credentials")
	}
}

// TestViewWithInactiveLogin checks that an inactive user cannot log in. The
// second half of the Django test switches to AllowAllUsersModelBackend, which
// has no counterpart here: authentication backends are not pluggable.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_inactive_login
func TestViewWithInactiveLogin(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	if c.Login("inactive", "password") {
		t.Error("an inactive user logged in")
	}
}

// TestViewWithInactiveForceLogin requests a page that is protected with
// LoginRequired as a force-logged-in inactive user. Django serves the page
// here because the test configures AllowAllUsersModelBackend; with the
// equivalent of the default ModelBackend, which is what the middleware
// implements, an inactive user is not authenticated and is sent to the login
// page.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_inactive_force_login
func TestViewWithInactiveForceLogin(t *testing.T) {
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	c.ForceLogin(u.inactive)

	resp := c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")
}

// TestLogout requests a logout after logging in.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_logout
func TestLogout(t *testing.T) {
	logout(t, newSite(t, false))
}

// logout is the body of ClientTest.test_logout, which other tests repeat
// with other settings.
func logout(t *testing.T, s *site) {
	t.Helper()
	s.createUsers(t)
	c := s.client(t)

	// Log in.
	c.Login("testclient", "password")

	// Request a page that requires a login.
	resp := c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")

	// Log out.
	c.Logout()

	// Request a page that requires a login.
	resp = c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")
}

// TestLogoutWithForceLogin requests a logout after logging in without
// credentials.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_logout_with_force_login
func TestLogoutWithForceLogin(t *testing.T) {
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	// Log in.
	c.ForceLogin(u.active)

	// Request a page that requires a login.
	resp := c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")

	// Log out.
	c.Logout()

	// Request a page that requires a login.
	resp = c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_external_redirect
func TestExternalRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/django_project_redirect/")
	djangotest.AssertRedirects(t, resp, "https://www.djangoproject.com/", djangotest.FetchRedirectResponse(false))
}

// TestRedirectWithHTTPHost follows a redirect to another host, starting from a
// request with an explicit Host header (HTTP_HOST in Django).
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_redirect_with_http_host
func TestRedirectWithHTTPHost(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_to_different_hostname/", djangotest.Follow(), djangotest.Header("Host", "hostname1"))
	djangotest.AssertEqual(t, resp.Content(), "hostname2")
}

// TestExternalRedirectWithoutTrailingSlash follows a redirect whose location
// has an empty path.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_external_redirect_without_trailing_slash
func TestExternalRedirectWithoutTrailingSlash(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/no_trailing_slash_external_redirect/", djangotest.Follow())
	djangotest.AssertRedirects(t, resp, "https://testserver")
}

// TestExternalRedirectWithFetchErrorMsg checks that AssertRedirects without
// FetchRedirectResponse(false) stops with a relevant message rather than a
// nondescript assertion failure. Django raises ValueError; here the test is
// stopped through Fatalf.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_external_redirect_with_fetch_error_msg
func TestExternalRedirectWithFetchErrorMsg(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/django_project_redirect/")
	mustFail(t, "The test client is unable to fetch remote URLs (got https://www.djangoproject.com/).", func(ft djangotest.TB) {
		djangotest.AssertRedirects(ft, resp, "https://www.djangoproject.com/")
	})
}

// TestSessionModifyingView requests a page that modifies the session.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_session_modifying_view
func TestSessionModifyingView(t *testing.T) {
	sessionModifyingView(t, newSite(t, false))
}

// sessionModifyingView is the body of ClientTest.test_session_modifying_view,
// which other tests repeat with other settings.
func sessionModifyingView(t *testing.T, s *site) {
	t.Helper()
	c := s.client(t)
	// Session value isn't set initially.
	if _, ok := c.Session().Get("tobacconist"); ok {
		t.Fatal("session value is set before the view ran")
	}

	c.Post("/session_view/", nil)
	// The session was modified.
	value, _ := c.Session().Get("tobacconist")
	djangotest.AssertEqual(t, value, any("hovercraft"))
}

// TestViewWithException requests a page that is known to fail. Django's client
// re-raises the exception of the view in the test; the Go client lets the
// handler's panic through.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_exception
func TestViewWithException(t *testing.T) {
	c := newSite(t, false).client(t)
	defer func() {
		err, _ := recover().(error)
		if !errors.Is(err, errBrokenView) {
			t.Errorf("recovered %v, want the panic of the view", err)
		}
	}()
	c.Get("/broken_view/")
	t.Error("the panic of the view did not reach the test")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_relative_redirect
func TestRelativeRedirect(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/accounts/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_relative_redirect_no_trailing_slash
func TestRelativeRedirectNoTrailingSlash(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/accounts/no_trailing_slash")
	djangotest.AssertRedirects(t, resp, "/accounts/login/")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_query_params
func TestQueryParams(t *testing.T) {
	c := newSite(t, false).client(t)
	query := djangotest.Query(url.Values{"example": {"data"}})
	for _, method := range allMethods {
		t.Run(method, func(t *testing.T) {
			resp := send(c, method, "/get_view/", nil, query)
			djangotest.AssertEqual(t, resp.Request.URL.Query().Get("example"), "data")
		})
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_follow_redirect_with_query_params
func TestFollowRedirectWithQueryParams(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_view/", djangotest.Query(url.Values{"next": {"x"}}), djangotest.Follow())
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, resp.Request.URL.RequestURI(), "/get_view/?next=x")
}

// TestCSRFEnabledClient checks that a client can be instantiated with CSRF
// checks enabled.
//
// Ported from Django: tests/test_client/tests.py::CSRFEnabledClientTests.test_csrf_enabled_client
func TestCSRFEnabledClient(t *testing.T) {
	s := newSite(t, true)
	c := s.client(t)
	csrfClient := s.client(t, djangotest.WithCSRFChecks())

	// The normal client allows the post.
	resp := c.Post("/post_view/", url.Values{})
	djangotest.AssertStatus(t, resp, 200)
	// The CSRF-enabled client rejects it.
	resp = csrfClient.Post("/post_view/", url.Values{})
	djangotest.AssertStatus(t, resp, 403)
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_copy_response
//
// Go: a copy of the Response struct shares the request and the resolver match
// of the original. Python's repr has no counterpart.
func TestCopyResponse(t *testing.T) {
	c := newSite(t, false).client(t)
	for _, path := range []string{"/cbv_view/", "/get_view/"} {
		t.Run(path, func(t *testing.T) {
			resp := c.Get(path)
			cp := *resp
			if cp.Request != resp.Request {
				t.Error("the copy has another request")
			}
			if djangotest.ResolverMatch(t, &cp) != djangotest.ResolverMatch(t, resp) {
				t.Error("the copy has another resolver match")
			}
		})
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_json_encoder_argument
func TestJSONEncoderArgument(t *testing.T) {
	called := false
	c := newSite(t, false).client(t, djangotest.WithJSONEncoder(func(any) ([]byte, error) {
		called = true
		return []byte(`{"value": 37}`), nil
	}))
	// Vendored tree JSON content types are accepted.
	c.Post("/json_view/", map[string]any{"value": 37}, djangotest.ContentType("application/vnd.api+json"))
	if !called {
		t.Error("the JSON encoder of the client was not called")
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_resolver_match
func TestResponseResolverMatch(t *testing.T) {
	c := newSite(t, false).client(t)
	if djangotest.ResolverMatch(t, c.Get("/header_view/")) == nil {
		t.Error("the response has no resolver match")
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_resolver_match_redirect_follow
func TestResponseResolverMatchRedirectFollow(t *testing.T) {
	c := newSite(t, false).client(t)
	resp := c.Get("/redirect_view/", djangotest.Follow())
	djangotest.AssertEqual(t, djangotest.ResolverMatch(t, resp).URLName, "get_view")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_resolver_match_regular_view
func TestResponseResolverMatchRegularView(t *testing.T) {
	c := newSite(t, false).client(t)
	djangotest.AssertEqual(t, djangotest.ResolverMatch(t, c.Get("/get_view/")).URLName, "get_view")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_resolver_match_class_based_view
//
// Go: the handler of the match is the RedirectView value itself, Django's
// func.view_class.
func TestResponseResolverMatchClassBasedView(t *testing.T) {
	c := newSite(t, false).client(t)
	m := djangotest.ResolverMatch(t, c.Get("/accounts/"))
	if _, ok := m.Handler.(views.RedirectView); !ok {
		t.Errorf("handler = %T, want views.RedirectView", m.Handler)
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_resolver_match_middleware_urlconf
//
// Go: the middleware hands the request to another Router with
// urls.WithURLconf, Django's request.urlconf.
func TestResponseResolverMatchMiddlewareURLconf(t *testing.T) {
	s := newSite(t, false)
	other := urls.NewRouter(urls.PathFunc("middleware_urlconf_view/", s.getView, "middleware_urlconf_view"))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handler.ServeHTTP(w, urls.WithURLconf(r, other))
	})
	c := djangotest.NewClient(t, handler, djangotest.WithDB(s.db), djangotest.WithSessions(s.store, ""))
	resp := c.Get("/middleware_urlconf_view/")
	djangotest.AssertEqual(t, djangotest.ResolverMatch(t, resp).URLName, "middleware_urlconf_view")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_login_when_sessions_app_is_not_installed
//
// Go: the sessions live in a FileStore, Django's file session engine.
func TestViewWithLoginWhenSessionsAppIsNotInstalled(t *testing.T) {
	viewWithLogin(t, newSiteWithStore(t, false, fileStore(t)))
}

// fileStore returns a session store that keeps the sessions in files.
func fileStore(t *testing.T) sessions.Store {
	t.Helper()
	store, err := sessions.NewFileStore(t.TempDir(), djangotest.DefaultSessionCookie)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	return store
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_method_login
func TestViewWithMethodLogin(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	// Get the page without logging in. Should result in 302.
	resp := c.Get("/login_protected_method_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_method_view/")

	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	// Request a page that requires a login.
	resp = c.Get("/login_protected_method_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_method_force_login
func TestViewWithMethodForceLogin(t *testing.T) {
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	resp := c.Get("/login_protected_method_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_method_view/")

	c.ForceLogin(u.active)

	resp = c.Get("/login_protected_method_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_login_and_custom_redirect
func TestViewWithLoginAndCustomRedirect(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	resp := c.Get("/login_protected_view_custom_redirect/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?redirect_to=/login_protected_view_custom_redirect/")

	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	resp = c.Get("/login_protected_view_custom_redirect/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_force_login_and_custom_redirect
func TestViewWithForceLoginAndCustomRedirect(t *testing.T) {
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	resp := c.Get("/login_protected_view_custom_redirect/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?redirect_to=/login_protected_view_custom_redirect/")

	c.ForceLogin(u.active)

	resp = c.Get("/login_protected_view_custom_redirect/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// testClientBackend is Django's test_client.auth_backends.TestClientBackend,
// a ModelBackend under another name.
type testClientBackend struct{ auth.ModelBackend }

// Name names the backend.
func (testClientBackend) Name() string { return "test_client.TestClientBackend" }

// useAuthBackends configures the authentication backends for the rest of the
// test (Django's AUTHENTICATION_BACKENDS).
func useAuthBackends(t *testing.T, backends ...auth.Backend) {
	t.Helper()
	cfg := auth.CurrentConfig()
	cfg.Backends = backends
	t.Cleanup(auth.Configure(cfg))
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_force_login_with_backend
func TestForceLoginWithBackend(t *testing.T) {
	useAuthBackends(t, auth.ModelBackend{}, testClientBackend{})
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	resp := c.Get("/login_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/login_protected_view/")

	c.ForceLogin(u.active, testClientBackend{}.Name())
	djangotest.AssertEqual(t, u.active.Backend(), "test_client.TestClientBackend")

	resp = c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_force_login_without_backend
func TestForceLoginWithoutBackend(t *testing.T) {
	useAuthBackends(t, auth.ModelBackend{}, testClientBackend{})
	s := newSite(t, false)
	u := s.createUsers(t)
	c := s.client(t)

	c.ForceLogin(u.active)
	resp := c.Get("/login_protected_view/")
	djangotest.AssertStatus(t, resp, 200)
	djangotest.AssertEqual(t, contextUsername(t, resp), "testclient")
	djangotest.AssertEqual(t, u.active.Backend(), "auth.ModelBackend")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_logout_cookie_sessions
func TestLogoutCookieSessions(t *testing.T) {
	logout(t, newSiteWithStore(t, false, sessions.NewSignedCookieStore([]byte("secret"))))
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_permissions
//
// Go: the permission guards answer a logged-in user without the permission
// with 403, like Django's PermissionRequiredMixin, where Django's decorator
// redirects to the login page again.
func TestViewWithPermissions(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	// Get the page without logging in. Should result in 302.
	resp := c.Get("/permission_protected_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/permission_protected_view/")

	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	// Log in with wrong permissions. Should result in 403.
	djangotest.AssertStatus(t, c.Get("/permission_protected_view/"), 403)
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_permissions_exception
func TestViewWithPermissionsException(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	// Get the page without logging in. Should result in 403.
	djangotest.AssertStatus(t, c.Get("/permission_protected_view_exception/"), 403)

	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	// Log in with wrong permissions. Should result in 403.
	djangotest.AssertStatus(t, c.Get("/permission_protected_view_exception/"), 403)
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_view_with_method_permissions
//
// Go: a logged-in user without the permission gets 403, as in
// TestViewWithPermissions.
func TestViewWithMethodPermissions(t *testing.T) {
	s := newSite(t, false)
	s.createUsers(t)
	c := s.client(t)

	resp := c.Get("/permission_protected_method_view/")
	djangotest.AssertRedirects(t, resp, "/accounts/login/?next=/permission_protected_method_view/")

	if !c.Login("testclient", "password") {
		t.Fatal("Could not log in")
	}

	djangotest.AssertStatus(t, c.Get("/permission_protected_method_view/"), 403)
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_sessions_app_is_not_installed
//
// Go: the sessions live in a FileStore, Django's file session engine.
func TestSessionsAppIsNotInstalled(t *testing.T) {
	sessionModifyingView(t, newSiteWithStore(t, false, fileStore(t)))
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_exc_info
//
// Go: Response.Panic and Response.PanicStack hold what exc_info holds.
func TestExcInfo(t *testing.T) {
	c := newSite(t, false).client(t, djangotest.RaiseRequestException(false))
	resp := c.Get("/broken_view/")
	djangotest.AssertStatus(t, resp, 500)
	err, _ := resp.Panic.(error)
	if !errors.Is(err, errBrokenView) {
		t.Errorf("Panic = %v, want the panic of the view", resp.Panic)
	}
	if len(resp.PanicStack) == 0 {
		t.Error("the response has no stack of the panic")
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_exc_info_none
func TestExcInfoNone(t *testing.T) {
	resp := newSite(t, false).client(t).Get("/get_view/")
	if resp.Panic != nil || resp.PanicStack != nil {
		t.Errorf("Panic = %v, want nil", resp.Panic)
	}
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_mail_sending
func TestMailSending(t *testing.T) {
	c := newSite(t, false).client(t)
	djangotest.LocmemMail(t)
	djangotest.AssertStatus(t, c.Get("/mail_sending_view/"), 200)

	outbox := mail.Outbox()
	if len(outbox) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(outbox))
	}
	djangotest.AssertEqual(t, outbox[0].Subject, "Test message")
	djangotest.AssertEqual(t, outbox[0].Body, "This is a test email")
	djangotest.AssertEqual(t, outbox[0].From, "from@example.com")
	djangotest.AssertEqual(t, outbox[0].To, []string{"first@example.com", "second@example.com"})
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_reverse_lazy_decodes
//
// Go: there are no lazy strings; the path comes from Router.Reverse.
func TestReverseLazyDecodes(t *testing.T) {
	s := newSite(t, false)
	path, err := s.router.Reverse("get_view")
	if err != nil {
		t.Fatalf("Reverse: %v", err)
	}
	resp := s.client(t).Get(path, djangotest.Query(url.Values{"var": {"data"}}))
	djangotest.AssertContains(t, resp, "This is a test")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_mass_mail_sending
func TestMassMailSending(t *testing.T) {
	c := newSite(t, false).client(t)
	djangotest.LocmemMail(t)
	djangotest.AssertStatus(t, c.Get("/mass_mail_sending_view/"), 200)

	outbox := mail.Outbox()
	if len(outbox) != 2 {
		t.Fatalf("outbox has %d messages, want 2", len(outbox))
	}
	djangotest.AssertEqual(t, outbox[0].Subject, "First Test message")
	djangotest.AssertEqual(t, outbox[0].Body, "This is the first test email")
	djangotest.AssertEqual(t, outbox[0].From, "from@example.com")
	djangotest.AssertEqual(t, outbox[0].To, []string{"first@example.com", "second@example.com"})

	djangotest.AssertEqual(t, outbox[1].Subject, "Second Test message")
	djangotest.AssertEqual(t, outbox[1].Body, "This is the second test email")
	djangotest.AssertEqual(t, outbox[1].From, "from@example.com")
	djangotest.AssertEqual(t, outbox[1].To, []string{"second@example.com", "third@example.com"})
}

// TestExceptionFollowingNestedClientRequest checks that a nested request of
// the test client does not swallow the panic of the outer request.
//
// Ported from Django: tests/test_client/tests.py::ClientTest.test_exception_following_nested_client_request
func TestExceptionFollowingNestedClientRequest(t *testing.T) {
	c := newSite(t, false).client(t)
	defer func() {
		err, _ := recover().(error)
		if !errors.Is(err, errNestingException) {
			t.Errorf("recovered %v, want the panic of the outer view", err)
		}
	}()
	c.Get("/nesting_exception_view/")
	t.Error("the panic of the view did not reach the test")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_response_raises_multi_arg_exception
func TestResponseRaisesMultiArgException(t *testing.T) {
	c := newSite(t, false).client(t)
	defer func() {
		v := recover()
		if v != (twoArgException{"one", "two"}) {
			t.Errorf("recovered %#v, want twoArgException{one, two}", v)
		}
	}()
	c.Get("/two_arg_exception/")
	t.Error("the panic of the view did not reach the test")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_uploading_temp_file
//
// Go: a file without a name stands for Python's TemporaryFile, whose name
// is not a string; the part is named after the field.
func TestUploadingTempFile(t *testing.T) {
	c := newSite(t, false).client(t)
	upload := files.NewSimpleUploadedFile("", nil, "")
	resp := c.Post("/upload_view/", djangotest.Multipart{Files: files.UploadedFiles{"temp_file": {upload}}})
	djangotest.AssertEqual(t, resp.Content(), "temp_file")
}

// Ported from Django: tests/test_client/tests.py::ClientTest.test_uploading_named_temp_file
func TestUploadingNamedTempFile(t *testing.T) {
	c := newSite(t, false).client(t)
	upload, err := files.NewTemporaryUploadedFile("named.txt", nil, "")
	if err != nil {
		t.Fatalf("NewTemporaryUploadedFile: %v", err)
	}
	t.Cleanup(func() { _ = upload.Close() })
	resp := c.Post("/upload_view/", djangotest.Multipart{Files: files.UploadedFiles{"named_temp_file": {upload}}})
	djangotest.AssertEqual(t, resp.Content(), "named_temp_file")
}

// factoryViews are the methods and views of
// RequestFactoryTest.http_methods_and_views.
func factoryViews(s *site) []struct {
	method string
	view   http.HandlerFunc
} {
	return []struct {
		method string
		view   http.HandlerFunc
	}{
		{"get", s.getView},
		{"post", s.postView},
		{"put", genericView},
		{"patch", genericView},
		{"delete", genericView},
		{"head", genericView},
		{"options", genericView},
		{"trace", s.traceView},
	}
}

// factoryRequest builds a request through the RequestFactory method named
// like the Django one, without data.
func factoryRequest(rf *djangotest.RequestFactory, method, path string, opts ...djangotest.RequestOption) *http.Request {
	switch method {
	case "get":
		return rf.Get(path, opts...)
	case "head":
		return rf.Head(path, opts...)
	case "options":
		return rf.Options(path, opts...)
	case "trace":
		return rf.Trace(path, opts...)
	case "post":
		return rf.Post(path, nil, opts...)
	case "put":
		return rf.Put(path, nil, opts...)
	case "patch":
		return rf.Patch(path, nil, opts...)
	case "delete":
		return rf.Delete(path, nil, opts...)
	}
	panic("factoryRequest: unknown method " + method)
}

// recorded turns what a view wrote into a Response for the assertions.
func recorded(rec *httptest.ResponseRecorder) *djangotest.Response {
	return &djangotest.Response{StatusCode: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_request_factory
func TestRequestFactory(t *testing.T) {
	s := newSite(t, false)
	rf := djangotest.NewRequestFactory(t)
	for _, mv := range factoryViews(s) {
		t.Run(mv.method, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mv.view(rec, factoryRequest(rf, mv.method, "/somewhere/"))
			djangotest.AssertEqual(t, rec.Code, 200)
		})
	}
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_get_request_from_factory
func TestGetRequestFromFactory(t *testing.T) {
	s := newSite(t, false)
	rec := httptest.NewRecorder()
	s.getView(rec, djangotest.NewRequestFactory(t).Get("/somewhere/"))
	djangotest.AssertContains(t, recorded(rec), "This is a test")
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_trace_request_from_factory
func TestTraceRequestFromFactory(t *testing.T) {
	s := newSite(t, false)
	req := djangotest.NewRequestFactory(t).Trace("/somewhere/")
	rec := httptest.NewRecorder()
	s.traceView(rec, req)
	djangotest.AssertContains(t, recorded(rec), "TRACE /somewhere/ "+req.Proto)
}

// assertFactoryHeaders checks the two headers of the RequestFactory header
// tests.
func assertFactoryHeaders(t *testing.T, req *http.Request) {
	t.Helper()
	djangotest.AssertEqual(t, req.Header.Get("authorization"), "Bearer faketoken")
	djangotest.AssertEqual(t, req.Header["Authorization"], []string{"Bearer faketoken"})
	djangotest.AssertEqual(t, req.Header.Get("x-another-header"), "some other value")
	djangotest.AssertEqual(t, req.Header["X-Another-Header"], []string{"some other value"})
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_request_factory_default_headers
func TestRequestFactoryDefaultHeaders(t *testing.T) {
	req := djangotest.NewRequestFactory(t,
		djangotest.WithHeader("authorization", "Bearer faketoken"),
		djangotest.WithHeader("x-another-header", "some other value"),
	).Get("/somewhere/")
	assertFactoryHeaders(t, req)

	req = djangotest.NewRequestFactory(t,
		djangotest.WithHeader("Authorization", "Bearer faketoken"),
		djangotest.WithHeader("X-Another-Header", "some other value"),
	).Get("/somewhere/")
	assertFactoryHeaders(t, req)
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_request_factory_sets_headers
func TestRequestFactorySetsHeaders(t *testing.T) {
	s := newSite(t, false)
	rf := djangotest.NewRequestFactory(t)
	for _, mv := range factoryViews(s) {
		t.Run(mv.method, func(t *testing.T) {
			req := factoryRequest(rf, mv.method, "/somewhere/",
				djangotest.Header("authorization", "Bearer faketoken"),
				djangotest.Header("x-another-header", "some other value"))
			assertFactoryHeaders(t, req)

			req = factoryRequest(rf, mv.method, "/somewhere/",
				djangotest.Header("Authorization", "Bearer faketoken"),
				djangotest.Header("X-Another-Header", "some other value"))
			assertFactoryHeaders(t, req)
		})
	}
}

// Ported from Django: tests/test_client/tests.py::RequestFactoryTest.test_request_factory_query_params
func TestRequestFactoryQueryParams(t *testing.T) {
	rf := djangotest.NewRequestFactory(t)
	for _, method := range []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"} {
		t.Run(method, func(t *testing.T) {
			req := factoryRequest(rf, method, "/somewhere", djangotest.Query(url.Values{"example": {"data"}}))
			djangotest.AssertEqual(t, req.URL.Query().Get("example"), "data")
		})
	}
}

// No Go counterpart: tests/test_client/tests.py::ClientTest.test_get_data_none,
// ClientTest.test_post_data_none: url.Values holds strings, so there is no None
// value to refuse.
//
// No Go counterpart: tests/test_client/tests.py::ClientTest.test_force_login_with_backend_missing_get_user:
// GetUser is a method of the auth.Backend interface, so every backend has one.
//
// No Go counterpart: tests/test_client/tests.py::ClientTest.test_session_engine_is_invalid:
// the session store is a Go value, not a dotted path to import.
//
// No Go counterpart: tests/test_client/tests.py::ClientTest.test_cannot_use_data_and_query_params_together:
// Get and Head take no data argument; Query is their data.
//
// No Go counterpart: tests/test_client/tests.py::CustomTestClientTest.test_custom_test_client:
// a Go test builds its own client; there is no client_class attribute.
//
// No Go counterpart: tests/test_client/tests.py::ClientTest.test_copy_response_async,
// AsyncClientTest.test_response_resolver_match,
// AsyncClientTest.test_response_resolver_match_middleware_urlconf,
// AsyncClientTest.test_follow_double_redirect, AsyncClientTest.test_get_data,
// AsyncClientTest.test_body_read_on_get_data, AsyncClientTest.test_redirect,
// AsyncClientTest.test_follow_redirect, AsyncClientTest.test_post_data,
// AsyncClientTest.test_query_params,
// AsyncRequestFactoryTest.test_request_factory,
// AsyncRequestFactoryTest.test_request_factory_data,
// AsyncRequestFactoryTest.test_request_limited_read,
// AsyncRequestFactoryTest.test_request_factory_sets_headers,
// AsyncRequestFactoryTest.test_async_request_factory_default_headers,
// AsyncRequestFactoryTest.test_request_factory_query_string,
// AsyncRequestFactoryTest.test_request_factory_query_params,
// AsyncRequestFactoryTest.test_cannot_use_data_and_query_params_together: async
// views and clients are out of scope; a Go handler serves every request the same
// way.
