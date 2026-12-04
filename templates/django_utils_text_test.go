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

// The Truncator tests exercise options the truncate filters do not have: a
// custom end text and combining characters counted with the letter before
// them. The HTML cases need a check of truncateHTML against each of them.
//
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars: truncatechars has no custom end text and counts combining characters on their own
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html: truncateHTML has no custom end text; the cases need a check against it
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_newline_inside_tag: the cases need a check against truncateHTML
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_void_elements: the cases need a check against truncateHTML
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_html_entities: the cases need a check against truncateHTML
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_chars_html_with_misnested_tags: truncateHTML has no custom end text
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_words: truncatewords has no custom end text
// TODO-PORT: tests/utils_tests/test_text.py::TestUtilsText.test_truncate_html_words: truncateHTML has no custom end text; the cases need a check against it
//
// No Go counterpart: tests/utils_tests/test_text.py::TestUtilsText.test_compress_sequence: Python's generator of gzip chunks; the GZip middleware compresses with compress/gzip
// No Go counterpart: tests/utils_tests/test_text.py::TestUtilsText.test_format_lazy: no lazy object; fmt.Sprintf formats at once
