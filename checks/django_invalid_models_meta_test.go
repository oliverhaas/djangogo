package checks_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the UniqueTogetherTests and IndexesTests of
// Django's tests/invalid_models_tests/test_models.py. The models declare
// their options with a Meta method, which a type declared in a function
// cannot have, so they are declared here.
//
// The registry refuses a unique_together set or an index that refers to a
// field the model lacks (models.E012), to a many-to-many field (models.E013)
// or to a field of a parent model (models.E016), with Django's message. A
// port of such a test registers the model and checks the error.
//
// Go has no composite primary keys and no ForeignObject (models.E048 and
// models.E049).

// registerError registers models in order in a registry of their own and
// returns the first error.
func registerError(models ...any) error {
	reg := orm.NewRegistry()
	for _, m := range models {
		if _, err := reg.RegisterApp(invalidModelsApp, m); err != nil {
			return err
		}
	}
	return nil
}

// assertRegisterError checks that registering models fails with an error
// that contains want.
func assertRegisterError(t *testing.T, want string, models ...any) {
	t.Helper()
	err := registerError(models...)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("register error = %v, want it to contain %q", err, want)
	}
}

// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_non_iterable
// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_list_containing_non_iterable
// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_non_list
//
// Go: Meta.UniqueTogether is a [][]string, which rules these values out at
// compile time.

// utValid is the Model of UniqueTogetherTests.test_valid_model.
type utValid struct {
	ID  int64
	One int64
	Two int64
}

// Meta declares one unique_together set.
func (utValid) Meta() orm.Meta { return orm.Meta{UniqueTogether: [][]string{{"one", "two"}}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_valid_model
//
// Go: a set is always a list of field names; Django also takes one tuple of
// names as one set.
func TestUniqueTogetherValidModel(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &utValid{})))
}

// utMissing is the Model of UniqueTogetherTests.test_pointing_to_missing_field.
type utMissing struct {
	ID int64
}

// Meta names a field the model lacks.
func (utMissing) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"missing_field"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_missing_field
func TestUniqueTogetherPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'unique_together' refers to the nonexistent field 'missing_field'.", &utMissing{})
}

// utM2M is the Model of UniqueTogetherTests.test_pointing_to_m2m.
type utM2M struct {
	ID  int64
	M2m orm.M2M[utM2M]
}

// Meta names the many-to-many field.
func (utM2M) Meta() orm.Meta { return orm.Meta{UniqueTogether: [][]string{{"m2m"}}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_m2m
func TestUniqueTogetherPointingToM2M(t *testing.T) {
	assertRegisterError(t, "'unique_together' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'unique_together'.", &utM2M{})
}

// utFoo is the Foo of UniqueTogetherTests.test_pointing_to_fk and of the
// IndexesTests that point to foreign keys.
type utFoo struct {
	ID int64
}

// utBar is the Bar of UniqueTogetherTests.test_pointing_to_fk.
type utBar struct {
	ID   int64
	Foo1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_1"`
	Foo2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_2"`
}

// Meta names one foreign key by its column attribute and one by its name.
func (utBar) Meta() orm.Meta { return orm.Meta{UniqueTogether: [][]string{{"foo1_id", "foo2"}}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_fk
//
// Go: the attribute of the Go field Foo1 is foo1.
func TestUniqueTogetherPointingToFK(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &utFoo{}, &utBar{})))
}

// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_foreign_object
// No Go counterpart: tests/invalid_models_tests/test_models.py::UniqueTogetherTests.test_pointing_to_foreign_object_multi_column
//
// Go: the ORM has no CompositePrimaryKey and no ForeignObject.

// ixMissing is the Model of IndexesTests.test_pointing_to_missing_field.
type ixMissing struct {
	ID int64
}

// Meta declares an index on a field the model lacks.
func (ixMissing) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"missing_field"}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_missing_field
func TestIndexesPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to the nonexistent field 'missing_field'.", &ixMissing{})
}

// ixDesc is the Model of IndexesTests.test_pointing_to_desc_field.
type ixDesc struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// Meta declares a descending index.
func (ixDesc) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"-name"}, Name: "index_name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_desc_field
func TestIndexesPointingToDescField(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ixDesc{})))
}

