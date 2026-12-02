package orm

import (
	"context"
	"fmt"
)

// TableNames returns the sorted names of the tables of the database, without
// views (Django's connection.introspection.table_names). On PostgreSQL these
// are the tables on the search path, without the partitions of a
// partitioned table.
func (db *DB) TableNames(ctx context.Context) ([]string, error) {
	query := `SELECT name FROM sqlite_master WHERE type = 'table' AND name != 'sqlite_sequence' ORDER BY name`
	if db.dialect.Name() == "postgres" {
		query = `SELECT c.relname FROM pg_catalog.pg_class c
LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('f', 'p', 'r') AND NOT c.relispartition
AND n.nspname NOT IN ('pg_catalog', 'pg_toast') AND pg_catalog.pg_table_is_visible(c.oid)
ORDER BY c.relname`
	}
	rows, err := db.conn(ctx).QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("orm: table names: %w", db.classify(err))
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("orm: table names: %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orm: table names: %w", err)
	}
	return names, nil
}

// ColumnNames returns the names of the columns of table in their order, the
// names of Django's connection.introspection.get_table_description. It fails
// for a table that does not exist.
func (db *DB) ColumnNames(ctx context.Context, table string) ([]string, error) {
	query := `SELECT name FROM pragma_table_xinfo(?) ORDER BY cid`
	if db.dialect.Name() == "postgres" {
		query = `SELECT a.attname FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
WHERE c.relname = $1 AND c.relkind IN ('f', 'm', 'p', 'r', 'v') AND pg_catalog.pg_table_is_visible(c.oid)
AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY a.attnum`
	}
	rows, err := db.conn(ctx).QueryContext(ctx, query, table)
	if err != nil {
		return nil, fmt.Errorf("orm: columns of %s: %w", table, db.classify(err))
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("orm: columns of %s: %w", table, err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orm: columns of %s: %w", table, err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("orm: table %s does not exist", table)
	}
	return names, nil
}
