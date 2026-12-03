package djangogo

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/internal/naming"
	"github.com/oliverhaas/djangogo/orm"
)

// InspectDBCommand prints a Go file of the models of the tables of a
// database (Django's inspectdb). Each table becomes a struct with orm tags
// and a Meta method that declares the table unmanaged.
//
// Go: the output is a Go file, formatted as gofmt does, with the package
// clause of --package. Columns become exported fields whose snake_case
// names are the attribute names of Django's output; a field whose name does
// not derive the column carries a column= tag. Go has no Python keywords to
// avoid, so a column such as "from" keeps its name; a column that would
// become a field named Meta is renamed, as the method Meta takes the name.
type InspectDBCommand struct {
	// TableNameFilter, when set, leaves out each table for which it returns
	// false (Django's stealth option table_name_filter).
	TableNameFilter func(table string) bool
	// ModelName, when set, returns the name of the model of a table in place
	// of the default (Django's normalize_table_name, which a subclass of the
	// command overrides).
	ModelName func(table string) string

	app               *Application
	database          string
	pkg               string
	includePartitions bool
	includeViews      bool
}

// Name returns "inspectdb".
func (*InspectDBCommand) Name() string { return "inspectdb" }

// Help returns Django's help text of the command.
func (*InspectDBCommand) Help() string {
	return "Introspects the database tables in the given database and outputs a Django model module."
}

// Usage names the positional arguments.
func (*InspectDBCommand) Usage() string { return "[table ...]" }

// SkipSystemChecks reports that inspectdb runs no system checks, as Django's
// requires_system_checks = [].
func (*InspectDBCommand) SkipSystemChecks() bool { return true }

// Flags declares Django's options of inspectdb and --package. It resets the
// values of an earlier run first and keeps the hooks.
func (c *InspectDBCommand) Flags(fs *flag.FlagSet) {
	*c = InspectDBCommand{TableNameFilter: c.TableNameFilter, ModelName: c.ModelName, app: c.app}
	fs.StringVar(&c.database, "database", conf.DefaultDatabaseAlias,
		`Nominates a database to introspect. Defaults to using the "default" database.`)
	fs.BoolVar(&c.includePartitions, "include-partitions", false, "Also output models for partition tables.")
	fs.BoolVar(&c.includeViews, "include-views", false, "Also output models for database views.")
	fs.StringVar(&c.pkg, "package", "models", "Names the package of the Go file.")
}

// Run prints the models of the tables named by the arguments, or of all
// tables in the order of their names.
func (c *InspectDBCommand) Run(tables []string) error {
	a := c.app
	db, err := a.commandDB(c.database)
	if err != nil {
		return err
	}
	ctx := a.cmdContext()
	types := map[string]bool{"t": true, "p": c.includePartitions, "v": c.includeViews}
	list, err := db.TableList(ctx)
	if err != nil {
		return err
	}
	info := map[string]orm.TableInfo{}
	for _, t := range list {
		if types[t.Type] {
			info[t.Name] = t
		}
	}
	if len(tables) == 0 {
		tables = slices.Sorted(maps.Keys(info))
	}
	g := &inspectGen{cmd: c, db: db, ctx: ctx, imports: map[string]bool{"github.com/oliverhaas/djangogo/orm": true}}
	for _, table := range tables {
		if c.TableNameFilter != nil && !c.TableNameFilter(table) {
			continue
		}
		g.table(table, info)
	}
	_, err = a.out().Write(g.source())
	return err
}

// inspectGen writes the models of inspectdb.
type inspectGen struct {
	cmd     *InspectDBCommand
	db      *orm.DB
	ctx     context.Context
	body    bytes.Buffer
	imports map[string]bool
}

// line writes a line of the body.
func (g *inspectGen) line(layout string, args ...any) {
	_, _ = fmt.Fprintf(&g.body, layout+"\n", args...)
}