// ixM2M is the Model of IndexesTests.test_pointing_to_m2m_field.
type ixM2M struct {
	ID  int64
	M2m orm.M2M[ixM2M]
}

// Meta declares an index on the many-to-many field.
func (ixM2M) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"m2m"}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_m2m_field
func TestIndexesPointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'indexes'.", &ixM2M{})
}

// ixFoo is the parent Foo of IndexesTests.test_pointing_to_non_local_field.
type ixFoo struct {
	ID     int64
	Field1 int64
}

// ixBar is the multi-table child Bar of
// IndexesTests.test_pointing_to_non_local_field.
type ixBar struct {
	ixFoo
	Field2 int64
}

// Meta declares an index on a local field and a field of the parent.
func (ixBar) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"field2", "field1"}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestIndexesPointingToNonLocalField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to field 'field1' which is not local to model 'ixBar'.",
		&ixFoo{}, &ixBar{})
}

// ixFKBar is the Bar of IndexesTests.test_pointing_to_fk.
type ixFKBar struct {
	ID   int64
	Foo1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_1"`
	Foo2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_2"`
}

// Meta declares an index on one foreign key by its column attribute and one
// by its name.
func (ixFKBar) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"foo1_id", "foo2"}, Name: "index_name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_fk
//
// Go: the attribute of the Go field Foo1 is foo1.
func TestIndexesPointingToFK(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &utFoo{}, &ixFKBar{})))
}

// No Go counterpart: tests/invalid_models_tests/test_models.py::IndexesTests.test_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_include_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_composite_primary_key
//
// Go: the ORM has no CompositePrimaryKey.

// ixNames is the Model of IndexesTests.test_name_constraints.
type ixNames struct {
	ID int64
}

// Meta declares indexes whose names start with an underscore and a digit.
func (ixNames) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"id"}, Name: "_index_name"},
		{Fields: []string{"id"}, Name: "5index_name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_name_constraints
//
// Go: the check runs without databases too, once.
func TestIndexesNameConstraints(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixNames{})
	m := model(t, reg, &ixNames{})
	want := make([]checks.Message, 0, 2)
	for _, prefix := range []string{"_", "5"} {
		want = append(want, checks.Error(
			"The index name '"+prefix+"index_name' cannot start with an underscore or a number.",
			checks.Obj(m),
			checks.ID("models.E033"),
		))
	}
	assertMessages(t, modelMessages(reg), want...)
}

// ixLongName is the Model of IndexesTests.test_max_name_length.
type ixLongName struct {
	ID int64
}

// Meta declares an index with a name of 31 characters.
func (ixLongName) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"id"}, Name: strings.Repeat("x", 31)}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_max_name_length
func TestIndexesMaxNameLength(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixLongName{})
	indexName := strings.Repeat("x", 31)
	assertMessages(t, modelMessages(reg), checks.Error(
		"The index name '"+indexName+"' cannot be longer than 30 characters.",
		checks.Obj(model(t, reg, &ixLongName{})),
		checks.ID("models.E034"),
	))
}

// databaseMessages runs the built-in checks tagged models on reg with the
// database of driver as the database default.
func databaseMessages(reg *orm.Registry, driver string) []checks.Message {
	s := conf.Settings{Databases: map[string]conf.Database{"default": {Driver: driver}}}
	ctx := &checks.Context{Settings: &s, Models: reg, Databases: []string{"default"}}
	return checks.Default.Run(ctx, checks.RunOptions{Tags: []string{checks.TagModels}})
}

// ixCondition is the Model of IndexesTests.test_index_with_condition.
type ixCondition struct {
	ID  int64
	Age int64
}

// Meta declares a partial index.
func (ixCondition) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"age"}, Name: "index_age_gte_10", Condition: orm.Q("age__gte", 10)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_with_condition
//
// Go: both backends create partial indexes, so models.W037 never fires.
func TestIndexesIndexWithCondition(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixCondition{})
	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver))
	}
}

// ixConditionRequired is the Model of
// IndexesTests.test_index_with_condition_required_db_features.
type ixConditionRequired struct {
	ID  int64
	Age int64
}

