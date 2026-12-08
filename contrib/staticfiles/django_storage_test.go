package staticfiles_test

import (
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/templates"
)

// The tests in this file are the ports of Django's test_storage.py. Django
// runs the TestHashedFiles mixin in TestCollectionManifestStorage only, so
// its tests run here once, with the manifest of that class. Django's storage
// subclasses are Manifest fields: SimpleStorage and NoneHashStorage set
// FileHash, ExtraPatternsStorage appends to Patterns,
// NoPostProcessReplacedPathStorage sets MaxPasses and CustomManifestStorage
// sets Dir.

// testdataDir returns the absolute path of a directory of
// testdata/project, the files that Django keeps in tests/staticfiles_tests/project.
func testdataDir(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", "project", name))
	if err != nil {
		t.Fatalf("testdata %s: %v", name, err)
	}
	return dir
}

// hashedSite is newSite with the files of Django's project/documents that
// the hashed files tests read.
func hashedSite(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	if err := os.CopyFS(s.path("documents"), os.DirFS(testdataDir(t, "documents"))); err != nil {
		t.Fatalf("copy testdata: %v", err)
	}
	return s
}

// manifestRun is a CollectionTestCase whose staticfiles storage is a
// ManifestStaticFilesStorage: STATIC_ROOT, the manifest and the finder of
// TEST_SETTINGS.
type manifestRun struct {
	site   *site
	root   string
	m      *staticfiles.Manifest
	finder *staticfiles.Finder
}

// newManifestRun is CollectionTestCase.setUp with a manifest that configure
// changes first: it collects and post-processes the files of TEST_SETTINGS
// into a new STATIC_ROOT.
func newManifestRun(t *testing.T, configure func(*staticfiles.Manifest)) *manifestRun {
	t.Helper()
	r := newManifestSetup(t, configure)
	r.collect(t, staticfiles.CollectOptions{})
	return r
}

// newManifestSetup is newManifestRun without the first collect
// (run_collectstatic_in_setUp = False).
func newManifestSetup(t *testing.T, configure func(*staticfiles.Manifest)) *manifestRun {
	t.Helper()
	s := hashedSite(t)
	root := t.TempDir()
	m := staticfiles.NewManifest(root, "/static/")
	if configure != nil {
		configure(m)
	}
	return &manifestRun{site: s, root: root, m: m, finder: s.finder()}
}

// collect is run_collectstatic with the manifest.
func (r *manifestRun) collect(t *testing.T, opts staticfiles.CollectOptions) string {
	t.Helper()
	opts.Root = r.root
	opts.Manifest = r.m
	return runCollectstatic(t, r.finder, opts)
}

// addDir writes files into a new directory and appends it to
// STATICFILES_DIRS. It returns the directory.
func (r *manifestRun) addDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, files)
	sources := slices.Clone(r.site.dirs)
	sources = append(sources, staticfiles.DirSource(dir))
	sources = append(sources, r.site.apps...)
	sources = append(sources, r.site.media)
	r.finder = staticfiles.NewFinder(sources...)
	return dir
}

// addClearedFile is the setUp of TestCollectionManifestStorage: a directory
// with test/cleared.txt joins STATICFILES_DIRS after the first collect. It
// returns the path of cleared.txt.
func (r *manifestRun) addClearedFile(t *testing.T) string {
	t.Helper()
	dir := r.addDir(t, map[string]string{"test/cleared.txt": "to be deleted in one test"})
	return filepath.Join(dir, "test", "cleared.txt")
}

// read returns the content of a file of STATIC_ROOT
// (staticfiles_storage.open).
func (r *manifestRun) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	return string(data)
}

// renderStatic is render_template(static_template_snippet(path, asvar)) with
// the manifest as the staticfiles storage.
func renderStatic(t *testing.T, m *staticfiles.Manifest, path string, asVar bool) (string, error) {
	t.Helper()
	templates.SetStaticURLFunc(m.URL)
	t.Cleanup(func() { templates.SetStaticURLFunc(nil) })
	engine, err := templates.NewEngine()
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	src := `{% load static from static %}{% static "` + path + `" %}`
	if asVar {
		src = `{% load static from static %}{% static "` + path + `" as var %}{{ var }}`
	}
	out, err := engine.RenderString(src, map[string]any{})
	return strings.TrimSpace(out), err
}

