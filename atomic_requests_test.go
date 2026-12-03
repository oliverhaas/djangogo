package djangogo

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// newAtomicApp builds an application with AtomicRequests on the default
// database, a table t to write to, and the route of each view.
func newAtomicApp(t *testing.T, routes map[string]func(app *Application) http.Handler) *Application {
	t.Helper()
	db := memoryDB(t)
	db.AtomicRequests = true
	var app *Application
	list := make([]urls.Route, 0, len(routes))
	for path, view := range routes {
		list = append(list, urls.Path(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			view(app).ServeHTTP(w, r)
		}), ""))
	}
	app = newWiredApp(t, conf.Settings{Database: db, AllowedHosts: []string{djangotest.DefaultHost}}, routeApp{list})
	if _, err := app.DB.Exec(context.Background(), "CREATE TABLE t (id integer)"); err != nil {
		t.Fatal(err)
	}
	return app
}

// insertRow inserts a row into the table t of app in the context of r.
func insertRow(t *testing.T, app *Application, r *http.Request) {
	t.Helper()
	if _, err := app.DB.Exec(r.Context(), "INSERT INTO t (id) VALUES (1)"); err != nil {
		t.Error(err)
	}
}

// rowCount returns the number of rows in the table t of app.
func rowCount(t *testing.T, app *Application) int {
	t.Helper()
	rows, err := app.DB.QueryRows(context.Background(), "SELECT COUNT(*) FROM t")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var n int
	for rows.Next() {
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAtomicRequestsCommit checks that the writes of a view that succeeds
// are committed, and that its response arrives as the view wrote it.
//
// No Django test exists: Django's tests only ask whether the view runs in a
// transaction.
func TestAtomicRequestsCommit(t *testing.T) {
	app := newAtomicApp(t, map[string]func(*Application) http.Handler{
		"made/": func(app *Application) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				insertRow(t, app, r)
				w.Header().Set("X-Made", "yes")
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, "made")
			})
		},
	})
	resp := djangotest.NewClient(t, app.Handler).Get("/made/")
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusCreated)
	djangotest.AssertEqual(t, resp.Header.Get("X-Made"), "yes")
	djangotest.AssertEqual(t, string(resp.Body), "made")
	djangotest.AssertEqual(t, rowCount(t, app), 1)
}

// TestAtomicRequestsRollback checks that the writes of a view that returns
// an error or panics are rolled back, as Django rolls back a view that
// raises.
//
// No Django test exists: Django's tests only ask whether the view runs in a
// transaction.
func TestAtomicRequestsRollback(t *testing.T) {
	captureSlog(t)
	app := newAtomicApp(t, map[string]func(*Application) http.Handler{
		"missing/": func(app *Application) http.Handler {
			return views.Handler(app.Templates, func(_ http.ResponseWriter, r *http.Request) error {
				insertRow(t, app, r)
				return views.NotFound("gone")
			})
		},
		"panic/": func(app *Application) http.Handler {
			return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				insertRow(t, app, r)
				panic("boom")
			})
		},
	})
	client := djangotest.NewClient(t, app.Handler)
	djangotest.AssertEqual(t, client.Get("/missing/").StatusCode, http.StatusNotFound)
	djangotest.AssertEqual(t, client.Get("/panic/").StatusCode, http.StatusInternalServerError)
	djangotest.AssertEqual(t, rowCount(t, app), 0)
}

// TestAtomicRequestsFailedCommit checks that a commit that fails, here an
// OnCommit callback, is answered with a 500 in place of the response of the
// view, and that a view that flushed keeps its response and the failure is
// logged.
//
// No Django test exists: Django's tests only ask whether the view runs in a
// transaction.
func TestAtomicRequestsFailedCommit(t *testing.T) {
	logs := captureSlog(t)
	failingCommit := func(app *Application, r *http.Request) {
		err := app.DB.OnCommit(r.Context(), func(context.Context) error { return errors.New("commit hook failed") })
		if err != nil {
			t.Error(err)
		}
	}
	app := newAtomicApp(t, map[string]func(*Application) http.Handler{
		"buffered/": func(app *Application) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				failingCommit(app, r)
				_, _ = io.WriteString(w, "view body")
			})
		},
		"flushed/": func(app *Application) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				failingCommit(app, r)
				_, _ = io.WriteString(w, "view body")
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Error(err)
				}
			})
		},
	})
	client := djangotest.NewClient(t, app.Handler)

	resp := client.Get("/buffered/")
	djangotest.AssertEqual(t, resp.StatusCode, http.StatusInternalServerError)
	djangotest.AssertNotContains(t, resp, "view body", djangotest.StatusCode(http.StatusInternalServerError))

	resp = client.Get("/flushed/")
	djangotest.AssertContains(t, resp, "view body")
	records := logs.atLeast(slog.LevelError)
	messages := make([]string, 0, len(records))
	for _, rec := range records {
		messages = append(messages, rec.Message)
	}
	djangotest.AssertEqual(t, messages, []string{"Internal Server Error: /buffered/", "Internal Server Error: /flushed/"})
}

// statusLog is a response writer that records the statuses it gets and the
// headers at each of them.
type statusLog struct {
	header   http.Header
	statuses []int
	headers  []http.Header
	body     []byte
}

func (s *statusLog) Header() http.Header { return s.header }

func (s *statusLog) WriteHeader(status int) {
	s.statuses = append(s.statuses, status)
	s.headers = append(s.headers, s.header.Clone())
}

func (s *statusLog) Write(p []byte) (int, error) {
	s.body = append(s.body, p...)
	return len(p), nil
}

// TestResponseBuffer checks that the buffer of an atomic view holds the
// response until it is sent, but sends an informational status at once.
//
// No Django test exists: Django's views return the whole response.
func TestResponseBuffer(t *testing.T) {
	w := &statusLog{header: http.Header{"X-Outer": {"1"}}}
	b := newResponseBuffer(w)
	b.Header().Set("Link", "</style.css>; rel=preload")
	b.WriteHeader(http.StatusEarlyHints)
	b.Header().Set("X-View", "1")
	b.WriteHeader(http.StatusAccepted)
	b.WriteHeader(http.StatusTeapot)
	_, _ = b.Write([]byte("body"))

	djangotest.AssertEqual(t, w.statuses, []int{http.StatusEarlyHints})
	djangotest.AssertEqual(t, w.headers[0].Get("Link"), "</style.css>; rel=preload")
	djangotest.AssertEqual(t, len(w.body), 0)

	b.send()
	djangotest.AssertEqual(t, w.statuses, []int{http.StatusEarlyHints, http.StatusAccepted})
	djangotest.AssertEqual(t, w.headers[1], http.Header{
		"X-Outer": {"1"}, "Link": {"</style.css>; rel=preload"}, "X-View": {"1"},
	})
	djangotest.AssertEqual(t, string(w.body), "body")

	// After the send the writes go through.
	_, _ = b.Write([]byte(" more"))
	djangotest.AssertEqual(t, string(w.body), "body more")
}

// TestResponseBufferFlush checks that a flush sends the response so far.
//
// No Django test exists: Django's views return the whole response.
func TestResponseBufferFlush(t *testing.T) {
	rec := httptest.NewRecorder()
	b := newResponseBuffer(rec)
	_, _ = b.Write([]byte("part"))
	djangotest.AssertEqual(t, rec.Flushed, false)
	if err := http.NewResponseController(b).Flush(); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, rec.Flushed, true)
	djangotest.AssertEqual(t, rec.Body.String(), "part")
}