// Meta declares a partial index and requires partial indexes.
func (ixConditionRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeaturePartialIndexes},
		Indexes: []orm.Index{
			{Fields: []string{"age"}, Name: "index_age_gte_10", Condition: orm.Q("age__gte", 10)},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_with_condition_required_db_features
func TestIndexesIndexWithConditionRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ixConditionRequired{}))
}

// ixIncludeRequired is the Model of
// IndexesTests.test_index_with_include_required_db_features.
type ixIncludeRequired struct {
	ID  int64
	Age int64
}

// Meta declares a covering index and requires covering indexes.
func (ixIncludeRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeatureCoveringIndexes},
		Indexes: []orm.Index{
			{Fields: []string{"age"}, Name: "index_age_include_id", Include: []string{"id"}},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_with_include_required_db_features
//
// Go: SQLite, which has no covering indexes, gets no models.W040 either.
func TestIndexesIndexWithIncludeRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ixIncludeRequired{}))
}

// ixFuncRequired is the Model of
// IndexesTests.test_func_index_required_db_features.
type ixFuncRequired struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares an index on an expression and requires expression indexes.
func (ixFuncRequired) Meta() orm.Meta {
	return orm.Meta{
		Indexes:            []orm.Index{{Expressions: []orm.Expr{orm.Lower("name")}, Name: "index_lower_name"}},
		RequiredDBFeatures: []orm.Feature{orm.FeatureExpressionIndexes},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_required_db_features
func TestIndexesFuncIndexRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ixFuncRequired{}))
}

// ixInclude is the Model of IndexesTests.test_index_with_include.
type ixInclude struct {
	ID  int64
	Age int64
}

// Meta declares a covering index.
func (ixInclude) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"age"}, Name: "index_age_include_id", Include: []string{"id"}},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_with_include
//
// Go: the port runs the checks with a SQLite and a PostgreSQL database
// default. Without databases, the check does not run.
func TestIndexesIndexWithInclude(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixInclude{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support indexes with non-key columns.",
		checks.Hint("Non-key columns will be ignored. Silence this warning if you don't care about it."),
		checks.Obj(model(t, reg, &ixInclude{})),
		checks.ID("models.W040"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
	assertMessages(t, modelMessages(reg))
}

// ixIncludeMissing is the Model of
// IndexesTests.test_index_include_pointing_to_missing_field.
type ixIncludeMissing struct {
	ID int64
}

// Meta declares a covering index with a field the model lacks.
func (ixIncludeMissing) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"id"}, Include: []string{"missing_field"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_include_pointing_to_missing_field
func TestIndexesIndexIncludePointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to the nonexistent field 'missing_field'.", &ixIncludeMissing{})
}

// ixIncludeM2M is the Model of
// IndexesTests.test_index_include_pointing_to_m2m_field.
type ixIncludeM2M struct {
	ID  int64
	M2m orm.M2M[ixIncludeM2M]
}

// Meta declares a covering index with the many-to-many field.
func (ixIncludeM2M) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"id"}, Include: []string{"m2m"}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_include_pointing_to_m2m_field
func TestIndexesIndexIncludePointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'indexes'.", &ixIncludeM2M{})
}

// ixParent is the Parent of
// IndexesTests.test_index_include_pointing_to_non_local_field and the Foo of
// IndexesTests.test_func_index_pointing_to_non_local_field.
type ixParent struct {
	ID     int64
	Field1 string `orm:"max_length=15"`
}

// ixIncludeChild is the multi-table child Child of
// IndexesTests.test_index_include_pointing_to_non_local_field.
type ixIncludeChild struct {
	ixParent
	Field2 int64
}

// Meta declares a covering index with a field of the parent.
func (ixIncludeChild) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"field2"}, Include: []string{"field1"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_include_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestIndexesIndexIncludePointingToNonLocalField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to field 'field1' which is not local to model 'ixIncludeChild'.",
		&ixParent{}, &ixIncludeChild{})
}

// ixIncludeFK is the Model of IndexesTests.test_index_include_pointing_to_fk.
type ixIncludeFK struct {
	ID  int64
	Fk1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_1"`
	Fk2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_2"`
}

