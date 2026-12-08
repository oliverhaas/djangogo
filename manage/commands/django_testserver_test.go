package commands_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file port the class ManageTestserver of Django's
// tests/admin_scripts/tests.py and test the testserver command.

// Go: Django mocks the handle method of testserver and compares the keyword
// arguments of its call. The hook of the command gets the fixtures and the
// options that the command parsed. skip_checks=True is the command that
// skips the system checks. The color options belong to the registry, not to
// the command, and stdout, settings, pythonpath and traceback have no
// counterpart.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageTestserver.test_testserver_handle_params
func TestTestserverHandleParams(t *testing.T) {
	app, _, _ := runserverApp(t, conf.Settings{Debug: true})
	var fixtures []string
	var opts commands.TestserverOptions
	commands.SetTestserverHandle(app.Commands, func(f []string, o commands.TestserverOptions) error {
		fixtures, opts = f, o
		return nil
	})
	if err := app.Execute([]string{"testserver", "blah.json"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, fixtures, []string{"blah.json"})
	djangotest.AssertEqual(t, opts, commands.TestserverOptions{
		Verbosity:   1,
		Interactive: true,
		Addrport:    "",
		UseIPv6:     false,
	})
	cmd, _ := app.Commands.Get("testserver")
	if s, ok := cmd.(manage.CheckSkipper); !ok || !s.SkipSystemChecks() {
		t.Error("testserver runs the system checks, want skip_checks")
	}
}

// Go: Django mocks create_test_db, which returns "test_db", and the handle
// methods of loaddata and runserver, and compares the keyword arguments of
// the call of runserver. The hooks of the command stand in for the three.
// The database of the test is SQLite, where Django's
// test_db_allows_multiple_connections, and so use_threading, is false.
// force_color, no_color, pythonpath, settings, traceback and verbosity are
// not options of the runserver that testserver runs.
//
// Ported from Django: tests/admin_scripts/tests.py::ManageTestserver.test_params_to_runserver
func TestTestserverParamsToRunserver(t *testing.T) {
	app, _, _ := runserverApp(t, conf.Settings{
		Debug:    true,
		Database: conf.Database{DSN: "file:testserver_params?mode=memory&cache=shared"},
	})
	var loaded []string
	var opts commands.RunserverOptions
	commands.SetTestserverSteps(app.Commands,
		func() (string, error) { return "test_db", nil },
		func(fixtures []string) error {
			loaded = fixtures
			return nil
		},
		func(o commands.RunserverOptions) error {
			opts = o
			return nil
		})
	if err := app.Execute([]string{"testserver", "blah.json"}); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, loaded, []string{"blah.json"})
	djangotest.AssertEqual(t, opts, commands.RunserverOptions{
		Addrport: "",
		ShutdownMessage: "\nServer stopped.\nNote that the test database, 'test_db', " +
			"has not been deleted. You can explore it on your own.",
		SkipChecks:       true,
		UseIPv6:          false,
		UseReloader:      false,
		UseStaticHandler: true,
		InsecureServing:  false,
		UseThreading:     false,
	})
}

// tsVisitor is the model of the app that TestTestserverServesFixtures
// serves.
type tsVisitor struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// tsApp is an app without migrations whose page lists the names of the
// visitors. It keeps the database it gets in the wire pass, as an app does.
type tsApp struct{ db *orm.DB }

// Name returns the name of the app.
func (*tsApp) Name() string { return "tsapp" }

// Models returns the model of the app.
func (*tsApp) Models() []any { return []any{&tsVisitor{}} }

// Wire keeps the database of the application.
func (a *tsApp) Wire(ctx *apps.Context) error {
	a.db = ctx.DB
	return nil
}

// URLs returns the page of the visitors.
func (a *tsApp) URLs() []urls.Route {
	return []urls.Route{urls.PathFunc("visitors/", func(w http.ResponseWriter, r *http.Request) {
		visitors, err := orm.Query[tsVisitor](a.db).All(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		names := make([]string, len(visitors))
		for i, v := range visitors {
			names[i] = v.Name
		}
		slices.Sort(names)
		_, _ = io.WriteString(w, strings.Join(names, "\n"))
	}, "visitors")}
}

// No Django test exists: testserver creates the test database in memory,
// loads the fixture into it and serves the pages of the project from it,
// also those of an app that keeps the database it got in the wire pass. The
// database of the project keeps its own row and gets none of the fixture,
// and the shutdown message names the test database.
func TestTestserverServesFixtures(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "visitors.json")
	data := `[{"model": "tsapp.tsvisitor", "pk": 1, "fields": {"name": "Ada"}}, ` +
		`{"model": "tsapp.tsvisitor", "pk": 2, "fields": {"name": "Grace"}}]`
	if err := os.WriteFile(fixture, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	projectDSN := filepath.Join(dir, "project.sqlite3")
	app, err := djangogo.New(conf.Settings{
		SecretKey:    "k",
		Debug:        true,
		AllowedHosts: []string{"127.0.0.1"},
		Database:     conf.Database{Driver: conf.DriverSQLite, DSN: projectDSN},
	}, &tsApp{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	out, errOut := &lockedBuffer{}, &lockedBuffer{}
	app.Out, app.Err = out, errOut

	ctx := context.Background()
	if err := app.DB.CreateTables(ctx, app.Models.Models()...); err != nil {
		t.Fatal(err)
	}
	if err := orm.Query[tsVisitor](app.DB).Create(ctx, &tsVisitor{Name: "Project"}); err != nil {
		t.Fatal(err)
	}

	serveCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	var status int
	var body string
	commands.SetTestserverHooks(serveCtx, app.Commands, func(addr net.Addr) {
		go func() {
			defer cancel()
			status, body = get(t, addr, "/visitors/")
		}()
	}, func() time.Time { return bannerTime })
	if err := app.Execute([]string{"testserver", "--noinput", "--addrport", "127.0.0.1:0", fixture}); err != nil {
		t.Fatalf("testserver: %v", err)
	}
	if status != http.StatusOK || body != "Ada\nGrace" {
		t.Errorf("GET /visitors/ = %d %q, want 200 and the visitors of the fixture", status, body)
	}
	const testDB = "file:memorydb_default?mode=memory&cache=shared"
	assertIn(t, errOut.String(), "Creating test database for alias 'default'...\n")
	assertIn(t, out.String(), "\nServer stopped.\nNote that the test database, '"+testDB+
		"', has not been deleted. You can explore it on your own.\n")

	sqlDB, err := sqlite.Open(projectDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	visitors, err := orm.Query[tsVisitor](orm.NewDB(sqlDB, sqlite.New(), app.Models)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(visitors) != 1 || visitors[0].Name != "Project" {
		t.Errorf("visitors of the project database = %+v, want only Project", visitors)
	}
}
