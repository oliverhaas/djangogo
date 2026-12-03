package migrations

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// PlanStep is one step of a migration plan: a migration and the direction it
// runs in.
type PlanStep struct {
	Migration *Migration
	// Backwards is true when the migration is unapplied.
	Backwards bool
}

// Progress events reported by the Executor.
const (
	ApplyStart     = "apply_start"
	ApplySuccess   = "apply_success"
	UnapplyStart   = "unapply_start"
	UnapplySuccess = "unapply_success"
)

// Executor plans and runs migrations against a database, the counterpart of
// Django's MigrationExecutor. Every migration is applied or unapplied in its
// own transaction together with its record in the tracking table.
type Executor struct {
	// Loader holds the graph and the applied migrations. The executor keeps
	// its Applied map up to date while it runs.
	Loader *Loader
	// Recorder reads and writes the tracking table.
	Recorder *Recorder
	// Progress, when set, is called at the start and end of every step with
	// one of the progress events.
	Progress func(event string, m *Migration, fake bool)
	// FakeInitial records an initial migration whose tables and columns
	// exist already as applied without running it (Django's fake_initial).
	FakeInitial bool

	db *orm.DB
}

// NewExecutor loads the migrations of reg and the applied migrations of db.
// installedApps has the meaning it has for NewLoader.
func NewExecutor(ctx context.Context, db *orm.DB, reg *Registry, installedApps []string) (*Executor, error) {
	loader, err := NewLoader(ctx, reg, db, installedApps)
	if err != nil {
		return nil, err
	}
	return &Executor{Loader: loader, Recorder: NewRecorder(db), db: db}, nil
}

// MigrationPlan returns the steps that bring the database to the targets.
//
// A target with an empty Name means "unapply every migration of that app". A
// target that is applied is a backward target: the migrations after it in its
// app are unapplied, together with everything that depends on them. Any other
// target is applied with all its unapplied dependencies. With cleanStart the
// plan is made as if nothing was applied.
//
// A target that a squashed migration replaces is not in the graph. The loader
// then rebuilds the graph without squashed migrations, and the plan uses the
// replaced migrations.
func (x *Executor) MigrationPlan(targets []Key, cleanStart bool) ([]PlanStep, error) {
	applied := map[Key]bool{}
	if !cleanStart {
		for key := range x.Loader.Applied {
			applied[key] = true
		}
	}
	graph := x.Loader.Graph
	var plan []PlanStep
	unapply := func(from Key) error {
		steps, err := graph.BackwardsPlan(from)
		if err != nil {
			return err
		}
		for _, key := range steps {
			if applied[key] {
				plan = append(plan, PlanStep{Migration: graph.Migration(key), Backwards: true})
				delete(applied, key)
			}
		}
		return nil
	}
	for _, target := range targets {
		switch {
		case target.Name == "":
			for _, root := range graph.RootNodes(target.App) {
				if err := unapply(root); err != nil {
					return nil, err
				}
			}
		case x.Loader.ReplaceMigrations && !graph.Contains(target):
			x.Loader.ReplaceMigrations = false
			if err := x.Loader.buildGraph(); err != nil {
				return nil, err
			}
			return x.MigrationPlan(targets, cleanStart)
		case applied[target]:
			// Roll back through the next migrations of the same app only.
			// Going back to the target node itself could undo migrations of
			// other apps that do not need it.
			for _, child := range graph.Children(target) {
				if child.App != target.App {
					continue
				}
				if err := unapply(child); err != nil {
					return nil, err
				}
			}
		default:
			steps, err := graph.ForwardsPlan(target)
			if err != nil {
				return nil, err
			}
			for _, key := range steps {
				if !applied[key] {
					plan = append(plan, PlanStep{Migration: graph.Migration(key)})
					applied[key] = true
				}
			}
		}
	}
	return plan, nil
}

// fullPlan is the forward plan for an empty database: every migration, in
// dependency order.
func (x *Executor) fullPlan() ([]PlanStep, error) {
	return x.MigrationPlan(x.Loader.Graph.LeafNodes(), true)
}

