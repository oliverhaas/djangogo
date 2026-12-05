package migrations

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// remakeTable rebuilds a SQLite table, the only way to change or drop a
// column there: create the new table under a temporary name, copy the rows,
// drop the old table, rename the new one, and create the indexes again.
//
// exprs maps a column of the new table to the SQL expression that fills it. A
// column without an entry is copied from the old column of the same name, and
// left to its NULL when the old table has no such column. A generated column
// is neither filled nor copied: the database computes it. Foreign keys are
// written into the new table from the state, and those of other tables keep
// pointing to the table by name.
func (e *SchemaEditor) remakeTable(ctx context.Context, state *ProjectState, oldMS, newMS *ModelState, exprs map[string]string) error {
	tmp := "new__" + orm.StripQuotes(newMS.Table)
	create, err := e.createTableSQL(state, newMS, tmp)
	if err != nil {
		return err
	}
	oldCols := map[string]bool{}
	for _, f := range oldMS.Fields {
		if f.IsManyToMany() {
			continue
		}
		oldCols[f.Column] = true
	}
	var targets, sources []string
	for _, f := range newMS.Fields {
		if f.IsManyToMany() || f.Generated != nil {
			continue
		}
		switch expr, ok := exprs[f.Column]; {
		case ok:
			targets, sources = append(targets, e.q(f.Column)), append(sources, expr)
		case oldCols[f.Column]:
			targets, sources = append(targets, e.q(f.Column)), append(sources, e.q(f.Column))
		}
	}
	stmts := []string{create}
	if len(targets) > 0 {
		stmts = append(stmts, "INSERT INTO "+e.q(tmp)+" ("+strings.Join(targets, ", ")+") SELECT "+
			strings.Join(sources, ", ")+" FROM "+e.q(oldMS.Table))
	}
	stmts = append(stmts, "DROP TABLE "+e.q(oldMS.Table), "ALTER TABLE "+e.q(tmp)+" RENAME TO "+e.q(newMS.Table))
	indexes, err := e.indexStatements(ctx, state, newMS)
	if err != nil {
		return err
	}
	return e.executeAll(ctx, append(stmts, indexes...)...)
}

// constraintNames returns the names of the PostgreSQL constraints of the
// given type ('u' unique, 'f' foreign key, 'c' check) that cover exactly
// columns, except the names in exclude. The database is asked because a
// constraint written inline keeps the name it got when it was created, even
// after its table or column is renamed. In collect mode, and when the lookup
// finds nothing, the name PostgreSQL would give by default is returned.
func (e *SchemaEditor) constraintNames(ctx context.Context, table string, columns []string, contype string, exclude ...string) ([]string, error) {
	_, relname := orm.SplitIdentifier(table)
	suffix := map[string]string{"u": "key", "f": "fkey", "c": "check"}[contype]
	fallback := []string{relname + "_" + strings.Join(columns, "_") + "_" + suffix}
	if contype == "p" {
		fallback = []string{relname + "_pkey"}
	}
	if e.collecting {
		return slices.DeleteFunc(fallback, func(name string) bool { return slices.Contains(exclude, name) }), nil
	}
	const query = `SELECT c.conname FROM pg_constraint c
JOIN pg_class t ON t.oid = c.conrelid
WHERE t.relname = $1 AND pg_table_is_visible(t.oid) AND c.contype::text = $2
AND (SELECT string_agg(a.attname::text, ',' ORDER BY k.ord)
     FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord)
     JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum) = $3
ORDER BY c.conname`
	rows, err := e.run.QueryContext(ctx, query, relname, contype, strings.Join(columns, ","))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return fallback, nil
	}
	return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(exclude, name) }), nil
}

// likeIndexed reports whether the column of f gets a second index with a
// pattern operator class on PostgreSQL, as in Django: f has db_index or is
// unique, and its column is varchar or text. The collation is not checked.
func (e *SchemaEditor) likeIndexed(f FieldState) bool {
	return (indexedField(f) || uniqueField(f)) && orm.PatternOps(e.dialect, toOrmField(f)) != ""
}

