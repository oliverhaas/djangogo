package admindocs

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// roles maps the reST roles of admindocs to the URL formats of their
// targets, Django's ROLES. The first verb takes the link base, the second
// the target.
var roles = map[string]string{
	"model":    "%s/models/%s/",
	"view":     "%s/views/%s/",
	"template": "%s/templates/%s/",
	"filter":   "%s/filters/#%s",
	"tag":      "%s/tags/#%s",
}

// explicitTitle splits role content of the form "title <target>".
var explicitTitle = regexp.MustCompile(`(?s)^(.+?)\s*<([^<]*?)>$`)

// splitExplicitTitle splits role content into its title and its target,
// Django's split_explicit_title. Content without a target is both.
func splitExplicitTitle(text string) (bool, string, string) {
	if m := explicitTitle.FindStringSubmatch(text); m != nil {
		return true, m[1], m[2]
	}
	return false, text, text
}

// ParseRST converts text from reStructuredText to an HTML fragment, Django's
// parse_rst. defaultContext is the role of interpreted text without one:
// "model", "view", "template", "filter" or "tag". thing names the text in
// system messages, such as "model:Person". linkBase is the URL of the
// documentation root; the links of the roles start with it.
//
// Go: Django runs docutils. This port renders the subset that doc strings
// use, the way docutils' html4css1 writer does: paragraphs, sections with
// h3 as the first level, definition and bullet lists, block quotes, literal
// blocks after "::", comments, inline literals, strong and emphasized text,
// interpreted text with the admindocs roles, external links and standalone
// URLs. The raw and include directives are disabled, as in Django, and so
// is every other directive.
func ParseRST(text, defaultContext, thing, linkBase string) string {
	p := &rstParser{context: defaultContext, source: "<string>", linkBase: strings.TrimRight(linkBase, "/")}
	if thing != "" {
		p.source = "<" + thing + ">"
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRightFunc(expandTabs(line), unicode.IsSpace)
	}
	// Django wraps the text in three lines that set the default role, so
	// the first line of the text is line 4 of the document.
	nodes := docTitle(buildSections(p.blocks(lines, 4, true)))
	var b strings.Builder
	p.renderBody(&b, nodes, 0, false)
	return b.String()
}

// rstKind is the kind of an rstNode.
type rstKind int

// The kinds of rstNode.
const (
	kindPara rstKind = iota
	kindTitle
	kindSection
	kindLiteral
	kindDefList
	kindDefItem
	kindBullet
	kindItem
	kindQuote
	kindMessage
)

// rstNode is a block of a parsed document.
type rstNode struct {
	kind rstKind
	// text is the text of a paragraph, the title of a section, the term of a
	// definition, the content of a literal block or the message of a system
	// message.
	text string
	// style is the underline character of a section title.
	style byte
	// children are the blocks of a section, a list, a list item, a
	// definition or a block quote.
	children []*rstNode
	// level, kindName, line and literal describe a system message.
	level    int
	kindName string
	line     int
	literal  string
}

// rstParser holds the settings of one ParseRST call.
type rstParser struct {
	context  string
	source   string
	linkBase string
}

// indentOf returns the number of spaces at the start of line.
func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// blank reports whether line holds white space only.
func blank(line string) bool {
	return strings.TrimSpace(line) == ""
}

// indentedEnd returns the index of the first line at or after i that is
// neither blank nor indented.
func indentedEnd(lines []string, i int) int {
	for i < len(lines) && (blank(lines[i]) || indentOf(lines[i]) > 0) {
		i++
	}
	return i
}

// trimBlank drops the blank lines at the end of lines.
func trimBlank(lines []string) []string {
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// dedent removes the common indentation of lines.
func dedent(lines []string) []string {
	margin := -1
	for _, line := range lines {
		if blank(line) {
			continue
		}
		if n := indentOf(line); margin < 0 || n < margin {
			margin = n
		}
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		if len(line) >= margin && margin > 0 {
			out[i] = line[margin:]
		} else {
			out[i] = strings.TrimLeft(line, " ")
		}
	}
	return out
}

// isUnderline reports whether under underlines the section title title: a
// line of one repeated punctuation character, as long as the title or at
// least four characters long.
func isUnderline(under, title string) bool {
	if len(under) < 2 || indentOf(title) > 0 || blank(title) {
		return false
	}
	c := under[0]
	if !strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", rune(c)) {
		return false
	}
	for i := 0; i < len(under); i++ {
		if under[i] != c {
			return false
		}
	}
	return len(under) >= utf8.RuneCountInString(title) || len(under) >= 4
}

