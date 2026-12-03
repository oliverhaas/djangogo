package djangogo

import (
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/manage"
)

// diffsettingsCommand prints the settings that differ from the defaults
// (Django's diffsettings).
//
// Go: the defaults are those of conf.Defaults; Django's --default, which
// names a settings module to compare against, has no counterpart. A settings
// namespace of an app is a setting that the defaults do not have, keyed by its
// name in upper case, as a custom setting is in Django.
type diffsettingsCommand struct {
	app    *Application
	all    bool
	output string
}

// Name returns "diffsettings".
func (*diffsettingsCommand) Name() string { return "diffsettings" }

// Help returns Django's help text of the command.
func (*diffsettingsCommand) Help() string {
	return "Displays differences between the current settings and Django's default settings."
}

// SkipSystemChecks reports that diffsettings runs no system checks, as
// Django's requires_system_checks = [].
func (*diffsettingsCommand) SkipSystemChecks() bool { return true }

// Flags declares Django's options of diffsettings. It resets the values of an
// earlier run first.
func (c *diffsettingsCommand) Flags(fs *flag.FlagSet) {
	*c = diffsettingsCommand{app: c.app, output: "hash"}
	fs.BoolVar(&c.all, "all", false,
		`Display all settings, regardless of their value. In "hash" mode, default values are prefixed by "###".`)
	fs.StringVar(&c.output, "output", "hash",
		"Selects the output format. 'hash' mode displays each changed setting, with the settings that "+
			"don't appear in the defaults followed by ###. 'unified' mode prefixes the default setting "+
			"with a minus sign, followed by the changed setting prefixed with a plus sign.")
}

// Run prints the settings in the format of --output, sorted by name.
func (c *diffsettingsCommand) Run(pos []string) error {
	if len(pos) > 0 {
		return &manage.UsageError{Msg: "unrecognized arguments: " + strings.Join(pos, " ")}
	}
	if c.output != "hash" && c.output != "unified" {
		return &manage.UsageError{Msg: fmt.Sprintf(
			"argument --output: invalid choice: '%s' (choose from 'hash', 'unified')", c.output)}
	}
	user, err := settingsReprs(c.app.Settings, true)
	if err != nil {
		return err
	}
	defaults := conf.Defaults()
	defaultReprs, err := settingsReprs(&defaults, false)
	if err != nil {
		return err
	}
	var output []string
	if c.output == "hash" {
		output = c.outputHash(user, defaultReprs)
	} else {
		output = c.outputUnified(user, defaultReprs)
	}
	if len(output) > 0 {
		_, _ = fmt.Fprintln(c.app.out(), strings.Join(output, "\n"))
	}
	return nil
}

// outputHash lists each changed setting, and with --all each other one
// prefixed by "###". A setting that the defaults do not have is followed by
// "###".
func (c *diffsettingsCommand) outputHash(user, defaults map[string]string) []string {
	var output []string
	for _, key := range slices.Sorted(maps.Keys(user)) {
		def, ok := defaults[key]
		switch {
		case !ok:
			output = append(output, fmt.Sprintf("%s = %s  ###", key, user[key]))
		case user[key] != def:
			output = append(output, fmt.Sprintf("%s = %s", key, user[key]))
		case c.all:
			output = append(output, fmt.Sprintf("### %s = %s", key, user[key]))
		}
	}
	return output
}

// outputUnified lists each changed setting as its default prefixed by a minus
// sign followed by its value prefixed by a plus sign, and with --all each
// other one indented by two spaces.
func (c *diffsettingsCommand) outputUnified(user, defaults map[string]string) []string {
	var output []string
	for _, key := range slices.Sorted(maps.Keys(user)) {
		def, ok := defaults[key]
		switch {
		case !ok:
			output = append(output, fmt.Sprintf("+ %s = %s", key, user[key]))
		case user[key] != def:
			output = append(output, fmt.Sprintf("- %s = %s", key, def), fmt.Sprintf("+ %s = %s", key, user[key]))
		case c.all:
			output = append(output, fmt.Sprintf("  %s = %s", key, user[key]))
		}
	}
	return output
}

// settingsReprs returns the settings of s by name, each value formatted by
// settingRepr, Django's module_to_dict. With namespaces, the registered
// settings namespaces are included.
func settingsReprs(s *conf.Settings, namespaces bool) (map[string]string, error) {
	values := s.Values()
	if namespaces {
		for _, name := range conf.Namespaces() {
			value, err := s.Namespace(name)
			if err != nil {
				return nil, err
			}
			values[strings.ToUpper(name)] = value
		}
	}
	reprs := make(map[string]string, len(values))
	for name, value := range values {
		reprs[name] = settingRepr(value)
	}
	return reprs, nil
}

// settingRepr formats a setting value as Go syntax, the counterpart of the
// repr that Django prints: a string is quoted, a time.Duration is written as
// its String and a file mode in octal.
func settingRepr(value any) string {
	switch v := value.(type) {
	case string:
		return strconv.Quote(v)
	case time.Duration:
		return v.String()
	case fs.FileMode:
		return fmt.Sprintf("%#o", uint32(v))
	}
	return fmt.Sprintf("%#v", value)
}
