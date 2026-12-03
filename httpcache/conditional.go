package httpcache

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CheckPreconditions evaluates the preconditions of r against the ETag and the
// modification time of the requested resource, in the order of RFC 9110
// Section 13.2.2. It returns http.StatusNotModified or
// http.StatusPreconditionFailed when that response replaces the normal one,
// and 0 when the normal response stands. etag is "" and lastModified is the
// zero time when the resource has none. Only the seconds of lastModified
// count. The If-Range header is not supported.
//
// Call it for a request that gets a successful response only: a response with
// another status is never replaced.
func CheckPreconditions(r *http.Request, etag string, lastModified time.Time) int {
	ifMatch := ParseETags(r.Header.Get("If-Match"))
	ifUnmodifiedSince, hasIfUnmodifiedSince := parseDateHeader(r.Header.Get("If-Unmodified-Since"))
	ifNoneMatch := ParseETags(r.Header.Get("If-None-Match"))
	ifModifiedSince, hasIfModifiedSince := parseDateHeader(r.Header.Get("If-Modified-Since"))
	safe := r.Method == http.MethodGet || r.Method == http.MethodHead

	switch {
	// Step 1: test the If-Match precondition.
	case len(ifMatch) > 0 && !ifMatchPasses(etag, ifMatch):
		return http.StatusPreconditionFailed
	// Step 2: test the If-Unmodified-Since precondition.
	case len(ifMatch) == 0 && hasIfUnmodifiedSince && !ifUnmodifiedSincePasses(lastModified, ifUnmodifiedSince):
		return http.StatusPreconditionFailed
	// Step 3: test the If-None-Match precondition.
	case len(ifNoneMatch) > 0 && !ifNoneMatchPasses(etag, ifNoneMatch):
		if safe {
			return http.StatusNotModified
		}
		return http.StatusPreconditionFailed
	// Step 4: test the If-Modified-Since precondition.
	case len(ifNoneMatch) == 0 && hasIfModifiedSince && !ifModifiedSincePasses(lastModified, ifModifiedSince) && safe:
		return http.StatusNotModified
	}
	// Step 5, the If-Range precondition, is not supported. Step 6: the normal
	// response stands.
	return 0
}

// parseDateHeader parses the HTTP date of a request header. It reports false
// for a missing or an invalid date.
func parseDateHeader(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	t, err := ParseHTTPDate(value)
	return t, err == nil
}

// ifMatchPasses is the If-Match comparison of RFC 9110 Section 13.1.1.
func ifMatchPasses(target string, etags []string) bool {
	switch {
	case target == "":
		// Without an ETag there is no match.
		return false
	case len(etags) == 1 && etags[0] == "*":
		// An ETag, even a weak one, means that there is a current
		// representation of the resource, which matches "*".
		return true
	case strings.HasPrefix(target, "W/"):
		// A weak ETag never matches strongly.
		return false
	default:
		for _, etag := range etags {
			if etag == target {
				return true
			}
		}
		return false
	}
}

// ifUnmodifiedSincePasses is the If-Unmodified-Since comparison of RFC 9110
// Section 13.1.4.
func ifUnmodifiedSincePasses(lastModified, ifUnmodifiedSince time.Time) bool {
	return !lastModified.IsZero() && lastModified.Unix() <= ifUnmodifiedSince.Unix()
}

// ifNoneMatchPasses is the If-None-Match comparison of RFC 9110 Section
// 13.1.2. The comparison is weak: the weak indicators are ignored.
func ifNoneMatchPasses(target string, etags []string) bool {
	switch {
	case target == "":
		// Without an ETag there is no match.
		return true
	case len(etags) == 1 && etags[0] == "*":
		// An ETag means that there is a current representation of the
		// resource, which matches "*".
		return false
	default:
		target = stripWeak(target)
		for _, etag := range etags {
			if stripWeak(etag) == target {
				return false
			}
		}
		return true
	}
}

// stripWeak strips the characters "W" and "/" from both ends of etag, as
// Python's etag.strip("W/") does.
func stripWeak(etag string) string {
	return strings.Trim(etag, "W/")
}

// ifModifiedSincePasses is the If-Modified-Since comparison of RFC 9110
// Section 13.1.3.
func ifModifiedSincePasses(lastModified, ifModifiedSince time.Time) bool {
	return lastModified.IsZero() || lastModified.Unix() > ifModifiedSince.Unix()
}

// notModifiedHeaders are the headers a 304 response keeps of the response it
// replaces: the ones RFC 9110 Section 15.4.5 asks for and Last-Modified. The
// cookies are kept as well.
var notModifiedHeaders = []string{
	"Cache-Control", "Content-Location", "Date", "ETag", "Expires", "Last-Modified", "Vary", "Set-Cookie",
}

// replaceHeader replaces the contents of h with base and the headers of h that
// keep lists.
func replaceHeader(h, base http.Header, keep []string) {
	kept := make(http.Header, len(keep))
	for _, name := range keep {
		if values := h.Values(name); len(values) > 0 {
			kept[http.CanonicalHeaderKey(name)] = values
		}
	}
	clear(h)
	for name, values := range base {
		h[name] = values
	}
	for name, values := range kept {
		h[name] = values
	}
}

// logPreconditionFailed logs a 412 response the way Django's log_response
// does: a warning with the status attached.
func logPreconditionFailed(r *http.Request) {
	path := strconv.QuoteToASCII(r.URL.Path)
	path = strings.ReplaceAll(path[1:len(path)-1], `\"`, `"`)
	slog.WarnContext(r.Context(), "Precondition Failed: "+path,
		"status", http.StatusPreconditionFailed, "method", r.Method)
}
