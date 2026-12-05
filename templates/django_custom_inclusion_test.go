package templates_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// inclusionTemplates are the templates of Django's template_tests that the
// inclusion tags render.
var inclusionTemplates = map[string]string{
	"inclusion.html":           "{{ result }}\n",
	"inclusion_base.html":      "{% block content %}base{% endblock %}\n",
	"inclusion_extends1.html":  "{% extends 'inclusion_base.html' %}\n{% block content %}one{% endblock %}\n",
	"inclusion_extends2.html":  "{% extends 'inclusion_base.html' %}\n{% block content %}two{% endblock %}\n",
	"inclusion_csrf_form.html": "<form>{% csrf_token %}{{ value }}</form>\n",
}

// inclusionLibrary returns the inclusion tags of Django's
// template_tests.templatetags.inclusion library.
func inclusionLibrary() *templates.Library {
	lib := templates.NewLibrary()
	result := func(format string, args ...any) map[string]any {
		return map[string]any{"result": fmt.Sprintf(format, args...)}
	}
	value := func(c *templates.TagContext) any {
		v, _ := c.Get("value")
		return v
	}
	lib.InclusionTag("inclusion_no_params", "inclusion.html", templates.Signature{},
		func(_ *templates.TagContext, _ *templates.Args) (map[string]any, error) {
			return result("inclusion_no_params - Expected result"), nil
		})
	lib.InclusionTag("inclusion_one_param", "inclusion.html", templates.Signature{Params: []string{"arg"}},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_one_param - Expected result: %v", a.Get("arg")), nil
		})
	lib.InclusionTag("inclusion_explicit_no_context", "inclusion.html", templates.Signature{Params: []string{"arg"}},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_explicit_no_context - Expected result: %v", a.Get("arg")), nil
		})
	lib.InclusionTag("inclusion_no_params_with_context", "inclusion.html", templates.Signature{},
		func(c *templates.TagContext, _ *templates.Args) (map[string]any, error) {
			return result("inclusion_no_params_with_context - Expected result (context value: %v)", value(c)), nil
		})
	lib.InclusionTag("inclusion_params_and_context", "inclusion.html", templates.Signature{Params: []string{"arg"}},
		func(c *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_params_and_context - Expected result (context value: %v): %v", value(c), a.Get("arg")), nil
		})
	lib.InclusionTag("inclusion_two_params", "inclusion.html", templates.Signature{Params: []string{"one", "two"}},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_two_params - Expected result: %v, %v", a.Get("one"), a.Get("two")), nil
		})
	lib.InclusionTag("inclusion_one_default", "inclusion.html", templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_one_default - Expected result: %v, %v", a.Get("one"), a.Get("two")), nil
		})
	lib.InclusionTag("inclusion_keyword_only_default", "inclusion.html",
		templates.Signature{KwOnly: []string{"kwarg"}, KwOnlyDefaults: map[string]any{"kwarg": 42}},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_keyword_only_default - Expected result: %v", a.Get("kwarg")), nil
		})
	lib.InclusionTag("inclusion_unlimited_args", "inclusion.html",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			return result("inclusion_unlimited_args - Expected result: %s", joinArgs(all...)), nil
		})
	lib.InclusionTag("inclusion_only_unlimited_args", "inclusion.html", templates.Signature{VarArgs: true},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return result("inclusion_only_unlimited_args - Expected result: %s", joinArgs(a.Rest()...)), nil
		})
	lib.InclusionTag("inclusion_unlimited_args_kwargs", "inclusion.html",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true, VarKw: true},
		func(_ *templates.TagContext, a *templates.Args) (map[string]any, error) {
			all := append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)
			kw := make([]string, len(a.Extra()))
			for i, k := range a.Extra() {
				kw[i] = fmt.Sprintf("%s=%v", k.Name, k.Value)
			}
			return result("inclusion_unlimited_args_kwargs - Expected result: %s / %s", joinArgs(all...), strings.Join(kw, ", ")), nil
		})
	addFromTemplateTags(lib, value)
	lib.InclusionTag("inclusion_extends1", "inclusion_extends1.html", templates.Signature{},
		func(_ *templates.TagContext, _ *templates.Args) (map[string]any, error) { return nil, nil })
	lib.InclusionTag("inclusion_extends2", "inclusion_extends2.html", templates.Signature{},
		func(_ *templates.TagContext, _ *templates.Args) (map[string]any, error) { return nil, nil })
	lib.InclusionTag("inclusion_csrf_form", "inclusion_csrf_form.html", templates.Signature{},
		func(_ *templates.TagContext, _ *templates.Args) (map[string]any, error) { return nil, nil })
	return lib
}

