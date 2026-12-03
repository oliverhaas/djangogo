package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/middleware"
)

// The tests in this file are ports of Django's tests/middleware/tests.py,
// BrokenLinkEmailsMiddlewareTest. Its settings are IGNORABLE_404_URLS
// [re.compile("foo")], MANAGERS ["manager@example.com"] and the default
// APPEND_SLASH, True.

// brokenLinkPath is the path of the request of the setUp.
const brokenLinkPath = "/regular_url/that/does/not/exist"

// brokenLinkOptions returns the options of the settings of the test class.
func brokenLinkOptions() middleware.BrokenLinkEmailsOptions {
	return middleware.BrokenLinkEmailsOptions{
		AppendSlash:   true,
		IgnorableURLs: []*regexp.Regexp{regexp.MustCompile("foo")},
	}
}

// brokenLinkSetup sends the mail of the test to the locmem outbox, with the
// managers of the test class.
func brokenLinkSetup(t *testing.T) {
	t.Helper()
	djangotest.LocmemMail(t)
	cfg := mail.CurrentConfig()
	cfg.Managers = []string{"manager@example.com"}
	t.Cleanup(mail.Configure(cfg))
}

// brokenLinkRequest returns a GET of path from the host testserver, the
// request of the RequestFactory of the test class.
func brokenLinkRequest(path, referer string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "http://testserver/", nil)
	r.URL.Path = path
	if referer != "" {
		r.Header.Set("Referer", referer)
	}
	return r
}

// serveBrokenLink sends r through the middleware of opts to a handler that
// answers 404, and returns the number of mails in the outbox.
func serveBrokenLink(opts middleware.BrokenLinkEmailsOptions, r *http.Request) int {
	middleware.BrokenLinkEmails(opts)(http.HandlerFunc(http.NotFound)).ServeHTTP(httptest.NewRecorder(), r)
	return len(mail.Outbox())
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_404_error_reporting
func TestBrokenLink404ErrorReporting(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "/another/url/")), 1)
	if subject := mail.Outbox()[0].Subject; !strings.Contains(subject, "Broken") {
		t.Errorf("subject = %q, want Broken in it", subject)
	}
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_404_error_reporting_no_referer
func TestBrokenLink404ErrorReportingNoReferer(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "")), 0)
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_404_error_reporting_ignored_url
func TestBrokenLink404ErrorReportingIgnoredURL(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest("foo_url/that/does/not/exist", "")), 0)
}

// No Django test exists: an ignorable URL sends no mail also with a referer,
// which the request of the Django test lacks.
func TestBrokenLinkIgnoredURLWithReferer(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest("/foo_url/that/does/not/exist", "/another/url/")), 0)
}

// Go: Ignore is the is_ignorable_request of the subclass, which BrokenLinkEmails
// asks after its own checks.
//
// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_custom_request_checker
func TestBrokenLinkCustomRequestChecker(t *testing.T) {
	brokenLinkSetup(t)
	ignoredUserAgentPatterns := []*regexp.Regexp{regexp.MustCompile(`Spider.*`), regexp.MustCompile(`Robot.*`)}
	opts := brokenLinkOptions()
	opts.Ignore = func(r *http.Request, _, _, _ string) bool {
		userAgent := r.Header.Get("User-Agent")
		for _, pattern := range ignoredUserAgentPatterns {
			if pattern.MatchString(userAgent) {
				return true
			}
		}
		return false
	}
	r := brokenLinkRequest(brokenLinkPath, "/another/url/")
	r.Header.Set("User-Agent", "Spider machine 3.4")
	djangotest.AssertEqual(t, serveBrokenLink(opts, r), 0)
	r.Header.Set("User-Agent", "My user agent")
	djangotest.AssertEqual(t, serveBrokenLink(opts, r), 1)
}

// Go: the third request is a request over TLS. The middleware does not look at
// the scheme, so it needs no SECURE_PROXY_SSL_HEADER.
//
// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_referer_equal_to_requested_url
//
// Some bots set the referer to the current URL to avoid being blocked by an
// referer check (#25302).
func TestBrokenLinkRefererEqualToRequestedURL(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, brokenLinkPath)), 0)

	// URL with scheme and domain should also be ignored
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "http://testserver"+brokenLinkPath)), 0)

	// URL with a different scheme should be ignored as well because bots tend
	// to use http:// in referers even when browsing HTTPS websites.
	r := httptest.NewRequest(http.MethodGet, "https://testserver"+brokenLinkPath, nil)
	r.Header.Set("Referer", "http://testserver"+brokenLinkPath)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), r), 0)
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_referer_equal_to_requested_url_on_another_domain
func TestBrokenLinkRefererEqualToRequestedURLOnAnotherDomain(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "http://anotherserver"+brokenLinkPath)), 1)
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_referer_equal_to_requested_url_without_trailing_slash_with_append_slash
func TestBrokenLinkRefererWithoutTrailingSlashWithAppendSlash(t *testing.T) {
	brokenLinkSetup(t)
	path := brokenLinkPath + "/"
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(path, path[:len(path)-1])), 0)
}

// Ported from Django: tests/middleware/tests.py::BrokenLinkEmailsMiddlewareTest.test_referer_equal_to_requested_url_without_trailing_slash_with_no_append_slash
func TestBrokenLinkRefererWithoutTrailingSlashWithNoAppendSlash(t *testing.T) {
	brokenLinkSetup(t)
	opts := brokenLinkOptions()
	opts.AppendSlash = false
	path := brokenLinkPath + "/"
	djangotest.AssertEqual(t, serveBrokenLink(opts, brokenLinkRequest(path, path[:len(path)-1])), 1)
}

// No Django test exists: the mail names the referer, the URL, the user agent
// and the IP address, and a referer of the same host makes the link internal.
func TestBrokenLinkMessage(t *testing.T) {
	brokenLinkSetup(t)
	r := brokenLinkRequest(brokenLinkPath, "https://testserver/list/")
	r.URL.RawQuery = "page=2"
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), r), 1)
	msg := mail.Outbox()[0]
	djangotest.AssertEqual(t, msg.Subject, mail.CurrentConfig().SubjectPrefix+"Broken INTERNAL link on testserver")
	djangotest.AssertEqual(t, msg.Body, "Referrer: https://testserver/list/\n"+
		"Requested URL: /regular_url/that/does/not/exist?page=2\n"+
		"User agent: <none>\n"+
		"IP address: 192.0.2.1\n")
	djangotest.AssertSequenceEqual(t, msg.To, []string{"manager@example.com"})
}

// No Django test exists: a referer of another host with a query string is a
// search engine and sends no mail; one of the same host does.
func TestBrokenLinkSearchEngineReferer(t *testing.T) {
	brokenLinkSetup(t)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "https://search.example/?q=x")), 0)
	djangotest.AssertEqual(t, serveBrokenLink(brokenLinkOptions(), brokenLinkRequest(brokenLinkPath, "https://testserver/?q=x")), 1)
}

// No Django test exists: with Debug, and for a response other than a 404, no
// mail is sent.
func TestBrokenLinkDebugAndOtherStatus(t *testing.T) {
	brokenLinkSetup(t)
	opts := brokenLinkOptions()
	opts.Debug = true
	djangotest.AssertEqual(t, serveBrokenLink(opts, brokenLinkRequest(brokenLinkPath, "/another/url/")), 0)

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("OK")) })
	middleware.BrokenLinkEmails(brokenLinkOptions())(ok).ServeHTTP(httptest.NewRecorder(), brokenLinkRequest(brokenLinkPath, "/another/url/"))
	djangotest.AssertEqual(t, len(mail.Outbox()), 0)
}
