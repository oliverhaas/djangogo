package orm

// Dialect abstracts the SQL differences between database backends.
type Dialect interface {
	Name() string               // e.g. "sqlite"
	Placeholder(n int) string   // bind-parameter for the n-th arg (1-based); sqlite ignores n and returns "?"
	Quote(ident string) string  // quote an identifier, e.g. "title"
	ColumnType(f *Field) string // full column definition minus the name, e.g. `VARCHAR(100) NOT NULL UNIQUE`
	CreateTableSQL(m *Model) string
	SupportsReturning() bool
}

// Features describes the optional SQL capabilities of a dialect. The zero
// value is plain standard SQL.
type Features struct {
	// NoLimitValue is the LIMIT a statement needs when it has an OFFSET but no
	// limit: "-1" on SQLite, which cannot write OFFSET alone. Empty means that
	// OFFSET can stand alone.
	NoLimitValue string
	// MaxQueryParams caps the bound parameters of one statement; BulkCreate
	// and BulkUpdate split their statements to stay below it. Zero means no
	// cap.
	MaxQueryParams int
	// SelectForUpdate reports that SELECT ... FOR UPDATE is supported. On a
	// dialect without it SelectForUpdate is a no-op.
	SelectForUpdate bool
	// UniqueNullsNotDistinct reports that a unique index can treat NULL
	// values as equal (NULLS NOT DISTINCT, PostgreSQL 15).
	UniqueNullsNotDistinct bool
	// CastJoinColumns reports that a join of two columns of different types,
	// such as a generic relation from an integer primary key to a text object
	// id, needs a cast of the joined column to the type of the other, as on
	// PostgreSQL (Django's prepare_join_on_clause).
	CastJoinColumns bool
	// SlicingOrderingInCompound reports that the parts of a UNION,
	// INTERSECT or EXCEPT can be wrapped in parentheses and have their own
	// ORDER BY and LIMIT, as on PostgreSQL. Without it a part is written
	// bare and a sliced or ordered part is an error, as on SQLite.
	SlicingOrderingInCompound bool
	// DistinctOnFields reports that SELECT DISTINCT ON (...) keeps one row
	// for each value of the expressions in parentheses, as on PostgreSQL
	// (Django's can_distinct_on_fields).
	DistinctOnFields bool
	// DefaultKeywordInInsert reports that a row of an INSERT can write
	// DEFAULT for a column, as on PostgreSQL (Django's
	// supports_default_keyword_in_insert). Without it an insert writes the
	// database default of the column itself.
	DefaultKeywordInInsert bool
	// CoveringIndexes reports that an index can store columns it does not
	// index, CREATE INDEX ... INCLUDE (...), as on PostgreSQL (Django's
	// supports_covering_indexes). Without it the included fields are left
	// out of the index.
	CoveringIndexes bool
	// IndexOpClasses reports that a column of an index can name its operator
	// class, as on PostgreSQL. Without it Index.OpClasses is left out.
	IndexOpClasses bool
	// Tablespaces reports that a table and an index can be placed in a
	// tablespace, as on PostgreSQL (Django's supports_tablespaces). Without
	// it Meta.DBTablespace, the db_tablespace tag and Index.DBTablespace are
	// left out.
	Tablespaces bool
	// DeferrableUniqueConstraints reports that a unique constraint can be
	// DEFERRABLE, as on PostgreSQL (Django's
	// supports_deferrable_unique_constraints). Without it a UniqueConstraint
	// with Deferrable is not created.
	DeferrableUniqueConstraints bool
	// Comments reports that a table and a column can carry a comment,
	// COMMENT ON TABLE and COMMENT ON COLUMN, as on PostgreSQL (Django's
	// supports_comments). Without it Meta.TableComment and Field.DBComment
	// are not stored.
	Comments bool
	// CastCaseInUpdates reports that BulkUpdate casts each value of its CASE
	// to the column type, as on PostgreSQL (Django's
	// requires_casted_case_in_updates): the server infers no type for a
	// parameter that is the value of a CASE.
	CastCaseInUpdates bool
	// ExplainPrefix is the statement that Explain writes before a query,
	// Django's explain_prefix: "EXPLAIN" on PostgreSQL, "EXPLAIN QUERY PLAN"
	// on SQLite. Empty means that the database cannot explain a query.
	ExplainPrefix string
	// ExplainFormats are the output formats of Explain, upper-cased,
	// Django's supported_explain_formats.
	ExplainFormats []string
	// ExplainOptions are the options of Explain, upper-cased, in the order
	// in which Explain writes them, as PostgreSQL's EXPLAIN (ANALYZE true,
	// ...). Without them Explain takes no options.
	ExplainOptions []string
	// DisplayName names the database in messages, Django's display_name.
	DisplayName string
	// ServerSideCursors reports that Iterator reads the rows of a query from
	// a server-side cursor, chunk by chunk, as on PostgreSQL (Django's
	// can_use_chunked_reads with server-side cursors). Without it Iterator
	// reads every row before it returns the first.
	ServerSideCursors bool
	// GroupBySelectedPKs reports that a GROUP BY of the primary key of a
	// table covers its other columns, as on PostgreSQL (Django's
	// allows_group_by_selected_pks): the GROUP BY of an aggregate query
	// lists the primary key of each such table without its other columns.
	// The tables of unmanaged models, which are often views, keep their
	// columns.
	GroupBySelectedPKs bool
	// IgnoresTableNameCase reports that the database takes table names that
	// differ only in case for the same table, as SQLite does (Django's
	// ignores_table_name_case).
	IgnoresTableNameCase bool
	// VirtualGeneratedColumns reports that a generated column can be
	// computed on read instead of stored (a GeneratedField without
	// DBPersist), as on SQLite (Django's supports_virtual_generated_columns).
	VirtualGeneratedColumns bool
}

