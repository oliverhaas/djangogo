package httpcache

import (
	"crypto/md5" //nolint:gosec // The ETag is a content hash, not a security feature, and Django uses MD5 for it.
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// fieldDelim splits a Cache-Control or a Vary header into its fields
// (Django's cc_delim_re).
var fieldDelim = regexp.MustCompile(`\s*,\s*`)

// headerValue returns the value of the header name, with the values of
// repeated header lines joined by commas, and whether h has the header.
func headerValue(h http.Header, name string) (string, bool) {
	values := h.Values(name)
	if len(values) == 0 {
		return "", false
	}
	return strings.Join(values, ", "), true
}

// directive is the value of one Cache-Control directive. A directive without
// a value, such as "no-store", has bare set.
type directive struct {
	value string
	bare  bool
}

// format formats the directive called name.
func (d directive) format(name string) string {
	if d.bare {
		return name
	}
	return name + "=" + d.value
}

// parseDirective splits a Cache-Control field into its lower-case name and its
// value.
func parseDirective(field string) (string, directive) {
	name, value, ok := strings.Cut(field, "=")
	return strings.ToLower(name), directive{value: value, bare: !ok}
}

// directives are the directives of a Cache-Control header in their order.
// "no-cache" can have several values, one per field name, and every other
// directive has one.
type directives struct {
	names  []string
	values map[string][]directive
}

// set sets the directive name to d, or adds d to the values of "no-cache".
func (cc *directives) set(name string, d directive) {
	if _, ok := cc.values[name]; !ok {
		cc.names = append(cc.names, name)
	}
	if name == "no-cache" {
		if !slices.Contains(cc.values[name], d) {
			cc.values[name] = append(cc.values[name], d)
		}
		return
	}
	cc.values[name] = []directive{d}
}

// remove removes the directive name.
func (cc *directives) remove(name string) {
	delete(cc.values, name)
	cc.names = slices.DeleteFunc(cc.names, func(n string) bool { return n == name })
}

// PatchCacheControl adds directives to the Cache-Control header of h. A
// directive is a name, such as "no-store", or a name and a value, such as
// "max-age=3600". An underscore in a name becomes a hyphen, so "max_age=3600"
// works too.
//
// A directive replaces the one of the same name, except that "no-cache" can
// have several values, one per field name; a "no-cache" without a value takes
// precedence over them. When the header has a "max-age" already, the smaller
// of the two ages is kept. "public" replaces "private" and the other way
// round.
func PatchCacheControl(h http.Header, add ...string) {
	cc := directives{values: map[string][]directive{}}
	if current, _ := headerValue(h, "Cache-Control"); current != "" {
		for _, field := range fieldDelim.Split(current, -1) {
			cc.set(parseDirective(field))
		}
	}

	type change struct {
		name string
		directive
	}
	changes := make([]change, 0, len(add))
	for _, field := range add {
		name, value, ok := strings.Cut(field, "=")
		changes = append(changes, change{strings.ReplaceAll(name, "_", "-"), directive{value: value, bare: !ok}})
	}
	for i, c := range changes {
		switch c.name {
		case "max-age":
			// A decorator and a middleware can both ask for a max-age: the
			// smaller one wins.
			if old, ok := cc.values["max-age"]; ok {
				oldAge, errOld := strconv.Atoi(strings.TrimSpace(old[0].value))
				newAge, errNew := strconv.Atoi(strings.TrimSpace(c.value))
				if errOld == nil && errNew == nil && oldAge < newAge {
					changes[i].value = old[0].value
				}
			}
		case "public":
			cc.remove("private")
		case "private":
			cc.remove("public")
		}
	}
	for _, c := range changes {
		cc.set(c.name, c.directive)
	}

	fields := make([]string, 0, len(cc.names))
	for _, name := range cc.names {
		values := cc.values[name]
		if slices.ContainsFunc(values, func(d directive) bool { return d.bare }) {
			// A bare "no-cache" covers every field name.
			values = []directive{{bare: true}}
		}
		for _, d := range values {
			fields = append(fields, d.format(name))
		}
	}
	h.Set("Cache-Control", strings.Join(fields, ", "))
}

// GetMaxAge returns the max-age of the Cache-Control header of h, and false
// when the header has none or the age is not an integer.
func GetMaxAge(h http.Header) (int, bool) {
	current, ok := headerValue(h, "Cache-Control")
	if !ok {
		return 0, false
	}
	var age string
	found := false
	for _, field := range fieldDelim.Split(current, -1) {
		if name, d := parseDirective(field); name == "max-age" {
			age, found = d.value, !d.bare
		}
	}
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(age))
	return n, err == nil
}

// PatchResponseHeaders adds the headers that let a response be cached for
// timeout: Expires, unless h has it already, and the max-age of
// Cache-Control. A negative timeout counts as 0.
func PatchResponseHeaders(h http.Header, timeout time.Duration) {
	timeout = max(timeout, 0)
	if len(h.Values("Expires")) == 0 {
		h.Set("Expires", HTTPDate(now().Add(timeout)))
	}
	PatchCacheControl(h, "max-age="+strconv.FormatInt(int64(timeout/time.Second), 10))
}

// AddNeverCacheHeaders adds the headers that keep a response from ever being
// cached.
func AddNeverCacheHeaders(h http.Header) {
	PatchResponseHeaders(h, -1)
	PatchCacheControl(h, "no-cache", "no-store", "must-revalidate", "private")
}

// PatchVaryHeaders adds names to the Vary header of h, keeping the names it
// has and their order. A name is compared without regard to case. When the
// header ends up with a "*", it is set to just "*".
func PatchVaryHeaders(h http.Header, names ...string) {
	var vary []string
	if current, _ := headerValue(h, "Vary"); current != "" {
		vary = fieldDelim.Split(current, -1)
	}
	existing := make(map[string]bool, len(vary))
	for _, name := range vary {
		existing[strings.ToLower(name)] = true
	}
	for _, name := range names {
		if !existing[strings.ToLower(name)] {
			vary = append(vary, name)
		}
	}
	if slices.Contains(vary, "*") {
		h.Set("Vary", "*")
	} else {
		h.Set("Vary", strings.Join(vary, ", "))
	}
}

// HasVaryHeader reports whether the Vary header of h names the header name,
// in any case.
func HasVaryHeader(h http.Header, name string) bool {
	current, ok := headerValue(h, "Vary")
	if !ok {
		return false
	}
	for _, field := range fieldDelim.Split(current, -1) {
		if strings.EqualFold(field, name) {
			return true
		}
	}
	return false
}

// SetResponseETag sets the ETag header of h to the MD5 hash of body. An empty
// body gets no ETag.
func SetResponseETag(h http.Header, body []byte) {
	if len(body) == 0 {
		return
	}
	sum := md5.Sum(body) //nolint:gosec // See the import.
	h.Set("ETag", QuoteETag(hex.EncodeToString(sum[:])))
}
