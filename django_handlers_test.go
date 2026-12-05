package djangogo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports from Django's tests/handlers/tests.py.

// newTransactionApp builds an application with the views of Django's
// handlers/views.py that tell whether they run in a transaction, Django's
// connection.in_atomic_block. Go spells the boolean "true" and "false".
func newTransactionApp(t *testing.T, atomicRequests bool) *Application {
	t.Helper()
	db := memoryDB(t)
	db.AtomicRequests = atomicRequests
	var app *Application
	inTransaction := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, app.DB.InAtomicBlock(r.Context()))
	})
	app = newWiredApp(t, conf.Settings{Database: db, AllowedHosts: []string{djangotest.DefaultHost}}, routeApp{[]urls.Route{
		urls.Path("in_transaction/", inTransaction, "in_transaction"),
		urls.Path("not_in_transaction/", orm.NonAtomicRequests(inTransaction), "not_in_transaction"),
		// Go: using=None is the default alias, which NonAtomicRequests also
		// takes without an alias.
		urls.Path("not_in_transaction_using_none/",
			orm.NonAtomicRequests(inTransaction, orm.DefaultAlias), "not_in_transaction_using_none"),
		urls.Path("not_in_transaction_using_text/",
			orm.NonAtomicRequests(inTransaction, "incorrect"), "not_in_transaction_using_text"),
	}})
	return app
}

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_no_transaction
func TestNoTransaction(t *testing.T) {
	app := newTransactionApp(t, false)
	resp := djangotest.NewClient(t, app.Handler).Get("/in_transaction/")
	djangotest.AssertContains(t, resp, "false")
}

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_auto_transaction
func TestAutoTransaction(t *testing.T) {
	app := newTransactionApp(t, true)
	resp := djangotest.NewClient(t, app.Handler).Get("/in_transaction/")
	djangotest.AssertContains(t, resp, "true")
}

// No Go counterpart: tests/handlers/tests.py::TransactionsPerRequestTests.test_auto_transaction_async_view.
// Go has no async views.

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_no_auto_transaction
func TestNoAutoTransaction(t *testing.T) {
	app := newTransactionApp(t, true)
	client := djangotest.NewClient(t, app.Handler)
	djangotest.AssertContains(t, client.Get("/not_in_transaction/"), "false")
	djangotest.AssertContains(t, client.Get("/not_in_transaction_using_none/"), "false")
	// The view is exempt on another database.
	djangotest.AssertContains(t, client.Get("/not_in_transaction_using_text/"), "true")
}

// newHandlersApp builds an application with the views of Django's
// handlers/urls.py that the tests below request.
func newHandlersApp(t *testing.T, routes ...urls.Route) *Application {
	t.Helper()
	routes = append(routes,
		urls.PathFunc("regular/", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "regular content")
		}, "regular"),
		urls.Path("bad_request/", views.Handler(nil, func(http.ResponseWriter, *http.Request) error {
			return views.ErrBadRequest
		}), "bad_request"),
		urls.Path("suspicious/", views.Handler(nil, func(http.ResponseWriter, *http.Request) error {
			return views.SuspiciousOperation("dubious")
		}), "suspicious"),
		urls.Path("malformed_post/", csrf.Exempt(views.Handler(nil, func(_ http.ResponseWriter, r *http.Request) error {
			_, _, err := files.ParseForm(r)
			return err
		})), "malformed_post"),
	)
	return newWiredApp(t, conf.Settings{AllowedHosts: []string{djangotest.DefaultHost}}, routeApp{routes})
}

// No Go counterpart: tests/handlers/tests.py::HandlerTests.test_middleware_initialized.
// New builds Handler with its middleware.

// Ported from Django: tests/handlers/tests.py::HandlerTests.test_bad_path_info
//
// A path that is not UTF-8 gives a 404.
func TestBadPathInfo(t *testing.T) {
	captureSlog(t)
	app := newHandlersApp(t)
	resp := djangotest.NewClient(t, app.Handler).Get("/%ED")
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
}

// No Go counterpart: tests/handlers/tests.py::HandlerTests.test_non_ascii_query_string.
// url.Values hold the bytes of the query string as the client sent them;
// Go does not decode a value that is not UTF-8 as Latin-1 or replace it.

