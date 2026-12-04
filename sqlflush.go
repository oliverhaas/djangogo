package djangogo

import (
	"flag"
	"fmt"
	"strings"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
)

// sqlflushCommand prints the SQL statements that flush runs (Django's
// sqlflush).
type sqlflushCommand struct {
	app       *Application
	database  string
	verbosity verbosityValue
}

// Name returns "sqlflush".
func (*sqlflushCommand) Name() string { return "sqlflush" }

// Help returns Django's help text of the command.
func (*sqlflushCommand) Help() string {
	return "Returns a list of the SQL statements required to return all tables in " +
		"the database to the state they were in just after they were installed."
}

// Flags declares Django's options of sqlflush. It resets the values of an
// earlier run first.
func (c *sqlflushCommand) Flags(fs *flag.FlagSet) {
	*c = sqlflushCommand{app: c.app, database: conf.DefaultDatabaseAlias, verbosity: 1}
	fs.StringVar(&c.database, "database", conf.DefaultDatabaseAlias,
		"Nominates a database to print the SQL for. Defaults to the \"default\" database.")
	c.verbosity.declare(fs)
}

// Run prints the statements inside a transaction, or reports that the
// database has no tables of the installed models.
func (c *sqlflushCommand) Run(_ []string) error {
	a := c.app
	db, err := a.commandDB(c.database)
	if err != nil {
		return err
	}
	tables, err := existingModelTables(a.cmdContext(), a.Models, db)
	if err != nil {
		return err
	}
	statements := db.SQLFlush(tables, true)
	if len(statements) == 0 {
		if c.verbosity >= 1 {
			_, _ = fmt.Fprintln(a.errOut(), "No tables found.")
		}
		return nil
	}
	_, _ = fmt.Fprintf(a.out(), "BEGIN;\n%s\nCOMMIT;\n", strings.Join(statements, "\n"))
	return nil
}

// sqlsequenceresetCommand prints the SQL statements that reset the sequences
// of the auto primary keys of apps (Django's sqlsequencereset).
type sqlsequenceresetCommand struct {
	app       *Application
	database  string
	verbosity verbosityValue
}

// Name returns "sqlsequencereset".
func (*sqlsequenceresetCommand) Name() string { return "sqlsequencereset" }

// Help returns Django's help text of the command.
func (*sqlsequenceresetCommand) Help() string {
	return "Prints the SQL statements for resetting sequences for the given app name(s)."
}

// Usage names the positional arguments.
func (*sqlsequenceresetCommand) Usage() string { return "app_label [app_label ...]" }

// CompleteArguments returns the labels of the installed apps for shell
// completion, as Django completes them for sqlsequencereset.
func (c *sqlsequenceresetCommand) CompleteArguments() []string { return c.app.Apps.Labels() }

// Flags declares Django's options of sqlsequencereset. It resets the values
// of an earlier run first.
func (c *sqlsequenceresetCommand) Flags(fs *flag.FlagSet) {
	*c = sqlsequenceresetCommand{app: c.app, database: conf.DefaultDatabaseAlias, verbosity: 1}
	fs.StringVar(&c.database, "database", conf.DefaultDatabaseAlias,
		"Nominates a database to print the SQL for. Defaults to the \"default\" database.")
	c.verbosity.declare(fs)
}

// Run prints the statements of the apps inside a transaction, as Django's
// AppCommand joins the output of each app.
func (c *sqlsequenceresetCommand) Run(labels []string) error {
	a := c.app
	db, err := a.commandDB(c.database)
	if err != nil {
		return err
	}
	if len(labels) == 0 {
		return &manage.UsageError{Msg: "Enter at least one application label."}
	}
	for _, label := range labels {
		if _, err := a.Apps.ByLabel(label); err != nil {
			// Go: Django formats "%s. Are you sure", which doubles the
			// period that ends the error of the lookup.
			return manage.Errorf("%s Are you sure your INSTALLED_APPS setting is correct?", err)
		}
	}
	var output []string
	for _, label := range labels {
		// Go: an app has no models module, so an app without models reports
		// "No sequences found." as Django's app with an empty models module
		// does, where Django skips an app without a models module.
		statements := db.SequenceResetSQL(appModelsWithThrough(a.Models, label)...)
		if len(statements) == 0 {
			if c.verbosity >= 1 {
				_, _ = fmt.Fprintln(a.errOut(), "No sequences found.")
			}
			continue
		}
		output = append(output, strings.Join(statements, "\n"))
	}
	if len(output) > 0 {
		_, _ = fmt.Fprintf(a.out(), "BEGIN;\n%s\nCOMMIT;\n", strings.Join(output, "\n"))
	}
	return nil
}

// appModelsWithThrough returns the concrete models of the app labeled label
// with the join models of their many-to-many fields that the registry
// created, as Django's get_models(include_auto_created=True). A proxy model is
// left out, since Django resets no sequence for it.
func appModelsWithThrough(reg *orm.Registry, label string) []*orm.Model {
	if reg == nil {
		return nil
	}
	var out []*orm.Model
	for _, m := range reg.AppModels(label) {
		if m.Proxy() {
			continue
		}
		out = append(out, m)
		for _, f := range m.ManyToMany() {
			if f.Rel != nil && f.Rel.Through != nil && f.Rel.AutoCreated {
				out = append(out, f.Rel.Through)
			}
		}
	}
	return out
}
