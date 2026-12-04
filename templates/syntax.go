package templates

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// tagRe finds the tags of a template source like the lexer of Django
// (tag_re in django/template/base.py): a tag ends on the line it starts on,
// so a "{{" without "}}" on the same line is text.
var tagRe = regexp.MustCompile(`\{%.*?%\}|\{\{.*?\}\}|\{#.*?#\}`)

// blockSuperRe finds Django's spelling of the parent block's content.
var blockSuperRe = regexp.MustCompile(`\bblock\.super\b`)

// dictViewRe finds a {% for %} tag that iterates over the items, keys or
// values of a variable, see dictViewFilter.
var dictViewRe = regexp.MustCompile(`^(.*\sin\s+)([A-Za-z_][\w.]*)\.(items|keys|values)(\s.*|-?%\})$`)

// translatedRe finds a string literal marked for translation, _("text").
// There is no translation catalog, so the literal stands for itself.
var translatedRe = regexp.MustCompile(`\b_\(\s*("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')\s*\)`)

// outFilter is the filter rewrite appends to every {{ }} tag, see
// filterOut.
const outFilter = "_out"

// rewrite turns a Django template source into one that pongo2 renders the way
// Django does. It covers what pongo2 cannot be taught through its tag
// and filter registry:
//
//   - text that Django's lexer leaves alone but pongo2 would read as a tag
//     (a "{{" without "}}" on its line, the content of {% verbatim %}), see
//     literalText;
//   - {# #} comments and {% comment %} blocks, which are removed with
//     everything in them;
//   - {{ block.super }}, which pongo2 only knows as {{ block.Super }};
//   - the conditions of {% if %} and {% elif %}, see rewriteCondition;
//   - a loop over mapping.items, .keys or .values, see dictViewFilter;
//   - the key of {% regroup %}, see regroupSyntax;
//   - the partial names of {% partialdef %} and {% partial %}, see
//     partialSyntax;
//   - {% extends %}, see extendsSyntax, and the names of {% block %}, which
//     Django checks;
//   - a backslash in a string literal, see keepBackslashes;
//   - string literals, which Django never escapes, see trustLiterals and
//     safeLiteral;
//   - the filters that escape their input themselves, which take the
//     autoescape setting of the {% autoescape %} block they are in, see
//     noEscapeFilters;
//   - the final filter of every {{ }} tag, see filterOut;
//   - the variable names Django rejects, see variableError, and the number
//     literals pongo2 reads otherwise, see numberLiterals.
//
// name is the template name, "" for a template given as a string. A rewrite
// keeps the line of every tag but {% extends %}, so the lines in error
// messages stay right; a column can shift by a few characters.
//
// autoescape is the setting of the engine. With it off the template is
// wrapped in {% autoescape off %}, as Django's engine option renders every
// template in a context with autoescaping off.
//
// extendsTo, unless nil, decides the parent of the {% extends %} tag. It
// gets the parent the tag names, with literal set for a string literal, and
// returns the parent to extend instead with ok set. An empty parent removes
// the tag.
func rewrite(src []byte, name string, autoescape bool, extendsTo func(parent string, literal bool) (to string, ok bool)) []byte {
	if bytes.IndexByte(src, '{') < 0 {
		return src
	}
	r := rewriter{
		autoescape: []bool{autoescape},
		out:        make([]byte, 0, len(src)+len(src)/8),
		name:       name,
		extendsTo:  extendsTo,
	}
	if !autoescape {
		// The wrapper goes on the first line, so the lines in error
		// messages stay right. finish closes it.
		r.out = append(r.out, autoescapeOffTag...)
	}
	last := 0
	for _, loc := range tagRe.FindAllIndex(src, -1) {
		r.addText(src[last:loc[0]])
		r.token(src[loc[0]:loc[1]])
		last = loc[1]
	}
	r.addText(src[last:])
	r.finish()
	return r.out
}

// rewriter holds the state of rewrite while it walks a source.
type rewriter struct {
	out []byte
	// text is the text that has not been written yet, see literalText.
	text []byte
	// autoescape is the stack of {% autoescape %} settings, innermost last.
	autoescape []bool
	// verbatim is, inside a {% verbatim %} block, the content of the tag
	// that ends it ("endverbatim" or "endverbatim name").
	verbatim string
	// commentTag is, inside a {% comment %} block, the tag that opened it.
	commentTag []byte
	// name and extendsTo are the arguments of rewrite.
	name      string
	extendsTo func(parent string, literal bool) (string, bool)
	// sawTag is set after a tag other than {# #}. {% extends %} must come
	// before such a tag.
	sawTag bool
	// extended is set after the {% extends %} tag.
	extended bool
	// extendsTag is the {% extends %} tag with a string literal. finish puts
	// it at the end: pongo2 loads the parent when it parses the tag, and a
	// syntax error in the rest must come first, as in Django.
	extendsTag []byte
	// extendsVar is set when a {% extends %} with a variable wraps the rest
	// of the template, see extendsVarTag.
	extendsVar bool
	// blocks holds the names of the {% block %} tags.
	blocks map[string]bool
}

