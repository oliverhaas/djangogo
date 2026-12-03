package httpcache_test

import (
	"net/http"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/httpcache"
)

// Ported from Django: tests/cache/tests.py::CacheUtils.test_patch_vary_headers
//
// Go: TestWithTemplateResponse.test_patch_vary_headers repeats these cases
// with a TemplateResponse, which makes no difference to a header.
func TestDjangoPatchVaryHeaders(t *testing.T) {
	cases := []struct {
		initial    *string
		newHeaders []string
		want       string
	}{
		{nil, []string{"Accept-Encoding"}, "Accept-Encoding"},
		{ptr("Accept-Encoding"), []string{"accept-encoding"}, "Accept-Encoding"},
		{ptr("Accept-Encoding"), []string{"ACCEPT-ENCODING"}, "Accept-Encoding"},
		{ptr("Cookie"), []string{"Accept-Encoding"}, "Cookie, Accept-Encoding"},
		{ptr("Cookie, Accept-Encoding"), []string{"Accept-Encoding"}, "Cookie, Accept-Encoding"},
		{ptr("Cookie, Accept-Encoding"), []string{"Accept-Encoding", "cookie"}, "Cookie, Accept-Encoding"},
		{nil, []string{"Accept-Encoding", "COOKIE"}, "Accept-Encoding, COOKIE"},
		{ptr("Cookie,     Accept-Encoding"), []string{"Accept-Encoding", "cookie"}, "Cookie, Accept-Encoding"},
		{ptr("Cookie    ,     Accept-Encoding"), []string{"Accept-Encoding", "cookie"}, "Cookie, Accept-Encoding"},
		{ptr("*"), []string{"Accept-Language", "Cookie"}, "*"},
		{ptr("Accept-Language, Cookie"), []string{"*"}, "*"},
	}
	for _, c := range cases {
		h := http.Header{}
		if c.initial != nil {
			h.Set("Vary", *c.initial)
		}
		httpcache.PatchVaryHeaders(h, c.newHeaders...)
		djangotest.AssertEqual(t, h.Values("Vary"), []string{c.want})
	}
}

// ptr returns a pointer to s.
func ptr(s string) *string { return &s }

// ccDelim splits a Cache-Control header in the tests (Django's cc_delim_re).
var ccDelim = regexp.MustCompile(`\s*,\s*`)

// cacheControlParts returns the sorted fields of the Cache-Control header of
// h, the Go form of the set Django's tests compare.
func cacheControlParts(h http.Header) []string {
	parts := ccDelim.Split(h.Get("Cache-Control"), -1)
	slices.Sort(parts)
	return slices.Compact(parts)
}

// Ported from Django: tests/cache/tests.py::CacheUtils.test_patch_cache_control
//
// Go: a keyword argument of patch_cache_control is a directive string, such
// as "private" for private=True and "no_cache=Set-Cookie" for
// no_cache="Set-Cookie".
func TestDjangoPatchCacheControl(t *testing.T) {
	cases := []struct {
		initial *string
		add     []string
		want    []string
	}{
		{nil, []string{"private"}, []string{"private"}},
		{ptr(""), []string{"private"}, []string{"private"}},
		// no-cache.
		{ptr(""), []string{"no_cache=Set-Cookie"}, []string{"no-cache=Set-Cookie"}},
		{ptr(""), []string{"no-cache=Set-Cookie"}, []string{"no-cache=Set-Cookie"}},
		{ptr("no-cache=Set-Cookie"), []string{"no_cache"}, []string{"no-cache"}},
		{ptr("no-cache=Set-Cookie,no-cache=Link"), []string{"no_cache"}, []string{"no-cache"}},
		{ptr("no-cache=Set-Cookie"), []string{"no_cache=Link"}, []string{"no-cache=Link", "no-cache=Set-Cookie"}},
		{
			ptr("no-cache=Set-Cookie,no-cache=Link"),
			[]string{"no_cache=Custom"},
			[]string{"no-cache=Custom", "no-cache=Link", "no-cache=Set-Cookie"},
		},
		// Test whether private/public attributes are mutually exclusive
		{ptr("private"), []string{"private"}, []string{"private"}},
		{ptr("private"), []string{"public"}, []string{"public"}},
		{ptr("public"), []string{"public"}, []string{"public"}},
		{ptr("public"), []string{"private"}, []string{"private"}},
		{ptr("must-revalidate,max-age=60,private"), []string{"public"}, []string{"max-age=60", "must-revalidate", "public"}},
		{ptr("must-revalidate,max-age=60,public"), []string{"private"}, []string{"max-age=60", "must-revalidate", "private"}},
		{ptr("must-revalidate,max-age=60"), []string{"public"}, []string{"max-age=60", "must-revalidate", "public"}},
	}
	for _, c := range cases {
		h := http.Header{}
		if c.initial != nil {
			h.Set("Cache-Control", *c.initial)
		}
		httpcache.PatchCacheControl(h, c.add...)
		djangotest.AssertEqual(t, cacheControlParts(h), c.want)
	}
}

