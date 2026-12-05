package checks

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// lookupSep separates the parts of a field lookup in a filter
// ("author__name"), so no field or model name may contain it.
const lookupSep = "__"

// checkModels is the check tagged models: it reads the metadata of the model
// registry and reports what Django's Model.check, Field.check and
// check_all_models report, with Django's ids and texts.
//
// Context.Apps limits the check to the models of those app labels; empty
// selects every model. A message about a field carries the text
// "<app>.<Model>.<attr>" as its object, one about a model the *orm.Model, and
// one about a table the table name.
//
// The registry refuses several of the states at registration (two models with
// one table, two fields with one column, a max_length that is not positive,
// on_delete=set_null on a field that is not nullable). Their checks read the
// exported metadata all the same, which holds whatever its owner set.
func checkModels(ctx *Context) []Message {
	if ctx.Models == nil {
		return nil
	}
	var messages []Message
	dbs := checkDatabases(ctx)
	// tables lists the tables in the order of their first model, which keeps
	// the order of the messages stable.
	var tables []string
	users := make(map[string][]string)
	indexes, constraints := newNameUsers(), newNameUsers()
	for _, m := range ctx.Models.Models() {
		if len(ctx.Apps) > 0 && !slices.Contains(ctx.Apps, m.App()) {
			continue
		}
		if m.Proxy() {
			// A proxy model shares the table of its concrete model and has no
			// fields of its own, Django's empty local_fields.
			messages = append(messages, checkModelName(m)...)
			messages = append(messages, checkTableComment(m, dbs)...)
			continue
		}
		if m.Managed() {
			table := m.Table()
			if _, seen := users[table]; !seen {
				tables = append(tables, table)
			}
			users[table] = append(users[table], m.Label())
		}
		for _, idx := range m.Indexes() {
			indexes.add(idx.Name, m.Label())
		}
		for _, c := range m.Constraints() {
			constraints.add(c.ConstraintName(), m.Label())
		}
		messages = append(messages, checkModel(ctx.Models, m, dbs)...)
	}
	// Django's check_all_models reads get_models, which leaves the swapped
	// models out; the value of their setting is checked here, as their
	// Model.check does.
	for _, m := range ctx.Models.SwappedModels() {
		if len(ctx.Apps) == 0 || slices.Contains(ctx.Apps, m.App()) {
			messages = append(messages, checkSwappable(ctx.Models, m)...)
		}
	}
	for _, table := range tables {
		labels := users[table]
		if len(labels) < 2 {
			continue
		}
		list := strings.Join(labels, ", ")
		msg := fmt.Sprintf("db_table '%s' is used by multiple models: %s.", table, list)
		if dbs.routers {
			messages = append(messages, Warning(msg,
				Hint(fmt.Sprintf("You have configured settings.DATABASE_ROUTERS. Verify that %s are correctly routed to separate databases.", list)), //nolint:revive,staticcheck // The texts are Django's messages.
				Obj(table),
				ID("models.W035"),
			))
		} else {
			messages = append(messages, Error(msg, Obj(table), ID("models.E028")))
		}
	}
	messages = append(messages, indexes.clashes("index", "models.E030")...)
	messages = append(messages, constraints.clashes("constraint", "models.E032")...)
	return messages
}

// nameUsers records the models that use each index or constraint name, in
// the order of the first use of each name.
type nameUsers struct {
	names  []string
	labels map[string][]string
}

// newNameUsers returns an empty nameUsers.
func newNameUsers() *nameUsers { return &nameUsers{labels: make(map[string][]string)} }

// add records that the model with label uses name.
func (u *nameUsers) add(name, label string) {
	if _, seen := u.labels[name]; !seen {
		u.names = append(u.names, name)
	}
	u.labels[name] = append(u.labels[name], label)
}

// clashes reports each name of kind that several models use, Django's
// models.E030 and models.E032 of check_all_models, with the sorted labels
// of the models. The registry refuses a model that uses a name twice,
// Django's models.E029 and models.E031.
func (u *nameUsers) clashes(kind, id string) []Message {
	var messages []Message
	for _, name := range u.names {
		labels := u.labels[name]
		if len(labels) < 2 {
			continue
		}
		slices.Sort(labels)
		msg := fmt.Sprintf("%s name '%s' is not unique among models: %s.", kind, name, strings.Join(slices.Compact(labels), ", "))
		messages = append(messages, Error(msg, ID(id)))
	}
	return messages
}

// checkSwappable reports a value of the setting of Meta.Swappable of the
// swapped model m that is not a model label (models.E001) or that names no
// registered model (models.E002), as Django's Model._check_swappable does.
func checkSwappable(reg *orm.Registry, m *orm.Model) []Message {
	_, err := reg.GetModel(m.Swapped())
	switch {
	case errors.Is(err, orm.ErrInvalidLabel):
		return []Message{Error(
			fmt.Sprintf("'%s' is not of the form 'app_label.app_name'.", m.Swappable()),
			ID("models.E001"),
		)}
	case errors.Is(err, orm.ErrModelNotFound):
		return []Message{Error(
			fmt.Sprintf("'%s' references '%s', which has not been installed, or is abstract.", m.Swappable(), m.Swapped()),
			ID("models.E002"),
		)}
	}
	return nil
}

