package checks_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::AutoFieldTests.test_valid_case
func TestAutoFieldValidCase(t *testing.T) {
	type Model struct {
		ID int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::AutoFieldTests.test_primary_key
func TestAutoFieldPrimaryKey(t *testing.T) {
	type Model struct {
		Another int64 `orm:"pk;type=int"`
		Field   int64 `orm:"type=auto"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"AutoFields must set primary_key=True.",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E100"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::AutoFieldTests.test_max_length_warning
//
// Go: an integer primary key is a BigAutoField, Django's DEFAULT_AUTO_FIELD
// of a new project.
func TestAutoFieldMaxLengthWarning(t *testing.T) {
	type Model struct {
		Auto int64 `orm:"pk;max_length=2"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		"'max_length' is ignored when used with BigAutoField.",
		checks.Hint("Remove 'max_length' from field"),
		checks.Obj("invalid_models_tests.Model.auto"),
		checks.ID("fields.W122"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::BinaryFieldTests.test_valid_default_value
//
// Go: a []byte field without a default= tag is Django's default=None.
func TestBinaryFieldValidDefaultValue(t *testing.T) {
	type Model struct {
		ID     int64
		Field1 []byte `orm:"default=test"`
		Field2 []byte
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg))
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::BinaryFieldTests.test_str_default_value
//
// Go: the default= tag of a []byte field holds bytes, so a string default
// (fields.E170) does not occur.

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_bad_max_length_value
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_str_max_length_type
//
// Go: registration refuses a max_length that is no integer, where Django's
// check reports it (fields.E121).
func TestCharFieldBadMaxLengthValue(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"max_length=bad"`
	}
	assertRegisterError(t, `invalid max_length "bad": must be a positive integer`, &Model{})
	type BoolModel struct {
		ID    int64
		Field string `orm:"max_length=true"`
	}
	assertRegisterError(t, `invalid max_length "true": must be a positive integer`, &BoolModel{})
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_str_max_length_value
//
// Go: a tag holds text, and max_length=20 is the integer 20; Django refuses
// the string "20".

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_db_collation
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::TextFieldTests.test_db_collation
//
// Go: SQLite and PostgreSQL support a collation on char and text columns
// (Django's supports_collation_on_charfield and
// supports_collation_on_textfield), so the check reports nothing.
func TestCharFieldDBCollation(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"max_length=100;db_collation=anything"`
		Text  string `orm:"type=text;db_collation=anything"`
	}
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &Model{})))
}

// collationCharRequired is the Model of
// CharFieldTests.test_db_collation_required_db_features.
type collationCharRequired struct {
	ID    int64
	Field string `orm:"max_length=100;db_collation=anything"`
}

// Meta requires collations on char fields.
func (collationCharRequired) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureCollationOnCharField}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_db_collation_required_db_features
func TestCharFieldDBCollationRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &collationCharRequired{}))
}

// collationTextRequired is the Model of
// TextFieldTests.test_db_collation_required_db_features.
type collationTextRequired struct {
	ID    int64
	Field string `orm:"type=text;db_collation=anything"`
}

// Meta requires collations on text fields.
func (collationTextRequired) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureCollationOnTextField}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::TextFieldTests.test_db_collation_required_db_features
func TestTextFieldDBCollationRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &collationTextRequired{}))
}

