package admin_test

import (
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerSeleniumTests.test_show_hide_date_time_picker_widgets: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerSeleniumTests.test_calendar_nonday_class: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerSeleniumTests.test_calendar_selected_class: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerSeleniumTests.test_calendar_no_selected_class: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerSeleniumTests.test_calendar_show_date_from_input: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::DateTimePickerShortcutsSeleniumTests.test_date_time_picker_shortcuts: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::HorizontalVerticalFilterSeleniumTests.test_basic: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::HorizontalVerticalFilterSeleniumTests.test_filter: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::HorizontalVerticalFilterSeleniumTests.test_back_button_bug: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::HorizontalVerticalFilterSeleniumTests.test_refresh_page: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::HorizontalVerticalFilterSeleniumTests.test_form_submission_via_enter_key_with_filter_horizontal: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::AdminRawIdWidgetSeleniumTests.test_ForeignKey: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::AdminRawIdWidgetSeleniumTests.test_many_to_many: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::RelatedFieldWidgetSeleniumTests.test_ForeignKey_using_to_field: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::ImageFieldWidgetsSeleniumTests.test_clearablefileinput_widget: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::ImageFieldWidgetsSeleniumTests.test_clearablefileinput_widget_invalid_file: Selenium browser test of the admin JavaScript.
// No Go counterpart: tests/admin_widgets/tests.py::ImageFieldWidgetsSeleniumTests.test_clearablefileinput_widget_preserve_clear_checkbox: Selenium browser test of the admin JavaScript.

// No Go counterpart: tests/admin_widgets/tests.py::AdminFormfieldForDBFieldTests.test_formfield_overrides_for_custom_field:
// the test keys formfield_overrides by MyFileField, a subclass of FileField.
// A Go model field has no class of its own, so WidgetAlbum.BacksideArt is a
// FileField, and FormfieldOverrides keyed by admin.FileField is
// test_formfield_overrides.

// No Go counterpart: tests/admin_widgets/tests.py::AdminForeignKeyRawIdWidget.test_url_params_from_lookup_dict_callable:
// the test passes a function as a lookup value. A Cond value cannot be a
// function; a function that returns the whole condition is
// LimitChoicesToFunc, which TestLimitChoicesToAsCallableInAdmin covers.

// Ported from Django: tests/admin_widgets/tests.py::ForeignKeyRawIdWidgetTest.test_render_fk_as_pk_model
func TestForeignKeyRawIDWidgetFKAsPKModel(t *testing.T) {
	djangotest.EachDB(t, widgetRelatedModels(), func(t *testing.T, db *orm.DB) {
		env := widgetEnv(t, db, admin.ModelAdmin{})
		_, f := modelField(t, db, "admin_widgets.WidgetVideoStream", "ReleaseEvent")
		w := admin.NewForeignKeyRawIDWidget(t.Context(), env.site, f)
		djangotest.AssertHTMLEqual(t, w.Render("test", nil, forms.Attrs{}),
			`<div><input type="text" name="test" class="vForeignKeyRawIdAdminField">`+
				`<a href="`+mustReverse(t, env.router, "admin:admin_widgets_widgetreleaseevent_changelist")+
				`?_to_field=album" class="related-lookup" id="lookup_id_test" title="Lookup"></a></div>`)
	})
}

// Ported from Django: tests/admin_widgets/test_autocomplete_widget.py::AutocompleteMixinTests.test_render_options_fk_as_pk
//
// Go: Django renders a VideoStreamForm with the release event as the initial
// value. The Go test reads the option off the change page of a video stream
// of that release event, as TestAutocompleteAdminForm does for
// test_render_options.
func TestAutocompleteRenderOptionsFKAsPK(t *testing.T) {
	djangotest.EachDB(t, widgetRelatedModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[WidgetReleaseEvent](site, admin.ModelAdmin{SearchFields: []string{"name"}})
			admin.Register[WidgetVideoStream](site, admin.ModelAdmin{AutocompleteFields: []string{"release_event"}})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		beatles := create(t, db, &WidgetBand{Name: "The Beatles", Style: "rock"})
		rubberSoul := &WidgetAlbum{Name: "Rubber Soul"}
		rubberSoul.Band.SetKey(beatles.UUID)
		create(t, db, rubberSoul)
		releaseEvent := &WidgetReleaseEvent{Name: "Test Target"}
		releaseEvent.Album.SetKey(rubberSoul.ID)
		create(t, db, releaseEvent)
		stream := &WidgetVideoStream{}
		stream.ReleaseEvent.SetKey(rubberSoul.ID)
		create(t, db, stream)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_widgets_widgetvideostream_change", stream.ID))
		djangotest.AssertContains(t, resp,
			fmt.Sprintf(`<option value="%d" selected>Test Target</option>`, rubberSoul.ID), djangotest.HTML())
	})
}

// Ported from Django: tests/admin_widgets/tests.py::AdminForeignKeyWidgetChangeList.test_changelist_ForeignKey
func TestAdminForeignKeyWidgetChangeList(t *testing.T) {
	djangotest.EachDB(t, carTireModels(), func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			admin.Register[auth.User](site, admin.ModelAdmin{})
			admin.Register[WidgetCar](site, admin.ModelAdmin{
				ListDisplay:  []string{"make", "model", "owner"},
				ListEditable: []string{"owner"},
			})
		})
		// The cars of Django's TestDataMixin.
		superuser := createTestUser(t, db, "super", "secret", true, true)
		u2 := createTestUser(t, db, "testser", "secret", false, false)
		passat := &WidgetCar{Make: "Volkswagen", Model: "Passat"}
		passat.Owner.SetPK(superuser.ID)
		create(t, db, passat)
		m3 := &WidgetCar{Make: "BMW", Model: "M3"}
		m3.Owner.SetPK(u2.ID)
		create(t, db, m3)
		env.client.ForceLogin(superuser)

		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_widgets_widgetcar_changelist"))
		djangotest.AssertContains(t, resp, "/auth/user/add/")
	})
}

// noAllowMultipleSelectedWidget stands in for the
// NoAllowMultipleSelectedWidget of test_m2m_widgets_no_allow_multiple_selected,
// a SelectMultiple with allow_multiple_selected = False. Go widgets have no
// such flag; a type of its own is a widget that the admin does not take for a
// list that selects several rows.
type noAllowMultipleSelectedWidget struct{ forms.SelectMultiple }

// Ported from Django: tests/admin_widgets/tests.py::AdminFormfieldForDBFieldTests.test_m2m_widgets_no_allow_multiple_selected
//
// Go: the test reads the widget and the help text off the add page, as
// TestAdminFormfieldForDBFieldManyToMany does.
func TestAdminFormfieldForDBFieldM2MWidgetsNoAllowMultipleSelected(t *testing.T) {
	djangotest.EachDB(t, adminWidgetsModels(), func(t *testing.T, db *orm.DB) {
		superuser := createTestUser(t, db, "super", "secret", true, true)
		const hint = "Hold down “Control”, or “Command” on a Mac, to select more than one."

		resp := advisorAddPage(t, db, superuser, admin.ModelAdmin{FilterVertical: []string{"companies"}})
		djangotest.AssertContains(t, resp, `class="selectfilterstacked"`)

		resp = advisorAddPage(t, db, superuser, admin.ModelAdmin{
			FilterVertical: []string{"companies"},
			FormfieldOverrides: map[admin.FieldClass]admin.FormfieldOverride{
				admin.ManyToManyField: {Widget: noAllowMultipleSelectedWidget{}},
			},
		})
		djangotest.AssertNotContains(t, resp, hint)
	})
}
