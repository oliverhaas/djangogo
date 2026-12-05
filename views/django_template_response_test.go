package views_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/views"
)

// The tests in this file are ports of Django's
// tests/template_tests/test_response.py. Django builds most of its responses
// from a template string; here the engine holds them by name.

// trEngine is the engine of the template response tests.
func trEngine() *templates.Engine {
	return templates.New(templates.MapSource("locmem", map[string]string{
		"first/test.html":  "First template\n",
		"second/test.html": "Second template\n",
		"foo":              "foo",
		"bar":              "bar{{ baz }}",
		"dict":             "{{ foo }}{{ processors }}",
	}))
}

// trRender renders resp and fails the test on an error.
func trRender(t *testing.T, resp *views.TemplateResponse) *views.TemplateResponse {
	t.Helper()
	got, err := resp.Render()
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return got
}

// trContent returns the content of resp and fails the test on an error.
func trContent(t *testing.T, resp *views.TemplateResponse) string {
	t.Helper()
	content, err := resp.Content()
	if err != nil {
		t.Fatalf("Content: %v", err)
	}
	return string(content)
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_explicit_baking
func TestSimpleTemplateResponseExplicitBaking(t *testing.T) {
	response := views.NewSimpleTemplateResponse(trEngine(), "foo", nil)
	djangotest.AssertEqual(t, response.IsRendered(), false)
	trRender(t, response)
	djangotest.AssertEqual(t, response.IsRendered(), true)
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_render
func TestSimpleTemplateResponseRender(t *testing.T) {
	// The response is not re-rendered without the render call.
	response := trRender(t, views.NewSimpleTemplateResponse(trEngine(), "foo", nil))
	djangotest.AssertEqual(t, trContent(t, response), "foo")

	// Rebaking doesn't change the rendered content.
	response.Templates = []string{"bar"}
	trRender(t, response)
	djangotest.AssertEqual(t, trContent(t, response), "foo")

	// But rendered content can be overridden by manually setting content.
	response.SetContent([]byte("bar"))
	djangotest.AssertEqual(t, trContent(t, response), "bar")
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_content_access_unrendered
func TestSimpleTemplateResponseContentAccessUnrendered(t *testing.T) {
	response := views.NewSimpleTemplateResponse(trEngine(), "foo", nil)
	djangotest.AssertEqual(t, response.IsRendered(), false)
	_, err := response.Content()
	djangotest.AssertErrorIs(t, err, views.ErrContentNotRendered)
	djangotest.AssertErrorContains(t, err, "The response content must be rendered before it can be accessed.")
	djangotest.AssertEqual(t, response.IsRendered(), false)
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_content_access_rendered
func TestSimpleTemplateResponseContentAccessRendered(t *testing.T) {
	response := trRender(t, views.NewSimpleTemplateResponse(trEngine(), "foo", nil))
	djangotest.AssertEqual(t, trContent(t, response), "foo")
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_set_content
func TestSimpleTemplateResponseSetContent(t *testing.T) {
	// Content can be overridden.
	response := views.NewSimpleTemplateResponse(trEngine(), "foo", nil)
	djangotest.AssertEqual(t, response.IsRendered(), false)
	response.SetContent([]byte("spam"))
	djangotest.AssertEqual(t, response.IsRendered(), true)
	djangotest.AssertEqual(t, trContent(t, response), "spam")
	response.SetContent([]byte("baz"))
	djangotest.AssertEqual(t, trContent(t, response), "baz")
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_dict_context
func TestSimpleTemplateResponseDictContext(t *testing.T) {
	response := views.NewSimpleTemplateResponse(trEngine(), "dict", map[string]any{"foo": "bar"})
	djangotest.AssertEqual(t, response.Context, map[string]any{"foo": "bar"})
	trRender(t, response)
	djangotest.AssertEqual(t, trContent(t, response), "bar")
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_kwargs
// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_args
// Go: the charset is part of the Content-Type; WithContentType and
// WithStatus are the arguments.
func TestSimpleTemplateResponseKwargs(t *testing.T) {
	response := views.NewSimpleTemplateResponse(trEngine(), "foo", nil,
		views.WithContentType("application/json"), views.WithStatus(504))
	djangotest.AssertEqual(t, response.Header.Get("Content-Type"), "application/json")
	djangotest.AssertEqual(t, response.Status, 504)
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_post_callbacks
func TestSimpleTemplateResponsePostCallbacks(t *testing.T) {
	var post []string
	response := views.NewSimpleTemplateResponse(trEngine(), "first/test.html", map[string]any{})
	response.AddPostRenderCallback(func(*views.TemplateResponse) *views.TemplateResponse {
		post = append(post, "post1")
		return nil
	})
	response.AddPostRenderCallback(func(*views.TemplateResponse) *views.TemplateResponse {
		post = append(post, "post2")
		return nil
	})

	// When the content is rendered, all the callbacks are invoked, too.
	trRender(t, response)
	djangotest.AssertEqual(t, trContent(t, response), "First template\n")
	djangotest.AssertEqual(t, post, []string{"post1", "post2"})
}

// No Django test exists: a post-render callback may replace the response,
// and one added to a rendered response runs at once.
func TestTemplateResponsePostCallbackReplaces(t *testing.T) {
	e := trEngine()
	other := views.NewSimpleTemplateResponse(e, "foo", nil)
	other.SetContent([]byte("other"))
	response := views.NewSimpleTemplateResponse(e, "first/test.html", nil)
	response.AddPostRenderCallback(func(*views.TemplateResponse) *views.TemplateResponse { return other })
	djangotest.AssertEqual(t, trRender(t, response), other)

	ran := false
	response.AddPostRenderCallback(func(*views.TemplateResponse) *views.TemplateResponse {
		ran = true
		return nil
	})
	djangotest.AssertEqual(t, ran, true)
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_headers
// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_headers
// Go: Header holds the headers, Django's headers argument.
func TestTemplateResponseHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, response := range []*views.TemplateResponse{
		views.NewSimpleTemplateResponse(trEngine(), "first/test.html", map[string]any{"value": 123}),
		views.NewTemplateResponse(r, trEngine(), "first/test.html", map[string]any{"value": 123}),
	} {
		response.Header.Set("X-Foo", "foo")
		rec := httptest.NewRecorder()
		if err := response.Respond(rec, r); err != nil {
			t.Fatalf("Respond: %v", err)
		}
		djangotest.AssertEqual(t, rec.Header().Get("X-Foo"), "foo")
		djangotest.AssertEqual(t, rec.Header().Get("Content-Type"), "text/html; charset=utf-8")
	}
}

// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_kwargs
// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_args
func TestTemplateResponseKwargs(t *testing.T) {
	response := views.NewTemplateResponse(httptest.NewRequest(http.MethodGet, "/", nil), trEngine(), "foo", nil,
		views.WithContentType("application/json"), views.WithStatus(504))
	djangotest.AssertEqual(t, response.Header.Get("Content-Type"), "application/json")
	djangotest.AssertEqual(t, response.Status, 504)
}

// No Django test exists: a TemplateResponse with a request renders with the
// context processors, and its first existing template wins.
func TestTemplateResponseRequestContext(t *testing.T) {
	e := trEngine()
	e.AddContextProcessor(func(*http.Request) map[string]any { return map[string]any{"processors": "yes"} })
	response := views.NewTemplateResponse(httptest.NewRequest(http.MethodGet, "/", nil), e, "dict", map[string]any{"foo": "bar"})
	djangotest.AssertEqual(t, trContent(t, trRender(t, response)), "baryes")

	response = views.NewSimpleTemplateResponse(e, "", nil)
	response.Templates = []string{"foo.html", "second/test.html", "first/test.html"}
	djangotest.AssertEqual(t, trContent(t, trRender(t, response)), "Second template\n")
}

// Ported from Django: tests/utils_tests/test_decorators.py::DecoratorFromMiddlewareTests.test_full_dec_templateresponse
// Go: a middleware wraps the view directly, as a decorator of
// decorator_from_middleware does. The response renders when the view writes
// it, after the template response hook, so the code of the middleware after
// the view sees the rendered content. process_view needs a urls.Router; the
// tests of django_middleware_exceptions_test.go cover it.
func TestFullDecTemplateResponse(t *testing.T) {
	var reached []string
	var processResponseContent string
	full := func(next http.Handler) http.Handler {
		next = views.ProcessTemplateResponse(func(_ *http.Request, resp *views.TemplateResponse) *views.TemplateResponse {
			reached = append(reached, "process_template_response")
			return resp
		})(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reached = append(reached, "process_request")
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, r)
			processResponseContent = rec.Body.String()
			reached = append(reached, "process_response")
			w.WriteHeader(rec.Code)
			_, _ = io.Copy(w, rec.Body)
		})
	}
	e := templates.New(templates.MapSource("locmem", map[string]string{"hello": "Hello world"}))
	templateResponseView := full(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		views.NewTemplateResponse(r, e, "hello", nil).ServeHTTP(w, r)
	}))

	rec := httptest.NewRecorder()
	templateResponseView.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	djangotest.AssertEqual(t, reached, []string{"process_request", "process_template_response", "process_response"})
	// process_response saw the rendered content.
	djangotest.AssertEqual(t, processResponseContent, "Hello world")
}

// A response is not iterated in Go; Content gives its body:
//
// No Go counterpart: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_iteration_unrendered: see SimpleTemplateResponseTest.test_content_access_unrendered.
// No Go counterpart: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_iteration_rendered: see SimpleTemplateResponseTest.test_content_access_rendered.

// usingEngines are the engines of Django's test_using tests: "django" first,
// then "jinja2", each with its own template name. Go has no Jinja2 backend,
// so the engine named jinja2 runs the Django template language too.
func usingEngines(t *testing.T, name string) *templates.Engines {
	t.Helper()
	es := templates.NewEngines()
	for _, e := range []struct{ name, content string }{{"django", "DTL\n"}, {"jinja2", "Jinja2\n"}} {
		src := templates.MapSource(e.name, map[string]string{name: e.content})
		if err := es.Add(e.name, templates.New(src)); err != nil {
			t.Fatal(err)
		}
	}
	return es
}

// usingEngine returns the engine named using, Django's using argument, or
// without a name the first engine that has the template, as Django searches
// every engine without using.
func usingEngine(t *testing.T, es *templates.Engines, using, name string) *templates.Engine {
	t.Helper()
	var e *templates.Engine
	var err error
	if using == "" {
		e, _, err = es.FindTemplate(name)
	} else {
		e, err = es.Get(using)
	}
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_using
func TestSimpleTemplateResponseUsing(t *testing.T) {
	es := usingEngines(t, "template_tests/using.html")
	for using, want := range map[string]string{"": "DTL\n", "django": "DTL\n", "jinja2": "Jinja2\n"} {
		response := views.NewSimpleTemplateResponse(usingEngine(t, es, using, "template_tests/using.html"), "template_tests/using.html", nil)
		djangotest.AssertEqual(t, trContent(t, trRender(t, response)), want)
	}
}

// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_using
func TestTemplateResponseUsing(t *testing.T) {
	es := usingEngines(t, "template_tests/using.html")
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for using, want := range map[string]string{"": "DTL\n", "django": "DTL\n", "jinja2": "Jinja2\n"} {
		response := views.NewTemplateResponse(r, usingEngine(t, es, using, "template_tests/using.html"), "template_tests/using.html", nil)
		djangotest.AssertEqual(t, trContent(t, trRender(t, response)), want)
	}
}