// TestPatchCacheControlMaxAge covers the max-age rule of patch_cache_control:
// the smaller age wins, and the order of the directives is kept.
//
// No Django test exists: Django's tests do not patch a max-age twice.
func TestPatchCacheControlMaxAge(t *testing.T) {
	h := http.Header{}
	h.Set("Cache-Control", "public, max-age=60")
	httpcache.PatchCacheControl(h, "max_age=600")
	djangotest.AssertEqual(t, h.Get("Cache-Control"), "public, max-age=60")
	httpcache.PatchCacheControl(h, "max-age=30", "no-store")
	djangotest.AssertEqual(t, h.Get("Cache-Control"), "public, max-age=30, no-store")
}

// TestGetMaxAge covers get_max_age.
//
// No Django test exists: Django's tests use get_max_age only to check the
// never_cache views of the admin.
func TestGetMaxAge(t *testing.T) {
	for _, c := range []struct {
		header string
		age    int
		ok     bool
	}{
		{"max-age=0, no-cache", 0, true},
		{"public, Max-Age=3600", 3600, true},
		{"public", 0, false},
		{"max-age=soon", 0, false},
		{"max-age", 0, false},
	} {
		h := http.Header{}
		h.Set("Cache-Control", c.header)
		age, ok := httpcache.GetMaxAge(h)
		djangotest.AssertEqual(t, [2]any{age, ok}, [2]any{c.age, c.ok})
	}
	_, ok := httpcache.GetMaxAge(http.Header{})
	djangotest.AssertEqual(t, ok, false)
}

// TestPatchResponseHeaders covers patch_response_headers: an Expires header
// timeout from now unless the response has one, and the max-age.
//
// No Django test exists: Django tests patch_response_headers through the
// cache middleware, which is out of scope.
func TestPatchResponseHeaders(t *testing.T) {
	defer httpcache.SetNow(func() time.Time { return time.Unix(1167616461, 0) })()
	h := http.Header{}
	httpcache.PatchResponseHeaders(h, time.Hour)
	djangotest.AssertEqual(t, h.Get("Expires"), "Mon, 01 Jan 2007 02:54:21 GMT")
	djangotest.AssertEqual(t, h.Get("Cache-Control"), "max-age=3600")

	h = http.Header{}
	h.Set("Expires", "tomorrow")
	httpcache.PatchResponseHeaders(h, -time.Hour)
	djangotest.AssertEqual(t, h.Get("Expires"), "tomorrow")
	djangotest.AssertEqual(t, h.Get("Cache-Control"), "max-age=0")
}

// TestHasVaryHeader covers has_vary_header.
//
// No Django test exists: Django uses it in the cache middleware only.
func TestHasVaryHeader(t *testing.T) {
	h := http.Header{}
	djangotest.AssertEqual(t, httpcache.HasVaryHeader(h, "Cookie"), false)
	h.Add("Vary", "Accept-Encoding")
	h.Add("Vary", "cookie")
	djangotest.AssertEqual(t, httpcache.HasVaryHeader(h, "Cookie"), true)
	djangotest.AssertEqual(t, httpcache.HasVaryHeader(h, "Accept-Language"), false)
	httpcache.PatchVaryHeaders(h, "Accept-Language")
	djangotest.AssertEqual(t, h.Values("Vary"), []string{"Accept-Encoding, cookie, Accept-Language"})
}

// TestSetResponseETag covers set_response_etag: the MD5 hash of the body,
// and no ETag for an empty body.
//
// No Django test exists: Django tests it through ConditionalGetMiddleware.
func TestSetResponseETag(t *testing.T) {
	h := http.Header{}
	httpcache.SetResponseETag(h, nil)
	djangotest.AssertEqual(t, h.Values("ETag"), []string(nil))
	httpcache.SetResponseETag(h, []byte("root is here"))
	djangotest.AssertEqual(t, h.Get("ETag"), `"31a17fbf85aaca78fa5e019fdbc432df"`)
}
