package orm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// TablespaceSQL returns the clause of dialect d that places a table or an
// index in tablespace, Django's DatabaseOperations.tablespace_sql: TABLESPACE
// "name", or USING INDEX TABLESPACE "name" for the index of a unique column
// inside CREATE TABLE when inline is true. It returns "" when tablespace is
// empty or d has no Features.Tablespaces.
func TablespaceSQL(d Dialect, tablespace string, inline bool) string {
	if tablespace == "" || !dialectFeatures(d).Tablespaces {
		return ""
	}
	if inline {
		return "USING INDEX TABLESPACE " + d.Quote(tablespace)
	}
	return "TABLESPACE " + d.Quote(tablespace)
}

// IndexTablespace returns the tablespace of an index that names none of its
// own, Django's _get_index_tablespace_sql: fields holds the db_tablespace of
// each field of the index, and the one of a single field wins, then
// defaultIndex (DEFAULT_INDEX_TABLESPACE), then table, the tablespace of the
// table of the model.
func IndexTablespace(fields []string, defaultIndex, table string) string {
	if len(fields) == 1 && fields[0] != "" {
		return fields[0]
	}
	if defaultIndex != "" {
		return defaultIndex
	}
	return table
}

// withTablespace appends the TABLESPACE clause of tablespace to the CREATE
// INDEX statement stmt.
func withTablespace(d Dialect, stmt, tablespace string) string {
	if clause := TablespaceSQL(d, tablespace, false); clause != "" {
		return stmt + " " + clause
	}
	return stmt
}

// PatternOps returns the operator class that an index of the column of f
// needs on PostgreSQL to serve LIKE queries outside the C locale:
// varchar_pattern_ops for a varchar column, text_pattern_ops for a text
// column. It returns "" for another column type and on another dialect.
func PatternOps(d Dialect, f *Field) string {
	if d.Name() != "postgres" {
		return ""
	}
	typ := strings.ToLower(d.ColumnType(&Field{Kind: f.Kind, MaxLength: f.MaxLength, DBType: f.DBType, Null: true}))
	switch {
	case strings.HasPrefix(typ, "varchar"):
		return "varchar_pattern_ops"
	case strings.HasPrefix(typ, "text"):
		return "text_pattern_ops"
	}
	return ""
}

// LikeIndexName returns the name of the index with the PatternOps operator
// class of column of table, the name Django gives it with the suffix "_like".
func LikeIndexName(d Dialect, table, column string) string {
	return CreateIndexName(table, []string{column}, "_like", MaxNameLength(d))
}

// DeterministicCollation reports whether the PostgreSQL collation is
// deterministic, Django's _is_collation_deterministic. PostgreSQL rejects an
// index with a pattern operator class on a column with a nondeterministic
// collation. An unknown collation is not deterministic.
func DeterministicCollation(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, collation string,
) (bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT collisdeterministic FROM pg_collation WHERE collname = $1", collation)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	deterministic := false
	if rows.Next() {
		if err := rows.Scan(&deterministic); err != nil {
			return false, err
		}
	}
	return deterministic, rows.Err()
}

// createTableExtras executes the post-CREATE TABLE statements for m: field
// indexes (db_index and foreign keys), the PostgreSQL indexes with a pattern
// operator class of indexed and unique varchar and text columns,
// model-level Meta.Indexes, and Meta.UniqueTogether constraints.
func (db *DB) createTableExtras(ctx context.Context, m *Model) error {
	d := db.dialect
	maxLen := MaxNameLength(d)
	table := m.Table()

	for _, f := range m.LocalFields() {
		if (f.DBIndex || f.Rel != nil) && !f.Unique && !f.PrimaryKey {
			name := CreateIndexName(table, []string{f.Column}, "", maxLen)
			stmt := "CREATE INDEX " + d.Quote(name) + " ON " + d.Quote(table) + " (" + d.Quote(f.Column) + ")"
			stmt = withTablespace(d, stmt, m.IndexTablespace(f))
			if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("orm: create index %s on %s: %w", name, table, err)
			}
		}
		if err := db.createLikeIndex(ctx, m, f); err != nil {
			return err
		}
	}

	for _, idx := range m.indexes {
		stmt, err := idx.ddl(db, m)
		if err != nil {
			return err
		}
		if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("orm: create index %s on %s: %w", idx.Name, table, err)
		}
	}

	for _, set := range m.uniqueTogether {
		cols := make([]string, len(set))
		quoted := make([]string, len(set))
		for i, name := range set {
			f, ok := m.byName[name]
			if !ok {
				return fmt.Errorf("orm: create unique_together on %s: unknown field %q", table, name)
			}
			cols[i] = f.Column
			quoted[i] = d.Quote(f.Column)
		}
		cname := CreateIndexName(table, cols, "_uniq", maxLen)
		var stmt string
		if d.Name() == "sqlite" {
			stmt = "CREATE UNIQUE INDEX " + d.Quote(cname) + " ON " + d.Quote(table) + " (" + strings.Join(quoted, ", ") + ")"
		} else {
			stmt = "ALTER TABLE " + d.Quote(table) + " ADD CONSTRAINT " + d.Quote(cname) + " UNIQUE (" + strings.Join(quoted, ", ") + ")"
		}
		if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("orm: create unique_together %s on %s: %w", cname, table, err)
		}
	}

	return nil
}

