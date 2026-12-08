package orm

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"time"
)

// createdKey is the context key under which a save reports whether it
// inserted a new row.
type createdKey struct{}

// Created reports, inside a PostSave handler, whether the save inserted a new
// row, like the created argument of Django's post_save signal. It is false
// when the row was updated, and outside a PostSave handler.
func Created(ctx context.Context) bool {
	created, _ := ctx.Value(createdKey{}).(bool)
	return created
}

// savedFieldsKey is the context key under which a save reports the fields it
// is restricted to.
type savedFieldsKey struct{}

// SavedFields returns, inside a PreSave or PostSave handler, the fields that
// the save is restricted to, like the update_fields argument of Django's
// pre_save and post_save signals: the names given to UpdateFields, or for an
// object loaded with Defer or Only the attribute names of the fields that
// the save writes. It is nil when the save writes every field, and outside a
// PreSave or PostSave handler.
func SavedFields(ctx context.Context) []string {
	names, _ := ctx.Value(savedFieldsKey{}).([]string)
	return names
}

// BeforeSaver is implemented by a model that runs code at the start of each
// Create and Save of one of its objects, as a Django model does in an
// override of save before it calls super().save(). BeforeSave runs before the
// PreSave handlers; obj is the object being saved, a pointer to the struct of
// the model, also when the method is promoted from an embedded struct. An
// error stops the save. QuerySet.Update, the bulk writes and loaddata do not
// run it.
type BeforeSaver interface {
	BeforeSave(ctx context.Context, obj any) error
}

// AfterSaver is implemented by a model that runs code at the end of each
// Create and Save of one of its objects, as a Django model does in an
// override of save after super().save() returned. AfterSave runs after the
// PostSave handlers, and Created tells it whether the save inserted a row;
// obj is as for BeforeSaver. QuerySet.Update, the bulk writes and loaddata do
// not run it.
type AfterSaver interface {
	AfterSave(ctx context.Context, obj any) error
}

// runBeforeSave calls the BeforeSave of the struct v when its model has one.
func runBeforeSave(ctx context.Context, v reflect.Value) error {
	obj := v.Addr().Interface()
	if s, ok := obj.(BeforeSaver); ok {
		return s.BeforeSave(ctx, obj)
	}
	return nil
}

// runAfterSave fires PostSave for the struct v and then calls the AfterSave
// of v when its model has one. created is the value of Created for both.
func runAfterSave(ctx context.Context, v reflect.Value, created bool) error {
	ctx = context.WithValue(ctx, createdKey{}, created)
	if err := fireSaveSignal(ctx, postSave, v); err != nil {
		return err
	}
	return runAfterSaver(ctx, v)
}

// runAfterSaver calls the AfterSave of the struct v when its model has one.
func runAfterSaver(ctx context.Context, v reflect.Value) error {
	obj := v.Addr().Interface()
	if s, ok := obj.(AfterSaver); ok {
		return s.AfterSave(ctx, obj)
	}
	return nil
}

// Create inserts obj as a new row. Any filters on the queryset are ignored.
// Fields with a default= that hold their zero value get the default,
// auto_now and auto_now_add fields are stamped, and the new content of the
// file fields is stored (see FieldFile). An auto primary key that is
// zero is assigned by the database and written back into obj; a non-zero one
// is inserted as given. PreSave and PostSave handlers are fired.
//
// Create saves with ForceInsert, as Django's create() saves with
// force_insert, and takes the other options of Save that an insert allows:
// ForceInsert with the ancestors to insert, and Assign.
func (qs *QuerySet[T]) Create(ctx context.Context, obj *T, opts ...SaveOption) error {
	return qs.q.create(ctx, obj, opts)
}

// create is Create of obj, a pointer to an instance of the model of q.
func (q *query) create(ctx context.Context, obj any, opts []SaveOption) error {
	q = q.forWrite()
	if q.err != nil {
		return q.err
	}
	v := reflect.ValueOf(obj).Elem()
	if len(opts) == 0 {
		return createObject(ctx, q.db, q.model, v)
	}
	return saveObject(ctx, q.db, q.model, v, append([]SaveOption{ForceInsert()}, opts...))
}

// createObject is Create of the struct v, an instance of m.
func createObject(ctx context.Context, db *DB, m *Model, v reflect.Value) error {
	ctx = withUsing(ctx, db)
	if err := runBeforeSave(ctx, v); err != nil {
		return err
	}
	return insertNew(ctx, db, m, v, saveExtras{})
}

// saveExtras holds what the options of Save add to the statements that write
// the tables of an object: the ancestors that ForceInsert names, whose
// tables get an INSERT without an UPDATE first, and the expressions of
// Assign by field.
type saveExtras struct {
	insertInto map[*Model]bool
	exprs      map[*Field]sqlNode
}

// insertNew is Create of the struct v, an instance of m, after BeforeSave.
func insertNew(ctx context.Context, db *DB, m *Model, v reflect.Value, x saveExtras) error {
	// PreSave runs first, so that a handler can still change the object.
	if err := fireSaveSignal(ctx, preSave, v); err != nil {
		return err
	}
	return insertFrom(ctx, db, m, v, 0, true, x)
}

