package admin_test

import (
	"strings"
	"testing"
)

// Ported from Django: tests/admin_inlines/test_templates.py::TestTemplates.test_javascript_escaping
func TestInlineTemplatesJavascriptEscaping(t *testing.T) {
	engine := newDefaultSite(t).Engine()
	context := map[string]any{
		"inline_admin_formset": map[string]any{
			"inline_formset_data": `{"formset": {"prefix": "my-prefix"}, "opts": {"verbose_name": "verbose name\\"}}`,
		},
	}
	for _, name := range []string{"admin/edit_inline/stacked.html", "admin/edit_inline/tabular.html"} {
		output, err := engine.Render(name, context)
		if err != nil {
			t.Fatalf("Render(%s): %v", name, err)
		}
		for _, want := range []string{
			`&quot;prefix&quot;: &quot;my-prefix&quot;`,
			`&quot;verbose_name&quot;: &quot;verbose name\\&quot;`,
		} {
			if !strings.Contains(output, want) {
				t.Errorf("Render(%s) = %s, want it to contain %s", name, output, want)
			}
		}
	}
}
