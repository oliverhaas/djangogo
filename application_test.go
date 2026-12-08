package djangogo

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// TestModel is a minimal model used to exercise the model registry, migration,
// and migrate wiring end to end.
type TestModel struct {
	ID    int64
	Title string
}

// testApp implements both apps.Config and apps.ModelProvider.
type testApp struct{ name string }

func (a testApp) Name() string  { return a.name }
func (a testApp) Models() []any { return []any{&TestModel{}} }

// blogAuthor and blogArticle exercise a forward foreign key between two models
// declared by the same app, so New must Resolve relations before Freeze.
type blogAuthor struct {
	ID   int64
	Name string
}

type blogArticle struct {
	ID     int64
	Title  string `orm:"max_length=200"`
	Author orm.FK[blogAuthor]
}

// relApp declares Author and Article(FK[Author]); both targets are registered.
type relApp struct{ name string }

func (a relApp) Name() string  { return a.name }
func (a relApp) Models() []any { return []any{&blogAuthor{}, &blogArticle{}} }

// danglingFK has an FK to a model the app never registers, so Resolve must fail.
type danglingFK struct {
	ID     int64
	Author orm.FK[blogAuthor]
}

// danglingApp declares only danglingFK, whose FK target blogAuthor is unregistered.
type danglingApp struct{ name string }

func (a danglingApp) Name() string  { return a.name }
func (a danglingApp) Models() []any { return []any{&danglingFK{}} }