// insertFrom inserts the struct v, an instance of m, into the tables of m
// from the one at index from of Model.tableParts on, with insertParts, and
// runs PostSave and AfterSave with Created set.
func insertFrom(ctx context.Context, db *DB, m *Model, v reflect.Value, from int, update bool, x saveExtras) error {
	m.syncParentKeys(v)
	if err := syncLoadedRelations(db, m, v, "save"); err != nil {
		return err
	}
	if err := checkInsertDeferred(m, v); err != nil {
		return err
	}
	for _, part := range m.tableParts()[from:] {
		if err := applyDefaults(ctx, v, part.fields); err != nil {
			return err
		}
		applyAutoNowOnCreate(v, part.fields, db.now())
		if err := applyPreSave(v, part.fields, true); err != nil {
			return err
		}
	}
	// Store new files after the stamps, which a function of Meta.UploadTo
	// can read, as Django's FileField.pre_save runs after the auto_now ones
	// of the fields before it.
	for _, part := range m.tableParts()[from:] {
		if err := commitFiles(m, v, part.fields); err != nil {
			return err
		}
	}
	if err := db.insertParts(ctx, m, v, from, update, x); err != nil {
		db.markForRollbackOnError(ctx, err)
		return err
	}
	// The row holds every field of v now.
	setDeferred(m, v, nil)
	setSaved(m, v, db.Alias())
	return runAfterSave(ctx, v, true)
}

// saveConfig collects the options of Save.
type saveConfig struct {
	updateFields []string
	// updateFieldsSet is set by UpdateFields, also without names.
	updateFieldsSet bool
	// forceInsert is set by ForceInsert, and insertInto holds the models
	// that it names.
	forceInsert bool
	insertInto  []any
	forceUpdate bool
	assigned    []assignment
}

// assignment is an expression that Assign gives a field.
type assignment struct {
	key   string
	value Expr
}

// SaveOption is an optional argument of Save.
type SaveOption func(*saveConfig)

// UpdateFields restricts Save to an UPDATE of the named fields, like Django's
// save(update_fields=[...]). An auto_now field is only stamped when it is
// named. The object must already exist: an UPDATE that matches no row is an
// error that wraps ErrNotUpdated. Without names, Save writes nothing: it runs
// no query and fires no PreSave or PostSave handler, as Django skips the save
// for an empty update_fields.
func UpdateFields(keys ...string) SaveOption {
	return func(c *saveConfig) {
		c.updateFields = append(c.updateFields, keys...)
		c.updateFieldsSet = true
	}
}

// Assign makes Save write the value of the expression value to the column
// of the field key in place of the value of the struct field, as Django saves
// an expression assigned to a model attribute:
//
//	qs.Save(ctx, &article, orm.Assign("pub_date", orm.Now()))
//	qs.Save(ctx, &article, orm.Assign("views", orm.F("views").Add(1)))
//
// Save writes the stored value back into the struct field, which the INSERT
// or UPDATE returns. An expression reads the columns of the table that holds
// the field. An INSERT cannot read them: Save refuses F() for a new row, as
// Django does. Aggregates and window expressions are refused, and so are
// fields across a relation. The field must not be the primary key or a
// generated field, and with UpdateFields it must be one of the named fields.
func Assign(key string, value Expr) SaveOption {
	return func(c *saveConfig) { c.assigned = append(c.assigned, assignment{key: key, value: value}) }
}

// assignedNodes resolves the expressions that Assign gives the fields of m,
// each against the table that holds its field, as the UPDATE of that table
// does. updateKeys are the keys of UpdateFields, which must name each
// assigned field.
func assignedNodes(db *DB, m *Model, assigned []assignment, updateKeys []string) (map[*Field]sqlNode, error) {
	if len(assigned) == 0 {
		return nil, nil
	}
	exprs := make(map[*Field]sqlNode, len(assigned))
	compilers := make(map[*Model]*compiler)
	for _, a := range assigned {
		f, ok := lookupField(m, a.key)
		if !ok || f.PrimaryKey || f.Generated != nil {
			return nil, &FieldError{
				Model:   m.Name(),
				Message: "cannot assign an expression to " + a.key + ": Assign needs a concrete field that is not a primary key or generated",
			}
		}
		if len(updateKeys) > 0 && !slices.ContainsFunc(updateKeys, func(key string) bool {
			named, ok := lookupField(m, key)
			return ok && named == f
		}) {
			return nil, &FieldError{
				Model:   m.Name(),
				Message: "cannot assign an expression to " + a.key + ": UpdateFields does not name it",
			}
		}
		owner := m.ConcreteModel()
		if f.inheritedFrom != nil {
			owner = f.inheritedFrom
		}
		c := compilers[owner]
		if c == nil {
			var err error
			if c, err = newQuery(db, owner).compile(); err != nil {
				return nil, err
			}
			compilers[owner] = c
		}
		n, err := c.assignedValue(f, a.value)
		if err != nil {
			return nil, err
		}
		exprs[f] = n
	}
	return exprs, nil
}

// ForceInsert makes Save insert the object as a new row without an UPDATE
// first, Django's save(force_insert=True): a row with the same primary key
// is an integrity error. Under multi-table inheritance the table of an
// ancestor still gets an UPDATE first when the object has a key, unless
// parents names the ancestor or a model that it descends from, Django's
// force_insert=(Parent,); AllParents names every ancestor. A value or a
// pointer of the struct of a model names the model, such as Place{}. Each
// one must be the saved model or one of its ancestors. ForceInsert cannot
// be combined with ForceUpdate or UpdateFields.
func ForceInsert(parents ...any) SaveOption {
	return func(c *saveConfig) {
		c.forceInsert = true
		c.insertInto = append(c.insertInto, parents...)
	}
}

// allParents is the type of AllParents.
type allParents struct{}

// AllParents passed to ForceInsert names every ancestor of the saved model,
// Django's force_insert=(models.Model,).
var AllParents = allParents{}

// ForceUpdate makes Save update the row of the object and never insert it,
// Django's save(force_update=True). When no row has the primary key of the
// object, Save returns an error that wraps ErrNotUpdated. The tables of the
// ancestors under multi-table inheritance are saved as without it, as in
// Django.
func ForceUpdate() SaveOption {
	return func(c *saveConfig) { c.forceUpdate = true }
}

