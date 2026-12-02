package djangotest

import (
	"context"
	"database/sql"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// schemaIndex is one index of a table as the database reports it. A unique
// constraint appears as a unique index on both dialects.
type schemaIndex struct {
	name    string
	columns []string
	orders  []string
	unique  bool
}

// schemaFK is one single-column foreign key of a table.
type schemaFK struct {
	column   string
	toTable  string
	toColumn string
}

// isPostgres reports whether db speaks PostgreSQL. The introspection queries
// differ per dialect.
func isPostgres(db *orm.DB) bool { return db.Dialect().Name() == "postgres" }

// schemaRows runs an introspection query and passes every row to scan.
func schemaRows(t TB, db *orm.DB, query string, args []any, scan func(*sql.Rows) error) {
	t.Helper()
	rows, err := db.SQL().QueryContext(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("djangotest: introspection: %v", err)
		return
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			t.Fatalf("djangotest: introspection: %v", err)
			return
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("djangotest: introspection: %v", err)
	}
}

// schemaTableExists reports whether the table exists. PostgreSQL looks only at
// the current schema, which is the private one of a test database.
func schemaTableExists(t TB, db *orm.DB, table string) bool {
	t.Helper()
	query := `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`
	if isPostgres(db) {
		query = `SELECT count(*) FROM information_schema.tables ` +
			`WHERE table_schema = current_schema() AND table_name = $1`
	}
	var n int
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error { return rows.Scan(&n) })
	return n > 0
}

// TableColumns returns the sorted names of the columns of table, the keys of
// Django's column_classes.
func TableColumns(t TB, db *orm.DB, table string) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(schemaColumns(t, db, table)))
}

// schemaColumns returns the columns of a table mapped to whether they accept
// NULL.
func schemaColumns(t TB, db *orm.DB, table string) map[string]bool {
	t.Helper()
	cols := map[string]bool{}
	if isPostgres(db) {
		query := `SELECT column_name, is_nullable FROM information_schema.columns ` +
			`WHERE table_schema = current_schema() AND table_name = $1`
		schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
			var name, nullable string
			if err := rows.Scan(&name, &nullable); err != nil {
				return err
			}
			cols[name] = nullable == "YES"
			return nil
		})
		return cols
	}
	// table_xinfo lists the generated columns too, which table_info hides.
	query := `SELECT name, "notnull", pk FROM pragma_table_xinfo(?)`
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
		var name string
		var notNull, pk int
		if err := rows.Scan(&name, &notNull, &pk); err != nil {
			return err
		}
		// SQLite reports an INTEGER PRIMARY KEY as nullable although it never
		// holds NULL.
		cols[name] = notNull == 0 && pk == 0
		return nil
	})
	return cols
}

// schemaIndexes returns the indexes of a table, the ones that back primary-key
// and unique constraints included. A column of an expression is "", and
// each entry of orders is "ASC" or "DESC".
func schemaIndexes(t TB, db *orm.DB, table string) []schemaIndex {
	t.Helper()
	var out []schemaIndex
	if isPostgres(db) {
		query := `SELECT i.relname, ix.indisunique, array_to_string(ARRAY(` +
			`SELECT a.attname FROM unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord) ` +
			`LEFT JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum ORDER BY k.ord), ',', ''), ` +
			`array_to_string(ARRAY(` +
			`SELECT CASE WHEN o & 1 = 1 THEN 'DESC' ELSE 'ASC' END ` +
			`FROM unnest(ix.indoption::int2[]) WITH ORDINALITY AS k(o, ord) ORDER BY k.ord), ',') ` +
			`FROM pg_index ix ` +
			`JOIN pg_class i ON i.oid = ix.indexrelid ` +
			`JOIN pg_class t ON t.oid = ix.indrelid ` +
			`JOIN pg_namespace n ON n.oid = t.relnamespace ` +
			`WHERE n.nspname = current_schema() AND t.relname = $1 ORDER BY i.relname`
		schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
			var idx schemaIndex
			var cols, orders string
			if err := rows.Scan(&idx.name, &idx.unique, &cols, &orders); err != nil {
				return err
			}
			idx.columns = strings.Split(cols, ",")
			idx.orders = strings.Split(orders, ",")
			out = append(out, idx)
			return nil
		})
		return out
	}
	schemaRows(t, db, `SELECT name, "unique" FROM pragma_index_list(?)`, []any{table}, func(rows *sql.Rows) error {
		var idx schemaIndex
		var unique int
		if err := rows.Scan(&idx.name, &unique); err != nil {
			return err
		}
		idx.unique = unique != 0
		out = append(out, idx)
		return nil
	})
	for i := range out {
		query := `SELECT name, "desc" FROM pragma_index_xinfo(?) WHERE key = 1 ORDER BY seqno`
		schemaRows(t, db, query, []any{out[i].name}, func(rows *sql.Rows) error {
			var col sql.NullString
			var desc int
			if err := rows.Scan(&col, &desc); err != nil {
				return err
			}
			order := "ASC"
			if desc != 0 {
				order = "DESC"
			}
			out[i].columns = append(out[i].columns, col.String)
			out[i].orders = append(out[i].orders, order)
			return nil
		})
	}
	return out
}

