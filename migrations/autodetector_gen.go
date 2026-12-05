package migrations

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// fieldRename is a confirmed field rename.
type fieldRename struct {
	key      fieldKey
	oldName  string
	oldField FieldState
	newField FieldState
}

// indexChange lists the indexes a kept model gains, loses and renames.
type indexChange struct {
	key     modelKey
	added   []Index
	removed []Index
	renamed []RenameIndex
}

// explicitTable returns the table of ms when it is not the default one, and
// "" otherwise. Operations name a table only when the model sets one.
func explicitTable(ms *ModelState) string {
	if ms.Table == defaultTable(ms.App, ms.Name) {
		return ""
	}
	return ms.Table
}

// oldModel returns the from-state model that the kept model key stands for.
func (a *Autodetector) oldModel(key modelKey) *ModelState {
	name := key.name
	if old, ok := a.renamedModels[key]; ok {
		name = old
	}
	return a.from.Models[ModelLabel(key.app, name)]
}

// foreignKeyDeps returns the dependencies of a relation field: the target
// model exists, plus any explicit M2M through model.
func foreignKeyDeps(f FieldState) []opDep {
	app, name := splitLabel(f.RelTo)
	deps := []opDep{{app: app, model: name, kind: depCreate}}
	if f.RelThrough != "" {
		tApp, tName := splitLabel(f.RelThrough)
		deps = append(deps, opDep{app: tApp, model: tName, kind: depCreate})
	}
	return deps
}

// modelDeps returns the foreign-key dependencies of all fields of ms.
func modelDeps(ms *ModelState) []opDep {
	var deps []opDep
	for _, f := range ms.Fields {
		if f.IsRelation() {
			deps = append(deps, foreignKeyDeps(f)...)
		}
	}
	return deps
}

// relationAgnostic returns the definitions of the fields in the order of their
// names, without the names, the columns that follow from the names and the
// targets of the relations. Two models with the same result can be one model
// under two names, also when fields were renamed along with it.
func relationAgnostic(fields []FieldState) []FieldState {
	out := slices.Clone(fields)
	slices.SortFunc(out, func(x, y FieldState) int { return cmp.Compare(x.Name, y.Name) })
	for i := range out {
		if out[i].Column == defaultColumn(out[i].Name, out[i].RelKind) {
			out[i].Column = ""
		}
		out[i].Name = ""
		out[i].RelTo = ""
	}
	return out
}

// generateRenamedModels finds an added and a removed model of one app with
// the same fields, asks whether it is a rename, and generates RenameModel. It
// runs first: everything else treats a renamed model as kept.
func (a *Autodetector) generateRenamedModels() error {
	a.renamedModels = map[modelKey]string{}
	a.renamedModelsRel = map[string]string{}
	for _, key := range sortedDiff(a.newModels, a.oldModels, compareModelKeys) {
		ms := a.to.Models[key.label()]
		fields := relationAgnostic(ms.Fields)
		for _, rem := range sortedDiff(a.oldModels, a.newModels, compareModelKeys) {
			if rem.app != key.app {
				continue
			}
			remMS := a.from.Models[rem.label()]
			if !slices.EqualFunc(fields, relationAgnostic(remMS.Fields), FieldState.Equal) {
				continue
			}
			yes, err := a.questioner.AskRenameModel(remMS, ms)
			if err != nil {
				return err
			}
			if !yes {
				continue
			}
			// The rename repoints the foreign keys to the model, so it waits
			// for the models on both ends of its relations.
			deps := modelDeps(ms)
			for _, ref := range a.to.referencing(key.label()) {
				deps = append(deps, opDep{app: ref.model.App, model: ref.model.Name, kind: depCreate})
			}
			a.addOperation(key.app, RenameModel{OldName: rem.name, NewName: key.name}, deps, false)
			a.renamedModels[key] = rem.name
			a.renamedModelsRel[rem.label()] = key.label()
			delete(a.oldModels, rem)
			a.oldModels[key] = true
			break
		}
	}
	return nil
}

