package templates_test

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/timezone"
)

// No Go counterpart: tests/template_tests/syntax_tests/test_extends.py::ExtendsNodeTests.test_extends_node_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_for.py::ForNodeTests.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_if.py::IfNodeTests.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_include.py::IncludeNodeTests.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_static.py::StaticNodeTests.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_url.py::URLNodeTest.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_with.py::WithNodeTests.test_repr: the test checks the Python repr of a compiled node.
// No Go counterpart: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax13: silent_variable_failure is a Python exception attribute; a Go method that returns an error fails the render.
// No Go counterpart: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax21: silent_variable_failure is a Python exception attribute; a Go method that returns an error fails the render.
// No Go counterpart: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax22: silent_variable_failure is a Python exception attribute; a Go method that returns an error fails the render.
// No Go counterpart: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax23: the key lookup of a Go map cannot raise, unlike a Python __getitem__.
// No Go counterpart: tests/template_tests/syntax_tests/test_include.py::IncludeTagTests.test_include_fail2: {% load %} imports no Python module, so a broken tag library cannot fail it.
// No Go counterpart: tests/template_tests/syntax_tests/test_include.py::IncludeTests.test_include_template_argument: djangogo has no template object; {% include %} takes names.
// No Go counterpart: tests/template_tests/syntax_tests/test_include.py::IncludeTests.test_include_from_loader_get_template: djangogo has no template object; {% include %} takes names.
// No Go counterpart: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr07: i18n and translation are out of scope; djangogo has no {% blocktranslate %}.
// No Go counterpart: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load07: {% load %} has no effect in djangogo; there are no named tag libraries to pick tags from.
// No Go counterpart: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load08: {% load %} has no effect in djangogo; there are no named tag libraries to pick tags from.
// No Go counterpart: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load09: {% load %} has no effect in djangogo; there are no named tag libraries to pick tags from.
// No Go counterpart: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load10: {% load %} has no effect in djangogo; there are no named tag libraries to pick tags from.
// No Go counterpart: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load12: {% load %} has no effect in djangogo; there are no named tag libraries to pick tags from.
// No Go counterpart: tests/template_tests/syntax_tests/test_partials.py::PartialTagTests.test_partial_runtime_exception_has_debug_info: a missing variable as a filter argument is nil in djangogo, not a VariableDoesNotExist error.
// No Go counterpart: tests/template_tests/syntax_tests/test_setup.py::SetupTests.test_setup: the test checks Django's setup decorator, which runs each case with string_if_invalid and debug engines.
// No Go counterpart: tests/template_tests/syntax_tests/test_url.py::UrlTagTests.test_url_fail07: pongo2 reads "!" as its negation operator, so "a.id!id" is two valid arguments.
// No Go counterpart: tests/template_tests/syntax_tests/test_url.py::UrlTagTests.test_url_fail17: pongo2 reads "!" as its negation operator, so "a.id!id" is two valid arguments.

// Ported from Django: tests/template_tests/syntax_tests/test_autoescape.py::AutoescapeTagTests.test_autoescape_tag09
// Ported from Django: tests/template_tests/syntax_tests/test_autoescape.py::AutoescapeTagTests.test_autoescape_tag10
func TestAutoescapeTagClasses(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "autoescape-tag09", src: "{{ unsafe }}", ctx: map[string]any{"unsafe": unsafeClass{}}, want: "you &amp; me"},
		{name: "autoescape-tag10", src: "{{ safe }}", ctx: map[string]any{"safe": safeClass{}}, want: "you &gt; me"},
	})
}

// someClass is Django's SomeClass of the filter syntax tests, with the
// lookups that fail. Each one returns an error, the Go counterpart of the
// exception the Python attribute raises.
type someClass struct{}

// Method4 fails like Django's method4.
func (someClass) Method4() (string, error) { return "", errors.New("SomeOtherException") }

// NoisyFailAttribute fails like Django's noisy_fail_attribute.
func (someClass) NoisyFailAttribute() (string, error) {
	return "", errors.New("SomeOtherException")
}

// AttributeErrorAttribute fails like Django's attribute_error_attribute.
func (someClass) AttributeErrorAttribute() (string, error) {
	return "", errors.New("AttributeError")
}

