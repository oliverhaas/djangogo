package djangogo_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// No Go counterpart: tests/builtin_server/tests.py::WSGIFileWrapperTests.test_file_wrapper_uses_sendfile: the test drives wsgiref's ServerHandler and its wsgi.file_wrapper/sendfile; djangogo serves with net/http, whose ResponseWriter uses sendfile through io.ReaderFrom by itself, and FileResponse is tested in http.
// No Go counterpart: tests/builtin_server/tests.py::WSGIFileWrapperTests.test_file_wrapper_no_sendfile: the test drives wsgiref's ServerHandler and its wsgi.file_wrapper/sendfile; djangogo serves with net/http, whose ResponseWriter uses sendfile through io.ReaderFrom by itself, and FileResponse is tested in http.
// No Go counterpart: tests/builtin_server/tests.py::WSGIFileWrapperTests.test_file_response_closing: the test drives wsgiref's ServerHandler and its wsgi.file_wrapper/sendfile; djangogo serves with net/http, whose ResponseWriter uses sendfile through io.ReaderFrom by itself, and FileResponse is tested in http.
// No Go counterpart: tests/builtin_server/tests.py::WSGIFileWrapperTests.test_file_response_call_request_finished: the test drives wsgiref's ServerHandler and its wsgi.file_wrapper/sendfile; djangogo serves with net/http, whose ResponseWriter uses sendfile through io.ReaderFrom by itself, and FileResponse is tested in http.
// No Go counterpart: tests/builtin_server/tests.py::ServerHandlerChunksProperly.test_chunked_data: the test drives wsgiref's ServerHandler and its wsgi.file_wrapper/sendfile; djangogo serves with net/http, whose ResponseWriter uses sendfile through io.ReaderFrom by itself, and FileResponse is tested in http.

// The tests in this file are ports of Django's tests/servers. Django starts
// a LiveServerTestCase, a server thread for the test class, with the views of
// tests/servers/views.py. djangotest has no live server, so the ports run
// runserver on a free port with the same views and send real requests to it.
//
// No Go counterpart: tests/servers/tests.py::LiveServerTestCloseConnectionTest.test_closes_connections,
// tests/servers/test_liveserverthread.py::LiveServerThreadTest.test_closes_connections:
// Django's threaded server closes the database connections of each request
// thread. A Go server shares the database/sql pool of the application, which
// takes the connections back itself.
//
// No Go counterpart: tests/servers/tests.py::LiveServerInMemoryDatabaseLockTest.test_in_memory_database_lock:
// Django hands the connection of the test to the server thread, so that an
// in-memory SQLite database is not locked by a second connection. runserver
// uses the pool of the application; there is no connection to hand over.
//
// No Go counterpart: tests/servers/tests.py::LiveServerTestCaseSetupTest.test_set_up_class,
// tests/servers/tests.py::LiveServerAddress.test_live_server_url_is_class_property,
// tests/servers/test_liveserverthread.py::LiveServerThreadTest.test_server_class:
// these test the class setup of LiveServerTestCase (ALLOWED_HOSTS put back
// after a failed start, the classproperty live_server_url, the server_class
// attribute of LiveServerThread). There is no such class in Go.
//
// No Go counterpart: tests/servers/tests.py::SingleThreadLiveServerViews.test_closes_connection_with_content_length:
// it tests the single-threaded WSGIServer, which closes every connection.
// net/http has no single-threaded mode; runserver --nothreading does nothing.
//
// No Go counterpart: tests/servers/test_basehttp.py::WSGIServerTestCase.test_broken_pipe_errors:
// it tests WSGIServer.handle_error for BrokenPipeError and its relatives.
// net/http drops a connection that the client closed without a traceback,
// and has no handle_error hook.
//
// tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_log_message
// is ported as TestLogMessage in middleware/django_servers_test.go, where
// RequestLogOptions.Logger chooses the level; runserver passes
// Application.ServerLog there.