// addFromTemplateTags adds the tags of Django's inclusion library that render
// engine.get_template("inclusion.html") of another engine.
func addFromTemplateTags(lib *templates.Library, value func(*templates.TagContext) any) {
	tmpl, err := templates.New(templates.MapSource("inclusion", inclusionTemplates)).GetTemplate("inclusion.html")
	if err != nil {
		panic(err)
	}
	add := func(name string, sig templates.Signature, text func(c *templates.TagContext, a *templates.Args) string) {
		lib.InclusionTagTemplate(name, tmpl, sig, func(c *templates.TagContext, a *templates.Args) (map[string]any, error) {
			return map[string]any{"result": name + " - Expected result" + text(c, a)}, nil
		})
	}
	arg := func(_ *templates.TagContext, a *templates.Args) string { return fmt.Sprintf(": %v", a.Get("arg")) }
	oneTwo := func(_ *templates.TagContext, a *templates.Args) string {
		return fmt.Sprintf(": %v, %v", a.Get("one"), a.Get("two"))
	}
	add("inclusion_no_params_from_template", templates.Signature{},
		func(*templates.TagContext, *templates.Args) string { return "" })
	add("inclusion_one_param_from_template", templates.Signature{Params: []string{"arg"}}, arg)
	add("inclusion_explicit_no_context_from_template", templates.Signature{Params: []string{"arg"}}, arg)
	add("inclusion_no_params_with_context_from_template", templates.Signature{},
		func(c *templates.TagContext, _ *templates.Args) string {
			return fmt.Sprintf(" (context value: %v)", value(c))
		})
	add("inclusion_params_and_context_from_template", templates.Signature{Params: []string{"arg"}},
		func(c *templates.TagContext, a *templates.Args) string {
			return fmt.Sprintf(" (context value: %v): %v", value(c), a.Get("arg"))
		})
	add("inclusion_two_params_from_template", templates.Signature{Params: []string{"one", "two"}}, oneTwo)
	add("inclusion_one_default_from_template",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}}, oneTwo)
	add("inclusion_unlimited_args_from_template",
		templates.Signature{Params: []string{"one", "two"}, Defaults: []any{"hi"}, VarArgs: true},
		func(_ *templates.TagContext, a *templates.Args) string {
			return ": " + joinArgs(append([]any{a.Get("one"), a.Get("two")}, a.Rest()...)...)
		})
	add("inclusion_only_unlimited_args_from_template", templates.Signature{VarArgs: true},
		func(_ *templates.TagContext, a *templates.Args) string { return ": " + joinArgs(a.Rest()...) })
}

// renderInclusion renders src with the inclusion tags registered.
func renderInclusion(t *testing.T, src string, ctx map[string]any) (string, error) {
	t.Helper()
	restore := templates.Register(inclusionLibrary())
	defer restore()
	return templates.New(templates.MapSource("template_tests", inclusionTemplates)).RenderString(src, ctx)
}

