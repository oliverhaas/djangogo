package commands

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/migrations"
)

// sqlmigrateCommand prints the SQL of one migration without running it
// (Django's sqlmigrate).
type sqlmigrateCommand struct {
	app Host
}

func (*sqlmigrateCommand) Name() string { return "sqlmigrate" }
func (*sqlmigrateCommand) Help() string { return "Print the SQL statements of a migration" }

// CompleteArguments returns the labels of the installed apps for shell
// completion, as Django completes them for sqlmigrate.
func (c *sqlmigrateCommand) CompleteArguments() []string { return c.app.Apps().Labels() }

func (c *sqlmigrateCommand) Run(args []string) error {
	app := c.app
	fs := flag.NewFlagSet("sqlmigrate", flag.ContinueOnError)
	fs.SetOutput(app.Out())
	fs.Usage = func() {
		_, _ = fmt.Fprintln(app.Out(), "usage: sqlmigrate app_label migration_name [--backwards]")
		fs.PrintDefaults()
	}
	backwards := fs.Bool("backwards", false, "print the SQL that unapplies the migration")
	database := fs.String("database", conf.DefaultDatabaseAlias,
		"Nominates a database to create SQL for. Defaults to the \"default\" database.")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	// The dialect of the database decides how the SQL looks.
	db, err := commandDB(app, *database)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return commandError(2, "sqlmigrate takes an app label and a migration name")
	}

	ctx := c.app.Context()
	loader, err := migrations.NewLoader(ctx, app.Migrations(), db, app.Apps().Names())
	if err != nil {
		return err
	}
	// Keep squashed and replaced migrations side by side, so both can be shown.
	loader.ReplaceMigrations = false
	if err := loader.BuildGraph(ctx); err != nil {
		return err
	}
	label, name := pos[0], pos[1]
	if err := checkAppLabels(app, loader, []string{label}, 1); err != nil {
		return err
	}
	if !loader.HasMigrations(label) {
		return commandError(1, "App '%s' does not have migrations", label)
	}
	m, err := findMigration(loader, label, name, " Is it in INSTALLED_APPS?")
	if err != nil {
		return err
	}

	statements, err := loader.CollectSQL(ctx, db.Dialect(), []migrations.PlanStep{{Migration: m, Backwards: *backwards}})
	if err != nil {
		return err
	}
	if len(statements) == 0 {
		_, _ = fmt.Fprintln(app.Out(), "No operations found.")
		return nil
	}
	out := strings.Join(statements, "\n")
	// Both dialects roll back DDL, so an atomic migration runs in a
	// transaction.
	if !m.NonAtomic {
		out = "BEGIN;\n" + out + "\nCOMMIT;"
	}
	_, _ = fmt.Fprintln(app.Out(), out)
	return nil
}