// forcedInserts returns the ancestors of m whose tables ForceInsert gives an
// INSERT without an UPDATE first: the ones that are or descend from a model
// that members names, Django's _validate_force_insert and the
// issubclass(parent, force_insert) of _save_parents.
func forcedInserts(reg *Registry, m *Model, members []any) (map[*Model]bool, error) {
	if len(members) == 0 {
		return nil, nil
	}
	forced := make(map[*Model]bool)
	var bases []*Model
	for _, member := range members {
		if _, ok := member.(allParents); ok {
			for _, part := range m.tableParts() {
				forced[part.model] = true
			}
			continue
		}
		base, ok := reg.ModelOf(member)
		if !ok {
			return nil, fmt.Errorf("orm: save %s: invalid force_insert member: %s must be a model", m.Name(), nameOf(member))
		}
		if _, ok := m.structIndex(base); !ok {
			return nil, fmt.Errorf("orm: save %s: invalid force_insert member: %s must be a base of %s",
				m.Name(), base.Name(), m.Name())
		}
		bases = append(bases, base)
	}
	for _, part := range m.tableParts() {
		for _, base := range bases {
			if _, ok := part.model.structIndex(base); ok {
				forced[part.model] = true
			}
		}
	}
	return forced, nil
}

// Save writes obj to the database, like Django's Model.save(). An object
// whose primary key is zero is inserted, exactly as by Create. Otherwise its
// row is updated: auto_now fields are stamped and every field but the primary
// key is written, after the new content of its file fields is stored. When
// no row has that primary key, the object is inserted with it. PreSave and
// PostSave handlers are fired either way; Created tells a PostSave handler
// which of the two happened, and SavedFields tells both handlers the fields
// that the save is restricted to.
//
// An object loaded with Defer or Only is saved as with UpdateFields of its
// loaded fields, as Django does. A deferred field is written as well when it
// no longer holds its zero value, which marks it as assigned; a deferred field
// assigned its zero value keeps the stored value.
//
// The options ForceInsert, ForceUpdate and UpdateFields change this, and
// Meta.SelectOnSave checks with a SELECT that the row exists before the
// UPDATE. Assign saves an expression in place of the value of a field.
//
// Save is the per-object path. Update on a queryset writes only the fields it
// is given, to every matching row, without stamps or signals.
func (qs *QuerySet[T]) Save(ctx context.Context, obj *T, opts ...SaveOption) error {
	return qs.q.save(ctx, obj, opts)
}

// save is Save of obj, a pointer to an instance of the model of q.
func (q *query) save(ctx context.Context, obj any, opts []SaveOption) error {
	q = q.withInstanceHint(obj).forWrite()
	if q.err != nil {
		return q.err
	}
	return saveObject(ctx, q.db, q.model, reflect.ValueOf(obj).Elem(), opts)
}

// saveObject is Save of the struct v, an instance of m.
func saveObject(ctx context.Context, db *DB, m *Model, v reflect.Value, opts []SaveOption) error {
	ctx = withUsing(ctx, db)
	cfg := &saveConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	if err := runBeforeSave(ctx, v); err != nil {
		return err
	}
	if cfg.forceInsert && (cfg.forceUpdate || len(cfg.updateFields) > 0) {
		return fmt.Errorf("orm: save %s: cannot force both insert and updating in model saving", m.Name())
	}
	pk := m.PrimaryKey()
	if err := syncLoadedRelations(db, m, v, "save"); err != nil {
		return err
	}
	if cfg.updateFieldsSet && len(cfg.updateFields) == 0 {
		return runAfterSaver(context.WithValue(ctx, createdKey{}, false), v)
	}
	m.syncParentKeys(v)
	if pk == nil || pkUnset(pk, v.FieldByIndex(pk.Index)) {
		if len(cfg.updateFields) > 0 || cfg.forceUpdate {
			return fmt.Errorf("orm: save %s: cannot force an update in save() with no primary key", m.Name())
		}
		cfg.forceInsert = true
	}
	// An instance that records that it is not saved skips the UPDATE when
	// its key has a default, as Django's _save_table does.
	if pk != nil && !cfg.forceUpdate && len(cfg.updateFields) == 0 && (pk.HasDefault || pk.DBDefault != nil) {
		if s, ok := State(v.Addr().Interface()); ok && s.Adding {
			cfg.forceInsert = true
		}
	}
	exprs, err := assignedNodes(db, m, cfg.assigned, cfg.updateFields)
	if err != nil {
		return err
	}
	if cfg.forceInsert {
		forced, err := forcedInserts(db.Registry(), m, cfg.insertInto)
		if err != nil {
			return err
		}
		return insertNew(ctx, db, m, v, saveExtras{insertInto: forced, exprs: exprs})
	}
	fields, err := saveFields(m, cfg.updateFields)
	if err != nil {
		return err
	}
	forced := len(cfg.updateFields) > 0
	if forced {
		ctx = context.WithValue(ctx, savedFieldsKey{}, slices.Clone(cfg.updateFields))
	}
	if deferred := deferredStored(m, v); !forced && len(deferred) > 0 {
		fields = slices.DeleteFunc(fields, func(f *Field) bool {
			return slices.Contains(deferred, attname(f)) && v.FieldByIndex(f.Index).IsZero() && exprs[f] == nil
		})
		forced = true
		names := make([]string, len(fields))
		for i, f := range fields {
			names[i] = attname(f)
		}
		ctx = context.WithValue(ctx, savedFieldsKey{}, names)
	}
	if err := fireSaveSignal(ctx, preSave, v); err != nil {
		return err
	}
	now := db.now()
	for _, f := range fields {
		if f.AutoNow && isTemporalAutoKind(f.Kind) {
			stampTemporalAuto(v.FieldByIndex(f.Index), f.Kind, now)
		}
	}
	if err := applyPreSave(v, fields, false); err != nil {
		return err
	}
	if err := commitFiles(m, v, fields); err != nil {
		return err
	}
	// Each table is updated, the ones of the ancestors first, as Django's
	// _save_parents and _save_table do. The first table without a row of
	// the key gets an INSERT, and so do the tables after it. ForceUpdate
	// applies to the table of m alone.
	parts := m.tableParts()
	for i, part := range parts {
		part.syncLinks(v)
		own := part.only(fields)
		var updated bool
		if len(own) > 0 || !forced {
			updated, err = db.updatePart(ctx, m, part, v, own, forced || cfg.forceUpdate, exprs)
			if err != nil {
				db.markForRollbackOnError(ctx, err)
				return err
			}
		} else {
			// The save is restricted to fields of other tables, by
			// UpdateFields or by the deferred fields, and Django's
			// _do_update counts the row as updated without a query.
			updated = true
		}
		if updated {
			continue
		}
		if forced || cfg.forceUpdate && i == len(parts)-1 {
			msg := "save with update_fields did not affect any rows"
			if cfg.forceUpdate && i == len(parts)-1 {
				msg = "forced update did not affect any rows"
			}
			err := fmt.Errorf("orm: save %s: %s: %w", m.Name(), msg, ErrNotUpdated)
			db.markForRollbackOnError(ctx, err)
			return err
		}
		return insertFrom(ctx, db, m, v, i, false, saveExtras{exprs: exprs})
	}
	markLoaded(m, v, fields)
	setSaved(m, v, db.Alias())
	return runAfterSave(ctx, v, false)
}