// likeIndexSQL returns the statement that creates the index with a pattern
// operator class of the column of f on table, Django's
// _create_like_index_sql, or "" when the column gets none. A column with a
// nondeterministic collation gets none, as PostgreSQL rejects such an index.
// In collect mode, without a database to ask, a collation counts as
// deterministic.
func (e *SchemaEditor) likeIndexSQL(ctx context.Context, table string, f FieldState, tablespace string) (string, error) {
	if !e.likeIndexed(f) {
		return "", nil
	}
	if f.DBCollation != "" && !e.collecting {
		ok, err := orm.DeterministicCollation(ctx, e.run, f.DBCollation)
		if err != nil || !ok {
			return "", err
		}
	}
	name := orm.LikeIndexName(e.dialect, table, f.Column)
	opclass := orm.PatternOps(e.dialect, toOrmField(f))
	return e.withTablespace("CREATE INDEX "+e.q(name)+" ON "+e.q(table)+" ("+e.q(f.Column)+" "+opclass+")", tablespace, false), nil
}

// createLikeIndex creates the index with a pattern operator class of the
// column of f on table in tablespace, when the column gets one.
func (e *SchemaEditor) createLikeIndex(ctx context.Context, table string, f FieldState, tablespace string) error {
	like, err := e.likeIndexSQL(ctx, table, f, tablespace)
	if err != nil || like == "" {
		return err
	}
	return e.Execute(ctx, like)
}

// dropLikeIndex drops the index with a pattern operator class of column of
// table.
func (e *SchemaEditor) dropLikeIndex(ctx context.Context, table, column string) error {
	return e.Execute(ctx, e.dropIndexSQL(orm.LikeIndexName(e.dialect, table, column)))
}

// changingIndexedTextType reports whether the column of an indexed or unique
// varchar or text field changes to a type that its index with a pattern
// operator class does not fit, Django's
// _is_changing_type_of_indexed_text_column.
func (e *SchemaEditor) changingIndexedTextType(oldF, newF FieldState) bool {
	return e.likeIndexed(oldF) &&
		orm.PatternOps(e.dialect, toOrmField(oldF)) != orm.PatternOps(e.dialect, toOrmField(newF))
}

// fieldIndexNames returns the names of the indexes that db_index gave the
// column of f on the table of ms: the non-unique single-column b-tree indexes
// of the column, without those of ms.Indexes, as Django's alter_field finds
// them. The database is asked, so that an index of another name goes too,
// the one with a pattern operator class among them. In collect mode the
// derived names are returned.
func (e *SchemaEditor) fieldIndexNames(ctx context.Context, ms *ModelState, f FieldState) ([]string, error) {
	if e.collecting {
		names := []string{e.fieldIndexName(ms.Table, f.Column)}
		if e.likeIndexed(f) {
			names = append(names, orm.LikeIndexName(e.dialect, ms.Table, f.Column))
		}
		return names, nil
	}
	_, relname := orm.SplitIdentifier(ms.Table)
	const query = `SELECT i.relname FROM pg_index ix
JOIN pg_class i ON i.oid = ix.indexrelid
JOIN pg_class t ON t.oid = ix.indrelid
JOIN pg_am am ON am.oid = i.relam
JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = ix.indkey[0]
WHERE t.relname = $1 AND pg_table_is_visible(t.oid) AND a.attname = $2
AND am.amname = 'btree' AND ix.indnatts = 1 AND NOT ix.indisunique AND NOT ix.indisprimary
ORDER BY i.relname`
	rows, err := e.run.QueryContext(ctx, query, relname, f.Column)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(ms.Indexes, func(idx Index) bool { return idx.Name == name }) {
			names = append(names, name)
		}
	}
	return names, rows.Err()
}

// dropAutoIncrement removes the generated key of the auto column of table:
// the identity of a column that Django created, and the sequence of a
// BIGSERIAL column with its default, as Django's sql_drop_indentity and
// sql_delete_sequence do.
func (e *SchemaEditor) dropAutoIncrement(ctx context.Context, table, column string) error {
	if err := e.Execute(ctx, "ALTER TABLE "+e.q(table)+" ALTER COLUMN "+e.q(column)+" DROP IDENTITY IF EXISTS"); err != nil {
		return err
	}
	seq, err := e.serialSequence(ctx, table, column)
	if err != nil || seq == "" {
		return err
	}
	return e.Execute(ctx, "DROP SEQUENCE IF EXISTS "+seq+" CASCADE")
}

