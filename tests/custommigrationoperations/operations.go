// Package custommigrationoperations holds migration operations of a package other than
// migrations, for the tests of the migration writer. It ports Django's
// tests/custom_migration_operations/operations.py.
package custommigrationoperations

import (
	"context"

	"github.com/oliverhaas/djangogo/migrations"
)

// TestOperation is an operation without fields that changes nothing.
type TestOperation struct{}

// StateForwards changes nothing.
func (TestOperation) StateForwards(string, *migrations.ProjectState) error { return nil }

// DatabaseForwards changes nothing.
func (TestOperation) DatabaseForwards(context.Context, string, *migrations.SchemaEditor, *migrations.ProjectState, *migrations.ProjectState) error {
	return nil
}

// DatabaseBackwards changes nothing.
func (TestOperation) DatabaseBackwards(context.Context, string, *migrations.SchemaEditor, *migrations.ProjectState, *migrations.ProjectState) error {
	return nil
}

// Describe returns the name of the operation.
func (TestOperation) Describe() string { return "Test operation" }

// CreateModel has the name of an operation of the migrations package.
type CreateModel struct {
	TestOperation
}

// ArgsOperation has two fields that Django passes as positional arguments.
type ArgsOperation struct {
	TestOperation
	Arg1, Arg2 any
}

// KwargsOperation has two fields that Django passes as keyword arguments.
type KwargsOperation struct {
	TestOperation
	Kwarg1, Kwarg2 any
}

// ArgsKwargsOperation has the fields of ArgsOperation and KwargsOperation.
type ArgsKwargsOperation struct {
	TestOperation
	Arg1, Arg2     any
	Kwarg1, Kwarg2 any
}

// ExpandArgsOperation has a list field, which Django writes one element per
// line (serialization_expand_args).
type ExpandArgsOperation struct {
	TestOperation
	Arg []any
}

// Mode is a named string type, which a literal in an interface converts to.
type Mode string

// TypedOperation has fields of declared types, of the values the migration
// state holds and of collections.
type TypedOperation struct {
	TestOperation
	Name       string
	Count      int64
	Ratio      float64
	Small      float32
	Mode       Mode
	Any        any
	Names      []string
	Options    map[string]any
	Field      migrations.FieldState
	Operations []migrations.Operation
	Next       *ArgsOperation
}

// HiddenOperation has an unexported field, which a literal of another
// package cannot set.
type HiddenOperation struct {
	TestOperation
	Visible string
	hidden  string
}

// NewHiddenOperation returns a HiddenOperation with both fields set.
func NewHiddenOperation(visible, hidden string) HiddenOperation {
	return HiddenOperation{Visible: visible, hidden: hidden}
}