// appliedState returns the state that the applied migrations produce.
func (x *Executor) appliedState(full []PlanStep) (*ProjectState, error) {
	state := NewProjectState()
	for _, step := range full {
		if _, ok := x.Loader.Applied[step.Migration.Key()]; ok {
			if err := step.Migration.MutateState(state); err != nil {
				return nil, err
			}
		}
	}
	return state, nil
}

// AppliedState returns the migration state that the applied migrations
// produce, the state before a plan runs (Django's _create_project_state with
// with_applied_migrations).
func (x *Executor) AppliedState() (*ProjectState, error) {
	full, err := x.fullPlan()
	if err != nil {
		return nil, err
	}
	return x.appliedState(full)
}

// Migrate brings the database to the targets and returns the resulting
// project state. With a nil plan it computes the plan from the targets;
// passing a plan lets the caller show it first. A plan that mixes forward and
// backward steps is rejected with an InvalidMigrationPlanError. With fake the
// migrations are only recorded, not run.
func (x *Executor) Migrate(ctx context.Context, targets []Key, plan []PlanStep, fake bool) (*ProjectState, error) {
	if plan == nil {
		var err error
		if plan, err = x.MigrationPlan(targets, false); err != nil {
			return nil, err
		}
	}
	full, err := x.fullPlan()
	if err != nil {
		return nil, err
	}
	if len(plan) == 0 {
		// The tracking table is created only when there is something to
		// record.
		exists, err := x.Recorder.HasTable(ctx)
		if err != nil {
			return nil, err
		}
		if exists {
			if err := x.checkReplacements(ctx); err != nil {
				return nil, err
			}
		}
		return x.appliedState(full)
	}
	if err := x.Recorder.EnsureSchema(ctx); err != nil {
		return nil, err
	}
	forwards, backwards := 0, 0
	for _, step := range plan {
		if step.Backwards {
			backwards++
		} else {
			forwards++
		}
	}
	var state *ProjectState
	switch {
	case forwards > 0 && backwards > 0:
		return nil, &InvalidMigrationPlanError{Plan: plan}
	case forwards > 0:
		state, err = x.migrateForwards(ctx, plan, full, fake)
	default:
		state, err = x.migrateBackwards(ctx, plan, full, fake)
	}
	if err != nil {
		return nil, err
	}
	return state, x.checkReplacements(ctx)
}

// checkReplacements records a squashed migration as applied when all the
// migrations it replaces are recorded. It runs after every migrate, so a
// squashed migration added to a project that applied all the migrations it
// replaces gets recorded without anything to apply.
func (x *Executor) checkReplacements(ctx context.Context) error {
	recorded, err := x.Recorder.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	for _, key := range x.Loader.Replacements() {
		if _, ok := recorded[key]; ok || !x.Loader.allReplacedApplied(key, recorded) {
			continue
		}
		if err := x.Recorder.RecordApplied(ctx, key); err != nil {
			return err
		}
		x.Loader.noteRecorded(key, true)
	}
	return nil
}

// record writes the row of the migration under key, after the rows of the
// migrations it replaces, or deletes them when forward is false. run is the
// transaction of the migration.
func (x *Executor) record(ctx context.Context, run sqlRunner, d orm.Dialect, key Key, forward bool) error {
	if m, ok := x.Loader.migrations[key]; ok {
		for _, replaced := range m.Replaces {
			if err := x.record(ctx, run, d, replaced, forward); err != nil {
				return err
			}
		}
	}
	if forward {
		return recordApplied(ctx, run, d, key)
	}
	return recordUnapplied(ctx, run, d, key)
}

// noteRecordedAll updates the applied migrations of the loader after record
// wrote or deleted the rows of key and of the migrations it replaces.
func (x *Executor) noteRecordedAll(key Key, forward bool) {
	if m, ok := x.Loader.migrations[key]; ok {
		for _, replaced := range m.Replaces {
			x.noteRecordedAll(replaced, forward)
		}
	}
	x.Loader.noteRecorded(key, forward)
}

