package orm

import (
	"context"
	"fmt"
	"strings"
)

// createTableExtras executes the post-CREATE TABLE statements for m: field
// indexes (db_index and foreign keys), model-level Meta.Indexes, and
// Meta.UniqueTogether constraints.
func (db *DB) createTableExtras(ctx context.Context, m *Model) error {
	d := db.dialect
	maxLen := maxNameLength(d)
	table := m.Table()

	for _, f := range m.LocalFields() {
		if (f.DBIndex || f.Rel != nil) && !f.Unique && !f.PrimaryKey {
			name := CreateIndexName(table, []string{f.Column}, "", maxLen)
			stmt := "CREATE INDEX " + d.Quote(name) + " ON " + d.Quote(table) + " (" + d.Quote(f.Column) + ")"
			if _, err := db.conn(ctx).ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("orm: create index %s on %s: %w", name, table, err)
			}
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
