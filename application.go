package djangogo

import (
	"cmp"
	"context"
	"database/sql"
	sqldriver "database/sql/driver"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/messages"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/csp"
	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// Application is the wired-up framework instance: settings, the app registry,
// the command dispatcher, the root HTTP handler, and the database/migration plumbing.
type Application struct {
	Settings *conf.Settings
	Apps     *apps.Registry
	Commands *manage.Registry
	Handler  http.Handler
	Out      io.Writer
	In       io.Reader // command input (default os.Stdin); used by interactive prompts
	// Err receives the diagnostics: system check warnings, command errors,
	// the request log of runserver and the panic log of the Recover
	// middleware (default os.Stderr). Execute and Run pass Out and Err on to
	// Commands, so they may be replaced after New.
	Err io.Writer
	// ServerLog, when set, receives the request log of runserver and its
	// notice about HTTPS requests as records, as Django's development server
	// logs to the "django.server" logger: a 5xx response is an error, a 4xx
	// response a warning, any other response info. Nil writes the lines to
	// Err.
	ServerLog *slog.Logger
	// Templates is the project's default template engine: the directories
	// of Settings.Templates.Dirs first, then, with Settings.Templates.AppDirs,
	// the template trees of the apps in INSTALLED_APPS order.
	Templates *templates.Engine
	// TemplateEngines holds every template engine of the project by name,
	// Django's django.template.engines: Templates first, then one engine per
	// entry of Settings.ExtraTemplates, built the same way.
	TemplateEngines *templates.Engines
	// CSRFFailureView answers a request that the CSRF middleware rejected,
	// with the reason of the rejection (Django's CSRF_FAILURE_VIEW). nil
	// means views.CSRFFailurePage, which renders the 403_csrf.html of the
	// project or Django's built-in page without one. Set it before serving.
	CSRFFailureView func(w http.ResponseWriter, r *http.Request, reason string)
	// ExceptionReporter renders the technical 500 report: the page with
	// Debug and the mail to the admins (Django's DEFAULT_EXCEPTION_REPORTER).
	// The zero value renders the built-in report. Set it before serving.
	ExceptionReporter middleware.ExceptionReporter
	// ExceptionReporterFilter hides the sensitive values of the technical
	// 500 report (Django's DEFAULT_EXCEPTION_REPORTER_FILTER). The zero
	// value is Django's SafeExceptionReporterFilter. Set it before serving.
	ExceptionReporterFilter middleware.ExceptionReporterFilter
	// Checks holds the system checks of the project: the built-in ones of
	// checks.Default and those the apps contribute.
	Checks *checks.Registry
	// Static finds the static files of Settings.StaticFilesDirs and of the
	// apps, in this order (Django's FileSystemFinder, then
	// AppDirectoriesFinder).
	Static *staticfiles.Finder
	// StaticManifest maps the static files to their hashed copies in
	// Settings.StaticRoot when Settings.StaticFilesStorage is
	// conf.StaticFilesStorageManifest (Django's ManifestStaticFilesStorage),
	// and is nil otherwise or without a StaticRoot. New loads it from the
	// manifest file and, unless Settings.Debug is on, makes {% static %}
	// resolve its names; collectstatic updates it in place.
	StaticManifest *staticfiles.Manifest
	// StaticStorage is the storage that collectstatic copies the static
	// files into in place of Settings.StaticRoot, as Django's
	// STORAGES["staticfiles"] can name a remote backend such as S3. Such a
	// run neither links nor post-processes. {% static %} builds its URLs
	// from Settings.StaticURL, which has to point at the files of the
	// storage. Nil means Settings.StaticRoot.
	StaticStorage files.Storage
	// stack is the default middleware stack, outermost first, project the
	// middleware added with Use, and root the handler they wrap.
	stack, project []func(http.Handler) http.Handler
	root           http.Handler

	// DB is the default database, nil when none is configured. With
	// Settings.DatabaseRouters it is a handle made by orm.DB.Routing, whose
	// querysets ask the routers for their database; Database returns the
	// handles that do not.
	DB *orm.DB

	Models        *orm.Registry        // frozen registry built from app models
	Migrations    *migrations.Registry // known migrations, seeded from the default registry
	MigrationsDir string               // base dir for generated migration files (default "migrations")
	// Autodetector replaces the autodetector of makemigrations and of the
	// check of migrate for model changes that no migration reflects
	// (Django's Command.autodetector). It gets the state of the migrations,
	// the state of the models and the questioner of makemigrations, which
	// is nil for migrate. nil means migrations.NewAutodetector.
	Autodetector func(from, to *migrations.ProjectState, q migrations.Questioner) migrations.ChangeDetector

	// PreMigrate goes out before the migrate command applies its plan, once
	// for every installed app with models (Django's pre_migrate signal).
	// The receiver of contenttypes connects in New: it puts a
	// contenttypes.RenameContentType after every RenameModel of the plan.
	PreMigrate dispatch.Signal[MigrateEvent]
	// PostMigrate goes out after the migrate command brought the database to
	// its target and after flush emptied the tables, once for every
	// installed app with models (Django's post_migrate signal). The
	// receivers of contenttypes, auth and sites connect in New, so they run
	// before the receivers of the project.
	PostMigrate dispatch.Signal[MigrateEvent]
	// RequestStarted goes out before Handler serves a request, with the
	// request (Django's request_started signal). The error of a receiver
	// answers the request with a 500; the request is not served.
	RequestStarted dispatch.Signal[*http.Request]
	// RequestFinished goes out after Handler wrote the response to a
	// request, also after a panic, with the request (Django's
	// request_finished signal). The error of a receiver is logged.
	RequestFinished dispatch.Signal[*http.Request]
	// ConnectionCreated goes out after the pool of a database opened a new
	// connection, with the alias and the connection (Django's
	// connection_created signal), so that a receiver can set up its
	// session. A pool opens its connections when queries need them, so a
	// receiver connected after New sees every connection. The error of a
	// receiver closes the connection and fails the query that needed it.
	ConnectionCreated dispatch.Signal[ConnectionEvent]
	// AutoreloadStarted goes out in the process of runserver that watches
	// the files, with its reloader, before the server starts (Django's
	// autoreload_started signal). A receiver can watch more files with
	// Reloader.WatchDir. The error of a receiver ends runserver.
	AutoreloadStarted dispatch.Signal[Reloader]

	// cmdCtx is the context of the command that ExecuteContext runs.
	cmdCtx context.Context

	// databases holds the open databases of the aliases of
	// Settings.Databases other than "default".
	databases map[string]*orm.DB

	// sessions is the store of the session middleware, which clearsessions
	// cleans.
	sessions sessions.Store
}

// migrationsDisabled reports whether Settings.MigrationModules disables the
// migrations of app label, Django's MIGRATION_MODULES entry None.
func (a *Application) migrationsDisabled(label string) bool {
	dir, ok := a.Settings.MigrationModules[label]
	return ok && dir == ""
}

// migrationsDir returns the directory of the migration files of app label:
// its entry in Settings.MigrationModules, or MigrationsDir joined with the
// label. It fails for an app whose migrations that setting disables, with
// the error of Django's MigrationWriter.basedir.
func (a *Application) migrationsDir(label string) (string, error) {
	if a.migrationsDisabled(label) {
		return "", fmt.Errorf("Django can't create migrations for app '%s' because migrations have been "+ //nolint:revive,staticcheck // Django's message
			"disabled via the MIGRATION_MODULES setting.", label)
	}
	if dir, ok := a.Settings.MigrationModules[label]; ok {
		return dir, nil
	}
	return filepath.Join(a.MigrationsDir, label), nil
}

// Database returns the database of alias, a key of Settings.Databases, like
// Django's connections[alias]. Its querysets run on that database without
// asking the routers, as Django's using(alias) does. It returns nil for an
// unknown alias and for an alias whose database has no DSN.
func (a *Application) Database(alias string) *orm.DB {
	if alias == conf.DefaultDatabaseAlias {
		return a.DB.Using(alias)
	}
	return a.databases[alias]
}

// commandDB returns the database of the --database option of a command. It
// returns the usage error of an unknown alias, and an error for an alias
// whose database has no DSN.
func (a *Application) commandDB(alias string) (*orm.DB, error) {
	if err := checkDatabaseAliases(a.Settings, []string{alias}); err != nil {
		return nil, err
	}
	db := a.Database(alias)
	switch {
	case db != nil:
		return db, nil
	case alias == conf.DefaultDatabaseAlias:
		return nil, errNoDatabase
	default:
		return nil, fmt.Errorf("djangogo: no database configured for the alias %q (set its DSN in Settings.Databases)", alias)
	}
}

// New configures the settings, registers the apps, builds the model registry,
// opens the database, starts the apps (wire and ready passes), assembles the
// root handler and registers the commands. It returns an error for invalid
// settings, an app that cannot be registered or started, a database that
// cannot be opened, and invalid middleware settings. Call Close when done.
func New(settings conf.Settings, appConfigs ...apps.Config) (*Application, error) {
	s := conf.Configure(settings)
	if err := s.Check(); err != nil {
		return nil, err
	}
	// Reverse puts the script prefix in front of every URL, in requests and in
	// commands, as django.setup() sets it.
	urls.SetScriptPrefix(cmp.Or(s.ForceScriptName, "/"))
	s.StaticURL = addScriptPrefix(s.StaticURL)
	s.MediaURL = addScriptPrefix(s.MediaURL)

	appReg := apps.NewRegistry()
	for _, c := range appConfigs {
		if err := appReg.Register(c); err != nil {
			return nil, err
		}
	}
	if err := appReg.Resolve(); err != nil {
		return nil, err
	}

	app := &Application{
		Settings:      s,
		Apps:          appReg,
		Commands:      manage.NewRegistry(),
		Out:           os.Stdout,
		Err:           os.Stderr,
		In:            os.Stdin,
		MigrationsDir: "migrations",
	}
	app.Commands.Out = app.Out

	// Build the model registry from every app that declares ORM models, under
	// the app label and in start order, so the models of a dependency come
	// before the models that relate to them.
	modelReg := orm.NewRegistry()
	modelReg.SetDefaultTablespaces(s.DefaultTablespace, s.DefaultIndexTablespace)
	if err := modelReg.Swap("AUTH_USER_MODEL", s.AuthUserModel); err != nil {
		return nil, err
	}
	for _, am := range appReg.Models() {
		for _, m := range am.Models {
			if _, err := modelReg.RegisterApp(am.App, m); err != nil {
				return nil, fmt.Errorf("djangogo: app %q: %w", am.App, err)
			}
		}
	}
	if err := modelReg.Resolve(); err != nil {
		return nil, fmt.Errorf("djangogo: resolve model relations: %w", err)
	}
	modelReg.OverrideAbsoluteURLs(s.AbsoluteURLOverrides)
	modelReg.Freeze()
	app.Models = modelReg

	// Seed the migration registry from the process-global default so migrations
	// registered by generated files' init() are present. The migrations of an
	// app that Settings.MigrationModules disables stay out, as Django's
	// MigrationLoader.load_disk skips its module.
	app.Migrations = migrations.NewRegistry()
	for _, m := range migrations.DefaultRegistry.All() {
		if !app.migrationsDisabled(m.App) {
			app.Migrations.Add(m)
		}
	}

	router, err := orm.NewConnectionRouter(s.DatabaseRouters...)
	if err != nil {
		return nil, fmt.Errorf("djangogo: Settings.DatabaseRouters: %w", err)
	}
	db, err := openDatabase(conf.DefaultDatabaseAlias, s.DefaultDatabase(), modelReg, router, s, &app.ConnectionCreated)
	if err != nil {
		return nil, err
	}
	app.DB = db
	if err := app.openDatabases(modelReg, router); err != nil {
		_ = app.Close()
		return nil, err
	}
	if db != nil && len(s.DatabaseRouters) > 0 {
		app.DB = db.Routing(slices.Collect(maps.Values(app.databases))...)
	}

	if err := app.configureAuth(); err != nil {
		_ = app.Close()
		return nil, err
	}
	if err := app.configureMail(); err != nil {
		_ = app.Close()
		return nil, err
	}
	if err := app.configureTasks(); err != nil {
		_ = app.Close()
		return nil, err
	}
	app.configureFiles()
	sites.Configure(sites.Config{SiteID: app.Settings.SiteID})
	views.Configure(views.Config{Debug: app.Settings.Debug, IsSecure: app.isSecure})
	// Validate reports a TimeZone that does not load; the default time zone
	// is then UTC.
	loc, _ := app.Settings.Location()
	timezone.Configure(timezone.Config{Location: loc, UseTZ: app.Settings.UseTZ})
	// The receivers of pre_migrate and post_migrate that contenttypes, auth
	// and sites connect when they are ready, so they run before the
	// receivers of the project.
	if appReg.IsInstalled(contenttypes.App{}.Name()) {
		app.PreMigrate.Connect(app.injectRenameContentTypes)
		app.PostMigrate.Connect(app.syncContentTypes)
	}
	if appReg.IsInstalled(sites.App{}.Name()) {
		app.PostMigrate.Connect(app.createDefaultSite)
	}

	if err := app.start(); err != nil {
		_ = app.Close()
		return nil, err
	}

	// Built-in commands. Registration cannot collide here, so ignore the error.
	_ = app.Commands.Register(&versionCommand{app: app})
	_ = app.Commands.Register(&runserverCommand{app: app})
	_ = app.Commands.Register(&testserverCommand{app: app})
	_ = app.Commands.Register(&makemigrationsCommand{app: app})
	_ = app.Commands.Register(&migrateCommand{app: app})
	_ = app.Commands.Register(&showmigrationsCommand{app: app})
	_ = app.Commands.Register(&sqlmigrateCommand{app: app})
	_ = app.Commands.Register(&squashmigrationsCommand{app: app})
	_ = app.Commands.Register(&optimizemigrationCommand{app: app})
	_ = app.Commands.Register(&createsuperuserCommand{app: app})
	_ = app.Commands.Register(&changepasswordCommand{app: app})
	_ = app.Commands.Register(&clearsessionsCommand{app: app, store: app.sessions})
	_ = app.Commands.Register(&sendtestemailCommand{app: app})
	_ = app.Commands.Register(&loaddataCommand{app: app})
	_ = app.Commands.Register(&dumpdataCommand{app: app})
	_ = app.Commands.Register(&flushCommand{app: app})
	_ = app.Commands.Register(&sqlflushCommand{app: app})
	_ = app.Commands.Register(&sqlsequenceresetCommand{app: app})
	_ = app.Commands.Register(&diffsettingsCommand{app: app})
	_ = app.Commands.Register(&InspectDBCommand{app: app})
	_ = app.Commands.Register(&startprojectCommand{app: app})
	_ = app.Commands.Register(&startappCommand{app: app})
	if appReg.IsInstalled(contenttypes.App{}.Name()) {
		_ = app.Commands.Register(&removeStaleContentTypesCommand{app: app})
	}
	app.registerCoreCommands()

	return app, nil
}

// addScriptPrefix puts the script prefix in front of a relative StaticURL or
// MediaURL, as Django's settings do when they read STATIC_URL and MEDIA_URL.
// A URL that starts with "/", "http://" or "https://" stays as it is.
//
// Go: an empty URL is unset and stays empty. Django reads a blank MEDIA_URL
// as the script prefix.
func addScriptPrefix(u string) string {
	if u == "" || strings.HasPrefix(u, "/") || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return urls.ScriptPrefix() + u
}

// openDatabases opens the databases of the aliases of Settings.Databases
// other than "default", in the order of the aliases. An alias whose database
// has no DSN stays closed.
func (a *Application) openDatabases(reg *orm.Registry, router *orm.ConnectionRouter) error {
	for _, alias := range slices.Sorted(maps.Keys(a.Settings.Databases)) {
		if alias == conf.DefaultDatabaseAlias {
			continue
		}
		db, err := openDatabase(alias, a.Settings.Databases[alias], reg, router, a.Settings, &a.ConnectionCreated)
		if err != nil {
			return err
		}
		if db == nil {
			continue
		}
		if a.databases == nil {
			a.databases = make(map[string]*orm.DB)
		}
		a.databases[alias] = db
	}
	return nil
}

// openDatabase opens the database of alias, or returns nil when it has no
// DSN. The driver names "postgres", "postgresql" and "pgx" select
// PostgreSQL, "sqlite" and "sqlite3" SQLite. The handle asks router, and
// logs its statements when debug is set, as Django does with DEBUG. Each
// new connection of its pool sends created.
func openDatabase(alias string, db conf.Database, reg *orm.Registry, router *orm.ConnectionRouter, s *conf.Settings,
	created *dispatch.Signal[ConnectionEvent],
) (*orm.DB, error) {
	if db.DSN == "" {
		return nil, nil
	}
	driver, ok := conf.NormalizeDriver(db.Driver)
	if !ok {
		return nil, fmt.Errorf("djangogo: unsupported database driver %q (want %q or %q)",
			db.Driver, conf.DriverSQLite, conf.DriverPostgres)
	}
	opts, err := databaseOptions(alias, driver, db)
	if err != nil {
		return nil, err
	}
	zone, err := databaseTimeZone(alias, db, s.UseTZ)
	if err != nil {
		return nil, err
	}
	opts = append(opts, orm.WithAlias(alias), orm.WithRouter(router))
	sqlDB, err := openPool(driver, db.DSN, db, connectionHook(created, alias))
	if err != nil {
		return nil, fmt.Errorf("djangogo: open %s database %q: %w", driver, alias, err)
	}
	configurePool(sqlDB, db)
	dialect := sqlite.New()
	if driver == conf.DriverPostgres {
		dialect = postgres.New()
	} else if zone != nil {
		dialect = sqlite.Dialect{TimeZone: zone}
	}
	handle := orm.NewDB(sqlDB, dialect, reg, opts...)
	handle.SetQueriesLogged(s.Debug)
	return handle, nil
}

// databaseOptions checks the options of db, a database of driver, with
// Django's messages, and returns the options of its handle.
func databaseOptions(alias, driver string, db conf.Database) ([]orm.DBOption, error) {
	if driver != conf.DriverPostgres {
		if db.IsolationLevel != "" || db.AssumeRole != "" {
			return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
				"settings.DATABASES['%s']['OPTIONS']: isolation_level and assume_role are PostgreSQL options.", alias)}
		}
		if mode := db.TransactionMode; mode != "" && !slices.Contains(transactionModes, strings.ToUpper(mode)) {
			return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
				"settings.DATABASES['%s']['OPTIONS']['transaction_mode'] is improperly configured to '%s'. "+
					"Use one of 'DEFERRED', 'EXCLUSIVE', 'IMMEDIATE', or None.", alias, mode)}
		}
		return nil, nil
	}
	if db.TransactionMode != "" {
		return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
			"settings.DATABASES['%s']['OPTIONS']['transaction_mode'] is a SQLite option.", alias)}
	}
	if db.IsolationLevel == "" {
		return nil, nil
	}
	level, ok := isolationLevels[strings.ToLower(db.IsolationLevel)]
	if !ok {
		return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
			"Invalid transaction isolation level %s specified. Use one of "+
				"'read uncommitted', 'read committed', 'repeatable read', or 'serializable'.",
			db.IsolationLevel)}
	}
	return []orm.DBOption{orm.WithIsolationLevel(level)}, nil
}

