package djangogo

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/tasks"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// routeApp mounts its routes at the site root.
type routeApp struct{ routes []urls.Route }

func (routeApp) Name() string         { return "routes" }
func (a routeApp) URLs() []urls.Route { return a.routes }

// newWiredApp builds an application for the settings, with the secret key and
// the allowed host of the tests filled in, and puts the auth and files
// configurations back after the test.
func newWiredApp(t *testing.T, s conf.Settings, configs ...apps.Config) *Application {
	t.Helper()
	app, err := newWiredAppErr(t, s, configs...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })
	return app
}

// newWiredAppErr is newWiredApp for a test that expects New to fail.
func newWiredAppErr(t *testing.T, s conf.Settings, configs ...apps.Config) (*Application, error) {
	t.Helper()
	prev := auth.CurrentConfig()
	t.Cleanup(func() { auth.Configure(prev) })
	t.Cleanup(files.Configure(files.CurrentConfig()))
	t.Cleanup(sites.Configure(sites.CurrentConfig()))
	t.Cleanup(views.Configure(views.CurrentConfig()))
	t.Cleanup(urls.ClearScriptPrefix)
	if s.SecretKey == "" {
		s.SecretKey = "k"
	}
	if s.AllowedHosts == nil {
		s.AllowedHosts = []string{"example.com"}
	}
	return New(s, configs...)
}

// memoryDB returns an in-memory SQLite database of its own for the test.
func memoryDB(t *testing.T) conf.Database {
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	return conf.Database{Driver: "sqlite", DSN: "file:" + name + "?mode=memory&cache=shared"}
}

// request sends a request to the handler of the application.
func request(app *Application, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

// cookie returns the cookie of that name the response sets, or nil.
func cookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// TestSessionEngineSelectsTheStore keeps sessions in the database when the
// engine is "db", a database is configured and the sessions app is installed,
// in files when the engine is "file", and in signed cookies otherwise.
func TestSessionEngineSelectsTheStore(t *testing.T) {
	cases := []struct {
		name     string
		engine   string
		database bool
		configs  []apps.Config
		want     string
	}{
		{"db engine with the sessions app", "", true, []apps.Config{sessions.App{}}, "*sessions.DBStore"},
		{"db engine without the sessions app", "", true, nil, "*sessions.SignedCookieStore"},
		{"db engine without a database", "", false, []apps.Config{sessions.App{}}, "*sessions.SignedCookieStore"},
		{"file", conf.SessionEngineFile, true, []apps.Config{sessions.App{}}, "*sessions.FileStore"},
		{"signed cookies", conf.SessionEngineSignedCookies, true, []apps.Config{sessions.App{}}, "*sessions.SignedCookieStore"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := conf.Settings{SessionEngine: tc.engine}
			if tc.database {
				s.Database = memoryDB(t)
			}
			app := newWiredApp(t, s, tc.configs...)
			djangotest.AssertEqual(t, fmt.Sprintf("%T", app.sessions), tc.want)
		})
	}
}

// TestSignedCookieSessionsFollowTheSettings reads a session cookie signed with
// a key of SECRET_KEY_FALLBACKS and accepts a session cookie for
// SESSION_COOKIE_AGE. No Django test exists: Django's signing reads both
// settings itself.
func TestSignedCookieSessionsFollowTheSettings(t *testing.T) {
	old := sessions.NewSignedCookieStore([]byte("old key"))
	s := old.New()
	s.Set("k", "v")
	value, err := old.Encode(context.Background(), s)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	show := func(w http.ResponseWriter, r *http.Request) {
		sess, _ := sessions.FromContext(r.Context())
		v, _ := sess.Get("k")
		_, _ = fmt.Fprint(w, v)
	}
	app := newWiredApp(t, conf.Settings{
		SecretKey:          "new key",
		SecretKeyFallbacks: []string{"old key"},
		SessionEngine:      conf.SessionEngineSignedCookies,
		SessionCookieAge:   time.Hour,
	}, routeApp{[]urls.Route{urls.PathFunc("GET /{$}", show, "show")}})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "sessionid", Value: value})
	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, req)
	djangotest.AssertEqual(t, rec.Body.String(), "v")
	djangotest.AssertEqual(t, app.sessions.(*sessions.SignedCookieStore).MaxAge, time.Hour)
}

