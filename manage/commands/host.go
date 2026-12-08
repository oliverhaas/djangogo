package commands

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// Host is the application that the commands run in: the part of
// djangogo.Application they use. Each method returns the current value, so
// a caller may replace a field of the application after the commands are
// registered.
type Host interface {
	// Out is the output of the commands; Err gets the diagnostics; In is
	// the input of the prompts.
	Out() io.Writer
	Err() io.Writer
	In() io.Reader
	// Context is the context of the running command.
	Context() context.Context
	// Prog is the program name that the commands print in hints.
	Prog() string
	// Commands is the registry of the commands.
	Commands() *manage.Registry

	// Settings, Apps and Models are the settings, the installed apps and
	// the model registry of the project.
	Settings() *conf.Settings
	Apps() *apps.Registry
	Models() *orm.Registry

	// DB is the default database, nil when none is configured.
	DB() *orm.DB
	// Database returns the database of alias, nil for an unknown alias and
	// for an alias without a DSN.
	Database(alias string) *orm.DB
	// OpenDatabase opens a pool on dsn with the options of the database of
	// alias. Every new connection sends the connection_created signal.
	OpenDatabase(alias, dsn string) (*sql.DB, error)
	// Sessions is the store of the session middleware, nil without one.
	Sessions() sessions.Store

	// Migrations holds the known migrations.
	Migrations() *migrations.Registry
	// MigrationsDir returns the directory of the migration files of the
	// app label, or the error of an app whose migrations are disabled.
	MigrationsDir(label string) (string, error)
	// Autodetector, when not nil, replaces the change detector of
	// makemigrations and migrate.
	Autodetector() func(from, to *migrations.ProjectState, q migrations.Questioner) migrations.ChangeDetector
	// PreMigrate and PostMigrate are the signals that migrate and flush
	// send.
	PreMigrate() *dispatch.Signal[MigrateEvent]
	PostMigrate() *dispatch.Signal[MigrateEvent]

	// Checks is the registry of the system checks.
	Checks() *checks.Registry
	// URLs is the root URL router, nil when the root handler is not one.
	URLs() *urls.Router

	// Static finds the static files; StaticManifest and StaticStorage are
	// the manifest and the storage of collectstatic, each nil when unset.
	Static() *staticfiles.Finder
	StaticManifest() *staticfiles.Manifest
	StaticStorage() files.Storage

	// Handler is the root handler that runserver and testserver serve.
	Handler() http.Handler
	// ServerLog gets the request log of runserver; nil logs to Err.
	ServerLog() *slog.Logger
	// AutoreloadStarted is the signal that runserver sends when its
	// auto-reloader starts.
	AutoreloadStarted() *dispatch.Signal[Reloader]
}

// commandDB returns the database of the --database option of a command. It
// returns the usage error of an unknown alias, and an error for an alias
// whose database has no DSN.
func commandDB(h Host, alias string) (*orm.DB, error) {
	if err := checkDatabaseAliases(h.Settings(), []string{alias}); err != nil {
		return nil, err
	}
	db := h.Database(alias)
	switch {
	case db != nil:
		return db, nil
	case alias == conf.DefaultDatabaseAlias:
		return nil, errNoDatabase
	default:
		return nil, fmt.Errorf("djangogo: no database configured for the alias %q (set its DSN in Settings.Databases)", alias)
	}
}

// Register registers the built-in commands on r and installs the system
// checks that run before a command. The commands run in h. Register the
// commands of the apps after it, so that an app may replace a built-in
// command, as in Django.
func Register(r *manage.Registry, h Host) {
	r.SystemChecks = func(c manage.Command, style manage.Style) error { return systemChecks(h, c, style) }
	r.MigrationChecks = func(manage.Command) error {
		(&runserverCommand{app: h}).checkMigrations(context.Background())
		return nil
	}
	// Django's TemplateCommand and version need no project to check.
	r.ExemptFromChecks("version", "startproject", "startapp")

	builtin := []manage.Command{
		&versionCommand{app: h},
		&runserverCommand{app: h},
		&testserverCommand{app: h},
		&makemigrationsCommand{app: h},
		&migrateCommand{app: h},
		&showmigrationsCommand{app: h},
		&sqlmigrateCommand{app: h},
		&squashmigrationsCommand{app: h},
		&optimizemigrationCommand{app: h},
		&createsuperuserCommand{app: h},
		&changepasswordCommand{app: h},
		&clearsessionsCommand{app: h},
		&sendtestemailCommand{app: h},
		&loaddataCommand{app: h},
		&dumpdataCommand{app: h},
		&flushCommand{app: h},
		&sqlflushCommand{app: h},
		&sqlsequenceresetCommand{app: h},
		&diffsettingsCommand{app: h},
		&InspectDBCommand{app: h},
		&startprojectCommand{app: h},
		&startappCommand{app: h},
		&checkCommand{app: h},
		&collectstaticCommand{app: h},
		&findstaticCommand{app: h},
		&shellCommand{app: h},
		&dbshellCommand{app: h},
	}
	if h.Apps().IsInstalled(contenttypes.App{}.Name()) {
		builtin = append(builtin, &removeStaleContentTypesCommand{app: h})
	}
	// The names differ, so registration cannot fail.
	for _, c := range builtin {
		_ = r.Register(c)
	}
}
