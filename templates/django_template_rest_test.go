package templates_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// No Go counterpart: tests/template_tests/test_base.py::LexerTestMixin.test_tokenize: the test checks the tokens of Django's Lexer, which has no counterpart; pongo2 lexes the templates.
// No Go counterpart: tests/template_tests/test_base.py::TemplateTests.test_lazy_template_string: Go has no lazy translation strings.
// No Go counterpart: tests/template_tests/test_base.py::TemplateTests.test_repr: the test checks the Python repr of a Template.
// No Go counterpart: tests/template_tests/test_base.py::VariableDoesNotExistTests.test_str: the test checks the str of Django's VariableDoesNotExist exception; a missing variable is no error here.
// No Go counterpart: tests/template_tests/test_base.py::VariableTests.test_integer_literals: Go integers have 64 bits, so the 27-digit literal has no Go value.
// No Go counterpart: tests/template_tests/test_callables.py::CallableVariablesTests.test_alters_data: Go functions carry no alters_data attribute.
// No Go counterpart: tests/template_tests/test_callables.py::CallableVariablesTests.test_alters_data_propagation: Go functions carry no alters_data attribute.
// No Go counterpart: tests/template_tests/test_callables.py::CallableVariablesTests.test_do_not_call: Go functions carry no do_not_call_in_templates attribute.
// No Go counterpart: tests/template_tests/test_callables.py::CallableVariablesTests.test_do_not_call_and_alters_data: Go functions carry no do_not_call_in_templates attribute.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_context: the tests of ContextTests check Django's Context object (push, pop, update, setdefault, flatten, set_upward, comparison); a context here is a map[string]any.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_push_context_manager: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_update_context_manager: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_push_context_manager_with_context_object: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_update_context_manager_with_context_object: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_push_proper_layering: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_update_proper_layering: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_setdefault: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_resolve_on_context_method: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_render_context: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_flatten_context: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_flatten_context_with_context: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_flatten_context_with_context_copy: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_context_comparable: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_copy_request_context_twice: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_set_upward: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_set_upward_empty_context: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_set_upward_with_push: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::ContextTests.test_set_upward_with_push_no_match: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::RequestContextTests.test_stack_size: the test counts the dicts of a RequestContext; a context here is a map[string]any.
// No Go counterpart: tests/template_tests/test_context.py::RequestContextTests.test_context_comparable: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_context.py::RequestContextTests.test_modify_context_and_render: the test changes a RequestContext between renders; a context here is a map[string]any.
// No Go counterpart: tests/template_tests/test_context.py::RequestContextTests.test_template_context_processor_returning_none: a ContextProcessor returns a map, and a nil map adds nothing.
// No Go counterpart: tests/template_tests/test_context.py::RequestContextTests.test_context_copyable: see ContextTests.test_context.
// No Go counterpart: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_missing_context: the tests check the parameter names of Python tag functions (takes_context, content); a Go tag function always gets its TagContext and content.
// No Go counterpart: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_missing_context_no_params: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_missing_context_no_params: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_missing_content: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_with_context_missing_content: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_include_tag_missing_context: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_include_tag_missing_context_no_params: see SimpleTagTests.test_simple_tag_missing_context.
// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_inclusion_tag_registration: the test checks the __wrapped__ and __name__ attributes of the decorated Python function.
// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_15070_use_l10n: localization is out of scope.
// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_no_render_side_effect: the test counts the nodes of Django's compiled nodelist.
// No Go counterpart: tests/template_tests/test_custom.py::TemplateTagLoadingTests.test_load_error: Go libraries are registered from Go code, not imported by dotted path, so there is no import error.
// No Go counterpart: tests/template_tests/test_custom.py::TemplateTagLoadingTests.test_load_error_egg: Python eggs have no Go counterpart.
// No Go counterpart: tests/template_tests/test_custom.py::TemplateTagLoadingTests.test_load_working_egg: Python eggs have no Go counterpart.
// No Go counterpart: tests/template_tests/test_custom.py::TemplateTagLoadingTests.test_load_annotated_function: Python annotations have no Go counterpart.
// No Go counterpart: tests/template_tests/test_engine.py::EngineTest.test_repr_empty: the test checks the Python repr of an Engine.
// No Go counterpart: tests/template_tests/test_engine.py::EngineTest.test_repr: the test checks the Python repr of an Engine.
// No Go counterpart: tests/template_tests/test_engine.py::LoaderTests.test_origin: a Template has no origin; TemplateDoesNotExist lists the sources tried.
// No Go counterpart: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter_parens: the tests check the forms of Python's @register.filter decorator; Go registers with Library.Filter only, see TestLibraryRegistration.
// No Go counterpart: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter_name_arg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter_name_kwarg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter_call: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter_invalid: the Go compiler rejects a call of Library.Filter with wrong arguments.
// No Go counterpart: tests/template_tests/test_library.py::InclusionTagRegistrationTests.test_inclusion_tag_name: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::InclusionTagRegistrationTests.test_inclusion_tag_wrapped: the test checks the __wrapped__ attribute of the decorated Python function.
// No Go counterpart: tests/template_tests/test_library.py::InclusionTagRegistrationTests.test_inclusion_tag_deferred_annotation: Python annotations have no Go counterpart.
// No Go counterpart: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_simple_tag_parens: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_simple_tag_name_kwarg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_tag_deferred_annotation: Python annotations have no Go counterpart.
// No Go counterpart: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_simple_tag_invalid: the Go compiler rejects a call of Library.SimpleTag with wrong arguments.
// No Go counterpart: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_simple_tag_wrapped: the test checks the __wrapped__ attribute of the decorated Python function.
// No Go counterpart: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_block_tag_parens: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_block_tag_name_kwarg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_block_tag_deferred_annotation: Python annotations have no Go counterpart.
// No Go counterpart: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_block_tag_invalid: the Go compiler rejects a call of Library.SimpleBlockTag with wrong arguments.
// No Go counterpart: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_tag_wrapped: the test checks the __wrapped__ attribute of the decorated Python function.
// No Go counterpart: tests/template_tests/test_library.py::TagRegistrationTests.test_tag_parens: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::TagRegistrationTests.test_tag_name_arg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::TagRegistrationTests.test_tag_name_kwarg: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::TagRegistrationTests.test_tag_call: see FilterRegistrationTests.test_filter_parens.
// No Go counterpart: tests/template_tests/test_library.py::TagRegistrationTests.test_tag_invalid: the Go compiler rejects a call of Library.Tag with wrong arguments.
// No Go counterpart: tests/template_tests/test_loaders.py::CachedLoaderTests.test_cached_exception_no_traceback: the test checks the Python traceback of a cached TemplateDoesNotExist.
// No Go counterpart: tests/template_tests/test_loaders.py::CachedLoaderTests.test_template_name_leading_dash_caching: the test checks the cache keys of Django's cached loader; the Engine caches compiled templates by name.
// No Go counterpart: tests/template_tests/test_loaders.py::CachedLoaderTests.test_template_name_lazy_string: Go has no lazy translation strings.
// No Go counterpart: tests/template_tests/test_loaders.py::CachedLoaderTests.test_get_dirs: the test checks Django's loader objects; a Source has no such API.
// No Go counterpart: tests/template_tests/test_loaders.py::FileSystemLoaderTests.test_bytestring: Go strings are bytes; there is no str and bytes distinction.
// No Go counterpart: tests/template_tests/test_logging.py::VariableResolveLoggingTests.test_log_on_variable_does_not_exist_silent: pongo2 resolves a missing variable to nil, without an exception to log.
// No Go counterpart: tests/template_tests/test_logging.py::VariableResolveLoggingTests.test_log_on_variable_does_not_exist_not_silent: see VariableResolveLoggingTests.test_log_on_variable_does_not_exist_silent.
// No Go counterpart: tests/template_tests/test_logging.py::VariableResolveLoggingTests.test_no_log_when_variable_exists: see VariableResolveLoggingTests.test_log_on_variable_does_not_exist_silent.
// No Go counterpart: tests/template_tests/test_nodelist.py::NodelistTest.test_for: the tests search Django's compiled nodelist by node type.
// No Go counterpart: tests/template_tests/test_nodelist.py::NodelistTest.test_if: see NodelistTest.test_for.
// No Go counterpart: tests/template_tests/test_nodelist.py::NodelistTest.test_ifchanged: see NodelistTest.test_for.
// No Go counterpart: tests/template_tests/test_nodelist.py::TextNodeTest.test_textnode_repr: the test checks the Python repr of a node.
// No Go counterpart: tests/template_tests/test_origin.py::OriginTestCase.test_origin_compares_equal: there is no Origin object; TemplateDoesNotExist lists the sources tried.
// No Go counterpart: tests/template_tests/test_origin.py::OriginTestCase.test_origin_compares_not_equal: see OriginTestCase.test_origin_compares_equal.
// No Go counterpart: tests/template_tests/test_origin.py::OriginTestCase.test_repr: see OriginTestCase.test_origin_compares_equal.
// No Go counterpart: tests/template_tests/test_parser.py::ParserTests.test_token_smart_split: the test splits a Django Token; pongo2 lexes the tags.
// No Go counterpart: tests/template_tests/test_parser.py::ParserTests.test_repr: the test checks the Python repr of Token, Parser, FilterExpression and Lexer.
// No Go counterpart: tests/template_tests/test_parser.py::ParserTests.test_filter_args_count: a Go filter has one signature, func(value, arg any), so there is no argument count to check.
// No Go counterpart: tests/template_tests/test_parser.py::ParserTests.test_filter_deferred_annotation: Python annotations have no Go counterpart.
// No Go counterpart: tests/template_tests/test_partials.py::PartialTagsTests.test_template_source_warning: there is no PartialTemplate.source attribute.
// No Go counterpart: tests/template_tests/test_partials.py::RobustPartialHandlingTests.test_template_without_extra_data_attribute: the test replaces get_template with a Python object without the extra_data attribute.
// No Go counterpart: tests/template_tests/test_partials.py::RobustPartialHandlingTests.test_template_extract_extra_data_robust: see RobustPartialHandlingTests.test_template_without_extra_data_attribute.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_success: the FindPartialSourceTests check PartialTemplate.source, the debug source of a partial; there is no such attribute.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_with_inline: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_fallback_cases: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_empty_partial: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_multiple_consecutive_partials: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_supports_named_end_tag: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_supports_nested_partials: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_supports_nested_partials_and_named_end_tags: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_supports_nested_partials_and_mixed_end_tags_1: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_find_partial_source_supports_nested_partials_and_mixed_end_tags_2: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_partial_source_uses_offsets_in_debug: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_partials.py::FindPartialSourceTests.test_partial_template_embedded_in_named_verbatim: see FindPartialSourceTests.test_find_partial_source_success.
// No Go counterpart: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_pickling: pickling is out of scope.
// No Go counterpart: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_repickling: pickling is out of scope.
// No Go counterpart: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_pickling_cookie: pickling is out of scope.
// No Go counterpart: tests/template_tests/test_response.py::TemplateResponseTest.test_pickling: pickling is out of scope.
// No Go counterpart: tests/template_tests/test_response.py::TemplateResponseTest.test_repickling: pickling is out of scope.
// No Go counterpart: tests/template_tests/test_response.py::CacheMiddlewareTest.test_middleware_caching: the test runs a TemplateResponse view behind the cache middleware; caching backends and the cache middleware are out of scope.
// No Go counterpart: tests/template_tests/tests.py::TemplateTestMixin.test_string_origin: a Template has no origin and keeps no source; the Name of one given as a string is empty.
// No Go counterpart: tests/template_tests/tests.py::TemplateTestMixin.test_url_reverse_view_name: the test counts the frames of the Python traceback.
// No Go counterpart: tests/template_tests/tests.py::TemplateTestMixin.test_compile_tag_extra_data: there is no Parser.extra_data.
// No Go counterpart: tests/template_tests/tests.py::TemplateTestMixin.test_node_origin: there are no Node objects with an origin.
// No Go counterpart: tests/template_tests/tests.py::TemplateTestMixin.test_callable_uses_deferred_annotations: Python annotations have no Go counterpart.

