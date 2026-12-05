package urls

import "github.com/oliverhaas/djangogo/internal/iri"

// IRIToURI percent-encodes the characters of s that may not appear in a
// URI, such as spaces, quotes and non-ASCII text, and keeps the reserved
// characters and the escapes of s, Django's iri_to_uri.
func IRIToURI(s string) string {
	return iri.ToURI(s)
}

// URIToIRI decodes the escapes of uri that stand for letters, "-", ".", "_",
// "~" or non-ASCII text, and keeps the others, such as %20 and %2F, Django's
// uri_to_iri. Bytes that do not form valid UTF-8 stay escaped.
func URIToIRI(uri string) string {
	return iri.ToIRI(uri)
}
