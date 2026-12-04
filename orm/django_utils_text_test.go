package orm

import "testing"

// Ported from Django: tests/utils_tests/test_text.py::TestUtilsText.test_get_text_list
//
// Go: get_text_list joins the field names of the unique_together error
// message. The default "or" is passed, and the Arabic case is left out:
// translations are out of scope.
func TestGetTextList(t *testing.T) {
	cases := []struct {
		items    []string
		lastWord string
		want     string
	}{
		{[]string{"a", "b", "c", "d"}, "or", "a, b, c or d"},
		{[]string{"a", "b", "c"}, "and", "a, b and c"},
		{[]string{"a", "b"}, "and", "a and b"},
		{[]string{"a"}, "or", "a"},
		{[]string{}, "or", ""},
	}
	for _, c := range cases {
		if got := getTextList(c.items, c.lastWord); got != c.want {
			t.Errorf("getTextList(%q, %q) = %q, want %q", c.items, c.lastWord, got, c.want)
		}
	}
}