// addText adds text of the template. Inside a comment only its line breaks
// are kept.
func (r *rewriter) addText(text []byte) {
	if r.commentTag != nil {
		r.text = append(r.text, bytes.Repeat([]byte{'\n'}, bytes.Count(text, []byte{'\n'}))...)
		return
	}
	r.text = append(r.text, text...)
}

// emit writes the pending text and then b.
func (r *rewriter) emit(b []byte) {
	r.out = append(r.out, literalText(r.text)...)
	r.text = r.text[:0]
	r.out = append(r.out, b...)
}

// finish writes what is left. An unclosed {% comment %} or {% verbatim %}
// is put back, so that pongo2 reports it as unclosed.
func (r *rewriter) finish() {
	switch {
	case r.commentTag != nil:
		r.emit(r.commentTag)
	case r.verbatim != "":
		r.emit([]byte("{% verbatim %}"))
	default:
		r.emit(nil)
	}
	if r.extendsVar {
		r.out = append(r.out, "{% end"+extendsVarTag+" %}"...)
	}
	if !r.autoescape[0] {
		// The {% extends %} tag must stay on the root level for pongo2.
		r.out = append(r.out, endAutoescapeTag...)
	}
	r.out = append(r.out, r.extendsTag...)
}

// autoescapeOffTag and endAutoescapeTag wrap a template of an engine with
// autoescaping off, see rewrite.
const (
	autoescapeOffTag = "{% autoescape off %}"
	endAutoescapeTag = "{% endautoescape %}"
)

// token handles one tag, as Django's lexer and parser see it.
func (r *rewriter) token(tag []byte) {
	kind := tag[1]
	content := strings.TrimSpace(string(tag[2 : len(tag)-2]))
	if r.verbatim != "" {
		if kind == '%' && content == r.verbatim {
			r.verbatim = ""
		} else {
			r.addText(tag)
		}
		return
	}
	if kind == '%' && (content == "verbatim" || strings.HasPrefix(content, "verbatim ")) {
		r.verbatim = "end" + content
		r.sawTag = true
		return
	}
	if r.commentTag != nil {
		if kind == '%' && content == "endcomment" {
			r.commentTag = nil
			if len(r.text) > 0 {
				// The line breaks of the comment go into a pongo2
				// comment, which keeps the line numbers of the tags
				// after it without printing them.
				r.out = append(r.out, "{% comment %}"...)
				r.out = append(r.out, r.text...)
				r.out = append(r.out, "{% endcomment %}"...)
				r.text = r.text[:0]
			}
		}
		return
	}
	switch kind {
	case '#':
	case '{':
		r.emit(r.variable(tag))
		r.sawTag = true
	default:
		r.emit(r.block(tag))
	}
}

// variable rewrites a {{ }} tag.
func (r *rewriter) variable(tag []byte) []byte {
	inner := bytes.TrimRightFunc(tag[2:len(tag)-2], unicode.IsSpace)
	body := bytes.TrimLeftFunc(inner, unicode.IsSpace)
	if len(body) == 0 {
		return tag
	}
	if msg := variableError(string(body)); msg != "" {
		return syntaxError(msg)
	}
	// Django strips the contents of a tag with str.strip, which also removes
	// Unicode white space such as a no-break space. pongo2 knows ASCII white
	// space only, so the leading white space becomes plain spaces.
	inner = append(bytes.Repeat([]byte{' '}, len(inner)-len(body)), body...)
	inner = safeLiteral(numberLiterals(r.expression(inner), true))
	out := make([]byte, 0, len(inner)+len(outFilter)+8)
	out = append(out, "{{"...)
	out = append(out, inner...)
	out = append(out, "|"+outFilter+" }}"...)
	return out
}