// TypeErrorAttribute fails like Django's type_error_attribute.
func (someClass) TypeErrorAttribute() (string, error) { return "", errors.New("TypeError") }

// utf8Class is Django's UTF8Class, whose text is not ASCII.
type utf8Class struct{}

// String is the text of the value.
func (utf8Class) String() string { return "ŠĐĆŽćžšđ" }

// Go: the lookups use the names of the Go methods.
//
// Ported from Django: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax14
// Ported from Django: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax24
// Ported from Django: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax25
// Ported from Django: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_type_error_attribute
func TestFilterSyntaxLookupErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, wantErr string }{
		{"filter-syntax14", "1{{ var.Method4 }}2", "SomeOtherException"},
		{"filter-syntax24", "1{{ var.NoisyFailAttribute }}2", "SomeOtherException"},
		{"filter-syntax25", "{{ var.AttributeErrorAttribute }}", "AttributeError"},
		{"type_error_attribute", "{{ var.TypeErrorAttribute }}", "TypeError"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := memEngine(map[string]string{tc.name: tc.src}).Render(tc.name, map[string]any{"var": someClass{}})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("%s: got %q, %v; want an error with %q", tc.src, got, err, tc.wantErr)
			}
		})
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_filter_syntax.py::FilterSyntaxTests.test_filter_syntax18
func TestFilterSyntaxUTF8(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "filter-syntax18", src: "{{ var }}", ctx: map[string]any{"var": utf8Class{}}, want: "ŠĐĆŽćžšđ"},
	})
}

// Go: the template context is a copy of the caller's map, so the stored
// value is read back in the template instead of from the map.
//
// Ported from Django: tests/template_tests/syntax_tests/test_firstof.py::FirstOfTagTests.test_firstof15
// Ported from Django: tests/template_tests/syntax_tests/test_firstof.py::FirstOfTagTests.test_all_false_arguments_asvar
func TestFirstofAsVar(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "firstof15", src: "{% firstof a b c as myvar %}[{{ myvar }}]", ctx: map[string]any{"a": 0, "b": 2, "c": 3}, want: "[2]"},
		{name: "firstof16", src: "{% firstof a b c as myvar %}[{{ myvar }}]", ctx: map[string]any{"a": 0, "b": 0, "c": 0}, want: "[]"},
	})
}

// Ported from Django: tests/template_tests/syntax_tests/test_for.py::ForTagTests.test_for_tag_unpack10
// Ported from Django: tests/template_tests/syntax_tests/test_for.py::ForTagTests.test_for_tag_unpack11
// Ported from Django: tests/template_tests/syntax_tests/test_for.py::ForTagTests.test_for_tag_unpack12
// Ported from Django: tests/template_tests/syntax_tests/test_for.py::ForTagTests.test_for_tag_unpack14
func TestForTagUnpackCount(t *testing.T) {
	two := "{% for x,y in items %}{{ x }}:{{ y }}/{% endfor %}"
	three := "{% for x,y,z in items %}{{ x }}:{{ y }},{{ z }}/{% endfor %}"
	for _, tc := range []struct {
		name, src string
		items     []any
		wantErr   string
	}{
		{"for-tag-unpack10", two, []any{[]any{"one", 1, "carrot"}, []any{"two", 2, "orange"}}, "Need 2 values to unpack in for loop; got 3."},
		{"for-tag-unpack11", three, []any{[]any{"one", 1}, []any{"two", 2}}, "Need 3 values to unpack in for loop; got 2."},
		{"for-tag-unpack12", three, []any{[]any{"one", 1, "carrot"}, []any{"two", 2}}, "Need 3 values to unpack in for loop; got 2."},
		{"for-tag-unpack14", two, []any{1, 2}, "Need 2 values to unpack in for loop; got 1."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := memEngine(map[string]string{tc.name: tc.src}).Render(tc.name, map[string]any{"items": tc.items})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("%s: got %q, %v; want an error with %q", tc.src, got, err, tc.wantErr)
			}
		})
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_for.py::ForTagTests.test_forloop_length
func TestForloopLength(t *testing.T) {
	cases := make([]renderCase, 0, 6)
	for _, tc := range []struct {
		values []int
		want   string
	}{
		{[]int{1, 2, 3}, "333"},
		{[]int{1, 2, 3, 4, 5, 6}, "666666"},
		{[]int{}, ""},
	} {
		for name, src := range map[string]string{
			"forloop-length":          "{% for val in values %}{{ forloop.length }}{% endfor %}",
			"forloop-length-reversed": "{% for val in values reversed %}{{ forloop.length }}{% endfor %}",
		} {
			cases = append(cases, renderCase{name: fmt.Sprintf("%s/%d", name, len(tc.values)), src: src, ctx: map[string]any{"values": tc.values}, want: tc.want})
		}
	}
	runRenderCases(t, cases)
}