// serialSequence returns the name of the sequence that fills column of
// table, formatted for SQL, or "" when there is none. While SQL is only
// collected it returns the name PostgreSQL gives the sequence of a
// BIGSERIAL column.
func (e *SchemaEditor) serialSequence(ctx context.Context, table, column string) (string, error) {
	if e.collecting {
		_, relname := orm.SplitIdentifier(table)
		return e.q(relname + "_" + orm.StripQuotes(column) + "_seq"), nil
	}
	var seq sql.NullString
	err := e.run.QueryRowContext(ctx, "SELECT pg_get_serial_sequence($1, $2)", e.q(table), orm.StripQuotes(column)).Scan(&seq)
	return seq.String, err
}

// addAutoIncrement makes the column of table an identity column, Django's
// sql_add_identity. The identity continues after the largest existing key,
// so that the next insert does not fail on a duplicate key.
func (e *SchemaEditor) addAutoIncrement(ctx context.Context, table, column string) error {
	col := e.q(column)
	if err := e.Execute(ctx, "ALTER TABLE "+e.q(table)+" ALTER COLUMN "+col+" ADD GENERATED BY DEFAULT AS IDENTITY"); err != nil {
		return err
	}
	tableLit, err := quoteValue(e.dialect, e.q(table))
	if err != nil {
		return err
	}
	columnLit, err := quoteValue(e.dialect, orm.StripQuotes(column))
	if err != nil {
		return err
	}
	return e.Execute(ctx, "SELECT setval(pg_get_serial_sequence("+tableLit+", "+columnLit+"), coalesce(max("+col+"), 0) + 1, false) FROM "+e.q(table))
}

// setConstraintsImmediate runs the deferred checks of the named constraints
// of table now. PostgreSQL refuses to alter a table with pending checks. The
// names take the namespace of a qualified table, as in Django's
// sql_create_column_inline_fk.
func (e *SchemaEditor) setConstraintsImmediate(ctx context.Context, table string, names ...string) error {
	namespace, _ := orm.SplitIdentifier(table)
	qualified := make([]string, len(names))
	for i, name := range names {
		qualified[i] = e.q(name)
		if namespace != "" {
			qualified[i] = e.q(namespace) + "." + qualified[i]
		}
	}
	return e.Execute(ctx, "SET CONSTRAINTS "+strings.Join(qualified, ", ")+" IMMEDIATE")
}

// dropConstraints drops every constraint of the given type on the column,
// except the constraints named in exclude.
func (e *SchemaEditor) dropConstraints(ctx context.Context, table, column, contype string, exclude ...string) error {
	names, err := e.constraintNames(ctx, table, []string{column}, contype, exclude...)
	if err != nil {
		return err
	}
	for _, name := range names {
		if contype == "f" {
			// The deferred checks of a foreign key run before it is
			// dropped, so the same transaction can drop it after a change
			// of its data, as Django's sql_delete_fk does.
			if err := e.setConstraintsImmediate(ctx, table, name); err != nil {
				return err
			}
		}
		if err := e.Execute(ctx, "ALTER TABLE "+e.q(table)+" DROP CONSTRAINT "+e.q(name)); err != nil {
			return err
		}
	}
	return nil
}