// checkModel returns the messages of one model in the order of Django's
// Model.check: the fields, the many-to-many relationships, the long column
// names, the id field, the field names, the model name, the columns, the
// indexes, the ordering, the constraints, the table comment. As in Django, a clash
// of names hides the clashes of columns that follow from it. dbs holds the
// databases of the run.
func checkModel(reg *orm.Registry, m *orm.Model, dbs checkDBs) []Message {
	var messages []Message
	// Django checks the local fields and then the local many-to-many
	// fields: the parent model checks the fields a model inherits from it.
	for _, f := range m.LocalFields() {
		messages = append(messages, checkField(reg, m, f, dbs)...)
	}
	for _, f := range m.ManyToMany() {
		if f.InheritedFrom() == nil {
			messages = append(messages, checkField(reg, m, f, dbs)...)
			messages = append(messages, checkM2MTableUniqueness(reg, m, f, dbs.routers)...)
		}
	}
	messages = append(messages, checkM2MThroughSameRelationship(m)...)
	messages = append(messages, checkLongColumnNames(m, dbs)...)
	clashes := append(checkIDField(m), checkFieldNameClashes(m)...)
	clashes = append(clashes, checkModelName(m)...)
	messages = append(messages, clashes...)
	if len(clashes) == 0 {
		messages = append(messages, checkColumnClashes(m)...)
	}
	messages = append(messages, checkIndexes(m, dbs)...)
	messages = append(messages, checkOrdering(m)...)
	messages = append(messages, checkConstraints(m, dbs)...)
	return append(messages, checkTableComment(m, dbs)...)
}

// checkTableComment reports a table comment (Meta.TableComment) once for
// each SQLite database of dbs that holds the table of m, as Django's
// Model._check_db_table_comment does (models.W046): SQLite has no comments.
// A model whose Meta.RequiredDBFeatures names orm.FeatureComments gets no
// table on SQLite, so it gets no warning.
func checkTableComment(m *orm.Model, dbs checkDBs) []Message {
	if m.TableComment() == "" || m.RequiresDBFeature(orm.FeatureComments) {
		return nil
	}
	var messages []Message
	for _, alias := range dbs.sqlite {
		if dbs.router.AllowMigrateModel(alias, m) {
			messages = append(messages, Warning(
				"SQLite does not support comments on tables (db_table_comment).",
				Obj(m),
				ID("models.W046"),
			))
		}
	}
	return messages
}

// checkDBs holds the aliases of the SQLite and the PostgreSQL databases a
// run checks, with the router that decides which tables they hold. routers
// reports whether the settings name database routers, which can keep two
// models with one table on separate databases.
type checkDBs struct {
	sqlite   []string
	postgres []string
	router   *orm.ConnectionRouter
	routers  bool
}

// checkDatabases returns the databases of ctx.Databases by their driver in
// ctx.Settings. Without settings, it returns none.
func checkDatabases(ctx *Context) checkDBs {
	if ctx.Settings == nil {
		return checkDBs{}
	}
	dbs := checkDBs{routers: len(ctx.Settings.DatabaseRouters) > 0}
	if len(ctx.Databases) == 0 {
		return dbs
	}
	for _, alias := range ctx.Databases {
		db, ok := ctx.Settings.Databases[alias]
		if alias == conf.DefaultDatabaseAlias {
			db, ok = ctx.Settings.DefaultDatabase(), true
		}
		if !ok {
			continue
		}
		switch driver, _ := conf.NormalizeDriver(db.Driver); driver {
		case conf.DriverSQLite:
			dbs.sqlite = append(dbs.sqlite, alias)
		case conf.DriverPostgres:
			dbs.postgres = append(dbs.postgres, alias)
		}
	}
	// A router that the settings cannot build allows every table, as no
	// router does; the database checks report the routers.
	dbs.router, _ = orm.NewConnectionRouter(ctx.Settings.DatabaseRouters...)
	return dbs
}

// maxPostgresNameLength is the length limit of a PostgreSQL name, Django's
// max_name_length of its PostgreSQL backend. SQLite has no limit.
const maxPostgresNameLength = 63

// checkLongColumnNames reports, for the first PostgreSQL database of dbs that
// holds the table of m, a local field whose column the registry derived from
// its name and that is longer than the limit of PostgreSQL (models.E018), and
// such a column of the through model of a local many-to-many field
// (models.E019), as Django's Model._check_long_column_names does. Django runs
// it only with databases.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func checkLongColumnNames(m *orm.Model, dbs checkDBs) []Message {
	i := slices.IndexFunc(dbs.postgres, func(alias string) bool { return dbs.router.AllowMigrateModel(alias, m) })
	if i < 0 {
		return nil
	}
	alias := dbs.postgres[i]
	tooLong := func(f *orm.Field) bool {
		return !f.HasDBColumn() && utf8.RuneCountInString(f.Column) > maxPostgresNameLength
	}
	var messages []Message
	for _, f := range m.LocalFields() {
		if tooLong(f) {
			messages = append(messages, Error(
				fmt.Sprintf(`Autogenerated column name too long for field "%s". Maximum length is "%d" for database "%s".`,
					f.Column, maxPostgresNameLength, alias),
				Hint("Set the column name manually using 'db_column'."),
				Obj(m),
				ID("models.E018"),
			))
		}
	}
	for _, f := range m.ManyToMany() {
		if f.InheritedFrom() != nil || f.Rel == nil || f.Rel.Through == nil {
			continue
		}
		for _, tf := range f.Rel.Through.LocalFields() {
			if tooLong(tf) {
				messages = append(messages, Error(
					fmt.Sprintf(`Autogenerated column name too long for M2M field "%s". Maximum length is "%d" for database "%s".`,
						tf.Column, maxPostgresNameLength, alias),
					Hint("Use 'through' to create a separate model for M2M and then set column_name using 'db_column'."),
					Obj(m),
					ID("models.E019"),
				))
			}
		}
	}
	return messages
}

// maxIndexNameLength is the length limit of an index name, Django's
// Index.max_name_length.
const maxIndexNameLength = 30