// assertStaticRenders is StaticFilesTestCase.assertStaticRenders.
func assertStaticRenders(t *testing.T, m *staticfiles.Manifest, path, want string, asVar bool) {
	t.Helper()
	got, err := renderStatic(t, m, path, asVar)
	if err != nil {
		t.Errorf("render {%% static '%s' %%}: %v", path, err)
		return
	}
	djangotest.AssertEqual(t, got, want)
}

// assertStaticRaises is StaticFilesTestCase.assertStaticRaises.
func assertStaticRaises(t *testing.T, m *staticfiles.Manifest, path string, target error) {
	t.Helper()
	_, err := renderStatic(t, m, path, false)
	djangotest.AssertErrorIs(t, err, target)
}

// hashedFilePath is test_storage.hashed_file_path: the URL of {% static %}
// without STATIC_URL.
func hashedFilePath(t *testing.T, m *staticfiles.Manifest, path string) string {
	t.Helper()
	full, err := renderStatic(t, m, path, false)
	if err != nil {
		t.Fatalf("render {%% static '%s' %%}: %v", path, err)
	}
	return strings.TrimPrefix(full, m.StaticURL)
}

// loadManifest is staticfiles_storage.load_manifest: a manifest read from
// the manifest file of m.
func loadManifest(t *testing.T, m *staticfiles.Manifest) *staticfiles.Manifest {
	t.Helper()
	disk := staticfiles.NewManifest(m.Root, m.StaticURL)
	disk.Dir, disk.Name = m.Dir, m.Name
	if err := disk.Load(); err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	return disk
}

// assertPostCondition is TestCollectionManifestStorage.assertPostCondition:
// the mapping in memory is the one of the manifest file.
func assertPostCondition(t *testing.T, m *staticfiles.Manifest) {
	t.Helper()
	paths := m.Paths()
	if len(paths) == 0 {
		return
	}
	if disk := loadManifest(t, m).Paths(); !maps.Equal(paths, disk) {
		t.Errorf("the manifest in memory differs from the manifest file:\n%v\n%v", paths, disk)
	}
}

