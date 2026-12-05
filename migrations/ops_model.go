package migrations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/orm"
)

// CreateModel creates a model's table, with its indexes and unique-together
// sets.
type CreateModel struct {
	// Name is the Go type name of the model.
	Name string
	// Table is the database table; empty means "<app>_<name>" in lowercase.
	Table          string
	Fields         []FieldState
	Indexes        []Index
	UniqueTogether [][]string
	// Constraints holds the check and unique constraints of the model.
	Constraints []orm.Constraint
	// Unmanaged records a model whose table the database owns
	// (Meta.Unmanaged): the operation adds it to the state and creates no
	// table.
	Unmanaged bool
	// TableComment is the comment of the table (Meta.TableComment).
	TableComment string
	// DBTablespace is the tablespace of the table (Meta.DBTablespace,
	// Django's db_tablespace option), or "" for the default tablespace of
	// the models of the database.
	DBTablespace string
	// OrderWithRespectTo is the Go name of the field that
	// Meta.OrderWithRespectTo names, or "". Fields then hold the field of
	// type orm.OrderWrt.
	OrderWithRespectTo string
	// RequiredDBFeatures and RequiredDBVendor are the options of the model
	// (Meta.RequiredDBFeatures and Meta.RequiredDBVendor): a database
	// without the features, or of another backend, gets no table.
	RequiredDBFeatures []orm.Feature
	RequiredDBVendor   string
}

// StateForwards adds the model to the state.
func (o CreateModel) StateForwards(app string, state *ProjectState) error {
	if _, ok := state.Model(app, o.Name); ok {
		return fmt.Errorf("migrations: model %s already exists in the migration state", ModelLabel(app, o.Name))
	}
	seen := map[string]bool{}
	for _, f := range o.Fields {
		if seen[f.Name] {
			return fmt.Errorf("migrations: found duplicate value %s in CreateModel fields argument", f.Name)
		}
		seen[f.Name] = true
	}
	for _, idx := range o.Indexes {
		if idx.Name == "" {
			return errors.New("migrations: indexes passed to CreateModel operations require a name argument")
		}
	}
	table := o.Table
	if table == "" {
		table = defaultTable(app, o.Name)
	}
	ms := &ModelState{
		App: app, Name: o.Name, Table: table, Fields: o.Fields, Indexes: o.Indexes,
		UniqueTogether: o.UniqueTogether, Constraints: o.Constraints, Unmanaged: o.Unmanaged,
		TableComment: o.TableComment, DBTablespace: o.DBTablespace, OrderWithRespectTo: o.OrderWithRespectTo,
		RequiredDBFeatures: o.RequiredDBFeatures, RequiredDBVendor: o.RequiredDBVendor,
	}
	state.AddModel(ms.clone())
	return nil
}

// DatabaseForwards creates the table.
func (o CreateModel) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, _, to *ProjectState) error {
	ms, err := to.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	return e.createModel(ctx, to, ms)
}

// DatabaseBackwards drops the table.
func (o CreateModel) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	ms, err := from.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	return e.deleteModel(ctx, from, ms)
}

// Describe returns Django's description.
func (o CreateModel) Describe() string { return "Create model " + o.Name }

// Category marks the operation as an addition.
func (CreateModel) Category() Category { return CategoryAddition }

// NameFragment returns the lowercase model name.
func (o CreateModel) NameFragment() string { return lowerName(o.Name) }

// DeleteModel drops a model's table.
type DeleteModel struct {
	Name string
}

// StateForwards removes the model from the state.
func (o DeleteModel) StateForwards(app string, state *ProjectState) error {
	if _, err := state.mustModel(app, o.Name); err != nil {
		return err
	}
	state.RemoveModel(app, o.Name)
	return nil
}

// DatabaseForwards drops the table.
func (o DeleteModel) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	ms, err := from.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	return e.deleteModel(ctx, from, ms)
}

