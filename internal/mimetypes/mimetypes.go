// Package mimetypes guesses the type of a file from its name as Python's
// mimetypes.guess_type does. The mail attachments and the file responses
// share it.
package mimetypes

import (
	"mime"
	"strings"
)

// suffixAliases are the extensions that Python's mimetypes reads as two,
// as its suffix_map.
var suffixAliases = map[string]string{
	".svgz": ".svg.gz", ".tgz": ".tar.gz", ".taz": ".tar.gz", ".tz": ".tar.gz",
	".tbz2": ".tar.bz2", ".txz": ".tar.xz",
}

// encodings are the extensions that name a compression, with its name, as
// Python's mimetypes encodings_map. The match is case-sensitive.
var encodings = map[string]string{
	".gz": "gzip", ".Z": "compress", ".bz2": "bzip2", ".xz": "xz", ".br": "br",
}

// GuessType returns the MIME type of a file from its name, without
// parameters, and the compression the name gives ("gzip", "compress",
// "bzip2", "xz" or "br"), as Python's mimetypes.guess_type does. The type is
// "" when the extension is unknown. "notes.txt.gz" is "text/plain" with the
// encoding "gzip".
func GuessType(filename string) (mediaType, encoding string) {
	base, ext := splitExt(filename)
	for {
		alias, ok := suffixAliases[strings.ToLower(ext)]
		if !ok {
			break
		}
		base, ext = splitExt(base + alias)
	}
	if enc, ok := encodings[ext]; ok {
		encoding = enc
		_, ext = splitExt(base)
	}
	if ext == "" {
		return "", encoding
	}
	t := mime.TypeByExtension(ext)
	if t == "" {
		return "", encoding
	}
	media, _, err := mime.ParseMediaType(t)
	if err != nil {
		return "", encoding
	}
	return media, encoding
}

// splitExt splits a path before the extension of its last element, as
// Python's posixpath.splitext does: dots that start the name are no
// extension.
func splitExt(path string) (string, string) {
	dot := strings.LastIndex(path, ".")
	slash := strings.LastIndex(path, "/")
	if dot <= slash {
		return path, ""
	}
	for i := slash + 1; i < dot; i++ {
		if path[i] != '.' {
			return path[:dot], path[dot:]
		}
	}
	return path, ""
}
