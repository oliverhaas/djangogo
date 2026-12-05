package views_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's
// tests/middleware_exceptions/tests.py. A Go handler has no name, so the
// routes are named after the views of Django's urls.py and the hooks print
// the URLName of the match.

// mxRouter is tests/middleware_exceptions/urls.py.
func mxRouter() *urls.Router {
	return urls.NewRouter(
		urls.Path("middleware_exceptions/view/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "OK")
		}), "normal_view"),
		urls.Path("middleware_exceptions/error/", views.Handler(nil, func(_ http.ResponseWriter, _ *http.Request) error {
			return errors.New("Error in view") //nolint:staticcheck // Django's message
		}), "server_error"),
		urls.Path("middleware_exceptions/permission_denied/", views.Handler(nil, func(_ http.ResponseWriter, _ *http.Request) error {
			return views.PermissionDenied("")
		}), "permission_denied"),
		urls.Path("middleware_exceptions/kwargs/<int:pk>/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "OK")
		}), "kwargs_view"),
		urls.Path("middleware_exceptions/template_response/", views.Handler(nil, func(w http.ResponseWriter, r *http.Request) error {
			return views.NewTemplateResponse(r, mxEngine, "template_response", map[string]any{"mw": []string{}}).Respond(w, r)
		}), "template_response"),
		urls.Path("middleware_exceptions/exception_in_render/", views.Handler(nil, func(w http.ResponseWriter, r *http.Request) error {
			return views.NewTemplateResponse(r, mxEngine, "missing", nil).Respond(w, r)
		}), "exception_in_render"),
	)
}

// mxEngine holds the templates that the views and middleware of
// tests/middleware_exceptions build from strings.
var mxEngine = templates.New(templates.MapSource("locmem", map[string]string{
	"template_response": "template_response OK{% for m in mw %}\n{{ m }}{% endfor %}",
	"process_view":      "Processed view {{ view }}{% for m in mw %}\n{{ m }}{% endfor %}",
}))

// mxGet serves a GET of path through mws, outermost first, and the router.
func mxGet(path string, mws ...func(http.Handler) http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	middleware.Chain(mws...)(mxRouter()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// processExceptionMiddleware is ProcessExceptionMiddleware.
func processExceptionMiddleware() func(http.Handler) http.Handler {
	return urls.ProcessException(func(w http.ResponseWriter, _ *http.Request, _ error) bool {
		_, _ = io.WriteString(w, "Exception caught")
		return true
	})
}

// processExceptionLogMiddleware is ProcessExceptionLogMiddleware.
func processExceptionLogMiddleware(log *[]string) func(http.Handler) http.Handler {
	return urls.ProcessException(func(_ http.ResponseWriter, _ *http.Request, _ error) bool {
		*log = append(*log, "process-exception")
		return false
	})
}

// processViewMiddleware is ProcessViewMiddleware.
func processViewMiddleware() func(http.Handler) http.Handler {
	return urls.ProcessView(func(w http.ResponseWriter, _ *http.Request, m *urls.ResolverMatch) bool {
		_, _ = fmt.Fprintf(w, "Processed view %s", m.URLName)
		return true
	})
}

// processViewNoneMiddleware is ProcessViewNoneMiddleware.
func processViewNoneMiddleware(log *[]string) func(http.Handler) http.Handler {
	return urls.ProcessView(func(_ http.ResponseWriter, _ *http.Request, m *urls.ResolverMatch) bool {
		*log = append(*log, "processed view "+m.URLName)
		return false
	})
}

// processViewTemplateResponseMiddleware is
// ProcessViewTemplateResponseMiddleware: its view hook answers with a
// TemplateResponse.
func processViewTemplateResponseMiddleware() func(http.Handler) http.Handler {
	return urls.ProcessView(func(w http.ResponseWriter, r *http.Request, m *urls.ResolverMatch) bool {
		views.NewTemplateResponse(r, mxEngine, "process_view", map[string]any{
			"mw": []string{"ProcessViewTemplateResponseMiddleware"}, "view": m.URLName,
		}).ServeHTTP(w, r)
		return true
	})
}

// templateResponseMiddleware is TemplateResponseMiddleware: it adds its name
// to the "mw" list of the context.
func templateResponseMiddleware() func(http.Handler) http.Handler {
	return views.ProcessTemplateResponse(func(_ *http.Request, resp *views.TemplateResponse) *views.TemplateResponse {
		mw, _ := resp.Context["mw"].([]string)
		resp.Context["mw"] = append(mw, "TemplateResponseMiddleware")
		return resp
	})
}

// noTemplateResponseMiddleware is NoTemplateResponseMiddleware: its hook
// returns no response.
func noTemplateResponseMiddleware() func(http.Handler) http.Handler {
	return views.ProcessTemplateResponse(func(*http.Request, *views.TemplateResponse) *views.TemplateResponse {
		return nil
	})
}

// mxResponse is an entry of the log of LogMiddleware: the status and the
// content of a response.
type mxResponse struct {
	status  int
	content string
}

// mxCapture passes a response on and keeps a copy of its status and body.
type mxCapture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

// WriteHeader records the status.
func (c *mxCapture) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
	c.ResponseWriter.WriteHeader(code)
}

// Write records the body.
func (c *mxCapture) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	c.body.Write(b)
	return c.ResponseWriter.Write(b)
}

