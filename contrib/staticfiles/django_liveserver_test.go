package staticfiles_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/djangotest"
)

// The ports of Django's tests/staticfiles_tests/test_liveserver.py.
// StaticLiveServerTestCase wraps the live server in StaticFilesHandler; here
// that is Middleware around the project's handler on an httptest.Server.
//
// No Go counterpart: tests/staticfiles_tests/test_liveserver.py::StaticLiveServerChecks.test_test_test: it checks that setUpClass raises ImproperlyConfigured for STATIC_URL None; Middleware takes the URL prefix as an argument and there is no settings check.

// Ported from Django: tests/staticfiles_tests/test_liveserver.py::StaticLiveServerView.test_collectstatic_emulation
func TestStaticLiveServerViewCollectstaticEmulation(t *testing.T) {
	// The test is going to access a static file stored in this application.
	finder := staticfiles.NewFinder(staticfiles.Source{Name: "test", FS: mapFS(testAppFiles)})
	server := httptest.NewServer(staticfiles.Middleware("/static/", finder)(http.NotFoundHandler()))
	t.Cleanup(server.Close)
	resp, err := http.Get(server.URL + "/static/test/file.txt")
	if err != nil {
		t.Fatalf("urlopen: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	djangotest.AssertEqual(t, strings.TrimRight(string(body), "\r\n"), "In static directory.")
}