// No Django test exists: a db_collation tag is refused where Django's
// fields take no db_collation argument, which raises a TypeError there: on
// a field that is not a char or text field and on a relation field. An empty
// name is refused too.
func TestDBCollationRefused(t *testing.T) {
	type IntModel struct {
		ID    int64
		Field int `orm:"db_collation=nocase"`
	}
	assertRegisterError(t, "db_collation is only valid for char and text fields", &IntModel{})
	type EmptyModel struct {
		ID    int64
		Field string `orm:"max_length=10;db_collation="`
	}
	assertRegisterError(t, "db_collation must name a collation", &EmptyModel{})
	type FKModel struct {
		ID     int64
		Parent orm.FK[FKModel] `orm:"on_delete=cascade;db_collation=nocase"`
	}
	assertRegisterError(t, `"db_collation=nocase" is not valid on a relation field`, &FKModel{})
	type M2MModel struct {
		ID      int64
		Friends orm.M2M[M2MModel] `orm:"db_collation=nocase"`
	}
	assertRegisterError(t, `"db_collation=nocase" is not valid on a many-to-many field`, &M2MModel{})
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_non_iterable_choices
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_non_iterable_choices_two_letters
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_iterable_of_iterable_choices
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_containing_non_pairs
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_named_group_non_pairs
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::IntegerFieldTests.test_non_iterable_choices
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::IntegerFieldTests.test_non_iterable_choices_number
//
// Go: choices are a []orm.Choice, whose entries are a value with a label or
// a named group, so choices of another shape (fields.E004, fields.E005) do
// not compile.

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_containing_lazy
// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_named_group_lazy
//
// Go: there are no lazy translation strings; i18n is out of scope.

// ofLazyChoices is the model of CharFieldTests.test_lazy_choices.
type ofLazyChoices struct {
	ID    int64
	Field string `orm:"max_length=10"`
}

// Meta gives the choices of Field with a function.
func (ofLazyChoices) Meta() orm.Meta {
	return orm.Meta{ChoicesFunc: map[string]func() []orm.Choice{
		"Field": func() []orm.Choice {
			return []orm.Choice{{Value: "1", Label: "1"}, {Value: "2", Label: "2"}}
		},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_lazy_choices
//
// Go: Meta.ChoicesFunc gives choices that a function computes, where Django
// takes a lazy object.
func TestCharFieldLazyChoices(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ofLazyChoices{})
	assertMessages(t, modelMessages(reg))
}

// ofNamedGroup is the model of CharFieldTests.test_choices_named_group.
type ofNamedGroup struct {
	ID    int64
	Field string `orm:"max_length=10"`
}

// Choices declares two named groups and a plain choice for Field.
func (*ofNamedGroup) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Field": {
		orm.ChoiceGroup("knights", orm.Choice{Value: "L", Label: "Lancelot"}, orm.Choice{Value: "G", Label: "Galahad"}),
		orm.ChoiceGroup("wizards", orm.Choice{Value: "T", Label: "Tim the Enchanter"}),
		{Value: "R", Label: "Random character"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_named_group
func TestCharFieldChoicesNamedGroup(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ofNamedGroup{})
	assertMessages(t, modelMessages(reg))
}

// ofBadStructure is the model of
// CharFieldTests.test_choices_named_group_bad_structure: a group in a group.
type ofBadStructure struct {
	ID    int64
	Field string `orm:"max_length=10"`
}

// Choices declares a named group that holds two groups.
func (*ofBadStructure) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Field": {
		orm.ChoiceGroup("knights",
			orm.ChoiceGroup("Noble", orm.Choice{Value: "G", Label: "Galahad"}),
			orm.ChoiceGroup("Combative", orm.Choice{Value: "L", Label: "Lancelot"}),
		),
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_named_group_bad_structure
func TestCharFieldChoicesNamedGroupBadStructure(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ofBadStructure{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.",
		checks.Obj("invalid_models_tests.ofBadStructure.field"),
		checks.ID("fields.E005"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_bad_db_index_value
//
// Go: registration refuses a tag index= that is neither true nor false,
// where Django's check reports it (fields.E006).
func TestCharFieldBadDBIndexValue(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"max_length=10;index=bad"`
	}
	assertRegisterError(t, `unknown tag option "index=bad"`, &Model{})
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_bad_validators
//
// Go: a validator of Meta.Validators is a function, so a validator that is
// no function (fields.E008) does not compile.

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_too_long_char_field_under_mysql
//
// Go: MySQL is out of scope.

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DateFieldTests.test_auto_now_and_auto_now_add_raise_error
//
// Go: registration refuses the options, where Django's check reports them
// (fields.E160). A tag cannot give the default of a datetime field, so the
// port gives a date field the tag default= and a datetime field a function
// of Meta.DefaultFunc.
func TestDateFieldAutoNowAndAutoNowAddRaiseError(t *testing.T) {
	const want = "The options auto_now, auto_now_add, and default are mutually exclusive. Only one of these options may be present."
	type Both struct {
		ID    int64
		Field time.Time `orm:"auto_now;auto_now_add"`
	}
	assertRegisterError(t, want, &Both{})
	type AutoNowDefault struct {
		ID    int64
		Field orm.Date `orm:"auto_now;default=2000-01-01"`
	}
	assertRegisterError(t, want, &AutoNowDefault{})
	type AutoNowAddDefault struct {
		ID    int64
		Field orm.Date `orm:"default=2000-01-01;auto_now_add"`
	}
	assertRegisterError(t, want, &AutoNowAddDefault{})
	assertRegisterError(t, want, &ofAutoNowDefaultFunc{})
}

// ofAutoNowDefaultFunc is a model of
// DateFieldTests.test_auto_now_and_auto_now_add_raise_error: auto_now with a
// default function.
type ofAutoNowDefaultFunc struct {
	ID    int64
	Field time.Time `orm:"auto_now"`
}

// Meta gives Field a default function.
func (ofAutoNowDefaultFunc) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"Field": func(context.Context) (any, error) { return time.Now(), nil },
	}}
}

// fixedDefault is the warning of a fixed date, time or datetime default.
func fixedDefault(obj string) checks.Message {
	return checks.Warning(
		"Fixed default value provided.",
		checks.Hint("It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `timezone.Now` in Meta.DefaultFunc"),
		checks.Obj("invalid_models_tests."+obj),
		checks.ID("fields.W161"),
	)
}

// ofFixedDefaults is the model of the test_fix_default_value tests: its
// defaults are set in the metadata, since a tag cannot hold the current time.
type ofFixedDefaults struct {
	ID         int64
	DateDT     orm.Date
	DateD      orm.Date
	DateNow    orm.Date
	DateTimeDT time.Time
	DateTimeD  time.Time
	TimeDT     orm.Time
	TimeT      orm.Time
	TimeTZ     orm.Time
	TimeOld    orm.Time
}

// Meta gives DateNow a default function, Django's default=now.
func (ofFixedDefaults) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"DateNow": func(context.Context) (any, error) { return orm.DateFromTime(time.Now()), nil },
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DateFieldTests.test_fix_default_value
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DateFieldTests.test_fix_default_value_tz
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DateTimeFieldTests.test_fix_default_value
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DateTimeFieldTests.test_fix_default_value_tz
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::TimeFieldTests.test_fix_default_value
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::TimeFieldTests.test_fix_default_value_tz
//
// Go: one model holds the fields of the three tests. A time.Time carries its
// zone, so the default in another zone stands for USE_TZ=True; Django's
// timezone-aware time is a datetime in that zone. The hint names
// Meta.DefaultFunc where Django names django.utils.timezone.now.
func TestFixDefaultValue(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ofFixedDefaults{})
	set := func(name string, v any) {
		f := field(t, reg, &ofFixedDefaults{}, name)
		f.HasDefault = true
		f.Default = v
	}
	now := time.Now()
	zoned := now.In(time.FixedZone("UTC+5", 5*60*60))
	set("DateDT", zoned)
	set("DateD", orm.DateFromTime(now.UTC()))
	set("DateTimeDT", zoned)
	set("DateTimeD", orm.DateFromTime(now.UTC()))
	set("TimeDT", now)
	set("TimeT", orm.TimeFromTime(now.UTC()))
	set("TimeTZ", zoned)
	set("TimeOld", orm.TimeFromTime(now.UTC().Add(-time.Hour)))
	assertMessages(t, modelMessages(reg),
		fixedDefault("ofFixedDefaults.date_dt"),
		fixedDefault("ofFixedDefaults.date_d"),
		fixedDefault("ofFixedDefaults.date_time_dt"),
		fixedDefault("ofFixedDefaults.date_time_d"),
		fixedDefault("ofFixedDefaults.time_dt"),
		fixedDefault("ofFixedDefaults.time_t"),
		fixedDefault("ofFixedDefaults.time_tz"),
	)
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::DecimalFieldTests.test_required_attributes
//
// Go: a decimal field without max_digits and decimal_places holds numbers of
// any precision, where Django requires both (fields.E130, fields.E132).

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DecimalFieldTests.test_negative_max_digits_and_decimal_places
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DecimalFieldTests.test_bad_values_of_max_digits_and_decimal_places
//
// Go: registration refuses the first bad option, where Django's check
// reports both (fields.E131, fields.E133).
func TestDecimalFieldBadMaxDigitsAndDecimalPlaces(t *testing.T) {
	type Negative struct {
		ID    int64
		Field orm.Decimal `orm:"max_digits=-1;decimal_places=-1"`
	}
	assertRegisterError(t, `invalid max_digits "-1": must be a positive integer`, &Negative{})
	type NegativePlaces struct {
		ID    int64
		Field orm.Decimal `orm:"decimal_places=-1;max_digits=-1"`
	}
	assertRegisterError(t, `invalid decimal_places "-1": must be a non-negative integer`, &NegativePlaces{})
	type Bad struct {
		ID    int64
		Field orm.Decimal `orm:"max_digits=bad;decimal_places=bad"`
	}
	assertRegisterError(t, `invalid max_digits "bad": must be a positive integer`, &Bad{})
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DecimalFieldTests.test_decimal_places_greater_than_max_digits
//
// Go: registration refuses the options, where Django's check reports them
// (fields.E134).
func TestDecimalFieldDecimalPlacesGreaterThanMaxDigits(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.Decimal `orm:"max_digits=9;decimal_places=10"`
	}
	assertRegisterError(t, "'max_digits' must be greater or equal to 'decimal_places'.", &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::DecimalFieldTests.test_valid_field
func TestDecimalFieldValidField(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.Decimal `orm:"max_digits=10;decimal_places=10"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GenericIPAddressFieldTests.test_non_nullable_blank
func TestGenericIPAddressFieldNonNullableBlank(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"type=ip;blank"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"GenericIPAddressFields cannot have blank=True if null=False, as blank values are stored as nulls.",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E150"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::ImageFieldTests.test_pillow_installed
//
// Go: the standard library decodes images, so the error of a missing Pillow
// (fields.E210) does not occur.
func TestImageFieldPillowInstalled(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FieldFile `orm:"type=image;upload_to=somewhere"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::IntegerFieldTests.test_max_length_warning
func TestIntegerFieldMaxLengthWarning(t *testing.T) {
	type Model struct {
		ID                   int64
		Integer              int32  `orm:"max_length=2"`
		Biginteger           int64  `orm:"type=bigint;max_length=2"`
		Smallinteger         int16  `orm:"max_length=2"`
		Positiveinteger      uint32 `orm:"max_length=2"`
		Positivebiginteger   uint64 `orm:"max_length=2"`
		Positivesmallinteger uint16 `orm:"max_length=2"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	fields := []struct{ name, class string }{
		{"integer", "IntegerField"},
		{"biginteger", "BigIntegerField"},
		{"smallinteger", "SmallIntegerField"},
		{"positiveinteger", "PositiveIntegerField"},
		{"positivebiginteger", "PositiveBigIntegerField"},
		{"positivesmallinteger", "PositiveSmallIntegerField"},
	}
	want := make([]checks.Message, 0, len(fields))
	for _, f := range fields {
		want = append(want, checks.Warning(
			"'max_length' is ignored when used with "+f.class+".",
			checks.Hint("Remove 'max_length' from field"),
			checks.Obj("invalid_models_tests.Model."+f.name),
			checks.ID("fields.W122"),
		))
	}
	assertMessages(t, modelMessages(reg), want...)
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::TextFieldTests.test_max_length_warning
//
// Go: SQLite and PostgreSQL index text columns, and Django skips the test
// on a database that does (supports_index_on_text_field).

// ofUUIDGroup is the model of UUIDFieldTests.test_choices_named_group.
type ofUUIDGroup struct {
	ID    int64
	Field orm.UUID
}

// Choices declares a named group of UUID choices and a plain one.
func (*ofUUIDGroup) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{"Field": {
		orm.ChoiceGroup("knights",
			orm.ChoiceOf(orm.MustUUID("5c859437-d061-4847-b3f7-e6b78852f8c8"), "Lancelot"),
			orm.ChoiceOf(orm.MustUUID("c7853ec1-2ea3-4359-b02d-b54e8f1bcee2"), "Galahad"),
		),
		orm.ChoiceOf(orm.MustUUID("25d405be-4895-4d50-9b2e-d6695359ce47"), "Other"),
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::UUIDFieldTests.test_choices_named_group
func TestUUIDFieldChoicesNamedGroup(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ofUUIDGroup{})
	assertMessages(t, modelMessages(reg))
}

// No Go counterpart: tests/invalid_models_tests/test_ordinary_fields.py::JSONFieldTests.test_invalid_default
//
// Go: each instance decodes or copies the JSON text of the default= tag,
// so no two instances share the default (fields.E010).

// ofJSONCallable is the model of JSONFieldTests.test_valid_callable_default.
type ofJSONCallable struct {
	ID    int64
	Field map[string]any `orm:"type=json"`
}

// Meta gives Field a default function.
func (ofJSONCallable) Meta() orm.Meta {
	return orm.Meta{DefaultFunc: map[string]orm.ValueFunc{
		"Field": func(context.Context) (any, error) { return map[string]any{"it": "works"}, nil },
	}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::JSONFieldTests.test_valid_default
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::JSONFieldTests.test_valid_default_none
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::JSONFieldTests.test_valid_callable_default
//
// Go: a JSON field without a default= tag is Django's default=None.
func TestJSONFieldValidDefault(t *testing.T) {
	type Model struct {
		ID    int64
		Field map[string]any `orm:"type=json;default={}"`
	}
	type ModelNone struct {
		ID    int64
		Field map[string]any `orm:"type=json"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{}, &ModelNone{}, &ofJSONCallable{})
	assertMessages(t, modelMessages(reg))
}

// gfStored is the Model of GeneratedFieldTests.test_not_supported and
// test_not_supported_stored: Field is the stored copy of Name.
type gfStored struct {
	ID    int64
	Name  int32
	Field int32  `orm:"generated=stored"`
	A     string `orm:"type=text"`
}

// Meta gives Field its expression.
func (gfStored) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("name")}}
}

// gfVirtual is the Model of GeneratedFieldTests.test_not_supported_virtual:
// Field is the virtual copy of Name.
type gfVirtual struct {
	ID    int64
	Name  int32
	Field int32  `orm:"generated=virtual"`
	A     string `orm:"type=text"`
}

// Meta gives Field its expression.
func (gfVirtual) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("name")}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_not_supported
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_not_supported_stored
//
// Go: both backends have stored generated columns, so neither reports
// fields.E220 or fields.E222.
func TestGeneratedFieldNotSupported(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &gfStored{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_not_supported_virtual
//
// Go: the check runs with a database: SQLite has virtual generated columns,
// PostgreSQL has none.
func TestGeneratedFieldNotSupportedVirtual(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &gfVirtual{})
	assertMessages(t, modelMessages(reg))
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres), checks.Error(
		"PostgreSQL does not support non-persisted GeneratedFields.",
		checks.Hint("Set db_persist=True on the field."),
		checks.Obj("invalid_models_tests.gfVirtual.field"),
		checks.ID("fields.E221"),
	))
}

// gfStoredRequired is the Model of
// GeneratedFieldTests.test_not_supported_stored_required_db_features.
type gfStoredRequired struct {
	ID    int64
	Name  int32
	Field int32 `orm:"generated=stored"`
}

// Meta gives Field its expression and requires stored generated columns.
func (gfStoredRequired) Meta() orm.Meta {
	return orm.Meta{
		Generated:          map[string]orm.Expr{"Field": orm.F("name")},
		RequiredDBFeatures: []orm.Feature{orm.FeatureStoredGeneratedColumns},
	}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_not_supported_stored_required_db_features
func TestGeneratedFieldNotSupportedStoredRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &gfStoredRequired{}))
}

// gfVirtualRequired is the Model of
// GeneratedFieldTests.test_not_supported_virtual_required_db_features.
type gfVirtualRequired struct {
	ID    int64
	Name  int32
	Field int32 `orm:"generated=virtual"`
}

// Meta gives Field its expression and requires virtual generated columns.
func (gfVirtualRequired) Meta() orm.Meta {
	return orm.Meta{
		Generated:          map[string]orm.Expr{"Field": orm.F("name")},
		RequiredDBFeatures: []orm.Feature{orm.FeatureVirtualGeneratedColumns},
	}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_not_supported_virtual_required_db_features
//
// Go: PostgreSQL, which has no virtual generated columns, gets no
// fields.E221 either.
func TestGeneratedFieldNotSupportedVirtualRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &gfVirtualRequired{}))
}

// gfVirtualSQLite is a model with a virtual generated field for SQLite
// only.
type gfVirtualSQLite struct {
	ID    int64
	Name  int32
	Field int32 `orm:"generated=virtual"`
}

// Meta gives Field its expression and names SQLite as the only backend.
func (gfVirtualSQLite) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("name")}, RequiredDBVendor: conf.DriverSQLite}
}

// No Django test exists: GeneratedField._check_persistence skips a database
// of another backend than Meta.required_db_vendor.
func TestGeneratedFieldVirtualRequiredDBVendor(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &gfVirtualSQLite{}))
}

// gfBadDecimal is the Model of GeneratedFieldTests.test_output_field_check_error.
type gfBadDecimal struct {
	ID    int64
	Value orm.Decimal `orm:"max_digits=5;decimal_places=2"`
	Field orm.Decimal `orm:"max_digits=-1;decimal_places=-1;generated=stored"`
}

// Meta gives Field its expression.
func (gfBadDecimal) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("value").Mul(2)}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_output_field_check_error
//
// Go: registration refuses the first bad option of the column, where
// Django's check reports both in fields.E223 (fields.E131, fields.E133).
func TestGeneratedFieldOutputFieldCheckError(t *testing.T) {
	assertRegisterError(t, `invalid max_digits "-1": must be a positive integer`, &gfBadDecimal{})
}

// gfLPad is the Model of
// GeneratedFieldTests.test_output_field_charfield_unlimited_error.
type gfLPad struct {
	ID    int64
	Name  string `orm:"max_length=255"`
	Field string `orm:"generated=stored;max_length=none"`
}

// Meta gives Field its expression.
func (gfLPad) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.LPad("name", 7, orm.Value("xy"))}}
}

// PostgreSQL and SQLite support unlimited CharFields, so the check reports no
// error.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_output_field_charfield_unlimited_error
func TestGeneratedFieldOutputFieldCharFieldUnlimitedError(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &gfLPad{})
	assertMessages(t, modelMessages(reg))
}

// gfIntMaxLength is the Model of
// GeneratedFieldTests.test_output_field_check_warning.
type gfIntMaxLength struct {
	ID    int64
	Value int32
	Field int32 `orm:"max_length=40;generated=stored"`
}

// Meta gives Field its expression.
func (gfIntMaxLength) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("value").Mul(2)}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::GeneratedFieldTests.test_output_field_check_warning
func TestGeneratedFieldOutputFieldCheckWarning(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &gfIntMaxLength{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		"GeneratedField.output_field has warnings:\n    'max_length' is ignored when used with IntegerField. (fields.W122)",
		checks.Obj("invalid_models_tests.gfIntMaxLength.field"),
		checks.ID("fields.W224"),
	))
}

// gfIPAddress is a generated IP address field, which is blank and not
// nullable.
type gfIPAddress struct {
	ID    int64
	Addr  string `orm:"type=generic_ip"`
	Field string `orm:"type=generic_ip;generated=stored"`
}

// Meta gives Field its expression.
func (gfIPAddress) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{"Field": orm.F("addr")}}
}

// TestGeneratedFieldIPAddressBlank checks that a generated IP address field
// gets no fields.E150: Django's GeneratedField is blank, its output field
// is not.
func TestGeneratedFieldIPAddressBlank(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &gfIPAddress{})
	assertMessages(t, modelMessages(reg))
}