// databaseTimeZone returns the zone of the TimeZone of db, a database under
// alias, nil for none. A TimeZone without useTZ is an error with the
// message of Django's check_settings of a connection.
func databaseTimeZone(alias string, db conf.Database, useTZ bool) (*time.Location, error) {
	if db.TimeZone == "" {
		return nil, nil
	}
	if !useTZ {
		return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
			"Connection '%s' cannot set TIME_ZONE because USE_TZ is False.", alias)}
	}
	loc, err := time.LoadLocation(db.TimeZone)
	if err != nil {
		return nil, &conf.ImproperlyConfigured{Msg: fmt.Sprintf(
			"settings.DATABASES['%s']['TIME_ZONE'] is improperly configured to '%s': %v", alias, db.TimeZone, err)}
	}
	return loc, nil
}

// openPool opens the pool of dsn, a database of driver, with the connection
// options of db: the role of AssumeRole, the session time zone of TimeZone
// and the BEGIN of TransactionMode. It calls onConnect with each new
// connection.
func openPool(driver, dsn string, db conf.Database, onConnect func(context.Context, sqldriver.Conn) error) (*sql.DB, error) {
	if driver == conf.DriverPostgres {
		opts := []postgres.Option{postgres.OnConnect(onConnect)}
		if db.AssumeRole != "" {
			opts = append(opts, postgres.AssumeRole(db.AssumeRole))
		}
		if db.TimeZone != "" {
			opts = append(opts, postgres.TimeZone(db.TimeZone))
		}
		return postgres.Open(dsn, opts...)
	}
	opts := []sqlite.Option{sqlite.OnConnect(onConnect)}
	if db.TransactionMode != "" {
		opts = append(opts, sqlite.TransactionMode(db.TransactionMode))
	}
	return sqlite.Open(dsn, opts...)
}

