package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// sqlRunner is the part of *sql.Tx the schema editor uses.
type sqlRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// SchemaEditor turns schema changes into DDL for one dialect and executes it
// inside the transaction of the running migration, the counterpart of
// Django's schema editor. In collect mode it records the statements instead
// of executing them, which is how sqlmigrate works.
//
// Identifiers are always quoted by the dialect. Values (defaults) are written
// as escaped literals, because DDL statements take no bind parameters.
type SchemaEditor struct {
	dialect orm.Dialect
	run     sqlRunner
	// conn is the connection of a non-atomic migration, whose statements run
	// outside a transaction. It is nil inside a transaction.
	conn       *sql.Conn
	base       *orm.DB
	txDB       *orm.DB
	collecting bool
	collected  []string
	// alias names the database the editor changes, Django's
	// schema_editor.connection.alias.
	alias string
	// router decides whether an operation runs on the database.
	router *orm.ConnectionRouter
	// registry holds the default tablespaces in collect mode, which has no
	// database; otherwise they come from the registry of base.
	registry *orm.Registry
}

// Dialect returns the dialect the editor writes SQL for.
func (e *SchemaEditor) Dialect() orm.Dialect { return e.dialect }

// Collecting reports whether the editor records SQL instead of executing it.
func (e *SchemaEditor) Collecting() bool { return e.collecting }

// CollectedSQL returns the statements and comments recorded in collect mode.
func (e *SchemaEditor) CollectedSQL() []string { return e.collected }

// Execute runs one statement in the migration transaction, or records it in
// collect mode. Custom operations use it for their own SQL. It first logs
// the statement at the level Debug, as Django's django.db.backends.schema
// logger does: "sql; (params args)", with the attributes sql and params, to
// the query logger of the database (orm.DB.QueryLogger), or to
// slog.Default() in collect mode without a database.
func (e *SchemaEditor) Execute(ctx context.Context, query string, args ...any) error {
	e.logStatement(ctx, query, args)
	if e.collecting {
		stmt := strings.TrimRight(strings.TrimSpace(query), ";")
		e.collected = append(e.collected, stmt+";")
		return nil
	}
	if _, err := e.run.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("%w (statement: %s)", err, query)
	}
	return nil
}

// logStatement writes the debug record of a statement that Execute runs.
func (e *SchemaEditor) logStatement(ctx context.Context, query string, args []any) {
	logger := slog.Default()
	if e.base != nil {
		logger = e.base.QueryLogger()
	}
	if !logger.Enabled(ctx, slog.LevelDebug) {
		return
	}
	params := "None"
	if args != nil {
		params = fmt.Sprint(args)
	}
	logger.LogAttrs(ctx, slog.LevelDebug, query+"; (params "+params+")",
		slog.String("sql", query), slog.Any("params", args))
}

// DB returns a database handle bound to the migration transaction, for data
// migrations. In a non-atomic migration the handle runs outside a
// transaction, and its Atomic method begins one. DB fails in collect mode,
// where no database is used.
func (e *SchemaEditor) DB() (*orm.DB, error) {
	if e.collecting || e.base == nil {
		return nil, errors.New("migrations: no database is available while collecting SQL")
	}
	if e.txDB == nil {
		e.txDB = newTxBoundDB(e.base, e.run, e.conn != nil)
	}
	return e.txDB, nil
}

// allowMigrate reports whether the database routers let an operation of app
// run on the database of e, Django's router.allow_migrate with the
// connection alias of the editor.
func (e *SchemaEditor) allowMigrate(app string, hints orm.Hints) bool {
	return e.router.AllowMigrate(e.alias, app, hints)
}

// allowModel reports whether the database routers let an operation change
// the table of the model app.name of state, Django's
// Operation.allow_migrate_model. A model missing from state is allowed, so
// that the operation reports it.
func (e *SchemaEditor) allowModel(state *ProjectState, app, name string) bool {
	ms, ok := state.Model(app, name)
	return !ok || e.allowMigrateModel(ms)
}

// allowMigrateModel reports whether an operation changes the table of ms:
// the model is managed, the database fits its RequiredDBVendor and
// RequiredDBFeatures, and the database routers let it, as Django's
// Operation.allow_migrate_model checks Options.can_migrate first. The hint
// "model" holds ms, where Django passes the historical model.
func (e *SchemaEditor) allowMigrateModel(ms *ModelState) bool {
	if ms.Unmanaged || !orm.SupportsModel(e.dialect, ms.RequiredDBVendor, ms.RequiredDBFeatures) {
		return false
	}
	return e.allowMigrate(ms.App, orm.Hints{"model_name": lowerName(ms.Name), "model": ms})
}

// close releases the transaction-bound handle, if one was made.
func (e *SchemaEditor) close() {
	if e.txDB != nil {
		_ = e.txDB.SQL().Close()
		e.txDB = nil
	}
}

// comment records comment lines in collect mode.
func (e *SchemaEditor) comment(lines ...string) {
	e.collected = append(e.collected, lines...)
}