// prepareFieldLists collects the fields of the kept models on both sides. The
// old fields are filed under the new model name.
func (a *Autodetector) prepareFieldLists() {
	a.keptModels = sortedCommon(a.oldModels, a.newModels, compareModelKeys)
	a.keptUnmanaged = sortedCommon(a.oldUnmanaged, a.newUnmanaged, compareModelKeys)
	a.oldFields = map[fieldKey]bool{}
	a.newFields = map[fieldKey]bool{}
	for _, key := range a.keptModels {
		for _, f := range a.oldModel(key).Fields {
			a.oldFields[fieldKey{key.app, key.name, f.Name}] = true
		}
		for _, f := range a.to.Models[key.label()].Fields {
			a.newFields[fieldKey{key.app, key.name, f.Name}] = true
		}
	}
}

// relationFields returns the non-primary-key relation fields of ms, sorted by
// their snake_case name.
func relationFields(ms *ModelState) []FieldState {
	var out []FieldState
	for _, f := range ms.Fields {
		if f.IsRelation() && !f.PrimaryKey {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(x, y FieldState) int { return cmp.Compare(x.Attr(), y.Attr()) })
	return out
}

// generateDeletedModels generates, for every removed model, the removal of
// its unique-together sets, indexes and relation fields, and then DeleteModel.
// The optimizer folds them back into one DeleteModel where nothing is in
// between. The managed models come first, then the unmanaged ones; a model
// that only changes between managed and unmanaged is kept.
func (a *Autodetector) generateDeletedModels() {
	newKeys := union(a.newModels, a.newUnmanaged)
	deleted := slices.Concat(
		sortedDiff(a.oldModels, newKeys, compareModelKeys),
		sortedDiff(a.oldUnmanaged, newKeys, compareModelKeys),
	)
	for _, key := range deleted {
		ms := a.from.Models[key.label()]
		related := relationFields(ms)
		if len(ms.UniqueTogether) > 0 {
			a.addOperation(key.app, AlterUniqueTogether{Name: key.name}, nil, false)
		}
		for _, idx := range ms.Indexes {
			a.addOperation(key.app, RemoveIndex{Model: key.name, Name: idx.Name}, nil, false)
		}
		for _, c := range ms.Constraints {
			a.addOperation(key.app, RemoveConstraint{Model: key.name, Name: c.ConstraintName()}, nil, false)
		}
		for _, f := range related {
			a.addOperation(key.app, RemoveField{Model: key.name, Field: f.Name},
				[]opDep{{app: key.app, model: key.name, field: f.Name, kind: depRemoveIndex}}, false)
		}
		// The model goes after the foreign keys that point to it are removed
		// or repointed, and after its own relation fields.
		refs := a.from.referencing(key.label())
		deps := make([]opDep, 0, 2*len(refs)+len(related))
		for _, ref := range refs {
			deps = append(deps,
				opDep{app: ref.model.App, model: ref.model.Name, field: ref.field.Name, kind: depRemove},
				opDep{app: ref.model.App, model: ref.model.Name, field: ref.field.Name, kind: depAlter})
		}
		for _, f := range related {
			deps = append(deps, opDep{app: key.app, model: key.name, field: f.Name, kind: depRemove})
		}
		a.addOperation(key.app, DeleteModel{Name: key.name}, deps, false)
	}
}

// generateCreatedModels generates, for every new model, a CreateModel
// without its relation fields and one AddField per relation, so the models
// of a cycle can be created first and linked afterwards. Indexes and
// unique-together sets come last, because they may cover relation fields.
// The optimizer folds everything back into the CreateModel where it can.
//
// Meta.OrderWithRespectTo follows the relation fields as
// AlterOrderWithRespectTo, which adds the field of type orm.OrderWrt.
//
// The managed models come first, then the unmanaged ones. An unmanaged model
// gets its CreateModel without the relation fields, indexes, constraints,
// unique-together sets and Meta.OrderWithRespectTo, as in Django: no
// operation that changes the database follows for it.
func (a *Autodetector) generateCreatedModels() {
	oldKeys := union(a.oldModels, a.oldUnmanaged)
	added := sortedDiff(a.newModels, oldKeys, compareModelKeys)
	slices.Reverse(added)
	addedUnmanaged := sortedDiff(a.newUnmanaged, oldKeys, compareModelKeys)
	slices.Reverse(addedUnmanaged)
	for _, key := range slices.Concat(added, addedUnmanaged) {
		ms := a.to.Models[key.label()]
		related := relationFields(ms)
		var plain []FieldState
		createDeps := []opDep{{app: key.app, model: key.name, kind: depRemove}}
		for _, f := range ms.Fields {
			if (!f.IsRelation() || f.PrimaryKey) && !f.OrderWrt {
				plain = append(plain, f)
			}
			if f.IsRelation() && f.PrimaryKey {
				createDeps = append(createDeps, a.primaryKeyRelDeps(ms, f)...)
			}
		}
		a.addOperation(key.app,
			CreateModel{
				Name: key.name, Table: explicitTable(ms), Fields: plain, Unmanaged: ms.Unmanaged,
				TableComment: ms.TableComment, DBTablespace: ms.DBTablespace,
				RequiredDBFeatures: ms.RequiredDBFeatures, RequiredDBVendor: ms.RequiredDBVendor,
			},
			createDeps, true)
		if ms.Unmanaged {
			continue
		}

		created := opDep{app: key.app, model: key.name, kind: depCreate}
		for _, f := range related {
			a.addOperation(key.app, AddField{Model: key.name, Field: f}, append(foreignKeyDeps(f), created), false)
		}
		relatedDeps := make([]opDep, 0, len(related)+2)
		for _, f := range related {
			relatedDeps = append(relatedDeps, opDep{app: key.app, model: key.name, field: f.Name, kind: depCreate})
		}
		if order := ms.orderField(); ms.OrderWithRespectTo != "" && order != nil {
			a.addOrderWrt(key, ms, []opDep{
				{app: key.app, model: key.name, field: ms.OrderWithRespectTo, kind: depCreate},
				created,
			})
			relatedDeps = append(relatedDeps, opDep{app: key.app, model: key.name, field: order.Name, kind: depCreate})
		}
		relatedDeps = append(relatedDeps, created)
		for _, idx := range ms.Indexes {
			a.addOperation(key.app, AddIndex{Model: key.name, Index: idx}, relatedDeps, false)
		}
		for _, c := range ms.Constraints {
			a.addOperation(key.app, AddConstraint{Model: key.name, Constraint: c}, relatedDeps, false)
		}
		if len(ms.UniqueTogether) > 0 {
			a.addOperation(key.app,
				AlterUniqueTogether{Name: key.name, UniqueTogether: cloneFieldSets(ms.UniqueTogether)}, relatedDeps, false)
		}
	}
}

// primaryKeyRelDeps returns what CreateModel of ms waits for when its primary
// key f is a relation, which stays in the CreateModel: the model f refers to,
// as in Django. A one-to-one primary key is the parent link of multi-table
// inheritance, the counterpart of a base of Django's model state, so the
// CreateModel also waits for the removal of the fields of the parent that ms
// declares itself (Django's removed base fields).
func (a *Autodetector) primaryKeyRelDeps(ms *ModelState, f FieldState) []opDep {
	app, name := splitLabel(f.RelTo)
	deps := []opDep{{app: app, model: name, kind: depCreate}}
	if f.RelKind != orm.RelO2O {
		return deps
	}
	oldBase, inOld := a.from.Model(app, name)
	newBase, inNew := a.to.Model(app, name)
	if !inOld || !inNew {
		return deps
	}
	for _, old := range oldBase.Fields {
		if _, kept := newBase.FieldByName(old.Name); kept {
			continue
		}
		if _, declared := ms.FieldByName(old.Name); declared {
			deps = append(deps, opDep{app: app, model: name, field: old.Name, kind: depRemove})
		}
	}
	return deps
}

// looksRenamed reports whether newField can be oldField under a new name:
// the same definition, and a column that either follows the name or stays.
func looksRenamed(oldField, newField FieldState) bool {
	if !oldField.sameDefinition(newField) {
		return false
	}
	if oldField.Column == newField.Column {
		return true
	}
	return oldField.Column == defaultColumn(oldField.Name, oldField.RelKind) &&
		newField.Column == defaultColumn(newField.Name, newField.RelKind)
}

// createRenamedFields pairs every added field with a removed field of the
// same model that has the same definition, and asks whether it is a rename.
func (a *Autodetector) createRenamedFields() error {
	oldFields := maps.Clone(a.oldFields)
	for _, key := range sortedDiff(a.newFields, oldFields, compareFieldKeys) {
		mk := modelKey{key.app, key.model}
		oldMS := a.oldModel(mk)
		newMS := a.to.Models[mk.label()]
		field, _ := newMS.FieldByName(key.field)
		for _, rem := range sortedDiff(oldFields, a.newFields, compareFieldKeys) {
			if rem.app != key.app || rem.model != key.model {
				continue
			}
			old, _ := oldMS.FieldByName(rem.field)
			oldField := *old
			// A relation to a renamed model still names the old model.
			if to, ok := a.renamedModelsRel[oldField.RelTo]; ok && oldField.IsRelation() {
				oldField.RelTo = to
			}
			if !looksRenamed(oldField, *field) {
				continue
			}
			yes, err := a.questioner.AskRename(newMS, rem.field, key.field, *field)
			if err != nil {
				return err
			}
			if !yes {
				continue
			}
			a.renames = append(a.renames, fieldRename{key: key, oldName: rem.field, oldField: oldField, newField: *field})
			delete(oldFields, rem)
			oldFields[key] = true
			a.renamedFields[key] = rem.field
			break
		}
	}
	return nil
}

// generateRenamedFields generates RenameField for the confirmed renames. The
// operation names the column only when the default rule would not yield it.
func (a *Autodetector) generateRenamedFields() {
	for _, r := range a.renames {
		op := RenameField{Model: r.key.model, OldName: r.oldName, NewName: r.key.field}
		if renamedField(r.oldField, op).Column != r.newField.Column {
			op.Column = r.newField.Column
		}
		a.addOperation(r.key.app, op, nil, false)
		delete(a.oldFields, fieldKey{r.key.app, r.key.model, r.oldName})
		a.oldFields[r.key] = true
	}
}

// newFieldName returns the current name of an old field of a kept model.
func (a *Autodetector) newFieldName(key modelKey, oldName string) string {
	for fk, old := range a.renamedFields {
		if fk.app == key.app && fk.model == key.name && old == oldName {
			return fk.field
		}
	}
	return oldName
}

// renameFields maps a list of old field names to their current names,
// preserving a leading "-" on descending index fields.
func (a *Autodetector) renameFields(key modelKey, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		if bare, desc := strings.CutPrefix(n, "-"); desc {
			out[i] = "-" + a.newFieldName(key, bare)
			continue
		}
		out[i] = a.newFieldName(key, n)
	}
	return out
}

