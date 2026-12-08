package commands_test

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"net/netip"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/manage/commands"
	"github.com/oliverhaas/djangogo/orm"
)

// idbPeople is the People model of Django's inspectdb tests.
type idbPeople struct {
	ID     int64
	Name   string            `orm:"max_length=255"`
	Parent orm.FK[idbPeople] `orm:"on_delete=cascade"`
}

// Meta names the table as Django names the table of People.
func (idbPeople) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_people"} }

// idbMessage is the Message model of Django's inspectdb tests.
type idbMessage struct {
	ID        int64
	FromField orm.FK[idbPeople] `orm:"column=from_id;on_delete=cascade"`
	Author    orm.FK[idbPeople] `orm:"on_delete=cascade;related_name=message_authors"`
}

// Meta names the table as Django names the table of Message.
func (idbMessage) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_message"} }

// idbPeopleData is the PeopleData model of Django's inspectdb tests.
type idbPeopleData struct {
	PeoplePk orm.FK[idbPeople] `orm:"pk;on_delete=cascade"`
	Ssn      string            `orm:"max_length=11"`
}

// Meta names the table as Django names the table of PeopleData.
func (idbPeopleData) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_peopledata"} }

// idbPeopleMoreData is the PeopleMoreData model of Django's inspectdb tests.
type idbPeopleMoreData struct {
	ID           int64
	PeopleUnique orm.FK[idbPeople]  `orm:"unique;on_delete=cascade"`
	Message      orm.FK[idbMessage] `orm:"null;blank;on_delete=cascade"`
	License      string             `orm:"max_length=255"`
}

// Meta names the table as Django names the table of PeopleMoreData.
func (idbPeopleMoreData) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_peoplemoredata"} }

// idbForeignKeyToField is the ForeignKeyToField model of Django's inspectdb
// tests.
type idbForeignKeyToField struct {
	ID        int64
	ToFieldFk orm.FK[idbPeopleMoreData] `orm:"on_delete=cascade;to_field=people_unique"`
}

// Meta names the table as Django names the table of ForeignKeyToField.
func (idbForeignKeyToField) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_foreignkeytofield"} }

// idbDigitsInColumnName is the DigitsInColumnName model of Django's
// inspectdb tests.
type idbDigitsInColumnName struct {
	ID            int64
	AllDigits     string `orm:"max_length=11;column=123"`
	LeadingDigit  string `orm:"max_length=11;column=4extra"`
	LeadingDigits string `orm:"max_length=11;column=45extra"`
}

// Meta names the table as Django names the table of DigitsInColumnName.
func (idbDigitsInColumnName) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_digitsincolumnname"} }

// idbSpecialName is the SpecialName model of Django's inspectdb tests.
//
// Go: djangogo's IntegerField is a bigint column on PostgreSQL, so the
// fields ask for Django's integer column with db_type=.
type idbSpecialName struct {
	ID          int64
	Field       int32 `orm:"column=field;db_type=integer"`
	FieldField0 int32 `orm:"column=Field_;db_type=integer"`
	FieldField1 int32 `orm:"column=Field__;db_type=integer"`
	FieldField2 int32 `orm:"column=__field;db_type=integer"`
	PrcX        int32 `orm:"column=prc(%) x;db_type=integer"`
	NonASCII    int32 `orm:"column=tamaño;db_type=integer"`
}

// Meta names the table with characters that no Go name holds.
func (idbSpecialName) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_special.table name"} }

// idbPascalCaseName is the PascalCaseName model of Django's inspectdb tests.
type idbPascalCaseName struct {
	ID int64
}

// Meta names the table with a part in PascalCase.
func (idbPascalCaseName) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_pascal.PascalCase"} }