// srvPerson is the Person model of tests/servers/models.py.
type srvPerson struct {
	ID   int64
	Name string `orm:"max_length=255"`
}

// serversApp is the app "servers": its model and the routes of
// tests/servers/urls.py.
type serversApp struct {
	// db is the database of the application. The test sets it once New has
	// built the application, before the server starts.
	db *orm.DB
}

// Name returns the name of the app.
func (*serversApp) Name() string { return "servers" }

// Models returns the model of the app.
func (*serversApp) Models() []any { return []any{&srvPerson{}} }

// URLs returns the routes of tests/servers/urls.py, with the views of
// tests/servers/views.py.
func (a *serversApp) URLs() []urls.Route {
	text := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, s) }
	}
	return []urls.Route{
		urls.PathFunc("example_view/", text("example view"), ""),
		urls.PathFunc("streaming_example_view/", func(w http.ResponseWriter, _ *http.Request) {
			// StreamingHttpResponse((b"I", b"am", b"a", b"stream")): each
			// part is flushed, so the response has no length.
			rc := http.NewResponseController(w)
			for _, part := range []string{"I", "am", "a", "stream"} {
				_, _ = io.WriteString(w, part)
				_ = rc.Flush()
			}
		}, ""),
		urls.PathFunc("model_view/", func(w http.ResponseWriter, r *http.Request) {
			people, err := orm.Query[srvPerson](a.db).All(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			names := make([]string, len(people))
			for i, p := range people {
				names[i] = p.Name
			}
			_, _ = io.WriteString(w, strings.Join(names, "\n"))
		}, ""),
		urls.PathFunc("create_model_instance/", func(w http.ResponseWriter, r *http.Request) {
			if err := orm.Query[srvPerson](a.db).Create(r.Context(), &srvPerson{Name: "emily"}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		}, ""),
		urls.PathFunc("environ_view/", func(w http.ResponseWriter, r *http.Request) {
			// A Go request has no WSGI environ; the view writes the query
			// string in the format of the environ line that the test reads.
			_, _ = io.WriteString(w, "QUERY_STRING: '"+r.URL.RawQuery+"'\n")
		}, ""),
		urls.PathFunc("subview_calling_view/", func(w http.ResponseWriter, r *http.Request) {
			body, err := fetch(r.URL.Query().Get("url") + "/subview/")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, "subview calling view: "+body)
		}, ""),
		urls.PathFunc("subview/", text("subview"), ""),
		urls.PathFunc("check_model_instance_from_subview/", func(w http.ResponseWriter, r *http.Request) {
			base := r.URL.Query().Get("url")
			if _, err := fetch(base + "/create_model_instance/"); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			body, err := fetch(base + "/model_view/")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = io.WriteString(w, "subview calling view: "+body)
		}, ""),
		urls.Path("method_view/", csrf.Exempt(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, r.Method)
		})), ""),
		urls.PathFunc("underscore_headers/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "Some-Header:"+strings.Join(r.Header.Values("Some-Header"), ","))
		}, ""),
		urls.PathFunc("hello/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Has("length") {
				w.Header().Set("Content-Length", strconv.Itoa(len(helloWorldBody)))
			}
			_, _ = io.WriteString(w, helloWorldBody)
		}, ""),
	}
}

// helloWorldBody is the body of the hello world app of test_basehttp.py.
const helloWorldBody = "<!DOCTYPE html><html><body>Hello World</body></html>"

