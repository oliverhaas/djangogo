package djangotest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
)

// pgPoolMaxIdle is the number of schemas of finished tests that a schema
// pool keeps. A schema released past it drops the schema that waited
// longest.
const pgPoolMaxIdle = 24

// pgPoolLockClass is the first key of the advisory locks that mark the
// schemas of a running test process, "djtp" in ASCII.
const pgPoolLockClass = 0x646a7470

// pgPoolPrefix starts the name of every schema of a schema pool, followed by
// the hex tag of the process and a sequence number.
const pgPoolPrefix = "dtp_"

// pgSchemaPool hands out the private schemas of NewPostgresDB on one
// PostgreSQL database. A schema whose tables a finished test left unchanged
// waits, emptied, for the next test whose models create the same tables, so
// that test skips creating them. Creating and dropping a hundred tables
// takes PostgreSQL about a second; emptying the few a test wrote to takes
// milliseconds.
//
// A process holds an advisory lock on its tag for its lifetime. The pool of
// the next process drops the schemas of every tag that nobody holds, the
// schemas left behind by processes that ended.
type pgSchemaPool struct {
	admin *sql.DB
	// holder holds the advisory lock on tag.
	holder *sql.Conn
	tag    int32

	mu   sync.Mutex
	seq  int
	idle []*pgSchema
}

// pgSchema is a schema of a schema pool.
type pgSchema struct {
	name string
	// key identifies the DDL that created the tables of the schema; the
	// schema is not pooled when it is "".
	key string
	// fingerprint is the catalog fingerprint of the schema after its tables
	// were created, "" until then.
	fingerprint string
}

var (
	pgPoolsMu sync.Mutex
	pgPools   = map[string]*pgSchemaPool{}
)

// pgPoolFor returns the schema pool of the database of dsn, starting it on
// first use.
func pgPoolFor(dsn string) (*pgSchemaPool, error) {
	pgPoolsMu.Lock()
	defer pgPoolsMu.Unlock()
	if p, ok := pgPools[dsn]; ok {
		return p, nil
	}
	p, err := startPGPool(dsn)
	if err != nil {
		return nil, err
	}
	pgPools[dsn] = p
	return p, nil
}

// startPGPool opens the admin connections of a schema pool, takes the
// advisory lock on a fresh tag and drops the schemas of ended processes.
func startPGPool(dsn string) (*pgSchemaPool, error) {
	ctx := context.Background()
	admin, err := postgres.Open(dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	holder, err := admin.Conn(ctx)
	if err != nil {
		_ = admin.Close()
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	p := &pgSchemaPool{admin: admin, holder: holder}
	for p.tag == 0 {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		tag := int32(binary.BigEndian.Uint32(b[:]) & 0x7fffffff)
		var locked bool
		if err := holder.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1, $2)", pgPoolLockClass, tag).Scan(&locked); err != nil {
			_ = holder.Close()
			_ = admin.Close()
			return nil, fmt.Errorf("lock schema pool: %w", err)
		}
		if locked {
			p.tag = tag
		}
	}
	p.sweep(ctx)
	return p, nil
}

// sweep drops the schemas of the tags that no process holds, and the
// schemas of the own tag, which a process that ended left behind before
// this one took the tag.
func (p *pgSchemaPool) sweep(ctx context.Context) {
	rows, err := p.admin.QueryContext(ctx, `SELECT nspname FROM pg_namespace WHERE nspname LIKE 'dtp\_%'`)
	if err != nil {
		return
	}
	byTag := map[int32][]string{}
	for rows.Next() {
		var name string
		if rows.Scan(&name) != nil {
			continue
		}
		hexTag, _, ok := strings.Cut(strings.TrimPrefix(name, pgPoolPrefix), "_")
		tag, err := strconv.ParseUint(hexTag, 16, 31)
		if ok && err == nil {
			byTag[int32(tag)] = append(byTag[int32(tag)], name)
		}
	}
	_ = rows.Close()
	for tag, names := range byTag {
		if tag != p.tag {
			var locked bool
			if err := p.holder.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1, $2)", pgPoolLockClass, tag).Scan(&locked); err != nil || !locked {
				continue
			}
		}
		for _, name := range names {
			p.drop(name)
		}
		if tag != p.tag {
			_, _ = p.holder.ExecContext(ctx, "SELECT pg_advisory_unlock($1, $2)", pgPoolLockClass, tag)
		}
	}
}

