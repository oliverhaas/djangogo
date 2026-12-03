package orm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// TableInfo describes a table or a view, Django's TableInfo.
type TableInfo struct {
	// Name is the name of the table.
	Name string
	// Type is "t" for a table, "v" for a view and, on PostgreSQL, "p" for a
	// partition of a partitioned table.
	Type string
	// Comment is the comment of the table on PostgreSQL.
	Comment string
}

// ColumnInfo describes a column of a table, Django's FieldInfo.
type ColumnInfo struct {
	// Name is the name of the column.
	Name string
	// Type is the type of the column: on SQLite as the table declares it,
	// such as "varchar(30)", on PostgreSQL the name of the type in
	// pg_type, such as "varchar" or "int8".
	Type string
	// Size is the maximum length of a character column, or 0 (Django's
	// display_size).
	Size int
	// Precision and Scale are those of a PostgreSQL numeric column with a
	// precision, or 0.
	Precision, Scale int
	// Null reports a column that accepts NULL.
	Null bool
	// Default is the SQL expression of the database default, or "".
	Default string
	// Collation is the collation of the column when it is not the default
	// one, or "".
	Collation string
	// Comment is the comment of the column on PostgreSQL.
	Comment string
	// AutoField reports a column whose value the database numbers: an
	// identity or serial column on PostgreSQL. On SQLite it reports the
	// column of a primary key of one column, which Django treats the same.
	AutoField bool
	// JSON reports a SQLite column with a json_valid check constraint.
	JSON bool
}

// ForeignKeyInfo is the target of a foreign key column.
type ForeignKeyInfo struct {
	// Column is the referenced column.
	Column string
	// Table is the referenced table.
	Table string
}

// SequenceInfo describes the sequence of an auto-incrementing column.
type SequenceInfo struct {
	// Name is the name of the sequence on PostgreSQL. SQLite has none.
	Name string
	// Table is the table of the column.
	Table string
	// Column is the column, or "" when the table has none on SQLite.
	Column string
}

// ConstraintInfo describes a constraint or an index of a table, an entry of
// the result of Django's get_constraints.
type ConstraintInfo struct {
	// Columns are the columns of the constraint or the index in order. The
	// column of an expression of an index is "".
	Columns []string
	// PrimaryKey reports a primary key.
	PrimaryKey bool
	// Unique reports a unique constraint, a unique index or, on
	// PostgreSQL, a primary key.
	Unique bool
	// ForeignKey holds the referenced table and column of a foreign key, and
	// is nil otherwise.
	ForeignKey []string
	// Check reports a check constraint.
	Check bool
	// Index reports an index that is not a constraint.
	Index bool
	// Type is the type of an index: "idx" (Django's Index.suffix) for a
	// plain b-tree index, else the access method on PostgreSQL, such as
	// "gin".
	Type string
	// Orders holds "ASC" or "DESC" for each column of a b-tree index.
	Orders []string
	// Definition is the CREATE INDEX statement of an index with expressions
	// on PostgreSQL, or "".
	Definition string
}

// introspect runs query and calls scan for each row. what names the
// information in the error.
func (db *DB) introspect(ctx context.Context, what, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := db.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("orm: %s: %w", what, db.classify(err))
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("orm: %s: %w", what, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("orm: %s: %w", what, err)
	}
	return nil
}

// isPostgres reports whether db is a PostgreSQL database.
func (db *DB) isPostgres() bool { return db.dialect.Name() == "postgres" }

