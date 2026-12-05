package migrations_test

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The Go counterpart of Field.deconstruct is the FieldState of a field: the
// migration state records it, and a migration writes it as a literal. The
// tests compare that literal. The state records the attributes with a
// meaning for the schema, and records them always, also with the value of
// the field class: a migration file does not depend on the defaults of a
// field class. Attributes without a meaning for the schema (choices,
// upload_to, protocol, related names, limit_choices_to, editable) stay out of
// the state, so a change to one of them needs no migration.

// fdApp is the app label of the models of the field deconstruction tests.
const fdApp = "field_deconstruction"

// fdSources returns the FieldState literals that a migration writes for the
// fields of the model, by Go field name. models holds the model and the
// models its relations point to.
func fdSources(t *testing.T, model string, models ...any) map[string]string {
	t.Helper()
	state := stateFromModels(t, fdApp, models...)
	out := map[string]string{}
	for _, f := range modelOf(t, state, fdApp, model).Fields {
		src, err := migrations.FieldSource(f)
		if err != nil {
			t.Fatalf("FieldSource %s: %v", f.Name, err)
		}
		out[f.Name] = src
	}
	return out
}

// fdPermission is the target of the relations, auth.Permission in Django.
type fdPermission struct {
	ID       int64
	Name     string `orm:"max_length=255"`
	Codename string `orm:"max_length=100;unique"`
}

