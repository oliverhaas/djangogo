package djangogo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	_ "github.com/oliverhaas/djangogo/djangotest" // makes the fast MD5 hasher the preferred one
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
)

// newSuperuserApp builds a DB-backed Application with the auth and session
// tables created, ready to run the auth and session commands. The DSN is
// unique per test so the in-memory database is not shared across tests.
func newSuperuserApp(t *testing.T) *Application {
	t.Helper()
	return buildSuperuserApp(t, "")
}

// buildSuperuserApp is newSuperuserApp with AUTH_USER_MODEL set to
// userModel and the apps extra installed after auth and sessions.
func buildSuperuserApp(t *testing.T, userModel string, extra ...apps.Config) *Application {
	t.Helper()
	return startSuperuserApp(t, conf.Settings{
		SecretKey:     "k",
		Database:      conf.Database{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"},
		AuthUserModel: userModel,
	}, extra...)
}

// newMultiDBSuperuserApp is newSuperuserApp with a second database "other"
// that has the same tables, as Django's databases = {"default", "other"}.
func newMultiDBSuperuserApp(t *testing.T) *Application {
	t.Helper()
	return startSuperuserApp(t, conf.Settings{
		SecretKey: "k",
		Databases: map[string]conf.Database{
			"default": {Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"},
			"other":   {Driver: "sqlite", DSN: "file:" + t.Name() + "_other?mode=memory&cache=shared"},
		},
	})
}

// startSuperuserApp builds the Application of s with auth, sessions and the
// apps extra installed, and creates the tables in each of its databases.
func startSuperuserApp(t *testing.T, s conf.Settings, extra ...apps.Config) *Application {
	t.Helper()
	app, err := New(s, append([]apps.Config{auth.App{}, sessions.App{}}, extra...)...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	ctx := context.Background()
	for _, alias := range []string{conf.DefaultDatabaseAlias, "other"} {
		db := app.Database(alias)
		if db == nil {
			continue
		}
		for _, m := range app.Models.Models() {
			if err := db.CreateTable(ctx, m); err != nil {
				t.Fatalf("CreateTable(%s) on %s: %v", m.Name(), alias, err)
			}
		}
	}
	app.Out = &bytes.Buffer{}
	app.Commands.Out = app.Out
	return app
}

// unsetEnv removes the environment variable for the duration of the test.
func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

// loadUser returns the user with the given username.
func loadUser(t *testing.T, app *Application, username string) auth.User {
	t.Helper()
	u, err := orm.Query[auth.User](app.DB).Get(context.Background(), "username", username)
	if err != nil {
		t.Fatalf("load user %q: %v", username, err)
	}
	return u
}

func TestCreatesuperuserMetadata(t *testing.T) {
	c := &createsuperuserCommand{}
	if c.Name() != "createsuperuser" {
		t.Errorf("Name() = %q", c.Name())
	}
	if c.Help() != "Used to create a superuser." {
		t.Errorf("Help() = %q", c.Help())
	}
}

// TestCreatesuperuserInteractiveLineInput answers the prompts through the
// application's input, which is read line by line when it is not a terminal.
func TestCreatesuperuserInteractiveLineInput(t *testing.T) {
	app := newSuperuserApp(t)
	var stderr bytes.Buffer
	app.In = strings.NewReader("root\nroot@EXAMPLE.com\nshort\nshort\nn\ncorrect-horse-battery\ncorrect-horse-battery\n")
	c := &createsuperuserCommand{app: app, stderr: &stderr, systemUsername: func() string { return "" }}

	if err := c.Run(nil); err != nil {
		t.Fatalf("createsuperuser: %v", err)
	}

	u := loadUser(t, app, "root")
	if !u.IsSuperuser || !u.IsStaff || !u.IsActive {
		t.Errorf("flags = super:%v staff:%v active:%v, want all true", u.IsSuperuser, u.IsStaff, u.IsActive)
	}
	if u.Email != "root@example.com" {
		t.Errorf("email = %q, want the normalized root@example.com", u.Email)
	}
	if !u.CheckPassword("correct-horse-battery") {
		t.Error("the password was not set")
	}
	wantOut := "Username: Email address: Password: Password (again): " +
		"Bypass password validation and create user anyway? [y/N]: " +
		"Password: Password (again): Superuser created successfully.\n"
	if got := app.Out.(*bytes.Buffer).String(); got != wantOut {
		t.Errorf("stdout = %q, want %q", got, wantOut)
	}
	wantErr := "This password is too short. It must contain at least 8 characters.\n"
	if got := stderr.String(); got != wantErr {
		t.Errorf("stderr = %q, want %q", got, wantErr)
	}
}

// TestCreatesuperuserInputEnds checks that the end of the input stops the
// prompts with an error instead of looping.
func TestCreatesuperuserInputEnds(t *testing.T) {
	app := newSuperuserApp(t)
	app.In = strings.NewReader("root\n")
	c := &createsuperuserCommand{app: app, stderr: &bytes.Buffer{}, systemUsername: func() string { return "" }}
	err := c.Run(nil)
	if err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Fatalf("Run = %v, want an error about the end of the input", err)
	}
}

func TestCreatesuperuserNoInput(t *testing.T) {
	app := newSuperuserApp(t)
	t.Setenv("DJANGO_SUPERUSER_PASSWORD", "envpass")
	c := &createsuperuserCommand{app: app}

	if err := c.Run([]string{"--username", "envroot", "--email", "e@example.com", "--noinput"}); err != nil {
		t.Fatalf("createsuperuser --noinput: %v", err)
	}
	if u := loadUser(t, app, "envroot"); !u.CheckPassword("envpass") {
		t.Error("the password of DJANGO_SUPERUSER_PASSWORD was not set")
	}
}

// TestCreatesuperuserNoInputWithoutPassword checks Django's rule that a
// superuser created with --noinput and without DJANGO_SUPERUSER_PASSWORD
// gets an unusable password.
func TestCreatesuperuserNoInputWithoutPassword(t *testing.T) {
	app := newSuperuserApp(t)
	unsetEnv(t, "DJANGO_SUPERUSER_PASSWORD")
	c := &createsuperuserCommand{app: app}

	if err := c.Run([]string{"--username", "x", "--email", "", "--no-input"}); err != nil {
		t.Fatalf("createsuperuser --no-input: %v", err)
	}
	if u := loadUser(t, app, "x"); u.HasUsablePassword() {
		t.Error("the password should be unusable")
	}
}

// TestCreatesuperuserNoInputEmptyPassword checks that an empty
// DJANGO_SUPERUSER_PASSWORD becomes the password, as Django hashes it.
func TestCreatesuperuserNoInputEmptyPassword(t *testing.T) {
	app := newSuperuserApp(t)
	t.Setenv("DJANGO_SUPERUSER_PASSWORD", "")
	c := &createsuperuserCommand{app: app}

	if err := c.Run([]string{"--username", "x", "--email", "", "--noinput"}); err != nil {
		t.Fatalf("createsuperuser --noinput: %v", err)
	}
	if u := loadUser(t, app, "x"); !u.CheckPassword("") {
		t.Error("the empty password should be set")
	}
}

func TestCreatesuperuserRequiresDB(t *testing.T) {
	app, err := New(conf.Settings{SecretKey: "k"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c := &createsuperuserCommand{app: app}
	if err := c.Run([]string{"--username", "x", "--noinput"}); !errors.Is(err, errNoDatabase) {
		t.Errorf("Run = %v, want errNoDatabase", err)
	}
}

// TestChangepasswordLineInput changes a password through the application's
// input and checks the output.
func TestChangepasswordLineInput(t *testing.T) {
	app := newSuperuserApp(t)
	if _, err := auth.CreateUser(context.Background(), app.DB, "joe", "", "qwerty", false, false, true); err != nil {
		t.Fatal(err)
	}
	app.In = strings.NewReader("one\ntwo\nnot-qwerty\nnot-qwerty\n")
	c := &changepasswordCommand{app: app, stderr: &bytes.Buffer{}}

	if err := c.Run([]string{"joe"}); err != nil {
		t.Fatalf("changepassword: %v", err)
	}
	if u := loadUser(t, app, "joe"); !u.CheckPassword("not-qwerty") {
		t.Error("the password was not changed")
	}
	want := "Changing password for user 'joe'\nPassword: Password (again): " +
		"Passwords do not match. Please try again.\nPassword: Password (again): " +
		"Password changed successfully for user 'joe'\n"
	if got := app.Out.(*bytes.Buffer).String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestChangepasswordMetadata(t *testing.T) {
	c := &changepasswordCommand{}
	if c.Name() != "changepassword" || c.Help() != "Change a user's password for django.contrib.auth." {
		t.Errorf("Name() = %q, Help() = %q", c.Name(), c.Help())
	}
}

// Ported from Django: tests/sessions_tests/tests.py::DatabaseSessionTests.test_clearsessions_command
//
// Test clearsessions command for clearing expired sessions.
func TestDatabaseSessionClearsessionsCommand(t *testing.T) {
	app := newSuperuserApp(t)
	ctx := context.Background()
	store := sessions.NewDBStore(app.DB)
	keys := func() []string {
		rows, err := orm.Query[sessions.Record](app.DB).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.SessionKey)
		}
		return out
	}
	if got := keys(); len(got) != 0 {
		t.Fatalf("sessions at the start = %v, want none", got)
	}

	// One object in the future
	session := store.New()
	session.Set("foo", "bar")
	session.SetExpiry(time.Hour)
	future, err := store.Encode(ctx, session)
	if err != nil {
		t.Fatal(err)
	}

	// One object in the past
	otherSession := store.New()
	otherSession.Set("foo", "bar")
	otherSession.SetExpiry(-time.Hour)
	if _, err := store.Encode(ctx, otherSession); err != nil {
		t.Fatal(err)
	}

	// Two sessions are in the database before clearsessions...
	if got := keys(); len(got) != 2 {
		t.Fatalf("sessions before clearsessions = %v, want 2", got)
	}
	if err := app.Execute([]string{"clearsessions"}); err != nil {
		t.Fatalf("clearsessions: %v", err)
	}
	// ... and one is deleted.
	if got := keys(); len(got) != 1 || got[0] != future {
		t.Errorf("sessions after clearsessions = %v, want [%s]", got, future)
	}
}

// noClearStore is a session store without ClearExpired.
type noClearStore struct{ sessions.Store }

// Go: the engine in the message is the Go type of the store.
//
// Ported from Django: tests/sessions_tests/tests.py::ClearSessionsCommandTests.test_clearsessions_unsupported
func TestClearsessionsUnsupportedStore(t *testing.T) {
	app := newSuperuserApp(t)
	err := (&clearsessionsCommand{app: app, store: noClearStore{}}).Run(nil)
	want := "Session engine 'djangogo.noClearStore' doesn't support clearing expired sessions."
	var ce *manage.CommandError
	if !errors.As(err, &ce) || ce.Error() != want {
		t.Errorf("Run = %v, want the command error %q", err, want)
	}
}

// Django sets SESSION_COOKIE_AGE to 0. A zero SessionCookieAge means the
// default of two weeks, so the test uses one nanosecond.
//
// Ported from Django: tests/sessions_tests/tests.py::FileSessionTests.test_clearsessions_command
func TestFileSessionClearsessionsCommand(t *testing.T) {
	dir := t.TempDir()
	app := newWiredApp(t, conf.Settings{
		SessionEngine:    conf.SessionEngineFile,
		SessionFilePath:  dir,
		SessionCookieAge: time.Nanosecond,
	})
	countSessions := func() int {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "sessionid") {
				n++
			}
		}
		return n
	}
	if n := countSessions(); n != 0 {
		t.Fatalf("%d sessions at the start, want 0", n)
	}

	// One session in the future, one in the past, and one without an expiry,
	// which is deleted because its modification time plus SESSION_COOKIE_AGE
	// is in the past when clearsessions runs.
	for _, setExpiry := range []func(*sessions.Session){
		func(s *sessions.Session) { s.SetExpiry(time.Hour) },
		func(s *sessions.Session) { s.SetExpiry(-time.Hour) },
		func(*sessions.Session) {},
	} {
		s := app.sessions.New()
		s.Set("foo", "bar")
		setExpiry(s)
		if _, err := app.sessions.Encode(context.Background(), s); err != nil {
			t.Fatalf("Encode: %v", err)
		}
	}

	// Three sessions are in the filesystem before clearsessions...
	if n := countSessions(); n != 3 {
		t.Fatalf("%d sessions before clearsessions, want 3", n)
	}
	if err := app.Execute([]string{"clearsessions"}); err != nil {
		t.Fatalf("clearsessions: %v", err)
	}
	// ... and two are deleted.
	if n := countSessions(); n != 1 {
		t.Errorf("%d sessions after clearsessions, want 1", n)
	}
}

func TestClearsessionsMetadata(t *testing.T) {
	c := &clearsessionsCommand{}
	want := "Can be run as a cronjob or directly to clean out expired sessions when the backend supports it."
	if c.Name() != "clearsessions" || c.Help() != want {
		t.Errorf("Name() = %q, Help() = %q", c.Name(), c.Help())
	}
}