// checkHashedContent is the common body of the TestHashedFiles tests: the
// hashed path of name and the texts its content holds and lacks.
func checkHashedContent(t *testing.T, name, wantPath string, in, notIn []string) {
	t.Helper()
	r := newManifestRun(t, nil)
	relpath := hashedFilePath(t, r.m, name)
	djangotest.AssertEqual(t, relpath, wantPath)
	content := r.read(t, relpath)
	for _, text := range in {
		assertIn(t, content, text)
	}
	for _, text := range notIn {
		assertNotIn(t, content, text)
	}
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_return
func TestHashedFilesTemplateTagReturn(t *testing.T) {
	r := newManifestRun(t, nil)
	assertStaticRaises(t, r.m, "does/not/exist.png", staticfiles.ErrMissingEntry)
	assertStaticRenders(t, r.m, "test/file.txt", "/static/test/file.dad0999e4f8f.txt", false)
	assertStaticRenders(t, r.m, "test/file.txt", "/static/test/file.dad0999e4f8f.txt", true)
	assertStaticRenders(t, r.m, "cached/styles.css", "/static/cached/styles.5e0040571e1a.css", false)
	assertStaticRenders(t, r.m, "path/", "/static/path/", false)
	assertStaticRenders(t, r.m, "path/?query", "/static/path/?query", false)
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_simple_content
func TestHashedFilesTemplateTagSimpleContent(t *testing.T) {
	checkHashedContent(t, "cached/styles.css", "cached/styles.5e0040571e1a.css",
		[]string{"other.d41d8cd98f00.css"}, []string{"cached/other.css"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_path_ignored_completely
func TestHashedFilesPathIgnoredCompletely(t *testing.T) {
	checkHashedContent(t, "cached/css/ignored.css", "cached/css/ignored.55e7c226dda1.css",
		[]string{"#foobar", "http:foobar", "https:foobar", "data:foobar", "chrome:foobar", "//foobar", "url()"}, nil)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_path_with_querystring
func TestHashedFilesPathWithQuerystring(t *testing.T) {
	r := newManifestRun(t, nil)
	djangotest.AssertEqual(t, hashedFilePath(t, r.m, "cached/styles.css?spam=eggs"),
		"cached/styles.5e0040571e1a.css?spam=eggs")
	content := r.read(t, "cached/styles.5e0040571e1a.css")
	assertNotIn(t, content, "cached/other.css")
	assertIn(t, content, "other.d41d8cd98f00.css")
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_path_with_fragment
func TestHashedFilesPathWithFragment(t *testing.T) {
	r := newManifestRun(t, nil)
	djangotest.AssertEqual(t, hashedFilePath(t, r.m, "cached/styles.css#eggs"), "cached/styles.5e0040571e1a.css#eggs")
	content := r.read(t, "cached/styles.5e0040571e1a.css")
	assertNotIn(t, content, "cached/other.css")
	assertIn(t, content, "other.d41d8cd98f00.css")
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_path_with_querystring_and_fragment
func TestHashedFilesPathWithQuerystringAndFragment(t *testing.T) {
	checkHashedContent(t, "cached/css/fragments.css", "cached/css/fragments.7fe344dee895.css", []string{
		"fonts/font.b9b105392eb8.eot?#iefix",
		"fonts/font.b8d603e42714.svg#webfontIyfZbseF",
		"fonts/font.b8d603e42714.svg#path/to/../../fonts/font.svg",
		"data:font/woff;charset=utf-8;base64,d09GRgABAAAAADJoAA0AAAAAR2QAAQAAAAAAAAAAAAA",
		"#default#VML",
	}, nil)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_absolute
func TestHashedFilesTemplateTagAbsolute(t *testing.T) {
	checkHashedContent(t, "cached/absolute.css", "cached/absolute.eb04def9f9a4.css", []string{
		"/static/cached/styles.5e0040571e1a.css",
		"/static/styles_root.401f2509a628.css",
		"/static/cached/img/relative.acae32e4532b.png",
	}, []string{"/static/cached/styles.css", "/static/styles_root.css"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_absolute_root
func TestHashedFilesTemplateTagAbsoluteRoot(t *testing.T) {
	checkHashedContent(t, "absolute_root.css", "absolute_root.f821df1b64f7.css",
		[]string{"/static/styles_root.401f2509a628.css"}, []string{"/static/styles_root.css"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_relative
func TestHashedFilesTemplateTagRelative(t *testing.T) {
	checkHashedContent(t, "cached/relative.css", "cached/relative.c3e9e1ea6f2e.css",
		[]string{`url("img/relative.acae32e4532b.png")`, "../cached/styles.5e0040571e1a.css"},
		[]string{"../cached/styles.css", `@import "styles.css"`, "url(img/relative.png)"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_import_replacement
func TestHashedFilesImportReplacement(t *testing.T) {
	checkHashedContent(t, "cached/import.css", "cached/import.f53576679e5a.css",
		[]string{`import url("styles.5e0040571e1a.css")`}, nil)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_deep_relative
func TestHashedFilesTemplateTagDeepRelative(t *testing.T) {
	checkHashedContent(t, "cached/css/window.css", "cached/css/window.5d5c10836967.css",
		[]string{`url("img/window.acae32e4532b.png")`}, []string{"url(img/window.png)"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_template_tag_url
func TestHashedFilesTemplateTagURL(t *testing.T) {
	checkHashedContent(t, "cached/url.css", "cached/url.902310b73412.css", []string{"https://"}, nil)
}

// collectFailure is call_command("collectstatic", verbosity=0, stderr=err)
// with a manifest and STATICFILES_DIRS set to one directory of testdata, the
// only finder. It returns what the command wrote to stderr and the error.
func collectFailure(t *testing.T, dir string) (string, error) {
	t.Helper()
	root := t.TempDir()
	var out, errOut strings.Builder
	_, err := staticfiles.Collect(staticfiles.NewFinder(staticfiles.DirSource(testdataDir(t, dir))), staticfiles.CollectOptions{
		Root:           root,
		Out:            &out,
		ErrOut:         &errOut,
		Manifest:       staticfiles.NewManifest(root, "/static/"),
		IgnorePatterns: []string{"*.ignoreme"},
	})
	return errOut.String(), err
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_import_loop
func TestHashedFilesImportLoop(t *testing.T) {
	stderr, err := collectFailure(t, "loop")
	djangotest.AssertErrorIs(t, err, staticfiles.ErrMaxPasses)
	if err != nil {
		assertIn(t, err.Error(), "Max post-process passes exceeded")
	}
	djangotest.AssertEqual(t, stderr, "Post-processing 'bar.css, foo.css' failed!\n\n")
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_post_processing
// Go: CollectResult is the stats of Command.collect.
func TestHashedFilesPostProcessing(t *testing.T) {
	r := newManifestRun(t, nil)
	var out strings.Builder
	result, err := staticfiles.Collect(r.finder, staticfiles.CollectOptions{
		Root:           r.root,
		Out:            &out,
		Manifest:       r.m,
		IgnorePatterns: []string{"*.ignoreme"},
	})
	if err != nil {
		t.Fatalf("collectstatic: %v", err)
	}
	djangotest.AssertIn(t, "cached/css/window.css", result.PostProcessed)
	djangotest.AssertIn(t, "cached/css/img/window.png", result.Unmodified)
	djangotest.AssertIn(t, "test/nonascii.css", result.PostProcessed)
	// No file should be yielded twice.
	djangotest.AssertEqual(t, len(slices.Compact(slices.Sorted(slices.Values(result.PostProcessed)))), len(result.PostProcessed))
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_import_case_insensitive
func TestHashedFilesCSSImportCaseInsensitive(t *testing.T) {
	checkHashedContent(t, "cached/styles_insensitive.css", "cached/styles_insensitive.3fa427592a53.css",
		[]string{"other.d41d8cd98f00.css"}, []string{"cached/other.css"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_data_uri_with_nested_url
func TestHashedFilesCSSDataURIWithNestedURL(t *testing.T) {
	r := newManifestRun(t, nil)
	relpath := hashedFilePath(t, r.m, "cached/data_uri_with_nested_url.css")
	assertIn(t, r.read(t, relpath), `url("data:image/svg+xml,url(%23b) url(%23c)")`)
	assertPostCondition(t, r.m)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_source_map
func TestHashedFilesCSSSourceMap(t *testing.T) {
	checkHashedContent(t, "cached/source_map.css", "cached/source_map.b2fceaf426aa.css",
		[]string{"/*# sourceMappingURL=source_map.css.99914b932bd3.map */"},
		[]string{"/*# sourceMappingURL=source_map.css.map*/"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_source_map_tabs
func TestHashedFilesCSSSourceMapTabs(t *testing.T) {
	checkHashedContent(t, "cached/source_map_tabs.css", "cached/source_map_tabs.b2fceaf426aa.css",
		[]string{"/*# sourceMappingURL=source_map.css.99914b932bd3.map */"},
		[]string{"/*#\tsourceMappingURL=source_map.css.map\t*/"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_source_map_sensitive
func TestHashedFilesCSSSourceMapSensitive(t *testing.T) {
	checkHashedContent(t, "cached/source_map_sensitive.css", "cached/source_map_sensitive.456683f2106f.css",
		[]string{"/*# sOuRcEMaPpInGURL=source_map.css.map */"},
		[]string{"/*# sourceMappingURL=source_map.css.99914b932bd3.map */"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_css_source_map_data_uri
func TestHashedFilesCSSSourceMapDataURI(t *testing.T) {
	checkHashedContent(t, "cached/source_map_data_uri.css", "cached/source_map_data_uri.3166be10260d.css",
		[]string{"/*# sourceMappingURL=data:application/json;charset=utf8;base64,eyJ2ZXJzaW9uIjozLCJzb3VyY2VzIjpbIl9zcmMv*/"}, nil)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_js_source_map
func TestHashedFilesJSSourceMap(t *testing.T) {
	checkHashedContent(t, "cached/source_map.js", "cached/source_map.cd45b8534a87.js",
		[]string{"//# sourceMappingURL=source_map.js.99914b932bd3.map"},
		[]string{"//# sourceMappingURL=source_map.js.map"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_js_source_map_trailing_whitespace
func TestHashedFilesJSSourceMapTrailingWhitespace(t *testing.T) {
	checkHashedContent(t, "cached/source_map_trailing_whitespace.js",
		"cached/source_map_trailing_whitespace.cd45b8534a87.js",
		[]string{"//# sourceMappingURL=source_map.js.99914b932bd3.map"},
		[]string{"//# sourceMappingURL=source_map.js.map\t "})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_js_source_map_sensitive
func TestHashedFilesJSSourceMapSensitive(t *testing.T) {
	checkHashedContent(t, "cached/source_map_sensitive.js", "cached/source_map_sensitive.5da96fdd3cb3.js",
		[]string{"//# sOuRcEMaPpInGURL=source_map.js.map"},
		[]string{"//# sourceMappingURL=source_map.js.99914b932bd3.map"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_js_source_map_data_uri
func TestHashedFilesJSSourceMapDataURI(t *testing.T) {
	checkHashedContent(t, "cached/source_map_data_uri.js", "cached/source_map_data_uri.a68d23cbf6dd.js",
		[]string{"//# sourceMappingURL=data:application/json;charset=utf8;base64,eyJ2ZXJzaW9uIjozLCJzb3VyY2VzIjpbIl9zcmMv"}, nil)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_post_processing_failure
// Go: the error of the missing reference matches fs.ErrNotExist.
func TestHashedFilesPostProcessingFailure(t *testing.T) {
	stderr, err := collectFailure(t, "faulty")
	djangotest.AssertErrorIs(t, err, fs.ErrNotExist)
	djangotest.AssertEqual(t, stderr, "Post-processing 'faulty.css' failed!\n\n")
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_post_processing_nonutf8
// Go: ErrNotUTF8 stands for UnicodeDecodeError.
func TestHashedFilesPostProcessingNonutf8(t *testing.T) {
	stderr, err := collectFailure(t, "nonutf8")
	djangotest.AssertErrorIs(t, err, staticfiles.ErrNotUTF8)
	djangotest.AssertEqual(t, stderr, "Post-processing 'nonutf8.css' failed!\n\n")
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestExtraPatternsStorage.test_multi_extension_patterns
func TestExtraPatternsStorageMultiExtensionPatterns(t *testing.T) {
	r := newManifestRun(t, func(m *staticfiles.Manifest) {
		m.Patterns = append(m.Patterns, staticfiles.Pattern{
			Glob:     "*.js",
			Regexp:   regexp.MustCompile(`(?i)(?P<matched>url\(['"]{0,1}\s*(?P<url>.*?)["']{0,1}\))`),
			Template: `JS_URL("%(url)s")`,
		})
	})
	// CSS files shouldn't be touched by JS patterns.
	relpath := hashedFilePath(t, r.m, "cached/import.css")
	djangotest.AssertEqual(t, relpath, "cached/import.f53576679e5a.css")
	assertIn(t, r.read(t, relpath), `import url("styles.5e0040571e1a.css")`)
	// Confirm JS patterns have been applied to JS files.
	relpath = hashedFilePath(t, r.m, "cached/test.js")
	djangotest.AssertEqual(t, relpath, "cached/test.388d7a790d46.js")
	assertIn(t, r.read(t, relpath), `JS_URL("import.f53576679e5a.css")`)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_exists
func TestCollectionManifestStorageManifestExists(t *testing.T) {
	r := newManifestRun(t, nil)
	if _, err := os.Stat(filepath.Join(r.root, staticfiles.ManifestName)); err != nil {
		t.Errorf("manifest file: %v", err)
	}
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_does_not_exist
// Go: Read returns an error that matches fs.ErrNotExist where Django returns None.
func TestCollectionManifestStorageManifestDoesNotExist(t *testing.T) {
	r := newManifestRun(t, nil)
	r.m.Name = "does.not.exist.json"
	_, err := r.m.Read()
	djangotest.AssertErrorIs(t, err, fs.ErrNotExist)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_does_not_ignore_permission_error
// Go: a manifest file without read permission stands for the mocked open.
func TestCollectionManifestStorageManifestDoesNotIgnorePermissionError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads files without read permission")
	}
	r := newManifestRun(t, nil)
	if err := os.Chmod(filepath.Join(r.root, staticfiles.ManifestName), 0); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	_, err := r.m.Read()
	djangotest.AssertErrorIs(t, err, fs.ErrPermission)
	djangotest.AssertErrorIs(t, r.m.Load(), fs.ErrPermission)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_loaded_cache
func TestCollectionManifestStorageLoadedCache(t *testing.T) {
	r := newManifestRun(t, nil)
	if len(r.m.Paths()) == 0 {
		t.Error("the manifest is empty")
	}
	content, err := r.m.Read()
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	assertIn(t, string(content), `"version": "`+staticfiles.ManifestVersion+`"`)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_parse_cache
func TestCollectionManifestStorageParseCache(t *testing.T) {
	r := newManifestRun(t, nil)
	djangotest.AssertEqual(t, loadManifest(t, r.m).Paths(), r.m.Paths())
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_clear_empties_manifest
func TestCollectionManifestStorageClearEmptiesManifest(t *testing.T) {
	r := newManifestRun(t, nil)
	clearFile := r.addClearedFile(t)
	const cleared = "test/cleared.txt"
	// collect the additional file
	r.collect(t, staticfiles.CollectOptions{})
	if _, ok := r.m.Paths()[cleared]; !ok {
		t.Errorf("%s not in the manifest", cleared)
	}
	if _, ok := loadManifest(t, r.m).Paths()[cleared]; !ok {
		t.Errorf("%s not in the manifest file", cleared)
	}
	if _, err := os.Stat(filepath.Join(r.root, "test", "cleared.txt")); err != nil {
		t.Errorf("collected file: %v", err)
	}
	// delete the original file form the app, collect with clear
	if err := os.Remove(clearFile); err != nil {
		t.Fatalf("remove: %v", err)
	}
	r.collect(t, staticfiles.CollectOptions{Clear: true})
	assertFileNotFound(t, staticRoot(r.root), cleared)
	if _, ok := r.m.Paths()[cleared]; ok {
		t.Errorf("%s still in the manifest", cleared)
	}
	if _, ok := loadManifest(t, r.m).Paths()[cleared]; ok {
		t.Errorf("%s still in the manifest file", cleared)
	}
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_missing_entry
// Go: the messages are checked on the errors of Manifest.URL, which the
// render errors wrap.
func TestCollectionManifestStorageMissingEntry(t *testing.T) {
	r := newManifestRun(t, nil)
	const missing = "cached/missing.css"
	if _, ok := r.m.Paths()[missing]; ok {
		t.Fatalf("%s in the manifest", missing)
	}
	// File name not found in manifest
	assertStaticRaises(t, r.m, missing, staticfiles.ErrMissingEntry)
	if _, err := r.m.URL(missing); err != nil {
		assertIn(t, err.Error(), "Missing staticfiles manifest entry for '"+missing+"'")
	}
	r.m.Strict = false
	// File doesn't exist on disk
	assertStaticRaises(t, r.m, missing, fs.ErrNotExist)
	if _, err := r.m.URL(missing); err != nil {
		assertIn(t, err.Error(), "The file '"+missing+"' could not be found")
	}
	if err := os.WriteFile(filepath.Join(r.root, "cached", "missing.css"), []byte("Found"), 0o644); err != nil {
		t.Fatalf("save: %v", err)
	}
	// File exists on disk
	hashedFilePath(t, r.m, missing)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_intermediate_files
func TestCollectionManifestStorageIntermediateFiles(t *testing.T) {
	r := newManifestRun(t, nil)
	entries, err := os.ReadDir(filepath.Join(r.root, "cached"))
	if err != nil {
		t.Fatalf("listdir: %v", err)
	}
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "relative.") {
			count++
		}
	}
	// Intermediate files shouldn't be created for reference.
	djangotest.AssertEqual(t, count, 2)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_hash
func TestCollectionManifestStorageManifestHash(t *testing.T) {
	r := newManifestRun(t, nil)
	clearFile := r.addClearedFile(t)
	// Collect the additional file.
	r.collect(t, staticfiles.CollectOptions{})
	orig := loadManifest(t, r.m).Hash()
	djangotest.AssertNotEqual(t, orig, "")
	djangotest.AssertEqual(t, r.m.Hash(), orig)
	// Saving doesn't change the hash.
	if err := r.m.Save(); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	djangotest.AssertEqual(t, r.m.Hash(), orig)
	// Delete the original file from the app, collect with clear.
	if err := os.Remove(clearFile); err != nil {
		t.Fatalf("remove: %v", err)
	}
	r.collect(t, staticfiles.CollectOptions{Clear: true})
	// Hash is changed.
	djangotest.AssertNotEqual(t, loadManifest(t, r.m).Hash(), orig)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_hash_v1
func TestCollectionManifestStorageManifestHashV1(t *testing.T) {
	r := newManifestRun(t, nil)
	r.m.Name = "staticfiles_v1.json"
	v1 := loadManifest(t, r.m)
	djangotest.AssertEqual(t, v1.Hash(), "")
	djangotest.AssertEqual(t, v1.Paths(), map[string]string{"dummy.txt": "dummy.txt"})
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorage.test_manifest_file_consistent_content
// Go: a map has no order to reverse; saving the same mapping again stands
// for the reordered hashed_files.
func TestCollectionManifestStorageManifestFileConsistentContent(t *testing.T) {
	r := newManifestRun(t, nil)
	original, err := r.m.Read()
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := r.m.Save(); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	saved, err := r.m.Read()
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	// The manifest file content should not change.
	djangotest.AssertEqual(t, string(saved), string(original))
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionManifestStorageStaticUrlSlash.test_protocol_relative_url_ignored
func TestCollectionManifestStorageStaticURLSlashProtocolRelativeURLIgnored(t *testing.T) {
	root := t.TempDir()
	m := staticfiles.NewManifest(root, "/")
	runCollectstatic(t, staticfiles.NewFinder(staticfiles.DirSource(testdataDir(t, "static_url_slash"))),
		staticfiles.CollectOptions{Root: root, Manifest: m})
	relpath := hashedFilePath(t, m, "ignored.css")
	djangotest.AssertEqual(t, relpath, "ignored.61707f5f4942.css")
	assertFileContains(t, staticRoot(root), relpath, "//foobar")
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionNoneHashStorage.test_hashed_name
// Go: an empty hash stands for the None of file_hash.
func TestCollectionNoneHashStorageHashedName(t *testing.T) {
	r := newManifestRun(t, func(m *staticfiles.Manifest) {
		m.FileHash = func(string, io.Reader) (string, error) { return "", nil }
	})
	djangotest.AssertEqual(t, hashedFilePath(t, r.m, "cached/styles.css"), "cached/styles.css")
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionNoPostProcessReplacedPaths.test_collectstatistic_no_post_process_replaced_paths
func TestCollectionNoPostProcessReplacedPaths(t *testing.T) {
	r := newManifestSetup(t, func(m *staticfiles.Manifest) { m.MaxPasses = 0 })
	out := r.collect(t, staticfiles.CollectOptions{Verbosity: 1})
	assertIn(t, out, "post-processed")
}

// simpleStorage is Django's SimpleStorage: every hash is "deploy12345".
func simpleStorage(m *staticfiles.Manifest) {
	m.FileHash = func(string, io.Reader) (string, error) { return "deploy12345", nil }
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionSimpleStorage.test_template_tag_return
func TestCollectionSimpleStorageTemplateTagReturn(t *testing.T) {
	r := newManifestRun(t, simpleStorage)
	assertStaticRaises(t, r.m, "does/not/exist.png", staticfiles.ErrMissingEntry)
	assertStaticRenders(t, r.m, "test/file.txt", "/static/test/file.deploy12345.txt", false)
	assertStaticRenders(t, r.m, "cached/styles.css", "/static/cached/styles.deploy12345.css", false)
	assertStaticRenders(t, r.m, "path/", "/static/path/", false)
	assertStaticRenders(t, r.m, "path/?query", "/static/path/?query", false)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionSimpleStorage.test_template_tag_simple_content
func TestCollectionSimpleStorageTemplateTagSimpleContent(t *testing.T) {
	r := newManifestRun(t, simpleStorage)
	relpath := hashedFilePath(t, r.m, "cached/styles.css")
	djangotest.AssertEqual(t, relpath, "cached/styles.deploy12345.css")
	content := r.read(t, relpath)
	assertNotIn(t, content, "cached/other.css")
	assertIn(t, content, "other.deploy12345.css")
}

// jsModuleStorage is Django's JSModuleImportAggregationManifestStorage.
func jsModuleStorage(m *staticfiles.Manifest) {
	m.Patterns = append(m.Patterns, staticfiles.JSModulePatterns...)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionJSModuleImportAggregationManifestStorage.test_module_import
func TestCollectionJSModuleImportAggregationManifestStorageModuleImport(t *testing.T) {
	r := newManifestRun(t, jsModuleStorage)
	relpath := hashedFilePath(t, r.m, "cached/module.js")
	djangotest.AssertEqual(t, relpath, "cached/module.4326210cf0bd.js")
	tests := []string{
		// Relative imports.
		`import testConst from "./module_test.477bbebe77f0.js";`,
		`import relativeModule from "../nested/js/nested.866475c46bb4.js";`,
		`import { firstConst, secondConst } from "./module_test.477bbebe77f0.js";`,
		// Absolute import.
		`import rootConst from "/static/absolute_root.5586327fe78c.js";`,
		// Dynamic import.
		`const dynamicModule = import("./module_test.477bbebe77f0.js");`,
		// Creating a module object.
		`import * as NewModule from "./module_test.477bbebe77f0.js";`,
		// Creating a minified module object.
		`import*as m from "./module_test.477bbebe77f0.js";`,
		`import* as m from "./module_test.477bbebe77f0.js";`,
		`import *as m from "./module_test.477bbebe77f0.js";`,
		`import*  as  m from "./module_test.477bbebe77f0.js";`,
		// Aliases.
		`import { testConst as alias } from "./module_test.477bbebe77f0.js";`,
		"import {\n" +
			"    firstVar1 as firstVarAlias,\n" +
			"    $second_var_2 as secondVarAlias\n" +
			`} from "./module_test.477bbebe77f0.js";`,
	}
	content := r.read(t, relpath)
	for _, moduleImport := range tests {
		t.Run(moduleImport, func(t *testing.T) {
			assertIn(t, content, moduleImport)
		})
	}
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionJSModuleImportAggregationManifestStorage.test_aggregating_modules
func TestCollectionJSModuleImportAggregationManifestStorageAggregatingModules(t *testing.T) {
	r := newManifestRun(t, jsModuleStorage)
	relpath := hashedFilePath(t, r.m, "cached/module.js")
	djangotest.AssertEqual(t, relpath, "cached/module.4326210cf0bd.js")
	tests := []string{
		`export * from "./module_test.477bbebe77f0.js";`,
		`export { testConst } from "./module_test.477bbebe77f0.js";`,
		"export {\n" +
			"    firstVar as firstVarAlias,\n" +
			"    secondVar as secondVarAlias\n" +
			`} from "./module_test.477bbebe77f0.js";`,
	}
	content := r.read(t, relpath)
	for _, moduleImport := range tests {
		t.Run(moduleImport, func(t *testing.T) {
			assertIn(t, content, moduleImport)
		})
	}
}

// customManifest is the setUp of TestCustomManifestStorage: a manifest whose
// file lives in a directory of its own and holds a version but no paths. It
// returns the manifest, the path of its file and the content written.
func customManifest(t *testing.T) (*staticfiles.Manifest, string, string) {
	t.Helper()
	m := staticfiles.NewManifest(t.TempDir(), "/static/")
	m.Dir = t.TempDir()
	file := filepath.Join(m.Dir, m.Name)
	// Manifest without paths.
	content := `{"version": "` + staticfiles.ManifestVersion + `"}`
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return m, file, content
}

// assertNewManifest checks the manifest file that Save wrote in place of
// the one of customManifest.
func assertNewManifest(t *testing.T, m *staticfiles.Manifest, file, old string) {
	t.Helper()
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("manifest file: %v", err)
	}
	data, err := m.Read()
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if _, ok := manifest["paths"]; !ok {
		t.Errorf("no paths in %s", data)
	}
	djangotest.AssertNotEqual(t, string(data), old)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCustomManifestStorage.test_read_manifest
func TestCustomManifestStorageReadManifest(t *testing.T) {
	m, _, content := customManifest(t)
	data, err := m.Read()
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	djangotest.AssertEqual(t, string(data), content)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCustomManifestStorage.test_read_manifest_nonexistent
// Go: Read returns an error that matches fs.ErrNotExist where Django returns None.
func TestCustomManifestStorageReadManifestNonexistent(t *testing.T) {
	m, file, _ := customManifest(t)
	if err := os.Remove(file); err != nil {
		t.Fatalf("remove: %v", err)
	}
	_, err := m.Read()
	djangotest.AssertErrorIs(t, err, fs.ErrNotExist)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCustomManifestStorage.test_save_manifest_override
func TestCustomManifestStorageSaveManifestOverride(t *testing.T) {
	m, file, content := customManifest(t)
	if err := m.Save(); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	assertNewManifest(t, m, file, content)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCustomManifestStorage.test_save_manifest_create
func TestCustomManifestStorageSaveManifestCreate(t *testing.T) {
	m, file, content := customManifest(t)
	if err := os.Remove(file); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := m.Save(); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	assertNewManifest(t, m, file, content)
}

// Ported from Django: tests/staticfiles_tests/test_storage.py::TestCollectionHashedFilesCache.test_file_change_after_collectstatic
func TestCollectionHashedFilesCacheFileChangeAfterCollectstatic(t *testing.T) {
	r := newManifestRun(t, nil)
	// Create initial static files.
	dir := r.addDir(t, map[string]string{
		"test/foo.png": "foo",
		"test/bar.css": "url(\"foo.png\")\nurl(\"xyz.png\")",
		"test/xyz.png": "xyz",
	})
	var stderr strings.Builder
	// First collectstatic run.
	r.collect(t, staticfiles.CollectOptions{ErrOut: &stderr})
	content := r.read(t, hashedFilePath(t, r.m, "test/bar.css"))
	assertIn(t, content, "foo.acbd18db4cc2.png")
	assertIn(t, content, "xyz.d16fb36f0911.png")
	// Change the contents of the png files.
	for _, name := range []string{"foo.png", "xyz.png"} {
		if err := os.WriteFile(filepath.Join(dir, "test", name), []byte("new content of file to change its hash"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	// The hashes of the png files in the CSS file are updated after
	// a second collectstatic.
	r.collect(t, staticfiles.CollectOptions{ErrOut: &stderr})
	content = r.read(t, hashedFilePath(t, r.m, "test/bar.css"))
	assertIn(t, content, "foo.57a5cb9ba68d.png")
	assertIn(t, content, "xyz.57a5cb9ba68d.png")
}
