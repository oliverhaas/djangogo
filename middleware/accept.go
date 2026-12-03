package middleware

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// MediaType is a media type with its parameters, such as an entry of an
// Accept header, Django's django.http.request.MediaType.
type MediaType struct {
	// MainType and SubType are the parts of the type around the "/", such as
	// "text" and "html". Either is "*" in a media range.
	MainType, SubType string
	// Params holds the parameters by their lowercased names, the quality "q"
	// included.
	Params map[string]string
	// order holds the names of Params in their order in the parsed text.
	order []string
}

// ParseMediaType parses a media type such as "text/html; q=0.8", Django's
// MediaType(raw). Empty text gives the empty media type, which matches no
// type. Text over MaxHeaderLength characters is an error.
func ParseMediaType(raw string) (MediaType, error) {
	full, order, params, err := parseHeaderParameters(raw, MaxHeaderLength)
	if err != nil {
		return MediaType{}, err
	}
	mainType, subType, _ := strings.Cut(full, "/")
	return MediaType{MainType: mainType, SubType: subType, Params: params, order: order}, nil
}

// String returns the media type with its parameters, such as
// "text/html; q=0.8". The parameters keep their order in the parsed text;
// parameters added to Params later follow, sorted by name.
func (m MediaType) String() string {
	var b strings.Builder
	b.WriteString(m.MainType)
	if m.SubType != "" {
		b.WriteString("/" + m.SubType)
	}
	names := make([]string, 0, len(m.Params))
	for _, name := range m.order {
		if _, ok := m.Params[name]; ok {
			names = append(names, name)
		}
	}
	var added []string
	for name := range m.Params {
		if !slices.Contains(m.order, name) {
			added = append(added, name)
		}
	}
	slices.Sort(added)
	for _, name := range append(names, added...) {
		fmt.Fprintf(&b, "; %s=%s", name, m.Params[name])
	}
	return b.String()
}

// RangeParams returns Params without the quality "q": the parameters that
// narrow the media range, such as "level" in "text/html;level=1".
func (m MediaType) RangeParams() map[string]string {
	params := maps.Clone(m.Params)
	delete(params, "q")
	return params
}

// Match reports whether m matches other, Django's MediaType.match. Both need
// a main type and a subtype, and each pair is equal or holds a "*". The range
// parameters are equal, or only m has range parameters: "text/html;level=1"
// matches "text/html", but "text/html" does not match "text/html;level=1".
func (m MediaType) Match(other MediaType) bool {
	if m.MainType == "" || m.SubType == "" || other.MainType == "" || other.SubType == "" {
		return false
	}
	if !typesMatch(m.MainType, other.MainType) || !typesMatch(m.SubType, other.SubType) {
		return false
	}
	mine, theirs := m.RangeParams(), other.RangeParams()
	if (len(mine) > 0) == (len(theirs) > 0) {
		return maps.Equal(mine, theirs)
	}
	return len(mine) > 0
}

// typesMatch reports whether two main types or two subtypes match.
func typesMatch(a, b string) bool {
	return a == b || a == "*" || b == "*"
}

// Quality returns the quality "q" of m, rounded to three decimals as
// Python's round does. A missing or invalid quality, or one outside 0 to 1,
// is 1.
func (m MediaType) Quality() float64 {
	raw, ok := m.Params["q"]
	if !ok {
		return 1
	}
	q, ok := parsePythonFloat(raw)
	if !ok || q < 0 || q > 1 {
		return 1
	}
	// FormatFloat rounds the exact value and an exact tie to even, as
	// Python's round does.
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(q, 'f', 3, 64), 64)
	return rounded
}

