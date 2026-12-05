package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/internal/naming"
)

// Kind identifies the logical type of a model field.
type Kind uint8

const (
	// KindAuto is an integer primary key with autoincrement, assigned by the registry.
	KindAuto Kind = iota
	// KindInt maps to integer Go types.
	KindInt
	// KindChar maps to a string stored as VARCHAR(MaxLength), or VARCHAR for
	// a MaxLength of 0 (the tag max_length=none).
	KindChar
	// KindText maps to a string stored as TEXT.
	KindText
	// KindBool maps to a bool.
	KindBool
	// KindDateTime maps to time.Time.
	KindDateTime
	// KindSmallInt maps to 16-bit signed integers (SMALLINT).
	KindSmallInt
	// KindBigInt maps to 64-bit signed integers (BIGINT).
	KindBigInt
	// KindPositiveSmallInt maps to non-negative 16-bit integers with CHECK >= 0.
	KindPositiveSmallInt
	// KindPositiveInt maps to non-negative 32-bit integers with CHECK >= 0.
	KindPositiveInt
	// KindPositiveBigInt maps to non-negative 64-bit integers with CHECK >= 0.
	KindPositiveBigInt
	// KindFloat maps to floating-point numbers (float64/float32).
	KindFloat
	// KindDecimal maps to exact fixed-point decimals (orm.Decimal).
	KindDecimal
	// KindDate maps to calendar dates (orm.Date or time.Time with type=date).
	KindDate
	// KindTime maps to wall-clock times (orm.Time or time.Time with type=time).
	KindTime
	// KindDuration maps to durations (time.Duration).
	KindDuration
	// KindUUID maps to 128-bit UUIDs (orm.UUID or string with type=uuid).
	KindUUID
	// KindJSON maps to JSON documents (json.RawMessage or any type with type=json).
	KindJSON
	// KindBinary maps to raw byte slices ([]byte).
	KindBinary
	// KindSlug maps to slug strings (type=slug, default max_length=50, indexed).
	KindSlug
	// KindEmail maps to email strings (type=email, default max_length=254).
	KindEmail
	// KindURL maps to URL strings (type=url, default max_length=200).
	KindURL
	// KindGenericIPAddress maps to IPv4/IPv6 addresses (netip.Addr or string with type=ip).
	KindGenericIPAddress
	// KindFile maps to the names of stored files (orm.FieldFile, default
	// max_length=100).
	KindFile
	// KindImage maps to the names of stored images (orm.FieldFile with
	// type=image, Django's ImageField).
	KindImage
	// KindFilePath maps to paths of files in a directory (string with
	// type=filepath, default max_length=100, Django's FilePathField).
	KindFilePath
)

// IsFile reports whether k is a kind of file field, KindFile or KindImage.
func (k Kind) IsFile() bool { return k == KindFile || k == KindImage }

// String returns a human-readable name for the Kind.
func (k Kind) String() string {
	switch k {
	case KindAuto:
		return "Auto"
	case KindInt:
		return "Int"
	case KindChar:
		return "Char"
	case KindText:
		return "Text"
	case KindBool:
		return "Bool"
	case KindDateTime:
		return "DateTime"
	default:
		return kindString(k)
	}
}