// checkIndexes reports, for each index of m, a name that starts with an
// underscore or a digit (models.E033) or is longer than 30 characters
// (models.E034), and, for each SQLite database of dbs that holds the table of
// m, an index with non-key columns, which SQLite ignores (models.W040), as
// Django's Index.check does. A model that requires
// orm.FeatureCoveringIndexes gets no models.W040.
//
// Django checks the indexes only with databases, once for each; the names
// are wrong on every database, so their checks run once, always. The
// registry refuses an index on a field that m lacks, on a many-to-many field
// or on a field of a parent model (models.E012, E013 and E016). Both
// backends create partial indexes and indexes on expressions, so models.W037
// and models.W043 never fire.
func checkIndexes(m *orm.Model, dbs checkDBs) []Message {
	var messages []Message
	for _, idx := range m.Indexes() {
		if r, _ := utf8.DecodeRuneInString(idx.Name); r == '_' || unicode.IsDigit(r) {
			messages = append(messages, Error(
				fmt.Sprintf("The index name '%s' cannot start with an underscore or a number.", idx.Name),
				Obj(m),
				ID("models.E033"),
			))
		}
		if utf8.RuneCountInString(idx.Name) > maxIndexNameLength {
			messages = append(messages, Error(
				fmt.Sprintf("The index name '%s' cannot be longer than %d characters.", idx.Name, maxIndexNameLength),
				Obj(m),
				ID("models.E034"),
			))
		}
		if len(idx.Include) == 0 || m.RequiresDBFeature(orm.FeatureCoveringIndexes) {
			continue
		}
		for _, alias := range dbs.sqlite {
			if dbs.router.AllowMigrateModel(alias, m) {
				messages = append(messages, Warning(
					"SQLite does not support indexes with non-key columns.",
					Hint("Non-key columns will be ignored. Silence this warning if you don't care about it."),
					Obj(m),
					ID("models.W040"),
				))
			}
		}
	}
	return messages
}

// checkOrdering reports each key of Meta.Ordering that names no field,
// related field or lookup (models.E015), as Django's Model._check_ordering
// does. A Meta with both an ordering and OrderWithRespectTo gets models.E021
// only, and a model with OrderWithRespectTo alone gets no message.
func checkOrdering(m *orm.Model) []Message {
	if m.OrderingClash() {
		return []Message{Error(
			"'ordering' and 'order_with_respect_to' cannot be used together.",
			Obj(m),
			ID("models.E021"),
		)}
	}
	if m.OrderWithRespectTo() != nil || m.OrderWithRespectToPrivate() != nil {
		return nil
	}
	keys := m.InvalidOrdering()
	messages := make([]Message, 0, len(keys))
	for _, key := range keys {
		messages = append(messages, Error(
			fmt.Sprintf("'ordering' refers to the nonexistent field, related field, or lookup '%s'.", key),
			Obj(m),
			ID("models.E015"),
		))
	}
	return messages
}

// checkField returns the messages of one field in the order of Django's
// Field.check, followed by the checks of its field class: CharField for a
// string field with a length, FileField for a file field, FilePathField
// for a file path field, ForeignKey for a relation, GeneratedField for a
// generated field. dbs holds the databases of the run.
func checkField(reg *orm.Registry, m *orm.Model, f *orm.Field, dbs checkDBs) []Message {
	obj := Obj(m.Label() + "." + f.Attr)
	messages := checkFieldName(f, obj)
	messages = append(messages, checkChoices(f, obj)...)
	messages = append(messages, checkDBDefault(f, obj)...)
	messages = append(messages, checkDBComment(m, f, obj, dbs)...)
	if f.PrimaryKey && f.Null {
		messages = append(messages, Error(
			"Primary keys must not have null=True.",
			Hint("Set null=False on the field, or remove primary_key=True argument."),
			obj,
			ID("fields.E007"),
		))
	}
	messages = append(messages, checkDeprecationDetails(f, obj)...)
	output := checkColumnKind(f, obj)
	if f.Generated != nil {
		output = checkGenerated(m, f, obj, dbs, output)
	}
	messages = append(messages, output...)
	if f.Rel != nil {
		messages = append(messages, checkRelation(reg, m, f, obj)...)
	}
	return messages
}

// checkColumnKind returns the checks of the kind of f and its options, the
// ones that Django's GeneratedField runs on its output_field.
func checkColumnKind(f *orm.Field, obj Option) []Message {
	var messages []Message
	if f.Rel == nil {
		messages = append(messages, checkKindOptions(f, obj)...)
	}
	if f.Kind == orm.KindChar {
		messages = append(messages, checkMaxLength(f, obj)...)
	}
	if f.Kind.IsFile() {
		messages = append(messages, checkFileField(f, obj)...)
	}
	if f.Kind == orm.KindFilePath && !f.AllowFiles && !f.AllowFolders {
		messages = append(messages, Error(
			"FilePathFields must have either 'allow_files' or 'allow_folders' set to True.",
			obj,
			ID("fields.E140"),
		))
	}
	return messages
}

// checkGenerated returns the messages of f, a generated field: a virtual
// generated field on a PostgreSQL database that the routers let the model
// migrate to (fields.E221), then the errors of output, the checks of its
// kind, joined into one error (fields.E223) and its warnings joined into one
// warning (fields.W224), without their hints. Both backends have stored
// generated columns, so neither reports fields.E220 or fields.E222. A model
// that requires orm.FeatureVirtualGeneratedColumns, or whose
// Meta.RequiredDBVendor names another backend, gets no fields.E221.
func checkGenerated(m *orm.Model, f *orm.Field, obj Option, dbs checkDBs, output []Message) []Message {
	var messages []Message
	vendor := m.RequiredDBVendor()
	if !f.DBPersist && !m.RequiresDBFeature(orm.FeatureVirtualGeneratedColumns) &&
		(vendor == "" || vendor == conf.DriverPostgres) {
		for _, alias := range dbs.postgres {
			if dbs.router.AllowMigrateModel(alias, m) {
				messages = append(messages, Error(
					"PostgreSQL does not support non-persisted GeneratedFields.",
					Hint("Set db_persist=True on the field."),
					obj,
					ID("fields.E221"),
				))
			}
		}
	}
	const separator = "\n    "
	var errs, warnings []string
	for _, msg := range output {
		switch msg.Level {
		case LevelError:
			errs = append(errs, msg.Msg+" ("+msg.ID+")")
		case LevelWarning:
			warnings = append(warnings, msg.Msg+" ("+msg.ID+")")
		}
	}
	if len(errs) > 0 {
		messages = append(messages, Error(
			"GeneratedField.output_field has errors:"+separator+strings.Join(errs, separator),
			obj,
			ID("fields.E223"),
		))
	}
	if len(warnings) > 0 {
		messages = append(messages, Warning(
			"GeneratedField.output_field has warnings:"+separator+strings.Join(warnings, separator),
			obj,
			ID("fields.W224"),
		))
	}
	return messages
}