// q quotes an identifier.
func (e *SchemaEditor) q(ident string) string { return e.dialect.Quote(ident) }

// qAll quotes identifiers and joins them with commas.
func (e *SchemaEditor) qAll(idents []string) string {
	quoted := make([]string, len(idents))
	for i, id := range idents {
		quoted[i] = e.q(id)
	}
	return strings.Join(quoted, ", ")
}

// sameTable reports whether the table names a and b name the same table:
// they are equal, or differ only in case on SQLite, which ignores the case of
// table names (Django's ignores_table_name_case).
func (e *SchemaEditor) sameTable(a, b string) bool {
	return a == b || e.isSQLite() && strings.EqualFold(a, b)
}

// isSQLite reports whether the editor targets SQLite.
func (e *SchemaEditor) isSQLite() bool { return e.dialect.Name() == "sqlite" }

// toOrmField rebuilds an orm field from a field state, so the dialect can
// render its column type.
func toOrmField(f FieldState) *orm.Field {
	return &orm.Field{
		Name: f.Name, Column: f.Column, Kind: f.Kind, PrimaryKey: f.PrimaryKey,
		Null: f.Null, Unique: f.Unique, MaxLength: f.MaxLength,
		MaxDigits: f.MaxDigits, DecimalPlaces: f.DecimalPlaces, DBDefault: f.DBDefault,
		DBCollation: f.DBCollation, DBType: f.DBType, Generated: f.Generated, DBPersist: f.DBPersist,
		DBTablespace: f.DBTablespace,
	}
}

// defaultTablespaces returns the default tablespaces of tables and indexes,
// Django's DEFAULT_TABLESPACE and DEFAULT_INDEX_TABLESPACE.
func (e *SchemaEditor) defaultTablespaces() (table, index string) {
	reg := e.registry
	if e.base != nil {
		reg = e.base.Registry()
	}
	if reg == nil {
		return "", ""
	}
	return reg.DefaultTablespaces()
}

// tablespace returns the tablespace of the table of ms, Django's
// Options.db_tablespace: its own or the default.
func (e *SchemaEditor) tablespace(ms *ModelState) string {
	if ms.DBTablespace != "" {
		return ms.DBTablespace
	}
	table, _ := e.defaultTablespaces()
	return table
}

// indexTablespace returns the tablespace of an index of ms on fields,
// Django's _get_index_tablespace_sql.
func (e *SchemaEditor) indexTablespace(ms *ModelState, fields ...FieldState) string {
	own := make([]string, len(fields))
	for i, f := range fields {
		own[i] = f.DBTablespace
	}
	_, index := e.defaultTablespaces()
	return orm.IndexTablespace(own, index, e.tablespace(ms))
}

// withTablespace appends the TABLESPACE clause of tablespace to stmt, when
// the dialect has tablespaces.
func (e *SchemaEditor) withTablespace(stmt, tablespace string, inline bool) string {
	if clause := orm.TablespaceSQL(e.dialect, tablespace, inline); clause != "" {
		return stmt + " " + clause
	}
	return stmt
}

// fieldIndexSQL renders the single-column index of f, a field of ms, in its
// tablespace.
func (e *SchemaEditor) fieldIndexSQL(ms *ModelState, f FieldState) string {
	stmt := e.createIndexSQL(e.fieldIndexName(ms.Table, f.Column), ms.Table, []string{f.Column})
	return e.withTablespace(stmt, e.indexTablespace(ms, f), false)
}

// stateIndex returns idx with the tablespace Django's
// _get_index_tablespace_sql gives an index of ms without its own.
func (e *SchemaEditor) stateIndex(ms *ModelState, idx Index) Index {
	if idx.DBTablespace != "" {
		return idx
	}
	var fields []FieldState
	for _, raw := range idx.Fields {
		name := strings.TrimPrefix(raw, "-")
		for _, f := range ms.Fields {
			if f.Name == name || f.Attr() == name {
				fields = append(fields, f)
				break
			}
		}
	}
	idx.DBTablespace = e.indexTablespace(ms, fields...)
	return idx
}

// dbDefaultSQL returns the database default of f as SQL, a literal or an
// expression in parentheses, or "" when f has none. An expression that
// cannot be a database default is an error.
func (e *SchemaEditor) dbDefaultSQL(f FieldState) (string, error) {
	def, err := orm.DBDefaultSQL(e.dialect, toOrmField(f))
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(def, "DEFAULT "), nil
}

// nullFill returns the SQL value that the NULL rows of a column get when f
// makes it NOT NULL: the database default of f, or else the one-off or
// effective default, and "" when there is none.
func (e *SchemaEditor) nullFill(f FieldState, oneOff any) (string, error) {
	if f.DBDefault != nil {
		return e.dbDefaultSQL(f)
	}
	def := effectiveDefault(f, oneOff)
	if def == nil {
		return "", nil
	}
	return quoteValue(e.dialect, def)
}

