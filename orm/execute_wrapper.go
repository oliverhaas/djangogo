package orm

import (
	"context"
	"errors"
)

// Execution is one statement on its way to the database, as an execute
// wrapper sees it.
type Execution struct {
	// SQL is the statement text, with the placeholders of the dialect.
	SQL string
	// Args holds the parameters of a single statement. It is nil when Many
	// is set.
	Args []any
	// ArgsList holds the parameter sets of ExecMany, one for each run of
	// the statement. It is nil unless Many is set.
	ArgsList [][]any
	// Many reports a statement of ExecMany, Django's executemany.
	Many bool
	// DB is the handle that runs the statement, the connection of Django's
	// wrapper context.
	DB *DB
}

// ExecuteFunc runs an Execution: the next wrapper, or the database at the
// end of the chain.
type ExecuteFunc func(ctx context.Context, x Execution) error

// ExecuteWrapper wraps the execution of every statement of a DB, Django's
// execute wrapper. It calls next to go on, with x or a changed copy of it,
// or returns without calling next to keep the statement from the database.
// The error of next is the error of the database; a wrapper returns it or
// its own error.
type ExecuteWrapper func(ctx context.Context, x Execution, next ExecuteFunc) error

// ErrExecutionSkipped is the error of a query whose rows were never read
// because an execute wrapper did not call next. A skipped statement without
// rows is no error, and affects no rows.
var ErrExecutionSkipped = errors.New("orm: an execute wrapper skipped the query")

// executeWrapper is a registered wrapper with the id that removes it.
type executeWrapper struct {
	id int
	w  ExecuteWrapper
}

// AddExecuteWrapper installs w around every statement that db runs, Django's
// connection.execute_wrapper, and returns a function that removes it again.
// The wrapper that was added first runs outermost. Wrappers belong to db and
// the handles made from it by Routing; they see the statements of the ORM,
// Exec, QueryRows and ExecMany, and the SAVEPOINT statements of nested
// Atomic blocks, but not the BEGIN, COMMIT and ROLLBACK of database/sql.
// The query hooks run inside the innermost wrapper, so they see the
// statement as it reaches the database. It is safe for concurrent use.
func (db *DB) AddExecuteWrapper(w ExecuteWrapper) (remove func()) {
	db.hooks.mu.Lock()
	defer db.hooks.mu.Unlock()
	id := db.hooks.next
	db.hooks.next++
	db.hooks.wrappers = append(db.hooks.wrappers, executeWrapper{id: id, w: w})
	return func() {
		db.hooks.mu.Lock()
		defer db.hooks.mu.Unlock()
		for i, e := range db.hooks.wrappers {
			if e.id == id {
				// A new slice keeps a chain that runs at the same time intact.
				db.hooks.wrappers = append(db.hooks.wrappers[:i:i], db.hooks.wrappers[i+1:]...)
				return
			}
		}
	}
}

// execute passes x through the execute wrappers of db, the first added
// outermost, to last, which runs the statement.
func (db *DB) execute(ctx context.Context, x Execution, last ExecuteFunc) error {
	db.hooks.mu.RLock()
	wrappers := db.hooks.wrappers
	db.hooks.mu.RUnlock()
	next := last
	for i := len(wrappers) - 1; i >= 0; i-- {
		w, inner := wrappers[i].w, next
		next = func(ctx context.Context, x Execution) error { return w(ctx, x, inner) }
	}
	return next(ctx, x)
}
