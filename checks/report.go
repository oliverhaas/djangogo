package checks

import (
	"fmt"
	"slices"
	"strings"
)

// Report is the outcome of a run as Django's check command presents it
// (BaseCommand.check).
type Report struct {
	// Text is the output of the command as it reaches the stream: the header
	// "System check identified some issues:", the groups of messages
	// (CRITICALS, ERRORS, WARNINGS, INFOS, DEBUGS) and the line with the
	// number of issues, or only that line when there is no issue to show. It
	// ends with a line end, except that it is empty when there is nothing to
	// print. Django writes it to stderr when Issues is not zero and to stdout
	// otherwise. The message lines carry the colors of the style given to
	// Summarize.
	Text string
	// Failed reports that a message at or above the fail level is not
	// silenced: the command must stop with a SystemCheckError.
	Failed bool
	// Issues is the number of messages shown, which leaves out the silenced
	// ones.
	Issues int
	// errorText is the text of SystemCheckError.Formatted: Text with
	// "SystemCheckError: " before it, the prefix and the header line in the
	// Error color of the style, as Django writes the message.
	errorText string
}

// levelGroups lists the groups of a report in the order of their output, each
// with the lowest level that belongs to it.
var levelGroups = []struct {
	name string
	from Level
}{
	{"CRITICALS", LevelCritical},
	{"ERRORS", LevelError},
	{"WARNINGS", LevelWarning},
	{"INFOS", LevelInfo},
}

// debugGroup is the group of every level below LevelInfo.
const debugGroup = "DEBUGS"

// groupIndex returns the index of the group of level in a report: the index in
// levelGroups, or len(levelGroups) for the debug group.
func groupIndex(level Level) int {
	for i, g := range levelGroups {
		if level >= g.from {
			return i
		}
	}
	return len(levelGroups)
}

// Styler colors the text of a report, as the style of a management command
// does (manage.Style, Django's self.style): Error for the serious messages
// and the header of a SystemCheckError, Warning for the other messages.
type Styler interface {
	Error(text string) string
	Warning(text string) string
}

// Summarize formats the messages of a run as Django's BaseCommand.check does.
// It leaves out the messages whose id is in silenced (the value of
// SILENCED_SYSTEM_CHECKS), groups the others by level, sorts the lines of each
// group, and reports a failure when a message that is not silenced is at or
// above failLevel (check --fail-level, LevelError by default).
//
// displayNumErrors adds the last line, "System check identified 1 issue (0
// silenced)." in its three forms, as Django's display_num_errors does. The
// check command sets it; a command that only runs the checks before its own
// work does not, so it prints nothing when there is no issue.
//
// style, when not nil, colors each message line: with Error for a message at
// LevelError or above, with Warning for the others. It also colors the
// "SystemCheckError: " line of a failed run (SystemCheckError.Formatted).
func Summarize(messages []Message, silenced []string, failLevel Level, displayNumErrors bool, style Styler) Report {
	var report Report
	groups := make([][]string, len(levelGroups)+1)
	for _, m := range messages {
		if m.IsSilenced(silenced) {
			continue
		}
		report.Issues++
		if m.IsSerious(failLevel) {
			report.Failed = true
		}
		line := m.String()
		switch {
		case style == nil:
		case m.IsSerious(LevelError):
			line = style.Error(line)
		default:
			line = style.Warning(line)
		}
		i := groupIndex(m.Level)
		groups[i] = append(groups[i], line)
	}

	var header string
	if report.Issues > 0 {
		header = "System check identified some issues:\n"
	}
	var rest strings.Builder
	for i, lines := range groups {
		if len(lines) == 0 {
			continue
		}
		name := debugGroup
		if i < len(levelGroups) {
			name = levelGroups[i].name
		}
		slices.Sort(lines)
		rest.WriteString("\n" + name + ":\n" + strings.Join(lines, "\n") + "\n")
	}
	if displayNumErrors {
		if report.Issues > 0 {
			rest.WriteString("\n")
		}
		fmt.Fprintf(&rest, "System check identified %s (%d silenced).\n", issueCount(report.Issues), len(messages)-report.Issues)
	}
	report.Text = header + rest.String()
	errorHeader := "SystemCheckError: " + header
	if style != nil {
		errorHeader = style.Error(errorHeader)
	}
	report.errorText = errorHeader + rest.String()
	return report
}

// issueCount returns the number of issues in the words of Django's last report
// line: "no issues", "1 issue" or "<n> issues".
func issueCount(n int) string {
	switch n {
	case 0:
		return "no issues"
	case 1:
		return "1 issue"
	default:
		return fmt.Sprintf("%d issues", n)
	}
}

// SystemCheckError is the error of a failed run (Django's SystemCheckError).
type SystemCheckError struct {
	// Report is the report of the run.
	Report Report
}

// Error returns the text of the report without its final line end. Django
// prints "SystemCheckError: " before it; the caller adds that prefix.
func (e *SystemCheckError) Error() string {
	return strings.TrimSuffix(e.Report.Text, "\n")
}

// Formatted returns the text a command line prints for the error, as Django's
// run_from_argv writes a SystemCheckError: "SystemCheckError: " and the
// report. manage.Registry.Run prints it this way.
func (e *SystemCheckError) Formatted() string {
	if e.Report.errorText != "" {
		return e.Report.errorText
	}
	return "SystemCheckError: " + e.Report.Text
}