// isolationLevels maps the names of Database.IsolationLevel to their
// levels, the values of Django's psycopg.IsolationLevel.
var isolationLevels = map[string]sql.IsolationLevel{
	"read uncommitted": sql.LevelReadUncommitted,
	"read committed":   sql.LevelReadCommitted,
	"repeatable read":  sql.LevelRepeatableRead,
	"serializable":     sql.LevelSerializable,
}

// transactionModes are the modes of Database.TransactionMode, Django's
// transaction_modes of the SQLite backend.
var transactionModes = []string{"DEFERRED", "EXCLUSIVE", "IMMEDIATE"}

// configurePool applies the pool settings of db to sqlDB. A zero setting
// keeps the value that database/sql or the driver chose, such as the single
// connection of a SQLite database in memory.
func configurePool(sqlDB *sql.DB, db conf.Database) {
	if db.MaxOpenConns != 0 {
		sqlDB.SetMaxOpenConns(db.MaxOpenConns)
	}
	if db.MaxIdleConns != 0 {
		sqlDB.SetMaxIdleConns(db.MaxIdleConns)
	}
	if db.ConnMaxLifetime != 0 {
		sqlDB.SetConnMaxLifetime(db.ConnMaxLifetime)
	}
	if db.ConnMaxIdleTime != 0 {
		sqlDB.SetConnMaxIdleTime(db.ConnMaxIdleTime)
	}
}

