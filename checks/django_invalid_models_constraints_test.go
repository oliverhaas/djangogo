package checks_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the ConstraintsTests of Django's
// tests/invalid_models_tests/test_models.py. As for indexes, the registry
// refuses a constraint that refers to a field the model lacks (models.E012),
// to a many-to-many field (models.E013), to a field of a parent model
// (models.E016) or to a field over a relation (models.E041), with Django's
// messages. It reports the references of every constraint together.
//
// Both backends create check constraints, partial unique constraints and
// unique constraints on expressions, so models.W027, models.W036 and
// models.W044 never fire. SQLite creates no deferrable unique constraint
// (models.W038) and no unique constraint with Include (models.W039); a model
// whose Meta.RequiredDBFeatures names the feature gets no warning.

// No Go counterpart: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_include_pointing_to_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_composite_primary_key
//
// Go: the ORM has no CompositePrimaryKey.

// assertRegisterErrors checks that registering models fails with an error
// that contains each of want.
func assertRegisterErrors(t *testing.T, want []string, models ...any) {
	t.Helper()
	err := registerError(models...)
	if err == nil {
		t.Fatalf("register error = nil, want %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("register error = %v, want it to contain %q", err, w)
		}
	}
	if got, n := strings.Count(err.Error(), "'constraints' refers to"), len(want); got != n {
		t.Errorf("register error = %v, want %d errors, got %d", err, n, got)
	}
}

// joinedFieldErrors returns Django's models.E041 message for each key.
func joinedFieldErrors(keys ...string) []string {
	out := make([]string, len(keys))
	for i, key := range keys {
		out[i] = "'constraints' refers to the joined field '" + key + "'."
	}
	return out
}

// assertNoDatabaseMessages checks that the model checks of reg report
// nothing for a database of either backend.
func assertNoDatabaseMessages(t *testing.T, reg *orm.Registry) {
	t.Helper()
	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver))
	}
}

// ckAdult is the Model of ConstraintsTests.test_check_constraints.
type ckAdult struct {
	ID  int64
	Age int64
}

// Meta declares a check constraint.
func (ckAdult) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Condition: orm.Q("age__gte", 18), Name: "is_adult"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraints
func TestConstraintsCheckConstraints(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ckAdult{}))
}

// ckMissing is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_missing_field.
type ckMissing struct {
	ID int64
}

// Meta declares a check constraint on a field the model lacks.
func (ckMissing) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("missing_field", 2)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_missing_field
func TestConstraintsCheckConstraintPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ckMissing{})
}

// ckReverseFK is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_reverse_fk.
type ckReverseFK struct {
	ID     int64
	Parent orm.FK[ckReverseFK] `orm:"on_delete=cascade;related_name=parents"`
}

// Meta declares a check constraint on the reverse side of the foreign key.
func (ckReverseFK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("parents", 3)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_reverse_fk
func TestConstraintsCheckConstraintPointingToReverseFK(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'parents'.", &ckReverseFK{})
}

// ckReverseO2O is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_reverse_o2o.
type ckReverseO2O struct {
	ID     int64
	Parent orm.O2O[ckReverseO2O] `orm:"on_delete=cascade;related_name=model"`
}

// Meta declares a check constraint on the reverse side of the one-to-one
// field.
func (ckReverseO2O) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("model__isnull", true)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_reverse_o2o
//
// Go: the one-to-one field names its reverse side model, which is Django's
// default name for the model Model.
func TestConstraintsCheckConstraintPointingToReverseO2O(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'model'.", &ckReverseO2O{})
}

// ckM2M is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_m2m_field.
type ckM2M struct {
	ID  int64
	M2m orm.M2M[ckM2M]
}

// Meta declares a check constraint on the many-to-many field.
func (ckM2M) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("m2m", 2)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_m2m_field
func TestConstraintsCheckConstraintPointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'constraints'.", &ckM2M{})
}

// ckFK is the Model of ConstraintsTests.test_check_constraint_pointing_to_fk.
type ckFK struct {
	ID  int64
	Fk1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_1"`
	Fk2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_2"`
}

