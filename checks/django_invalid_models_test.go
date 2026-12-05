package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's tests/invalid_models_tests. A
// Django test declares a model class in the test and calls Model.check() or
// field.check(). A port declares a struct in the test, registers it under the
// app label invalid_models_tests in a registry of its own and runs the checks
// tagged models through the Default registry.
//
// Django adds an id primary key to a model without one; a Go model declares
// its ID field. A message about a field carries the text
// "<app>.<Model>.<attr>" as its object where Django carries the field.
//
// The model registry refuses some of the states Django reports with a check
// (a max_length that is not positive, on_delete=set_null without null, two
// fields with one column). A port of such a test registers a valid model and
// then sets the exported metadata of the field, which is what the checks read.

// invalidModelsApp is the app label of the models of this file.
const invalidModelsApp = "invalid_models_tests"

// model returns the registered descriptor of the model value v.
func model(t *testing.T, reg *orm.Registry, v any) *orm.Model {
	t.Helper()
	m, ok := reg.ModelOf(v)
	if !ok {
		t.Fatalf("model %T is not registered", v)
	}
	return m
}

// ValidChoices is the model of CharFieldTests.test_valid_field. It is declared
// here and has another name than Django's Model, because choices are declared
// with a method, which a type declared in a function cannot have.
type ValidChoices struct {
	ID    int64
	Field string `orm:"max_length=255;index"`
}

// Choices declares the choices of Field.
func (*ValidChoices) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{
		"Field": {{Value: "1", Label: "item1"}, {Value: "2", Label: "item2"}},
	}
}

// LongChoices is the model of CharFieldTests.test_choices_in_max_length: the
// value "ABC" of Field and the value "Longer" in a group of Group do not fit
// max_length=2.
type LongChoices struct {
	ID    int64
	Field string `orm:"max_length=2"`
	Group string `orm:"max_length=2"`
}

// Choices declares the choices of Field and the named groups of Group.
func (*LongChoices) Choices() map[string][]orm.Choice {
	return map[string][]orm.Choice{
		"Field": {{Value: "ABC", Label: "Value Too Long!"}, {Value: "OK", Label: "Good"}},
		"Group": {
			orm.ChoiceGroup("Nested", orm.Choice{Value: "OK", Label: "Good"}, orm.Choice{Value: "Longer", Label: "Longer"}),
			orm.ChoiceGroup("Grouped", orm.Choice{Value: "Bad", Label: "Bad"}),
		},
	}
}

// TestCharFieldValidField accepts a string field with max_length, choices and
// an index.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_valid_field
func TestCharFieldValidField(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ValidChoices{})

	assertMessages(t, modelMessages(reg))
}

// TestCharFieldMissingMaxLength checks a string field without max_length.
// PostgreSQL and SQLite support unlimited CharFields, so the check reports no
// error.
//
// Go: a string field without a max_length tag has a length of 255; the tag
// max_length=none is Django's max_length=None.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_missing_max_length
func TestCharFieldMissingMaxLength(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"max_length=none"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	if got := field(t, reg, &Model{}, "Field").MaxLength; got != 0 {
		t.Fatalf("MaxLength = %d, want 0", got)
	}

	assertMessages(t, modelMessages(reg))
}

// TestCharFieldNegativeMaxLength reports a negative max_length. The registry
// refuses the tag max_length=-1, so the port sets the length in the metadata.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_negative_max_length
func TestCharFieldNegativeMaxLength(t *testing.T) {
	type Model struct {
		ID    int64
		Field string
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").MaxLength = -1

	assertMessages(t, modelMessages(reg), checks.Error(
		"'max_length' must be a positive integer.",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E121"),
	))
}

// TestCharFieldChoicesInMaxLength reports a choice value longer than
// max_length, with the length of the longest value, the values in named
// groups included.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::CharFieldTests.test_choices_in_max_length
func TestCharFieldChoicesInMaxLength(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &LongChoices{})

	assertMessages(t, modelMessages(reg),
		checks.Error(
			"'max_length' is too small to fit the longest value in 'choices' (3 characters).",
			checks.Obj("invalid_models_tests.LongChoices.field"),
			checks.ID("fields.E009"),
		),
		checks.Error(
			"'max_length' is too small to fit the longest value in 'choices' (6 characters).",
			checks.Obj("invalid_models_tests.LongChoices.group"),
			checks.ID("fields.E009"),
		),
	)
}