// parsePythonFloat reads s as Python's float does: with spaces around it,
// with single underscores between digits, and without hexadecimal floats.
func parsePythonFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "xX") {
		return 0, false
	}
	if strings.Contains(s, "_") {
		for i := range len(s) {
			if s[i] == '_' && (i == 0 || i == len(s)-1 || !isDigit(s[i-1]) || !isDigit(s[i+1])) {
				return 0, false
			}
		}
		s = strings.ReplaceAll(s, "_", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// Specificity returns how specific m is: 0 for "*/*", 1 for a type such as
// "text/*", 2 for a full type such as "text/html", and 3 for a full type
// with range parameters.
func (m MediaType) Specificity() int {
	switch {
	case m.MainType == "*":
		return 0
	case m.SubType == "*":
		return 1
	case len(m.RangeParams()) == 0:
		return 2
	}
	return 3
}

// AcceptedTypes returns the media types of the Accept header of r, the most
// preferred first: by quality, then by specificity. Types of quality 0 are
// left out, and a request without an Accept header accepts "*/*". It is
// Django's HttpRequest.accepted_types.
//
// Go: a type over MaxHeaderLength characters is left out. Django raises
// ValueError for it.
func AcceptedTypes(r *http.Request) []MediaType {
	header := "*/*"
	if values := r.Header.Values("Accept"); len(values) > 0 {
		header = strings.Join(values, ",")
	}
	var types []MediaType
	for token := range strings.SplitSeq(header, ",") {
		if strings.TrimSpace(token) == "" {
			continue
		}
		mt, err := ParseMediaType(token)
		if err != nil || mt.Quality() == 0 {
			continue
		}
		types = append(types, mt)
	}
	slices.SortStableFunc(types, func(a, b MediaType) int {
		return cmp.Or(cmp.Compare(b.Quality(), a.Quality()), cmp.Compare(b.Specificity(), a.Specificity()))
	})
	return types
}

// AcceptedTypesByPrecedence returns AcceptedTypes ordered by precedence: by
// specificity, then by quality. It is Django's
// HttpRequest.accepted_types_by_precedence.
func AcceptedTypesByPrecedence(r *http.Request) []MediaType {
	accepted := AcceptedTypes(r)
	out := make([]MediaType, 0, len(accepted))
	for _, i := range precedenceOrder(accepted) {
		out = append(out, accepted[i])
	}
	return out
}

// precedenceOrder returns the indexes of accepted ordered by precedence.
func precedenceOrder(accepted []MediaType) []int {
	order := make([]int, len(accepted))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int {
		a, b := accepted[i], accepted[j]
		return cmp.Or(cmp.Compare(b.Specificity(), a.Specificity()), cmp.Compare(b.Quality(), a.Quality()))
	})
	return order
}

// matchAccepted returns the index in accepted of the first type in
// precedence order that mediaType matches, or -1.
func matchAccepted(accepted []MediaType, order []int, mediaType string) int {
	mt, err := ParseMediaType(mediaType)
	if err != nil {
		return -1
	}
	for _, i := range order {
		if mt.Match(accepted[i]) {
			return i
		}
	}
	return -1
}

// AcceptedType returns the accepted type of r that matches mediaType best,
// the first one in AcceptedTypesByPrecedence. It reports false when r does
// not accept mediaType. It is Django's HttpRequest.accepted_type.
func AcceptedType(r *http.Request, mediaType string) (MediaType, bool) {
	accepted := AcceptedTypes(r)
	if i := matchAccepted(accepted, precedenceOrder(accepted), mediaType); i >= 0 {
		return accepted[i], true
	}
	return MediaType{}, false
}

// Accepts reports whether r accepts a response of mediaType, Django's
// HttpRequest.accepts.
func Accepts(r *http.Request, mediaType string) bool {
	_, ok := AcceptedType(r, mediaType)
	return ok
}

// PreferredType returns the type of mediaTypes that r prefers: the one whose
// AcceptedType comes first in AcceptedTypes, and of those the first in
// mediaTypes. It reports false when r accepts none of them. It is Django's
// HttpRequest.get_preferred_type.
//
//	switch t, _ := middleware.PreferredType(r, []string{"text/html", "application/json"}); t {
//	case "application/json":
//		// write JSON
//	default:
//		// write HTML
//	}
func PreferredType(r *http.Request, mediaTypes []string) (string, bool) {
	accepted := AcceptedTypes(r)
	if len(mediaTypes) == 0 || len(accepted) == 0 {
		return "", false
	}
	order := precedenceOrder(accepted)
	best, bestIndex := "", -1
	for _, mediaType := range mediaTypes {
		if i := matchAccepted(accepted, order, mediaType); i >= 0 && (bestIndex < 0 || i < bestIndex) {
			best, bestIndex = mediaType, i
		}
	}
	return best, bestIndex >= 0
}
