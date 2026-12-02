package checks_test

import (
	"encoding/json"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the ordering tests of the OtherModelTests of
// Django's tests/invalid_models_tests/test_models.py, and
// JSONFieldTests.test_ordering_pointing_to_json_field_value.

// No Go counterpart: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_non_iterable
//
// Go: Meta.Ordering is a []string, which rules out other values at compile
// time (models.E014).

// ordQuestion is the Question of the order_with_respect_to tests of
// OtherModelTests.
type ordQuestion struct {
	ID int64
}

// ordAnswer is the Answer of
// OtherModelTests.test_just_order_with_respect_to_no_errors.
type ordAnswer struct {
	ID       int64
	Question orm.FK[ordQuestion] `orm:"on_delete=cascade"`
	Order    orm.OrderWrt
}

// Meta orders answers with respect to their question.
func (ordAnswer) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "question"} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_just_order_with_respect_to_no_errors
func TestOrderingJustOrderWithRespectToNoErrors(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ordQuestion{}, &ordAnswer{})))
}

// ordOrderedAnswer is the Answer of
// OtherModelTests.test_ordering_with_order_with_respect_to.
type ordOrderedAnswer struct {
	ID       int64
	Question orm.FK[ordQuestion] `orm:"on_delete=cascade"`
	Order    int32
	Sort     orm.OrderWrt
}

