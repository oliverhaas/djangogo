package tasks_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/tasks"
)

// customBackend logs each task with the prefix of its options
// (tests/tasks/test_custom_backend.py::CustomBackend).
type customBackend struct {
	tasks.BaseBackend
	prefix string
}

// newCustomBackend builds a customBackend.
func newCustomBackend(alias string, cfg tasks.BackendConfig) (tasks.Backend, error) {
	b := &customBackend{BaseBackend: tasks.NewBaseBackend(alias, cfg, tasks.Features{})}
	b.prefix, _ = b.Options()["prefix"].(string)
	return b, nil
}

// Enqueue logs the task and queues nothing.
func (b *customBackend) Enqueue(ctx context.Context, _ tasks.Task, _ []any, _ map[string]any) (*tasks.Result, error) {
	slog.InfoContext(ctx, b.prefix+"Task enqueued.")
	return nil, nil
}

func init() {
	tasks.RegisterBackend("custom", newCustomBackend)
}

// setUpCustomBackendTestCase applies the settings of
// tests/tasks/test_custom_backend.py::CustomBackendTestCase and returns the
// default backend.
func setUpCustomBackendTestCase(t *testing.T) *customBackend {
	t.Helper()
	configure(t, map[string]tasks.BackendConfig{
		"default": {Backend: "custom", Options: map[string]any{"prefix": "PREFIX: "}},
	})
	return defaultBackend[*customBackend](t)
}

// Ported from Django: tests/tasks/test_custom_backend.py::CustomBackendTestCase.test_using_correct_backend
func TestCustomBackendUsingCorrectBackend(t *testing.T) {
	b := setUpCustomBackendTestCase(t)
	djangotest.AssertEqual(t, b.Alias(), "default")
	djangotest.AssertEqual(t, b.Options(), map[string]any{"prefix": "PREFIX: "})
}

// No Go counterpart: tests/tasks/test_custom_backend.py::CustomBackendTestCase.test_enqueue_async_task_on_non_async_backend:
// Go has no coroutines.

// Ported from Django: tests/tasks/test_custom_backend.py::CustomBackendTestCase.test_backend_does_not_support_priority
func TestCustomBackendDoesNotSupportPriority(t *testing.T) {
	setUpCustomBackendTestCase(t)
	_, err := noop.Using(tasks.WithPriority(10))
	assertErrorMessage[*tasks.InvalidTaskError](t, err, "Backend does not support setting priority of tasks.")
}

// Ported from Django: tests/tasks/test_custom_backend.py::CustomBackendTestCase.test_options
func TestCustomBackendOptions(t *testing.T) {
	setUpCustomBackendTestCase(t)
	logs := captureLogs(t, slog.LevelInfo)
	mustEnqueue(t, noop, nil, nil)
	lines := logLines(logs)
	djangotest.AssertEqual(t, len(lines), 1)
	djangotest.AssertEqual(t, strings.Contains(lines[0], "PREFIX: Task enqueued"), true)
}

// No Go counterpart: tests/tasks/test_custom_backend.py::CustomBackendTestCase.test_no_enqueue:
// a backend without Enqueue does not implement Backend, which the compiler
// rejects.
