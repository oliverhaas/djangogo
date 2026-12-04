package orm

import (
	"crypto/md5"
	"encoding/hex"
	"strings"
)

// MaxNameLength returns the longest identifier that the names of indexes
// and constraints of dialect d get: 63 for PostgreSQL, Django's
// max_name_length, and 200 elsewhere, the fallback of Django's index names.
func MaxNameLength(d Dialect) int {
	if d.Name() == "postgres" {
		return 63
	}
	return 200
}

// NamesDigest returns the first length hex digits of the MD5 of the
// concatenated args, Django's names_digest. MD5 only makes the shortened
// names repeatable and equal to Django's; nothing relies on it for security.
func NamesDigest(length int, args ...string) string {
	h := md5.New()
	for _, a := range args {
		h.Write([]byte(a))
	}
	return hex.EncodeToString(h.Sum(nil))[:length]
}

// TruncateName shortens an SQL identifier longer than length to a
// repeatable name of length bytes: its start and a digest of hashLen hex
// digits, Django's truncate_name. Of a name that a namespace qualifies,
// such as `user"."table`, only the table part is shortened. A length of
// zero or less leaves the identifier as it is, Django's None. Django's
// hash_len defaults to 4.
func TruncateName(identifier string, length, hashLen int) string {
	namespace, name := SplitIdentifier(identifier)
	if length <= 0 || len(name) <= length {
		return identifier
	}
	prefix := ""
	if namespace != "" {
		prefix = namespace + `"."`
	}
	return prefix + name[:length-hashLen] + NamesDigest(hashLen, name)
}

// truncate cuts s to at most n bytes.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// CreateIndexName builds the name of an index or constraint from the table,
// columns, suffix, and maximum identifier length, matching Django's
// BaseDatabaseSchemaEditor._create_index_name. The namespace of a qualified
// table is not part of the name.
func CreateIndexName(table string, columns []string, suffix string, maxLen int) string {
	_, table = SplitIdentifier(table)
	args := make([]string, 0, len(columns)+1)
	args = append(args, table)
	args = append(args, columns...)
	hashPart := NamesDigest(8, args...) + suffix
	joined := strings.Join(columns, "_")
	name := table + "_" + joined + "_" + hashPart
	if len(name) <= maxLen {
		return name
	}
	if len(hashPart) > maxLen/3 {
		hashPart = hashPart[:maxLen/3]
	}
	other := (maxLen-len(hashPart))/2 - 1
	name = truncate(table, other) + "_" + truncate(joined, other) + "_" + hashPart
	if name[0] == '_' || (name[0] >= '0' && name[0] <= '9') {
		name = "D" + name[:len(name)-1]
	}
	return name
}

// SplitIdentifier splits an SQL identifier that a namespace can qualify, such
// as `"schema"."table"`, into the namespace and the name without their quotes
// (Django's split_identifier).
func SplitIdentifier(identifier string) (namespace, name string) {
	namespace, name, ok := strings.Cut(identifier, `"."`)
	if !ok {
		namespace, name = "", identifier
	}
	return strings.Trim(namespace, `"`), strings.Trim(name, `"`)
}

// StripQuotes removes the quotes of an already quoted table name, so that it
// can be part of another name (Django's strip_quotes).
func StripQuotes(table string) string {
	if len(table) >= 2 && strings.HasPrefix(table, `"`) && strings.HasSuffix(table, `"`) {
		return table[1 : len(table)-1]
	}
	return table
}

// IndexName returns the default 30-character name Django gives a model-level
// Index without an explicit name (Django's Index.set_name_with_model): up to 11
// characters of the table, up to 7 of the first column (without a leading "-"),
// a 6-character digest over the table, columns (with any leading "-"), and
// "idx", followed by "_idx".
func IndexName(table string, columns []string) string {
	first := ""
	if len(columns) > 0 {
		first = strings.TrimPrefix(columns[0], "-")
	}
	args := make([]string, 0, len(columns)+2)
	args = append(args, table)
	args = append(args, columns...)
	args = append(args, "idx")
	digest := NamesDigest(6, args...)
	name := truncate(table, 11) + "_" + truncate(first, 7) + "_" + digest + "_idx"
	if name[0] == '_' || (name[0] >= '0' && name[0] <= '9') {
		name = "D" + name[1:]
	}
	return name
}