// Field describes one column of a model as derived from a Go struct field and its orm tag.
type Field struct {
	// Name is the Go struct field name, e.g. "Title".
	Name string
	// Attr is the snake_case attribute name of the field, the analog of Django's
	// field name: "created_at" for CreatedAt, and "author" for an Author FK whose
	// Column is "author_id". Unlike Column it is never overridden by a column= tag.
	// It is the key forms and templates use, and one filters accept.
	Attr string
	// Column is the database column name, e.g. "title".
	Column string
	// Kind is the logical type of the field.
	Kind Kind
	// PrimaryKey indicates whether this field is the primary key.
	PrimaryKey bool
	// Null indicates whether the column allows NULL.
	Null bool
	// Unique indicates whether the column has a UNIQUE constraint.
	Unique bool
	// MaxLength is the maximum character length for KindChar fields; default 255.
	MaxLength int
	// Index is the index sequence of the struct field of this field, for
	// reflect.Value.FieldByIndex. It is nil for a field without a struct
	// field, such as a field of an automatic many-to-many through model.
	Index []int
	// Rel describes the relation when this field is a relation field (e.g. FK[T]);
	// it is nil for scalar fields.
	Rel *Relation
	// HasDefault reports whether the field has a default, a default= tag or
	// a function of Meta.DefaultFunc. It distinguishes a zero-valued default
	// (e.g. default=0) from "no default at all".
	HasDefault bool
	// Default is the parsed default value, typed by Kind: int64 for KindInt, bool
	// for KindBool, string for KindChar/KindText. For a relation it is the
	// primary key of the target that the default= tag gives, nil for an
	// empty one (Django's default=None). It is nil when HasDefault is false
	// and for a default of DefaultFunc.
	Default any
	// DefaultFunc is the function of Meta.DefaultFunc, Django's callable
	// default, or nil. DefaultValue calls it.
	DefaultFunc ValueFunc
	// DBDefault is the database default of the column, Django's
	// db_default: an expression that the database evaluates for a new row
	// whose insert leaves the column out. A db_default= tag gives a literal
	// value of the field, Meta.DBDefault any expression that
	// Expr.AllowedDefault allows, such as Now(). A new object gets it for a
	// field without a default that holds its zero value; Create and
	// BulkCreate read it back into the field where the database returns
	// the inserted values. It is nil for a field without one.
	DBDefault *Expr
	// Generated is the expression of a generated column, Django's
	// GeneratedField: the database computes the value of the column from
	// the other columns of its row. A generated= tag makes the field
	// generated and Meta.Generated gives the expression. Create and Save
	// leave the column out and read the computed value back into the
	// field; Update leaves it out. It is nil for an ordinary field.
	Generated *Expr
	// DBPersist reports whether the database stores the value of a
	// generated column (the tag generated=stored) or computes it on each
	// read (generated=virtual), Django's db_persist.
	DBPersist bool
	// AutoNowAdd stamps a KindDateTime field with the current time on Create only.
	AutoNowAdd bool
	// AutoNow stamps a KindDateTime field with the current time on every Create
	// and Update.
	AutoNow bool
	// Choices restricts a KindChar field to a fixed (value, label) set; it is nil
	// when the field is unconstrained.
	Choices []Choice
	// Blank reports whether the field may be left empty in a form (Django's
	// blank=True). It is a validation-level flag, independent of Null, which is
	// the database-level one.
	Blank bool
	// Editable reports whether the field appears in a ModelForm and the admin
	// (Django's editable). It defaults to true; an editable=false tag and the
	// auto_now/auto_now_add options clear it.
	Editable bool
	// VerboseName is the human-readable field name (Django's verbose_name), or ""
	// to derive one from Attr.
	VerboseName string
	// HelpText is descriptive text shown beside the field's form widget.
	HelpText string
	// DBComment is the comment of the column (Django's db_comment), set by
	// the tag db_comment=<text>. A database with Features.Comments, such as
	// PostgreSQL, stores it with COMMENT ON COLUMN; SQLite has no comments.
	DBComment string
	// DBCollation is the collation of the column (Django's db_collation), set
	// by the tag db_collation=<name> on a char or text field. The names
	// depend on the database, such as "nocase" on SQLite and "sv-x-icu" on
	// PostgreSQL. A foreign key takes the collation of the key it refers to.
	DBCollation string
	// DBType is the column type of the field in place of the type of its
	// kind (Django's db_type of a field subclass), set by the tag
	// db_type=<type>, such as db_type=citext. Every database of the model
	// must accept the type. The ORM reads and writes the values as values of
	// the kind. A foreign key takes the type of the key it refers to.
	DBType string
	// DBTablespace is the tablespace of the index of the column (Django's
	// db_tablespace), set by the tag db_tablespace=<name>: the index of a
	// db_index or relation field, and the one of a unique column. Empty is
	// the default index tablespace of the registry, else the tablespace of
	// the table (see Model.IndexTablespace). On a many-to-many field it is
	// the tablespace of the indexes of the auto-created join table. A
	// database without Features.Tablespaces ignores it.
	DBTablespace string
	// UniqueForDate is the attribute name of the date field this field is
	// unique for per day (Django's unique_for_date), or "". Model validation
	// checks it; the database does not.
	UniqueForDate string
	// UniqueForYear is the attribute name of the date field this field is
	// unique for per year (Django's unique_for_year), or "".
	UniqueForYear string
	// UniqueForMonth is the attribute name of the date field this field is
	// unique for per month of the year (Django's unique_for_month), or "".
	UniqueForMonth string
	// DBIndex requests a single-column database index (Django's db_index=True).
	DBIndex bool
	// MaxDigits is the maximum total digit count for KindDecimal (0 means unspecified).
	MaxDigits int
	// DecimalPlaces is the number of fractional digits for KindDecimal.
	DecimalPlaces int
	// AllowUnicode allows Unicode letters in KindSlug fields (Django's allow_unicode).
	AllowUnicode bool
	// Protocol restricts KindGenericIPAddress to "both", "ipv4", or "ipv6".
	Protocol string
	// UnpackIPv4 unpacks IPv4-mapped IPv6 addresses (::ffff:a.b.c.d) to IPv4 on
	// KindGenericIPAddress fields (Django's unpack_ipv4).
	UnpackIPv4 bool
	// UploadTo is the directory in the storage of a file field where it
	// stores new files, a strftime format of the current time (Django's
	// upload_to).
	UploadTo string
	// UploadToFunc is the function of Meta.UploadTo, Django's callable
	// upload_to; it replaces UploadTo.
	UploadToFunc UploadToFunc
	// Storage is the storage of a file field that Meta.Storage gives,
	// or nil.
	Storage files.Storage
	// StorageAlias is the alias in the file settings of the storage of a
	// file field without Storage (its storage= tag); "" means the
	// default storage.
	StorageAlias string
	// WidthField and HeightField name the fields of the model where a
	// KindImage field keeps the width and height of its image, or are ""
	// (Django's width_field and height_field).
	WidthField, HeightField string
	// Path is the directory whose entries the form field of a KindFilePath
	// field offers (Django's FilePathField path).
	Path string
	// PathFunc is the function of Meta.Path, Django's callable path; it
	// replaces Path.
	PathFunc func() string
	// Match is the regular expression that the names of the entries of a
	// KindFilePath field match, or "" for all (Django's match). A struct
	// tag doubles its backslashes (match=\\.txt$) and holds no semicolon.
	Match string
	// Recursive makes a KindFilePath field offer the entries of the
	// subdirectories of Path too (Django's recursive).
	Recursive bool
	// AllowFiles and AllowFolders make a KindFilePath field offer files and
	// folders (Django's allow_files and allow_folders). A type=filepath tag
	// sets AllowFiles.
	AllowFiles, AllowFolders bool
	// HasChoices reports whether choices were explicitly declared on the field
	// (distinguishing an empty choice set from an unconstrained field).
	HasChoices bool
	// ChoicesFunc provides dynamic choices evaluated on demand (Django's
	// callable choices=).
	ChoicesFunc func() []Choice
	// Validators holds custom field-level validators declared via Meta.Validators.
	Validators []Validator
	// ErrorMessages holds per-code custom error message templates declared via
	// Meta.ErrorMessages.
	ErrorMessages map[string]string
	// widthField and heightField are the fields that WidthField and
	// HeightField name, resolved at registration.
	widthField, heightField *Field
	// explicitType reports whether a type= tag option was explicitly specified.
	explicitType bool
	// custom is the Go type of a field of a custom value type, nil for any
	// other field. See CustomValue.
	custom reflect.Type
	// goType is the Go type of the struct field, nil for a field that no
	// struct field declares.
	goType reflect.Type
	// dbColumn reports whether a column= tag option set Column, Django's
	// db_column.
	dbColumn bool
	// inheritedFrom is the ancestor model whose table holds the column of a
	// field that the model inherits through multi-table inheritance, or nil
	// for a field of the table of the model itself.
	inheritedFrom *Model
	// defaultRaw is the text of the default= tag of a relation, which
	// Resolve parses against the primary key of the target.
	defaultRaw string
	// dbDefaultRaw is the text of the db_default= tag of a relation, which
	// Resolve parses against the primary key of the target when
	// hasDBDefaultRaw is set.
	dbDefaultRaw    string
	hasDBDefaultRaw bool
	// generatedTag reports whether a generated= tag made the field
	// generated, before Meta.Generated gives its expression.
	generatedTag bool
	// orderWrt reports that the field has the type OrderWrt: the _order
	// field of a model with Meta.OrderWithRespectTo.
	orderWrt bool
	// owner is the model whose table holds the column of the field, the
	// model whose fields the expression of a generated field reads.
	owner *Model
}

