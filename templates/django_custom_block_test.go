package templates_test

import (
	"fmt"
	"html"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// blockTagLibrary returns the simple block tags of Django's
// template_tests.templatetags.custom library.
func blockTagLibrary() *templates.Library {
	lib := templates.NewLibrary()
	value := func(c *templates.TagContext, name string) any {
		v, _ := c.Get(name)
		return v
	}
	lib.SimpleBlockTag("div", "", templates.Signature{Params: []string{"id"}, Defaults: []any{"test"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return templates.MarkSafe(fmt.Sprintf("<div id='%s'>%s</div>", html.EscapeString(fmt.Sprint(a.Get("id"))), content)), nil
		})
	lib.SimpleBlockTag("div_custom_end", "divend", templates.Signature{},
		func(_ *templates.TagContext, content string, _ *templates.Args) (any, error) {
			return templates.MarkSafe("<div>" + content + "</div>"), nil
		})
	lib.SimpleBlockTag("one_param_block", "", templates.Signature{Params: []string{"arg"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("one_param_block - Expected result: %v with content %s", a.Get("arg"), content), nil
		})
	lib.SimpleBlockTag("explicit_no_context_block", "", templates.Signature{Params: []string{"arg"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("explicit_no_context_block - Expected result: %v with content %s", a.Get("arg"), content), nil
		})
	lib.SimpleBlockTag("no_params_with_context_block", "", templates.Signature{},
		func(c *templates.TagContext, content string, _ *templates.Args) (any, error) {
			return fmt.Sprintf("no_params_with_context_block - Expected result (context value: %v) (content value: %s)",
				value(c, "value"), content), nil
		})
	lib.SimpleBlockTag("params_and_context_block", "", templates.Signature{Params: []string{"arg"}},
		func(c *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("params_and_context_block - Expected result (context value: %v) (content value: %s): %v",
				value(c, "value"), content, a.Get("arg")), nil
		})
	lib.SimpleBlockTag("simple_two_params_block", "", templates.Signature{Params: []string{"one", "two"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_two_params_block - Expected result (content value: %s): %v, %v",
				content, a.Get("one"), a.Get("two")), nil
		})
	lib.SimpleBlockTag("simple_keyword_only_param_block", "", templates.Signature{KwOnly: []string{"kwarg"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_keyword_only_param_block - Expected result (content value: %s): %v",
				content, a.Get("kwarg")), nil
		})
	lib.SimpleBlockTag("simple_keyword_only_default_block", "",
		templates.Signature{KwOnly: []string{"kwarg"}, KwOnlyDefaults: map[string]any{"kwarg": 42}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_keyword_only_default_block - Expected result (content value: %s): %v",
				content, a.Get("kwarg")), nil
		})
	lib.SimpleBlockTag("simple_one_default_block", "", templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_one_default_block - Expected result (content value: %s): %v, %v",
				content, a.Get("one"), a.Get("two")), nil
		})
	lib.SimpleBlockTag("simple_unlimited_args_block", "",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			return fmt.Sprintf("simple_unlimited_args_block - Expected result (content value: %s): %s",
				content, joinArgs(all...)), nil
		})
	lib.SimpleBlockTag("simple_only_unlimited_args_block", "", templates.Signature{VarArgs: true},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_only_unlimited_args_block - Expected result (content value: %s): %s",
				content, joinArgs(a.Rest()...)), nil
		})
	lib.SimpleBlockTag("simple_unlimited_args_kwargs_block", "",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true, VarKw: true},
		func(_ *templates.TagContext, content string, a *templates.Args) (any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			kw := make([]string, len(a.Extra()))
			for i, k := range a.Extra() {
				kw[i] = fmt.Sprintf("%s=%v", k.Name, k.Value)
			}
			return fmt.Sprintf("simple_unlimited_args_kwargs_block - Expected result (content value: %s): %s / %s",
				content, joinArgs(all...), strings.Join(kw, ", ")), nil
		})
	lib.SimpleBlockTag("escape_naive_block", "", templates.Signature{},
		func(c *templates.TagContext, content string, _ *templates.Args) (any, error) {
			return fmt.Sprintf("Hello %v: %s!", value(c, "name"), content), nil
		})
	lib.SimpleBlockTag("escape_explicit_block", "", templates.Signature{},
		func(c *templates.TagContext, content string, _ *templates.Args) (any, error) {
			return templates.MarkSafe(html.EscapeString(fmt.Sprintf("Hello %v: %s!", value(c, "name"), content))), nil
		})
	lib.SimpleBlockTag("escape_format_html_block", "", templates.Signature{},
		func(c *templates.TagContext, content string, _ *templates.Args) (any, error) {
			return templates.MarkSafe(fmt.Sprintf("Hello %s: %s!", html.EscapeString(fmt.Sprint(value(c, "name"))), content)), nil
		})
	return lib
}