// alterFieldPostgres alters a column in place with ALTER TABLE ... ALTER
// COLUMN, so the table is not rewritten more than PostgreSQL needs. The steps
// follow Django's schema editor: drop what depends on the old definition,
// rename, change the type, change NULL, then add what the new definition needs.
// A new type of a primary key or unique field also changes the columns of the
// foreign keys that refer to it, with their foreign key constraints dropped
// meanwhile.
func (e *SchemaEditor) alterFieldPostgres(ctx context.Context, from, state *ProjectState, oldMS, newMS *ModelState, oldF, newF FieldState, oneOff any) error {
	table := newMS.Table
	alter := "ALTER TABLE " + e.q(table) + " "
	typeChanged := e.bareType(oldF) != e.bareType(newF)
	oldAuto, newAuto := oldF.Kind == orm.KindAuto, newF.Kind == orm.KindAuto
	becamePK := !oldF.PrimaryKey && newF.PrimaryKey
	if oldAuto && !newAuto {
		if err := e.dropAutoIncrement(ctx, oldMS.Table, oldF.Column); err != nil {
			return err
		}
	}
	var referrers []referrer
	if typeChanged && ((oldF.PrimaryKey && newF.PrimaryKey) || (oldF.Unique && newF.Unique)) {
		referrers = referrersOf(from, state, newMS.Label(), newF)
	}
	for _, r := range referrers {
		if r.old.hasFKConstraint() {
			if err := e.dropConstraints(ctx, r.model.Table, r.old.Column, "f"); err != nil {
				return err
			}
		}
	}
	relChanged := typeChanged || oldF.IsRelation() != newF.IsRelation() || oldF.RelTo != newF.RelTo ||
		oldF.RelToField != newF.RelToField || oldF.RelOnDelete != newF.RelOnDelete ||
		oldF.RelNoDBConstraint != newF.RelNoDBConstraint
	renamed := oldF.Column != newF.Column

	switch {
	case oldF.hasFKConstraint() && relChanged:
		if err := e.dropConstraints(ctx, table, oldF.Column, "f"); err != nil {
			return err
		}
	case oldF.hasFKConstraint():
		// Django drops and re-adds the foreign key of every altered column,
		// which checks the rows again. The schema editor keeps the key and
		// runs its deferred checks now, so that the same transaction can
		// alter the column after a change of its data.
		names, err := e.constraintNames(ctx, table, []string{oldF.Column}, "f")
		if err != nil {
			return err
		}
		if err := e.setConstraintsImmediate(ctx, table, names...); err != nil {
			return err
		}
	}
	// likeDropped records that the index with a pattern operator class of
	// the old column is gone.
	likeDropped := false
	switch {
	case shouldIndex(oldF) && !shouldIndex(newF):
		names, err := e.fieldIndexNames(ctx, oldMS, oldF)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := e.Execute(ctx, e.dropIndexSQL(name)); err != nil {
				return err
			}
		}
		likeDropped = true
	case shouldIndex(oldF) && renamed:
		if err := e.Execute(ctx, e.dropIndexSQL(e.fieldIndexName(oldMS.Table, oldF.Column))); err != nil {
			return err
		}
	}
	if renamed && !likeDropped && e.likeIndexed(oldF) {
		// The index takes the name of the new column below.
		if err := e.dropLikeIndex(ctx, oldMS.Table, oldF.Column); err != nil {
			return err
		}
		likeDropped = true
	}
	// The constraints of Meta.Constraints on the column stay, as in Django.
	metaNames := oldMS.constraintNames()
	if oldF.Unique && (!newF.Unique || becamePK) {
		if err := e.dropConstraints(ctx, table, oldF.Column, "u", metaNames...); err != nil {
			return err
		}
	}
	if positiveCheck(oldF) && !positiveCheck(newF) {
		if err := e.dropConstraints(ctx, table, oldF.Column, "c", metaNames...); err != nil {
			return err
		}
	}
	col := e.q(newF.Column)
	if renamed {
		if err := e.Execute(ctx, alter+"RENAME COLUMN "+e.q(oldF.Column)+" TO "+col); err != nil {
			return err
		}
	}
	changingText := e.changingIndexedTextType(oldF, newF)
	if typeChanged {
		if changingText && !likeDropped {
			if err := e.dropLikeIndex(ctx, oldMS.Table, oldF.Column); err != nil {
				return err
			}
			likeDropped = true
		}
		if err := e.Execute(ctx, alter+e.alterTypeSQL(col, oldF, newF)); err != nil {
			return err
		}
		for _, r := range referrers {
			if err := e.retypeColumn(ctx, r.model, r.old, r.new); err != nil {
				return err
			}
		}
	}
	if !dbDefaultsEqual(oldF.DBDefault, newF.DBDefault) {
		stmt := alter + "ALTER COLUMN " + col + " DROP DEFAULT"
		if newF.DBDefault != nil {
			dbDef, err := e.dbDefaultSQL(newF)
			if err != nil {
				return err
			}
			stmt = alter + "ALTER COLUMN " + col + " SET DEFAULT " + dbDef
		}
		if err := e.Execute(ctx, stmt); err != nil {
			return err
		}
	}
	switch {
	case oldF.Null && !newF.Null:
		fill, err := e.nullFill(newF, oneOff)
		if err != nil {
			return err
		}
		if fill != "" {
			if err := e.Execute(ctx, "UPDATE "+e.q(table)+" SET "+col+" = "+fill+" WHERE "+col+" IS NULL"); err != nil {
				return err
			}
			// The deferred checks run now, so that the ALTER TABLE below
			// finds no pending trigger events, as Django's
			// sql_update_with_default does.
			if err := e.Execute(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
				return err
			}
		}
		if err := e.Execute(ctx, alter+"ALTER COLUMN "+col+" SET NOT NULL"); err != nil {
			return err
		}
	case !oldF.Null && newF.Null:
		if err := e.Execute(ctx, alter+"ALTER COLUMN "+col+" DROP NOT NULL"); err != nil {
			return err
		}
	}
	if newAuto && !oldAuto {
		if err := e.addAutoIncrement(ctx, table, newF.Column); err != nil {
			return err
		}
	}
	if oldF.PrimaryKey && !newF.PrimaryKey {
		if err := e.dropConstraints(ctx, table, newF.Column, "p"); err != nil {
			return err
		}
	}
	if positiveCheck(newF) && !positiveCheck(oldF) {
		name := orm.CreateIndexName(table, []string{newF.Column}, "_check", orm.MaxNameLength(e.dialect))
		if err := e.Execute(ctx, alter+"ADD CONSTRAINT "+e.q(name)+" CHECK ("+col+" >= 0)"); err != nil {
			return err
		}
	}
	if newF.Unique && !newF.PrimaryKey && (!oldF.Unique || oldF.PrimaryKey) {
		name := orm.CreateIndexName(table, []string{newF.Column}, "_uniq", orm.MaxNameLength(e.dialect))
		if err := e.Execute(ctx, alter+"ADD CONSTRAINT "+e.q(name)+" UNIQUE ("+col+")"); err != nil {
			return err
		}
	}
	if shouldIndex(newF) && (!shouldIndex(oldF) || renamed) {
		if err := e.Execute(ctx, e.fieldIndexSQL(newMS, newF)); err != nil {
			return err
		}
	}
	if becamePK {
		name := orm.CreateIndexName(table, []string{newF.Column}, "_pk", orm.MaxNameLength(e.dialect))
		if err := e.Execute(ctx, alter+"ADD CONSTRAINT "+e.q(name)+" PRIMARY KEY ("+col+")"); err != nil {
			return err
		}
	}
	if newF.hasFKConstraint() && relChanged {
		if err := e.addForeignKey(ctx, state, table, newF); err != nil {
			return err
		}
	}
	for _, r := range referrers {
		if r.new.hasFKConstraint() {
			if err := e.addForeignKey(ctx, state, r.model.Table, r.new); err != nil {
				return err
			}
		}
	}
	if err := e.alterLikeIndex(ctx, table, oldF, newF, changingText, likeDropped, e.indexTablespace(newMS, newF)); err != nil {
		return err
	}
	if renamed {
		return e.renameUniqueTogether(ctx, oldMS, newMS)
	}
	return nil
}