// TestFileFieldValidDefaultCase accepts a file field without options.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FileFieldTests.test_valid_default_case
func TestFileFieldValidDefaultCase(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FieldFile
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg))
}

// TestFileFieldValidCase accepts a file field with a relative upload_to.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FileFieldTests.test_valid_case
func TestFileFieldValidCase(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FieldFile `orm:"upload_to=somewhere"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg))
}

// TestFileFieldPrimaryKey reports a file field that is a primary key.
// Django reports primary_key=False too, as an argument that was given; Go
// has no unset state for it, so the port sets primary_key in the metadata.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FileFieldTests.test_primary_key
func TestFileFieldPrimaryKey(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FieldFile `orm:"upload_to=somewhere"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").PrimaryKey = true

	assertMessages(t, modelMessages(reg), checks.Error(
		"'primary_key' is not a valid argument for a FileField.",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E201"),
	))
}

// TestFileFieldUploadToStartsWithSlash reports an absolute upload_to.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FileFieldTests.test_upload_to_starts_with_slash
func TestFileFieldUploadToStartsWithSlash(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FieldFile `orm:"upload_to=/somewhere"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"FileField's 'upload_to' argument must be a relative path, not an absolute path.",
		checks.Hint("Remove the leading slash."),
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E202"),
	))
}

// TestFilePathFieldForbiddenFilesAndFolders reports a file path field that
// offers neither files nor folders.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FilePathFieldTests.test_forbidden_files_and_folders
func TestFilePathFieldForbiddenFilesAndFolders(t *testing.T) {
	type Model struct {
		ID    int64
		Field string `orm:"type=filepath;allow_files=false"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"FilePathFields must have either 'allow_files' or 'allow_folders' set to True.",
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E140"),
	))
}

// CallableUploadTo names its files with a function from Meta.UploadTo.
type CallableUploadTo struct {
	ID    int64
	Field orm.FieldFile
}

// Meta returns a function for Field that gives absolute names.
func (*CallableUploadTo) Meta() orm.Meta {
	return orm.Meta{UploadTo: map[string]orm.UploadToFunc{
		"Field": func(_ any, filename string) (string, error) { return "/" + filename, nil },
	}}
}

// TestFileFieldUploadToCallableNotChecked accepts a function for upload_to,
// whose names are not checked.
//
// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::FileFieldTests.test_upload_to_callable_not_checked
func TestFileFieldUploadToCallableNotChecked(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &CallableUploadTo{})

	assertMessages(t, modelMessages(reg))
}

// TestFieldNamesEndingWithUnderscore reports a field whose name ends with an
// underscore. Django's second field is a many-to-many field, which the ORM
// does not have; the port keeps the first.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::FieldNamesTests.test_ending_with_underscore
func TestFieldNamesEndingWithUnderscore(t *testing.T) {
	type Model struct {
		ID     int64
		Field_ string `orm:"max_length=10"` //nolint:revive // the name is the case under test
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"Field names must not end with an underscore.",
		checks.Obj("invalid_models_tests.Model.field_"),
		checks.ID("fields.E001"),
	))
}

// TestFieldNamesIncludingSeparator reports a field whose name contains the
// lookup separator. The Go field Some_Field has the attribute name
// some__field.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::FieldNamesTests.test_including_separator
func TestFieldNamesIncludingSeparator(t *testing.T) {
	type Model struct {
		ID         int64
		Some_Field int64 //nolint:revive // the name is the case under test
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		`Field names must not contain "__".`,
		checks.Obj("invalid_models_tests.Model.some__field"),
		checks.ID("fields.E002"),
	))
}

// TestFieldNamesPK reports a field named pk.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::FieldNamesTests.test_pk
func TestFieldNamesPK(t *testing.T) {
	type Model struct {
		ID int64
		Pk int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"'pk' is a reserved word that cannot be used as a field name.",
		checks.Obj("invalid_models_tests.Model.pk"),
		checks.ID("fields.E003"),
	))
}