// DatabaseBackwards creates the table again. The rows are not restored.
func (o DeleteModel) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, _, to *ProjectState) error {
	ms, err := to.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	return e.createModel(ctx, to, ms)
}

// Describe returns Django's description.
func (o DeleteModel) Describe() string { return "Delete model " + o.Name }

// Category marks the operation as a removal.
func (DeleteModel) Category() Category { return CategoryRemoval }

// NameFragment returns "delete_<model>".
func (o DeleteModel) NameFragment() string { return "delete_" + lowerName(o.Name) }

// RenameModel renames a model. A table with the default name is renamed with
// it; a table set through Meta keeps its name. Foreign keys of other models
// follow the model.
type RenameModel struct {
	OldName string
	NewName string
}

// StateForwards renames the model and repoints the relations to it.
func (o RenameModel) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.OldName)
	if err != nil {
		return err
	}
	if _, exists := state.Model(app, o.NewName); exists {
		return fmt.Errorf("migrations: model %s already exists in the migration state", ModelLabel(app, o.NewName))
	}
	oldLabel, newLabel := ms.Label(), ModelLabel(app, o.NewName)
	renamed := ms.clone()
	renamed.Name = o.NewName
	if ms.Table == defaultTable(app, o.OldName) {
		renamed.Table = defaultTable(app, o.NewName)
	}
	// Keep the model at its position, so the creation order stays stable.
	state.Models[newLabel] = renamed
	delete(state.Models, oldLabel)
	if i := slices.Index(state.Order, oldLabel); i >= 0 {
		state.Order[i] = newLabel
	}
	for _, ref := range state.referencing(oldLabel) {
		if ref.field.RelTo == oldLabel {
			ref.field.RelTo = newLabel
		}
		if ref.field.RelThrough == oldLabel {
			ref.field.RelThrough = newLabel
		}
	}
	return nil
}

// DatabaseForwards renames the table when its name changes.
func (o RenameModel) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.rename(ctx, app, e, from, to, o.OldName, o.NewName)
}

// DatabaseBackwards renames the table back.
func (o RenameModel) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.rename(ctx, app, e, from, to, o.NewName, o.OldName)
}

// rename moves the table of the model named oldName in from to the table of
// the model named newName in to.
func (RenameModel) rename(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState, oldName, newName string) error {
	oldMS, err := from.mustModel(app, oldName)
	if err != nil {
		return err
	}
	newMS, err := to.mustModel(app, newName)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(newMS) {
		return nil
	}
	return e.alterTable(ctx, from, to, oldMS, newMS)
}

// Describe returns Django's description.
func (o RenameModel) Describe() string { return "Rename model " + o.OldName + " to " + o.NewName }

// Category marks the operation as an alteration.
func (RenameModel) Category() Category { return CategoryAlteration }

// NameFragment returns "rename_<old>_<new>".
func (o RenameModel) NameFragment() string {
	return "rename_" + lowerName(o.OldName) + "_" + lowerName(o.NewName)
}

// AlterModelTable renames the table of a model (a changed Meta.Table).
type AlterModelTable struct {
	Name  string
	Table string
}

// StateForwards sets the table name.
func (o AlterModelTable) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	ms.Table = o.Table
	if ms.Table == "" {
		ms.Table = defaultTable(app, o.Name)
	}
	return nil
}

// DatabaseForwards renames the table.
func (o AlterModelTable) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	oldMS, newMS, err := modelPair(app, o.Name, from, to)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(newMS) {
		return nil
	}
	return e.alterTable(ctx, from, to, oldMS, newMS)
}

// DatabaseBackwards renames the table back.
func (o AlterModelTable) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.DatabaseForwards(ctx, app, e, from, to)
}

// Describe returns Django's description.
func (o AlterModelTable) Describe() string {
	table := o.Table
	if table == "" {
		table = "(default)"
	}
	return "Rename table for " + lowerName(o.Name) + " to " + table
}