// No Go counterpart: tests/handlers/tests.py::HandlerTests.test_non_ascii_cookie.
// net/http drops a cookie whose value has a byte outside printable ASCII.

// Ported from Django: tests/handlers/tests.py::HandlerTests.test_invalid_unicode_cookie
//
// Go: the request goes through the default middleware, which reads the
// cookies, and gets its response.
func TestInvalidUnicodeCookie(t *testing.T) {
	app := newHandlersApp(t)
	resp := djangotest.NewClient(t, app.Handler).Get("/regular/", djangotest.Header("Cookie", "x=W\x03c(h]\x8e"))
	djangotest.AssertContains(t, resp, "regular content")
}

// Ported from Django: tests/handlers/tests.py::HandlerTests.test_invalid_multipart_boundary
//
// A boundary that is not valid gives a 400, not a 500.
func TestInvalidMultipartBoundary(t *testing.T) {
	captureSlog(t)
	app := newHandlersApp(t)
	resp := djangotest.NewClient(t, app.Handler).Post("/malformed_post/", "",
		djangotest.ContentType("multipart/form-data; boundary=WRONG\x07"))
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusBadRequest)
}

// signalLog connects receivers to the request signals of app that append
// "started" and "finished" to the returned list, and returns the request
// that RequestStarted got.
func signalLog(t *testing.T, app *Application) (signals *[]string, started **http.Request) {
	t.Helper()
	signals, started = new([]string), new(*http.Request)
	t.Cleanup(app.RequestStarted.Connect(func(_ context.Context, r *http.Request) error {
		*signals = append(*signals, "started")
		*started = r
		return nil
	}))
	t.Cleanup(app.RequestFinished.Connect(func(context.Context, *http.Request) error {
		*signals = append(*signals, "finished")
		return nil
	}))
	return signals, started
}

// Ported from Django: tests/handlers/tests.py::SignalsTests.test_request_signals
//
// Go: the request of RequestStarted is the one the handler got, Django's
// environ of the request.
func TestRequestSignals(t *testing.T) {
	app := newHandlersApp(t)
	signals, started := signalLog(t, app)
	resp := djangotest.NewClient(t, app.Handler).Get("/regular/")
	djangotest.AssertEqual(t, *signals, []string{"started", "finished"})
	djangotest.AssertEqual(t, string(resp.Body), "regular content")
	djangotest.AssertEqual(t, (*started).URL.Path, "/regular/")
}

// streamingView writes the parts of its response one at a time, flushing
// each, as Django's StreamingHttpResponse, and calls done after the last.
func streamingView(done func()) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		for _, part := range []string{"streaming", " ", "content"} {
			_, _ = io.WriteString(w, part)
			_ = http.NewResponseController(w).Flush()
		}
		done()
	}
}

// Ported from Django: tests/handlers/tests.py::SignalsTests.test_request_signals_streaming_response
//
// Go: a streaming view writes its whole response before ServeHTTP returns,
// so RequestFinished comes after the last part, where Django sends
// request_finished when the client consumed the response.
func TestRequestSignalsStreamingResponse(t *testing.T) {
	var app *Application
	var signals *[]string
	app = newHandlersApp(t, urls.Path("streaming/", streamingView(func() {
		*signals = append(*signals, "streamed")
	}), "streaming"))
	signals, _ = signalLog(t, app)
	resp := djangotest.NewClient(t, app.Handler).Get("/streaming/")
	djangotest.AssertEqual(t, string(resp.Body), "streaming content")
	djangotest.AssertEqual(t, *signals, []string{"started", "streamed", "finished"})
}