// block rewrites a {% %} tag.
func (r *rewriter) block(tag []byte) []byte {
	_, name, args, _ := tagParts(tag)
	if name == "extends" {
		return r.extendsSyntax(tag)
	}
	r.sawTag = true
	switch name {
	case "comment":
		r.commentTag = tag
		return nil
	case "partialdef", "endpartialdef", "partial":
		return partialSyntax(tag)
	case "include":
		if bits := splitBits(args); len(bits) > 0 {
			arg, err := relativeName(r.name, bits[0], true)
			if err != nil {
				return syntaxError(err.Error())
			}
			head, _, _, tail := tagParts(tag)
			tag = []byte(head + strings.Replace(args, bits[0], arg, 1) + tail)
		}
	case "block":
		if bits := splitBits(args); len(bits) == 1 {
			if r.blocks[bits[0]] {
				return syntaxError("'block' tag with name '" + bits[0] + "' appears more than once")
			}
			if r.blocks == nil {
				r.blocks = map[string]bool{}
			}
			r.blocks[bits[0]] = true
		}
	case "autoescape":
		switch strings.TrimSpace(args) {
		case "on":
			r.autoescape = append(r.autoescape, true)
		case "off":
			r.autoescape = append(r.autoescape, false)
		}
		return tag
	case "endautoescape":
		if len(r.autoescape) > 1 {
			r.autoescape = r.autoescape[:len(r.autoescape)-1]
		}
		return tag
	case "filter":
		// The first filter of the tag has no "|" in front.
		for _, f := range filterNameRe.FindAllStringSubmatch("|"+args, -1) {
			if f[2] == "escape" || f[2] == "safe" {
				return syntaxError(`"filter ` + f[2] + `" is not permitted.  Use the "autoescape" tag instead.`)
			}
		}
		if !r.autoescape[len(r.autoescape)-1] {
			head, _, _, tail := tagParts(tag)
			tag = []byte(head + string(noEscapeFilters([]byte("|" + args))[1:]) + tail)
		}
	}
	repl := r.expression(tag)
	switch name {
	case "if", "elif":
		head, _, args, tail := tagParts(repl)
		if cond, ok := rewriteCondition(splitBits(args)); ok {
			repl = []byte(head + " " + cond + " " + tail)
		}
	case "for":
		repl = dictViewRe.ReplaceAll(repl, []byte("$1$2.$3|_dict_$3:$2$4"))
	case "with", "include":
		repl = safeAssignments(repl)
	case "regroup":
		repl = regroupSyntax(repl)
	case "block", "endblock":
		// pongo2 takes an identifier as block name: "1e3" is one, the
		// decimal "1000.0" is not.
		return repl
	}
	return numberLiterals(repl, false)
}

// extendsSyntax checks a {% extends %} tag as Django does: one argument,
// once in a template and before any other tag. A tag with a string literal
// goes to the end of the source, see rewriter.extendsTag, and one with a
// variable wraps the rest of the template, see extendsVarTag.
func (r *rewriter) extendsSyntax(tag []byte) []byte {
	head, _, args, tail := tagParts(tag)
	bits := splitBits(args)
	switch {
	case len(bits) != 1:
		return syntaxError("'extends' takes one argument")
	case r.sawTag:
		origin := "the template"
		if r.name != "" {
			origin = pyRepr(r.name)
		}
		contents := strings.TrimSpace(string(tag[2 : len(tag)-2]))
		return syntaxError("{% " + contents + " %} must be the first tag in " + origin + ".")
	case r.extended:
		return syntaxError("'extends' cannot appear more than once in the same template")
	}
	r.extended = true
	arg, err := relativeName(r.name, bits[0], false)
	if err != nil {
		return syntaxError(err.Error())
	}
	parent, literal := arg, isLiteral(arg)
	if literal {
		parent = parent[1 : len(parent)-1]
	}
	if r.extendsTo != nil {
		if to, ok := r.extendsTo(parent, literal); ok {
			if to != "" {
				r.extendsTag = []byte(head + " " + quoteName(to) + " " + tail)
			}
			return nil
		}
	}
	if literal {
		r.extendsTag = r.expression([]byte(head + " " + arg + " " + tail))
		return nil
	}
	r.extendsVar = true
	return []byte("{% " + extendsVarTag + " " + quoteName(bits[0]) + " " + string(r.expression([]byte(bits[0]))) + " %}")
}

