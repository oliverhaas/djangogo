package orm

import (
	"context"

	"github.com/oliverhaas/djangogo/files"
)

// Index declares a model-level database index in Meta.Indexes, the analog of
// Django's models.Index. Name is optional for an index on fields: when
// omitted, the registry derives Django's default 30-character name from the
// table and columns. An index with Expressions, Condition, Include or
// OpClasses needs a Name, as in Django.
type Index struct {
	// Name is the database index name. Leave empty for Django's default name.
	// "%(app_label)s" and "%(class)s" are replaced by the lowercased app label
	// and model name when the model is registered, as for an index that an
	// abstract base declares.
	Name string
	// Fields lists the fields the index covers, in order. Entries accept Go
	// struct names, attribute names, or column names, with an optional leading
	// "-" for descending order.
	Fields []string
	// Expressions lists the expressions the index covers in place of Fields,
	// Django's Index(*expressions), such as orm.Lower("title") or
	// orm.F("height").Mul(orm.F("weight")), and orm.OrderBy(e.Desc()) for a
	// descending one. They refer to fields of the model's own table only.
	Expressions []Expr
	// Condition makes the index partial: it covers the rows that match the
	// condition only, Django's condition. It refers to fields of the model's
	// own table only.
	Condition Cond
	// Include lists the fields that a covering index stores without
	// indexing them, Django's include. PostgreSQL writes them in INCLUDE;
	// SQLite has no covering indexes and leaves them out.
	Include []string
	// OpClasses names the PostgreSQL operator class of each entry of Fields,
	// such as "varchar_pattern_ops", Django's opclasses. Other databases
	// leave them out.
	OpClasses []string
	// DBTablespace is the tablespace of the index, Django's db_tablespace.
	// Empty is the tablespace of the only field of the index, the default
	// index tablespace of the registry, or the tablespace of the table of
	// the model, in that order. A database without Features.Tablespaces
	// ignores it.
	DBTablespace string
}

// ValueFunc computes a value of a field when it is needed: a default of
// Meta.DefaultFunc or the value of Meta.OnDeleteSet. ctx is the context of
// the save or the delete, which carries its transaction, so a query run
// with ctx sees and joins it. An error stops the save or the delete. A form
// calls it with context.Background to show the initial value of a field.
type ValueFunc func(ctx context.Context) (any, error)

