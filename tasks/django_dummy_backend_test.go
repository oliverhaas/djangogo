package tasks_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/tasks"
)

// setUpDummyBackendTestCase applies the settings of
// tests/tasks/test_dummy_backend.py::DummyBackendTestCase and returns the
// default backend, cleared as in its setUp.
func setUpDummyBackendTestCase(t *testing.T) *tasks.DummyBackend {
	t.Helper()
	configure(t, map[string]tasks.BackendConfig{
		"default": {Backend: "django.tasks.backends.dummy.DummyBackend", Queues: []string{}},
	})
	b := defaultBackend[*tasks.DummyBackend](t)
	b.Clear()
	return b
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_using_correct_backend
func TestDummyBackendUsingCorrectBackend(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	djangotest.AssertEqual(t, b.Alias(), "default")
	djangotest.AssertEqual(t, b.Options(), map[string]any{})
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_enqueue_task
func TestDummyBackendEnqueueTask(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	result := mustEnqueue(t, noop, []any{1}, map[string]any{"two": 3})

	djangotest.AssertEqual(t, result.Status, tasks.StatusReady)
	djangotest.AssertEqual(t, result.IsFinished(), false)
	djangotest.AssertEqual(t, result.StartedAt.IsZero(), true)
	djangotest.AssertEqual(t, result.LastAttemptedAt.IsZero(), true)
	djangotest.AssertEqual(t, result.FinishedAt.IsZero(), true)
	_, err := result.ReturnValue()
	djangotest.AssertEqual(t, err, tasks.ErrNotFinished)
	djangotest.AssertEqual(t, err.Error(), "Task has not finished yet")
	assertTaskEqual(t, result.Task, noop)
	djangotest.AssertEqual(t, result.Args, []any{1})
	djangotest.AssertEqual(t, result.Kwargs, map[string]any{"two": 3})
	djangotest.AssertEqual(t, result.Attempts(), 0)

	results := b.Results()
	djangotest.AssertEqual(t, len(results), 1)
	assertSameResult(t, results[0], result)
}

// No Go counterpart: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_enqueue_task_async,
// tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_get_result_async, tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_refresh_result_async, tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_validate_on_aenqueue
// and tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_validate_disallowed_async_task: Go has no coroutines.

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_get_result
func TestDummyBackendGetResult(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	result, err := b.Enqueue(context.Background(), noop, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	newResult, err := b.GetResult(context.Background(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSameResult(t, newResult, result)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_refresh_result
func TestDummyBackendRefreshResult(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	result, err := b.Enqueue(context.Background(), meaningOfLife, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	b.Results()[0].Status = tasks.StatusSuccessful

	djangotest.AssertEqual(t, result.Status, tasks.StatusReady)
	if err := result.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_get_missing_result
func TestDummyBackendGetMissingResult(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	_, err := b.GetResult(context.Background(), "123")
	var target *tasks.ResultDoesNotExistError
	djangotest.AssertEqual(t, errors.As(err, &target), true)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_enqueue_logs
func TestDummyBackendEnqueueLogs(t *testing.T) {
	setUpDummyBackendTestCase(t)
	logs := captureLogs(t, slog.LevelDebug)
	result := mustEnqueue(t, noop, nil, nil)

	lines := logLines(logs)
	djangotest.AssertEqual(t, len(lines), 1)
	djangotest.AssertEqual(t, strings.Contains(lines[0], "enqueued"), true)
	djangotest.AssertEqual(t, strings.Contains(lines[0], result.ID), true)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_errors
func TestDummyBackendErrors(t *testing.T) {
	setUpDummyBackendTestCase(t)
	result := mustEnqueue(t, noop, nil, nil)
	djangotest.AssertEqual(t, result.Errors, []tasks.Error{})
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_check
func TestDummyBackendCheck(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	djangotest.AssertEqual(t, len(b.Check()), 0)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_takes_context
func TestDummyBackendTakesContext(t *testing.T) {
	setUpDummyBackendTestCase(t)
	result := mustEnqueue(t, getTaskIDT, nil, nil)
	djangotest.AssertEqual(t, result.Status, tasks.StatusReady)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_clear
func TestDummyBackendClear(t *testing.T) {
	b := setUpDummyBackendTestCase(t)
	result := mustEnqueue(t, noop, nil, nil)

	if _, err := b.GetResult(context.Background(), result.ID); err != nil {
		t.Fatal(err)
	}

	b.Clear()

	_, err := b.GetResult(context.Background(), result.ID)
	assertErrorMessage[*tasks.ResultDoesNotExistError](t, err, result.ID)
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTestCase.test_validate_on_enqueue
func TestDummyBackendValidateOnEnqueue(t *testing.T) {
	setUpDummyBackendTestCase(t)
	taskWithCustomQueueName := mustUsing(t, noop, tasks.WithQueueName("unknown_queue"))

	configure(t, map[string]tasks.BackendConfig{
		"default": {Backend: "django.tasks.backends.dummy.DummyBackend", Queues: []string{"queue-1"}},
	})
	_, err := taskWithCustomQueueName.Enqueue(context.Background(), nil, nil)
	assertErrorMessage[*tasks.InvalidTaskError](t, err, "Queue 'unknown_queue' is not valid for backend")
}

// Ported from Django: tests/tasks/test_dummy_backend.py::DummyBackendTransactionTestCase.test_doesnt_wait_until_transaction_commit_by_default
func TestDummyBackendDoesntWaitUntilTransactionCommitByDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		configure(t, map[string]tasks.BackendConfig{
			"default": {Backend: "django.tasks.backends.dummy.DummyBackend"},
		})
		b := defaultBackend[*tasks.DummyBackend](t)
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			result, err := noop.Enqueue(ctx, nil, nil)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, result.EnqueuedAt.IsZero(), false)
			djangotest.AssertEqual(t, len(b.Results()), 1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(b.Results()), 1)
	})
}
