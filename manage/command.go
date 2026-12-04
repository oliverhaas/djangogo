package manage

import (
	"flag"
	"io"
	"os"
	"strings"
)

// Command is a management subcommand. A command gains further behavior by
// implementing the optional interfaces Flagger, Usager, StreamSetter,
// CheckSkipper, MigrationChecker, Requirer, ExclusiveGrouper and
// Subcommander, which the registry discovers by type assertion.
type Command interface {
	Name() string
	Help() string
	Run(args []string) error
}

// Flagger is implemented by a command that takes flags. The registry builds a
// flag.FlagSet for the command, lets it declare its flags, parses the
// arguments (flags and positional arguments may be mixed, as with argparse;
// "--" ends the flags), and calls Run with the positional arguments.
//
// The common flag --skip-checks is defined before Flags is called when the
// command requires the system checks, so defining it again panics, as
// defining any flag twice does. A command that does not also implement Usager
// takes no positional arguments.
type Flagger interface{ Flags(fs *flag.FlagSet) }

// OptionalValue is implemented by a flag value that the command line may give
// without a value, argparse's nargs="?". The flag takes the next argument as
// its value unless that argument is a flag or the terminator "--"; otherwise
// the flag is set to NoValue. The help shows the value name in brackets.
type OptionalValue interface {
	flag.Value
	// NoValue returns the value of the flag given alone, argparse's const.
	NoValue() string
}

// Usager is implemented by a command with positional arguments; Usage returns
// their synopsis, for example "[addrport]" or "app_label [app_label ...]".
type Usager interface{ Usage() string }

// StreamSetter is implemented by a command that writes through the registry's
// streams; the registry calls SetStreams before every Run.
type StreamSetter interface {
	SetStreams(stdout, stderr io.Writer)
}

// CheckSkipper is implemented by a command that never runs the system checks
// (Django's requires_system_checks = []).
type CheckSkipper interface{ SkipSystemChecks() bool }

// MigrationChecker is implemented by a command that warns about unapplied
// migrations before it runs (Django's requires_migrations_checks = True):
// when RequiresMigrationsChecks returns true, the registry calls
// Registry.MigrationChecks before Run.
type MigrationChecker interface{ RequiresMigrationsChecks() bool }

// Requirer is implemented by a command with options that must be given
// (argparse's required=True). RequiredFlags names them, one name of each
// option. When options are missing, the registry returns a usage error that
// lists all of them, "the following arguments are required: -n/--need-me".
type Requirer interface{ RequiredFlags() []string }

// ExclusiveGroup is a set of options of which at most one may be given
// (argparse's add_mutually_exclusive_group). Flags names the options, one
// name of each, in the order the error messages list them. With Required,
// one of them must be given.
type ExclusiveGroup struct {
	Flags    []string
	Required bool
}

// ExclusiveGrouper is implemented by a command with mutually exclusive
// options. A second option of a group is a usage error ("argument --b: not
// allowed with argument --a"), and so is a required group without any of
// its options ("one of the arguments --a --b is required").
type ExclusiveGrouper interface{ ExclusiveGroups() []ExclusiveGroup }

// Subcommander is implemented by a command whose first positional argument
// names a subcommand (argparse's add_subparsers). The options of the command
// come before the name of the subcommand; the arguments after it belong to
// the subcommand, which the registry parses as a command of its own named
// "name sub" in usage lines and error messages, and runs in place of the
// command. A subcommand is a Command and implements the optional interfaces
// it needs, Subcommander included. Without a subcommand on the command line,
// the command itself runs, unless Subcommands.Required is set.
type Subcommander interface{ Subcommands() Subcommands }

// Subcommands describes the subcommands of a Subcommander.
type Subcommands struct {
	// Dest names the subcommand argument in error messages (argparse's
	// dest); empty names it by its choices, as in "{foo,bar}".
	Dest string
	// Required makes a missing subcommand a usage error.
	Required bool
	// Commands are the subcommands, found by Name.
	Commands []Command
}

// argumentName returns the name argparse gives the subcommand argument in
// its messages: Dest, or the names of the subcommands in braces.
func (s Subcommands) argumentName() string {
	if s.Dest != "" {
		return s.Dest
	}
	return "{" + strings.Join(s.names(), ",") + "}"
}

// names returns the names of the subcommands in the order given.
func (s Subcommands) names() []string {
	names := make([]string, 0, len(s.Commands))
	for _, c := range s.Commands {
		if c != nil {
			names = append(names, c.Name())
		}
	}
	return names
}

// find returns the subcommand that args[0] names and the arguments after
// it. Without arguments it returns no command, or the usage error of a
// required subcommand; an unknown name is argparse's "invalid choice", with
// the choices quoted as Python 3.12.8 and later quote them.
func (s Subcommands) find(args []string) (Command, []string, error) {
	if len(args) == 0 {
		if s.Required {
			return nil, nil, &UsageError{Msg: "the following arguments are required: " + s.argumentName()}
		}
		return nil, nil, nil
	}
	for _, c := range s.Commands {
		if c != nil && c.Name() == args[0] {
			return c, args[1:], nil
		}
	}
	names := s.names()
	for i, name := range names {
		names[i] = pyRepr(name)
	}
	return nil, nil, &UsageError{Msg: "argument " + s.argumentName() + ": invalid choice: " + pyRepr(args[0]) +
		" (choose from " + strings.Join(names, ", ") + ")"}
}

// Base is embedded in a command to get Stdout, Stderr and SetStreams
// (Django's self.stdout and self.stderr). Its zero value writes to os.Stdout
// and os.Stderr.
type Base struct {
	stdout, stderr io.Writer
}

// SetStreams sets the writers Stdout and Stderr return. A nil writer selects
// the stream of the process.
func (b *Base) SetStreams(stdout, stderr io.Writer) {
	b.stdout, b.stderr = stdout, stderr
}

// Stdout returns the writer for the output of the command.
func (b *Base) Stdout() io.Writer {
	if b.stdout == nil {
		return os.Stdout
	}
	return b.stdout
}

// Stderr returns the writer for the diagnostics of the command.
func (b *Base) Stderr() io.Writer {
	if b.stderr == nil {
		return os.Stderr
	}
	return b.stderr
}