// idbColumnTypes is the ColumnTypes model of Django's inspectdb tests.
//
// Go: the primary key is a BigAutoField, djangogo's only auto field.
// IntField asks for Django's integer column, as the fields of
// idbSpecialName do.
type idbColumnTypes struct {
	ID                int64
	BigIntField       int64 `orm:"type=bigint"`
	BoolField         bool
	NullBoolField     *bool
	CharField         string  `orm:"max_length=10"`
	NullCharField     *string `orm:"max_length=10;blank"`
	DateField         orm.Date
	DateTimeField     time.Time
	DecimalField      orm.Decimal   `orm:"max_digits=6;decimal_places=1"`
	EmailField        string        `orm:"type=email"`
	FileField         orm.FieldFile `orm:"upload_to=unused"`
	FilePathField     string        `orm:"type=filepath"`
	FloatField        float64
	IntField          int32      `orm:"db_type=integer"`
	GenIPAddressField netip.Addr `orm:"protocol=ipv4"`
	PosBigIntField    uint64
	PosIntField       uint32
	PosSmallIntField  uint16
	SlugField         string `orm:"type=slug"`
	SmallIntField     int16
	TextField         string `orm:"type=text"`
	TimeField         orm.Time
	URLField          string `orm:"type=url"`
	UUIDField         orm.UUID
}

// Meta names the table as Django names the table of ColumnTypes.
func (idbColumnTypes) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_columntypes"} }

// idbJSONFieldColumnType is the JSONFieldColumnType model of Django's
// inspectdb tests.
type idbJSONFieldColumnType struct {
	ID            int64
	JSONField     json.RawMessage
	NullJSONField *json.RawMessage
}

// Meta names the table as Django names the table of JSONFieldColumnType.
func (idbJSONFieldColumnType) Meta() orm.Meta {
	return orm.Meta{Table: "inspectdb_jsonfieldcolumntype"}
}

// idbCharFieldUnlimited is the CharFieldUnlimited model of Django's
// inspectdb tests.
type idbCharFieldUnlimited struct {
	ID        int64
	CharField string `orm:"max_length=none"`
}

// Meta names the table as Django names the table of CharFieldUnlimited.
func (idbCharFieldUnlimited) Meta() orm.Meta { return orm.Meta{Table: "inspectdb_charfieldunlimited"} }

// idbUniqueTogether is the UniqueTogether model of Django's inspectdb tests.
type idbUniqueTogether struct {
	ID         int64
	Field1     int32
	Field2     string `orm:"max_length=10"`
	FromField  int32  `orm:"column=from"`
	NonUnique  int32  `orm:"column=non__unique_column"`
	NonUnique0 int32  `orm:"column=non_unique__column"`
}

// Meta declares Django's unique_together of UniqueTogether.
func (idbUniqueTogether) Meta() orm.Meta {
	return orm.Meta{
		Table:          "inspectdb_uniquetogether",
		UniqueTogether: [][]string{{"Field1", "Field2"}, {"FromField", "Field1"}, {"NonUnique", "NonUnique0"}},
	}
}

// idbFuncUniqueConstraint is the FuncUniqueConstraint model of Django's
// inspectdb tests.
type idbFuncUniqueConstraint struct {
	ID   int64
	Name string `orm:"max_length=255"`
	Rank int32
}

// Meta declares the unique constraint of expressions of FuncUniqueConstraint.
func (idbFuncUniqueConstraint) Meta() orm.Meta {
	return orm.Meta{
		Table: "inspectdb_funcuniqueconstraint",
		Constraints: []orm.Constraint{orm.UniqueConstraint{
			Expressions: []orm.Expr{orm.Lower("name"), orm.F("rank")}, Name: "index_lower_name",
		}},
	}
}

// idbDbComment is the DbComment model of Django's inspectdb tests. Rank
// asks for Django's integer column, as the fields of idbSpecialName do.
type idbDbComment struct {
	ID   int64
	Rank int32 `orm:"db_comment='Rank' column comment;db_type=integer"`
}

