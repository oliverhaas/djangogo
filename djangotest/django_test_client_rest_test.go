package djangotest_test

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
)

// writeBody returns a handler that answers with status and body. A streaming
// handler flushes before it writes, the counterpart of StreamingHttpResponse.
func writeBody(status int, body []byte, encoding string, streaming bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if encoding != "" {
			w.Header().Set("Content-Encoding", encoding)
		}
		w.WriteHeader(status)
		if streaming {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write(body)
	})
}

// Ported from Django: tests/test_client/test_conditional_content_removal.py::ConditionalContentTests.test_conditional_content_removal
// Go: conditional_content_removal is part of the test client, so each case
// sends a request to a handler. A streaming response is a handler that
// flushes before it writes.
func TestConditionalContentRemoval(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		t.Run("streaming="+strconv.FormatBool(streaming), func(t *testing.T) {
			// Do nothing for 200 responses.
			c := djangotest.NewClient(t, writeBody(http.StatusOK, []byte("abc"), "", streaming))
			djangotest.AssertEqual(t, c.Get("/").Content(), "abc")

			// Strip content for some status codes.
			for _, status := range []int{100, 150, 199, 204, 304} {
				c := djangotest.NewClient(t, writeBody(status, []byte("abc"), "", streaming))
				djangotest.AssertEqual(t, c.Get("/").Content(), "")
			}

			// Issue #20472
			var abc bytes.Buffer
			zw := gzip.NewWriter(&abc)
			_, _ = zw.Write([]byte("abc"))
			_ = zw.Close()
			c = djangotest.NewClient(t, writeBody(http.StatusNotModified, abc.Bytes(), "gzip", streaming))
			djangotest.AssertEqual(t, c.Get("/").Content(), "")

			// Strip content for HEAD requests.
			c = djangotest.NewClient(t, writeBody(http.StatusOK, []byte("abc"), "", streaming))
			djangotest.AssertEqual(t, c.Head("/").Content(), "")
		})
	}
}

// No Go counterpart: tests/test_client/test_fakepayload.py::FakePayloadTests.test_write_after_read:
// the test client builds each request body as a byte slice before it sends the
// request; there is no payload object to write to after it has been read.
//
// No Go counterpart: tests/test_client/tests.py::ClientTest.test_post_data_none:
// url.Values holds strings, so there is no None value to refuse.
//
// No Go counterpart: tests/test_client/tests.py::AsyncClientTest.test_response_resolver_match,
// tests/test_client/tests.py::AsyncClientTest.test_response_resolver_match_middleware_urlconf,
// tests/test_client/tests.py::AsyncClientTest.test_redirect,
// tests/test_client/tests.py::AsyncClientTest.test_follow_redirect,
// tests/test_client/tests.py::AsyncClientTest.test_follow_double_redirect,
// tests/test_client/tests.py::AsyncClientTest.test_get_data,
// tests/test_client/tests.py::AsyncClientTest.test_post_data,
// tests/test_client/tests.py::AsyncClientTest.test_body_read_on_get_data,
// tests/test_client/tests.py::AsyncClientTest.test_query_params,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_factory,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_factory_data,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_limited_read,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_factory_sets_headers,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_async_request_factory_default_headers,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_factory_query_string,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_request_factory_query_params,
// tests/test_client/tests.py::AsyncRequestFactoryTest.test_cannot_use_data_and_query_params_together:
// async clients and views are out of scope; the synchronous ports cover the
// same behavior, since a Go handler serves every request the same way.