// partialSyntax checks the arguments of {% partialdef %}, {% endpartialdef %}
// and {% partial %} as Django does, and quotes the partial name for pongo2.
// A name is any word, such as "card-1", "{curly}" or "'two words'" with its
// quotes.
func partialSyntax(tag []byte) []byte {
	head, name, args, tail := tagParts(tag)
	bits := splitBits(args)
	switch name {
	case "partialdef":
		switch {
		case len(bits) == 0:
			return syntaxError("'partialdef' tag requires a name")
		case len(bits) > 2:
			return syntaxError("'partialdef' tag takes at most 2 arguments")
		case len(bits) == 2 && bits[1] != "inline":
			return syntaxError("The 'inline' argument does not have any parameters; " +
				"either use 'inline' or remove it completely.")
		}
		bits[0] = quoteName(bits[0])
	case "partial":
		if len(bits) != 1 {
			return syntaxError("'partial' tag requires a single argument")
		}
		bits[0] = quoteName(bits[0])
	default:
		// Django compares everything after "endpartialdef" with the name.
		if len(bits) > 0 {
			bits = []string{quoteName(strings.Join(bits, " "))}
		}
	}
	return []byte(head + " " + strings.Join(bits, " ") + " " + tail)
}

// regroupSyntax checks the arguments of a {% regroup %} tag as Django does
// and prefixes the key with the variable name: Django evaluates
// "name.key" with each element of the list bound to name.
func regroupSyntax(tag []byte) []byte {
	head, _, args, tail := tagParts(tag)
	bits := splitBits(args)
	switch {
	case len(bits) != 5:
		return syntaxError("'regroup' tag takes five arguments")
	case bits[1] != "by":
		return syntaxError("second argument to 'regroup' tag must be 'by'")
	case bits[3] != "as":
		return syntaxError("next-to-last argument to 'regroup' tag must be 'as'")
	}
	bits[2] = bits[4] + "." + bits[2]
	return []byte(head + " " + strings.Join(bits, " ") + " " + tail)
}

// assignedLiteralRe matches a {% with %} or {% include ... with %} argument
// that assigns a string literal.
var assignedLiteralRe = regexp.MustCompile(`^\w+=("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')$`)

// safeAssignments marks the string literals a {% with %} or {% include %}
// tag assigns as safe, so that {% with x="<b>" %}{{ x }} prints them as
// written, like Django.
func safeAssignments(tag []byte) []byte {
	head, name, args, tail := tagParts(tag)
	bits := splitBits(args)
	changed := false
	for i, bit := range bits {
		// {% with "text" as name %} is the older form.
		legacy := name == "with" && i == 0 && len(bits) == 3 && bits[1] == "as" && isLiteral(bit)
		if legacy || assignedLiteralRe.MatchString(bit) {
			bits[i] = bit + "|" + safeLiteralFilter
			changed = true
		}
	}
	if !changed {
		return tag
	}
	return []byte(head + " " + strings.Join(bits, " ") + " " + tail)
}

// expression applies the rewrites that hold for every expression of a tag.
func (r *rewriter) expression(b []byte) []byte {
	if bytes.IndexByte(b, '\\') >= 0 {
		b = quotedRe.ReplaceAllFunc(b, keepBackslashes)
	}
	if bytes.Contains(b, []byte("_(")) {
		b = translatedRe.ReplaceAll(b, []byte("$1"))
	}
	if bytes.Contains(b, []byte("default")) || bytes.Contains(b, []byte("join")) {
		b = trustLiterals(b)
	}
	if bytes.Contains(b, []byte("block.super")) {
		b = blockSuperRe.ReplaceAll(b, []byte("block.Super"))
	}
	if !r.autoescape[len(r.autoescape)-1] {
		b = noEscapeFilters(b)
	}
	return b
}

// syntaxError returns a tag that fails to compile with msg, for a template
// Django rejects but pongo2 would accept.
func syntaxError(msg string) []byte {
	return []byte("{% " + syntaxErrorTag + " " + strconv.Quote(msg) + " %}")
}

// literalText returns text that pongo2 prints as it is. Text with "{{",
// "{%" or "{#" in it, or that ends with "{" in front of a tag, is wrapped in
// pongo2's {% verbatim %}, which ends at the first "{% endverbatim %}"; an
// "{% endverbatim %}" in the text is put together from {% templatetag %}.
func literalText(text []byte) []byte {
	if !bytes.Contains(text, []byte("{{")) && !bytes.Contains(text, []byte("{%")) &&
		!bytes.Contains(text, []byte("{#")) && !bytes.HasSuffix(text, []byte("{")) {
		return text
	}
	const end = "{% endverbatim %}"
	var out []byte
	for i, part := range bytes.Split(text, []byte(end)) {
		if i > 0 {
			out = append(out, "{% templatetag openblock %} endverbatim {% templatetag closeblock %}"...)
		}
		if len(part) > 0 {
			out = append(out, "{% verbatim %}"...)
			out = append(out, part...)
			out = append(out, end...)
		}
	}
	return out
}