// TestFieldNamesDBColumnClash reports a field whose column is the column of
// an earlier field. The registry refuses the tag column=foo on the second
// field, so the port sets the column in the metadata.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::FieldNamesTests.test_db_column_clash
func TestFieldNamesDBColumnClash(t *testing.T) {
	type Model struct {
		ID  int64
		Foo int64
		Bar int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Bar").Column = "foo"

	assertMessages(t, modelMessages(reg), checks.Error(
		"Field 'bar' has column name 'foo' that is used by another field.",
		checks.Hint("Specify a 'db_column' for the field."),
		checks.Obj(model(t, reg, &Model{})),
		checks.ID("models.E007"),
	))
}

// TestNameBeginningWithUnderscore reports a model whose name begins with an
// underscore.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_name_beginning_with_underscore
func TestNameBeginningWithUnderscore(t *testing.T) {
	type _Model struct { //nolint:revive // the name is the case under test
		ID int64
	}
	reg := modelRegistry(t, invalidModelsApp, &_Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"The model name '_Model' cannot start or end with an underscore as it collides with the query lookup syntax.",
		checks.Obj(model(t, reg, &_Model{})),
		checks.ID("models.E023"),
	))
}

// TestNameEndingWithUnderscore reports a model whose name ends with an
// underscore.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_name_ending_with_underscore
func TestNameEndingWithUnderscore(t *testing.T) {
	type Model_ struct { //nolint:revive // the name is the case under test
		ID int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model_{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"The model name 'Model_' cannot start or end with an underscore as it collides with the query lookup syntax.",
		checks.Obj(model(t, reg, &Model_{})),
		checks.ID("models.E023"),
	))
}

// TestNameContainsDoubleUnderscores reports a model whose name contains the
// lookup separator.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_name_contains_double_underscores
func TestNameContainsDoubleUnderscores(t *testing.T) {
	type Test__Model struct { //nolint:revive // the name is the case under test
		ID int64
	}
	reg := modelRegistry(t, invalidModelsApp, &Test__Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"The model name 'Test__Model' cannot contain double underscores as it collides with the query lookup syntax.",
		checks.Obj(model(t, reg, &Test__Model{})),
		checks.ID("models.E024"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_valid_foreign_key_without_accessor
func TestValidForeignKeyWithoutAccessor(t *testing.T) {
	type Target struct {
		ID int64
		// There would be a clash if Model.field installed an accessor.
		Model int64
	}
	type Model struct {
		ID    int64
		Field orm.FK[Target] `orm:"on_delete=cascade;related_name=+"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Target{}, &Model{})

	assertMessages(t, modelMessages(reg))
}

// TestForeignKeyToMissingModel reports a foreign key to a model that is not
// registered. Django names the missing model with a string; the Go field names
// a type, which the port leaves out of the registry.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_missing_model
func TestForeignKeyToMissingModel(t *testing.T) {
	type Rel1 struct {
		ID int64
	}
	type Model struct {
		ID         int64
		ForeignKey orm.FK[Rel1] `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"Field defines a relation with model 'Rel1', which is either not installed, or is abstract.",
		checks.Obj("invalid_models_tests.Model.foreign_key"),
		checks.ID("fields.E300"),
	))
}

// TestOnDeleteSetNullOnNonNullableField reports on_delete=SET_NULL on a field
// that is not nullable. The registry refuses the tag on_delete=set_null
// without null, so the port sets the action in the metadata.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_on_delete_set_null_on_non_nullable_field
func TestOnDeleteSetNullOnNonNullableField(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Model struct {
		ID         int64
		ForeignKey orm.FK[Person]
	}
	reg := modelRegistry(t, invalidModelsApp, &Person{}, &Model{})
	field(t, reg, &Model{}, "ForeignKey").Rel.OnDelete = orm.OnDeleteSetNull

	assertMessages(t, modelMessages(reg), checks.Error(
		"Field specifies on_delete=SET_NULL, but cannot be null.",
		checks.Hint("Set null=True argument on the field, or change the on_delete rule."),
		checks.Obj("invalid_models_tests.Model.foreign_key"),
		checks.ID("fields.E320"),
	))
}

// TestOnDeleteSetDefaultWithoutDefaultValue reports on_delete=SET_DEFAULT on
// a field without a default. The registry refuses the tag
// on_delete=set_default without a default, so the port sets the action in
// the metadata.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_on_delete_set_default_without_default_value
func TestOnDeleteSetDefaultWithoutDefaultValue(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Model struct {
		ID         int64
		ForeignKey orm.FK[Person]
	}
	reg := modelRegistry(t, invalidModelsApp, &Person{}, &Model{})
	field(t, reg, &Model{}, "ForeignKey").Rel.OnDelete = orm.OnDeleteSetDefault

	assertMessages(t, modelMessages(reg), checks.Error(
		"Field specifies on_delete=SET_DEFAULT, but has no default value.",
		checks.Hint("Set a default value, or change the on_delete rule."),
		checks.Obj("invalid_models_tests.Model.foreign_key"),
		checks.ID("fields.E321"),
	))
}

// TestNullablePrimaryKey reports a primary key that allows NULL.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_nullable_primary_key
func TestNullablePrimaryKey(t *testing.T) {
	type Model struct {
		Field int64 `orm:"pk;null"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"Primary keys must not have null=True.",
		checks.Hint("Set null=False on the field, or remove primary_key=True argument."),
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E007"),
	))
}

// TestForeignKeyToNonUniqueField reports a to_field= target whose values
// are not unique.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_non_unique_field
func TestForeignKeyToNonUniqueField(t *testing.T) {
	type Target struct {
		ID  int64
		Bad int64
	}
	type Model struct {
		ID         int64
		ForeignKey orm.FK[Target] `orm:"on_delete=cascade;to_field=bad"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Target{}, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"'Target.bad' must be unique because it is referenced by a foreign key.",
		checks.Hint("Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
		checks.Obj("invalid_models_tests.Model.foreign_key"),
		checks.ID("fields.E311"),
	))
}

// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_non_unique_field_under_explicit_model
// names the target by its class instead of a string; a Go field always names
// it by its type, which TestForeignKeyToNonUniqueField covers.

// tfktpufTarget is Django's Target of
// test_foreign_key_to_partially_unique_field: a field that only a
// conditional unique constraint covers.
type tfktpufTarget struct {
	ID     int64
	Source int64
}

// Meta declares the conditional unique constraint of Django's Target.
func (*tfktpufTarget) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"source"}, Name: "tfktpuf_partial_unique", Condition: orm.Q("pk__gt", 2)},
	}}
}

