package migrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/oliverhaas/djangogo/orm"
)

// RunSQL runs raw SQL statements (Django's RunSQL).
//
// ReverseSQL holds the statements that undo SQL. With a nil ReverseSQL the
// operation is irreversible, and unapplying its migration fails. A non-nil
// empty ReverseSQL means that there is nothing to undo.
//
// The statements are executed as written. They are part of the migration
// source, so never build them from user input.
type RunSQL struct {
	SQL        []string
	ReverseSQL []string
	// Args holds the bind arguments of the statement at the same position in
	// SQL, Django's (sql, params) pairs. A missing or nil entry runs its
	// statement without arguments. Write the placeholders as "?": they are
	// rewritten to the dialect's, as orm.DB.Exec does.
	Args [][]any
	// ReverseArgs holds the bind arguments of the statements of ReverseSQL.
	ReverseArgs [][]any
	// StateOperations describe the effect of the SQL on the models, so later
	// migrations see the right state. They change the state only.
	StateOperations []Operation
	// Hints are passed to the AllowMigrate method of the database routers,
	// which decide whether the SQL runs on a database.
	Hints orm.Hints
	// Elidable marks the operation as safe to drop when migrations are
	// squashed.
	Elidable bool
}

// StateForwards applies the state operations.
func (o RunSQL) StateForwards(app string, state *ProjectState) error {
	for _, op := range o.StateOperations {
		if err := op.StateForwards(app, state); err != nil {
			return err
		}
	}
	return nil
}

// DatabaseForwards executes SQL when the database routers allow it.
func (o RunSQL) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, _, _ *ProjectState) error {
	if !e.allowMigrate(app, o.Hints) {
		return nil
	}
	return o.run(ctx, e, o.SQL, o.Args)
}

// DatabaseBackwards executes ReverseSQL when the database routers allow it.
func (o RunSQL) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, _, _ *ProjectState) error {
	if o.ReverseSQL == nil {
		return errors.New("migrations: you cannot reverse this operation")
	}
	if !e.allowMigrate(app, o.Hints) {
		return nil
	}
	return o.run(ctx, e, o.ReverseSQL, o.ReverseArgs)
}

// run executes the statements in order, each with its arguments. More
// argument lists than statements is a mistake in the migration, the
// counterpart of Django's "Expected a 2-tuple" error.
func (RunSQL) run(ctx context.Context, e *SchemaEditor, stmts []string, args [][]any) error {
	if len(args) > len(stmts) {
		return fmt.Errorf("migrations: RunSQL has %d argument lists for %d statements", len(args), len(stmts))
	}
	for i, s := range stmts {
		if s == "" {
			continue
		}
		var a []any
		if i < len(args) {
			a = args[i]
		}
		if len(a) > 0 && e.base != nil {
			s = e.base.Rebind(s)
		}
		if err := e.Execute(ctx, s, a...); err != nil {
			return err
		}
	}
	return nil
}

// Describe returns Django's description.
func (RunSQL) Describe() string { return "Raw SQL operation" }

// Reversible reports whether ReverseSQL is set.
func (o RunSQL) Reversible() bool { return o.ReverseSQL != nil }

// Category marks the operation as raw SQL.
func (RunSQL) Category() Category { return CategorySQL }

// GoFunc is the signature of a data migration function. db is bound to the
// transaction of the running migration: ORM queries through it and raw SQL
// through db.SQL() are committed or rolled back together with the migration.
// state is the project state at this point of the history. Work with the
// tables and columns state describes, not with the current Go models, which
// may be ahead of it.
type GoFunc func(ctx context.Context, db *orm.DB, state *ProjectState) error

// RunGo runs Go code inside a migration, the counterpart of Django's
// RunPython. Use it for data migrations.
//
// With a nil Reverse the operation is irreversible, and unapplying its
// migration fails. Set Reverse to Noop when there is nothing to undo.
type RunGo struct {
	Forward GoFunc
	Reverse GoFunc
	// Atomic runs the functions in a transaction of their own when the
	// migration is non-atomic, Django's RunPython(atomic=True). In an atomic
	// migration they run in its transaction anyway.
	Atomic bool
	// Hints are passed to the AllowMigrate method of the database routers,
	// which decide whether the code runs on a database.
	Hints orm.Hints
	// Elidable marks the operation as safe to drop when migrations are
	// squashed.
	Elidable bool
}

// Noop is a GoFunc that does nothing (Django's RunPython.noop).
func Noop(context.Context, *orm.DB, *ProjectState) error { return nil }

// StateForwards changes nothing: RunGo does not alter the schema.
func (RunGo) StateForwards(string, *ProjectState) error { return nil }

// DatabaseForwards calls Forward with the state before the operation when
// the database routers allow it.
func (o RunGo) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	if o.Forward == nil {
		return errors.New("migrations: RunGo requires a Forward function")
	}
	if !e.allowMigrate(app, o.Hints) {
		return nil
	}
	db, err := e.DB()
	if err != nil {
		return err
	}
	return o.Forward(ctx, db, from)
}

// DatabaseBackwards calls Reverse with the state after the operation when
// the database routers allow it.
func (o RunGo) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	if o.Reverse == nil {
		return errors.New("migrations: you cannot reverse this operation")
	}
	if !e.allowMigrate(app, o.Hints) {
		return nil
	}
	db, err := e.DB()
	if err != nil {
		return err
	}
	return o.Reverse(ctx, db, from)
}

// Describe returns the description. Django says "Raw Python operation".
func (RunGo) Describe() string { return "Raw Go operation" }

// Reversible reports whether Reverse is set.
func (o RunGo) Reversible() bool { return o.Reverse != nil }

// ReducesToSQL reports false: Go code cannot be shown as SQL.
func (RunGo) ReducesToSQL() bool { return false }

// Category marks the operation as Go code.
func (RunGo) Category() Category { return CategoryGo }