// columnDef returns the quoted column name of f, a field of ms, with its
// full type definition. The expression of a generated field reads the
// columns of ms in state, and one that does not compile is an error.
func (e *SchemaEditor) columnDef(state *ProjectState, ms *ModelState, f FieldState) (string, error) {
	of := toOrmField(f)
	if f.Generated != nil {
		of, _ = stateModel(state, ms).FieldByName(f.Name)
		if _, err := orm.GeneratedSQL(e.dialect, of); err != nil {
			return "", err
		}
	}
	// The index of a primary key or unique column lives in the tablespace
	// of the field or the table, Django's column_sql.
	if f.PrimaryKey || f.Unique {
		of.DBTablespace = e.indexTablespace(ms, f)
	}
	return e.q(f.Column) + " " + e.dialect.ColumnType(of), nil
}

// generatedSQL returns the GENERATED ALWAYS clause of f, a generated field
// of ms in state.
func (e *SchemaEditor) generatedSQL(state *ProjectState, ms *ModelState, f FieldState) (string, error) {
	of, _ := stateModel(state, ms).FieldByName(f.Name)
	return orm.GeneratedSQL(e.dialect, of)
}

// checkGeneratedChange refuses to alter oldF, a field of oldMS in from, into
// newF, a field of newMS in to, when either is a generated field with
// another definition, Django's "Modifying GeneratedFields is not
// supported": a field that becomes or stops being generated, another
// db_persist, or an expression with other SQL. An expression that does not
// compile against from, because a field it reads was renamed, counts as
// changed. The column type of a generated field can change.
func (e *SchemaEditor) checkGeneratedChange(from, to *ProjectState, oldMS, newMS *ModelState, oldF, newF FieldState) error {
	modifying := false
	switch {
	case (oldF.Generated != nil) != (newF.Generated != nil), newF.Generated != nil && oldF.DBPersist != newF.DBPersist:
		modifying = true
	case newF.Generated != nil:
		oldSQL, err := e.generatedSQL(from, oldMS, oldF)
		if err != nil {
			modifying = true
			break
		}
		newSQL, err := e.generatedSQL(to, newMS, newF)
		if err != nil {
			return err
		}
		modifying = oldSQL != newSQL
	}
	if !modifying {
		return nil
	}
	return fmt.Errorf("Modifying GeneratedFields is not supported - the field %s.%s must be removed and re-added with the new definition.", //nolint:revive,staticcheck // Django's message
		newMS.Label(), newF.Attr())
}

// bareType returns the column type without NULL, UNIQUE, PRIMARY KEY, or CHECK.
func (e *SchemaEditor) bareType(f FieldState) string {
	if f.Kind == orm.KindAuto {
		// An auto column is a bigint whose values come from a sequence,
		// which the schema editor adds and drops apart from the type.
		f.Kind = orm.KindBigInt
	}
	of := toOrmField(f)
	of.Column, of.DBDefault, of.Generated = "", nil, nil
	of.Null, of.Unique, of.PrimaryKey = true, false, false
	return e.dialect.ColumnType(of)
}

// referencesClause returns `REFERENCES "table" ("column") ON DELETE ...
// DEFERRABLE INITIALLY DEFERRED` for a foreign-key field, with the column of
// its target key: the field of its to_field, or the primary key.
func (e *SchemaEditor) referencesClause(state *ProjectState, f FieldState) (string, error) {
	target, key, err := state.relatedKey(f)
	if err != nil {
		return "", err
	}
	return "REFERENCES " + e.q(target.Table) + " (" + e.q(key.Column) + ")" + f.RelOnDelete.Clause() + orm.DeferredClause, nil
}

// createTableSQL renders CREATE TABLE named table for the fields of ms, with
// a FOREIGN KEY constraint per relation without db_constraint=false and the
// table constraints of ms.Constraints. It is the statement orm.DB.CreateTable
// issues, so a migrated schema equals a directly created one.
func (e *SchemaEditor) createTableSQL(state *ProjectState, ms *ModelState, table string) (string, error) {
	fields := ms.Fields
	defs := make([]string, 0, len(fields))
	for _, f := range fields {
		if f.IsManyToMany() {
			continue
		}
		if _, err := e.dbDefaultSQL(f); err != nil {
			return "", err
		}
		def, err := e.columnDef(state, ms, f)
		if err != nil {
			return "", err
		}
		defs = append(defs, def)
	}
	for _, f := range fields {
		if !f.hasFKConstraint() {
			continue
		}
		ref, err := e.referencesClause(state, f)
		if err != nil {
			return "", err
		}
		defs = append(defs, "FOREIGN KEY ("+e.q(f.Column)+") "+ref)
	}
	constraints, _, err := e.constraintsSQL(state, ms)
	if err != nil {
		return "", err
	}
	defs = append(defs, constraints...)
	return e.withTablespace("CREATE TABLE "+e.q(table)+" ("+strings.Join(defs, ", ")+")", e.tablespace(ms), false), nil
}

