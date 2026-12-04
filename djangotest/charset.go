package djangotest

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
	"golang.org/x/text/encoding/unicode"
)

// requestCharsetRE finds the charset of a request content type, Django's
// django.test.client.CONTENT_TYPE_RE.
var requestCharsetRE = regexp.MustCompile(`^.*; charset=([\w-]+);?`)

// responseCharsetRE finds the charset of a response content type, Django's
// HttpResponseBase._charset_from_content_type_re.
var responseCharsetRE = regexp.MustCompile(`(?i);\s*charset=([^\s;]+)`)

// encodeString encodes s in the charset that contentType names, UTF-8 when it
// names none, as Django's client encodes string data.
func encodeString(s, contentType string) ([]byte, error) {
	m := requestCharsetRE.FindStringSubmatch(contentType)
	if m == nil {
		return []byte(s), nil
	}
	enc, err := lookupEncoding(m[1])
	if err != nil || enc == nil {
		return []byte(s), err
	}
	b, err := enc.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("encode the body as %s: %w", m[1], err)
	}
	return b, nil
}

// decodeString decodes b from charset into UTF-8.
func decodeString(b []byte, charset string) ([]byte, error) {
	enc, err := lookupEncoding(charset)
	if err != nil || enc == nil {
		return b, err
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return nil, fmt.Errorf("decode the body as %s: %w", charset, err)
	}
	return out, nil
}

// lookupEncoding finds the encoding of a charset name. It is nil for UTF-8,
// which needs no conversion. "utf-16" writes a byte order mark and little
// endian units, as Python's codec does on the machines Go runs on.
func lookupEncoding(charset string) (encoding.Encoding, error) {
	switch norm := strings.ReplaceAll(strings.ToLower(charset), "_", "-"); norm {
	case "utf-8", "utf8":
		return nil, nil
	case "utf-16", "utf16":
		return unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), nil
	case "latin1", "latin-1", "l1":
		charset = "iso-8859-1"
	}
	if enc, err := ianaindex.IANA.Encoding(charset); err == nil && enc != nil {
		return enc, nil
	}
	if enc, err := htmlindex.Get(charset); err == nil {
		return enc, nil
	}
	return nil, fmt.Errorf("unknown encoding: %s", charset)
}
