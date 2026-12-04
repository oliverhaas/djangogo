package templates

import (
	"strings"
	"testing"

	"github.com/flosch/pongo2/v6"
)

// The functions of django.utils.text that templates use are the helpers
// behind the filters wordwrap, phone2numeric, slugify and linebreaks.

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_wrap
//
// Go: text.wrap is the wordwrap filter.
func TestUtilsTextWrap(t *testing.T) {
	wrap := func(s string, width int) string {
		return filterText(t, filterWordwrap, pongo2.AsValue(s), pongo2.AsValue(width))
	}
	digits := "1234 67 9"
	checkOutput(t, digits, wrap(digits, 100), "1234 67 9")
	checkOutput(t, digits, wrap(digits, 9), "1234 67 9")
	checkOutput(t, digits, wrap(digits, 8), "1234 67\n9")

	checkOutput(t, "short", wrap("short\na long line", 7), "short\na long\nline")
	checkOutput(t, "do-not", wrap("do-not-break-long-words please? ok", 8), "do-not-break-long-words\nplease?\nok")

	longWord := "l" + strings.Repeat("o", 20) + "ng"
	checkOutput(t, longWord, wrap(longWord, 20), longWord)
	checkOutput(t, longWord, wrap("a "+longWord+" word", 10), "a\n"+longWord+"\nword")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_normalize_newlines
func TestUtilsTextNormalizeNewlines(t *testing.T) {
	checkOutput(t, "abc", newlines("abc\ndef\rghi\r\n"), "abc\ndef\nghi\n")
	checkOutput(t, "newlines", newlines("\n\r\r\n\r"), "\n\n\n\n")
	checkOutput(t, "abcdefghi", newlines("abcdefghi"), "abcdefghi")
	checkOutput(t, "empty", newlines(""), "")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_phone2numeric
func TestUtilsTextPhone2numeric(t *testing.T) {
	numeric := filterText(t, filterPhone2numeric, pongo2.AsValue("0800 flowers"), nil)
	checkOutput(t, "0800 flowers", numeric, "0800 3569377")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_slugify
//
// Go: the cases with allow_unicode=True are left out; the slugify filter has
// no such option, as in Django.
func TestUtilsTextSlugify(t *testing.T) {
	items := []struct{ value, output string }{
		{"Hello, World!", "hello-world"},
		{"spam & eggs", "spam-eggs"},
		{" multiple---dash and  space ", "multiple-dash-and-space"},
		{"\t whitespace-in-value \n", "whitespace-in-value"},
		{"underscore_in-value", "underscore_in-value"},
		{"__strip__underscore-value___", "strip__underscore-value"},
		{"--strip-dash-value---", "strip-dash-value"},
		{"__strip-mixed-value---", "strip-mixed-value"},
		{"_ -strip-mixed-value _-", "strip-mixed-value"},
	}
	for _, item := range items {
		checkOutput(t, item.value, slugify(item.value), item.output)
	}
	checkOutput(t, "a", slugify("a"), "a")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars
//
// Go: Python's lazy string is a plain string, and truncate=None is
// DefaultTruncation.
func TestUtilsTextTruncateChars(t *testing.T) {
	tr := Truncator("The quick brown fox jumped over the lazy dog.")
	checkOutput(t, "100", tr.Chars(100, DefaultTruncation), "The quick brown fox jumped over the lazy dog.")
	checkOutput(t, "21", tr.Chars(21, DefaultTruncation), "The quick brown fox …")
	checkOutput(t, "23 .....", tr.Chars(23, "....."), "The quick brown fo.....")
	checkOutput(t, "4 .....", tr.Chars(4, "....."), ".....")

	nfc := Truncator("oüoüoüoü")
	nfd := Truncator("oüoüoüoü")
	checkOutput(t, "nfc 8", nfc.Chars(8, DefaultTruncation), "oüoüoüoü")
	checkOutput(t, "nfd 8", nfd.Chars(8, DefaultTruncation), "oüoüoüoü")
	checkOutput(t, "nfc 3", nfc.Chars(3, DefaultTruncation), "oü…")
	checkOutput(t, "nfd 3", nfd.Chars(3, DefaultTruncation), "oü…")

	// The final length is right with combining characters that have no
	// precomposed form, and the combining characters are not split up.
	tr = Truncator("-B̊B̊----8")
	checkOutput(t, "combining 3", tr.Chars(3, DefaultTruncation), "-B̊…")
	checkOutput(t, "combining 5", tr.Chars(5, DefaultTruncation), "-B̊B̊-…")
	checkOutput(t, "combining 8", tr.Chars(8, DefaultTruncation), "-B̊B̊----8")

	// The length of an end text with combining characters that have no
	// precomposed form is right.
	tr = Truncator("-----")
	checkOutput(t, "end 4", tr.Chars(4, "B̊"), "---B̊")
	checkOutput(t, "end 5", tr.Chars(5, "B̊"), "-----")

	// A length shorter than the end text gives the end text.
	checkOutput(t, "asdf", Truncator("asdf").Chars(1, "..."), "...")
	checkOutput(t, "lazy", Truncator("The quick brown fox").Chars(10, DefaultTruncation), "The quick…")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html
func TestUtilsTextTruncateCharsHTML(t *testing.T) {
	full := `<p id="par"><strong><em>The quick brown fox jumped over the lazy dog.</em></strong></p>`
	tr := Truncator(full)
	checkOutput(t, "80", tr.CharsHTML(80, DefaultTruncation), full)
	checkOutput(t, "46", tr.CharsHTML(46, DefaultTruncation), full)
	checkOutput(t, "45", tr.CharsHTML(45, DefaultTruncation),
		`<p id="par"><strong><em>The quick brown fox jumped over the lazy dog…</em></strong></p>`)
	checkOutput(t, "10", tr.CharsHTML(10, DefaultTruncation), `<p id="par"><strong><em>The quick…</em></strong></p>`)
	checkOutput(t, "1", tr.CharsHTML(1, DefaultTruncation), `<p id="par"><strong><em>…</em></strong></p>`)
	checkOutput(t, "0", tr.CharsHTML(0, DefaultTruncation), "")
	checkOutput(t, "-1", tr.CharsHTML(-1, DefaultTruncation), "")
	checkOutput(t, "10 ....", tr.CharsHTML(10, "...."), `<p id="par"><strong><em>The qu....</em></strong></p>`)
	checkOutput(t, "10 empty", tr.CharsHTML(10, ""), `<p id="par"><strong><em>The quick </em></strong></p>`)
	checkOutput(t, "foo", Truncator("foo</p>").CharsHTML(5, DefaultTruncation), "foo</p>")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_newline_inside_tag
func TestUtilsTextTruncateCharsHTMLNewlineInsideTag(t *testing.T) {
	tr := Truncator("<p>The quick <a href=\"xyz.html\"\n id=\"mylink\">brown fox</a> jumped over the lazy dog.</p>")
	checkOutput(t, "15", tr.CharsHTML(15, DefaultTruncation), "<p>The quick <a href=\"xyz.html\"\n id=\"mylink\">brow…</a></p>")
	checkOutput(t, "3", tr.CharsHTML(3, DefaultTruncation), "<p>Th…</p>")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_void_elements
func TestUtilsTextTruncateCharsHTMLVoidElements(t *testing.T) {
	tr := Truncator("<br/>The <hr />quick brown fox jumped over the lazy dog.")
	checkOutput(t, "16", tr.CharsHTML(16, DefaultTruncation), "<br/>The <hr />quick brown…")
	tr = Truncator("<br>The <hr/>quick <em>brown fox</em> jumped over the lazy dog.")
	checkOutput(t, "16 em", tr.CharsHTML(16, DefaultTruncation), "<br>The <hr/>quick <em>brown…</em>")
	checkOutput(t, "6", tr.CharsHTML(6, DefaultTruncation), "<br>The <hr/>q…")
	checkOutput(t, "5", tr.CharsHTML(5, DefaultTruncation), "<br>The <hr/>…")
	checkOutput(t, "4", tr.CharsHTML(4, DefaultTruncation), "<br>The…")
	checkOutput(t, "3", tr.CharsHTML(3, DefaultTruncation), "<br>Th…")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_html_entities
func TestUtilsTextTruncateCharsHTMLEntities(t *testing.T) {
	tr := Truncator("<i>Buenos d&iacute;as! &#x00bf;C&oacute;mo est&aacute;?</i>")
	checkOutput(t, "40", tr.CharsHTML(40, DefaultTruncation), "<i>Buenos días! ¿Cómo está?</i>")
	checkOutput(t, "12", tr.CharsHTML(12, DefaultTruncation), "<i>Buenos días…</i>")
	checkOutput(t, "24", tr.CharsHTML(24, DefaultTruncation), "<i>Buenos días! ¿Cómo está…</i>")
	tr = Truncator("<p>I &lt;3 python, what about you?</p>")
	checkOutput(t, "16", tr.CharsHTML(16, DefaultTruncation), "<p>I &lt;3 python, wh…</p>")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_misnested_tags
func TestUtilsTextTruncateCharsHTMLMisnestedTags(t *testing.T) {
	// An end tag that does not close the innermost element leaves all the
	// elements open, and they are closed at the cut.
	tr := Truncator("<a><b><c></b>XXXX")
	checkOutput(t, "2", tr.CharsHTML(2, ""), "<a><b><c></b>XX</c></b></a>")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_words
//
// Go: Python's lazy string is a plain string, and truncate=None is
// DefaultTruncation.
func TestUtilsTextTruncateWords(t *testing.T) {
	tr := Truncator("The quick brown fox jumped over the lazy dog.")
	checkOutput(t, "10", tr.Words(10, DefaultTruncation), "The quick brown fox jumped over the lazy dog.")
	checkOutput(t, "4", tr.Words(4, DefaultTruncation), "The quick brown fox…")
	checkOutput(t, "4 [snip]", tr.Words(4, "[snip]"), "The quick brown fox[snip]")
	checkOutput(t, "0", tr.Words(0, DefaultTruncation), "")
	checkOutput(t, "-1", tr.Words(-1, DefaultTruncation), "")
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_html_words
func TestUtilsTextTruncateHTMLWords(t *testing.T) {
	full := `<p id="par"><strong><em>The quick brown fox jumped over the lazy dog.</em></strong></p>`
	tr := Truncator(full)
	checkOutput(t, "10", tr.WordsHTML(10, DefaultTruncation), full)
	checkOutput(t, "4", tr.WordsHTML(4, DefaultTruncation), `<p id="par"><strong><em>The quick brown fox…</em></strong></p>`)
	checkOutput(t, "0", tr.WordsHTML(0, DefaultTruncation), "")
	checkOutput(t, "4 ....", tr.WordsHTML(4, "...."), `<p id="par"><strong><em>The quick brown fox....</em></strong></p>`)
	checkOutput(t, "4 empty", tr.WordsHTML(4, ""), `<p id="par"><strong><em>The quick brown fox</em></strong></p>`)

	tr = Truncator("<p>The  quick \t brown fox jumped over the lazy dog.</p>")
	checkOutput(t, "white space", tr.WordsHTML(4, DefaultTruncation), "<p>The quick brown fox…</p>")

	// A new line inside a tag.
	tr = Truncator("<p>The quick <a href=\"xyz.html\"\n id=\"mylink\">brown fox</a> jumped over the lazy dog.</p>")
	checkOutput(t, "newline 3", tr.WordsHTML(3, DefaultTruncation), "<p>The quick <a href=\"xyz.html\"\n id=\"mylink\">brown…</a></p>")
	checkOutput(t, "newline 1", tr.WordsHTML(1, DefaultTruncation), "<p>The…</p>")

	// Self-closing tags.
	tr = Truncator("<br/>The <hr />quick brown fox jumped over the lazy dog.")
	checkOutput(t, "void", tr.WordsHTML(3, DefaultTruncation), "<br/>The <hr />quick brown…")
	tr = Truncator("<br>The <hr/>quick <em>brown fox</em> jumped over the lazy dog.")
	checkOutput(t, "void em", tr.WordsHTML(3, DefaultTruncation), "<br>The <hr/>quick <em>brown…</em>")

	// HTML entities.
	tr = Truncator("<i>Buenos d&iacute;as! &#x00bf;C&oacute;mo est&aacute;?</i>")
	checkOutput(t, "entities", tr.WordsHTML(3, DefaultTruncation), "<i>Buenos días! ¿Cómo…</i>")
	tr = Truncator("<p>I &lt;3 python, what about you?</p>")
	checkOutput(t, "lt", tr.WordsHTML(3, DefaultTruncation), "<p>I &lt;3 python,…</p>")

	checkOutput(t, "foo", Truncator("foo</p>").WordsHTML(3, DefaultTruncation), "foo</p>")

	// Only open brackets.
	tr = Truncator(strings.Repeat("<", 60_000))
	checkOutput(t, "brackets", tr.WordsHTML(1, DefaultTruncation), "&lt;…")

	// Tags with special characters in attributes.
	tr = Truncator(`<i style="margin: 5%; font: *;">Hello, my dear lady!</i>`)
	checkOutput(t, "style", tr.WordsHTML(3, DefaultTruncation), `<i style="margin: 5%; font: *;">Hello, my dear…</i>`)

	// Tags with non-Latin characters in attributes.
	tr = Truncator(`<p data-x="א">Hello, my dear lady!</p>`)
	checkOutput(t, "non-latin", tr.WordsHTML(3, DefaultTruncation), `<p data-x="א">Hello, my dear…</p>`)

	// Misplaced brackets.
	tr = Truncator("hello >< world")
	checkOutput(t, "misplaced 1", tr.WordsHTML(1, DefaultTruncation), "hello…")
	checkOutput(t, "misplaced 2", tr.WordsHTML(2, DefaultTruncation), "hello &gt;…")
	checkOutput(t, "misplaced 3", tr.WordsHTML(3, DefaultTruncation), "hello &gt;&lt;…")
	checkOutput(t, "misplaced 4", tr.WordsHTML(4, DefaultTruncation), "hello &gt;&lt; world")
}

// No Go counterpart: tests/utils_tests/test_text.py::TestUtilsText.test_compress_sequence: Python's generator of gzip chunks; the GZip middleware compresses with compress/gzip
// No Go counterpart: tests/utils_tests/test_text.py::TestUtilsText.test_format_lazy: no lazy object; fmt.Sprintf formats at once