// saveFields returns the fields Save writes: every field but the primary
// keys of the tables of m and the generated fields, or the ones named by
// UpdateFields. An update leaves out a generated field that UpdateFields
// names, as Django's _save_table does.
func saveFields(m *Model, keys []string) ([]*Field, error) {
	if len(keys) == 0 {
		fields := make([]*Field, 0, len(m.fields))
		for _, f := range m.fields {
			if !f.PrimaryKey && f.Generated == nil {
				fields = append(fields, f)
			}
		}
		return fields, nil
	}
	fields := make([]*Field, 0, len(keys))
	for _, key := range keys {
		f, ok := lookupField(m, key)
		if !ok || f.PrimaryKey {
			return nil, &FieldError{
				Model: m.Name(),
				Message: "the following fields do not exist in this model, are m2m fields, " +
					"primary keys, or are non-concrete fields: " + key,
			}
		}
		fields = append(fields, f)
	}
	return fields, nil
}

// updatePart writes fields of the struct v, the fields of part, to the row
// of the table of part with v's key, or checks that the row exists when
// there are no fields. It reports whether the row exists. With
// Meta.SelectOnSave of m and an update that is not forced, Django's
// _do_update checks that the row exists before the UPDATE, and again when
// the UPDATE reports no row. exprs holds the expressions of Assign.
func (db *DB) updatePart(ctx context.Context, m *Model, part tablePart, v reflect.Value, fields []*Field, forced bool,
	exprs map[*Field]sqlNode,
) (bool, error) {
	fields = slices.DeleteFunc(slices.Clone(fields), (*Field).IsGenerated)
	if len(fields) == 0 {
		return db.rowExists(ctx, m, part, v)
	}
	if !m.selectOnSave || forced {
		return db.updateRow(ctx, m, part, v, fields, exprs)
	}
	if exists, err := db.rowExists(ctx, m, part, v); err != nil || !exists {
		return false, err
	}
	if updated, err := db.updateRow(ctx, m, part, v, fields, exprs); err != nil || updated {
		return updated, err
	}
	return db.rowExists(ctx, m, part, v)
}

// insertParts inserts v into the tables of m from the one at index from of
// Model.tableParts on. With update, the table of an ancestor whose key v
// sets is updated instead when it has a row of that key, as Django's
// _save_parents does for an object created with its key, unless ForceInsert
// names the ancestor or its key has a default: Django skips the UPDATE of a
// new object whose key has a default. The table of a model with a parent
// whose table got an INSERT gets an INSERT as well.
func (db *DB) insertParts(ctx context.Context, m *Model, v reflect.Value, from int, update bool, x saveExtras) error {
	parts := m.tableParts()
	inserted := make(map[*Model]bool, len(parts))
	parentInserted := func(p mtiParent) bool { return inserted[p.link.Rel.Target] }
	for i := from; i < len(parts); i++ {
		part := parts[i]
		part.syncLinks(v)
		if update && i < len(parts)-1 && !x.insertInto[part.model] && !part.pk.HasDefault && part.pk.DBDefault == nil &&
			!slices.ContainsFunc(part.model.mtiParents, parentInserted) &&
			!pkUnset(part.pk, v.FieldByIndex(part.pk.Index)) {
			updated, err := db.updatePart(ctx, m, part, v, part.nonKey(), false, x.exprs)
			if err != nil {
				return err
			}
			if updated {
				continue
			}
		}
		inserted[part.model] = true
		if err := db.setNextOrder(ctx, m, part, v); err != nil {
			return err
		}
		if err := db.insert(ctx, m, part, []reflect.Value{v}, nil, insertExprs{x.exprs}); err != nil {
			return err
		}
	}
	return nil
}