// alterLikeIndex creates the index with a pattern operator class of the
// column of newF on table when the column gains an index or a unique
// constraint, changes its type or its name, and drops the one of oldF when
// the column loses both, as Django's PostgreSQL alter_field does. changingText
// reports a type change that the index does not fit, likeDropped that the
// index of the old column is gone. The new index goes to tablespace.
func (e *SchemaEditor) alterLikeIndex(ctx context.Context, table string, oldF, newF FieldState, changingText, likeDropped bool, tablespace string) error {
	gained := !indexedField(oldF) && !uniqueField(oldF) && indexedField(newF) || !uniqueField(oldF) && uniqueField(newF)
	if gained || changingText || oldF.Column != newF.Column {
		if err := e.createLikeIndex(ctx, table, newF, tablespace); err != nil {
			return err
		}
	}
	if uniqueField(oldF) && !indexedField(newF) && !uniqueField(newF) && !likeDropped {
		return e.dropLikeIndex(ctx, table, oldF.Column)
	}
	return nil
}

// referrer is a foreign key whose column refers to a field that changes
// type, in its old and its new state.
type referrer struct {
	model    *ModelState
	old, new FieldState
	// through is the old state of an auto-created many-to-many table, whose
	// new state is model, or nil for the foreign key of a model.
	through *ModelState
}