// acquire returns a schema for a test with the tables of reg: an emptied
// schema of an earlier test with the same tables, whose fingerprint is set,
// or a new empty one. The schema returns to the pool when the test ends.
func (p *pgSchemaPool) acquire(t testing.TB, reg *orm.Registry, opts []orm.DBOption) *pgSchema {
	t.Helper()
	key := ddlKey(reg, opts)
	s := p.take(key)
	if s == nil {
		p.mu.Lock()
		p.seq++
		name := fmt.Sprintf("%s%08x_%d", pgPoolPrefix, p.tag, p.seq)
		p.mu.Unlock()
		if _, err := p.admin.ExecContext(context.Background(), `CREATE SCHEMA "`+name+`"`); err != nil {
			t.Fatalf("djangotest: create schema %s: %v", name, err)
		}
		s = &pgSchema{name: name, key: key}
	}
	t.Cleanup(func() { p.release(s, !t.Failed()) })
	return s
}

// take removes the schema with key that waited the shortest from the idle
// schemas and returns it, or nil.
func (p *pgSchemaPool) take(key string) *pgSchema {
	if key == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.idle) - 1; i >= 0; i-- {
		if s := p.idle[i]; s.key == key {
			p.idle = append(p.idle[:i], p.idle[i+1:]...)
			return s
		}
	}
	return nil
}

// created records the catalog fingerprint of s once its tables exist. A
// schema without one is not pooled.
func (p *pgSchemaPool) created(s *pgSchema) {
	if s.key == "" {
		return
	}
	fp, err := p.fingerprint(context.Background(), s.name)
	if err == nil {
		s.fingerprint = fp
	}
}

// release empties s and keeps it for a later test when reuse is set and the
// test left the definitions of its tables unchanged; otherwise it drops s.
func (p *pgSchemaPool) release(s *pgSchema, reuse bool) {
	ctx := context.Background()
	if !reuse || s.key == "" || s.fingerprint == "" {
		p.drop(s.name)
		return
	}
	if fp, err := p.fingerprint(ctx, s.name); err != nil || fp != s.fingerprint {
		p.drop(s.name)
		return
	}
	if err := p.empty(ctx, s.name); err != nil {
		p.drop(s.name)
		return
	}
	p.mu.Lock()
	p.idle = append(p.idle, s)
	var evicted *pgSchema
	if len(p.idle) > pgPoolMaxIdle {
		evicted = p.idle[0]
		p.idle = p.idle[1:]
	}
	p.mu.Unlock()
	if evicted != nil {
		p.drop(evicted.name)
	}
}

// drop drops the schema name with everything in it.
func (p *pgSchemaPool) drop(name string) {
	_, _ = p.admin.ExecContext(context.Background(), `DROP SCHEMA IF EXISTS "`+name+`" CASCADE`)
}

// empty deletes the rows of the tables of schema and restarts its
// sequences. It truncates only the tables whose files hold data: a table
// that no row was ever written to has none.
func (p *pgSchemaPool) empty(ctx context.Context, schema string) error {
	rows, err := p.admin.QueryContext(ctx, `SELECT c.oid::regclass::text FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind = 'r' AND pg_relation_size(c.oid) > 0`, schema)
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			_ = rows.Close()
			return err
		}
		tables = append(tables, table)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(tables) > 0 {
		if _, err := p.admin.ExecContext(ctx, "TRUNCATE "+strings.Join(tables, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
			return err
		}
	}
	_, err = p.admin.ExecContext(ctx, `SELECT setval(format('%I.%I', schemaname, sequencename)::regclass, start_value, false)
		FROM pg_sequences WHERE schemaname = $1 AND last_value IS NOT NULL`, schema)
	return err
}