// DefaultValue returns the default of f, Django's Field.get_default: what
// DefaultFunc returns for ctx, called anew each time, or Default. For a
// relation, a pointer to an object of the target stands for its primary
// key, as in Django's ForeignKey.get_default.
func (f *Field) DefaultValue(ctx context.Context) (any, error) {
	if f.DefaultFunc == nil {
		return f.Default, nil
	}
	v, err := f.DefaultFunc(ctx)
	if err != nil {
		return nil, fmt.Errorf("orm: default of field %s: %w", f.Name, err)
	}
	if f.Rel != nil {
		return relationKey(f.Rel, v), nil
	}
	return v, nil
}

// relationKey returns the key of v, the value of the target key of rel,
// when v is a pointer to an object of the target of rel, and v itself
// otherwise.
func relationKey(rel *Relation, v any) any {
	if rel.Target == nil || rel.Target.goType == nil {
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Type() != rel.Target.goType {
		return v
	}
	if rel.targetKey != nil {
		key, _ := fieldKey(rel.targetKey, rv.Elem())
		return key
	}
	return pkValue(rel.Target, v)
}

// InheritedFrom returns the ancestor model whose table holds the column of f
// when the model of f inherits it through multi-table inheritance, Django's
// field.model of an inherited field, or nil for a field of the table of the
// model itself.
func (f *Field) InheritedFrom() *Model { return f.inheritedFrom }

// HasDBColumn reports whether a column= tag set the column of f, Django's
// db_column; otherwise the registry derived the column from the name.
func (f *Field) HasDBColumn() bool { return f.dbColumn }

// timeType is the reflect.Type for time.Time, used for KindDateTime inference.
var timeType = reflect.TypeOf(time.Time{})

// parseStructField derives a *Field from a reflected struct field and its orm tag.
// It returns (field, true, nil) for included fields, (nil, false, nil) for skipped
// fields, and (nil, false, err) on a tag or type error.
func parseStructField(sf reflect.StructField, index []int) (*Field, bool, error) {
	// Step 1: skip unexported fields, embedded RelCache, and fields tagged orm:"-".
	if sf.PkgPath != "" || sf.Type == relCacheType {
		return nil, false, nil
	}
	tag := sf.Tag.Get("orm")
	if tag == "-" {
		return nil, false, nil
	}

	// Step 2: infer Kind from the Go type.
	f := &Field{
		Name:     sf.Name,
		Attr:     naming.SnakeCase(sf.Name),
		Column:   naming.SnakeCase(sf.Name),
		Index:    index,
		Editable: true,
		goType:   sf.Type,
	}

	// Relation fields (FK[T], O2O[T], M2M[T]) are detected before the scalar type switch.
	// FK and O2O map to an integer FK column ("<snake>_id", overridable by column=).
	// M2M has no concrete column on the declaring model.
	if rm, ok := reflect.Zero(sf.Type).Interface().(relationMarker); ok {
		f.Rel = &Relation{Kind: rm.relKind(), targetType: rm.relTarget()}
		if f.Rel.Kind == RelM2M {
			f.Column = ""
			if tag != "" {
				for _, token := range strings.Split(tag, ";") {
					token = strings.TrimSpace(token)
					if token == "" {
						continue
					}
					if err := applyM2MTagOption(f, sf.Name, token); err != nil {
						return nil, false, err
					}
				}
			}
			if f.Rel.throughFieldsSet && f.Rel.ThroughName == "" {
				return nil, false, fmt.Errorf("orm: field %s: Cannot specify through_fields without a through model", sf.Name) //nolint:revive,staticcheck // Django's message
			}
			return f, true, nil
		}
		f.Kind = KindInt
		f.Column = naming.SnakeCase(sf.Name) + "_id"
		if f.Rel.Kind == RelO2O {
			f.Unique = true
		}
		if tag != "" {
			for _, token := range strings.Split(tag, ";") {
				token = strings.TrimSpace(token)
				if token == "" {
					continue
				}
				if err := applyRelationTagOption(f, sf.Name, token); err != nil {
					return nil, false, err
				}
			}
		}
		if f.Rel.targetType == nil && f.Rel.To == "" {
			return nil, false, fmt.Errorf("orm: field %s: an orm.AnyFK needs the tag to=", sf.Name)
		}
		// ON DELETE SET NULL requires a nullable column, as Django enforces.
		if f.Rel.OnDelete == OnDeleteSetNull && !f.Null {
			return nil, false, fmt.Errorf("orm: field %s: on_delete=set_null requires null", sf.Name)
		}
		f.Rel.Column = f.Column
		return f, true, nil
	}

	if err := inferFieldKind(f, sf.Type, sf.Name, tag); err != nil {
		return nil, false, err
	}

	// Step 3: apply orm tag options.
	if tag != "" {
		for _, token := range strings.Split(tag, ";") {
			token = strings.TrimSpace(token)
			if token == "" {
				continue
			}
			if err := applyTagOption(f, sf.Name, token); err != nil {
				return nil, false, err
			}
		}
	}
	if err := validateFieldOptions(f, sf.Name); err != nil {
		return nil, false, err
	}

	// auto_now, auto_now_add and a default are mutually exclusive, as
	// Django's check reports (fields.E160).
	if f.AutoNow && (f.AutoNowAdd || f.HasDefault) || f.AutoNowAdd && f.HasDefault {
		return nil, false, fmt.Errorf("orm: field %s: %s", sf.Name, autoNowDefaultMessage)
	}
	// Django marks auto-stamped fields editable=False (and blank=True): the ORM
	// owns their value, so a form must neither show nor require them.
	if f.AutoNow || f.AutoNowAdd {
		f.Editable = false
		f.Blank = true
	}
	if f.generatedTag {
		if err := checkGeneratedTag(f, sf.Name, tag); err != nil {
			return nil, false, err
		}
		f.Editable = false
		f.Blank = true
	}
	// The field of type OrderWrt is the _order field, which is not editable,
	// as Django's OrderWrt.
	if sf.Type == orderWrtType {
		f.Attr = "_order"
		if !f.dbColumn {
			f.Column = "_order"
		}
		f.Editable = false
		f.orderWrt = true
	}

	return f, true, nil
}

// checkGeneratedTag refuses the options of the tag of a generated field
// that Django's GeneratedField refuses with a ValueError: an editable
// field, a default and a database default. A generated field cannot be an
// auto field either.
func checkGeneratedTag(f *Field, fieldName, tag string) error {
	for token := range strings.SplitSeq(tag, ";") {
		if strings.TrimSpace(token) == "editable=true" {
			return fmt.Errorf("orm: field %s: GeneratedField cannot be editable.", fieldName) //nolint:revive,staticcheck // Django's message
		}
	}
	switch {
	case f.HasDefault || f.AutoNow || f.AutoNowAdd:
		return fmt.Errorf("orm: field %s: GeneratedField cannot have a default.", fieldName) //nolint:revive,staticcheck // Django's message
	case f.DBDefault != nil:
		return fmt.Errorf("orm: field %s: GeneratedField cannot have a database default.", fieldName) //nolint:revive,staticcheck // Django's message
	case f.Kind == KindAuto || f.PrimaryKey:
		return fmt.Errorf("orm: field %s: a generated field cannot be the primary key", fieldName)
	}
	return nil
}

// applyCommonTagOption applies a tag token that is valid on both scalar and
// relation fields. It reports whether it recognized the token.
func applyCommonTagOption(f *Field, fieldName, token string) (bool, error) {
	switch {
	case token == "null", token == "null=true":
		f.Null = true
	case token == "null=false":
		f.Null = false
	case token == "unique":
		f.Unique = true
	case token == "blank":
		f.Blank = true
	case token == "index":
		f.DBIndex = true
	case token == "editable=false":
		f.Editable = false
	case token == "editable=true":
		f.Editable = true
	case strings.HasPrefix(token, "editable="):
		return true, fmt.Errorf("orm: field %s: invalid %q: editable must be true or false", fieldName, token)
	case strings.HasPrefix(token, "verbose_name="):
		f.VerboseName = token[len("verbose_name="):]
	case strings.HasPrefix(token, "help_text="):
		f.HelpText = token[len("help_text="):]
	case strings.HasPrefix(token, "db_comment="):
		f.DBComment = token[len("db_comment="):]
	case strings.HasPrefix(token, "db_tablespace="):
		return true, applyDBTablespaceTag(f, fieldName, token)
	case strings.HasPrefix(token, "unique_for_date="), strings.HasPrefix(token, "unique_for_year="),
		strings.HasPrefix(token, "unique_for_month="):
		option, name, _ := strings.Cut(token, "=")
		if name == "" {
			return true, fmt.Errorf("orm: field %s: %s must name a date field", fieldName, option)
		}
		switch option {
		case "unique_for_date":
			f.UniqueForDate = name
		case "unique_for_year":
			f.UniqueForYear = name
		default:
			f.UniqueForMonth = name
		}
	case strings.HasPrefix(token, "column="):
		name := token[len("column="):]
		if name == "" {
			return true, fmt.Errorf("orm: field %s: column name must not be empty", fieldName)
		}
		f.Column = name
		f.dbColumn = true
	default:
		return false, nil
	}
	return true, nil
}

// applyTagOption applies a single parsed tag token to the field.
func applyTagOption(f *Field, fieldName, token string) error {
	if handled, err := applyCommonTagOption(f, fieldName, token); handled || err != nil {
		return err
	}
	if handled, err := applyKindTagOption(f, fieldName, token); handled || err != nil {
		return err
	}
	switch {
	case token == "pk":
		f.PrimaryKey = true
	case token == "max_length=none":
		// Django's max_length=None: a CharField without a length limit.
		f.MaxLength = 0
	case strings.HasPrefix(token, "max_length="):
		raw := token[len("max_length="):]
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return fmt.Errorf("orm: field %s: invalid max_length %q: must be a positive integer", fieldName, raw)
		}
		f.MaxLength = n
	case strings.HasPrefix(token, "db_collation="):
		name := token[len("db_collation="):]
		if name == "" {
			return fmt.Errorf("orm: field %s: db_collation must name a collation", fieldName)
		}
		f.DBCollation = name
	case strings.HasPrefix(token, "db_type="):
		typ := token[len("db_type="):]
		if typ == "" {
			return fmt.Errorf("orm: field %s: db_type must name a column type", fieldName)
		}
		f.DBType = typ
	case token == "auto_now_add":
		if !isTemporalAutoKind(f.Kind) {
			return fmt.Errorf("orm: field %s: auto_now_add is only valid for date/time fields", fieldName)
		}
		f.AutoNowAdd = true
	case token == "auto_now":
		if !isTemporalAutoKind(f.Kind) {
			return fmt.Errorf("orm: field %s: auto_now is only valid for date/time fields", fieldName)
		}
		f.AutoNow = true
	case strings.HasPrefix(token, "default="):
		val, err := parseDefault(f.Kind, token[len("default="):])
		if err != nil {
			return fmt.Errorf("orm: field %s: %w", fieldName, err)
		}
		f.HasDefault = true
		f.Default = val
	case strings.HasPrefix(token, "db_default="):
		val, err := parseDBDefault(f.Kind, token[len("db_default="):])
		if err != nil {
			return fmt.Errorf("orm: field %s: %w", fieldName, err)
		}
		e := Value(val)
		f.DBDefault = &e
	case strings.HasPrefix(token, "generated="):
		switch token[len("generated="):] {
		case "stored":
			f.DBPersist = true
		case "virtual":
			f.DBPersist = false
		default:
			return fmt.Errorf("orm: field %s: GeneratedField.db_persist must be True or False.", fieldName) //nolint:revive,staticcheck // Django's message
		}
		f.generatedTag = true
	default:
		return fmt.Errorf("orm: field %s: unknown tag option %q", fieldName, token)
	}
	return nil
}