// schemaForeignKeys returns the foreign keys of a table.
func schemaForeignKeys(t TB, db *orm.DB, table string) []schemaFK {
	t.Helper()
	var out []schemaFK
	query := `SELECT "from", "table", "to" FROM pragma_foreign_key_list(?)`
	if isPostgres(db) {
		query = `SELECT a.attname, ft.relname, fa.attname FROM pg_constraint c ` +
			`JOIN pg_class t ON t.oid = c.conrelid ` +
			`JOIN pg_namespace n ON n.oid = t.relnamespace ` +
			`JOIN pg_class ft ON ft.oid = c.confrelid ` +
			`JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1] ` +
			`JOIN pg_attribute fa ON fa.attrelid = c.confrelid AND fa.attnum = c.confkey[1] ` +
			`WHERE c.contype = 'f' AND n.nspname = current_schema() AND t.relname = $1`
	}
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
		var fk schemaFK
		var to sql.NullString
		if err := rows.Scan(&fk.column, &fk.toTable, &to); err != nil {
			return err
		}
		fk.toColumn = to.String
		out = append(out, fk)
		return nil
	})
	return out
}

// AssertTableExists asserts that the database has the table (Django's
// assertTableExists).
func AssertTableExists(t TB, db *orm.DB, table string) {
	t.Helper()
	if !schemaTableExists(t, db, table) {
		t.Errorf("table %q does not exist", table)
	}
}

// AssertTableNotExists asserts that the database has no such table (Django's
// assertTableNotExists).
func AssertTableNotExists(t TB, db *orm.DB, table string) {
	t.Helper()
	if schemaTableExists(t, db, table) {
		t.Errorf("table %q exists", table)
	}
}

// AssertColumnExists asserts that the table has the column (Django's
// assertColumnExists).
func AssertColumnExists(t TB, db *orm.DB, table, column string) {
	t.Helper()
	if _, ok := schemaColumns(t, db, table)[column]; !ok {
		t.Errorf("column %q does not exist in table %q", column, table)
	}
}

// AssertColumnNotExists asserts that the table has no such column (Django's
// assertColumnNotExists).
func AssertColumnNotExists(t TB, db *orm.DB, table, column string) {
	t.Helper()
	if _, ok := schemaColumns(t, db, table)[column]; ok {
		t.Errorf("column %q exists in table %q", column, table)
	}
}

// AssertColumnNull asserts that the column accepts NULL (Django's
// assertColumnNull).
func AssertColumnNull(t TB, db *orm.DB, table, column string) {
	t.Helper()
	null, ok := schemaColumns(t, db, table)[column]
	switch {
	case !ok:
		t.Errorf("column %q does not exist in table %q", column, table)
	case !null:
		t.Errorf("column %q of table %q is NOT NULL", column, table)
	}
}

// AssertColumnNotNull asserts that the column rejects NULL (Django's
// assertColumnNotNull).
func AssertColumnNotNull(t TB, db *orm.DB, table, column string) {
	t.Helper()
	null, ok := schemaColumns(t, db, table)[column]
	switch {
	case !ok:
		t.Errorf("column %q does not exist in table %q", column, table)
	case null:
		t.Errorf("column %q of table %q accepts NULL", column, table)
	}
}

// hasIndexOn reports whether the table has an index over exactly the given
// columns, in order. With uniqueOnly set only unique indexes count.
func hasIndexOn(t TB, db *orm.DB, table string, columns []string, uniqueOnly bool) bool {
	t.Helper()
	for _, idx := range schemaIndexes(t, db, table) {
		if slices.Equal(idx.columns, columns) && (idx.unique || !uniqueOnly) {
			return true
		}
	}
	return false
}

