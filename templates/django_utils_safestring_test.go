package templates_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/templates"
)

// customEscape escapes in its own wrong way, so a test can see that a
// template printed its HTML.
type customEscape string

// HTML doubles the angle brackets.
func (c customEscape) HTML() string {
	return strings.NewReplacer("<", "<<", ">", ">>").Replace(string(c))
}

// String returns the text as is, Python's str().
func (c customEscape) String() string { return string(c) }

// Ported from Django: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe
func TestMarkSafe(t *testing.T) {
	s := templates.MarkSafe("a&b")
	runRenderCases(t, []renderCase{
		{name: "safe", src: "{{ s }}", ctx: map[string]any{"s": s}, want: "a&b"},
		{name: "force_escape", src: "{{ s|force_escape }}", ctx: map[string]any{"s": s}, want: "a&amp;b"},
	})
}

// Ported from Django: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_object_implementing_dunder_html
//
// Go: a value with an HTML method is safe without MarkSafe. The force_escape
// half is left out: the filters read the HTML of such a value, where Django
// escapes its str().
func TestMarkSafeHTMLer(t *testing.T) {
	runRenderCases(t, []renderCase{
		{name: "html", src: "{{ s }}", ctx: map[string]any{"s": customEscape("<a&b>")}, want: "<<a&b>>"},
	})
}

// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_str: Python's str() of a SafeString subclass; a Go string has no subclass
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_lazy: no lazy strings; MarkSafe takes a string
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_lazy_i18n: translations are out of scope
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_object_implementing_dunder_str: MarkSafe takes a string; another value implements HTMLer to print unescaped
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_result_implements_dunder_html: the safe mark is a pongo2 value, not a type with an __html__ method
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_lazy_result_implements_dunder_html: no lazy strings
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_add_lazy_safe_text_and_safe_text: no lazy strings and no += on a safe value
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_as_decorator: Python decorators; MarkSafe takes a string
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_decorator_does_not_affect_dunder_html: Python decorators
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_mark_safe_decorator_does_not_affect_promises: no lazy strings
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_default_additional_attrs: Python's __slots__
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_default_safe_data_additional_attrs: Python's __slots__
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_add_str: Python's + on SafeString; a Go string carries no safe mark
// No Go counterpart: tests/utils_tests/test_safestring.py::SafeStringTest.test_add_obj: Python's __add__ and __radd__ on SafeString
