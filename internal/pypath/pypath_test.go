package pypath

import "testing"

// Go: the cases of CPython's Lib/test/test_posixpath.py::PosixPathTest.test_splitext.
func TestSplitExt(t *testing.T) {
	for _, tc := range []struct{ path, root, ext string }{
		{"foo.bar", "foo", ".bar"},
		{"foo.boo.bar", "foo.boo", ".bar"},
		{"foo.boo.biff.bar", "foo.boo.biff", ".bar"},
		{".csh.rc", ".csh", ".rc"},
		{"nodots", "nodots", ""},
		{".cshrc", ".cshrc", ""},
		{"...manydots", "...manydots", ""},
		{"...manydots.ext", "...manydots", ".ext"},
		{".", ".", ""},
		{"..", "..", ""},
		{"........", "........", ""},
		{"", "", ""},
		{"/foo.bar", "/foo", ".bar"},
		{"foo.bar/", "foo.bar/", ""},
		{"/foo.bar/.cshrc", "/foo.bar/.cshrc", ""},
		{"foo.bar/baz", "foo.bar/baz", ""},
	} {
		root, ext := SplitExt(tc.path)
		if root != tc.root || ext != tc.ext {
			t.Errorf("SplitExt(%q) = %q, %q, want %q, %q", tc.path, root, ext, tc.root, tc.ext)
		}
	}
}
