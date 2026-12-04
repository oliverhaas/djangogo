package admindocs

import (
	"math"
	"regexp"
	"strings"
	"unicode"
)

// Trim removes the indentation of a doc string, Python's inspect.cleandoc,
// which Django applies to every docstring. It expands tabs, strips the
// leading white space of the first line and the common indentation of the
// other lines, then drops blank lines at the start and at the end.
func Trim(doc string) string {
	lines := strings.Split(doc, "\n")
	for i, line := range lines {
		lines[i] = expandTabs(line)
	}
	margin := math.MaxInt
	for _, line := range lines[1:] {
		content := len(strings.TrimLeftFunc(line, unicode.IsSpace))
		if content > 0 {
			margin = min(margin, len(line)-content)
		}
	}
	lines[0] = strings.TrimLeftFunc(lines[0], unicode.IsSpace)
	if margin < math.MaxInt {
		for i := 1; i < len(lines); i++ {
			if len(lines[i]) > margin {
				lines[i] = lines[i][margin:]
			} else {
				lines[i] = ""
			}
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	return strings.Join(lines, "\n")
}

// expandTabs replaces the tabs of line with spaces up to the next multiple
// of eight columns, Python's str.expandtabs.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	col := 0
	for _, r := range line {
		if r == '\t' {
			n := 8 - col%8
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// paragraphBreak splits a doc string into its parts.
var paragraphBreak = regexp.MustCompile(`\n{2,}`)

// ParseDocstring splits a doc string into its title, its body and its
// metadata, Django's parse_docstring. The title is the first paragraph. The
// last paragraph is metadata when it starts with "Name: value" header lines,
// as an email header; the body is the paragraphs between.
func ParseDocstring(docstring string) (title, body string, metadata map[string]string) {
	metadata = map[string]string{}
	if docstring == "" {
		return "", "", metadata
	}
	parts := paragraphBreak.Split(Trim(docstring), -1)
	title = parts[0]
	if len(parts) == 1 {
		return title, "", metadata
	}
	metadata = parseHeaders(parts[len(parts)-1])
	if len(metadata) > 0 {
		body = strings.Join(parts[1:len(parts)-1], "\n\n")
	} else {
		body = strings.Join(parts[1:], "\n\n")
	}
	return title, body, metadata
}

// headerLine matches a line that Python's email feed parser reads as a
// header or a continuation line.
var headerLine = regexp.MustCompile(`^([\x21-\x39\x3b-\x7e]*:|[\t ])`)

// parseHeaders reads the header lines at the start of text as Python's
// email.parser.HeaderParser does with the compat32 policy. Reading stops at
// the first line that is not a header. A continuation line before any header
// and a header without a name are skipped. A later header replaces an
// earlier one of the same name, as dict(message.items()) does.
func parseHeaders(text string) map[string]string {
	out := map[string]string{}
	var name string
	var value strings.Builder
	flush := func() {
		if name != "" {
			out[name] = strings.TrimRight(value.String(), "\r\n")
		}
		name = ""
		value.Reset()
	}
	lines := strings.SplitAfter(text, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		if !headerLine.MatchString(line) {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			if name != "" {
				value.WriteString(line)
			}
			continue
		}
		flush()
		i := strings.IndexByte(line, ':')
		if i <= 0 {
			continue
		}
		name = line[:i]
		value.WriteString(strings.TrimLeft(line[i+1:], " \t"))
	}
	flush()
	return out
}

// GetReturnDataType returns a type name that the name of a method suggests,
// Django's get_return_data_type: "List" for GetXList, "Integer" for
// GetXCount and "" for any other name. Go method names are matched like
// Django's get_x_list and get_x_count.
func GetReturnDataType(funcName string) string {
	if strings.HasPrefix(funcName, "Get") || strings.HasPrefix(funcName, "get_") {
		switch {
		case strings.HasSuffix(funcName, "List") || strings.HasSuffix(funcName, "_list"):
			return "List"
		case strings.HasSuffix(funcName, "Count") || strings.HasSuffix(funcName, "_count"):
			return "Integer"
		}
	}
	return ""
}

// StripPTags removes the <p> and </p> tags of an HTML fragment, Django's
// strip_p_tags.
func StripPTags(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "<p>", ""), "</p>", "")
}

// The group matchers of Django's admindocs utils: the start of a named, an
// unnamed and a non-capturing group.
var (
	namedGroupMatcher         = regexp.MustCompile(`\(\?P(<[\p{L}\p{N}_]+>)`)
	unnamedGroupMatcher       = regexp.MustCompile(`\(`)
	nonCapturingGroupMatcher  = regexp.MustCompile(`\(\?:`)
	replaceMetacharacterChars = "?*+^$"
)

// groupEnd returns the end of the group whose opening text ends at end, the
// index after its balanced closing parenthesis, and false when the group
// does not close. Escaped parentheses do not count.
func groupEnd(end int, pattern string) (int, bool) {
	open := 1
	var prev byte
	for idx := end; idx < len(pattern); idx++ {
		val := pattern[idx]
		if val == '(' && prev != '\\' {
			open++
		} else if val == ')' && prev != '\\' {
			open--
		}
		prev = val
		if open == 0 {
			return idx + 1, true
		}
	}
	return 0, false
}

// group is a group of a pattern: its bounds and the submatch indexes of the
// matcher that found its start.
type group struct {
	start, end int
	match      []int
}

// findGroups returns the groups of pattern that matcher finds the start of,
// leaving out a group inside the previous one, Django's _find_groups.
func findGroups(pattern string, matcher *regexp.Regexp) []group {
	var out []group
	prevEnd := -1
	for _, m := range matcher.FindAllStringSubmatchIndex(pattern, -1) {
		end, ok := groupEnd(m[1], pattern)
		if !ok {
			continue
		}
		if prevEnd < 0 || m[0] > prevEnd {
			out = append(out, group{start: m[0], end: end, match: m})
		}
		prevEnd = end
	}
	return out
}

// ReplaceNamedGroups replaces the named groups of a regular expression with
// their names in angle brackets, Django's replace_named_groups:
// ^(?P<a>\w+)/b/(?P<c>\w+)/$ becomes ^<a>/b/<c>/$.
func ReplaceNamedGroups(pattern string) string {
	type replacement struct{ old, name string }
	groups := findGroups(pattern, namedGroupMatcher)
	reps := make([]replacement, 0, len(groups))
	for _, g := range groups {
		reps = append(reps, replacement{pattern[g.start:g.end], pattern[g.match[2]:g.match[3]]})
	}
	for _, r := range reps {
		pattern = strings.ReplaceAll(pattern, r.old, r.name)
	}
	return pattern
}

// ReplaceUnnamedGroups replaces the unnamed groups of a regular expression
// with "<var>", Django's replace_unnamed_groups: ^(?P<a>\w+)/b/(\w+)$
// becomes ^(?P<a>\w+)/b/<var>$.
func ReplaceUnnamedGroups(pattern string) string {
	// Go: Django adds pattern[:start] for every group, which repeats the
	// start of the pattern when there are several unnamed groups. This port
	// adds the text between the groups only; the result for one group is the
	// same.
	var b strings.Builder
	prevEnd := 0
	for _, g := range findGroups(pattern, unnamedGroupMatcher) {
		b.WriteString(pattern[prevEnd:g.start])
		b.WriteString("<var>")
		prevEnd = g.end
	}
	b.WriteString(pattern[prevEnd:])
	return b.String()
}

// RemoveNonCapturingGroups removes the non-capturing groups of a regular
// expression, Django's remove_non_capturing_groups: ^a(?:\w+)/b(?:\w+)
// becomes ^a/b.
func RemoveNonCapturingGroups(pattern string) string {
	var b strings.Builder
	prevEnd := 0
	for _, g := range findGroups(pattern, nonCapturingGroupMatcher) {
		b.WriteString(pattern[prevEnd:g.start])
		prevEnd = g.end
	}
	b.WriteString(pattern[prevEnd:])
	return b.String()
}

// ReplaceMetacharacters removes the unescaped metacharacters ? * + ^ $ and
// the anchors \b \B \A \Z of a regular expression and unescapes the escaped
// ones, Django's replace_metacharacters. It does what Django's
// re.sub(r"((?:^|(?<!\\))(?:\\\\)*)(\\?)([?*+^$]|\\[bBAZ])", ...) does,
// written out because Go's regexp has no lookbehind.
func ReplaceMetacharacters(pattern string) string {
	var b strings.Builder
	p := 0
	for p < len(pattern) {
		if end, out, ok := matchMetacharacter(pattern, p); ok {
			b.WriteString(out)
			p = end
			continue
		}
		b.WriteByte(pattern[p])
		p++
	}
	return b.String()
}

// matchMetacharacter tries the expression of ReplaceMetacharacters at p with
// the backtracking order of Python's re: as many escaped backslashes as
// possible first, an escaping backslash before none. It returns the end of
// the match and its replacement.
func matchMetacharacter(pattern string, p int) (int, string, bool) {
	// (?:^|(?<!\\)): the start of the pattern or no backslash before p.
	if p > 0 && pattern[p-1] == '\\' {
		return 0, "", false
	}
	pairs := 0
	for p+2*pairs+1 < len(pattern) && pattern[p+2*pairs] == '\\' && pattern[p+2*pairs+1] == '\\' {
		pairs++
	}
	for k := pairs; k >= 0; k-- {
		g1End := p + 2*k
		for _, escaped := range []bool{true, false} {
			g3Start := g1End
			if escaped {
				if g3Start >= len(pattern) || pattern[g3Start] != '\\' {
					continue
				}
				g3Start++
			}
			g3End, ok := metacharacterAt(pattern, g3Start)
			if !ok {
				continue
			}
			if escaped {
				return g3End, pattern[p:g1End] + pattern[g3Start:g3End], true
			}
			return g3End, pattern[p:g1End], true
		}
	}
	return 0, "", false
}

// metacharacterAt matches ([?*+^$]|\\[bBAZ]) at i and returns its end.
func metacharacterAt(pattern string, i int) (int, bool) {
	if i >= len(pattern) {
		return 0, false
	}
	if strings.IndexByte(replaceMetacharacterChars, pattern[i]) >= 0 {
		return i + 1, true
	}
	if pattern[i] == '\\' && i+1 < len(pattern) && strings.IndexByte("bBAZ", pattern[i+1]) >= 0 {
		return i + 2, true
	}
	return 0, false
}

// SimplifyRegex turns a URL pattern into a form people read more easily,
// Django's simplify_regex: ^(?P<sport_slug>\w+)/athletes/(?P<athlete_slug>\w+)/$
// becomes /<sport_slug>/athletes/<athlete_slug>/.
func SimplifyRegex(pattern string) string {
	pattern = RemoveNonCapturingGroups(pattern)
	pattern = ReplaceNamedGroups(pattern)
	pattern = ReplaceUnnamedGroups(pattern)
	pattern = ReplaceMetacharacters(pattern)
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	return pattern
}