// Category marks the operation as an alteration.
func (AlterModelTable) Category() Category { return CategoryAlteration }

// NameFragment returns "alter_<model>_table".
func (o AlterModelTable) NameFragment() string { return "alter_" + lowerName(o.Name) + "_table" }

// AlterModelOptions changes the model options that leave the schema alone,
// Django's AlterModelOptions. The Go migrations record one such option:
// whether the database owns the table (Meta.Unmanaged). The operation
// changes the state only; a table that the database is to own, or no longer
// owns, is the job of the developer.
type AlterModelOptions struct {
	// Name is the Go type name of the model.
	Name string
	// Unmanaged is the new Meta.Unmanaged of the model.
	Unmanaged bool
}

// StateForwards sets the options of the model.
func (o AlterModelOptions) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	ms.Unmanaged = o.Unmanaged
	return nil
}

// DatabaseForwards does nothing: the options leave the schema alone.
func (AlterModelOptions) DatabaseForwards(context.Context, string, *SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}

// DatabaseBackwards does nothing: the options leave the schema alone.
func (AlterModelOptions) DatabaseBackwards(context.Context, string, *SchemaEditor, *ProjectState, *ProjectState) error {
	return nil
}

// Describe returns Django's description.
func (o AlterModelOptions) Describe() string { return "Change Meta options on " + o.Name }

// Category marks the operation as an alteration.
func (AlterModelOptions) Category() Category { return CategoryAlteration }

// NameFragment returns "alter_<model>_options".
func (o AlterModelOptions) NameFragment() string { return "alter_" + lowerName(o.Name) + "_options" }

// AlterUniqueTogether replaces the unique-together sets of a model (Django's
// unique_together option). Each set lists Go field names. The operation was
// chosen over AddConstraint and RemoveConstraint because it maps directly to
// a set-valued model option: the autodetector diffs the sets and no
// constraint needs a name chosen by the developer.
type AlterUniqueTogether struct {
	Name           string
	UniqueTogether [][]string
}

// StateForwards replaces the sets.
func (o AlterUniqueTogether) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	for _, set := range o.UniqueTogether {
		if _, err := ms.columns(set); err != nil {
			return err
		}
	}
	ms.UniqueTogether = cloneFieldSets(o.UniqueTogether)
	return nil
}

// DatabaseForwards drops the constraints of removed sets and adds those of new sets.
func (o AlterUniqueTogether) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	oldMS, newMS, err := modelPair(app, o.Name, from, to)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(newMS) {
		return nil
	}
	return e.alterUniqueTogether(ctx, oldMS, newMS)
}

// DatabaseBackwards restores the previous sets.
func (o AlterUniqueTogether) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.DatabaseForwards(ctx, app, e, from, to)
}

// Describe returns Django's description.
func (o AlterUniqueTogether) Describe() string {
	return fmt.Sprintf("Alter unique_together for %s (%d constraint(s))", lowerName(o.Name), len(o.UniqueTogether))
}

// Category marks the operation as an alteration.
func (AlterUniqueTogether) Category() Category { return CategoryAlteration }

// NameFragment returns "alter_<model>_unique_together".
func (o AlterUniqueTogether) NameFragment() string {
	return "alter_" + lowerName(o.Name) + "_unique_together"
}

// AddIndex adds a named index to a model.
type AddIndex struct {
	Model string
	Index Index
}

// StateForwards adds the index to the model state.
func (o AddIndex) StateForwards(app string, state *ProjectState) error {
	if o.Index.Name == "" {
		return errors.New("migrations: indexes passed to AddIndex operations require a name argument")
	}
	ms, err := state.mustModel(app, o.Model)
	if err != nil {
		return err
	}
	if err := ms.checkIndexFields(o.Index.Fields); err != nil {
		return err
	}
	if _, err := ms.columns(o.Index.Include); err != nil {
		return err
	}
	if _, exists := ms.IndexByName(o.Index.Name); exists {
		return fmt.Errorf("migrations: %s already has an index named %q", ms.Label(), o.Index.Name)
	}
	ms.Indexes = append(ms.Indexes, cloneIndex(o.Index))
	return nil
}