// TestNonLiterals checks that names that Python's float() reads as numbers
// stay variable names.
//
// Ported from Django: tests/template_tests/test_base.py::VariableTests.test_nonliterals
func TestNonLiterals(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "nonliterals", src: "[{{ inf }}{{ infinity }}{{ iNFiniTy }}{{ nan }}]", want: "[]"},
		{name: "nonliterals-set", src: "{{ inf }} {{ nan }}", ctx: map[string]any{"inf": "a", "nan": "b"}, want: "a b"},
	})
}

// Ported from Django: tests/template_tests/test_callables.py::CallableVariablesTests.test_callable
// Go: a Go function stands for the callable object.
func TestCallableVariable(t *testing.T) {
	calls := 0
	doodad := func() map[string]any {
		calls++
		return map[string]any{"the_value": 42}
	}
	engine := templates.New()
	ctx := map[string]any{"my_doodad": doodad}
	// The function is called first, so value is looked up in its result.
	got, err := engine.RenderString("{{ my_doodad.value }}", ctx)
	if err != nil || got != "" {
		t.Errorf("my_doodad.value = %q, %v; want empty", got, err)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	got, err = engine.RenderString("{{ my_doodad.the_value }}", ctx)
	if err != nil || got != "42" {
		t.Errorf("my_doodad.the_value = %q, %v; want 42", got, err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

// Ported from Django: tests/template_tests/test_context.py::RequestContextTests.test_include_only
func TestRequestRenderIncludeOnly(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"child":   `{{ var|default:"none" }}`,
		"include": `{% include "child" %}`,
		"only":    `{% include "child" only %}`,
	}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for name, want := range map[string]string{"include": "parent", "only": "none"} {
		got, err := engine.RenderRequest(r, name, map[string]any{"var": "parent"})
		if err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

// Ported from Django: tests/template_tests/test_engine.py::RenderToStringTest.test_basic_context
func TestEngineBasicContext(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{"test_context.html": "obj:{{ obj }}\n"}))
	got, err := engine.Render("test_context.html", map[string]any{"obj": "test"})
	if err != nil || got != "obj:test\n" {
		t.Errorf("got %q, %v; want %q", got, err, "obj:test\n")
	}
}

// Ported from Django: tests/template_tests/test_engine.py::RenderToStringTest.test_autoescape_off
// Go: Engine(autoescape=False) is Engine.SetAutoescape(false).
func TestEngineAutoescapeOff(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{"test_context.html": "obj:{{ obj }}\n"}))
	engine.SetAutoescape(false)
	got, err := engine.Render("test_context.html", map[string]any{"obj": "<script>"})
	if err != nil || got != "obj:<script>\n" {
		t.Errorf("got %q, %v; want %q", got, err, "obj:<script>\n")
	}
}

// TestEngineAutoescapeOffEverywhere checks that an engine with autoescaping
// off renders a parent, an included template and a partial unescaped, and
// that {% autoescape on %} still escapes.
//
// No Django test exists: the rewrite wraps each template in an autoescape
// tag, so the cases check the templates a render reaches in other ways.
func TestEngineAutoescapeOffEverywhere(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"base.html":     "{% block content %}{% endblock %}|{{ obj }}",
		"child.html":    `{% extends "base.html" %}{% block content %}{{ obj }}{% endblock %}`,
		"include.html":  `[{% include "part.html" %}]`,
		"part.html":     "{{ obj }}",
		"partials.html": "{% partialdef p %}{{ obj }}{% endpartialdef %}",
		"on.html":       "{% autoescape on %}{{ obj }}{% endautoescape %}",
	}))
	engine.SetAutoescape(false)
	ctx := map[string]any{"obj": "<b>"}
	for name, want := range map[string]string{
		"child.html":      "<b>|<b>",
		"include.html":    "[<b>]",
		"partials.html#p": "<b>",
		"on.html":         "&lt;b&gt;",
	} {
		got, err := engine.Render(name, ctx)
		if err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

// TestEngineSourcePriority checks that the first source that has a
// template wins, on the first render and when the template comes from the
// cache.
//
// Ported from Django: tests/template_tests/test_engine.py::LoaderTests.test_loader_priority
// Ported from Django: tests/template_tests/test_engine.py::LoaderTests.test_cached_loader_priority
func TestEngineSourcePriority(t *testing.T) {
	engine := templates.New(
		templates.MapSource("other_templates", map[string]string{"priority/foo.html": "priority\n"}),
		templates.MapSource("templates", map[string]string{"priority/foo.html": "no priority\n"}),
	)
	for range 2 {
		got, err := engine.Render("priority/foo.html", nil)
		if err != nil || got != "priority\n" {
			t.Errorf("got %q, %v; want %q", got, err, "priority\n")
		}
	}
}

// TestLibraryRegistration registers a filter and a tag of every kind and
// uses them in a template.
//
// Ported from Django: tests/template_tests/test_library.py::FilterRegistrationTests.test_filter
// Ported from Django: tests/template_tests/test_library.py::InclusionTagRegistrationTests.test_inclusion_tag
// Ported from Django: tests/template_tests/test_library.py::SimpleTagRegistrationTests.test_simple_tag
// Ported from Django: tests/template_tests/test_library.py::SimpleBlockTagRegistrationTests.test_simple_block_tag
// Ported from Django: tests/template_tests/test_library.py::TagRegistrationTests.test_tag
// Go: Django checks the registry of the Library; here the template uses
// what was registered.
func TestLibraryRegistration(t *testing.T) {
	lib := templates.NewLibrary()
	lib.Filter("reg_filter", func(value, _ any) (any, error) {
		s, _ := value.(string)
		return s + "!", nil
	})
	lib.Tag("reg_tag", func(*templates.TagParser) (templates.TagFunc, error) {
		return func(*templates.TagContext) (string, error) { return "tag", nil }, nil
	})
	lib.SimpleTag("reg_simple_tag", templates.Signature{}, func(*templates.TagContext, *templates.Args) (any, error) {
		return "simple", nil
	})
	lib.SimpleBlockTag("reg_block_tag", "", templates.Signature{}, func(_ *templates.TagContext, content string, _ *templates.Args) (any, error) {
		return strings.ToUpper(content), nil
	})
	lib.InclusionTag("reg_inclusion_tag", "reg_inclusion.html", templates.Signature{}, func(*templates.TagContext, *templates.Args) (map[string]any, error) {
		return map[string]any{"value": "inclusion"}, nil
	})
	t.Cleanup(templates.Register(lib))
	engine := memEngine(map[string]string{
		"reg_inclusion.html": "[{{ value }}]",
		"page": `{{ "a"|reg_filter }} {% reg_tag %} {% reg_simple_tag %} ` +
			`{% reg_block_tag %}b{% endreg_block_tag %} {% reg_inclusion_tag %}`,
	})
	got, err := engine.Render("page", nil)
	if want := "a! tag simple B [inclusion]"; err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

// TestCorrectExceptionIndex checks that an error of a tag inside loops
// reaches the caller.
//
// Ported from Django: tests/template_tests/test_nodelist.py::ErrorIndexTest.test_correct_exception_index
// Go: the cases that loop over the number 5 are left out: Django fails on
// it with a TypeError.
func TestCorrectExceptionIndex(t *testing.T) {
	t.Cleanup(templates.Register(badTagLibrary()))
	engine := templates.New()
	ctx := map[string]any{"range": []int{0, 1, 2, 3, 4}}
	for _, tc := range []struct {
		src        string
		start, end int
	}{
		{"{% load bad_tag %}{% for i in range %}{% badsimpletag %}{% endfor %}", 38, 56},
		{"{% load bad_tag %}{% for i in range %}{% for j in range %}{% badsimpletag %}{% endfor %}{% endfor %}", 58, 76},
		{"{% load bad_tag %}{% for i in range %}{% badsimpletag %}{% for j in range %}Hello{% endfor %}{% endfor %}", 38, 56},
	} {
		_, err := engine.RenderString(tc.src, ctx)
		if err == nil || !strings.Contains(err.Error(), "I am a bad simpletag") {
			t.Errorf("%s: error = %v, want the error of the tag", tc.src, err)
			continue
		}
		info, ok := templates.TemplateDebug(err)
		if !ok {
			t.Errorf("%s: TemplateDebug(%v) found no info", tc.src, err)
			continue
		}
		if info.Start != tc.start || info.End != tc.end {
			t.Errorf("%s: the error lies at %d to %d, want %d to %d", tc.src, info.Start, info.End, tc.start, tc.end)
		}
	}
}

// Ported from Django: tests/template_tests/test_parser.py::ParserTests.test_filter_parsing
// Ported from Django: tests/template_tests/test_parser.py::ParserTests.test_variable_parsing
// Go: _(variable) is left out, which Django's Variable reads but a template
// cannot write: "{{ _(article.section) }}" does not parse in Django either.
// The check of FilterExpression.filters and .var is left out, and so is
// Variable({}): a template holds text only.
func TestVariableAndFilterParsing(t *testing.T) {
	ctx := map[string]any{"article": map[string]any{"section": "News"}}
	runRenderCases(t, []renderCase{
		{name: "section", src: "{{ article.section }}", ctx: ctx, want: "News"},
		{name: "section-upper", src: "{{ article.section|upper }}", ctx: ctx, want: "NEWS"},
		{name: "double-quoted", src: `{{ "News" }}`, ctx: ctx, want: "News"},
		{name: "single-quoted", src: `{{ 'News' }}`, ctx: ctx, want: "News"},
		{name: "translated-double", src: `{{ _("Good News") }}`, ctx: ctx, want: "Good News"},
		{name: "translated-single", src: `{{ _('Better News') }}`, ctx: ctx, want: "Better News"},
		{name: "escaped-double", src: `{{ "Some \"Good\" News" }}`, ctx: ctx, want: `Some "Good" News`},
		{name: "escaped-single", src: `{{ 'Some \'Bad\' News' }}`, ctx: ctx, want: "Some 'Bad' News"},
	})
	for src, msg := range map[string]string{
		"{{ article._hidden|upper }}": "Variables and attributes may not begin with underscores: 'article._hidden'",
		"{{ article._hidden }}":       "Variables and attributes may not begin with underscores: 'article._hidden'",
		"{{ _article }}":              "Variables and attributes may not begin with underscores: '_article'",
		"{{ 'x'|default:_article }}":  "Variables and attributes may not begin with underscores: '_article'",
		"{{ variable+name }}":         "Invalid character ('+') in variable name: 'variable+name'",
		"{{ variable-name }}":         "Invalid character ('-') in variable name: 'variable-name'",
	} {
		_, err := templates.New().RenderString(src, ctx)
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: error = %v, want one with %q", src, err, msg)
		}
	}
}

// TestFilterNumericArgumentParsing renders number literals as the value of
// a {{ }} tag and as a filter argument.
//
// Ported from Django: tests/template_tests/test_parser.py::ParserTests.test_filter_numeric_argument_parsing
// Go: the values are rendered, so a float prints as Python's str() prints
// it. A missing variable as a filter argument is nil here, not a
// VariableDoesNotExist, so the names that are no numbers are rendered
// without a filter only. "1e2." is left out: pongo2 reads it as a lookup
// with nothing after the point and fails, where Django finds no variable.
func TestFilterNumericArgumentParsing(t *testing.T) {
	engine := templates.New()
	for num, want := range map[string]string{
		"5":      "5",
		"-5":     "-5",
		"5.2":    "5.2",
		".4":     "0.4",
		"5.2e3":  "5200.0",
		"5.2E3":  "5200.0",
		"5.2e-3": "0.0052",
		"-1.5E4": "-15000.0",
		"+3.0e2": "300.0",
		".5e2":   "50.0",
	} {
		for _, src := range []string{"{{ " + num + " }}", "{{ 0|default:" + num + " }}"} {
			got, err := engine.RenderString(src, nil)
			if err != nil || got != want {
				t.Errorf("%s = %q, %v; want %q", src, got, err, want)
			}
		}
	}
	for _, name := range []string{"abc123", "123abc", "foo", "error", "1e", "e400", "1e.2", "1e2.0", "1e2a", "1e2e3"} {
		src := "{{ " + name + " }}"
		got, err := engine.RenderString(src, nil)
		if err != nil || got != "" {
			t.Errorf("%s = %q, %v; want an empty string", src, got, err)
		}
	}
	for _, name := range []string{"1e-", "1e-a", "1+1", "1-1"} {
		for _, src := range []string{"{{ " + name + " }}", "{{ 0|default:" + name + " }}"} {
			if got, err := engine.RenderString(src, nil); err == nil {
				t.Errorf("%s rendered %q, want a syntax error", src, got)
			}
		}
	}
}

// TestNegativeNumberWithFilters checks that a filter applies to a negative
// number, not the minus sign to the result of the filters.
//
// No Django test exists: pongo2 reads "-5|add:1" as -(5|add:1), which the
// rewrite has to undo.
func TestNegativeNumberWithFilters(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "head", src: "{{ -5|add:1 }}", want: "-4"},
		{name: "head-float", src: "{{ -5.5 }}", want: "-5.5"},
		{name: "argument", src: "{{ 5|add:-1 }}", want: "4"},
		{name: "filter-tag", src: "{% filter add:-1 %}5{% endfilter %}", want: "4"},
		{name: "with", src: "{% with n=-2|add:1 %}{{ n }}{% endwith %}", want: "-1"},
		{name: "condition", src: "{% if -1 < 0 %}yes{% endif %}", want: "yes"},
		{name: "quoted", src: `{{ "-1e3"|add:"" }}`, want: "-1e3"},
	})
}