// TableNames returns the sorted names of the tables of the database, without
// views (Django's connection.introspection.table_names). On PostgreSQL these
// are the tables on the search path, without the partitions of a
// partitioned table.
func (db *DB) TableNames(ctx context.Context) ([]string, error) {
	tables, err := db.TableList(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, t := range tables {
		if t.Type == "t" {
			names = append(names, t.Name)
		}
	}
	return names, nil
}

// TableList returns the tables and the views of the database sorted by name,
// Django's get_table_list. On PostgreSQL these are the ones on the search
// path; a materialized view is a view.
func (db *DB) TableList(ctx context.Context) ([]TableInfo, error) {
	query := `SELECT name, substr(type, 1, 1), '' FROM sqlite_master
WHERE type IN ('table', 'view') AND name != 'sqlite_sequence' ORDER BY name`
	if db.isPostgres() {
		query = `SELECT c.relname,
CASE WHEN c.relispartition THEN 'p' WHEN c.relkind IN ('m', 'v') THEN 'v' ELSE 't' END,
coalesce(obj_description(c.oid, 'pg_class'), '')
FROM pg_catalog.pg_class c
LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('f', 'm', 'p', 'r', 'v')
AND n.nspname NOT IN ('pg_catalog', 'pg_toast') AND pg_catalog.pg_table_is_visible(c.oid)
ORDER BY c.relname`
	}
	var tables []TableInfo
	err := db.introspect(ctx, "table list", query, nil, func(rows *sql.Rows) error {
		var t TableInfo
		if err := rows.Scan(&t.Name, &t.Type, &t.Comment); err != nil {
			return err
		}
		tables = append(tables, t)
		return nil
	})
	return tables, err
}

// ColumnNames returns the names of the columns of table in their order, the
// names of Django's connection.introspection.get_table_description. It fails
// for a table that does not exist.
func (db *DB) ColumnNames(ctx context.Context, table string) ([]string, error) {
	columns, err := db.TableDescription(ctx, table)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(columns))
	for i, c := range columns {
		names[i] = c.Name
	}
	return names, nil
}

// TableDescription returns the columns of table or of a view in their order,
// Django's get_table_description. It fails for a table that does not exist.
func (db *DB) TableDescription(ctx context.Context, table string) ([]ColumnInfo, error) {
	var columns []ColumnInfo
	var err error
	if db.isPostgres() {
		columns, err = db.postgresTableDescription(ctx, table)
	} else {
		columns, err = db.sqliteTableDescription(ctx, table)
	}
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("orm: table %s does not exist", table)
	}
	return columns, nil
}

// postgresTableDescription reads the columns of table from pg_attribute, as
// Django's PostgreSQL get_table_description does. The size, precision and
// scale come from the type modifier.
func (db *DB) postgresTableDescription(ctx context.Context, table string) ([]ColumnInfo, error) {
	const query = `SELECT a.attname, t.typname, a.atttypmod,
NOT (a.attnotnull OR (t.typtype = 'd' AND t.typnotnull)),
coalesce(pg_get_expr(ad.adbin, ad.adrelid), ''),
CASE WHEN co.collname IS NULL OR co.collname = 'default' THEN '' ELSE co.collname END,
a.attidentity != '',
coalesce(col_description(a.attrelid, a.attnum), '')
FROM pg_attribute a
LEFT JOIN pg_attrdef ad ON a.attrelid = ad.adrelid AND a.attnum = ad.adnum
LEFT JOIN pg_collation co ON a.attcollation = co.oid
JOIN pg_type t ON a.atttypid = t.oid
JOIN pg_class c ON a.attrelid = c.oid
JOIN pg_namespace n ON c.relnamespace = n.oid
WHERE c.relkind IN ('f', 'm', 'p', 'r', 'v') AND c.relname = $1
AND n.nspname NOT IN ('pg_catalog', 'pg_toast') AND pg_catalog.pg_table_is_visible(c.oid)
AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY a.attnum`
	var columns []ColumnInfo
	err := db.introspect(ctx, "columns of "+table, query, []any{table}, func(rows *sql.Rows) error {
		var c ColumnInfo
		var typmod int
		if err := rows.Scan(&c.Name, &c.Type, &typmod, &c.Null, &c.Default, &c.Collation, &c.AutoField, &c.Comment); err != nil {
			return err
		}
		switch {
		case (c.Type == "varchar" || c.Type == "bpchar") && typmod > 4:
			c.Size = typmod - 4
		case c.Type == "numeric" && typmod > 4:
			c.Precision, c.Scale = ((typmod-4)>>16)&0xffff, (typmod-4)&0xffff
		}
		// Django's rule for the serial columns made before identity columns.
		c.AutoField = c.AutoField || strings.Contains(c.Default, "nextval")
		columns = append(columns, c)
		return nil
	})
	return columns, err
}

