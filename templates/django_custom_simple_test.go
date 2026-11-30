package templates_test

import (
	"fmt"
	"html"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// joinArgs joins values as Python's ", ".join(str(arg) for arg in values).
func joinArgs(values ...any) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, ", ")
}

// simpleTagLibrary returns the simple tags of Django's
// template_tests.templatetags.custom library.
func simpleTagLibrary() *templates.Library {
	lib := templates.NewLibrary()
	value := func(c *templates.TagContext, name string) any {
		v, _ := c.Get(name)
		return v
	}
	lib.SimpleTag("no_params", templates.Signature{}, func(_ *templates.TagContext, _ *templates.Args) (any, error) {
		return "no_params - Expected result", nil
	})
	lib.SimpleTag("one_param", templates.Signature{Params: []string{"arg"}}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return fmt.Sprintf("one_param - Expected result: %v", a.Get("arg")), nil
	})
	lib.SimpleTag("explicit_no_context", templates.Signature{Params: []string{"arg"}}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return fmt.Sprintf("explicit_no_context - Expected result: %v", a.Get("arg")), nil
	})
	lib.SimpleTag("no_params_with_context", templates.Signature{}, func(c *templates.TagContext, _ *templates.Args) (any, error) {
		return fmt.Sprintf("no_params_with_context - Expected result (context value: %v)", value(c, "value")), nil
	})
	lib.SimpleTag("params_and_context", templates.Signature{Params: []string{"arg"}}, func(c *templates.TagContext, a *templates.Args) (any, error) {
		return fmt.Sprintf("params_and_context - Expected result (context value: %v): %v", value(c, "value"), a.Get("arg")), nil
	})
	lib.SimpleTag("simple_two_params", templates.Signature{Params: []string{"one", "two"}}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return fmt.Sprintf("simple_two_params - Expected result: %v, %v", a.Get("one"), a.Get("two")), nil
	})
	lib.SimpleTag("simple_keyword_only_param", templates.Signature{KwOnly: []string{"kwarg"}}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return fmt.Sprintf("simple_keyword_only_param - Expected result: %v", a.Get("kwarg")), nil
	})
	lib.SimpleTag("simple_keyword_only_default", templates.Signature{KwOnly: []string{"kwarg"}, KwOnlyDefaults: map[string]any{"kwarg": 42}},
		func(_ *templates.TagContext, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_keyword_only_default - Expected result: %v", a.Get("kwarg")), nil
		})
	lib.SimpleTag("simple_one_default", templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}},
		func(_ *templates.TagContext, a *templates.Args) (any, error) {
			return fmt.Sprintf("simple_one_default - Expected result: %v, %v", a.Get("one"), a.Get("two")), nil
		})
	lib.SimpleTag("simple_unlimited_args", templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true},
		func(_ *templates.TagContext, a *templates.Args) (any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			return "simple_unlimited_args - Expected result: " + joinArgs(all...), nil
		})
	lib.SimpleTag("simple_only_unlimited_args", templates.Signature{VarArgs: true}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return "simple_only_unlimited_args - Expected result: " + joinArgs(a.Rest()...), nil
	})
	lib.SimpleTag("simple_unlimited_args_kwargs",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true, VarKw: true},
		func(_ *templates.TagContext, a *templates.Args) (any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			kw := make([]string, len(a.Extra()))
			for i, k := range a.Extra() {
				kw[i] = fmt.Sprintf("%s=%v", k.Name, k.Value)
			}
			return fmt.Sprintf("simple_unlimited_args_kwargs - Expected result: %s / %s", joinArgs(all...), strings.Join(kw, ", ")), nil
		})
	lib.SimpleTag("escape_naive", templates.Signature{}, func(c *templates.TagContext, _ *templates.Args) (any, error) {
		return fmt.Sprintf("Hello %v!", value(c, "name")), nil
	})
	lib.SimpleTag("escape_explicit", templates.Signature{}, func(c *templates.TagContext, _ *templates.Args) (any, error) {
		return templates.MarkSafe(html.EscapeString(fmt.Sprintf("Hello %v!", value(c, "name")))), nil
	})
	lib.SimpleTag("escape_format_html", templates.Signature{}, func(c *templates.TagContext, _ *templates.Args) (any, error) {
		return templates.MarkSafe(fmt.Sprintf("Hello %s!", html.EscapeString(fmt.Sprint(value(c, "name"))))), nil
	})
	return lib
}