// TestFileSessionEngineNeedsADirectory stops New when SESSION_FILE_PATH is not
// a directory, with the text of Django's ImproperlyConfigured. No Django test
// exists: Django raises it when the first session is created, see
// FileSessionTests.test_configuration_check for the store.
func TestFileSessionEngineNeedsADirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	_, err := newWiredAppErr(t, conf.Settings{SessionEngine: conf.SessionEngineFile, SessionFilePath: dir})
	want := `The session storage path "` + dir + `" doesn't exist. Please set your ` +
		"SESSION_FILE_PATH setting to an existing directory in which Django can store session data."
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) || ic.Error() != want {
		t.Errorf("New error = %v, want the ImproperlyConfigured %q", err, want)
	}
}

// TestSessionSettingsShapeTheCookie passes the SESSION_COOKIE_* settings on to
// the session cookie.
func TestSessionSettingsShapeTheCookie(t *testing.T) {
	view := func(_ http.ResponseWriter, r *http.Request) {
		sess, _ := sessions.FromContext(r.Context())
		sess.Set("k", "v")
	}
	app := newWiredApp(t, conf.Settings{
		SessionCookieName:     "sid",
		SessionCookieSameSite: "Strict",
		SessionCookieSecure:   true,
		SessionCookiePath:     "/app/",
	}, routeApp{[]urls.Route{urls.PathFunc("GET /{$}", view, "home")}})

	c := cookie(request(app, http.MethodGet, "/"), "sid")
	if c == nil {
		t.Fatal("no sid cookie")
	}
	djangotest.AssertEqual(t, c.SameSite, http.SameSiteStrictMode)
	djangotest.AssertEqual(t, c.Secure, true)
	djangotest.AssertEqual(t, c.HttpOnly, true)
	djangotest.AssertEqual(t, c.Path, "/app/")
}

// TestCSRFSettingsAndExemptViews names the CSRF cookie after CSRF_COOKIE_NAME,
// rejects an unsafe request without a token and lets a view marked with
// csrf.Exempt through, which the middleware finds through the router.
func TestCSRFSettingsAndExemptViews(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }
	token := func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, csrf.GetToken(r)) }
	app := newWiredApp(t, conf.Settings{CSRFCookieName: "ctok"}, routeApp{[]urls.Route{
		urls.PathFunc("POST /form/{$}", ok, "form"),
		urls.Path("POST /hook/{$}", csrf.Exempt(http.HandlerFunc(ok)), "hook"),
		urls.PathFunc("GET /token/{$}", token, "token"),
	}})

	djangotest.AssertEqual(t, request(app, http.MethodPost, "/form/").Code, http.StatusForbidden)
	djangotest.AssertEqual(t, request(app, http.MethodPost, "/hook/").Code, http.StatusOK)
	if cookie(request(app, http.MethodGet, "/token/"), "ctok") == nil {
		t.Error("no ctok cookie")
	}
}

// TestLoginRequiredMiddlewareWithHandlerFor sends an anonymous request for a
// protected route to the login page, and lets it reach a route marked with
// auth.LoginNotRequired and the 404 of a missing route.
func TestLoginRequiredMiddlewareWithHandlerFor(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }
	app := newWiredApp(t, conf.Settings{}, routeApp{[]urls.Route{
		urls.PathFunc("private/", ok, "private"),
		urls.Path("public/", auth.LoginNotRequired(http.HandlerFunc(ok)), "public"),
	}})
	app.Use(auth.LoginRequiredMiddleware(app.HandlerFor))

	rec := request(app, http.MethodGet, "/private/")
	djangotest.AssertEqual(t, rec.Code, http.StatusFound)
	djangotest.AssertEqual(t, rec.Header().Get("Location"), "/accounts/login/?next=/private/")
	djangotest.AssertEqual(t, request(app, http.MethodGet, "/public/").Code, http.StatusOK)
	djangotest.AssertEqual(t, request(app, http.MethodGet, "/missing/").Code, http.StatusNotFound)
}

