package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"sync/atomic"
	"time"
)

// defaultChunkSize is the number of rows that Iterator fetches at a time
// when the caller names none, Django's GET_ITERATOR_CHUNK_SIZE.
const defaultChunkSize = 2000

// cursorCount numbers the server-side cursors of Iterator.
var cursorCount atomic.Uint64

// Iterator returns the rows of the queryset one at a time, Django's
// QuerySet.iterator(chunk_size). On a database with server-side cursors,
// PostgreSQL, the rows come from a cursor chunkSize rows at a time, so a
// large result is never held in memory as a whole, and no statement is
// open while the loop body runs: the body can run queries of its own, in
// the same transaction too. SQLite has no server-side cursors, and there
// every row is read before the first one is returned, as Django does on a
// database without chunked reads.
//
// chunkSize zero means 2000, Django's default. With PrefetchRelated the
// related objects are loaded for each chunk, and chunkSize must be given.
// Iterator always runs the query: it does not use the rows of a prefetched
// relation. An error ends the sequence; it comes with the zero T.
func (qs *QuerySet[T]) Iterator(ctx context.Context, chunkSize int) iter.Seq2[T, error] {
	rows := qs.q.rowIterator(ctx, chunkSize)
	return func(yield func(T, error) bool) {
		rows(func(row reflect.Value, err error) bool {
			if err != nil {
				var zero T
				return yield(zero, err)
			}
			return yield(row.Interface().(T), nil)
		})
	}
}

// rowIterator returns the rows of Iterator one at a time, each a struct of
// the Go type of the model. An error ends the sequence.
//
//go:noinline
func (q *query) rowIterator(ctx context.Context, chunkSize int) iter.Seq2[reflect.Value, error] {
	return func(yield func(reflect.Value, error) bool) {
		size, err := iteratorChunkSize(chunkSize, len(q.prefetchRelated) > 0)
		if err != nil {
			yield(reflect.Value{}, err)
			return
		}
		query, args, plan, err := q.at(ctx).selectSQL()
		if errors.Is(err, errEmptyResultSet) {
			return
		}
		if err == nil {
			err = q.lockErr(ctx)
		}
		if err != nil {
			yield(reflect.Value{}, err)
			return
		}
		scan := func(rows *sql.Rows) (reflect.Value, error) {
			row, _, _, err := plan.scanWithParent(rows)
			if err != nil {
				return reflect.Value{}, err
			}
			q.known.apply(row)
			return row, nil
		}
		var prefetch func([]reflect.Value) error
		if len(q.prefetchRelated) > 0 {
			prefetch = func(chunk []reflect.Value) error {
				return prefetchRelatedObjects(ctx, q.db, q.model, chunk, q.prefetchRelated)
			}
		}
		iterateRows(ctx, q, query, args, size, scan, prefetch, yield)
	}
}

// Iterator returns the rows of the queryset one at a time; see
// QuerySet.Iterator.
func (vs *ValuesQuerySet) Iterator(ctx context.Context, chunkSize int) iter.Seq2[map[string]any, error] {
	return func(yield func(map[string]any, error) bool) {
		keys, rows := vs.q.valuesIterator(ctx, chunkSize)
		for row, err := range rows {
			if err != nil {
				yield(nil, err)
				return
			}
			m := make(map[string]any, len(*keys))
			for i, key := range *keys {
				m[key] = row[i]
			}
			if !yield(m, nil) {
				return
			}
		}
	}
}

// Iterator returns the rows of the queryset one at a time; see
// QuerySet.Iterator.
func (vl *ValuesListQuerySet) Iterator(ctx context.Context, chunkSize int) iter.Seq2[[]any, error] {
	_, rows := vl.q.valuesIterator(ctx, chunkSize)
	return rows
}

// valuesIterator returns the rows of a Values or ValuesList query one at a
// time, with the keys of each row, which are set once the sequence starts.
func (q *query) valuesIterator(ctx context.Context, chunkSize int) (*[]string, iter.Seq2[[]any, error]) {
	keys := new([]string)
	return keys, func(yield func([]any, error) bool) {
		size, err := iteratorChunkSize(chunkSize, false)
		if err != nil {
			yield(nil, err)
			return
		}
		ks, stmt, err := q.at(ctx).valuesStmt()
		*keys = ks
		if errors.Is(err, errEmptyResultSet) {
			return
		}
		if err == nil {
			err = q.lockErr(ctx)
		}
		if err != nil {
			yield(nil, err)
			return
		}
		w := newSQLWriter(q.db.Dialect())
		stmt.render(w)
		if w.err != nil {
			yield(nil, w.err)
			return
		}
		scan := func(rows *sql.Rows) ([]any, error) {
			// The statement selects hidden ordering columns after the keys.
			raw := make([]any, len(stmt.items))
			targets := make([]any, len(raw))
			for i := range raw {
				targets[i] = &raw[i]
			}
			if err := rows.Scan(targets...); err != nil {
				return nil, err
			}
			row := make([]any, len(ks))
			for i := range ks {
				var err error
				if row[i], err = convertNodeValue(q.db.dialect, raw[i], stmt.items[i].node); err != nil {
					return nil, fmt.Errorf("%s: %w", ks[i], err)
				}
			}
			return row, nil
		}
		iterateRows(ctx, q, w.String(), w.args, size, scan, nil, yield)
	}
}