// start runs the wire and ready passes of the apps and builds what depends
// on them: the template engine handed to the wire pass, the system checks,
// the static file finder and the root handler.
func (a *Application) start() error {
	engines, err := a.templateEngines()
	if err != nil {
		return err
	}
	engine, err := engines.Default()
	if err != nil {
		return err
	}
	a.Templates, a.TemplateEngines = engine, engines
	// The forms render with the project's default engine, as under Django's
	// TemplatesSetting form renderer.
	forms.Configure(forms.Config{Renderer: forms.TemplateRenderer{Engine: engine}})
	ctx := &apps.Context{Settings: a.Settings, Models: a.Models, DB: a.DB, Templates: engine, Engines: engines}
	if err := a.Apps.Wire(ctx); err != nil {
		return err
	}
	if err := a.Apps.Ready(); err != nil {
		return err
	}

	a.Checks = checks.Default.Clone()
	a.Checks.Add(a.Apps.Checks()...)
	a.Static = a.staticFinder()
	a.StaticManifest = a.staticManifest()
	return a.buildHandler()
}

// templateEngines builds the engine of Settings.Templates and one of each
// entry of Settings.ExtraTemplates, in this order. Two engines of the same
// name are improperly configured.
func (a *Application) templateEngines() (*templates.Engines, error) {
	engines := templates.NewEngines()
	for _, t := range append([]conf.Templates{a.Settings.Templates}, a.Settings.ExtraTemplates...) {
		engine, err := a.templateEngine(t)
		if err != nil {
			return nil, err
		}
		if err := engines.Add(t.Name, engine); err != nil {
			return nil, &conf.ImproperlyConfigured{Msg: err.Error()}
		}
	}
	return engines, nil
}