// parseDefault parses a default= tag value into a Go value typed by the field's
// Kind: int64 for KindInt, bool for KindBool, and the raw string verbatim for
// KindChar/KindText (an empty string is a legal default). It rejects default= on
// datetime fields, whose Django defaults are callables a tag cannot express.
func parseDefault(kind Kind, raw string) (any, error) {
	switch kind {
	case KindInt:
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid default %q: must be an integer", raw)
		}
		return n, nil
	case KindBool:
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return nil, fmt.Errorf("invalid default %q: must be true or false", raw)
		}
	case KindChar, KindText:
		return raw, nil
	case KindDateTime:
		return nil, fmt.Errorf("default= is not supported for datetime fields; use auto_now_add")
	default:
		return parseKindDefault(kind, raw)
	}
}

// parseDBDefault parses a db_default= tag value like a default= one. A tag
// cannot give the database default of a datetime field or a fresh UUID;
// Meta.DBDefault gives those, such as Now().
func parseDBDefault(kind Kind, raw string) (any, error) {
	if kind == KindDateTime {
		return nil, errors.New("db_default= is not supported for datetime fields; use Meta.DBDefault")
	}
	v, err := parseDefault(kind, raw)
	if err != nil {
		return nil, err
	}
	if v == DefaultUUID4 {
		return nil, fmt.Errorf("invalid db_default %q: use Meta.DBDefault", raw)
	}
	return v, nil
}

