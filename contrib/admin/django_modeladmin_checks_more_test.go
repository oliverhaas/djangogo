package admin_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests below check the type of an option. A Go ModelAdmin and
// InlineModelAdmin declare each option with a type, so the compiler rejects
// the values that these checks report.
//
// No Go counterpart: tests/modeladmin/test_checks.py::RawIdCheckTests.test_not_iterable: RawIDFields is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::FieldsetsCheckTests.test_not_iterable: Fieldsets is a []admin.Fieldset.
// No Go counterpart: tests/modeladmin/test_checks.py::FieldsetsCheckTests.test_non_iterable_item: Fieldsets is a []admin.Fieldset.
// No Go counterpart: tests/modeladmin/test_checks.py::FieldsetsCheckTests.test_item_not_a_pair: an admin.Fieldset has a Name and Fields.
// No Go counterpart: tests/modeladmin/test_checks.py::FieldsetsCheckTests.test_second_element_of_item_not_a_dict: an admin.Fieldset has a Name and Fields.
// No Go counterpart: tests/modeladmin/test_checks.py::FormCheckTests.test_invalid_type: the form of a ModelAdmin is a model form built from FormOptions, never a class.
// No Go counterpart: tests/modeladmin/test_checks.py::FilterVerticalCheckTests.test_not_iterable: FilterVertical is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::FilterHorizontalCheckTests.test_not_iterable: FilterHorizontal is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::PrepopulatedFieldsCheckTests.test_not_dictionary: PrepopulatedFields is a map[string][]string.
// No Go counterpart: tests/modeladmin/test_checks.py::ListDisplayTests.test_not_iterable: ListDisplay is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::ListDisplayLinksCheckTests.test_not_iterable: ListDisplayLinks is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::ListDisplayLinksCheckTests.test_list_display_link_checked_for_list_tuple_if_get_list_display_overridden: ListDisplayLinks is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::ListFilterTests.test_list_filter_validation: ListFilter is a []any.
// No Go counterpart: tests/modeladmin/test_checks.py::ListFilterTests.test_not_filter_again_again: the filter of a FieldFilter is a FieldFilterKind, which cannot hold a SimpleListFilter.
// No Go counterpart: tests/modeladmin/test_checks.py::ListPerPageCheckTests.test_not_integer: ListPerPage is an int.
// No Go counterpart: tests/modeladmin/test_checks.py::ListMaxShowAllCheckTests.test_not_integer: ListMaxShowAll is an int.
// No Go counterpart: tests/modeladmin/test_checks.py::SearchFieldsCheckTests.test_not_iterable: SearchFields is a []string.
// No Go counterpart: tests/modeladmin/test_checks.py::SaveAsCheckTests.test_not_boolean: SaveAs is a bool.
// No Go counterpart: tests/modeladmin/test_checks.py::SaveOnTopCheckTests.test_not_boolean: SaveOnTop is a bool.
// No Go counterpart: tests/modeladmin/test_checks.py::InlinesCheckTests.test_not_iterable: Inlines is a []admin.Inline.
// No Go counterpart: tests/modeladmin/test_checks.py::InlinesCheckTests.test_not_correct_inline_field: Inlines is a []admin.Inline, so 42 is no entry.
// No Go counterpart: tests/modeladmin/test_checks.py::InlinesCheckTests.test_invalid_callable: Inlines is a []admin.Inline, so a function is no entry.
// No Go counterpart: tests/modeladmin/test_checks.py::InlinesCheckTests.test_missing_model_field: TabularInline and StackedInline take the model as a type parameter.
// No Go counterpart: tests/modeladmin/test_checks.py::InlinesCheckTests.test_invalid_model: the model of an inline is a type parameter, so it is never a string. InlinesCheckTests.test_invalid_model_type covers a type that is not a model.
// No Go counterpart: tests/modeladmin/test_checks.py::ExtraCheckTests.test_not_integer: InlineModelAdmin.Extra is an *int.
// No Go counterpart: tests/modeladmin/test_checks.py::MaxNumCheckTests.test_not_integer: InlineModelAdmin.MaxNum is an *int.
// No Go counterpart: tests/modeladmin/test_checks.py::MinNumCheckTests.test_not_integer: InlineModelAdmin.MinNum is an int.
// No Go counterpart: tests/modeladmin/test_checks.py::FormsetCheckTests.test_invalid_type: InlineModelAdmin.FormSet is a function that configures the formset, never a class.
// No Go counterpart: tests/modeladmin/test_checks.py::FormsetCheckTests.test_inline_without_formset_class: InlineModelAdmin.FormSet is a function that configures the formset, never a string.
// No Go counterpart: tests/modeladmin/test_checks.py::AutocompleteFieldsTests.test_autocomplete_e036: AutocompleteFields is a []string.

// No Go counterpart: tests/modeladmin/test_checks.py::ListDisplayTests.test_valid_field_accessible_via_instance:
// the test declares a model field whose Python descriptor raises
// AttributeError on the class. A Go model field is a struct field and has no
// descriptor.

// No Go counterpart: tests/modeladmin/test_checks.py::ActionsCheckTests.test_custom_permissions_require_matching_has_method:
// admin.E129 reports a custom permission without a has_<name>_permission()
// method. A custom permission of a Go action without an entry in
// ModelAdmin.CustomPermissions checks the model permission of that name, so
// no method is missing.