// safeLiteral marks a string literal that starts a {{ }} expression as safe:
// Django prints {{ "<b>" }} as written.
func safeLiteral(inner []byte) []byte {
	trimmed := bytes.TrimLeft(inner, " \t")
	loc := quotedRe.FindIndex(trimmed)
	if loc == nil || loc[0] != 0 {
		return inner
	}
	rest := bytes.TrimLeft(trimmed[loc[1]:], " \t")
	if len(rest) > 0 && rest[0] != '|' {
		return inner
	}
	at := len(inner) - len(trimmed) + loc[1]
	out := make([]byte, 0, len(inner)+len(safeLiteralFilter)+1)
	out = append(out, inner[:at]...)
	out = append(out, "|"+safeLiteralFilter...)
	return append(out, inner[at:]...)
}

// filterNameRe finds the filters of an expression: a "|", then the name.
var filterNameRe = regexp.MustCompile(`\|(\s*)(\w+)`)

// noEscapeFilters renames, outside string literals, the filters that escape
// their input themselves (Django's needs_autoescape filters) to the variant
// for {% autoescape off %}, see autoescapeFilter.
func noEscapeFilters(b []byte) []byte {
	var out []byte
	last := 0
	rename := func(seg []byte) []byte {
		return filterNameRe.ReplaceAllFunc(seg, func(m []byte) []byte {
			sub := filterNameRe.FindSubmatch(m)
			name := strings.TrimPrefix(string(sub[2]), literalPrefix)
			if !needsAutoescape[name] {
				return m
			}
			return []byte("|" + string(sub[1]) + noEscapePrefix + name)
		})
	}
	for _, loc := range quotedRe.FindAllIndex(b, -1) {
		out = append(out, rename(b[last:loc[0]])...)
		out = append(out, b[loc[0]:loc[1]]...)
		last = loc[1]
	}
	return append(out, rename(b[last:])...)
}

// tagParts splits a {% %} tag into the text up to the end of its name, the
// name, the arguments and the closing delimiter. A {{ }} tag has no name.
func tagParts(tag []byte) (head, name, args, tail string) {
	s := string(tag)
	if !strings.HasPrefix(s, "{%") {
		return s, "", "", ""
	}
	start, end := 2, len(s)-2
	// "{%-" and "-%}" trim the white space around a tag.
	if start < end && s[start] == '-' {
		start++
	}
	if end > start && s[end-1] == '-' {
		end--
	}
	body := strings.TrimLeft(s[start:end], " \t")
	nameLen := strings.IndexAny(body, " \t")
	if nameLen < 0 {
		nameLen = len(body)
	}
	headLen := end - len(body) + nameLen
	return s[:headLen], body[:nameLen], s[headLen:end], s[end:]
}

// splitBits splits the arguments of a tag at white space and keeps quoted
// strings whole, as Django's Token.split_contents does.
func splitBits(s string) []string {
	var bits []string
	start := -1
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			switch c {
			case '\\':
				i++
			case quote:
				quote = 0
			}
		case c == ' ' || c == '\t':
			if start >= 0 {
				bits = append(bits, s[start:i])
				start = -1
			}
		default:
			if c == '"' || c == '\'' {
				quote = c
			}
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		bits = append(bits, s[start:])
	}
	return bits
}

