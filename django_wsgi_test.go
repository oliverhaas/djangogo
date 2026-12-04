package djangogo_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's tests/wsgi/tests.py. Django
// calls the WSGI callable of get_wsgi_application; its Go counterpart is
// Application.Handler, which the tests serve with httptest.Server, so the
// headers are the ones net/http sends.
//
// No Go counterpart: tests/wsgi/tests.py::WSGITest.test_file_wrapper:
// FileResponse hands the file to wsgi.file_wrapper of the server. A Go
// handler copies the file to the ResponseWriter, and net/http uses sendfile
// for it by itself; there is no file wrapper to pass.
//
// No Go counterpart: tests/wsgi/tests.py::GetInternalWSGIApplicationTest.test_success,
// tests/wsgi/tests.py::GetInternalWSGIApplicationTest.test_default,
// tests/wsgi/tests.py::GetInternalWSGIApplicationTest.test_bad_module,
// tests/wsgi/tests.py::GetInternalWSGIApplicationTest.test_bad_name:
// they import the application named by the dotted path WSGI_APPLICATION. A
// Go program passes Application.Handler to its server; there is no setting
// to import it from.

// wsgiApp has the routes of tests/wsgi/urls.py.
type wsgiApp struct{}

// Name returns the name of the app.
func (wsgiApp) Name() string { return "wsgi" }

// URLs returns the views helloworld and cookie.
func (wsgiApp) URLs() []urls.Route {
	helloWorld := func(w http.ResponseWriter) {
		// The default content type of HttpResponse.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "Hello World!")
	}
	return []urls.Route{
		urls.PathFunc("", func(w http.ResponseWriter, _ *http.Request) { helloWorld(w) }, ""),
		urls.PathFunc("cookie/", func(w http.ResponseWriter, _ *http.Request) {
			if err := views.SetCookie(w, &http.Cookie{Name: "key", Value: "value"}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			helloWorld(w)
		}, ""),
	}
}

// wsgiServer serves the Handler of an application with the routes of
// tests/wsgi/urls.py.
func wsgiServer(t *testing.T) *httptest.Server {
	t.Helper()
	app, err := djangogo.New(conf.Settings{SecretKey: "k", AllowedHosts: []string{"127.0.0.1"}}, wsgiApp{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	srv := httptest.NewServer(app.Handler)
	t.Cleanup(srv.Close)
	return srv
}

// Ported from Django: tests/wsgi/tests.py::WSGITest.test_get_wsgi_application
// Go: Django compares the whole set of headers. net/http adds Date, and the
// middleware of the application adds its security headers, so the port
// checks the two headers of the view.
func TestGetWSGIApplication(t *testing.T) {
	srv := wsgiServer(t)
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "200 OK" {
		t.Errorf("status = %q, want %q", resp.Status, "200 OK")
	}
	if got := resp.Header.Get("Content-Length"); got != "12" {
		t.Errorf("Content-Length = %q, want %q", got, "12")
	}
	if got := resp.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", got, "text/html; charset=utf-8")
	}
	if string(body) != "Hello World!" {
		t.Errorf("body = %q, want %q", body, "Hello World!")
	}
}

// Ported from Django: tests/wsgi/tests.py::WSGITest.test_wsgi_cookies
func TestWSGICookies(t *testing.T) {
	srv := wsgiServer(t)
	resp, err := http.Get(srv.URL + "/cookie/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if cookies := resp.Header.Values("Set-Cookie"); !slices.Contains(cookies, "key=value; Path=/") {
		t.Errorf("Set-Cookie = %q, want it to hold %q", cookies, "key=value; Path=/")
	}
}
