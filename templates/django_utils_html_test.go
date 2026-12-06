package templates

import (
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/flosch/pongo2/v6"
)

// The functions of django.utils.html are the helpers behind the filters of
// this package. The tests call the helpers directly, with autoescape off as
// Django's functions run by default. Python's lazy strings have no Go
// counterpart; the cases that only wrap a value in lazystr are left out.

// checkOutput is Django's check_output: got equals want.
func checkOutput(t *testing.T, value, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%q: got %q, want %q", value, got, want)
	}
}

// filterText runs filter on value and returns the text of the result.
func filterText(t *testing.T, filter pongo2.FilterFunction, value, param *pongo2.Value) string {
	t.Helper()
	out, err := filter(value, param)
	if err != nil {
		t.Fatalf("filter error: %v", err)
	}
	return out.String()
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_escape
func TestUtilsHTMLEscape(t *testing.T) {
	items := []struct{ value, output string }{
		{"&", "&amp;"},
		{"<", "&lt;"},
		{">", "&gt;"},
		{`"`, "&quot;"},
		{"'", "&#x27;"},
	}
	// Substitution patterns for testing the above items.
	patterns := []string{"%s", "asdf%sfdsa", "%s1", "1%sb"}
	for _, item := range items {
		for _, pattern := range patterns {
			value := strings.Replace(pattern, "%s", item.value, 1)
			checkOutput(t, value, escapeHTML(value), strings.Replace(pattern, "%s", item.output, 1))
		}
		// Check repeated values.
		checkOutput(t, item.value+item.value, escapeHTML(item.value+item.value), item.output+item.output)
	}
	// Verify it doesn't double replace &.
	checkOutput(t, "<&", escapeHTML("<&"), "&lt;&amp;")
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_linebreaks
func TestUtilsHTMLLinebreaks(t *testing.T) {
	items := []struct{ value, output string }{
		{"para1\n\npara2\r\rpara3", "<p>para1</p>\n\n<p>para2</p>\n\n<p>para3</p>"},
		{"para1\nsub1\rsub2\n\npara2", "<p>para1<br>sub1<br>sub2</p>\n\n<p>para2</p>"},
		{"para1\r\n\r\npara2\rsub1\r\rpara4", "<p>para1</p>\n\n<p>para2<br>sub1</p>\n\n<p>para4</p>"},
		{"para1\tmore\n\npara2", "<p>para1\tmore</p>\n\n<p>para2</p>"},
	}
	for _, item := range items {
		checkOutput(t, item.value, filterText(t, linebreaksFilter(false), pongo2.AsValue(item.value), nil), item.output)
	}
}

// stripTags is Django's strip_tags: the striptags filter on value.
func stripTags(t *testing.T, value string) string {
	t.Helper()
	return filterText(t, filterStriptags, pongo2.AsValue(value), nil)
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_strip_tags
//
// Go: the results for malformed input depend on the version of Python's
// HTMLParser. Go keeps "<!" without a ">" and "<a" without a ">" as text,
// as HTMLParser did before CPython's fix of its quadratic time. The case
// "<script>alert()</script>&h" is left out: Go keeps "&h" as it is, where
// HTMLParser drops the "&" or adds a ";", depending on its version.
func TestUtilsHTMLStripTags(t *testing.T) {
	items := []struct{ value, output string }{
		{
			"<p>See: &#39;&eacute; is an apostrophe followed by e acute</p>",
			"See: &#39;&eacute; is an apostrophe followed by e acute",
		},
		{
			"<p>See: &#x27;&eacute; is an apostrophe followed by e acute</p>",
			"See: &#x27;&eacute; is an apostrophe followed by e acute",
		},
		{"<adf>a", "a"},
		{"</adf>a", "a"},
		{"<asdf><asdf>e", "e"},
		{"hi, <f x", "hi, <f x"},
		{"234<235, right?", "234<235, right?"},
		{"a4<a5 right?", "a4<a5 right?"},
		{"b7>b2!", "b7>b2!"},
		{"</fe", "</fe"},
		{"<x>b<y>", "b"},
		{"a<p onclick=\"alert('<test>')\">b</p>c", "abc"},
		{"a<p a >b</p>c", "abc"},
		{"d<a:b c:d>e</p>f", "def"},
		{`<strong>foo</strong><a href="http://example.com">bar</a>`, "foobar"},
		// caused infinite loop on Pythons not patched with
		// https://bugs.python.org/issue20288
		{"&gotcha&#;<>", "&gotcha&#;<>"},
		{"<sc<!-- -->ript>test<<!-- -->/script>", "ript>test"},
		{"><!" + strings.Repeat("&", 16000) + "D", "><!" + strings.Repeat("&", 16000) + "D"},
		{"X<<<<br>br>br>br>X", "XX"},
		{strings.Repeat("<", 50) + strings.Repeat("a>", 50), ""},
		{">" + strings.Repeat("<a", 500) + "a", ">" + strings.Repeat("<a", 500) + "a"},
		{strings.Repeat("<a", 49) + strings.Repeat("a", 951), strings.Repeat("<a", 49) + strings.Repeat("a", 951)},
		{"<" + strings.Repeat("a", 1_002), "<" + strings.Repeat("a", 1_002)},
	}
	for _, item := range items {
		checkOutput(t, item.value, stripTags(t, item.value), item.output)
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_strip_tags_files
//
// Go: the files are copies of Django's tests/utils_tests/files.
func TestUtilsHTMLStripTagsFiles(t *testing.T) {
	// Test with more lengthy content (also catching performance
	// regressions)
	for _, filename := range []string{"strip_tags1.html", "strip_tags2.txt"} {
		t.Run(filename, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("testdata", "strip_tags", filename))
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			stripped := stripTags(t, string(content))
			if elapsed := time.Since(start); elapsed >= time.Second {
				t.Errorf("strip_tags took %v", elapsed)
			}
			if !strings.Contains(stripped, "Test string that has not been stripped.") {
				t.Error("the test string was stripped")
			}
			if strings.Contains(stripped, "<") {
				t.Error(`the result contains "<"`)
			}
		})
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_strip_spaces_between_tags
//
// Go: strip_spaces_between_tags is the pattern the spaceless tag replaces.
func TestUtilsHTMLStripSpacesBetweenTags(t *testing.T) {
	stripSpaces := func(s string) string { return spacesBetweenTags.ReplaceAllString(s, "><") }
	// Strings that should come out untouched.
	for _, value := range []string{" <adf>", "<adf> ", " </adf> ", " <f> x</f>"} {
		checkOutput(t, value, stripSpaces(value), value)
	}
	// Strings that have spaces to strip.
	items := []struct{ value, output string }{
		{"<d> </d>", "<d></d>"},
		{"<p>hello </p>\n<p> world</p>", "<p>hello </p><p> world</p>"},
		{"\n<p>\t</p>\n<p> </p>\n", "\n<p></p><p></p>\n"},
	}
	for _, item := range items {
		checkOutput(t, item.value, stripSpaces(item.value), item.output)
	}
}

// js returns the JavaScript escape of the code point with the hex digits
// hex, as Django's test spells it.
func js(hex string) string { return "\\" + "u" + hex }

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_escapejs
func TestUtilsHTMLEscapejs(t *testing.T) {
	items := []struct{ value, output string }{
		{
			"\"double quotes\" and 'single quotes'",
			js("0022") + "double quotes" + js("0022") + " and " + js("0027") + "single quotes" + js("0027"),
		},
		{`\ : backslashes, too`, js("005C") + " : backslashes, too"},
		{
			"and lots of whitespace: \r\n\t\v\f\b",
			"and lots of whitespace: " + js("000D") + js("000A") + js("0009") + js("000B") + js("000C") + js("0008"),
		},
		{
			`<script>and this</script>`,
			js("003C") + "script" + js("003E") + "and this" + js("003C") + "/script" + js("003E"),
		},
		{
			// U+2029 and U+2028.
			"paragraph separator:\xe2\x80\xa9and line separator:\xe2\x80\xa8",
			"paragraph separator:" + js("2029") + "and line separator:" + js("2028"),
		},
		{"`", js("0060")},
	}
	for _, item := range items {
		checkOutput(t, item.value, filterText(t, filterEscapejs, pongo2.AsValue(item.value), nil), item.output)
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_json_script
func TestUtilsHTMLJSONScript(t *testing.T) {
	tests := []struct {
		arg      any
		expected string
	}{
		// "<", ">" and "&" are quoted inside JSON strings
		{
			"&<>",
			`<script id="test_id" type="application/json">"` + js("0026") + js("003C") + js("003E") + `"</script>`,
		},
		// "<", ">" and "&" are quoted inside JSON objects
		{
			map[string]any{"a": "<script>test&ing</script>"},
			`<script id="test_id" type="application/json">` +
				`{"a": "` + js("003C") + "script" + js("003E") + "test" + js("0026") + "ing" + js("003C") + "/script" + js("003E") + `"}` +
				"</script>",
		},
	}
	for _, test := range tests {
		got := filterText(t, filterJSONScript, pongo2.AsValue(test.arg), pongo2.AsValue("test_id"))
		checkOutput(t, test.expected, got, test.expected)
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_json_script_without_id
func TestUtilsHTMLJSONScriptWithoutID(t *testing.T) {
	got := filterText(t, filterJSONScript, pongo2.AsValue(map[string]any{"key": "value"}), pongo2.AsValue(nil))
	checkOutput(t, "without id", got, `<script type="application/json">{"key": "value"}</script>`)
}

// helloWorldJSON is Django's CustomDjangoJSONEncoder of
// test_json_script_custom_encoder as a type with its own encoding.
type helloWorldJSON map[string]any

// MarshalJSON returns the fixed JSON of the custom encoder.
func (helloWorldJSON) MarshalJSON() ([]byte, error) { return []byte(`{"hello": "world"}`), nil }

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_json_script_custom_encoder
//
// Go: the value implements json.Marshaler where Django passes an encoder.
func TestUtilsHTMLJSONScriptCustomEncoder(t *testing.T) {
	got := filterText(t, filterJSONScript, pongo2.AsValue(helloWorldJSON{}), pongo2.AsValue(nil))
	checkOutput(t, "custom encoder", got, `<script type="application/json">{"hello": "world"}</script>`)
	// Go: a json.RawMessage is a slice of bytes that keeps its JSON.
	got = filterText(t, filterJSONScript, pongo2.AsValue(json.RawMessage(`[1, "<a>"]`)), pongo2.AsValue(nil))
	checkOutput(t, "raw message", got, `<script type="application/json">[1, "`+js("003C")+"a"+js("003E")+`"]</script>`)
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_conditional_escape
func TestUtilsHTMLConditionalEscape(t *testing.T) {
	s := "<h1>interop</h1>"
	checkOutput(t, s, conditionalEscape(pongo2.AsValue(s)), "&lt;h1&gt;interop&lt;/h1&gt;")
	checkOutput(t, s, conditionalEscape(pongo2.AsSafeValue(s)), s)
}

// urlizeText is Django's urlize(value): no rel="nofollow" and no
// autoescape.
func urlizeText(value string) string {
	return urlize(pongo2.AsValue(value), -1, false, false)
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_urlize
//
// Go: a link without a scheme gets "http://", Django's default before
// URLIZE_ASSUME_HTTPS, which the Django test turns on.
func TestUtilsHTMLUrlize(t *testing.T) {
	tests := []struct{ value, output string }{
		{
			"Search for google.com/?q=! and see.",
			`Search for <a href="http://google.com/?q=">google.com/?q=</a>! and see.`,
		},
		{
			"Search for google.com/?q=1&lt! and see.",
			`Search for <a href="http://google.com/?q=1%3C">google.com/?q=1&lt</a>! and see.`,
		},
		{
			"Search for google.com/?q=!",
			`Search for <a href="http://google.com/?q=">google.com/?q=</a>!`,
		},
		{
			"http://www.foo.bar/",
			`<a href="http://www.foo.bar/">http://www.foo.bar/</a>`,
		},
		{
			"Look on www.نامه" + "\xe2\x80\x8c" + "ای.com.",
			`Look on <a href="http://www.%D9%86%D8%A7%D9%85%D9%87%E2%80%8C%D8%A7%DB%8C.com">` +
				"www.نامه" + "\xe2\x80\x8c" + "ای.com</a>.",
		},
		{"foo@example.com", `<a href="mailto:foo@example.com">foo@example.com</a>`},
		{
			"test@" + strings.Repeat("한.글.", 15) + "aaa",
			`<a href="mailto:test@` + strings.Repeat("%ED%95%9C.%EA%B8%80.", 15) + `aaa">` +
				"test@" + strings.Repeat("한.글.", 15) + "aaa</a>",
		},
		{
			// RFC 6068 requires a mailto URI to percent-encode a number of
			// characters that can appear in <addr-spec>.
			"yes+this=is&a%valid!email@example.com",
			`<a href="mailto:yes%2Bthis%3Dis%26a%25valid%21email@example.com">` +
				"yes+this=is&a%valid!email@example.com</a>",
		},
		{
			"foo@faß.example.com",
			`<a href="mailto:foo@fa%C3%9F.example.com">foo@faß.example.com</a>`,
		},
		{
			"idna-2008@މިހާރު.example.mv",
			`<a href="mailto:idna-2008@%DE%89%DE%A8%DE%80%DE%A7%DE%83%DE%AA.example.mv">` +
				"idna-2008@މިހާރު.example.mv</a>",
		},
		{
			"host.djangoproject.com",
			`<a href="http://host.djangoproject.com">host.djangoproject.com</a>`,
		},
	}
	for _, test := range tests {
		checkOutput(t, test.value, urlizeText(test.value), test.output)
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_urlize_http_default_warning
//
// Go: "http://" is the default and there is no deprecation warning.
func TestUtilsHTMLUrlizeHTTPDefault(t *testing.T) {
	checkOutput(t, "Visit example.com", urlizeText("Visit example.com"),
		`Visit <a href="http://example.com">example.com</a>`)
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_urlize_unchanged_inputs
func TestUtilsHTMLUrlizeUnchangedInputs(t *testing.T) {
	tests := []string{
		"a" + strings.Repeat("@a", 50000) + "a", // simple_email_re catastrophic test
		// Unicode domain catastrophic tests.
		"a@" + strings.Repeat("한.글.", 1_000_000) + "a",
		"http://" + strings.Repeat("한.글.", 1_000_000) + "com",
		"www." + strings.Repeat("한.글.", 1_000_000) + "com",
		"a" + strings.Repeat(".", 1000000) + "a", // trailing_punctuation catastrophic test
		"foo@",
		"@foo.com",
		"foo@.example.com",
		"foo@localhost",
		"foo@localhost.",
		"test@example?;+!.com",
		"email me@example.com,then I'll respond",
		"[a link](https://www.djangoproject.com/)",
		// trim_punctuation catastrophic tests
		strings.Repeat("(", 100_000) + ":" + strings.Repeat(")", 100_000),
		strings.Repeat("(", 100_000) + "&:" + strings.Repeat(")", 100_000),
		strings.Repeat("([", 100_000) + ":" + strings.Repeat("])", 100_000),
		strings.Repeat("[(", 100_000) + ":" + strings.Repeat(")]", 100_000),
		strings.Repeat("([[", 100_000) + ":" + strings.Repeat("]])", 100_000),
		"&:" + strings.Repeat(";", 100_000),
		strings.Repeat("&.;", 100_000),
		strings.Repeat(".;", 100_000),
		"&" + strings.Repeat(";:", 100_000),
	}
	for _, value := range tests {
		if got := urlizeText(value); got != value {
			t.Errorf("urlize changed %.40q... into %.40q...", value, got)
		}
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_format_html
//
// Go: FormatHTML takes the verbs of fmt, and keyword arguments are positional.
func TestFormatHTML(t *testing.T) {
	got := FormatHTML(
		"%s %s %s %s",
		"< Dangerous >",
		MarkSafe("<b>safe</b>"),
		"< dangerous again",
		MarkSafe("<i>safe again</i>"),
	)
	want := template.HTML("&lt; Dangerous &gt; <b>safe</b> &lt; dangerous again <i>safe again</i>")
	if got != want {
		t.Errorf("FormatHTML = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_format_html_no_params
//
// Go: FormatHTML panics where format_html raises TypeError.
func TestFormatHTMLNoParams(t *testing.T) {
	defer func() {
		msg, _ := recover().(string)
		if !strings.Contains(msg, "FormatHTML needs args") {
			t.Errorf("panic = %q, want the message about args", msg)
		}
	}()
	name := "Adam"
	_ = FormatHTML("<i>" + name + "</i>")
	t.Error("FormatHTML without args did not panic")
}

// Ported from Django: tests/utils_tests/test_html.py::TestUtilsHtml.test_format_html_join_with_positional_arguments
func TestFormatHTMLJoinWithPositionalArguments(t *testing.T) {
	got := FormatHTMLJoin("\n", "<li>%d) %s</li>", [][]any{{1, "Emma"}, {2, "Matilda"}})
	want := template.HTML("<li>1) Emma</li>\n<li>2) Matilda</li>")
	if got != want {
		t.Errorf("FormatHTMLJoin = %q, want %q", got, want)
	}
}

// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_format_html_join_with_keyword_arguments: Go has no keyword arguments; a directive such as %[2]s picks an argument by position

// No Django test exists for the verbs and safe values of FormatHTML beyond
// strings, nor for the escaped separator of FormatHTMLJoin.
func TestFormatHTMLVerbsAndSafeValues(t *testing.T) {
	cases := []struct {
		got, want template.HTML
	}{
		{FormatHTML("<td>%5.2f</td>", 3.14159), "<td> 3.14</td>"},
		{FormatHTML("%[2]s & %[1]s", "<a>", "<b>"), "&lt;b&gt; & &lt;a&gt;"},
		{FormatHTML("%v|%s", template.HTML("<i>x</i>"), pongo2.AsValue("<q>")), "<i>x</i>|&lt;q&gt;"},
		{FormatHTML("%q", `"x"`), "&quot;\\&quot;x\\&quot;&quot;"},
		{FormatHTMLJoin("<br>", "%s", [][]any{{"a"}, {"b"}}), "a&lt;br&gt;b"},
		{FormatHTMLJoin(template.HTML("<br>"), "%s", [][]any{{"a"}, {"b"}}), "a<br>b"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_html_safe: a Go type implements the HTMLer interface; there is no class decorator
// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_html_safe_subclass: a Go type implements the HTMLer interface; there is no class decorator
// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_html_safe_defines_html_error: a Go type implements the HTMLer interface; there is no class decorator
// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_html_safe_doesnt_define_str: a Go type implements the HTMLer interface; there is no class decorator
// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_strip_tags_suspicious_operation_max_depth: Go has no SuspiciousOperation here; striptags stops after 50 rounds and autoescape escapes what is left
// No Go counterpart: tests/utils_tests/test_html.py::TestUtilsHtml.test_strip_tags_suspicious_operation_large_open_tags: Go has no SuspiciousOperation here; an open tag without ">" stays text