// applyRelationTagOption applies a single parsed tag token to a relation field.
// A relation field accepts the common options (null, unique, blank, index,
// editable=, verbose_name=, help_text=, db_comment=, unique_for_date=,
// unique_for_year=, unique_for_month=, column=), on_delete=, db_constraint=, to= (on an
// AnyFK), to_field=, default= (a key of the target, empty for NULL) and
// db_default= (a key of the target) and pk, but rejects scalar-only options
// such as max_length and type=text.
func applyRelationTagOption(f *Field, fieldName, token string) error {
	if handled, err := applyCommonTagOption(f, fieldName, token); handled || err != nil {
		return err
	}
	switch {
	case strings.HasPrefix(token, "on_delete="):
		raw := token[len("on_delete="):]
		if inner, ok := strings.CutPrefix(raw, "set("); ok && strings.HasSuffix(inner, ")") {
			f.Rel.OnDelete = OnDeleteSet
			f.Rel.hasSetValue = true
			f.Rel.setRaw = strings.TrimSuffix(inner, ")")
			return nil
		}
		od, err := ParseOnDelete(raw)
		if err != nil {
			return fmt.Errorf("orm: field %s: %w", fieldName, err)
		}
		f.Rel.OnDelete = od
	case strings.HasPrefix(token, "default="):
		f.HasDefault = true
		f.defaultRaw = token[len("default="):]
	case strings.HasPrefix(token, "db_default="):
		f.hasDBDefaultRaw = true
		f.dbDefaultRaw = token[len("db_default="):]
	case strings.HasPrefix(token, "db_constraint="):
		return applyDBConstraintTag(f, fieldName, token)
	case strings.HasPrefix(token, "to="):
		if f.Rel.targetType != nil {
			return fmt.Errorf("orm: field %s: to= is only valid on an orm.AnyFK", fieldName)
		}
		f.Rel.To = token[len("to="):]
	case strings.HasPrefix(token, "to_field="):
		name := token[len("to_field="):]
		if name == "" {
			return fmt.Errorf("orm: field %s: to_field must not be empty", fieldName)
		}
		f.Rel.ToField = name
	case strings.HasPrefix(token, "related_name="):
		rn := token[len("related_name="):]
		if rn == "" {
			return fmt.Errorf("orm: field %s: related_name must not be empty", fieldName)
		}
		f.Rel.RelatedName = rn
	case strings.HasPrefix(token, "related_query_name="):
		rqn := token[len("related_query_name="):]
		if rqn == "" {
			return fmt.Errorf("orm: field %s: related_query_name must not be empty", fieldName)
		}
		f.Rel.RelatedQueryName = rqn
	case token == "pk":
		f.PrimaryKey = true
	case token == "type=text" || strings.HasPrefix(token, "max_length="),
		token == "auto_now", token == "auto_now_add", strings.HasPrefix(token, "db_collation="),
		strings.HasPrefix(token, "db_type="):
		return fmt.Errorf("orm: field %s: %q is not valid on a relation field", fieldName, token)
	default:
		return fmt.Errorf("orm: field %s: unknown tag option %q", fieldName, token)
	}
	return nil
}

// applyDBTablespaceTag applies the token db_tablespace=<name> to f.
func applyDBTablespaceTag(f *Field, fieldName, token string) error {
	name := token[len("db_tablespace="):]
	if name == "" {
		return fmt.Errorf("orm: field %s: db_tablespace must name a tablespace", fieldName)
	}
	f.DBTablespace = name
	return nil
}

// applyDBConstraintTag applies the token db_constraint=true or
// db_constraint=false to the relation of f.
func applyDBConstraintTag(f *Field, fieldName, token string) error {
	switch token[len("db_constraint="):] {
	case "true":
		f.Rel.NoDBConstraint = false
	case "false":
		f.Rel.NoDBConstraint = true
	default:
		return fmt.Errorf("orm: field %s: invalid %q: db_constraint must be true or false", fieldName, token)
	}
	return nil
}

// GoType returns the Go type of the struct field of f, or nil for a field
// that no struct field declares, such as a field of an auto-created
// many-to-many table.
func (f *Field) GoType() reflect.Type { return f.goType }