// Feature names a feature of a database by its name in Django's
// connection.features, for Meta.RequiredDBFeatures.
type Feature string

// The features that Meta.RequiredDBFeatures can name.
const (
	FeatureComments                       Feature = "supports_comments"
	FeatureCoveringIndexes                Feature = "supports_covering_indexes"
	FeatureDeferrableUniqueConstraints    Feature = "supports_deferrable_unique_constraints"
	FeatureNullsDistinctUniqueConstraints Feature = "supports_nulls_distinct_unique_constraints"
	FeatureVirtualGeneratedColumns        Feature = "supports_virtual_generated_columns"
	FeatureSelectForUpdate                Feature = "has_select_for_update"
	FeatureDistinctOnFields               Feature = "can_distinct_on_fields"
	FeatureTablespaces                    Feature = "supports_tablespaces"
	// Both backends have the features below.
	FeaturePartialIndexes         Feature = "supports_partial_indexes"
	FeatureExpressionIndexes      Feature = "supports_expression_indexes"
	FeatureTableCheckConstraints  Feature = "supports_table_check_constraints"
	FeatureJSONField              Feature = "supports_json_field"
	FeatureCollationOnCharField   Feature = "supports_collation_on_charfield"
	FeatureCollationOnTextField   Feature = "supports_collation_on_textfield"
	FeatureExpressionDefaults     Feature = "supports_expression_defaults"
	FeatureStoredGeneratedColumns Feature = "supports_stored_generated_columns"
)

// Supports reports whether f has feature, as getattr(connection.features,
// feature, False) does in Django. A feature that this package does not name
// is not supported.
func (f Features) Supports(feature Feature) bool {
	switch feature {
	case FeatureComments:
		return f.Comments
	case FeatureCoveringIndexes:
		return f.CoveringIndexes
	case FeatureDeferrableUniqueConstraints:
		return f.DeferrableUniqueConstraints
	case FeatureNullsDistinctUniqueConstraints:
		return f.UniqueNullsNotDistinct
	case FeatureVirtualGeneratedColumns:
		return f.VirtualGeneratedColumns
	case FeatureSelectForUpdate:
		return f.SelectForUpdate
	case FeatureDistinctOnFields:
		return f.DistinctOnFields
	case FeatureTablespaces:
		return f.Tablespaces
	case FeaturePartialIndexes, FeatureExpressionIndexes, FeatureTableCheckConstraints, FeatureJSONField,
		FeatureCollationOnCharField, FeatureCollationOnTextField, FeatureExpressionDefaults,
		FeatureStoredGeneratedColumns:
		return true
	}
	return false
}

// SupportsModel reports whether the database of d can hold the table of a
// model with the options vendor (Meta.RequiredDBVendor) and features
// (Meta.RequiredDBFeatures), the database part of Django's
// Options.can_migrate.
func SupportsModel(d Dialect, vendor string, features []Feature) bool {
	if vendor != "" {
		return vendor == d.Name()
	}
	f := dialectFeatures(d)
	for _, feature := range features {
		if !f.Supports(feature) {
			return false
		}
	}
	return true
}

// FeatureDialect is an optional capability of a Dialect: it reports the
// dialect's Features. A dialect that does not implement it gets the zero
// Features.
type FeatureDialect interface {
	Features() Features
}

// ForeignKeyDialect is an optional capability of a Dialect whose CREATE TABLE
// cannot refer to a table that does not exist yet, as PostgreSQL's cannot.
// DB.CreateTables creates such a table without its foreign keys when it
// refers to a table created later, and adds them once every table exists.
type ForeignKeyDialect interface {
	// CreateTableNoForeignKeysSQL returns CreateTableSQL without the
	// FOREIGN KEY constraints.
	CreateTableNoForeignKeysSQL(m *Model) string
	// AddForeignKeySQL returns the statement that adds the FOREIGN KEY
	// constraint of the field f of m.
	AddForeignKeySQL(m *Model, f *Field) string
}

// LiteralDialect is an optional capability of a Dialect that cannot tell the
// type of a bound parameter where the statement gives no hint, as in
// "SELECT MAX($1)". LiteralSQL returns the SQL for the placeholder of a
// literal of an expression (orm.Value, or the number in F("n").Add(1)), which
// the dialect may wrap in a cast that fits the Go type of v.
type LiteralDialect interface {
	LiteralSQL(placeholder string, v any) string
}

// dialectFeatures returns the features of d.
func dialectFeatures(d Dialect) Features {
	if fd, ok := d.(FeatureDialect); ok {
		return fd.Features()
	}
	return Features{}
}

// IntegerRangeDialect is an optional capability of a Dialect: it reports the
// inclusive range of the column it creates for the integer kind k, Django's
// connection.ops.integer_field_range. A dialect that does not implement it
// gets the documented range of Field.IntRange.
type IntegerRangeDialect interface {
	IntegerFieldRange(k Kind) (minVal, maxVal int64)
}

// IntegerFieldRange returns the inclusive range of the column in which d
// stores the integer field f. ok is false when f is not an integer field.
// A filter on f with a value outside the range matches no row or every row
// without a query, as Django's IntegerFieldOverflow lookups do.
func IntegerFieldRange(d Dialect, f *Field) (minVal, maxVal int64, ok bool) {
	if !isIntegerKind(f.Kind) {
		return 0, 0, false
	}
	if rd, isRange := d.(IntegerRangeDialect); isRange {
		minVal, maxVal = rd.IntegerFieldRange(f.Kind)
		return minVal, maxVal, true
	}
	return f.IntRange()
}
