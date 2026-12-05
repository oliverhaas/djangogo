package orm

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// queriesLimit is the number of statements a QueryLog keeps, Django's
// BaseDatabaseWrapper.queries_limit.
const queriesLimit = 9000

// SetQueriesLogged turns the debug log of the statements of db on or off,
// Django's connection.force_debug_cursor. The Application turns it on
// when Settings.Debug is set, as DEBUG does in Django. With it on, every
// statement, and the BEGIN, COMMIT and ROLLBACK of a transaction, goes to
// the query logger at the level Debug once it ran, and to the QueryLog of
// its context. Handles made by Routing share the switch.
func (db *DB) SetQueriesLogged(on bool) { db.hooks.logged.Store(on) }

// QueriesLogged reports whether db logs its statements, Django's
// connection.queries_logged.
func (db *DB) QueriesLogged() bool { return db.hooks.logged.Load() }

// SetQueryLogger sets the logger of the statements of db, Django's
// "django.db.backends" logger. With nil, the default, they go to
// slog.Default(). Handles made by Routing share the logger.
func (db *DB) SetQueryLogger(l *slog.Logger) { db.hooks.logger.Store(l) }

// QueryLogger returns the logger of the statements of db: the logger of
// SetQueryLogger, or slog.Default().
func (db *DB) QueryLogger() *slog.Logger {
	if l := db.hooks.logger.Load(); l != nil {
		return l
	}
	return slog.Default()
}

// LoggedQuery is one statement in a QueryLog, an entry of Django's
// connection.queries.
type LoggedQuery struct {
	// SQL is the statement text. For ExecMany it is "N times: " and the
	// text, with N the number of parameter sets.
	SQL string
	// Time is the duration of the statement in seconds, with three
	// decimals.
	Time string
	// Alias is the alias of the database that ran the statement.
	Alias string
}

// QueryLog collects the statements that run with a context, Django's
// connection.queries_log. The DBs add to it while they log their
// statements (see SetQueriesLogged). It keeps the last 9000 statements,
// Django's queries_limit. It is safe for concurrent use.
type QueryLog struct {
	mu      sync.Mutex
	queries []LoggedQuery
}

// queryLogKey is the context key of a QueryLog.
type queryLogKey struct{}

// WithQueryLog returns a copy of ctx with an empty QueryLog. The
// Application starts one for each request when Settings.Debug is set, as
// Django resets connection.queries on request_started.
func WithQueryLog(ctx context.Context) context.Context {
	return context.WithValue(ctx, queryLogKey{}, &QueryLog{})
}

// QueryLogFrom returns the QueryLog of ctx, or nil when it has none.
func QueryLogFrom(ctx context.Context) *QueryLog {
	l, _ := ctx.Value(queryLogKey{}).(*QueryLog)
	return l
}

// Queries returns the statements of the log, the oldest first.
func (l *QueryLog) Queries() []LoggedQuery {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LoggedQuery(nil), l.queries...)
}

// add appends q and drops the oldest statement past the limit.
func (l *QueryLog) add(q LoggedQuery) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.queries) == queriesLimit {
		l.queries = append(l.queries[:0], l.queries[1:]...)
	}
	l.queries = append(l.queries, q)
}

// debugSQL records a statement that started at start, as Django's
// CursorDebugWrapper.debug_sql does. args are the parameters of the
// statement; argsList those of ExecMany, when many is set.
func (db *DB) debugSQL(ctx context.Context, start time.Time, query string, args []any, argsList [][]any, many bool) {
	logged := query
	// A statement without parameters logs none, Django's params=None.
	var params any
	if args != nil {
		params = args
	}
	if many {
		logged = fmt.Sprintf("%d times: %s", len(argsList), query)
		params = argsList
	}
	db.record(ctx, start, logged, query, params)
}

// logTransaction records the BEGIN, COMMIT or ROLLBACK of a transaction
// that started at start, when db logs its statements, as Django's
// debug_transaction does.
func (db *DB) logTransaction(ctx context.Context, start time.Time, query string) {
	if db.QueriesLogged() {
		db.record(ctx, start, query, query, nil)
	}
}

// record adds a statement that started at start to the QueryLog of ctx, as
// logged, and writes Django's record of the django.db.backends logger:
// "(duration) query; args=params; alias=alias", with the attributes
// duration, sql, params and alias.
func (db *DB) record(ctx context.Context, start time.Time, logged, query string, params any) {
	duration := time.Since(start).Seconds()
	if l := QueryLogFrom(ctx); l != nil {
		l.add(LoggedQuery{SQL: logged, Time: fmt.Sprintf("%.3f", duration), Alias: db.alias})
	}
	logger := db.QueryLogger()
	if !logger.Enabled(ctx, slog.LevelDebug) {
		return
	}
	logger.LogAttrs(ctx, slog.LevelDebug,
		fmt.Sprintf("(%.3f) %s; args=%s; alias=%s", duration, query, formatParams(params), db.alias),
		slog.Float64("duration", duration), slog.String("sql", query),
		slog.Any("params", params), slog.String("alias", db.alias))
}

// formatParams writes the parameters of a statement for a log message:
// "None" for a statement without parameters, as Django prints
// params=None, and the parameters with %v otherwise.
func formatParams(params any) string {
	if params == nil {
		return "None"
	}
	return fmt.Sprint(params)
}