// templateEngine builds the template engine of t over its template
// directories and the template trees of the apps, searched in this order as
// Django's DIRS and APP_DIRS are, with the models of the project, the
// context processors of t and template caching off under Debug. The router
// sets its resolver once it is built.
func (a *Application) templateEngine(t conf.Templates) (*templates.Engine, error) {
	s := a.Settings
	sources := make([]templates.Source, 0, len(t.Dirs))
	for _, dir := range t.Dirs {
		sources = append(sources, templates.DirSource(dir))
	}
	if t.AppDirs {
		for _, tree := range a.Apps.TemplateFS() {
			sources = append(sources, templates.FSSource(tree.App, tree.FS))
		}
	}
	engine := templates.New(sources...)
	engine.SetModels(a.Models)
	engine.SetDebug(s.Debug)
	processors, err := a.contextProcessors(t.ContextProcessors)
	if err != nil {
		return nil, err
	}
	engine.AddContextProcessor(processors...)
	// {% static %} prefixes STATIC_URL. The prefix is global to the
	// templates package; it is written only when it changes.
	if s.StaticURL != "" && templates.StaticBase != s.StaticURL {
		templates.StaticBase = s.StaticURL
	}
	if templates.MediaBase != s.MediaURL {
		templates.MediaBase = s.MediaURL
	}
	return engine, nil
}

// staticFinder builds the finder over Settings.StaticFilesDirs, the static
// trees of the apps and, when an app registers models with the admin, the
// admin's static files, searched in this order, so a project or an app can
// replace an admin file.
func (a *Application) staticFinder() *staticfiles.Finder {
	trees := a.Apps.StaticFS()
	sources := make([]staticfiles.Source, 0, len(a.Settings.StaticFilesDirs)+len(trees))
	for _, dir := range a.Settings.StaticFilesDirs {
		sources = append(sources, staticfiles.DirSource(dir))
	}
	for _, tree := range trees {
		sources = append(sources, staticfiles.Source{Name: tree.App, FS: tree.FS})
	}
	if len(adminRegistrars(a.Apps.Configs())) > 0 {
		sources = append(sources, staticfiles.Source{Name: "admin", FS: admin.StaticFS()})
	}
	return staticfiles.NewFinder(sources...)
}

// staticManifest loads the manifest of the hashed static files when the
// manifest storage is configured and makes {% static %} resolve its names,
// as Django's static tag asks the storage of STORAGES["staticfiles"]. Under
// Debug, Django's storage returns the plain names, so {% static %} keeps its
// default then. A manifest file that does not load makes {% static %} fail
// with its error, as Django's storage fails on first use, until a
// collectstatic run of this application saves a new one; the other commands,
// collectstatic among them, still run.
func (a *Application) staticManifest() *staticfiles.Manifest {
	s := a.Settings
	if s.StaticFilesStorage != conf.StaticFilesStorageManifest || s.StaticRoot == "" {
		return nil
	}
	m := staticfiles.NewManifest(s.StaticRoot, s.StaticURL)
	url := m.URL
	if err := m.Load(); err != nil {
		url = func(name string) (string, error) {
			// Load leaves the hash empty and Save sets it.
			if m.Hash() == "" {
				return "", err
			}
			return m.URL(name)
		}
	}
	if !s.Debug {
		// Like StaticBase, the function is global to the templates package.
		templates.SetStaticURLFunc(url)
	}
	return m
}

// buildHandler builds the router and the default middleware stack and
// composes them into Handler.
func (a *Application) buildHandler() error {
	root, err := a.router()
	if err != nil {
		return err
	}
	a.root = root
	stack, err := a.defaultMiddleware()
	if err != nil {
		return err
	}
	a.stack = stack
	a.compose()
	return nil
}