// AssertIndexExists asserts that the table has an index over exactly the given
// columns, in order (Django's assertIndexExists). The index of a unique
// constraint counts.
func AssertIndexExists(t TB, db *orm.DB, table string, columns ...string) {
	t.Helper()
	if !hasIndexOn(t, db, table, columns, false) {
		t.Errorf("table %q has no index on (%s)", table, strings.Join(columns, ", "))
	}
}

// AssertIndexNotExists asserts that the table has no index over exactly the
// given columns (Django's assertIndexNotExists).
func AssertIndexNotExists(t TB, db *orm.DB, table string, columns ...string) {
	t.Helper()
	if hasIndexOn(t, db, table, columns, false) {
		t.Errorf("table %q has an index on (%s)", table, strings.Join(columns, ", "))
	}
}

// hasIndexNamed reports whether the table has an index of that name.
func hasIndexNamed(t TB, db *orm.DB, table, name string) bool {
	t.Helper()
	return slices.ContainsFunc(schemaIndexes(t, db, table), func(idx schemaIndex) bool { return idx.name == name })
}

// AssertIndexNameExists asserts that the table has an index of that name
// (Django's assertIndexNameExists).
func AssertIndexNameExists(t TB, db *orm.DB, table, name string) {
	t.Helper()
	if !hasIndexNamed(t, db, table, name) {
		t.Errorf("table %q has no index named %q", table, name)
	}
}

// schemaIndexNamed returns the index of that name of the table, and false
// when the table has none.
func schemaIndexNamed(t TB, db *orm.DB, table, name string) (schemaIndex, bool) {
	t.Helper()
	for _, idx := range schemaIndexes(t, db, table) {
		if idx.name == name {
			return idx, true
		}
	}
	return schemaIndex{}, false
}

// IndexColumns returns the columns of the index name of the table, in
// order, with "" for an expression, as the "columns" of Django's
// get_constraints. It fails the test when the table has no such index.
func IndexColumns(t TB, db *orm.DB, table, name string) []string {
	t.Helper()
	idx, ok := schemaIndexNamed(t, db, table, name)
	if !ok {
		t.Errorf("table %q has no index named %q", table, name)
	}
	return idx.columns
}

// AssertIndexOrder asserts that the index name of the table orders its
// columns and expressions as orders, each "ASC" or "DESC" (Django's
// assertIndexOrder).
func AssertIndexOrder(t TB, db *orm.DB, table, name string, orders ...string) {
	t.Helper()
	idx, ok := schemaIndexNamed(t, db, table, name)
	switch {
	case !ok:
		t.Errorf("table %q has no index named %q", table, name)
	case !slices.Equal(idx.orders, orders):
		t.Errorf("index %q of table %q orders %v, want %v", name, table, idx.orders, orders)
	}
}

// AssertIndexNameNotExists asserts that the table has no index of that name
// (Django's assertIndexNameNotExists).
func AssertIndexNameNotExists(t TB, db *orm.DB, table, name string) {
	t.Helper()
	if hasIndexNamed(t, db, table, name) {
		t.Errorf("table %q has an index named %q", table, name)
	}
}

// AssertUniqueConstraintExists asserts that exactly the given columns are
// unique together, in order (Django's assertUniqueConstraintExists).
func AssertUniqueConstraintExists(t TB, db *orm.DB, table string, columns ...string) {
	t.Helper()
	if !hasIndexOn(t, db, table, columns, true) {
		t.Errorf("table %q has no unique constraint on (%s)", table, strings.Join(columns, ", "))
	}
}

// AssertUniqueConstraintNotExists asserts that the given columns are not
// unique together (Django's assertUniqueConstraintExists with value=False).
func AssertUniqueConstraintNotExists(t TB, db *orm.DB, table string, columns ...string) {
	t.Helper()
	if hasIndexOn(t, db, table, columns, true) {
		t.Errorf("table %q has a unique constraint on (%s)", table, strings.Join(columns, ", "))
	}
}

// constraintNamePattern finds the named table constraints in the CREATE TABLE
// statement that SQLite keeps.
var constraintNamePattern = regexp.MustCompile(`CONSTRAINT\s+"((?:[^"]|"")+)"`)

