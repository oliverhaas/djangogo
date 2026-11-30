// Package xmlutil writes XML as Django's SimplerXMLGenerator does, the
// subclass of Python's xml.sax.saxutils.XMLGenerator in
// django.utils.xmlutils. The serializers and the feed generator share it.
package xmlutil

import (
	"errors"
	"slices"
	"strings"
)

// ErrUnserializableContent is the error of text that holds a control
// character, which XML 1.0 does not allow, Django's
// UnserializableContentError.
var ErrUnserializableContent = errors.New("Control characters are not supported in XML 1.0") //nolint:staticcheck // Django's message

// Attr is an attribute of an element.
type Attr struct {
	// Name is the qualified name of the attribute, such as "xml:lang".
	Name string
	// Value is the value, unescaped.
	Value string
}

// Generator writes an XML document into a buffer. Its zero value writes
// every element with an end tag, Python's default; ShortEmptyElements
// writes an element without content as "<name/>".
type Generator struct {
	// ShortEmptyElements writes an element without content as "<name/>",
	// Python's short_empty_elements=True.
	ShortEmptyElements bool

	b       strings.Builder
	pending bool
}

// String returns the XML written so far.
func (g *Generator) String() string { return g.b.String() }

// StartDocument writes the XML declaration of a UTF-8 document.
func (g *Generator) StartDocument() {
	g.b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
}

// finishPendingStart closes a start tag that waits for its content.
func (g *Generator) finishPendingStart() {
	if g.pending {
		g.b.WriteByte('>')
		g.pending = false
	}
}

// StartElement writes the start tag of name with attrs sorted by name, as
// Django sorts them for a deterministic output.
func (g *Generator) StartElement(name string, attrs ...Attr) {
	g.finishPendingStart()
	if len(attrs) > 1 {
		attrs = slices.Clone(attrs)
		slices.SortStableFunc(attrs, func(a, b Attr) int { return strings.Compare(a.Name, b.Name) })
	}
	g.b.WriteByte('<')
	g.b.WriteString(name)
	for _, a := range attrs {
		g.b.WriteByte(' ')
		g.b.WriteString(a.Name)
		g.b.WriteByte('=')
		g.b.WriteString(QuoteAttr(a.Value))
	}
	if g.ShortEmptyElements {
		g.pending = true
		return
	}
	g.b.WriteByte('>')
}

// EndElement writes the end tag of name, or ends a start tag without content
// with "/>" under ShortEmptyElements.
func (g *Generator) EndElement(name string) {
	if g.pending {
		g.b.WriteString("/>")
		g.pending = false
		return
	}
	g.b.WriteString("</")
	g.b.WriteString(name)
	g.b.WriteByte('>')
}

// AddQuickElement writes an element without child elements: its start tag,
// contents as text and its end tag. An empty contents writes no text.
func (g *Generator) AddQuickElement(name, contents string, attrs ...Attr) error {
	g.StartElement(name, attrs...)
	if err := g.Characters(contents); err != nil {
		return err
	}
	g.EndElement(name)
	return nil
}

// Characters writes content as escaped text. A control character other than
// a tab, a newline or a carriage return is ErrUnserializableContent.
func (g *Generator) Characters(content string) error {
	if content == "" {
		return nil
	}
	if hasControlChar(content) {
		return ErrUnserializableContent
	}
	g.finishPendingStart()
	writeEscapedText(&g.b, content)
	return nil
}

// IgnorableWhitespace writes s as it is, such as an indentation.
func (g *Generator) IgnorableWhitespace(s string) {
	g.finishPendingStart()
	g.b.WriteString(s)
}

// ProcessingInstruction writes the processing instruction "<?target data?>".
func (g *Generator) ProcessingInstruction(target, data string) {
	g.finishPendingStart()
	g.b.WriteString("<?")
	g.b.WriteString(target)
	g.b.WriteByte(' ')
	g.b.WriteString(data)
	g.b.WriteString("?>")
}

// hasControlChar reports whether s holds a rune in [\x00-\x08\x0B-\x0C\x0E-\x1F].
func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return true
		}
	}
	return false
}

// writeEscapedText writes s to b with &, < and > escaped, as Python's
// xml.sax.saxutils.escape does.
func writeEscapedText(b *strings.Builder, s string) {
	for i := range len(s) {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
}

// QuoteAttr escapes and quotes an attribute value as Python's
// xml.sax.saxutils.quoteattr does: it quotes with single quotes a value
// that holds only double quotes, and escapes the double quotes of a value
// that holds both.
func QuoteAttr(data string) string {
	hasDouble := strings.ContainsRune(data, '"')
	hasSingle := strings.ContainsRune(data, '\'')
	escapeDouble := hasDouble && hasSingle
	quote := byte('"')
	if hasDouble && !hasSingle {
		quote = '\''
	}
	var b strings.Builder
	b.Grow(len(data) + 2)
	b.WriteByte(quote)
	for i := range len(data) {
		switch data[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '\n':
			b.WriteString("&#10;")
		case '\r':
			b.WriteString("&#13;")
		case '\t':
			b.WriteString("&#9;")
		case '"':
			if escapeDouble {
				b.WriteString("&quot;")
			} else {
				b.WriteByte('"')
			}
		default:
			b.WriteByte(data[i])
		}
	}
	b.WriteByte(quote)
	return b.String()
}