// shortcircuitObj is Django's TestObj of the if tag tests. IsBad fails the
// render when the template evaluates it.
type shortcircuitObj struct{}

// IsTrue returns true.
func (shortcircuitObj) IsTrue() bool { return true }

// IsFalse returns false.
func (shortcircuitObj) IsFalse() bool { return false }

// IsBad fails, as Django's is_bad raises ShouldNotExecuteException.
func (shortcircuitObj) IsBad() (bool, error) { return false, errors.New("ShouldNotExecuteException") }

// Ported from Django: tests/template_tests/syntax_tests/test_if.py::IfTagTests.test_if_tag_shortcircuit01
// Ported from Django: tests/template_tests/syntax_tests/test_if.py::IfTagTests.test_if_tag_shortcircuit02
func TestIfTagShortcircuit(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "if-tag-shortcircuit01", src: "{% if x.IsTrue or x.IsBad %}yes{% else %}no{% endif %}", ctx: map[string]any{"x": shortcircuitObj{}}, want: "yes"},
		{name: "if-tag-shortcircuit02", src: "{% if x.IsFalse and x.IsBad %}yes{% else %}no{% endif %}", ctx: map[string]any{"x": shortcircuitObj{}}, want: "no"},
	})
}

// Go: get_value is a Go func the template calls. On its third call it
// renders the same compiled template again, the counterpart of the other
// thread of Django's test.
//
// Ported from Django: tests/template_tests/syntax_tests/test_if_changed.py::IfChangedTests.test_ifchanged_concurrency
func TestIfchangedConcurrency(t *testing.T) {
	engine := memEngine(map[string]string{
		"t": "[0{% for x in foo %},{% with var=get_value %}{% ifchanged %}{{ var }}{% endifchanged %}{% endwith %}{% endfor %}]",
	})
	counter := func(values ...int) func() int {
		return func() int {
			v := values[0]
			values = values[1:]
			return v
		}
	}
	var inner string
	var innerErr error
	calls := 0
	getValue := func() int {
		calls++
		if calls == 3 {
			inner, innerErr = engine.Render("t", map[string]any{"foo": []int{0, 1, 2}, "get_value": counter(1, 2, 3)})
		}
		return calls
	}
	outer, err := engine.Render("t", map[string]any{"foo": []int{0, 1, 2}, "get_value": getValue})
	if err != nil || innerErr != nil {
		t.Fatalf("render: %v, %v", err, innerErr)
	}
	if inner != "[0,1,2,3]" {
		t.Errorf("second render = %q, want [0,1,2,3]", inner)
	}
	if outer != "[0,1,2,3]" {
		t.Errorf("first render = %q, want [0,1,2,3]", outer)
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_if_changed.py::IfChangedTests.test_ifchanged_render_once
// Ported from Django: tests/template_tests/syntax_tests/test_if_changed.py::IfChangedTests.test_include
// Ported from Django: tests/template_tests/syntax_tests/test_if_changed.py::IfChangedTests.test_include_state
func TestIfchangedRenderOnceAndInclude(t *testing.T) {
	include := "{% ifchanged %}{{ x }}{% endifchanged %}"
	vars := map[string]any{"vars": []int{1, 1, 2, 2, 3, 3}}
	for _, tc := range []struct {
		name string
		src  string
		ctx  map[string]any
		want string
	}{
		{"test_ifchanged_render_once", `{% ifchanged %}{% cycle "1st time" "2nd time" %}{% endifchanged %}`, nil, "1st time"},
		{"test_include", `{% for x in vars %}{% include "include" %}{% endfor %}`, vars, "123"},
		{"test_include_state", `{% for x in vars %}{% include "include" %}{% include "include" %}{% endfor %}`, vars, "112233"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := templates.New(templates.MapSource("locmem", map[string]string{"template": tc.src, "include": include}))
			got, err := engine.Render("template", tc.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", tc.src, got, tc.want)
			}
		})
	}
}

// badTagLibrary is Django's bad_tag library: a tag that fails to compile
// and a simple tag that fails to render.
func badTagLibrary() *templates.Library {
	lib := templates.NewLibrary()
	lib.Tag("badtag", func(*templates.TagParser) (templates.TagFunc, error) {
		return nil, errors.New("I am a bad tag")
	})
	lib.SimpleTag("badsimpletag", templates.Signature{}, func(*templates.TagContext, *templates.Args) (any, error) {
		return nil, errors.New("I am a bad simpletag")
	})
	return lib
}

// Ported from Django: tests/template_tests/syntax_tests/test_include.py::IncludeTagTests.test_include_fail1
// Ported from Django: tests/template_tests/syntax_tests/test_include.py::IncludeTagTests.test_include_error07
// Ported from Django: tests/template_tests/syntax_tests/test_include.py::IncludeTagTests.test_include_error09
func TestIncludeBadTag(t *testing.T) {
	t.Cleanup(templates.Register(badTagLibrary()))
	engine := memEngine(map[string]string{
		"include-fail1":   "{% load bad_tag %}{% badtag %}",
		"include-error07": `{% include "include-fail1" %}`,
		"include-error09": "{% include failed_include %}",
	})
	for _, name := range []string{"include-fail1", "include-error07", "include-error09"} {
		got, err := engine.Render(name, map[string]any{"failed_include": "include-fail1"})
		if err == nil || !strings.Contains(err.Error(), "I am a bad tag") {
			t.Errorf("%s: got %q, %v; want the error of the bad tag", name, got, err)
		}
	}
}

// Go: Django checks template_debug with a debug engine only; the engine
// gives it for every error, see templates.TemplateDebug.
//
// Ported from Django: tests/template_tests/syntax_tests/test_partials.py::PartialTagTests.test_partial_runtime_error_exception_info
func TestPartialRuntimeErrorInfo(t *testing.T) {
	t.Cleanup(templates.Register(badTagLibrary()))
	name := "partial_with_runtime_error"
	engine := partialEngine(map[string]string{
		name: "<h1>Title</h1>\n{% load bad_tag %}\n{% partialdef runtime_error_partial %}\n" +
			"    <p>This will raise an error:</p>\n    {% badsimpletag %}\n{% endpartialdef %}\n{% partial runtime_error_partial %}\n",
	})
	_, err := engine.Render(name, nil)
	if err == nil {
		t.Fatal("the template rendered, want the error of badsimpletag")
	}
	for _, want := range []string{"bad simpletag", "Line 5", name} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to contain %q", err, want)
		}
	}
	info, ok := templates.TemplateDebug(err)
	if !ok {
		t.Fatalf("TemplateDebug(%v) found no info", err)
	}
	if !strings.Contains(info.During, "badsimpletag") || info.Line != 5 || info.Name != name || !strings.Contains(info.Message, "bad simpletag") {
		t.Errorf("TemplateDebug = %+v, want the tag badsimpletag on line 5 of %s and the message of the tag", *info, name)
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr01
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr02
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr03
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr04
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr04_2
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr05
// Ported from Django: tests/template_tests/syntax_tests/test_invalid_string.py::InvalidStringTests.test_invalidstr06
func TestInvalidString(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "invalidstr01", src: `{{ var|default:"Foo" }}`, want: "Foo"},
		{
			name: "invalidstr02", src: `{{ var|default_if_none:"Foo" }}`, want: "",
			skip: "a missing variable is nil in djangogo, so default_if_none replaces it; Django passes string_if_invalid on",
		},
		{name: "invalidstr03", src: "{% for v in var %}({{ v }}){% endfor %}", want: ""},
		{name: "invalidstr04", src: "{% if var %}Yes{% else %}No{% endif %}", want: "No"},
		{name: "invalidstr04_2", src: `{% if var|default:"Foo" %}Yes{% else %}No{% endif %}`, want: "Yes"},
		{name: "invalidstr05", src: "{{ var }}", want: ""},
		{name: "invalidstr06", src: "{{ var.prop }}", want: ""},
	})
}

