package tasks_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/tasks"
)

// The functions of tests/tasks/tasks.py, with their tasks.
//
// No Go counterpart: noop_task_from_bare_decorator, noop_task_async: New has
// no decorator forms, and Go has no coroutines. exit_task, hang and sleep_for
// serve the tests of worker backends, which Django does not have.

// noopTask returns nothing (noop_task).
func noopTask(context.Context, []any, map[string]any) (any, error) { return nil, nil }

// calculateMeaningOfLife returns 42 (calculate_meaning_of_life).
func calculateMeaningOfLife(context.Context, []any, map[string]any) (any, error) { return 42, nil }

// failingTaskError returns an error (failing_task_value_error).
func failingTaskError(context.Context, []any, map[string]any) (any, error) {
	return nil, errors.New("This Task failed due to an error")
}

// failingTaskPanic panics (failing_task_system_exit): a panic stands for an
// exception other than Exception.
func failingTaskPanic(context.Context, []any, map[string]any) (any, error) {
	panic("This Task failed due to a panic")
}

// complexException returns a wrapped error (complex_exception).
func complexException(context.Context, []any, map[string]any) (any, error) {
	return nil, fmt.Errorf("wrapped: %w", errors.New("This task failed"))
}

// complexReturnValue returns a value without a JSON form
// (complex_return_value).
func complexReturnValue(context.Context, []any, map[string]any) (any, error) {
	return func() bool { return true }, nil
}

// getTaskID returns the id of its own result (get_task_id).
func getTaskID(ctx context.Context, _ []any, _ map[string]any) (any, error) {
	c, ok := tasks.FromContext(ctx)
	if !ok {
		return nil, errors.New("no task context")
	}
	return c.Result.ID, nil
}

// checkContext checks that the task context carries the attempt of its first
// argument (test_context).
func checkContext(ctx context.Context, args []any, _ map[string]any) (any, error) {
	c, ok := tasks.FromContext(ctx)
	if !ok {
		return nil, errors.New("no task context")
	}
	if c.Attempt() != args[0] {
		return nil, fmt.Errorf("attempt %d, want %v", c.Attempt(), args[0])
	}
	return nil, nil
}

// The tasks of the functions above.
var (
	noop                = tasks.Must(tasks.New(noopTask))
	meaningOfLife       = tasks.Must(tasks.New(calculateMeaningOfLife))
	failingError        = tasks.Must(tasks.New(failingTaskError))
	failingPanic        = tasks.Must(tasks.New(failingTaskPanic))
	complexExceptionT   = tasks.Must(tasks.New(complexException))
	complexReturnValueT = tasks.Must(tasks.New(complexReturnValue))
	getTaskIDT          = tasks.Must(tasks.New(getTaskID))
	checkContextT       = tasks.Must(tasks.New(checkContext))
)

// configure replaces the task backends for the test.
func configure(t *testing.T, cfg map[string]tasks.BackendConfig) {
	t.Helper()
	t.Cleanup(tasks.Configure(cfg))
}

// defaultBackend returns the default backend as a B.
func defaultBackend[B tasks.Backend](t *testing.T) B {
	t.Helper()
	b, err := tasks.Default()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := b.(B)
	if !ok {
		t.Fatalf("default backend is a %T", b)
	}
	return typed
}

// mustEnqueue enqueues task and fails the test on an error.
func mustEnqueue(t *testing.T, task tasks.Task, args []any, kwargs map[string]any) *tasks.Result {
	t.Helper()
	r, err := task.Enqueue(context.Background(), args, kwargs)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// mustUsing applies opts to task and fails the test on an error.
func mustUsing(t *testing.T, task tasks.Task, opts ...tasks.Option) tasks.Task {
	t.Helper()
	got, err := task.Using(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// assertTaskEqual fails the test unless got and want are the same task with
// the same options.
func assertTaskEqual(t *testing.T, got, want tasks.Task) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("task %s is not %s", got.ModulePath(), want.ModulePath())
	}
}

// assertSameResult fails the test unless got and want hold the same state.
func assertSameResult(t *testing.T, got, want *tasks.Result) {
	t.Helper()
	assertTaskEqual(t, got.Task, want.Task)
	g, w := *got, *want
	g.Task, w.Task = tasks.Task{}, tasks.Task{}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("result %+v, want %+v", g, w)
	}
}

// assertErrorMessage fails the test unless err is an E whose message
// contains msg.
func assertErrorMessage[E error](t *testing.T, err error, msg string) {
	t.Helper()
	var target E
	if !errors.As(err, &target) {
		t.Fatalf("error %v (%T) is not a %T", err, err, target)
	}
	if !strings.Contains(err.Error(), msg) {
		t.Fatalf("error %q does not contain %q", err.Error(), msg)
	}
}

// captureLogs sends the log records of level and above to the returned
// buffer, one line each, for the rest of the test.
func captureLogs(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// logLines returns the lines of a log buffer.
func logLines(buf *bytes.Buffer) []string {
	out := strings.TrimSuffix(buf.String(), "\n")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}