func TestNewWiresRegistries(t *testing.T) {
	app, err := New(conf.Settings{SecretKey: "k"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if app.Settings.Host != "127.0.0.1" {
		t.Errorf("defaults not applied; Host = %q", app.Settings.Host)
	}
	if app.Handler == nil {
		t.Error("Handler should be set")
	}
	// built-in commands are registered
	names := app.Commands.Names()
	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	if !found["runserver"] || !found["version"] {
		t.Errorf("built-in commands missing: %v", names)
	}
	if !found["startproject"] || !found["startapp"] {
		t.Errorf("scaffold commands missing: %v", names)
	}
}

func TestNewRejectsBadSettings(t *testing.T) {
	if _, err := New(conf.Settings{}); err == nil {
		t.Error("New should reject settings without a SecretKey")
	}
}

func TestExecuteRunsCommand(t *testing.T) {
	app, err := New(conf.Settings{SecretKey: "k"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var buf bytes.Buffer
	app.Out = &buf
	if err := app.Execute([]string{"version"}); err != nil {
		t.Errorf("Execute(version): %v", err)
	}
	if buf.String() == "" {
		t.Error("version printed nothing to Out")
	}
}

func hasCommand(app *Application, name string) bool {
	for _, n := range app.Commands.Names() {
		if n == name {
			return true
		}
	}
	return false
}

func TestNewWiresModelsAndDB(t *testing.T) {
	app, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:apptest?mode=memory&cache=shared"},
	}, testApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if app.Models == nil {
		t.Fatal("Models registry should be set")
	}
	if _, ok := app.Models.Get("TestModel"); !ok {
		t.Error("Models registry should contain TestModel")
	}
	if app.DB == nil {
		t.Error("DB should be set when a DSN is configured")
	}
	if !hasCommand(app, "makemigrations") || !hasCommand(app, "migrate") {
		t.Errorf("migration commands missing: %v", app.Commands.Names())
	}
}

// wiredPost is the model the wired test app registers with the admin.
type wiredPost struct {
	ID    int64
	Title string `orm:"max_length=100"`
}

func (p wiredPost) String() string { return p.Title }

// wiredApp implements Config, ModelProvider, URLProvider, and the admin
// RegisterAdmin hook, so New must mount its URLs and its admin.
type wiredApp struct{}

func (wiredApp) Name() string  { return "wired" }
func (wiredApp) Models() []any { return []any{&wiredPost{}} }

func (wiredApp) URLs() []urls.Route {
	home := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("home-ok")) }
	return []urls.Route{urls.PathFunc("GET /{$}", home, "home")}
}

func (wiredApp) RegisterAdmin(site *admin.AdminSite) {
	admin.Register[wiredPost](site, admin.ModelAdmin{})
}

func TestNewBuildsWiredHandler(t *testing.T) {
	// httptest requests carry the host example.com, which the AllowedHosts
	// middleware rejects unless it is allowed.
	app, err := New(conf.Settings{
		SecretKey:    "k",
		AllowedHosts: []string{"example.com"},
		Database:     conf.Database{Driver: "sqlite", DSN: "file:wiredhandler?mode=memory&cache=shared"},
	}, wiredApp{}, auth.App{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// The URLProvider's home route is mounted at the site root.
	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != "home-ok" {
		t.Errorf("GET / body = %q, want %q", got, "home-ok")
	}

	// The admin is mounted; an anonymous request is redirected to its login page
	// by the staff gate, proving the sessions -> csrf -> auth chain is wired.
	rec2 := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/admin/", nil))
	if rec2.Code != http.StatusFound {
		t.Fatalf("GET /admin/ status = %d, want 302", rec2.Code)
	}
	if loc := rec2.Header().Get("Location"); !strings.Contains(loc, "/admin/login/") {
		t.Errorf("GET /admin/ Location = %q, want it to point at the admin login", loc)
	}
}

// checkedApp is wiredApp with a ModelAdmin whose own check reports an error.
type checkedApp struct{ wiredApp }

func (checkedApp) RegisterAdmin(site *admin.AdminSite) {
	admin.Register[wiredPost](site, admin.ModelAdmin{
		Check: func(*admin.AdminSite) []checks.Message { return []checks.Message{checks.Error("error!")} },
	})
}

// Ported from Django: tests/admin_checks/tests.py::SystemChecksTestCase.test_checks_are_performed
// Go: the run is limited to the admin tag, as the other checks of a Go
// project report on its settings and models, not on the admin.
func TestAdminChecksArePerformed(t *testing.T) {
	app := newWiredApp(t, conf.Settings{Database: memoryDB(t)}, checkedApp{}, auth.App{})
	got := app.Checks.Run(&checks.Context{Settings: app.Settings, Models: app.Models}, checks.RunOptions{Tags: []string{checks.TagAdmin}})
	if len(got) != 1 || got[0].Msg != "error!" {
		t.Errorf("admin checks = %+v, want only the error of the ModelAdmin", got)
	}
}

// No Django test exists: Django finds the admin's static files through the
// app directories finder, as django.contrib.admin is an installed app.
func TestAdminStaticFiles(t *testing.T) {
	app, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:adminstatic?mode=memory&cache=shared"},
	}, wiredApp{}, auth.App{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	m, ok := app.Static.Find("admin/css/base.css")
	if !ok || m.Source.Name != "admin" {
		t.Errorf("Find(admin/css/base.css) = %+v, %v, want a file of the admin source", m, ok)
	}

	// Without an app that registers with the admin there are no admin files.
	app, err = New(conf.Settings{SecretKey: "k"}, testApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if m, ok := app.Static.Find("admin/css/base.css"); ok {
		t.Errorf("Find(admin/css/base.css) = %+v, want no file without the admin", m)
	}
}

// No Django test exists: a project overrides an admin template with a file of
// the same name in a folder of TEMPLATES["DIRS"], which Django searches
// before the template folders of the installed apps.
func TestAdminTemplateOverrideFromProjectDirs(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "admin"), 0o750); err != nil {
		t.Fatal(err)
	}
	baseSite := `{% extends "admin/base.html" %}{% block branding %}<div id="site-name">Project branding</div>{% endblock %}`
	if err := os.WriteFile(filepath.Join(dir, "admin", "base_site.html"), []byte(baseSite), 0o600); err != nil {
		t.Fatal(err)
	}
	app := newWiredApp(t, conf.Settings{
		Database:  memoryDB(t),
		Templates: conf.Templates{Dirs: []string{dir}, AppDirs: true},
	}, wiredApp{}, auth.App{})
	rec := request(app, http.MethodGet, "/admin/login/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/login/ status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<div id="site-name">Project branding</div>`) {
		t.Errorf("the login page does not use the project's admin/base_site.html:\n%s", body)
	}
	// The rest of the page still comes from the admin's templates.
	if !strings.Contains(body, `id="login-form"`) {
		t.Errorf("the login page lost the admin's login form:\n%s", body)
	}
}

// No Django test exists: Settings.ExtraTemplates adds named engines after
// the default one, each over its own directories and without the app
// templates unless AppDirs is set, as Django builds an engine per entry of
// TEMPLATES. Two engines of one name are improperly configured.
func TestExtraTemplateEngines(t *testing.T) {
	project, emails := t.TempDir(), t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(project, "page.html"):   "project page",
		filepath.Join(project, "only.html"):   "only in the project",
		filepath.Join(emails, "page.html"):    "email page",
		filepath.Join(emails, "welcome.html"): "welcome {{ name }}",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app := newWiredApp(t, conf.Settings{
		Database:       memoryDB(t),
		Templates:      conf.Templates{Dirs: []string{project}},
		ExtraTemplates: []conf.Templates{{Name: "emails", Dirs: []string{emails}}},
	}, wiredApp{})
	djangotest.AssertEqual(t, app.TemplateEngines.Names(), []string{"django", "emails"})
	if def, err := app.TemplateEngines.Default(); err != nil || def != app.Templates {
		t.Errorf("Default = %p, %v, want Application.Templates %p", def, err, app.Templates)
	}
	email, err := app.TemplateEngines.Get("emails")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := email.Render("page.html", nil); err != nil || got != "email page" {
		t.Errorf("emails page.html = %q, %v", got, err)
	}
	if _, err := email.Render("only.html", nil); !errors.Is(err, templates.ErrTemplateDoesNotExist) {
		t.Errorf("emails only.html: err = %v, want TemplateDoesNotExist", err)
	}
	if e, name, err := app.TemplateEngines.FindTemplate("welcome.html"); err != nil || e != email || name != "welcome.html" {
		t.Errorf("FindTemplate(welcome.html) = %p, %q, %v, want the emails engine", e, name, err)
	}

	_, err = newWiredAppErr(t, conf.Settings{
		Database:       memoryDB(t),
		ExtraTemplates: []conf.Templates{{Name: "django"}},
	}, wiredApp{})
	var improper *conf.ImproperlyConfigured
	if !errors.As(err, &improper) || !strings.Contains(err.Error(), "Template engine aliases aren't unique, duplicates: django.") {
		t.Errorf("New with two engines named django: err = %v, want ImproperlyConfigured", err)
	}
}

func TestNewWithoutURLProviderUsesLivenessHandler(t *testing.T) {
	// testApp provides models but neither URLs nor an admin registration, so the
	// handler falls back to the liveness stub.
	app, err := New(conf.Settings{SecretKey: "k", AllowedHosts: []string{"example.com"}}, testApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "is running") {
		t.Errorf("GET / body = %q, want the liveness line", rec.Body.String())
	}
}

func TestNewWithoutDSNLeavesDBNil(t *testing.T) {
	app, err := New(conf.Settings{SecretKey: "k"}, testApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if app.DB != nil {
		t.Error("DB should be nil when no DSN is configured")
	}
	if !hasCommand(app, "makemigrations") || !hasCommand(app, "migrate") {
		t.Errorf("migration commands missing: %v", app.Commands.Names())
	}
}

func TestNewRejectsUnknownDriver(t *testing.T) {
	_, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "oracle", DSN: "whatever"},
	})
	if err == nil {
		t.Error("New should reject an unknown database driver with a DSN")
	}
}