// Ported from Django: tests/template_tests/syntax_tests/test_list_index.py::ListIndexTests.test_list_index06
// Ported from Django: tests/template_tests/syntax_tests/test_list_index.py::ListIndexTests.test_list_index07
func TestListIndexIntKeys(t *testing.T) {
	skip := `{{ var.1 }} does not look up the map key 1, see fidelity/divergences.md`
	runRenderCases(t, []renderCase{
		{name: "list-index06", src: "{{ var.1 }}", ctx: map[string]any{"var": map[int]string{1: "hello"}}, want: "hello", skip: skip},
		{name: "list-index07", src: "{{ var.1 }}", ctx: map[string]any{"var": map[any]string{"1": "hello", 1: "world"}}, want: "hello", skip: skip},
	})
}

// echoLibrary holds the tags of Django's testtags and subpackage.echo
// libraries: echo and other_echo print their words, echo2 its argument.
func echoLibrary() *templates.Library {
	lib := templates.NewLibrary()
	echo := func(p *templates.TagParser) (templates.TagFunc, error) {
		var words []string
		for p.Remaining() > 0 {
			if name, ok := p.Name(); ok {
				words = append(words, name)
			} else if p.Word("and") {
				words = append(words, "and")
			} else {
				return nil, p.Errorf("'%s' takes words only", p.TagName())
			}
		}
		out := strings.Join(words, " ")
		return func(*templates.TagContext) (string, error) { return out, nil }, nil
	}
	lib.Tag("echo", echo)
	lib.Tag("other_echo", echo)
	lib.SimpleTag("echo2", templates.Signature{Params: []string{"arg"}}, func(_ *templates.TagContext, a *templates.Args) (any, error) {
		return a.Get("arg"), nil
	})
	return lib
}

