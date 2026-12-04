package manage

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// AutoCompleteEnv is the environment variable that turns Run into the
// completion helper of a shell. The name is Django's, so that Django's
// extras/django_bash_completion script works for a djangogo program as well.
const AutoCompleteEnv = "DJANGO_AUTO_COMPLETE"

// ArgumentCompleter is a command whose positional arguments have known
// values that shell completion offers, as Django offers the app labels for
// dumpdata, sqlmigrate and sqlsequencereset.
type ArgumentCompleter interface {
	// CompleteArguments returns the values a positional argument can take.
	CompleteArguments() []string
}

// completion is one suggestion: a command name, an option or an argument
// value. An option that takes a value is printed with "=" after it.
type completion struct {
	label     string
	takesArgs bool
}

// autocomplete prints the suggestions of a shell completion when
// AutoCompleteEnv is set (Django's ManagementUtility.autocomplete) and
// reports whether it did. The words of the command line come from COMP_WORDS
// and the index of the word under the cursor from COMP_CWORD, as bash sets
// them.
//
// For the first word it prints the command names and "help" that start with
// the word, sorted and separated by spaces. For a later word of a command
// other than help it prints, one per line and sorted, the options of the
// command that start with the word and are not given yet, with "--help"
// first among them, and the values of an ArgumentCompleter.
func (r *Registry) autocomplete() bool {
	if _, ok := os.LookupEnv(AutoCompleteEnv); !ok {
		return false
	}
	words := strings.Fields(os.Getenv("COMP_WORDS"))
	if len(words) > 0 {
		// The first word is the program.
		words = words[1:]
	}
	cword, err := strconv.Atoi(os.Getenv("COMP_CWORD"))
	if err != nil || cword < 1 {
		return true
	}
	curr := ""
	if cword-1 < len(words) {
		curr = words[cword-1]
	}

	if cword == 1 {
		var names []string
		for _, name := range append(r.Names(), "help") {
			if strings.HasPrefix(name, curr) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		r.print(strings.Join(names, " ") + "\n")
		return true
	}
	if len(words) == 0 {
		return true
	}
	e, ok := r.commands[words[0]]
	if !ok || words[0] == "help" {
		return true
	}

	options := []completion{{label: "--help"}}
	if c, ok := e.cmd.(ArgumentCompleter); ok {
		for _, value := range c.CompleteArguments() {
			options = append(options, completion{label: value})
		}
	}
	cf := r.newCommandFlags(e)
	for _, o := range r.listedOptions(cf) {
		// Django offers the smallest option string, which is the long name
		// when there is one.
		options = append(options, completion{label: slices.Min(dashed(o.names)), takesArgs: !isBoolFlag(o.flag)})
	}

	given := make(map[string]bool)
	for _, word := range words[1:min(cword-1, len(words))] {
		name, _, _ := strings.Cut(word, "=")
		given[name] = true
	}
	var shown []completion
	for _, o := range options {
		if !given[o.label] && strings.HasPrefix(o.label, curr) {
			shown = append(shown, o)
		}
	}
	sort.Slice(shown, func(i, j int) bool { return shown[i].label < shown[j].label })
	var b strings.Builder
	for _, o := range shown {
		if o.takesArgs {
			_, _ = fmt.Fprintf(&b, "%s=\n", o.label)
		} else {
			_, _ = fmt.Fprintf(&b, "%s\n", o.label)
		}
	}
	r.print(b.String())
	return true
}