// postgresFieldTypes maps the PostgreSQL types to Django's field types,
// Django's data_types_reverse.
var postgresFieldTypes = map[string]string{
	"bool":        "BooleanField",
	"bytea":       "BinaryField",
	"int8":        "BigIntegerField",
	"int2":        "SmallIntegerField",
	"int4":        "IntegerField",
	"text":        "TextField",
	"float4":      "FloatField",
	"float8":      "FloatField",
	"inet":        "GenericIPAddressField",
	"bpchar":      "CharField",
	"varchar":     "CharField",
	"date":        "DateField",
	"time":        "TimeField",
	"timestamp":   "DateTimeField",
	"timestamptz": "DateTimeField",
	"interval":    "DurationField",
	"timetz":      "TimeField",
	"numeric":     "DecimalField",
	"uuid":        "UUIDField",
	"jsonb":       "JSONField",
}

// sqliteFieldTypes maps the SQLite types, without their arguments and in
// lower case, to Django's field types, Django's FlexibleFieldLookupDict.
var sqliteFieldTypes = map[string]string{
	"bool":              "BooleanField",
	"boolean":           "BooleanField",
	"smallint":          "SmallIntegerField",
	"smallint unsigned": "PositiveSmallIntegerField",
	"smallinteger":      "SmallIntegerField",
	"int":               "IntegerField",
	"integer":           "IntegerField",
	"bigint":            "BigIntegerField",
	"integer unsigned":  "PositiveIntegerField",
	"bigint unsigned":   "PositiveBigIntegerField",
	"decimal":           "DecimalField",
	"real":              "FloatField",
	"text":              "TextField",
	"char":              "CharField",
	"varchar":           "CharField",
	"blob":              "BinaryField",
	"date":              "DateField",
	"datetime":          "DateTimeField",
	"time":              "TimeField",
}

// FieldType returns the name of Django's model field class that fits the
// column, Django's get_field_type, such as "CharField" or "BigAutoField". It
// reports false for a type it does not know.
func (db *DB) FieldType(c ColumnInfo) (string, bool) {
	if db.isPostgres() {
		ft, ok := postgresFieldTypes[c.Type]
		if ok && c.AutoField {
			switch ft {
			case "IntegerField":
				ft = "AutoField"
			case "BigIntegerField":
				ft = "BigAutoField"
			case "SmallIntegerField":
				ft = "SmallAutoField"
			}
		}
		return ft, ok
	}
	key, _, _ := strings.Cut(strings.ToLower(c.Type), "(")
	ft, ok := sqliteFieldTypes[strings.TrimSpace(key)]
	if !ok {
		return "", false
	}
	switch {
	case c.AutoField && (ft == "BigIntegerField" || ft == "IntegerField" || ft == "SmallIntegerField"):
		// SQLite numbers every integer primary key as a signed 64-bit
		// integer, so there is no BigAutoField or SmallAutoField.
		ft = "AutoField"
	case c.JSON:
		ft = "JSONField"
	}
	return ft, true
}

// PrimaryKeyColumns returns the columns of the primary key of table in their
// order, Django's get_primary_key_columns, or nil when it has none.
func (db *DB) PrimaryKeyColumns(ctx context.Context, table string) ([]string, error) {
	if !db.isPostgres() {
		return db.sqlitePrimaryKeyColumns(ctx, table)
	}
	constraints, err := db.Constraints(ctx, table)
	if err != nil {
		return nil, err
	}
	for _, c := range constraints {
		if c.PrimaryKey {
			return c.Columns, nil
		}
	}
	return nil, nil
}