// TestForeignKeyToPartiallyUniqueField reports a to_field= target that only
// a unique constraint with a condition covers. The target model is named
// tfktpufTarget, since a Go method needs a package-level type.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_partially_unique_field
func TestForeignKeyToPartiallyUniqueField(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FK[tfktpufTarget] `orm:"on_delete=cascade;to_field=source"`
	}
	reg := modelRegistry(t, invalidModelsApp, &tfktpufTarget{}, &Model{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"'tfktpufTarget.source' must be unique because it is referenced by a foreign key.",
		checks.Hint("Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E311"),
	))
}

// tfktufwmcTarget is Django's Target of
// test_foreign_key_to_unique_field_with_meta_constraint: a field that a
// unique constraint covers.
type tfktufwmcTarget struct {
	ID     int64
	Source int64
}

// Meta declares the unique constraint of Django's Target.
func (*tfktufwmcTarget) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"source"}, Name: "tfktufwmc_unique"},
	}}
}

// TestForeignKeyToUniqueFieldWithMetaConstraint accepts a to_field= target
// that a unique constraint without a condition covers.
//
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_unique_field_with_meta_constraint
func TestForeignKeyToUniqueFieldWithMetaConstraint(t *testing.T) {
	type Model struct {
		ID    int64
		Field orm.FK[tfktufwmcTarget] `orm:"on_delete=cascade;to_field=source"`
	}
	reg := modelRegistry(t, invalidModelsApp, &tfktufwmcTarget{}, &Model{})

	assertMessages(t, modelMessages(reg))
}

// imSwapModel is the Model of Django's test_swappable_missing_app_name and
// test_swappable_missing_app, swappable by TEST_SWAPPED_MODEL_BAD.
type imSwapModel struct {
	ID int64
}

// Meta makes the model swappable by the setting TEST_SWAPPED_MODEL_BAD.
func (imSwapModel) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_SWAPPED_MODEL_BAD"} }