// Meta declares a check constraint on one foreign key by its column
// attribute and one by its name.
func (ckFK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("fk1_id", 2).Or(orm.Q("fk2", 2))},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_fk
//
// Go: the attribute of the Go field Fk1 is fk1.
func TestConstraintsCheckConstraintPointingToFK(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &utFoo{}, &ckFK{}))
}

// ckPK is the Model of ConstraintsTests.test_check_constraint_pointing_to_pk.
type ckPK struct {
	ID  int64
	Age int16
}

// Meta declares a check constraint on the primary key by its alias pk.
func (ckPK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("pk__gt", 5).And(orm.Q("age__gt", orm.F("pk")))},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_pk
func TestConstraintsCheckConstraintPointingToPK(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ckPK{}))
}

// ckChild is the multi-table child Child of
// ConstraintsTests.test_check_constraint_pointing_to_non_local_field.
type ckChild struct {
	ixFoo
}

// Meta declares a check constraint on a field of the parent.
func (ckChild) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{Name: "name", Condition: orm.Q("field1", 1)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestConstraintsCheckConstraintPointingToNonLocalField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to field 'field1' which is not local to model 'ckChild'.",
		&ixFoo{}, &ckChild{})
}

// ckJoined is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_joined_fields.
type ckJoined struct {
	ID       int64
	Name     string `orm:"max_length=10"`
	Field1   uint16
	Field2   uint16
	Field3   uint16
	Parent   orm.FK[ckJoined]  `orm:"on_delete=cascade"`
	Previous orm.O2O[ckJoined] `orm:"on_delete=cascade;related_name=next"`
}

// Meta declares check constraints that reach fields over the relations.
func (ckJoined) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{
			Name:      "name1",
			Condition: orm.Q("field1__lt", orm.F("parent__field1").Add(orm.F("parent__field2"))),
		},
		orm.CheckConstraint{Name: "name2", Condition: orm.Q("name", orm.Lower("parent__name"))},
		orm.CheckConstraint{Name: "name3", Condition: orm.Q("parent__field3", orm.F("field1"))},
		orm.CheckConstraint{Name: "name4", Condition: orm.Q("name", orm.Lower("previous__name"))},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_joined_fields
func TestConstraintsCheckConstraintPointingToJoinedFields(t *testing.T) {
	want := joinedFieldErrors("parent__field1", "parent__field2", "parent__field3", "parent__name", "previous__name")
	assertRegisterErrors(t, want, &ckJoined{})
}

// ckJoinedComplex is the Model of
// ConstraintsTests.test_check_constraint_pointing_to_joined_fields_complex_check.
type ckJoinedComplex struct {
	ID     int64
	Name   uint16
	Field1 uint16
	Field2 uint16
	Parent orm.FK[ckJoinedComplex] `orm:"on_delete=cascade"`
}

// Meta declares a check constraint that reaches fields over the relation in
// nested conditions.
func (ckJoinedComplex) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.CheckConstraint{
			Name: "name",
			Condition: orm.Q("name", "test").And(orm.Q("field1__lt", orm.F("parent__field1"))).
				Or(orm.Q("name__startswith", orm.Lower("parent__name")).
					And(orm.Q("field1__gte", orm.F("parent__field1").Add(orm.F("parent__field2"))))).
				Or(orm.Q("name", "test1")),
		},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraint_pointing_to_joined_fields_complex_check
func TestConstraintsCheckConstraintPointingToJoinedFieldsComplexCheck(t *testing.T) {
	assertRegisterErrors(t, joinedFieldErrors("parent__field1", "parent__field2", "parent__name"), &ckJoinedComplex{})
}

// ucCondition is the Model of
// ConstraintsTests.test_unique_constraint_with_condition.
type ucCondition struct {
	ID  int64
	Age int64
}

// Meta declares a partial unique constraint.
func (ucCondition) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_gte_100", Condition: orm.Q("age__gte", 100)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_with_condition
func TestConstraintsUniqueConstraintWithCondition(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucCondition{}))
}

// ucConditionMissing is the Model of
// ConstraintsTests.test_unique_constraint_condition_pointing_to_missing_field.
type ucConditionMissing struct {
	ID  int64
	Age int16
}