// hasConstraintNamed reports whether the table has a constraint or an index of
// that name. SQLite keeps no name for a table constraint other than the one in
// its CREATE TABLE statement, which Django's introspection parses too.
func hasConstraintNamed(t TB, db *orm.DB, table, name string) bool {
	t.Helper()
	if hasIndexNamed(t, db, table, name) {
		return true
	}
	found := false
	if isPostgres(db) {
		query := `SELECT c.conname FROM pg_constraint c ` +
			`JOIN pg_class t ON t.oid = c.conrelid ` +
			`JOIN pg_namespace n ON n.oid = t.relnamespace ` +
			`WHERE n.nspname = current_schema() AND t.relname = $1`
		schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
			var conname string
			if err := rows.Scan(&conname); err != nil {
				return err
			}
			found = found || conname == name
			return nil
		})
		return found
	}
	schemaRows(t, db, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, []any{table}, func(rows *sql.Rows) error {
		var ddl string
		if err := rows.Scan(&ddl); err != nil {
			return err
		}
		for _, m := range constraintNamePattern.FindAllStringSubmatch(ddl, -1) {
			found = found || strings.ReplaceAll(m[1], `""`, `"`) == name
		}
		return nil
	})
	return found
}

// AssertConstraintExists asserts that the table has a constraint, or an index
// that enforces one, of that name (Django's assertConstraintExists).
func AssertConstraintExists(t TB, db *orm.DB, table, name string) {
	t.Helper()
	if !hasConstraintNamed(t, db, table, name) {
		t.Errorf("table %q has no constraint named %q", table, name)
	}
}

// AssertConstraintNotExists asserts that the table has no constraint or index
// of that name (Django's assertConstraintNotExists).
func AssertConstraintNotExists(t TB, db *orm.DB, table, name string) {
	t.Helper()
	if hasConstraintNamed(t, db, table, name) {
		t.Errorf("table %q has a constraint named %q", table, name)
	}
}

// hasFK reports whether column references toTable(toColumn). SQLite leaves
// the target column empty when the key points at the primary key implicitly;
// that matches any toColumn.
func hasFK(t TB, db *orm.DB, table, column, toTable, toColumn string) bool {
	t.Helper()
	for _, fk := range schemaForeignKeys(t, db, table) {
		if fk.column == column && fk.toTable == toTable && (fk.toColumn == toColumn || fk.toColumn == "") {
			return true
		}
	}
	return false
}

// AssertFKExists asserts that column of table is a foreign key to
// toTable(toColumn) (Django's assertFKExists).
func AssertFKExists(t TB, db *orm.DB, table, column, toTable, toColumn string) {
	t.Helper()
	if !hasFK(t, db, table, column, toTable, toColumn) {
		t.Errorf("table %q has no foreign key %s -> %s(%s)", table, column, toTable, toColumn)
	}
}

// AssertFKNotExists asserts that column of table is no foreign key to
// toTable(toColumn) (Django's assertFKNotExists).
func AssertFKNotExists(t TB, db *orm.DB, table, column, toTable, toColumn string) {
	t.Helper()
	if hasFK(t, db, table, column, toTable, toColumn) {
		t.Errorf("table %q has a foreign key %s -> %s(%s)", table, column, toTable, toColumn)
	}
}

// schemaTableComment returns the comment of the table. SQLite stores no
// comments, so it returns "" there.
func schemaTableComment(t TB, db *orm.DB, table string) string {
	t.Helper()
	if !isPostgres(db) {
		return ""
	}
	query := `SELECT obj_description(c.oid, 'pg_class') FROM pg_class c ` +
		`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
		`WHERE n.nspname = current_schema() AND c.relname = $1`
	var comment sql.NullString
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error { return rows.Scan(&comment) })
	return comment.String
}

// schemaColumnComment returns the comment of a column of the table. SQLite
// stores no comments, so it returns "" there.
func schemaColumnComment(t TB, db *orm.DB, table, column string) string {
	t.Helper()
	if !isPostgres(db) {
		return ""
	}
	query := `SELECT col_description(c.oid, a.attnum) FROM pg_attribute a ` +
		`JOIN pg_class c ON c.oid = a.attrelid ` +
		`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
		`WHERE n.nspname = current_schema() AND c.relname = $1 AND a.attname = $2`
	var comment sql.NullString
	schemaRows(t, db, query, []any{table, column}, func(rows *sql.Rows) error { return rows.Scan(&comment) })
	return comment.String
}