// Meta declares the comment of the table of DbComment.
func (idbDbComment) Meta() orm.Meta {
	return orm.Meta{Table: "inspectdb_dbcomment", TableComment: "Custom table comment"}
}

// idbOther is a model of another app, whose table inspectdb_tables_only
// leaves out.
type idbOther struct {
	ID int64
}

// idbApps returns the apps of the inspectdb tests.
func idbApps() []any {
	return []any{
		djangotest.App("inspectdb", &idbPeople{}, &idbMessage{}, &idbPeopleData{}, &idbPeopleMoreData{},
			&idbForeignKeyToField{}, &idbDigitsInColumnName{}, &idbSpecialName{}, &idbPascalCaseName{},
			&idbColumnTypes{}, &idbJSONFieldColumnType{}, &idbCharFieldUnlimited{}, &idbUniqueTogether{},
			&idbFuncUniqueConstraint{}, &idbDbComment{}),
		djangotest.App("idbother", &idbOther{}),
	}
}

// idbTablesOnly limits the introspection to the tables of the models of the
// inspectdb app, Django's inspectdb_tables_only.
func idbTablesOnly(table string) bool { return strings.HasPrefix(table, "inspectdb_") }

// idbViewsOnly limits the introspection to the views of the tests, Django's
// inspectdb_views_only.
func idbViewsOnly(table string) bool {
	return strings.HasPrefix(table, "inspectdb_") &&
		(strings.HasSuffix(table, "_materialized") || strings.HasSuffix(table, "_view"))
}

// idbSpecialTableOnly limits the introspection to the table of
// idbSpecialName, Django's special_table_only.
func idbSpecialTableOnly(table string) bool { return strings.HasPrefix(table, "inspectdb_special") }

// idbBlanks matches the runs of blanks that gofmt aligns the fields with.
var idbBlanks = regexp.MustCompile(`[ \t]+`)

// idbInspect runs inspectdb on db with the hook filter, nil for none, and
// returns its output with each run of blanks made one space.
func idbInspect(t *testing.T, db *orm.DB, filter func(string) bool, args ...string) string {
	t.Helper()
	c, cmd := newInspectDB(t, db)
	cmd.TableNameFilter = filter
	return idbBlanks.ReplaceAllString(c.call(append([]string{"inspectdb"}, args...)...), " ")
}

// newInspectDB returns a command runner on db and its inspectdb command.
func newInspectDB(t *testing.T, db *orm.DB) (*command, *commands.InspectDBCommand) {
	t.Helper()
	c := newCommand(t, db, nil)
	cmd, ok := c.app.Commands.Get("inspectdb")
	if !ok {
		t.Fatal("inspectdb is not registered")
	}
	return c, cmd.(*commands.InspectDBCommand)
}

// idbIn fails the test unless out holds text.
func idbIn(t *testing.T, out, text string) {
	t.Helper()
	if !strings.Contains(out, text) {
		t.Errorf("output lacks %q:\n%s", text, out)
	}
}

// idbNotIn fails the test when out holds text.
func idbNotIn(t *testing.T, out, text string) {
	t.Helper()
	if strings.Contains(out, text) {
		t.Errorf("output holds %q:\n%s", text, out)
	}
}