// swappedRegistry registers models under the app invalid_models_tests in a
// private registry after giving setting the value label.
func swappedRegistry(t *testing.T, setting, label string, models ...any) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if err := reg.Swap(setting, label); err != nil {
		t.Fatal(err)
	}
	for _, m := range models {
		if _, err := reg.RegisterApp(invalidModelsApp, m); err != nil {
			t.Fatalf("RegisterApp(%T): %v", m, err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatal(err)
	}
	return reg
}

// TestSwappableMissingAppName reports a swappable setting whose value is not
// a model label. Django names two settings for its two tests; the port uses
// one.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_swappable_missing_app_name
func TestSwappableMissingAppName(t *testing.T) {
	reg := swappedRegistry(t, "TEST_SWAPPED_MODEL_BAD", "not-a-model", &imSwapModel{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"'TEST_SWAPPED_MODEL_BAD' is not of the form 'app_label.app_name'.",
		checks.ID("models.E001"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_swappable_missing_app
func TestSwappableMissingApp(t *testing.T) {
	reg := swappedRegistry(t, "TEST_SWAPPED_MODEL_BAD", "not_an_app.Target", &imSwapModel{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"'TEST_SWAPPED_MODEL_BAD' references 'not_an_app.Target', which has not been installed, or is abstract.",
		checks.ID("models.E002"),
	))
}

// imSwappableModel is the SwappableModel of Django's test_not_swapped_model
// and the SwappedModel of test_referencing_to_swapped_model.
type imSwappableModel struct {
	ID int64
}

// Meta makes the model swappable by the setting TEST_SWAPPABLE_MODEL.
func (imSwappableModel) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_SWAPPABLE_MODEL"} }

// imReplacement is the Replacement of Django's
// test_referencing_to_swapped_model.
type imReplacement struct {
	ID int64
}

// imSwapReferrer is the Model of Django's test_not_swapped_model and
// test_referencing_to_swapped_model. Django also refers to the model by its
// label; a Go relation names the type.
type imSwapReferrer struct {
	ID          int64
	ExplicitFK  orm.FK[imSwappableModel]  `orm:"on_delete=cascade;related_name=explicit_fk"`
	ExplicitM2m orm.M2M[imSwappableModel] `orm:"related_name=explicit_m2m"`
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_not_swapped_model
func TestNotSwappedModel(t *testing.T) {
	reg := swappedRegistry(t, "TEST_SWAPPABLE_MODEL", "", &imSwappableModel{}, &imSwapReferrer{})

	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_referencing_to_swapped_model
func TestReferencingToSwappedModel(t *testing.T) {
	reg := swappedRegistry(t, "TEST_SWAPPABLE_MODEL", invalidModelsApp+".imReplacement",
		&imReplacement{}, &imSwappableModel{}, &imSwapReferrer{})

	msg := func(field string) checks.Message {
		return checks.Error(
			"Field defines a relation with the model 'invalid_models_tests.imSwappableModel', which has been swapped out.",
			checks.Hint("Update the relation to point at 'settings.TEST_SWAPPABLE_MODEL'."),
			checks.Obj("invalid_models_tests.imSwapReferrer."+field),
			checks.ID("fields.E301"),
		)
	}
	assertMessages(t, modelMessages(reg), msg("explicit_fk"), msg("explicit_m2m"))
}

// The InvalidDBDefaultTests below set the database default of a valid model
// in its metadata, which is what Meta.DBDefault sets. Both backends support
// expression defaults, so no port expects fields.E011.

// dbDefaultRequired is the Model of
// InvalidDBDefaultTests.test_db_default_required_db_features and
// test_db_default_expression_required_db_features.
type dbDefaultRequired struct {
	ID    int64
	Field float64
}

// Meta requires expression defaults.
func (dbDefaultRequired) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureExpressionDefaults}}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_required_db_features
func TestInvalidDBDefaultDBDefaultRequiredDBFeatures(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &dbDefaultRequired{})
	field(t, reg, &dbDefaultRequired{}, "Field").DBDefault = new(orm.Pi())

	assertNoDatabaseMessages(t, reg)
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_expression_required_db_features
//
// Go: both backends support expression defaults, so both report fields.E012.
func TestInvalidDBDefaultDBDefaultExpressionRequiredDBFeatures(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &dbDefaultRequired{})
	field(t, reg, &dbDefaultRequired{}, "Field").DBDefault = new(orm.F("field_name"))

	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver), checks.Error(
			`orm.F("field_name") cannot be used in db_default.`,
			checks.Obj("invalid_models_tests.dbDefaultRequired.field"),
			checks.ID("fields.E012"),
		))
	}
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default
func TestInvalidDBDefaultDBDefault(t *testing.T) {
	type Model struct {
		ID    int64
		Field float64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").DBDefault = new(orm.Pi())

	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_literal
func TestInvalidDBDefaultDBDefaultLiteral(t *testing.T) {
	type Model struct {
		ID    int64
		Field int64 `orm:"db_default=1"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_expression_invalid
func TestInvalidDBDefaultDBDefaultExpressionInvalid(t *testing.T) {
	type Model struct {
		ID    int64
		Field float64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").DBDefault = new(orm.F("field_name"))

	assertMessages(t, modelMessages(reg), checks.Error(
		`orm.F("field_name") cannot be used in db_default.`,
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E012"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_combined_invalid
func TestInvalidDBDefaultDBDefaultCombinedInvalid(t *testing.T) {
	type Model struct {
		ID    int64
		Field float64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").DBDefault = new(orm.Value(4.5).Add(orm.F("field_name")))

	assertMessages(t, modelMessages(reg), checks.Error(
		`orm.Value(4.5).Add(orm.F("field_name")) cannot be used in db_default.`,
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E012"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_db_default_function_arguments_invalid
func TestInvalidDBDefaultDBDefaultFunctionArgumentsInvalid(t *testing.T) {
	type Model struct {
		ID    int64
		Field float64
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	field(t, reg, &Model{}, "Field").DBDefault = new(orm.Coalesce(orm.Value(4.5), orm.F("field_name")))

	assertMessages(t, modelMessages(reg), checks.Error(
		`orm.Coalesce(orm.Value(4.5), orm.F("field_name")) cannot be used in db_default.`,
		checks.Obj("invalid_models_tests.Model.field"),
		checks.ID("fields.E012"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_ordinary_fields.py::InvalidDBDefaultTests.test_literals_not_treated_as_expressions
func TestInvalidDBDefaultLiteralsNotTreatedAsExpressions(t *testing.T) {
	type Model struct {
		ID    int64
		Field float64 `orm:"db_default=1.0"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})

	assertMessages(t, modelMessages(reg))
}

// RawSQLChecks is the model of ConstraintsTests.test_check_constraint_raw_sql_check.
// It is declared here and has another name than Django's Model, because its
// constraints are declared with a method, which a type declared in a function
// cannot have.
type RawSQLChecks struct {
	ID    int64
	Price int64
}

// Meta declares four check constraints, two of which hold a RawSQL
// expression.
func (RawSQLChecks) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Condition: orm.Q("id__gt", 0), Name: "q_check"},
		orm.CheckConstraint{
			Condition: orm.Q(orm.ExpressionWrapper(orm.Q("price__gt", 20), orm.Field{Kind: orm.KindBool})),
			Name:      "expression_wrapper_check",
		},
		orm.CheckConstraint{Condition: orm.Q(orm.RawSQL("id = 0").Output(orm.KindBool)), Name: "raw_sql_check"},
		orm.CheckConstraint{
			Condition: orm.Q(orm.ExpressionWrapper(
				orm.Q(orm.RawSQL("id = 0").Output(orm.KindBool)),
				orm.Field{Kind: orm.KindBool},
			)),
			Name: "nested_raw_sql_check",
		},
	}}
}