// source returns the header, the package clause, the imports and the body,
// formatted as gofmt does. A body that does not parse, such as one with a
// model whose name starts with a digit, comes back unformatted.
func (g *inspectGen) source() []byte {
	var src bytes.Buffer
	for _, line := range []string{
		"// This is an auto-generated djangogo model file.",
		"// You'll have to do the following manually to clean this up:",
		"//   * Rearrange models' order",
		"//   * Make sure each model has one field with the pk tag or an integer ID field",
		"//   * Make sure each orm.FK and orm.O2O has `on_delete` set to the desired behavior",
		"//   * Remove `Unmanaged: true` lines if you wish to allow djangogo to create, modify, and delete the table",
		"// Feel free to rename the models, but don't rename Table values or field names.",
		"",
		"package " + g.cmd.pkg,
		"",
		"import (",
	} {
		src.WriteString(line + "\n")
	}
	// The standard library comes first, then a blank line and the other
	// packages, as goimports groups them.
	var std, other []string
	for _, path := range slices.Sorted(maps.Keys(g.imports)) {
		if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") {
			other = append(other, path)
		} else {
			std = append(std, path)
		}
	}
	for i, group := range [][]string{std, other} {
		if i > 0 && len(std) > 0 && len(other) > 0 {
			src.WriteString("\n")
		}
		for _, path := range group {
			src.WriteString("\t" + strconv.Quote(path) + "\n")
		}
	}
	src.WriteString(")\n")
	src.Write(g.body.Bytes())
	out, err := format.Source(src.Bytes())
	if err != nil {
		return src.Bytes()
	}
	return out
}

// tableIntrospection is what inspectdb reads about a table.
type tableIntrospection struct {
	relations   map[string]orm.ForeignKeyInfo
	constraints map[string]orm.ConstraintInfo
	primaryKey  []string
	unique      map[string]bool
	columns     []orm.ColumnInfo
}

// introspect reads the relations, the constraints, the primary key and the
// columns of table.
func (g *inspectGen) introspect(table string) (*tableIntrospection, error) {
	var t tableIntrospection
	var err error
	if t.relations, err = g.db.Relations(g.ctx, table); err != nil {
		return nil, err
	}
	if t.constraints, err = g.db.Constraints(g.ctx, table); err != nil {
		return nil, err
	}
	if t.primaryKey, err = g.db.PrimaryKeyColumns(g.ctx, table); err != nil {
		return nil, err
	}
	t.unique = map[string]bool{}
	for _, c := range t.constraints {
		if c.Unique && len(c.Columns) == 1 {
			t.unique[c.Columns[0]] = true
		}
	}
	if t.columns, err = g.db.TableDescription(g.ctx, table); err != nil {
		return nil, err
	}
	return &t, nil
}

// table writes the model of table, or the error that stopped its
// introspection as a comment.
func (g *inspectGen) table(table string, info map[string]orm.TableInfo) {
	t, err := g.introspect(table)
	if err != nil {
		g.line("")
		g.line("// Unable to inspect table '%s'", table)
		g.line("// The error was: %s", strings.Join(strings.Fields(err.Error()), " "))
		return
	}
	model := inspectModelName(table)
	if g.cmd.ModelName != nil {
		model = g.cmd.ModelName(table)
	}
	g.line("")
	g.line("// %s is the table %s.", model, strconv.Quote(table))
	g.line("type %s struct {", model)
	pk := ""
	if len(t.primaryKey) == 1 {
		pk = t.primaryKey[0]
	} else if len(t.primaryKey) > 1 {
		g.line("// The primary key has more than one column, which djangogo does not support: %s.",
			strings.Join(t.primaryKey, ", "))
	}
	used := map[string]bool{}
	fieldNames := map[string]string{}
	relatedTo := map[string]bool{}
	for _, col := range t.columns {
		f := g.field(table, model, col, t, pk, used, relatedTo)
		fieldNames[col.Name] = f
	}
	g.line("}")
	g.meta(table, model, t, fieldNames, info)
}

// inspectField is a field of a model of inspectdb.
type inspectField struct {
	name   string
	goType string
	tags   []string
	notes  []string
}

