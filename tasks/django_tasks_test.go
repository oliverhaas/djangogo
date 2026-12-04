package tasks_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/tasks"
)

// setUpTaskTestCase applies the settings of
// tests/tasks/test_tasks.py::TaskTestCase and returns the default backend,
// cleared as in its setUp.
func setUpTaskTestCase(t *testing.T) *tasks.DummyBackend {
	t.Helper()
	configure(t, map[string]tasks.BackendConfig{
		"default": {
			Backend: "django.tasks.backends.dummy.DummyBackend",
			Queues:  []string{"default", "queue_1"},
		},
		"immediate": {
			Backend: "django.tasks.backends.immediate.ImmediateBackend",
			Queues:  []string{},
		},
		"missing": {Backend: "does.not.exist"},
	})
	b := defaultBackend[*tasks.DummyBackend](t)
	b.Clear()
	return b
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_correct_backend
func TestTaskUsingCorrectBackend(t *testing.T) {
	b := setUpTaskTestCase(t)
	got, err := tasks.Get("default")
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, tasks.Backend(b))
}

// No Go counterpart: tests/tasks/test_tasks.py::TaskTestCase.test_task_decorator:
// New returns a Task, which the compiler checks.

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_enqueue_task
func TestTaskEnqueueTask(t *testing.T) {
	b := setUpTaskTestCase(t)
	result := mustEnqueue(t, noop, nil, nil)

	djangotest.AssertEqual(t, result.Status, tasks.StatusReady)
	assertTaskEqual(t, result.Task, noop)
	djangotest.AssertEqual(t, result.Args, []any{})
	djangotest.AssertEqual(t, result.Kwargs, map[string]any{})

	results := b.Results()
	djangotest.AssertEqual(t, len(results), 1)
	assertSameResult(t, results[0], result)
}

