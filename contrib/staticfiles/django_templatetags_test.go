package staticfiles_test

import (
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/templates"
)

// renderTemplate is StaticFilesTestCase.render_template with the URL
// function of the staticfiles storage set to fn; nil is the default
// StaticFilesStorage.
func renderTemplate(t *testing.T, fn templates.StaticURLFunc, src string) string {
	t.Helper()
	templates.SetStaticURLFunc(fn)
	t.Cleanup(func() { templates.SetStaticURLFunc(nil) })
	engine, err := templates.NewEngine()
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	out, err := engine.RenderString(src, map[string]any{})
	if err != nil {
		t.Fatalf("render %s: %v", src, err)
	}
	return out
}

// staticSnippet is StaticFilesTestCase.static_template_snippet.
func staticSnippet(path string) string {
	return `{% load static from static %}{% static "` + path + `" %}`
}

// Ported from Django: tests/staticfiles_tests/test_templatetags.py::TestTemplateTag.test_template_tag
func TestTemplateTagTemplateTag(t *testing.T) {
	djangotest.AssertEqual(t, renderTemplate(t, nil, staticSnippet("does/not/exist.png")), "/static/does/not/exist.png")
	djangotest.AssertEqual(t, renderTemplate(t, nil, staticSnippet("testfile.txt")), "/static/testfile.txt")
	djangotest.AssertEqual(t, renderTemplate(t, nil, staticSnippet("special?chars&quoted.html")),
		"/static/special%3Fchars%26quoted.html")
}

// Ported from Django: tests/staticfiles_tests/test_templatetags.py::TestTemplateTag.test_template_tag_escapes
// Go: {% autoescape off %} stands for Context(autoescape=False).
func TestTemplateTagTemplateTagEscapes(t *testing.T) {
	// QueryStringStorage.url
	queryString := func(path string) (string, error) { return path + "?a=b&c=d", nil }
	djangotest.AssertEqual(t, renderTemplate(t, queryString, staticSnippet("a.html")), "a.html?a=b&amp;c=d")
	djangotest.AssertEqual(t,
		renderTemplate(t, queryString, "{% autoescape off %}"+staticSnippet("a.html")+"{% endautoescape %}"),
		"a.html?a=b&c=d")
}

// Ported from Django: tests/staticfiles_tests/test_forms.py::StaticFilesFormsMediaTestCase.test_absolute_url
func TestStaticFilesFormsMediaAbsoluteURL(t *testing.T) {
	// StaticTestStorage.url
	base, err := url.Parse("https://example.com/assets/")
	if err != nil {
		t.Fatal(err)
	}
	templates.SetStaticURLFunc(func(name string) (string, error) {
		ref, err := url.Parse(name)
		if err != nil {
			return "", err
		}
		return base.ResolveReference(ref).String(), nil
	})
	t.Cleanup(func() { templates.SetStaticURLFunc(nil) })
	m := forms.NewMedia(
		map[string][]string{"all": {"path/to/css1", "/path/to/css2"}},
		[]string{
			"/path/to/js1",
			"http://media.other.com/path/to/js2",
			"https://secure.other.com/path/to/js3",
			templates.Static("relative/path/to/js4"),
		},
	)
	djangotest.AssertEqual(t, m.String(),
		`<link href="https://example.com/assets/path/to/css1" media="all" rel="stylesheet">`+"\n"+
			`<link href="/path/to/css2" media="all" rel="stylesheet">`+"\n"+
			`<script src="/path/to/js1"></script>`+"\n"+
			`<script src="http://media.other.com/path/to/js2"></script>`+"\n"+
			`<script src="https://secure.other.com/path/to/js3"></script>`+"\n"+
			`<script src="https://example.com/assets/relative/path/to/js4"></script>`)
}
