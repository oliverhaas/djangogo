package csrf_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/files"
)

// No Django test exists: the middleware reads the form token with
// files.ParseForm, so a form over the DATA_UPLOAD_* limits is answered with
// 400 and does not reach the view, as Django answers the TooManyFieldsSent
// that request.POST raises in process_view.
func TestFormOverUploadLimits(t *testing.T) {
	cfg := files.CurrentConfig()
	cfg.DataUploadMaxNumberFields = 2
	t.Cleanup(files.Configure(cfg))
	eachMode(t, func(t *testing.T, h *harness) {
		q := postWithToken()
		q.form = url.Values{"a": {"1", "2"}}
		res := h.do(q, postFormView)
		if res.called || res.rec.Code != http.StatusBadRequest {
			t.Fatalf("view called %v, status %d, want a 400 without the view", res.called, res.rec.Code)
		}
	})
}

// No Django test exists: the view can read the body after the middleware
// read the form token, as Django keeps request.body.
func TestBodyReadableAfterMiddleware(t *testing.T) {
	eachMode(t, func(t *testing.T, h *harness) {
		var body []byte
		var err error
		res := h.do(postWithToken(), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			body, err = files.ReadBody(r)
		}))
		assertAccepted(t, res)
		want := url.Values{csrf.FormField: {maskedTestSecret2}}.Encode()
		if err != nil || string(body) != want {
			t.Fatalf("ReadBody = %q, %v, want %q", body, err, want)
		}
	})
}

// No Go counterpart: tests/csrf_tests/tests.py::CsrfViewMiddlewareTestMixin.test_reading_post_data_raises_os_error:
// files.ParseForm wraps every failed read of the body in ErrUnreadablePost,
// which the middleware passes over (TestReadingPostDataRaisesUnreadablePostError).
// It answers the other errors of ParseForm with 400 (TestFormOverUploadLimits).