// bulletMarker returns the bullet that starts line, or "".
func bulletMarker(line string) string {
	if len(line) >= 2 && strings.IndexByte("-*+", line[0]) >= 0 && line[1] == ' ' {
		return line[:1]
	}
	return ""
}

// directive matches the first line of a directive.
var directive = regexp.MustCompile(`^\.\. +([A-Za-z0-9]+(?:[-_.+:][A-Za-z0-9]+)*) ?::(?: +.*)?$`)

// blocks parses lines into blocks. line is the line number of lines[0] in
// the document, for system messages. Section titles count at the top level
// only.
func (p *rstParser) blocks(lines []string, line int, top bool) []*rstNode {
	var out []*rstNode
	i := 0
	for i < len(lines) {
		cur := lines[i]
		switch {
		case blank(cur):
			i++
		case indentOf(cur) > 0:
			end := indentedEnd(lines, i)
			block := dedent(trimBlank(lines[i:end]))
			out = append(out, &rstNode{kind: kindQuote, children: p.blocks(block, line+i, false)})
			i = end
		case cur == ".." || strings.HasPrefix(cur, ".. "):
			end := indentedEnd(lines, i+1)
			if n := p.explicit(trimBlank(lines[i:end]), line+i); n != nil {
				out = append(out, n)
			}
			i = end
		case top && i+1 < len(lines) && isUnderline(lines[i+1], cur):
			out = append(out, &rstNode{kind: kindTitle, text: cur, style: lines[i+1][0]})
			i += 2
		case bulletMarker(cur) != "":
			var n *rstNode
			n, i = p.bulletList(lines, i, line)
			out = append(out, n)
		case i+1 < len(lines) && !blank(lines[i+1]) && indentOf(lines[i+1]) > 0:
			var n *rstNode
			n, i = p.definitionList(lines, i, line)
			out = append(out, n)
		default:
			out, i = p.paragraph(out, lines, i, line)
		}
	}
	return out
}

// paragraph appends the paragraph at lines[i] to out, with the literal block
// that follows a paragraph ending in "::".
func (p *rstParser) paragraph(out []*rstNode, lines []string, i, line int) ([]*rstNode, int) {
	start := i
	for i < len(lines) && !blank(lines[i]) && indentOf(lines[i]) == 0 {
		i++
	}
	text := strings.Join(lines[start:i], "\n")
	literal := strings.HasSuffix(text, "::")
	if literal {
		switch {
		case strings.TrimSpace(text) == "::":
			text = ""
		case len(text) >= 3 && unicode.IsSpace(rune(text[len(text)-3])):
			text = strings.TrimRightFunc(text[:len(text)-3], unicode.IsSpace)
		default:
			text = text[:len(text)-1]
		}
	}
	if text != "" {
		out = append(out, &rstNode{kind: kindPara, text: text})
	}
	if !literal {
		return out, i
	}
	j := i
	for j < len(lines) && blank(lines[j]) {
		j++
	}
	if j < len(lines) && indentOf(lines[j]) > 0 {
		end := indentedEnd(lines, j)
		block := dedent(trimBlank(lines[j:end]))
		out = append(out, &rstNode{kind: kindLiteral, text: strings.Join(block, "\n")})
		i = end
	}
	return out, i
}

// definitionList parses the definition list that starts at lines[i]: terms
// at the left margin, each followed by its indented definition.
func (p *rstParser) definitionList(lines []string, i, line int) (*rstNode, int) {
	n := &rstNode{kind: kindDefList}
	for i+1 < len(lines) {
		term := lines[i]
		if blank(term) || indentOf(term) > 0 || strings.HasPrefix(term, "..") || bulletMarker(term) != "" ||
			blank(lines[i+1]) || indentOf(lines[i+1]) == 0 {
			break
		}
		end := indentedEnd(lines, i+1)
		def := dedent(trimBlank(lines[i+1 : end]))
		n.children = append(n.children, &rstNode{kind: kindDefItem, text: term, children: p.blocks(def, line+i+1, false)})
		i = end
	}
	return n, i
}

// bulletList parses the bullet list that starts at lines[i].
func (p *rstParser) bulletList(lines []string, i, line int) (*rstNode, int) {
	n := &rstNode{kind: kindBullet}
	marker := bulletMarker(lines[i])
	for i < len(lines) && bulletMarker(lines[i]) == marker {
		end := indentedEnd(lines, i+1)
		item := append([]string{strings.TrimLeft(lines[i][1:], " ")}, dedent(trimBlank(lines[i+1:end]))...)
		n.children = append(n.children, &rstNode{kind: kindItem, children: p.blocks(item, line+i, false)})
		i = end
	}
	return n, i
}