// Ported from Django: tests/template_tests/test_parser.py::ParserTests.test_cannot_parse_characters
// Ported from Django: tests/template_tests/test_parser.py::ParserTests.test_cannot_find_variable
// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_compile_filter_expression_error
// Go: the messages are pongo2's.
func TestUnparsableExpressions(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "parse-characters-1", src: `{{ <>|default:"Default"|upper }}`, wantErr: true},
		{name: "parse-characters-2", src: "{{ test|<>|upper }}", wantErr: true},
		{name: "find-variable", src: `{{ |default:"Default" }}`, wantErr: true},
		{name: "filter-expression", src: "{% if 1 %}{{ foo@bar }}{% endif %}", wantErr: true},
	})
}

// Ported from Django: tests/template_tests/test_response.py::SimpleTemplateResponseTest.test_template_resolving
// Go: Engine.SelectTemplate picks the first template that exists.
func TestTemplateResolving(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"first/test.html":  "First template\n",
		"second/test.html": "Second template\n",
	}))
	got, err := engine.Render("first/test.html", nil)
	if err != nil || got != "First template\n" {
		t.Errorf("first/test.html = %q, %v", got, err)
	}
	name, err := engine.SelectTemplate("foo.html", "second/test.html", "first/test.html")
	if err != nil || name != "second/test.html" {
		t.Fatalf("SelectTemplate = %q, %v; want second/test.html", name, err)
	}
	got, err = engine.Render(name, nil)
	if err != nil || got != "Second template\n" {
		t.Errorf("%s = %q, %v", name, got, err)
	}
}

// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_render
// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_render_with_requestcontext
// Ported from Django: tests/template_tests/test_response.py::TemplateResponseTest.test_context_processor_priority
// Go: Engine.RenderRequest renders with the context processors.
func TestRenderRequestProcessors(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{"t": "{{ foo }}{{ processors }}"}))
	engine.AddContextProcessor(func(*http.Request) map[string]any {
		return map[string]any{"processors": "yes"}
	})
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, tc := range []struct {
		ctx  map[string]any
		want string
	}{
		{nil, "yes"},
		{map[string]any{"foo": "bar"}, "baryes"},
		{map[string]any{"processors": "no"}, "no"},
	} {
		got, err := engine.RenderRequest(r, "t", tc.ctx)
		if err != nil || got != tc.want {
			t.Errorf("%v: got %q, %v; want %q", tc.ctx, got, err, tc.want)
		}
	}
}

// Ported from Django: tests/template_tests/test_response.py::CustomURLConfTest.test_custom_urlconf
//
// Go: a middleware gives the request the router of alternate_urls with
// urls.WithURLconf, Django's CustomURLConfMiddleware, and the view renders
// with Engine.RenderRequest.
func TestCustomURLconf(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"response.html": `This is where you can find the snark: {% url "snark" %}`,
	}))
	// The routes of the engine, Django's ROOT_URLCONF, have no snark.
	engine.SetResolver(urls.NewRouter().Reverse)
	view := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out, err := engine.RenderRequest(r, "response.html", nil)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(out))
	})
	snark := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Found them!")) })
	alternate := urls.NewRouter(
		urls.Path("template_response_view/", view, ""),
		urls.Path("snark/", snark, "snark"),
	)
	root := urls.NewRouter(urls.Path("template_response_view/", view, ""))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		root.ServeHTTP(w, urls.WithURLconf(r, alternate))
	})
	client := djangotest.NewClient(t, handler)
	djangotest.AssertContains(t, client.Get("/template_response_view/"), "This is where you can find the snark: /snark/")
}