// compose sets Handler to the default stack and the project middleware
// around the root handler, the request signals around them, and outermost
// the script name of ForceScriptName, which strips it from the path. With
// ATOMIC_REQUESTS the views run in their transactions inside all
// middleware, as in Django. Without Debug, and with Admins, the errors of
// the requests go to an AdminEmailHandler as well, as Django's default
// logging sends them to its mail_admins handler.
func (a *Application) compose() {
	mws := append(slices.Clone(a.stack), a.project...)
	root := a.root
	if atomic := a.atomicViews(); atomic != nil {
		root = atomic(root)
	}
	// The uploaded files are closed once the response is written, before the
	// request_finished signal, as Django closes them with the response.
	h := a.requestSignals(files.CloseUploads(middleware.Chain(mws...)(root)))
	if !a.Settings.Debug && len(a.Settings.Admins) > 0 {
		h = middleware.LogHandler(&middleware.AdminEmailHandler{InternalIPs: a.Settings.InternalIPs})(h)
	}
	a.Handler = urls.WithScriptName(a.Settings.ForceScriptName)(h)
}

// defaultMiddleware returns the default middleware stack, outermost first, in
// the order of the MIDDLEWARE setting of Django's project template:
// security, sessions, common, CSRF, authentication, messages, clickjacking.
// LogResponses comes first and logs every 4xx and 5xx response, as Django's
// request handler does. Recover follows it, so a panic anywhere below it
// becomes a 500 response, and host validation follows Recover, because Django validates the
// host when the first middleware reads it. middleware.Common is Django's
// CommonMiddleware, whose APPEND_SLASH redirect the router makes. Django's
// ContentSecurityPolicyMiddleware follows security; with the default empty
// policies SECURE_CSP and SECURE_CSP_REPORT_ONLY it adds no header. With the
// sites app installed,
// sites.Middleware comes before authentication, so that GetCurrentSite finds
// the Site of a request. It reads the root handler, so buildHandler sets that
// first.
func (a *Application) defaultMiddleware() ([]func(http.Handler) http.Handler, error) {
	s := a.Settings
	security, err := middleware.Security(middleware.SecurityOptions{
		SSLRedirect:             s.SecureSSLRedirect,
		SSLHost:                 s.SecureSSLHost,
		RedirectExempt:          s.SecureRedirectExempt,
		HSTSSeconds:             s.SecureHSTSSeconds,
		HSTSIncludeSubdomains:   s.SecureHSTSIncludeSubdomains,
		HSTSPreload:             s.SecureHSTSPreload,
		ContentTypeNosniff:      s.SecureContentTypeNosniff,
		ReferrerPolicy:          s.SecureReferrerPolicy,
		CrossOriginOpenerPolicy: s.SecureCrossOriginOpenerPolicy,
		ProxySSLHeader:          s.SecureProxySSLHeader,
	})
	if err != nil {
		return nil, fmt.Errorf("djangogo: security middleware: %w", err)
	}

	if a.sessions, err = a.sessionStore(); err != nil {
		return nil, err
	}
	stack := []func(http.Handler) http.Handler{
		middleware.LogResponses(),
		middleware.Recover(middleware.RecoverOptions{
			Debug:             s.Debug,
			Log:               errWriter{a},
			SessionCookieName: s.SessionCookieName,
			ViewName:          a.viewName,
			IsSecure:          a.isSecure,
			UseXForwardedHost: s.UseXForwardedHost,
			// The report reads the fields of a, which the project sets
			// after New.
			Filter: &a.ExceptionReporterFilter,
			Reporter: middleware.ExceptionReporter{
				HTML: func(rep *middleware.ExceptionReport) string {
					if a.ExceptionReporter.HTML == nil {
						return rep.HTML()
					}
					return a.ExceptionReporter.HTML(rep)
				},
				Text: func(rep *middleware.ExceptionReport) string {
					if a.ExceptionReporter.Text == nil {
						return rep.Text()
					}
					return a.ExceptionReporter.Text(rep)
				},
			},
			Settings: s.Values,
		}),
		middleware.AllowedHosts(middleware.AllowedHostsOptions{
			AllowedHosts:      s.AllowedHosts,
			Debug:             s.Debug,
			UseXForwardedHost: s.UseXForwardedHost,
			UseXForwardedPort: s.UseXForwardedPort,
		}),
		security,
		csp.Middleware(csp.Options{Policy: s.SecureCSP, ReportOnly: s.SecureCSPReportOnly}),
		sessions.MiddlewareWithOptions(a.sessions, a.sessionOptions()),
		middleware.Common(middleware.CommonOptions{
			DisallowedUserAgents: s.DisallowedUserAgents,
			Forbidden:            http.HandlerFunc(a.forbiddenUserAgent),
			PrependWWW:           s.PrependWWW,
			ProxySSLHeader:       s.SecureProxySSLHeader,
			PathWithSlash:        a.pathWithSlash,
		}),
		csrf.MiddlewareWithOptions(a.csrfOptions(a.HandlerFor)),
	}
	// With the sites app, GetCurrentSite finds the Site of a request.
	if a.DB != nil && a.Apps.IsInstalled(sites.App{}.Name()) {
		stack = append(stack, sites.Middleware(sites.Manager{DB: a.DB, SiteID: s.SiteID}))
	}
	// Authentication loads the request user from the database.
	if a.DB != nil {
		stack = append(stack, auth.Middleware(a.DB))
	}
	stack = append(stack, messages.MiddlewareWithOptions(a.messageOptions()), middleware.XFrameOptions(s.XFrameOptions))
	return stack, nil
}

