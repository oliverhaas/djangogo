package commands_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/contrib/staticfiles"
	"github.com/oliverhaas/djangogo/templates"
)

// The tests in this file run collectstatic with STATICFILES_STORAGE set to
// the manifest storage, Django's ManifestStaticFilesStorage in
// STORAGES["staticfiles"]. The ports in the staticfiles package give the
// manifest to Collect; these go through the setting and the command.

// useManifestStorage selects the manifest storage. The function of
// {% static %} that New sets is global, so the cleanup restores the default.
func useManifestStorage(t *testing.T) func(*conf.Settings) {
	t.Helper()
	t.Cleanup(func() { templates.SetStaticURLFunc(nil) })
	return func(s *conf.Settings) { s.StaticFilesStorage = conf.StaticFilesStorageManifest }
}

// collectstaticManifest runs collectstatic with Django's run_collectstatic
// arguments and the extra ones.
func collectstaticManifest(t *testing.T, f *staticFixture, extra ...string) {
	t.Helper()
	args := append([]string{"collectstatic", "--noinput", "--ignore", "*.ignoreme"}, extra...)
	if err := f.app.Execute(args); err != nil {
		t.Fatal(err)
	}
}

// TestCollectstaticVerbosity1WithPostProcess post-processes without saying
// so at verbosity 1.
//
// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionVerbosity.test_verbosity_1_with_post_process
// Go: through the command; it also checks that the manifest was written, as
// the message is missing without post-processing too.
func TestCollectstaticVerbosity1WithPostProcess(t *testing.T) {
	f := newStaticFixtureWith(t, true, "", useManifestStorage(t))
	collectstaticManifest(t, f, "-v", "1")
	assertOutput(t, f.out.String(), "Post-processed", false)
	if !f.exists(staticfiles.ManifestName) {
		t.Errorf("%s was not written", staticfiles.ManifestName)
	}
}

// TestCollectstaticVerbosity2WithPostProcess reports each post-processed
// file at verbosity 2.
//
// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionVerbosity.test_verbosity_2_with_post_process
// Go: through the command.
func TestCollectstaticVerbosity2WithPostProcess(t *testing.T) {
	f := newStaticFixtureWith(t, true, "", useManifestStorage(t))
	collectstaticManifest(t, f, "-v", "2")
	assertOutput(t, f.out.String(), "Post-processed", true)
}

// TestCollectstaticNoPostProcess copies the files as they are under
// --no-post-process: no hashed copies and no manifest.
//
// No Django test exists: --no-post-process with the manifest storage.
func TestCollectstaticNoPostProcess(t *testing.T) {
	f := newStaticFixtureWith(t, true, "", useManifestStorage(t))
	collectstaticManifest(t, f, "--no-post-process")
	if f.exists(staticfiles.ManifestName) {
		t.Errorf("%s was written", staticfiles.ManifestName)
	}
	entries, err := os.ReadDir(filepath.Join(f.root, "test"))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"file.txt", "other.css"}; !slices.Equal(names, want) {
		t.Errorf("collected %v, want %v", names, want)
	}
}

// TestCollectstaticDryRunManifestStaticFilesStorage creates nothing in
// STATIC_ROOT under --dry-run with the manifest storage.
//
// Ported from Django: tests/staticfiles_tests/test_management.py::TestNoFilesCreated.test_no_files_created
// Go: this is the run of TestCollectionDryRunManifestStaticFilesStorage
// through the command.
func TestCollectstaticDryRunManifestStaticFilesStorage(t *testing.T) {
	f := newStaticFixtureWith(t, true, "", useManifestStorage(t))
	collectstaticManifest(t, f, "--dry-run")
	entries, err := os.ReadDir(f.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("STATIC_ROOT holds %d entries, want none", len(entries))
	}
}

