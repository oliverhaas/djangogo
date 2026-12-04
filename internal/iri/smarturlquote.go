package iri

import "strings"

// smartQuoteSafe holds the characters that Django's smart_urlquote leaves as
// they are besides letters, digits and "_.-~": the sub-delims and gen-delims
// of RFC 3986.
const smartQuoteSafe = "!$&'()*+,;=:/?#[]@"

// SmartURLQuote percent-encodes the parts of a URL that are not encoded yet,
// as Django's django.utils.html.smart_urlquote does. A non-ASCII host is
// encoded as UTF-8 octets, not with IDNA. The admin's URL widget and the
// urlize filter share it.
func SmartURLQuote(u string) string {
	unquoteQuote := func(segment string) string { return Quote(Unquote(segment), smartQuoteSafe) }
	scheme, netloc, path, query, fragment, ok := urlSplit(u)
	if !ok {
		return unquoteQuote(u)
	}
	netloc = unquoteQuote(netloc)
	if query != "" {
		// Keys and values are unquoted one by one, so that an encoded "&" or
		// "=" in a value stays part of it.
		var parts []string
		for pair := range strings.SplitSeq(query, "&") {
			if pair == "" {
				continue
			}
			k, v, _ := strings.Cut(pair, "=")
			k = Unquote(Unquote(strings.ReplaceAll(k, "+", " ")))
			v = Unquote(Unquote(strings.ReplaceAll(v, "+", " ")))
			parts = append(parts, QuotePlus(k)+"="+QuotePlus(v))
		}
		query = strings.Join(parts, "&")
	}
	return urlUnsplit(scheme, netloc, unquoteQuote(path), query, unquoteQuote(fragment))
}

// QuotePlus percent-encodes s as Python's urllib.parse.quote_plus does for a
// query string: as Quote without safe characters, with a space as "+".
func QuotePlus(s string) string {
	return strings.ReplaceAll(Quote(s, " "), " ", "+")
}

// Unquote decodes the %XX escapes of s as Python's urllib.parse.unquote
// does: an invalid escape stays as it is, and bytes that are not UTF-8 become
// U+FFFD.
func Unquote(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	buf := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			buf = append(buf, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
			continue
		}
		buf = append(buf, s[i])
	}
	return strings.ToValidUTF8(string(buf), "�")
}

// urlSplit splits a URL into its five parts as Python's
// urllib.parse.urlsplit does; ok is false where urlsplit raises ValueError,
// for a bracket of an IPv6 host without its partner.
func urlSplit(u string) (scheme, netloc, path, query, fragment string, ok bool) {
	u = strings.TrimLeftFunc(u, func(r rune) bool { return r <= ' ' })
	u = strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(u)
	if i := strings.IndexByte(u, ':'); i > 0 && isASCIILetter(u[0]) && isSchemeText(u[:i]) {
		scheme, u = strings.ToLower(u[:i]), u[i+1:]
	}
	if strings.HasPrefix(u, "//") {
		end := len(u)
		if i := strings.IndexAny(u[2:], "/?#"); i >= 0 {
			end = i + 2
		}
		netloc, u = u[2:end], u[end:]
		if strings.Contains(netloc, "[") != strings.Contains(netloc, "]") {
			return "", "", "", "", "", false
		}
	}
	u, fragment, _ = strings.Cut(u, "#")
	u, query, _ = strings.Cut(u, "?")
	return scheme, netloc, u, query, fragment, true
}

// urlUnsplit joins the five parts of a URL as Python's
// urllib.parse.urlunsplit does.
func urlUnsplit(scheme, netloc, path, query, fragment string) string {
	u := path
	if netloc != "" {
		if u != "" && u[0] != '/' {
			u = "/" + u
		}
		u = "//" + netloc + u
	} else if strings.HasPrefix(u, "//") {
		u = "//" + u
	}
	if scheme != "" {
		u = scheme + ":" + u
	}
	if query != "" {
		u += "?" + query
	}
	if fragment != "" {
		u += "#" + fragment
	}
	return u
}

// isASCIILetter reports whether c is an ASCII letter.
func isASCIILetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// isSchemeText reports whether s holds only the characters of a URL scheme.
func isSchemeText(s string) bool {
	for i := range len(s) {
		c := s[i]
		if !isASCIILetter(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// isHex reports whether c is a hexadecimal digit.
func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'f')
}

// unhex returns the value of the hexadecimal digit c.
func unhex(c byte) byte {
	if c <= '9' {
		return c - '0'
	}
	return c | 0x20 - 'a' + 10
}
