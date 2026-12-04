// Package iri converts an IRI to a URI as Django's
// django.utils.encoding.iri_to_uri does. The redirects, the sitemaps and
// the feeds share it.
package iri

import "strings"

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
