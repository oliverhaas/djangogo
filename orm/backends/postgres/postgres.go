// Package postgres provides an orm.Dialect implementation for PostgreSQL using
// the pgx driver via its database/sql stdlib adapter.
package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"github.com/oliverhaas/djangogo/internal/dbconn"
	"github.com/oliverhaas/djangogo/orm"
)

// Dialect implements orm.Dialect for PostgreSQL (pgx stdlib adapter).
type Dialect struct{}

// New returns the PostgreSQL dialect.
func New() orm.Dialect { return Dialect{} }

// Name returns "postgres".
func (Dialect) Name() string { return "postgres" }

// Placeholder returns the n-th positional bind parameter, e.g. "$1" for n == 1.
func (Dialect) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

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
// PostgreSQL supports it, so this returns true.
func (Dialect) SupportsReturning() bool { return true }

// ColumnType returns the SQL column definition for f, excluding the leading
// quoted column name.
//
// Rules:
//   - KindAuto -> "BIGSERIAL PRIMARY KEY"
//   - Otherwise: base type (DBType, or the type of the kind) + the
//     database default of DBDefault + the generated clause of a
//     generated field or NOT NULL + optional constraints (PRIMARY KEY,
//     UNIQUE), whose index goes to USING INDEX TABLESPACE f.DBTablespace
//     when it is set. CreateTableSQL places it with Model.IndexTablespace.
func (d Dialect) ColumnType(f *orm.Field) string {
	return d.columnType(f, f.DBTablespace)
}