// tag adds the tag token key=value, or notes that the value cannot be
// written as it holds the separator of the tokens.
func (f *inspectField) tag(key, value string) {
	if strings.Contains(value, ";") {
		f.notes = append(f.notes, fmt.Sprintf("The %s %q is left out, as it contains a ';'.", key, value))
		return
	}
	f.tags = append(f.tags, key+"="+value)
}

// field writes the field of the column col and returns its name.
func (g *inspectGen) field(table, model string, col orm.ColumnInfo, t *tableIntrospection, pk string,
	used, relatedTo map[string]bool,
) string {
	rel, isRelation := t.relations[col.Name]
	var f inspectField
	f.name, f.notes = inspectFieldName(col.Name, used, isRelation)
	used[f.name] = true
	column := naming.SnakeCase(f.name)
	if isRelation {
		column += "_id"
	}
	if column != col.Name {
		f.tag("column", col.Name)
	}
	isPK := col.Name == pk
	unique := !isPK && t.unique[col.Name]
	if isPK {
		f.tags = append(f.tags, "pk")
	}
	if isRelation {
		g.relation(table, model, col, rel, &f, isPK, unique, relatedTo)
	} else {
		if unique {
			f.tags = append(f.tags, "unique")
		}
		g.scalar(col, &f, isPK)
	}
	if col.Comment != "" && g.db.Features().Comments {
		f.tag("db_comment", col.Comment)
	}
	g.writeField(&f)
	return f.name
}

// relation sets the type and the tags of the field f of a foreign key: an
// orm.O2O for a unique or primary key column, an orm.FK otherwise.
func (g *inspectGen) relation(table, model string, col orm.ColumnInfo, rel orm.ForeignKeyInfo, f *inspectField,
	isPK, unique bool, relatedTo map[string]bool,
) {
	target := inspectModelName(rel.Table)
	if g.cmd.ModelName != nil {
		target = g.cmd.ModelName(rel.Table)
	}
	key := target
	if rel.Table == table {
		key, target = "self", model
	}
	kind := "FK"
	toField := ""
	if unique || isPK {
		kind = "O2O"
	} else if refPK, err := g.db.PrimaryKeyColumns(g.ctx, rel.Table); err == nil && len(refPK) > 0 && refPK[0] != rel.Column {
		toField = rel.Column
	}
	f.goType = "orm." + kind + "[" + target + "]"
	f.tags = append(f.tags, "on_delete=do_nothing")
	if toField != "" {
		f.tag("to_field", toField)
	}
	// Django names the reverse relation of a second foreign key to the same
	// model, so that the two do not clash.
	if relatedTo[key] {
		f.tag("related_name", strings.ToLower(model)+"_"+naming.SnakeCase(f.name)+"_set")
	}
	relatedTo[key] = true
	if col.Null {
		f.tags = append(f.tags, "null", "blank")
	}
}

// scalar sets the type and the tags of the field f of a column that is no
// foreign key.
func (g *inspectGen) scalar(col orm.ColumnInfo, f *inspectField, isPK bool) {
	fieldType, ok := g.db.FieldType(col)
	if !ok {
		fieldType = "TextField"
		f.notes = append(f.notes, "This field type is a guess.")
	}
	goType, typeTag := inspectGoType(fieldType)
	switch {
	case strings.HasSuffix(fieldType, "AutoField"):
		if !isPK {
			// An auto field that is no primary key is a plain integer.
			goType, typeTag = "int64", "bigint"
		}
	case isPK && typeTag == "" && goType == "int32":
		// Keep an integer primary key from becoming an auto field.
		typeTag = "int"
	}
	if typeTag != "" {
		f.tags = append(f.tags, "type="+typeTag)
	}
	switch fieldType {
	case "CharField":
		if col.Size > 0 {
			f.tags = append(f.tags, "max_length="+strconv.Itoa(col.Size))
		} else {
			f.tags = append(f.tags, "max_length=none")
		}
	case "DecimalField":
		digits, places := col.Precision, col.Scale
		if digits == 0 {
			f.notes = append(f.notes, "max_digits and decimal_places have been guessed, "+
				"as this database handles decimal fields as float")
			digits, places = 10, 5
		}
		f.tags = append(f.tags, "max_digits="+strconv.Itoa(digits), "decimal_places="+strconv.Itoa(places))
	}
	if (fieldType == "CharField" || fieldType == "TextField") && col.Collation != "" {
		f.tag("db_collation", col.Collation)
	}
	if col.Null {
		goType = "*" + goType
		f.tags = append(f.tags, "blank")
	}
	f.goType = goType
	if strings.HasSuffix(fieldType, "AutoField") && f.name == "ID" && len(f.tags) == 1 && f.tags[0] == "pk" {
		// An integer field named ID is the primary key without a tag.
		f.tags = nil
	}
}

