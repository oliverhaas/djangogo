package contenttypes_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's
// tests/contenttypes_tests/test_checks.py. Where Django's check reports a
// generic foreign key or a generic relation that cannot work (a missing or
// wrong field, a missing or swapped model), Registry.Resolve refuses the
// registry with Django's message, so a port registers the models, resolves
// them and checks the error. A generic relation to a model without a generic
// foreign key works, so contenttypes.E004 and the checks of the names run
// with the system checks of the contenttypes app. Every port registers its models in a
// registry of its own, as Django's isolate_apps.

// checksApp is the app label of the models of the tests.
const checksApp = "contenttypes_tests"

// checksRegistry registers ContentType and models, in order, in a registry
// of their own and resolves it. swap, when not empty, is a setting and the
// label that Registry.Swap gives it.
func checksRegistry(t *testing.T, swap []string, models ...any) (*orm.Registry, error) {
	t.Helper()
	reg := orm.NewRegistry()
	if len(swap) == 2 {
		if err := reg.Swap(swap[0], swap[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := reg.RegisterApp("contenttypes", &contenttypes.ContentType{}); err != nil {
		t.Fatal(err)
	}
	for _, m := range models {
		if _, err := reg.RegisterApp(checksApp, m); err != nil {
			t.Fatalf("RegisterApp(%T): %v", m, err)
		}
	}
	return reg, reg.Resolve()
}

// assertResolveError checks that resolving models fails with an error that
// contains want.
func assertResolveError(t *testing.T, want string, models ...any) {
	t.Helper()
	_, err := checksRegistry(t, nil, models...)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Resolve error = %v, want it to contain %q", err, want)
	}
}

// assertResolves checks that models register and resolve without an error.
func assertResolves(t *testing.T, models ...any) {
	t.Helper()
	if _, err := checksRegistry(t, nil, models...); err != nil {
		t.Fatalf("Resolve error = %v, want none", err)
	}
}

// contenttypesMessages runs the checks of the contenttypes app on reg.
func contenttypesMessages(reg *orm.Registry) []checks.Message {
	ctx := &checks.Context{Models: reg}
	cs := (contenttypes.App{}).Checks()
	out := make([]checks.Message, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Run(ctx)...)
	}
	return out
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_missing_content_type_field
func TestGFKMissingContentTypeField(t *testing.T) {
	type TaggedItem struct {
		ID            int64
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey
	}
	assertResolveError(t, "The GenericForeignKey content type references the nonexistent field 'TaggedItem.content_type'.",
		&TaggedItem{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_invalid_content_type_field
func TestGFKInvalidContentTypeField(t *testing.T) {
	type Model struct {
		ID            int64
		ContentType   int64
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey `orm:"ct_field=content_type;fk_field=object_id"`
	}
	assertResolveError(t, "'Model.content_type' is not a ForeignKey. "+
		"GenericForeignKeys must use a ForeignKey to 'contenttypes.ContentType' as the 'content_type' field.",
		&Model{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_content_type_field_pointing_to_wrong_model
func TestGFKContentTypeFieldPointingToWrongModel(t *testing.T) {
	type Model struct {
		ID            int64
		ContentType   orm.FK[Model] `orm:"on_delete=cascade"`
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey `orm:"ct_field=content_type;fk_field=object_id"`
	}
	assertResolveError(t, "'Model.content_type' is not a ForeignKey to 'contenttypes.ContentType'. "+
		"GenericForeignKeys must use a ForeignKey to 'contenttypes.ContentType' as the 'content_type' field.",
		&Model{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_missing_object_id_field
func TestGFKMissingObjectIDField(t *testing.T) {
	type TaggedItem struct {
		ID            int64
		ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ContentObject contenttypes.GenericForeignKey
	}
	assertResolveError(t, "The GenericForeignKey object ID references the nonexistent field 'object_id'.",
		&TaggedItem{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_field_name_ending_with_underscore
func TestGFKFieldNameEndingWithUnderscore(t *testing.T) {
	type Model struct {
		ID             int64
		ContentType    orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ObjectID       int64
		ContentObject_ contenttypes.GenericForeignKey `orm:"ct_field=content_type;fk_field=object_id"` //nolint:revive // the name is the case under test
	}
	reg, err := checksRegistry(t, nil, &Model{})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, contenttypesMessages(reg), []checks.Message{checks.Error(
		"Field names must not end with an underscore.",
		checks.Obj("contenttypes_tests.Model.content_object_"),
		checks.ID("fields.E001"),
	)})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericForeignKeyTests.test_generic_foreign_key_checks_are_performed
// Go: Django mocks GenericForeignKey.check to see that run_checks calls it.
// Here Resolve checks every generic foreign key, so a model whose generic
// foreign key has neither of its fields is refused.
func TestGFKChecksArePerformed(t *testing.T) {
	type Model struct {
		ID            int64
		ContentObject contenttypes.GenericForeignKey
	}
	_, err := checksRegistry(t, nil, &Model{})
	for _, want := range []string{
		"The GenericForeignKey object ID references the nonexistent field 'object_id'.",
		"The GenericForeignKey content type references the nonexistent field 'Model.content_type'.",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Resolve error = %v, want it to contain %q", err, want)
		}
	}
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_valid_generic_relationship
func TestGenericRelationValid(t *testing.T) {
	type TaggedItem struct {
		ID            int64
		ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey
	}
	type Bookmark struct {
		ID   int64
		Tags contenttypes.GenericRelation[TaggedItem]
	}
	assertResolves(t, &TaggedItem{}, &Bookmark{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_valid_generic_relationship_with_explicit_fields
func TestGenericRelationValidWithExplicitFields(t *testing.T) {
	type TaggedItem struct {
		ID                int64
		CustomContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		CustomObjectID    int64
		ContentObject     contenttypes.GenericForeignKey `orm:"ct_field=custom_content_type;fk_field=custom_object_id"`
	}
	type Bookmark struct {
		ID   int64
		Tags contenttypes.GenericRelation[TaggedItem] `orm:"content_type_field=custom_content_type;object_id_field=custom_object_id"`
	}
	assertResolves(t, &TaggedItem{}, &Bookmark{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_pointing_to_missing_model
// Go: the related model is a Go type that is not registered.
func TestGenericRelationPointingToMissingModel(t *testing.T) {
	type MissingModel struct {
		ID int64
	}
	type Model struct {
		ID  int64
		Rel contenttypes.GenericRelation[MissingModel]
	}
	assertResolveError(t, "Field defines a relation with model 'MissingModel', which is either not installed, or is abstract.",
		&Model{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_valid_self_referential_generic_relationship
func TestGenericRelationValidSelfReferential(t *testing.T) {
	type Model struct {
		ID            int64
		Rel           contenttypes.GenericRelation[Model]
		ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey `orm:"ct_field=content_type;fk_field=object_id"`
	}
	assertResolves(t, &Model{})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_missing_generic_foreign_key
func TestGenericRelationMissingGenericForeignKey(t *testing.T) {
	type TaggedItem struct {
		ID          int64
		ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ObjectID    int64
	}
	type Bookmark struct {
		ID   int64
		Tags contenttypes.GenericRelation[TaggedItem]
	}
	reg, err := checksRegistry(t, nil, &TaggedItem{}, &Bookmark{})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, contenttypesMessages(reg), []checks.Message{checks.Error(
		"The GenericRelation defines a relation with the model 'contenttypes_tests.TaggedItem', "+
			"but that model does not have a GenericForeignKey.",
		checks.Obj("contenttypes_tests.Bookmark.tags"),
		checks.ID("contenttypes.E004"),
	)})
}

// ctReplacement is the Replacement model of test_pointing_to_swapped_model.
type ctReplacement struct {
	ID int64
}

// ctSwappedModel is the SwappedModel of test_pointing_to_swapped_model.
type ctSwappedModel struct {
	ID            int64
	ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ObjectID      int64
	ContentObject contenttypes.GenericForeignKey
}

func (ctSwappedModel) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_SWAPPED_MODEL"} }

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_pointing_to_swapped_model
func TestGenericRelationPointingToSwappedModel(t *testing.T) {
	type Model struct {
		ID  int64
		Rel contenttypes.GenericRelation[ctSwappedModel]
	}
	_, err := checksRegistry(t, []string{"TEST_SWAPPED_MODEL", "contenttypes_tests.ctReplacement"},
		&ctReplacement{}, &ctSwappedModel{}, &Model{})
	want := "Field defines a relation with the model 'contenttypes_tests.ctSwappedModel', which has been swapped out. " +
		"Update the relation to point at 'settings.TEST_SWAPPED_MODEL'."
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Resolve error = %v, want it to contain %q", err, want)
	}
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::GenericRelationTests.test_field_name_ending_with_underscore
// Go: Django runs the checks of a generic relation only when a test calls
// them; here the checks of the contenttypes app report the name.
func TestGenericRelationFieldNameEndingWithUnderscore(t *testing.T) {
	type TaggedItem struct {
		ID            int64
		ContentType   orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
		ObjectID      int64
		ContentObject contenttypes.GenericForeignKey
	}
	type InvalidBookmark struct {
		ID    int64
		Tags_ contenttypes.GenericRelation[TaggedItem] //nolint:revive // the name is the case under test
	}
	reg, err := checksRegistry(t, nil, &TaggedItem{}, &InvalidBookmark{})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, contenttypesMessages(reg), []checks.Message{checks.Error(
		"Field names must not end with an underscore.",
		checks.Obj("contenttypes_tests.InvalidBookmark.tags_"),
		checks.ID("fields.E001"),
	)})
}

// AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
// is the model of test_model_name_too_long, with a name of 101 characters.
type AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA struct {
	ID int64
}

// AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA is
// the model of test_model_name_max_length, with a name of 100 characters.
type AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA struct {
	ID int64
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::ModelCheckTests.test_model_name_too_long
func TestModelNameTooLong(t *testing.T) {
	model := &AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA{}
	reg, err := checksRegistry(t, nil, model)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := reg.ModelOf(model)
	djangotest.AssertEqual(t, contenttypes.CheckModelNameLengths(&checks.Context{Models: reg}), []checks.Message{checks.Error(
		"Model names must be at most 100 characters (got 101).",
		checks.Obj(m),
		checks.ID("contenttypes.E005"),
	)})
}

// Ported from Django: tests/contenttypes_tests/test_checks.py::ModelCheckTests.test_model_name_max_length
func TestModelNameMaxLength(t *testing.T) {
	reg, err := checksRegistry(t, nil, &AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA{})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, len(contenttypes.CheckModelNameLengths(&checks.Context{Models: reg})), 0)
}