// quotedRe finds the string literals of a tag.
var quotedRe = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`)

// isLiteral reports whether s is one string literal.
func isLiteral(s string) bool {
	loc := quotedRe.FindStringIndex(s)
	return loc != nil && loc[0] == 0 && loc[1] == len(s)
}

// literalArgRe finds, at the end of the text in front of a string literal, a
// filter that prints its argument.
var literalArgRe = regexp.MustCompile(`\|\s*(default|default_if_none|join)\s*:\s*$`)

// literalPrefix marks the variant of a filter whose argument is a string
// literal of the template.
const literalPrefix = "_literal_"

// trustLiterals renames the filters default, default_if_none and join where
// their argument is a string literal: {{ items|join:"<br>" }} becomes
// {{ items|_literal_join:"<br>" }}. Django prints a string the template
// author wrote without escaping it and escapes one that comes from a
// variable. A pongo2 filter cannot tell the two apart, so the source decides
// which variant runs.
func trustLiterals(tag []byte) []byte {
	var out []byte
	last := 0
	for _, loc := range quotedRe.FindAllIndex(tag, -1) {
		before := tag[last:loc[0]]
		if m := literalArgRe.FindSubmatchIndex(before); m != nil {
			out = append(out, before[:m[2]]...)
			out = append(out, literalPrefix...)
			before = before[m[2]:]
		}
		out = append(out, before...)
		out = append(out, tag[loc[0]:loc[1]]...)
		last = loc[1]
	}
	if last == 0 {
		return tag
	}
	return append(out, tag[last:]...)
}

// keepBackslashes doubles the backslashes of a string literal that stand in
// front of an ordinary character. In Django such a backslash is part of the
// string, which is how a date format quotes a letter ("jS \o\f F"); pongo2
// rejects the literal. A backslash before a quote or another backslash is an
// escape in both and stays. pongo2 knows no \' escape, so a single-quoted
// literal becomes a double-quoted one, in which \' is a plain '; a
// backslash in front of the other quote is part of the string, as in
// Django's unescape_string_literal.
func keepBackslashes(lit []byte) []byte {
	single := len(lit) >= 2 && lit[0] == '\''
	out := make([]byte, 0, len(lit)+4)
	for i := 0; i < len(lit); i++ {
		c := lit[i]
		switch {
		case single && (i == 0 || i == len(lit)-1):
			out = append(out, '"')
			continue
		case single && c == '"':
			out = append(out, '\\', '"')
			continue
		}
		out = append(out, c)
		if c != '\\' || i+1 == len(lit) {
			continue
		}
		next := lit[i+1]
		switch {
		case single && next == '\'':
			out[len(out)-1] = '\''
		case single && next == '"':
			out = append(out, '\\', '\\', '"')
		case !single && next == '\'':
			out = append(out, '\\', '\'')
		case next == '"' || next == '\\':
			out = append(out, next)
		default:
			out = append(out, '\\')
			continue
		}
		i++
	}
	return out
}

// conditionWords are the words of a condition that are not operands.
var conditionWords = map[string]bool{
	"and": true, "or": true, "not": true, "in": true, "is": true,
	"==": true, "!=": true, "<": true, ">": true, "<=": true, ">=": true,
}

// rewriteCondition gives the condition of an {% if %} tag, written in
// Django's grammar, the meaning it has in Django. pongo2 reads the same words
// differently: "not" binds tighter than a comparison ("not a == b" is
// "(not a) == b"), "and" and "or" have one precedence ("a and b or c" is
// "a and (b or c)"), and "not in", "is" and "is not" are unknown. The result
// spells the grouping out with parentheses, which pongo2 understands.
//
// ok is false when nothing has to change or when the condition is not in
// Django's grammar (it has parentheses, "&&", "||" or "!"), which leaves a
// condition written for pongo2 as it is.
func rewriteCondition(bits []string) (cond string, ok bool) {
	for _, bit := range bits {
		bare := quotedRe.ReplaceAllString(bit, "")
		if strings.ContainsAny(bare, "()") || bare == "&&" || bare == "||" ||
			(strings.HasPrefix(bare, "!") && bare != "!=") {
			return "", false
		}
	}
	groups := [][]string{nil}
	for i := 0; ; i++ {
		clause, next, parsed := rewriteClause(bits, i)
		if !parsed {
			return "", false
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], clause)
		i = next
		if i == len(bits) {
			break
		}
		switch bits[i] {
		case "and":
		case "or":
			groups = append(groups, nil)
		default:
			return "", false
		}
	}
	ors := make([]string, len(groups))
	for i, group := range groups {
		ors[i] = strings.Join(group, " and ")
		if len(group) > 1 && len(groups) > 1 {
			ors[i] = "(" + ors[i] + ")"
		}
	}
	cond = strings.Join(ors, " or ")
	return cond, cond != strings.Join(bits, " ")
}

// rewriteClause rewrites the clause starting at bits[i]: an operand, or a
// comparison of two operands, with any number of "not" in front. next is the
// index after the clause.
func rewriteClause(bits []string, i int) (clause string, next int, ok bool) {
	negate := false
	for i < len(bits) && bits[i] == "not" {
		negate = !negate
		i++
	}
	if i == len(bits) || conditionWords[bits[i]] {
		return "", 0, false
	}
	left := bits[i]
	i++
	op := ""
	if i < len(bits) {
		following := ""
		if i+1 < len(bits) {
			following = bits[i+1]
		}
		switch bits[i] {
		case "not":
			if following != "in" {
				return "", 0, false
			}
			negate, op = !negate, "in"
			i += 2
		case "is":
			op = "=="
			i++
			if following == "not" {
				op = "!="
				i++
			}
		case "==", "!=", "<", ">", "<=", ">=", "in":
			op = bits[i]
			i++
		}
	}
	if op == "" {
		if negate {
			return "not " + left, i, true
		}
		return left, i, true
	}
	if i == len(bits) || conditionWords[bits[i]] {
		return "", 0, false
	}
	clause = left + " " + op + " " + bits[i]
	if negate {
		clause = "not (" + clause + ")"
	}
	return clause, i + 1, true
}

// The parts of Django's filter_re (django/template/base.py): a constant is a
// string literal, also inside _( ), and a variable or number is a run of
// word characters, points, plus and minus signs.
const (
	constantPattern = `_\((?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')\)|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`
	varPattern      = `[\pL\pM\pN_.+-]+`
)

var (
	// filterHeadRe matches the start of a filter expression, the value in
	// front of the filters; the group is a variable or number.
	filterHeadRe = regexp.MustCompile(`^(?:` + constantPattern + `|(` + varPattern + `))`)
	// filterNextRe matches one filter with its argument; the group is an
	// argument that is a variable or number.
	filterNextRe = regexp.MustCompile(`^\s*\|\s*[\pL\pM\pN_]+(?::(?:` + constantPattern + `|(` + varPattern + `)))?`)
)

// variableError returns the message of the TemplateSyntaxError Django's
// Variable raises for a variable of the {{ }} expression body, or "". The
// variables are checked in order until the body leaves Django's grammar: the
// rest, such as a pongo2 expression, is pongo2's to report.
func variableError(body string) string {
	m := filterHeadRe.FindStringSubmatchIndex(body)
	for m != nil {
		if m[2] >= 0 {
			if msg := variableNameError(body[m[2]:m[3]]); msg != "" {
				return msg
			}
		}
		body = body[m[1]:]
		m = filterNextRe.FindStringSubmatchIndex(body)
	}
	return ""
}

// variableNameError returns the message of the TemplateSyntaxError Django's
// Variable raises for v, a run of varPattern, or "" for a number or a
// valid name.
func variableNameError(v string) string {
	if isNumber(v) {
		return ""
	}
	if strings.Contains(v, "._") || v[0] == '_' {
		return "Variables and attributes may not begin with underscores: '" + v + "'"
	}
	for _, c := range []string{"+", "-"} {
		if strings.Contains(v, c) {
			return "Invalid character ('" + c + "') in variable name: '" + v + "'"
		}
	}
	return ""
}

// numberRe matches what Python's int() and float() read as a number, without
// the underscores between digits: digits with an optional point, sign and
// exponent, such as 5, -5, 5.2, .4 or 5.2e3.
var numberRe = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)