// referrersOf returns the foreign keys of the state to whose columns refer
// to the field key of the model label, and in turn those that refer to such
// a foreign key when it is a primary key or unique. The old definition of
// each comes from the state from. For a primary key it also returns the
// changed columns of the auto-created many-to-many tables that refer to it.
func referrersOf(from, to *ProjectState, label string, key FieldState) []referrer {
	var out []referrer
	if key.PrimaryKey {
		out = throughReferrers(from, to, label)
	}
	for _, ref := range to.referringKeys(label, key.Name, key.PrimaryKey) {
		r := referrer{model: ref.model, old: *ref.field, new: *ref.field}
		if ms, ok := from.Models[ref.model.Label()]; ok {
			if f, ok := ms.FieldByName(ref.field.Name); ok {
				r.old = *f
			}
		}
		if sameColumnType(r.old, r.new) {
			continue
		}
		out = append(out, r)
		if r.new.PrimaryKey || r.new.Unique {
			out = append(out, referrersOf(from, to, ref.model.Label(), r.new)...)
		}
	}
	return out
}

// alterTypeSQL returns the ALTER COLUMN clause that changes the type of the
// quoted column col from that of oldF to that of newF, with the collation of
// newF, Django's sql_alter_column_type. Django adds USING only when the base
// type changes, so a new varchar length or numeric precision stays a cheap
// metadata change. The cast is to the type without its collation. A
// generated column gets no USING: the database computes it again.
func (e *SchemaEditor) alterTypeSQL(col string, oldF, newF FieldState) string {
	typ := e.bareType(newF)
	clause := "ALTER COLUMN " + col + " TYPE " + typ
	cast, _, _ := strings.Cut(typ, " COLLATE ")
	oldBase, _, _ := strings.Cut(e.bareType(oldF), "(")
	oldBase, _, _ = strings.Cut(oldBase, " COLLATE ")
	if newBase, _, _ := strings.Cut(cast, "("); oldBase != newBase && newF.Generated == nil {
		clause += " USING " + col + "::" + cast
	}
	return clause
}

// throughReferrers returns the columns of the auto-created many-to-many
// tables that refer to the primary key of the model label and whose type
// differs between the states from and to.
func throughReferrers(from, to *ProjectState, label string) []referrer {
	var out []referrer
	for _, l := range to.Order {
		ms, oldMS := to.Models[l], from.Models[l]
		if oldMS == nil {
			continue
		}
		for _, f := range ms.Fields {
			if !f.HasAutoThrough() || (l != label && f.RelTo != label) {
				continue
			}
			oldF, ok := oldMS.FieldByName(f.Name)
			if !ok || !oldF.HasAutoThrough() {
				continue
			}
			oldTh, errOld := autoThroughModelState(from, oldMS, *oldF)
			newTh, errNew := autoThroughModelState(to, ms, f)
			if errOld != nil || errNew != nil {
				continue
			}
			for i := 1; i < len(newTh.Fields); i++ {
				o, n := oldTh.Fields[i], newTh.Fields[i]
				if n.RelTo == label && o.Column == n.Column && !sameColumnType(o, n) {
					out = append(out, referrer{model: newTh, old: o, new: n, through: oldTh})
				}
			}
		}
	}
	return out
}