// AssertTableComment asserts that the table has the comment (Django's
// assertTableComment).
func AssertTableComment(t TB, db *orm.DB, table, comment string) {
	t.Helper()
	if got := schemaTableComment(t, db, table); got != comment {
		t.Errorf("table %q has the comment %q, want %q", table, got, comment)
	}
}

// AssertTableCommentNotExists asserts that the table has no comment (Django's
// assertTableCommentNotExists).
func AssertTableCommentNotExists(t TB, db *orm.DB, table string) {
	t.Helper()
	if got := schemaTableComment(t, db, table); got != "" {
		t.Errorf("table %q has the comment %q", table, got)
	}
}

// AssertColumnComment asserts that column of table has the comment. An empty
// comment asserts that the column has none. Django's schema tests compare
// get_column_comment with the expected comment.
func AssertColumnComment(t TB, db *orm.DB, table, column, comment string) {
	t.Helper()
	if got := schemaColumnComment(t, db, table, column); got != comment {
		t.Errorf("column %s.%s has the comment %q, want %q", table, column, got, comment)
	}
}

// CollationFor returns the collation that Django's test_collations of the
// dialect of db names for purpose, such as "non_default", "ci", "cs" or
// "deterministic", or "" when the dialect has none for it.
func CollationFor(db *orm.DB, purpose string) string {
	if isPostgres(db) {
		return map[string]string{
			"deterministic": "C", "non_default": "sv-x-icu", "swedish_ci": "sv-x-icu", "virtual": "sv-x-icu",
		}[purpose]
	}
	return map[string]string{"ci": "nocase", "cs": "binary", "non_default": "nocase", "virtual": "nocase"}[purpose]
}

// schemaColumnCollation returns the collation of a column of the table, or
// "" for the default one, as Django's introspection reports it: the name in
// pg_collation on PostgreSQL and the name after COLLATE in the table
// definition on SQLite.
func schemaColumnCollation(t TB, db *orm.DB, table, column string) string {
	t.Helper()
	if isPostgres(db) {
		query := `SELECT CASE WHEN co.collname = 'default' THEN '' ELSE co.collname END FROM pg_attribute a ` +
			`JOIN pg_class c ON c.oid = a.attrelid ` +
			`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
			`LEFT JOIN pg_collation co ON co.oid = a.attcollation ` +
			`WHERE n.nspname = current_schema() AND c.relname = $1 AND a.attname = $2`
		var collation sql.NullString
		schemaRows(t, db, query, []any{table, column}, func(rows *sql.Rows) error { return rows.Scan(&collation) })
		return collation.String
	}
	var definition string
	schemaRows(t, db, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, []any{table},
		func(rows *sql.Rows) error { return rows.Scan(&definition) })
	return sqliteColumnCollation(definition, column)
}

// sqliteColumnCollation returns the collation after COLLATE in the
// definition of column in the CREATE TABLE statement definition, or "".
func sqliteColumnCollation(definition, column string) string {
	open, closing := strings.IndexByte(definition, '('), strings.LastIndexByte(definition, ')')
	if open < 0 || closing < open {
		return ""
	}
	for _, def := range splitTopLevel(definition[open+1 : closing]) {
		tokens := strings.Fields(def)
		if len(tokens) == 0 || strings.Trim(tokens[0], "\"`[]") != column {
			continue
		}
		for i, token := range tokens[:len(tokens)-1] {
			if strings.EqualFold(token, "COLLATE") {
				return strings.Trim(tokens[i+1], `"`)
			}
		}
		return ""
	}
	return ""
}

