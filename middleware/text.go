package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/internal/reqlog"
)

// htmlContentType is the content type of the pages this package writes, which
// is Django's default content type.
const htmlContentType = "text/html; charset=utf-8"

// errorPageFormat is ERROR_PAGE_TEMPLATE of django/views/defaults.py, the page
// Django answers with when a project has no template for an error. The verbs
// take the title, the title again, and the details.
const errorPageFormat = `
<!doctype html>
<html lang="en">
<head>
  <title>%s</title>
</head>
<body>
  <h1>%s</h1><p>%s</p>
</body>
</html>
`

// htmlEscaper escapes the five characters Python's html.escape escapes, with
// the same entities.
var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#x27;",
)

// escapeHTML escapes s for use in HTML text and in quoted attribute values. It
// writes the entities of Python's html.escape rather than those of the Go
// html package, so that fragments of Django's pages can be compared verbatim.
// Bytes that are not valid UTF-8 become the replacement character.
func escapeHTML(s string) string {
	return htmlEscaper.Replace(strings.ToValidUTF8(s, "�"))
}

// writeErrorPage answers with Django's plain error page for the status. title
// is the page title, for example "Server Error (500)". details is HTML and goes
// into the page as it is, so escape any text in it first.
func writeErrorPage(w http.ResponseWriter, status int, title, details string) {
	w.Header().Set("Content-Type", htmlContentType)
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, errorPageFormat, title, title, details)
}

// pyRepr formats s the way Python's repr formats a str. Django shows request
// data on the debug page with repr and quotes the host in the DisallowedHost
// message with it, and both are reproduced verbatim. The string is put in
// single quotes, or in double quotes when it holds a single quote and no
// double quote. Characters Python does not consider printable are escaped.
func pyRepr(s string) string {
	quote := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = '"'
	}

	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteRune(quote)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			_, _ = fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			reqlog.WriteEscapedRune(&b, r)
		}
		i += size
	}
	b.WriteRune(quote)
	return b.String()
}