// logMiddleware is LogMiddleware: it logs the response that it gets.
func logMiddleware(log *[]mxResponse) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := &mxCapture{ResponseWriter: w}
			next.ServeHTTP(c, r)
			*log = append(*log, mxResponse{c.status, c.body.String()})
		})
	}
}

// notFoundMiddleware is NotFoundMiddleware: it answers every request with the
// 404 page.
func notFoundMiddleware(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		views.ServeError(w, r, nil, views.NotFound("not found"))
	})
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_process_view_return_none
func TestMiddlewareProcessViewReturnNone(t *testing.T) {
	var log []string
	response := mxGet("/middleware_exceptions/view/", processViewNoneMiddleware(&log))
	djangotest.AssertEqual(t, log, []string{"processed view normal_view"})
	djangotest.AssertEqual(t, response.Body.String(), "OK")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_process_view_return_response
func TestMiddlewareProcessViewReturnResponse(t *testing.T) {
	response := mxGet("/middleware_exceptions/view/", processViewMiddleware())
	djangotest.AssertEqual(t, response.Body.String(), "Processed view normal_view")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_templateresponse_from_process_view_rendered
// Go: the log also shows the rendered content that LogMiddleware got.
func TestMiddlewareTemplateResponseFromProcessViewRendered(t *testing.T) {
	var log []mxResponse
	response := mxGet("/middleware_exceptions/view/", processViewTemplateResponseMiddleware(), logMiddleware(&log))
	want := "Processed view normal_view\nProcessViewTemplateResponseMiddleware"
	djangotest.AssertEqual(t, response.Body.String(), want)
	djangotest.AssertEqual(t, log, []mxResponse{{http.StatusOK, want}})
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_templateresponse_from_process_view_passed_to_process_template_response
func TestMiddlewareTemplateResponseFromProcessViewPassedToProcessTemplateResponse(t *testing.T) {
	response := mxGet("/middleware_exceptions/view/", processViewTemplateResponseMiddleware(), templateResponseMiddleware())
	djangotest.AssertEqual(t, response.Body.String(),
		"Processed view normal_view\nProcessViewTemplateResponseMiddleware\nTemplateResponseMiddleware")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_process_template_response
func TestMiddlewareProcessTemplateResponse(t *testing.T) {
	response := mxGet("/middleware_exceptions/template_response/", templateResponseMiddleware())
	djangotest.AssertEqual(t, response.Body.String(), "template_response OK\nTemplateResponseMiddleware")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_process_template_response_returns_none
// Go: the message names the function of the hook; the view gets the error
// and answers with a 500.
func TestMiddlewareProcessTemplateResponseReturnsNone(t *testing.T) {
	var err error
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err = views.NewTemplateResponse(r, mxEngine, "template_response", map[string]any{"mw": []string{}}).Respond(w, r)
	})
	rec := httptest.NewRecorder()
	noTemplateResponseMiddleware()(view).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/middleware_exceptions/template_response/", nil))
	djangotest.AssertErrorContains(t, err, "noTemplateResponseMiddleware.func")
	djangotest.AssertErrorContains(t, err, " didn't return a TemplateResponse. It returned nil instead.")
	djangotest.AssertEqual(t, rec.Code, http.StatusInternalServerError)
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_exception_in_render_passed_to_process_exception
// Go: the view answers with a TemplateResponse of a missing template, so
// its render fails.
func TestMiddlewareExceptionInRenderPassedToProcessException(t *testing.T) {
	response := mxGet("/middleware_exceptions/exception_in_render/", processExceptionMiddleware())
	djangotest.AssertEqual(t, response.Body.String(), "Exception caught")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_view_exception_converted_before_middleware
func TestMiddlewareViewExceptionConvertedBeforeMiddleware(t *testing.T) {
	var log []mxResponse
	response := mxGet("/middleware_exceptions/permission_denied/", logMiddleware(&log))
	djangotest.AssertEqual(t, log, []mxResponse{{response.Code, response.Body.String()}})
	djangotest.AssertEqual(t, response.Code, http.StatusForbidden)
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_view_exception_handled_by_process_exception
func TestMiddlewareViewExceptionHandledByProcessException(t *testing.T) {
	response := mxGet("/middleware_exceptions/error/", processExceptionMiddleware())
	djangotest.AssertEqual(t, response.Body.String(), "Exception caught")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_response_from_process_exception_short_circuits_remainder
func TestMiddlewareResponseFromProcessExceptionShortCircuitsRemainder(t *testing.T) {
	var log []string
	response := mxGet("/middleware_exceptions/error/",
		processExceptionLogMiddleware(&log),
		processExceptionMiddleware(),
	)
	djangotest.AssertEqual(t, log, []string(nil))
	djangotest.AssertEqual(t, response.Body.String(), "Exception caught")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_response_from_process_exception_when_return_response
func TestMiddlewareResponseFromProcessExceptionWhenReturnResponse(t *testing.T) {
	var log []string
	response := mxGet("/middleware_exceptions/error/",
		processExceptionMiddleware(),
		processExceptionLogMiddleware(&log),
	)
	djangotest.AssertEqual(t, log, []string{"process-exception"})
	djangotest.AssertEqual(t, response.Body.String(), "Exception caught")
}

// Ported from Django: tests/middleware_exceptions/tests.py::MiddlewareTests.test_exception_in_middleware_converted_before_prior_middleware
func TestMiddlewareExceptionInMiddlewareConvertedBeforePriorMiddleware(t *testing.T) {
	var log []mxResponse
	response := mxGet("/middleware_exceptions/view/", logMiddleware(&log), notFoundMiddleware)
	djangotest.AssertEqual(t, log, []mxResponse{{http.StatusNotFound, response.Body.String()}})
	djangotest.AssertEqual(t, response.Code, http.StatusNotFound)
}

// No Go counterpart: tests/middleware_exceptions/tests.py::RootUrlconfTests.test_missing_root_urlconf
// deletes the ROOT_URLCONF setting. The routes of an Application are not a
// setting.

// A Go middleware that has nothing to do returns the next handler. There is
// no MiddlewareNotUsed exception to log:
//
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareNotUsedTests.test_raise_exception
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareNotUsedTests.test_log
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareNotUsedTests.test_log_custom_message
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareNotUsedTests.test_do_not_log_when_debug_is_false
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareNotUsedTests.test_async_and_sync_middleware_chain_async_call

// Every Go middleware serves the request on the goroutine of the server; there
// is no sync or async middleware to adapt:
//
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_sync_middleware
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_sync_decorated_middleware
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_async_middleware
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_not_sync_or_async_middleware
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_sync_middleware_async
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_async_middleware_async
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_async_process_template_response_returns_none_with_sync_client
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_async_and_sync_middleware_async_call
// No Go counterpart: tests/middleware_exceptions/tests.py::MiddlewareSyncAsyncTests.test_async_and_sync_middleware_sync_call
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_process_template_response
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_process_template_response_returns_none
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_exception_in_render_passed_to_process_exception
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_exception_in_async_render_passed_to_process_exception
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_view_exception_handled_by_process_exception
// No Go counterpart: tests/middleware_exceptions/tests.py::AsyncMiddlewareTests.test_process_view_return_response

// No Django test exists: a view hook gets the arguments of the route, runs
// once although a ProcessView middleware sits outside a second router, and a
// URL that no route matches runs no hook.
func TestProcessViewMatchAndScope(t *testing.T) {
	var log []string
	hook := urls.ProcessView(func(_ http.ResponseWriter, _ *http.Request, m *urls.ResolverMatch) bool {
		log = append(log, fmt.Sprintf("%s %v", m.URLName, m.Kwargs["pk"]))
		return false
	})
	response := mxGet("/middleware_exceptions/kwargs/7/", hook)
	djangotest.AssertEqual(t, response.Body.String(), "OK")
	djangotest.AssertEqual(t, log, []string{"kwargs_view 7"})

	log = nil
	outer := urls.NewRouter(urls.Path("<path:rest>", mxRouter(), "outer"))
	rec := httptest.NewRecorder()
	hook(outer).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/middleware_exceptions/view/", nil))
	djangotest.AssertEqual(t, rec.Body.String(), "OK")
	djangotest.AssertEqual(t, log, []string{"outer <nil>"})

	log = nil
	response = mxGet("/missing/", hook)
	djangotest.AssertEqual(t, response.Code, http.StatusNotFound)
	djangotest.AssertEqual(t, log, []string(nil))
}

// No Django test exists: the exception hooks get the error of the view, the
// first view hook that answers keeps the view and the later view hooks from
// running, and errors outside the view do not reach the exception hooks.
func TestProcessExceptionScope(t *testing.T) {
	var got []error
	catch := urls.ProcessException(func(_ http.ResponseWriter, _ *http.Request, err error) bool {
		got = append(got, err)
		return false
	})
	response := mxGet("/middleware_exceptions/error/", catch)
	djangotest.AssertEqual(t, response.Code, http.StatusInternalServerError)
	djangotest.AssertEqual(t, len(got), 1)
	djangotest.AssertEqual(t, got[0].Error(), "Error in view")

	got = nil
	var log []string
	response = mxGet("/middleware_exceptions/error/", catch, processViewMiddleware(), processViewNoneMiddleware(&log))
	djangotest.AssertEqual(t, response.Body.String(), "Processed view server_error")
	djangotest.AssertEqual(t, log, []string(nil))
	djangotest.AssertEqual(t, len(got), 0)

	response = mxGet("/missing/", catch)
	djangotest.AssertEqual(t, response.Code, http.StatusNotFound)
	response = mxGet("/middleware_exceptions/view/", catch, notFoundMiddleware)
	djangotest.AssertEqual(t, response.Code, http.StatusNotFound)
	djangotest.AssertEqual(t, len(got), 0)
}