// Ported from Django: tests/modeladmin/test_checks.py::FormCheckTests.test_fieldsets_with_custom_form_validation
func TestFormCheckFieldsetsWithCustomFormValidation(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		assertIsValid(t, checkSite(t, db, func(site *admin.AdminSite) {
			admin.Register[Band](site, admin.ModelAdmin{Fieldsets: []admin.Fieldset{{Name: "Band", Fields: []any{"name"}}}})
		}))
	})
}

// Ported from Django: tests/modeladmin/test_checks.py::FormCheckTests.test_valid_case
//
// Go: forms.WithFormField declares the delete field of Django's AdminBandForm.
func TestFormCheckValidCase(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		assertIsValid(t, checkSite(t, db, func(site *admin.AdminSite) {
			admin.Register[Band](site, admin.ModelAdmin{
				FormOptions: []forms.ModelFormOption{forms.WithFormField("delete", forms.NewBooleanField())},
				Fieldsets: []admin.Fieldset{
					{Name: "Band", Fields: []any{"name", "bio", "sign_date", "delete"}},
				},
			})
		}))
	})
}

// Ported from Django: tests/modeladmin/test_checks.py::ListFilterTests.test_not_callable
// Ported from Django: tests/modeladmin/test_checks.py::ListFilterTests.test_not_filter_again
// Ported from Django: tests/modeladmin/test_checks.py::ListFilterTests.test_not_associated_with_field_name
//
// Go: a FieldFilter is the (field, FieldListFilter) pair of Django. A kind
// that is none of the FieldFilterKind constants stands in for a second
// element that is no FieldListFilter (admin.E115), and a FieldFilter without
// a field stands in for a FieldListFilter class alone (admin.E114).
func TestListFilterCheckFieldFilter(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		const model = "modeladmin.ValidationTestModel"
		register := func(filters ...any) *admin.AdminSite {
			return checkSite(t, db, func(site *admin.AdminSite) {
				admin.Register[ValidationTestModel](site, admin.ModelAdmin{ListFilter: filters})
			})
		}
		const e115 = "The value of 'list_filter[0][1]' must inherit from 'FieldListFilter'."

		t.Run("test_not_callable", func(t *testing.T) {
			assertIsInvalid(t, register(admin.FieldFilter{Field: "42", Kind: 42}), model, e115, "admin.E115")
		})

		t.Run("test_not_filter_again", func(t *testing.T) {
			assertIsInvalid(t, register(admin.FieldFilter{Field: "is_active", Kind: admin.FilterEmpty + 1}),
				model, e115, "admin.E115")
		})

		t.Run("test_not_associated_with_field_name", func(t *testing.T) {
			assertIsInvalid(t, register(admin.FieldFilter{Kind: admin.FilterBoolean}), model,
				"The value of 'list_filter[0]' must not inherit from 'FieldListFilter'.", "admin.E114")
		})

		// No Django test exists: the check names the index of the entry.
		t.Run("index", func(t *testing.T) {
			assertIsInvalid(t, register("is_active", admin.FieldFilter{Field: "is_active", Kind: 200}), model,
				"The value of 'list_filter[1][1]' must inherit from 'FieldListFilter'.", "admin.E115")
		})
	})
}

// Ported from Django: tests/modeladmin/test_checks.py::ListPerPageCheckTests.test_valid_case
// Ported from Django: tests/modeladmin/test_checks.py::ListMaxShowAllCheckTests.test_valid_case
// Ported from Django: tests/modeladmin/test_checks.py::ListSelectRelatedCheckTests.test_valid_case
// Ported from Django: tests/modeladmin/test_checks.py::SaveAsCheckTests.test_valid_case
// Ported from Django: tests/modeladmin/test_checks.py::SaveOnTopCheckTests.test_valid_case
//
// Go: an empty ListSelectRelated stands in for list_select_related = False.
func TestModelAdminOptionsValidCase(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		for _, tc := range []struct {
			test string
			ma   admin.ModelAdmin
		}{
			{"ListPerPageCheckTests.test_valid_case", admin.ModelAdmin{ListPerPage: 100}},
			{"ListMaxShowAllCheckTests.test_valid_case", admin.ModelAdmin{ListMaxShowAll: 200}},
			{"ListSelectRelatedCheckTests.test_valid_case", admin.ModelAdmin{ListSelectRelated: []string{}}},
			{"SaveAsCheckTests.test_valid_case", admin.ModelAdmin{SaveAs: true}},
			{"SaveOnTopCheckTests.test_valid_case", admin.ModelAdmin{SaveOnTop: true}},
		} {
			t.Run(tc.test, func(t *testing.T) {
				assertIsValid(t, checkSite(t, db, func(site *admin.AdminSite) {
					admin.Register[ValidationTestModel](site, tc.ma)
				}))
			})
		}
	})
}

// Ported from Django: tests/modeladmin/test_checks.py::FormsetCheckTests.test_valid_case
//
// Go: a FormSet hook stands in for the BaseModelFormSet subclass.
func TestFormsetCheckValidCase(t *testing.T) {
	djangotest.EachDB(t, modeladminCheckModels(), func(t *testing.T, db *orm.DB) {
		assertIsValid(t, checkSite(t, db, func(site *admin.AdminSite) {
			admin.Register[ValidationTestModel](site, admin.ModelAdmin{Inlines: []admin.Inline{
				admin.TabularInline[ValidationTestModel, ValidationTestInlineModel](admin.InlineModelAdmin{
					FormSet: func(*http.Request, any, *forms.FormSet) {},
				}),
			}})
		}))
	})
}
