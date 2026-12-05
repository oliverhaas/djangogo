package orm

import (
	"database/sql"
	"fmt"
	"sync/atomic"
	"time"
)

// DefaultAlias is the alias of the default database, Django's
// DEFAULT_DB_ALIAS.
const DefaultAlias = "default"

// DB is a handle bundling a *sql.DB, its Dialect, and the model Registry.
type DB struct {
	// alias names the database among the databases of the project, Django's
	// connection alias.
	alias string
	// pool holds the *sql.DB. A handle made by Routing shares it with the
	// handle it was made from, so that Reconnect moves both.
	pool     *sharedPool
	dialect  Dialect
	registry *Registry
	// Now overrides the clock used for auto_now / auto_now_add timestamps. When
	// nil, now() returns time.Now().UTC(). It is a per-handle field (not a global)
	// so parallel tests can each set a deterministic clock without racing.
	Now func() time.Time
	// hooks holds the registered query observers (see AddQueryHook). A
	// handle made by Routing shares them with the handle it was made from.
	hooks *queryHooks
	// router holds the database routers of the project.
	router *ConnectionRouter
	// routes holds the handles that the querysets of a handle made by
	// Routing run on, by alias. It is nil on a handle made by NewDB.
	routes map[string]*DB
	// isolation is the isolation level of the transactions of the handle.
	isolation sql.IsolationLevel
}

// sharedPool is the *sql.DB of a handle and of the copies of the handle.
type sharedPool struct{ db atomic.Pointer[sql.DB] }

// newSharedPool returns a sharedPool that holds sqlDB.
func newSharedPool(sqlDB *sql.DB) *sharedPool {
	p := &sharedPool{}
	p.db.Store(sqlDB)
	return p
}

// DBOption configures a DB made by NewDB.
type DBOption func(*DB)

// WithAlias names the database with its alias, the key of the database in
// Django's DATABASES. Without it the alias is DefaultAlias.
func WithAlias(alias string) DBOption {
	return func(db *DB) { db.alias = alias }
}

// WithRouter gives the DB the database routers of the project, Django's
// DATABASE_ROUTERS. Migrations ask them whether an operation runs on the
// database.
func WithRouter(r *ConnectionRouter) DBOption {
	return func(db *DB) { db.router = r }
}

// WithIsolationLevel begins the transactions of the DB at level, Django's
// OPTIONS["isolation_level"] of a PostgreSQL database. Statements outside a
// transaction keep the level of the server, as in Django.
func WithIsolationLevel(level sql.IsolationLevel) DBOption {
	return func(db *DB) { db.isolation = level }
}

// TxOptions returns the options of the transactions of db, for code that
// begins one on its *sql.DB: nil without an isolation level.
func (db *DB) TxOptions() *sql.TxOptions {
	if db.isolation == sql.LevelDefault {
		return nil
	}
	return &sql.TxOptions{Isolation: db.isolation}
}

// NewDB returns a DB that pairs the given *sql.DB with a Dialect and Registry.
func NewDB(sqlDB *sql.DB, d Dialect, r *Registry, opts ...DBOption) *DB {
	db := &DB{alias: DefaultAlias, pool: newSharedPool(sqlDB), dialect: d, registry: r, hooks: &queryHooks{}}
	for _, opt := range opts {
		opt(db)
	}
	return db
}

// Routing returns a handle whose querysets ask the routers of db for their
// database, as Django's model managers do without using(). Query, QueryModel
// and Raw start a queryset on the database the routers choose for a read;
// the methods that write, and SelectForUpdate, move it to the database they
// choose for a write. The routers choose by alias among db and dbs. A router
// that names another alias makes the queryset fail with a
// ConnectionDoesNotExistError.
//
// Everything else runs on db: Atomic, the related managers and the
// functions that take the handle. The handle shares the query hooks of db,
// and a queryset runs with the Now of the handle it is routed to.
func (db *DB) Routing(dbs ...*DB) *DB {
	r := *db
	r.routes = make(map[string]*DB, len(dbs)+1)
	for _, d := range append([]*DB{db}, dbs...) {
		r.routes[d.alias] = d.Using(d.alias)
	}
	return &r
}

