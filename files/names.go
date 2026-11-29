package files

import (
	"crypto/rand"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// ErrSuspiciousFileOperation reports a file name that points out of a
// storage or names no file (Django's SuspiciousFileOperation). The errors
// that match it carry Django's message.
var ErrSuspiciousFileOperation = errors.New("files: suspicious file operation")

// messageError is an error with Django's message that matches a sentinel
// error of the package.
type messageError struct {
	msg  string
	kind error
}

// Error returns Django's message.
func (e *messageError) Error() string { return e.msg }

// Unwrap returns the sentinel error.
func (e *messageError) Unwrap() error { return e.kind }

// suspicious returns an error that matches ErrSuspiciousFileOperation.
func suspicious(format string, args ...any) error {
	return &messageError{msg: fmt.Sprintf(format, args...), kind: ErrSuspiciousFileOperation}
}

// ValidateFileName returns an error that matches ErrSuspiciousFileOperation
// for a name whose last element is empty, "." or "..", and for a name with
// directories (Django's django.core.files.utils.validate_file_name). With
// allowRelativePath it accepts directories, separated by forward slashes or
// backslashes, unless the name is absolute or one of them is "..".
func ValidateFileName(name string, allowRelativePath bool) error {
	base := name[strings.LastIndexByte(name, '/')+1:]
	if base == "" || base == "." || base == ".." {
		return suspicious("Could not derive file name from '%s'", name)
	}
	if allowRelativePath {
		p := strings.ReplaceAll(name, `\`, "/")
		if strings.HasPrefix(p, "/") || hasParentElement(p) {
			return suspicious("Detected path traversal attempt in '%s'", name)
		}
	} else if name != base {
		return suspicious("File name '%s' includes path elements", name)
	}
	return nil
}

// hasParentElement reports whether the slash-separated path p holds the
// element "..".
func hasParentElement(p string) bool {
	return slices.Contains(strings.Split(p, "/"), "..")
}

// GetValidFilename returns name as a file name: without surrounding white
// space, with each space replaced by an underscore and without the
// characters other than letters, digits, underscores, hyphens and dots
// (Django's django.utils.text.get_valid_filename). A result that is empty,
// "." or ".." gives an error that matches ErrSuspiciousFileOperation.
func GetValidFilename(name string) (string, error) {
	s := strings.ReplaceAll(strings.TrimFunc(name, isPythonSpace), " ", "_")
	s = strings.Map(func(r rune) rune {
		if r == '-' || r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, s)
	if s == "" || s == "." || s == ".." {
		return "", suspicious("Could not derive file name from '%s'", name)
	}
	return s, nil
}

// isPythonSpace reports whether Python's str.isspace holds for r, which
// counts the separators U+001C to U+001F as white space.
func isPythonSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// splitName splits a slash-separated name into its directory and its last
// element, as Python's posixpath.split does: the directory keeps no trailing
// slash unless it is the root.
func splitName(name string) (dir, file string) {
	i := strings.LastIndexByte(name, '/') + 1
	dir, file = name[:i], name[i:]
	if dir != "" && strings.Trim(dir, "/") != "" {
		dir = strings.TrimRight(dir, "/")
	}
	return dir, file
}

// joinName joins a directory and a relative name, as Python's
// posixpath.join does.
func joinName(dir, name string) string {
	switch {
	case dir == "" || strings.HasPrefix(name, "/"):
		return name
	case strings.HasSuffix(dir, "/"):
		return dir + name
	}
	return dir + "/" + name
}

// normName cleans a slash-separated name, as Python's posixpath.normpath
// does: an empty name is ".", and a name that starts with exactly two
// slashes keeps them.
func normName(name string) string {
	if strings.HasPrefix(name, "//") && !strings.HasPrefix(name, "///") {
		return "/" + path.Clean(name)
	}
	return path.Clean(name)
}

// suffixes returns the extensions of a file name with their dots, as
// pathlib's PurePath.suffixes joins them: ".tar.gz" for "a.tar.gz", "" for
// ".bashrc" and for a name that ends in a dot.
func suffixes(file string) string {
	if strings.HasSuffix(file, ".") {
		return ""
	}
	trimmed := strings.TrimLeft(file, ".")
	i := strings.IndexByte(trimmed, '.')
	if i < 0 {
		return ""
	}
	return trimmed[i:]
}

// safeJoin joins name to the directory base and returns the absolute,
// cleaned result (Django's django.utils._os.safe_join). An absolute name
// replaces base, as in Python's os.path.join. A result outside base gives an
// error that matches ErrSuspiciousFileOperation.
func safeJoin(base, name string) (string, error) {
	basePath, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	joined := name
	if !filepath.IsAbs(name) {
		joined = filepath.Join(base, name)
	}
	finalPath, err := filepath.Abs(joined)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(finalPath, basePath+string(filepath.Separator)) &&
		finalPath != basePath && filepath.Dir(basePath) != basePath {
		return "", suspicious("The joined path (%s) is located outside of the base path component (%s)",
			finalPath, basePath)
	}
	return finalPath, nil
}

// filepathToURI percent-encodes a file name for a URL, as Django's
// django.utils.encoding.filepath_to_uri does: backslashes become slashes,
// and the bytes other than letters, digits and _.-~/!*()' are encoded.
func filepathToURI(name string) string {
	const safe = "_.-~/!*()'"
	const hex = "0123456789ABCDEF"
	name = strings.ReplaceAll(name, `\`, "/")
	var b strings.Builder
	for i := range len(name) {
		c := name[i]
		if c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			strings.IndexByte(safe, c) >= 0) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

// baseURLOr returns base with a trailing slash, or MediaURL when base is
// empty (Django's base_url of a storage).
func baseURLOr(base string) string {
	if base == "" {
		return CurrentConfig().MediaURL
	}
	if !strings.HasSuffix(base, "/") {
		return base + "/"
	}
	return base
}

// fileURL returns base followed by the percent-encoded name without leading
// slashes (Django's url of FileSystemStorage and InMemoryStorage).
func fileURL(base, name string) string {
	return urlJoin(base, strings.TrimLeft(filepathToURI(name), "/"))
}

// urlJoin resolves ref, a relative path without a query or fragment, against
// base, as Python's urllib.parse.urljoin does.
func urlJoin(base, ref string) string {
	if base == "" {
		return ref
	}
	if ref == "" {
		return base
	}
	prefix, basePath := splitURL(base)
	baseParts := strings.Split(basePath, "/")
	if baseParts[len(baseParts)-1] != "" {
		// The last element names a file, which a relative path replaces.
		baseParts = baseParts[:len(baseParts)-1]
	}
	segments := slices.Concat(baseParts, strings.Split(ref, "/"))
	// Drop the empty inner segments, which would double slashes.
	inner := slices.DeleteFunc(slices.Clone(segments[1:len(segments)-1]),
		func(s string) bool { return s == "" })
	segments = slices.Concat(segments[:1], inner, segments[len(segments)-1:])
	var resolved []string
	for _, seg := range segments {
		switch seg {
		case "..":
			if len(resolved) > 0 {
				resolved = resolved[:len(resolved)-1]
			}
		case ".":
		default:
			resolved = append(resolved, seg)
		}
	}
	if last := segments[len(segments)-1]; last == "." || last == ".." {
		resolved = append(resolved, "")
	}
	p := strings.Join(resolved, "/")
	if p == "" {
		p = "/"
	}
	return prefix + p
}

// splitURL splits a URL into the scheme and authority, as in
// "https://example.com", and the path, without the query and the fragment.
func splitURL(u string) (prefix, urlPath string) {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	rest := u
	if i := strings.IndexByte(u, ':'); i > 0 && isScheme(u[:i]) {
		rest = u[i+1:]
	}
	if strings.HasPrefix(rest, "//") {
		end := strings.IndexByte(rest[2:], '/')
		if end < 0 {
			return u, ""
		}
		rest = rest[2+end:]
	}
	return u[:len(u)-len(rest)], rest
}

// isScheme reports whether s is a URL scheme: a letter followed by letters,
// digits, "+", "-" and ".".
func isScheme(s string) bool {
	for i, r := range s {
		letter := r < 0x80 && unicode.IsLetter(r)
		other := i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')
		if !letter && !other {
			return false
		}
	}
	return true
}

// randomChars is the alphabet of the random part of an alternative name
// (Django's RANDOM_STRING_CHARS).
const randomChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// randomString returns n characters drawn uniformly from randomChars with the
// system's secure random source (Django's get_random_string).
func randomString(n int) string {
	// The largest multiple of len(randomChars) that fits in a byte; larger
	// bytes are dropped, so every character is equally likely.
	const limit = 256 / len(randomChars) * len(randomChars)
	out := make([]byte, 0, n)
	var buf [32]byte
	for len(out) < n {
		_, _ = rand.Read(buf[:])
		for _, c := range buf {
			if int(c) < limit && len(out) < n {
				out = append(out, randomChars[int(c)%len(randomChars)])
			}
		}
	}
	return string(out)
}