// No Go counterpart: tests/tasks/test_tasks.py::TaskTestCase.test_enqueue_task_async,
// tests/tasks/test_tasks.py::TaskTestCase.test_aenqueue_with_invalid_argument, tests/tasks/test_tasks.py::TaskTestCase.test_call_task_async,
// tests/tasks/test_tasks.py::TaskTestCase.test_call_async_task, tests/tasks/test_tasks.py::TaskTestCase.test_call_async_task_sync, tests/tasks/test_tasks.py::TaskTestCase.test_get_result_async and
// tests/tasks/test_tasks.py::TaskTestCase.test_get_incorrect_result_async: Go has no coroutines; a goroutine calls the
// synchronous methods.

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_enqueue_with_invalid_argument
func TestTaskEnqueueWithInvalidArgument(t *testing.T) {
	setUpTaskTestCase(t)
	_, err := noop.Enqueue(context.Background(), []any{time.Now()}, nil)
	if err == nil || !strings.Contains(err.Error(), "Unsupported type") {
		t.Fatalf("Enqueue error = %v; want Unsupported type", err)
	}
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_priority
func TestTaskUsingPriority(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.Priority(), 0)
	djangotest.AssertEqual(t, mustUsing(t, noop, tasks.WithPriority(1)).Priority(), 1)
	djangotest.AssertEqual(t, noop.Priority(), 0)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_queue_name
func TestTaskUsingQueueName(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.QueueName(), tasks.DefaultQueueName)
	djangotest.AssertEqual(t, mustUsing(t, noop, tasks.WithQueueName("queue_1")).QueueName(), "queue_1")
	djangotest.AssertEqual(t, noop.QueueName(), tasks.DefaultQueueName)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_run_after
func TestTaskUsingRunAfter(t *testing.T) {
	setUpTaskTestCase(t)
	now := time.Now()
	djangotest.AssertEqual(t, noop.RunAfter().IsZero(), true)
	djangotest.AssertEqual(t, mustUsing(t, noop, tasks.WithRunAfter(now)).RunAfter().Equal(now), true)
	djangotest.AssertEqual(t, noop.RunAfter().IsZero(), true)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_unknown_backend
func TestTaskUsingUnknownBackend(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.Backend(), "default")
	_, err := noop.Using(tasks.WithBackend("unknown"))
	assertErrorMessage[*tasks.InvalidTaskBackendError](t, err, "The connection 'unknown' doesn't exist.")
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_missing_backend
//
// Go: the error names the registered backends instead of the import error.
func TestTaskUsingMissingBackend(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.Backend(), "default")
	_, err := noop.Using(tasks.WithBackend("missing"))
	assertErrorMessage[*tasks.InvalidTaskBackendError](t, err,
		"Could not find backend 'does.not.exist': no task backend has that name; "+
			"the backends are custom, dummy, immediate.")
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_using_creates_new_instance
//
// Go: a Task is a value, so Using always returns a copy.
func TestTaskUsingCreatesNewInstance(t *testing.T) {
	setUpTaskTestCase(t)
	assertTaskEqual(t, mustUsing(t, noop), noop)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_chained_using
func TestTaskChainedUsing(t *testing.T) {
	setUpTaskTestCase(t)
	now := time.Now()

	runAfterTask := mustUsing(t, noop, tasks.WithRunAfter(now))
	djangotest.AssertEqual(t, runAfterTask.RunAfter().Equal(now), true)

	priorityTask := mustUsing(t, runAfterTask, tasks.WithPriority(10))
	djangotest.AssertEqual(t, priorityTask.Priority(), 10)
	djangotest.AssertEqual(t, priorityTask.RunAfter().Equal(now), true)

	djangotest.AssertEqual(t, runAfterTask.Priority(), 0)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_refresh_result
func TestTaskRefreshResult(t *testing.T) {
	setUpTaskTestCase(t)
	result := mustEnqueue(t, noop, nil, nil)
	original := *result
	if err := result.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertSameResult(t, result, &original)
}

// No Go counterpart: tests/tasks/test_tasks.py::TaskTestCase.test_naive_datetime:
// a time.Time always has a location.

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_invalid_priority
//
// Go: a priority is an int, so the case of 3.1 does not compile.
func TestTaskInvalidPriority(t *testing.T) {
	setUpTaskTestCase(t)
	for _, priority := range []int{-101, 101} {
		_, err := noop.Using(tasks.WithPriority(priority))
		assertErrorMessage[*tasks.InvalidTaskError](t, err, "priority must be a whole number between -100 and 100.")
	}
	for _, priority := range []int{100, -100, 0} {
		mustUsing(t, noop, tasks.WithPriority(priority))
	}
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_unknown_queue_name
func TestTaskUnknownQueueName(t *testing.T) {
	setUpTaskTestCase(t)
	_, err := noop.Using(tasks.WithQueueName("queue-2"))
	assertErrorMessage[*tasks.InvalidTaskError](t, err, "Queue 'queue-2' is not valid for backend.")
	// Validation is bypassed when the backend queues are an empty list.
	got := mustUsing(t, noop, tasks.WithQueueName("queue-2"), tasks.WithBackend("immediate"))
	djangotest.AssertEqual(t, got.QueueName(), "queue-2")
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_call_task
func TestTaskCallTask(t *testing.T) {
	setUpTaskTestCase(t)
	got, err := meaningOfLife.Call(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, got, any(42))
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_get_result
func TestTaskGetResult(t *testing.T) {
	b := setUpTaskTestCase(t)
	result, err := b.Enqueue(context.Background(), noop, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	newResult, err := noop.GetResult(context.Background(), result.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSameResult(t, newResult, result)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_get_missing_result
func TestTaskGetMissingResult(t *testing.T) {
	setUpTaskTestCase(t)
	_, err := noop.GetResult(context.Background(), "123")
	var target *tasks.ResultDoesNotExistError
	djangotest.AssertEqual(t, errors.As(err, &target), true)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_get_incorrect_result
//
// Go: calculateMeaningOfLife stands for noop_task_async.
func TestTaskGetIncorrectResult(t *testing.T) {
	b := setUpTaskTestCase(t)
	result, err := b.Enqueue(context.Background(), meaningOfLife, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = noop.GetResult(context.Background(), result.ID)
	assertErrorMessage[*tasks.ResultMismatchError](t, err,
		"Task does not match (received 'github.com/oliverhaas/djangogo/tasks_test.calculateMeaningOfLife')")
}

// invalidFunctionHolder has a method, which is not a top-level function.
type invalidFunctionHolder struct{}

// Run is a method that matches tasks.Func.
func (invalidFunctionHolder) Run(context.Context, []any, map[string]any) (any, error) {
	return nil, nil
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_invalid_function
//
// Go: a function literal stands for the builtin any, and a method value for
// the bound method.
func TestTaskInvalidFunction(t *testing.T) {
	setUpTaskTestCase(t)
	for _, fn := range []tasks.Func{
		func(context.Context, []any, map[string]any) (any, error) { return nil, nil },
		invalidFunctionHolder{}.Run,
		nil,
	} {
		_, err := tasks.New(fn)
		assertErrorMessage[*tasks.InvalidTaskError](t, err, "Task function must be defined at a module level.")
	}
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_get_backend
func TestTaskGetBackend(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.Backend(), "default")
	b, err := noop.GetBackend()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*tasks.DummyBackend); !ok {
		t.Fatalf("backend is a %T", b)
	}

	immediateTask := mustUsing(t, noop, tasks.WithBackend("immediate"))
	djangotest.AssertEqual(t, immediateTask.Backend(), "immediate")
	b, err = immediateTask.GetBackend()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*tasks.ImmediateBackend); !ok {
		t.Fatalf("backend is a %T", b)
	}
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_name
func TestTaskName(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.Name(), "noopTask")
	djangotest.AssertEqual(t, meaningOfLife.Name(), "calculateMeaningOfLife")
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_module_path
//
// Go: Lookup stands for import_string.
func TestTaskModulePath(t *testing.T) {
	setUpTaskTestCase(t)
	djangotest.AssertEqual(t, noop.ModulePath(), "github.com/oliverhaas/djangogo/tasks_test.noopTask")
	got, ok := tasks.Lookup(noop.ModulePath())
	djangotest.AssertEqual(t, ok, true)
	assertTaskEqual(t, got, noop)
}

// Ported from Django: tests/tasks/test_tasks.py::TaskTestCase.test_no_backends
func TestTaskNoBackends(t *testing.T) {
	setUpTaskTestCase(t)
	configure(t, map[string]tasks.BackendConfig{})
	_, err := noop.Enqueue(context.Background(), nil, nil)
	assertErrorMessage[*tasks.InvalidTaskBackendError](t, err, "The connection 'default' doesn't exist.")
}

// No Go counterpart: tests/tasks/test_tasks.py::TaskTestCase.test_task_error_invalid_exception
// and tests/tasks/test_tasks.py::TaskTestCase.test_task_error_unknown_module: TaskError.exception_class imports the
// class of the exception by its path. Error.Type names the Go type, and Go
// cannot find a type by its name.

// No Go counterpart: tests/tasks/test_tasks.py::TaskTestCase.test_takes_context_without_taking_context:
// every task function gets the context.Context, from which FromContext returns
// the task context.