// renderSimple renders src with the simple tags registered.
func renderSimple(t *testing.T, src string, ctx map[string]any) (string, error) {
	t.Helper()
	restore := templates.Register(simpleTagLibrary())
	defer restore()
	return templates.New().RenderString(src, ctx)
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tags
func TestSimpleTags(t *testing.T) {
	ctx := map[string]any{"value": 42}
	tests := []struct{ src, want string }{
		{"{% load custom %}{% no_params %}", "no_params - Expected result"},
		{"{% load custom %}{% one_param 37 %}", "one_param - Expected result: 37"},
		{"{% load custom %}{% explicit_no_context 37 %}", "explicit_no_context - Expected result: 37"},
		{"{% load custom %}{% no_params_with_context %}", "no_params_with_context - Expected result (context value: 42)"},
		{"{% load custom %}{% params_and_context 37 %}", "params_and_context - Expected result (context value: 42): 37"},
		{"{% load custom %}{% simple_two_params 37 42 %}", "simple_two_params - Expected result: 37, 42"},
		{"{% load custom %}{% simple_keyword_only_param kwarg=37 %}", "simple_keyword_only_param - Expected result: 37"},
		{"{% load custom %}{% simple_keyword_only_default %}", "simple_keyword_only_default - Expected result: 42"},
		{"{% load custom %}{% simple_keyword_only_default kwarg=37 %}", "simple_keyword_only_default - Expected result: 37"},
		{"{% load custom %}{% simple_one_default 37 %}", "simple_one_default - Expected result: 37, hi"},
		{`{% load custom %}{% simple_one_default 37 two="hello" %}`, "simple_one_default - Expected result: 37, hello"},
		{`{% load custom %}{% simple_one_default one=99 two="hello" %}`, "simple_one_default - Expected result: 99, hello"},
		{"{% load custom %}{% simple_one_default 37 42 %}", "simple_one_default - Expected result: 37, 42"},
		{"{% load custom %}{% simple_unlimited_args 37 %}", "simple_unlimited_args - Expected result: 37, hi"},
		{"{% load custom %}{% simple_unlimited_args 37 42 56 89 %}", "simple_unlimited_args - Expected result: 37, 42, 56, 89"},
		{"{% load custom %}{% simple_only_unlimited_args %}", "simple_only_unlimited_args - Expected result: "},
		{"{% load custom %}{% simple_only_unlimited_args 37 42 56 89 %}", "simple_only_unlimited_args - Expected result: 37, 42, 56, 89"},
		{
			`{% load custom %}{% simple_unlimited_args_kwargs 37 40|add:2 56 eggs="scrambled" four=1|add:3 %}`,
			"simple_unlimited_args_kwargs - Expected result: 37, 42, 56 / eggs=scrambled, four=4",
		},
	}
	for _, tt := range tests {
		got, err := renderSimple(t, tt.src, ctx)
		if err != nil {
			t.Errorf("%s: %v", tt.src, err)
		} else if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.src, got, tt.want)
		}
	}
	for _, tt := range tests {
		src := tt.src[:len(tt.src)-2] + "as var %}Result: {{ var }}"
		got, err := renderSimple(t, src, ctx)
		if err != nil {
			t.Errorf("%s: %v", src, err)
		} else if want := "Result: " + tt.want; got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_errors
func TestSimpleTagErrors(t *testing.T) {
	errs := []struct{ msg, src string }{
		{
			"'simple_one_default' received unexpected keyword argument 'three'",
			`{% load custom %}{% simple_one_default 99 two="hello" three="foo" %}`,
		},
		{
			"'simple_two_params' received too many positional arguments",
			"{% load custom %}{% simple_two_params 37 42 56 %}",
		},
		{
			"'simple_one_default' received too many positional arguments",
			"{% load custom %}{% simple_one_default 37 42 56 %}",
		},
		{
			"'simple_keyword_only_param' did not receive value(s) for the argument(s): 'kwarg'",
			"{% load custom %}{% simple_keyword_only_param %}",
		},
		{
			"'simple_keyword_only_param' received multiple values for keyword argument 'kwarg'",
			"{% load custom %}{% simple_keyword_only_param kwarg=42 kwarg=37 %}",
		},
		{
			"'simple_keyword_only_default' received multiple values for keyword argument 'kwarg'",
			"{% load custom %}{% simple_keyword_only_default kwarg=42 kwarg=37 %}",
		},
		{
			"'simple_unlimited_args_kwargs' received some positional argument(s) after some keyword argument(s)",
			`{% load custom %}{% simple_unlimited_args_kwargs 37 40|add:2 eggs="scrambled" 56 four=1|add:3 %}`,
		},
		{
			"'simple_unlimited_args_kwargs' received multiple values for keyword argument 'eggs'",
			`{% load custom %}{% simple_unlimited_args_kwargs 37 eggs="scrambled" eggs="scrambled" %}`,
		},
	}
	for _, as := range []bool{false, true} {
		for _, tt := range errs {
			src := tt.src
			if as {
				src = src[:len(src)-2] + "as var %}"
			}
			_, err := renderSimple(t, src, nil)
			if err == nil || !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("%s: got %v, want %q", src, err, tt.msg)
			}
		}
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_escaping_autoescape_off
//
// Django renders with Context(autoescape=False); the template here turns
// autoescaping off with {% autoescape off %}.
func TestSimpleTagEscapingAutoescapeOff(t *testing.T) {
	got, err := renderSimple(t, "{% load custom %}{% autoescape off %}{% escape_naive %}{% endautoescape %}",
		map[string]any{"name": "Jack & Jill"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Hello Jack & Jill!"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_naive_escaping
// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_explicit_escaping
// Ported from Django: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_format_html_escaping
func TestSimpleTagEscaping(t *testing.T) {
	for _, tag := range []string{"escape_naive", "escape_explicit", "escape_format_html"} {
		got, err := renderSimple(t, "{% load custom %}{% "+tag+" %}", map[string]any{"name": "Jack & Jill"})
		if err != nil {
			t.Fatal(err)
		}
		if want := "Hello Jack &amp; Jill!"; got != want {
			t.Errorf("%s: got %q, want %q", tag, got, want)
		}
	}
}

// No Go counterpart: tests/template_tests/test_custom.py::SimpleTagTests.test_simple_tag_registration
// checks that the decorator keeps the name and the docstring of the Python
// function. No Go counterpart: test_simple_tag_missing_context and
// test_simple_tag_missing_context_no_params check the first parameter of a
// takes_context function; a SimpleTagFunc always gets the TagContext.
