package checks_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the relation tests of Django's
// tests/invalid_models_tests/test_relative_fields.py that check the models
// of a many-to-many relation and the intermediate model. Where Django's
// check reports a broken intermediate model (fields.E331 to fields.E339),
// Resolve refuses the registry with Django's message, so a port registers
// the models, resolves them and checks the error.
//
// Every port registers its models in a registry of its own, as Django's
// isolate_apps.

// resolveError registers models in order in a registry of their own,
// resolves the registry and returns the first error.
func resolveError(models ...any) error {
	reg := orm.NewRegistry()
	for _, m := range models {
		if _, err := reg.RegisterApp(invalidModelsApp, m); err != nil {
			return err
		}
	}
	return reg.Resolve()
}

// assertResolveError checks that resolving models fails with an error that
// contains each of want, in order.
func assertResolveError(t *testing.T, want []string, models ...any) {
	t.Helper()
	err := resolveError(models...)
	if err == nil {
		t.Fatalf("resolve error = nil, want %q", want)
	}
	rest := err.Error()
	for _, w := range want {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Fatalf("resolve error = %v, want it to contain %q after the messages before it", err, w)
		}
		rest = rest[i+len(w):]
	}
}

// assertResolves checks that models register and resolve without an error.
func assertResolves(t *testing.T, models ...any) {
	t.Helper()
	if err := resolveError(models...); err != nil {
		t.Fatalf("resolve error = %v, want none", err)
	}
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_isolate_apps_model
func TestForeignKeyToIsolateAppsModel(t *testing.T) {
	type OtherModel struct {
		ID int64
	}
	type Model struct {
		ID         int64
		ForeignKey orm.FK[OtherModel] `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &OtherModel{}, &Model{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_to_missing_model
func TestManyToManyToMissingModel(t *testing.T) {
	type Rel2 struct {
		ID int64
	}
	type Model struct {
		ID  int64
		M2m orm.M2M[Rel2]
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"Field defines a relation with model 'Rel2', which is either not installed, or is abstract.",
		checks.Obj("invalid_models_tests.Model.m2m"),
		checks.ID("fields.E300"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_to_isolate_apps_model
func TestManyToManyToIsolateAppsModel(t *testing.T) {
	type OtherModel struct {
		ID int64
	}
	type Model struct {
		ID  int64
		M2m orm.M2M[OtherModel]
	}
	reg := modelRegistry(t, invalidModelsApp, &OtherModel{}, &Model{})
	assertMessages(t, modelMessages(reg))
}

// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_auto_created_through_model
//
// Go: an auto-created intermediate model is not a registered model, and a
// relation names its target by its Go type.

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_ambiguous_relationship_model_from
//
// Go: Resolve refuses the models; the message has no hint, as Django's hint
// names Python's ManyToManyField("self").
func TestAmbiguousRelationshipModelFrom(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID    int64
		Field orm.M2M[Person] `orm:"through=AmbiguousRelationship"`
	}
	type AmbiguousRelationship struct {
		ID          int64
		Person      orm.FK[Person] `orm:"on_delete=cascade"`
		FirstGroup  orm.FK[Group]  `orm:"on_delete=cascade;related_name=first"`
		SecondGroup orm.FK[Group]  `orm:"on_delete=cascade;related_name=second"`
	}
	assertResolveError(t, []string{
		"The model is used as an intermediate model by 'invalid_models_tests.Group.field', " +
			"but it has more than one foreign key from 'Group', which is ambiguous. You must " +
			"specify which foreign key Django should use via the through_fields keyword argument.",
	}, &Person{}, &Group{}, &AmbiguousRelationship{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_ambiguous_relationship_model_to
func TestAmbiguousRelationshipModelTo(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID    int64
		Field orm.M2M[Person] `orm:"through=AmbiguousRelationship;related_name=tertiary"`
	}
	type AmbiguousRelationship struct {
		ID int64
		// Too many foreign keys to Person.
		FirstPerson  orm.FK[Person] `orm:"on_delete=cascade;related_name=first"`
		SecondPerson orm.FK[Person] `orm:"on_delete=cascade;related_name=second"`
		SecondModel  orm.FK[Group]  `orm:"on_delete=cascade"`
	}
	assertResolveError(t, []string{
		"The model is used as an intermediate model by 'invalid_models_tests.Group.field', " +
			"but it has more than one foreign key to 'Person', which is ambiguous. You must " +
			"specify which foreign key Django should use via the through_fields keyword argument.",
	}, &Person{}, &Group{}, &AmbiguousRelationship{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_relationship_model_with_foreign_key_to_wrong_model
func TestRelationshipModelWithForeignKeyToWrongModel(t *testing.T) {
	type WrongModel struct {
		ID int64
	}
	type Person struct {
		ID int64
	}
	type Group struct {
		ID      int64
		Members orm.M2M[Person] `orm:"through=InvalidRelationship"`
	}
	type InvalidRelationship struct {
		ID              int64
		Person          orm.FK[Person]     `orm:"on_delete=cascade"`
		WrongForeignKey orm.FK[WrongModel] `orm:"on_delete=cascade"`
		// The last foreign key should point to Group model.
	}
	assertResolveError(t, []string{
		"The model is used as an intermediate model by 'invalid_models_tests.Group.members', " +
			"but it does not have a foreign key to 'Group' or 'Person'.",
	}, &WrongModel{}, &Person{}, &Group{}, &InvalidRelationship{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_relationship_model_missing_foreign_key
func TestRelationshipModelMissingForeignKey(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID      int64
		Members orm.M2M[Person] `orm:"through=InvalidRelationship"`
	}
	type InvalidRelationship struct {
		ID    int64
		Group orm.FK[Group] `orm:"on_delete=cascade"`
		// No foreign key to Person
	}
	assertResolveError(t, []string{
		"The model is used as an intermediate model by 'invalid_models_tests.Group.members', " +
			"but it does not have a foreign key to 'Group' or 'Person'.",
	}, &Person{}, &Group{}, &InvalidRelationship{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_missing_relationship_model
// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_missing_relationship_model_on_model_check
func TestMissingRelationshipModel(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID      int64
		Members orm.M2M[Person] `orm:"through=MissingM2MModel"`
	}
	assertResolveError(t, []string{
		"Field specifies a many-to-many relation through model 'MissingM2MModel', which has not been installed.",
	}, &Person{}, &Group{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_through_isolate_apps_model
func TestManyToManyThroughIsolateAppsModel(t *testing.T) {
	type Person struct {
		ID int64
	}
	type Group struct {
		ID      int64
		Members orm.M2M[Person] `orm:"through=GroupMember"`
	}
	type GroupMember struct {
		ID     int64
		Person orm.FK[Person] `orm:"on_delete=cascade"`
		Group  orm.FK[Group]  `orm:"on_delete=cascade"`
	}
	assertResolves(t, &GroupMember{}, &Person{}, &Group{})
	reg := modelRegistry(t, invalidModelsApp, &GroupMember{}, &Person{}, &Group{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_too_many_foreign_keys_in_self_referential_model
func TestTooManyForeignKeysInSelfReferentialModel(t *testing.T) {
	type Person struct {
		ID      int64
		Friends orm.M2M[Person] `orm:"through=InvalidRelationship;symmetrical=false"`
	}
	type InvalidRelationship struct {
		ID     int64
		First  orm.FK[Person] `orm:"on_delete=cascade;related_name=rel_from_set_2"`
		Second orm.FK[Person] `orm:"on_delete=cascade;related_name=rel_to_set_2"`
		Third  orm.FK[Person] `orm:"on_delete=cascade;related_name=too_many_by_far"`
	}
	assertResolveError(t, []string{
		"The model is used as an intermediate model by 'invalid_models_tests.Person.friends', " +
			"but it has more than two foreign keys to 'Person', which is ambiguous. You must " +
			"specify which two foreign keys Django should use via the through_fields keyword argument.",
		"Use through_fields to specify which two foreign keys Django should use.",
	}, &Person{}, &InvalidRelationship{})
}

// AbstractModel is the abstract model of the tests of relations to an
// abstract model.
type AbstractModel struct {
	ID int64
}

// Meta makes the model abstract.
func (AbstractModel) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_key_to_abstract_model
//
// Go: a relation names its target by its Go type, so the two fields of
// Django's test, one by name and one by class, are alike.
func TestForeignKeyToAbstractModel(t *testing.T) {
	type Model struct {
		ID                  int64
		RelStringForeignKey orm.FK[AbstractModel] `orm:"on_delete=cascade"`
		RelClassForeignKey  orm.FK[AbstractModel] `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	want := make([]checks.Message, 0, 2)
	for _, name := range []string{"rel_string_foreign_key", "rel_class_foreign_key"} {
		want = append(want, checks.Error(
			"Field defines a relation with model 'AbstractModel', which is either not installed, or is abstract.",
			checks.Obj("invalid_models_tests.Model."+name),
			checks.ID("fields.E300"),
		))
	}
	assertMessages(t, modelMessages(reg), want...)
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_m2m_to_abstract_model
//
// Go: a relation names its target by its Go type, so the two fields of
// Django's test, one by name and one by class, are alike.
func TestM2MToAbstractModel(t *testing.T) {
	type Model struct {
		ID           int64
		RelStringM2m orm.M2M[AbstractModel]
		RelClassM2m  orm.M2M[AbstractModel]
	}
	reg := modelRegistry(t, invalidModelsApp, &Model{})
	want := make([]checks.Message, 0, 2)
	for _, name := range []string{"rel_string_m2m", "rel_class_m2m"} {
		want = append(want, checks.Error(
			"Field defines a relation with model 'AbstractModel', which is either not installed, or is abstract.",
			checks.Obj("invalid_models_tests.Model."+name),
			checks.ID("fields.E300"),
		))
	}
	assertMessages(t, modelMessages(reg), want...)
}

// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreignkey_to_model_with_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_to_model_with_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_many_to_many_from_model_with_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_to_fields_with_composite_primary_key
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_to_field_to_composite_primery_key
//
// Go: a model has no composite primary key (fields.E347).

// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_object_to_non_unique_fields
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_object_to_partially_unique_field
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_foreign_object_to_unique_field_with_meta_constraint
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::RelativeFieldTests.test_to_fields_not_checked_if_related_model_doesnt_exist
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_superset_foreign_object
// No Go counterpart: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_intersection_foreign_object
//
// Go has no ForeignObject: a relation joins on one column.

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_m2m_field_argument_validation
func TestM2MThroughFieldsArgumentValidation(t *testing.T) {
	type Fan struct {
		ID int64
	}
	type Model struct {
		ID   int64
		Fans orm.M2M[Fan] `orm:"through_fields=f1,f2"`
	}
	assertRegisterError(t, "Cannot specify through_fields without a through model", &Fan{}, &Model{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_invalid_order
func TestM2MThroughFieldsInvalidOrder(t *testing.T) {
	type Fan struct {
		ID int64
	}
	type Event struct {
		ID       int64
		Invitees orm.M2M[Fan] `orm:"through=Invitation;through_fields=invitee,event"`
	}
	type Invitation struct {
		ID      int64
		Event   orm.FK[Event] `orm:"on_delete=cascade"`
		Invitee orm.FK[Fan]   `orm:"on_delete=cascade"`
		Inviter orm.FK[Fan]   `orm:"on_delete=cascade;related_name=+"`
	}
	assertResolveError(t, []string{
		"'Invitation.invitee' is not a foreign key to 'Event'.",
		"Did you mean one of the following foreign keys to 'Event': event?",
		"'Invitation.event' is not a foreign key to 'Fan'.",
		"Did you mean one of the following foreign keys to 'Fan': invitee, inviter?",
	}, &Fan{}, &Event{}, &Invitation{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_invalid_field
func TestM2MThroughFieldsInvalidField(t *testing.T) {
	type Fan struct {
		ID int64
	}
	type Event struct {
		ID       int64
		Invitees orm.M2M[Fan] `orm:"through=Invitation;through_fields=invalid_field_1,invalid_field_2"`
	}
	type Invitation struct {
		ID      int64
		Event   orm.FK[Event] `orm:"on_delete=cascade"`
		Invitee orm.FK[Fan]   `orm:"on_delete=cascade"`
		Inviter orm.FK[Fan]   `orm:"on_delete=cascade;related_name=+"`
	}
	assertResolveError(t, []string{
		"The intermediary model 'invalid_models_tests.Invitation' has no field 'invalid_field_1'.",
		"Did you mean one of the following foreign keys to 'Event': event?",
		"The intermediary model 'invalid_models_tests.Invitation' has no field 'invalid_field_2'.",
		"Did you mean one of the following foreign keys to 'Fan': invitee, inviter?",
	}, &Fan{}, &Event{}, &Invitation{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_explicit_field_names
//
// Go: the tag through_fields=,invitee leaves out the first name, as
// Django's through_fields=(None, "invitee").
func TestM2MThroughFieldsExplicitFieldNames(t *testing.T) {
	type Fan struct {
		ID int64
	}
	type Event struct {
		ID       int64
		Invitees orm.M2M[Fan] `orm:"through=Invitation;through_fields=,invitee"`
	}
	type Invitation struct {
		ID      int64
		Event   orm.FK[Event] `orm:"on_delete=cascade"`
		Invitee orm.FK[Fan]   `orm:"on_delete=cascade"`
		Inviter orm.FK[Fan]   `orm:"on_delete=cascade;related_name=+"`
	}
	assertResolveError(t, []string{
		"Field specifies 'through_fields' but does not provide the names of the two link fields " +
			"that should be used for the relation through model 'invalid_models_tests.Invitation'.",
	}, &Fan{}, &Event{}, &Invitation{})
}

// Ported from Django: tests/invalid_models_tests/test_relative_fields.py::M2mThroughFieldsTests.test_invalid_to_argument_with_through
//
// Go: Resolve stops at the relation to the missing model before it reaches
// the intermediate model, so the check reports fields.E300 only, where
// Django also checks FooBar against the name 'Fo' (fields.E336, fields.E339).
func TestM2MThroughFieldsInvalidToArgumentWithThrough(t *testing.T) {
	type Fo struct {
		ID int64
	}
	type Foo struct {
		ID int64
	}
	type Bar struct {
		ID   int64
		Foos orm.M2M[Fo] `orm:"through=FooBar;through_fields=bar,foo"`
	}
	type FooBar struct {
		ID  int64
		Foo orm.FK[Foo] `orm:"on_delete=cascade"`
		Bar orm.FK[Bar] `orm:"on_delete=cascade"`
	}
	reg := modelRegistry(t, invalidModelsApp, &Foo{}, &Bar{}, &FooBar{})
	assertMessages(t, modelMessages(reg), checks.Error(
		"Field defines a relation with model 'Fo', which is either not installed, or is abstract.",
		checks.Obj("invalid_models_tests.Bar.foos"),
		checks.ID("fields.E300"),
	))
}