// Ported from Django: tests/template_tests/test_custom.py::InclusionTagTests.test_inclusion_tags
func TestInclusionTags(t *testing.T) {
	tests := []struct{ src, want string }{
		{"{% load inclusion %}{% inclusion_no_params %}", "inclusion_no_params - Expected result\n"},
		{"{% load inclusion %}{% inclusion_one_param 37 %}", "inclusion_one_param - Expected result: 37\n"},
		{"{% load inclusion %}{% inclusion_explicit_no_context 37 %}", "inclusion_explicit_no_context - Expected result: 37\n"},
		{
			"{% load inclusion %}{% inclusion_no_params_with_context %}",
			"inclusion_no_params_with_context - Expected result (context value: 42)\n",
		},
		{
			"{% load inclusion %}{% inclusion_params_and_context 37 %}",
			"inclusion_params_and_context - Expected result (context value: 42): 37\n",
		},
		{"{% load inclusion %}{% inclusion_two_params 37 42 %}", "inclusion_two_params - Expected result: 37, 42\n"},
		{"{% load inclusion %}{% inclusion_one_default 37 %}", "inclusion_one_default - Expected result: 37, hi\n"},
		{`{% load inclusion %}{% inclusion_one_default 37 two="hello" %}`, "inclusion_one_default - Expected result: 37, hello\n"},
		{`{% load inclusion %}{% inclusion_one_default one=99 two="hello" %}`, "inclusion_one_default - Expected result: 99, hello\n"},
		{"{% load inclusion %}{% inclusion_one_default 37 42 %}", "inclusion_one_default - Expected result: 37, 42\n"},
		{"{% load inclusion %}{% inclusion_keyword_only_default kwarg=37 %}", "inclusion_keyword_only_default - Expected result: 37\n"},
		{"{% load inclusion %}{% inclusion_unlimited_args 37 %}", "inclusion_unlimited_args - Expected result: 37, hi\n"},
		{"{% load inclusion %}{% inclusion_unlimited_args 37 42 56 89 %}", "inclusion_unlimited_args - Expected result: 37, 42, 56, 89\n"},
		{"{% load inclusion %}{% inclusion_only_unlimited_args %}", "inclusion_only_unlimited_args - Expected result: \n"},
		{
			"{% load inclusion %}{% inclusion_only_unlimited_args 37 42 56 89 %}",
			"inclusion_only_unlimited_args - Expected result: 37, 42, 56, 89\n",
		},
		{
			`{% load inclusion %}{% inclusion_unlimited_args_kwargs 37 40|add:2 56 eggs="scrambled" four=1|add:3 %}`,
			"inclusion_unlimited_args_kwargs - Expected result: 37, 42, 56 / eggs=scrambled, four=4\n",
		},
	}
	for _, tt := range tests {
		got, err := renderInclusion(t, tt.src, map[string]any{"value": 42})
		if err != nil {
			t.Errorf("%s: %v", tt.src, err)
		} else if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.src, got, tt.want)
		}
	}
}

// Ported from Django: tests/template_tests/test_custom.py::InclusionTagTests.test_inclusion_tag_errors
func TestInclusionTagErrors(t *testing.T) {
	errs := []struct{ msg, src string }{
		{
			"'inclusion_one_default' received unexpected keyword argument 'three'",
			`{% load inclusion %}{% inclusion_one_default 99 two="hello" three="foo" %}`,
		},
		{
			"'inclusion_two_params' received too many positional arguments",
			"{% load inclusion %}{% inclusion_two_params 37 42 56 %}",
		},
		{
			"'inclusion_one_default' received too many positional arguments",
			"{% load inclusion %}{% inclusion_one_default 37 42 56 %}",
		},
		{
			"'inclusion_one_default' did not receive value(s) for the argument(s): 'one'",
			"{% load inclusion %}{% inclusion_one_default %}",
		},
		{
			"'inclusion_keyword_only_default' received multiple values for keyword argument 'kwarg'",
			"{% load inclusion %}{% inclusion_keyword_only_default kwarg=37 kwarg=42 %}",
		},
		{
			"'inclusion_unlimited_args' did not receive value(s) for the argument(s): 'one'",
			"{% load inclusion %}{% inclusion_unlimited_args %}",
		},
		{
			"'inclusion_unlimited_args_kwargs' received some positional argument(s) after some keyword argument(s)",
			`{% load inclusion %}{% inclusion_unlimited_args_kwargs 37 40|add:2 eggs="boiled" 56 four=1|add:3 %}`,
		},
		{
			"'inclusion_unlimited_args_kwargs' received multiple values for keyword argument 'eggs'",
			`{% load inclusion %}{% inclusion_unlimited_args_kwargs 37 eggs="scrambled" eggs="scrambled" %}`,
		},
	}
	for _, tt := range errs {
		_, err := renderInclusion(t, tt.src, nil)
		if err == nil || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%s: got %v, want %q", tt.src, err, tt.msg)
		}
	}
}

