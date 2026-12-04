package contenttypes

import (
	"context"
	"errors"
	"strings"

	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// RenameContentType is the migration operation that renames the content type
// of a model that a RenameModel operation renames, so that the content type
// keeps its id and the rows that point to it, such as permissions. It is
// Django's RenameContentType. InjectRenameOperations puts it into a
// migration plan; migration files do not hold it.
//
// The operation changes no migration state. It does nothing on a database
// whose routers keep the ContentType model off it, and nothing when no
// content type has the old name. When a content type with the new name
// exists already, the old one keeps its name: remove_stale_contenttypes then
// asks what to do with it.
type RenameContentType struct {
	// AppLabel is the app label of the model.
	AppLabel string
	// OldModel is the lowercased old name of the model.
	OldModel string
	// NewModel is the lowercased new name of the model.
	NewModel string
}

// StateForwards changes nothing.
func (RenameContentType) StateForwards(string, *migrations.ProjectState) error { return nil }

// DatabaseForwards gives the content type of OldModel the name NewModel.
func (o RenameContentType) DatabaseForwards(
	ctx context.Context, app string, e *migrations.SchemaEditor, from, to *migrations.ProjectState,
) error {
	return o.runGo().DatabaseForwards(ctx, app, e, from, to)
}

// DatabaseBackwards gives the content type of NewModel the name OldModel.
func (o RenameContentType) DatabaseBackwards(
	ctx context.Context, app string, e *migrations.SchemaEditor, from, to *migrations.ProjectState,
) error {
	return o.runGo().DatabaseBackwards(ctx, app, e, from, to)
}

// Describe returns the description of a RunGo operation, as Django's
// RenameContentType is a RunPython operation.
func (RenameContentType) Describe() string { return migrations.RunGo{}.Describe() }

// ReducesToSQL reports false: the operation runs Go code.
func (RenameContentType) ReducesToSQL() bool { return false }

// Category marks the operation as Go code.
func (RenameContentType) Category() migrations.Category { return migrations.CategoryGo }

// runGo returns the RunGo operation that does the work, so that the routers
// decide about the app as they do for RunGo.
func (o RenameContentType) runGo() migrations.RunGo {
	return migrations.RunGo{
		Forward: func(ctx context.Context, db *orm.DB, _ *migrations.ProjectState) error {
			return o.rename(ctx, db, o.OldModel, o.NewModel)
		},
		Reverse: func(ctx context.Context, db *orm.DB, _ *migrations.ProjectState) error {
			return o.rename(ctx, db, o.NewModel, o.OldModel)
		},
	}
}

// rename gives the content type of oldModel the name newModel on db, the
// database of the migration (Django's _rename).
func (o RenameContentType) rename(ctx context.Context, db *orm.DB, oldModel, newModel string) error {
	m, ok := db.Registry().ModelOf(&ContentType{})
	if !ok || !db.Router().AllowMigrateModel(db.Alias(), m) {
		return nil
	}
	ct, err := GetByNaturalKey(ctx, db, o.AppLabel, oldModel)
	if errors.Is(err, orm.ErrDoesNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	ct.Model = newModel
	err = db.Atomic(ctx, func(ctx context.Context) error {
		return orm.Query[ContentType](db).Save(ctx, &ct, orm.UpdateFields("model"))
	})
	if errors.Is(err, orm.ErrIntegrity) {
		// A stale content type has the new name. The old one keeps its
		// name, and remove_stale_contenttypes asks what to do next.
		return nil
	}
	if err != nil {
		return err
	}
	// The lookup cached the renamed row under its old name.
	ClearCache(db)
	return nil
}

// InjectRenameOperations puts a RenameContentType operation after every
// RenameModel operation of the migrations of plan, Django's
// inject_rename_contenttypes_operations. The migrate command of djangogo
// calls it on PreMigrate for the database db of the command. It changes the
// migrations of the plan, which the loader of the command holds, and not the
// migrations of the registry.
//
// available reports whether the table of ContentType exists before the plan
// runs. From a forward step of contenttypes.0001_initial on it exists; at a
// backward step of that migration the walk ends. Nothing changes on a
// database whose routers keep the ContentType model off it.
func InjectRenameOperations(db *orm.DB, plan []migrations.PlanStep, available bool) {
	m, ok := db.Registry().ModelOf(&ContentType{})
	if !ok || !db.Router().AllowMigrateModel(db.Alias(), m) {
		return
	}
	initial := migrations.Key{App: App{}.Name(), Name: "0001_initial"}
	for _, step := range plan {
		mig := step.Migration
		if mig.Key() == initial {
			// The table is gone after this step, or exists from here on.
			if step.Backwards {
				break
			}
			available = true
			continue
		}
		if !available {
			continue
		}
		mig.Operations = withRenameContentTypes(mig.App, mig.Operations)
	}
}

// withRenameContentTypes returns ops with a RenameContentType after every
// RenameModel. It returns ops itself when there is none, and a new slice
// otherwise, as ops shares its array with the migration of the registry.
func withRenameContentTypes(app string, ops []migrations.Operation) []migrations.Operation {
	var out []migrations.Operation
	for i, op := range ops {
		rename, ok := op.(migrations.RenameModel)
		if !ok {
			if out != nil {
				out = append(out, op)
			}
			continue
		}
		if out == nil {
			out = make([]migrations.Operation, 0, len(ops)+1)
			out = append(out, ops[:i]...)
		}
		out = append(out, op, RenameContentType{
			AppLabel: app,
			OldModel: strings.ToLower(rename.OldName),
			NewModel: strings.ToLower(rename.NewName),
		})
	}
	if out == nil {
		return ops
	}
	return out
}
