package autoreload_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/internal/autoreload"
	"github.com/oliverhaas/djangogo/manage"
)

// Most tests of Django's utils_tests/test_autoreload.py have no Go
// counterpart. "Python module files", "Python module paths" and "Python
// import errors": Django watches the files of the imported modules and of
// sys.path, and a module that fails to import; the go command lists the Go
// sources of the program, and a failed go build keeps the old server
// running. "Python interpreter arguments": the restarted child is the built
// binary (TestRestartWithReloaderManagePy). "server thread": Django serves in
// a thread of the reloader process, steps a generator and waits for the app
// registry there; the Go server is a child process of the supervisor.
// "no Watchman reloader": djangogo has only the StatReloader. "no
// watch_dir": watch_dir with glob patterns serves the autoreload_started
// signal of Python apps; the Go reloader watches the .go files of the
// program.
//
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_paths_are_pathlib_instances: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_zip_reload: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_bytecode_conversion_to_source: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_weakref_in_sys_module: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_module_without_spec: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_main_module_is_resolved: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_main_module_without_file_is_not_resolved: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_path_with_embedded_null_bytes: Python module files
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_check_errors: Python import errors
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestIterModulesAndFiles.test_check_errors_catches_all_exceptions: Python import errors
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestCheckErrors.test_mutates_error_files: Python import errors
// No Go counterpart: tests/utils_tests/test_autoreload.py::StartDjangoTests.test_check_errors_called: Python import errors
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_run_as_module: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_run_as_non_django_module: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_run_as_non_django_module_non_package: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_warnoptions: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_xoptions: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_exe_fallback: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_use_exe_when_main_spec: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_entrypoint_fallback: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_raises_runtimeerror: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestChildArguments.test_module_no_spec: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::RestartWithReloaderTests.test_python_m_django: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::RestartWithReloaderTests.test_propagates_unbuffered_from_parent: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::RestartWithReloaderTests.test_does_not_propagate_unbuffered_from_parent: Python interpreter arguments
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestUtilities.test_is_django_module: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestUtilities.test_is_django_path: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestCommonRoots.test_common_roots: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestSysPathDirectories.test_sys_paths_with_directories: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestSysPathDirectories.test_sys_paths_non_existing: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestSysPathDirectories.test_sys_paths_absolute: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestSysPathDirectories.test_sys_paths_directories: Python module paths
// No Go counterpart: tests/utils_tests/test_autoreload.py::GetReloaderTests.test_watchman_unavailable: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::GetReloaderTests.test_watchman_available: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watch_glob_ignores_non_existing_directories_two_levels: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watch_glob_uses_existing_parent_directories: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watch_glob_multiple_patterns: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watched_roots_contains_files: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watched_roots_contains_directory_globs: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_watched_roots_contains_sys_path: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_check_server_status: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_check_server_status_raises_error: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_check_availability: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_check_availability_lower_version: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_pywatchman_not_available: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_update_watches_raises_exceptions: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::WatchmanReloaderTests.test_setting_timeout_from_environment_variable: no Watchman reloader
// No Go counterpart: tests/utils_tests/test_autoreload.py::StartDjangoTests.test_echo_on_called: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::StartDjangoTests.test_starts_thread_with_args: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestRaiseLastException.test_no_exception: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestRaiseLastException.test_raises_exception: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestRaiseLastException.test_raises_custom_exception: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::TestRaiseLastException.test_raises_exception_with_context: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_run_loop_catches_stopiteration: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_run_loop_stop_and_return: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_wait_for_apps_ready_checks_for_exception: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_wait_for_apps_ready_without_exception: server thread
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_glob: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_multiple_globs: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_overlapping_globs: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_glob_recursive: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_multiple_recursive_globs: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_nested_glob_recursive: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::IntegrationTests.test_overlapping_glob_recursive: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_watch_dir_with_unresolvable_path: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_watch_with_glob: no watch_dir
// No Go counterpart: tests/utils_tests/test_autoreload.py::BaseReloaderTests.test_watch_files_with_recursive_glob: no watch_dir