// writeField writes the field f with its tag and its notes.
func (g *inspectGen) writeField(f *inspectField) {
	for _, pkg := range []string{"time", "encoding/json", "net/netip"} {
		if strings.Contains(f.goType, pkg[strings.LastIndexByte(pkg, '/')+1:]+".") {
			g.imports[pkg] = true
		}
	}
	line := f.name + " " + f.goType
	if len(f.tags) > 0 {
		tag := "orm:" + strconv.Quote(strings.Join(f.tags, ";"))
		if strings.Contains(tag, "`") {
			line += " " + strconv.Quote(tag)
		} else {
			line += " `" + tag + "`"
		}
	}
	if len(f.notes) > 0 {
		line += " // " + strings.Join(f.notes, " ")
	}
	g.line("%s", line)
}

// meta writes the Meta method of the model of table: unmanaged, with the
// table, the unique sets of more than one column and the comment of the
// table.
func (g *inspectGen) meta(table, model string, t *tableIntrospection, fieldNames map[string]string,
	info map[string]orm.TableInfo,
) {
	uniqueTogether := make([]string, 0, len(t.constraints))
	unsupported := false
	for _, name := range slices.Sorted(maps.Keys(t.constraints)) {
		c := t.constraints[name]
		if !c.Unique {
			continue
		}
		fields := make([]string, 0, len(c.Columns))
		for _, col := range c.Columns {
			if col == "" {
				unsupported = true
				continue
			}
			if f, ok := fieldNames[col]; ok {
				fields = append(fields, strconv.Quote(f))
			}
		}
		if len(fields) > 1 && !c.PrimaryKey {
			uniqueTogether = append(uniqueTogether, "{"+strings.Join(fields, ", ")+"}")
		}
	}
	managedComment := ""
	comment := ""
	if ti, ok := info[table]; ok {
		switch ti.Type {
		case "v":
			managedComment = " // Created from a view. Don't remove."
		case "p":
			managedComment = " // Created from a partition. Don't remove."
		}
		if g.db.Features().Comments {
			comment = ti.Comment
		}
	}
	g.line("")
	g.line("// Meta returns the options of %s.", model)
	g.line("func (%s) Meta() orm.Meta {", model)
	if unsupported {
		g.line("// A unique constraint could not be introspected.")
	}
	g.line("return orm.Meta{")
	g.line("Unmanaged: true,%s", managedComment)
	g.line("Table: %s,", strconv.Quote(table))
	if len(uniqueTogether) > 0 {
		g.line("UniqueTogether: [][]string{%s},", strings.Join(uniqueTogether, ", "))
	}
	if comment != "" {
		g.line("TableComment: %s,", strconv.Quote(comment))
	}
	g.line("}")
	g.line("}")
}

