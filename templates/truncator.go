package templates

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// truncatedText is the placeholder of an end text for the text that is kept.
const truncatedText = "%(truncated_text)s"

// DefaultTruncation is the end text Django's Truncator uses when none is
// given: the kept text followed by "…".
const DefaultTruncation = truncatedText + "…"

// Truncator cuts text after a number of characters or words, Django's
// django.utils.text.Truncator. Each method takes the end text that marks a
// cut. A "%(truncated_text)s" in the end text stands for the kept text. Any
// other end text follows the kept text, unless the kept text already ends
// with it. Pass DefaultTruncation for Django's default and "" for no end
// text. The truncate filters of the templates use a Truncator.
type Truncator string

// Chars returns the text cut to num characters, the end text included. The
// text is normalized to NFC first, and combining characters do not count, so
// a letter keeps its accents. Text that fits is returned whole. A num of
// zero or less gives "".
func (t Truncator) Chars(num int, end string) string {
	if num <= 0 {
		return ""
	}
	s := norm.NFC.String(string(t))
	keep := truncateCharsLength(num, end)
	count, cut := 0, 0
	for i, r := range s {
		if isCombining(r) {
			continue
		}
		count++
		if count == keep+1 {
			cut = i
		}
		if count > num {
			return addTruncation(s[:cut], end)
		}
	}
	return s
}

// Words returns the first num words of the text joined by single spaces,
// followed by the end text when words were cut. A num of zero or less gives
// "".
func (t Truncator) Words(num int, end string) string {
	if num <= 0 {
		return ""
	}
	words := strings.Fields(string(t))
	if len(words) > num {
		return addTruncation(strings.Join(words[:num], " "), end)
	}
	return strings.Join(words, " ")
}

// CharsHTML cuts the text of an HTML fragment to num characters, the end
// text included. Tags do not count and are kept, and the elements still
// open at the cut are closed. The text is normalized to NFC first; unlike
// Chars, every code point counts. A num of zero or less gives "".
//
// Text is written escaped, so the result holds no markup that the input
// did not hold as markup. Comments, declarations and processing
// instructions are dropped, as is a tag or a comment that does not end.
func (t Truncator) CharsHTML(num int, end string) string {
	if num <= 0 {
		return ""
	}
	return truncateHTML(norm.NFC.String(string(t)), num, end, false)
}

// WordsHTML cuts the text of an HTML fragment to num words, followed by the
// end text when words were cut. Tags and the white space between words are
// handled as in CharsHTML.
func (t Truncator) WordsHTML(num int, end string) string {
	if num <= 0 {
		return ""
	}
	return truncateHTML(string(t), num, end, true)
}

// addTruncation marks text as cut with end, Django's add_truncation_text.
func addTruncation(text, end string) string {
	if strings.Contains(end, truncatedText) {
		return strings.ReplaceAll(end, truncatedText, text)
	}
	if strings.HasSuffix(text, end) {
		return text
	}
	return text + end
}

// truncateCharsLength returns how many characters of the text stay when it
// is cut to length characters with end, Django's
// calculate_truncate_chars_length.
func truncateCharsLength(length int, end string) int {
	for _, r := range addTruncation("", end) {
		if isCombining(r) {
			continue
		}
		length--
		if length == 0 {
			break
		}
	}
	return length
}

// isCombining reports whether r has a canonical combining class other than
// zero, Python's unicodedata.combining.
func isCombining(r rune) bool {
	var buf [utf8.UTFMax]byte
	n := utf8.EncodeRune(buf[:], r)
	return norm.NFC.Properties(buf[:n]).CCC() != 0
}

// htmlTagRe matches a start or an end tag at the start of a string. A value
// in quotes after "=" can hold ">".
var htmlTagRe = regexp.MustCompile(`^</?[a-zA-Z](?:[^>=]|=[\t\n\r\f ]*"[^"]*"|=[\t\n\r\f ]*'[^']*'|=)*>`)

// voidElements are the HTML elements without an end tag.
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "param": true,
	"source": true, "track": true, "wbr": true,
}

// htmlWords splits text at the white space between words. White space at the
// start or the end stays with the first or the last word, as in Django.
func htmlWords(data string) []string {
	fields := strings.Fields(data)
	if len(fields) == 0 {
		return []string{data}
	}
	rest := strings.TrimLeftFunc(data, unicode.IsSpace)
	fields[0] = data[:len(data)-len(rest)] + fields[0]
	fields[len(fields)-1] += rest[len(strings.TrimRightFunc(rest, unicode.IsSpace)):]
	return fields
}