// router collects the routes of every URLProvider app plus, when a database
// is configured and an app opts into the admin, the mounted admin site. The
// router's Reverse is wired in via templates.SetURLResolver so {% url %}
// resolves against it (Django's single root URLconf). With no routes it
// falls back to the liveness handler.
func (a *Application) router() (http.Handler, error) {
	routes := a.Apps.Routes()
	if a.DB != nil {
		site, err := a.adminSite(a.Apps.Configs())
		if err != nil {
			return nil, err
		}
		if site != nil {
			routes = append(routes, site.Routes()...)
			a.Checks.Register(func(*checks.Context) []checks.Message { return site.Check() }, checks.TagAdmin)
		}
	}

	if len(routes) == 0 {
		return defaultHandler(), nil
	}

	router, err := urls.NewRouterChecked(routes...)
	if err != nil {
		return nil, fmt.Errorf("djangogo: build router: %w", err)
	}
	router.AppendSlash = a.Settings.AppendSlash
	router.Debug = a.Settings.Debug
	if a.Settings.Debug {
		router.NotFoundHandler = views.TechnicalNotFoundHandler(router)
	} else {
		router.NotFoundHandler = http.HandlerFunc(a.notFound)
	}
	for _, e := range a.TemplateEngines.All() {
		e.SetResolver(router.Reverse)
	}
	// The engines the admin and the auth views build for themselves use the
	// global resolver.
	templates.SetURLResolver(router.Reverse)
	return router, nil
}

// urlRouter returns the router of the application, for the URL checks; nil
// when the application has no routes.
func (a *Application) urlRouter() *urls.Router {
	router, _ := a.root.(*urls.Router)
	return router
}

// pathWithSlash is urls.Router.PathWithSlash of the router of the
// application, for the PREPEND_WWW redirect of middleware.Common. Without a
// router it appends no slash.
func (a *Application) pathWithSlash(r *http.Request) (string, error) {
	if router, ok := a.root.(*urls.Router); ok {
		return router.PathWithSlash(r)
	}
	return "", nil
}

// forbiddenUserAgent answers a request with a user agent of
// DisallowedUserAgents with the 403 page of PermissionDenied, as Django's
// CommonMiddleware does.
func (a *Application) forbiddenUserAgent(w http.ResponseWriter, r *http.Request) {
	views.ServeError(w, r, a.Templates, views.PermissionDenied("Forbidden user agent"))
}

// HandlerFor returns the view that serves r, or nil when no route matches
// r. The CSRF middleware asks it for the view of a request, so that a view
// marked with csrf.Exempt is not checked. It is the resolve function of
// auth.LoginRequiredMiddleware:
//
//	app.Use(auth.LoginRequiredMiddleware(app.HandlerFor))
func (a *Application) HandlerFor(r *http.Request) http.Handler {
	if router, ok := a.root.(*urls.Router); ok {
		return router.HandlerFor(r)
	}
	return nil
}

// viewName names the view that serves the path of r, as
// urls.ResolverMatch.FuncPath does, for the row "Raised during" of the
// technical 500 page. Django resolves the path of the request for it.
func (a *Application) viewName(r *http.Request) string {
	if router, ok := a.root.(*urls.Router); ok {
		if m, err := router.Resolve(r.URL.Path); err == nil {
			return m.FuncPath()
		}
	}
	return ""
}

// notFound answers a request no route matches with the 404.html of the
// project, or Django's default page without one (handler404). A 404.html that
// fails to render is an error of the server, as in Django.
func (a *Application) notFound(w http.ResponseWriter, r *http.Request) {
	if err := views.NotFoundPage(w, r, a.Templates, nil, ""); err != nil {
		_, _ = fmt.Fprintf(a.errOut(), "djangogo: render the 404 page: %v\n", err)
		http.Error(w, "Server Error (500)", http.StatusInternalServerError)
	}
}

// csrfFailure answers a request that the CSRF middleware rejected with
// CSRFFailureView, or with views.CSRFFailurePage without one. A 403_csrf.html
// that fails to render is an error of the server, as in Django.
func (a *Application) csrfFailure(w http.ResponseWriter, r *http.Request, reason string) {
	if a.CSRFFailureView != nil {
		a.CSRFFailureView(w, r, reason)
		return
	}
	if err := views.CSRFFailurePage(w, r, a.Templates, reason, "", a.Settings.Debug); err != nil {
		_, _ = fmt.Fprintf(a.errOut(), "djangogo: render the CSRF failure page: %v\n", err)
		http.Error(w, "Server Error (500)", http.StatusInternalServerError)
	}
}

// Use adds project middleware, the project's own entries at the end of
// Django's MIDDLEWARE: they run inside the default stack, after
// authentication and clickjacking protection, around the router, in the order
// given (the first wraps the rest). Use rebuilds Handler, so call it before
// serving.
func (a *Application) Use(mws ...func(http.Handler) http.Handler) {
	a.project = append(a.project, mws...)
	a.compose()
}

// BrokenLinkEmails returns middleware.BrokenLinkEmails with the options of
// the settings: Debug, AppendSlash and Ignorable404URLs. Add it with Use, as
// Django's BrokenLinkEmailsMiddleware is added to MIDDLEWARE: it then mails
// the managers about the 404 responses of the router to requests that came
// from a link.
func (a *Application) BrokenLinkEmails() func(http.Handler) http.Handler {
	s := a.Settings
	return middleware.BrokenLinkEmails(middleware.BrokenLinkEmailsOptions{
		Debug:         s.Debug,
		AppendSlash:   s.AppendSlash,
		IgnorableURLs: s.Ignorable404URLs,
	})
}

