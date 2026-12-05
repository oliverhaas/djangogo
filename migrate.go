package djangogo

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// errNoDatabase is returned by the commands that need a database.
var errNoDatabase = errors.New("djangogo: no database configured (set Settings.Database.DSN)")

// parseInterleaved parses args with fs and returns the positional arguments.
// The flag package stops at the first positional argument; Django's commands
// accept options after it ("migrate blog --plan"), so parsing resumes behind
// each one. Everything after "--" is positional.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, rest = args[:i], args[i+1:]
	}
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return append(positional, rest...), nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// commandError builds an error whose message is shown to the user as it is.
func commandError(code int, format string, args ...any) error {
	return &migrations.CommandError{Message: fmt.Sprintf(format, args...), Code: code}
}

// checkAppLabels returns Django's error for the labels that name no app. An
// app counts as known when it has migrations or an installed app has the
// label; the error for a label that is the name of an app suggests its label.
// code is the exit status Django uses in the calling command.
func (a *Application) checkAppLabels(loader *migrations.Loader, labels []string, code int) error {
	var bad []string
	for _, label := range labels {
		if loader.HasMigrations(label) {
			continue
		}
		if _, err := a.Apps.ByLabel(label); err != nil {
			bad = append(bad, err.Error())
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return commandError(code, "%s", strings.Join(bad, "\n"))
}

// conflictError returns Django's error for apps with more than one leaf
// migration, or nil when there is none. prog is the program name the hint
// names in place of "python manage.py".
func conflictError(conflicts map[string][]string, prog string) error {
	if len(conflicts) == 0 {
		return nil
	}
	apps := make([]string, 0, len(conflicts))
	for app := range conflicts {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	parts := make([]string, len(apps))
	for i, app := range apps {
		parts[i] = fmt.Sprintf("%s in %s", strings.Join(conflicts[app], ", "), app)
	}
	return commandError(1, "Conflicting migrations detected; multiple leaf nodes in the migration graph: (%s).\n"+
		"To fix them run '%s makemigrations --merge'", strings.Join(parts, "; "), prog)
}

// findMigration resolves a migration name prefix with Django's error
// messages. notFoundHint is appended to the message for an unknown name.
func findMigration(loader *migrations.Loader, app, prefix, notFoundHint string) (*migrations.Migration, error) {
	m, err := loader.MigrationByPrefix(app, prefix)
	var ambiguous *migrations.AmbiguityError
	switch {
	case errors.As(err, &ambiguous):
		return nil, commandError(1, "More than one migration matches '%s' in app '%s'. Please be more specific.", prefix, app)
	case errors.Is(err, migrations.ErrMigrationNotFound):
		return nil, commandError(1, "Cannot find a migration matching '%s' from app '%s'.%s", prefix, app, notFoundHint)
	case err != nil:
		return nil, err
	}
	return m, nil
}

// newAutodetector returns the autodetector that leads from the state of the
// migrations to the state of the registered models: the one of the
// Autodetector hook, or migrations.NewAutodetector without it.
func (a *Application) newAutodetector(loader *migrations.Loader, q migrations.Questioner) (migrations.ChangeDetector, error) {
	from, err := loader.ProjectState(nil, true)
	if err != nil {
		return nil, err
	}
	to := migrations.StateFromRegistry(a.Models)
	if a.Autodetector != nil {
		return a.Autodetector(from, to, q), nil
	}
	return migrations.NewAutodetector(from, to, q), nil
}

// pendingModelChanges returns the sorted apps whose models differ from the
// state the migrations produce.
func (a *Application) pendingModelChanges(loader *migrations.Loader) ([]string, error) {
	if a.Models == nil {
		return nil, nil
	}
	detector, err := a.newAutodetector(loader, nil)
	if err != nil {
		return nil, err
	}
	changes, err := detector.Changes(loader.Graph, nil, "")
	if err != nil {
		return nil, err
	}
	apps := make([]string, 0, len(changes))
	for app := range changes {
		apps = append(apps, app)
	}
	sort.Strings(apps)
	return apps, nil
}

// migrateCommand brings the database to the latest migrations, or forwards
// or backwards to a named one (Django's migrate).
type migrateCommand struct {
	app            *Application
	database       string
	fake           bool
	fakeInitial    bool
	showPlan       bool
	runSyncdb      bool
	checkUnapplied bool
	prune          bool
	noInput        bool
	verbosity      verbosityValue
}

// Name returns the command name.
func (*migrateCommand) Name() string { return "migrate" }

// Help returns the help text.
func (*migrateCommand) Help() string {
	return "Updates database schema. Manages both apps with migrations and those without."
}

// Usage names the positional arguments.
func (*migrateCommand) Usage() string { return "[app_label] [migration_name]" }

// Flags declares Django's options of migrate. It resets the values of an
// earlier run first.
func (c *migrateCommand) Flags(fs *flag.FlagSet) {
	*c = migrateCommand{app: c.app, verbosity: 1}
	const noInputHelp = "Tells Django to NOT prompt the user for input of any kind."
	fs.BoolVar(&c.noInput, "noinput", false, noInputHelp)
	fs.BoolVar(&c.noInput, "no-input", false, noInputHelp)
	fs.StringVar(&c.database, "database", conf.DefaultDatabaseAlias,
		`Nominates a database to synchronize. Defaults to the "default" database.`)
	fs.BoolVar(&c.fake, "fake", false, "Mark migrations as run without actually running them.")
	fs.BoolVar(&c.fakeInitial, "fake-initial", false,
		"Detect if tables already exist and fake-apply initial migrations if so. Make sure that the current "+
			"database schema matches your initial migration before using this flag. Django will only check for "+
			"an existing table name.")
	fs.BoolVar(&c.showPlan, "plan", false, "Shows a list of the migration actions that will be performed.")
	fs.BoolVar(&c.runSyncdb, "run-syncdb", false, "Creates tables for apps without migrations.")
	fs.BoolVar(&c.checkUnapplied, "check", false,
		"Exits with a non-zero status if unapplied migrations exist and does not actually apply migrations.")
	fs.BoolVar(&c.prune, "prune", false, "Delete nonexistent migrations from the django_migrations table.")
	c.verbosity.declare(fs)
}

// CheckDatabases returns the database that the system checks before migrate
// use: the one it migrates (Django's get_check_kwargs).
func (c *migrateCommand) CheckDatabases() []string { return []string{c.database} }

// Run brings the database to the targets that the app label and the
// migration name of pos give.
func (c *migrateCommand) Run(pos []string) error {
	app := c.app
	if len(pos) > 2 {
		return &manage.UsageError{Msg: "unrecognized arguments: " + strings.Join(pos[2:], " ")}
	}
	db, err := app.commandDB(c.database)
	if err != nil {
		return err
	}

	ctx := c.app.cmdContext()
	executor, err := migrations.NewExecutor(ctx, db, app.Migrations, app.Apps.Names())
	if err != nil {
		return err
	}
	loader := executor.Loader
	if err := loader.CheckConsistentHistory(); err != nil {
		return err
	}
	if err := conflictError(loader.DetectConflicts(), c.app.prog()); err != nil {
		return err
	}

	targets, err := c.targets(loader, pos, c.runSyncdb)
	if err != nil {
		return err
	}
	if c.prune {
		if len(pos) == 0 {
			return commandError(1, "Migrations can be pruned only when an app is specified.")
		}
		if err := c.pruneMigrations(ctx, executor, pos[0]); err != nil {
			return err
		}
	}
	plan, err := executor.MigrationPlan(targets, false)
	if err != nil {
		return err
	}
	// Django exits with status 1 and no message when --check finds
	// unapplied migrations; the error here names the reason.
	if c.showPlan {
		c.printPlan(plan)
		if c.checkUnapplied && len(plan) > 0 {
			return commandError(1, "There are unapplied migrations.")
		}
		return nil
	}
	if c.checkUnapplied {
		if len(plan) > 0 {
			return commandError(1, "There are unapplied migrations.")
		}
		return nil
	}
	if c.prune {
		return nil
	}

	// Ignore --run-syncdb when every app has migrations.
	var syncLabels []string
	syncLine := ""
	if unmigrated := loader.UnmigratedApps(); c.runSyncdb && len(unmigrated) > 0 {
		syncLabels = unmigrated
		syncLine = "  Synchronize unmigrated apps: " + strings.Join(unmigrated, ", ")
		if len(pos) > 0 {
			syncLabels = pos[:1]
			syncLine = "  Synchronize unmigrated app: " + pos[0]
		}
	}
	if c.verbosity >= 1 {
		c.printTargets(targets, len(pos) == 2, syncLine)
	}

	preState, err := executor.AppliedState()
	if err != nil {
		return err
	}
	event := MigrateEvent{
		Verbosity: int(c.verbosity), Interactive: !c.noInput, Using: c.database, DB: db,
		Stdout: app.out(), Plan: plan, State: preState,
	}
	if err := app.emitMigrateSignal(ctx, &app.PreMigrate, "pre", event); err != nil {
		return err
	}

	if len(syncLabels) > 0 {
		c.info("Synchronizing apps without migrations:")
		if err := c.syncApps(ctx, db, syncLabels); err != nil {
			return err
		}
	}
	c.info("Running migrations:")
	if len(plan) == 0 && c.verbosity >= 1 {
		c.println("  No migrations to apply.")
		pending, err := app.pendingModelChanges(loader)
		if err != nil {
			return err
		}
		// The apps that --run-syncdb synchronized go without migrations.
		pending = slices.DeleteFunc(pending, func(label string) bool { return slices.Contains(syncLabels, label) })
		if len(pending) > 0 {
			quoted := make([]string, len(pending))
			for i, label := range pending {
				quoted[i] = "'" + label + "'"
			}
			c.println("  Your models in app(s): " + strings.Join(quoted, ", ") +
				" have changes that are not yet reflected in a migration, and so won't be applied.")
			prog := c.app.prog()
			c.println("  Run '" + prog + " makemigrations' to make new migrations, and then re-run '" +
				prog + " migrate' to apply them.")
		}
	}

	open := false
	var start time.Time
	executor.Progress = func(event string, m *migrations.Migration, faked bool) {
		if c.verbosity < 1 {
			return
		}
		switch event {
		case migrations.ApplyStart:
			start = time.Now()
			_, _ = fmt.Fprintf(app.Out, "  Applying %s...", m)
			open = true
		case migrations.UnapplyStart:
			start = time.Now()
			_, _ = fmt.Fprintf(app.Out, "  Unapplying %s...", m)
			open = true
		case migrations.ApplySuccess, migrations.UnapplySuccess:
			// Verbosity 2 and more show how long the step took.
			elapsed := ""
			if c.verbosity > 1 {
				elapsed = fmt.Sprintf(" (%.3fs)", time.Since(start).Seconds())
			}
			if faked {
				c.println(" FAKED" + elapsed)
			} else {
				c.println(" OK" + elapsed)
			}
			open = false
		}
	}
	// Migrate also runs without a plan: it records the squashed migrations
	// whose replaced migrations are all applied.
	executor.FakeInitial = c.fakeInitial
	postState, err := executor.Migrate(ctx, targets, plan, c.fake && len(plan) > 0)
	if err != nil {
		if open {
			// End the "Applying ..." line the failed step left open.
			c.println("")
		}
		return err
	}
	event.State = postState
	return app.emitMigrateSignal(ctx, &app.PostMigrate, "post", event)
}

// println writes one line to the command output.
func (c *migrateCommand) println(line string) {
	_, _ = fmt.Fprintln(c.app.Out, line)
}

// info writes one line to the command output at verbosity 1 and more.
func (c *migrateCommand) info(line string) {
	if c.verbosity >= 1 {
		c.println(line)
	}
}

// targets turns the positional arguments into migration targets: all leaf
// migrations, the leaves of one app, one named migration, or "zero" for an
// app without any applied migration. With syncdb, the app has to be one
// without migrations instead.
func (c *migrateCommand) targets(loader *migrations.Loader, pos []string, syncdb bool) ([]migrations.Key, error) {
	if len(pos) == 0 {
		return loader.Graph.LeafNodes(), nil
	}
	label := pos[0]
	if err := c.app.checkAppLabels(loader, []string{label}, 1); err != nil {
		return nil, err
	}
	switch {
	case syncdb && loader.HasMigrations(label):
		return nil, commandError(1, "Can't use run_syncdb with app '%s' as it has migrations.", label)
	case !syncdb && !loader.HasMigrations(label):
		return nil, commandError(1, "App '%s' does not have migrations.", label)
	}
	if len(pos) == 1 {
		return loader.Graph.LeafNodes(label), nil
	}
	if pos[1] == "zero" {
		return []migrations.Key{{App: label}}, nil
	}
	m, err := findMigration(loader, label, pos[1], "")
	if err != nil {
		return nil, err
	}
	// A partly applied squashed migration is not in the graph. Its last
	// replaced migration stands in for it.
	if !loader.Graph.Contains(m.Key()) {
		if squashed, ok := loader.Replacement(m.Key()); ok {
			return []migrations.Key{squashed.Replaces[len(squashed.Replaces)-1]}, nil
		}
	}
	return []migrations.Key{m.Key()}, nil
}

// pruneMigrations deletes the rows of the tracking table that name migrations
// of app that no longer exist, such as the migrations a squashed migration
// replaced. It refuses while a squashed migration still lists one of them in
// Replaces, since that one could then not be recorded as applied.
func (c *migrateCommand) pruneMigrations(ctx context.Context, executor *migrations.Executor, app string) error {
	loader := executor.Loader
	c.info("Pruning migrations:")
	var gone []migrations.Key
	for key := range loader.Applied {
		if _, ok := loader.Migration(key); !ok && key.App == app {
			gone = append(gone, key)
		}
	}
	slices.SortFunc(gone, func(a, b migrations.Key) int { return strings.Compare(a.Name, b.Name) })
	var blocking []migrations.Key
	for _, key := range loader.Replacements() {
		squashed, _ := loader.Replacement(key)
		if slices.ContainsFunc(squashed.Replaces, func(k migrations.Key) bool { return slices.Contains(gone, k) }) {
			blocking = append(blocking, key)
		}
	}
	switch {
	case len(blocking) > 0:
		c.println("  Cannot use --prune because the following squashed migrations have their 'replaces' " +
			"attributes and may not be recorded as applied:")
		for _, key := range blocking {
			c.println("    " + key.String())
		}
		c.println("  Re-run '" + c.app.prog() + " migrate' if they are not marked as applied, and remove " +
			"'replaces' attributes in their Migration classes.")
	case len(gone) == 0:
		c.info("  No migrations to prune.")
	default:
		for _, key := range gone {
			if c.verbosity > 0 {
				_, _ = fmt.Fprintf(c.app.Out, "  Pruning %s", key)
			}
			if err := executor.Recorder.RecordUnapplied(ctx, key); err != nil {
				c.info("")
				return err
			}
			c.info(" OK")
		}
	}
	return nil
}

// syncApps creates the tables of the apps with the labels, as the syncdb
// phase of Django's migrate does: the tables of their managed concrete
// models that the routers keep on db and that do not exist yet, in one
// transaction.
func (c *migrateCommand) syncApps(ctx context.Context, db *orm.DB, labels []string) error {
	tables, err := db.TableNames(ctx)
	if err != nil {
		return err
	}
	var models []*orm.Model
	if c.app.Models != nil {
		for _, m := range c.app.Models.Models() {
			if slices.Contains(labels, m.App()) && !m.AutoCreated() && !slices.Contains(tables, m.Table()) &&
				db.Router().AllowMigrateModel(db.Alias(), m) {
				models = append(models, m)
			}
		}
	}
	c.info("  Creating tables...")
	return db.Atomic(ctx, func(ctx context.Context) error {
		var create []*orm.Model
		for _, m := range models {
			// A proxy, an unmanaged and a swapped out model get no table,
			// and neither does a model that the database does not fit.
			if !m.CanMigrate(db.Dialect()) {
				continue
			}
			if c.verbosity >= 3 {
				c.println(fmt.Sprintf("    Processing %s.%s model", m.App(), m.Name()))
			}
			c.info("    Creating table " + m.Table())
			create = append(create, m)
		}
		if err := db.CreateTables(ctx, create...); err != nil {
			return err
		}
		c.info("    Running deferred SQL...")
		return nil
	})
}

// printTargets prints the "Operations to perform" block, which starts with
// syncLine unless it is empty.
func (c *migrateCommand) printTargets(targets []migrations.Key, named bool, syncLine string) {
	c.println("Operations to perform:")
	if syncLine != "" {
		c.println(syncLine)
	}
	switch {
	case !named:
		set := map[string]bool{}
		for _, t := range targets {
			set[t.App] = true
		}
		apps := make([]string, 0, len(set))
		for app := range set {
			apps = append(apps, app)
		}
		sort.Strings(apps)
		list := strings.Join(apps, ", ")
		if list == "" {
			list = "(none)"
		}
		c.println("  Apply all migrations: " + list)
	case targets[0].Name == "":
		c.println("  Unapply all migrations: " + targets[0].App)
	default:
		c.println(fmt.Sprintf("  Target specific migration: %s, from %s", targets[0].Name, targets[0].App))
	}
}

// printPlan prints what migrate --plan shows: every migration of the plan
// with its operations.
func (c *migrateCommand) printPlan(plan []migrations.PlanStep) {
	c.println("Planned operations:")
	if len(plan) == 0 {
		c.println("  No planned migration operations.")
		return
	}
	for _, step := range plan {
		c.println(step.Migration.String())
		for _, op := range step.Migration.Operations {
			message, _ := migrations.DescribeStep(op, step.Backwards)
			c.println("    " + message)
		}
	}
}
