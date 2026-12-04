package manage

import (
	"flag"
	"io"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// skipChecksFlag is the name of the flag common to every command that
// requires the system checks.
const skipChecksFlag = "skip-checks"

// The names of the color flags common to every command but a subcommand.
const (
	noColorFlag    = "no-color"
	forceColorFlag = "force-color"
)

// commandFlags is the flag set of one command for one run or one help text.
type commandFlags struct {
	fs *flag.FlagSet
	// requiresChecks reports whether the command runs the system checks.
	requiresChecks bool
	// skipChecks is the value of --skip-checks; nil when the command does not
	// require the system checks.
	skipChecks *bool
	// noColor and forceColor are the values of --no-color and --force-color;
	// nil for a subcommand, which has no common options.
	noColor, forceColor *bool
	// suppressed holds the common options the help leaves out, as the
	// command line spells them ("--no-color").
	suppressed map[string]bool
	// set lists the names of the flags parse set, in the order of the
	// command line, for the checks of required and exclusive options.
	set []string
}

// newCommandFlags builds the flag set of a command: the common flags first,
// then the flags the command declares, so a command finds the common ones
// defined, as a Django command finds the common arguments in add_arguments.
func (r *Registry) newCommandFlags(e entry) *commandFlags {
	fs := flag.NewFlagSet(e.name, flag.ContinueOnError)
	// The registry reports the errors and prints the usage itself.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	cf := &commandFlags{fs: fs, requiresChecks: r.requiresChecks(e)}
	if s, ok := e.cmd.(BaseArgumentSuppressor); ok {
		cf.suppressed = make(map[string]bool)
		for _, name := range s.SuppressedBaseArguments() {
			cf.suppressed[name] = true
		}
	}
	if !e.sub {
		cf.noColor = fs.Bool(noColorFlag, false, "Don't colorize the command output.")
		cf.forceColor = fs.Bool(forceColorFlag, false, "Force colorization of the command output.")
	}
	if cf.requiresChecks {
		cf.skipChecks = fs.Bool(skipChecksFlag, false, "Skip system checks.")
	}
	if f, ok := e.cmd.(Flagger); ok {
		f.Flags(fs)
	}
	return cf
}

// parse sets the flags found in args and returns the positional arguments.
// Flags and positional arguments may be mixed; "--" ends the flags. help is
// true when -h or --help is found and is not a flag of the command; parsing
// stops there. takesArgs tells whether the command has positional arguments:
// without them a positional argument is as unrecognized as an unknown flag.
// With stopAtArg the first positional argument ends the flags as well: it
// names a subcommand, and the arguments from there on are the subcommand's.
//
// The flag package stops at the first positional argument, so the arguments
// are split here with its rules (one or two dashes, "-name=value", a boolean
// flag takes no separate value) and every flag is set through FlagSet.Set. An
// OptionalValue takes the next argument only when that is no flag.
func (cf *commandFlags) parse(args []string, takesArgs, stopAtArg bool) (positional []string, help bool, err error) {
	// unrecognized collects the unknown flags and, for a command without
	// positional arguments, those as well, in the order given: argparse
	// reports them together at the end.
	var unrecognized []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if takesArgs {
				positional = append(positional, args[i+1:]...)
			} else {
				// Nothing may follow the terminator here, and argparse
				// reports the terminator with the rest.
				unrecognized = append(unrecognized, args[i:]...)
			}
			break
		}
		name, value, hasValue, isFlag := splitFlag(arg)
		if !isFlag {
			if stopAtArg {
				positional = append(positional, args[i:]...)
				break
			}
			if takesArgs {
				positional = append(positional, arg)
			} else {
				unrecognized = append(unrecognized, arg)
			}
			continue
		}
		f := cf.fs.Lookup(name)
		switch {
		case f == nil && (name == "h" || name == "help"):
			return nil, true, nil
		case f == nil:
			unrecognized = append(unrecognized, arg)
			continue
		case isBoolFlag(f):
			if !hasValue {
				value = "true"
			}
		case !hasValue && isOptional(f):
			value = f.Value.(OptionalValue).NoValue()
			if i+1 < len(args) && args[i+1] != "--" {
				if _, _, _, nextIsFlag := splitFlag(args[i+1]); !nextIsFlag {
					i++
					value = args[i]
				}
			}
		case !hasValue:
			if i+1 == len(args) {
				return nil, false, &UsageError{Msg: "argument " + cf.optionNames(f) + ": expected one argument"}
			}
			i++
			value = args[i]
		}
		if err := cf.fs.Set(name, value); err != nil {
			return nil, false, &UsageError{Msg: "argument " + cf.optionNames(f) + ": " + valueProblem(f, value, err)}
		}
		cf.set = append(cf.set, name)
	}
	if len(unrecognized) > 0 {
		return nil, false, &UsageError{Msg: "unrecognized arguments: " + strings.Join(unrecognized, " ")}
	}
	// Mark the set as parsed, so the command may use fs.Args and fs.Parsed on
	// a set it kept. The error is always nil: nothing is left to parse after
	// the terminator.
	_ = cf.fs.Parse(append([]string{"--"}, positional...))
	return positional, false, nil
}

