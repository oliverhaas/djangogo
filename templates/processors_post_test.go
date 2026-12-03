package templates_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/templates"
)

// No Django test exists: request.POST holds the fields of a multipart body,
// which files.ParseForm reads, and a url-encoded body stays readable with
// files.ReadBody after the template read request.POST.
func TestRequestProcessorPOST(t *testing.T) {
	engine := templates.New(templates.MapSource("app", map[string]string{"r.html": `{{ request.POST.title }}`}))
	engine.AddContextProcessor(templates.RequestProcessor)
	render := func(r *http.Request) string {
		t.Helper()
		out, err := engine.RenderRequest(r, "r.html", nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	body := "--B\r\nContent-Disposition: form-data; name=\"title\"\r\n\r\nT\r\n--B--\r\n"
	multipart := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	multipart.Header.Set("Content-Type", "multipart/form-data; boundary=B")
	if out := render(multipart); out != "T" {
		t.Errorf("a multipart body rendered %q, want %q", out, "T")
	}

	encoded := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("title=T"))
	encoded.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if out := render(encoded); out != "T" {
		t.Errorf("a url-encoded body rendered %q, want %q", out, "T")
	}
	if got, err := files.ReadBody(encoded); err != nil || string(got) != "title=T" {
		t.Errorf("ReadBody = %q, %v, want %q", got, err, "title=T")
	}
}