// explicit parses an explicit markup block: a directive or a comment.
// Comments, targets and substitution definitions render nothing.
func (p *rstParser) explicit(block []string, line int) *rstNode {
	m := directive.FindStringSubmatch(block[0])
	if m == nil {
		return nil
	}
	name := strings.ToLower(m[1])
	msg := &rstNode{kind: kindMessage, line: line, literal: strings.Join(block, "\n")}
	switch name {
	case "raw", "include":
		// Django sets raw_enabled and file_insertion_enabled to False.
		msg.level, msg.kindName = 2, "WARNING"
		msg.text = fmt.Sprintf("%q directive disabled.", name)
	case "default-role":
		return nil
	default:
		msg.level, msg.kindName = 3, "ERROR"
		msg.text = fmt.Sprintf("Unknown directive type %q.", m[1])
	}
	return msg
}

// buildSections nests the blocks that follow each section title in its
// section. The levels follow the order in which the underline styles first
// appear, as in docutils.
func buildSections(nodes []*rstNode) []*rstNode {
	var styles []byte
	root := &rstNode{kind: kindSection}
	stack := []*rstNode{root}
	for _, n := range nodes {
		if n.kind != kindTitle {
			top := stack[len(stack)-1]
			top.children = append(top.children, n)
			continue
		}
		level := slices.Index(styles, n.style)
		if level < 0 {
			styles = append(styles, n.style)
			level = len(styles) - 1
		}
		depth := min(level+1, len(stack))
		stack = stack[:depth]
		sec := &rstNode{kind: kindSection, text: n.text}
		parent := stack[len(stack)-1]
		parent.children = append(parent.children, sec)
		stack = append(stack, sec)
	}
	return root.children
}

// docTitle promotes a lone section to the document title, which the
// fragment leaves out, docutils' doctitle_xform.
func docTitle(nodes []*rstNode) []*rstNode {
	if len(nodes) == 1 && nodes[0].kind == kindSection {
		return nodes[0].children
	}
	return nodes
}

// renderBody renders nodes. With firstLast the first and last paragraphs
// get the classes first and last, as in the body of a list item.
func (p *rstParser) renderBody(b *strings.Builder, nodes []*rstNode, depth int, firstLast bool) {
	for i, n := range nodes {
		var class []string
		if firstLast && i == 0 {
			class = append(class, "first")
		}
		if firstLast && i == len(nodes)-1 {
			class = append(class, "last")
		}
		p.renderNode(b, n, depth, strings.Join(class, " "))
	}
}

// renderCompact renders the body of a definition or a list item: a single
// paragraph without its <p> tag.
func (p *rstParser) renderCompact(b *strings.Builder, nodes []*rstNode, depth int) {
	if len(nodes) == 1 && nodes[0].kind == kindPara {
		b.WriteString(p.inline(nodes[0].text))
		return
	}
	p.renderBody(b, nodes, depth, true)
}

// renderNode renders one block as docutils' html4css1 writer does.
func (p *rstParser) renderNode(b *strings.Builder, n *rstNode, depth int, class string) {
	switch n.kind {
	case kindPara:
		if class != "" {
			fmt.Fprintf(b, `<p class="%s">`, class)
		} else {
			b.WriteString("<p>")
		}
		b.WriteString(p.inline(n.text))
		b.WriteString("</p>\n")
	case kindSection:
		fmt.Fprintf(b, "<div class=\"section\" id=\"%s\">\n", makeID(n.text))
		fmt.Fprintf(b, "<h%d>%s</h%d>\n", depth+3, p.inline(n.text), depth+3)
		p.renderBody(b, n.children, depth+1, false)
		b.WriteString("</div>\n")
	case kindLiteral:
		b.WriteString("<pre class=\"literal-block\">\n")
		b.WriteString(encode(n.text))
		b.WriteString("\n</pre>\n")
	case kindDefList:
		b.WriteString("<dl class=\"docutils\">\n")
		for _, item := range n.children {
			b.WriteString("<dt>")
			b.WriteString(p.inline(item.text))
			b.WriteString("</dt>\n<dd>")
			p.renderCompact(b, item.children, depth)
			b.WriteString("</dd>\n")
		}
		b.WriteString("</dl>\n")
	case kindBullet:
		simple := true
		for _, item := range n.children {
			if len(item.children) > 1 || len(item.children) == 1 && item.children[0].kind != kindPara {
				simple = false
			}
		}
		if simple {
			b.WriteString("<ul class=\"simple\">\n")
		} else {
			b.WriteString("<ul>\n")
		}
		for _, item := range n.children {
			b.WriteString("<li>")
			p.renderCompact(b, item.children, depth)
			b.WriteString("</li>\n")
		}
		b.WriteString("</ul>\n")
	case kindQuote:
		b.WriteString("<blockquote>\n")
		p.renderBody(b, n.children, depth, true)
		b.WriteString("</blockquote>\n")
	case kindMessage:
		b.WriteString("<div class=\"system-message\">\n")
		fmt.Fprintf(b, "<p class=\"system-message-title\">System Message: %s/%d (<tt class=\"docutils\">%s</tt>, line %d)</p>\n",
			n.kindName, n.level, encode(p.source), n.line)
		fmt.Fprintf(b, "<p>%s</p>\n", encode(n.text))
		b.WriteString("<pre class=\"literal-block\">\n")
		b.WriteString(encode(n.literal))
		b.WriteString("\n</pre>\n")
		b.WriteString("</div>\n")
	}
}