// sameIndex reports whether a and b define the same index: their Go sources
// are the same. An index without source is compared by value.
func sameIndex(a, b Index) bool {
	srcA, errA := (&writer{}).indexParts(a)
	srcB, errB := (&writer{}).indexParts(b)
	if errA == nil && errB == nil {
		return srcA == srcB
	}
	return reflect.DeepEqual(a, b)
}

// createAlteredIndexes compares the model-level indexes of the kept models. An
// index over a renamed field is the same index.
func (a *Autodetector) createAlteredIndexes() {
	for _, key := range a.keptModels {
		newIndexes := a.to.Models[key.label()].Indexes
		declared := a.oldModel(key).Indexes
		oldIndexes := make([]Index, 0, len(declared))
		for _, idx := range declared {
			old := cloneIndex(idx)
			old.Fields = a.renameFields(key, idx.Fields)
			old.Include = a.renameFields(key, idx.Include)
			oldIndexes = append(oldIndexes, old)
		}
		change := indexChange{key: key}
		for _, idx := range newIndexes {
			if !slices.ContainsFunc(oldIndexes, func(o Index) bool { return sameIndex(o, idx) }) {
				change.added = append(change.added, idx)
			}
		}
		for _, idx := range oldIndexes {
			if !slices.ContainsFunc(newIndexes, func(n Index) bool { return sameIndex(n, idx) }) {
				change.removed = append(change.removed, idx)
			}
		}
		change.findRenamed()
		if len(change.added) > 0 || len(change.removed) > 0 || len(change.renamed) > 0 {
			a.indexChanges = append(a.indexChanges, change)
		}
	}
}

