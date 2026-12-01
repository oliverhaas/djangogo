package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// relatedNameRegistry registers the models of the related_name tests and
// gives the field Child.parent the related name name. The tag cannot hold
// every name of Django's tests, a newline for one, so the port sets the name
// in the metadata and resolves the registry again.
func relatedNameRegistry(t *testing.T, name string) *orm.Registry {
	t.Helper()
	type Parent struct {
		ID int64
	}
	type Child struct {
		ID     int64
		Parent orm.FK[Parent] `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Parent{}, &Child{})
	field(t, reg, &Child{}, "Parent").Rel.RelatedName = name
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return reg
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_related_field_has_invalid_related_name
//
// Go: the model is Child for every name, where Django names a model
// "Child<name>" per name. Python's keywords, such as Django's "with", are
// valid names in Go, and the tag refuses an empty related_name= at
// registration.
func TestRelatedFieldHasInvalidRelatedName(t *testing.T) {
	invalid := []string{
		"0_begins_with_digit",
		"!_begins_with_illegal_non_alphanumeric",
		"\t_begins_with_whitespace",
		"contains_!_illegal_non_alphanumeric",
		"contains_\t_whitespace",
		"ends_with_with_illegal_non_alphanumeric_!",
		"ends_with_whitespace_\t",
		"related_name\n",
		"，", // non-ASCII
	}
	for _, name := range invalid {
		reg := relatedNameRegistry(t, name)
		assertMessages(t, modelMessages(reg), checks.Error(
			"The name '"+name+"' is invalid related_name for field Child.parent",
			checks.Hint("Related name must be a valid Python identifier or end with a '+'"),
			checks.Obj("invalid_models_tests.Child.parent"),
			checks.ID("fields.E306"),
		))
	}
	type Parent struct {
		ID int64
	}
	type Child struct {
		ID     int64
		Parent orm.FK[Parent] `orm:"on_delete=cascade;related_name="`
	}
	assertRegisterError(t, "related_name must not be empty", &Parent{}, &Child{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_related_field_has_valid_related_name
func TestRelatedFieldHasValidRelatedName(t *testing.T) {
	valid := []string{
		"a_starts_with_lowercase",
		"A_tarts_with_uppercase",
		"_starts_with_underscore",
		"contains_0_digit",
		"ends_with_plus+",
		"_+",
		"+",
		"試",
		"試驗+",
	}
	for _, name := range valid {
		reg := relatedNameRegistry(t, name)
		assertMessages(t, modelMessages(reg))
	}
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_invalid_related_query_name
func TestInvalidRelatedQueryName(t *testing.T) {
	type Target struct {
		ID int64
	}
	type Model struct {
		ID     int64
		First  orm.FK[Target] `orm:"on_delete=cascade;related_name=contains__double"`
		Second orm.FK[Target] `orm:"on_delete=cascade;related_query_name=ends_underscore_"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Target{}, &Model{})
	hint := checks.Hint("Add or change a related_name or related_query_name argument for this field.")
	assertMessages(t, modelMessages(reg),
		checks.Error(
			"Reverse query name 'contains__double' must not contain '__'.",
			hint,
			checks.Obj("invalid_models_tests.Model.first"),
			checks.ID("fields.E309"),
		),
		checks.Error(
			"Reverse query name 'ends_underscore_' must not end with an underscore.",
			hint,
			checks.Obj("invalid_models_tests.Model.second"),
			checks.ID("fields.E308"),
		),
	)
}

// uselessTarget is the Model of
// RelativeFieldTests.test_many_to_many_with_useless_options.
type uselessTarget struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// uselessValidatorsM2M declares validators for a many-to-many field.
type uselessValidatorsM2M struct {
	ID  int64
	M2m orm.M2M[uselessTarget]
}

// Meta declares a validator for the many-to-many field.
func (uselessValidatorsM2M) Meta() orm.Meta {
	return orm.Meta{Validators: map[string][]orm.Validator{
		"M2m": {func(any) error { return nil }},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_with_useless_options
//
// Go: registration refuses each option, where Django warns that it has no
// effect (fields.W340, fields.W341, fields.W346).
func TestManyToManyWithUselessOptions(t *testing.T) {
	type NullM2M struct {
		ID  int64
		M2m orm.M2M[uselessTarget] `orm:"null=true"`
	}
	assertRegisterError(t, `"null=true" is not valid on a many-to-many field`, &uselessTarget{}, &NullM2M{})
	assertRegisterError(t, "ManyToManyField does not support validators.", &uselessTarget{}, &uselessValidatorsM2M{})
	type CommentM2M struct {
		ID  int64
		M2m orm.M2M[uselessTarget] `orm:"db_comment=Column comment"`
	}
	assertRegisterError(t, `"db_comment=Column comment" is not valid on a many-to-many field`, &uselessTarget{}, &CommentM2M{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_with_useless_related_name
func TestManyToManyWithUselessRelatedName(t *testing.T) {
	type ModelM2M struct {
		ID  int64
		M2m orm.M2M[ModelM2M] `orm:"related_name=children"`
	}
	reg := modelRegistry(t, invalidModelsApp, &ModelM2M{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		`related_name has no effect on ManyToManyField with a symmetrical relationship, e.g. to "self".`,
		checks.Obj("invalid_models_tests.ModelM2M.m2m"),
		checks.ID("fields.W345"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_unique_m2m
//
// Go: registration refuses the tag unique on a many-to-many field, where
// Django's check reports it (fields.E330).
func TestUniqueM2M(t *testing.T) {
	type Person struct {
		ID   int64
		Name string `orm:"max_length=5"`
	}
	type Group struct {
		ID      int64
		Members orm.M2M[Person] `orm:"unique"`
	}
	assertRegisterError(t, `"unique" is not valid on a many-to-many field`, &Person{}, &Group{})
}