// Relations returns the foreign keys of table by column, Django's
// get_relations.
func (db *DB) Relations(ctx context.Context, table string) (map[string]ForeignKeyInfo, error) {
	query := `SELECT "from", "table", coalesce("to", '') FROM pragma_foreign_key_list(?)`
	if db.isPostgres() {
		query = `SELECT a1.attname, c2.relname, a2.attname
FROM pg_constraint con
LEFT JOIN pg_class c1 ON con.conrelid = c1.oid
LEFT JOIN pg_class c2 ON con.confrelid = c2.oid
LEFT JOIN pg_attribute a1 ON c1.oid = a1.attrelid AND a1.attnum = con.conkey[1]
LEFT JOIN pg_attribute a2 ON c2.oid = a2.attrelid AND a2.attnum = con.confkey[1]
WHERE c1.relname = $1 AND con.contype = 'f' AND c1.relnamespace = c2.relnamespace
AND pg_catalog.pg_table_is_visible(c1.oid)`
	}
	relations := map[string]ForeignKeyInfo{}
	err := db.introspect(ctx, "relations of "+table, query, []any{table}, func(rows *sql.Rows) error {
		var column string
		var r ForeignKeyInfo
		if err := rows.Scan(&column, &r.Table, &r.Column); err != nil {
			return err
		}
		relations[column] = r
		return nil
	})
	return relations, err
}

// Sequences returns the sequences of the columns of table, Django's
// get_sequences. On SQLite it is the primary key column without a name.
func (db *DB) Sequences(ctx context.Context, table string) ([]SequenceInfo, error) {
	if !db.isPostgres() {
		pk, err := db.sqlitePrimaryKeyColumns(ctx, table)
		if err != nil {
			return nil, err
		}
		seq := SequenceInfo{Table: table}
		if len(pk) > 0 {
			seq.Column = pk[0]
		}
		return []SequenceInfo{seq}, nil
	}
	const query = `SELECT s.relname, a.attname
FROM pg_class s
JOIN pg_depend d ON d.objid = s.oid AND d.classid = 'pg_class'::regclass AND d.refclassid = 'pg_class'::regclass
JOIN pg_attribute a ON d.refobjid = a.attrelid AND d.refobjsubid = a.attnum
JOIN pg_class tbl ON tbl.oid = d.refobjid AND tbl.relname = $1 AND pg_catalog.pg_table_is_visible(tbl.oid)
WHERE s.relkind = 'S'`
	var seqs []SequenceInfo
	err := db.introspect(ctx, "sequences of "+table, query, []any{table}, func(rows *sql.Rows) error {
		seq := SequenceInfo{Table: table}
		if err := rows.Scan(&seq.Name, &seq.Column); err != nil {
			return err
		}
		seqs = append(seqs, seq)
		return nil
	})
	return seqs, err
}

// SequenceList returns the sequences of the tables of the managed models of
// the registry that the database router migrates on db, and of their
// auto-created many-to-many tables, Django's sequence_list. A proxy model
// and a swapped model are left out; a join table without a sequence gets an
// entry without a column.
func (db *DB) SequenceList(ctx context.Context) ([]SequenceInfo, error) {
	var out []SequenceInfo
	for _, m := range db.registry.Models() {
		if !m.Managed() || m.Proxy() || m.Swapped() != "" || !db.Router().AllowMigrateModel(db.Alias(), m) {
			continue
		}
		seqs, err := db.Sequences(ctx, m.Table())
		if err != nil {
			return nil, err
		}
		out = append(out, seqs...)
		for _, f := range m.ManyToMany() {
			if f.Rel == nil || f.Rel.Through == nil || !f.Rel.AutoCreated {
				continue
			}
			table := f.Rel.Through.Table()
			seqs, err := db.Sequences(ctx, table)
			if err != nil {
				return nil, err
			}
			if len(seqs) == 0 {
				seqs = []SequenceInfo{{Table: table}}
			}
			out = append(out, seqs...)
		}
	}
	return out, nil
}

// Constraints returns the constraints and the indexes of table by name,
// Django's get_constraints. SQLite keeps no name for a constraint without a
// CONSTRAINT clause; Constraints names it as Django does:
// "__unnamed_constraint_<n>__" in the order of the CREATE TABLE statement,
// "__primary__" for the primary key and "fk_<n>" for a foreign key.
func (db *DB) Constraints(ctx context.Context, table string) (map[string]ConstraintInfo, error) {
	if db.isPostgres() {
		return db.postgresConstraints(ctx, table)
	}
	return db.sqliteConstraints(ctx, table)
}