// findRenamed pairs an added index with a removed index that differs only by
// its name, as Django's create_altered_indexes does, and turns the pair into
// a RenameIndex. Renaming keeps the index, where dropping and creating it
// would rebuild it.
func (c *indexChange) findRenamed() {
	var added []Index
	for _, newIdx := range c.added {
		match := slices.IndexFunc(c.removed, func(old Index) bool {
			return old.Name != newIdx.Name && sameIndex(withIndexName(old, ""), withIndexName(newIdx, ""))
		})
		if match < 0 {
			added = append(added, newIdx)
			continue
		}
		c.renamed = append(c.renamed, RenameIndex{Model: c.key.name, OldName: c.removed[match].Name, NewName: newIdx.Name})
		c.removed = slices.Delete(c.removed, match, match+1)
	}
	c.added = added
}

// withIndexName returns a copy of idx with another name.
func withIndexName(idx Index, name string) Index {
	idx = cloneIndex(idx)
	idx.Name = name
	return idx
}

// generateRemovedIndexes generates RemoveIndex. It runs before the fields
// are removed.
func (a *Autodetector) generateRemovedIndexes() {
	for _, change := range a.indexChanges {
		for _, idx := range change.removed {
			a.addOperation(change.key.app, RemoveIndex{Model: change.key.name, Name: idx.Name}, nil, false)
		}
	}
}