// htmlTagName returns the lower case name of the tag whose text starts at s,
// after the "<" or "</".
func htmlTagName(s string) string {
	if end := strings.IndexAny(s, " \t\n\r\f/>"); end >= 0 {
		s = s[:end]
	}
	return strings.ToLower(s)
}

// indexEndTag returns the index of the end tag "</name" in s, with ASCII case
// ignored, or -1.
func indexEndTag(s, name string) int {
	for i := 0; i+2+len(name) <= len(s); i++ {
		if s[i] == '<' && s[i+1] == '/' && strings.EqualFold(s[i+2:i+2+len(name)], name) {
			return i
		}
	}
	return -1
}

// truncateHTML cuts the text of an HTML fragment to limit characters or
// words, the parser of Django's Truncator. It reads s like Python's
// HTMLParser: the text between two tags is one chunk, and a "<" that starts
// no tag is a chunk of its own, which counts as one word. The contents of
// script and style elements are text.
func truncateHTML(s string, limit int, end string, words bool) string {
	remaining := limit
	if !words {
		remaining = truncateCharsLength(limit, end)
	}
	var (
		out  strings.Builder
		open []string
		seen int
	)
	// data handles one chunk of text and reports whether the cut is made.
	data := func(chunk string, atEnd bool) bool {
		var units []string
		sep := ""
		if words {
			units, sep = htmlWords(chunk), " "
		} else {
			units = strings.Split(chunk, "")
			seen += len(units)
			// Text that fits exactly is kept whole, without an end text.
			if seen == limit && atEnd {
				out.WriteString(escapeHTML(chunk))
				return true
			}
		}
		if remaining < len(units) {
			out.WriteString(addTruncation(escapeHTML(strings.Join(units[:remaining], sep)), end))
			return true
		}
		remaining -= len(units)
		out.WriteString(escapeHTML(strings.Join(units, sep)))
		return false
	}
	closeTag := func(name string) {
		if voidElements[name] {
			return
		}
		out.WriteString("</" + name + ">")
		// Only the innermost open element is closed, so a misnested end
		// tag leaves the stack as it is.
		if len(open) > 0 && open[len(open)-1] == name {
			open = open[:len(open)-1]
		}
	}
	finish := func() string {
		for i := len(open) - 1; i >= 0; i-- {
			out.WriteString("</" + open[i] + ">")
		}
		return out.String()
	}
	// skipPast returns the index after the first sep in s at or after
	// from, or the end of s when there is none.
	skipPast := func(from int, sep string) int {
		if k := strings.Index(s[from:], sep); k >= 0 {
			return from + k + len(sep)
		}
		return len(s)
	}
	i := 0
	for i < len(s) {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			j = len(s)
		} else {
			j += i
		}
		if i < j && data(html.UnescapeString(s[i:j]), j == len(s)) {
			return finish()
		}
		if j == len(s) {
			break
		}
		i = j
		rest := s[i:]
		next := byte(0)
		if len(rest) > 1 {
			next = rest[1]
		}
		switch {
		case strings.HasPrefix(rest, "<!--"):
			i = skipPast(i+4, "-->")
		case next == '!' || next == '?':
			i = skipPast(i+2, ">")
		case next == '/' && (len(rest) < 3 || !isASCIILetter(rest[2])):
			i = skipPast(i+2, ">")
		case next == '/' || isASCIILetter(next):
			loc := htmlTagRe.FindStringIndex(rest)
			if loc == nil {
				// A tag without its ">" is dropped with the rest.
				i = len(s)
				break
			}
			tag := rest[:loc[1]]
			i += loc[1]
			if next == '/' {
				closeTag(htmlTagName(tag[2:]))
				break
			}
			name := htmlTagName(tag[1:])
			out.WriteString(tag)
			if voidElements[name] {
				break
			}
			open = append(open, name)
			if strings.HasSuffix(tag, "/>") {
				closeTag(name)
				break
			}
			if name == "script" || name == "style" {
				k := indexEndTag(s[i:], name)
				if k < 0 {
					k = len(s) - i
				}
				if k > 0 && data(s[i:i+k], i+k == len(s)) {
					return finish()
				}
				i += k
			}
		default:
			if data("<", i+1 == len(s)) {
				return finish()
			}
			i++
		}
	}
	return out.String()
}

// isASCIILetter reports whether c is an ASCII letter, which starts the name
// of a tag.
func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
