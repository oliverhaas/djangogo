package admin_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// Ported from Django: tests/admin_views/tests.py::AdminViewBasicTest.test_display_decorator_with_boolean_and_empty_value
//
// Go: Register panics, where Django's @admin.display raises a ValueError
// when the class is defined.
func TestDisplayDecoratorWithBooleanAndEmptyValue(t *testing.T) {
	db := djangotest.NewDB(t, adminViewsModels()...)
	site, err := admin.NewAdminSite(db)
	if err != nil {
		t.Fatal(err)
	}
	want := `admin: Register: the Boolean and EmptyValue of the DisplayColumn "is_published" are mutually exclusive`
	assertPanics(t, want, func() {
		admin.Register[Article](site, admin.ModelAdmin{
			ListDisplay: []string{"is_published"},
			DisplayColumns: map[string]admin.DisplayColumn{
				"is_published": {Boolean: true, EmptyValue: "(Missing)", Value: func(any) any { return true }},
			},
		})
	})
}

// Color2 stands in for tests/admin_views/models.py::Color2, a proxy of
// Color.
type Color2 struct{ Color }

// Meta makes Color2 a proxy.
func (Color2) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/admin_views/tests.py::AdminCustomTemplateTests.test_filter_with_custom_template
//
// Go: the Template of a FieldFilter is the template attribute of Django's
// CustomTemplateBooleanFieldListFilter.
func TestFilterWithCustomTemplate(t *testing.T) {
	models := append(adminViewsModels(), djangotest.App("admin_views", &Color{}, &Color2{}))
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		env := newAdminTestEnv(t, db, func(site *admin.AdminSite) {
			site.SetTemplateSources(
				templates.MapSource("admin_views", adminViewsTemplates),
				templates.FSSource("admin", admin.Templates()),
			)
			admin.Register[Color2](site, admin.ModelAdmin{
				ListFilter: []any{admin.FieldFilter{Field: "warm", Kind: admin.FilterBoolean, Template: "custom_filter_template.html"}},
			})
		})
		env.client.ForceLogin(createTestUser(t, db, "super", "secret", true, true))
		resp := env.client.Get(mustReverse(t, env.router, "admin:admin_views_color2_changelist"))
		djangotest.AssertTemplateUsed(t, resp, "custom_filter_template.html")
	})
}