// updateRow writes the given fields of the struct v to the row of the table
// of part with v's key. It reports whether such a row exists. The generated
// fields of the table whose expressions read one of fields get the values
// that the database computes, where it can return them, as Django's
// _save_table returns them. A field of exprs gets its expression, and its
// stored value is returned the same way.
func (db *DB) updateRow(ctx context.Context, m *Model, part tablePart, v reflect.Value, fields []*Field,
	exprs map[*Field]sqlNode,
) (bool, error) {
	w := newSQLWriter(db.dialect)
	w.write("UPDATE ")
	w.ident(part.model.Table())
	w.write(" SET ")
	for i, f := range fields {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
		w.write(" = ")
		if n, ok := exprs[f]; ok {
			n.render(w)
			continue
		}
		arg, err := bindField(db.dialect, f, v.FieldByIndex(f.Index).Interface())
		if err != nil {
			return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
		}
		w.param(arg)
	}
	// Qualify the key, as the UPDATE of QuerySet.Update does; Django's save
	// runs that UPDATE.
	w.write(" WHERE ")
	w.ident(part.model.Table())
	w.write(".")
	w.ident(part.pk.Column)
	w.write(" = ")
	pkArg, err := bindField(db.dialect, part.pk, v.FieldByIndex(part.pk.Index).Interface())
	if err != nil {
		return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
	}
	w.param(pkArg)
	returning, err := generatedReading(part, fields)
	if err != nil {
		return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
	}
	for _, f := range fields {
		if exprs[f] != nil {
			returning = append(returning, f)
		}
	}
	if len(returning) > 0 && db.dialect.SupportsReturning() {
		return db.updateReturning(ctx, m, v, returning, w)
	}
	result, err := db.conn(ctx).ExecContext(ctx, w.String(), w.args...)
	if err != nil {
		return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("orm: update %s: rows affected: %w", m.Name(), err)
	}
	return affected > 0, nil
}

// updateReturning runs the UPDATE of w with a RETURNING clause of the
// columns of returning and writes them into v. It reports whether the
// UPDATE found the row.
func (db *DB) updateReturning(ctx context.Context, m *Model, v reflect.Value, returning []*Field, w *sqlWriter) (bool, error) {
	w.write(" RETURNING ")
	targets := make([]any, len(returning))
	for i, f := range returning {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
		targets[i] = fieldTarget(db.dialect, v, f)
	}
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("orm: update %s: %w", m.Name(), db.classify(err))
		}
		return false, nil
	}
	if err := rows.Scan(targets...); err != nil {
		return false, fmt.Errorf("orm: update %s: %w", m.Name(), err)
	}
	markLoaded(m, v, returning)
	return true, rows.Close()
}

// insert writes the structs in objs, instances of m, as one INSERT
// statement into the table of part. All objects must agree on whether their
// auto key is set: when it is zero the column is left to the database and
// the generated keys are written back into the structs, where the dialect
// can return them. A field that leaves its column to its database default
// gets the returned value too. With a conflict clause that ignores
// conflicts a row that violates a constraint is skipped and nothing is
// written back; with one that updates them the keys of the updated rows are
// written back too. A field that exprs gives an expression in a row gets
// the expression there, and every row gets the stored value of the field.
func (db *DB) insert(ctx context.Context, m *Model, part tablePart, objs []reflect.Value, conflict *conflictClause,
	exprs insertExprs,
) error {
	if len(objs) == 0 {
		return nil
	}
	d := db.dialect
	pk := part.pk
	generated := pk != nil && pk.Kind == KindAuto && objs[0].FieldByIndex(pk.Index).IsZero()
	fields := insertFields(part, objs, generated, exprs)
	for _, f := range fields {
		for _, row := range exprs {
			if n, ok := row[f]; ok && readsColumn(n, func(colNode) bool { return true }) {
				return fmt.Errorf("orm: failed to insert expression on %s.%s: F() expressions can only be used to update, not to insert",
					m.Label(), f.Attr)
			}
		}
	}

	w := newSQLWriter(d)
	w.write("INSERT INTO ")
	w.ident(part.model.Table())
	switch {
	case len(fields) == 0:
		if len(objs) != 1 {
			return fmt.Errorf("orm: insert %s: a model without columns to insert is created one row at a time", m.Name())
		}
		w.write(" DEFAULT VALUES")
	case writeUnnestValues(w, fields, objs, exprs):
		// The rows travel as one array per column.
	default:
		if err := writeInsertValues(w, fields, objs, exprs); err != nil {
			return fmt.Errorf("orm: insert %s: %w", m.Name(), err)
		}
	}
	ignore := conflict != nil && conflict.ignore
	switch {
	case conflict == nil:
	case ignore:
		// A row of defaults has no value that could conflict.
		if len(fields) > 0 {
			w.write(" ON CONFLICT DO NOTHING")
		}
	default:
		conflict.writeUpdate(w)
	}

	var returning []*Field
	if !ignore && d.SupportsReturning() {
		if generated {
			returning = append(returning, pk)
		}
		for _, f := range part.fields {
			if f.DBDefault != nil || f.Generated != nil || exprs.has(f) && slices.Contains(fields, f) {
				returning = append(returning, f)
			}
		}
	}
	if len(returning) > 0 {
		w.write(" RETURNING ")
		for i, f := range returning {
			if i > 0 {
				w.write(", ")
			}
			w.ident(f.Column)
		}
		return db.insertReturning(ctx, m, returning, generated, objs, w)
	}
	result, err := db.conn(ctx).ExecContext(ctx, w.String(), w.args...)
	if err != nil {
		return fmt.Errorf("orm: insert %s: %w", m.Name(), err)
	}
	// Without RETURNING only the key of a single inserted row is known.
	if generated && conflict == nil && len(objs) == 1 {
		id, err := result.LastInsertId()
		if err != nil {
			return fmt.Errorf("orm: insert %s: last insert id: %w", m.Name(), err)
		}
		return writeBackAutoPK(objs[0].FieldByIndex(pk.Index), id, m.Name())
	}
	return nil
}

