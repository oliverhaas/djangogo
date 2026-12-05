// Package iri converts an IRI to a URI and back as Django's
// django.utils.encoding.iri_to_uri and uri_to_iri do. The redirects, the
// sitemaps, the feeds and the urls package share it.
package iri

import (
	"strings"
	"unicode/utf8"
)

// uriSafe holds the bytes besides letters, digits and "_.-~" that ToURI
// keeps: the reserved characters of RFC 3986 and "%", so that existing
// escapes stay.
const uriSafe = "/#%[]=:;$&()+,!?*@'~_.-"

// ToURI percent-encodes every byte of iri that may not appear in a URI:
// spaces, quotes, control characters, the backslash and the bytes of
// non-ASCII text. Encoding the control characters also keeps a crafted
// target from breaking out of a Location header.
func ToURI(iri string) string {
	return Quote(iri, uriSafe)
}

// EscapeURIPath percent-encodes the unsafe characters of a URI path as
// Django's escape_uri_path does. It keeps the reserved characters that RFC
// 3986 allows in a path segment, "/:@&+$,", and the marks "!*'()". It escapes
// ";", "=", "?" and "#", so that a path does not read as path parameters, a
// query or a fragment.
func EscapeURIPath(path string) string {
	return Quote(path, "/:@&+$,!*'()")
}

// Quote percent-encodes the bytes of s as Python's urllib.parse.quote does:
// letters, digits, "_.-~" and the bytes of safe stay as they are, every
// other byte becomes %XX.
func Quote(s, safe string) string {
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte("_.-~", c) >= 0 || strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[c>>4])
		b.WriteByte(upperHex[c&0x0f])
	}
	return b.String()
}

// ToIRI decodes the escapes of uri that stand for an unreserved character of
// RFC 3986 (letters, "-", ".", "_" and "~") or for a byte of non-ASCII text,
// and leaves the others, such as %20, %25 and %2F, as they are, Django's
// uri_to_iri: the algorithm of RFC 3987 section 3.2 without its step 4. A
// decoded byte that is not part of valid UTF-8 becomes its escape again, in
// upper case.
func ToIRI(uri string) string {
	if !strings.Contains(uri, "%") {
		return repercentBrokenUnicode(uri)
	}
	bits := strings.Split(uri, "%")
	var b strings.Builder
	b.Grow(len(uri))
	b.WriteString(bits[0])
	for _, item := range bits[1:] {
		if c, ok := decodable(item); ok {
			b.WriteByte(c)
			b.WriteString(item[2:])
			continue
		}
		b.WriteByte('%')
		b.WriteString(item)
	}
	return repercentBrokenUnicode(b.String())
}

// decodable returns the byte of the two hex digits that item starts with and
// whether ToIRI decodes it: a letter, "-", ".", "_", "~" or a byte from 0x80
// up, Django's _hextobyte.
func decodable(item string) (byte, bool) {
	if len(item) < 2 {
		return 0, false
	}
	hi, ok1 := hexValue(item[0])
	lo, ok2 := hexValue(item[1])
	if !ok1 || !ok2 {
		return 0, false
	}
	c := hi<<4 | lo
	if c >= 0x80 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("-._~", c) >= 0 {
		return c, true
	}
	return 0, false
}

// hexValue returns the value of the hex digit c.
func hexValue(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// repercentBrokenUnicode escapes every byte of s that is not part of valid
// UTF-8 as %XX, Django's repercent_broken_unicode, step 3 of RFC 3987
// section 3.2.
func repercentBrokenUnicode(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteByte('%')
			b.WriteByte(upperHex[s[i]>>4])
			b.WriteByte(upperHex[s[i]&0x0f])
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}