// Close releases the connections of every database. It does nothing for an
// application without a database, and a second call does nothing.
func (a *Application) Close() error {
	var errs []error
	if a.DB != nil {
		if err := a.DB.SQL().Close(); err != nil {
			errs = append(errs, fmt.Errorf("djangogo: close database: %w", err))
		}
	}
	for _, alias := range slices.Sorted(maps.Keys(a.databases)) {
		if err := a.databases[alias].SQL().Close(); err != nil {
			errs = append(errs, fmt.Errorf("djangogo: close database %q: %w", alias, err))
		}
	}
	return errors.Join(errs...)
}

// adminSite builds the admin site and lets every app that implements
// RegisterAdmin(*admin.AdminSite) register its models with it. With the auth
// app installed, the site has admin.UserAdmin and admin.GroupAdmin first. It
// returns a nil site (and nil error) when no app opts in, so the admin is
// mounted only when at least one app registers a model -- mirroring Django's
// contrib.admin opt-in.
func (a *Application) adminSite(appConfigs []apps.Config) (*admin.AdminSite, error) {
	registrars := adminRegistrars(appConfigs)
	if len(registrars) == 0 {
		return nil, nil
	}
	site, err := admin.NewAdminSite(a.DB)
	if err != nil {
		return nil, fmt.Errorf("djangogo: build admin site: %w", err)
	}
	site.Apps = a.Apps
	site.Debug = a.Settings.Debug
	site.SetTemplateSources(a.adminTemplateSources()...)
	// Django's auth app registers its models with the admin; an app can
	// register them again to replace these admins.
	if a.Apps.IsInstalled(auth.App{}.Name()) {
		admin.Register[auth.User](site, admin.UserAdmin(a.DB))
		admin.Register[auth.Group](site, admin.GroupAdmin())
	}
	for _, ar := range registrars {
		ar.RegisterAdmin(site)
	}
	return site, nil
}

// adminTemplateSources returns where the admin looks its templates up: the
// template directories of the settings, which override the admin's own
// templates, then the admin's own, then the template trees of the apps, as in
// a Django project that lists the admin first in INSTALLED_APPS. The auth app
// ships pages of the same names as the admin's, and they must not replace
// them.
func (a *Application) adminTemplateSources() []templates.Source {
	t := a.Settings.Templates
	sources := make([]templates.Source, 0, len(t.Dirs)+1)
	for _, dir := range t.Dirs {
		sources = append(sources, templates.DirSource(dir))
	}
	sources = append(sources, templates.FSSource("admin", admin.Templates()))
	if t.AppDirs {
		for _, tree := range a.Apps.TemplateFS() {
			sources = append(sources, templates.FSSource(tree.App, tree.FS))
		}
	}
	return sources
}

// adminRegistrar is an app that registers models with the admin.
type adminRegistrar interface {
	RegisterAdmin(*admin.AdminSite)
}

// adminRegistrars returns the apps of appConfigs that register models with
// the admin.
func adminRegistrars(appConfigs []apps.Config) []adminRegistrar {
	var out []adminRegistrar
	for _, c := range appConfigs {
		if ar, ok := c.(adminRegistrar); ok {
			out = append(out, ar)
		}
	}
	return out
}

// Execute dispatches the given CLI arguments (typically os.Args[1:]) and
// returns the error of the command without printing it.
func (a *Application) Execute(args []string) error {
	a.syncStreams()
	return a.Commands.Execute(args)
}

// ExecuteContext is Execute with ctx as the context of the command, so that
// the command runs in the transaction of ctx, as Django's call_command runs
// in the atomic block around it.
func (a *Application) ExecuteContext(ctx context.Context, args []string) error {
	a.cmdCtx = ctx
	defer func() { a.cmdCtx = nil }()
	return a.Execute(args)
}

// cmdContext returns the context of the running command: the one of
// ExecuteContext, or the background context.
func (a *Application) cmdContext() context.Context {
	if a.cmdCtx != nil {
		return a.cmdCtx
	}
	return context.Background()
}

// Run is Execute for a main function, Django's execute_from_command_line: it
// prints an error to Err as manage.py does and returns the exit code of the
// process (0 on success, 1 for a failed command or failed system checks, 2
// for a usage error).
//
//	os.Exit(app.Run(os.Args[1:]))
func (a *Application) Run(args []string) int {
	a.syncStreams()
	return a.Commands.Run(args)
}

// syncStreams points the command registry at Out and Err, which a caller may
// have replaced after New.
func (a *Application) syncStreams() {
	a.Commands.Out = a.out()
	a.Commands.Err = a.errOut()
}

// in returns the configured command input, defaulting to os.Stdin when unset.
func (a *Application) in() io.Reader {
	if a.In != nil {
		return a.In
	}
	return os.Stdin
}

// out returns the command output, defaulting to os.Stdout when unset.
func (a *Application) out() io.Writer {
	if a.Out != nil {
		return a.Out
	}
	return os.Stdout
}

// errOut returns the diagnostics stream, defaulting to os.Stderr when unset.
func (a *Application) errOut() io.Writer {
	if a.Err != nil {
		return a.Err
	}
	return os.Stderr
}

// errWriter writes to the Err of an application as it is at the time of the
// write, so a caller may replace Err after New.
type errWriter struct{ a *Application }

// Write writes p to the current Err.
func (w errWriter) Write(p []byte) (int, error) { return w.a.errOut().Write(p) }

// prog returns the program name the commands print in hints, as the help
// of Commands shows it.
func (a *Application) prog() string {
	if a.Commands.Prog != "" {
		return a.Commands.Prog
	}
	if len(os.Args) == 0 {
		return ""
	}
	return filepath.Base(os.Args[0])
}
