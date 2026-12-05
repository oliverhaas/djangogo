// Package sqlite provides an orm.Dialect implementation for SQLite using the
// pure-Go modernc.org/sqlite driver.
package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/internal/dbconn"
	"github.com/oliverhaas/djangogo/orm"

	moderncsqlite "modernc.org/sqlite"
)

// Dialect implements orm.Dialect for SQLite (modernc.org/sqlite, pure Go).
type Dialect struct {
	// TimeZone is the zone of a datetime stored without an offset, Django's
	// DATABASES TIME_ZONE: a datetime is written as its wall time there and
	// read back in it, for a database that other programs read and write in
	// local time. Nil, the default, writes a datetime in UTC with its offset.
	TimeZone *time.Location
}

// New returns the SQLite dialect.
func New() orm.Dialect { return Dialect{} }

// ConnectionTimeZone returns TimeZone, the zone a datetime is stored in.
func (d Dialect) ConnectionTimeZone() *time.Location { return d.TimeZone }

// connTimeZone returns the conn_tzname of Django's SQLite functions, the
// name of the zone of a datetime stored without an offset.
func (d Dialect) connTimeZone() string {
	if d.TimeZone == nil {
		return orm.TransformTimeZone
	}
	return d.TimeZone.String()
}

// Name returns "sqlite".
func (Dialect) Name() string { return "sqlite" }

// Placeholder always returns "?" for SQLite positional bind parameters.
func (Dialect) Placeholder(int) string { return "?" }