// renderBlock renders src with the simple block tags registered.
func renderBlock(t *testing.T, src string, ctx map[string]any) (string, error) {
	t.Helper()
	restore := templates.Register(blockTagLibrary())
	defer restore()
	return templates.New().RenderString(src, ctx)
}

// assertBlock renders src and checks the output.
func assertBlock(t *testing.T, src string, ctx map[string]any, want string) {
	t.Helper()
	got, err := renderBlock(t, src, ctx)
	if err != nil {
		t.Errorf("%s: %v", src, err)
	} else if got != want {
		t.Errorf("%s: got %q, want %q", src, got, want)
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tags
func TestSimpleBlockTags(t *testing.T) {
	tests := []struct{ src, want string }{
		{"{% load custom %}{% div %}content{% enddiv %}", "<div id='test'>content</div>"},
		{
			"{% load custom %}{% one_param_block 37 %}inner{% endone_param_block %}",
			"one_param_block - Expected result: 37 with content inner",
		},
		{
			"{% load custom %}{% explicit_no_context_block 37 %}inner{% endexplicit_no_context_block %}",
			"explicit_no_context_block - Expected result: 37 with content inner",
		},
		{
			"{% load custom %}{% no_params_with_context_block %}inner{% endno_params_with_context_block %}",
			"no_params_with_context_block - Expected result (context value: 42) (content value: inner)",
		},
		{
			"{% load custom %}{% params_and_context_block 37 %}inner{% endparams_and_context_block %}",
			"params_and_context_block - Expected result (context value: 42) (content value: inner): 37",
		},
		{
			"{% load custom %}{% simple_two_params_block 37 42 %}inner{% endsimple_two_params_block %}",
			"simple_two_params_block - Expected result (content value: inner): 37, 42",
		},
		{
			"{% load custom %}{% simple_keyword_only_param_block kwarg=37 %}thirty seven{% endsimple_keyword_only_param_block %}",
			"simple_keyword_only_param_block - Expected result (content value: thirty seven): 37",
		},
		{
			"{% load custom %}{% simple_keyword_only_default_block %}forty two{% endsimple_keyword_only_default_block %}",
			"simple_keyword_only_default_block - Expected result (content value: forty two): 42",
		},
		{
			"{% load custom %}{% simple_keyword_only_default_block kwarg=37 %}thirty seven{% endsimple_keyword_only_default_block %}",
			"simple_keyword_only_default_block - Expected result (content value: thirty seven): 37",
		},
		{
			"{% load custom %}{% simple_one_default_block 37 %}inner{% endsimple_one_default_block %}",
			"simple_one_default_block - Expected result (content value: inner): 37, hi",
		},
		{
			`{% load custom %}{% simple_one_default_block 37 two="hello" %}inner{% endsimple_one_default_block %}`,
			"simple_one_default_block - Expected result (content value: inner): 37, hello",
		},
		{
			`{% load custom %}{% simple_one_default_block one=99 two="hello" %}inner{% endsimple_one_default_block %}`,
			"simple_one_default_block - Expected result (content value: inner): 99, hello",
		},
		{
			"{% load custom %}{% simple_one_default_block 37 42 %}inner{% endsimple_one_default_block %}",
			"simple_one_default_block - Expected result (content value: inner): 37, 42",
		},
		{
			"{% load custom %}{% simple_unlimited_args_block 37 %}thirty seven{% endsimple_unlimited_args_block %}",
			"simple_unlimited_args_block - Expected result (content value: thirty seven): 37, hi",
		},
		{
			"{% load custom %}{% simple_unlimited_args_block 37 42 56 89 %}numbers{% endsimple_unlimited_args_block %}",
			"simple_unlimited_args_block - Expected result (content value: numbers): 37, 42, 56, 89",
		},
		{
			"{% load custom %}{% simple_only_unlimited_args_block %}inner{% endsimple_only_unlimited_args_block %}",
			"simple_only_unlimited_args_block - Expected result (content value: inner): ",
		},
		{
			"{% load custom %}{% simple_only_unlimited_args_block 37 42 56 89 %}numbers{% endsimple_only_unlimited_args_block %}",
			"simple_only_unlimited_args_block - Expected result (content value: numbers): 37, 42, 56, 89",
		},
		{
			`{% load custom %}{% simple_unlimited_args_kwargs_block 37 40|add:2 56 eggs="scrambled" four=1|add:3 %}` +
				"inner content{% endsimple_unlimited_args_kwargs_block %}",
			"simple_unlimited_args_kwargs_block - Expected result (content value: inner content): 37, 42, 56 / eggs=scrambled, four=4",
		},
	}
	for _, tt := range tests {
		assertBlock(t, tt.src, map[string]any{"value": 42}, tt.want)
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_errors
//
// The last two templates of Django check the content parameter of the
// Python function; a SimpleBlockTagFunc always gets the content.
func TestSimpleBlockTagErrors(t *testing.T) {
	errs := []struct{ msg, src string }{
		{
			"'simple_one_default_block' received unexpected keyword argument 'three'",
			`{% load custom %}{% simple_one_default_block 99 two="hello" three="foo" %}{% endsimple_one_default_block %}`,
		},
		{
			"'simple_two_params_block' received too many positional arguments",
			"{% load custom %}{% simple_two_params_block 37 42 56 %}{% endsimple_two_params_block %}",
		},
		{
			"'simple_one_default_block' received too many positional arguments",
			"{% load custom %}{% simple_one_default_block 37 42 56 %}{% endsimple_one_default_block %}",
		},
		{
			"'simple_keyword_only_param_block' did not receive value(s) for the argument(s): 'kwarg'",
			"{% load custom %}{% simple_keyword_only_param_block %}{% endsimple_keyword_only_param_block %}",
		},
		{
			"'simple_keyword_only_param_block' received multiple values for keyword argument 'kwarg'",
			"{% load custom %}{% simple_keyword_only_param_block kwarg=42 kwarg=37 %}{% endsimple_keyword_only_param_block %}",
		},
		{
			"'simple_keyword_only_default_block' received multiple values for keyword argument 'kwarg'",
			"{% load custom %}{% simple_keyword_only_default_block kwarg=42 kwarg=37 %}{% endsimple_keyword_only_default_block %}",
		},
		{
			"'simple_unlimited_args_kwargs_block' received some positional argument(s) after some keyword argument(s)",
			`{% load custom %}{% simple_unlimited_args_kwargs_block 37 40|add:2 eggs="scrambled" 56 four=1|add:3 %}` +
				"{% endsimple_unlimited_args_kwargs_block %}",
		},
		{
			"'simple_unlimited_args_kwargs_block' received multiple values for keyword argument 'eggs'",
			`{% load custom %}{% simple_unlimited_args_kwargs_block 37 eggs="scrambled" eggs="scrambled" %}` +
				"{% endsimple_unlimited_args_kwargs_block %}",
		},
		{
			"Unclosed tag on line 1: 'div'. Looking for one of: enddiv.",
			"{% load custom %}{% div %}Some content",
		},
		{
			"Unclosed tag on line 1: 'simple_one_default_block'. Looking for one of: endsimple_one_default_block.",
			"{% load custom %}{% simple_one_default_block %}Some content",
		},
	}
	for _, tt := range errs {
		_, err := renderBlock(t, tt.src, nil)
		if err == nil || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%s: got %v, want %q", tt.src, err, tt.msg)
		}
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_escaping_autoescape_off
//
// Django renders with Context(autoescape=False); the template here turns
// autoescaping off with {% autoescape off %}.
func TestSimpleBlockTagEscapingAutoescapeOff(t *testing.T) {
	assertBlock(t, "{% load custom %}{% autoescape off %}{% escape_naive_block %}{{ name }} again"+
		"{% endescape_naive_block %}{% endautoescape %}",
		map[string]any{"name": "Jack & Jill"}, "Hello Jack & Jill: Jack & Jill again!")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_naive_escaping
func TestSimpleBlockTagNaiveEscaping(t *testing.T) {
	assertBlock(t, "{% load custom %}{% escape_naive_block %}{{ name }} again{% endescape_naive_block %}",
		map[string]any{"name": "Jack & Jill"}, "Hello Jack &amp; Jill: Jack &amp;amp; Jill again!")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_explicit_escaping
// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_format_html_escaping
func TestSimpleBlockTagEscaping(t *testing.T) {
	for _, tag := range []string{"escape_explicit_block", "escape_format_html_block"} {
		assertBlock(t, "{% load custom %}{% "+tag+" %}again{% end"+tag+" %}",
			map[string]any{"name": "Jack & Jill"}, "Hello Jack &amp; Jill: again!")
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_gets_context
func TestSimpleBlockGetsContext(t *testing.T) {
	assertBlock(t, "{% load custom %}{% div %}{{ name }}{% enddiv %}",
		map[string]any{"name": "Jack & Jill"}, "<div id='test'>Jack &amp; Jill</div>")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_capture_as
func TestSimpleBlockCaptureAs(t *testing.T) {
	assertBlock(t, "{% load custom %}{% div as div_content %}{{ name }}{% enddiv %}My div is: {{ div_content }}",
		map[string]any{"name": "Jack & Jill"}, "My div is: <div id='test'>Jack &amp; Jill</div>")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_nested
func TestSimpleBlockNested(t *testing.T) {
	assertBlock(t, "{% load custom %}Start{% div id='outer' %}Before{% div id='inner' %}"+
		"{{ name }}{% enddiv %}After{% enddiv %}End",
		map[string]any{"name": "Jack & Jill"},
		"Start<div id='outer'>Before<div id='inner'>Jack &amp; Jill</div>After</div>End")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_different_simple_block_nested
func TestDifferentSimpleBlockNested(t *testing.T) {
	assertBlock(t, "{% load custom %}Start{% div id='outer' %}Before"+
		"{% simple_keyword_only_default_block %}Inner{% endsimple_keyword_only_default_block %}After{% enddiv %}End",
		map[string]any{"name": "Jack & Jill"},
		"Start<div id='outer'>Beforesimple_keyword_only_default_block - Expected result (content value: Inner): 42After</div>End")
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_custom_end_tag
func TestCustomEndTag(t *testing.T) {
	assertBlock(t, "{% load custom %}{% div_custom_end %}{{ name }}{% divend %}",
		map[string]any{"name": "Jack & Jill"}, "<div>Jack &amp; Jill</div>")
	_, err := renderBlock(t, "{% load custom %}{% div_custom_end %}{{ name }}{% enddiv_custom_end %}", nil)
	msg := "'enddiv_custom_end', expected 'divend'. Did you forget to register or load this tag?"
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("got %v, want %q", err, msg)
	}
}

// No Go counterpart: tests/template_tests/test_custom.py::SimpleBlockTagTests.test_simple_block_tag_missing_context,
// test_simple_block_tag_missing_context_no_params, test_simple_block_tag_missing_content and
// test_simple_block_tag_with_context_missing_content check the first
// parameters of the Python function; a SimpleBlockTagFunc always gets the
// TagContext and the content.