// conflictClause is the ON CONFLICT clause of an INSERT: DO NOTHING when
// ignore is set, else DO UPDATE SET of the update fields to the values of
// the new row on a conflict on the unique fields.
type conflictClause struct {
	ignore bool
	unique []*Field
	update []*Field
}

// writeUpdate writes the DO UPDATE clause of c, Django's
// on_conflict_suffix_sql for OnConflict.UPDATE.
func (c *conflictClause) writeUpdate(w *sqlWriter) {
	w.write(" ON CONFLICT(")
	for i, f := range c.unique {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
	}
	w.write(") DO UPDATE SET ")
	for i, f := range c.update {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
		w.write(" = EXCLUDED.")
		w.ident(f.Column)
	}
}

// insertExprs holds the expressions of Assign and AssignTo for the rows of
// an insert: the map at index r gives the fields of the r-th object that get
// one. A row past the end or with a nil map has none.
type insertExprs []map[*Field]sqlNode

// of returns the expression that row r gives f.
func (e insertExprs) of(r int, f *Field) (sqlNode, bool) {
	if r >= len(e) {
		return nil, false
	}
	n, ok := e[r][f]
	return n, ok
}

// has reports whether a row gives f an expression.
func (e insertExprs) has(f *Field) bool {
	return slices.ContainsFunc(e, func(row map[*Field]sqlNode) bool { return row[f] != nil })
}

// insertFields returns the fields of part whose columns an insert of objs
// names: all but a generated key, the generated fields and a column that
// every row leaves to its database default. Such a column stays when it is
// the last one of an insert of several rows, which DEFAULT VALUES cannot
// write, and when a row of exprs gives it an expression.
func insertFields(part tablePart, objs []reflect.Value, generated bool, exprs insertExprs) []*Field {
	all := make([]*Field, 0, len(part.fields))
	for _, f := range part.fields {
		if generated && f == part.pk || f.Generated != nil {
			continue
		}
		all = append(all, f)
	}
	fields := make([]*Field, 0, len(all))
	for i, f := range all {
		others := len(fields) + len(all) - i - 1
		if (len(objs) == 1 || others > 0) && !exprs.has(f) && allUseDBDefault(f, objs) {
			continue
		}
		fields = append(fields, f)
	}
	return fields
}

// allUseDBDefault reports whether every row of objs leaves the column of f
// to its database default.
func allUseDBDefault(f *Field, objs []reflect.Value) bool {
	if f.DBDefault == nil {
		return false
	}
	for _, obj := range objs {
		if !f.usesDBDefault(obj.FieldByIndex(f.Index)) {
			return false
		}
	}
	return true
}

// writeInsertValues writes the column list and the VALUES rows of an insert
// of the fields of objs. A row that leaves a column to its database default
// writes DEFAULT, or the default itself on a dialect without the keyword in
// a VALUES list, as Django's DatabaseDefault does. A field that exprs gives
// an expression in a row gets the expression there.
func writeInsertValues(w *sqlWriter, fields []*Field, objs []reflect.Value, exprs insertExprs) error {
	w.write(" (")
	for i, f := range fields {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
	}
	w.write(") VALUES ")
	keyword := dialectFeatures(w.d).DefaultKeywordInInsert
	defaults := map[*Field]string{}
	for r, obj := range objs {
		if r > 0 {
			w.write(", ")
		}
		w.write("(")
		for i, f := range fields {
			if i > 0 {
				w.write(", ")
			}
			if n, ok := exprs.of(r, f); ok {
				n.render(w)
				continue
			}
			fv := obj.FieldByIndex(f.Index)
			if !f.usesDBDefault(fv) {
				arg, err := bindField(w.d, f, fv.Interface())
				if err != nil {
					return err
				}
				w.param(arg)
				continue
			}
			if keyword {
				w.write("DEFAULT")
				continue
			}
			def, ok := defaults[f]
			if !ok {
				var err error
				if def, err = dbDefaultExprSQL(w.d, f); err != nil {
					return err
				}
				defaults[f] = def
			}
			w.write(def)
		}
		w.write(")")
	}
	return nil
}

