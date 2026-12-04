package urls_test

import (
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/urls"
)

// No Go counterpart: tests/utils_tests/test_regex_helper.py::LazyReCompileTests.test_flags_with_pre_compiled_regex: _lazy_re_compile defers compiling to speed up Python imports; Go compiles its patterns with regexp.MustCompile.

// checkNormalize checks that pattern normalizes to the one form format with
// the parameters params.
func checkNormalize(t *testing.T, pattern, format string, params ...string) {
	t.Helper()
	got := urls.Normalize(pattern)
	if len(got) != 1 || got[0].Format != format || !slices.Equal(got[0].Params, params) {
		t.Errorf("normalize(%q) = %+v, want [{%q %q}]", pattern, got, format, params)
	}
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_empty
func TestNormalizeEmpty(t *testing.T) {
	checkNormalize(t, ``, "")
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_escape
func TestNormalizeEscape(t *testing.T) {
	checkNormalize(t, `\\\^\$\.\|\?\*\+\(\)\[`, `\^$.|?*+()[`)
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_group_positional
func TestNormalizeGroupPositional(t *testing.T) {
	checkNormalize(t, `(.*)-(.+)`, "%(_0)s-%(_1)s", "_0", "_1")
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_group_noncapturing
func TestNormalizeGroupNoncapturing(t *testing.T) {
	checkNormalize(t, `(?:non-capturing)`, "non-capturing")
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_group_named
func TestNormalizeGroupNamed(t *testing.T) {
	checkNormalize(t, `(?P<first_group_name>.*)-(?P<second_group_name>.*)`,
		"%(first_group_name)s-%(second_group_name)s", "first_group_name", "second_group_name")
}

// Ported from Django: tests/utils_tests/test_regex_helper.py::NormalizeTests.test_group_backreference
func TestNormalizeGroupBackreference(t *testing.T) {
	checkNormalize(t, `(?P<first_group_name>.*)-(?P=first_group_name)`,
		"%(first_group_name)s-%(first_group_name)s", "first_group_name")
}
