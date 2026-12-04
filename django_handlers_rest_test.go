package djangogo

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports from Django's tests/handlers/test_exception.py
// and the rest of tests/handlers/tests.py.

// newUploadLimitApp builds an application with the settings s and a view
// that reads the form of a request, as Django's CsrfViewMiddleware reads
// request.POST.
func newUploadLimitApp(t *testing.T, s conf.Settings) *Application {
	t.Helper()
	s.AllowedHosts = []string{djangotest.DefaultHost}
	return newWiredApp(t, s, routeApp{[]urls.Route{
		urls.Path("form/", csrf.Exempt(views.Handler(nil, func(_ http.ResponseWriter, r *http.Request) error {
			_, _, err := files.ParseForm(r)
			return err
		})), "form"),
	}})
}

// postSuspicious posts the url-encoded body of Django's
// get_suspicious_environ to the form view of app.
func postSuspicious(t *testing.T, app *Application) *djangotest.Response {
	t.Helper()
	return djangotest.NewClient(t, app.Handler).Post("/form/", "a=1&a=2&a=3\r\n",
		djangotest.ContentType("application/x-www-form-urlencoded"))
}

// Ported from Django: tests/handlers/test_exception.py::ExceptionHandlerTests.test_data_upload_max_memory_size_exceeded
// Go: Django sends the request with the host "test", which ALLOWED_HOSTS
// refuses with a 400 as well. The port sends it with an allowed host, so
// the 400 comes from the limit.
func TestDataUploadMaxMemorySizeExceeded(t *testing.T) {
	app := newUploadLimitApp(t, conf.Settings{DataUploadMaxMemorySize: 12})
	djangotest.AssertStatus(t, postSuspicious(t, app), http.StatusBadRequest)
}

// Ported from Django: tests/handlers/test_exception.py::ExceptionHandlerTests.test_data_upload_max_number_fields_exceeded
// Go: the host is allowed, as in TestDataUploadMaxMemorySizeExceeded.
func TestDataUploadMaxNumberFieldsExceeded(t *testing.T) {
	app := newUploadLimitApp(t, conf.Settings{DataUploadMaxNumberFields: 2})
	djangotest.AssertStatus(t, postSuspicious(t, app), http.StatusBadRequest)
}

// Ported from Django: tests/handlers/test_exception.py::ExceptionHandlerTests.test_data_upload_max_number_files_exceeded
// Go: Django's payload holds three form fields named after files, and its
// 400 comes from the host "test", which ALLOWED_HOSTS refuses. The port
// sends three files with an allowed host, so the 400 comes from the limit.
func TestDataUploadMaxNumberFilesExceeded(t *testing.T) {
	app := newUploadLimitApp(t, conf.Settings{DataUploadMaxNumberFiles: 2})
	resp := djangotest.NewClient(t, app.Handler).Post("/form/", djangotest.Multipart{Files: files.UploadedFiles{
		"a.txt": {files.NewSimpleUploadedFile("a.txt", []byte("Hello World!"), "")},
		"b.txt": {files.NewSimpleUploadedFile("b.txt", []byte("Hello Django!"), "")},
		"c.txt": {files.NewSimpleUploadedFile("c.txt", []byte("Hello Python!"), "")},
	}})
	djangotest.AssertStatus(t, resp, http.StatusBadRequest)
}

// No Go counterpart: tests/handlers/tests.py::ScriptNameTests.test_get_script_name,
// tests/handlers/tests.py::ScriptNameTests.test_get_script_name_double_slashes:
// get_script_name reads SCRIPT_URL and PATH_INFO of the WSGI environ, which
// Apache's mod_rewrite sets. A Go server takes the script name from
// urls.WithScriptName or FORCE_SCRIPT_NAME (see script_prefix_test.go).
