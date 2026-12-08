package djangogo

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// registerCommands registers the built-in commands, then the commands of
// the apps, so that an app may replace a built-in command.
func (a *Application) registerCommands() {
	r := a.Commands
	r.Version = Version
	r.Err = a.errOut()
	commands.Register(r, commandHost{a})
	// Apps come in reverse INSTALLED_APPS order, so the command of the app
	// listed first replaces the others, as in Django.
	for _, ac := range a.Apps.Commands() {
		r.RegisterApp(ac.App, ac.Command)
	}
}

// commandHost is the application as the commands see it. Each method reads
// the field of the application when the command runs.
type commandHost struct{ a *Application }

var _ commands.Host = commandHost{}

func (h commandHost) Out() io.Writer                        { return h.a.out() }
func (h commandHost) Err() io.Writer                        { return h.a.errOut() }
func (h commandHost) In() io.Reader                         { return h.a.in() }
func (h commandHost) Context() context.Context              { return h.a.cmdContext() }
func (h commandHost) Prog() string                          { return h.a.prog() }
func (h commandHost) Commands() *manage.Registry            { return h.a.Commands }
func (h commandHost) Settings() *conf.Settings              { return h.a.Settings }
func (h commandHost) Apps() *apps.Registry                  { return h.a.Apps }
func (h commandHost) Models() *orm.Registry                 { return h.a.Models }
func (h commandHost) DB() *orm.DB                           { return h.a.DB }
func (h commandHost) Database(alias string) *orm.DB         { return h.a.Database(alias) }
func (h commandHost) Sessions() sessions.Store              { return h.a.sessions }
func (h commandHost) Migrations() *migrations.Registry      { return h.a.Migrations }
func (h commandHost) Checks() *checks.Registry              { return h.a.Checks }
func (h commandHost) URLs() *urls.Router                    { return h.a.urlRouter() }
func (h commandHost) Static() *staticfiles.Finder           { return h.a.Static }
func (h commandHost) StaticManifest() *staticfiles.Manifest { return h.a.StaticManifest }
func (h commandHost) StaticStorage() files.Storage          { return h.a.StaticStorage }
func (h commandHost) Handler() http.Handler                 { return h.a.Handler }
func (h commandHost) ServerLog() *slog.Logger               { return h.a.ServerLog }

func (h commandHost) MigrationsDir(label string) (string, error) { return h.a.migrationsDir(label) }

func (h commandHost) Autodetector() func(from, to *migrations.ProjectState, q migrations.Questioner) migrations.ChangeDetector {
	return h.a.Autodetector
}

func (h commandHost) PreMigrate() *dispatch.Signal[commands.MigrateEvent] {
	return &h.a.PreMigrate
}

func (h commandHost) PostMigrate() *dispatch.Signal[commands.MigrateEvent] {
	return &h.a.PostMigrate
}

func (h commandHost) AutoreloadStarted() *dispatch.Signal[commands.Reloader] {
	return &h.a.AutoreloadStarted
}

// OpenDatabase opens a pool on dsn with the options of the database of
// alias, whose connections send ConnectionCreated.
func (h commandHost) OpenDatabase(alias, dsn string) (*sql.DB, error) {
	db := h.a.Settings.Databases[alias]
	if alias == conf.DefaultDatabaseAlias {
		db = h.a.Settings.DefaultDatabase()
	}
	driver, _ := conf.NormalizeDriver(db.Driver)
	return openPool(driver, dsn, db, connectionHook(&h.a.ConnectionCreated, alias))
}