// columnType is ColumnType with the index of a primary key or unique column
// in tablespace, Django's inline tablespace_sql.
func (d Dialect) columnType(f *orm.Field, tablespace string) string {
	inline := ""
	if f.PrimaryKey || f.Unique {
		if clause := orm.TablespaceSQL(d, tablespace, true); clause != "" {
			inline = " " + clause
		}
	}
	if f.Kind == orm.KindAuto {
		return "BIGSERIAL PRIMARY KEY" + inline
	}

	base, check := d.baseType(f)
	if f.DBType != "" {
		base = f.DBType
	}

	var b strings.Builder

	b.WriteString(base)

	if f.DBCollation != "" {
		b.WriteString(" COLLATE ")
		b.WriteString(d.Quote(f.DBCollation))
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
	b.WriteString(inline)

	if check != "" {
		b.WriteByte(' ')
		b.WriteString(check)
	}

	return b.String()
}

// baseType returns the type of the column of f by its kind, without the
// DBType of f, and the CHECK constraint of a positive integer kind.
func (d Dialect) baseType(f *orm.Field) (base, check string) {
	switch f.Kind {
	case orm.KindInt:
		base = "BIGINT"
	case orm.KindSmallInt:
		base = "SMALLINT"
	case orm.KindBigInt:
		base = "BIGINT"
	case orm.KindPositiveSmallInt:
		base = "SMALLINT"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindPositiveInt:
		base = "INTEGER"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindPositiveBigInt:
		base = "BIGINT"
		if f.Column != "" {
			check = "CHECK (" + d.Quote(f.Column) + " >= 0)"
		}
	case orm.KindFloat:
		base = "DOUBLE PRECISION"
	case orm.KindDecimal:
		if f.MaxDigits > 0 {
			base = fmt.Sprintf("NUMERIC(%d, %d)", f.MaxDigits, f.DecimalPlaces)
		} else {
			base = "NUMERIC"
		}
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
		base = "TIMESTAMPTZ"
	case orm.KindDate:
		base = "DATE"
	case orm.KindTime:
		base = "TIME"
	case orm.KindDuration:
		base = "INTERVAL"
	case orm.KindUUID:
		base = "UUID"
	case orm.KindJSON:
		base = "JSONB"
	case orm.KindBinary:
		base = "BYTEA"
	case orm.KindGenericIPAddress:
		base = "INET"
	default:
		base = "TEXT"
	}
	return base, check
}

// UnnestArrayType returns the type of the elements of the array that
// carries the values of f in a bulk insert through UNNEST: the type of the
// column without its parameters, VARCHAR for VARCHAR(30), so that the column
// and not the cast checks the length of a value, as in Django's
// assemble_as_sql. A field with its own DBType, and the JSON, binary,
// interval and inet columns, are inserted through VALUES.
func (d Dialect) UnnestArrayType(f *orm.Field) (string, bool) {
	if f.DBType != "" {
		return "", false
	}
	switch f.Kind {
	case orm.KindAuto:
		return "BIGINT", true
	case orm.KindJSON, orm.KindBinary, orm.KindDuration, orm.KindGenericIPAddress:
		return "", false
	}
	base, _ := d.baseType(f)
	if i := strings.IndexByte(base, '('); i >= 0 {
		base = base[:i]
	}
	return base, true
}

// CreateTableSQL returns a CREATE TABLE statement for m in field-declaration
// order. Each resolved foreign-key field also emits a table-level FOREIGN KEY
// constraint after the column definitions.
func (d Dialect) CreateTableSQL(m *orm.Model) string {
	return d.createTableSQL(m, true)
}

// CreateTableNoForeignKeysSQL returns CreateTableSQL without the FOREIGN KEY
// constraints, which AddForeignKeySQL adds once the referenced tables exist:
// PostgreSQL refuses a reference to a table that does not exist yet.
func (d Dialect) CreateTableNoForeignKeysSQL(m *orm.Model) string {
	return d.createTableSQL(m, false)
}

// AddForeignKeySQL returns the ALTER TABLE statement that adds the FOREIGN KEY
// constraint of the field f of m. The constraint gets the name PostgreSQL
// gives the one of CreateTableSQL.
func (d Dialect) AddForeignKeySQL(m *orm.Model, f *orm.Field) string {
	return "ALTER TABLE " + d.Quote(m.Table()) + " ADD " + d.foreignKey(f)
}

// createTableSQL returns the CREATE TABLE statement of m, with the FOREIGN
// KEY constraints of the fields without db_constraint=false when
// foreignKeys is true.
func (d Dialect) createTableSQL(m *orm.Model, foreignKeys bool) string {
	fields := m.LocalFields()
	defs := make([]string, 0, len(fields))

	for _, f := range fields {
		defs = append(defs, d.Quote(f.Column)+" "+d.columnType(f, m.IndexTablespace(f)))
	}
	for _, f := range fields {
		if foreignKeys && f.Rel != nil && f.Rel.Target != nil && !f.Rel.NoDBConstraint {
			defs = append(defs, d.foreignKey(f))
		}
	}

	return withTablespace("CREATE TABLE "+d.Quote(m.Table())+" ("+strings.Join(defs, ", ")+")",
		orm.TablespaceSQL(d, m.Tablespace(), false))
}

// withTablespace appends the TABLESPACE clause clause, when there is one, to
// the CREATE TABLE statement stmt.
func withTablespace(stmt, clause string) string {
	if clause == "" {
		return stmt
	}
	return stmt + " " + clause
}

// foreignKey returns the FOREIGN KEY constraint of a field with a resolved
// relation, which references the column of its target key.
func (d Dialect) foreignKey(f *orm.Field) string {
	target := f.Rel.Target
	return "FOREIGN KEY (" + d.Quote(f.Column) + ") REFERENCES " +
		d.Quote(target.Table()) + " (" + d.Quote(f.Rel.TargetKey().Column) + ")" +
		f.Rel.OnDelete.Clause() + orm.DeferredClause
}

// Option configures the connections of a database opened by Open.
type Option func(*options)

// options holds the settings of the Options given to Open.
type options struct {
	role      string
	timeZone  string
	onConnect func(ctx context.Context, conn driver.Conn) error
}

// AssumeRole switches each new connection to role with SET ROLE, Django's
// OPTIONS["assume_role"]. A connection fails when the role does not exist.
func AssumeRole(role string) Option {
	return func(o *options) { o.role = role }
}

// TimeZone sets the TimeZone of each new connection to name, Django's
// DATABASES TIME_ZONE on PostgreSQL. It changes the zone the server shows a
// timestamp with time zone in, such as the text of now(); the ORM reads
// and writes a datetime as an instant, in any zone.
func TimeZone(name string) Option {
	return func(o *options) { o.timeZone = name }
}

// OnConnect calls fn with each new connection of the pool, a *stdlib.Conn,
// after the role of AssumeRole is set, Django's connection_created signal.
// An error of fn closes the connection and fails the query that needed it.
func OnConnect(fn func(ctx context.Context, conn driver.Conn) error) Option {
	return func(o *options) { o.onConnect = fn }
}

// Open opens a PostgreSQL database at dsn using the pgx stdlib driver and
// returns the *sql.DB.
func Open(dsn string, opts ...Option) (*sql.DB, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if o.role == "" && o.timeZone == "" && o.onConnect == nil {
		return sql.Open("pgx", dsn)
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if o.timeZone != "" {
		cfg.RuntimeParams["timezone"] = o.timeZone
	}
	var openOpts []stdlib.OptionOpenDB
	if o.role != "" {
		setRole := "SET ROLE '" + strings.ReplaceAll(o.role, "'", "''") + "'"
		openOpts = append(openOpts, stdlib.OptionAfterConnect(func(ctx context.Context, c *pgx.Conn) error {
			_, err := c.Exec(ctx, setRole)
			return err
		}))
	}
	connector := stdlib.GetConnector(*cfg, openOpts...)
	if o.onConnect != nil {
		connector = dbconn.Hook(connector, o.onConnect)
	}
	return sql.OpenDB(connector), nil
}