// DatabaseForwards creates the index.
func (o AddIndex) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, _, to *ProjectState) error {
	ms, err := to.mustModel(app, o.Model)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	return e.addIndex(ctx, to, ms, o.Index)
}

// DatabaseBackwards drops the index.
func (o AddIndex) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	if !e.allowModel(from, app, o.Model) {
		return nil
	}
	return e.removeIndex(ctx, o.Index.Name)
}

// Describe returns Django's description.
func (o AddIndex) Describe() string {
	if len(o.Index.Expressions) > 0 {
		exprs := make([]string, len(o.Index.Expressions))
		for i, e := range o.Index.Expressions {
			src, err := (&writer{}).dbDefault(e)
			if err != nil {
				src = "?"
			}
			exprs[i] = src
		}
		return fmt.Sprintf("Create index %s on %s on model %s",
			o.Index.Name, strings.Join(exprs, ", "), lowerName(o.Model))
	}
	attrs := make([]string, len(o.Index.Fields))
	for i, f := range o.Index.Fields {
		name, desc := strings.CutPrefix(f, "-")
		attrs[i] = naming.SnakeCase(name)
		if desc {
			attrs[i] = "-" + attrs[i]
		}
	}
	return fmt.Sprintf("Create index %s on field(s) %s of model %s",
		o.Index.Name, strings.Join(attrs, ", "), lowerName(o.Model))
}

// Category marks the operation as an addition.
func (AddIndex) Category() Category { return CategoryAddition }

// NameFragment returns "<model>_<index>".
func (o AddIndex) NameFragment() string {
	return lowerName(o.Model) + "_" + strings.ToLower(o.Index.Name)
}

// RemoveIndex drops a named index of a model.
type RemoveIndex struct {
	Model string
	Name  string
}

// StateForwards removes the index from the model state.
func (o RemoveIndex) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Model)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ms.Indexes, func(idx Index) bool { return idx.Name == o.Name })
	if i < 0 {
		return fmt.Errorf("migrations: %s has no index named %q", ms.Label(), o.Name)
	}
	ms.Indexes = slices.Delete(ms.Indexes, i, i+1)
	return nil
}

// DatabaseForwards drops the index.
func (o RemoveIndex) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, _ *ProjectState) error {
	if !e.allowModel(from, app, o.Model) {
		return nil
	}
	return e.removeIndex(ctx, o.Name)
}

// DatabaseBackwards creates the index again from its definition in the state.
func (o RemoveIndex) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, _, to *ProjectState) error {
	ms, err := to.mustModel(app, o.Model)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(ms) {
		return nil
	}
	idx, ok := ms.IndexByName(o.Name)
	if !ok {
		return fmt.Errorf("migrations: %s has no index named %q", ms.Label(), o.Name)
	}
	return e.addIndex(ctx, to, ms, *idx)
}

// Describe returns Django's description.
func (o RemoveIndex) Describe() string {
	return "Remove index " + o.Name + " from " + lowerName(o.Model)
}

// Category marks the operation as a removal.
func (RemoveIndex) Category() Category { return CategoryRemoval }

// NameFragment returns "remove_<model>_<index>".
func (o RemoveIndex) NameFragment() string {
	return "remove_" + lowerName(o.Model) + "_" + strings.ToLower(o.Name)
}

// RenameIndex gives a named index of a model a new name, Django's
// RenameIndex. Django's old_fields form, which names an unnamed
// index_together index, has no counterpart: Go models have no
// index_together.
type RenameIndex struct {
	Model   string
	OldName string
	NewName string
}

