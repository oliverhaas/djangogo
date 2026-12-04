package staticfiles_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/staticfiles"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file are ports of Django's
// tests/view_tests/tests/test_static.py. They test django.views.static.serve
// (Serve), the view that Django's staticfiles serve view hands a found file
// to (Handler does both steps), and the static() helper (urls.Static).
//
// StaticHelperTest repeats every StaticTests test with the URL pattern of the
// static() helper; here every test runs with each way to serve the media
// directory.

// No Go counterpart: tests/view_tests/tests/test_static.py::StaticTests.test_chunked: it reads the chunks of FileResponse.block_size; Serve streams the file through http.ServeContent, which has no block size to check.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticTests.test_index: Serve never lists a directory (no show_indexes), as Django's staticfiles view never does.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticTests.test_index_subdir: Serve never lists a directory (no show_indexes), as Django's staticfiles view never does.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticTests.test_index_custom_template: Serve never lists a directory, so there is no static/directory_index.html template.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticTests.test_template_encoding: Serve never lists a directory, so there is no directory index template to open.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticHelperTest.test_chunked: it reads the chunks of FileResponse.block_size; Serve streams the file through http.ServeContent, which has no block size to check.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticHelperTest.test_index: Serve never lists a directory (no show_indexes), as Django's staticfiles view never does.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticHelperTest.test_index_subdir: Serve never lists a directory (no show_indexes), as Django's staticfiles view never does.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticHelperTest.test_index_custom_template: Serve never lists a directory, so there is no static/directory_index.html template.
// No Go counterpart: tests/view_tests/tests/test_static.py::StaticHelperTest.test_template_encoding: Serve never lists a directory, so there is no directory index template to open.

// mediaFiles lists tests/view_tests/media/. The content of the .gz file only
// has to look compressed.
var mediaFiles = map[string]string{
	"file.txt":       "An example media file.",
	"file.txt.gz":    "\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03not really deflated",
	"%2F.txt":        "%2F content\n",
	"file.unknown":   "An unknown file extension.\n",
	"subdir/visible": "",
	"subdir/.hidden": "hidden\n",
}

// mediaServer is one way to serve the media directory.
type mediaServer struct {
	// name names the way in the subtests.
	name string
	// prefix is the URL path in front of the file names.
	prefix string
	client *djangotest.Client
}

// newMedia writes the media directory and returns the ways to serve it: the
// serve view under /site_media/, as view_tests/urls.py routes it; the route
// of the static() helper under /media/, which StaticHelperTest adds; and
// Handler under /site_media/.
func newMedia(t *testing.T) (servers []mediaServer, dir string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "media")
	writeTree(t, dir, mediaFiles)
	serve := urls.NewRouter(urls.RePath(`^site_media/(?P<path>.*)$`, staticfiles.Serve(dir), ""))
	helper := urls.NewRouter(urls.Static("media/", staticfiles.Serve(dir), true)...)
	handler := staticfiles.Handler("/site_media/", staticfiles.NewFinder(staticfiles.DirSource(dir)))
	return []mediaServer{
		{name: "serve", prefix: "/site_media/", client: djangotest.NewClient(t, serve)},
		{name: "static helper", prefix: "/media/", client: djangotest.NewClient(t, helper)},
		{name: "Handler", prefix: "/site_media/", client: djangotest.NewClient(t, handler)},
	}, dir
}

// eachMedia runs test with every way to serve the media directory.
func eachMedia(t *testing.T, test func(t *testing.T, m mediaServer, dir string)) {
	t.Helper()
	servers, dir := newMedia(t)
	for _, m := range servers {
		t.Run(m.name, func(t *testing.T) { test(t, m, dir) })
	}
}

// TestStaticServe serves static media. Django answers a .gz file with the type
// of the inner file and "Content-Encoding: gzip", which makes a browser unpack
// a download; the views serve the file as it is, without a Content-Encoding.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_serve
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_serve
func TestStaticServe(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, dir string) {
		for _, filename := range []string{"file.txt", "file.txt.gz", "%2F.txt"} {
			t.Run(filename, func(t *testing.T) {
				resp := m.client.Get(m.prefix + quote(filename))

				want, err := os.ReadFile(filepath.Join(dir, filename))
				if err != nil {
					t.Fatalf("read fixture: %v", err)
				}
				djangotest.AssertEqual(t, resp.Content(), string(want))
				djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), strconv.Itoa(len(want)))
				djangotest.AssertEqual(t, resp.Header.Get("Content-Encoding"), "")
			})
		}
	})
}

// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_unknown_mime_type
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_unknown_mime_type
func TestStaticUnknownMimeType(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix + "file.unknown")

		djangotest.AssertEqual(t, resp.Header.Get("Content-Type"), "application/octet-stream")
	})
}

// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_copes_with_empty_path_component
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_copes_with_empty_path_component
func TestStaticCopesWithEmptyPathComponent(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix + "/file.txt")

		djangotest.AssertEqual(t, resp.Content(), mediaFiles["file.txt"])
	})
}

// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_is_modified_since
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_is_modified_since
func TestStaticIsModifiedSince(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", "Thu, 1 Jan 1970 00:00:00 GMT"))

		djangotest.AssertEqual(t, resp.Content(), mediaFiles["file.txt"])
	})
}

// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_not_modified_since
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_not_modified_since
func TestStaticNotModifiedSince(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		// This is 24h before max Unix time.
		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", "Mon, 18 Jan 2038 05:14:07 GMT"))

		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotModified)
	})
}

