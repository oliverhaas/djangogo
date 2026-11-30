package forms_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/forms"
)

// filePathTestDir returns the absolute path of the testdata directory and
// the path of filepathfield_test_dir in it with a trailing separator,
// Django's PATH and FilePathFieldTest.path.
func filePathTestDir(t *testing.T) (base, path string) {
	t.Helper()
	base, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return base, filepath.Join(base, "filepathfield_test_dir") + string(filepath.Separator)
}

// fixOSPaths removes base from the start of s and turns backslashes into
// slashes, Django's fix_os_paths.
func fixOSPaths(base, s string) string {
	return strings.ReplaceAll(strings.TrimPrefix(s, base), `\`, "/")
}

// expectedFilePathChoices is FilePathFieldTest.expected_choices.
var expectedFilePathChoices = []forms.Choice{
	{Value: "/filepathfield_test_dir/__init__.py", Label: "__init__.py"},
	{Value: "/filepathfield_test_dir/a.py", Label: "a.py"},
	{Value: "/filepathfield_test_dir/ab.py", Label: "ab.py"},
	{Value: "/filepathfield_test_dir/b.py", Label: "b.py"},
	{Value: "/filepathfield_test_dir/c/__init__.py", Label: "__init__.py"},
	{Value: "/filepathfield_test_dir/c/d.py", Label: "d.py"},
	{Value: "/filepathfield_test_dir/c/e.py", Label: "e.py"},
	{Value: "/filepathfield_test_dir/c/f/__init__.py", Label: "__init__.py"},
	{Value: "/filepathfield_test_dir/c/f/g.py", Label: "g.py"},
	{Value: "/filepathfield_test_dir/h/__init__.py", Label: "__init__.py"},
	{Value: "/filepathfield_test_dir/j/__init__.py", Label: "__init__.py"},
}

// newFilePathField returns a FilePathField for the test directory and fails
// the test on an error.
func newFilePathField(t *testing.T, opts ...forms.FieldOption) *forms.FilePathField {
	t.Helper()
	_, path := filePathTestDir(t)
	f, err := forms.NewFilePathField(path, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// assertChoices asserts the choices of the field with the base directory
// removed from the values, FilePathFieldTest.assertChoices.
func assertChoices(t *testing.T, f *forms.FilePathField, want []forms.Choice) {
	t.Helper()
	base, _ := filePathTestDir(t)
	got := make([]forms.Choice, 0, len(f.Choices))
	for _, c := range f.Choices {
		got = append(got, forms.Choice{Value: fixOSPaths(base, c.Value), Label: c.Label})
	}
	if want == nil {
		want = []forms.Choice{}
	}
	equal(t, got, want)
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_fix_os_paths
func TestFixOSPaths(t *testing.T) {
	base, path := filePathTestDir(t)
	equal(t, fixOSPaths(base, path), "/filepathfield_test_dir/")
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_nonexistent_path
func TestFilePathNonexistentPath(t *testing.T) {
	_, err := forms.NewFilePathField("nonexistent")
	if err == nil || !strings.Contains(err.Error(), "nonexistent") {
		t.Errorf("err = %v", err)
	}
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_no_options
func TestFilePathNoOptions(t *testing.T) {
	f := newFilePathField(t)
	expected := append([]forms.Choice{
		{Value: "/filepathfield_test_dir/README", Label: "README"},
	}, expectedFilePathChoices[:4]...)
	assertChoices(t, f, expected)
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_clean
func TestFilePathClean(t *testing.T) {
	base, path := filePathTestDir(t)
	f := newFilePathField(t)
	rejects(t, f, "a.py", "Select a valid choice. a.py is not one of the available choices.")
	got, err := f.Clean(path + "a.py")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, fixOSPaths(base, got.(string)), "/filepathfield_test_dir/a.py")
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_match
func TestFilePathMatch(t *testing.T) {
	f := newFilePathField(t, forms.Match(regexp.MustCompile(`^.*?\.py$`)))
	assertChoices(t, f, expectedFilePathChoices[:4])
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_recursive
func TestFilePathRecursive(t *testing.T) {
	f := newFilePathField(t, forms.Recursive(), forms.Match(regexp.MustCompile(`^.*?\.py$`)))
	expected := []forms.Choice{
		{Value: "/filepathfield_test_dir/__init__.py", Label: "__init__.py"},
		{Value: "/filepathfield_test_dir/a.py", Label: "a.py"},
		{Value: "/filepathfield_test_dir/ab.py", Label: "ab.py"},
		{Value: "/filepathfield_test_dir/b.py", Label: "b.py"},
		{Value: "/filepathfield_test_dir/c/__init__.py", Label: "c/__init__.py"},
		{Value: "/filepathfield_test_dir/c/d.py", Label: "c/d.py"},
		{Value: "/filepathfield_test_dir/c/e.py", Label: "c/e.py"},
		{Value: "/filepathfield_test_dir/c/f/__init__.py", Label: "c/f/__init__.py"},
		{Value: "/filepathfield_test_dir/c/f/g.py", Label: "c/f/g.py"},
		{Value: "/filepathfield_test_dir/h/__init__.py", Label: "h/__init__.py"},
		{Value: "/filepathfield_test_dir/j/__init__.py", Label: "j/__init__.py"},
	}
	assertChoices(t, f, expected)
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_allow_folders
func TestFilePathAllowFolders(t *testing.T) {
	f := newFilePathField(t, forms.AllowFolders(), forms.AllowFiles(false))
	assertChoices(t, f, []forms.Choice{
		{Value: "/filepathfield_test_dir/c", Label: "c"},
		{Value: "/filepathfield_test_dir/h", Label: "h"},
		{Value: "/filepathfield_test_dir/j", Label: "j"},
	})
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_recursive_no_folders_or_files
func TestFilePathRecursiveNoFoldersOrFiles(t *testing.T) {
	f := newFilePathField(t, forms.Recursive(), forms.AllowFiles(false))
	assertChoices(t, f, nil)
}

// Ported from Django: tests/forms_tests/field_tests/test_filepathfield.py::FilePathFieldTest.test_recursive_folders_without_files
func TestFilePathRecursiveFoldersWithoutFiles(t *testing.T) {
	f := newFilePathField(t, forms.Recursive(), forms.AllowFolders(), forms.AllowFiles(false))
	assertChoices(t, f, []forms.Choice{
		{Value: "/filepathfield_test_dir/c", Label: "c"},
		{Value: "/filepathfield_test_dir/h", Label: "h"},
		{Value: "/filepathfield_test_dir/j", Label: "j"},
		{Value: "/filepathfield_test_dir/c/f", Label: "c/f"},
	})
}

// No Django test exists: a field that is not required offers the empty
// choice first, and the select lists the choices.
func TestFilePathNotRequired(t *testing.T) {
	f := newFilePathField(t, forms.Required(false), forms.Match(regexp.MustCompile(`^a`)))
	assertChoices(t, f, []forms.Choice{
		{Value: "", Label: "---------"},
		{Value: "/filepathfield_test_dir/a.py", Label: "a.py"},
		{Value: "/filepathfield_test_dir/ab.py", Label: "ab.py"},
	})
	cleans(t, f, "", "")
}