// Ported from Django: tests/template_tests/test_custom.py::InclusionTagTests.test_render_context_is_cleared
func TestInclusionRenderContextIsCleared(t *testing.T) {
	got, err := renderInclusion(t, "{% load inclusion %}{% inclusion_extends1 %}{% inclusion_extends2 %}", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got = strings.TrimSpace(got); got != "one\ntwo" {
		t.Errorf("got %q, want %q", got, "one\ntwo")
	}
}

// No Django test exists: InclusionNode.render copies the csrf_token of the
// context into the context of the template, and only the csrf_token.
func TestInclusionTagCSRFToken(t *testing.T) {
	got, err := renderInclusion(t, "{% inclusion_csrf_form %}", map[string]any{"csrf_token": "abc", "value": 42})
	if err != nil {
		t.Fatal(err)
	}
	want := `<form><input type="hidden" name="csrfmiddlewaretoken" value="abc"></form>` + "\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Ported from Django: tests/template_tests/test_custom.py::InclusionTagTests.test_inclusion_tags_from_template
func TestInclusionTagsFromTemplate(t *testing.T) {
	tests := []struct{ src, want string }{
		{"{% load inclusion %}{% inclusion_no_params_from_template %}", "inclusion_no_params_from_template - Expected result\n"},
		{"{% load inclusion %}{% inclusion_one_param_from_template 37 %}", "inclusion_one_param_from_template - Expected result: 37\n"},
		{
			"{% load inclusion %}{% inclusion_explicit_no_context_from_template 37 %}",
			"inclusion_explicit_no_context_from_template - Expected result: 37\n",
		},
		{
			"{% load inclusion %}{% inclusion_no_params_with_context_from_template %}",
			"inclusion_no_params_with_context_from_template - Expected result (context value: 42)\n",
		},
		{
			"{% load inclusion %}{% inclusion_params_and_context_from_template 37 %}",
			"inclusion_params_and_context_from_template - Expected result (context value: 42): 37\n",
		},
		{
			"{% load inclusion %}{% inclusion_two_params_from_template 37 42 %}",
			"inclusion_two_params_from_template - Expected result: 37, 42\n",
		},
		{
			"{% load inclusion %}{% inclusion_one_default_from_template 37 %}",
			"inclusion_one_default_from_template - Expected result: 37, hi\n",
		},
		{
			"{% load inclusion %}{% inclusion_one_default_from_template 37 42 %}",
			"inclusion_one_default_from_template - Expected result: 37, 42\n",
		},
		{
			"{% load inclusion %}{% inclusion_unlimited_args_from_template 37 %}",
			"inclusion_unlimited_args_from_template - Expected result: 37, hi\n",
		},
		{
			"{% load inclusion %}{% inclusion_unlimited_args_from_template 37 42 56 89 %}",
			"inclusion_unlimited_args_from_template - Expected result: 37, 42, 56, 89\n",
		},
		{
			"{% load inclusion %}{% inclusion_only_unlimited_args_from_template %}",
			"inclusion_only_unlimited_args_from_template - Expected result: \n",
		},
		{
			"{% load inclusion %}{% inclusion_only_unlimited_args_from_template 37 42 56 89 %}",
			"inclusion_only_unlimited_args_from_template - Expected result: 37, 42, 56, 89\n",
		},
	}
	for _, tt := range tests {
		got, err := renderInclusion(t, tt.src, map[string]any{"value": 42})
		if err != nil {
			t.Errorf("%s: %v", tt.src, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s = %q, want %q", tt.src, got, tt.want)
		}
	}
}

// No Go counterpart: tests/template_tests/test_custom.py::InclusionTagTests.test_include_tag_missing_context and
// test_include_tag_missing_context_no_params check the first parameter of a
// takes_context function; an InclusionTagFunc always gets the TagContext.
// No Go counterpart: test_inclusion_tag_registration checks the name and the
// docstring of the Python function, test_15070_use_l10n the use_l10n flag of
// the context (djangogo has no localization), and test_no_render_side_effect
// the node list of the compiled template.