// Quote returns the identifier surrounded by double quotes with any internal
// double quotes escaped by doubling them. An identifier that starts and ends
// with a double quote is already quoted and returned as is, as Django's
// quote_name does, so a table name such as `"schema"."table"` works.
func (Dialect) Quote(ident string) string {
	if len(ident) >= 2 && strings.HasPrefix(ident, `"`) && strings.HasSuffix(ident, `"`) {
		return ident
	}
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

// SupportsReturning reports whether the backend supports a RETURNING clause.
// SQLite has it since 3.35.0, which the bundled engine exceeds; a multi-row
// INSERT relies on it to hand back the generated primary keys.
func (Dialect) SupportsReturning() bool { return true }

// ColumnType returns the SQL column definition for f, excluding the leading
// quoted column name.
//
// Rules:
//   - KindAuto -> "INTEGER PRIMARY KEY AUTOINCREMENT"
//   - Otherwise: base type (DBType, or the type of the kind) + the
//     database default of DBDefault + the generated clause of a
//     generated field or NOT NULL + optional constraints (PRIMARY KEY,
//     UNIQUE)
func (d Dialect) ColumnType(f *orm.Field) string {
	if f.Kind == orm.KindAuto {
		return "INTEGER PRIMARY KEY AUTOINCREMENT"
	}

	var base, check string

	switch f.Kind {
	case orm.KindInt:
		base = "INTEGER"
	case orm.KindSmallInt:
		base = "SMALLINT"
	case orm.KindBigInt:
		base = "BIGINT"
	case orm.KindPositiveSmallInt:
		base = "SMALLINT UNSIGNED"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindPositiveInt:
		base = "INTEGER UNSIGNED"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindPositiveBigInt:
		base = "BIGINT UNSIGNED"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindFloat:
		base = "REAL"
	case orm.KindDecimal:
		base = "DECIMAL"
	case orm.KindChar, orm.KindSlug, orm.KindEmail, orm.KindURL, orm.KindFile, orm.KindImage, orm.KindFilePath:
		base = "VARCHAR"
		if f.MaxLength > 0 {
			base = fmt.Sprintf("VARCHAR(%d)", f.MaxLength)
		}
	case orm.KindText:
		base = "TEXT"
	case orm.KindBool:
		base = "BOOLEAN"
	case orm.KindDateTime:
		base = "DATETIME"
	case orm.KindDate:
		base = "DATE"
	case orm.KindTime:
		base = "TIME"
	case orm.KindDuration:
		base = "BIGINT"
	case orm.KindUUID:
		base = "CHAR(32)"
	case orm.KindJSON:
		base = "TEXT"
		if f.Column != "" {
			q := d.Quote(f.Column)
			check = "CHECK (JSON_VALID(" + q + ") OR " + q + " IS NULL)"
		}
	case orm.KindBinary:
		base = "BLOB"
	case orm.KindGenericIPAddress:
		base = "CHAR(39)"
	default:
		base = "TEXT"
	}
	if f.DBType != "" {
		base = f.DBType
	}

	var b strings.Builder

	b.WriteString(base)

	// Django's SQLite backend writes the collation name unquoted.
	if f.DBCollation != "" {
		b.WriteString(" COLLATE ")
		b.WriteString(f.DBCollation)
	}

	// An invalid database default renders nothing here; CreateTable reports
	// its error before it writes the statement.
	if def, err := orm.DBDefaultSQL(d, f); err == nil && def != "" {
		b.WriteByte(' ')
		b.WriteString(def)
	}

	// A generated column takes the generated clause in place of NOT NULL,
	// as Django writes it. An invalid expression renders nothing here;
	// CreateTable reports its error before it writes the statement.
	switch gen, err := orm.GeneratedSQL(d, f); {
	case gen != "" && err == nil:
		b.WriteByte(' ')
		b.WriteString(gen)
	case f.Generated == nil && !f.Null:
		b.WriteString(" NOT NULL")
	}

	if f.PrimaryKey {
		b.WriteString(" PRIMARY KEY")
	} else if f.Unique {
		b.WriteString(" UNIQUE")
	}

	if check != "" {
		b.WriteByte(' ')
		b.WriteString(check)
	}

	return b.String()
}

// CreateTableSQL returns a CREATE TABLE statement for m in field-declaration
// order. Each resolved foreign-key field without db_constraint=false also
// emits a table-level FOREIGN KEY constraint after the column definitions,
// which references the column of the target key of the field: the field of
// its tag to_field=, or the primary key.
func (d Dialect) CreateTableSQL(m *orm.Model) string {
	fields := m.LocalFields()
	defs := make([]string, 0, len(fields))

	for _, f := range fields {
		defs = append(defs, d.Quote(f.Column)+" "+d.ColumnType(f))
	}
	for _, f := range fields {
		if f.Rel != nil && f.Rel.Target != nil && !f.Rel.NoDBConstraint {
			target := f.Rel.Target
			defs = append(defs, "FOREIGN KEY ("+d.Quote(f.Column)+") REFERENCES "+
				d.Quote(target.Table())+" ("+d.Quote(f.Rel.TargetKey().Column)+")"+
				f.Rel.OnDelete.Clause()+orm.DeferredClause)
		}
	}

	return "CREATE TABLE " + d.Quote(m.Table()) + " (" + strings.Join(defs, ", ") + ")"
}

// Option configures the connections of a database opened by Open.
type Option func(*options)

// options holds the settings of the Options given to Open.
type options struct {
	mode      string
	onConnect func(ctx context.Context, conn driver.Conn) error
}

// TransactionMode begins each transaction with "BEGIN " and mode, one of
// "DEFERRED", "IMMEDIATE" and "EXCLUSIVE" in any case, Django's
// OPTIONS["transaction_mode"]. A connection fails with another mode.
func TransactionMode(mode string) Option {
	return func(o *options) { o.mode = mode }
}

// OnConnect calls fn with each new connection of the pool, after the
// pragmas of the DSN ran, Django's connection_created signal. An error of fn
// closes the connection and fails the query that needed it.
func OnConnect(fn func(ctx context.Context, conn driver.Conn) error) Option {
	return func(o *options) { o.onConnect = fn }
}

// Open opens a SQLite database at dsn and returns the *sql.DB. Every connection
// of the pool enforces foreign keys, as with Django's SQLite backend. For in-memory
// databases it pins the pool to a single connection so the in-memory database is
// shared across queries. This covers both the ":memory:" form and the named
// shared form "file:name?mode=memory&cache=shared" (dsn containing "mode=memory").
func Open(dsn string, opts ...Option) (*sql.DB, error) {
	if functionRegistration != nil {
		return nil, fmt.Errorf("sqlite: register SQL functions: %w", functionRegistration)
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	full := withForeignKeys(dsn)
	if o.mode != "" {
		full = withQuery(full, "_txlock="+strings.ToLower(o.mode))
	}
	connector, err := moderncsqlite.NewConnector(full)
	if err != nil {
		return nil, err
	}
	if o.onConnect != nil {
		connector = dbconn.Hook(connector, o.onConnect)
	}
	db := sql.OpenDB(connector)
	if strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory") {
		db.SetMaxOpenConns(1)
	}
	return db, nil
}

// withForeignKeys adds the foreign_keys pragma to the query of dsn, so the
// driver runs it on each new connection of this pool. The DSN keeps the
// setting local to the pool, where a driver connection hook would also change
// the SQLite connections that the program opens elsewhere. A DSN that already
// names foreign_keys is left as it is, so a caller can turn enforcement off.
func withForeignKeys(dsn string) string {
	if strings.Contains(dsn, "foreign_keys") {
		return dsn
	}
	return withQuery(dsn, "_pragma=foreign_keys(1)")
}

// withQuery adds param to the query of dsn.
func withQuery(dsn, param string) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + param
}