// Go: {% load %} has no effect; the tags are registered for the test.
//
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load01
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load02
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load03
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load04
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load05
// Ported from Django: tests/template_tests/syntax_tests/test_load.py::LoadTagTests.test_load06
func TestLoadTag(t *testing.T) {
	t.Cleanup(templates.Register(echoLibrary()))
	runRenderCases(t, []renderCase{
		{name: "load01", src: `{% load testtags subpackage.echo %}{% echo test %} {% echo2 "test" %}`, want: "test test"},
		{name: "load02", src: `{% load subpackage.echo %}{% echo2 "test" %}`, want: "test"},
		{name: "load03", src: "{% load echo from testtags %}{% echo this that theother %}", want: "this that theother"},
		{
			name: "load04",
			src:  "{% load echo other_echo from testtags %}{% echo this that theother %} {% other_echo and another thing %}",
			want: "this that theother and another thing",
		},
		{
			name: "load05", src: "{% load echo upper from testtags %}{% echo this that theother %} {{ statement|upper }}",
			ctx: map[string]any{"statement": "not shouting"}, want: "this that theother NOT SHOUTING",
		},
		{name: "load06", src: `{% load echo2 from subpackage.echo %}{% echo2 "test" %}`, want: "test"},
	})
}

// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem1
// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem_default
// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem_syntax
func TestLoremTag(t *testing.T) {
	commonP := "Lorem ipsum dolor sit amet, consectetur adipisicing elit, sed do eiusmod " +
		"tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim " +
		"veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea " +
		"commodo consequat. Duis aute irure dolor in reprehenderit in voluptate " +
		"velit esse cillum dolore eu fugiat nulla pariatur. Excepteur sint " +
		"occaecat cupidatat non proident, sunt in culpa qui officia deserunt " +
		"mollit anim id est laborum."
	runRenderCases(t, []renderCase{
		{name: "lorem1", src: "{% lorem 3 w %}", want: "lorem ipsum dolor"},
		{name: "lorem_default", src: "{% lorem %}", want: commonP},
		{name: "lorem_syntax_error", src: "{% lorem 1 2 3 4 %}", wantErr: true},
	})
	_, err := templates.New().RenderString("{% lorem 1 2 3 4 %}", nil)
	if err == nil || !strings.Contains(err.Error(), "Incorrect format for 'lorem' tag") {
		t.Errorf("lorem 1 2 3 4: error = %v, want Django's message", err)
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem_random
func TestLoremRandom(t *testing.T) {
	got, err := templates.New().RenderString("{% lorem 3 w random %}", nil)
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Split(got, " ")
	if len(words) != 3 {
		t.Fatalf("lorem 3 w random = %q, want 3 words", got)
	}
	for _, w := range words {
		if w == "" || strings.ToLower(w) != w {
			t.Errorf("word %q is not a lowercase lorem ipsum word", w)
		}
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem_multiple_paragraphs
// Ported from Django: tests/template_tests/syntax_tests/test_lorem.py::LoremTagTests.test_lorem_incorrect_count
func TestLoremParagraphs(t *testing.T) {
	for src, want := range map[string]int{"{% lorem 2 p %}": 2, "{% lorem two p %}": 1} {
		got, err := templates.New().RenderString(src, nil)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if n := strings.Count(got, "<p>"); n != want {
			t.Errorf("%s gave %d paragraphs, want %d: %q", src, n, want, got)
		}
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_now.py::NowTagTests.test_now02
// Ported from Django: tests/template_tests/syntax_tests/test_now.py::NowTagTests.test_now04
func TestNowTagDateFormat(t *testing.T) {
	// DATE_FORMAT is "N j, Y": the month in Associated Press style.
	apMonths := []string{"Jan.", "Feb.", "March", "April", "May", "June", "July", "Aug.", "Sept.", "Oct.", "Nov.", "Dec."}
	now := time.Now().In(timezone.Default())
	want := fmt.Sprintf("%s %d, %d", apMonths[now.Month()-1], now.Day(), now.Year())
	runRenderCases(t, []renderCase{
		{name: "now02", src: `{% now "DATE_FORMAT" %}`, want: want},
		{name: "now04", src: "{% now 'DATE_FORMAT' %}", want: want},
	})
}

// Go: a Django QueryDict that holds None has no url.Values counterpart; a
// map holds the None values.
//
// Ported from Django: tests/template_tests/syntax_tests/test_querystring.py::QueryStringTagTests.test_querystring_multiple_lists
// Ported from Django: tests/template_tests/syntax_tests/test_querystring.py::QueryStringTagTests.test_querystring_lists_with_replacement
// Ported from Django: tests/template_tests/syntax_tests/test_querystring.py::QueryStringTagTests.test_querystring_remove_querydict
// Ported from Django: tests/template_tests/syntax_tests/test_querystring.py::QueryStringTagTests.test_querystring_remove_querydict_many
func TestQuerystringLists(t *testing.T) {
	fixed := []querystringCase{
		{name: "test_querystring_multiple_lists", src: "{% querystring %}", target: "/?x=y&x=z&a=b&a=c", want: "?x=y&amp;x=z&amp;a=b&amp;a=c"},
		{name: "test_querystring_lists_with_replacement", src: "{% querystring a=1 %}", target: "/?x=y&x=z&a=b&a=c", want: "?x=y&amp;x=z&amp;a=1"},
		{
			name: "test_querystring_remove_querydict", src: "{% querystring request my_query_dict %}",
			ctx: map[string]any{"request": url.Values{"x": {"1"}}, "my_query_dict": map[string]any{"x": nil}}, want: "?",
		},
	}
	cases := make([]querystringCase, 0, len(fixed)+3)
	cases = append(cases, fixed...)
	for i, qd := range []map[string]any{{"test": nil}, {"test": []any{nil, nil}}, {"test": []any{}}} {
		cases = append(cases, querystringCase{
			name: "test_querystring_remove_querydict_many/" + strconv.Itoa(i), src: "{% querystring request my_query_dict %}",
			ctx:  map[string]any{"request": url.Values{"test": {"value1", "value2"}, "a": {"1", "2"}}, "my_query_dict": qd},
			want: "?a=1&amp;a=2",
		})
	}
	runQuerystringCases(t, cases)
}

// Ported from Django: tests/template_tests/syntax_tests/test_simple_tag.py::SimpleTagTests.test_simpletag_renamed01
// Ported from Django: tests/template_tests/syntax_tests/test_simple_tag.py::SimpleTagTests.test_simpletag_renamed02
// Ported from Django: tests/template_tests/syntax_tests/test_simple_tag.py::SimpleTagTests.test_simpletag_renamed03
func TestSimpleTagRenamed(t *testing.T) {
	lib := templates.NewLibrary()
	minus := func(by int) templates.SimpleTagFunc {
		return func(_ *templates.TagContext, a *templates.Args) (any, error) {
			n, err := strconv.Atoi(fmt.Sprint(a.Get("value")))
			if err != nil {
				return nil, err
			}
			return n - by, nil
		}
	}
	// Go: a tag is registered under the name the template uses, which is
	// what Django's name= argument sets.
	lib.SimpleTag("minusone", templates.Signature{Params: []string{"value"}}, minus(1))
	lib.SimpleTag("minustwo", templates.Signature{Params: []string{"value"}}, minus(2))
	t.Cleanup(templates.Register(lib))
	runRenderCases(t, []renderCase{
		{name: "simpletag-renamed01", src: "{% load custom %}{% minusone 7 %}", want: "6"},
		{name: "simpletag-renamed02", src: "{% load custom %}{% minustwo 7 %}", want: "5"},
		{name: "simpletag-renamed03", src: "{% load custom %}{% minustwo_overridden_name 7 %}", wantErr: true},
	})
}

// Go: STATIC_URL and MEDIA_URL are StaticBase and MediaBase, "/static/" and
// "/media/" here as Django's "static/" and "media/" under the script prefix.
//
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_prefixtag01
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_prefixtag02
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_prefixtag03
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_prefixtag04
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_statictag01
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_statictag02
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_statictag03
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_statictag04
// Ported from Django: tests/template_tests/syntax_tests/test_static.py::StaticTagTests.test_static_quotes_urls
func TestStaticPrefixTags(t *testing.T) {
	prevStatic, prevMedia := templates.StaticBase, templates.MediaBase
	templates.StaticBase, templates.MediaBase = "/static/", "/media/"
	t.Cleanup(func() { templates.StaticBase, templates.MediaBase = prevStatic, prevMedia })
	css := map[string]any{"base_css": "admin/base.css"}
	runRenderCases(t, []renderCase{
		{name: "static-prefixtag01", src: "{% load static %}{% get_static_prefix %}", want: "/static/"},
		{name: "static-prefixtag02", src: "{% load static %}{% get_static_prefix as static_prefix %}{{ static_prefix }}", want: "/static/"},
		{name: "static-prefixtag03", src: "{% load static %}{% get_media_prefix %}", want: "/media/"},
		{name: "static-prefixtag04", src: "{% load static %}{% get_media_prefix as media_prefix %}{{ media_prefix }}", want: "/media/"},
		{name: "static-statictag01", src: `{% load static %}{% static "admin/base.css" %}`, want: "/static/admin/base.css"},
		{name: "static-statictag02", src: "{% load static %}{% static base_css %}", ctx: css, want: "/static/admin/base.css"},
		{name: "static-statictag03", src: `{% load static %}{% static "admin/base.css" as foo %}{{ foo }}`, want: "/static/admin/base.css"},
		{name: "static-statictag04", src: "{% load static %}{% static base_css as foo %}{{ foo }}", ctx: css, want: "/static/admin/base.css"},
		{name: "static-statictag05", src: `{% load static %}{% static "special?chars&quoted.html" %}`, want: "/static/special%3Fchars%26quoted.html"},
	})
	_, err := templates.New().RenderString("{% get_media_prefix ad media_prefix %}{{ media_prefix }}", nil)
	if err == nil || !strings.Contains(err.Error(), "First argument in 'get_media_prefix' must be 'as'") {
		t.Errorf("get_media_prefix ad: error = %v, want Django's message", err)
	}
}

// Ported from Django: tests/template_tests/syntax_tests/test_width_ratio.py::WidthRatioTagTests.test_widthratio20
// Ported from Django: tests/template_tests/syntax_tests/test_width_ratio.py::WidthRatioTagTests.test_widthratio21
func TestWidthratioInfinity(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "widthratio20", src: "{% widthratio a b 100 %}", ctx: map[string]any{"a": math.Inf(1), "b": math.Inf(1)}, want: ""},
		{name: "widthratio21", src: "{% widthratio a b 100 %}", ctx: map[string]any{"a": math.Inf(1), "b": 2}, want: ""},
	})
}