// generateRenamedIndexes generates RenameIndex. It runs after the fields are
// renamed, as Django's generate_renamed_indexes.
func (a *Autodetector) generateRenamedIndexes() {
	for _, change := range a.indexChanges {
		for _, op := range change.renamed {
			a.addOperation(change.key.app, op, nil, false)
		}
	}
}

// generateAddedIndexes generates AddIndex. It runs after the fields are added.
func (a *Autodetector) generateAddedIndexes() {
	for _, change := range a.indexChanges {
		deps := modelDeps(a.to.Models[change.key.label()])
		for _, idx := range change.added {
			a.addOperation(change.key.app, AddIndex{Model: change.key.name, Index: idx}, deps, false)
		}
	}
}

// setKey returns a comparable form of a unique-together set.
func setKey(fields []string) string { return strings.Join(fields, "\x00") }

// generateAlteredUniqueTogether generates AlterUniqueTogether for the kept
// models whose sets changed. Django does it in two steps, and so does this:
// with removalOnly, before the fields change, the sets are reduced to those
// that stay; afterwards they are set to the new value. The optimizer merges
// the two when nothing is in between.
func (a *Autodetector) generateAlteredUniqueTogether(removalOnly bool) {
	for _, key := range a.keptModels {
		newMS := a.to.Models[key.label()]
		oldSets := map[string]bool{}
		for _, set := range a.oldModel(key).UniqueTogether {
			oldSets[setKey(a.renameFields(key, set))] = true
		}
		newSets := map[string]bool{}
		var kept [][]string
		for _, set := range newMS.UniqueTogether {
			newSets[setKey(set)] = true
			if oldSets[setKey(set)] {
				kept = append(kept, slices.Clone(set))
			}
		}
		if maps.Equal(oldSets, newSets) {
			continue
		}
		var deps []opDep
		for _, set := range newMS.UniqueTogether {
			for _, name := range set {
				if f, ok := newMS.FieldByName(name); ok && f.IsRelation() {
					deps = append(deps, foreignKeyDeps(*f)...)
				}
			}
		}
		switch {
		case removalOnly && len(oldSets) > 0:
			a.addOperation(key.app, AlterUniqueTogether{Name: key.name, UniqueTogether: kept}, deps, false)
		case !removalOnly && len(kept) != len(newSets):
			a.addOperation(key.app,
				AlterUniqueTogether{Name: key.name, UniqueTogether: cloneFieldSets(newMS.UniqueTogether)}, deps, false)
		}
	}
}

