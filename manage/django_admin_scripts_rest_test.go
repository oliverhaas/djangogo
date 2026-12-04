package manage_test

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/oliverhaas/djangogo/manage"
)

// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_color_style: djangogo has no color styles (django.core.management.color) for the output of the commands.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_command_color: djangogo has no color styles and no OutputWrapper that styles a line.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_command_no_color: djangogo has no --no-color option.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_force_color_execute: djangogo has no --force-color option.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_force_color_command_init: djangogo has no color styles and no force_color for a command.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_no_color_force_color_mutually_exclusive_execute: djangogo has no --no-color and no --force-color option.
// TODO-PORT: tests/admin_scripts/tests.py::CommandTypes.test_no_color_force_color_mutually_exclusive_command_init: djangogo has no color styles and no no_color or force_color for a command.
// No Go counterpart: tests/admin_scripts/tests.py::CommandTypes.test_run_from_argv_closes_connections: the registry holds no connections; the main function of a project closes the databases with a deferred Application.Close after Run.

// customLabelCommand is the LabelCommand subclass of the custom label tests.
// djangogo has no LabelCommand type: a command reports its missing labels
// itself, as a usage error with the message it chooses.
type customLabelCommand struct {
	manage.Base
	// missingArgsMessage is Django's missing_args_message; empty stands for
	// None, which leaves the message of argparse.
	missingArgsMessage string
}

func (*customLabelCommand) Name() string           { return "custom_label_command" }
func (*customLabelCommand) Help() string           { return "" }
func (*customLabelCommand) Usage() string          { return "label [label ...]" }
func (*customLabelCommand) SkipSystemChecks() bool { return true }
func (*customLabelCommand) Flags(_ *flag.FlagSet)  {}

func (c *customLabelCommand) Run(labels []string) error {
	if len(labels) == 0 {
		msg := c.missingArgsMessage
		if msg == "" {
			msg = "the following arguments are required: label"
		}
		return &manage.UsageError{Msg: msg}
	}
	return nil
}

// TestCustomLabelCommandCustomMissingArgsMessage: a label command without a
// label reports its own message.
//
// Go: Django's call_command raises CommandError("Error: Missing
// argument."); Execute returns the usage error with argparse's prefix.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_custom_label_command_custom_missing_args_message
func TestCustomLabelCommandCustomMissingArgsMessage(t *testing.T) {
	r := newRegistry()
	mustRegister(t, r, &customLabelCommand{missingArgsMessage: "Missing argument."})

	err := r.Execute([]string{"custom_label_command"})

	var usageErr *manage.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("got %v, want a *manage.UsageError", err)
	}
	assertEqual(t, err.Error(), "manage.py custom_label_command: error: Missing argument.")
	assertOutput(t, run(r, "custom_label_command").err, "error: Missing argument.")
}

// TestCustomLabelCommandNoneMissingArgsMessage: without a message of its own
// the command reports the missing argument as argparse does.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_custom_label_command_none_missing_args_message
func TestCustomLabelCommandNoneMissingArgsMessage(t *testing.T) {
	r := newRegistry()
	mustRegister(t, r, &customLabelCommand{})

	err := r.Execute([]string{"custom_label_command"})

	var usageErr *manage.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("got %v, want a *manage.UsageError", err)
	}
	assertEqual(t, err.Error(),
		"manage.py custom_label_command: error: the following arguments are required: label")
}

// suppressBaseOptionsCommand ports suppress_base_options_command.py: a
// command without system checks. djangogo has one common option,
// --skip-checks, and a command that runs no checks does not have it, so its
// help lists no common option at all.
type suppressBaseOptionsCommand struct{ manage.Base }

func (*suppressBaseOptionsCommand) Name() string { return "suppress_base_options_command" }
func (*suppressBaseOptionsCommand) Help() string {
	return "Test suppress base options command."
}
func (*suppressBaseOptionsCommand) SkipSystemChecks() bool { return true }
func (*suppressBaseOptionsCommand) Flags(_ *flag.FlagSet)  {}

func (c *suppressBaseOptionsCommand) Run([]string) error {
	_, err := fmt.Fprintln(c.Stdout(), "EXECUTE:SuppressBaseOptionsCommand options=[]")
	return err
}

// suppressRegistry returns a registry with system checks, so that a command
// that runs them would list --skip-checks, and suppress_base_options_command.
func suppressRegistry(t *testing.T) *manage.Registry {
	t.Helper()
	r := newRegistry()
	r.SystemChecks = func(manage.Command) error { return nil }
	mustRegister(t, r, &suppressBaseOptionsCommand{})
	return r
}

// TestSuppressBaseOptionsCommandHelp: the help of a command without system
// checks lists no common option.
//
// Go: Django suppresses the base options and a positional "file" argument
// with suppressed_base_arguments. The only common option of djangogo is
// --skip-checks, which a command without checks does not have.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_suppress_base_options_command_help
func TestSuppressBaseOptionsCommandHelp(t *testing.T) {
	got := run(suppressRegistry(t), "suppress_base_options_command", "--help")

	assertNoOutput(t, got.err)
	assertOutput(t, got.out, "Test suppress base options command.")
	assertNotInOutput(t, got.out, "input file")
	assertOutput(t, got.out, "-h, --help")
	for _, option := range []string{
		"--version", "--verbosity", "-v {0,1,2,3}", "--settings", "--pythonpath", "--traceback",
		"--no-color", "--force-color", "--skip-checks",
	} {
		assertNotInOutput(t, got.out, option)
	}
}

// TestSuppressBaseOptionsCommandDefaults: the command runs with no options.
//
// Go: the command has no options, so it prints an empty list where Django
// prints the defaults of the suppressed base options.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_suppress_base_options_command_defaults
func TestSuppressBaseOptionsCommandDefaults(t *testing.T) {
	got := run(suppressRegistry(t), "suppress_base_options_command")

	assertNoOutput(t, got.err)
	assertOutput(t, got.out, "EXECUTE:SuppressBaseOptionsCommand options=[]")
}

// TestProgramNameInHelp: the main help names the program as it was started.
//
// Go: Django runs "python -m django". A Go program is started by the name of
// its file, which a registry without Prog shows.
//
// Ported from Django: tests/admin_scripts/tests.py::MainModule.test_program_name_in_help
func TestProgramNameInHelp(t *testing.T) {
	r := manage.NewRegistry()
	r.Version = testVersion

	got := run(r, "help")

	assertOutput(t, got.out,
		"Type '"+filepath.Base(os.Args[0])+" help <subcommand>' for help on a specific subcommand.")
}