// pgFingerprintSQL hashes the definitions of everything in the schema $1:
// relations, columns, defaults, comments, constraints, indexes, triggers,
// types, functions and collations.
const pgFingerprintSQL = `WITH n AS (SELECT oid FROM pg_namespace WHERE nspname = $1)
SELECT md5(coalesce(string_agg(x, E'\n' ORDER BY x), '')) FROM (
	SELECT concat_ws(' ', 'rel', c.relname, c.relkind, c.relpersistence, c.relrowsecurity, c.reloptions::text,
		obj_description(c.oid, 'pg_class')) AS x
	FROM pg_class c WHERE c.relnamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'col', c.relname, a.attnum, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
		a.attidentity, a.attgenerated, a.attcollation, pg_get_expr(d.adbin, d.adrelid), col_description(c.oid, a.attnum))
	FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid
	LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
	WHERE c.relnamespace = (SELECT oid FROM n) AND a.attnum > 0
	UNION ALL
	SELECT concat_ws(' ', 'con', conrelid::regclass::text, conname, pg_get_constraintdef(oid), condeferrable, condeferred)
	FROM pg_constraint WHERE connamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'idx', pg_get_indexdef(i.indexrelid))
	FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid WHERE c.relnamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'trg', pg_get_triggerdef(t.oid), t.tgenabled)
	FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid WHERE c.relnamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'typ', typname, typtype) FROM pg_type WHERE typnamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'fn', proname, pg_get_function_identity_arguments(oid), md5(prosrc))
	FROM pg_proc WHERE pronamespace = (SELECT oid FROM n)
	UNION ALL
	SELECT concat_ws(' ', 'coll', collname) FROM pg_collation WHERE collnamespace = (SELECT oid FROM n)
) s`

// fingerprint returns the catalog fingerprint of schema.
func (p *pgSchemaPool) fingerprint(ctx context.Context, schema string) (string, error) {
	var fp string
	err := p.admin.QueryRowContext(ctx, pgFingerprintSQL, schema).Scan(&fp)
	return fp, err
}

// ddlKey returns the hash of the statements that create the tables of reg
// on PostgreSQL, which it records without a database, or "" when it cannot
// record them.
func ddlKey(reg *orm.Registry, opts []orm.DBOption) string {
	rec := &ddlRecorder{}
	sdb := sql.OpenDB(rec)
	defer func() { _ = sdb.Close() }()
	db := orm.NewDB(sdb, postgres.New(), reg, opts...)
	err := db.Atomic(context.Background(), func(ctx context.Context) error {
		return db.CreateTables(ctx, db.Registry().Models()...)
	})
	if err != nil {
		return ""
	}
	h := sha256.New()
	for _, stmt := range rec.stmts {
		_, _ = io.WriteString(h, stmt)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ddlRecorder is a database/sql driver that runs nothing: it records the
// statements executed on its connections and answers every query with no
// rows.
type ddlRecorder struct {
	mu    sync.Mutex
	stmts []string
}

// Connect returns a connection that records into r.
func (r *ddlRecorder) Connect(context.Context) (driver.Conn, error) { return ddlConn{r}, nil }

// Driver returns r.
func (r *ddlRecorder) Driver() driver.Driver { return r }

// Open returns a connection that records into r.
func (r *ddlRecorder) Open(string) (driver.Conn, error) { return ddlConn{r}, nil }

// ddlConn is a connection of a ddlRecorder.
type ddlConn struct{ r *ddlRecorder }

// errDDLPrepare is the error of a prepared statement on a ddlConn, which
// takes statements only through ExecContext and QueryContext.
var errDDLPrepare = errors.New("djangotest: the DDL recorder does not prepare statements")

// Prepare fails: a ddlConn takes statements only through ExecContext and
// QueryContext.
func (ddlConn) Prepare(string) (driver.Stmt, error) { return nil, errDDLPrepare }

// Close does nothing.
func (ddlConn) Close() error { return nil }

// Begin returns a transaction that does nothing.
func (ddlConn) Begin() (driver.Tx, error) { return ddlTx{}, nil }

// ExecContext records query.
func (c ddlConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.r.mu.Lock()
	c.r.stmts = append(c.r.stmts, query)
	c.r.mu.Unlock()
	return driver.RowsAffected(0), nil
}

// QueryContext answers query with no rows.
func (ddlConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return ddlRows{}, nil
}

// ddlTx is a transaction of a ddlConn, which does nothing.
type ddlTx struct{}

// Commit does nothing.
func (ddlTx) Commit() error { return nil }

// Rollback does nothing.
func (ddlTx) Rollback() error { return nil }

// ddlRows is the empty result of a query on a ddlConn.
type ddlRows struct{}

// Columns returns one unnamed column.
func (ddlRows) Columns() []string { return []string{"?column?"} }

// Close does nothing.
func (ddlRows) Close() error { return nil }

// Next reports the end of the rows.
func (ddlRows) Next([]driver.Value) error { return io.EOF }