// Meta declares a unique constraint whose condition names a field the model
// lacks.
func (ucConditionMissing) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Name: "name", Fields: []string{"age"}, Condition: orm.Q("missing_field", 2)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_condition_pointing_to_missing_field
func TestConstraintsUniqueConstraintConditionPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ucConditionMissing{})
}

// ucConditionJoined is the Model of
// ConstraintsTests.test_unique_constraint_condition_pointing_to_joined_fields.
type ucConditionJoined struct {
	ID     int64
	Age    int16
	Parent orm.FK[ucConditionJoined] `orm:"on_delete=cascade"`
}

// Meta declares a unique constraint whose condition reaches a field over the
// relation.
func (ucConditionJoined) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Name: "name", Fields: []string{"age"}, Condition: orm.Q("parent__age__lt", 2)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_condition_pointing_to_joined_fields
func TestConstraintsUniqueConstraintConditionPointingToJoinedFields(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the joined field 'parent__age__lt'.", &ucConditionJoined{})
}

// ucReverseO2O is the Model of
// ConstraintsTests.test_unique_constraint_pointing_to_reverse_o2o.
type ucReverseO2O struct {
	ID     int64
	Parent orm.O2O[ucReverseO2O] `orm:"on_delete=cascade;related_name=model"`
}

// Meta declares a unique constraint whose condition names the reverse side
// of the one-to-one field.
func (ucReverseO2O) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"parent"}, Name: "name", Condition: orm.Q("model__isnull", true)},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_reverse_o2o
//
// Go: the one-to-one field names its reverse side model, which is Django's
// default name for the model Model.
func TestConstraintsUniqueConstraintPointingToReverseO2O(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'model'.", &ucReverseO2O{})
}

// ucMissing is the Model of
// ConstraintsTests.test_unique_constraint_pointing_to_missing_field.
type ucMissing struct {
	ID int64
}

// Meta declares a unique constraint on a field the model lacks.
func (ucMissing) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"missing_field"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_missing_field
func TestConstraintsUniqueConstraintPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ucMissing{})
}

// ucM2M is the Model of
// ConstraintsTests.test_unique_constraint_pointing_to_m2m_field.
type ucM2M struct {
	ID  int64
	M2m orm.M2M[ucM2M]
}

// Meta declares a unique constraint on the many-to-many field.
func (ucM2M) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.UniqueConstraint{Fields: []string{"m2m"}, Name: "name"}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_m2m_field
func TestConstraintsUniqueConstraintPointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'constraints'.", &ucM2M{})
}

// ucChild is the multi-table child Child of
// ConstraintsTests.test_unique_constraint_pointing_to_non_local_field.
type ucChild struct {
	ixFoo
	Field2 int64
}

// Meta declares a unique constraint on a local field and a field of the
// parent.
func (ucChild) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"field2", "field1"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestConstraintsUniqueConstraintPointingToNonLocalField(t *testing.T) {
	assertRegisterErrors(t, []string{"'constraints' refers to field 'field1' which is not local to model 'ucChild'."},
		&ixFoo{}, &ucChild{})
}

// ucFK is the Model of ConstraintsTests.test_unique_constraint_pointing_to_fk.
type ucFK struct {
	ID  int64
	Fk1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_1"`
	Fk2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_2"`
}

// Meta declares a unique constraint on one foreign key by its column
// attribute and one by its name.
func (ucFK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"fk1_id", "fk2"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_pointing_to_fk
//
// Go: the attribute of the Go field Fk1 is fk1.
func TestConstraintsUniqueConstraintPointingToFK(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &utFoo{}, &ucFK{}))
}

// ucDeferrable is the Model of
// ConstraintsTests.test_deferrable_unique_constraint.
type ucDeferrable struct {
	ID  int64
	Age int64
}

