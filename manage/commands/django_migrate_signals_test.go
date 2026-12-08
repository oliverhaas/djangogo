package commands_test

import (
	"context"
	"io"
	"testing"

	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The migrate_signals app of Django's tests has a models module without
// models; its only model is the one of its custom migration.
const migrateSignalsApp = "migrate_signals"

// migrateSignalsMigrations is the custom_migrations module of Django's
// migrate_signals app.
//
// Ported from Django: tests/migrate_signals/custom_migrations/0001_initial.py
func migrateSignalsMigrations() []migrations.Migration {
	return []migrations.Migration{{
		App: migrateSignalsApp, Name: "0001_initial",
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Signal", Fields: []migrations.FieldState{idField}},
		},
	}}
}

// migrateReceiver is the port of Receiver: it counts the events that sig
// sends for the migrate_signals app and keeps the last one. The test
// disconnects it at its end.
type migrateReceiver struct {
	calls      int
	event      commands.MigrateEvent
	disconnect func()
}

// newMigrateReceiver connects a migrateReceiver to sig.
func newMigrateReceiver(t *testing.T, sig *dispatch.Signal[commands.MigrateEvent]) *migrateReceiver {
	t.Helper()
	r := &migrateReceiver{}
	r.disconnect = sig.Connect(func(_ context.Context, ev commands.MigrateEvent) error {
		if ev.AppConfig.Name() != migrateSignalsApp {
			return nil
		}
		r.calls++
		r.event = ev
		return nil
	})
	t.Cleanup(r.disconnect)
	return r
}

// stateLabels returns the labels of the models of a migration state, in the
// order of their creation.
func stateLabels(state *migrations.ProjectState) []string {
	return append([]string{}, state.Order...)
}

// assertMigrateEventArgs checks the arguments that the migrate command of
// both tests passes.
func assertMigrateEventArgs(t *testing.T, ev commands.MigrateEvent) {
	t.Helper()
	djangotest.AssertEqual(t, ev.AppConfig.Name(), migrateSignalsApp)
	djangotest.AssertEqual(t, ev.Verbosity, 0)
	djangotest.AssertEqual(t, ev.Interactive, false)
	djangotest.AssertEqual(t, ev.Using, "default")
	if ev.State == nil {
		t.Error("the event has no migration state")
	}
}

// Go: djangotest creates the test databases without the migrate command, so
// no signal goes out before a test runs.
//
// Ported from Django: tests/migrate_signals/tests.py::MigrateSignalTests.test_call_time
func TestMigrateSignalCallTime(t *testing.T) {
	t.Skip("djangotest creates the test databases without the migrate command")
}

// Go: the fields of MigrateEvent are Django's SIGNAL_ARGS and the database;
// the compiler checks the set.
//
// Ported from Django: tests/migrate_signals/tests.py::MigrateSignalTests.test_args
func TestMigrateSignalArgs(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil, djangotest.App(migrateSignalsApp))
		pre := newMigrateReceiver(t, &c.app.PreMigrate)
		post := newMigrateReceiver(t, &c.app.PostMigrate)
		c.out.Reset()
		c.out.WriteString("test_args")
		if err := c.app.Execute([]string{"migrate", "--database", "default", "--verbosity", "0", "--noinput"}); err != nil {
			t.Fatal(err)
		}

		for name, r := range map[string]*migrateReceiver{"pre_migrate": pre, "post_migrate": post} {
			t.Run(name, func(t *testing.T) {
				djangotest.AssertEqual(t, r.calls, 1)
				assertMigrateEventArgs(t, r.event)
				if r.event.Stdout != io.Writer(c.out) {
					t.Error("the event does not carry the output of the command")
				}
				assertIn(t, c.out.String(), "test_args")
				djangotest.AssertEqual(t, len(r.event.Plan), 0)
				if r.event.DB != db {
					t.Error("the event does not carry the database of the command")
				}
			})
		}
	})
}

// Ported from Django: tests/migrate_signals/tests.py::MigrateSignalTests.test_migrations_only
func TestMigrateSignalMigrationsOnly(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, migrateSignalsMigrations(), djangotest.App(migrateSignalsApp))
		migrate := make([]string, 0, 7)
		migrate = append(migrate, "migrate", "--database", "default", "--verbosity", "0", "--noinput")
		pre := newMigrateReceiver(t, &c.app.PreMigrate)
		post := newMigrateReceiver(t, &c.app.PostMigrate)
		c.call(migrate...)
		for _, r := range []*migrateReceiver{pre, post} {
			djangotest.AssertEqual(t, r.calls, 1)
			assertMigrateEventArgs(t, r.event)
			djangotest.AssertEqual(t, len(r.event.Plan), 1)
			if r.event.Plan[0].Migration == nil {
				t.Fatal("the plan step has no migration")
			}
			// The migration isn't applied backward.
			djangotest.AssertEqual(t, r.event.Plan[0].Backwards, false)
		}
		djangotest.AssertSequenceEqual(t, stateLabels(pre.event.State), []string{})
		djangotest.AssertSequenceEqual(t, stateLabels(post.event.State), []string{"migrate_signals.Signal"})

		// Migrating with an empty plan.
		pre.disconnect()
		post.disconnect()
		pre = newMigrateReceiver(t, &c.app.PreMigrate)
		post = newMigrateReceiver(t, &c.app.PostMigrate)
		c.call(migrate...)
		djangotest.AssertSequenceEqual(t, stateLabels(pre.event.State), []string{"migrate_signals.Signal"})
		djangotest.AssertSequenceEqual(t, stateLabels(post.event.State), []string{"migrate_signals.Signal"})

		// Migrating with an empty plan and --check doesn't emit signals.
		pre.disconnect()
		post.disconnect()
		pre = newMigrateReceiver(t, &c.app.PreMigrate)
		post = newMigrateReceiver(t, &c.app.PostMigrate)
		c.call(append(migrate, "--check")...)
		djangotest.AssertEqual(t, pre.calls, 0)
		djangotest.AssertEqual(t, post.calls, 0)
	})
}