// splitTopLevel splits s at the commas outside parentheses and quotes.
func splitTopLevel(s string) []string {
	var parts []string
	depth, start := 0, 0
	var quote rune
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'' || r == '`':
			quote = r
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// AssertColumnCollation asserts that column of table has the collation. An
// empty collation asserts that the column has the default one. Django's
// tests compare get_column_collation with the expected collation
// (assertColumnCollation).
func AssertColumnCollation(t TB, db *orm.DB, table, column, collation string) {
	t.Helper()
	if got := schemaColumnCollation(t, db, table, column); got != collation {
		t.Errorf("column %s.%s has the collation %q, want %q", table, column, got, collation)
	}
}

// PrimaryKeyColumns returns the columns of the primary key of table, in key
// order, or none when the table has no primary key.
func PrimaryKeyColumns(t TB, db *orm.DB, table string) []string {
	t.Helper()
	query := `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`
	if isPostgres(db) {
		query = `SELECT a.attname FROM pg_index i ` +
			`JOIN pg_class c ON c.oid = i.indrelid ` +
			`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
			`JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = ANY(i.indkey) ` +
			`WHERE n.nspname = current_schema() AND c.relname = $1 AND i.indisprimary`
	}
	var columns []string
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		columns = append(columns, name)
		return nil
	})
	return columns
}

// AssertPrimaryKey asserts that column is the primary key of table, as
// Django's schema tests compare get_primary_key with it.
func AssertPrimaryKey(t TB, db *orm.DB, table, column string) {
	t.Helper()
	if columns := PrimaryKeyColumns(t, db, table); len(columns) != 1 || columns[0] != column {
		t.Errorf("table %q has the primary key %v, want %q", table, columns, column)
	}
}

// ConstraintCounts holds the number of foreign keys, unique constraints and
// other indexes on one column, the dict of Django's get_constraints_count.
type ConstraintCounts struct {
	FKs     int
	Uniques int
	Indexes int
}

// CountConstraints counts the constraints of table on exactly the column
// column: the foreign keys to toTable(toColumn), the unique constraints and
// unique indexes, and the other indexes (Django's get_constraints_count).
func CountConstraints(t TB, db *orm.DB, table, column, toTable, toColumn string) ConstraintCounts {
	t.Helper()
	var counts ConstraintCounts
	for _, fk := range schemaForeignKeys(t, db, table) {
		if fk.column == column && fk.toTable == toTable && (fk.toColumn == toColumn || fk.toColumn == "") {
			counts.FKs++
		}
	}
	for _, idx := range schemaIndexes(t, db, table) {
		if len(idx.columns) != 1 || idx.columns[0] != column {
			continue
		}
		if idx.unique {
			counts.Uniques++
		} else {
			counts.Indexes++
		}
	}
	return counts
}

// ConstraintsForColumn returns the sorted names of the constraints and
// indexes of table whose only column is column (Django's
// get_constraints_for_column). On SQLite it returns the named indexes, as
// the constraints of a table there have no names.
func ConstraintsForColumn(t TB, db *orm.DB, table, column string) []string {
	t.Helper()
	var names []string
	if isPostgres(db) {
		query := `SELECT c.conname FROM pg_constraint c ` +
			`JOIN pg_class t ON t.oid = c.conrelid ` +
			`JOIN pg_namespace n ON n.oid = t.relnamespace ` +
			`WHERE n.nspname = current_schema() AND t.relname = $1 AND ARRAY(` +
			`SELECT a.attname::text FROM unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ` +
			`JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum ORDER BY k.ord) = ARRAY[$2]`
		schemaRows(t, db, query, []any{table, column}, func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			names = append(names, name)
			return nil
		})
	}
	for _, idx := range schemaIndexes(t, db, table) {
		if len(idx.columns) == 1 && idx.columns[0] == column &&
			!strings.HasPrefix(idx.name, "sqlite_autoindex_") && !slices.Contains(names, idx.name) {
			names = append(names, idx.name)
		}
	}
	slices.Sort(names)
	return names
}

// ConstraintOpclasses returns the operator classes of the columns of the
// PostgreSQL index named name in the current schema, in column order
// (Django's get_constraint_opclasses).
func ConstraintOpclasses(t TB, db *orm.DB, name string) []string {
	t.Helper()
	var out []string
	query := `SELECT oc.opcname FROM pg_index i ` +
		`JOIN pg_class c ON c.oid = i.indexrelid ` +
		`JOIN pg_namespace n ON n.oid = c.relnamespace ` +
		`CROSS JOIN LATERAL unnest(i.indclass::oid[]) WITH ORDINALITY AS k(opc, ord) ` +
		`JOIN pg_opclass oc ON oc.oid = k.opc ` +
		`WHERE n.nspname = current_schema() AND c.relname = $1 ORDER BY k.ord`
	schemaRows(t, db, query, []any{name}, func(rows *sql.Rows) error {
		var opcname string
		if err := rows.Scan(&opcname); err != nil {
			return err
		}
		out = append(out, opcname)
		return nil
	})
	return out
}
