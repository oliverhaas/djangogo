package djangogo

import (
	"context"
	"fmt"
	"io"

	"github.com/oliverhaas/djangogo/apps"
	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// MigrateEvent is the argument of the PreMigrate and PostMigrate signals of
// an Application. Its fields are the keyword arguments of Django's
// pre_migrate and post_migrate signals, plus the database.
type MigrateEvent struct {
	// AppConfig is the app that the signal goes out for, Django's sender
	// and app_config. A receiver for one app compares its name.
	AppConfig apps.Config
	// Verbosity is the verbosity of the command.
	Verbosity int
	// Interactive is false when the command runs with --noinput.
	Interactive bool
	// Using is the alias of the database.
	Using string
	// DB is the database that the command works on.
	DB *orm.DB
	// Stdout is the output of the command.
	Stdout io.Writer
	// Plan is the plan of the migrate command, empty when nothing is left
	// to apply. Flush leaves it nil.
	Plan []migrations.PlanStep
	// State is the migration state: of the applied migrations before the
	// plan runs for PreMigrate, after it for PostMigrate (Django's apps).
	// Flush leaves it nil.
	State *migrations.ProjectState
}

// emitMigrateSignal sends sig once for every installed app with models, in
// the order of the installed apps, as Django's emit_pre_migrate_signal and
// emit_post_migrate_signal do. At verbosity 2 and more it first prints the
// app whose receivers run. phase is "pre" or "post". The first error of a
// receiver stops the signal.
func (a *Application) emitMigrateSignal(
	ctx context.Context, sig *dispatch.Signal[MigrateEvent], phase string, ev MigrateEvent,
) error {
	for _, cfg := range a.Apps.Configs() {
		if _, ok := cfg.(apps.ModelProvider); !ok {
			continue
		}
		if ev.Verbosity >= 2 {
			_, _ = fmt.Fprintf(ev.Stdout, "Running %s-migrate handlers for application %s\n", phase, apps.Label(cfg))
		}
		ev.AppConfig = cfg
		if err := sig.Send(ctx, ev); err != nil {
			return fmt.Errorf("djangogo: %s-migrate receiver: %w", phase, err)
		}
	}
	return nil
}