// Using returns the handle that runs the querysets of the database alias
// without asking the routers, Django's using(). For a handle made by
// Routing it is one of the handles the routers choose from; any other
// handle returns itself for its own alias. Using returns nil for an alias
// the handle does not know.
func (db *DB) Using(alias string) *DB {
	switch {
	case db == nil:
		return nil
	case db.routes != nil:
		return db.routes[alias]
	case alias == db.alias:
		return db
	}
	return nil
}

// ConnectionDoesNotExistError is the error of a queryset whose routers name
// a database that the handle does not know, Django's ConnectionDoesNotExist.
type ConnectionDoesNotExistError struct {
	// Alias is the alias the routers named.
	Alias string
}

// Error returns Django's message for the alias.
func (e *ConnectionDoesNotExistError) Error() string {
	return fmt.Sprintf("The connection '%s' doesn't exist.", e.Alias)
}

// route returns the handle that a queryset of m on db runs on: the database
// that the routers choose with hints for a write when write is set, and for
// a read otherwise. A handle not made by Routing returns itself. For an
// alias the handle does not know, route returns db and a
// ConnectionDoesNotExistError.
func (db *DB) route(m *Model, write bool, hints Hints) (*DB, error) {
	if db.routes == nil || m == nil {
		return db, nil
	}
	var alias string
	if write {
		alias = db.router.DBForWrite(m, hints)
	} else {
		alias = db.router.DBForRead(m, hints)
	}
	if to := db.routes[alias]; to != nil {
		return to, nil
	}
	return db, &ConnectionDoesNotExistError{Alias: alias}
}

// forOwner returns the handle that a related manager of owner, an instance
// of m, runs on. On a handle made by Routing it is the database that the
// routers choose for a write of m with the hint "instance", or without an
// answer the database that the instance records (see State). Any other
// handle returns itself.
func (db *DB) forOwner(m *Model, owner any) (*DB, error) {
	return db.route(m, true, Hints{"instance": owner})
}

// Alias returns the alias of the database, Django's connection.alias.
func (db *DB) Alias() string { return db.alias }

// Router returns the database routers of the DB, or nil when it has none.
// The methods of a nil *ConnectionRouter answer as Django does without
// routers.
func (db *DB) Router() *ConnectionRouter { return db.router }

// Dialect returns the DB's SQL dialect.
func (db *DB) Dialect() Dialect { return db.dialect }

// Features returns the features of the DB's dialect (Django's
// connection.features).
func (db *DB) Features() Features { return dialectFeatures(db.dialect) }

// Registry returns the DB's model registry.
func (db *DB) Registry() *Registry { return db.registry }

// SQL returns the underlying *sql.DB handle.
func (db *DB) SQL() *sql.DB { return db.sqlDB() }

// sqlDB returns the *sql.DB the handle runs on, nil for a handle without
// one.
func (db *DB) sqlDB() *sql.DB {
	if db.pool == nil {
		return nil
	}
	return db.pool.db.Load()
}

// Reconnect makes db run on sqlDB from now on and returns the *sql.DB it ran
// on before, which the caller closes. A handle made by Routing shares the
// *sql.DB of the handle it was made from, so Reconnect on either moves both,
// and every holder of them moves along, such as an app that keeps the handle
// it got in the wire pass. The handles of the other aliases stay where they
// are. Django's create_test_db moves the connection of the process to the
// test database the same way: it changes the NAME of the connection and
// closes it. sqlDB has to be a database of the dialect of db.
//
// Reconnect is for a moment without queries, such as a command before it
// serves: an Atomic block that runs meanwhile stays on the old *sql.DB.
func (db *DB) Reconnect(sqlDB *sql.DB) (old *sql.DB) {
	if db.pool == nil {
		db.pool = newSharedPool(nil)
	}
	return db.pool.db.Swap(sqlDB)
}

// now returns the DB's clock time, defaulting to the current UTC time. Django
// stores aware UTC timestamps under USE_TZ=True; defaulting to UTC also keeps
// SQLite (which has no time zone) deterministic.
func (db *DB) now() time.Time {
	if db.Now != nil {
		return db.Now()
	}
	return time.Now().UTC()
}