// removeFieldDeps returns what RemoveField of the field of key waits for:
// the unset of Meta.OrderWithRespectTo, and the unique-together sets,
// indexes and constraints that cover the field.
func removeFieldDeps(key fieldKey) []opDep {
	return []opDep{
		{app: key.app, model: key.model, field: key.field, kind: depRemoveOrderWrt},
		{app: key.app, model: key.model, field: key.field, kind: depAlterTogether},
		{app: key.app, model: key.model, field: key.field, kind: depRemoveIndex},
	}
}

// generateRemovedFields generates RemoveField. A field goes after the
// unique-together sets and indexes that may cover it, after the generated
// fields that read it, and after the unset of Meta.OrderWithRespectTo that
// names it. The field of type orm.OrderWrt of a model that unsets the option
// is left to AlterOrderWithRespectTo.
func (a *Autodetector) generateRemovedFields() {
	for _, key := range sortedDiff(a.oldFields, a.newFields, compareFieldKeys) {
		mk := modelKey{key.app, key.model}
		if f, ok := a.oldModel(mk).FieldByName(key.field); ok && f.OrderWrt && a.to.Models[mk.label()].OrderWithRespectTo == "" {
			continue
		}
		deps := append(removeFieldDeps(key), a.generatedReaderDeps(key)...)
		a.addOperation(key.app, RemoveField{Model: key.model, Field: key.field}, deps, false)
	}
}

// generatedReaderDeps returns the removals of the generated fields of the
// old model of key that read the field of key, Django's
// _get_generated_field_dependencies_for_removed_field.
func (a *Autodetector) generatedReaderDeps(key fieldKey) []opDep {
	old := a.oldModel(modelKey{key.app, key.model})
	removed, ok := old.FieldByName(key.field)
	if !ok {
		return nil
	}
	var deps []opDep
	for _, f := range old.Fields {
		if f.Generated != nil && slices.ContainsFunc(orm.ReferencedBaseFields(*f.Generated), removed.named) {
			deps = append(deps, opDep{app: key.app, model: key.model, field: f.Name, kind: depRemove})
		}
	}
	return deps
}

// generatedFieldDeps returns the dependencies of the AddField of f, a
// generated field, Django's _get_dependencies_for_generated_field: the
// creation of each added field that f reads and of each added relation.
func (a *Autodetector) generatedFieldDeps(f FieldState) []opDep {
	refs := orm.ReferencedBaseFields(*f.Generated)
	var deps []opDep
	for _, key := range sortedDiff(a.newFields, a.oldFields, compareFieldKeys) {
		added, ok := a.to.Models[ModelLabel(key.app, key.model)].FieldByName(key.field)
		if ok && (added.IsRelation() || slices.ContainsFunc(refs, added.named)) {
			deps = append(deps, opDep{app: key.app, model: key.model, field: key.field, kind: depCreate})
		}
	}
	return deps
}

// fillsExistingRows reports whether existing rows get a value for the new
// column f without a one-off default. Many-to-many fields add no column, and
// the database computes a generated column.
func fillsExistingRows(f FieldState) bool {
	return f.IsManyToMany() || f.Null || f.PrimaryKey || f.Kind == orm.KindAuto || effectiveDefault(f, nil) != nil ||
		f.DBDefault != nil || f.Generated != nil
}

// generateAddedFields generates AddField. A NOT NULL field that has nothing
// to fill existing rows with needs a one-off default from the questioner.
//
// The field of type orm.OrderWrt of a model that sets Meta.OrderWithRespectTo
// is left to AlterOrderWithRespectTo.
func (a *Autodetector) generateAddedFields() error {
	for _, key := range sortedDiff(a.newFields, a.oldFields, compareFieldKeys) {
		ms := a.to.Models[ModelLabel(key.app, key.model)]
		field, _ := ms.FieldByName(key.field)
		if field.OrderWrt && a.oldModel(modelKey{key.app, key.model}).OrderWithRespectTo == "" {
			continue
		}
		deps := []opDep{{app: key.app, model: key.model, field: key.field, kind: depRemove}}
		if field.IsRelation() {
			deps = append(deps, foreignKeyDeps(*field)...)
		}
		if field.Generated != nil {
			deps = append(deps, a.generatedFieldDeps(*field)...)
		}
		op := AddField{Model: key.model, Field: *field}
		if !fillsExistingRows(*field) {
			oneOff, err := a.questioner.AskNotNullAddition(ms, *field)
			if err != nil {
				return err
			}
			op.Default = oneOff
		}
		// Django's field.unique is also true for a primary key.
		if (field.Unique || field.PrimaryKey) && field.Default == orm.DefaultUUID4 {
			if asker, ok := a.questioner.(UniqueCallableDefaultAsker); ok {
				if err := asker.AskUniqueCallableDefaultAddition(ms, *field); err != nil {
					return err
				}
			}
		}
		a.addOperation(key.app, op, deps, false)
	}
	return nil
}

