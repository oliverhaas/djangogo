package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/oliverhaas/djangogo/orm"
)

// WithSchemaEditor runs fn with a schema editor inside one transaction and
// commits when fn returns nil; any error rolls everything back. Both dialects
// have transactional DDL, so a failed migration leaves no partial schema.
//
// On SQLite, foreign-key enforcement is switched off for the duration, as
// Django does: a table rebuild drops and recreates a table that other tables
// refer to. The foreign keys are checked before the commit.
//
// The transaction holds a database connection. fn must do its work through
// the editor (Execute, DB) and not through the original handle; on a
// single-connection database, such as SQLite in memory, a query on the
// original handle would wait forever.
func WithSchemaEditor(ctx context.Context, db *orm.DB, fn func(e *SchemaEditor) error) error {
	return withSchemaEditor(ctx, db, true, fn)
}

// withSchemaEditor is WithSchemaEditor. With atomic false the editor runs its
// statements outside a transaction, for a non-atomic migration; the foreign
// keys are still checked on SQLite at the end.
func withSchemaEditor(ctx context.Context, db *orm.DB, atomic bool, fn func(e *SchemaEditor) error) (err error) {
	conn, err := db.SQL().Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	enforce := false
	if db.Dialect().Name() == "sqlite" {
		var on int
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on); err != nil {
			return err
		}
		if enforce = on == 1; enforce {
			// The pragma is ignored inside a transaction, so it is set before.
			if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
				return err
			}
			defer func() {
				_, restoreErr := conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON")
				err = errors.Join(err, restoreErr)
			}()
		}
	}

	if !atomic {
		e := &SchemaEditor{dialect: db.Dialect(), run: conn, conn: conn, base: db, alias: db.Alias(), router: db.Router()}
		defer e.close()
		if err := fn(e); err != nil {
			return err
		}
		if enforce {
			return checkForeignKeys(ctx, conn)
		}
		return nil
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	e := &SchemaEditor{dialect: db.Dialect(), run: tx, base: db, alias: db.Alias(), router: db.Router()}
	defer func() {
		e.close()
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := fn(e); err != nil {
		return err
	}
	if enforce {
		if err := checkForeignKeys(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// runOperation runs fn, the database step of op, with e. In a non-atomic
// migration an atomic operation (RunGo with Atomic) runs in a transaction of
// its own, as Django wraps it in atomic().
func (e *SchemaEditor) runOperation(ctx context.Context, op Operation, fn func(e *SchemaEditor) error) error {
	if e.conn == nil {
		return fn(e)
	}
	if o, ok := op.(RunGo); !ok || !o.Atomic {
		return fn(e)
	}
	tx, err := e.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	sub := &SchemaEditor{dialect: e.dialect, run: tx, base: e.base, alias: e.alias, router: e.router}
	err = fn(sub)
	sub.close()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// checkForeignKeys fails when a row violates a foreign key (SQLite only).
func checkForeignKeys(ctx context.Context, run sqlRunner) error {
	rows, err := run.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		var table string
		var rowid sql.NullInt64
		var parent string
		var fkid int
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return err
		}
		return fmt.Errorf("migrations: the row with rowid %d of table %q violates a foreign key to table %q",
			rowid.Int64, table, parent)
	}
	return rows.Err()
}

// CollectSQL runs fn with a schema editor that records its statements for
// the dialect d instead of executing them, and returns what it recorded.
func CollectSQL(d orm.Dialect, fn func(e *SchemaEditor) error) ([]string, error) {
	e := &SchemaEditor{dialect: d, collecting: true, alias: orm.DefaultAlias}
	if err := fn(e); err != nil {
		return nil, err
	}
	return e.collected, nil
}