// TestMessagesMiddlewareIsInstalled lets a view add a message.
func TestMessagesMiddlewareIsInstalled(t *testing.T) {
	view := func(w http.ResponseWriter, r *http.Request) {
		if err := messages.Info(r, "saved"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
	app := newWiredApp(t, conf.Settings{}, routeApp{[]urls.Route{urls.PathFunc("GET /{$}", view, "home")}})
	rec := request(app, http.MethodGet, "/")
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
}

// TestMessageStorageSetting keeps the messages of MESSAGE_STORAGE in a cookie
// with the SESSION_COOKIE_* attributes or in the session, and the next request
// reads them.
func TestMessageStorageSetting(t *testing.T) {
	add := func(w http.ResponseWriter, r *http.Request) {
		if err := messages.Info(r, "saved"); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
	show := func(w http.ResponseWriter, r *http.Request) {
		for _, m := range messages.Get(r) {
			_, _ = io.WriteString(w, m.Message)
		}
	}
	cases := []struct {
		name          string
		storage       string
		messageCookie bool
	}{
		{"fallback by default", "", true},
		{"cookie", conf.MessageStorageCookie, true},
		{"session", conf.MessageStorageSession, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := newWiredApp(t, conf.Settings{
				MessageStorage:        tc.storage,
				SessionEngine:         conf.SessionEngineSignedCookies,
				SessionCookieDomain:   "example.com",
				SessionCookieSameSite: "Strict",
			}, routeApp{[]urls.Route{
				urls.PathFunc("GET /add/{$}", add, "add"),
				urls.PathFunc("GET /show/{$}", show, "show"),
			}})
			rec := request(app, http.MethodGet, "/add/")
			c := cookie(rec, messages.CookieName)
			if (c != nil) != tc.messageCookie {
				t.Fatalf("messages cookie = %v, want one: %v", c, tc.messageCookie)
			}
			if c != nil {
				djangotest.AssertEqual(t, c.Domain, "example.com")
				djangotest.AssertEqual(t, c.SameSite, http.SameSiteStrictMode)
				djangotest.AssertEqual(t, c.HttpOnly, true)
			}
			// The session holds the messages only for the session storage.
			if got := cookie(rec, "sessionid") != nil; got == tc.messageCookie {
				t.Errorf("session cookie set = %v, want %v", got, !tc.messageCookie)
			}

			req := httptest.NewRequest(http.MethodGet, "/show/", nil)
			for _, sc := range rec.Result().Cookies() {
				req.AddCookie(sc)
			}
			next := httptest.NewRecorder()
			app.Handler.ServeHTTP(next, req)
			djangotest.AssertEqual(t, next.Body.String(), "saved")
		})
	}
}

// TestPasswordHashersSetting configures the hashers of PASSWORD_HASHERS, named
// by Django's class or by the algorithm, the first one preferred.
func TestPasswordHashersSetting(t *testing.T) {
	newWiredApp(t, conf.Settings{PasswordHashers: []string{
		"django.contrib.auth.hashers.MD5PasswordHasher",
		"pbkdf2_sha256",
	}})
	h, err := auth.GetHasher("default")
	if err != nil {
		t.Fatalf("GetHasher(default): %v", err)
	}
	djangotest.AssertEqual(t, h.Algorithm(), "md5")
	if _, err := auth.GetHasher("pbkdf2_sha256"); err != nil {
		t.Errorf("GetHasher(pbkdf2_sha256): %v", err)
	}
	if _, err := auth.GetHasher("argon2"); !errors.Is(err, auth.ErrUnknownHasher) {
		t.Errorf("GetHasher(argon2) = %v, want ErrUnknownHasher", err)
	}
}

// TestAuthPasswordValidatorsSetting configures the validators of
// AUTH_PASSWORD_VALIDATORS with their options.
func TestAuthPasswordValidatorsSetting(t *testing.T) {
	newWiredApp(t, conf.Settings{AuthPasswordValidators: []conf.PasswordValidator{
		{Name: "django.contrib.auth.password_validation.MinimumLengthValidator", Options: map[string]any{"min_length": 12}},
		{Name: "UserAttributeSimilarityValidator", Options: map[string]any{
			"user_attributes": []any{"username"}, "max_similarity": 0.5,
		}},
		{Name: "NumericPasswordValidator"},
	}})
	djangotest.AssertEqual(t, auth.ConfiguredPasswordValidators(), []auth.PasswordValidator{
		auth.MinimumLengthValidator{MinLength: 12},
		auth.UserAttributeSimilarityValidator{UserAttributes: []string{"username"}, MaxSimilarity: 0.5},
		auth.NumericPasswordValidator{},
	})
}

// TestCommonPasswordValidatorList reads password_list_path, plain or gzip
// compressed.
func TestCommonPasswordValidatorList(t *testing.T) {
	const list = "Hunter2\n  letmein \n"
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := io.WriteString(zw, list); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"passwords.txt": []byte(list), "passwords.txt.gz": gz.Bytes()} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			newWiredApp(t, conf.Settings{AuthPasswordValidators: []conf.PasswordValidator{
				{Name: "CommonPasswordValidator", Options: map[string]any{"password_list_path": path}},
			}})
			v := auth.ConfiguredPasswordValidators()[0]
			for _, common := range []string{"hunter2", "LetMeIn"} {
				if err := v.Validate(common, nil); err == nil {
					t.Errorf("%s passed the list", common)
				}
			}
			if err := v.Validate("password", nil); err != nil {
				t.Errorf("password, not on the list, failed: %v", err)
			}
		})
	}
}