// checkDBComment reports a column comment (the tag db_comment=) once for
// each SQLite database of dbs that holds the table of m, as Django's
// Field._check_db_comment does (fields.W163): SQLite has no comments. A
// model that requires orm.FeatureComments gets no warning.
func checkDBComment(m *orm.Model, f *orm.Field, obj Option, dbs checkDBs) []Message {
	if f.DBComment == "" || m.RequiresDBFeature(orm.FeatureComments) {
		return nil
	}
	var messages []Message
	for _, alias := range dbs.sqlite {
		if dbs.router.AllowMigrateModel(alias, m) {
			messages = append(messages, Warning(
				"SQLite does not support comments on columns (db_comment).",
				obj,
				ID("fields.W163"),
			))
		}
	}
	return messages
}

// checkFieldName reports an attribute name that a filter cannot address: one
// that ends with an underscore (fields.E001), contains the lookup separator
// (fields.E002) or is "pk", the alias of the primary key (fields.E003).
func checkFieldName(f *orm.Field, obj Option) []Message {
	switch {
	case strings.HasSuffix(f.Attr, "_"):
		return []Message{Error("Field names must not end with an underscore.", obj, ID("fields.E001"))}
	case strings.Contains(f.Attr, lookupSep):
		return []Message{Error(fmt.Sprintf("Field names must not contain %q.", lookupSep), obj, ID("fields.E002"))}
	case f.Attr == "pk":
		return []Message{Error("'pk' is a reserved word that cannot be used as a field name.", obj, ID("fields.E003"))}
	}
	return nil
}

// checkChoices reports a named group of choices that holds a group
// (fields.E005) and a choice value that does not fit max_length
// (fields.E009), the values in named groups included. A field without a
// length (MaxLength 0, Django's None) holds any value, and only string
// values count, as in Django.
func checkChoices(f *orm.Field, obj Option) []Message {
	if len(f.Choices) == 0 {
		return nil
	}
	longest := 0
	for _, choice := range f.Choices {
		entries := []orm.Choice{choice}
		if len(choice.Group) > 0 {
			entries = choice.Group
		}
		for _, entry := range entries {
			if len(entry.Group) > 0 {
				return []Message{Error(
					"'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
					obj,
					ID("fields.E005"),
				)}
			}
			if _, isString := entry.Raw.(string); entry.Raw == nil || isString {
				longest = max(longest, utf8.RuneCountInString(entry.Value))
			}
		}
	}
	if f.MaxLength == 0 || longest <= f.MaxLength {
		return nil
	}
	return []Message{Error(
		fmt.Sprintf("'max_length' is too small to fit the longest value in 'choices' (%d characters).", longest),
		obj,
		ID("fields.E009"),
	)}
}

// checkDBDefault reports a database default that reads a field or is no
// database default at all, such as an aggregate (fields.E012). Django runs
// it only with databases; both backends take expression defaults, so it
// runs always.
func checkDBDefault(f *orm.Field, obj Option) []Message {
	if f.DBDefault == nil || f.DBDefault.AllowedDefault() {
		return nil
	}
	text, err := orm.ExprSource(*f.DBDefault, func(v any) (string, error) { return fmt.Sprintf("%#v", v), nil })
	if err != nil {
		text = "The expression"
	}
	return []Message{Error(text+" cannot be used in db_default.", obj, ID("fields.E012"))}
}

// checkMaxLength reports a string field with a negative max_length
// (fields.E121). MaxLength 0 is Django's None, which PostgreSQL and SQLite
// support, so fields.E120 does not apply.
func checkMaxLength(f *orm.Field, obj Option) []Message {
	if f.MaxLength < 0 {
		return []Message{Error("'max_length' must be a positive integer.", obj, ID("fields.E121"))}
	}
	return nil
}

// checkFileField reports a file field that is a primary key (fields.E201)
// and one whose upload_to is an absolute path (fields.E202). A function
// from Meta.UploadTo is not checked.
func checkFileField(f *orm.Field, obj Option) []Message {
	var messages []Message
	class := f.Kind.FieldClassName()
	if f.PrimaryKey {
		messages = append(messages, Error(
			fmt.Sprintf("'primary_key' is not a valid argument for a %s.", class),
			obj,
			ID("fields.E201"),
		))
	}
	if f.UploadToFunc == nil && strings.HasPrefix(f.UploadTo, "/") {
		messages = append(messages, Error(
			fmt.Sprintf("%s's 'upload_to' argument must be a relative path, not an absolute path.", class),
			Hint("Remove the leading slash."),
			obj,
			ID("fields.E202"),
		))
	}
	return messages
}

