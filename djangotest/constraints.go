package djangotest

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/orm"
)

// ConstraintInfo describes a constraint or an index of a table, an entry of
// the result of Django's connection.introspection.get_constraints.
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
}

// Constraints returns the constraints and the indexes of table by name, as
// Django's get_constraints does. SQLite keeps no name for a constraint
// without a CONSTRAINT clause; Constraints names it as Django does:
// "__unnamed_constraint_<n>__" in the order of the CREATE TABLE statement,
// "__primary__" for the primary key and "fk_<n>" for a foreign key.
func Constraints(t TB, db *orm.DB, table string) map[string]ConstraintInfo {
	t.Helper()
	if isPostgres(db) {
		return postgresConstraints(t, db, table)
	}
	return sqliteConstraints(t, db, table)
}

// postgresConstraints returns the constraints and the indexes of table in
// the current schema: first the constraints of pg_constraint, then the
// indexes that back none of them.
func postgresConstraints(t TB, db *orm.DB, table string) map[string]ConstraintInfo {
	t.Helper()
	out := map[string]ConstraintInfo{}
	query := `SELECT c.conname, array_to_string(ARRAY(` +
		`SELECT ca.attname FROM unnest(c.conkey) WITH ORDINALITY cols(colid, arridx) ` +
		`JOIN pg_attribute ca ON ca.attrelid = c.conrelid AND ca.attnum = cols.colid ORDER BY cols.arridx), ','), ` +
		`c.contype, coalesce((SELECT fkc.relname || '.' || fka.attname FROM pg_attribute fka ` +
		`JOIN pg_class fkc ON fkc.oid = fka.attrelid WHERE fka.attrelid = c.confrelid AND fka.attnum = c.confkey[1]), '') ` +
		`FROM pg_constraint c JOIN pg_class cl ON cl.oid = c.conrelid ` +
		`JOIN pg_namespace n ON n.oid = cl.relnamespace ` +
		`WHERE n.nspname = current_schema() AND cl.relname = $1`
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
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
	query = `SELECT i.relname, array_to_string(ARRAY(` +
		`SELECT coalesce(a.attname, '') FROM unnest(ix.indkey) WITH ORDINALITY k(attnum, ord) ` +
		`LEFT JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum ORDER BY k.ord), ','), ` +
		`ix.indisunique, ix.indisprimary ` +
		`FROM pg_index ix JOIN pg_class t ON t.oid = ix.indrelid ` +
		`JOIN pg_class i ON i.oid = ix.indexrelid ` +
		`JOIN pg_namespace n ON n.oid = t.relnamespace ` +
		`WHERE n.nspname = current_schema() AND t.relname = $1`
	schemaRows(t, db, query, []any{table}, func(rows *sql.Rows) error {
		var name, columns string
		var unique, primary bool
		if err := rows.Scan(&name, &columns, &unique, &primary); err != nil {
			return err
		}
		if _, ok := out[name]; !ok {
			out[name] = ConstraintInfo{Columns: splitColumns(columns), PrimaryKey: primary, Unique: unique, Index: true}
		}
		return nil
	})
	return out
}

// splitColumns splits the comma-separated column list of an introspection
// query.
func splitColumns(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

// sqliteConstraints returns the constraints of the CREATE TABLE statement of
// table, its indexes that CREATE INDEX made, its primary key and its
// foreign keys, as Django's SQLite introspection does.
func sqliteConstraints(t TB, db *orm.DB, table string) map[string]ConstraintInfo {
	t.Helper()
	var ddl string
	schemaRows(t, db, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, []any{table}, func(rows *sql.Rows) error {
		return rows.Scan(&ddl)
	})
	columns := map[string]bool{}
	var pk []struct {
		name string
		pos  int
	}
	schemaRows(t, db, `SELECT name, pk FROM pragma_table_info(?)`, []any{table}, func(rows *sql.Rows) error {
		var name string
		var pos int
		if err := rows.Scan(&name, &pos); err != nil {
			return err
		}
		columns[name] = true
		if pos > 0 {
			pk = append(pk, struct {
				name string
				pos  int
			}{name, pos})
		}
		return nil
	})
	out := parseSQLiteConstraints(ddl, columns)

	type indexRow struct {
		name   string
		unique bool
	}
	var indexes []indexRow
	schemaRows(t, db, `SELECT l.name, l."unique" FROM pragma_index_list(?) l `+
		`JOIN sqlite_master m ON m.type = 'index' AND m.name = l.name WHERE m.sql IS NOT NULL ORDER BY l.seq`,
		[]any{table}, func(rows *sql.Rows) error {
			var r indexRow
			if err := rows.Scan(&r.name, &r.unique); err != nil {
				return err
			}
			indexes = append(indexes, r)
			return nil
		})
	for _, idx := range indexes {
		cols := []string{}
		schemaRows(t, db, `SELECT coalesce(name, '') FROM pragma_index_info(?) ORDER BY seqno`, []any{idx.name}, func(rows *sql.Rows) error {
			var col string
			if err := rows.Scan(&col); err != nil {
				return err
			}
			cols = append(cols, col)
			return nil
		})
		if _, ok := out[idx.name]; !ok {
			out[idx.name] = ConstraintInfo{Columns: cols, Unique: idx.unique, Index: true}
		}
	}

	if len(pk) > 0 {
		slices.SortFunc(pk, func(a, b struct {
			name string
			pos  int
		},
		) int {
			return a.pos - b.pos
		})
		cols := make([]string, len(pk))
		for i, c := range pk {
			cols[i] = c.name
		}
		out["__primary__"] = ConstraintInfo{Columns: cols, PrimaryKey: true}
	}
	for i, fk := range schemaForeignKeys(t, db, table) {
		out[fmt.Sprintf("fk_%d", i)] = ConstraintInfo{Columns: []string{fk.column}, ForeignKey: []string{fk.toTable, fk.toColumn}}
	}
	return out
}

// sqliteToken is a token of a CREATE TABLE statement of SQLite.
type sqliteToken struct {
	// kind is '(' , ')' or ',' for punctuation, 'w' for a bare word, 'q' for
	// a quoted identifier and 'o' for anything else.
	kind byte
	// val is the word, or the quoted identifier without its quotes.
	val string
}

// keyword reports whether the token is the bare word kw in any case.
func (tok sqliteToken) keyword(kw string) bool {
	return tok.kind == 'w' && strings.EqualFold(tok.val, kw)
}

// identifier reports whether the token is a name: a bare word or a quoted
// identifier.
func (tok sqliteToken) identifier() bool { return tok.kind == 'w' || tok.kind == 'q' }

// tokenizeSQLite splits a CREATE TABLE statement into the tokens that
// constraint parsing needs. Whitespace is dropped; string literals,
// numbers and operators become 'o' tokens.
func tokenizeSQLite(s string) []sqliteToken {
	var toks []sqliteToken
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(' || c == ')' || c == ',':
			toks = append(toks, sqliteToken{kind: c})
			i++
		case c == '"' || c == '`' || c == '[' || c == '\'':
			end := c
			if c == '[' {
				end = ']'
			}
			var b strings.Builder
			j := i + 1
			for j < len(s) {
				if s[j] == end {
					if end != ']' && j+1 < len(s) && s[j+1] == end {
						b.WriteByte(end)
						j += 2
						continue
					}
					break
				}
				b.WriteByte(s[j])
				j++
			}
			kind := byte('q')
			if c == '\'' {
				kind = 'o'
			}
			toks = append(toks, sqliteToken{kind: kind, val: b.String()})
			i = j + 1
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			for j < len(s) && (s[j] == '_' || s[j] == '$' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			toks = append(toks, sqliteToken{kind: 'w', val: s[i:j]})
			i = j
		default:
			toks = append(toks, sqliteToken{kind: 'o', val: s[i : i+1]})
			i++
		}
	}
	return toks
}