// TestUnknownAuthSettings refuses to start with a hasher, a validator or a
// validator option it does not know, or an option of the wrong type.
func TestUnknownAuthSettings(t *testing.T) {
	cases := []struct {
		name string
		s    conf.Settings
		want string
	}{
		{
			"hasher",
			conf.Settings{PasswordHashers: []string{"SHA1PasswordHasher"}},
			`The PASSWORD_HASHERS setting names an unknown hasher "SHA1PasswordHasher".`,
		},
		{
			"validator",
			conf.Settings{AuthPasswordValidators: []conf.PasswordValidator{{Name: "LengthValidator"}}},
			`The AUTH_PASSWORD_VALIDATORS setting names an unknown validator "LengthValidator".`,
		},
		{"option", conf.Settings{AuthPasswordValidators: []conf.PasswordValidator{
			{Name: "MinimumLengthValidator", Options: map[string]any{"max_length": 3}},
		}}, `AUTH_PASSWORD_VALIDATORS: MinimumLengthValidator has no option "max_length".`},
		{"option type", conf.Settings{AuthPasswordValidators: []conf.PasswordValidator{
			{Name: "MinimumLengthValidator", Options: map[string]any{"min_length": "12"}},
		}}, `AUTH_PASSWORD_VALIDATORS: the option "min_length" of MinimumLengthValidator must be an integer.`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newWiredAppErr(t, tc.s)
			var ic *conf.ImproperlyConfigured
			if !errors.As(err, &ic) {
				t.Fatalf("New = %v, want ImproperlyConfigured", err)
			}
			djangotest.AssertEqual(t, ic.Msg, tc.want)
		})
	}
}

// TestContextProcessorsSetting runs the context processors of the setting,
// those of a new Django project without it, and refuses an unknown one.
func TestContextProcessorsSetting(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte("{{ request.path }}|{{ STATIC_URL }}"), 0o600); err != nil {
		t.Fatal(err)
	}
	render := func(t *testing.T, names []string) string {
		t.Helper()
		app := newWiredApp(t, conf.Settings{Templates: conf.Templates{Dirs: []string{dir}, ContextProcessors: names}})
		out, err := app.Templates.RenderRequest(httptest.NewRequest(http.MethodGet, "/where/", nil), "page.html", nil)
		if err != nil {
			t.Fatalf("RenderRequest: %v", err)
		}
		return out
	}
	djangotest.AssertEqual(t, render(t, nil), "/where/|")
	djangotest.AssertEqual(t, render(t, []string{"django.template.context_processors.static"}), "|/static/")

	_, err := newWiredAppErr(t, conf.Settings{Templates: conf.Templates{ContextProcessors: []string{"i18n"}}})
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) {
		t.Fatalf("New = %v, want ImproperlyConfigured", err)
	}
	djangotest.AssertEqual(t, ic.Msg, `The TEMPLATES_CONTEXT_PROCESSORS setting names an unknown context processor "i18n".`)
}

// No Django test exists: the context processors media and tz add MEDIA_URL and
// the name of the current time zone, which is TIME_ZONE when the request
// activated none.
func TestMediaAndTZContextProcessors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte("{{ MEDIA_URL }}|{{ TIME_ZONE }}"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newWiredApp(t, conf.Settings{
		MediaURL: "/media/",
		TimeZone: "Europe/Berlin",
		Templates: conf.Templates{Dirs: []string{dir}, ContextProcessors: []string{
			"django.template.context_processors.media", "django.template.context_processors.tz",
		}},
	})
	out, err := app.Templates.RenderRequest(httptest.NewRequest(http.MethodGet, "/", nil), "page.html", nil)
	if err != nil {
		t.Fatalf("RenderRequest: %v", err)
	}
	djangotest.AssertEqual(t, out, "/media/|Europe/Berlin")
}