// TestStaticInvalidIfModifiedSince handles a bogus If-Modified-Since value: a
// file counts as modified since an invalid timestamp (RFC 9110, section
// 13.1.3).
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_invalid_if_modified_since
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_invalid_if_modified_since
func TestStaticInvalidIfModifiedSince(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", "Mon, 28 May 999999999999 28:25:26 GMT"))

		djangotest.AssertEqual(t, resp.Content(), mediaFiles["file.txt"])
		djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), strconv.Itoa(len(mediaFiles["file.txt"])))
	})
}

// TestStaticInvalidIfModifiedSince2 handles an even more bogus
// If-Modified-Since value.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_invalid_if_modified_since2
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_invalid_if_modified_since2
func TestStaticInvalidIfModifiedSince2(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", ": 1291108438, Wed, 20 Oct 2010 14:05:00 GMT"))

		djangotest.AssertEqual(t, resp.Content(), mediaFiles["file.txt"])
		djangotest.AssertEqual(t, resp.Header.Get("Content-Length"), strconv.Itoa(len(mediaFiles["file.txt"])))
	})
}

// Ported from Django: tests/view_tests/tests/test_static.py::StaticTests.test_404
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_404
func TestStatic404(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix + "nonexistent_resource")

		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotFound)
	})
}

// TestStaticHelperPrefix builds the URL pattern of the static() helper from
// the prefix.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_prefix
func TestStaticHelperPrefix(t *testing.T) {
	routes := urls.Static("test", staticfiles.Serve(t.TempDir()), true)
	djangotest.AssertEqual(t, len(routes), 1)
	djangotest.AssertEqual(t, routes[0].Pattern, "^test(?P<path>.*)$")
}

// TestStaticHelperDebugOff serves no URLs if DEBUG=False.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_debug_off
func TestStaticHelperDebugOff(t *testing.T) {
	djangotest.AssertEqual(t, len(urls.Static("test", staticfiles.Serve(t.TempDir()), false)), 0)
}

// passedOn is the handler behind a Middleware in the prefix tests: it marks
// the requests that the middleware did not serve.
var passedOn = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusTeapot)
})

// TestStaticHelperSpecialPrefix serves nothing when the prefix names a host,
// as a STATIC_URL that points at a CDN does: the static() helper returns no
// URL pattern, the middleware passes every request on and Handler answers
// 404.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_special_prefix
func TestStaticHelperSpecialPrefix(t *testing.T) {
	_, dir := newMedia(t)
	finder := staticfiles.NewFinder(staticfiles.DirSource(dir))
	for _, prefix := range []string{"http://example.org", "//example.org"} {
		t.Run(prefix, func(t *testing.T) {
			djangotest.AssertEqual(t, len(urls.Static(prefix, staticfiles.Serve(dir), true)), 0)

			client := djangotest.NewClient(t, staticfiles.Middleware(prefix, finder)(passedOn))
			djangotest.AssertEqual(t, client.Get("/file.txt").StatusCode, http.StatusTeapot)

			client = djangotest.NewClient(t, staticfiles.Handler(prefix, finder))
			djangotest.AssertEqual(t, client.Get("/file.txt").StatusCode, http.StatusNotFound)
		})
	}
}

// TestStaticHelperEmptyPrefix refuses an empty prefix, which would serve
// every path of the site. The static() helper panics, as Django's raises
// ImproperlyConfigured("Empty static prefix not permitted"); a constructor of
// a handler has no error to return, so Middleware and Handler stay out of
// the way.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticHelperTest.test_empty_prefix
func TestStaticHelperEmptyPrefix(t *testing.T) {
	_, dir := newMedia(t)
	finder := staticfiles.NewFinder(staticfiles.DirSource(dir))

	func() {
		defer func() {
			msg, _ := recover().(string)
			if !strings.Contains(msg, "Empty static prefix not permitted") {
				t.Errorf("urls.Static panics with %q", msg)
			}
		}()
		urls.Static("", staticfiles.Serve(dir), true)
	}()

	client := djangotest.NewClient(t, staticfiles.Middleware("", finder)(passedOn))
	djangotest.AssertEqual(t, client.Get("/file.txt").StatusCode, http.StatusTeapot)

	client = djangotest.NewClient(t, staticfiles.Handler("", finder))
	djangotest.AssertEqual(t, client.Get("/file.txt").StatusCode, http.StatusNotFound)
}

// TestWasModifiedSinceFp answers 304 for a file whose modification time has a
// fraction of a second (#18675). Django tests its was_modified_since function;
// the port sends the request that calls for the comparison.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticUtilsTests.test_was_modified_since_fp
func TestWasModifiedSinceFp(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, dir string) {
		mtime := time.Unix(1343416141, 107817000)
		if err := os.Chtimes(filepath.Join(dir, "file.txt"), mtime, mtime); err != nil {
			t.Fatalf("set modification time: %v", err)
		}
		header := mtime.UTC().Format(http.TimeFormat)

		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", header))

		djangotest.AssertEqual(t, resp.StatusCode, http.StatusNotModified)
	})
}

// TestWasModifiedSinceEmptyString serves the file for an empty
// If-Modified-Since header.
//
// Ported from Django: tests/view_tests/tests/test_static.py::StaticUtilsTests.test_was_modified_since_empty_string
func TestWasModifiedSinceEmptyString(t *testing.T) {
	eachMedia(t, func(t *testing.T, m mediaServer, _ string) {
		resp := m.client.Get(m.prefix+"file.txt", djangotest.Header("If-Modified-Since", ""))

		djangotest.AssertEqual(t, resp.StatusCode, http.StatusOK)
		djangotest.AssertEqual(t, resp.Content(), mediaFiles["file.txt"])
	})
}
