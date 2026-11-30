package templates_test

import (
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// customLibrary returns the filters of Django's template_tests.templatetags.custom
// library that the ported tests use.
func customLibrary() *templates.Library {
	lib := templates.NewLibrary()
	lib.Filter("trim", func(value, arg any) (any, error) {
		s, _ := value.(string)
		n, _ := arg.(int)
		return s[:min(n, len(s))], nil
	}, templates.StringFilter())
	lib.Filter("make_data_div", func(value, _ any) (any, error) {
		return templates.MarkSafe(fmt.Sprintf(`<div data-name="%v"></div>`, value)), nil
	})
	return lib
}

// renderCustom renders src with the custom library registered.
func renderCustom(t *testing.T, src string, ctx map[string]any) string {
	t.Helper()
	t.Cleanup(templates.Register(customLibrary()))
	out, err := templates.New().RenderString(src, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Ported from Django: tests/template_tests/test_custom.py::CustomFilterTests.test_filter
func TestCustomFilter(t *testing.T) {
	got := renderCustom(t, "{% load custom %}{{ string|trim:5 }}", map[string]any{"string": "abcdefghijklmnopqrstuvwxyz"})
	if got != "abcde" {
		t.Errorf("got %q, want %q", got, "abcde")
	}
}

// Ported from Django: tests/template_tests/test_custom.py::CustomFilterTests.test_decorated_filter
func TestCustomDecoratedFilter(t *testing.T) {
	got := renderCustom(t, "{% load custom %}{{ name|make_data_div }}", map[string]any{"name": "foo"})
	if want := `<div data-name="foo"></div>`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