func TestMakemigrationsAndMigrate(t *testing.T) {
	app, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:m3exit?mode=memory&cache=shared"},
	}, testApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Point migration output at a temp dir and capture command output.
	app.MigrationsDir = t.TempDir()
	var buf bytes.Buffer
	app.Out = &buf

	before := len(app.Migrations.All())

	// makemigrations creates the 0001_initial migration.
	if err := app.Execute([]string{"makemigrations"}); err != nil {
		t.Fatalf("makemigrations: %v", err)
	}
	migs := app.Migrations.All()
	if len(migs) != before+1 {
		t.Fatalf("registry grew by %d, want 1", len(migs)-before)
	}
	created := migs[len(migs)-1]
	if created.Name != "0001_initial" {
		t.Errorf("migration name = %q, want 0001_initial", created.Name)
	}
	wantPath := filepath.Join(app.MigrationsDir, "blog", "0001_initial.go")
	if _, statErr := os.Stat(wantPath); statErr != nil {
		t.Errorf("migration file not written at %q: %v", wantPath, statErr)
	}

	// migrate applies it; the table should now exist.
	if err := app.Execute([]string{"migrate"}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	rows, err := orm.Query[TestModel](app.DB).All(context.Background())
	if err != nil {
		t.Fatalf("query after migrate: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("expected empty table, got %d rows", len(rows))
	}

	// Re-running makemigrations detects no changes and does not grow the registry.
	buf.Reset()
	if err := app.Execute([]string{"makemigrations"}); err != nil {
		t.Fatalf("makemigrations (rerun): %v", err)
	}
	if got := len(app.Migrations.All()); got != len(migs) {
		t.Errorf("registry grew on rerun: %d -> %d", len(migs), got)
	}
	if out := buf.String(); out != "No changes detected\n" {
		t.Errorf("rerun output = %q, want %q", out, "No changes detected\n")
	}
}

// TestNewResolvesRelations verifies that New resolves model relations before
// freezing, so an FK field's Rel.Target is set and the relational model's
// CREATE TABLE emits a FOREIGN KEY constraint.
func TestNewResolvesRelations(t *testing.T) {
	app, err := New(conf.Settings{
		SecretKey: "k",
		Database:  conf.Database{Driver: "sqlite", DSN: "file:relapp?mode=memory&cache=shared"},
	}, relApp{name: "blog"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	article, ok := app.Models.Get("blogArticle")
	if !ok {
		t.Fatal("Models registry should contain blogArticle")
	}
	author, ok := app.Models.Get("blogAuthor")
	if !ok {
		t.Fatal("Models registry should contain blogAuthor")
	}

	fk, ok := article.FieldByName("Author")
	if !ok {
		t.Fatal("blogArticle should have an Author field")
	}
	if fk.Rel == nil {
		t.Fatal("Author field should carry a relation")
	}
	if fk.Rel.Target != author {
		t.Fatalf("Author Rel.Target = %v, want blogAuthor model (relations not resolved)", fk.Rel.Target)
	}

	// The resolved relation must surface as a FOREIGN KEY in the table DDL.
	if err := app.DB.CreateTable(context.Background(), author); err != nil {
		t.Fatalf("CreateTable(blogAuthor): %v", err)
	}
	if err := app.DB.CreateTable(context.Background(), article); err != nil {
		t.Fatalf("CreateTable(blogArticle): %v", err)
	}
	// Models registered through an app get Django's "<app>_<model>" table name.
	if got, want := article.Table(), "blog_blogarticle"; got != want {
		t.Fatalf("article table = %q, want %q", got, want)
	}
	rows, err := app.DB.SQL().QueryContext(context.Background(), `PRAGMA foreign_key_list("blog_blogarticle")`)
	if err != nil {
		t.Fatalf("PRAGMA foreign_key_list: %v", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		t.Fatal("blog_blogarticle table has no foreign key after CreateTable")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("foreign_key_list rows err: %v", err)
	}
}

// TestNewRejectsUnresolvableRelation verifies that New returns an error when a
// model's FK targets a model that is never registered.
func TestNewRejectsUnresolvableRelation(t *testing.T) {
	_, err := New(conf.Settings{SecretKey: "k"}, danglingApp{name: "blog"})
	if err == nil {
		t.Fatal("New should reject an app whose FK target is unregistered")
	}
}