// TestConstraintsCheckConstraintRawSQLCheck warns about a check constraint
// whose condition holds a RawSQL expression, also inside an
// ExpressionWrapper.
//
// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_raw_sql_check
//
// Go: a condition is an orm.Cond, so a RawSQL condition is wrapped in
// orm.Q. Django runs the check only with databases, once for each; the port
// runs it once, always, as both backends create check constraints. The
// registry checks the fields of every condition, also inside an
// ExpressionWrapper, so the model has the field price that one condition
// names; Django does not check a condition that is not a Q.
func TestConstraintsCheckConstraintRawSQLCheck(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &RawSQLChecks{})
	m := model(t, reg, &RawSQLChecks{})

	assertMessages(t, modelMessages(reg),
		checks.Warning(
			"Check constraint 'raw_sql_check' contains RawSQL() expression and "+
				"won't be validated during the model full_clean().",
			checks.Hint("Silence this warning if you don't care about it."),
			checks.Obj(m),
			checks.ID("models.W045"),
		),
		checks.Warning(
			"Check constraint 'nested_raw_sql_check' contains RawSQL() "+
				"expression and won't be validated during the model full_clean().",
			checks.Hint("Silence this warning if you don't care about it."),
			checks.Obj(m),
			checks.ID("models.W045"),
		),
	)
}