// shouldIndex reports whether a field gets its own index. Foreign keys are
// indexed by default, as in Django. A unique, primary-key, or many-to-many
// field does not get a single-column index on the declaring table.
func shouldIndex(f FieldState) bool {
	if f.IsManyToMany() {
		return false
	}
	return (f.DBIndex || f.IsRelation()) && !f.Unique && !f.PrimaryKey
}

// indexedField reports whether f has an index of its own or shares one, as
// Django's Field.db_index: db_index is set or f is a foreign key or
// one-to-one field.
func indexedField(f FieldState) bool {
	return !f.IsManyToMany() && (f.DBIndex || f.IsRelation())
}

// uniqueField reports whether the column of f is unique, as Django's
// Field.unique: unique is set or f is the primary key.
func uniqueField(f FieldState) bool {
	return f.Unique || f.PrimaryKey
}

// fieldIndexName returns the name of the single-column index of a field.
func (e *SchemaEditor) fieldIndexName(table, column string) string {
	return orm.CreateIndexName(table, []string{column}, "", orm.MaxNameLength(e.dialect))
}

// uniqueTogetherName returns the name of a unique-together constraint.
func (e *SchemaEditor) uniqueTogetherName(table string, columns []string) string {
	return orm.CreateIndexName(table, columns, "_uniq", orm.MaxNameLength(e.dialect))
}

// createIndexSQL renders CREATE INDEX.
func (e *SchemaEditor) createIndexSQL(name, table string, columns []string) string {
	return "CREATE INDEX " + e.q(name) + " ON " + e.q(table) + " (" + e.qAll(columns) + ")"
}

// addUniqueSQL renders the statement that makes columns unique together: a
// unique index on SQLite, a table constraint on PostgreSQL, as in Django.
func (e *SchemaEditor) addUniqueSQL(name, table string, columns []string) string {
	if e.isSQLite() {
		return "CREATE UNIQUE INDEX " + e.q(name) + " ON " + e.q(table) + " (" + e.qAll(columns) + ")"
	}
	return "ALTER TABLE " + e.q(table) + " ADD CONSTRAINT " + e.q(name) + " UNIQUE (" + e.qAll(columns) + ")"
}

// dropUniqueSQL renders the statement that drops a unique-together constraint.
func (e *SchemaEditor) dropUniqueSQL(name, table string) string {
	if e.isSQLite() {
		return "DROP INDEX " + e.q(name)
	}
	return "ALTER TABLE " + e.q(table) + " DROP CONSTRAINT " + e.q(name)
}

// indexStatements returns the statements that create every index and
// unique-together constraint of a model, and the unique indexes of its
// constraints. Each field index comes with the PostgreSQL index with a
// pattern operator class of its column.
func (e *SchemaEditor) indexStatements(ctx context.Context, state *ProjectState, ms *ModelState) ([]string, error) {
	var out []string
	for _, f := range ms.Fields {
		if shouldIndex(f) {
			out = append(out, e.fieldIndexSQL(ms, f))
		}
		like, err := e.likeIndexSQL(ctx, ms.Table, f, e.indexTablespace(ms, f))
		if err != nil {
			return nil, err
		}
		if like != "" {
			out = append(out, like)
		}
	}
	var m *orm.Model
	for _, idx := range ms.Indexes {
		if m == nil {
			m = stateModel(state, ms)
		}
		stmt, err := orm.IndexSQL(e.dialect, m, e.stateIndex(ms, idx))
		if err != nil {
			return nil, err
		}
		out = append(out, stmt)
	}
	for _, set := range ms.UniqueTogether {
		cols, err := ms.columns(set)
		if err != nil {
			return nil, err
		}
		out = append(out, e.addUniqueSQL(e.uniqueTogetherName(ms.Table, cols), ms.Table, cols))
	}
	_, stmts, err := e.constraintsSQL(state, ms)
	if err != nil {
		return nil, err
	}
	return append(out, stmts...), nil
}