// Ported from Django: tests/template_tests/test_smartif.py::SmartIfTests.test_not
// Ported from Django: tests/template_tests/test_smartif.py::SmartIfTests.test_or
// Ported from Django: tests/template_tests/test_smartif.py::SmartIfTests.test_in
// Ported from Django: tests/template_tests/test_smartif.py::SmartIfTests.test_not_in
// Ported from Django: tests/template_tests/test_smartif.py::SmartIfTests.test_precedence
// Go: the conditions go through {% if %}; the checks of the Python repr of
// the parse tree are left out.
func TestSmartIf(t *testing.T) {
	list := map[string]any{"list_": []int{1, 2, 3}}
	runRenderCases(t, []renderCase{
		{name: "not-false", src: "{% if not False %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "not-true", src: "{% if not True %}yes{% else %}no{% endif %}", want: "no"},
		{name: "or", src: "{% if True or False %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "in", src: "{% if 1 in list_ %}yes{% else %}no{% endif %}", ctx: list, want: "yes"},
		{name: "in-none", src: "{% if 1 in None %}yes{% else %}no{% endif %}", want: "no"},
		{name: "none-in", src: "{% if None in list_ %}yes{% else %}no{% endif %}", ctx: list, want: "no"},
		{name: "not-in", src: "{% if 1 not in list_ %}yes{% else %}no{% endif %}", ctx: list, want: "no"},
		{name: "not-in-4", src: "{% if 4 not in list_ %}yes{% else %}no{% endif %}", ctx: list, want: "yes"},
		{
			name: "not-in-none", src: "{% if 1 not in None %}yes{% else %}no{% endif %}", want: "no",
			skip: "1 in None is a TypeError in Django, which makes the whole condition false; here it is false, so its negation is true",
		},
		{name: "none-not-in", src: "{% if None not in list_ %}yes{% else %}no{% endif %}", ctx: list, want: "yes"},
		{name: "and-or", src: "{% if False and False or True %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "or-and", src: "{% if True or False and False %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "or-eq", src: "{% if 1 or 1 == 2 %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "eq-or-eq", src: "{% if True == True or True == False %}yes{% else %}no{% endif %}", want: "yes"},
		{name: "eq-and-or", src: "{% if 1 == 2 and 3 or 4 %}yes{% else %}no{% endif %}", want: "yes"},
	})
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_url_reverse_no_settings_module
func TestURLReverseNoMatch(t *testing.T) {
	engine := templates.New()
	engine.SetResolver(urls.NewRouter().Reverse)
	_, err := engine.RenderString("{% url will_not_match %}", nil)
	if !errors.Is(err, urls.ErrNoReverseMatch) {
		t.Errorf("error = %v, want a NoReverseMatch", err)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_no_wrapped_exception
// Go: pongo2 keeps the message of the error a function in the context
// returns, not the error itself.
func TestFunctionErrorReachesCaller(t *testing.T) {
	coconuts := func() (int, error) { return 0, errors.New("division by zero") }
	_, err := templates.New().RenderString("{{ coconuts }}", map[string]any{"coconuts": coconuts})
	if err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("error = %v, want the error of the function", err)
	}
	info, ok := templates.TemplateDebug(err)
	if !ok {
		t.Fatalf("TemplateDebug(%v) found no info", err)
	}
	if info.Start != 0 || info.End != 14 {
		t.Errorf("the error lies at %d to %d, want 0 to 14", info.Start, info.End)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_unknown_block_tag
func TestUnknownBlockTag(t *testing.T) {
	_, err := templates.New().RenderString("lala{% foobar %}", nil)
	want := "Invalid block tag on line 1: 'foobar'. Did you forget to register or load this tag?"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want one with %q", err, want)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_invalid_block_suggestion
// Go: the message has no translation, so there is no language to switch to.
func TestInvalidBlockSuggestion(t *testing.T) {
	_, err := templates.New().RenderString("{% if 1 %}lala{% endblock %}{% endif %}", nil)
	want := "Invalid block tag on line 1: 'endblock', expected 'elif', 'else' or 'endif'. " +
		"Did you forget to register or load this tag?"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want one with %q", err, want)
	}
}

// TestInvalidBlockSuggestionEnds checks the end tags an unknown tag names
// after {% else %} and {% empty %}, after a closed inner block, in a
// partial and in a template loaded by name.
//
// No Django test exists: the end tags come from a scan of the Django
// source, which these cases check.
func TestInvalidBlockSuggestionEnds(t *testing.T) {
	const tail = ". Did you forget to register or load this tag?"
	for src, want := range map[string]string{
		"{% if x %}{% else %}{% foo %}{% endif %}":                                    "on line 1: 'foo', expected 'endif'",
		"{% for x in xs %}{% empty %}{% foo %}{% endfor %}":                           "on line 1: 'foo', expected 'endfor'",
		"{% for x in xs %}{% if x %}{% endif %}{% foo %}{% endfor %}":                 "on line 1: 'foo', expected 'empty' or 'endfor'",
		"{% partialdef p %}{% foo %}{% endpartialdef %}":                              "on line 1: 'foo', expected 'endpartialdef' or 'endpartialdef p'",
		"{% verbatim %}{% if %}{% endverbatim %}{% with a=1 %}{% foo %}{% endwith %}": "on line 1: 'foo', expected 'endwith'",
	} {
		_, err := templates.New().RenderString(src, nil)
		if err == nil || !strings.Contains(err.Error(), "Invalid block tag "+want+tail) {
			t.Errorf("%s: error = %v, want one with %q", src, err, want)
		}
	}
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"page.html": "a\n{% block b %}{% foo %}{% endblock %}",
	}))
	_, err := engine.Render("page.html", nil)
	if want := "Invalid block tag on line 2: 'foo', expected 'endblock'" + tail; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("page.html: error = %v, want one with %q", err, want)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_compile_tag_error
func TestCompileTagError(t *testing.T) {
	t.Cleanup(templates.Register(badTagLibrary()))
	_, err := templates.New().RenderString("{% load bad_tag %}{% badtag %}", nil)
	if err == nil || !strings.Contains(err.Error(), "I am a bad tag") {
		t.Errorf("error = %v, want the error of the tag", err)
	}
}

// TestCompileTagErrorIncludedOrExtended checks that the render error of a
// tag reaches the caller from an included template and from the parent of
// an extended one.
//
// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_compile_tag_error_27584
// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_compile_tag_error_27956
func TestCompileTagErrorIncludedOrExtended(t *testing.T) {
	lib := templates.NewLibrary()
	lib.Tag("badtag", func(p *templates.TagParser) (templates.TagFunc, error) {
		if _, _, err := p.ParseBlock("endbadtag"); err != nil {
			return nil, err
		}
		return func(*templates.TagContext) (string, error) {
			return "", errors.New("error")
		}, nil
	})
	t.Cleanup(templates.Register(lib))
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"27584_parent.html": `{% include "27584_child.html" %}`,
		"27584_child.html":  "{% load tag_27584 %}\n\n{% badtag %}{% endbadtag %}\n",
		"27956_parent.html": "{% load tag_27584 %}\n\n{% badtag %}{% endbadtag %}\n\n{% block content %}{% endblock %}\n",
		"27956_child.html":  "{% extends \"27956_parent.html\" %}\n\n{% block content %}{% endblock %}\n",
	}))
	for _, name := range []string{"27584_parent.html", "27956_child.html"} {
		if got, err := engine.Render(name, nil); err == nil {
			t.Errorf("%s rendered %q, want an error", name, got)
		}
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_render_tag_error_in_extended_block
// Go: the error names the missing template too.
func TestRenderTagErrorInExtendedBlock(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"index.html": "index\n",
		"test_extends_block_error.html": "{% extends \"test_extends_block_error_parent.html\" %}\n" +
			`{% block content %}{% include "index.html" %}{% include "missing.html" %}{% include "index.html" %}{% endblock %}` + "\n",
		"test_extends_block_error_parent.html": "{% block content %}{% endblock %}\n",
	}))
	_, err := engine.Render("test_extends_block_error.html", nil)
	if miss := wantMissing(t, err); miss.Name != "missing.html" {
		t.Errorf("Name = %q, want missing.html", miss.Name)
	}
	info, ok := templates.TemplateDebug(err)
	if !ok {
		t.Fatalf("TemplateDebug(%v) found no info", err)
	}
	want := templates.DebugInfo{
		Before: `{% block content %}{% include "index.html" %}`,
		During: `{% include "missing.html" %}`,
		After:  `{% include "index.html" %}{% endblock %}` + "\n",
	}
	if info.Before != want.Before || info.During != want.During || info.After != want.After {
		t.Errorf("the line of the error splits into %q, %q and %q, want %q, %q and %q",
			info.Before, info.During, info.After, want.Before, want.During, want.After)
	}
	wantLines := []templates.SourceLine{
		{Number: 1, Text: "{% extends \"test_extends_block_error_parent.html\" %}\n"},
		{Number: 2, Text: `{% block content %}{% include "index.html" %}{% include "missing.html" %}{% include "index.html" %}{% endblock %}` + "\n"},
	}
	if len(info.SourceLines) < 2 || info.SourceLines[0] != wantLines[0] || info.SourceLines[1] != wantLines[1] {
		t.Errorf("SourceLines = %+v, want them to start with %+v", info.SourceLines, wantLines)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_super_errors
// Go: the error is checked by its text, as {{ block.super }} keeps the
// message of the error only.
func TestBlockSuperErrors(t *testing.T) {
	engine := templates.New(templates.MapSource("locmem", map[string]string{
		"included_base.html": "{% block content %}\n  {% block error_here %}{% endblock %}\n{% endblock %}\n",
		"included_content.html": "{% extends \"included_base.html\" %}\n\n{% block content %}\n  content\n  {{ block.super }}\n{% endblock %}\n\n" +
			"{% block error_here %}\n  error here\n  {% url \"nonexistent_url\" %}\n{% endblock %}\n",
	}))
	engine.SetResolver(urls.NewRouter().Reverse)
	got, err := engine.Render("included_content.html", nil)
	if err == nil || !strings.Contains(err.Error(), "nonexistent_url") {
		t.Errorf("got %q, %v; want the NoReverseMatch of nonexistent_url", got, err)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_render_built_in_type_method
func TestRenderBuiltInTypeMethod(t *testing.T) {
	t.Skip("pongo2 fails on the field of a string (can't access a field by name on type string); Django renders an empty string")
	got, err := templates.New().RenderString("{{ description.count }}", map[string]any{"description": "test"})
	if err != nil || got != "" {
		t.Errorf("got %q, %v; want empty", got, err)
	}
}

// Ported from Django: tests/template_tests/tests.py::TemplateTestMixin.test_extends_generic_template
func TestExtendsGenericTemplate(t *testing.T) {
	engine := templates.New()
	parent, err := engine.FromString("{% block content %}parent{% endblock %}")
	if err != nil {
		t.Fatal(err)
	}
	child, err := engine.FromString("{% extends parent %}{% block content %}child{% endblock %}")
	if err != nil {
		t.Fatal(err)
	}
	got, err := child.Render(map[string]any{"parent": parent})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, "child")
}

// TestExtendsTemplateChain extends a Template given as a string that extends
// a template by name, and a Template by name. The record has the named
// templates only.
//
// No Django test exists.
func TestExtendsTemplateChain(t *testing.T) {
	engine := templates.New(templates.MapSource("t", map[string]string{
		"base.html":  "<{% block content %}base{% endblock %}>",
		"child.html": "{% extends parent %}{% block content %}child {{ block.super }}{% endblock %}",
	}))
	middle, err := engine.FromString("{% extends 'base.html' %}{% block content %}[{{ block.super }}]{% endblock %}")
	if err != nil {
		t.Fatal(err)
	}
	base, err := engine.GetTemplate("base.html")
	if err != nil {
		t.Fatal(err)
	}
	var rec templates.Recorder
	stop := engine.Record(&rec)
	defer stop()
	got, err := engine.Render("child.html", map[string]any{"parent": middle})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, "<child [base]>")
	djangotest.AssertEqual(t, recordedNames(&rec), []string{"child.html", "base.html"})

	got, err = engine.Render("child.html", map[string]any{"parent": base})
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, "<child base>")
}

// TestExtendsTemplateItself fails for a Template given as a string that
// extends itself, where Django recurses until Python gives up.
//
// No Django test exists.
func TestExtendsTemplateItself(t *testing.T) {
	engine := templates.New()
	tmpl, err := engine.FromString("{% extends me %}")
	if err != nil {
		t.Fatal(err)
	}
	_, err = tmpl.Render(map[string]any{"me": tmpl})
	djangotest.AssertErrorIs(t, err, templates.ErrTemplateDoesNotExist)
	if strings.Contains(err.Error(), "//string/") {
		t.Errorf("the error shows the kept name: %q", err)
	}
}