// iteratorChunkSize returns the chunk size of Iterator for chunkSize, zero
// for the default, and the errors of Django's QuerySet.iterator.
func iteratorChunkSize(chunkSize int, prefetch bool) (int, error) {
	switch {
	case chunkSize < 0:
		return 0, errors.New("orm: Chunk size must be strictly positive.") //nolint:revive,staticcheck // Django's message
	case chunkSize > 0:
		return chunkSize, nil
	case prefetch:
		return 0, errors.New("orm: chunk_size must be provided when using QuerySet.iterator() after prefetch_related().") //nolint:revive,staticcheck // Django's message
	default:
		return defaultChunkSize, nil
	}
}

// iterateRows runs query on the database of q and passes each row, read by
// scan, to yield, until yield returns false. Each chunk of size rows goes
// to prefetch first, when it is not nil. On a dialect with server-side
// cursors the rows come from a cursor, one FETCH per chunk, so that no
// statement is open while yield runs; elsewhere every row is read first.
func iterateRows[R any](ctx context.Context, q *query, query string, args []any, size int,
	scan func(*sql.Rows) (R, error), prefetch func([]R) error, yield func(R, error) bool,
) {
	var zero R
	emit := func(chunk []R) bool {
		if prefetch != nil && len(chunk) > 0 {
			if err := prefetch(chunk); err != nil {
				yield(zero, err)
				return false
			}
		}
		for _, r := range chunk {
			if !yield(r, nil) {
				return false
			}
		}
		return true
	}
	if !dialectFeatures(q.db.Dialect()).ServerSideCursors {
		all, err := readRows(ctx, q, q.db.conn(ctx), query, args, scan)
		if err != nil {
			yield(zero, err)
			return
		}
		for start := 0; start < len(all); start += size {
			if !emit(all[start:min(start+size, len(all))]) {
				return
			}
		}
		return
	}
	conn, hold, release, err := q.cursorConn(ctx)
	if err != nil {
		yield(zero, err)
		return
	}
	defer release()
	d := q.db.Dialect()
	name := d.Quote(fmt.Sprintf("_djangogo_curs_%d", cursorCount.Add(1)))
	declare := "DECLARE " + name + " NO SCROLL CURSOR "
	if hold {
		declare += "WITH HOLD "
	}
	// The wrappers and hooks see the query once, as Django's see the one
	// execute of a cursor and none of its fetches.
	declared := false
	start := time.Now()
	err = q.db.execute(ctx, Execution{SQL: query, Args: args, DB: q.db}, func(ctx context.Context, x Execution) error {
		q.db.notify(ctx, x.SQL, x.Args)
		if _, err := conn.ExecContext(ctx, declare+"FOR "+x.SQL, x.Args...); err != nil {
			return q.db.classify(err)
		}
		declared = true
		return nil
	})
	if q.db.QueriesLogged() {
		q.db.debugSQL(ctx, start, query, args, nil, false)
	}
	if declared {
		defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "CLOSE "+name) }()
	}
	if err == nil && !declared {
		err = ErrExecutionSkipped
	}
	if err != nil {
		yield(zero, fmt.Errorf("orm: query %s: %w", q.model.Name(), err))
		return
	}
	fetch := fmt.Sprintf("FETCH FORWARD %d FROM %s", size, name)
	for {
		chunk, err := readRows(ctx, q, conn, fetch, nil, scan)
		if err != nil {
			yield(zero, err)
			return
		}
		if !emit(chunk) || len(chunk) < size {
			return
		}
	}
}

// readRows runs query on conn and returns every row, read by scan.
func readRows[R any](ctx context.Context, q *query, conn querier, query string, args []any,
	scan func(*sql.Rows) (R, error),
) ([]R, error) {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("orm: query %s: %w", q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()
	var out []R
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
	}
	return out, nil
}

// cursorConn returns the connection for a server-side cursor of q, which
// runs its statements without the query hooks: the transaction bound to
// ctx, or else a connection of the pool that stays with the cursor, which
// then must be WITH HOLD to outlive the statement that declares it, as
// Django's cursors in autocommit mode. release gives the connection back.
func (q *query) cursorConn(ctx context.Context) (conn querier, hold bool, release func(), err error) {
	if st := q.db.txState(ctx); st != nil {
		if err := st.brokenErr(); err != nil {
			return nil, false, nil, err
		}
		return st.tx, false, func() {}, nil
	}
	c, release, err := q.db.Conn(ctx)
	if err != nil {
		return nil, false, nil, fmt.Errorf("orm: query %s: %w", q.model.Name(), err)
	}
	return c, true, release, nil
}