// insertReturning runs an INSERT ... RETURNING of the columns of returning
// and writes them back into objs, whose rows the database returns in
// insertion order. With generated the first of returning is the auto key.
func (db *DB) insertReturning(ctx context.Context, m *Model, returning []*Field, generated bool, objs []reflect.Value, w *sqlWriter) error {
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return fmt.Errorf("orm: insert %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	i := 0
	for rows.Next() {
		if i >= len(objs) {
			i++
			continue
		}
		var id int64
		targets := make([]any, len(returning))
		for j, f := range returning {
			if j == 0 && generated {
				targets[j] = &id
				continue
			}
			targets[j] = fieldTarget(db.dialect, objs[i], f)
		}
		if err := rows.Scan(targets...); err != nil {
			return fmt.Errorf("orm: insert %s: %w", m.Name(), err)
		}
		if generated {
			if err := writeBackAutoPK(objs[i].FieldByIndex(returning[0].Index), id, m.Name()); err != nil {
				return err
			}
		}
		i++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("orm: insert %s: %w", m.Name(), db.classify(err))
	}
	if i != len(objs) {
		return fmt.Errorf("orm: insert %s: %d rows inserted, %d expected", m.Name(), i, len(objs))
	}
	return nil
}

// applyDefaults sets every field that has a default and holds its zero
// value to the default, as Django applies a default when the object is
// created. A relation holds its zero value while it has no key; an auto
// primary key never has a default.
//
// A Go zero value cannot be told apart from "not set": an explicit zero, such
// as Active=false against default=true, is replaced by the default. The
// functions of Meta.DefaultFunc get ctx; the first error stops.
func applyDefaults(ctx context.Context, v reflect.Value, fields []*Field) error {
	for _, f := range fields {
		if !f.HasDefault || f.Index == nil {
			continue
		}
		fv := v.FieldByIndex(f.Index)
		if f.Rel != nil {
			rel, ok := fv.Interface().(relationObject)
			if !ok || rel.Key() != nil {
				continue
			}
			key, err := f.DefaultValue(ctx)
			if err != nil {
				return err
			}
			if key != nil {
				setForwardKey(v, f, key)
			}
			continue
		}
		if !fv.IsZero() {
			continue
		}
		def, err := f.DefaultValue(ctx)
		if err != nil {
			return err
		}
		if f.custom != nil {
			if def != nil {
				if err := scanCustomInto(fv, def); err != nil {
					return fmt.Errorf("orm: field %s: default: %w", f.Name, err)
				}
			}
			continue
		}
		setFieldDefault(fv, def)
	}
	return nil
}

// setFieldDefault assigns the default def to the struct field fv: a value
// of the type of the field as it is, any other as setDefaultValue converts
// it.
func setFieldDefault(fv reflect.Value, def any) {
	if def == nil {
		return
	}
	if dv := reflect.ValueOf(def); dv.Type().AssignableTo(fv.Type()) {
		fv.Set(dv)
		return
	}
	setDefaultValue(fv, def)
}

// ApplyDefaults sets every field of obj, a *T of m, that has a default (a
// default= tag or Meta.DefaultFunc) and holds its zero value to the default, the values Django's Model() gives
// a new instance. Create does this itself; the admin calls it to show the
// read-only fields of an unsaved object. ctx goes to the functions of
// Meta.DefaultFunc.
func (m *Model) ApplyDefaults(ctx context.Context, obj any) error {
	return applyDefaults(ctx, reflect.ValueOf(obj).Elem(), m.fields)
}

// setDefaultValue assigns a parsed default value onto a struct field, matching
// the field's Go kind. Unhandled kinds leave the field untouched.
func setDefaultValue(fv reflect.Value, def any) {
	if fv.Kind() == reflect.Pointer {
		setKindDefaultValue(fv, def)
		return
	}
	switch d := def.(type) {
	case int64:
		switch fv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			fv.SetInt(d)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			fv.SetUint(uint64(d))
		}
	case bool:
		fv.SetBool(d)
	case string:
		if fv.Kind() == reflect.String {
			fv.SetString(d)
		} else {
			setKindDefaultValue(fv, def)
		}
	default:
		setKindDefaultValue(fv, def)
	}
}

// applyAutoNowOnCreate stamps every auto_now and auto_now_add field with now,
// for a row that is being inserted.
func applyAutoNowOnCreate(v reflect.Value, fields []*Field, now time.Time) {
	for _, f := range fields {
		if !isTemporalAutoKind(f.Kind) || (!f.AutoNow && !f.AutoNowAdd) {
			continue
		}
		stampTemporalAuto(v.FieldByIndex(f.Index), f.Kind, now)
	}
}

// writeBackAutoPK assigns the database-generated id into the auto primary-key
// struct field, handling both signed and unsigned integer kinds and a key
// of a custom value type, whose Scan gets the id.
func writeBackAutoPK(pkField reflect.Value, id int64, modelName string) error {
	switch pkField.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		pkField.SetInt(id)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		pkField.SetUint(uint64(id))
	default:
		if s, ok := pkField.Addr().Interface().(sql.Scanner); ok {
			return s.Scan(id)
		}
		return fmt.Errorf("orm: insert %s: cannot assign auto pk to %s field", modelName, pkField.Kind())
	}
	return nil
}

// pkFieldIsZero reports whether the primary key field value fv is unset. For
// an O2O primary key it inspects Key() rather than struct zero-ness, because
// an O2O with a loaded unsaved object has loaded=true yet Key()==nil.
func pkFieldIsZero(pk *Field, fv reflect.Value) bool {
	if pk.Rel != nil {
		if keyed, ok := fv.Interface().(interface{ Key() any }); ok {
			return keyed.Key() == nil
		}
	}
	return fv.IsZero()
}

// pkUnset reports whether fv, the struct field of the primary key pk of an
// instance, holds no key, as Django's "pk is None". The zero value is unset
// for an auto key, a relation, a pointer and a key that a default fills.
// The zero value of any other key is a key of its own, as Django saves an
// IntegerField primary key of 0.
func pkUnset(pk *Field, fv reflect.Value) bool {
	if !pkFieldIsZero(pk, fv) {
		return false
	}
	return pk.Kind == KindAuto || pk.Rel != nil || fv.Kind() == reflect.Pointer || pk.HasDefault || pk.DBDefault != nil
}

// rowExists reports whether a row with v's key exists in the table of part.
// Save uses it for a table whose only column is the key, such as the one of
// a model with a one-to-one primary key.
func (db *DB) rowExists(ctx context.Context, m *Model, part tablePart, v reflect.Value) (bool, error) {
	w := newSQLWriter(db.dialect)
	w.write("SELECT 1 FROM ")
	w.ident(part.model.Table())
	w.write(" WHERE ")
	w.ident(part.pk.Column)
	w.write(" = ")
	pkArg, err := bindField(db.dialect, part.pk, v.FieldByIndex(part.pk.Index).Interface())
	if err != nil {
		return false, fmt.Errorf("orm: save %s: %w", m.Name(), err)
	}
	w.param(pkArg)
	w.write(" LIMIT 1")
	rows, err := db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return false, fmt.Errorf("orm: save %s: %w", m.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	exists := rows.Next()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("orm: save %s: %w", m.Name(), err)
	}
	return exists, nil
}