// createLikeIndex creates the index with the PatternOps operator class of the
// column of f on table when f has db_index, is a relation, is unique or is
// the primary key, as Django's PostgreSQL schema editor does. A column with a
// nondeterministic collation gets none.
func (db *DB) createLikeIndex(ctx context.Context, m *Model, f *Field) error {
	opclass := PatternOps(db.dialect, f)
	if opclass == "" || !f.DBIndex && f.Rel == nil && !f.Unique && !f.PrimaryKey {
		return nil
	}
	if f.DBCollation != "" {
		ok, err := DeterministicCollation(ctx, db.conn(ctx), f.DBCollation)
		if err != nil || !ok {
			return err
		}
	}
	d := db.dialect
	table := m.Table()
	name := LikeIndexName(d, table, f.Column)
	stmt := "CREATE INDEX " + d.Quote(name) + " ON " + d.Quote(table) + " (" + d.Quote(f.Column) + " " + opclass + ")"
	stmt = withTablespace(d, stmt, m.IndexTablespace(f))
	if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("orm: create index %s on %s: %w", name, table, err)
	}
	return nil
}

// TableCommentSQL returns the statement of dialect d that sets the comment of
// table to comment, Django's sql_alter_table_comment: COMMENT ON TABLE, which
// removes the comment when comment is empty. On a dialect without
// Features.Comments it returns "".
func TableCommentSQL(d Dialect, table, comment string) (string, error) {
	if !dialectFeatures(d).Comments {
		return "", nil
	}
	literal, err := quoteString(comment)
	if err != nil {
		return "", fmt.Errorf("orm: comment of table %s: %w", table, err)
	}
	return "COMMENT ON TABLE " + d.Quote(table) + " IS " + literal, nil
}

// ColumnCommentSQL returns the statement of dialect d that sets the comment
// of column of table to comment, Django's sql_alter_column_comment: COMMENT
// ON COLUMN, which removes the comment when comment is empty. On a dialect
// without Features.Comments it returns "".
func ColumnCommentSQL(d Dialect, table, column, comment string) (string, error) {
	if !dialectFeatures(d).Comments {
		return "", nil
	}
	literal, err := quoteString(comment)
	if err != nil {
		return "", fmt.Errorf("orm: comment of column %s.%s: %w", table, column, err)
	}
	return "COMMENT ON COLUMN " + d.Quote(table) + "." + d.Quote(column) + " IS " + literal, nil
}

// commentsSQL returns the statements that set the comment of the table of m
// and the comments of its local columns, which Django's create_model runs
// after CREATE TABLE. On a dialect without Features.Comments it returns none.
func commentsSQL(d Dialect, m *Model) ([]string, error) {
	var stmts []string
	if m.tableComment != "" {
		stmt, err := TableCommentSQL(d, m.Table(), m.tableComment)
		if err != nil || stmt == "" {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
	for _, f := range m.LocalFields() {
		if f.DBComment == "" {
			continue
		}
		stmt, err := ColumnCommentSQL(d, m.Table(), f.Column, f.DBComment)
		if err != nil || stmt == "" {
			return nil, err
		}
		stmts = append(stmts, stmt)
	}
	return stmts, nil
}