// inspectGoTypes maps Django's field types to the Go types of djangogo and
// the type= tags they need.
var inspectGoTypes = map[string][2]string{
	"AutoField":                 {"int64", ""},
	"BigAutoField":              {"int64", ""},
	"SmallAutoField":            {"int64", ""},
	"BigIntegerField":           {"int64", "bigint"},
	"BinaryField":               {"[]byte", ""},
	"BooleanField":              {"bool", ""},
	"CharField":                 {"string", ""},
	"DateField":                 {"orm.Date", ""},
	"DateTimeField":             {"time.Time", ""},
	"DecimalField":              {"orm.Decimal", ""},
	"DurationField":             {"time.Duration", ""},
	"FloatField":                {"float64", ""},
	"GenericIPAddressField":     {"netip.Addr", ""},
	"IntegerField":              {"int32", ""},
	"JSONField":                 {"json.RawMessage", ""},
	"PositiveBigIntegerField":   {"uint64", ""},
	"PositiveIntegerField":      {"uint32", ""},
	"PositiveSmallIntegerField": {"uint16", ""},
	"SmallIntegerField":         {"int16", ""},
	"TextField":                 {"string", "text"},
	"TimeField":                 {"orm.Time", ""},
	"UUIDField":                 {"orm.UUID", ""},
}

// inspectGoType returns the Go type and the type= tag of a field of Django's
// field type, a text field for a type it does not know.
func inspectGoType(fieldType string) (goType, typeTag string) {
	t, ok := inspectGoTypes[fieldType]
	if !ok {
		t = inspectGoTypes["TextField"]
	}
	return t[0], t[1]
}

// inspectModelName returns the name of the model of a table, Django's
// normalize_table_name: the table in title case without the characters
// other than ASCII letters and digits.
func inspectModelName(table string) string {
	var b strings.Builder
	prevCased := false
	for _, r := range table {
		cased := unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
		switch {
		case cased && prevCased:
			r = unicode.ToLower(r)
		case cased:
			r = unicode.ToTitle(r)
		}
		prevCased = cased
		if r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// goInitialisms are the parts of a snake_case name that a Go field name
// spells in upper case.
var goInitialisms = map[string]bool{
	"api": true, "html": true, "http": true, "id": true, "ip": true,
	"json": true, "sql": true, "url": true, "uuid": true,
}

// inspectFieldName returns the Go name of the field of a column and the
// notes about the changes of Django's normalize_col_name that made it. used
// holds the names of the fields before.
func inspectFieldName(column string, used map[string]bool, isRelation bool) (string, []string) {
	var notes []string
	name := strings.ToLower(column)
	if name != column {
		notes = append(notes, "Field name made lowercase.")
	}
	if isRelation {
		name = strings.TrimSuffix(name, "_id")
	}
	replaced := false
	name = strings.Map(func(r rune) rune {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		replaced = true
		return '_'
	}, name)
	if replaced {
		notes = append(notes, "Field renamed to remove unsuitable characters.")
	}
	if strings.Contains(name, "__") {
		for strings.Contains(name, "__") {
			name = strings.ReplaceAll(name, "__", "_")
		}
		if strings.Contains(strings.ToLower(column), "__") {
			notes = append(notes, "Field renamed because it contained more than one '_' in a row.")
		}
	}
	if strings.HasPrefix(name, "_") {
		name = "field" + name
		notes = append(notes, "Field renamed because it started with '_'.")
	}
	if strings.HasSuffix(name, "_") {
		name += "field"
		notes = append(notes, "Field renamed because it ended with '_'.")
	}
	if name == "" || unicode.IsDigit([]rune(name)[0]) {
		name = "number_" + name
		notes = append(notes, "Field renamed because it wasn't a valid Go identifier.")
	}
	goName := goFieldName(name)
	if r := []rune(goName)[0]; !unicode.IsUpper(r) {
		goName = "Field" + goName
		notes = append(notes, "Field renamed because it wasn't an exported Go identifier.")
	}
	if goName == "Meta" {
		goName = "MetaField"
		notes = append(notes, "Field renamed because the method Meta has its name.")
	}
	if used[goName] {
		num := 0
		for used[goName+strconv.Itoa(num)] {
			num++
		}
		goName += strconv.Itoa(num)
		notes = append(notes, "Field renamed because of name conflict.")
	}
	return goName, notes
}

// goFieldName returns the Go name of a snake_case name: each part with its
// first letter in upper case, or in upper case for an initialism.
func goFieldName(name string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(name, "_") {
		if goInitialisms[part] {
			b.WriteString(strings.ToUpper(part))
			continue
		}
		b.WriteString(naming.Capfirst(part))
	}
	return b.String()
}