// nonIDChars and nonIDEnds clean section titles into ids, as docutils'
// make_id does.
var (
	nonIDChars = regexp.MustCompile(`[^a-z0-9]+`)
	nonIDEnds  = regexp.MustCompile(`^[-0-9]+|-+$`)
)

// makeID returns the id of a section titled title.
func makeID(title string) string {
	id := strings.Join(strings.Fields(strings.ToLower(title)), " ")
	id = nonIDChars.ReplaceAllString(id, "-")
	return nonIDEnds.ReplaceAllString(id, "")
}

// encoder escapes text for HTML as docutils' html4css1 writer does.
var encoder = strings.NewReplacer("&", "&amp;", "<", "&lt;", "\"", "&quot;", ">", "&gt;", "@", "&#64;")

// encode escapes text for HTML.
func encode(text string) string {
	return encoder.Replace(text)
}

// literalTokens and wordWrapPoint split an inline literal as html4css1 does:
// a word that would wrap badly goes into a span of class pre.
var (
	literalTokens = regexp.MustCompile(`\S+| +|\n`)
	wordWrapPoint = regexp.MustCompile(`.+\W\W.+|[-?].+`)
)

// renderLiteral renders an inline literal.
func renderLiteral(text string) string {
	var b strings.Builder
	b.WriteString(`<tt class="docutils literal">`)
	for _, tok := range literalTokens.FindAllString(text, -1) {
		switch {
		case strings.TrimSpace(tok) != "":
			if wordWrapPoint.MatchString(tok) {
				b.WriteString(`<span class="pre">` + encode(tok) + `</span>`)
			} else {
				b.WriteString(encode(tok))
			}
		case tok == "\n" || tok == " ":
			b.WriteString(tok)
		default:
			b.WriteString(strings.Repeat("&nbsp;", len(tok)-1) + " ")
		}
	}
	b.WriteString("</tt>")
	return b.String()
}

// reference renders a link.
func reference(title, href string) string {
	return `<a class="reference external" href="` + encode(href) + `">` + encode(title) + `</a>`
}

// rolePrefix matches the role in front of interpreted text, as ":model:".
var rolePrefix = regexp.MustCompile("^:([A-Za-z0-9]+(?:[-_.+:][A-Za-z0-9]+)*):`")

// standaloneURI matches a URL in running text.
var standaloneURI = regexp.MustCompile(`^https?://[^\s<>"]+`)

// startOK reports whether inline markup can start at i: at the start of the
// text or after white space or an opening punctuation character.
func startOK(text string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	if unicode.IsSpace(r) || strings.ContainsRune(`-/:'"<([{`, r) {
		return true
	}
	return r >= utf8.RuneSelf && unicode.IsPunct(r)
}

// endOK reports whether inline markup can end before j: at the end of the
// text or before white space or a closing punctuation character.
func endOK(text string, j int) bool {
	if j >= len(text) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(text[j:])
	if unicode.IsSpace(r) || strings.ContainsRune(`-.,:;!?\/'")]}>`, r) {
		return true
	}
	return r >= utf8.RuneSelf && unicode.IsPunct(r)
}

// findEnd returns the index of the end string delim at or after from that
// can close inline markup, or -1.
func findEnd(text, delim string, from int) int {
	for j := from; j+len(delim) <= len(text); j++ {
		if !strings.HasPrefix(text[j:], delim) {
			continue
		}
		r, _ := utf8.DecodeLastRuneInString(text[:j])
		if j > from && !unicode.IsSpace(r) && r != '\\' && endOK(text, j+len(delim)) {
			return j
		}
	}
	return -1
}