// generateAlteredFields generates AlterField for the fields whose definition
// changed. A renamed field is left alone: RenameField covers its name and
// column, and nothing else may differ for the rename to be offered. A foreign
// key whose column type changed only with the field it refers to is left
// alone too: AlterField of that field retypes it, as in Django, where the
// type of a foreign key is not part of its definition.
func (a *Autodetector) generateAlteredFields() error {
	for _, key := range sortedCommon(a.oldFields, a.newFields, compareFieldKeys) {
		mk := modelKey{key.app, key.model}
		if _, renamed := a.renamedFields[key]; renamed {
			continue
		}
		old, _ := a.oldModel(mk).FieldByName(key.field)
		newMS := a.to.Models[mk.label()]
		field, _ := newMS.FieldByName(key.field)

		// RenameModel repoints the relations to a renamed model, so a target
		// that changed only through a rename is no alteration.
		compared := *field
		var deps []opDep
		if field.IsRelation() {
			tApp, tName := splitLabel(field.RelTo)
			if _, ok := a.renamedModels[modelKey{tApp, tName}]; ok {
				compared.RelTo = old.RelTo
			}
			// RenameField repoints the to_field of the foreign keys to the
			// renamed field.
			if field.RelToField != "" {
				if oldName, ok := a.renamedFields[fieldKey{tApp, tName, field.RelToField}]; ok && oldName == old.RelToField {
					compared.RelTo, compared.RelToField = old.RelTo, old.RelToField
				}
			}
			// The column type of a foreign key follows the field it refers
			// to, so it is no alteration of the foreign key itself.
			if !field.IsManyToMany() && !old.IsManyToMany() {
				compared.Kind, compared.MaxLength = old.Kind, old.MaxLength
				compared.MaxDigits, compared.DecimalPlaces = old.MaxDigits, old.DecimalPlaces
				compared.DBType = old.DBType
			}
			if field.RelThrough != "" {
				thApp, thName := splitLabel(field.RelThrough)
				if _, ok := a.renamedModels[modelKey{thApp, thName}]; ok {
					compared.RelThrough = old.RelThrough
				}
			}
			deps = foreignKeyDeps(*field)
		}
		if old.Equal(compared) {
			continue
		}
		// Changing between a concrete field and an M2M field, or repointing an
		// M2M field to a different target model, removes and re-adds the field
		// (matching Django #23938 and M2M target-change detection).
		if old.IsManyToMany() != field.IsManyToMany() ||
			(old.IsManyToMany() && field.IsManyToMany() && old.RelTo != compared.RelTo) {
			a.addOperation(key.app, RemoveField{Model: key.model, Field: key.field}, removeFieldDeps(key), false)
			addDeps := append([]opDep{{app: key.app, model: key.model, field: key.field, kind: depRemove}}, deps...)
			addOp := AddField{Model: key.model, Field: *field}
			if !fillsExistingRows(*field) {
				oneOff, err := a.questioner.AskNotNullAddition(newMS, *field)
				if err != nil {
					return err
				}
				addOp.Default = oneOff
			}
			a.addOperation(key.app, addOp, addDeps, false)
			continue
		}
		op := AlterField{Model: key.model, Field: *field}
		if old.Null && !field.Null && effectiveDefault(*field, nil) == nil && field.DBDefault == nil {
			oneOff, err := a.questioner.AskNotNullAlteration(newMS, *field)
			if err != nil {
				return err
			}
			op.Default = oneOff
		}
		a.addOperation(key.app, op, deps, false)
	}
	return nil
}

