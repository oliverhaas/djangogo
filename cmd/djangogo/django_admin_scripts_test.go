package main

import (
	"bytes"
	"strings"
	"testing"
)

// The tests in this file port the DjangoAdmin* classes of Django's
// tests/admin_scripts/tests.py, which run django-admin with and without a
// settings module. They are in package main, not in an external test
// package, since a main package cannot be imported: they call run, the
// main function without os.Exit.
//
// The djangogo command line has settings of its own and no apps. It has no
// --settings option and reads no settings module and no settings from the
// environment, so the tests of a settings module given on the command line
// or in DJANGO_SETTINGS_MODULE have no counterpart.

// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminNoSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminNoSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_builtin_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_custom_command_with_settings: the command line has no --settings option and no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_custom_command_with_environment: the command line reads no settings from the environment and has no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_builtin_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_custom_command_with_settings: the command line has no --settings option and no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_custom_command_with_environment: the command line reads no settings from the environment and has no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_builtin_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_custom_command_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_custom_command_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_builtin_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_custom_command_with_settings: the command line has no --settings option and no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_custom_command_with_environment: the command line reads no settings from the environment and has no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_builtin_with_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_custom_command_with_settings: the command line has no --settings option and no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_custom_command_with_environment: the command line reads no settings from the environment and has no apps with commands.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_builtin_with_bad_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_builtin_with_bad_environment: the command line reads no settings from the environment.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_builtin_with_settings: the command line has no --settings option.
// No Go counterpart: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_builtin_with_environment: the command line reads no settings from the environment.

// runDjangoAdmin runs the command line with args and returns its stdout and
// stderr, Django's run_django_admin.
func runDjangoAdmin(t *testing.T, args ...string) (out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	run(args, &o, &e)
	return o.String(), e.String()
}

// assertOutput fails when stream does not contain msg
// (AdminScriptTestCase.assertOutput).
func assertOutput(t *testing.T, stream, msg string) {
	t.Helper()
	if !strings.Contains(stream, msg) {
		t.Errorf("'%s' does not match actual output text '%s'", msg, stream)
	}
}

// assertNoOutput fails when stream is not empty
// (AdminScriptTestCase.assertNoOutput).
func assertNoOutput(t *testing.T, stream string) {
	t.Helper()
	if stream != "" {
		t.Errorf("Stream should be empty: actually contains '%s'", stream)
	}
}

// TestDjangoAdminBuiltinCommand: a built-in command that needs an app fails
// on the command line.
//
// Go: Django fails because no settings are configured. The djangogo command
// line runs with settings of its own and without apps, so check reports that
// the label names no installed app.
//
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminNoSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_builtin_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_builtin_command
func TestDjangoAdminBuiltinCommand(t *testing.T) {
	out, errOut := runDjangoAdmin(t, "check", "admin_scripts")

	assertNoOutput(t, out)
	assertOutput(t, errOut, "No installed app with label 'admin_scripts'.")
}

// TestDjangoAdminCustomCommand: the command line does not know the commands
// of the apps of a project.
//
// Go: Django adds "No Django settings specified." before the error; the
// command line has no settings to look for.
//
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminDefaultSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminFullPathDefaultSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminMinimalSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminAlternateSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminMultipleSettings.test_custom_command
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminSettingsDirectory.test_custom_command
func TestDjangoAdminCustomCommand(t *testing.T) {
	out, errOut := runDjangoAdmin(t, "noargs_command")

	assertNoOutput(t, out)
	assertOutput(t, errOut, "Unknown command: 'noargs_command'")
}

// TestDjangoAdminCommandsWithInvalidSettings: commands that need no settings
// run whatever the environment holds, and report their own errors.
//
// Go: Django points DJANGO_SETTINGS_MODULE at a missing module. The test
// sets a malformed settings variable instead, which a project would refuse;
// the command line reads none.
//
// Ported from Django: tests/admin_scripts/tests.py::DjangoAdminNoSettings.test_commands_with_invalid_settings
func TestDjangoAdminCommandsWithInvalidSettings(t *testing.T) {
	t.Setenv("DJANGOGO_DEBUG", "maybe")

	out, errOut := runDjangoAdmin(t, "startproject")

	assertNoOutput(t, out)
	assertOutput(t, errOut, "You must provide a project name")
}