// executeAll runs the statements in order.
func (e *SchemaEditor) executeAll(ctx context.Context, stmts ...string) error {
	for _, s := range stmts {
		if err := e.Execute(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

// createModel creates the table of ms with its comments, its indexes and any
// auto-created M2M join tables declared on ms.
func (e *SchemaEditor) createModel(ctx context.Context, state *ProjectState, ms *ModelState) error {
	create, err := e.createTableSQL(state, ms, ms.Table)
	if err != nil {
		return err
	}
	comments, err := e.commentStatements(ms)
	if err != nil {
		return err
	}
	indexes, err := e.indexStatements(ctx, state, ms)
	if err != nil {
		return err
	}
	if err := e.executeAll(ctx, slices.Concat([]string{create}, comments, indexes)...); err != nil {
		return err
	}
	return e.createAutoThroughTables(ctx, state, ms)
}

// commentStatements returns the statements that set the comment of the table
// of ms and the comments of its columns, which Django's create_model runs
// after CREATE TABLE. On SQLite, which has no comments, it returns none.
func (e *SchemaEditor) commentStatements(ms *ModelState) ([]string, error) {
	var stmts []string
	if ms.TableComment != "" {
		stmt, err := orm.TableCommentSQL(e.dialect, ms.Table, ms.TableComment)
		if err != nil || stmt == "" {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
	for _, f := range ms.Fields {
		if f.IsManyToMany() || f.DBComment == "" {
			continue
		}
		stmt, err := orm.ColumnCommentSQL(e.dialect, ms.Table, f.Column, f.DBComment)
		if err != nil || stmt == "" {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
	return stmts, nil
}

// alterTableComment sets the comment of table, Django's
// alter_db_table_comment. An empty comment removes it. On SQLite, which has
// no comments, it does nothing.
func (e *SchemaEditor) alterTableComment(ctx context.Context, table, comment string) error {
	stmt, err := orm.TableCommentSQL(e.dialect, table, comment)
	if err != nil || stmt == "" {
		return err
	}
	return e.Execute(ctx, stmt)
}

// alterColumnComment sets the comment of column of table. An empty comment
// removes it. On SQLite, which has no comments, it does nothing.
func (e *SchemaEditor) alterColumnComment(ctx context.Context, table, column, comment string) error {
	stmt, err := orm.ColumnCommentSQL(e.dialect, table, column, comment)
	if err != nil || stmt == "" {
		return err
	}
	return e.Execute(ctx, stmt)
}

// deleteTable drops table. PostgreSQL needs CASCADE to drop the foreign keys
// of other tables that point to it.
func (e *SchemaEditor) deleteTable(ctx context.Context, table string) error {
	stmt := "DROP TABLE " + e.q(table)
	if !e.isSQLite() {
		stmt += " CASCADE"
	}
	return e.Execute(ctx, stmt)
}

// deleteModel drops any auto-created M2M join tables of ms and then drops ms's table.
func (e *SchemaEditor) deleteModel(ctx context.Context, state *ProjectState, ms *ModelState) error {
	if err := e.dropAutoThroughTables(ctx, state, ms); err != nil {
		return err
	}
	return e.deleteTable(ctx, ms.Table)
}

// addField adds the column of f to the table of newMS (or creates its
// auto-created M2M join table). oldMS is the model without the field.
func (e *SchemaEditor) addField(ctx context.Context, state *ProjectState, oldMS, newMS *ModelState, f FieldState, oneOff any) error {
	if f.IsManyToMany() {
		if !f.HasAutoThrough() {
			return nil
		}
		th, err := autoThroughModelState(state, newMS, f)
		if err != nil {
			return err
		}
		return e.createModel(ctx, state, th)
	}
	def := effectiveDefault(f, oneOff)
	dbDef, err := e.dbDefaultSQL(f)
	if err != nil {
		return err
	}
	if dbDef != "" {
		// The database default fills the existing rows, also when the field
		// has a default, as in Django.
		def = nil
	}
	if !f.Null && def == nil && dbDef == "" && f.Generated == nil && !e.collecting {
		hasRows, err := e.tableHasRows(ctx, oldMS.Table)
		if err != nil {
			return err
		}
		if hasRows {
			return fmt.Errorf("migrations: cannot add the non-nullable field %q to %s: the table has rows and the "+
				"field has no default to fill them with. Give the field a default (default=...), make it nullable "+
				"(null), or set AddField.Default to a one-off value for the existing rows",
				f.Name, newMS.Label())
		}
	}
	literal, err := quoteValue(e.dialect, def)
	if err != nil {
		return err
	}
	ref, fkConstraint := "", ""
	if f.hasFKConstraint() {
		clause, err := e.referencesClause(state, f)
		if err != nil {
			return err
		}
		ref = " " + clause
		if !e.isSQLite() {
			// PostgreSQL names the constraint, which is checked at once
			// below.
			if fkConstraint, err = e.fkConstraintName(state, newMS.Table, f); err != nil {
				return err
			}
			ref = " CONSTRAINT " + e.q(fkConstraint) + ref
		}
	}
	table := e.q(newMS.Table)
	column, err := e.columnDef(state, newMS, f)
	if err != nil {
		return err
	}
	if e.isSQLite() {
		// SQLite can add a column in place only when it needs no backfill and
		// no constraint, and with a constant default; everything else goes
		// through a rebuild. SQLite adds no stored generated column in place.
		if !f.Null || def != nil || f.Unique || f.PrimaryKey || strings.HasPrefix(dbDef, "(") ||
			f.Generated != nil && f.DBPersist {
			exprs := map[string]string{}
			if def != nil {
				exprs[f.Column] = literal
			}
			return e.remakeTable(ctx, state, oldMS, newMS, exprs)
		}
		if err := e.Execute(ctx, "ALTER TABLE "+table+" ADD COLUMN "+column+ref); err != nil {
			return err
		}
	} else {
		stmt := "ALTER TABLE " + table + " ADD COLUMN " + column
		if def != nil {
			stmt += " DEFAULT " + literal
		}
		if err := e.Execute(ctx, stmt+ref); err != nil {
			return err
		}
		if fkConstraint != "" {
			// The deferred check of the new constraint runs now, so that
			// the same transaction can change the data of the column, as
			// Django's sql_create_column_inline_fk does.
			if err := e.setConstraintsImmediate(ctx, newMS.Table, fkConstraint); err != nil {
				return err
			}
		}
		if def != nil {
			// The default only fills the existing rows; the ORM sets defaults
			// itself, so the column keeps none.
			if err := e.Execute(ctx, "ALTER TABLE "+table+" ALTER COLUMN "+e.q(f.Column)+" DROP DEFAULT"); err != nil {
				return err
			}
		}
		if f.DBComment != "" {
			if err := e.alterColumnComment(ctx, newMS.Table, f.Column, f.DBComment); err != nil {
				return err
			}
		}
	}
	if shouldIndex(f) {
		if err := e.Execute(ctx, e.fieldIndexSQL(newMS, f)); err != nil {
			return err
		}
	}
	return e.createLikeIndex(ctx, newMS.Table, f, e.indexTablespace(newMS, f))
}

// removeField drops the column of f (or its auto-created M2M join table).
// newMS is the model without the field.
func (e *SchemaEditor) removeField(ctx context.Context, from, to *ProjectState, oldMS, newMS *ModelState, f FieldState) error {
	if f.IsManyToMany() {
		if !f.HasAutoThrough() {
			return nil
		}
		th, err := autoThroughModelState(from, oldMS, f)
		if err != nil {
			return err
		}
		return e.deleteTable(ctx, th.Table)
	}
	if e.isSQLite() && !sqliteCanDropColumn(oldMS, f) {
		return e.remakeTable(ctx, to, oldMS, newMS, nil)
	}
	return e.Execute(ctx, "ALTER TABLE "+e.q(oldMS.Table)+" DROP COLUMN "+e.q(f.Column))
}

// sqliteCanDropColumn reports whether SQLite drops the column of f with ALTER
// TABLE DROP COLUMN, which refuses a primary key, a unique or indexed column,
// a foreign key and a column that an index, a constraint or a generated
// column names. As in Django, such a field remakes the table instead. A model
// with indexes, constraints, unique_together or generated fields of its own
// also remakes it, because their expressions are not inspected here.
func sqliteCanDropColumn(ms *ModelState, f FieldState) bool {
	if uniqueField(f) || indexedField(f) || f.IsRelation() || f.Generated != nil {
		return false
	}
	if len(ms.Indexes) > 0 || len(ms.Constraints) > 0 || len(ms.UniqueTogether) > 0 {
		return false
	}
	return !slices.ContainsFunc(ms.Fields, func(other FieldState) bool { return other.Generated != nil })
}

// schemaEqual reports whether two fields produce the same column apart from
// its name. Options that live only in Go (default, blank, auto_now) are ignored.
func schemaEqual(a, b FieldState) bool {
	return a.Kind == b.Kind && a.PrimaryKey == b.PrimaryKey && a.Null == b.Null && a.Unique == b.Unique &&
		dbDefaultsEqual(a.DBDefault, b.DBDefault) &&
		sameColumnType(a, b) && shouldIndex(a) == shouldIndex(b) && a.IsRelation() == b.IsRelation() &&
		a.RelTo == b.RelTo && a.RelToField == b.RelToField && a.RelOnDelete == b.RelOnDelete &&
		a.RelNoDBConstraint == b.RelNoDBConstraint
}

// sameColumnType reports whether two fields have the same column type: kind,
// length, precision, collation and db_type.
func sameColumnType(a, b FieldState) bool {
	return a.Kind == b.Kind && a.MaxLength == b.MaxLength && a.MaxDigits == b.MaxDigits &&
		a.DecimalPlaces == b.DecimalPlaces && a.DBCollation == b.DBCollation && a.DBType == b.DBType
}

// alterField changes the column of oldF into the column of newF, or updates
// the auto-created join table for a many-to-many field. A changed comment
// alone leaves the column as it is and sets the comment, also on SQLite,
// where Django rebuilds the table for nothing.
func (e *SchemaEditor) alterField(ctx context.Context, from, to *ProjectState, oldMS, newMS *ModelState, oldF, newF FieldState, oneOff any) error {
	if oldF.IsManyToMany() || newF.IsManyToMany() {
		return e.alterM2MField(ctx, from, to, oldMS, newMS, oldF, newF)
	}
	if err := e.checkGeneratedChange(from, to, oldMS, newMS, oldF, newF); err != nil {
		return err
	}
	if err := e.alterColumn(ctx, from, to, oldMS, newMS, oldF, newF, oneOff); err != nil {
		return err
	}
	if oldF.DBComment == newF.DBComment {
		return nil
	}
	return e.alterColumnComment(ctx, newMS.Table, newF.Column, newF.DBComment)
}

// alterColumn changes the column of oldF into the column of newF, apart from
// its comment.
func (e *SchemaEditor) alterColumn(ctx context.Context, from, to *ProjectState, oldMS, newMS *ModelState, oldF, newF FieldState, oneOff any) error {
	same := schemaEqual(oldF, newF)
	switch {
	case same && oldF.Column == newF.Column:
		return nil
	case same:
		stmt := "ALTER TABLE " + e.q(newMS.Table) + " RENAME COLUMN " + e.q(oldF.Column) + " TO " + e.q(newF.Column)
		if err := e.Execute(ctx, stmt); err != nil {
			return err
		}
		return e.renameDerived(ctx, oldMS, newMS)
	case e.isSQLite():
		exprs := map[string]string{newF.Column: e.q(oldF.Column)}
		if oldF.Null && !newF.Null {
			fill, err := e.nullFill(newF, oneOff)
			if err != nil {
				return err
			}
			if fill != "" {
				exprs[newF.Column] = "coalesce(" + e.q(oldF.Column) + ", " + fill + ")"
			}
		}
		if err := e.remakeTable(ctx, to, oldMS, newMS, exprs); err != nil {
			return err
		}
		return e.remakeReferrers(ctx, from, to, newMS, oldF, newF)
	default:
		return e.alterFieldPostgres(ctx, from, to, oldMS, newMS, oldF, newF, oneOff)
	}
}

// remakeReferrers rebuilds the SQLite tables of the foreign keys and the
// auto-created many-to-many tables that refer to a primary key or unique
// field whose type changed from oldF to newF, so their columns take the new
// type. The table of ms itself was rebuilt by the
// caller.
func (e *SchemaEditor) remakeReferrers(ctx context.Context, from, to *ProjectState, ms *ModelState, oldF, newF FieldState) error {
	if (!newF.PrimaryKey && !newF.Unique) || e.bareType(oldF) == e.bareType(newF) {
		return nil
	}
	done := map[string]bool{ms.Label(): true}
	for _, r := range referrersOf(from, to, ms.Label(), newF) {
		label := r.model.Label()
		if r.through != nil {
			if done[label] {
				continue
			}
			done[label] = true
			if err := e.syncThroughTable(ctx, to, r.through, r.model); err != nil {
				return err
			}
			continue
		}
		oldMS, ok := from.Models[label]
		if done[label] || !ok {
			continue
		}
		done[label] = true
		if err := e.remakeTable(ctx, to, oldMS, r.model, nil); err != nil {
			return err
		}
	}
	return nil
}

// derivedName is one index or constraint whose name is computed from the
// table and its columns.
type derivedName struct {
	name    string
	columns []string
	unique  bool
	// like marks the PostgreSQL index with a pattern operator class, which
	// a nondeterministic collation leaves out.
	like bool
}

// derivedNames lists the computed names of a model in a fixed order: two per
// concrete field, its index and its PostgreSQL index with a pattern operator
// class (each empty when the field has none), then one per unique-together
// set.
func (e *SchemaEditor) derivedNames(ms *ModelState) ([]derivedName, error) {
	out := make([]derivedName, 0, 2*len(ms.Fields)+len(ms.UniqueTogether))
	for _, f := range ms.Fields {
		if f.IsManyToMany() {
			continue
		}
		d := derivedName{columns: []string{f.Column}}
		if shouldIndex(f) {
			d.name = e.fieldIndexName(ms.Table, f.Column)
		}
		like := derivedName{columns: []string{f.Column}, like: true}
		if e.likeIndexed(f) {
			like.name = orm.LikeIndexName(e.dialect, ms.Table, f.Column)
		}
		out = append(out, d, like)
	}
	for _, set := range ms.UniqueTogether {
		cols, err := ms.columns(set)
		if err != nil {
			return nil, err
		}
		out = append(out, derivedName{name: e.uniqueTogetherName(ms.Table, cols), columns: cols, unique: true})
	}
	return out, nil
}

// renameDerived renames the indexes and constraints whose computed name
// changes when a table or column is renamed. Keeping the names in step with
// the state lets later operations find them without introspection.
func (e *SchemaEditor) renameDerived(ctx context.Context, oldMS, newMS *ModelState) error {
	oldNames, err := e.derivedNames(oldMS)
	if err != nil {
		return err
	}
	newNames, err := e.derivedNames(newMS)
	if err != nil {
		return err
	}
	if len(oldNames) != len(newNames) {
		return nil
	}
	for i, o := range oldNames {
		n := newNames[i]
		if o.name == "" || n.name == "" || o.name == n.name {
			continue
		}
		var stmts []string
		switch {
		case e.isSQLite() && n.unique:
			stmts = []string{"DROP INDEX " + e.q(o.name), e.addUniqueSQL(n.name, newMS.Table, n.columns)}
		case e.isSQLite():
			stmts = []string{"DROP INDEX " + e.q(o.name), e.createIndexSQL(n.name, newMS.Table, n.columns)}
		case n.unique:
			stmts = []string{"ALTER TABLE " + e.q(newMS.Table) + " RENAME CONSTRAINT " + e.q(o.name) + " TO " + e.q(n.name)}
		case n.like:
			stmts = []string{"ALTER INDEX IF EXISTS " + e.q(o.name) + " RENAME TO " + e.q(n.name)}
		default:
			stmts = []string{"ALTER INDEX " + e.q(o.name) + " RENAME TO " + e.q(n.name)}
		}
		if err := e.executeAll(ctx, stmts...); err != nil {
			return err
		}
	}
	return nil
}

// alterTable renames the table of a model when its name differs between the
// two states, and updates any auto-created M2M join tables affected by a table
// or model rename.
func (e *SchemaEditor) alterTable(ctx context.Context, from, to *ProjectState, oldMS, newMS *ModelState) error {
	if !e.sameTable(oldMS.Table, newMS.Table) {
		if err := e.Execute(ctx, "ALTER TABLE "+e.q(oldMS.Table)+" RENAME TO "+e.q(newMS.Table)); err != nil {
			return err
		}
		if err := e.renameDerived(ctx, oldMS, newMS); err != nil {
			return err
		}
	}
	return e.alterTableM2MTables(ctx, from, to, oldMS, newMS)
}

// alterUniqueTogether drops the constraints of the sets only oldMS has and
// creates those only newMS has.
func (e *SchemaEditor) alterUniqueTogether(ctx context.Context, oldMS, newMS *ModelState) error {
	keyed := func(ms *ModelState) (map[string][]string, []string, error) {
		byKey := map[string][]string{}
		var order []string
		for _, set := range ms.UniqueTogether {
			cols, err := ms.columns(set)
			if err != nil {
				return nil, nil, err
			}
			key := strings.Join(cols, ",")
			if _, dup := byKey[key]; !dup {
				order = append(order, key)
			}
			byKey[key] = cols
		}
		return byKey, order, nil
	}
	oldSets, oldOrder, err := keyed(oldMS)
	if err != nil {
		return err
	}
	newSets, newOrder, err := keyed(newMS)
	if err != nil {
		return err
	}
	for _, key := range oldOrder {
		if _, kept := newSets[key]; kept {
			continue
		}
		name := e.uniqueTogetherName(oldMS.Table, oldSets[key])
		if err := e.Execute(ctx, e.dropUniqueSQL(name, oldMS.Table)); err != nil {
			return err
		}
	}
	for _, key := range newOrder {
		if _, had := oldSets[key]; had {
			continue
		}
		name := e.uniqueTogetherName(newMS.Table, newSets[key])
		if err := e.Execute(ctx, e.addUniqueSQL(name, newMS.Table, newSets[key])); err != nil {
			return err
		}
	}
	return nil
}

// addIndex creates a named index on the table of ms, a model of state.
func (e *SchemaEditor) addIndex(ctx context.Context, state *ProjectState, ms *ModelState, idx Index) error {
	stmt, err := orm.IndexSQL(e.dialect, stateModel(state, ms), e.stateIndex(ms, idx))
	if err != nil {
		return err
	}
	return e.Execute(ctx, stmt)
}

// renameIndex renames the index oldName of the model app.model, as defined in
// from, to newName, as defined in to. PostgreSQL renames it in place. SQLite
// cannot rename an index, so it drops the old one and creates the new one,
// as Django does when the database lacks can_rename_index.
func (e *SchemaEditor) renameIndex(ctx context.Context, app, model string, from, to *ProjectState, oldName, newName string) error {
	fromMS, err := from.mustModel(app, model)
	if err != nil {
		return err
	}
	if _, ok := fromMS.IndexByName(oldName); !ok {
		return fmt.Errorf("migrations: %s has no index named %q", fromMS.Label(), oldName)
	}
	if oldName == newName {
		return nil
	}
	toMS, err := to.mustModel(app, model)
	if err != nil {
		return err
	}
	idx, ok := toMS.IndexByName(newName)
	if !ok {
		return fmt.Errorf("migrations: %s has no index named %q", toMS.Label(), newName)
	}
	if e.isSQLite() {
		if err := e.removeIndex(ctx, oldName); err != nil {
			return err
		}
		return e.addIndex(ctx, to, toMS, *idx)
	}
	return e.Execute(ctx, "ALTER INDEX "+e.q(oldName)+" RENAME TO "+e.q(newName))
}

// removeIndex drops a named index.
func (e *SchemaEditor) removeIndex(ctx context.Context, name string) error {
	return e.Execute(ctx, e.dropIndexSQL(name))
}

// dropIndexSQL renders the statement that drops a named index. PostgreSQL adds
// IF EXISTS, as Django's PostgreSQL schema editor does.
func (e *SchemaEditor) dropIndexSQL(name string) string {
	if e.isSQLite() {
		return "DROP INDEX " + e.q(name)
	}
	return "DROP INDEX IF EXISTS " + e.q(name)
}
