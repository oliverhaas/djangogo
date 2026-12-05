package orm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// QueryHook observes one SQL statement just before the DB sends it to the
// driver. query is the final SQL text and args its bound parameters. Hooks see
// every statement the ORM issues (SELECT, INSERT, UPDATE, DELETE, DDL, and
// SAVEPOINT control statements), but not the BEGIN/COMMIT/ROLLBACK that
// database/sql issues for the outermost Atomic block.
type QueryHook func(ctx context.Context, query string, args []any)

// queryHooks is the concurrency-safe set of hooks and execute wrappers
// registered on a DB.
type queryHooks struct {
	mu    sync.RWMutex
	next  int
	hooks map[int]QueryHook
	// wrappers holds the execute wrappers in the order they were added. It is
	// replaced, not changed in place, when one is removed.
	wrappers []executeWrapper
	// logged switches the debug log of the statements on (see
	// SetQueriesLogged).
	logged atomic.Bool
	// logger receives the debug log, or nil for slog.Default().
	logger atomic.Pointer[slog.Logger]
}

// AddQueryHook registers h to observe every statement db executes and returns a
// function that removes it again. It is safe for concurrent use; the test
// toolkit uses it to count queries (the equivalent of Django's
// assertNumQueries and CaptureQueriesContext).
func (db *DB) AddQueryHook(h QueryHook) (remove func()) {
	db.hooks.mu.Lock()
	defer db.hooks.mu.Unlock()
	if db.hooks.hooks == nil {
		db.hooks.hooks = make(map[int]QueryHook)
	}
	id := db.hooks.next
	db.hooks.next++
	db.hooks.hooks[id] = h
	return func() {
		db.hooks.mu.Lock()
		defer db.hooks.mu.Unlock()
		delete(db.hooks.hooks, id)
	}
}

// notify calls every registered hook with the statement about to run.
func (db *DB) notify(ctx context.Context, query string, args []any) {
	db.hooks.mu.RLock()
	if len(db.hooks.hooks) == 0 {
		db.hooks.mu.RUnlock()
		return
	}
	hooks := make([]QueryHook, 0, len(db.hooks.hooks))
	for _, h := range db.hooks.hooks {
		hooks = append(hooks, h)
	}
	db.hooks.mu.RUnlock()
	for _, h := range hooks {
		h(ctx, query, args)
	}
}

// hookedQuerier wraps a querier so that every statement passes the DB's
// execute wrappers and is reported to its query hooks before it runs, and a
// constraint violation comes back as an *IntegrityError. In a transaction
// marked for rollback it runs no statement and returns the error of a broken
// transaction, as Django does.
type hookedQuerier struct {
	db *DB
	q  querier
	// st is the transaction q belongs to, or nil outside a transaction.
	st *txState
}

// ExecContext runs the statement through the wrappers and hooks. A
// statement that a wrapper skips affects no rows.
func (h hookedQuerier) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if h.st != nil {
		if err := h.st.brokenErr(); err != nil {
			return nil, err
		}
	}
	if h.db.QueriesLogged() {
		defer h.db.debugSQL(ctx, time.Now(), query, args, nil, false)
	}
	var result sql.Result = driver.RowsAffected(0)
	err := h.db.execute(ctx, Execution{SQL: query, Args: args, DB: h.db}, func(ctx context.Context, x Execution) error {
		h.db.notify(ctx, x.SQL, x.Args)
		r, err := h.q.ExecContext(ctx, x.SQL, x.Args...)
		if err != nil {
			return h.db.classify(err)
		}
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// QueryContext runs the query through the wrappers and hooks. A query that
// a wrapper skips returns ErrExecutionSkipped.
func (h hookedQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if h.st != nil {
		if err := h.st.brokenErr(); err != nil {
			return nil, err
		}
	}
	if h.db.QueriesLogged() {
		defer h.db.debugSQL(ctx, time.Now(), query, args, nil, false)
	}
	var rows *sql.Rows
	err := h.db.execute(ctx, Execution{SQL: query, Args: args, DB: h.db}, func(ctx context.Context, x Execution) error {
		h.db.notify(ctx, x.SQL, x.Args)
		r, err := h.q.QueryContext(ctx, x.SQL, x.Args...)
		if err != nil {
			return h.db.classify(err)
		}
		rows = r
		return nil
	})
	switch {
	case err != nil:
		if rows != nil {
			_ = rows.Close()
		}
		return nil, err
	case rows == nil:
		return nil, ErrExecutionSkipped
	}
	return rows, nil
}

// execMany runs query once for each set of argsList, with a single pass
// through the wrappers, and returns the sum of the rows affected.
func (h hookedQuerier) execMany(ctx context.Context, query string, argsList [][]any) (int64, error) {
	if h.st != nil {
		if err := h.st.brokenErr(); err != nil {
			return 0, err
		}
	}
	if h.db.QueriesLogged() {
		defer h.db.debugSQL(ctx, time.Now(), query, nil, argsList, true)
	}
	var total int64
	err := h.db.execute(ctx, Execution{SQL: query, ArgsList: argsList, Many: true, DB: h.db}, func(ctx context.Context, x Execution) error {
		for _, args := range x.ArgsList {
			h.db.notify(ctx, x.SQL, args)
			r, err := h.q.ExecContext(ctx, x.SQL, args...)
			if err != nil {
				return h.db.classify(err)
			}
			if n, err := r.RowsAffected(); err == nil {
				total += n
			}
		}
		return nil
	})
	return total, err
}