// fetch requests rawURL and returns the body, as urlopen does in the views.
func fetch(rawURL string) (string, error) {
	resp, err := http.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// serversSettings are the settings of LiveServerBase: the static files of a
// temporary directory and the media files of another, served by the route
// of urls.Static. Django's live server serves MEDIA_URL by itself; a
// Djan-Go-Go project adds the route, as a Django project does for runserver.
func serversSettings(t *testing.T) conf.Settings {
	t.Helper()
	static, media := t.TempDir(), t.TempDir()
	writeServersFile(t, filepath.Join(static, "example_static_file.txt"), "example static file\n")
	writeServersFile(t, filepath.Join(media, "example_media_file.txt"), "example media file\n")
	return conf.Settings{
		Debug:           true,
		AllowedHosts:    []string{"127.0.0.1", "testserver"},
		StaticFilesDirs: []string{static},
		MediaURL:        "/media/",
		MediaRoot:       media,
		// Each application gets its own database, as TestLiveServerPortBind
		// runs two.
		Database: conf.Database{
			Driver: conf.DriverSQLite,
			DSN:    "file:servers" + strconv.FormatInt(serversDBs.Add(1), 10) + "?mode=memory&cache=shared",
		},
	}
}

// serversDBs counts the databases of serversSettings.
var serversDBs atomic.Int64

// writeServersFile writes content to path.
func writeServersFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// mediaApp serves the files of root under the URL prefix.
type mediaApp struct{ prefix, root string }

// Name returns the name of the app.
func (mediaApp) Name() string { return "media" }

// URLs returns the route of urls.Static for the media files.
func (a mediaApp) URLs() []urls.Route {
	return urls.Static(a.prefix, staticfiles.Serve(a.root), true)
}

// serversLiveApp returns the application of LiveServerBase with the people
// of the fixture testdata.json, jane and robert, in its database.
func serversLiveApp(t *testing.T) *djangogo.Application {
	t.Helper()
	s := serversSettings(t)
	s.SecretKey = "k"
	sa := &serversApp{}
	app, err := djangogo.New(s, sa, mediaApp{prefix: s.MediaURL, root: s.MediaRoot})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	app.Out, app.Err = &lockedBuffer{}, &lockedBuffer{}
	sa.db = app.DB
	ctx := context.Background()
	if err := app.DB.CreateTables(ctx, app.Models.Models()...); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"jane", "robert"} {
		if err := orm.Query[srvPerson](app.DB).Create(ctx, &srvPerson{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// liveServer runs runserver for app on a free port and calls do with the
// URL of the server, as live_server_url.
func liveServer(t *testing.T, app *djangogo.Application, do func(liveServerURL string)) {
	t.Helper()
	err := serveRunserver(t, app, func(addr net.Addr) { do("http://" + addr.String()) }, "127.0.0.1:0")
	if err != nil {
		t.Fatalf("runserver: %v", err)
	}
}

// srvResponse is what a test reads from a response of the server.
type srvResponse struct {
	status int
	body   string
	// willClose is HTTPResponse.will_close: the server closes the
	// connection after the response.
	willClose bool
	// connection is the Connection header.
	connection string
	// contentLength is the Content-Length, -1 when the response has none.
	contentLength int64
	proto         string
}

// exchange sends the raw requests one after the other on one connection to
// the server, as Python's HTTPConnection does, and returns the responses. It
// runs in the goroutine of the server hook, so it reports an error with
// Errorf and returns the responses read so far.
func exchange(t *testing.T, liveServerURL string, raws ...string) []srvResponse {
	conn, err := net.Dial("tcp", strings.TrimPrefix(liveServerURL, "http://"))
	if err != nil {
		t.Errorf("dial %s: %v", liveServerURL, err)
		return nil
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	var out []srvResponse
	for _, raw := range raws {
		if _, err := io.WriteString(conn, raw); err != nil {
			t.Errorf("write %q: %v", raw, err)
			return out
		}
		method, _, _ := strings.Cut(raw, " ")
		resp, err := http.ReadResponse(br, &http.Request{Method: method})
		if err != nil {
			t.Errorf("read the response of %q: %v", raw, err)
			return out
		}
		b, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Errorf("read the body of %q: %v", raw, err)
			return out
		}
		// http.ReadResponse turns "Connection: close" into resp.Close and
		// drops the header.
		out = append(out, srvResponse{
			status:        resp.StatusCode,
			body:          string(b),
			willClose:     resp.Close,
			connection:    resp.Header.Get("Connection"),
			contentLength: resp.ContentLength,
			proto:         resp.Proto,
		})
	}
	return out
}

// rawRequest returns an HTTP/1.1 request for path with the Connection header
// connection and the body.
func rawRequest(method, path, connection, body string) string {
	req := method + " " + path + " HTTP/1.1\r\nHost: testserver\r\nConnection: " + connection + "\r\n"
	if body != "" {
		req += "Content-Length: " + strconv.Itoa(len(body)) + "\r\n"
	}
	return req + "\r\n" + body
}

// wantResponses checks the number of responses and returns them.
func wantResponses(t *testing.T, got []srvResponse, n int) []srvResponse {
	t.Helper()
	if len(got) != n {
		t.Fatalf("got %d responses, want %d", len(got), n)
	}
	return got
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_protocol
func TestLiveServerProtocol(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u, rawRequest("GET", "/example_view/", "keep-alive", ""))
	})
	resp := wantResponses(t, got, 1)[0]
	if resp.proto != "HTTP/1.1" {
		t.Errorf("protocol = %q, want HTTP/1.1", resp.proto)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_closes_connection_without_content_length
// Go: net/http sends a response without a length in chunks and keeps the
// connection alive, where Django's server closes it. A request with
// "Connection: close" gets "Connection: close" back and the server closes
// the connection, as Django's does.
func TestLiveServerClosesConnectionWithoutContentLength(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u,
			rawRequest("GET", "/streaming_example_view/", "keep-alive", ""),
			rawRequest("GET", "/streaming_example_view/", "close", ""))
	})
	got = wantResponses(t, got, 2)
	if r := got[0]; r.willClose || r.body != "Iamastream" || r.status != http.StatusOK || r.connection != "" {
		t.Errorf("keep-alive response = %+v, want 200 \"Iamastream\" on an open connection", r)
	}
	if r := got[1]; !r.willClose || r.body != "Iamastream" || r.status != http.StatusOK {
		t.Errorf("close response = %+v, want 200 \"Iamastream\" and Connection: close", r)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_keep_alive_on_connection_with_content_length
// Go: Django's server keeps the connection alive after a request with
// "Connection: close". net/http closes it and says so with "Connection:
// close", as RFC 9112 asks of a server that receives the close option.
func TestLiveServerKeepAliveOnConnectionWithContentLength(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u,
			rawRequest("GET", "/example_view/", "keep-alive", ""),
			rawRequest("GET", "/example_view/", "close", ""))
	})
	got = wantResponses(t, got, 2)
	if r := got[0]; r.willClose || r.body != "example view" || r.status != http.StatusOK || r.connection != "" {
		t.Errorf("keep-alive response = %+v, want 200 \"example view\" without a Connection header", r)
	}
	if r := got[1]; !r.willClose || r.body != "example view" || r.status != http.StatusOK {
		t.Errorf("close response = %+v, want 200 \"example view\" and Connection: close", r)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_keep_alive_connection_clears_previous_request_data
// Go: as in TestLiveServerKeepAliveOnConnectionWithContentLength, the
// response to "Connection: close" closes the connection.
func TestLiveServerKeepAliveConnectionClearsPreviousRequestData(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u,
			rawRequest("POST", "/method_view/", "keep-alive", "{}"),
			rawRequest("POST", "/method_view/", "close", "{}"))
	})
	got = wantResponses(t, got, 2)
	if r := got[0]; r.willClose || r.status != http.StatusOK || r.body != "POST" {
		t.Errorf("keep-alive response = %+v, want 200 \"POST\" on an open connection", r)
	}
	if r := got[1]; !r.willClose || r.status != http.StatusOK || r.body != "POST" {
		t.Errorf("close response = %+v, want 200 \"POST\" and a closed connection", r)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_404
func TestLiveServer404(t *testing.T) {
	app := serversLiveApp(t)
	var status int
	liveServer(t, app, func(u string) { status, _ = getURL(t, u+"/") })
	if status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_view
func TestLiveServerView(t *testing.T) {
	app := serversLiveApp(t)
	var body string
	liveServer(t, app, func(u string) { _, body = getURL(t, u+"/example_view/") })
	if body != "example view" {
		t.Errorf("body = %q, want %q", body, "example view")
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_static_files
// Go: Django's live server serves STATIC_ROOT; runserver serves the files
// that the finders find, here in StaticFilesDirs.
//
// No Go counterpart: tests/servers/tests.py::LiveServerViews.test_no_collectstatic_emulation:
// Django's live server serves only STATIC_ROOT and answers 404 for a file
// that collectstatic has not copied there. There is no live server apart from
// runserver, which serves the files of the finders, as Django's runserver
// does.
func TestLiveServerStaticFiles(t *testing.T) {
	app := serversLiveApp(t)
	var status int
	var body string
	liveServer(t, app, func(u string) { status, body = getURL(t, u+"/static/example_static_file.txt") })
	if status != http.StatusOK || strings.TrimRight(body, "\r\n") != "example static file" {
		t.Errorf("GET = %d %q, want 200 \"example static file\"", status, body)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_media_files
// Go: the media files are served by the route of urls.Static, see
// serversSettings.
func TestLiveServerMediaFiles(t *testing.T) {
	app := serversLiveApp(t)
	var status int
	var body string
	liveServer(t, app, func(u string) { status, body = getURL(t, u+"/media/example_media_file.txt") })
	if status != http.StatusOK || strings.TrimRight(body, "\r\n") != "example media file" {
		t.Errorf("GET = %d %q, want 200 \"example media file\"", status, body)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerViews.test_environ
// Go: the view writes the raw query of the URL, which is QUERY_STRING.
func TestLiveServerEnviron(t *testing.T) {
	app := serversLiveApp(t)
	var body string
	liveServer(t, app, func(u string) {
		_, body = getURL(t, u+"/environ_view/?"+url.Values{"q": {"тест"}}.Encode())
	})
	if !strings.Contains(body, "QUERY_STRING: 'q=%D1%82%D0%B5%D1%81%D1%82'") {
		t.Errorf("body = %q, want the encoded query string", body)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerDatabase.test_fixtures_loaded
// Go: the test creates the people of the fixture testdata.json.
func TestLiveServerFixturesLoaded(t *testing.T) {
	app := serversLiveApp(t)
	var body string
	liveServer(t, app, func(u string) { _, body = getURL(t, u+"/model_view/") })
	names := strings.Split(body, "\n")
	slices.Sort(names)
	if !slices.Equal(names, []string{"jane", "robert"}) {
		t.Errorf("people = %q, want jane and robert", names)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerDatabase.test_database_writes
func TestLiveServerDatabaseWrites(t *testing.T) {
	app := serversLiveApp(t)
	liveServer(t, app, func(u string) { _, _ = getURL(t, u+"/create_model_instance/") })
	people, err := orm.Query[srvPerson](app.DB).OrderBy("pk").All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(people))
	for i, p := range people {
		names[i] = p.Name
	}
	if !slices.Equal(names, []string{"jane", "robert", "emily"}) {
		t.Errorf("people = %q, want jane, robert, emily", names)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerPort.test_port_bind
// Go: the port 0 lets the system pick a free port for each server.
func TestLiveServerPortBind(t *testing.T) {
	app, other := serversLiveApp(t), serversLiveApp(t)
	var first, second string
	liveServer(t, app, func(u string) {
		first = u
		err := serveRunserver(t, other, func(addr net.Addr) { second = "http://" + addr.String() }, "127.0.0.1:0")
		if err != nil {
			t.Errorf("second runserver: %v", err)
		}
	})
	if first == "" || first == second {
		t.Errorf("Acquired duplicate server addresses for server threads: %s", first)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerPort.test_specified_port_bind
// Go: the port is the one given to runserver.
func TestLiveServerSpecifiedPortBind(t *testing.T) {
	app := serversLiveApp(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	var got string
	err = serveRunserver(t, app, func(addr net.Addr) { got = strconv.Itoa(addr.(*net.TCPAddr).Port) }, "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("runserver: %v", err)
	}
	if got != port {
		t.Errorf("Did not use specified port for LiveServerTestCase thread: %s, got %s", port, got)
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerThreadedTests.test_view_calls_subview
func TestLiveServerViewCallsSubview(t *testing.T) {
	app := serversLiveApp(t)
	var body string
	liveServer(t, app, func(u string) {
		_, body = getURL(t, u+"/subview_calling_view/?"+url.Values{"url": {u}}.Encode())
	})
	if body != "subview calling view: subview" {
		t.Errorf("body = %q, want %q", body, "subview calling view: subview")
	}
}

// Ported from Django: tests/servers/tests.py::LiveServerThreadedTests.test_check_model_instance_from_subview
func TestLiveServerCheckModelInstanceFromSubview(t *testing.T) {
	app := serversLiveApp(t)
	var body string
	liveServer(t, app, func(u string) {
		_, body = getURL(t, u+"/check_model_instance_from_subview/?"+url.Values{"url": {u}}.Encode())
	})
	if !strings.Contains(body, "emily") {
		t.Errorf("body = %q, want it to hold emily", body)
	}
}

// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_strips_underscore_headers
// Go: Django drops a header with an underscore, because WSGI maps
// "Some_Header" and "Some-Header" to the same HTTP_SOME_HEADER. net/http
// keeps "Some_Header" under its own name, so it cannot take the place of
// Some-Header. The view writes the values of Some-Header.
func TestStripsUnderscoreHeaders(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u, "GET /underscore_headers/ HTTP/1.0\r\nHost: testserver\r\n"+
			"Some-Header: good\r\nSome_Header: bad\r\nOther_Header: bad\r\n\r\n")
	})
	resp := wantResponses(t, got, 1)[0]
	if resp.body != "Some-Header:good" {
		t.Errorf("body = %q, want %q", resp.body, "Some-Header:good")
	}
}

// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_no_body_returned_for_head_requests
// Go: Django's server sends no Content-Length for HEAD when the app gave
// none. net/http sends the length of the body that the handler wrote, as RFC
// 9110 allows, so the port does not check the header for HEAD.
func TestNoBodyReturnedForHeadRequests(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = append(got, exchange(t, u, "GET /hello/ HTTP/1.0\r\nHost: testserver\r\n\r\n")...)
		got = append(got, exchange(t, u, "HEAD /hello/ HTTP/1.0\r\nHost: testserver\r\n\r\n")...)
	})
	got = wantResponses(t, got, 2)
	if r := got[0]; r.body != helloWorldBody || r.contentLength != int64(len(helloWorldBody)) || r.connection == "close" {
		t.Errorf("GET response = %+v, want the body with its Content-Length and no Connection: close", r)
	}
	if r := got[1]; r.body != "" || r.connection == "close" {
		t.Errorf("HEAD response = %+v, want no body and no Connection: close", r)
	}
}

// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_non_zero_content_length_set_head_request
func TestNonZeroContentLengthSetHeadRequest(t *testing.T) {
	app := serversLiveApp(t)
	var got []srvResponse
	liveServer(t, app, func(u string) {
		got = exchange(t, u, "HEAD /hello/?length HTTP/1.0\r\nHost: testserver\r\n\r\n")
	})
	r := wantResponses(t, got, 1)[0]
	if r.body != "" || r.contentLength != int64(len(helloWorldBody)) || r.connection == "close" {
		t.Errorf("HEAD response = %+v, want no body, Content-Length %d and no Connection: close", r, len(helloWorldBody))
	}
}

// getURL requests rawURL and returns the status and body, as urlopen does.
// It runs in the goroutine of the server hook, so it reports an error with
// Errorf.
func getURL(t *testing.T, rawURL string) (status int, body string) {
	resp, err := http.Get(rawURL)
	if err != nil {
		t.Errorf("GET %s: %v", rawURL, err)
		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Errorf("read the body of %s: %v", rawURL, err)
	}
	return resp.StatusCode, string(b)
}

// serverLogRecorder is a slog.Handler that keeps the records of
// Application.ServerLog, the counterpart of assertLogs("django.server").
type serverLogRecorder struct {
	mu      sync.Mutex
	records []slog.Record
}

// Enabled accepts every level.
func (*serverLogRecorder) Enabled(context.Context, slog.Level) bool { return true }

// Handle keeps the record.
func (h *serverLogRecorder) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, r.Clone())
	return nil
}

// WithAttrs returns the recorder itself.
func (h *serverLogRecorder) WithAttrs([]slog.Attr) slog.Handler { return h }

// WithGroup returns the recorder itself.
func (h *serverLogRecorder) WithGroup(string) slog.Handler { return h }

// all returns the records kept so far.
func (h *serverLogRecorder) all() []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.records)
}

// httpsNotice is the line runserver logs for a client that speaks HTTPS.
const httpsNotice = "You're accessing the development server over HTTPS, but it only supports HTTP."

// sendTLSHello sends the start of a TLS ClientHello record to the server,
// as a browser does that opens https:// on the port of runserver, and reads
// until the server closes the connection. It runs in the goroutine of the
// server hook, so it reports an error with Errorf.
func sendTLSHello(t *testing.T, liveServerURL string) {
	conn, err := net.Dial("tcp", strings.TrimPrefix(liveServerURL, "http://"))
	if err != nil {
		t.Errorf("dial %s: %v", liveServerURL, err)
		return
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	// A handshake record (0x16) of TLS 1.0 (0x03 0x01) with a ClientHello.
	if _, err := conn.Write([]byte("\x16\x03\x01\x00\x05\x01\x00\x00\x01\x00")); err != nil {
		t.Errorf("write the handshake: %v", err)
		return
	}
	// Without more bytes the server would wait for the end of the request
	// line; the end of the stream lets it answer and close at once.
	_ = conn.(*net.TCPConn).CloseWrite()
	// The answer does not matter; reading it waits until the server is done
	// with the connection.
	_, _ = io.Copy(io.Discard, conn)
}

// Ported from Django: tests/servers/test_basehttp.py::WSGIRequestHandlerTestCase.test_https
// Go: Django calls log_message with a request line that starts with the
// bytes of a TLS handshake. Here a client sends such bytes to runserver,
// which sees them on the connection and logs to Application.ServerLog.
func TestHTTPS(t *testing.T) {
	app := serversLiveApp(t)
	logs := &serverLogRecorder{}
	app.ServerLog = slog.New(logs)
	liveServer(t, app, func(u string) { sendTLSHello(t, u) })

	var errRecords []slog.Record
	for _, r := range logs.all() {
		if r.Level >= slog.LevelError {
			errRecords = append(errRecords, r)
		}
	}
	if len(errRecords) == 0 {
		t.Fatal("no error record")
	}
	if errRecords[0].Message != httpsNotice {
		t.Errorf("message = %q, want %q", errRecords[0].Message, httpsNotice)
	}
}

// No Django test exists: without Application.ServerLog the notice about
// HTTPS is a line of Err, once for the connection, and a plain HTTP request
// gets no notice.
func TestHTTPSNoticeWithoutServerLog(t *testing.T) {
	app := serversLiveApp(t)
	errOut := app.Err.(*lockedBuffer)
	liveServer(t, app, func(u string) {
		if got := exchange(t, u, rawRequest("GET", "/example_view/", "close", "")); len(got) != 1 {
			t.Errorf("got %d responses, want 1", len(got))
		}
		if strings.Contains(errOut.String(), httpsNotice) {
			t.Errorf("notice after a plain HTTP request:\n%s", errOut.String())
		}
		sendTLSHello(t, u)
	})
	if got := strings.Count(errOut.String(), "] "+httpsNotice+"\n"); got != 1 {
		t.Errorf("Err has the notice %d times, want 1:\n%s", got, errOut.String())
	}
}