// StateForwards renames the index in the model state.
func (o RenameIndex) StateForwards(app string, state *ProjectState) error {
	if o.OldName == "" || o.NewName == "" {
		return errors.New("migrations: RenameIndex requires OldName and NewName to be set")
	}
	ms, err := state.mustModel(app, o.Model)
	if err != nil {
		return err
	}
	idx, ok := ms.IndexByName(o.OldName)
	if !ok {
		return fmt.Errorf("migrations: %s has no index named %q", ms.Label(), o.OldName)
	}
	if _, exists := ms.IndexByName(o.NewName); exists && o.NewName != o.OldName {
		return fmt.Errorf("migrations: %s already has an index named %q", ms.Label(), o.NewName)
	}
	idx.Name = o.NewName
	return nil
}

// DatabaseForwards renames the index in the database.
func (o RenameIndex) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	if !e.allowModel(to, app, o.Model) {
		return nil
	}
	return e.renameIndex(ctx, app, o.Model, from, to, o.OldName, o.NewName)
}

// DatabaseBackwards gives the index its old name again.
func (o RenameIndex) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	if !e.allowModel(to, app, o.Model) {
		return nil
	}
	return e.renameIndex(ctx, app, o.Model, from, to, o.NewName, o.OldName)
}

// Describe returns Django's description.
func (o RenameIndex) Describe() string {
	return "Rename index " + o.OldName + " on " + o.Model + " to " + o.NewName
}

// Category marks the operation as an alteration.
func (RenameIndex) Category() Category { return CategoryAlteration }

// NameFragment returns "rename_<old>_<new>".
func (o RenameIndex) NameFragment() string {
	return "rename_" + strings.ToLower(o.OldName) + "_" + strings.ToLower(o.NewName)
}

// AlterModelTableComment sets the comment of the table of a model (a changed
// Meta.TableComment), Django's AlterModelTableComment. An empty TableComment
// removes it. On SQLite, which has no comments, it changes the state only.
type AlterModelTableComment struct {
	// Name is the Go type name of the model.
	Name string
	// TableComment is the new comment of the table, or "" for none.
	TableComment string
}

// StateForwards sets the comment of the table.
func (o AlterModelTableComment) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	ms.TableComment = o.TableComment
	return nil
}

// DatabaseForwards sets the comment of the table to the one of the to state.
func (o AlterModelTableComment) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	_, newMS, err := modelPair(app, o.Name, from, to)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(newMS) {
		return nil
	}
	return e.alterTableComment(ctx, newMS.Table, newMS.TableComment)
}

// DatabaseBackwards sets the comment of the table back.
func (o AlterModelTableComment) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.DatabaseForwards(ctx, app, e, from, to)
}

// Describe returns Django's description.
func (o AlterModelTableComment) Describe() string { return "Alter " + o.Name + " table comment" }

// Category marks the operation as an alteration.
func (AlterModelTableComment) Category() Category { return CategoryAlteration }

// NameFragment returns "alter_<model>_table_comment".
func (o AlterModelTableComment) NameFragment() string {
	return "alter_" + lowerName(o.Name) + "_table_comment"
}

// AlterOrderWithRespectTo sets Meta.OrderWithRespectTo of a model, Django's
// AlterOrderWithRespectTo. An operation that sets the option on a model
// without it adds the field of type orm.OrderWrt named OrderField, an
// integer column "_order" that is 0 for the existing rows. One that unsets
// the option removes that field and its column. One that changes the field
// the option names changes the state only.
type AlterOrderWithRespectTo struct {
	// Name is the Go type name of the model.
	Name string
	// OrderWithRespectTo is the Go name of the field the option names, or
	// "" to unset the option.
	OrderWithRespectTo string
	// OrderField is the Go name of the field of type orm.OrderWrt that the
	// operation adds when it sets the option on a model without it. Django
	// names the field _order and needs no name.
	OrderField string
}

