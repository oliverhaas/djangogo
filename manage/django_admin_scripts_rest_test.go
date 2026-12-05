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
// command without system checks, so without --skip-checks, that suppresses
// the other common options. The names that have no counterpart in djangogo
// are kept from Django's list; the registry ignores them.
type suppressBaseOptionsCommand struct{ manage.Base }

func (*suppressBaseOptionsCommand) Name() string { return "suppress_base_options_command" }
func (*suppressBaseOptionsCommand) Help() string {
	return "Test suppress base options command."
}
func (*suppressBaseOptionsCommand) SkipSystemChecks() bool { return true }
func (*suppressBaseOptionsCommand) Flags(_ *flag.FlagSet)  {}

func (*suppressBaseOptionsCommand) SuppressedBaseArguments() []string {
	return []string{"-v", "--traceback", "--settings", "--pythonpath", "--no-color", "--force-color", "--version", "file"}
}

func (c *suppressBaseOptionsCommand) Run([]string) error {
	_, err := fmt.Fprintln(c.Stdout(), "EXECUTE:SuppressBaseOptionsCommand options=[]")
	return err
}

// suppressRegistry returns a registry with system checks, so that a command
// that runs them would list --skip-checks, and suppress_base_options_command.
func suppressRegistry(t *testing.T) *manage.Registry {
	t.Helper()
	r := newRegistry()
	r.SystemChecks = func(manage.Command, manage.Style) error { return nil }
	mustRegister(t, r, &suppressBaseOptionsCommand{})
	return r
}

// TestSuppressBaseOptionsCommandHelp: the help of a command without system
// checks lists no common option.
//
// Go: Django also suppresses a positional "file" argument that the command
// adds with add_base_argument; djangogo has no such argument.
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

// colorCommand is the ColorCommand of tests/admin_scripts/tests.py: it writes
// "Hello, world!" in the Error style to both streams.
type colorCommand struct{ manage.Base }

func (*colorCommand) Name() string           { return "color_command" }
func (*colorCommand) Help() string           { return "" }
func (*colorCommand) SkipSystemChecks() bool { return true }
func (*colorCommand) Flags(_ *flag.FlagSet)  {}

func (c *colorCommand) Run([]string) error {
	if err := c.WriteOut("Hello, world!", c.Style().Error); err != nil {
		return err
	}
	return c.WriteErr("Hello, world!", c.Style().Error)
}

// colorRegistry returns a registry with color_command and DJANGO_COLORS
// unset, so that a colored style has the default palette.
func colorRegistry(t *testing.T) *manage.Registry {
	t.Helper()
	t.Setenv(manage.ColorsEnv, "")
	r := newRegistry()
	mustRegister(t, r, &colorCommand{})
	return r
}

// coloredHello is "Hello, world!" and its newline in the Error style of the
// default palette.
const coloredHello = "\x1b[31;1mHello, world!\n\x1b[0m"

// TestColorStyle: the style without colors returns the text as it is, the
// dark palette and the default palette color it.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_color_style
func TestColorStyle(t *testing.T) {
	assertEqual(t, manage.NoStyle().Error("Hello, world!"), "Hello, world!")
	assertEqual(t, manage.MakeStyle("nocolor").Error("Hello, world!"), "Hello, world!")

	// The dark palette and the default palette have colors.
	for _, config := range []string{"dark", ""} {
		got := manage.MakeStyle(config).Error("Hello, world!")
		assertOutput(t, got, "Hello, world!")
		if got == "Hello, world!" {
			t.Errorf("MakeStyle(%q).Error did not color the text", config)
		}
	}
}

// TestCommandColor: a command colors its output only on a terminal.
//
// Go: the registry checks its own Out where Django checks sys.stdout; the
// buffers of the test are no terminals, so the output has no colors.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_command_color
func TestCommandColor(t *testing.T) {
	got := run(colorRegistry(t), "color_command")

	assertEqual(t, got.out, "Hello, world!\n")
	assertEqual(t, got.err, "Hello, world!\n")
}

// TestCommandNoColor: --no-color prevents colorization of the output.
//
// Go: Registry.NoColor stands for the no_color argument of the command.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_command_no_color
func TestCommandNoColor(t *testing.T) {
	r := colorRegistry(t)
	r.NoColor = true
	got := run(r, "color_command")
	assertEqual(t, got.out, "Hello, world!\n")
	assertEqual(t, got.err, "Hello, world!\n")

	got = run(colorRegistry(t), "color_command", "--no-color")
	assertEqual(t, got.out, "Hello, world!\n")
	assertEqual(t, got.err, "Hello, world!\n")
}

// TestForceColorExecute: --force-color colors the output that does not go to
// a terminal.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_force_color_execute
func TestForceColorExecute(t *testing.T) {
	got := run(colorRegistry(t), "color_command", "--force-color")

	assertEqual(t, got.out, coloredHello)
	assertEqual(t, got.err, coloredHello)
}

// TestForceColorCommandInit: ForceColor of the registry colors the output
// without the option.
//
// Go: Registry.ForceColor stands for the force_color argument of the
// command.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_force_color_command_init
func TestForceColorCommandInit(t *testing.T) {
	r := colorRegistry(t)
	r.ForceColor = true

	got := run(r, "color_command")

	assertEqual(t, got.out, coloredHello)
	assertEqual(t, got.err, coloredHello)
}

// TestNoColorForceColorMutuallyExclusiveExecute: --no-color and --force-color
// together are an error.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_no_color_force_color_mutually_exclusive_execute
func TestNoColorForceColorMutuallyExclusiveExecute(t *testing.T) {
	err := colorRegistry(t).Execute([]string{"color_command", "--no-color", "--force-color"})

	var cmdErr *manage.CommandError
	if !errors.As(err, &cmdErr) {
		t.Fatalf("got %v, want a *manage.CommandError", err)
	}
	assertEqual(t, err.Error(), "The --no-color and --force-color options can't be used together.")
}

// TestNoColorForceColorMutuallyExclusiveCommandInit: NoColor and ForceColor
// of the registry together are an error.
//
// Go: Django raises the error when the command is built; the registry
// returns it when a command runs.
//
// Ported from Django: tests/admin_scripts/tests.py::CommandTypes.test_no_color_force_color_mutually_exclusive_command_init
func TestNoColorForceColorMutuallyExclusiveCommandInit(t *testing.T) {
	r := colorRegistry(t)
	r.NoColor, r.ForceColor = true, true

	err := r.Execute([]string{"color_command"})

	var cmdErr *manage.CommandError
	if !errors.As(err, &cmdErr) {
		t.Fatalf("got %v, want a *manage.CommandError", err)
	}
	assertEqual(t, err.Error(), "'no_color' and 'force_color' can't be used together.")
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