// plainNumberRe matches the unsigned numbers that pongo2 reads as Django
// does.
var plainNumberRe = regexp.MustCompile(`^\d+(?:\.\d+)?$`)

// isNumber reports whether Django's Variable reads s as a number. One that
// ends with a point is a name in Django.
func isNumber(s string) bool {
	return numberRe.MatchString(s) && !strings.HasSuffix(s, ".")
}

// numberFunc is the function in the globals of every engine that returns its
// argument, see numberLiterals.
const numberFunc = "_number"

// filterArgRe matches the text in front of a filter argument: the filter
// name and ":", after a "|" or as the first filter of {% filter %}.
var filterArgRe = regexp.MustCompile(`(?:\||^\{%-?\s*filter\s)\s*\w+:$`)

// numberLiterals rewrites, outside string literals, the number literals that
// pongo2 reads otherwise than Django. A float with an exponent (5.2e3) or
// without a digit in front of the point (.4) is written out as a decimal
// (5200.0, 0.4), and a plus sign is dropped. pongo2 reads no sign in a filter
// argument and applies a minus sign after the filters ("-5|add:1" is
// -(5|add:1)), so a negative number that is a filter argument or that a
// filter follows goes through numberFunc. filtered tells that a filter
// follows the end of b, as in a {{ }} tag.
func numberLiterals(b []byte, filtered bool) []byte {
	quoted := quotedRe.FindAllIndex(b, -1)
	var out []byte
	last := 0
	for i := 0; i < len(b); {
		if len(quoted) > 0 && i >= quoted[0][0] {
			i = max(i, quoted[0][1])
			quoted = quoted[1:]
			continue
		}
		if !isVarByte(b[i]) {
			i++
			continue
		}
		start := i
		for i < len(b) && isVarByte(b[i]) {
			i++
		}
		lit := string(b[start:i])
		repl, ok := numberText(lit)
		if !ok {
			continue
		}
		if repl[0] == '-' && (filterArgRe.Match(b[:start]) || followedByFilter(b[i:], filtered)) {
			repl = numberFunc + "(" + repl + ")"
		}
		if repl == lit {
			continue
		}
		out = append(out, b[last:start]...)
		out = append(out, repl...)
		last = i
	}
	if out == nil {
		return b
	}
	return append(out, b[last:]...)
}