// checkRelation reports an invalid related name or reverse query name
// (fields.E306, fields.E308, fields.E309), a relation to a model that is not
// registered (fields.E300), a relation to a swapped model (fields.E301),
// reverse names that clash (fields.E302 to fields.E305), a to_field= target
// whose values are not unique (fields.E311), on_delete=set_null on a field
// that is not nullable (fields.E320), on_delete=set_default on a field
// without a default (fields.E321), a unique or primary key foreign key,
// which is a one-to-one field (fields.W342), and a related_name on a
// symmetrical many-to-many field, which has no effect (fields.W345).
func checkRelation(reg *orm.Registry, m *orm.Model, f *orm.Field, obj Option) []Message {
	messages := checkRelatedNames(m, f, obj)
	if name, missing := missingTarget(reg, f); missing {
		messages = append(messages, Error(
			fmt.Sprintf("Field defines a relation with model '%s', which is either not installed, or is abstract.", name),
			obj,
			ID("fields.E300"),
		))
	}
	if target := f.Rel.Target; target != nil && target.Swapped() != "" {
		messages = append(messages, Error(
			fmt.Sprintf("Field defines a relation with the model '%s', which has been swapped out.", target.Label()),
			Hint(fmt.Sprintf("Update the relation to point at 'settings.%s'.", target.Swappable())),
			obj,
			ID("fields.E301"),
		))
	}
	messages = append(messages, checkClashes(m, f, obj)...)
	if target := f.Rel.Target; target != nil {
		if key := f.Rel.TargetKey(); key != nil && !target.IsUniqueTarget(key) {
			messages = append(messages, Error(
				fmt.Sprintf("'%s.%s' must be unique because it is referenced by a foreign key.", target.Name(), key.Attr),
				Hint("Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
				obj,
				ID("fields.E311"),
			))
		}
	}
	if f.Rel.OnDelete == orm.OnDeleteSetNull && !f.Null {
		messages = append(messages, Error(
			"Field specifies on_delete=SET_NULL, but cannot be null.",
			Hint("Set null=True argument on the field, or change the on_delete rule."),
			obj,
			ID("fields.E320"),
		))
	}
	if f.Rel.OnDelete == orm.OnDeleteSetDefault && !f.HasDefault {
		messages = append(messages, Error(
			"Field specifies on_delete=SET_DEFAULT, but has no default value.",
			Hint("Set a default value, or change the on_delete rule."),
			obj,
			ID("fields.E321"),
		))
	}
	if f.Rel.Kind == orm.RelFK && (f.Unique || f.PrimaryKey) {
		messages = append(messages, Warning(
			"Setting unique=True on a ForeignKey has the same effect as using a OneToOneField.",
			Hint("ForeignKey(unique=True) is usually better served by a OneToOneField."),
			obj,
			ID("fields.W342"),
		))
	}
	if f.Rel.Kind == orm.RelM2M && f.Rel.Symmetrical && f.Rel.RelatedName != "" {
		messages = append(messages, Warning(
			`related_name has no effect on ManyToManyField with a symmetrical relationship, e.g. to "self".`,
			obj,
			ID("fields.W345"),
		))
	}
	return messages
}

// checkClashes reports a reverse accessor or a reverse query name of the
// relation f of m that clashes with the name of a field of the target
// (fields.E302, fields.E303) or with the reverse accessor of another relation
// to the target (fields.E304, fields.E305), as Django's
// RelatedField._check_clashes does. As there, the reverse query name is
// compared with the reverse accessors of the other relations.
func checkClashes(m *orm.Model, f *orm.Field, obj Option) []Message {
	target := f.Rel.Target
	if target == nil {
		return nil
	}
	accessor, query, hidden := reverseNames(f)
	fieldName := m.Label() + "." + f.Attr
	var messages []Message
	for _, clash := range slices.Concat(target.Fields(), target.ManyToMany()) {
		clashName := target.Label() + "." + clash.Attr
		hint := Hint(fmt.Sprintf("Rename field '%s', or add/change a related_name argument to the definition for field '%s'.", clashName, fieldName))
		if !hidden && clash.Attr == accessor {
			messages = append(messages, Error(
				fmt.Sprintf("Reverse accessor '%s.%s' for '%s' clashes with field name '%s'.", target.Name(), accessor, fieldName, clashName),
				hint, obj, ID("fields.E302"),
			))
		}
		if query != "" && clash.Attr == query {
			messages = append(messages, Error(
				fmt.Sprintf("Reverse query name for '%s' clashes with field name '%s'.", fieldName, clashName),
				hint, obj, ID("fields.E303"),
			))
		}
	}
	for _, rev := range relatedObjects(target) {
		if rev.Field == f {
			continue
		}
		clashName := rev.Source.Label() + "." + rev.Field.Attr
		hint := Hint(fmt.Sprintf("Add or change a related_name argument to the definition for '%s' or '%s'.", fieldName, clashName))
		if !hidden && rev.Name == accessor {
			messages = append(messages, Error(
				fmt.Sprintf("Reverse accessor '%s.%s' for '%s' clashes with reverse accessor for '%s'.", target.Name(), accessor, fieldName, clashName),
				hint, obj, ID("fields.E304"),
			))
		}
		if query != "" && rev.Name == query {
			messages = append(messages, Error(
				fmt.Sprintf("Reverse query name for '%s' clashes with reverse query name for '%s'.", fieldName, clashName),
				hint, obj, ID("fields.E305"),
			))
		}
	}
	return messages
}

// reverseNames returns the reverse accessor and the reverse query name that
// the relation f gives its target, and whether f hides its reverse accessor.
// A hidden relation (related_name ending in "+", or a symmetrical
// many-to-many field to its own model) keeps only an explicit
// related_query_name, which can still clash.
func reverseNames(f *orm.Field) (accessor, query string, hidden bool) {
	for _, rev := range f.Rel.Target.ConcreteModel().ReverseRelations() {
		if rev.Field == f {
			return rev.Name, rev.QueryName, false
		}
	}
	return "", f.Rel.RelatedQueryName, true
}

// relatedObjects returns the reverse relations of target in the order of
// Django's Options.related_objects: the ones of its ancestors under
// multi-table inheritance, the farthest first and without their parent
// links, then the ones of its concrete model. Hidden relations are left out:
// they have no accessor that could clash.
func relatedObjects(target *orm.Model) []*orm.ReverseRelation {
	concrete := target.ConcreteModel()
	parents := concrete.Parents()
	var out []*orm.ReverseRelation
	for i := len(parents) - 1; i >= 0; i-- {
		for _, rev := range parents[i].ReverseRelations() {
			if !rev.Field.Rel.ParentLink {
				out = append(out, rev)
			}
		}
	}
	return append(out, concrete.ReverseRelations()...)
}

// checkRelatedNames reports a related_name that is not an identifier and
// does not end with "+" (fields.E306), and a reverse query name that ends
// with an underscore (fields.E308) or contains "__" (fields.E309), as
// Django's _check_related_name_is_valid and
// _check_related_query_name_is_valid. A hidden relation has no reverse query
// name to check.
func checkRelatedNames(m *orm.Model, f *orm.Field, obj Option) []Message {
	var messages []Message
	if name := f.Rel.RelatedName; name != "" && !isIdentifier(name) && !strings.HasSuffix(name, "+") {
		messages = append(messages, Error(
			fmt.Sprintf("The name '%s' is invalid related_name for field %s.%s", name, m.Name(), f.Attr),
			Hint("Related name must be a valid Python identifier or end with a '+'"),
			obj,
			ID("fields.E306"),
		))
	}
	if f.Rel.Target == nil {
		return messages
	}
	_, query, hidden := reverseNames(f)
	if hidden {
		return messages
	}
	hint := Hint("Add or change a related_name or related_query_name argument for this field.")
	if strings.HasSuffix(query, "_") {
		messages = append(messages, Error(
			fmt.Sprintf("Reverse query name '%s' must not end with an underscore.", query),
			hint,
			obj,
			ID("fields.E308"),
		))
	}
	if strings.Contains(query, lookupSep) {
		messages = append(messages, Error(
			fmt.Sprintf("Reverse query name '%s' must not contain '%s'.", query, lookupSep),
			hint,
			obj,
			ID("fields.E309"),
		))
	}
	return messages
}

// isIdentifier reports whether name is an identifier as Python's
// str.isidentifier sees it: a letter or an underscore, followed by letters,
// digits, underscores and combining marks.
func isIdentifier(name string) bool {
	for i, r := range name {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r):
		case i > 0 && (unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc)):
		default:
			return false
		}
	}
	return name != ""
}

