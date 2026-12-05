package templates_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/templates"
)

// templateBackendsDir writes the templates of Django's template_backends
// tests and returns their root: the templates directory that an engine
// searches, and the forbidden directory next to it. The space after
// test_form in django_escaping.html is a no-break space, as in Django.
func templateBackendsDir(t *testing.T) string {
	t.Helper()
	return writeTemplates(t, map[string]string{
		"templates/template_backends/hello.html":           "Hello {{ name }}!\n",
		"templates/template_backends/csrf.html":            "{% csrf_token %}\n",
		"templates/template_backends/syntax_error.html":    "{% block %}\n",
		"templates/template_backends/django_escaping.html": "{{ media }}\n\n{{ test_form }}\n\n{{ test_form.test_field }}\n",
		"forbidden/template_backends/hello.html":           "Hu ho.\n",
	})
}

// templateBackendEngine is the engine of Django's DjangoTemplatesTests: it
// searches the templates directory of templateBackendsDir.
func templateBackendEngine(t *testing.T) *templates.Engine {
	t.Helper()
	engine, err := templates.NewEngine(filepath.Join(templateBackendsDir(t), "templates"))
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_from_string
func TestTemplateBackendFromString(t *testing.T) {
	content, err := templateBackendEngine(t).RenderString("Hello!\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, content, "Hello!\n")
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_get_template
func TestTemplateBackendGetTemplate(t *testing.T) {
	content := mustRender(t, templateBackendEngine(t), "template_backends/hello.html", map[string]any{"name": "world"})
	djangotest.AssertEqual(t, content, "Hello world!\n")
}

// Go: the error names the template and the paths tried, not the engine,
// which the caller holds.
//
// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_get_template_nonexistent
func TestTemplateBackendGetTemplateNonexistent(t *testing.T) {
	_, err := templateBackendEngine(t).Render("template_backends/nonexistent.html", nil)
	miss := wantMissing(t, err)
	djangotest.AssertEqual(t, miss.Name, "template_backends/nonexistent.html")
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_get_template_syntax_error
func TestTemplateBackendGetTemplateSyntaxError(t *testing.T) {
	_, err := templateBackendEngine(t).Render("template_backends/syntax_error.html", nil)
	if err == nil {
		t.Fatal("rendering a template with a syntax error succeeded")
	}
	if errors.Is(err, templates.ErrTemplateDoesNotExist) {
		t.Errorf("error = %v, want a syntax error", err)
	}
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_html_escaping
func TestTemplateBackendHTMLEscaping(t *testing.T) {
	content := mustRender(t, templateBackendEngine(t), "template_backends/hello.html",
		map[string]any{"name": `<script>alert("XSS!");</script>`})
	if !strings.Contains(content, "&lt;script&gt;") || strings.Contains(content, "<script>") {
		t.Errorf("content = %q, want the script tag escaped", content)
	}
}

// Go: a template sees a form through Form.TemplateValue.
//
// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_django_html_escaping
func TestTemplateBackendDjangoHTMLEscaping(t *testing.T) {
	media := forms.NewMedia(nil, []string{"my-script.js"})
	form := forms.New(forms.F("test_field", forms.NewCharField()))
	content := mustRender(t, templateBackendEngine(t), "template_backends/django_escaping.html",
		map[string]any{"media": media, "test_form": form.TemplateValue()})
	expected := media.String() + "\n\n" + form.String() + "\n\n" + form.Field("test_field").String()
	djangotest.AssertHTMLEqual(t, content, expected)
}

// Go: csrf.ContextProcessor is a context processor of the Application's
// engine, as Django's backend always runs its csrf processor. The unmasking
// of a token is internal to the csrf package, so the check that both tokens
// carry the same secret is that the middleware accepts the rendered one.
//
// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_csrf_token
func TestTemplateBackendCSRFToken(t *testing.T) {
	engine := templateBackendEngine(t)
	engine.AddContextProcessor(csrf.ContextProcessor)
	var content string
	handler := csrf.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			return
		}
		out, err := engine.RenderRequest(r, "template_backends/csrf.html", nil)
		if err != nil {
			t.Error(err)
		}
		content = out
	}))
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/", nil))

	expected := regexp.MustCompile(`^<input type="hidden" name="csrfmiddlewaretoken" value="([^"]+)">`)
	match := expected.FindStringSubmatch(content)
	if match == nil {
		t.Fatalf("hidden csrftoken field not found in output: %q", content)
	}
	djangotest.AssertEqual(t, len(match[1]), 64)

	body := url.Values{"csrfmiddlewaretoken": {match[1]}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range get.Result().Cookies() {
		req.AddCookie(cookie)
	}
	post := httptest.NewRecorder()
	handler.ServeHTTP(post, req)
	djangotest.AssertEqual(t, post.Code, http.StatusOK)
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_no_directory_traversal
func TestTemplateBackendNoDirectoryTraversal(t *testing.T) {
	_, err := templateBackendEngine(t).Render("../forbidden/template_backends/hello.html", nil)
	wantMissing(t, err)
}

// Ported from Django: tests/template_backends/test_dummy.py::TemplateStringsTests.test_non_ascii_characters
func TestTemplateBackendNonASCIICharacters(t *testing.T) {
	content := mustRender(t, templateBackendEngine(t), "template_backends/hello.html", map[string]any{"name": "Jérôme"})
	djangotest.AssertEqual(t, content, "Hello Jérôme!\n")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_context_has_priority_over_template_context_processors
func TestContextHasPriorityOverTemplateContextProcessors(t *testing.T) {
	engine := templates.New(templates.MapSource("django", map[string]string{"processors.html": "{{ processors }}"}))
	engine.AddContextProcessor(func(*http.Request) map[string]any {
		return map[string]any{"processors": "yes"}
	})
	request := httptest.NewRequest(http.MethodGet, "/", nil)

	// Context processors run.
	content, err := engine.RenderRequest(request, "processors.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, content, "yes")

	// Context overrides context processors.
	content, err = engine.RenderRequest(request, "processors.html", map[string]any{"processors": "no"})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, content, "no")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_render_requires_dict
func TestTemplateBackendRenderRequiresDict(t *testing.T) {
	t.Skip("the context is a map[string]any; the compiler rejects anything else")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_templatetag_discovery
func TestTemplatetagDiscovery(t *testing.T) {
	t.Skip("Go has no templatetags modules to discover; templates.Register adds a Library")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_templatetag_discovery_import_error
func TestTemplatetagDiscoveryImportError(t *testing.T) {
	t.Skip("Go has no templatetags modules to import")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_builtins_discovery
func TestBuiltinsDiscovery(t *testing.T) {
	t.Skip("every Library passed to templates.Register is a builtin, without {% load %}")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_autoescape_off
func TestTemplateBackendAutoescapeOff(t *testing.T) {
	t.Skip("pongo2 keeps autoescaping process-global; wrap the template in {% autoescape off %}")
}

// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_autoescape_default
func TestTemplateBackendAutoescapeDefault(t *testing.T) {
	content, err := templates.New().RenderString("Hello, {{ name }}", map[string]any{"name": "Bob & Jim"})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, content, "Hello, Bob &amp; Jim")
}

// Go: the engine caches compiled templates unless SetDebug(true), which
// reads them again on every render. Django keeps the cached loader under
// DEBUG and lets runserver's autoreloader clear it; djangogo has no
// autoreloader, so the debug half differs.
//
// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_default_template_loaders
func TestDefaultTemplateLoaders(t *testing.T) {
	counting := &countingFS{FS: fstest.MapFS{"index.html": {Data: []byte("index\n")}}}
	engine := templates.New(templates.FSSource("app", counting))
	mustRender(t, engine, "index.html", nil)
	mustRender(t, engine, "index.html", nil)
	djangotest.AssertEqual(t, counting.opens.Load(), int64(1))
}

// Go: the directories are strings; there is no pathlib.
//
// Ported from Django: tests/template_backends/test_django.py::DjangoTemplatesTests.test_dirs_pathlib
func TestTemplateBackendDirsPathlib(t *testing.T) {
	engine, err := templates.NewEngine(filepath.Join(templateBackendsDir(t), "templates", "template_backends"))
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, mustRender(t, engine, "hello.html", map[string]any{"name": "Joe"}), "Hello Joe!\n")
}

// No Go counterpart: tests/template_backends/test_utils.py::TemplateUtilsTests.test_backend_import_error: every engine runs the Django template language, so the settings name no BACKEND to import.
// No Go counterpart: tests/template_backends/test_utils.py::TemplateUtilsTests.test_backend_improperly_configured: an engine has no loaders option to clash with APP_DIRS; its sources are the directories and the app trees.

// Go: an empty name is "django", Django's NAME of the DjangoTemplates
// backend.
//
// Ported from Django: tests/template_backends/test_utils.py::TemplateUtilsTests.test_backend_names_must_be_unique
func TestTemplateBackendNamesMustBeUnique(t *testing.T) {
	es := templates.NewEngines()
	if err := es.Add("", templates.New()); err != nil {
		t.Fatal(err)
	}
	err := es.Add("", templates.New())
	if err == nil || !strings.Contains(err.Error(), "Template engine aliases aren't unique, duplicates: django. Set "+
		"a unique Name for each engine") {
		t.Errorf("Add = %v, want the duplicate alias error", err)
	}
}

// Go: Django reads the file_charset option of the engine; here the engine
// itself is compared.
//
// Ported from Django: tests/template_tests/test_engine.py::GetDefaultTests.test_no_engines_configured
// Ported from Django: tests/template_tests/test_engine.py::GetDefaultTests.test_single_engine_configured
// Ported from Django: tests/template_tests/test_engine.py::GetDefaultTests.test_multiple_engines_configured
func TestEnginesDefault(t *testing.T) {
	es := templates.NewEngines()
	if _, err := es.Default(); err == nil || err.Error() != "No DjangoTemplates backend is configured." {
		t.Errorf("Default of no engines = %v", err)
	}
	first, other := templates.New(), templates.New()
	if err := es.Add("default", first); err != nil {
		t.Fatal(err)
	}
	if e, err := es.Default(); err != nil || e != first {
		t.Errorf("Default of one engine = %p, %v, want %p", e, err, first)
	}
	if err := es.Add("other", other); err != nil {
		t.Fatal(err)
	}
	if e, err := es.Default(); err != nil || e != first {
		t.Errorf("Default of two engines = %p, %v, want %p", e, err, first)
	}
	djangotest.AssertEqual(t, es.Names(), []string{"default", "other"})
}
