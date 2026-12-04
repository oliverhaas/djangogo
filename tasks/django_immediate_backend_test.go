package tasks_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/tasks"
)

// setUpImmediateBackendTestCase applies the settings of
// tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase and returns
// the default backend.
func setUpImmediateBackendTestCase(t *testing.T) *tasks.ImmediateBackend {
	t.Helper()
	configure(t, map[string]tasks.BackendConfig{
		"default": {Backend: "django.tasks.backends.immediate.ImmediateBackend", Queues: []string{}},
	})
	return defaultBackend[*tasks.ImmediateBackend](t)
}

// assertFinishedTimes checks the times of a finished result.
func assertFinishedTimes(t *testing.T, result *tasks.Result) {
	t.Helper()
	djangotest.AssertEqual(t, result.IsFinished(), true)
	djangotest.AssertEqual(t, result.StartedAt.IsZero(), false)
	djangotest.AssertEqual(t, result.LastAttemptedAt.IsZero(), false)
	djangotest.AssertEqual(t, result.FinishedAt.IsZero(), false)
	djangotest.AssertEqual(t, result.StartedAt.Before(result.EnqueuedAt), false)
	djangotest.AssertEqual(t, result.FinishedAt.Before(result.StartedAt), false)
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_using_correct_backend
func TestImmediateBackendUsingCorrectBackend(t *testing.T) {
	b := setUpImmediateBackendTestCase(t)
	djangotest.AssertEqual(t, b.Alias(), "default")
	djangotest.AssertEqual(t, b.Options(), map[string]any{})
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_enqueue_task
func TestImmediateBackendEnqueueTask(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	result := mustEnqueue(t, noop, []any{1}, map[string]any{"two": 3})

	djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
	assertFinishedTimes(t, result)
	value, err := result.ReturnValue()
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, nil)
	assertTaskEqual(t, result.Task, noop)
	djangotest.AssertEqual(t, result.Args, []any{1})
	djangotest.AssertEqual(t, result.Kwargs, map[string]any{"two": 3})
	djangotest.AssertEqual(t, result.Attempts(), 1)
}

// No Go counterpart: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_enqueue_task_async,
// tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_result_async and tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_validate_on_aenqueue: Go has no coroutines.

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_catches_exception
//
// Go: a returned error stands for ValueError, and a panic for SystemExit.
func TestImmediateBackendCatchesException(t *testing.T) {
	for _, tc := range []struct {
		task    tasks.Task
		typ     string
		message string
	}{
		{failingError, "*errors.errorString", "This Task failed due to an error"},
		{failingPanic, "string", "This Task failed due to a panic"},
	} {
		t.Run(tc.task.Name(), func(t *testing.T) {
			setUpImmediateBackendTestCase(t)
			logs := captureLogs(t, slog.LevelError)
			result := mustEnqueue(t, tc.task, nil, nil)

			lines := logLines(logs)
			djangotest.AssertEqual(t, len(lines), 1)
			djangotest.AssertEqual(t, strings.Contains(lines[0], tc.message), true)

			djangotest.AssertEqual(t, result.Status, tasks.StatusFailed)
			_, err := result.ReturnValue()
			djangotest.AssertEqual(t, err, tasks.ErrTaskFailed)
			assertFinishedTimes(t, result)
			djangotest.AssertEqual(t, result.Errors[0].Type, tc.typ)
			traceback := result.Errors[0].Traceback
			if !strings.HasSuffix(traceback, tc.typ+": "+tc.message+"\n") {
				t.Errorf("traceback %q", traceback)
			}
			assertTaskEqual(t, result.Task, tc.task)
			djangotest.AssertEqual(t, result.Args, []any{})
			djangotest.AssertEqual(t, result.Kwargs, map[string]any{})
		})
	}
}

// No Go counterpart: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_throws_keyboard_interrupt:
// Go has no KeyboardInterrupt; a signal stops the process.

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_complex_exception
//
// Go: a wrapped error stands for the nested ValueError.
func TestImmediateBackendComplexException(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	captureLogs(t, slog.LevelError)
	result := mustEnqueue(t, complexExceptionT, nil, nil)

	djangotest.AssertEqual(t, result.Status, tasks.StatusFailed)
	_, err := result.ReturnValue()
	djangotest.AssertEqual(t, err, tasks.ErrTaskFailed)
	assertFinishedTimes(t, result)
	djangotest.AssertEqual(t, result.Errors[0].Type, "*fmt.wrapError")
	djangotest.AssertEqual(t, strings.Contains(result.Errors[0].Traceback, "wrapped: This task failed"), true)
	assertTaskEqual(t, result.Task, complexExceptionT)
	djangotest.AssertEqual(t, result.Args, []any{})
	djangotest.AssertEqual(t, result.Kwargs, map[string]any{})
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_complex_return_value
func TestImmediateBackendComplexReturnValue(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	captureLogs(t, slog.LevelError)
	result := mustEnqueue(t, complexReturnValueT, nil, nil)

	djangotest.AssertEqual(t, result.Status, tasks.StatusFailed)
	assertFinishedTimes(t, result)
	djangotest.AssertEqual(t, strings.Contains(result.Errors[0].Traceback, "Unsupported type"), true)
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_result
func TestImmediateBackendResult(t *testing.T) {
	b := setUpImmediateBackendTestCase(t)
	result, err := b.Enqueue(context.Background(), meaningOfLife, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
	value, err := result.ReturnValue()
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, any(42))
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_cannot_get_result
func TestImmediateBackendCannotGetResult(t *testing.T) {
	b := setUpImmediateBackendTestCase(t)
	_, err := b.GetResult(context.Background(), "123")
	djangotest.AssertEqual(t, err, tasks.ErrGetResultNotSupported)
	djangotest.AssertEqual(t, err.Error(), "This backend does not support retrieving or refreshing results.")
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_cannot_refresh_result
func TestImmediateBackendCannotRefreshResult(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	result := mustEnqueue(t, meaningOfLife, nil, nil)
	djangotest.AssertEqual(t, result.Refresh(context.Background()), tasks.ErrGetResultNotSupported)
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_cannot_pass_run_after
//
// Go: Using validates against the backend, so it reports the error.
func TestImmediateBackendCannotPassRunAfter(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	_, err := failingError.Using(tasks.WithRunAfter(time.Now()))
	assertErrorMessage[*tasks.InvalidTaskError](t, err, "Backend does not support run_after.")
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_enqueue_logs
func TestImmediateBackendEnqueueLogs(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	logs := captureLogs(t, slog.LevelDebug)
	result := mustEnqueue(t, noop, nil, nil)

	lines := logLines(logs)
	djangotest.AssertEqual(t, len(lines), 3)
	for i, want := range []string{"enqueued", "state=RUNNING", "state=SUCCESSFUL"} {
		djangotest.AssertEqual(t, strings.Contains(lines[i], want), true)
		djangotest.AssertEqual(t, strings.Contains(lines[i], result.ID), true)
	}
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_failed_logs
func TestImmediateBackendFailedLogs(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	logs := captureLogs(t, slog.LevelDebug)
	result := mustEnqueue(t, failingError, nil, nil)

	lines := logLines(logs)
	djangotest.AssertEqual(t, len(lines), 3)
	djangotest.AssertEqual(t, strings.Contains(lines[1], "state=RUNNING"), true)
	djangotest.AssertEqual(t, strings.Contains(lines[1], result.ID), true)
	djangotest.AssertEqual(t, strings.Contains(lines[2], "state=FAILED"), true)
	djangotest.AssertEqual(t, strings.Contains(lines[2], result.ID), true)
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_successful_task_no_none_in_logs
//
// Go: "<nil>" stands for None, and a successful task logs no error.
func TestImmediateBackendSuccessfulTaskNoNoneInLogs(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	logs := captureLogs(t, slog.LevelDebug)
	result := mustEnqueue(t, noop, nil, nil)

	djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
	for _, line := range logLines(logs) {
		djangotest.AssertEqual(t, strings.Contains(line, "<nil>"), false)
		djangotest.AssertEqual(t, strings.Contains(line, "error="), false)
	}
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_takes_context
func TestImmediateBackendTakesContext(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	result := mustEnqueue(t, getTaskIDT, nil, nil)
	value, err := result.ReturnValue()
	djangotest.AssertEqual(t, err, nil)
	djangotest.AssertEqual(t, value, any(result.ID))
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_context
func TestImmediateBackendContext(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	result := mustEnqueue(t, checkContextT, []any{1}, nil)
	djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTestCase.test_validate_on_enqueue
func TestImmediateBackendValidateOnEnqueue(t *testing.T) {
	setUpImmediateBackendTestCase(t)
	taskWithCustomQueueName := mustUsing(t, noop, tasks.WithQueueName("unknown_queue"))

	configure(t, map[string]tasks.BackendConfig{
		"default": {Backend: "django.tasks.backends.immediate.ImmediateBackend", Queues: []string{"queue-1"}},
	})
	_, err := taskWithCustomQueueName.Enqueue(context.Background(), nil, nil)
	assertErrorMessage[*tasks.InvalidTaskError](t, err, "Queue 'unknown_queue' is not valid for backend")
}

// Ported from Django: tests/tasks/test_immediate_backend.py::ImmediateBackendTransactionTestCase.test_doesnt_wait_until_transaction_commit_by_default
func TestImmediateBackendDoesntWaitUntilTransactionCommitByDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		configure(t, map[string]tasks.BackendConfig{
			"default": {Backend: "django.tasks.backends.immediate.ImmediateBackend"},
		})
		var result *tasks.Result
		err := db.Atomic(context.Background(), func(ctx context.Context) error {
			var err error
			result, err = noop.Enqueue(ctx, nil, nil)
			if err != nil {
				return err
			}
			djangotest.AssertEqual(t, result.EnqueuedAt.IsZero(), false)
			djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, result.Status, tasks.StatusSuccessful)
	})
}
