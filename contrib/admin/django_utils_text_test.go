package admin

import (
	"slices"
	"testing"
)

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_smart_split
//
// Go: smart_split splits the search terms of the admin, the one place that
// uses it.
func TestSmartSplit(t *testing.T) {
	testdata := []struct {
		test     string
		expected []string
	}{
		{`This is "a person" test.`, []string{"This", "is", `"a person"`, "test."}},
		{`This is "a person's" test.`, []string{"This", "is", `"a person's"`, "test."}},
		{`This is "a person\"s" test.`, []string{"This", "is", `"a person\"s"`, "test."}},
		{`"a 'one`, []string{`"a`, "'one"}},
		{"all friends' tests", []string{"all", "friends'", "tests"}},
		{
			`url search_page words="something else"`,
			[]string{"url", "search_page", `words="something else"`},
		},
		{
			"url search_page words='something else'",
			[]string{"url", "search_page", "words='something else'"},
		},
		{
			`url search_page words "something else"`,
			[]string{"url", "search_page", "words", `"something else"`},
		},
		{
			`url search_page words-"something else"`,
			[]string{"url", "search_page", `words-"something else"`},
		},
		{"url search_page words=hello", []string{"url", "search_page", "words=hello"}},
		{
			`url search_page words="something else`,
			[]string{"url", "search_page", `words="something`, "else"},
		},
		{"cut:','|cut:' '", []string{"cut:','|cut:' '"}},
		{"a b c d", []string{"a", "b", "c", "d"}}, // Test for #20231
	}
	for _, c := range testdata {
		if got := smartSplit(c.test); !slices.Equal(got, c.expected) {
			t.Errorf("smartSplit(%q) = %q, want %q", c.test, got, c.expected)
		}
	}
}

// No Django test exists: a non-breaking space splits words, and a character
// whose UTF-8 bytes include 0xA0 ("à") does not.
func TestSmartSplitUnicodeSpace(t *testing.T) {
	got := smartSplit("voil\xc3\xa0\xc2\xa0test")
	if want := []string{"voil\xc3\xa0", "test"}; !slices.Equal(got, want) {
		t.Errorf("smartSplit = %q, want %q", got, want)
	}
}

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_unescape_string_literal
func TestUnescapeStringLiteral(t *testing.T) {
	items := []struct{ value, output string }{
		{`"abc"`, "abc"},
		{"'abc'", "abc"},
		{`"a "bc""`, `a "bc"`},
		{"''ab' c'", "'ab' c"},
	}
	for _, item := range items {
		if got := unescapeStringLiteral(item.value); got != item.output {
			t.Errorf("unescapeStringLiteral(%q) = %q, want %q", item.value, got, item.output)
		}
	}
}

// No Go counterpart: tests/utils_tests/test_text.py::TestUtilsText.test_unescape_string_literal_invalid_value: the admin search unescapes only quoted bits; the helper gives any other value back