// TestCollectstaticPostProcessingFailure names the file whose
// post-processing failed on the stderr of the command.
//
// Ported from Django: tests/staticfiles_tests/test_storage.py::TestHashedFiles.test_post_processing_failure
// Go: through the command, which gives its stderr to Collect; the port in
// staticfiles gives Collect a buffer.
func TestCollectstaticPostProcessingFailure(t *testing.T) {
	faulty, err := filepath.Abs(filepath.Join("..", "..", "contrib", "staticfiles", "testdata", "project", "faulty"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := useManifestStorage(t)
	f := newStaticFixtureWith(t, true, "", func(s *conf.Settings) {
		manifest(s)
		s.StaticFilesDirs = []string{faulty}
	})
	err = f.app.Execute([]string{"collectstatic", "--noinput", "-v", "0"})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want one that matches fs.ErrNotExist", err)
	}
	if want := "Post-processing 'faulty.css' failed!\n\n"; f.errb.String() != want {
		t.Errorf("Err = %q, want %q", f.errb.String(), want)
	}
}

// TestCollectionHelpSubcommandMissingSettingsDontPreventHelp prints the help
// of collectstatic without a STATIC_ROOT.
//
// Ported from Django: tests/staticfiles_tests/test_management.py::TestCollectionHelpSubcommand.test_missing_settings_dont_prevent_help
// Go: Execute of an application without StaticRoot stands for manage.py with
// settings that lack STATIC_ROOT.
func TestCollectionHelpSubcommandMissingSettingsDontPreventHelp(t *testing.T) {
	f := newStaticFixture(t, false, "")
	if err := f.app.Execute([]string{"help", "collectstatic"}); err != nil {
		t.Fatal(err)
	}
	if f.errb.Len() != 0 {
		t.Errorf("Err = %q, want nothing", f.errb.String())
	}
	assertOutput(t, f.out.String(), "Collect static files in a single location.", true)
}

// TestStaticManifestResolvesStaticTag makes {% static %} write the hashed
// names: at once after collectstatic, which updates the manifest of the
// application, and in a new application, which loads the manifest file.
//
// No Django test exists: the application wiring of STORAGES["staticfiles"].
func TestStaticManifestResolvesStaticTag(t *testing.T) {
	f := newStaticFixtureWith(t, true, "", useManifestStorage(t))
	if f.app.StaticManifest == nil {
		t.Fatal("StaticManifest is nil with the manifest storage")
	}
	collectstaticManifest(t, f, "-v", "0")
	hashed := f.app.StaticManifest.Paths()["test/file.txt"]
	if hashed == "" || hashed == "test/file.txt" {
		t.Fatalf("hashed name of test/file.txt = %q", hashed)
	}
	want := "/static/" + hashed
	assertStaticURL(t, "test/file.txt", want)

	templates.SetStaticURLFunc(nil)
	app, err := djangogo.New(conf.Settings{
		SecretKey:          "k",
		StaticFilesDirs:    []string{f.src},
		StaticRoot:         f.root,
		StaticFilesStorage: conf.StaticFilesStorageManifest,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	assertStaticURL(t, "test/file.txt", want)
}

// TestStaticManifestInvalidFile makes {% static %} fail with the error of a
// manifest file that does not load, until collectstatic saves a new one.
//
// No Django test exists: the application wiring of STORAGES["staticfiles"].
func TestStaticManifestInvalidFile(t *testing.T) {
	manifest := useManifestStorage(t)
	f := newStaticFixtureWith(t, true, "", func(s *conf.Settings) {
		manifest(s)
		writeStaticFile(t, filepath.Join(s.StaticRoot, staticfiles.ManifestName), "not json")
	})
	if _, err := templates.StaticURL("test/file.txt"); !errors.Is(err, staticfiles.ErrInvalidManifest) {
		t.Errorf("error = %v, want one that matches ErrInvalidManifest", err)
	}
	collectstaticManifest(t, f, "-v", "0")
	assertStaticURL(t, "test/file.txt", "/static/"+f.app.StaticManifest.Paths()["test/file.txt"])
}

// TestStaticManifestDebug keeps the plain names of {% static %} under Debug,
// as Django's ManifestStaticFilesStorage.url does.
//
// No Django test exists: the application wiring of STORAGES["staticfiles"].
func TestStaticManifestDebug(t *testing.T) {
	manifest := useManifestStorage(t)
	f := newStaticFixtureWith(t, true, "", func(s *conf.Settings) {
		manifest(s)
		s.Debug = true
	})
	collectstaticManifest(t, f, "-v", "0")
	if !f.exists(staticfiles.ManifestName) {
		t.Errorf("%s was not written", staticfiles.ManifestName)
	}
	assertStaticURL(t, "test/file.txt", "/static/test/file.txt")
}

// TestStaticManifestStaticStorage leaves Application.StaticManifest nil and
// writes no manifest with the default storage.
//
// No Django test exists: the default of STORAGES["staticfiles"].
func TestStaticManifestStaticStorage(t *testing.T) {
	f := newStaticFixture(t, true, "")
	if f.app.StaticManifest != nil {
		t.Error("StaticManifest is set with the default storage")
	}
	collectstaticManifest(t, f, "-v", "0")
	if f.exists(staticfiles.ManifestName) {
		t.Errorf("%s was written", staticfiles.ManifestName)
	}
}

// assertStaticURL checks what {% static path %} writes.
func assertStaticURL(t *testing.T, path, want string) {
	t.Helper()
	got, err := templates.StaticURL(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("{%% static %q %%} = %q, want %q", path, got, want)
	}
}