// inPlan returns the set of migrations of a plan.
func inPlan(plan []PlanStep) map[Key]bool {
	set := make(map[Key]bool, len(plan))
	for _, step := range plan {
		set[step.Migration.Key()] = true
	}
	return set
}

// migrateForwards applies the planned migrations in the order of the full plan.
func (x *Executor) migrateForwards(ctx context.Context, plan, full []PlanStep, fake bool) (*ProjectState, error) {
	state, err := x.appliedState(full)
	if err != nil {
		return nil, err
	}
	todo := inPlan(plan)
	for _, step := range full {
		if len(todo) == 0 {
			break
		}
		if !todo[step.Migration.Key()] {
			continue
		}
		if err := x.applyMigration(ctx, state, step.Migration, fake); err != nil {
			return nil, err
		}
		delete(todo, step.Migration.Key())
	}
	return state, nil
}

// migrateBackwards unapplies the planned migrations in plan order. The state
// before each of them is computed first, from the applied migrations only.
func (x *Executor) migrateBackwards(ctx context.Context, plan, full []PlanStep, fake bool) (*ProjectState, error) {
	todo := inPlan(plan)
	before := map[Key]*ProjectState{}
	state := NewProjectState()
	for _, step := range full {
		if len(todo) == 0 {
			break
		}
		key := step.Migration.Key()
		_, isApplied := x.Loader.Applied[key]
		switch {
		case todo[key]:
			before[key] = state
			state = state.Clone()
			if err := step.Migration.MutateState(state); err != nil {
				return nil, err
			}
			delete(todo, key)
		case isApplied:
			if err := step.Migration.MutateState(state); err != nil {
				return nil, err
			}
		}
	}
	for _, step := range plan {
		if err := x.unapplyMigration(ctx, before[step.Migration.Key()], step.Migration, fake); err != nil {
			return nil, err
		}
	}
	return x.appliedState(full)
}

// report calls the progress callback when one is set.
func (x *Executor) report(event string, m *Migration, fake bool) {
	if x.Progress != nil {
		x.Progress(event, m, fake)
	}
}

// applyMigration runs one migration forwards and records it, in one
// transaction unless the migration is non-atomic. state is advanced in place. With FakeInitial, an initial
// migration whose tables exist is faked.
func (x *Executor) applyMigration(ctx context.Context, state *ProjectState, m *Migration, fake bool) error {
	x.report(ApplyStart, m, fake)
	if !fake && x.FakeInitial {
		applied, err := x.detectSoftApplied(ctx, state, m)
		if err != nil {
			return err
		}
		fake = applied
	}
	if fake {
		if err := m.MutateState(state); err != nil {
			return err
		}
		if err := x.record(ctx, x.db.SQL(), x.db.Dialect(), m.Key(), true); err != nil {
			return err
		}
	} else {
		// Work on a copy, so a failed migration leaves the caller's state as
		// the database is.
		next := state.Clone()
		err := withSchemaEditor(ctx, x.db, !m.NonAtomic, func(e *SchemaEditor) error {
			if err := m.apply(ctx, next, e); err != nil {
				return err
			}
			return x.record(ctx, e.run, e.dialect, m.Key(), true)
		})
		if err != nil {
			return err
		}
		*state = *next
	}
	x.noteRecordedAll(m.Key(), true)
	x.report(ApplySuccess, m, fake)
	return nil
}

