package djangogo

import (
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/views"
)

// auoPage is the model of the ABSOLUTE_URL_OVERRIDES wiring test.
type auoPage struct {
	ID   int64
	Slug string `orm:"max_length=50"`
}

// auoApp declares auoPage.
type auoApp struct{}

// Name returns the app label.
func (auoApp) Name() string { return "pages" }

// Models returns the models of the app.
func (auoApp) Models() []any { return []any{&auoPage{}} }

// No Django test exists: New applies the setting AbsoluteURLOverrides, and a
// redirect to an instance takes the URL of the override.
func TestNewAppliesAbsoluteURLOverrides(t *testing.T) {
	_, err := New(conf.Settings{
		SecretKey: "k",
		AbsoluteURLOverrides: map[string]func(obj any) string{
			"pages.auopage": func(obj any) string { return "/pages/" + obj.(*auoPage).Slug + "/" },
		},
	}, auoApp{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got, ok := orm.AbsoluteURL(auoPage{Slug: "about"}); !ok || got != "/pages/about/" {
		t.Errorf("AbsoluteURL = %q, %v; want /pages/about/", got, ok)
	}
	got, err := views.ResolveURL(&auoPage{Slug: "about"})
	if err != nil || got != "/pages/about/" {
		t.Errorf("ResolveURL = %q, %v; want /pages/about/", got, err)
	}
}