// Meta declares a covering index with one foreign key by its column
// attribute and one by its name.
func (ixIncludeFK) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{
		{Fields: []string{"id"}, Include: []string{"fk1_id", "fk2"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_index_include_pointing_to_fk
//
// Go: the attribute of the Go field Fk1 is fk1. Django skips the test on a
// database without covering indexes; the port checks with PostgreSQL.
func TestIndexesIndexIncludePointingToFK(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &utFoo{}, &ixIncludeFK{})
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ixFunc is the Model of IndexesTests.test_func_index.
type ixFunc struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares an index on an expression.
func (ixFunc) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Expressions: []orm.Expr{orm.Lower("name")}, Name: "index_lower_name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index
//
// Go: both backends create indexes on expressions, so models.W043 never
// fires.
func TestIndexesFuncIndex(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixFunc{})
	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver))
	}
}

// ixComplex is the Model of
// IndexesTests.test_func_index_complex_expression_custom_lookup.
type ixComplex struct {
	ID     int64
	Height int64
	Weight int64
}

// Meta declares an index on an expression with a transform.
func (ixComplex) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{
		Expressions: []orm.Expr{orm.F("height").Div(orm.F("weight__abs").Add(orm.Value(5)))},
		Name:        "name",
	}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_complex_expression_custom_lookup
//
// Go: the check reads the first part of a key, as Django's does; the port
// registers no abs transform, which only the SQL of the index needs.
func TestIndexesFuncIndexComplexExpressionCustomLookup(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ixComplex{})
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ixFuncMissing is the Model of
// IndexesTests.test_func_index_pointing_to_missing_field.
type ixFuncMissing struct {
	ID int64
}

// Meta declares an index on a function of a field the model lacks.
func (ixFuncMissing) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Expressions: []orm.Expr{orm.OrderBy(orm.Lower("missing_field").Desc())}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_missing_field
func TestIndexesFuncIndexPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to the nonexistent field 'missing_field'.", &ixFuncMissing{})
}

// ixFuncNested is the Model of
// IndexesTests.test_func_index_pointing_to_missing_field_nested.
type ixFuncNested struct {
	ID int64
}

// Meta declares an index on nested functions of a field the model lacks.
func (ixFuncNested) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Expressions: []orm.Expr{orm.Abs(orm.Round("missing_field", 0))}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_missing_field_nested
func TestIndexesFuncIndexPointingToMissingFieldNested(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to the nonexistent field 'missing_field'.", &ixFuncNested{})
}

// ixFuncM2M is the Model of IndexesTests.test_func_index_pointing_to_m2m_field.
type ixFuncM2M struct {
	ID  int64
	M2m orm.M2M[ixFuncM2M]
}

// Meta declares an index on a function of the many-to-many field.
func (ixFuncM2M) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Expressions: []orm.Expr{orm.Lower("m2m")}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_m2m_field
func TestIndexesFuncIndexPointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'indexes'.", &ixFuncM2M{})
}

// ixFuncChild is the multi-table child Bar of
// IndexesTests.test_func_index_pointing_to_non_local_field.
type ixFuncChild struct {
	ixParent
}

// Meta declares an index on a function of a field of the parent.
func (ixFuncChild) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Expressions: []orm.Expr{orm.Lower("field1")}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestIndexesFuncIndexPointingToNonLocalField(t *testing.T) {
	assertRegisterError(t, "'indexes' refers to field 'field1' which is not local to model 'ixFuncChild'.",
		&ixParent{}, &ixFuncChild{})
}

// ixFuncFK is the Bar of IndexesTests.test_func_index_pointing_to_fk.
type ixFuncFK struct {
	ID   int64
	Foo1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_1"`
	Foo2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=bar_2"`
}

// Meta declares an index on functions of one foreign key by its column
// attribute and one by its name.
func (ixFuncFK) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{
		Expressions: []orm.Expr{orm.Lower("foo1_id"), orm.Lower("foo2")},
		Name:        "index_name",
	}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::IndexesTests.test_func_index_pointing_to_fk
//
// Go: the attribute of the Go field Foo1 is foo1.
func TestIndexesFuncIndexPointingToFK(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &utFoo{}, &ixFuncFK{})
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}
