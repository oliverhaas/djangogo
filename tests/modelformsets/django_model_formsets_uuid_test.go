package modelformsets_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks
//
// #24377 - If we're adding a new object, a parent's auto-generated pk
// from the model field default should be ignored as it's regenerated on
// the save request.
//
// Tests the case where both the parent and child have a UUID primary key.
func TestInlineformsetFactoryNullsDefaultPKs(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[UUIDPKParent, UUIDPKChild](db, "")
		assertParentInitialNil(t, formSet.Forms()[0])
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_ignores_default_pks_on_submit
//
// #24377 - Inlines with a model field default should ignore that default
// value to avoid triggering validation on empty forms.
func TestInlineformsetFactoryIgnoresDefaultPKsOnSubmit(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[UUIDPKParent, UUIDPKChild](db, "").Bind(url.Values{
			"uuidpkchild_set-TOTAL_FORMS":   {"3"},
			"uuidpkchild_set-INITIAL_FORMS": {"0"},
			"uuidpkchild_set-MAX_NUM_FORMS": {""},
			"uuidpkchild_set-0-name":        {"Foo"},
			"uuidpkchild_set-1-name":        {""},
			"uuidpkchild_set-2-name":        {""},
		})
		djangotest.AssertEqual(t, formSet.IsValid(), true)
		djangotest.AssertEqual(t, formSet.Instance().UUID.IsZero(), true)
		djangotest.AssertEqual(t, formSet.ModelForms()[0].Instance().Parent.Key(), nil)
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks_uuid_parent_auto_child
//
// #24958 - Variant of test_inlineformset_factory_nulls_default_pks for
// the case of a parent object with a UUID primary key and a child object
// with an AutoField primary key.
func TestInlineformsetFactoryNullsDefaultPKsUUIDParentAutoChild(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[UUIDPKParent, AutoPKChildOfUUIDPKParent](db, "")
		assertParentInitialNil(t, formSet.Forms()[0])
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks_auto_parent_uuid_child
//
// #24958 - Variant of test_inlineformset_factory_nulls_default_pks for
// the case of a parent object with an AutoField primary key and a child
// object with a UUID primary key.
func TestInlineformsetFactoryNullsDefaultPKsAutoParentUUIDChild(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[AutoPKParent, UUIDPKChildOfAutoPKParent](db, "")
		assertParentInitialNil(t, formSet.Forms()[0])
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks_child_editable_pk
//
// #24958 - Variant of test_inlineformset_factory_nulls_default_pks for
// the case of a parent object with a UUID primary key and a child
// object with an editable natural key for a primary key.
func TestInlineformsetFactoryNullsDefaultPKsChildEditablePK(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[UUIDPKParent, ChildWithEditablePK](db, "")
		assertParentInitialNil(t, formSet.Forms()[0])
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks_alternate_key_relation
//
// #24958 - Variant of test_inlineformset_factory_nulls_default_pks for
// the case of a parent object with a UUID alternate key and a child
// object that relates to that alternate key.
func TestInlineformsetFactoryNullsDefaultPKsAlternateKeyRelation(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[ParentWithUUIDAlternateKey, ChildRelatedViaAK](db, "",
			forms.WithFields(forms.AllFields))
		assertParentInitialNil(t, formSet.Forms()[0])
	})
}

// Ported from Django: tests/model_formsets/test_uuid.py::InlineFormsetTests.test_inlineformset_factory_nulls_default_pks_alternate_key_relation_data
//
// If form data is provided, a parent's auto-generated alternate key is
// set.
func TestInlineformsetFactoryNullsDefaultPKsAlternateKeyRelationData(t *testing.T) {
	eachDB(t, func(t *testing.T, db *orm.DB) {
		formSet := forms.NewInlineFormSet[ParentWithUUIDAlternateKey, ChildRelatedViaAK](db, "",
			forms.WithFields(forms.AllFields)).Bind(url.Values{
			"childrelatedviaak_set-TOTAL_FORMS":   {"3"},
			"childrelatedviaak_set-INITIAL_FORMS": {"0"},
			"childrelatedviaak_set-MAX_NUM_FORMS": {""},
			"childrelatedviaak_set-0-name":        {"Test"},
			"childrelatedviaak_set-1-name":        {""},
			"childrelatedviaak_set-2-name":        {""},
		})
		djangotest.AssertEqual(t, formSet.IsValid(), true)
		djangotest.AssertEqual(t, formSet.Instance().UUID.IsZero(), false)
		djangotest.AssertEqual(t, formSet.ModelForms()[0].Instance().Parent.Key(), any(formSet.Instance().UUID))
	})
}

// fieldDefer is a form whose fields can be looked up by name.
type fieldDefer interface {
	FieldDef(name string) (forms.Field, bool)
}

// assertParentInitialNil checks that the parent field of form has no
// initial value.
func assertParentInitialNil(t *testing.T, form fieldDefer) {
	t.Helper()
	parent, ok := form.FieldDef("parent")
	if !ok {
		t.Fatal("the form has no parent field")
	}
	djangotest.AssertEqual(t, parent.Base().Initial, nil)
}