// opensAt reports whether the start string delim at i can open inline
// markup: the start rule holds and no white space follows.
func opensAt(text, delim string, i int) bool {
	if !strings.HasPrefix(text[i:], delim) || !startOK(text, i) || i+len(delim) >= len(text) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(text[i+len(delim):])
	return !unicode.IsSpace(r)
}

// inline renders the inline markup of a paragraph.
func (p *rstParser) inline(text string) string {
	var b strings.Builder
	i := 0
	for i < len(text) {
		if text[i] == '\\' && i+1 < len(text) {
			// An escaped character is text; an escaped space disappears.
			r, size := utf8.DecodeRuneInString(text[i+1:])
			if !unicode.IsSpace(r) {
				b.WriteString(encode(string(r)))
			}
			i += 1 + size
			continue
		}
		if html, end, ok := p.markup(text, i); ok {
			b.WriteString(html)
			i = end
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		b.WriteString(encode(string(r)))
		i += size
	}
	return b.String()
}

// markup renders the inline markup that starts at i, if any, and returns
// the index after it.
func (p *rstParser) markup(text string, i int) (string, int, bool) {
	switch text[i] {
	case '`':
		if opensAt(text, "``", i) {
			if j := findEnd(text, "``", i+2); j > 0 {
				return renderLiteral(text[i+2 : j]), j + 2, true
			}
			return "", 0, false
		}
		if !opensAt(text, "`", i) {
			return "", 0, false
		}
		j := findEnd(text, "`", i+1)
		if j < 0 {
			return "", 0, false
		}
		content := text[i+1 : j]
		end := j + 1
		if strings.HasPrefix(text[end:], "_") {
			// A hyperlink reference: `title <url>`_ or `title <url>`__.
			under := 1
			if strings.HasPrefix(text[end:], "__") {
				under = 2
			}
			if endOK(text, end+under) {
				if ok, title, target := splitExplicitTitle(content); ok {
					return reference(title, target), end + under, true
				}
				return encode(content), end + under, true
			}
		}
		return p.role("", content), end, true
	case ':':
		m := rolePrefix.FindStringSubmatch(text[i:])
		if m == nil || !startOK(text, i) {
			return "", 0, false
		}
		open := i + len(m[0]) - 1
		if !opensAt(text, "`", open) {
			return "", 0, false
		}
		j := findEnd(text, "`", open+1)
		if j < 0 {
			return "", 0, false
		}
		return p.role(m[1], text[open+1:j]), j + 1, true
	case '*':
		if opensAt(text, "**", i) {
			if j := findEnd(text, "**", i+2); j > 0 {
				return "<strong>" + encode(text[i+2:j]) + "</strong>", j + 2, true
			}
			return "", 0, false
		}
		if opensAt(text, "*", i) {
			if j := findEnd(text, "*", i+1); j > 0 {
				return "<em>" + encode(text[i+1:j]) + "</em>", j + 1, true
			}
		}
	case 'h':
		if !startOK(text, i) {
			return "", 0, false
		}
		uri := strings.TrimRight(standaloneURI.FindString(text[i:]), `.,;:!?'")]>`)
		if k := strings.Index(uri, "://"); k > 0 && k+3 < len(uri) {
			return reference(uri, uri), i + len(uri), true
		}
	}
	return "", 0, false
}

// role renders interpreted text with a role; the empty role is the default
// role, Django's cmsreference, which links to the default context.
func (p *rstParser) role(name, text string) string {
	switch name {
	case "":
		urlbase, ok := roles[p.context]
		if !ok {
			// Go: Django fails with a KeyError here; docutils' own default
			// role renders a citation.
			return "<cite>" + encode(text) + "</cite>"
		}
		return reference(text, fmt.Sprintf(urlbase, p.linkBase, strings.ToLower(text)))
	case "model", "view", "template", "filter", "tag":
		_, title, target := splitExplicitTitle(text)
		// Views and template names are case-sensitive.
		if name != "template" && name != "view" {
			target = strings.ToLower(target)
		}
		return reference(title, fmt.Sprintf(roles[name], p.linkBase, target))
	case "literal", "code":
		return renderLiteral(text)
	case "emphasis":
		return "<em>" + encode(text) + "</em>"
	case "strong":
		return "<strong>" + encode(text) + "</strong>"
	case "title-reference", "title", "t":
		return "<cite>" + encode(text) + "</cite>"
	}
	return `<span class="problematic">` + encode(":"+name+":`"+text+"`") + `</span>`
}