// Meta declares a deferred unique constraint.
func (ucDeferrable) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_deferrable", Deferrable: orm.DeferrableDeferred},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_deferrable_unique_constraint
//
// Go: Django checks the database of the test run; the port checks SQLite,
// which has no deferrable unique constraints, and PostgreSQL, which has them.
func TestConstraintsDeferrableUniqueConstraint(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ucDeferrable{})
	m, _ := reg.ModelOf(&ucDeferrable{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support deferrable unique constraints.",
		checks.Hint("A constraint won't be created. Silence this warning if you don't care about it."),
		checks.Obj(m),
		checks.ID("models.W038"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ucInclude is the Model of
// ConstraintsTests.test_unique_constraint_with_include.
type ucInclude struct {
	ID  int64
	Age int64
}

// Meta declares a unique constraint that includes the primary key.
func (ucInclude) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_include_id", Include: []string{"id"}},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_with_include
//
// Go: the port checks SQLite, which has no covering indexes, and PostgreSQL,
// which has them.
func TestConstraintsUniqueConstraintWithInclude(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ucInclude{})
	m, _ := reg.ModelOf(&ucInclude{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support unique constraints with non-key columns.",
		checks.Hint("A constraint won't be created. Silence this warning if you don't care about it."),
		checks.Obj(m),
		checks.ID("models.W039"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ucIncludeMissing is the Model of
// ConstraintsTests.test_unique_constraint_include_pointing_to_missing_field.
type ucIncludeMissing struct {
	ID int64
}

// Meta declares a unique constraint that includes a field the model lacks.
func (ucIncludeMissing) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"id"}, Include: []string{"missing_field"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_include_pointing_to_missing_field
func TestConstraintsUniqueConstraintIncludePointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ucIncludeMissing{})
}

// ucIncludeM2M is the Model of
// ConstraintsTests.test_unique_constraint_include_pointing_to_m2m_field.
type ucIncludeM2M struct {
	ID  int64
	M2m orm.M2M[ucIncludeM2M]
}

// Meta declares a unique constraint that includes the many-to-many field.
func (ucIncludeM2M) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"id"}, Include: []string{"m2m"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_include_pointing_to_m2m_field
func TestConstraintsUniqueConstraintIncludePointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'constraints'.", &ucIncludeM2M{})
}

// ucIncludeChild is the multi-table child Child of
// ConstraintsTests.test_unique_constraint_include_pointing_to_non_local_field.
type ucIncludeChild struct {
	ixFoo
	Field2 int64
}

// Meta declares a unique constraint that includes a field of the parent.
func (ucIncludeChild) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"field2"}, Include: []string{"field1"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_include_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestConstraintsUniqueConstraintIncludePointingToNonLocalField(t *testing.T) {
	assertRegisterErrors(t, []string{"'constraints' refers to field 'field1' which is not local to model 'ucIncludeChild'."},
		&ixFoo{}, &ucIncludeChild{})
}

// ucIncludeFK is the Model of
// ConstraintsTests.test_unique_constraint_include_pointing_to_fk.
type ucIncludeFK struct {
	ID  int64
	Fk1 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_1"`
	Fk2 orm.FK[utFoo] `orm:"on_delete=cascade;related_name=target_2"`
}

// Meta declares a unique constraint that includes one foreign key by its
// column attribute and one by its name.
func (ucIncludeFK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"id"}, Include: []string{"fk1_id", "fk2"}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_include_pointing_to_fk
//
// Go: the attribute of the Go field Fk1 is fk1. Django skips the test on a
// database without covering indexes; the port checks with PostgreSQL.
func TestConstraintsUniqueConstraintIncludePointingToFK(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &utFoo{}, &ucIncludeFK{})
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ucFunc is the Model of ConstraintsTests.test_func_unique_constraint.
type ucFunc struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares a unique constraint on an expression.
func (ucFunc) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("name")}, Name: "lower_name_uq"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint
func TestConstraintsFuncUniqueConstraint(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucFunc{}))
}

// ucNulls is the Model of ConstraintsTests.test_unique_constraint_nulls_distinct.
type ucNulls struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares a unique constraint that treats nulls as equal.
func (ucNulls) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Fields: []string{"name"}, Name: "name_uq_distinct_null", NullsNotDistinct: true},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_nulls_distinct
//
// Go: NullsNotDistinct is Django's nulls_distinct=False; nulls_distinct=True
// is the default, which the constraint does not record. Django warns about
// both on SQLite.
func TestConstraintsUniqueConstraintNullsDistinct(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ucNulls{})
	m, _ := reg.ModelOf(&ucNulls{})
	assertMessages(t, databaseMessages(reg, conf.DriverSQLite), checks.Warning(
		"SQLite does not support unique constraints with nulls distinct.",
		checks.Hint("A constraint won't be created. Silence this warning if you don't care about it."),
		checks.Obj(m),
		checks.ID("models.W047"),
	))
	assertMessages(t, databaseMessages(reg, conf.DriverPostgres))
}