// splitFlag splits a command-line argument that is a flag into the name and
// the value given with "=". An argument that does not start with a dash and
// the single dash are positional arguments (isFlag is false); the caller
// handles the terminator "--" first.
func splitFlag(arg string) (name, value string, hasValue, isFlag bool) {
	if len(arg) < 2 || arg[0] != '-' {
		return "", "", false, false
	}
	name = strings.TrimPrefix(arg[1:], "-")
	name, value, hasValue = strings.Cut(name, "=")
	return name, value, hasValue, true
}

// isBoolFlag reports whether f takes no value, by the convention of the flag
// package.
func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// isOptional reports whether f may be given without a value.
func isOptional(f *flag.Flag) bool {
	_, ok := f.Value.(OptionalValue)
	return ok
}

// valueProblem words the error of setting f to value. For the value types of
// the flag package the text is argparse's ("invalid int value: 'x'"), since
// their own error is only "parse error"; for another type it is the error of
// its Set method.
func valueProblem(f *flag.Flag, value string, err error) string {
	// UnquoteUsage names the type when the usage text names nothing.
	kind, _ := flag.UnquoteUsage(&flag.Flag{Name: f.Name, Value: f.Value})
	switch kind {
	case "value":
		return err.Error()
	case "":
		kind = "boolean"
	}
	return "invalid " + kind + " value: " + pyRepr(value)
}

// option is one entry of the option list of a command: a flag together with
// its aliases, the flags bound to the same variable.
type option struct {
	names []string   // one-letter names first, each group sorted
	flag  *flag.Flag // the flag of the first long name: usage, default, metavariable
}

// name returns the name the option is sorted and documented under.
func (o option) name() string { return o.flag.Name }

// options groups the flags of the set into options, sorted by name.
func (cf *commandFlags) options() []option {
	var groups [][]*flag.Flag
	cf.fs.VisitAll(func(f *flag.Flag) {
		for i, g := range groups {
			if sameVariable(g[0].Value, f.Value) {
				groups[i] = append(g, f)
				return
			}
		}
		groups = append(groups, []*flag.Flag{f})
	})

	opts := make([]option, 0, len(groups))
	for _, g := range groups {
		// VisitAll walks the flags by name; a stable sort keeps that order
		// behind the one-letter names.
		sort.SliceStable(g, func(i, j int) bool { return len(g[i].Name) == 1 && len(g[j].Name) > 1 })
		o := option{flag: g[0]}
		for _, f := range g {
			o.names = append(o.names, f.Name)
			if len(o.flag.Name) == 1 && len(f.Name) > 1 {
				o.flag = f
			}
		}
		opts = append(opts, o)
	}
	sort.Slice(opts, func(i, j int) bool { return opts[i].name() < opts[j].name() })
	return opts
}

// optionNames returns the names of the option f belongs to as argparse shows
// them in an error, for example "-s/--style".
func (cf *commandFlags) optionNames(f *flag.Flag) string {
	names := []string{f.Name}
	for _, o := range cf.options() {
		if slices.Contains(o.names, f.Name) {
			names = o.names
		}
	}
	return strings.Join(dashed(names), "/")
}