// missingTarget reports whether the model a relation field points to is not in
// the registry, and returns the name of that model.
//
// Registry.Resolve sets Rel.Target, but it stops at the first missing model, so
// a nil Target does not prove that the target is missing: the Go type of the
// field decides. An AnyFK, which names its target by the tag to=, is not
// reported.
func missingTarget(reg *orm.Registry, f *orm.Field) (name string, missing bool) {
	if f.Rel.Target != nil {
		return "", false
	}
	target := f.Rel.TargetType()
	if target == nil {
		return "", false
	}
	if _, registered := reg.ModelOf(reflect.New(target).Interface()); registered {
		return "", false
	}
	return target.Name(), true
}

// checkM2MThroughSameRelationship reports two local many-to-many fields of m
// with one target, one through model and the same through fields
// (models.E003), as Django's Model._check_m2m_through_same_relationship
// does. An automatic through model belongs to one field, so only explicit
// through models repeat.
func checkM2MThroughSameRelationship(m *orm.Model) []Message {
	type relationship struct {
		target, through *orm.Model
		fields          [2]string
	}
	seen := make(map[relationship]bool)
	var messages []Message
	for _, f := range m.ManyToMany() {
		if f.InheritedFrom() != nil || f.Rel == nil || f.Rel.Target == nil || f.Rel.Through == nil {
			continue
		}
		key := relationship{f.Rel.Target, f.Rel.Through, f.Rel.ThroughFields}
		if seen[key] {
			messages = append(messages, Error(
				fmt.Sprintf("The model has two identical many-to-many relations through the intermediate model '%s'.", f.Rel.Through.Label()),
				Obj(m),
				ID("models.E003"),
			))
			continue
		}
		seen[key] = true
	}
	return messages
}

// checkM2MTableUniqueness reports the join table of the many-to-many field f
// of m when another managed model or the auto-created join table of another
// field uses it (fields.E340), as Django's
// ManyToManyField._check_table_uniqueness does. When the settings name
// database routers, which can keep the tables on separate databases, it
// warns instead (fields.W344). An unmanaged through model, and one that
// shares its table with its proxy or concrete model, is not reported.
func checkM2MTableUniqueness(reg *orm.Registry, m *orm.Model, f *orm.Field, routers bool) []Message {
	through := f.Rel.Through
	if through == nil || !through.Managed() {
		return nil
	}
	table := through.Table()
	// The last user of the table wins, as in Django's dict of the tables,
	// which lists an auto-created join table before the model of its field.
	var clash *orm.Model
	var clashObj string
	for _, other := range reg.Models() {
		if !other.Proxy() {
			for _, of := range other.ManyToMany() {
				t := of.Rel.Through
				if of.InheritedFrom() == nil && of.Rel.AutoCreated && t != nil && t != through && t.Managed() && t.Table() == table {
					clash, clashObj = t, other.Label()+"."+of.Attr
				}
			}
		}
		if other != through && other.Managed() && other.Table() == table {
			clash, clashObj = other, other.Label()
		}
	}
	if clash == nil || clash.ConcreteModel() == through.ConcreteModel() {
		return nil
	}
	msg := fmt.Sprintf("The field's intermediary table '%s' clashes with the table name of '%s'.", table, clashObj)
	obj := Obj(m.Label() + "." + f.Attr)
	if routers {
		return []Message{Warning(msg,
			Hint(fmt.Sprintf("You have configured settings.DATABASE_ROUTERS. Verify that the table of '%s' is correctly routed to a separate database.", clashObj)), //nolint:revive,staticcheck // The texts are Django's messages.
			obj,
			ID("fields.W344"),
		)}
	}
	return []Message{Error(msg, obj, ID("fields.E340"))}
}