// Meta sets both an ordering and an order with respect to the question.
func (ordOrderedAnswer) Meta() orm.Meta {
	return orm.Meta{OrderWithRespectTo: "question", Ordering: []string{"order"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_with_order_with_respect_to
//
// Go: the model declares the _order field that Django adds, under the Go
// name Sort.
func TestOrderingWithOrderWithRespectTo(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ordQuestion{}, &ordOrderedAnswer{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"'ordering' and 'order_with_respect_to' cannot be used together.",
		checks.Obj(model(t, reg, &ordOrderedAnswer{})),
		checks.ID("models.E021"),
	))
}

// orderingError returns Django's models.E015 message for key on m.
func orderingError(m *orm.Model, key string) checks.Message {
	return checks.Error(
		"'ordering' refers to the nonexistent field, related field, or lookup '"+key+"'.",
		checks.Obj(m),
		checks.ID("models.E015"),
	)
}

// assertOrderingError checks that the checks of the models report the
// ordering key of the last of them.
func assertOrderingError(t *testing.T, key string, models ...any) {
	t.Helper()
	reg := modelRegistry(t, invalidModelsApp, models...)
	assertMessages(t, modelMessages(reg), orderingError(model(t, reg, models[len(models)-1]), key))
}

// ordJust is the Model of OtherModelTests.test_just_ordering_no_errors.
type ordJust struct {
	ID    int64
	Order uint32
}

// Meta orders by a field.
func (ordJust) Meta() orm.Meta { return orm.Meta{Ordering: []string{"order"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_just_ordering_no_errors
func TestOrderingJustOrderingNoErrors(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ordJust{})))
}

// ordRelationModel is the RelationModel of OtherModelTests.test_non_valid.
type ordRelationModel struct {
	ID int64
}

// ordNonValid is the Model of OtherModelTests.test_non_valid.
type ordNonValid struct {
	ID       int64
	Relation orm.M2M[ordRelationModel]
}

// Meta orders by the many-to-many field.
func (ordNonValid) Meta() orm.Meta { return orm.Meta{Ordering: []string{"relation"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_non_valid
func TestOrderingNonValid(t *testing.T) {
	assertOrderingError(t, "relation", &ordRelationModel{}, &ordNonValid{})
}

// ordMissing is the Model of
// OtherModelTests.test_ordering_pointing_to_missing_field.
type ordMissing struct {
	ID int64
}

// Meta orders by a field the model lacks.
func (ordMissing) Meta() orm.Meta { return orm.Meta{Ordering: []string{"missing_field"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_missing_field
func TestOrderingPointingToMissingField(t *testing.T) {
	assertOrderingError(t, "missing_field", &ordMissing{})
}

// ordMissingFK is the Model of
// OtherModelTests.test_ordering_pointing_to_missing_foreignkey_field.
type ordMissingFK struct {
	ID             int64
	MissingFkField int64
}

// Meta orders by the attname that the field would have as a foreign key.
func (ordMissingFK) Meta() orm.Meta { return orm.Meta{Ordering: []string{"missing_fk_field_id"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_missing_foreignkey_field
func TestOrderingPointingToMissingForeignKeyField(t *testing.T) {
	assertOrderingError(t, "missing_fk_field_id", &ordMissingFK{})
}

// ordMissingRelated is the Model of
// OtherModelTests.test_ordering_pointing_to_missing_related_field.
type ordMissingRelated struct {
	ID   int64
	Test int64
}

// Meta orders by a field of a relation the model lacks.
func (ordMissingRelated) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"missing_related__id"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_missing_related_field
func TestOrderingPointingToMissingRelatedField(t *testing.T) {
	assertOrderingError(t, "missing_related__id", &ordMissingRelated{})
}

// ordParent is the Parent of the ordering tests that order by a field of a
// related model.
type ordParent struct {
	ID int64
}

// ordMissingRelatedModel is the Child of
// OtherModelTests.test_ordering_pointing_to_missing_related_model_field.
type ordMissingRelatedModel struct {
	ID     int64
	Parent orm.FK[ordParent] `orm:"on_delete=cascade"`
}

// Meta orders by a field the related model lacks.
func (ordMissingRelatedModel) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"parent__missing_field"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_missing_related_model_field
func TestOrderingPointingToMissingRelatedModelField(t *testing.T) {
	assertOrderingError(t, "parent__missing_field", &ordParent{}, &ordMissingRelatedModel{})
}

// ordNonRelated is the Child of
// OtherModelTests.test_ordering_pointing_to_non_related_field.
type ordNonRelated struct {
	ID     int64
	Parent int64
}

// Meta orders over a field that is no relation.
func (ordNonRelated) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"parent__missing_field"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_non_related_field
func TestOrderingPointingToNonRelatedField(t *testing.T) {
	assertOrderingError(t, "parent__missing_field", &ordNonRelated{})
}

// ordParent2 is the Parent2 of
// OtherModelTests.test_ordering_pointing_to_two_related_model_field.
type ordParent2 struct {
	ID int64
}

// ordParent1 is the Parent1 of
// OtherModelTests.test_ordering_pointing_to_two_related_model_field.
type ordParent1 struct {
	ID      int64
	Parent2 orm.FK[ordParent2] `orm:"on_delete=cascade"`
}

// ordTwoRelated is the Child of
// OtherModelTests.test_ordering_pointing_to_two_related_model_field.
type ordTwoRelated struct {
	ID      int64
	Parent1 orm.FK[ordParent1] `orm:"on_delete=cascade"`
}

// Meta orders by a field that the model two relations away lacks.
func (ordTwoRelated) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"parent1__parent2__missing_field"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_two_related_model_field
func TestOrderingPointingToTwoRelatedModelField(t *testing.T) {
	assertOrderingError(t, "parent1__parent2__missing_field", &ordParent2{}, &ordParent1{}, &ordTwoRelated{})
}

// ordFieldsParent is the Parent of
// OtherModelTests.test_ordering_pointing_multiple_times_to_model_fields.
type ordFieldsParent struct {
	ID     int64
	Field1 string `orm:"max_length=100"`
	Field2 string `orm:"max_length=100"`
}

// ordMultipleTimes is the Child of
// OtherModelTests.test_ordering_pointing_multiple_times_to_model_fields.
type ordMultipleTimes struct {
	ID     int64
	Parent orm.FK[ordFieldsParent] `orm:"on_delete=cascade"`
}

// Meta orders by a field of the related model followed by another field.
func (ordMultipleTimes) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"parent__field1__field2"}}
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_multiple_times_to_model_fields
func TestOrderingPointingMultipleTimesToModelFields(t *testing.T) {
	assertOrderingError(t, "parent__field1__field2", &ordFieldsParent{}, &ordMultipleTimes{})
}

// ordLookup is the Model of
// OtherModelTests.test_ordering_allows_registered_lookups.
type ordLookup struct {
	ID   int64
	Test string `orm:"max_length=100"`
}

// Meta orders by a transform of a field.
func (ordLookup) Meta() orm.Meta { return orm.Meta{Ordering: []string{"test__lower"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_allows_registered_lookups
func TestOrderingAllowsRegisteredLookups(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ordLookup{})
	assertMessages(t, modelMessages(reg), orderingError(model(t, reg, &ordLookup{}), "test__lower"))
	unregister := orm.RegisterTransform(orm.KindChar, "lower", func(arg any) orm.Expr { return orm.Lower(arg) })
	defer unregister()
	assertMessages(t, modelMessages(reg))
}

// ordIsNull is the Model of
// OtherModelTests.test_ordering_pointing_to_lookup_not_transform.
type ordIsNull struct {
	ID   int64
	Test string `orm:"max_length=100"`
}

// Meta orders by a lookup of a field.
func (ordIsNull) Meta() orm.Meta { return orm.Meta{Ordering: []string{"test__isnull"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_lookup_not_transform
func TestOrderingPointingToLookupNotTransform(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ordIsNull{})))
}

// ordRelatedPK is the Child of
// OtherModelTests.test_ordering_pointing_to_related_model_pk.
type ordRelatedPK struct {
	ID     int64
	Parent orm.FK[ordParent] `orm:"on_delete=cascade"`
}

// Meta orders by the primary key of the related model.
func (ordRelatedPK) Meta() orm.Meta { return orm.Meta{Ordering: []string{"parent__pk"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_related_model_pk
func TestOrderingPointingToRelatedModelPK(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ordParent{}, &ordRelatedPK{})))
}

// ordFKField is the Child of
// OtherModelTests.test_ordering_pointing_to_foreignkey_field.
type ordFKField struct {
	ID     int64
	Parent orm.FK[ordParent] `orm:"on_delete=cascade"`
}

// Meta orders by the attname of the foreign key.
func (ordFKField) Meta() orm.Meta { return orm.Meta{Ordering: []string{"parent_id"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_ordering_pointing_to_foreignkey_field
func TestOrderingPointingToForeignKeyField(t *testing.T) {
	assertMessages(t, modelMessages(modelRegistry(t, invalidModelsApp, &ordParent{}, &ordFKField{})))
}

// ordJSON is the Model of
// JSONFieldTests.test_ordering_pointing_to_json_field_value.
type ordJSON struct {
	ID    int64
	Field json.RawMessage
}

// Meta orders by a key of the JSON field.
func (ordJSON) Meta() orm.Meta { return orm.Meta{Ordering: []string{"field__value"}} }

// Ported from Django: tests/invalid_models_tests/test_models.py::JSONFieldTests.test_ordering_pointing_to_json_field_value
func TestOrderingPointingToJSONFieldValue(t *testing.T) {
	reg := modelRegistry(t, invalidModelsApp, &ordJSON{})
	for _, driver := range []string{conf.DriverSQLite, conf.DriverPostgres} {
		assertMessages(t, databaseMessages(reg, driver))
	}
}
