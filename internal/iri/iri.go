// Package iri converts an IRI to a URI as Django's
// django.utils.encoding.iri_to_uri does. The redirects, the sitemaps and
// the feeds share it.
package iri

import "strings"

// safe holds the bytes besides letters, digits and "_.-~" that ToURI keeps:
// the reserved characters of RFC 3986 and "%", so that existing escapes stay.
const safe = "/#%[]=:;$&()+,!?*@'~_.-"

// ToURI percent-encodes every byte of iri that may not appear in a URI:
// spaces, quotes, control characters, the backslash and the bytes of
// non-ASCII text. Encoding the control characters also keeps a crafted
// target from breaking out of a Location header.
func ToURI(iri string) string {
	const upperHex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(iri))
	for i := range len(iri) {
		c := iri[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte(safe, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[c>>4])
		b.WriteByte(upperHex[c&0x0f])
	}
	return b.String()
}