// syncLoadedRelations checks every relation field of v, a struct of model m,
// that holds a loaded object with pk == 0. If the referenced object has since
// been saved (non-zero PK), its PK is copied back into the relation field; if
// it is still unsaved, the operation is rejected with Django's
// unsaved-related-object error. A relation with to_field= checks its loaded
// object whatever its key, and takes the value of that field of the object. A private field that holds an unsaved object
// is rejected too. operation names the operation in the error, e.g. "save".
func syncLoadedRelations(db *DB, m *Model, v reflect.Value, operation string) error {
	if err := checkRelationDatabases(db, m, v); err != nil {
		return err
	}
	return syncRelationsOf(db.Registry(), m, v, operation, nil)
}

// checkRelationDatabases asks the routers of db whether each object that a
// forward relation of v holds can be related to v, the check of Django's
// assignment of a related object. Without a router opinion the objects
// must record the same database, unless one of them records none. Go
// assigns a related object with SetObject, which knows no owner, so the
// check runs when the owner is saved.
func checkRelationDatabases(db *DB, m *Model, v reflect.Value) error {
	owner := v.Addr().Interface()
	if _, ok := State(owner); !ok && len(db.Router().Routers()) == 0 {
		return nil
	}
	for _, f := range m.fields {
		if f.Rel == nil || f.Rel.Target == nil {
			continue
		}
		holder, ok := v.FieldByIndex(f.Index).Interface().(interface{ loadedObject() (any, bool) })
		if !ok {
			continue
		}
		obj, loaded := holder.loadedObject()
		if !loaded || obj == nil || reflect.ValueOf(obj).IsNil() {
			continue
		}
		// As Django's assignment, an unsaved owner takes the database of
		// its write, here the one of this save, and an unsaved object the
		// database of a write next to the owner.
		assignStateDB(m, owner, db.Alias())
		assignStateDB(f.Rel.Target, obj, db.Router().DBForWrite(f.Rel.Target, Hints{"instance": owner}))
		if !db.Router().AllowRelation(obj, owner, nil) {
			return fmt.Errorf("orm: Cannot assign \"<%s: %s>\": the current database router prevents this relation.", f.Rel.Target.Name(), Label(f.Rel.Target, obj)) //nolint:revive,staticcheck // Django's message
		}
	}
	return nil
}

// syncRelationsOf checks the relation fields of v that only accepts as
// syncLoadedRelations does, Django's _prepare_related_fields_for_save with
// fields. A nil only checks every field. Otherwise the private fields are
// skipped: only accepts concrete fields.
func syncRelationsOf(reg *Registry, m *Model, v reflect.Value, operation string, only func(*Field) bool) error {
	for _, f := range m.fields {
		if f.Rel == nil || f.Rel.Target == nil || only != nil && !only(f) {
			continue
		}
		fv := v.FieldByIndex(f.Index)
		if loader, ok := fv.Addr().Interface().(relationLoader); ok {
			// Let Fetch of the saved row look the key up by its field.
			stampRelation(loader, f)
		}
		keyed, ok := fv.Interface().(interface{ Key() any })
		if !ok || (keyed.Key() != nil && f.Rel.targetKey == nil) {
			continue
		}
		objMeth := fv.MethodByName("Object")
		if !objMeth.IsValid() {
			continue
		}
		res := objMeth.Call(nil)
		if len(res) != 2 || !res[1].Bool() || res[0].IsNil() {
			continue
		}
		res[0] = unwrapInterface(res[0])
		targetPK, zero, err := extractModelPK(f.Rel.Target, res[0].Elem())
		if err != nil {
			return err
		}
		// Django checks for a pk of None: the text key "" of a key field
		// without a default is a key of its own.
		if zero && pkUnset(f.Rel.Target.PrimaryKey(), res[0].Elem().FieldByIndex(f.Rel.Target.PrimaryKey().Index)) {
			return unsavedRelatedError(operation, f.Attr)
		}
		if f.Rel.targetKey == nil {
			setForwardObject(v, f, res[0], targetPK)
			continue
		}
		// Under to_field=, the key is the value of that field of the
		// object, which the object can hold before its save; a key that
		// no longer matches the object drops it, as Django clears the
		// cached object.
		key, _ := fieldKey(f.Rel.Target.relatedKeyOf(f.Rel), res[0].Elem())
		switch cur := keyed.Key(); {
		case cur == nil:
			setForwardObject(v, f, res[0], key)
		case cur != normalizeKeyValue(key):
			setForwardKey(v, f, cur)
		}
	}
	if only != nil {
		return nil
	}
	for _, pf := range m.privateFields {
		holder, ok := v.FieldByIndex(pf.Index).Interface().(ObjectHolder)
		if !ok {
			continue
		}
		obj := holder.HeldObject()
		if obj == nil {
			continue
		}
		target, ok := reg.ModelOf(obj)
		if !ok {
			return fmt.Errorf("orm: field %s.%s holds %T, which is not a registered model", m.Name(), pf.Name, obj)
		}
		pk, zero, err := extractModelPK(target, reflect.Indirect(reflect.ValueOf(obj)))
		if err != nil {
			return err
		}
		// Django checks for a pk of None, and an empty text pk is a valid one.
		if _, text := pk.(string); zero && !text {
			return unsavedRelatedError(operation, pf.Attr)
		}
	}
	return nil
}

// unsavedRelatedError is Django's error for an operation on an object whose
// relation field attr holds an unsaved object.
func unsavedRelatedError(operation, attr string) error {
	return fmt.Errorf("orm: %s() prohibited to prevent data loss due to unsaved related object '%s'", operation, attr)
}