// detectSoftApplied reports whether the tables and columns that m creates
// exist already (Django's MigrationExecutor.detect_soft_applied). It is meant
// for initial migrations, so it looks only at CreateModel and AddField, and
// it reports false for a migration that is not initial and for one without
// such an operation. state is the project state before m.
func (x *Executor) detectSoftApplied(ctx context.Context, state *ProjectState, m *Migration) (bool, error) {
	// Bail if the migration is not initial, or, when it does not say, if
	// it is not the first one in its app.
	if m.NotInitial || !m.Initial && slices.ContainsFunc(m.Dependencies, func(k Key) bool { return k.App == m.App }) {
		return false, nil
	}
	after := state.Clone()
	if err := m.MutateState(after); err != nil {
		return false, err
	}
	fold := func(name string) string { return name }
	if x.db.Features().IgnoresTableNameCase {
		fold = strings.ToLower
	}
	names, err := x.db.TableNames(ctx)
	if err != nil {
		return false, err
	}
	tables := make(map[string]bool, len(names))
	for _, name := range names {
		tables[fold(name)] = true
	}
	// skip reports a model whose table is not looked for: an unmanaged one
	// and one the routers keep off the database.
	skip := func(ms *ModelState) bool {
		return ms.Unmanaged ||
			!x.db.Router().AllowMigrate(x.db.Alias(), m.App, orm.Hints{"model_name": lowerName(ms.Name)})
	}
	found := false
	for _, op := range m.Operations {
		switch op := op.(type) {
		case CreateModel:
			ms, err := after.mustModel(m.App, op.Name)
			if err != nil {
				return false, err
			}
			if skip(ms) {
				continue
			}
			if !tables[fold(ms.Table)] {
				return false, nil
			}
			found = true
		case AddField:
			ms, err := after.mustModel(m.App, op.Model)
			if err != nil {
				return false, err
			}
			if skip(ms) {
				continue
			}
			if op.Field.IsManyToMany() {
				// The field adds the table of its through model.
				through, err := throughTable(after, ms, op.Field)
				if err != nil {
					return false, err
				}
				if !tables[fold(through)] {
					return false, nil
				}
				found = true
				continue
			}
			columns, err := x.db.ColumnNames(ctx, ms.Table)
			if err != nil {
				return false, err
			}
			if !slices.ContainsFunc(columns, func(c string) bool { return fold(c) == fold(op.Field.Column) }) {
				return false, nil
			}
			found = true
		}
	}
	return found, nil
}

// throughTable returns the table of the through model of the many-to-many
// field f of owner: the table of its explicit through model, or the one of
// the auto-created one.
func throughTable(state *ProjectState, owner *ModelState, f FieldState) (string, error) {
	if f.RelThrough != "" {
		through, ok := state.Models[f.RelThrough]
		if !ok {
			return "", fmt.Errorf("migrations: field %s has the through model %s, which is not in the migration state",
				f.Name, f.RelThrough)
		}
		return through.Table, nil
	}
	through, err := autoThroughModelState(state, owner, f)
	if err != nil {
		return "", err
	}
	return through.Table, nil
}

// unapplyMigration runs one migration backwards and removes its record, in
// one transaction unless the migration is non-atomic. state is the state
// before the migration.
func (x *Executor) unapplyMigration(ctx context.Context, state *ProjectState, m *Migration, fake bool) error {
	x.report(UnapplyStart, m, fake)
	if fake {
		if err := x.record(ctx, x.db.SQL(), x.db.Dialect(), m.Key(), false); err != nil {
			return err
		}
	} else {
		err := withSchemaEditor(ctx, x.db, !m.NonAtomic, func(e *SchemaEditor) error {
			if err := m.unapply(ctx, state, e); err != nil {
				return err
			}
			return x.record(ctx, e.run, e.dialect, m.Key(), false)
		})
		if err != nil {
			return err
		}
	}
	x.noteRecordedAll(m.Key(), false)
	x.report(UnapplySuccess, m, fake)
	return nil
}

// Apply registers migs in a fresh registry and applies every unapplied one,
// in dependency order. It returns the applied migrations as "app.name". It is
// a shortcut for tests and scripts; the migrate command uses an Executor.
func Apply(ctx context.Context, db *orm.DB, migs []Migration) ([]string, error) {
	reg := NewRegistry()
	for _, m := range migs {
		reg.Add(m)
	}
	x, err := NewExecutor(ctx, db, reg, nil)
	if err != nil {
		return nil, err
	}
	if err := x.Loader.CheckConsistentHistory(); err != nil {
		return nil, err
	}
	var done []string
	x.Progress = func(event string, m *Migration, _ bool) {
		if event == ApplySuccess {
			done = append(done, m.String())
		}
	}
	if _, err := x.Migrate(ctx, x.Loader.Graph.LeafNodes(), nil, false); err != nil {
		return done, err
	}
	return done, nil
}