// checkIDField reports a local field of m named id that is not the primary
// key (models.E004), as Django's Model._check_id_field does: a model
// without a primary key of its own gets one named id.
func checkIDField(m *orm.Model) []Message {
	for _, f := range m.LocalFields() {
		if f.Attr == "id" && f != m.PrimaryKey() {
			return []Message{Error(
				"'id' can only be used as a field name if the field also sets 'primary_key=True'.",
				Obj(m),
				ID("models.E004"),
			)}
		}
	}
	return nil
}

// checkFieldNameClashes reports the clashes of Django's
// Model._check_field_name_clashes: two fields of different parents of m with
// the same name or attname (models.E005), a parent link of m whose name a
// field of a parent has (models.E006), and a local field of m whose attribute
// name or attname is the query name of a reverse relation of an ancestor of
// m, such as the one that the parent link of m gives its parent
// (models.E006). The registry refuses a local field that clashes with a
// field of m or of its ancestors.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func checkFieldNameClashes(m *orm.Model) []Message {
	messages := checkParentFieldClashes(m)
	// used maps the query names to the ancestor that holds the reverse
	// relation; a later ancestor wins, as in Django.
	used := make(map[string]*orm.Model)
	for _, p := range m.Parents() {
		for _, rel := range p.ReverseRelations() {
			used[rel.QueryName] = p
		}
	}
	if len(used) == 0 {
		return messages
	}
	for _, f := range m.LocalFields() {
		name := f.Attr
		p, ok := used[name]
		if !ok && f.Rel != nil {
			name = f.Attr + "_id"
			p, ok = used[name]
		}
		if ok {
			messages = append(messages, Error(
				fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", f.Attr, name, p.LabelLower()),
				Obj(m.Label()+"."+f.Attr),
				ID("models.E006"),
			))
		}
	}
	return messages
}

// checkParentFieldClashes reports two local fields of the ancestors of m
// with the same name or attname (models.E005) and a parent link of m whose
// name an entry of the fields of an ancestor has (models.E006), as the first
// parts of Django's Model._check_field_name_clashes. Both need two parents.
//
//nolint:revive,staticcheck // The texts are Django's messages.
func checkParentFieldClashes(m *orm.Model) []Message {
	links := m.ParentLinks()
	if len(links) < 2 {
		return nil
	}
	type owned struct {
		name  string
		model *orm.Model
	}
	var messages []Message
	used := make(map[string]owned)
	for _, p := range m.Parents() {
		for _, f := range p.LocalFields() {
			attname := f.Attr
			if f.Rel != nil {
				attname += "_id"
			}
			clash, ok := used[f.Attr]
			if !ok {
				clash, ok = used[attname]
			}
			if ok {
				messages = append(messages, Error(
					fmt.Sprintf("The field '%s' from parent model '%s' clashes with the field '%s' from parent model '%s'.",
						clash.name, clash.model.LabelLower(), f.Attr, p.LabelLower()),
					Obj(m),
					ID("models.E005"),
				))
			}
			used[f.Attr], used[attname] = owned{f.Attr, p}, owned{f.Attr, p}
		}
	}
	// Django's used_fields then takes every entry of get_fields() of each
	// ancestor, a later one in place of an earlier one of the same name.
	for _, p := range m.Parents() {
		for _, e := range p.GetFields() {
			switch e := e.(type) {
			case *orm.Field:
				model := e.InheritedFrom()
				if model == nil {
					model = p
				}
				used[e.Attr] = owned{e.Attr, model}
			case *orm.ReverseRelation:
				used[e.QueryName] = owned{e.QueryName, e.Field.Rel.Target.ConcreteModel()}
			case *orm.PrivateField:
				used[e.Attr] = owned{e.Attr, p}
			case *orm.GenericRelation:
				used[e.Name] = owned{e.Name, p}
			}
		}
	}
	for _, link := range links {
		if clash, ok := used[link.Attr]; ok {
			messages = append(messages, Error(
				fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.",
					link.Attr, clash.name, clash.model.LabelLower()),
				Obj(m),
				ID("models.E006"),
			))
		}
	}
	return messages
}

// checkModelName reports a model name that collides with the lookup syntax:
// one that starts or ends with an underscore (models.E023) or contains the
// lookup separator (models.E024).
func checkModelName(m *orm.Model) []Message {
	name := m.Name()
	switch {
	case strings.HasPrefix(name, "_") || strings.HasSuffix(name, "_"):
		return []Message{Error(
			fmt.Sprintf("The model name '%s' cannot start or end with an underscore as it collides with the query lookup syntax.", name),
			Obj(m),
			ID("models.E023"),
		)}
	case strings.Contains(name, lookupSep):
		return []Message{Error(
			fmt.Sprintf("The model name '%s' cannot contain double underscores as it collides with the query lookup syntax.", name),
			Obj(m),
			ID("models.E024"),
		)}
	}
	return nil
}

// checkColumnClashes reports every field whose column an earlier field of the
// model already uses (models.E007). A field without a column clashes with
// nothing.
func checkColumnClashes(m *orm.Model) []Message {
	var messages []Message
	used := make(map[string]bool)
	for _, f := range m.LocalFields() {
		if f.Column == "" || !used[f.Column] {
			used[f.Column] = true
			continue
		}
		messages = append(messages, Error(
			fmt.Sprintf("Field '%s' has column name '%s' that is used by another field.", f.Attr, f.Column),
			Hint("Specify a 'db_column' for the field."),
			Obj(m),
			ID("models.E007"),
		))
	}
	return messages
}

