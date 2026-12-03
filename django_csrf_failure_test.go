package djangogo

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file are ports of Django's
// tests/view_tests/tests/test_csrf.py, CsrfViewTests: a client that enforces
// the CSRF checks posts to the view_tests URLconf, whose index view answers
// any method at "/".

// csrfFailureApp returns the application of the settings with the index view
// at "/".
func csrfFailureApp(t *testing.T, s conf.Settings) *Application {
	t.Helper()
	s.AllowedHosts = []string{djangotest.DefaultHost}
	index := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "index") }
	return newWiredApp(t, s, routeApp{[]urls.Route{urls.PathFunc("/{$}", index, "index")}})
}

// csrfFailureClient returns a client that enforces the CSRF checks against
// the application of the settings.
func csrfFailureClient(t *testing.T, s conf.Settings) *djangotest.Client {
	t.Helper()
	return djangotest.NewClient(t, csrfFailureApp(t, s).Handler, djangotest.WithCSRFChecks())
}

// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_translation
func TestCSRFFailureTranslation(t *testing.T) {
	t.Skip("i18n is out of scope: the page is in English only")
}

// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_no_referer
//
// Referer header is strictly checked for POST over HTTPS. Trigger the
// exception by sending an incorrect referer.
func TestCSRFFailureNoReferer(t *testing.T) {
	client := csrfFailureClient(t, conf.Settings{SecureProxySSLHeader: []string{"X-Forwarded-Proto", "https"}})
	resp := client.Post("/", nil, djangotest.Header("X-Forwarded-Proto", "https"))
	forbidden := djangotest.StatusCode(http.StatusForbidden)
	djangotest.AssertContains(t, resp,
		"You are seeing this message because this HTTPS site requires a "+
			"“Referer header” to be sent by your web browser, but "+
			"none was sent.", forbidden)
	djangotest.AssertContains(t, resp,
		"If you have configured your browser to disable “Referer” "+
			"headers, please re-enable them, at least for this site, or for "+
			"HTTPS connections, or for “same-origin” requests.", forbidden)
	djangotest.AssertContains(t, resp,
		"If you are using the &lt;meta name=&quot;referrer&quot; "+
			"content=&quot;no-referrer&quot;&gt; tag or including the "+
			"“Referrer-Policy: no-referrer” header, please remove them.", forbidden)
}

// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_no_cookies
//
// The CSRF cookie is checked for POST. Failure to send this cookie should
// provide a nice error message.
func TestCSRFFailureNoCookies(t *testing.T) {
	resp := csrfFailureClient(t, conf.Settings{}).Post("/", nil)
	djangotest.AssertContains(t, resp,
		"You are seeing this message because this site requires a CSRF "+
			"cookie when submitting forms. This cookie is required for "+
			"security reasons, to ensure that your browser is not being "+
			"hijacked by third parties.", djangotest.StatusCode(http.StatusForbidden))
}

// Go: a project without template directories stands for TEMPLATES=[].
//
// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_no_django_template_engine
//
// The CSRF view doesn't depend on the TEMPLATES configuration (#24388).
func TestCSRFFailureNoDjangoTemplateEngine(t *testing.T) {
	resp := csrfFailureClient(t, conf.Settings{}).Post("/", nil)
	djangotest.AssertContains(t, resp, "Forbidden", djangotest.StatusCode(http.StatusForbidden))
}

// Go: the template lives in a template directory instead of a locmem loader,
// and the render recorded for the request stands for response.context.request.
//
// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_custom_template
//
// A custom CSRF_FAILURE_TEMPLATE_NAME is used.
func TestCSRFFailureCustomTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "403_csrf.html"), []byte("Test template for CSRF failure"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp := csrfFailureClient(t, conf.Settings{Templates: conf.Templates{Dirs: []string{dir}}}).Post("/", nil)
	djangotest.AssertContains(t, resp, "Test template for CSRF failure", djangotest.StatusCode(http.StatusForbidden))
	djangotest.AssertTemplateUsed(t, resp, "403_csrf.html")
}

// Go: the reason and the help section stand in the built-in page only with
// Debug.
//
// Ported from Django: tests/view_tests/tests/test_csrf.py::CsrfViewTests.test_doc_links
func TestCSRFFailureDocLinks(t *testing.T) {
	resp := csrfFailureClient(t, conf.Settings{Debug: true}).Post("/", nil)
	forbidden := djangotest.StatusCode(http.StatusForbidden)
	djangotest.AssertContains(t, resp, "Forbidden", forbidden)
	djangotest.AssertNotContains(t, resp, "https://docs.djangoproject.com/en/dev/", forbidden)
	djangotest.AssertContains(t, resp, "https://docs.djangoproject.com/en/6.0/", forbidden)
	djangotest.AssertContains(t, resp, "CSRF cookie not set.", forbidden)
}

// No Django test exists: without Debug, the page names neither the reason nor
// the documentation, and points to DEBUG instead.
func TestCSRFFailureWithoutDebug(t *testing.T) {
	resp := csrfFailureClient(t, conf.Settings{}).Post("/", nil)
	forbidden := djangotest.StatusCode(http.StatusForbidden)
	djangotest.AssertContains(t, resp, "More information is available with DEBUG=True.", forbidden)
	djangotest.AssertNotContains(t, resp, "CSRF cookie not set.", forbidden)
	djangotest.AssertNotContains(t, resp, "https://docs.djangoproject.com/", forbidden)
}

// No Django test exists: Application.CSRFFailureView replaces the page, as
// Django's CSRF_FAILURE_VIEW does.
func TestCSRFFailureView(t *testing.T) {
	app := csrfFailureApp(t, conf.Settings{})
	app.CSRFFailureView = func(w http.ResponseWriter, _ *http.Request, reason string) {
		http.Error(w, "custom: "+reason, http.StatusTeapot)
	}
	resp := djangotest.NewClient(t, app.Handler, djangotest.WithCSRFChecks()).Post("/", nil)
	djangotest.AssertContains(t, resp, "custom: CSRF cookie not set.", djangotest.StatusCode(http.StatusTeapot))
}

// No Django test exists: a 403_csrf.html that fails to render is an error of
// the server, which Err logs.
func TestCSRFFailureBrokenTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "403_csrf.html"), []byte(`{% include "missing.html" %}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app := csrfFailureApp(t, conf.Settings{Templates: conf.Templates{Dirs: []string{dir}}})
	var log bytes.Buffer
	app.Err = &log
	resp := djangotest.NewClient(t, app.Handler, djangotest.WithCSRFChecks()).Post("/", nil)
	djangotest.AssertStatus(t, resp, http.StatusInternalServerError)
	if !strings.Contains(log.String(), "render the CSRF failure page") {
		t.Errorf("log = %q, want the render error", log.String())
	}
}