// reloaderFiles returns a file that exists, with the current time as its
// modification time, and one that does not (the setUp of ReloaderTests).
func reloaderFiles(t *testing.T) (existing, nonexistent string) {
	t.Helper()
	dir := t.TempDir()
	existing = filepath.Join(dir, "test.go")
	if err := os.WriteFile(existing, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setMtime(t, existing, time.Now())
	return existing, filepath.Join(dir, "does_not_exist.go")
}

// setMtime sets the modification time of name.
func setMtime(t *testing.T, name string, mtime time.Time) {
	t.Helper()
	if err := os.Chtimes(name, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

// incrementMtime moves the modification time of name one second past now.
func incrementMtime(t *testing.T, name string) {
	t.Helper()
	setMtime(t, name, time.Now().Add(time.Second))
}

// watching returns a reloader that watches files.
func watching(files ...string) *autoreload.StatReloader {
	return &autoreload.StatReloader{Files: func() []string { return files }}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::StatReloaderTests.test_tick_does_not_trigger_twice
func TestStatReloaderTickDoesNotTriggerTwice(t *testing.T) {
	existing, _ := reloaderFiles(t)
	reloader := watching(existing)
	var changes int
	changes += len(reloader.Tick())
	incrementMtime(t, existing)
	changes += len(reloader.Tick())
	changes += len(reloader.Tick())
	if changes != 1 {
		t.Errorf("changes = %d, want 1", changes)
	}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::StatReloaderTests.test_snapshot_files_ignores_missing_files
func TestStatReloaderSnapshotFilesIgnoresMissingFiles(t *testing.T) {
	_, nonexistent := reloaderFiles(t)
	if snapshot := watching(nonexistent).Snapshot(); len(snapshot) != 0 {
		t.Errorf("snapshot = %v, want empty", snapshot)
	}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::StatReloaderTests.test_snapshot_files_updates
func TestStatReloaderSnapshotFilesUpdates(t *testing.T) {
	existing, _ := reloaderFiles(t)
	reloader := watching(existing)
	snapshot1 := reloader.Snapshot()
	if _, ok := snapshot1[existing]; !ok {
		t.Fatalf("snapshot = %v, want %s in it", snapshot1, existing)
	}
	incrementMtime(t, existing)
	snapshot2 := reloader.Snapshot()
	if snapshot1[existing].Equal(snapshot2[existing]) {
		t.Errorf("mtime = %v in both snapshots, want a change", snapshot1[existing])
	}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::StatReloaderTests.test_snapshot_files_with_duplicates
func TestStatReloaderSnapshotFilesWithDuplicates(t *testing.T) {
	existing, _ := reloaderFiles(t)
	snapshot := watching(existing, existing).Snapshot()
	if _, ok := snapshot[existing]; len(snapshot) != 1 || !ok {
		t.Errorf("snapshot = %v, want only %s", snapshot, existing)
	}
}

// TestStatReloaderTickSeesNewFile watches a file that appears after the first
// check. No Django test exists: Django finds new modules when they are
// imported, the Go reloader when Files lists them.
func TestStatReloaderTickSeesNewFile(t *testing.T) {
	existing, nonexistent := reloaderFiles(t)
	reloader := watching(existing, nonexistent)
	reloader.Tick()
	if err := os.WriteFile(nonexistent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if changed := reloader.Tick(); len(changed) != 0 {
		t.Errorf("changed = %v after the file appeared, want none: a file seen first is no change", changed)
	}
	incrementMtime(t, nonexistent)
	if changed := reloader.Tick(); !slices.Equal(changed, []string{nonexistent}) {
		t.Errorf("changed = %v, want [%s]", changed, nonexistent)
	}
}

// TestProgramOf derives the go build call from the build information. No
// Django test exists: Django restarts the interpreter with its own flags
// (TestChildArguments), a Go program is built again with its build settings.
func TestProgramOf(t *testing.T) {
	bi := &debug.BuildInfo{
		Path: "example.com/site",
		Settings: []debug.BuildSetting{
			{Key: "-buildmode", Value: "exe"},
			{Key: "-compiler", Value: "gc"},
			{Key: "-race", Value: "true"},
			{Key: "-tags", Value: "dev,sqlite"},
			{Key: "-ldflags", Value: "-X main.version=1 -s"},
			{Key: "CGO_ENABLED", Value: "1"},
			{Key: "CGO_CFLAGS", Value: "-O2 -g"},
			{Key: "GOARCH", Value: "amd64"},
			{Key: "vcs.revision", Value: "abc"},
		},
	}
	p, err := autoreload.ProgramOf(bi, "/src/site")
	if err != nil {
		t.Fatal(err)
	}
	wantFlags := []string{"-buildmode=exe", "-compiler=gc", "-race=true", "-tags=dev,sqlite", "-ldflags=-X main.version=1 -s"}
	if p.Dir != "/src/site" || p.Package != "example.com/site" || !slices.Equal(p.Flags, wantFlags) ||
		!slices.Equal(p.Env, []string{"CGO_ENABLED=1", "CGO_CFLAGS=-O2 -g"}) {
		t.Errorf("ProgramOf = %+v, want flags %q", p, wantFlags)
	}

	for _, path := range []string{"", "command-line-arguments"} {
		if _, err := autoreload.ProgramOf(&debug.BuildInfo{Path: path}, "/src"); err == nil {
			t.Errorf("ProgramOf(Path %q) = nil error, want one: there is no package to build", path)
		}
	}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::RestartWithReloaderTests.test_manage_py
func TestRestartWithReloaderManagePy(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "site")
	s := &autoreload.Supervisor{Exe: exe, Args: []string{"runserver"}}
	cmd := autoreload.ChildCommand(s, exe)
	if cmd.Path != exe || !slices.Equal(cmd.Args, []string{exe, "runserver"}) {
		t.Errorf("command = %s %q, want %s with the arguments of the program", cmd.Path, cmd.Args, exe)
	}
	if !slices.Contains(cmd.Env, "RUN_MAIN=true") {
		t.Errorf("environment = %q, want RUN_MAIN=true in it", cmd.Env)
	}
	if cmd.Stdin != os.Stdin || cmd.Stdout != os.Stdout || cmd.Stderr != os.Stderr {
		t.Error("the child does not use the standard streams of the program")
	}
}

// Ported from Django: tests/utils_tests/test_autoreload.py::RunWithReloaderTests.test_swallows_keyboard_interrupt
func TestRunWithReloaderSwallowsKeyboardInterrupt(t *testing.T) {
	h := supervise(t, nil, nil)
	h.expect("started site.exe")
	if err := h.interrupt(); err != nil {
		t.Errorf("Run = %v after an interrupt, want nil", err)
	}
	h.expect("interrupted site.exe")
}

// Ported from Django: tests/utils_tests/test_autoreload.py::RunWithReloaderTests.test_calls_sys_exit
func TestRunWithReloaderCallsSysExit(t *testing.T) {
	// Django's parent exits with the status of the child. The Go server
	// process exits with StopCode when it cannot go on, and the supervisor
	// then exits with status 1 without printing more.
	h := supervise(t, map[string]string{"site.exe": "exit:" + strconv.Itoa(autoreload.StopCode)}, nil)
	h.expect("started site.exe")
	err := h.wait()
	var quiet interface{ Quiet() bool }
	if !errors.As(err, &quiet) || !quiet.Quiet() {
		t.Errorf("Run = %v, want a quiet error", err)
	}
	if code := manage.ExitCode(err); code != 1 {
		t.Errorf("ExitCode = %d, want 1", code)
	}

	h = supervise(t, map[string]string{"site.exe": "exit:0"}, nil)
	h.expect("started site.exe")
	if err := h.wait(); err != nil {
		t.Errorf("Run = %v after the server exited with status 0, want nil", err)
	}
}
