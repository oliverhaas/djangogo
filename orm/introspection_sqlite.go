package orm

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sqliteFieldSize matches the type of a character column, Django's
// field_size_re. It ignores case, as djangogo writes the types in upper
// case.
var sqliteFieldSize = regexp.MustCompile(`(?i)^\s*(?:var)?char\s*\(\s*(\d+)\s*\)\s*$`)

// sqliteTableDefinition returns the CREATE TABLE statement of table, or ""
// for a view or a table that does not exist.
func (db *DB) sqliteTableDefinition(ctx context.Context, table string) (string, error) {
	var ddl string
	err := db.introspect(ctx, "definition of "+table, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`,
		[]any{table}, func(rows *sql.Rows) error { return rows.Scan(&ddl) })
	return ddl, err
}

// sqliteTableDescription reads the columns of table from PRAGMA table_xinfo,
// as Django's SQLite get_table_description does. The hidden columns of a
// virtual table are left out. A column of a primary key of more than one
// column is no AutoField, and an INTEGER primary key is not null.
func (db *DB) sqliteTableDescription(ctx context.Context, table string) ([]ColumnInfo, error) {
	ddl, err := db.sqliteTableDefinition(ctx, table)
	if err != nil {
		return nil, err
	}
	collations := sqliteCollations(ddl)
	var columns []ColumnInfo
	pks := 0
	err = db.introspect(ctx, "columns of "+table, `SELECT name, type, "notnull", coalesce(dflt_value, ''), pk, hidden FROM pragma_table_xinfo(?) ORDER BY cid`,
		[]any{table}, func(rows *sql.Rows) error {
			var c ColumnInfo
			var notNull bool
			var pk, hidden int
			if err := rows.Scan(&c.Name, &c.Type, &notNull, &c.Default, &pk, &hidden); err != nil {
				return err
			}
			if hidden == 1 {
				return nil
			}
			c.Null = !notNull
			if m := sqliteFieldSize.FindStringSubmatch(c.Type); m != nil {
				c.Size, _ = strconv.Atoi(m[1])
			}
			c.Collation = collations[c.Name]
			c.AutoField = pk > 0
			if c.AutoField {
				pks++
			}
			// Django's has_json_constraint: SQLite's LIKE ignores the case.
			c.JSON = sqliteHasJSONCheck(ddl, c.Name)
			columns = append(columns, c)
			return nil
		})
	if err != nil {
		return nil, err
	}
	for i, c := range columns {
		switch {
		case pks > 1:
			columns[i].AutoField = false
		case c.AutoField && strings.EqualFold(c.Type, "INTEGER"):
			// The column is the rowid, which is never NULL. Django declares it
			// NOT NULL; djangogo's INTEGER PRIMARY KEY AUTOINCREMENT does not.
			columns[i].Null = false
		}
	}
	return columns, nil
}

// sqliteHasJSONCheck reports whether the CREATE TABLE statement ddl holds
// json_valid("column") in any case.
func sqliteHasJSONCheck(ddl, column string) bool {
	return strings.Contains(strings.ToLower(ddl), strings.ToLower(`json_valid("`+column+`")`))
}

// sqliteCollations returns the collation after COLLATE of each column of a
// CREATE TABLE statement, Django's _get_column_collations. A column without
// one is left out.
func sqliteCollations(ddl string) map[string]string {
	out := map[string]string{}
	open, closing := strings.IndexByte(ddl, '('), strings.LastIndexByte(ddl, ')')
	if open < 0 || closing < open {
		return out
	}
	for _, def := range splitTopLevel(ddl[open+1 : closing]) {
		tokens := strings.Fields(def)
		if len(tokens) == 0 {
			continue
		}
		for i, token := range tokens[:len(tokens)-1] {
			if strings.EqualFold(token, "COLLATE") {
				out[strings.Trim(tokens[0], "\"`[]")] = strings.Trim(tokens[i+1], `"`)
				break
			}
		}
	}
	return out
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

// sqlitePrimaryKeyColumns returns the columns of the primary key of table in
// their order in the key. Django's get_primary_key_columns returns them in
// the order of the table.
func (db *DB) sqlitePrimaryKeyColumns(ctx context.Context, table string) ([]string, error) {
	type pkColumn struct {
		name string
		pos  int
	}
	var pk []pkColumn
	err := db.introspect(ctx, "primary key of "+table, `SELECT name, pk FROM pragma_table_info(?) WHERE pk > 0`,
		[]any{table}, func(rows *sql.Rows) error {
			var c pkColumn
			if err := rows.Scan(&c.name, &c.pos); err != nil {
				return err
			}
			pk = append(pk, c)
			return nil
		})
	if err != nil || len(pk) == 0 {
		return nil, err
	}
	slices.SortFunc(pk, func(a, b pkColumn) int { return a.pos - b.pos })
	cols := make([]string, len(pk))
	for i, c := range pk {
		cols[i] = c.name
	}
	return cols, nil
}

// sqliteConstraints returns the constraints of the CREATE TABLE statement of
// table, its indexes that CREATE INDEX made, its primary key and its
// foreign keys, as Django's SQLite get_constraints does.
func (db *DB) sqliteConstraints(ctx context.Context, table string) (map[string]ConstraintInfo, error) {
	ddl, err := db.sqliteTableDefinition(ctx, table)
	if err != nil {
		return nil, err
	}
	out := map[string]ConstraintInfo{}
	if ddl != "" {
		columns := map[string]bool{}
		err := db.introspect(ctx, "columns of "+table, `SELECT name FROM pragma_table_xinfo(?)`, []any{table}, func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			columns[name] = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		out = parseSQLiteConstraints(ddl, columns)
	}

	type indexRow struct {
		name, sql string
		unique    bool
	}
	var indexes []indexRow
	err = db.introspect(ctx, "indexes of "+table, `SELECT l.name, l."unique", m.sql FROM pragma_index_list(?) l `+
		`JOIN sqlite_master m ON m.type = 'index' AND m.name = l.name WHERE m.sql IS NOT NULL ORDER BY l.seq`,
		[]any{table}, func(rows *sql.Rows) error {
			var r indexRow
			if err := rows.Scan(&r.name, &r.unique, &r.sql); err != nil {
				return err
			}
			indexes = append(indexes, r)
			return nil
		})
	if err != nil {
		return nil, err
	}
	for _, idx := range indexes {
		if _, ok := out[idx.name]; ok {
			continue
		}
		cols := []string{}
		err := db.introspect(ctx, "columns of index "+idx.name, `SELECT coalesce(name, '') FROM pragma_index_info(?) ORDER BY seqno`,
			[]any{idx.name}, func(rows *sql.Rows) error {
				var col string
				if err := rows.Scan(&col); err != nil {
					return err
				}
				cols = append(cols, col)
				return nil
			})
		if err != nil {
			return nil, err
		}
		// SQLite has no index type other than the b-tree.
		out[idx.name] = ConstraintInfo{Columns: cols, Unique: idx.unique, Index: true, Type: "idx", Orders: sqliteIndexOrders(idx.sql)}
	}

	pk, err := db.sqlitePrimaryKeyColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	if len(pk) > 0 {
		// SQLite gives the key no name, and it is no unique constraint.
		out["__primary__"] = ConstraintInfo{Columns: pk, PrimaryKey: true}
	}
	var fks [][3]string
	err = db.introspect(ctx, "relations of "+table, `SELECT "from", "table", coalesce("to", '') FROM pragma_foreign_key_list(?)`,
		[]any{table}, func(rows *sql.Rows) error {
			var fk [3]string
			if err := rows.Scan(&fk[0], &fk[1], &fk[2]); err != nil {
				return err
			}
			fks = append(fks, fk)
			return nil
		})
	if err != nil {
		return nil, err
	}
	for i, fk := range fks {
		out[fmt.Sprintf("fk_%d", i)] = ConstraintInfo{Columns: []string{fk[0]}, ForeignKey: []string{fk[1], fk[2]}}
	}
	return out, nil
}

// sqliteIndexOrders returns "ASC" or "DESC" for each column of the column
// list of a CREATE INDEX statement, Django's _get_index_columns_orders.
func sqliteIndexOrders(ddl string) []string {
	toks := tokenizeSQLite(ddl)
	start := slices.IndexFunc(toks, func(tok sqliteToken) bool { return tok.kind == '(' })
	if start < 0 {
		return nil
	}
	var orders []string
	deep := 0
	desc := false
	for _, tok := range toks[start+1:] {
		switch {
		case tok.kind == '(':
			deep++
		case tok.kind == ')' && deep == 0:
			return append(orders, sqliteOrder(desc))
		case tok.kind == ')':
			deep--
		case tok.kind == ',' && deep == 0:
			orders = append(orders, sqliteOrder(desc))
			desc = false
			continue
		}
		desc = tok.keyword("DESC")
	}
	return orders
}

// sqliteOrder returns "DESC" for a descending column and "ASC" otherwise.
func sqliteOrder(desc bool) string {
	if desc {
		return "DESC"
	}
	return "ASC"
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