// parseSQLiteConstraints returns the unique and check constraints of a
// CREATE TABLE statement, Django's _parse_table_constraints. columns holds
// the columns of the table; a check constraint covers the ones its
// condition names.
func parseSQLiteConstraints(ddl string, columns map[string]bool) map[string]ConstraintInfo {
	out := map[string]ConstraintInfo{}
	toks := tokenizeSQLite(ddl)
	i := slices.IndexFunc(toks, func(tok sqliteToken) bool { return tok.kind == '(' }) + 1
	if i == 0 {
		return out
	}
	unnamed := 0
	add := func(name string, info *ConstraintInfo) {
		if info == nil {
			return
		}
		if name == "" {
			unnamed++
			name = fmt.Sprintf("__unnamed_constraint_%d__", unnamed)
		}
		out[name] = *info
	}
	for i < len(toks) {
		name, unique, check, end, next := parseSQLiteDefinition(toks, i, columns)
		add(name, unique)
		add(name, check)
		i = next
		if end == ')' {
			break
		}
	}
	return out
}

// parseSQLiteDefinition parses the column or table constraint definition
// that starts at toks[i], Django's _parse_column_or_constraint_definition.
// It returns the name of a table constraint, the unique and the check
// constraint of the definition, the punctuation that ended it and the index
// of the next definition.
func parseSQLiteDefinition(toks []sqliteToken, i int, columns map[string]bool) (name string, unique, check *ConstraintInfo, end byte, next int) {
	var (
		started, isConstraint, named bool
		fieldName                    string
		inUnique, inCheck            bool
		uniqueDeep, checkDeep, deep  int
		uniqueColumns, checkColumns  []string
	)
	for ; i < len(toks); i++ {
		tok := toks[i]
		switch {
		case tok.kind == '(':
			deep++
		case tok.kind == ')':
			deep--
			if deep < 0 {
				end = ')'
			}
		case tok.kind == ',' && deep == 0:
			end = ','
		}
		if end != 0 {
			i++
			break
		}
		if !started {
			started = true
			isConstraint = tok.keyword("CONSTRAINT")
			if isConstraint {
				continue
			}
		}
		if isConstraint {
			if !named && tok.identifier() {
				name, named = tok.val, true
			}
			switch {
			case tok.keyword("UNIQUE"):
				inUnique, uniqueDeep = true, deep
			case inUnique:
				if uniqueDeep == deep {
					if len(uniqueColumns) > 0 {
						inUnique = false
					}
					continue
				}
				if tok.identifier() {
					uniqueColumns = append(uniqueColumns, tok.val)
				}
			}
		} else {
			if fieldName == "" && tok.identifier() {
				fieldName = tok.val
			}
			if tok.keyword("UNIQUE") {
				uniqueColumns = []string{fieldName}
			}
		}
		switch {
		case tok.keyword("CHECK"):
			inCheck, checkDeep = true, deep
		case inCheck:
			if checkDeep == deep {
				if len(checkColumns) > 0 {
					inCheck = false
				}
				continue
			}
			if tok.identifier() && columns[tok.val] {
				checkColumns = append(checkColumns, tok.val)
			}
		}
	}
	if len(uniqueColumns) > 0 {
		unique = &ConstraintInfo{Columns: uniqueColumns, Unique: true}
	}
	if len(checkColumns) > 0 {
		check = &ConstraintInfo{Columns: checkColumns, Check: true}
	}
	return name, unique, check, end, i
}