// Meta is the optional per-model configuration hook (the analog of Django's Meta).
type Meta struct {
	// Table overrides the default table name (Django's db_table).
	Table string
	// Unmanaged leaves the table of the model to the database (Django's
	// Meta.managed=False): migrations, the creation of the test tables and
	// flush do not create, change, drop or empty it, and the model can share
	// its table with another model, such as a model that reads a subset of
	// the columns of a managed one. Migrations record the model all the same,
	// for the relations of other models to it. The join table of a
	// many-to-many field between two unmanaged models is left alone as
	// well; the one between a managed and an unmanaged model is not.
	Unmanaged bool
	// TableComment is the comment of the table (Django's
	// Meta.db_table_comment). A database with Features.Comments, such as
	// PostgreSQL, stores it with COMMENT ON TABLE; SQLite has no comments.
	TableComment string
	// DBTablespace is the tablespace of the table of the model, of the
	// indexes of its unique columns and, without Settings'
	// DefaultIndexTablespace, of its other indexes (Django's
	// Meta.db_tablespace). Empty is the default tablespace of the registry,
	// see Registry.SetDefaultTablespaces. A database without
	// Features.Tablespaces, such as SQLite, ignores it.
	DBTablespace string
	// RequiredDBFeatures are the features that a database needs for the
	// table of the model (Django's Meta.required_db_features). A database
	// that lacks one of them gets no table from migrate, migrations or the
	// creation of the test tables, and the checks do not warn about the
	// options of the model that need these features.
	RequiredDBFeatures []Feature
	// RequiredDBVendor names the only backend that gets the table of the
	// model, "sqlite" or "postgres" (Django's Meta.required_db_vendor). The
	// checks of generated fields skip the databases of other backends.
	RequiredDBVendor string
	// Ordering sets the default QuerySet ordering (Django's Meta.ordering).
	Ordering []string
	// OrderingExprs sets a default ordering with expressions, in the form
	// QuerySet.OrderBy takes it: keys and expressions such as
	// orm.Lower("name") or orm.F("author").Asc().NullsFirst(). Set it
	// instead of Ordering.
	OrderingExprs []any
	// GetLatestBy names the fields that QuerySet.Earliest and Latest order
	// by when they are called without fields (Django's Meta.get_latest_by).
	// A name with a leading "-" orders descending. A proxy or a child model
	// that does not set it takes the one of the model it embeds.
	GetLatestBy []string
	// OrderWithRespectTo names a field, usually a foreign key, or a private
	// field such as a contenttypes.GenericForeignKey, whose value orders the
	// rows (Django's Meta.order_with_respect_to): the rows with
	// the same value keep the order in which they were created, and
	// GetOrder and SetOrder read and change it. The struct declares the
	// field of type OrderWrt that holds the order, and the rows are ordered
	// by it, so Ordering is not set as well (models.E021):
	//	type Answer struct {
	//		ID       int64
	//		Question orm.FK[Question] `orm:"on_delete=cascade"`
	//		Order    orm.OrderWrt
	//	}
	//	func (Answer) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "question"} }
	OrderWithRespectTo string
	// SelectOnSave makes Save check with a SELECT that the row of an object
	// exists before the UPDATE of the row, and again when the UPDATE
	// reports no row (Django's Meta.select_on_save). Set it for a table
	// whose UPDATE does not report the rows it matched, such as a
	// PostgreSQL table with a BEFORE UPDATE trigger that returns NULL. A
	// forced update (ForceUpdate or UpdateFields) does not check. A proxy
	// or a child model does not take it from the model it embeds.
	SelectOnSave bool
	// UniqueTogether declares sets of fields that must be unique together
	// (Django's Meta.unique_together).
	UniqueTogether [][]string
	// Indexes declares model-level database indexes (Django's Meta.indexes).
	Indexes []Index
	// Constraints declares check and unique constraints (Django's
	// Meta.constraints). The database enforces them, and FullClean reports a
	// violation as a validation error.
	Constraints []Constraint
	// VerboseName overrides the human-readable singular name (Django's
	// Meta.verbose_name).
	VerboseName string
	// VerboseNamePlural overrides the human-readable plural name (Django's
	// Meta.verbose_name_plural).
	VerboseNamePlural string
	// DefaultRelatedName is the related name of every relation of the model
	// without a related_name tag (Django's Meta.default_related_name), and
	// with it the name of the reverse relation in lookups. "%(class)s",
	// "%(model_name)s" and "%(app_label)s" are replaced by the lowercased
	// model name and app label, so an abstract model gives each child a
	// name of its own.
	DefaultRelatedName string
	// Choices declares per-field choices keyed by Go struct field name,
	// attribute name, or column name (Django's Field(choices=...)).
	Choices map[string][]Choice
	// ChoicesFunc declares per-field dynamic choice providers evaluated on
	// demand (Django's Field(choices=callable)).
	ChoicesFunc map[string]func() []Choice
	// Validators declares per-field custom validators keyed by Go struct field
	// name, attribute name, or column name (Django's Field(validators=[...])).
	Validators map[string][]Validator
	// ErrorMessages declares per-field error message overrides keyed by field
	// name then error code (Django's Field(error_messages={...})).
	ErrorMessages map[string]map[string]string
	// LimitChoicesTo declares per-relation conditions keyed like Choices
	// (Django's ForeignKey(limit_choices_to=...)): only the rows of the
	// related model that match are choices of the field. The form fields and
	// the admin offer only those rows, and FullClean rejects a foreign key to
	// any other row.
	LimitChoicesTo map[string]Cond
	// LimitChoicesToFunc declares per-relation conditions that a function
	// returns each time they apply (Django's limit_choices_to=callable).
	LimitChoicesToFunc map[string]func() Cond
	// DefaultFunc declares per-field defaults that a function returns each
	// time one applies, keyed like Choices (Django's Field(default=callable)).
	// A new object that Create or BulkCreate saves gets it for a field that
	// holds its zero value. For a relation the function returns a primary key
	// of the target or a pointer to an object of it. A many-to-many field
	// takes a list of primary keys, which only its form field reads, as the
	// initial value. A field with a default= tag cannot have one. See
	// ValueFunc for the context.
	DefaultFunc map[string]ValueFunc
	// DBDefault declares per-field database defaults, keyed like Choices
	// (Django's Field(db_default=expression)): an expression that the
	// database evaluates for a new row, such as Now() or Pi().Add(4.5). It
	// reads no field; see Expr.AllowedDefault. A field with a db_default=
	// tag cannot have one.
	DBDefault map[string]Expr
	// Generated declares the expressions of generated fields, keyed like
	// Choices (Django's GeneratedField(expression=...)): the database
	// computes the column from the other fields of the row, such as
	// F("A").Add(F("B")). The field takes the tag generated=stored or
	// generated=virtual, Django's db_persist, and no default. The
	// expression reads only fields of the table of the model.
	Generated map[string]Expr
	// OnDeleteSet declares the value that the delete of a target row gives a
	// foreign key tagged on_delete=set, Django's on_delete=SET(callable): a
	// primary key of the target or a pointer to an object of it, nil for
	// NULL. The delete calls the function only when rows refer to the
	// deleted ones. See ValueFunc for the context.
	OnDeleteSet map[string]ValueFunc
	// UploadTo declares per-file-field functions that name new files, keyed
	// like Choices (Django's FileField(upload_to=callable)). One replaces
	// the upload_to= tag of its field.
	UploadTo map[string]UploadToFunc
	// Storage declares per-file-field storages, keyed like Choices
	// (Django's FileField(storage=...)). One replaces the storage= tag of
	// its field.
	Storage map[string]files.Storage
	// Path declares per-file-path-field functions that return the
	// directory whose entries the field offers, keyed like Choices
	// (Django's FilePathField(path=callable)). One replaces the path= tag
	// of its field.
	Path map[string]func() string
	// Managers declares the managers of the model in order, Django's manager
	// attributes. The first is the default manager unless DefaultManager
	// names another. Each is a Manager of the model.
	Managers []AnyManager
	// DefaultManager names the default manager in Managers (Django's
	// Meta.default_manager_name).
	DefaultManager string
	// BaseManager names the base manager in Managers (Django's
	// Meta.base_manager_name). Without it the base manager is a plain
	// manager. Django advises against a base manager that filters rows.
	BaseManager string
	// Proxy makes the model a proxy model (Django's Meta.proxy): the struct
	// embeds the struct of one registered model and declares no fields of
	// its own, and the model reads and writes the table of that model:
	//	type MyPerson struct{ Person }
	//	func (MyPerson) Meta() orm.Meta { return orm.Meta{Proxy: true} }
	// Register the embedded model first. A proxy model has managers, an
	// ordering, verbose names, signals and methods of its own. It takes the
	// managers of the embedded model whose names Managers does not use,
	// after those of Managers, and its ordering when Ordering and
	// OrderingExprs are empty. Table, UniqueTogether, Indexes, Constraints
	// and the options of fields belong to the concrete model.
	Proxy bool
	// Abstract makes the struct an abstract base model (Django's
	// Meta.abstract): it is not a model of its own, and a model struct that
	// embeds it gets its fields:
	//	type CommonInfo struct {
	//		Name string `orm:"max_length=50"`
	//		Age  int    `orm:"type=positive_int"`
	//	}
	//	func (CommonInfo) Meta() orm.Meta {
	//		return orm.Meta{Abstract: true, Ordering: []string{"name"}}
	//	}
	//	type Worker struct {
	//		ID int64
	//		CommonInfo
	//		Job string `orm:"max_length=50"`
	//	}
	// The struct must declare the Meta method itself, so an abstract base
	// that embeds another one declares Abstract again. A model that declares
	// no Meta method gets the Meta of its abstract base through Go's method
	// promotion, without Abstract. A model that declares one gets only the
	// options of the fields of the base (Choices, ChoicesFunc, Validators,
	// ErrorMessages, LimitChoicesTo, LimitChoicesToFunc, DefaultFunc,
	// DBDefault, Generated, OnDeleteSet, UploadTo, Storage and Path); to
	// extend the
	// Meta of the base, start from it and clear Abstract:
	//	m := CommonInfo{}.Meta()
	//	m.Abstract = false
	// A field of the model replaces the field of the same Go name of an
	// embedded base, by Go's rules: the field nearest to the model struct
	// wins, and of two at the same depth the first one wins. A field tagged
	// orm:"-" or a method of the model struct removes the field of a base.
	// "%(class)s", "%(model_name)s" and "%(app_label)s" in the related_name
	// and related_query_name of a relation are replaced by the lowercase
	// name and app label of the model, so that each model of a base gets
	// reverse relations of its own.
	Abstract bool
	// Swappable names the setting that can replace the model with another
	// one (Django's Meta.swappable), such as "AUTH_USER_MODEL" of the user
	// model of the auth app. Registry.Swap gives the setting its value.
	Swappable string
}

// withMeta is implemented by models that customize their Meta.
type withMeta interface {
	Meta() Meta
}

// Choice is one (value, label) option or optgroup for a choices-constrained
// field, the analog of one entry in Django's choices=[(value, label), ...] or
// choices=[("Group", [(value, label), ...])].
type Choice struct {
	Value string
	Label string
	// Group holds nested choices when this entry is an optgroup heading.
	// When non-empty, Label is the group name and Value is ignored.
	Group []Choice
	// Raw holds the typed choice value (such as int, Decimal, Date, bool, or
	// UUID) when constructed via ChoiceOf. When nil, Value is used.
	Raw any
}

// withChoices is implemented by models that declare per-field choices. The map
// key is the Go struct field name (e.g. "Status"); the value is that field's
// allowed options. It is the analog of declaring choices= on a Django field.
type withChoices interface {
	Choices() map[string][]Choice
}
