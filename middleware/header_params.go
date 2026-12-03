package middleware

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
)

// MaxHeaderLength is the length in characters above which
// ParseHeaderParameters refuses a header value, Django's MAX_HEADER_LENGTH.
const MaxHeaderLength = 10_000

// errHeaderTooLong is the error of ParseHeaderParameters for a value over its
// maximum length.
var errHeaderTooLong = errors.New("Unable to parse header parameters (value too long).") //nolint:revive,staticcheck // Django's message

// ParseHeaderParameters is Django's parse_header_parameters: it splits a
// header value such as a Content-Type or a Content-Disposition into its
// lowercased main value and its parameters. Parameter names are lowercased,
// quoted values are unquoted, and the value of a name ending in "*" is
// decoded as RFC 2231 says:
//
//	attachment; filename*=UTF-8''na%C3%AFve.txt
//
// A line longer than maxLength characters is an error; a maxLength of 0 sets
// no limit. Pass MaxHeaderLength for Django's default.
//
// Unlike mime.ParseMediaType, it accepts the loose values that Django
// accepts, such as spaces around "=" and empty parameters.
func ParseHeaderParameters(line string, maxLength int) (string, map[string]string, error) {
	key, _, params, err := parseHeaderParameters(line, maxLength)
	return key, params, err
}

// parseHeaderParameters is ParseHeaderParameters that also returns the names
// of the parameters in their order in the line, each name once.
func parseHeaderParameters(line string, maxLength int) (string, []string, map[string]string, error) {
	params := map[string]string{}
	if line == "" {
		return "", nil, params, nil
	}
	if maxLength > 0 && utf8.RuneCountInString(line) > maxLength {
		return "", nil, nil, errHeaderTooLong
	}
	parts := splitHeaderParams(";" + line)
	key := strings.ToLower(parts[0])
	var names []string
	for _, p := range parts[1:] {
		i := strings.IndexByte(p, '=')
		if i < 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(p[:i]))
		hasEncoding := false
		if before, ok := strings.CutSuffix(name, "*"); ok {
			// An embedded encoding and language, as in
			// filename*=UTF-8''file.ext (RFC 2231, section 4).
			name = before
			hasEncoding = strings.Count(p, "'") == 2
		}
		value := strings.TrimSpace(p[i+1:])
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
			value = strings.ReplaceAll(value, `\\`, `\`)
			value = strings.ReplaceAll(value, `\"`, `"`)
		}
		if hasEncoding {
			fields := strings.Split(value, "'")
			if len(fields) != 3 {
				return "", nil, nil, fmt.Errorf("invalid RFC 2231 value of the header parameter %q", name)
			}
			decoded, err := unquoteCharset(fields[2], fields[0])
			if err != nil {
				return "", nil, nil, err
			}
			value = decoded
		}
		if _, seen := params[name]; !seen {
			names = append(names, name)
		}
		params[name] = value
	}
	return key, names, params, nil
}

// splitHeaderParams splits s, a header value behind a ";", at the semicolons
// outside quoted strings and trims each part, Django's _parseparam.
func splitHeaderParams(s string) []string {
	var parts []string
	for strings.HasPrefix(s, ";") {
		s = s[1:]
		end := strings.IndexByte(s, ';')
		for end > 0 && (strings.Count(s[:end], `"`)-strings.Count(s[:end], `\"`))%2 != 0 {
			next := strings.IndexByte(s[end+1:], ';')
			if next < 0 {
				end = -1
				break
			}
			end += 1 + next
		}
		if end < 0 {
			end = len(s)
		}
		parts = append(parts, strings.TrimSpace(s[:end]))
		s = s[end:]
	}
	return parts
}

// unquoteCharset replaces the percent escapes of s with the characters that
// their bytes encode in charset, as Python's urllib.parse.unquote does with
// errors="replace": bytes invalid in charset become U+FFFD, a "%" without
// two hex digits stays, and text without a "%" is returned as it is.
func unquoteCharset(s, charset string) (string, error) {
	if !strings.Contains(s, "%") {
		return s, nil
	}
	decode, err := charsetDecoder(charset)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for s != "" {
		// Only runs of ASCII hold percent escapes; other characters stay.
		n := 0
		for n < len(s) && s[n] < utf8.RuneSelf {
			n++
		}
		if n == 0 {
			_, size := utf8.DecodeRuneInString(s)
			b.WriteString(s[:size])
			s = s[size:]
			continue
		}
		b.WriteString(decode(unquoteBytes(s[:n])))
		s = s[n:]
	}
	return b.String(), nil
}

// unquoteBytes replaces each "%" and two hex digits of the ASCII text s with
// the byte they encode.
func unquoteBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			out = append(out, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return out
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// charsetDecoder returns the function that decodes bytes in charset, with
// U+FFFD for invalid bytes. An unknown charset is an error, Python's
// LookupError.
func charsetDecoder(charset string) (func([]byte) string, error) {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(charset), "_", "-")) {
	case "utf-8", "utf8", "u8":
		return replaceInvalid(utf8.DecodeRune), nil
	case "us-ascii", "ascii", "646":
		return replaceInvalid(func(b []byte) (rune, int) {
			if b[0] < utf8.RuneSelf {
				return rune(b[0]), 1
			}
			return utf8.RuneError, 1
		}), nil
	}
	var enc encoding.Encoding
	if e, err := ianaindex.MIME.Encoding(charset); err == nil && e != nil {
		enc = e
	} else if e, err := htmlindex.Get(charset); err == nil {
		enc = e
	} else {
		return nil, fmt.Errorf("unknown encoding: %s", charset)
	}
	return func(b []byte) string {
		out, err := enc.NewDecoder().Bytes(b)
		if err != nil {
			return strings.Repeat(string(utf8.RuneError), len(b))
		}
		return string(out)
	}, nil
}

// replaceInvalid returns a decoder that reads runes with next and writes
// U+FFFD for each byte that next rejects.
func replaceInvalid(next func([]byte) (rune, int)) func([]byte) string {
	return func(b []byte) string {
		var sb strings.Builder
		for len(b) > 0 {
			r, size := next(b)
			sb.WriteRune(r)
			b = b[size:]
		}
		return sb.String()
	}
}