// TestPostMigrateCreatesPermissions creates the content types and the default
// permissions when PostMigrate goes out for the contenttypes app, once the
// migrations of contenttypes and auth are applied, as Django's post_migrate
// receivers do.
func TestPostMigrateCreatesPermissions(t *testing.T) {
	app := newWiredApp(t, conf.Settings{Database: memoryDB(t)}, contenttypes.App{}, auth.App{})
	ctx := context.Background()
	send := func() error {
		return app.PostMigrate.Send(ctx, commands.MigrateEvent{AppConfig: contenttypes.App{}, DB: app.DB})
	}

	// Before the migrations are applied the tables are missing and the
	// receiver does nothing.
	if err := send(); err != nil {
		t.Fatalf("PostMigrate before the migrations: %v", err)
	}

	for _, m := range app.Models.Models() {
		if err := app.DB.CreateTable(ctx, m); err != nil {
			t.Fatalf("CreateTable(%s): %v", m.Name(), err)
		}
	}
	rec := migrations.NewRecorder(app.DB)
	if err := rec.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"contenttypes", "auth"} {
		if err := rec.RecordApplied(ctx, migrations.Key{App: label, Name: "0001_initial"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := send(); err != nil {
		t.Fatalf("PostMigrate: %v", err)
	}
	n, err := orm.Query[auth.Permission](app.DB).Filter("codename", "add_user").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, n, int64(1))
}

// Sending PostMigrate creates the default site (#23641), once the migrations
// of the sites app are applied, with the SiteID of the settings.
//
// Ported from Django: tests/sites_tests/tests.py::CreateDefaultSiteTests.test_signal
func TestPostMigrateCreatesDefaultSite(t *testing.T) {
	app := newWiredApp(t, conf.Settings{Database: memoryDB(t), SiteID: 7}, sites.App{})
	ctx := context.Background()
	send := func() error {
		return app.PostMigrate.Send(ctx, commands.MigrateEvent{AppConfig: sites.App{}, DB: app.DB})
	}

	// Before the migrations are applied the table is missing and the
	// receiver does nothing.
	if err := send(); err != nil {
		t.Fatalf("PostMigrate before the migrations: %v", err)
	}

	for _, m := range app.Models.Models() {
		if err := app.DB.CreateTable(ctx, m); err != nil {
			t.Fatalf("CreateTable(%s): %v", m.Name(), err)
		}
	}
	rec := migrations.NewRecorder(app.DB)
	if err := rec.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if err := rec.RecordApplied(ctx, migrations.Key{App: "sites", Name: "0001_initial"}); err != nil {
		t.Fatal(err)
	}
	if err := send(); err != nil {
		t.Fatalf("PostMigrate: %v", err)
	}
	site, err := orm.Query[sites.Site](app.DB).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, site, sites.Site{ID: 7, Domain: "example.com", Name: "example.com"})
}

// TestSitesMiddlewareIsInstalled lets a view find the Site of the SiteID
// setting with GetCurrentSite once the sites app is installed, and the
// RequestSite of the host without it.
func TestSitesMiddlewareIsInstalled(t *testing.T) {
	view := func(w http.ResponseWriter, r *http.Request) {
		site, err := sites.GetCurrentSite(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintf(w, "%T %s", site, site.SiteName())
	}
	routes := routeApp{[]urls.Route{urls.PathFunc("GET /{$}", view, "home")}}

	app := newWiredApp(t, conf.Settings{Database: memoryDB(t), SiteID: 1}, sites.App{}, routes)
	ctx := context.Background()
	if err := app.DB.CreateTable(ctx, app.Models.Models()[0]); err != nil {
		t.Fatal(err)
	}
	site := &sites.Site{ID: 1, Domain: "example.com", Name: "Example"}
	if err := orm.Query[sites.Site](app.DB).Create(ctx, site); err != nil {
		t.Fatal(err)
	}
	rec := request(app, http.MethodGet, "/")
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, rec.Body.String(), "*sites.Site Example")
	djangotest.AssertEqual(t, sites.CurrentConfig(), sites.Config{SiteID: 1})

	app = newWiredApp(t, conf.Settings{}, routes)
	rec = request(app, http.MethodGet, "/")
	djangotest.AssertEqual(t, rec.Code, http.StatusOK)
	djangotest.AssertEqual(t, rec.Body.String(), "sites.RequestSite example.com")
}