// dashed puts one dash in front of a one-letter name and two in front of any
// other.
func dashed(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		if len(name) == 1 {
			out[i] = "-" + name
		} else {
			out[i] = "--" + name
		}
	}
	return out
}

// sameVariable reports whether two flag values are bound to the same
// variable, which makes their flags aliases. The Var functions of the flag
// package turn the pointer to the variable into the value, so two values are
// compared as pointers; a value of another kind is never an alias.
func sameVariable(a, b flag.Value) bool {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if va.Kind() != reflect.Pointer || vb.Kind() != reflect.Pointer || va.Type() != vb.Type() {
		return false
	}
	// Pointers to distinct zero-size variables may be equal.
	return va.Type().Elem().Size() > 0 && va.Pointer() == vb.Pointer()
}

// checkGiven checks the parsed options against the rules the command
// declares, in the order argparse does: an option of an exclusive group
// given after another one of the group, then the missing required options,
// then a required group without any of its options.
func (cf *commandFlags) checkGiven(cmd Command) error {
	var groups []ExclusiveGroup
	if g, ok := cmd.(ExclusiveGrouper); ok {
		groups = g.ExclusiveGroups()
	}
	// first holds, for every group, the option given first.
	first := make(map[int]string)
	for _, name := range cf.set {
		for i, g := range groups {
			if !slices.ContainsFunc(g.Flags, func(f string) bool { return cf.sameOption(f, name) }) {
				continue
			}
			earlier, seen := first[i]
			if !seen {
				first[i] = name
				continue
			}
			if !cf.sameOption(earlier, name) {
				return &UsageError{Msg: "argument " + cf.argumentName(name) +
					": not allowed with argument " + cf.argumentName(earlier)}
			}
		}
	}

	if r, ok := cmd.(Requirer); ok {
		var missing []string
		for _, name := range r.RequiredFlags() {
			if !cf.given(name) {
				missing = append(missing, cf.argumentName(name))
			}
		}
		if len(missing) > 0 {
			return &UsageError{Msg: "the following arguments are required: " + strings.Join(missing, ", ")}
		}
	}

	for _, g := range groups {
		if !g.Required || slices.ContainsFunc(g.Flags, cf.given) {
			continue
		}
		names := make([]string, len(g.Flags))
		for i, name := range g.Flags {
			names[i] = cf.argumentName(name)
		}
		return &UsageError{Msg: "one of the arguments " + strings.Join(names, " ") + " is required"}
	}
	return nil
}

// given reports whether the option of the flag name was set on the command
// line, under any of its names.
func (cf *commandFlags) given(name string) bool {
	return slices.ContainsFunc(cf.set, func(set string) bool { return cf.sameOption(name, set) })
}

// sameOption reports whether the flag names a and b belong to one option:
// they are equal or aliases.
func (cf *commandFlags) sameOption(a, b string) bool {
	if a == b {
		return true
	}
	fa, fb := cf.fs.Lookup(a), cf.fs.Lookup(b)
	return fa != nil && fb != nil && sameVariable(fa.Value, fb.Value)
}

// argumentName returns the option of the flag name as argparse names it in
// an error, for example "-n/--need-me".
func (cf *commandFlags) argumentName(name string) string {
	if f := cf.fs.Lookup(name); f != nil {
		return cf.optionNames(f)
	}
	return dashed([]string{name})[0]
}

// cutCommonFlags removes the common flags of a command that parses its own
// arguments, up to the terminator "--", and reports which were there. Only
// the flags cf defines are removed.
func (cf *commandFlags) cutCommonFlags(args []string) (rest []string, skipChecks, noColor, forceColor bool) {
	rest = make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			return append(rest, args[i:]...), skipChecks, noColor, forceColor
		}
		name, _, hasValue, isFlag := splitFlag(arg)
		switch {
		case !isFlag || hasValue:
		case name == skipChecksFlag && cf.skipChecks != nil:
			skipChecks = true
			continue
		case name == noColorFlag && cf.noColor != nil:
			noColor = true
			continue
		case name == forceColorFlag && cf.forceColor != nil:
			forceColor = true
			continue
		}
		rest = append(rest, arg)
	}
	return rest, skipChecks, noColor, forceColor
}
