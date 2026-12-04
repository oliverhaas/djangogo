package templates_test

import (
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// truncHTML is the fragment Django's truncatechars_html and
// truncatewords_html tests cut.
const truncHTML = `<p>one <a href="#">two - three <br>four</a> five</p>`

// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate_zero
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate2
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate3
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate_unicode
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_truncate_something
// Ported from Django: tests/template_tests/filter_tests/test_truncatechars_html.py::FunctionTests.test_invalid_arg
// Go: the input is marked safe, as the function's result is compared
// without the escaping a template adds to text that is not safe.
func TestTruncatecharsHTMLFunction(t *testing.T) {
	src := "{{ a|truncatechars_html:b }}"
	runRenderCases(t, []renderCase{
		{name: "test_truncate_zero", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 0}, want: ""},
		{name: "test_truncate", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 4}, want: "<p>one…</p>"},
		{name: "test_truncate2", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 9}, want: `<p>one <a href="#">two …</a></p>`},
		{name: "test_truncate3", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 100}, want: truncHTML},
		{name: "test_truncate_unicode", src: src, ctx: map[string]any{"a": templates.MarkSafe("<b>Ångström</b> was here"), "b": 3}, want: "<b>Ån…</b>"},
		{name: "test_truncate_something", src: src, ctx: map[string]any{"a": templates.MarkSafe("a<b>b</b>c"), "b": 3}, want: "a<b>b</b>c"},
		{name: "test_invalid_arg", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": "a"}, want: truncHTML},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate_zero
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate2
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate3
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate4
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_truncate_complex
// Ported from Django: tests/template_tests/filter_tests/test_truncatewords_html.py::FunctionTests.test_invalid_arg
// Go: the input is marked safe, as the function's result is compared
// without the escaping a template adds to text that is not safe.
func TestTruncatewordsHTMLFunctionRest(t *testing.T) {
	src := "{{ a|truncatewords_html:b }}"
	runRenderCases(t, []renderCase{
		{name: "test_truncate_zero", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 0}, want: ""},
		{name: "test_truncate", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 2}, want: `<p>one <a href="#">two …</a></p>`},
		{name: "test_truncate2", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 4}, want: `<p>one <a href="#">two - three <br> …</a></p>`},
		{name: "test_truncate3", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 5}, want: `<p>one <a href="#">two - three <br>four</a> …</p>`},
		{name: "test_truncate4", src: src, ctx: map[string]any{"a": templates.MarkSafe(truncHTML), "b": 100}, want: truncHTML},
		{name: "test_truncate_complex", src: src, ctx: map[string]any{"a": templates.MarkSafe("<i>Buenos d&iacute;as! &#x00bf;C&oacute;mo est&aacute;?</i>"), "b": 3}, want: "<i>Buenos días! ¿Cómo …</i>"},
		{name: "test_invalid_arg", src: src, ctx: map[string]any{"a": templates.MarkSafe("<p>string</p>"), "b": "a"}, want: "<p>string</p>"},
	})
}

// ulItem is the ULItem class of Django's unordered_list tests.
type ulItem struct{ title string }

// String returns the text Django's ULItem.__str__ does.
func (u ulItem) String() string { return "ulitem-" + u.title }

// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_list
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_list_gettext
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested2
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested3
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested_multiple
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested_multiple2
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_autoescape_off
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_ulitem
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_nested_generators
// Ported from Django: tests/template_tests/filter_tests/test_unordered_list.py::FunctionTests.test_ulitem_autoescape_off
// Go: gettext_lazy is a plain string, a generator a slice and ULItem a
// fmt.Stringer.
func TestUnorderedListFunction(t *testing.T) {
	on := "{{ a|unordered_list }}"
	off := "{% autoescape off %}{{ a|unordered_list }}{% endautoescape %}"
	items := []any{ulItem{"a"}, ulItem{"b"}, ulItem{"<a>c</a>"}}
	runRenderCases(t, []renderCase{
		{name: "test_list", src: on, ctx: map[string]any{"a": []any{"item 1", "item 2"}}, want: "\t<li>item 1</li>\n\t<li>item 2</li>"},
		{name: "test_list_gettext", src: on, ctx: map[string]any{"a": []any{"item 1", "item 2"}}, want: "\t<li>item 1</li>\n\t<li>item 2</li>"},
		{name: "test_nested", src: on, ctx: map[string]any{"a": []any{"item 1", []any{"item 1.1"}}}, want: "\t<li>item 1\n\t<ul>\n\t\t<li>item 1.1</li>\n\t</ul>\n\t</li>"},
		{name: "test_nested2", src: on, ctx: map[string]any{"a": []any{"item 1", []any{"item 1.1", "item1.2"}, "item 2"}}, want: "\t<li>item 1\n\t<ul>\n\t\t<li>item 1.1</li>\n\t\t<li>item1.2</li>\n\t</ul>\n\t</li>\n\t<li>item 2</li>"},
		{name: "test_nested3", src: on, ctx: map[string]any{"a": []any{"item 1", "item 2", []any{"item 2.1"}}}, want: "\t<li>item 1</li>\n\t<li>item 2\n\t<ul>\n\t\t<li>item 2.1</li>\n\t</ul>\n\t</li>"},
		{
			name: "test_nested_multiple", src: on,
			ctx:  map[string]any{"a": []any{"item 1", []any{"item 1.1", []any{"item 1.1.1", []any{"item 1.1.1.1"}}}}},
			want: "\t<li>item 1\n\t<ul>\n\t\t<li>item 1.1\n\t\t<ul>\n\t\t\t<li>item 1.1.1\n\t\t\t<ul>\n\t\t\t\t<li>item 1.1.1.1</li>\n\t\t\t</ul>\n\t\t\t</li>\n\t\t</ul>\n\t\t</li>\n\t</ul>\n\t</li>",
		},
		{
			name: "test_nested_multiple2", src: on,
			ctx:  map[string]any{"a": []any{"States", []any{"Kansas", []any{"Lawrence", "Topeka"}, "Illinois"}}},
			want: "\t<li>States\n\t<ul>\n\t\t<li>Kansas\n\t\t<ul>\n\t\t\t<li>Lawrence</li>\n\t\t\t<li>Topeka</li>\n\t\t</ul>\n\t\t</li>\n\t\t<li>Illinois</li>\n\t</ul>\n\t</li>",
		},
		{name: "test_autoescape", src: on, ctx: map[string]any{"a": []any{"<a>item 1</a>", "item 2"}}, want: "\t<li>&lt;a&gt;item 1&lt;/a&gt;</li>\n\t<li>item 2</li>"},
		{name: "test_autoescape_off", src: off, ctx: map[string]any{"a": []any{"<a>item 1</a>", "item 2"}}, want: "\t<li><a>item 1</a></li>\n\t<li>item 2</li>"},
		{name: "test_ulitem", src: on, ctx: map[string]any{"a": items}, want: "\t<li>ulitem-a</li>\n\t<li>ulitem-b</li>\n\t<li>ulitem-&lt;a&gt;c&lt;/a&gt;</li>"},
		{name: "test_nested_generators", src: on, ctx: map[string]any{"a": []any{"A", []any{"B", "C"}, "D"}}, want: "\t<li>A\n\t<ul>\n\t\t<li>B</li>\n\t\t<li>C</li>\n\t</ul>\n\t</li>\n\t<li>D</li>"},
		{name: "test_ulitem_autoescape_off", src: off, ctx: map[string]any{"a": items}, want: "\t<li>ulitem-a</li>\n\t<li>ulitem-b</li>\n\t<li>ulitem-<a>c</a></li>"},
	})
}

// assumeHTTPS turns on templates.URLizeAssumeHTTPS for the test, as
// Django's urlize FunctionTests do with
// override_settings(URLIZE_ASSUME_HTTPS=True).
func assumeHTTPS(t *testing.T) {
	t.Helper()
	prev := templates.URLizeAssumeHTTPS
	t.Cleanup(func() { templates.URLizeAssumeHTTPS = prev })
	templates.URLizeAssumeHTTPS = true
}

// urlizeCase is one call of Django's urlize in the FunctionTests.
type urlizeCase struct {
	in, want string
	// off is autoescape=False.
	off bool
}

