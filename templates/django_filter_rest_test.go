package templates_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
)

// unsafeClass is Django's UnsafeClass of template_tests/utils.py: its text
// holds markup that a template escapes.
type unsafeClass struct{}

// String is the text of the value.
func (unsafeClass) String() string { return "you & me" }

// safeClass is Django's SafeClass, whose __str__ returns a SafeString: a
// value that renders itself as HTML is the Go counterpart.
type safeClass struct{}

// HTML is the markup of the value, printed as is.
func (safeClass) HTML() string { return "you &gt; me" }

// plainObject stands for Python's object(), a value no filter can work on.
type plainObject struct{}

// String is the text the template prints for the value.
func (plainObject) String() string { return "obj" }

// Ported from Django: tests/template_tests/filter_tests/test_add.py::AddTests.test_add07
func TestAddDateTimedelta(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "add07", src: "{{ d|add:t }}", ctx: map[string]any{"d": orm.NewDate(2000, time.January, 1), "t": 10 * 24 * time.Hour}, want: "Jan. 11, 2000"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_add.py::AddTests.test_add08: Go has no lazy translated string.
// No Go counterpart: tests/template_tests/filter_tests/test_add.py::AddTests.test_add09: Go has no lazy translated string.

// Ported from Django: tests/template_tests/filter_tests/test_addslashes.py::FunctionTests.test_quotes
// Go: autoescape is off, as the Python function returns the text unescaped.
func TestAddslashesQuotes(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_quotes", src: "{% autoescape off %}{{ a|addslashes }}{% endautoescape %}", ctx: map[string]any{"a": `"double quotes" and 'single quotes'`}, want: `\"double quotes\" and \'single quotes\'`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_autoescape.py::AutoescapeStringfilterTests.test_autoescape_stringfilter01
// Ported from Django: tests/template_tests/filter_tests/test_autoescape.py::AutoescapeStringfilterTests.test_autoescape_stringfilter02
// Ported from Django: tests/template_tests/filter_tests/test_autoescape.py::AutoescapeStringfilterTests.test_autoescape_stringfilter03
// Ported from Django: tests/template_tests/filter_tests/test_autoescape.py::AutoescapeStringfilterTests.test_autoescape_stringfilter04
// Go: SafeClass is a value with an HTML method, the counterpart of a
// __str__ that returns a SafeString.
func TestAutoescapeStringfilter(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "autoescape-stringfilter01", src: "{{ unsafe|capfirst }}", ctx: map[string]any{"unsafe": unsafeClass{}}, want: "You &amp; me"},
		{name: "autoescape-stringfilter02", src: "{% autoescape off %}{{ unsafe|capfirst }}{% endautoescape %}", ctx: map[string]any{"unsafe": unsafeClass{}}, want: "You & me"},
		{name: "autoescape-stringfilter03", src: "{{ safe|capfirst }}", ctx: map[string]any{"safe": safeClass{}}, want: "You &gt; me"},
		{name: "autoescape-stringfilter04", src: "{% autoescape off %}{{ safe|capfirst }}{% endautoescape %}", ctx: map[string]any{"safe": safeClass{}}, want: "You &gt; me"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_center.py::FunctionTests.test_widths
func TestCenterWidths(t *testing.T) {
	value := "something"
	var cases []renderCase
	for i := -1; i <= len(value); i++ {
		cases = append(cases, renderCase{name: fmt.Sprintf("test_widths_%d", i), src: "{{ a|center:b }}", ctx: map[string]any{"a": value, "b": i}, want: value})
	}
	runRenderCases(t, cases)
}

// Ported from Django: tests/template_tests/filter_tests/test_date.py::DateTests.test_date_lazy
// Go: the time of day is an orm.Time and _() marks a literal without a
// translation catalog.
func TestDateLazy(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "datelazy", src: `{{ t|date:_("H:i") }}`, ctx: map[string]any{"t": orm.NewTime(0, 0, 0, 0)}, want: "00:00"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_date.py::DateTests.test_date02_l10n: the date formats are not localized.

// No Go counterpart: tests/template_tests/filter_tests/test_dictsort.py::User.test_property: a property of the test's User class, not a test.
// No Go counterpart: tests/template_tests/filter_tests/test_dictsort.py::User.test_method: a method of the test's User class, not a test.

// Ported from Django: tests/template_tests/filter_tests/test_dictsort.py::FunctionTests.test_property_resolver
// Go: _property_resolver is private; each lookup runs through dictsort on a
// list of one element, which gives the element back when the lookup works
// and "" when it fails. The rows of the object with attributes and the
// method are Python-only and left out. "a.b4.0" indexes the list here,
// where Python's getattr fails, and "a.b1.c.0" stands for "a.b2.password.0".
func TestDictsortPropertyResolver(t *testing.T) {
	dictData := func() map[string]any {
		return map[string]any{"a": map[string]any{
			"b1": map[string]any{"c": "result1"},
			"b3": map[string]any{"0": "result2"},
			"b4": []any{0, 1, 2},
		}}
	}
	ok := []struct{ name, arg string }{{"a.b1.c", "a.b1.c"}, {"a.b3.0", "a.b3.0"}}
	cases := make([]renderCase, 0, len(ok)+5)
	for _, tc := range ok {
		cases = append(cases, renderCase{name: "ok_" + tc.name, src: "{{ data|dictsort:arg|length }}", ctx: map[string]any{"data": []any{dictData()}, "arg": tc.arg}, want: "1"})
	}
	cases = append(cases, renderCase{name: "ok_index", src: "{% for x in data|dictsort:0 %}{{ x.0 }}{% endfor %}", ctx: map[string]any{"data": []any{[]any{"a"}}}, want: "a"})
	for _, arg := range []string{"a.b1.d", "a.b2._private", "a.b1.c.0"} {
		cases = append(cases, renderCase{name: "fail_" + arg, src: "{{ data|dictsort:arg|length }}", ctx: map[string]any{"data": []any{dictData()}, "arg": arg}, want: "0"})
	}
	cases = append(cases, renderCase{name: "fail_out_of_range", src: "{{ data|dictsort:4|length }}", ctx: map[string]any{"data": []any{[]any{"a", "b", "c"}}}, want: "0"})
	runRenderCases(t, cases)
}

// Ported from Django: tests/template_tests/filter_tests/test_dictsort.py::FunctionTests.test_sort
// Ported from Django: tests/template_tests/filter_tests/test_dictsort.py::FunctionTests.test_dictsort_complex_sorting_key
// Ported from Django: tests/template_tests/filter_tests/test_dictsort.py::FunctionTests.test_sort_list_of_tuples
// Ported from Django: tests/template_tests/filter_tests/test_dictsort.py::FunctionTests.test_sort_list_of_tuple_like_dicts
// Go: a tuple is a slice.
func TestDictsortSort(t *testing.T) {
	people := []any{
		map[string]any{"age": 23, "name": "Barbara-Ann"},
		map[string]any{"age": 63, "name": "Ra Ra Rasputin"},
		map[string]any{"name": "Jonny B Goode", "age": 18},
	}
	foos := []any{
		map[string]any{"foo": map[string]any{"bar": 1, "baz": "c"}},
		map[string]any{"foo": map[string]any{"bar": 2, "baz": "b"}},
		map[string]any{"foo": map[string]any{"bar": 3, "baz": "a"}},
	}
	tuples := []any{[]any{"a", "42"}, []any{"c", "string"}, []any{"b", "foo"}}
	tupleDicts := []any{
		map[string]any{"0": "a", "1": "42"},
		map[string]any{"0": "c", "1": "string"},
		map[string]any{"0": "b", "1": "foo"},
	}
	runRenderCases(t, []renderCase{
		{name: "test_sort", src: `{% for d in a|dictsort:"age" %}{{ d.age }}:{{ d.name }};{% endfor %}`, ctx: map[string]any{"a": people}, want: "18:Jonny B Goode;23:Barbara-Ann;63:Ra Ra Rasputin;"},
		{name: "test_dictsort_complex_sorting_key", src: `{% for d in a|dictsort:"foo.baz" %}{{ d.foo.bar }}{% endfor %}`, ctx: map[string]any{"a": foos}, want: "321"},
		{name: "test_sort_list_of_tuples", src: `{% for d in a|dictsort:0 %}{{ d.0 }}{{ d.1 }};{% endfor %}`, ctx: map[string]any{"a": tuples}, want: "a42;bfoo;cstring;"},
		{name: "test_sort_list_of_tuple_like_dicts", src: `{% for d in a|dictsort:"0" %}{% for k, v in d.items %}{{ k }}={{ v }},{% endfor %};{% endfor %}`, ctx: map[string]any{"a": tupleDicts}, want: "0=a,1=42,;0=b,1=foo,;0=c,1=string,;"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_dictsortreversed.py::FunctionTests.test_sort
// Ported from Django: tests/template_tests/filter_tests/test_dictsortreversed.py::FunctionTests.test_sort_list_of_tuples
// Ported from Django: tests/template_tests/filter_tests/test_dictsortreversed.py::FunctionTests.test_sort_list_of_tuple_like_dicts
// Go: a tuple is a slice.
func TestDictsortreversedSort(t *testing.T) {
	people := []any{
		map[string]any{"age": 23, "name": "Barbara-Ann"},
		map[string]any{"age": 63, "name": "Ra Ra Rasputin"},
		map[string]any{"name": "Jonny B Goode", "age": 18},
	}
	tuples := []any{[]any{"a", "42"}, []any{"c", "string"}, []any{"b", "foo"}}
	tupleDicts := []any{
		map[string]any{"0": "a", "1": "42"},
		map[string]any{"0": "c", "1": "string"},
		map[string]any{"0": "b", "1": "foo"},
	}
	runRenderCases(t, []renderCase{
		{name: "test_sort", src: `{% for d in a|dictsortreversed:"age" %}{{ d.age }}:{{ d.name }};{% endfor %}`, ctx: map[string]any{"a": people}, want: "63:Ra Ra Rasputin;23:Barbara-Ann;18:Jonny B Goode;"},
		{name: "test_sort_list_of_tuples", src: `{% for d in a|dictsortreversed:0 %}{{ d.0 }}{{ d.1 }};{% endfor %}`, ctx: map[string]any{"a": tuples}, want: "cstring;bfoo;a42;"},
		{name: "test_sort_list_of_tuple_like_dicts", src: `{% for d in a|dictsortreversed:"0" %}{% for k, v in d.items %}{{ k }}={{ v }},{% endfor %};{% endfor %}`, ctx: map[string]any{"a": tupleDicts}, want: "0=c,1=string,;0=b,1=foo,;0=a,1=42,;"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_divisibleby.py::FunctionTests.test_true
// Ported from Django: tests/template_tests/filter_tests/test_divisibleby.py::FunctionTests.test_false
func TestDivisiblebyFunction(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_true", src: "{{ a|divisibleby:b }}", ctx: map[string]any{"a": 4, "b": 2}, want: "True"},
		{name: "test_false", src: "{{ a|divisibleby:b }}", ctx: map[string]any{"a": 4, "b": 3}, want: "False"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_escape.py::EscapeTests.test_escape_lazy_string: Go has no lazy string.

// Ported from Django: tests/template_tests/filter_tests/test_escapejs.py::FunctionTests.test_quotes
// Ported from Django: tests/template_tests/filter_tests/test_escapejs.py::FunctionTests.test_script
func TestEscapejsQuotesScript(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_quotes", src: "{{ a|escapejs }}", ctx: map[string]any{"a": `"double quotes" and 'single quotes'`}, want: `\u0022double quotes\u0022 and \u0027single quotes\u0027`},
		{name: "test_script", src: "{{ a|escapejs }}", ctx: map[string]any{"a": `<script>and this</script>`}, want: `\u003Cscript\u003Eand this\u003C/script\u003E`},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_escapejs.py::FunctionTests.test_lazy_string: Go has no lazy string.

// Ported from Django: tests/template_tests/filter_tests/test_filesizeformat.py::FunctionTests.test_formats
// Ported from Django: tests/template_tests/filter_tests/test_filesizeformat.py::FunctionTests.test_negative_numbers
// Go: complex(1, -1) is a complex128.
func TestFilesizeformatFormats(t *testing.T) {
	const nb = " "
	rows := []struct {
		value any
		want  string
	}{
		{0, "0" + nb + "bytes"},
		{1, "1" + nb + "byte"},
		{1023, "1023" + nb + "bytes"},
		{1024, "1.0" + nb + "KB"},
		{10 * 1024, "10.0" + nb + "KB"},
		{1024*1024 - 1, "1024.0" + nb + "KB"},
		{1024 * 1024, "1.0" + nb + "MB"},
		{1024 * 1024 * 50, "50.0" + nb + "MB"},
		{1024*1024*1024 - 1, "1024.0" + nb + "MB"},
		{1024 * 1024 * 1024, "1.0" + nb + "GB"},
		{1024 * 1024 * 1024 * 1024, "1.0" + nb + "TB"},
		{1024 * 1024 * 1024 * 1024 * 1024, "1.0" + nb + "PB"},
		{1024 * 1024 * 1024 * 1024 * 1024 * 2000, "2000.0" + nb + "PB"},
		{complex(1, -1), "0" + nb + "bytes"},
		{"", "0" + nb + "bytes"},
		{"α", "0" + nb + "bytes"},
		{-1, "-1" + nb + "byte"},
		{-100, "-100" + nb + "bytes"},
		{-1024 * 1024 * 50, "-50.0" + nb + "MB"},
	}
	cases := make([]renderCase, 0, len(rows))
	for i, row := range rows {
		cases = append(cases, renderCase{name: fmt.Sprintf("row_%d", i), src: "{{ a|filesizeformat }}", ctx: map[string]any{"a": row.value}, want: row.want})
	}
	runRenderCases(t, cases)
}

// No Go counterpart: tests/template_tests/filter_tests/test_filesizeformat.py::FunctionTests.test_localized_formats: the units are not translated and the numbers not localized.

// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_invalid_inputs
// Go: object() is a struct value.
func TestFloatformatInvalidInputs(t *testing.T) {
	values := []any{
		nil,
		[]any{},
		map[string]any{},
		plainObject{},
		"abc123", "123abc", "foo", "error", "¿Cómo esta usted?",
		"1e", "1e+", "1e-",
		"e400", "e+400", "e-400",
		"1e^2", "1e2e3", "1e2a", "1e2.0", "1e2,0",
		"1e.2", "1e2.",
		"1+e2", "1e2+",
	}
	cases := make([]renderCase, 0, 2*len(values))
	for i, v := range values {
		name := fmt.Sprintf("value_%d", i)
		cases = append(cases,
			renderCase{name: name, src: "[{{ a|floatformat }}]", ctx: map[string]any{"a": v}, want: "[]"},
			renderCase{name: name + "bar", src: `[{{ a|floatformat:"bar" }}]`, ctx: map[string]any{"a": v}, want: "[]"},
		)
	}
	runRenderCases(t, cases)
}

// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_force_grouping
// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_unlocalize
// Go: there is one locale, English, so the German rows and the custom
// THOUSAND_SEPARATOR are left out; the "u" suffix is accepted and changes
// nothing.
func TestFloatformatGroupingUnlocalize(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "g", src: `{{ a|floatformat:"g" }}`, ctx: map[string]any{"a": 10000}, want: "10,000"},
		{name: "1g", src: `{{ a|floatformat:"1g" }}`, ctx: map[string]any{"a": 66666.666}, want: "66,666.7"},
		{name: "g2", src: `{{ a|floatformat:"g2" }}`, ctx: map[string]any{"a": 10000}, want: "10000"},
		{name: "2u", src: `{{ a|floatformat:"2u" }}`, ctx: map[string]any{"a": 66666.666}, want: "66666.67"},
		{name: "2gu", src: `{{ a|floatformat:"2gu" }}`, ctx: map[string]any{"a": 66666.666}, want: "66,666.67"},
		{name: "2ug", src: `{{ a|floatformat:"2ug" }}`, ctx: map[string]any{"a": 66666.666}, want: "66,666.67"},
		{name: "u2", src: `{{ a|floatformat:"u2" }}`, ctx: map[string]any{"a": 66666.666}, want: "66666.666"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_negative_zero_values
// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_too_many_digits_to_render
// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_too_many_digits_to_render_very_long
// Ported from Django: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_low_decimal_precision
// Go: there is no decimal context to lower; the rows check the same values.
func TestFloatformatEdgeValues(t *testing.T) {
	long := "1" + strings.Repeat("0", 1_000_000)
	runRenderCases(t, []renderCase{
		{name: "negzero_1", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": -0.01, "b": -1}, want: "0.0"},
		{name: "negzero_2", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": -0.001, "b": 2}, want: "0.00"},
		{name: "negzero_3", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": -0.499, "b": 0}, want: "0"},
		{name: "toomany_1", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "1e200"}, want: "1e200"},
		{name: "toomany_2", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "1E200"}, want: "1E200"},
		{name: "toomany_3", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "1E10000000000000000"}, want: "1E10000000000000000"},
		{name: "toomany_4", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "-1E10000000000000000"}, want: "-1E10000000000000000"},
		{name: "toomany_5", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "1e10000000000000000"}, want: "1e10000000000000000"},
		{name: "toomany_6", src: "{{ a|floatformat }}", ctx: map[string]any{"a": "-1e10000000000000000"}, want: "-1e10000000000000000"},
		{name: "very_long", src: "{{ a|floatformat }}", ctx: map[string]any{"a": long}, want: long},
		{name: "lowprec_1", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": 1.2345, "b": 2}, want: "1.23"},
		{name: "lowprec_2", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": 15.2042, "b": -3}, want: "15.204"},
		{name: "lowprec_3", src: `{{ a|floatformat:"2" }}`, ctx: map[string]any{"a": 1.2345}, want: "1.23"},
		{name: "lowprec_4", src: `{{ a|floatformat:"-3" }}`, ctx: map[string]any{"a": 15.2042}, want: "15.204"},
		{name: "lowprec_5", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": orm.MustDecimal("1.2345"), "b": 2}, want: "1.23"},
		{name: "lowprec_6", src: "{{ a|floatformat:b }}", ctx: map[string]any{"a": orm.MustDecimal("15.2042"), "b": -3}, want: "15.204"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_floatformat.py::FunctionTests.test_float_dunder_method: Go has no __float__ protocol.

// Ported from Django: tests/template_tests/filter_tests/test_force_escape.py::FunctionTests.test_escape
// Ported from Django: tests/template_tests/filter_tests/test_force_escape.py::FunctionTests.test_unicode
// Go: the result is safe, so autoescape does not escape it again.
func TestForceEscapeFunction(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_escape", src: "{{ a|force_escape }}", ctx: map[string]any{"a": "<some html & special characters > here"}, want: "&lt;some html &amp; special characters &gt; here"},
		{name: "test_unicode", src: "{{ a|force_escape }}", ctx: map[string]any{"a": "<some html & special characters > here ĐÅ€£"}, want: "&lt;some html &amp; special characters &gt; here ĐÅ€£"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_iriencode.py::FunctionTests.test_urlencoded
func TestIriencodeURLEncoded(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_urlencoded", src: "{{ a|urlencode|iriencode }}", ctx: map[string]any{"a": "françois & jill"}, want: "fran%C3%A7ois%20%26%20jill"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_join.py::JoinTests.test_join_autoescape_off
// Ported from Django: tests/template_tests/filter_tests/test_join.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_join.py::FunctionTests.test_autoescape_off
// Ported from Django: tests/template_tests/filter_tests/test_join.py::FunctionTests.test_noniterable_arg
// Ported from Django: tests/template_tests/filter_tests/test_join.py::FunctionTests.test_noniterable_arg_autoescape_off
// Go: the autoescape argument of the Python function is the autoescape
// setting of the template.
func TestJoinAutoescape(t *testing.T) {
	list := []any{"<a>", "<img>", "</a>"}
	runRenderCases(t, []renderCase{
		{name: "join_autoescape_off", src: "{% autoescape off %}{{ var_list|join:var_joiner }}{% endautoescape %}", ctx: map[string]any{"var_list": []any{"<p>Hello World!</p>", "beta & me", "<script>Hi!</script>"}, "var_joiner": "<br/>"}, want: "<p>Hello World!</p><br/>beta & me<br/><script>Hi!</script>"},
		{name: "test_autoescape", src: "{{ a|join:b }}", ctx: map[string]any{"a": list, "b": "<br>"}, want: "&lt;a&gt;&lt;br&gt;&lt;img&gt;&lt;br&gt;&lt;/a&gt;"},
		{name: "test_autoescape_off", src: "{% autoescape off %}{{ a|join:b }}{% endautoescape %}", ctx: map[string]any{"a": list, "b": "<br>"}, want: "<a><br><img><br></a>"},
		{name: "test_noniterable_arg", src: "{{ a|join:b }}", ctx: map[string]any{"a": plainObject{}, "b": "<br>"}, want: "obj"},
		{name: "test_noniterable_arg_autoescape_off", src: "{% autoescape off %}{{ a|join:b }}{% endautoescape %}", ctx: map[string]any{"a": plainObject{}, "b": "<br>"}, want: "obj"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_line
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_newline
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_carriage
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_carriage_newline
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_non_string_input
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_autoescape_off
// Ported from Django: tests/template_tests/filter_tests/test_linebreaks.py::FunctionTests.test_lazy_string_input
// Go: the lazy string of test_lazy_string_input is a plain string.
func TestLinebreaksFunction(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_line", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "line 1"}, want: "<p>line 1</p>"},
		{name: "test_newline", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "line 1\nline 2"}, want: "<p>line 1<br>line 2</p>"},
		{name: "test_carriage", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "line 1\rline 2"}, want: "<p>line 1<br>line 2</p>"},
		{name: "test_carriage_newline", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "line 1\r\nline 2"}, want: "<p>line 1<br>line 2</p>"},
		{name: "test_non_string_input", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": 123}, want: "<p>123</p>"},
		{name: "test_autoescape", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "<p>foo<br>&lt;a&gt;bar&lt;/a&gt;<br>buz</p>"},
		{name: "test_autoescape_off", src: "{% autoescape off %}{{ a|linebreaks }}{% endautoescape %}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "<p>foo<br><a>bar</a><br>buz</p>"},
		{name: "test_lazy_string_input", src: "{{ a|linebreaks }}", ctx: map[string]any{"a": "Header\n\nline 1\r\nline2"}, want: "<p>Header</p>\n\n<p>line 1<br>line2</p>"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_linebreaksbr.py::FunctionTests.test_newline
// Ported from Django: tests/template_tests/filter_tests/test_linebreaksbr.py::FunctionTests.test_carriage
// Ported from Django: tests/template_tests/filter_tests/test_linebreaksbr.py::FunctionTests.test_carriage_newline
// Ported from Django: tests/template_tests/filter_tests/test_linebreaksbr.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_linebreaksbr.py::FunctionTests.test_autoescape_off
func TestLinebreaksbrFunctionRest(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_newline", src: "{{ a|linebreaksbr }}", ctx: map[string]any{"a": "line 1\nline 2"}, want: "line 1<br>line 2"},
		{name: "test_carriage", src: "{{ a|linebreaksbr }}", ctx: map[string]any{"a": "line 1\rline 2"}, want: "line 1<br>line 2"},
		{name: "test_carriage_newline", src: "{{ a|linebreaksbr }}", ctx: map[string]any{"a": "line 1\r\nline 2"}, want: "line 1<br>line 2"},
		{name: "test_autoescape", src: "{{ a|linebreaksbr }}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "foo<br>&lt;a&gt;bar&lt;/a&gt;<br>buz"},
		{name: "test_autoescape_off", src: "{% autoescape off %}{{ a|linebreaksbr }}{% endautoescape %}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "foo<br><a>bar</a><br>buz"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_linenumbers.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_linenumbers.py::FunctionTests.test_autoescape_off
func TestLinenumbersAutoescape(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_autoescape", src: "{{ a|linenumbers }}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "1. foo\n2. &lt;a&gt;bar&lt;/a&gt;\n3. buz"},
		{name: "test_autoescape_off", src: "{% autoescape off %}{{ a|linenumbers }}{% endautoescape %}", ctx: map[string]any{"a": "foo\n<a>bar</a>\nbuz"}, want: "1. foo\n2. <a>bar</a>\n3. buz"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_make_list.py::FunctionTests.test_string
// Ported from Django: tests/template_tests/filter_tests/test_make_list.py::FunctionTests.test_integer
// Go: the elements of the list are printed one by one, as a list prints
// as Python's repr.
func TestMakeListFunction(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_string", src: "{% for c in a|make_list %}[{{ c }}]{% endfor %}", ctx: map[string]any{"a": "abc"}, want: "[a][b][c]"},
		{name: "test_integer", src: "{% for c in a|make_list %}[{{ c }}]{% endfor %}", ctx: map[string]any{"a": 1234}, want: "[1][2][3][4]"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_pluralize.py::PluralizeTests.test_no_arguments
// Ported from Django: tests/template_tests/filter_tests/test_pluralize.py::PluralizeTests.test_suffix
// Ported from Django: tests/template_tests/filter_tests/test_pluralize.py::PluralizeTests.test_singular_and_plural_suffix
// Ported from Django: tests/template_tests/filter_tests/test_pluralize.py::FunctionTests.test_decimals
// Ported from Django: tests/template_tests/filter_tests/test_pluralize.py::FunctionTests.test_no_len_type
// Go: Decimal is orm.Decimal and object() a struct value.
func TestPluralizeRest(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "no_arguments_0", src: "vote{{ value|pluralize }}", ctx: map[string]any{"value": "0"}, want: "votes"},
		{name: "no_arguments_1", src: "vote{{ value|pluralize }}", ctx: map[string]any{"value": "1"}, want: "vote"},
		{name: "no_arguments_2", src: "vote{{ value|pluralize }}", ctx: map[string]any{"value": "2"}, want: "votes"},
		{name: "suffix_0", src: `class{{ value|pluralize:"es" }}`, ctx: map[string]any{"value": "0"}, want: "classes"},
		{name: "suffix_1", src: `class{{ value|pluralize:"es" }}`, ctx: map[string]any{"value": "1"}, want: "class"},
		{name: "suffix_2", src: `class{{ value|pluralize:"es" }}`, ctx: map[string]any{"value": "2"}, want: "classes"},
		{name: "singular_plural_0", src: `cand{{ value|pluralize:"y,ies" }}`, ctx: map[string]any{"value": "0"}, want: "candies"},
		{name: "singular_plural_1", src: `cand{{ value|pluralize:"y,ies" }}`, ctx: map[string]any{"value": "1"}, want: "candy"},
		{name: "singular_plural_2", src: `cand{{ value|pluralize:"y,ies" }}`, ctx: map[string]any{"value": "2"}, want: "candies"},
		{name: "decimals_1", src: "[{{ value|pluralize }}]", ctx: map[string]any{"value": orm.MustDecimal("1")}, want: "[]"},
		{name: "decimals_0", src: "[{{ value|pluralize }}]", ctx: map[string]any{"value": orm.MustDecimal("0")}, want: "[s]"},
		{name: "decimals_2", src: "[{{ value|pluralize }}]", ctx: map[string]any{"value": orm.MustDecimal("2")}, want: "[s]"},
		{name: "no_len_type_1", src: `[{{ value|pluralize:"y,es" }}]`, ctx: map[string]any{"value": plainObject{}}, want: "[]"},
		{name: "no_len_type_2", src: `[{{ value|pluralize:"es" }}]`, ctx: map[string]any{"value": plainObject{}}, want: "[]"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_slice.py::FunctionTests.test_fail_silently
// Ported from Django: tests/template_tests/filter_tests/test_slice.py::FunctionTests.test_empty_dict
func TestSliceNotSliceable(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_fail_silently", src: `{{ a|slice:"0::2" }}`, ctx: map[string]any{"a": plainObject{}}, want: "obj"},
		{name: "test_empty_dict", src: `{{ a|slice:"1" }}`, ctx: map[string]any{"a": map[string]any{}}, want: "{}"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_slugify.py::FunctionTests.test_slugify
// Ported from Django: tests/template_tests/filter_tests/test_slugify.py::FunctionTests.test_unicode
// Ported from Django: tests/template_tests/filter_tests/test_slugify.py::FunctionTests.test_slugify_lazy_string
// Go: the lazy string of test_slugify_lazy_string is a plain string.
func TestSlugifyFunctionRest(t *testing.T) {
	const jack = " Jack & Jill like numbers 1,2,3 and 4 and silly characters ?%.$!/"
	runRenderCases(t, []renderCase{
		{name: "test_slugify", src: "{{ a|slugify }}", ctx: map[string]any{"a": jack}, want: "jack-jill-like-numbers-123-and-4-and-silly-characters"},
		{name: "test_unicode", src: "{{ a|slugify }}", ctx: map[string]any{"a": "Un éléphant à l'orée du bois"}, want: "un-elephant-a-loree-du-bois"},
		{name: "test_slugify_lazy_string", src: "{{ a|slugify }}", ctx: map[string]any{"a": jack}, want: "jack-jill-like-numbers-123-and-4-and-silly-characters"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_striptags.py::FunctionTests.test_strip
// Ported from Django: tests/template_tests/filter_tests/test_striptags.py::FunctionTests.test_strip_lazy_string
// Go: autoescape is off, as the Python function returns the text unescaped;
// the lazy string is a plain string.
func TestStriptagsFunctionRest(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_strip", src: "{% autoescape off %}{{ a|striptags }}{% endautoescape %}", ctx: map[string]any{"a": `some <b>html</b> with <script>alert("You smell")</script> disallowed <img /> tags`}, want: `some html with alert("You smell") disallowed  tags`},
		{name: "test_strip_lazy_string", src: "{% autoescape off %}{{ a|striptags }}{% endautoescape %}", ctx: map[string]any{"a": `some <b>html</b> with <script>alert("Hello")</script> disallowed <img /> tags`}, want: `some html with alert("Hello") disallowed  tags`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_time.py::TimeTests.test_time03
// Go: an orm.Time has no zone; Django ignores the zone of a time of day too.
func TestTimeZonedTimeOfDay(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "time03", src: `{{ t|time:"P:e:O:T:Z" }}`, ctx: map[string]any{"t": orm.NewTime(4, 0, 0, 0)}, want: "4 a.m.::::"},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_time.py::TimeTests.test_time00_l10n: the time formats are not localized.
// No Go counterpart: tests/template_tests/filter_tests/test_time.py::TimeTests.test_time02: a time.Time always has a zone; Django's naive datetime has none.

// Ported from Django: tests/template_tests/filter_tests/test_title.py::FunctionTests.test_title
// Go: autoescape is off, as the Python function returns the text unescaped.
func TestTitleFunctionRest(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_title", src: "{% autoescape off %}{{ a|title }}{% endautoescape %}", ctx: map[string]any{"a": "a nice title, isn't it?"}, want: "A Nice Title, Isn't It?"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlencode.py::FunctionTests.test_urlencode
func TestURLEncodeFunctionRest(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "test_urlencode", src: "{{ a|urlencode }}", ctx: map[string]any{"a": "françois & jill"}, want: "fran%C3%A7ois%20%26%20jill"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_wordwrap.py::FunctionTests.test_wrap
// Ported from Django: tests/template_tests/filter_tests/test_wordwrap.py::FunctionTests.test_wrap_lazy_string
// Ported from Django: tests/template_tests/filter_tests/test_wordwrap.py::FunctionTests.test_wrap_preserve_newlines
// Ported from Django: tests/template_tests/filter_tests/test_wordwrap.py::FunctionTests.test_wrap_preserve_whitespace
// Go: autoescape is off, as the Python function returns the text unescaped;
// the lazy string is a plain string.
func TestWordwrapFunctionRest(t *testing.T) {
	const para = "this is a long paragraph of text that really needs to be wrapped I'm afraid"
	const wrapped = "this is a long\nparagraph of\ntext that\nreally needs\nto be wrapped\nI'm afraid"
	src := "{% autoescape off %}{{ a|wordwrap:b }}{% endautoescape %}"
	ws := strings.Repeat(" ", 5)
	runRenderCases(t, []renderCase{
		{name: "test_wrap", src: src, ctx: map[string]any{"a": para, "b": 14}, want: wrapped},
		{name: "test_wrap_lazy_string", src: src, ctx: map[string]any{"a": para, "b": 14}, want: wrapped},
		{
			name: "preserve_newlines_1", src: src, ctx: map[string]any{"b": 30, "a": "this is a long paragraph of text that really needs to be wrapped\n\n" +
				"that is followed by another paragraph separated by an empty line\n"},
			want: "this is a long paragraph of\ntext that really needs to be\nwrapped\n\n" +
				"that is followed by another\nparagraph separated by an\nempty line\n",
		},
		{name: "preserve_newlines_2", src: src, ctx: map[string]any{"a": "\n\n\n", "b": 5}, want: "\n\n\n"},
		{name: "preserve_newlines_3", src: src, ctx: map[string]any{"a": "\n\n\n\n\n\n", "b": 5}, want: "\n\n\n\n\n\n"},
		{name: "preserve_whitespace_1", src: src, ctx: map[string]any{"a": "first line\n" + ws + "\nsecond line", "b": 5}, want: "first\nline\n" + ws + "\nsecond\nline"},
		{name: "preserve_whitespace_2", src: src, ctx: map[string]any{"a": "first line\n \t\t\t \nsecond line", "b": 5}, want: "first\nline\n \t\t\t \nsecond\nline"},
		{name: "preserve_whitespace_3", src: src, ctx: map[string]any{"a": "first line\n" + ws + "\nsecond line\n\nthird" + ws + "\n", "b": 5}, want: "first\nline\n" + ws + "\nsecond\nline\n\nthird\n"},
		{name: "preserve_whitespace_4", src: src, ctx: map[string]any{"a": "first line\n" + ws + ws + "\nsecond line", "b": 5}, want: "first\nline\n" + ws + ws + "\nsecond\nline"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_wordwrap.py::FunctionTests.test_wrap_long_text
func TestWordwrapLongText(t *testing.T) {
	long := strings.Repeat("this is a long paragraph of text that really needs to be wrapped I'm afraid ", 20_000)
	out, err := templates.New().RenderString("{% autoescape off %}{{ a|wordwrap:10 }}{% endautoescape %}", map[string]any{"a": long})
	if err != nil {
		t.Fatal(err)
	}
	want := "this is a\nlong\nparagraph\nof text\nthat\nreally\nneeds to\nbe wrapped\nI'm afraid"
	if !strings.Contains(out, want) {
		t.Errorf("wordwrap of the long text lacks %q", want)
	}
}

// Ported from Django: tests/template_tests/filter_tests/test_yesno.py::FunctionTests.test_invalid_value
// Go: nil prints nothing, so default_if_none shows that the value came back.
func TestYesnoInvalidValue(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "true", src: `{{ a|yesno:"yes" }}`, ctx: map[string]any{"a": true}, want: "True"},
		{name: "false", src: `{{ a|yesno:"yes" }}`, ctx: map[string]any{"a": false}, want: "False"},
		{name: "none", src: `{{ a|yesno:"yes"|default_if_none:"None" }}`, ctx: map[string]any{"a": nil}, want: "None"},
	})
}