// ucComplex is the Model of
// ConstraintsTests.test_func_unique_constraint_expression_custom_lookup.
type ucComplex struct {
	ID     int64
	Height int64
	Weight int64
}

// Meta declares a unique constraint on an expression with a transform.
func (ucComplex) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{orm.UniqueConstraint{
		Expressions: []orm.Expr{orm.F("height").Div(orm.F("weight__abs").Add(orm.Value(5)))},
		Name:        "name",
	}}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_expression_custom_lookup
//
// Go: the check reads the first part of a key, as Django's does; the port
// registers no abs transform, which only the SQL of the constraint needs.
func TestConstraintsFuncUniqueConstraintExpressionCustomLookup(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucComplex{}))
}

// ucFuncMissing is the Model of
// ConstraintsTests.test_func_unique_constraint_pointing_to_missing_field.
type ucFuncMissing struct {
	ID int64
}

// Meta declares a unique constraint on a function of a field the model
// lacks.
func (ucFuncMissing) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.OrderBy(orm.Lower("missing_field").Desc())}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_to_missing_field
func TestConstraintsFuncUniqueConstraintPointingToMissingField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ucFuncMissing{})
}

// ucFuncNested is the Model of
// ConstraintsTests.test_func_unique_constraint_pointing_to_missing_field_nested.
type ucFuncNested struct {
	ID int64
}

// Meta declares a unique constraint on nested functions of a field the model
// lacks.
func (ucFuncNested) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Abs(orm.Round("missing_field", 0))}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_to_missing_field_nested
func TestConstraintsFuncUniqueConstraintPointingToMissingFieldNested(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to the nonexistent field 'missing_field'.", &ucFuncNested{})
}

// ucFuncM2M is the Model of
// ConstraintsTests.test_func_unique_constraint_pointing_to_m2m_field.
type ucFuncM2M struct {
	ID  int64
	M2m orm.M2M[ucFuncM2M]
}

// Meta declares a unique constraint on a function of the many-to-many field.
func (ucFuncM2M) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("m2m")}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_to_m2m_field
func TestConstraintsFuncUniqueConstraintPointingToM2MField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to a ManyToManyField 'm2m', but "+
		"ManyToManyFields are not permitted in 'constraints'.", &ucFuncM2M{})
}

// ucFuncChild is the multi-table child Bar of
// ConstraintsTests.test_func_unique_constraint_pointing_to_non_local_field.
type ucFuncChild struct {
	ixParent
}

// Meta declares a unique constraint on a function of a field of the parent.
func (ucFuncChild) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("field1")}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_to_non_local_field
//
// Go: the message names the Go type of the model.
func TestConstraintsFuncUniqueConstraintPointingToNonLocalField(t *testing.T) {
	assertRegisterError(t, "'constraints' refers to field 'field1' which is not local to model 'ucFuncChild'.",
		&ixParent{}, &ucFuncChild{})
}

// ucCharFoo is the Foo of ConstraintsTests.test_func_unique_constraint_pointing_to_fk.
type ucCharFoo struct {
	ID string `orm:"pk;max_length=255"`
}

// ucFuncFK is the Bar of ConstraintsTests.test_func_unique_constraint_pointing_to_fk.
type ucFuncFK struct {
	ID   int64
	Foo1 orm.FK[ucCharFoo] `orm:"on_delete=cascade;related_name=bar_1"`
	Foo2 orm.FK[ucCharFoo] `orm:"on_delete=cascade;related_name=bar_2"`
}

// Meta declares a unique constraint on functions of one foreign key by its
// column attribute and one by its name.
func (ucFuncFK) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{
		orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("foo1_id"), orm.Lower("foo2")}, Name: "name"},
	}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_pointing_to_fk