// runURLizeCases renders each case through the urlize filter, or with
// limit not negative through urlizetrunc.
func runURLizeCases(t *testing.T, name string, limit int, cases []urlizeCase) {
	t.Helper()
	rc := make([]renderCase, 0, len(cases))
	for i, c := range cases {
		src := "{{ a|urlize }}"
		if limit >= 0 {
			src = "{{ a|urlizetrunc:b }}"
		}
		if c.off {
			src = "{% autoescape off %}" + src + "{% endautoescape %}"
		}
		rc = append(rc, renderCase{name: fmt.Sprintf("%s_%d", name, i+1), src: src, ctx: map[string]any{"a": c.in, "b": limit}, want: c.want})
	}
	runRenderCases(t, rc)
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_urls
func TestURLizeURLs(t *testing.T) {
	assumeHTTPS(t)
	runURLizeCases(t, "test_urls", -1, []urlizeCase{
		{in: "http://google.com", want: `<a href="http://google.com" rel="nofollow">http://google.com</a>`},
		{in: "http://google.com/", want: `<a href="http://google.com/" rel="nofollow">http://google.com/</a>`},
		{in: "www.google.com", want: `<a href="https://www.google.com" rel="nofollow">www.google.com</a>`},
		{in: "djangoproject.org", want: `<a href="https://djangoproject.org" rel="nofollow">djangoproject.org</a>`},
		{in: "djangoproject.org/", want: `<a href="https://djangoproject.org/" rel="nofollow">djangoproject.org/</a>`},
	})
}

// No Django test exists: without URLIZE_ASSUME_HTTPS, Django 6.0 links an
// address without a scheme with http://.
func TestURLizeAssumesHTTPByDefault(t *testing.T) {
	runURLizeCases(t, "default_http", -1, []urlizeCase{
		{in: "www.google.com", want: `<a href="http://www.google.com" rel="nofollow">www.google.com</a>`},
		{in: "djangoproject.org/", want: `<a href="http://djangoproject.org/" rel="nofollow">djangoproject.org/</a>`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_url_split_chars
func TestURLizeURLSplitChars(t *testing.T) {
	assumeHTTPS(t)
	link := `<a href="https://www.server.com" rel="nofollow">www.server.com</a>`
	runURLizeCases(t, "test_url_split_chars", -1, []urlizeCase{
		{in: `www.server.com"abc`, want: link + "&quot;abc"},
		{in: "www.server.com'abc", want: link + "&#x27;abc"},
		{in: "www.server.com<abc", want: link + "&lt;abc"},
		{in: "www.server.com>abc", want: link + "&gt;abc"},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_email
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_https
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_quoting
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_urlencoded
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_unicode
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_parenthesis
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_nofollow
func TestURLizeQuoting(t *testing.T) {
	assumeHTTPS(t)
	baidu := "http://hi.baidu.com/%E9%87%8D%E6%96%B0%E5%BC%80%E5%A7%8B"
	wiki := "https://en.wikipedia.org/wiki/Django_(web_framework)"
	runURLizeCases(t, "quoting", -1, []urlizeCase{
		{in: "info@djangoproject.org", want: `<a href="mailto:info@djangoproject.org">info@djangoproject.org</a>`},
		{in: "https://google.com", want: `<a href="https://google.com" rel="nofollow">https://google.com</a>`},
		{in: baidu, want: `<a href="` + baidu + `" rel="nofollow">` + baidu + `</a>`},
		{in: "www.mystore.com/30%OffCoupons!", want: `<a href="https://www.mystore.com/30%25OffCoupons" rel="nofollow">www.mystore.com/30%OffCoupons</a>!`},
		{in: "https://en.wikipedia.org/wiki/Caf%C3%A9", want: `<a href="https://en.wikipedia.org/wiki/Caf%C3%A9" rel="nofollow">https://en.wikipedia.org/wiki/Caf%C3%A9</a>`},
		{in: "https://en.wikipedia.org/wiki/Café", want: `<a href="https://en.wikipedia.org/wiki/Caf%C3%A9" rel="nofollow">https://en.wikipedia.org/wiki/Café</a>`},
		{in: wiki, want: `<a href="` + wiki + `" rel="nofollow">` + wiki + `</a>`},
		{in: "(see " + wiki + ")", want: `(see <a href="` + wiki + `" rel="nofollow">` + wiki + `</a>)`},
		{in: "foo@bar.com or www.bar.com", want: `<a href="mailto:foo@bar.com">foo@bar.com</a> or <a href="https://www.bar.com" rel="nofollow">www.bar.com</a>`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_idn
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_tlds
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_uppercase
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_ipv4
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_ipv6
func TestURLizeHosts(t *testing.T) {
	assumeHTTPS(t)
	runURLizeCases(t, "hosts", -1, []urlizeCase{
		{in: "http://c✶.ws", want: `<a href="http://c%E2%9C%B6.ws" rel="nofollow">http://c✶.ws</a>`},
		{in: "www.c✶.ws", want: `<a href="https://www.c%E2%9C%B6.ws" rel="nofollow">www.c✶.ws</a>`},
		{in: "c✶.org", want: `<a href="https://c%E2%9C%B6.org" rel="nofollow">c✶.org</a>`},
		{in: "info@c✶.org", want: `<a href="mailto:info@c%E2%9C%B6.org">info@c✶.org</a>`},
		{in: "www.xn--iny-zx5a.com/idna2003", want: `<a href="https://www.xn--iny-zx5a.com/idna2003" rel="nofollow">www.xn--iny-zx5a.com/idna2003</a>`},
		{in: "www.xn--fa-hia.com/idna2008", want: `<a href="https://www.xn--fa-hia.com/idna2008" rel="nofollow">www.xn--fa-hia.com/idna2008</a>`},
		{in: "usa.gov", want: `<a href="https://usa.gov" rel="nofollow">usa.gov</a>`},
		{in: "HTTPS://github.com/", want: `<a href="https://github.com/" rel="nofollow">HTTPS://github.com/</a>`},
		{in: "http://192.168.0.15/api/9", want: `<a href="http://192.168.0.15/api/9" rel="nofollow">http://192.168.0.15/api/9</a>`},
		{in: "http://[2001:db8:cafe::2]/api/9", want: `<a href="http://[2001:db8:cafe::2]/api/9" rel="nofollow">http://[2001:db8:cafe::2]/api/9</a>`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_trailing_period
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_trailing_multiple_punctuation
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_trailing_semicolon
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_exclamation_marks
func TestURLizeTrailingPunctuation(t *testing.T) {
	assumeHTTPS(t)
	example := `<a href="http://testing.com/example" rel="nofollow">http://testing.com/example</a>`
	runURLizeCases(t, "trailing", -1, []urlizeCase{
		{in: "(Go to http://www.example.com/foo.)", want: `(Go to <a href="http://www.example.com/foo" rel="nofollow">http://www.example.com/foo</a>.)`},
		{in: "A test http://testing.com/example..", want: "A test " + example + ".."},
		{in: "A test http://testing.com/example!!", want: "A test " + example + "!!"},
		{in: "A test http://testing.com/example!!!", want: "A test " + example + "!!!"},
		{in: `A test http://testing.com/example.,:;)"!`, want: "A test " + example + ".,:;)&quot;!"},
		{in: "http://example.com?x=&amp;", off: true, want: `<a href="http://example.com?x=" rel="nofollow">http://example.com?x=&amp;</a>`},
		{in: "http://example.com?x=&amp;;", off: true, want: `<a href="http://example.com?x=" rel="nofollow">http://example.com?x=&amp;</a>;`},
		{in: "http://example.com?x=&amp;;;", off: true, want: `<a href="http://example.com?x=" rel="nofollow">http://example.com?x=&amp;</a>;;`},
		{in: "http://example.com?x=&amp.;...;", off: true, want: `<a href="http://example.com?x=" rel="nofollow">http://example.com?x=&amp</a>.;...;`},
		{in: "Go to djangoproject.com! and enjoy.", want: `Go to <a href="https://djangoproject.com" rel="nofollow">djangoproject.com</a>! and enjoy.`},
		{in: "Search for google.com/?q=! and see.", want: `Search for <a href="https://google.com/?q=" rel="nofollow">google.com/?q=</a>! and see.`},
		{in: "Search for google.com/?q=dj!`? and see.", want: `Search for <a href="https://google.com/?q=dj%21%60%3F" rel="nofollow">google.com/?q=dj!` + "`" + `?</a> and see.`},
		{in: "Search for google.com/?q=dj!`?! and see.", want: `Search for <a href="https://google.com/?q=dj%21%60%3F" rel="nofollow">google.com/?q=dj!` + "`" + `?</a>! and see.`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_wrapping_characters
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_brackets
func TestURLizeWrapping(t *testing.T) {
	assumeHTTPS(t)
	link := `<a href="https://www.example.org/" rel="nofollow">https://www.example.org/</a>`
	runURLizeCases(t, "wrapping", -1, []urlizeCase{
		{in: "(https://www.example.org/)", want: "(" + link + ")"},
		{in: "<https://www.example.org/>", want: "&lt;" + link + "&gt;"},
		{in: "[https://www.example.org/]", want: "[" + link + "]"},
		{in: `"https://www.example.org/"`, want: "&quot;" + link + "&quot;"},
		{in: "'https://www.example.org/'", want: "&#x27;" + link + "&#x27;"},
		{in: "[see www.example.com]", want: `[see <a href="https://www.example.com" rel="nofollow">www.example.com</a>]`},
		{in: "[http://168.192.0.1](http://168.192.0.1)", want: `[<a href="http://168.192.0.1](http://168.192.0.1)" rel="nofollow">http://168.192.0.1](http://168.192.0.1)</a>`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_quotation_marks
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_quote_commas
func TestURLizeQuotationMarks(t *testing.T) {
	assumeHTTPS(t)
	link := `<a href="mailto:hi@example.com">hi@example.com</a>`
	runURLizeCases(t, "quotes", -1, []urlizeCase{
		{in: `before "hi@example.com" afterward`, off: true, want: `before "` + link + `" afterward`},
		{in: `before hi@example.com" afterward`, off: true, want: `before ` + link + `" afterward`},
		{in: `before "hi@example.com afterward`, off: true, want: `before "` + link + ` afterward`},
		{in: `before 'hi@example.com' afterward`, off: true, want: `before '` + link + `' afterward`},
		{in: `before hi@example.com' afterward`, off: true, want: `before ` + link + `' afterward`},
		{in: `before 'hi@example.com afterward`, off: true, want: `before '` + link + ` afterward`},
		{in: `Email us at "hi@example.com", or phone us at +xx.yy`, off: true, want: `Email us at "` + link + `", or phone us at +xx.yy`},
	})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_autoescape_off
// Ported from Django: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_lazystring
// Go: the lazy string is the plain string it stands for.
func TestURLizeAutoescape(t *testing.T) {
	assumeHTTPS(t)
	in := `foo<a href=" google.com ">bar</a>buz`
	runURLizeCases(t, "autoescape", -1, []urlizeCase{
		{in: in, want: `foo&lt;a href=&quot; <a href="https://google.com" rel="nofollow">google.com</a> &quot;&gt;bar&lt;/a&gt;buz`},
		{in: in, off: true, want: `foo<a href=" <a href="https://google.com" rel="nofollow">google.com</a> ">bar</a>buz`},
		{in: "www.google.com", want: `<a href="https://www.google.com" rel="nofollow">www.google.com</a>`},
	})
}

// No Go counterpart: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_caching_repeated_words: it mocks Urlizer.handle_word to count calls; the Go filter has no per-word cache or method to mock.
// No Go counterpart: tests/template_tests/filter_tests/test_urlize.py::FunctionTests.test_caching_repeated_calls: it mocks Urlizer.handle_word to count calls; the Go filter has no per-word cache or method to mock.

// Ported from Django: tests/template_tests/filter_tests/test_urlizetrunc.py::FunctionTests.test_truncate
func TestURLizetruncTruncate(t *testing.T) {
	assumeHTTPS(t)
	uri := "http://31characteruri.com/test/"
	if len(uri) != 31 {
		t.Fatalf("len(uri) = %d, want 31", len(uri))
	}
	runURLizeCases(t, "test_truncate_31", 31, []urlizeCase{{in: uri, want: `<a href="` + uri + `" rel="nofollow">` + uri + `</a>`}})
	runURLizeCases(t, "test_truncate_30", 30, []urlizeCase{{in: uri, want: `<a href="` + uri + `" rel="nofollow">http://31characteruri.com/tes…</a>`}})
	runURLizeCases(t, "test_truncate_1", 1, []urlizeCase{{in: uri, want: `<a href="` + uri + `" rel="nofollow">…</a>`}})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlizetrunc.py::FunctionTests.test_overtruncate
// Ported from Django: tests/template_tests/filter_tests/test_urlizetrunc.py::FunctionTests.test_query_string
func TestURLizetruncLimits(t *testing.T) {
	assumeHTTPS(t)
	runURLizeCases(t, "test_overtruncate", 20, []urlizeCase{
		{in: "http://short.com/", want: `<a href="http://short.com/" rel="nofollow">http://short.com/</a>`},
	})
	runURLizeCases(t, "test_query_string", 20, []urlizeCase{{
		in:   "http://www.google.co.uk/search?hl=en&q=some+long+url&btnG=Search&meta=",
		want: `<a href="http://www.google.co.uk/search?hl=en&amp;q=some+long+url&amp;btnG=Search&amp;meta=" rel="nofollow">http://www.google.c…</a>`,
	}})
}

// Ported from Django: tests/template_tests/filter_tests/test_urlizetrunc.py::FunctionTests.test_autoescape
// Ported from Django: tests/template_tests/filter_tests/test_urlizetrunc.py::FunctionTests.test_autoescape_off
func TestURLizetruncAutoescape(t *testing.T) {
	assumeHTTPS(t)
	in := `foo<a href=" google.com ">bar</a>buz`
	runURLizeCases(t, "test_autoescape", 10, []urlizeCase{
		{in: in, want: `foo&lt;a href=&quot; <a href="https://google.com" rel="nofollow">google.com</a> &quot;&gt;bar&lt;/a&gt;buz`},
	})
	runURLizeCases(t, "test_autoescape_off", 9, []urlizeCase{
		{in: in, off: true, want: `foo<a href=" <a href="https://google.com" rel="nofollow">google.c…</a> ">bar</a>buz`},
	})
}
