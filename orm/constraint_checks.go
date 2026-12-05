package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// connKey is the context key under which ConstraintChecksDisabled keeps the
// connection of a database that it holds. Each pool has its own key, as for
// transactions.
type connKey struct{ pool *sql.DB }

// heldConn returns the connection of db that ctx holds, or nil.
func (db *DB) heldConn(ctx context.Context) *sql.Conn {
	c, _ := ctx.Value(connKey{db.sqlDB()}).(*sql.Conn)
	return c
}

// Tx returns the transaction of the Atomic block of db that ctx is in, or
// nil outside one. Statements on it run in the block, but without the
// execute wrappers and query hooks of db; it is for code that works on the
// connection itself, such as a schema editor.
func (db *DB) Tx(ctx context.Context) *sql.Tx {
	if st := db.txState(ctx); st != nil {
		return st.tx
	}
	return nil
}

// Conn returns a connection of db for work that needs a single connection
// outside a transaction, and the function that gives it back: the
// connection that ConstraintChecksDisabled holds for ctx, which release
// leaves to it, or else a connection of the pool.
func (db *DB) Conn(ctx context.Context) (c *sql.Conn, release func(), err error) {
	if held := db.heldConn(ctx); held != nil {
		return held, func() {}, nil
	}
	c, err = db.sqlDB().Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	return c, func() { _ = c.Close() }, nil
}

// ConstraintChecksDisabled runs fn with the foreign key checks of the
// database off, Django's connection.constraint_checks_disabled(), and turns
// them on again after fn if it turned them off. The checks belong to a
// connection, so the context that fn gets holds one connection of the pool:
// the statements and Atomic blocks of fn run on it.
//
// Only SQLite turns its checks off, and not inside a transaction: in an
// Atomic block they stay as they are, as in Django. On other databases fn
// just runs. Checks that were off before stay off after fn, where Django
// turns them on.
func (db *DB) ConstraintChecksDisabled(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if db.dialect.Name() != "sqlite" {
		return fn(ctx)
	}
	if db.txState(ctx) == nil && db.heldConn(ctx) == nil {
		c, connErr := db.sqlDB().Conn(ctx)
		if connErr != nil {
			return fmt.Errorf("orm: disable constraint checking: %w", connErr)
		}
		defer func() { _ = c.Close() }()
		ctx = context.WithValue(ctx, connKey{db.sqlDB()}, c)
	}
	disabled, err := db.disableConstraintChecking(ctx)
	if err != nil {
		return fmt.Errorf("orm: disable constraint checking: %w", err)
	}
	if disabled {
		defer func() {
			bg := context.WithoutCancel(ctx)
			if _, enableErr := db.conn(bg).ExecContext(bg, "PRAGMA foreign_keys = ON"); enableErr != nil {
				err = errors.Join(err, fmt.Errorf("orm: enable constraint checking: %w", enableErr))
			}
		}()
	}
	return fn(ctx)
}

// disableConstraintChecking turns off the foreign key checks of the SQLite
// connection of ctx, Django's disable_constraint_checking, and reports
// whether it did: false when they were off already or a transaction keeps
// them on.
func (db *DB) disableConstraintChecking(ctx context.Context) (bool, error) {
	q := db.conn(ctx)
	var on int
	if err := scanOne(ctx, q, "PRAGMA foreign_keys", nil, &on); err != nil {
		return false, err
	}
	if on == 0 {
		return false, nil
	}
	if _, err := q.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return false, err
	}
	if err := scanOne(ctx, q, "PRAGMA foreign_keys", nil, &on); err != nil {
		return false, err
	}
	return on == 0, nil
}