// isVarByte reports whether c can be part of a run of varPattern. A byte of
// a multibyte character counts, as the character is a letter or a digit or
// ends the run in pongo2 anyway.
func isVarByte(c byte) bool {
	return c >= 0x80 || c == '_' || c == '.' || c == '+' || c == '-' ||
		('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

// followedByFilter reports whether rest, the text after a number, starts
// with a filter.
func followedByFilter(rest []byte, filtered bool) bool {
	rest = bytes.TrimLeft(rest, " \t")
	if len(rest) == 0 {
		return filtered
	}
	return rest[0] == '|'
}

// numberText returns the number s, a run of varPattern, as pongo2 reads it,
// with ok false when s is no number. A float is written out as Python's
// str() prints it, with a point, which makes pongo2 read a float.
func numberText(s string) (text string, ok bool) {
	if !isNumber(s) {
		return "", false
	}
	sign := ""
	switch s[0] {
	case '-':
		sign, s = "-", s[1:]
	case '+':
		s = s[1:]
	}
	if !plainNumberRe.MatchString(s) {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			// A number out of the range of a float64, which Python
			// reads as inf.
			return "", false
		}
		s = strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
	}
	return sign + s, true
}

// blockEnds are the tags Django's built-in block tags parse up to, in the
// order of Django's error messages.
var blockEnds = map[string][]string{
	"autoescape": {"endautoescape"},
	"block":      {"endblock"},
	"filter":     {"endfilter"},
	"for":        {"empty", "endfor"},
	"if":         {"elif", "else", "endif"},
	"ifchanged":  {"else", "endifchanged"},
	"localtime":  {"endlocaltime"},
	"spaceless":  {"endspaceless"},
	"timezone":   {"endtimezone"},
	"with":       {"endwith"},
}

// expectedEnds returns the tags Django's parser looks for at the first tag
// named name on the given line of src, the source of a template: the end
// tags of the innermost built-in block tag around it, nil outside one. It
// serves the message of an unknown tag, see Parser.invalid_block_tag.
// Other block tags are left out: an unknown tag in the block of a Library
// tag gets its end tags from ParseBlock.
func expectedEnds(src []byte, line int, name string) []string {
	var stack [][]string
	lineNo, at := 1, 0
	verbatim, comment := "", false
	for _, loc := range tagRe.FindAllIndex(src, -1) {
		lineNo += bytes.Count(src[at:loc[0]], []byte{'\n'})
		at = loc[0]
		tag := src[loc[0]:loc[1]]
		if tag[1] != '%' {
			continue
		}
		content := strings.TrimSpace(string(tag[2 : len(tag)-2]))
		switch {
		case verbatim != "":
			if content == verbatim {
				verbatim = ""
			}
			continue
		case comment:
			comment = content != "endcomment"
			continue
		case content == "comment" || strings.HasPrefix(content, "comment "):
			comment = true
			continue
		case content == "verbatim" || strings.HasPrefix(content, "verbatim "):
			verbatim = "end" + content
			continue
		}
		_, tagName, args, _ := tagParts(tag)
		if lineNo > line {
			break
		}
		if lineNo == line && tagName == name {
			if len(stack) == 0 {
				return nil
			}
			return stack[len(stack)-1]
		}
		if ends, ok := blockEnds[tagName]; ok {
			stack = append(stack, ends)
			continue
		}
		if tagName == "partialdef" {
			if bits := splitBits(args); len(bits) > 0 {
				stack = append(stack, []string{"endpartialdef", "endpartialdef " + bits[0]})
			}
			continue
		}
		if len(stack) == 0 {
			continue
		}
		top := stack[len(stack)-1]
		switch {
		case !slices.Contains(top, tagName):
		case strings.HasPrefix(tagName, "end"):
			stack = stack[:len(stack)-1]
		case tagName != "elif":
			// After {% else %} or {% empty %} only the end tag is left.
			stack[len(stack)-1] = top[len(top)-1:]
		}
	}
	return nil
}