// postgresConstraints returns the constraints of pg_constraint, then the
// indexes that back none of them, as Django's PostgreSQL get_constraints.
func (db *DB) postgresConstraints(ctx context.Context, table string) (map[string]ConstraintInfo, error) {
	out := map[string]ConstraintInfo{}
	const constraintQuery = `SELECT c.conname,
array_to_string(ARRAY(SELECT ca.attname FROM unnest(c.conkey) WITH ORDINALITY cols(colid, arridx)
JOIN pg_attribute ca ON ca.attrelid = c.conrelid AND ca.attnum = cols.colid ORDER BY cols.arridx), ','),
c.contype,
coalesce((SELECT fkc.relname || '.' || fka.attname FROM pg_attribute fka
JOIN pg_class fkc ON fkc.oid = fka.attrelid WHERE fka.attrelid = c.confrelid AND fka.attnum = c.confkey[1]), '')
FROM pg_constraint c JOIN pg_class cl ON cl.oid = c.conrelid
WHERE cl.relname = $1 AND pg_catalog.pg_table_is_visible(cl.oid)`
	err := db.introspect(ctx, "constraints of "+table, constraintQuery, []any{table}, func(rows *sql.Rows) error {
		var name, columns, kind, ref string
		if err := rows.Scan(&name, &columns, &kind, &ref); err != nil {
			return err
		}
		info := ConstraintInfo{
			Columns:    splitColumns(columns),
			PrimaryKey: kind == "p",
			Unique:     kind == "p" || kind == "u",
			Check:      kind == "c",
		}
		if kind == "f" {
			refTable, refColumn, _ := strings.Cut(ref, ".")
			info.ForeignKey = []string{refTable, refColumn}
		}
		out[name] = info
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The orders zip the keys with their options as Django does, so that a
	// column of INCLUDE gets "ASC".
	const indexQuery = `SELECT i.relname,
array_to_string(ARRAY(SELECT coalesce(a.attname, '') FROM unnest(ix.indkey) WITH ORDINALITY k(attnum, ord)
LEFT JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum ORDER BY k.ord), ','),
array_to_string(ARRAY(SELECT CASE WHEN coalesce(o.opt & 1, 0) = 1 THEN 'DESC' ELSE 'ASC' END
FROM unnest(ix.indkey, ix.indoption) WITH ORDINALITY o(key, opt, ord) ORDER BY o.ord), ','),
ix.indisunique, ix.indisprimary, am.amname, i.reloptions IS NOT NULL,
CASE WHEN ix.indexprs IS NULL THEN '' ELSE pg_get_indexdef(ix.indexrelid) END
FROM pg_index ix JOIN pg_class t ON t.oid = ix.indrelid
JOIN pg_class i ON i.oid = ix.indexrelid
JOIN pg_am am ON am.oid = i.relam
WHERE t.relname = $1 AND pg_catalog.pg_table_is_visible(t.oid)`
	err = db.introspect(ctx, "indexes of "+table, indexQuery, []any{table}, func(rows *sql.Rows) error {
		var name, columns, orders, method, definition string
		var unique, primary, options bool
		if err := rows.Scan(&name, &columns, &orders, &unique, &primary, &method, &options, &definition); err != nil {
			return err
		}
		if _, ok := out[name]; ok {
			return nil
		}
		info := ConstraintInfo{
			Columns: splitColumns(columns), PrimaryKey: primary, Unique: unique, Index: true,
			Type: method, Definition: definition,
		}
		// "_btree" is the suffix of django.contrib.postgres's BTreeIndex.
		if method == "btree" && !strings.HasSuffix(name, "_btree") && !options {
			info.Type = "idx"
		}
		if method == "btree" {
			info.Orders = splitColumns(orders)
		}
		out[name] = info
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// splitColumns splits the comma-separated list of an introspection query.
func splitColumns(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}