// checkConstraints reports a check constraint whose condition holds a RawSQL
// expression, which FullClean does not check (models.W045), as Django's
// CheckConstraint.check does. Django runs it only with databases, once for
// each; both backends create check constraints, so it runs once, always.
// For each SQLite database of dbs that takes m, it also reports the unique
// constraints that SQLite does not create, as Django's
// UniqueConstraint.check does: one with Deferrable (models.W038), with
// Include (models.W039) or with NullsNotDistinct (models.W047).
func checkConstraints(m *orm.Model, dbs checkDBs) []Message {
	var messages []Message
	for _, c := range m.Constraints() {
		if cc, ok := c.(orm.CheckConstraint); ok && cc.ContainsRawSQL() {
			messages = append(messages, Warning(
				fmt.Sprintf("Check constraint '%s' contains RawSQL() expression and won't be validated during the model full_clean().", cc.Name),
				Hint("Silence this warning if you don't care about it."),
				Obj(m),
				ID("models.W045"),
			))
		}
		uc, ok := c.(orm.UniqueConstraint)
		if !ok {
			continue
		}
		for _, alias := range dbs.sqlite {
			if dbs.router.AllowMigrateModel(alias, m) {
				messages = append(messages, sqliteUniqueWarnings(m, uc)...)
			}
		}
	}
	return messages
}

// sqliteUniqueWarnings reports the options of uc, a unique constraint of m,
// that SQLite cannot create, unless the Meta.RequiredDBFeatures of m names
// the feature of the option: SQLite then gets no table of m.
func sqliteUniqueWarnings(m *orm.Model, uc orm.UniqueConstraint) []Message {
	var messages []Message
	warn := func(text, id string) {
		messages = append(messages, Warning(
			text,
			Hint("A constraint won't be created. Silence this warning if you don't care about it."),
			Obj(m),
			ID(id),
		))
	}
	if uc.Deferrable != 0 && !m.RequiresDBFeature(orm.FeatureDeferrableUniqueConstraints) {
		warn("SQLite does not support deferrable unique constraints.", "models.W038")
	}
	if len(uc.Include) > 0 && !m.RequiresDBFeature(orm.FeatureCoveringIndexes) {
		warn("SQLite does not support unique constraints with non-key columns.", "models.W039")
	}
	if uc.NullsNotDistinct && !m.RequiresDBFeature(orm.FeatureNullsDistinctUniqueConstraints) {
		warn("SQLite does not support unique constraints with nulls distinct.", "models.W047")
	}
	return messages
}

// checkKindOptions reports the options that do not fit the kind of a scalar
// field, as the checks of Django's field classes do: an auto field that is
// not the primary key (fields.E100), a max_length on an integer field, which
// has no effect (fields.W122), blank on an IP address field that is not
// nullable (fields.E150) and a fixed date, time or datetime default near now
// (fields.W161). A generated field is always blank, and the output field of
// Django's GeneratedField is not, so fields.E150 skips it.
func checkKindOptions(f *orm.Field, obj Option) []Message {
	var messages []Message
	if f.Kind == orm.KindAuto && !f.PrimaryKey {
		messages = append(messages, Error("AutoFields must set primary_key=True.", obj, ID("fields.E100")))
	}
	if isIntegerKind(f.Kind) && f.MaxLength != 0 {
		messages = append(messages, Warning(
			fmt.Sprintf("'max_length' is ignored when used with %s.", f.Kind.FieldClassName()),
			Hint("Remove 'max_length' from field"),
			obj,
			ID("fields.W122"),
		))
	}
	if f.Kind == orm.KindGenericIPAddress && f.Blank && !f.Null && f.Generated == nil {
		messages = append(messages, Error(
			"GenericIPAddressFields cannot have blank=True if null=False, as blank values are stored as nulls.",
			obj,
			ID("fields.E150"),
		))
	}
	if isFixedDefault(f) {
		messages = append(messages, Warning(
			"Fixed default value provided.",
			Hint("It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `timezone.Now` in Meta.DefaultFunc"),
			obj,
			ID("fields.W161"),
		))
	}
	return messages
}

// isIntegerKind reports whether k is the kind of one of Django's integer
// fields, an auto field included.
func isIntegerKind(k orm.Kind) bool {
	switch k {
	case orm.KindAuto, orm.KindInt, orm.KindSmallInt, orm.KindBigInt,
		orm.KindPositiveSmallInt, orm.KindPositiveInt, orm.KindPositiveBigInt:
		return true
	}
	return false
}

// isFixedDefault reports whether the default of a date, time or datetime
// field is a value within ten seconds of now, as Django's
// _check_fix_default_value: such a default was likely meant to be the
// current time. It compares in UTC, and a date with the dates of that
// window. A default function is not checked.
func isFixedDefault(f *orm.Field) bool {
	if !f.HasDefault || f.DefaultFunc != nil {
		return false
	}
	now := time.Now().UTC()
	lower, upper := now.Add(-fixedDefaultOffset), now.Add(fixedDefaultOffset)
	inDates := func(d orm.Date) bool {
		return d.Compare(orm.DateFromTime(lower)) >= 0 && d.Compare(orm.DateFromTime(upper)) <= 0
	}
	inTimes := func(t time.Time) bool { return !t.Before(lower) && !t.After(upper) }
	switch f.Kind {
	case orm.KindDate:
		switch v := f.Default.(type) {
		case time.Time:
			return inDates(orm.DateFromTime(v.UTC()))
		case orm.Date:
			return inDates(v)
		}
	case orm.KindDateTime:
		switch v := f.Default.(type) {
		case time.Time:
			return inTimes(v)
		case orm.Date:
			return inDates(v)
		}
	case orm.KindTime:
		switch v := f.Default.(type) {
		case time.Time:
			return inTimes(v)
		case orm.Time:
			return inTimes(time.Date(now.Year(), now.Month(), now.Day(), v.Hour, v.Minute, v.Second, v.Nanosecond, time.UTC))
		}
	}
	return false
}

// fixedDefaultOffset is the distance from now within which a date, time or
// datetime default counts as fixed, Django's ten seconds.
const fixedDefaultOffset = 10 * time.Second
