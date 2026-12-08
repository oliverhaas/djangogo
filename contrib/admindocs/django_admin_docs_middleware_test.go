package admindocs_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admindocs"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// assertNoXView fails the test when resp has an X-View header.
func assertNoXView(t *testing.T, resp *djangotest.Response) {
	t.Helper()
	if v, ok := resp.Header["X-View"]; ok {
		t.Errorf("X-View = %q, want no header", v)
	}
}

// checkXView runs the steps of Django's test_xview_func and test_xview_class
// for the view at path, whose view path is want.
func checkXView(t *testing.T, path, want string) {
	t.Helper()
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, docsURLs)
		user := env.superuser
		assertNoXView(t, env.client.Head(path))
		env.client.ForceLogin(env.superuser)
		resp := env.client.Head(path)
		if got := resp.Header.Get("X-View"); got != want {
			t.Errorf("X-View = %q, want %q", got, want)
		}
		user.IsStaff = false
		saveUser(t, db, user)
		assertNoXView(t, env.client.Head(path))
		user.IsStaff = true
		user.IsActive = false
		saveUser(t, db, user)
		assertNoXView(t, env.client.Head(path))
	})
}

// Ported from Django: tests/admin_docs/test_middleware.py::XViewMiddlewareTest.test_xview_func
// Go: the view path is the import path of the package and the name of the
// function.
func TestXViewFunc(t *testing.T) {
	checkXView(t, "/xview/func/", testPkg+".xview")
}

// Ported from Django: tests/admin_docs/test_middleware.py::XViewMiddlewareTest.test_xview_class
func TestXViewClass(t *testing.T) {
	checkXView(t, "/xview/class/", testPkg+".XViewClass")
}

// Ported from Django: tests/admin_docs/test_middleware.py::XViewMiddlewareTest.test_callable_object_view
func TestXViewCallableObjectView(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		env := newDocsEnv(t, db, docsURLs)
		env.client.ForceLogin(env.superuser)
		resp := env.client.Head("/xview/callable_object/")
		if got, want := resp.Header.Get("X-View"), testPkg+".XViewCallableObject"; got != want {
			t.Errorf("X-View = %q, want %q", got, want)
		}
	})
}

// Ported from Django: tests/admin_docs/test_middleware.py::XViewMiddlewareTest.test_no_auth_middleware
// Go: the middleware panics with the message of Django's
// ImproperlyConfigured.
func TestXViewNoAuthMiddleware(t *testing.T) {
	msg := "The XView middleware requires authentication middleware to be " +
		"installed. Edit your MIDDLEWARE setting to insert " +
		"'django.contrib.auth.middleware.AuthenticationMiddleware'."
	h := admindocs.XViewMiddleware()(urls.NewRouter(urls.PathFunc("xview/func/", xview, "")))
	defer func() {
		if got, _ := recover().(string); got != msg {
			t.Errorf("panic = %q, want %q", got, msg)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodHead, "/xview/func/", nil))
}

// No Django test exists: a HEAD request from one of the internal IPs gets
// the X-View header without a staff user, as Django's INTERNAL_IPS allows.
func TestXViewInternalIP(t *testing.T) {
	djangotest.EachDB(t, docsModels(), func(t *testing.T, db *orm.DB) {
		// The test client sends from 127.0.0.1.
		env := newDocsEnv(t, db, docsURLs, "127.0.0.1")
		resp := env.client.Head("/xview/func/")
		if got, want := resp.Header.Get("X-View"), testPkg+".xview"; got != want {
			t.Errorf("X-View = %q, want %q", got, want)
		}
		assertNoXView(t, env.client.Get("/xview/func/"))
	})
}
