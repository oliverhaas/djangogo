//go:build unix

package views_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/views"
)

// Ported from Django: tests/responses/test_fileresponse.py::FileResponseTests.test_file_from_named_pipe_response
func TestFileResponseFileFromNamedPipe(t *testing.T) {
	pipeFile := filepath.Join(t.TempDir(), "named_pipe")
	if err := syscall.Mkfifo(pipeFile, 0o600); err != nil {
		t.Fatal(err)
	}
	pipeForRead, err := os.OpenFile(pipeFile, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	pipeForWrite, err := os.OpenFile(pipeFile, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pipeForWrite.WriteString("binary content"); err != nil {
		t.Fatal(err)
	}
	if err := pipeForWrite.Close(); err != nil {
		t.Fatal(err)
	}
	rec := serveFile(t, views.FileResponder{}, pipeForRead)
	djangotest.AssertEqual(t, rec.Body.String(), "binary content")
	if _, ok := rec.Header()["Content-Length"]; ok {
		t.Errorf("Content-Length = %q, want none", rec.Header().Get("Content-Length"))
	}
}