// idbExec runs statements on db and fails the test on an error.
func idbExec(t *testing.T, db *orm.DB, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if _, err := db.Exec(context.Background(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// idbIsPostgres reports whether db is a PostgreSQL database.
func idbIsPostgres(db *orm.DB) bool { return db.Dialect().Name() == "postgres" }

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_stealth_table_name_filter_option
func TestInspectDBStealthTableNameFilterOption(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, idbTablesOnly)
		idbNotIn(t, out, "type IdbotherIdbother struct")
		idbIn(t, out, "type InspectdbPeople struct {")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_table_option
func TestInspectDBTableOption(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_people")
		idbIn(t, out, "type InspectdbPeople struct {")
		idbNotIn(t, out, "InspectdbPeopledata")
	})
}

// idbFieldTypes runs inspectdb on the table of idbColumnTypes and returns a
// function that checks the type and the rest of the line of a field, Django's
// make_field_type_asserter.
func idbFieldTypes(t *testing.T, db *orm.DB) func(name, definition string) {
	out := idbInspect(t, db, nil, "inspectdb_columntypes")
	return func(name, definition string) {
		t.Helper()
		for line := range strings.SplitSeq(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 1 && fields[0] == name {
				djangotest.AssertEqual(t, strings.Join(fields[1:], " "), definition)
				return
			}
		}
		t.Errorf("no field %s in:\n%s", name, out)
	}
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_field_types
//
// Go: SQLite stores a UUID in CHAR(32) and an IP address in CHAR(39), so
// they come back as strings, as Django's char columns do.
func TestInspectDBFieldTypes(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		assertFieldType := idbFieldTypes(t, db)
		assertFieldType("CharField", "string `orm:\"max_length=10\"`")
		assertFieldType("NullCharField", "*string `orm:\"max_length=10;blank\"`")
		assertFieldType("EmailField", "string `orm:\"max_length=254\"`")
		assertFieldType("FileField", "string `orm:\"max_length=100\"`")
		assertFieldType("FilePathField", "string `orm:\"max_length=100\"`")
		assertFieldType("SlugField", "string `orm:\"max_length=50\"`")
		assertFieldType("TextField", "string `orm:\"type=text\"`")
		assertFieldType("URLField", "string `orm:\"max_length=200\"`")
		assertFieldType("DateField", "orm.Date")
		assertFieldType("DateTimeField", "time.Time")
		assertFieldType("TimeField", "orm.Time")
		if idbIsPostgres(db) {
			assertFieldType("GenIPAddressField", "netip.Addr")
			assertFieldType("UUIDField", "orm.UUID")
		} else {
			assertFieldType("GenIPAddressField", "string `orm:\"max_length=39\"`")
			assertFieldType("UUIDField", "string `orm:\"max_length=32\"`")
		}
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_json_field
func TestInspectDBJSONField(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_jsonfieldcolumntype")
		idbIn(t, out, "JSONField json.RawMessage\n")
		idbIn(t, out, "NullJSONField *json.RawMessage `orm:\"blank\"`")
		idbIn(t, out, "\"encoding/json\"")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_db_comments
func TestInspectDBDbComments(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !db.Features().Comments {
			t.Skip("Database doesn't support feature(s): supports_comments")
		}
		out := idbInspect(t, db, nil, "inspectdb_dbcomment")
		idbIn(t, out, "Rank int32 `orm:\"db_comment='Rank' column comment\"`")
		idbIn(t, out, " TableComment: \"Custom table comment\",")
	})
}

// idbCollationTable creates the table of a model with a column of type in
// the non-default collation of the tests and returns the collation.
//
// Go: the collation of a tag is fixed, while the collation of the tests
// depends on the database, so the test creates the table with SQL.
func idbCollationTable(t *testing.T, db *orm.DB, table, column, columnType string) string {
	t.Helper()
	collation := djangotest.CollationFor(db, "non_default")
	idbExec(t, db, `CREATE TABLE "`+table+`" ("id" integer NOT NULL PRIMARY KEY, "`+column+`" `+
		columnType+` COLLATE "`+collation+`" NOT NULL)`)
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DROP TABLE "`+table+`"`) })
	return collation
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_char_field_db_collation
func TestInspectDBCharFieldDbCollation(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		collation := idbCollationTable(t, db, "inspectdb_charfielddbcollation", "char_field", "varchar(10)")
		out := idbInspect(t, db, nil, "inspectdb_charfielddbcollation")
		idbIn(t, out, "CharField string `orm:\"max_length=10;db_collation="+collation+"\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_text_field_db_collation
func TestInspectDBTextFieldDbCollation(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		collation := idbCollationTable(t, db, "inspectdb_textfielddbcollation", "text_field", "text")
		out := idbInspect(t, db, nil, "inspectdb_textfielddbcollation")
		idbIn(t, out, "TextField string `orm:\"type=text;db_collation="+collation+"\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_char_field_unlimited
func TestInspectDBCharFieldUnlimited(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !idbIsPostgres(db) {
			t.Skip("Database doesn't support feature(s): supports_unlimited_charfield")
		}
		out := idbInspect(t, db, nil, "inspectdb_charfieldunlimited")
		idbIn(t, out, "CharField string `orm:\"max_length=none\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_number_field_types
//
// Go: djangogo's auto primary key is a BigAutoField, which comes back as an
// int64 named ID. PostgreSQL has no unsigned columns, so its positive
// integers come back as signed ones, as Django's introspected_field_types
// map them.
func TestInspectDBNumberFieldTypes(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		assertFieldType := idbFieldTypes(t, db)
		assertFieldType("ID", "int64")
		assertFieldType("BigIntField", "int64 `orm:\"type=bigint\"`")
		assertFieldType("BoolField", "bool")
		assertFieldType("NullBoolField", "*bool `orm:\"blank\"`")
		if idbIsPostgres(db) {
			assertFieldType("DecimalField", "orm.Decimal `orm:\"max_digits=6;decimal_places=1\"`")
		} else {
			assertFieldType("DecimalField", "orm.Decimal `orm:\"max_digits=10;decimal_places=5\"` "+
				"// max_digits and decimal_places have been guessed, as this database handles decimal fields as float")
		}
		assertFieldType("FloatField", "float64")
		assertFieldType("IntField", "int32")
		assertFieldType("SmallIntField", "int16")
		if idbIsPostgres(db) {
			assertFieldType("PosIntField", "int32")
			assertFieldType("PosBigIntField", "int64 `orm:\"type=bigint\"`")
			assertFieldType("PosSmallIntField", "int16")
		} else {
			assertFieldType("PosIntField", "uint32")
			assertFieldType("PosBigIntField", "uint64")
			assertFieldType("PosSmallIntField", "uint16")
		}
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_attribute_name_not_python_keyword
//
// Go: a field name is never a Go keyword, as it is exported, so the column
// from_id of a foreign key keeps the name From and needs no column tag. A
// model that a field names later in the file needs no quotes.
func TestInspectDBAttributeNameNotPythonKeyword(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, idbTablesOnly)
		// Recursive foreign keys name the model itself.
		idbIn(t, out, "Parent orm.FK[InspectdbPeople] `orm:\"on_delete=do_nothing\"`")
		idbIn(t, out, "From orm.FK[InspectdbPeople] `orm:\"on_delete=do_nothing\"`")
		idbNotIn(t, out, "FromField")
		idbIn(t, out, "PeoplePk orm.O2O[InspectdbPeople] `orm:\"pk;on_delete=do_nothing\"`")
		idbIn(t, out, "PeopleUnique orm.O2O[InspectdbPeople] `orm:\"on_delete=do_nothing\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_foreign_key_to_field
func TestInspectDBForeignKeyToField(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_foreignkeytofield")
		idbIn(t, out, "ToFieldFk orm.FK[InspectdbPeoplemoredata] `orm:\"on_delete=do_nothing;to_field=people_unique_id\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_digits_column_name_introspection
func TestInspectDBDigitsColumnNameIntrospection(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_digitsincolumnname")
		idbNotIn(t, out, " 123 string")
		idbIn(t, out, "Number123 string `orm:\"column=123;max_length=11\"`")
		idbNotIn(t, out, " 4extra string")
		idbIn(t, out, "Number4extra string `orm:\"column=4extra;max_length=11\"`")
		idbNotIn(t, out, " 45extra string")
		idbIn(t, out, "Number45extra string `orm:\"column=45extra;max_length=11\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_special_column_name_introspection
func TestInspectDBSpecialColumnNameIntrospection(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, idbSpecialTableOnly)
		idbIn(t, out, "Field int32\n")
		idbIn(t, out, "FieldField int32 `orm:\"column=Field_\"`")
		idbIn(t, out, "FieldField0 int32 `orm:\"column=Field__\"`")
		idbIn(t, out, "FieldField1 int32 `orm:\"column=__field\"`")
		idbIn(t, out, "PrcX int32 `orm:\"column=prc(%) x\"`")
		idbIn(t, out, "Tamaño int32\n")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_table_name_introspection
func TestInspectDBTableNameIntrospection(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, idbSpecialTableOnly)
		idbIn(t, out, "type InspectdbSpecialTableName struct {")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_custom_normalize_table_name
//
// Go: the hook ModelName of the command takes the place of an override of
// normalize_table_name in a subclass.
func TestInspectDBCustomNormalizeTableName(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		c, cmd := newInspectDB(t, db)
		cmd.TableNameFilter = func(table string) bool { return strings.HasPrefix(table, "inspectdb_pascal") }
		cmd.ModelName = func(table string) string { return strings.Split(table, ".")[1] }
		idbIn(t, c.call("inspectdb"), "type PascalCase struct {")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_table_with_func_unique_constraint
func TestInspectDBTableWithFuncUniqueConstraint(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_funcuniqueconstraint")
		idbIn(t, out, "type InspectdbFuncuniqueconstraint struct {")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_managed_models
func TestInspectDBManagedModels(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_columntypes")
		idbIn(t, out, " Unmanaged: true,\n")
	})
}

// idbUniqueTogetherRe matches the UniqueTogether line of a Meta method,
// Django's unique_re.
var idbUniqueTogetherRe = regexp.MustCompile(`UniqueTogether: \[\]\[\]string\{(.+)\},`)

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_unique_together_meta
func TestInspectDBUniqueTogetherMeta(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_uniquetogether")
		matches := idbUniqueTogetherRe.FindAllStringSubmatch(out, -1)
		// There is one UniqueTogether line.
		if len(matches) != 1 {
			t.Fatalf("got %d UniqueTogether lines in:\n%s", len(matches), out)
		}
		fields := matches[0][1]
		// Fields whose names derive their columns.
		idbIn(t, fields, `{"Field1", "Field2"}`)
		// Fields from columns whose names are Python keywords.
		idbIn(t, fields, `{"From", "Field1"}`)
		// Fields whose names normalize to the same Go name and hence are
		// given an integer suffix.
		idbIn(t, fields, `{"NonUniqueColumn", "NonUniqueColumn0"}`)
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_unsupported_unique_together
func TestInspectDBUnsupportedUniqueTogether(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !idbIsPostgres(db) {
			t.Skip("PostgreSQL specific SQL")
		}
		idbExec(t, db, "CREATE UNIQUE INDEX Findex ON inspectdb_peoplemoredata "+
			"(id, people_unique_id, COALESCE(message_id, -1))")
		t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DROP INDEX Findex") })
		out := idbInspect(t, db, func(table string) bool { return strings.HasPrefix(table, "inspectdb_peoplemoredata") })
		idbIn(t, out, "// A unique constraint could not be introspected.")
		matches := idbUniqueTogetherRe.FindAllStringSubmatch(out, -1)
		got := make([]string, 0, len(matches))
		for _, m := range matches {
			got = append(got, m[1])
		}
		djangotest.AssertEqual(t, got, []string{`{"ID", "PeopleUnique"}`})
	})
}

// No Go counterpart: tests/inspectdb/tests.py::InspectDBTestCase.test_custom_fields
// patches the class attribute data_types_reverse of the introspection of
// SQLite; DB.FieldType has no map to patch.

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_introspection_errors
//
// Go: DB.TableList cannot be patched, so the table that does not exist
// comes from the arguments.
func TestInspectDBIntrospectionErrors(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "nonexistent")
		idbIn(t, out, "// Unable to inspect table 'nonexistent'")
		// The error message depends on the backend.
		idbIn(t, out, "// The error was:")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTestCase.test_same_relations
func TestInspectDBSameRelations(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		out := idbInspect(t, db, nil, "inspectdb_message")
		idbIn(t, out, "Author orm.FK[InspectdbPeople] `orm:\"on_delete=do_nothing;related_name=inspectdbmessage_author_set\"`")
	})
}

// No Django test exists: the output is a Go file that parses, with the
// package of --package and the imports of the types of its fields, the
// standard library first.
func TestInspectDBGoSource(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		c, cmd := newInspectDB(t, db)
		cmd.TableNameFilter = idbTablesOnly
		out := c.call("inspectdb", "--package", "legacy")
		file, err := parser.ParseFile(token.NewFileSet(), "models.go", out, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, out)
		}
		djangotest.AssertEqual(t, file.Name.Name, "legacy")
		imports := make([]string, 0, len(file.Imports))
		for _, spec := range file.Imports {
			imports = append(imports, spec.Path.Value)
		}
		want := []string{`"encoding/json"`, `"time"`, `"github.com/oliverhaas/djangogo/orm"`}
		if idbIsPostgres(db) {
			want = []string{`"encoding/json"`, `"net/netip"`, `"time"`, `"github.com/oliverhaas/djangogo/orm"`}
		}
		idbIn(t, out, "\t\"time\"\n\n\t\"github.com/oliverhaas/djangogo/orm\"\n")
		djangotest.AssertEqual(t, imports, want)
		if _, err := parser.ParseFile(token.NewFileSet(), "models.go", out, 0); err != nil {
			t.Fatalf("parse: %v\n%s", err, out)
		}
		idbIn(t, out, "func (InspectdbPeople) Meta() orm.Meta {")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_include_views
func TestInspectDBIncludeViews(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		idbExec(t, db, "CREATE VIEW inspectdb_people_view AS SELECT id, name FROM inspectdb_people")
		t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DROP VIEW inspectdb_people_view") })
		viewModel := "type InspectdbPeopleView struct {"
		viewManaged := "Unmanaged: true, // Created from a view."
		noViews := idbInspect(t, db, idbViewsOnly)
		idbNotIn(t, noViews, viewModel)
		idbNotIn(t, noViews, viewManaged)
		withViews := idbInspect(t, db, idbViewsOnly, "--include-views")
		idbIn(t, withViews, viewModel)
		idbIn(t, withViews, viewManaged)
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_include_materialized_views
func TestInspectDBIncludeMaterializedViews(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !idbIsPostgres(db) {
			t.Skip("Database doesn't support feature(s): can_introspect_materialized_views")
		}
		idbExec(t, db, "CREATE MATERIALIZED VIEW inspectdb_people_materialized AS SELECT id, name FROM inspectdb_people")
		t.Cleanup(func() {
			_, _ = db.Exec(context.Background(), "DROP MATERIALIZED VIEW inspectdb_people_materialized")
		})
		viewModel := "type InspectdbPeopleMaterialized struct {"
		viewManaged := "Unmanaged: true, // Created from a view."
		noViews := idbInspect(t, db, idbViewsOnly)
		idbNotIn(t, noViews, viewModel)
		idbNotIn(t, noViews, viewManaged)
		withViews := idbInspect(t, db, idbViewsOnly, "--include-views")
		idbIn(t, withViews, viewModel)
		idbIn(t, withViews, viewManaged)
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_include_partitions
func TestInspectDBIncludePartitions(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !idbIsPostgres(db) {
			t.Skip("PostgreSQL specific SQL")
		}
		idbExec(t, db,
			"CREATE TABLE inspectdb_partition_parent (name text not null) PARTITION BY LIST (left(upper(name), 1))",
			"CREATE TABLE inspectdb_partition_child PARTITION OF inspectdb_partition_parent FOR VALUES IN ('A', 'B', 'C')")
		t.Cleanup(func() {
			_, _ = db.Exec(context.Background(), "DROP TABLE IF EXISTS inspectdb_partition_child")
			_, _ = db.Exec(context.Background(), "DROP TABLE IF EXISTS inspectdb_partition_parent")
		})
		parent := "type InspectdbPartitionParent struct {"
		child := "type InspectdbPartitionChild struct {"
		managed := "Unmanaged: true, // Created from a partition."
		noPartitions := idbInspect(t, db, idbTablesOnly)
		idbIn(t, noPartitions, parent)
		idbNotIn(t, noPartitions, child)
		idbNotIn(t, noPartitions, managed)
		withPartitions := idbInspect(t, db, idbTablesOnly, "--include-partitions")
		idbIn(t, withPartitions, parent)
		idbIn(t, withPartitions, child)
		idbIn(t, withPartitions, managed)
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_foreign_data_wrapper
func TestInspectDBForeignDataWrapper(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		if !idbIsPostgres(db) {
			t.Skip("PostgreSQL specific SQL")
		}
		idbExec(t, db,
			"CREATE EXTENSION IF NOT EXISTS file_fdw",
			"CREATE SERVER inspectdb_server FOREIGN DATA WRAPPER file_fdw",
			`CREATE FOREIGN TABLE inspectdb_iris_foreign_table (
				petal_length real,
				petal_width real,
				sepal_length real,
				sepal_width real
			) SERVER inspectdb_server OPTIONS (
				program 'echo 1,2,3,4',
				format 'csv'
			)`)
		t.Cleanup(func() {
			ctx := context.Background()
			_, _ = db.Exec(ctx, "DROP FOREIGN TABLE IF EXISTS inspectdb_iris_foreign_table")
			_, _ = db.Exec(ctx, "DROP SERVER IF EXISTS inspectdb_server")
			_, _ = db.Exec(ctx, "DROP EXTENSION IF EXISTS file_fdw")
		})
		out := idbInspect(t, db, idbTablesOnly)
		idbIn(t, out, "type InspectdbIrisForeignTable struct {")
		idbIn(t, out, "Unmanaged: true,")
	})
}

// idbCompositePKTable creates the table of Django's CompositePKModel with
// SQL.
//
// Go: djangogo has no composite primary keys, so no model creates the table.
func idbCompositePKTable(t *testing.T, db *orm.DB) {
	t.Helper()
	idbExec(t, db, "CREATE TABLE inspectdb_compositepkmodel (column_1 integer NOT NULL, "+
		"column_2 integer NOT NULL, PRIMARY KEY (column_1, column_2))")
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DROP TABLE inspectdb_compositepkmodel") })
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_composite_primary_key
//
// Go: djangogo has no CompositePrimaryKey; the model notes the columns of
// the key in a comment.
func TestInspectDBCompositePrimaryKey(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		idbCompositePKTable(t, db)
		out := idbInspect(t, db, nil, "inspectdb_compositepkmodel")
		idbIn(t, out, "// The primary key has more than one column, which djangogo does not support: column_1, column_2.")
		idbIn(t, out, "Column1 int32 `orm:\"column=column_1\"`")
		idbIn(t, out, "Column2 int32 `orm:\"column=column_2\"`")
	})
}

// Ported from Django: tests/inspectdb/tests.py::InspectDBTransactionalTests.test_composite_primary_key_not_unique_together
func TestInspectDBCompositePrimaryKeyNotUniqueTogether(t *testing.T) {
	djangotest.EachDB(t, idbApps(), func(t *testing.T, db *orm.DB) {
		idbCompositePKTable(t, db)
		idbNotIn(t, idbInspect(t, db, nil, "inspectdb_compositepkmodel"), "UniqueTogether")
	})
}