// TestNotFoundRendersThe404Template answers an unknown path with the
// 404.html of the project when Debug is off.
func TestNotFoundRendersThe404Template(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "404.html"), []byte("Missing {{ request_path }}"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "home") }
	app := newWiredApp(t, conf.Settings{Templates: conf.Templates{Dirs: []string{dir}, AppDirs: true}},
		routeApp{[]urls.Route{urls.PathFunc("GET /{$}", home, "home")}})
	rec := request(app, http.MethodGet, "/nope/")
	djangotest.AssertEqual(t, rec.Code, http.StatusNotFound)
	djangotest.AssertEqual(t, rec.Body.String(), "Missing /nope/")
}

// TestAuthCommandsAreRegistered registers changepassword and clearsessions.
// clearsessions on signed cookies does nothing, as Django's clear_expired of
// that engine does.
func TestAuthCommandsAreRegistered(t *testing.T) {
	app := newWiredApp(t, conf.Settings{})
	for _, name := range []string{"createsuperuser", "changepassword", "clearsessions"} {
		if !hasCommand(app, name) {
			t.Errorf("command %s is not registered", name)
		}
	}
	if err := app.Execute([]string{"clearsessions"}); err != nil {
		t.Errorf("clearsessions: %v", err)
	}
}

// No Django test exists: New applies the file settings to the files package
// and keeps the storages that the project sets in code.
func TestFileSettings(t *testing.T) {
	t.Cleanup(files.Configure(files.CurrentConfig()))
	custom := &files.FileSystemStorage{}
	cfg := files.DefaultConfig()
	cfg.Storages = map[string]files.Storage{files.DefaultStorageAlias: custom}
	files.Configure(cfg)

	s := conf.Defaults()
	s.MediaRoot = t.TempDir()
	s.MediaURL = "/media/"
	s.FileUploadPermissions = 0o600
	s.FileUploadDirectoryPermissions = 0o700
	s.UseTZ = false
	s.TimeZone = "Europe/Berlin"
	newWiredApp(t, s)

	got := files.CurrentConfig()
	djangotest.AssertEqual(t, got.MediaRoot, s.MediaRoot)
	djangotest.AssertEqual(t, got.MediaURL, "/media/")
	djangotest.AssertEqual(t, got.FileUploadPermissions, fs.FileMode(0o600))
	djangotest.AssertEqual(t, got.FileUploadDirectoryPermissions, fs.FileMode(0o700))
	djangotest.AssertEqual(t, got.UseTZ, false)
	djangotest.AssertEqual(t, got.Location.String(), "Europe/Berlin")
	storage, err := files.Default()
	if err != nil {
		t.Fatal(err)
	}
	if storage != custom {
		t.Errorf("default storage = %v, want the one set in code", storage)
	}
	url, err := storage.URL("a b.txt")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, url, "/media/a%20b.txt")
}

// No Django test exists: Settings.Tasks configures the backends of the tasks
// package, and a backend the tasks package does not know stops New.
func TestTasksSetting(t *testing.T) {
	t.Cleanup(tasks.Configure(nil))

	s := conf.Defaults()
	s.Tasks = map[string]conf.TaskBackend{
		"default": {Backend: "django.tasks.backends.dummy.DummyBackend", Queues: []string{}},
	}
	newWiredApp(t, s)
	b, err := tasks.Default()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*tasks.DummyBackend); !ok {
		t.Fatalf("default backend is a %T, want *tasks.DummyBackend", b)
	}

	s.Tasks = map[string]conf.TaskBackend{"default": {Backend: "does.not.exist"}}
	_, err = newWiredAppErr(t, s)
	var ic *conf.ImproperlyConfigured
	if !errors.As(err, &ic) {
		t.Fatalf("New = %v, want ImproperlyConfigured", err)
	}
	djangotest.AssertEqual(t, ic.Msg,
		`TASKS["default"] names "does.not.exist", which is not a known task backend; the backends are dummy, immediate.`)
}