// TestRequestSignalErrors checks that an error of a RequestStarted receiver
// answers the request with a 500 without serving it, and that an error of a
// RequestFinished receiver is logged and leaves the response as it was.
//
// No Django test exists: the exception of a receiver leaves Django's handler.
func TestRequestSignalErrors(t *testing.T) {
	logs := captureSlog(t)
	served := false
	app := newHandlersApp(t, urls.PathFunc("served/", func(w http.ResponseWriter, _ *http.Request) {
		served = true
		_, _ = io.WriteString(w, "served")
	}, "served"))
	client := djangotest.NewClient(t, app.Handler)

	disconnect := app.RequestStarted.Connect(func(context.Context, *http.Request) error {
		return errors.New("start failed")
	})
	resp := client.Get("/served/")
	disconnect()
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusInternalServerError)
	djangotest.AssertEqual(t, served, false)

	t.Cleanup(app.RequestFinished.Connect(func(context.Context, *http.Request) error {
		return errors.New("finish failed")
	}))
	djangotest.AssertContains(t, client.Get("/served/"), "served")
	records := logs.atLeast(slog.LevelError)
	messages := make([]string, 0, len(records))
	for _, rec := range records {
		messages = append(messages, rec.Message)
	}
	djangotest.AssertEqual(t, messages, []string{
		"Internal Server Error: /served/", "djangogo: a request_finished receiver failed",
	})
}

// TestDebugQueryLog checks that with Settings.Debug the database logs its
// statements and each request gets an orm.QueryLog, and that without it
// neither happens.
//
// No Django test exists: Django resets connection.queries on
// request_started, and logs with DEBUG.
func TestDebugQueryLog(t *testing.T) {
	for _, debug := range []bool{true, false} {
		t.Run(fmt.Sprint(debug), func(t *testing.T) {
			var app *Application
			app = newWiredApp(t, conf.Settings{
				Debug:        debug,
				AllowedHosts: []string{djangotest.DefaultHost},
				Database:     memoryDB(t),
			}, routeApp{[]urls.Route{urls.PathFunc("query/", func(w http.ResponseWriter, r *http.Request) {
				if _, err := app.DB.Exec(r.Context(), "SELECT 1"); err != nil {
					t.Errorf("Exec: %v", err)
				}
				logged := -1
				if l := orm.QueryLogFrom(r.Context()); l != nil {
					logged = len(l.Queries())
				}
				_, _ = fmt.Fprint(w, logged)
			}, "query")}})
			want := "-1"
			if debug {
				want = "1"
			}

			resp := djangotest.NewClient(t, app.Handler).Get("/query/")
			djangotest.AssertEqual(t, string(resp.Body), want)
			djangotest.AssertEqual(t, app.DB.QueriesLogged(), debug)
		})
	}
}

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_async_view.
// Go has no async views.

// Ported from Django: tests/handlers/tests.py::HandlerRequestTests.test_suspiciousop_in_view_returns_400
func TestSuspiciousOpInViewReturns400(t *testing.T) {
	captureSlog(t)
	app := newHandlersApp(t)
	djangotest.AssertEqual(t, djangotest.NewClient(t, app.Handler).Get("/suspicious/").StatusCode, http.StatusBadRequest)
}

// Ported from Django: tests/handlers/tests.py::HandlerRequestTests.test_bad_request_in_view_returns_400
func TestBadRequestInViewReturns400(t *testing.T) {
	captureSlog(t)
	app := newHandlersApp(t)
	djangotest.AssertEqual(t, djangotest.NewClient(t, app.Handler).Get("/bad_request/").StatusCode, http.StatusBadRequest)
}

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_environ_path_info_type.
// A Go request has no WSGI environ; its path is a string.

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_handle_accepts_httpstatus_enum_value.
// A Go status is an int.

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_middleware_returns_none.
// A Go middleware is a function that returns the handler.

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_no_response.
// A Go view writes its response; one that writes nothing answers with an
// empty 200, as net/http does.

// HandlerRequestTests.test_streaming is ported in the middleware package.

// No Go counterpart: tests/handlers/tests.py::HandlerRequestTests.test_async_streaming.
// Go has no async iterators.

// No Go counterpart: tests/handlers/tests.py::AsyncHandlerRequestTests.test_sync_view,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_async_view,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_suspiciousop_in_view_returns_400,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_bad_request_in_view_returns_400,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_no_response,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_unawaited_response,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_sync_streaming,
// tests/handlers/tests.py::AsyncHandlerRequestTests.test_async_streaming:
// Go has no ASGI handler; the HandlerRequestTests ports above cover the same
// views. test_root_path is ported in the urls package, test_force_script_name
// in script_prefix_test.go.