// orderWrtField returns the field of type orm.OrderWrt named name, as the ORM
// derives it.
func orderWrtField(name string) FieldState {
	return FieldState{Name: name, Column: "_order", Kind: orm.KindInt, OrderWrt: true}
}

// applyOrderWrt returns fields after the option order_with_respect_to is set
// to wrt: with the field of type orm.OrderWrt named orderField appended when
// wrt is set and fields have no such field, and without that field when wrt
// is "". ok is false when the field is to be appended and orderField is "".
func applyOrderWrt(fields []FieldState, wrt, orderField string) (out []FieldState, ok bool) {
	isOrder := func(f FieldState) bool { return f.OrderWrt }
	switch {
	case wrt == "":
		return slices.DeleteFunc(slices.Clone(fields), isOrder), true
	case slices.ContainsFunc(fields, isOrder):
		return fields, true
	case orderField == "":
		return fields, false
	}
	return append(slices.Clone(fields), orderWrtField(orderField)), true
}

// StateForwards sets the option and adds or removes the field of type
// orm.OrderWrt.
func (o AlterOrderWithRespectTo) StateForwards(app string, state *ProjectState) error {
	ms, err := state.mustModel(app, o.Name)
	if err != nil {
		return err
	}
	fields, ok := applyOrderWrt(ms.Fields, o.OrderWithRespectTo, o.OrderField)
	if !ok {
		return fmt.Errorf("migrations: AlterOrderWithRespectTo on %s needs the OrderField to add", ms.Label())
	}
	if _, exists := ms.FieldByName(o.OrderField); exists && len(fields) > len(ms.Fields) {
		return fmt.Errorf("migrations: %s already has a field named %q", ms.Label(), o.OrderField)
	}
	ms.Fields = fields
	ms.OrderWithRespectTo = o.OrderWithRespectTo
	return nil
}

// DatabaseForwards adds the column of the field of type orm.OrderWrt when
// the option is set on a model without it, and drops the column when the
// option is unset. A change of the field the option names leaves the table
// alone.
func (o AlterOrderWithRespectTo) DatabaseForwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	oldMS, newMS, err := modelPair(app, o.Name, from, to)
	if err != nil {
		return err
	}
	if !e.allowMigrateModel(newMS) {
		return nil
	}
	oldField, newField := oldMS.orderField(), newMS.orderField()
	switch {
	case oldMS.OrderWithRespectTo != "" && newMS.OrderWithRespectTo == "" && oldField != nil:
		return e.removeField(ctx, from, to, oldMS, newMS, *oldField)
	case oldMS.OrderWithRespectTo == "" && newMS.OrderWithRespectTo != "" && newField != nil:
		var oneOff any
		if newField.Default == nil {
			oneOff = int64(0)
		}
		return e.addField(ctx, to, oldMS, newMS, *newField, oneOff)
	}
	return nil
}

// DatabaseBackwards undoes DatabaseForwards: from is the state after the
// operation and to the state before it, as in Django.
func (o AlterOrderWithRespectTo) DatabaseBackwards(ctx context.Context, app string, e *SchemaEditor, from, to *ProjectState) error {
	return o.DatabaseForwards(ctx, app, e, from, to)
}

// Describe returns Django's description.
func (o AlterOrderWithRespectTo) Describe() string {
	wrt := "None"
	if o.OrderWithRespectTo != "" {
		wrt = naming.SnakeCase(o.OrderWithRespectTo)
	}
	return "Set order_with_respect_to on " + o.Name + " to " + wrt
}

// Category marks the operation as an alteration.
func (AlterOrderWithRespectTo) Category() Category { return CategoryAlteration }

// NameFragment returns "alter_<model>_order_with_respect_to".
func (o AlterOrderWithRespectTo) NameFragment() string {
	return "alter_" + lowerName(o.Name) + "_order_with_respect_to"
}