//
// Go: the attribute of the Go field Foo1 is foo1.
func TestConstraintsFuncUniqueConstraintPointingToFK(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucCharFoo{}, &ucFuncFK{}))
}

// ckAdultRequired is the Model of
// ConstraintsTests.test_check_constraints_required_db_features.
type ckAdultRequired struct {
	ID  int64
	Age int64
}

// Meta declares a check constraint and requires check constraints.
func (ckAdultRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeatureTableCheckConstraints},
		Constraints: []orm.Constraint{
			orm.CheckConstraint{Condition: orm.Q("age__gte", 18), Name: "is_adult"},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_check_constraints_required_db_features
func TestConstraintsCheckConstraintsRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ckAdultRequired{}))
}

// ucConditionRequired is the Model of
// ConstraintsTests.test_unique_constraint_with_condition_required_db_features.
type ucConditionRequired struct {
	ID  int64
	Age int64
}

// Meta declares a partial unique constraint and requires partial indexes.
func (ucConditionRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeaturePartialIndexes},
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_gte_100", Condition: orm.Q("age__gte", 100)},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_with_condition_required_db_features
func TestConstraintsUniqueConstraintWithConditionRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucConditionRequired{}))
}

// ucDeferrableRequired is the Model of
// ConstraintsTests.test_deferrable_unique_constraint_required_db_features.
type ucDeferrableRequired struct {
	ID  int64
	Age int64
}

// Meta declares a deferrable unique constraint and requires such
// constraints.
func (ucDeferrableRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeatureDeferrableUniqueConstraints},
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_deferrable", Deferrable: orm.DeferrableImmediate},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_deferrable_unique_constraint_required_db_features
//
// Go: SQLite, which has no deferrable unique constraints, gets no
// models.W038 either.
func TestConstraintsDeferrableUniqueConstraintRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucDeferrableRequired{}))
}

// ucIncludeRequired is the Model of
// ConstraintsTests.test_unique_constraint_with_include_required_db_features.
type ucIncludeRequired struct {
	ID  int64
	Age int64
}

// Meta declares a unique constraint with non-key columns and requires
// covering indexes.
func (ucIncludeRequired) Meta() orm.Meta {
	return orm.Meta{
		RequiredDBFeatures: []orm.Feature{orm.FeatureCoveringIndexes},
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"age"}, Name: "unique_age_include_id", Include: []string{"id"}},
		},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_with_include_required_db_features
//
// Go: SQLite, which has no covering indexes, gets no models.W039 either.
func TestConstraintsUniqueConstraintWithIncludeRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucIncludeRequired{}))
}

// ucFuncRequired is the Model of
// ConstraintsTests.test_func_unique_constraint_required_db_features.
type ucFuncRequired struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares a unique constraint on an expression and requires
// expression indexes.
func (ucFuncRequired) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Expressions: []orm.Expr{orm.Lower("name")}, Name: "lower_name_unq"},
		},
		RequiredDBFeatures: []orm.Feature{orm.FeatureExpressionIndexes},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_func_unique_constraint_required_db_features
func TestConstraintsFuncUniqueConstraintRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucFuncRequired{}))
}

// ucNullsRequired is the Model of
// ConstraintsTests.test_unique_constraint_nulls_distinct_required_db_features.
type ucNullsRequired struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta declares a unique constraint that treats nulls as equal and
// requires such constraints.
func (ucNullsRequired) Meta() orm.Meta {
	return orm.Meta{
		Constraints: []orm.Constraint{
			orm.UniqueConstraint{Fields: []string{"name"}, Name: "name_uq_distinct_null", NullsNotDistinct: true},
		},
		RequiredDBFeatures: []orm.Feature{orm.FeatureNullsDistinctUniqueConstraints},
	}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::ConstraintsTests.test_unique_constraint_nulls_distinct_required_db_features
//
// Go: Django sets nulls_distinct=True, the default, which a Go constraint
// does not record; the port sets NullsNotDistinct, which SQLite warns about
// without the required feature (models.W047).
func TestConstraintsUniqueConstraintNullsDistinctRequiredDBFeatures(t *testing.T) {
	assertNoDatabaseMessages(t, modelRegistry(t, invalidModelsApp, &ucNullsRequired{}))
}