// addOrderWrt generates the AlterOrderWithRespectTo that sets
// Meta.OrderWithRespectTo of ms, the model of key, on a model without it,
// with deps. The operation adds the field of type orm.OrderWrt as the ORM
// derives it, so an AlterField follows when the field of ms differs, as for
// a db_column tag.
func (a *Autodetector) addOrderWrt(key modelKey, ms *ModelState, deps []opDep) {
	order := ms.orderField()
	a.addOperation(key.app,
		AlterOrderWithRespectTo{Name: key.name, OrderWithRespectTo: ms.OrderWithRespectTo, OrderField: order.Name},
		deps, false)
	if *order != orderWrtField(order.Name) {
		a.addOperation(key.app, AlterField{Model: key.name, Field: *order},
			[]opDep{{app: key.app, model: key.name, field: order.Name, kind: depCreate}}, false)
	}
}

// generateAlteredOrderWithRespectTo generates AlterOrderWithRespectTo for the
// kept managed models whose Meta.OrderWithRespectTo changed, Django's
// generate_altered_order_with_respect_to. An operation that sets the option
// goes after the creation of the field it names; one that unsets it goes
// before the removal of that field, through the dependency of RemoveField.
// A field the option names that is only renamed is no change: RenameField
// renames the option.
func (a *Autodetector) generateAlteredOrderWithRespectTo() {
	for _, key := range a.keptModels {
		oldWrt := a.oldModel(key).OrderWithRespectTo
		if oldWrt != "" {
			oldWrt = a.newFieldName(key, oldWrt)
		}
		newMS := a.to.Models[key.label()]
		newWrt := newMS.OrderWithRespectTo
		switch {
		case oldWrt == newWrt:
		case newWrt == "":
			a.addOperation(key.app, AlterOrderWithRespectTo{Name: key.name}, nil, false)
		case oldWrt == "" && newMS.orderField() != nil:
			a.addOrderWrt(key, newMS, []opDep{{app: key.app, model: key.name, field: newWrt, kind: depCreate}})
		default:
			a.addOperation(key.app, AlterOrderWithRespectTo{Name: key.name, OrderWithRespectTo: newWrt},
				[]opDep{{app: key.app, model: key.name, field: newWrt, kind: depCreate}}, false)
		}
	}
}

// generateAlteredOptions generates AlterModelOptions for the models that
// change between managed and unmanaged. Django compares more options; the Go
// migrations record this one only.
func (a *Autodetector) generateAlteredOptions() {
	keys := slices.Concat(
		sortedCommon(a.oldUnmanaged, a.newModels, compareModelKeys),
		sortedCommon(a.oldModels, a.newUnmanaged, compareModelKeys),
	)
	slices.SortFunc(keys, compareModelKeys)
	for _, key := range keys {
		op := AlterModelOptions{Name: key.name, Unmanaged: a.to.Models[key.label()].Unmanaged}
		a.addOperation(key.app, op, nil, false)
	}
}

// generateAlteredTableComments generates AlterModelTableComment for the kept
// models, managed or unmanaged, whose table comment changed, as Django's
// generate_altered_db_table_comment does.
func (a *Autodetector) generateAlteredTableComments() {
	kept := slices.Concat(a.keptModels, a.keptUnmanaged)
	slices.SortFunc(kept, compareModelKeys)
	for _, key := range kept {
		comment := a.to.Models[key.label()].TableComment
		if a.oldModel(key).TableComment != comment {
			a.addOperation(key.app, AlterModelTableComment{Name: key.name, TableComment: comment}, nil, false)
		}
	}
}

// generateAlteredTables generates AlterModelTable for the kept models, managed
// or unmanaged, whose explicit table name changed.
func (a *Autodetector) generateAlteredTables() {
	kept := slices.Concat(a.keptModels, a.keptUnmanaged)
	slices.SortFunc(kept, compareModelKeys)
	for _, key := range kept {
		oldTable := explicitTable(a.oldModel(key))
		newTable := explicitTable(a.to.Models[key.label()])
		if oldTable != newTable {
			a.addOperation(key.app, AlterModelTable{Name: key.name, Table: newTable}, nil, false)
		}
	}
}
