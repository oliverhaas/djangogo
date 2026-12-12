// Package moreoperations holds an operation with the name of an operation of
// package custommigrationoperations, for the tests of the migration writer. It ports
// Django's tests/custom_migration_operations/more_operations.py.
package moreoperations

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