// fdName is a model with a field and a foreign key.
type fdName struct {
	ID            int64
	IsAwesomeTest string               `orm:"max_length=65"`
	Author        orm.FK[fdPermission] `orm:"on_delete=cascade"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_name
//
// Go: a field has the name of its struct field from the start.
func TestFieldDeconstructionName(t *testing.T) {
	got := fdSources(t, "fdName", &fdPermission{}, &fdName{})
	djangotest.AssertEqual(t, strings.HasPrefix(got["IsAwesomeTest"], `Name: "IsAwesomeTest", `), true)
	djangotest.AssertEqual(t, strings.HasPrefix(got["Author"], `Name: "Author", `), true)
}

// fdTablespace has a field without a tablespace and one with.
type fdTablespace struct {
	ID int64
	A  string `orm:"max_length=65"`
	B  string `orm:"max_length=65;db_tablespace=foo"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_db_tablespace
//
// Go: Django's test sets DEFAULT_DB_TABLESPACE, which is no setting; the
// default tablespaces of a registry, DEFAULT_TABLESPACE and
// DEFAULT_INDEX_TABLESPACE, stand in for it.
func TestFieldDeconstructionDBTablespace(t *testing.T) {
	want := map[string]string{
		"A": `Name: "A", Column: "a", Kind: orm.KindChar, MaxLength: 65`,
		"B": `Name: "B", Column: "b", Kind: orm.KindChar, MaxLength: 65, DBTablespace: "foo"`,
	}
	got := fdSources(t, "fdTablespace", &fdTablespace{})
	djangotest.AssertEqual(t, got["A"], want["A"])
	djangotest.AssertEqual(t, got["B"], want["B"])
	// With default tablespaces.
	reg := orm.NewRegistry()
	reg.SetDefaultTablespaces("foo", "foo")
	if _, err := reg.RegisterApp(fdApp, &fdTablespace{}); err != nil {
		t.Fatalf("RegisterApp: %v", err)
	}
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	reg.Freeze()
	for _, f := range modelOf(t, migrations.StateFromRegistry(reg), fdApp, "fdTablespace").Fields {
		src, err := migrations.FieldSource(f)
		if err != nil {
			t.Fatalf("FieldSource %s: %v", f.Name, err)
		}
		if f.Name != "ID" {
			djangotest.AssertEqual(t, src, want[f.Name])
		}
	}
}

// fdAuto has an auto primary key.
type fdAuto struct {
	ID int64 `orm:"pk;type=auto"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_auto_field
func TestFieldDeconstructionAutoField(t *testing.T) {
	got := fdSources(t, "fdAuto", &fdAuto{})
	djangotest.AssertEqual(t, got["ID"], `Name: "ID", Column: "id", Kind: orm.KindAuto, PrimaryKey: true`)
}

// fdBigInt has a big integer field.
type fdBigInt struct {
	ID int64
	A  int64 `orm:"type=bigint"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_big_integer_field
func TestFieldDeconstructionBigIntegerField(t *testing.T) {
	got := fdSources(t, "fdBigInt", &fdBigInt{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindBigInt`)
}

// fdBool has boolean fields.
type fdBool struct {
	ID int64
	A  bool
	B  bool `orm:"default=true"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_boolean_field
func TestFieldDeconstructionBooleanField(t *testing.T) {
	got := fdSources(t, "fdBool", &fdBool{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindBool`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindBool, Default: true`)
}

// fdChar has char fields.
type fdChar struct {
	ID int64
	A  string `orm:"max_length=65"`
	B  string `orm:"max_length=65;null;blank"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_char_field
func TestFieldDeconstructionCharField(t *testing.T) {
	got := fdSources(t, "fdChar", &fdChar{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindChar, MaxLength: 65`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindChar, Null: true, MaxLength: 65, Blank: true`)
}

// fdCharChoices has a char field with choices.
type fdCharChoices struct {
	ID int64
	A  string `orm:"max_length=1"`
}

// Meta gives A its choices.
func (fdCharChoices) Meta() orm.Meta {
	return orm.Meta{Choices: map[string][]orm.Choice{"A": {{Value: "A", Label: "One"}, {Value: "B", Label: "Two"}}}}
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_char_field_choices
//
// Go: the choices stay out of the state.
func TestFieldDeconstructionCharFieldChoices(t *testing.T) {
	got := fdSources(t, "fdCharChoices", &fdCharChoices{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindChar, MaxLength: 1`)
}

// No Go counterpart: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_choices_iterator
// and tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_choices_iterable: Meta.Choices holds a slice, not a Python
// iterator or string.

// fdChoicesFunc has an integer field with choices from a function.
type fdChoicesFunc struct {
	ID int64
	A  int32
}

// Meta gives A its choices from a function.
func (fdChoicesFunc) Meta() orm.Meta {
	return orm.Meta{ChoicesFunc: map[string]func() []orm.Choice{"A": func() []orm.Choice {
		return []orm.Choice{{Value: "0", Label: "0"}, {Value: "1", Label: "1"}, {Value: "2", Label: "2"}}
	}}}
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_choices_callable
//
// Go: Meta.ChoicesFunc gives the function, and the choices stay out of the
// state.
func TestFieldDeconstructionChoicesCallable(t *testing.T) {
	got := fdSources(t, "fdChoicesFunc", &fdChoicesFunc{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindInt`)
}

// No Go counterpart: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_csi_field:
// CommaSeparatedIntegerField is a removed field that Django keeps for old
// migrations.

// fdDate has date fields.
type fdDate struct {
	ID int64
	A  orm.Date
	B  orm.Date `orm:"auto_now"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_date_field
//
// Go: auto_now makes the field blank, and the state records that.
func TestFieldDeconstructionDateField(t *testing.T) {
	got := fdSources(t, "fdDate", &fdDate{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindDate`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindDate, Blank: true, AutoNow: true`)
}

// fdDateTime has datetime fields.
type fdDateTime struct {
	ID int64
	A  time.Time
	B  time.Time `orm:"auto_now_add"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_datetime_field
//
// Go: a tag with both auto_now and auto_now_add is refused, as the check
// fields.E160 reports it, so that part has no counterpart.
func TestFieldDeconstructionDatetimeField(t *testing.T) {
	got := fdSources(t, "fdDateTime", &fdDateTime{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindDateTime`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindDateTime, Blank: true, AutoNowAdd: true`)
}

// fdDecimal has decimal fields.
type fdDecimal struct {
	ID int64
	A  orm.Decimal `orm:"max_digits=5;decimal_places=2"`
	B  orm.Decimal `orm:"max_digits=5;decimal_places=0"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_decimal_field
func TestFieldDeconstructionDecimalField(t *testing.T) {
	got := fdSources(t, "fdDecimal", &fdDecimal{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindDecimal, MaxDigits: 5, DecimalPlaces: 2`)
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_decimal_field_0_decimal_places
//
// Go: the writer leaves out a zero, and the zero value of DecimalPlaces is
// decimal_places=0.
func TestFieldDeconstructionDecimalField0DecimalPlaces(t *testing.T) {
	got := fdSources(t, "fdDecimal", &fdDecimal{})
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindDecimal, MaxDigits: 5`)
}

// fdEmail has email fields.
type fdEmail struct {
	ID int64
	A  string `orm:"type=email"`
	B  string `orm:"type=email;max_length=255"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_email_field
func TestFieldDeconstructionEmailField(t *testing.T) {
	got := fdSources(t, "fdEmail", &fdEmail{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindEmail, MaxLength: 254`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindEmail, MaxLength: 255`)
}

// fdFile has file fields.
type fdFile struct {
	ID int64
	A  orm.FieldFile `orm:"upload_to=foo/bar"`
	B  orm.FieldFile `orm:"upload_to=foo/bar;max_length=200"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_file_field
//
// Go: upload_to stays out of the state.
func TestFieldDeconstructionFileField(t *testing.T) {
	got := fdSources(t, "fdFile", &fdFile{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindFile, MaxLength: 100`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindFile, MaxLength: 200`)
}

// fdFilePath has file path fields.
type fdFilePath struct {
	ID int64
	A  string `orm:"type=filepath;match=.*\\.txt$"`
	B  string `orm:"type=filepath;recursive;allow_folders;max_length=123"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_file_path_field
//
// Go: match, recursive and allow_folders stay out of the state.
func TestFieldDeconstructionFilePathField(t *testing.T) {
	got := fdSources(t, "fdFilePath", &fdFilePath{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindFilePath, MaxLength: 100`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindFilePath, MaxLength: 123`)
}

// fdFloat has a float field.
type fdFloat struct {
	ID int64
	A  float64
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_float_field
func TestFieldDeconstructionFloatField(t *testing.T) {
	got := fdSources(t, "fdFloat", &fdFloat{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindFloat`)
}

// fdFK has foreign keys with the options of the Django test.
type fdFK struct {
	ID int64
	A  orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=fd_a"`
	B  orm.FK[fdPermission] `orm:"on_delete=set_null;null;related_name=fd_b"`
	C  orm.FK[fdPermission] `orm:"on_delete=cascade;to_field=codename;related_name=fd_c"`
	D  orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=foobar"`
	E  orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=fd_e;related_query_name=foobar"`
	F  orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=fd_f"`
	G  orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=fd_g;unique"`
}

// Meta limits the choices of F.
func (fdFK) Meta() orm.Meta {
	return orm.Meta{LimitChoicesTo: map[string]orm.Cond{"F": orm.Q("name", "bar")}}
}

// fdFKTarget is the label of fdPermission in the state.
const fdFKTarget = `RelTo: "field_deconstruction.fdPermission"`

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_foreign_key
//
// Go: related_name, related_query_name and limit_choices_to stay out of the
// state, and a foreign key with to_field has the column type of that field.
// A relation names the model that replaces a swapped model, so there
// is no setting_name.
func TestFieldDeconstructionForeignKey(t *testing.T) {
	got := fdSources(t, "fdFK", &fdPermission{}, &fdFK{})
	for _, name := range []string{"A", "D", "E", "F"} {
		col := strings.ToLower(name) + "_id"
		djangotest.AssertEqual(t, got[name], `Name: "`+name+`", Column: "`+col+`", Kind: orm.KindInt, RelKind: orm.RelFK, `+
			fdFKTarget+`, RelOnDelete: orm.OnDeleteCascade`)
	}
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b_id", Kind: orm.KindInt, Null: true, RelKind: orm.RelFK, `+
		fdFKTarget+`, RelOnDelete: orm.OnDeleteSetNull`)
	djangotest.AssertEqual(t, got["C"], `Name: "C", Column: "c_id", Kind: orm.KindChar, MaxLength: 100, RelKind: orm.RelFK, `+
		fdFKTarget+`, RelToField: "Codename", RelOnDelete: orm.OnDeleteCascade`)
	djangotest.AssertEqual(t, got["G"], `Name: "G", Column: "g_id", Kind: orm.KindInt, Unique: true, RelKind: orm.RelFK, `+
		fdFKTarget+`, RelOnDelete: orm.OnDeleteCascade`)
}

// No Go counterpart: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_foreign_key_swapped,
// tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_many_to_many_field_swapped: a relation names the model that replaces
// a swapped model, and there is no setting_name.

// fdO2O has one-to-one fields with the options of the Django test.
type fdO2O struct {
	ID int64
	A  orm.O2O[fdPermission] `orm:"on_delete=cascade;related_name=fd_o2o_a"`
	B  orm.O2O[fdPermission] `orm:"on_delete=set_null;null;related_name=fd_o2o_b"`
	C  orm.O2O[fdPermission] `orm:"on_delete=cascade;to_field=codename;related_name=fd_o2o_c"`
	D  orm.O2O[fdPermission] `orm:"on_delete=cascade;related_name=fd_o2o_d;unique"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_one_to_one
//
// Go: the state records that a one-to-one field is unique.
func TestFieldDeconstructionOneToOne(t *testing.T) {
	got := fdSources(t, "fdO2O", &fdPermission{}, &fdO2O{})
	for _, name := range []string{"A", "D"} {
		col := strings.ToLower(name) + "_id"
		djangotest.AssertEqual(t, got[name], `Name: "`+name+`", Column: "`+col+`", Kind: orm.KindInt, Unique: true, RelKind: orm.RelO2O, `+
			fdFKTarget+`, RelOnDelete: orm.OnDeleteCascade`)
	}
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b_id", Kind: orm.KindInt, Null: true, Unique: true, RelKind: orm.RelO2O, `+
		fdFKTarget+`, RelOnDelete: orm.OnDeleteSetNull`)
	djangotest.AssertEqual(t, got["C"], `Name: "C", Column: "c_id", Kind: orm.KindChar, Unique: true, MaxLength: 100, RelKind: orm.RelO2O, `+
		fdFKTarget+`, RelToField: "Codename", RelOnDelete: orm.OnDeleteCascade`)
}

// fdImage has an image field with dimension fields.
type fdImage struct {
	ID     int64
	A      orm.FieldFile `orm:"type=image;upload_to=foo/barness;width_field=Width;height_field=Height"`
	Width  int32
	Height int32
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_image_field
//
// Go: upload_to, width_field and height_field stay out of the state.
func TestFieldDeconstructionImageField(t *testing.T) {
	got := fdSources(t, "fdImage", &fdImage{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindImage, MaxLength: 100`)
}

// fdInt has an integer field.
type fdInt struct {
	ID int64
	A  int32
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_integer_field
func TestFieldDeconstructionIntegerField(t *testing.T) {
	got := fdSources(t, "fdInt", &fdInt{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindInt`)
}

// No Go counterpart: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_ip_address_field:
// IPAddressField is a removed field that Django keeps for old migrations.

// fdIP has generic IP address fields.
type fdIP struct {
	ID int64
	A  netip.Addr
	B  netip.Addr `orm:"protocol=ipv6"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_generic_ip_address_field
//
// Go: protocol stays out of the state.
func TestFieldDeconstructionGenericIPAddressField(t *testing.T) {
	got := fdSources(t, "fdIP", &fdIP{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindGenericIPAddress`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindGenericIPAddress`)
}

// fdM2M has many-to-many fields with the options of the Django test.
type fdM2M struct {
	ID int64
	A  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_a"`
	B  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_b;through=fdMembership"`
	C  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_c;through=fdMembership;through_fields=owner,permission"`
	D  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_d;db_table=custom_table"`
	E  orm.M2M[fdPermission] `orm:"related_name=custom_table"`
	F  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_f;related_query_name=foobar"`
	G  orm.M2M[fdPermission] `orm:"related_name=fd_m2m_g"`
}

// Meta limits the choices of G.
func (fdM2M) Meta() orm.Meta {
	return orm.Meta{LimitChoicesTo: map[string]orm.Cond{"G": orm.Q("name", "bar")}}
}

// fdMembership is the through model of fdM2M.
type fdMembership struct {
	ID         int64
	Owner      orm.FK[fdM2M]        `orm:"on_delete=cascade"`
	Permission orm.FK[fdPermission] `orm:"on_delete=cascade;related_name=fd_memberships"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_many_to_many_field
//
// Go: related_name, related_query_name and limit_choices_to stay out of the
// state. through_fields are the Go names of the two foreign keys.
func TestFieldDeconstructionManyToManyField(t *testing.T) {
	got := fdSources(t, "fdM2M", &fdPermission{}, &fdM2M{}, &fdMembership{})
	for _, name := range []string{"A", "E", "F", "G"} {
		djangotest.AssertEqual(t, got[name], `Name: "`+name+`", RelKind: orm.RelM2M, `+fdFKTarget)
	}
	djangotest.AssertEqual(t, got["B"], `Name: "B", RelKind: orm.RelM2M, `+fdFKTarget+
		`, RelThrough: "field_deconstruction.fdMembership"`)
	djangotest.AssertEqual(t, got["C"], `Name: "C", RelKind: orm.RelM2M, `+fdFKTarget+
		`, RelThrough: "field_deconstruction.fdMembership", RelThroughFields: [2]string{"Owner", "Permission"}`)
	djangotest.AssertEqual(t, got["D"], `Name: "D", RelKind: orm.RelM2M, `+fdFKTarget+`, RelDBTable: "custom_table"`)
}

// fdMyModel has many-to-many fields to itself.
type fdMyModel struct {
	ID             int64
	Flag           bool               `orm:"default=true"`
	M2M            orm.M2M[fdMyModel] `orm:"related_name=+"`
	M2MRelatedName orm.M2M[fdMyModel] `orm:"related_query_name=custom_query_name"`
}

// Meta limits the choices of M2MRelatedName.
func (fdMyModel) Meta() orm.Meta {
	return orm.Meta{LimitChoicesTo: map[string]orm.Cond{"M2MRelatedName": orm.Q("flag", true)}}
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_many_to_many_field_related_name
//
// Go: the state records that a many-to-many field to its own model is
// symmetrical, and leaves out related_query_name and limit_choices_to.
func TestFieldDeconstructionManyToManyFieldRelatedName(t *testing.T) {
	got := fdSources(t, "fdMyModel", &fdMyModel{})
	for _, name := range []string{"M2M", "M2MRelatedName"} {
		djangotest.AssertEqual(t, got[name], `Name: "`+name+`", RelKind: orm.RelM2M, `+
			`RelTo: "field_deconstruction.fdMyModel", RelSymmetrical: true`)
	}
}

// fdPositive has positive integer fields.
type fdPositive struct {
	ID int64
	A  uint32
	B  uint16
	C  uint64
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_positive_integer_field
func TestFieldDeconstructionPositiveIntegerField(t *testing.T) {
	got := fdSources(t, "fdPositive", &fdPositive{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindPositiveInt`)
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_positive_small_integer_field
func TestFieldDeconstructionPositiveSmallIntegerField(t *testing.T) {
	got := fdSources(t, "fdPositive", &fdPositive{})
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindPositiveSmallInt`)
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_positive_big_integer_field
func TestFieldDeconstructionPositiveBigIntegerField(t *testing.T) {
	got := fdSources(t, "fdPositive", &fdPositive{})
	djangotest.AssertEqual(t, got["C"], `Name: "C", Column: "c", Kind: orm.KindPositiveBigInt`)
}

// fdSlug has slug fields.
type fdSlug struct {
	ID int64
	A  string `orm:"type=slug"`
	B  string `orm:"type=slug;index=false;max_length=231"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_slug_field
func TestFieldDeconstructionSlugField(t *testing.T) {
	got := fdSources(t, "fdSlug", &fdSlug{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindSlug, MaxLength: 50, DBIndex: true`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindSlug, MaxLength: 231`)
}

// fdSmallInt has a small integer field.
type fdSmallInt struct {
	ID int64
	A  int16
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_small_integer_field
func TestFieldDeconstructionSmallIntegerField(t *testing.T) {
	got := fdSources(t, "fdSmallInt", &fdSmallInt{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindSmallInt`)
}

// fdText has a text field.
type fdText struct {
	ID int64
	A  string `orm:"type=text"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_text_field
func TestFieldDeconstructionTextField(t *testing.T) {
	got := fdSources(t, "fdText", &fdText{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindText`)
}

// fdTime has time fields.
type fdTime struct {
	ID int64
	A  orm.Time
	B  orm.Time `orm:"auto_now"`
	C  orm.Time `orm:"auto_now_add"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_time_field
func TestFieldDeconstructionTimeField(t *testing.T) {
	got := fdSources(t, "fdTime", &fdTime{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindTime`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindTime, Blank: true, AutoNow: true`)
	djangotest.AssertEqual(t, got["C"], `Name: "C", Column: "c", Kind: orm.KindTime, Blank: true, AutoNowAdd: true`)
}

// fdURL has URL fields.
type fdURL struct {
	ID int64
	A  string `orm:"type=url"`
	B  string `orm:"type=url;max_length=231"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_url_field
func TestFieldDeconstructionURLField(t *testing.T) {
	got := fdSources(t, "fdURL", &fdURL{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindURL, MaxLength: 200`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindURL, MaxLength: 231`)
}

// fdBinary has binary fields.
type fdBinary struct {
	ID int64
	A  []byte
	B  []byte `orm:"editable=true"`
}

// Ported from Django: tests/field_deconstruction/tests.py::FieldDeconstructionTests.test_binary_field
//
// Go: editable stays out of the state.
func TestFieldDeconstructionBinaryField(t *testing.T) {
	got := fdSources(t, "fdBinary", &fdBinary{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindBinary`)
	djangotest.AssertEqual(t, got["B"], `Name: "B", Column: "b", Kind: orm.KindBinary`)
}

// fdJSON has a JSON field.
type fdJSON struct {
	ID int64
	A  json.RawMessage
}

// Ported from Django: tests/model_fields/test_jsonfield.py::TestMethods.test_deconstruct
func TestJSONFieldDeconstruct(t *testing.T) {
	got := fdSources(t, "fdJSON", &fdJSON{})
	djangotest.AssertEqual(t, got["A"], `Name: "A", Column: "a", Kind: orm.KindJSON`)
}

// fdGenerated has a stored generated field.
type fdGenerated struct {
	ID    int64
	A     int
	B     int
	Field int `orm:"generated=stored"`
}

// Meta gives Field its expression.
func (fdGenerated) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("a").Add(orm.F("b"))}}
}

// Ported from Django: tests/model_fields/test_generatedfield.py::BaseGeneratedFieldTests.test_deconstruct
//
// Go: the output field of Django is the kind of the struct field, and the
// state records the expression as Go source.
func TestGeneratedFieldDeconstruct(t *testing.T) {
	got := fdSources(t, "fdGenerated", &fdGenerated{})["Field"]
	for _, want := range []string{
		`Name: "Field", Column: "field", Kind: orm.KindInt`,
		"Generated: new(", `orm.F("a")`, `orm.F("b")`, "DBPersist: true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("FieldSource = %s, want it to hold %s", got, want)
		}
	}
}