// retypeColumn changes the type of the column of a foreign key from that of
// oldF to that of newF, with the CHECK of a positive integer kind. ms is the
// model of the foreign key.
func (e *SchemaEditor) retypeColumn(ctx context.Context, ms *ModelState, oldF, newF FieldState) error {
	table := ms.Table
	alter := "ALTER TABLE " + e.q(table) + " "
	if positiveCheck(oldF) && !positiveCheck(newF) {
		if err := e.dropConstraints(ctx, table, oldF.Column, "c"); err != nil {
			return err
		}
	}
	changingText := e.changingIndexedTextType(oldF, newF)
	if changingText {
		if err := e.dropLikeIndex(ctx, table, oldF.Column); err != nil {
			return err
		}
	}
	col := e.q(newF.Column)
	if err := e.Execute(ctx, alter+e.alterTypeSQL(col, oldF, newF)); err != nil {
		return err
	}
	if changingText {
		// Django drops the index and leaves it out; the column gets the one
		// that a new table would have.
		if err := e.createLikeIndex(ctx, table, newF, e.indexTablespace(ms, newF)); err != nil {
			return err
		}
	}
	if positiveCheck(newF) && !positiveCheck(oldF) {
		name := orm.CreateIndexName(table, []string{newF.Column}, "_check", orm.MaxNameLength(e.dialect))
		return e.Execute(ctx, alter+"ADD CONSTRAINT "+e.q(name)+" CHECK ("+col+" >= 0)")
	}
	return nil
}

// positiveCheck reports whether the column of f carries the CHECK ("col" >=
// 0) of a positive integer kind, Django's db_check of the positive fields.
func positiveCheck(f FieldState) bool {
	switch f.Kind {
	case orm.KindPositiveSmallInt, orm.KindPositiveInt, orm.KindPositiveBigInt:
		return true
	default:
		return false
	}
}

// addForeignKey adds a named FOREIGN KEY constraint for f. The name follows
// Django: table, column, digest, and "_fk_<target table>_<target column>",
// where the target column is that of the target key of f.
func (e *SchemaEditor) addForeignKey(ctx context.Context, state *ProjectState, table string, f FieldState) error {
	target, key, err := state.relatedKey(f)
	if err != nil {
		return err
	}
	ref, err := e.referencesClause(state, f)
	if err != nil {
		return err
	}
	name := fkName(e.dialect, table, f.Column, target.Table, key.Column)
	return e.Execute(ctx, "ALTER TABLE "+e.q(table)+" ADD CONSTRAINT "+e.q(name)+
		" FOREIGN KEY ("+e.q(f.Column)+") "+ref)
}

// fkName returns the name of the FOREIGN KEY constraint of column of table
// that refers to toTable(toColumn), Django's _fk_constraint_name.
func fkName(d orm.Dialect, table, column, toTable, toColumn string) string {
	_, toTable = orm.SplitIdentifier(toTable)
	return orm.CreateIndexName(table, []string{column}, "_fk_"+toTable+"_"+toColumn, orm.MaxNameLength(d))
}

// fkConstraintName returns the name of the FOREIGN KEY constraint of the
// relation field f of table.
func (e *SchemaEditor) fkConstraintName(state *ProjectState, table string, f FieldState) (string, error) {
	target, key, err := state.relatedKey(f)
	if err != nil {
		return "", err
	}
	return fkName(e.dialect, table, f.Column, target.Table, key.Column), nil
}

// renameUniqueTogether renames the unique-together constraints whose computed
// name changed with a column. The single-column indexes are handled by the
// caller, so only the trailing unique entries are compared.
func (e *SchemaEditor) renameUniqueTogether(ctx context.Context, oldMS, newMS *ModelState) error {
	if len(oldMS.UniqueTogether) != len(newMS.UniqueTogether) {
		return nil
	}
	for i := range oldMS.UniqueTogether {
		oldCols, err := oldMS.columns(oldMS.UniqueTogether[i])
		if err != nil {
			return err
		}
		newCols, err := newMS.columns(newMS.UniqueTogether[i])
		if err != nil {
			return err
		}
		oldName, newName := e.uniqueTogetherName(oldMS.Table, oldCols), e.uniqueTogetherName(newMS.Table, newCols)
		if oldName == newName {
			continue
		}
		stmt := "ALTER TABLE " + e.q(newMS.Table) + " RENAME CONSTRAINT " + e.q(oldName) + " TO " + e.q(newName)
		if err := e.Execute(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
