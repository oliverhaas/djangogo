// Package tasks runs work outside the request-response cycle (Django's
// django.tasks). A task wraps a function declared at the top level of a
// package; a backend enqueues it and keeps its Result:
//
//	func sendWelcomeEmail(ctx context.Context, args []any, kwargs map[string]any) (any, error) {
//		_, err := mail.SendMail("Welcome", "Hello", "", []string{args[0].(string)})
//		return nil, err
//	}
//
//	var SendWelcome = tasks.Must(tasks.New(sendWelcomeEmail))
//
//	result, err := SendWelcome.Enqueue(ctx, []any{"user@example.com"}, nil)
//
// Settings.Tasks configures the backends by alias. Without it, the "default"
// alias runs each task at once, in Enqueue ("immediate"). The "dummy" backend
// keeps the results and runs nothing, for tests. A backend that queues tasks
// for workers embeds BaseBackend and registers with RegisterBackend.
//
// Arguments, keyword arguments and return values must be JSON values: nil,
// bool, strings, numbers, and slices and maps of them. Enqueue converts named
// types to their basic types and rejects other types, such as structs and
// time.Time, with an "Unsupported type" error.
package tasks

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The defaults of a task, as in django.tasks.
const (
	// DefaultBackendAlias is the alias of the backend a task uses unless
	// WithBackend names another (DEFAULT_TASK_BACKEND_ALIAS).
	DefaultBackendAlias = "default"
	// DefaultQueueName is the queue of a task unless WithQueueName names
	// another (DEFAULT_TASK_QUEUE_NAME).
	DefaultQueueName = "default"
	// DefaultPriority is the priority of a task unless WithPriority sets
	// another (DEFAULT_TASK_PRIORITY).
	DefaultPriority = 0
	// MinPriority and MaxPriority bound the priority of a task
	// (TASK_MIN_PRIORITY and TASK_MAX_PRIORITY).
	MinPriority = -100
	MaxPriority = 100
)

// Status is the state of a Result (Django's TaskResultStatus).
type Status string

// The states of a Result.
const (
	// StatusReady marks a task that is enqueued, or ready to run again.
	StatusReady Status = "READY"
	// StatusRunning marks a task that runs.
	StatusRunning Status = "RUNNING"
	// StatusFailed marks a task that returned an error or panicked, or that
	// could not start.
	StatusFailed Status = "FAILED"
	// StatusSuccessful marks a task that finished without an error.
	StatusSuccessful Status = "SUCCESSFUL"
)

// Label returns the human-readable name of the status.
func (s Status) Label() string {
	switch s {
	case StatusReady:
		return "Ready"
	case StatusRunning:
		return "Running"
	case StatusFailed:
		return "Failed"
	case StatusSuccessful:
		return "Successful"
	}
	return string(s)
}

// Func is the function of a task. It gets the arguments and keyword arguments
// of Enqueue, and returns the return value of the Result. While a backend
// runs the task, FromContext(ctx) returns the task context.
type Func func(ctx context.Context, args []any, kwargs map[string]any) (any, error)

// Task is a function with the options that say where and when it runs
// (Django's Task). A Task is a value: Using returns a changed copy.
type Task struct {
	fn        Func
	path      string
	priority  int
	queueName string
	backend   string
	runAfter  time.Time
}

// Option sets an option of a Task, for New and Task.Using.
type Option func(*Task)

// WithPriority sets the priority, between MinPriority and MaxPriority. A
// backend that supports priorities runs a task of a higher priority first.
func WithPriority(priority int) Option { return func(t *Task) { t.priority = priority } }

// WithQueueName sets the queue of the task.
func WithQueueName(name string) Option { return func(t *Task) { t.queueName = name } }

// WithRunAfter sets the earliest time at which the task runs. Only a backend
// that supports deferred tasks accepts it.
func WithRunAfter(at time.Time) Option { return func(t *Task) { t.runAfter = at } }

// WithBackend sets the alias of the backend that enqueues the task.
func WithBackend(alias string) Option { return func(t *Task) { t.backend = alias } }

// registry maps the module path of each task function to the first Task
// made from it, for Lookup.
var registry = struct {
	sync.RWMutex
	m map[string]Task
}{m: map[string]Task{}}

// New makes a task of fn (Django's task decorator). fn must be a function
// declared at the top level of a package, because a backend that runs tasks
// in another process finds the function by its path with Lookup.
//
// New checks the function and the priority. Using and Enqueue check the task
// against its backend: a package variable is made before the application
// applies the settings, so the backend is not known yet.
func New(fn Func, opts ...Option) (Task, error) {
	t := Task{fn: fn, priority: DefaultPriority, queueName: DefaultQueueName, backend: DefaultBackendAlias}
	for _, opt := range opts {
		opt(&t)
	}
	t.path = modulePath(fn)
	if err := validateFunc(t); err != nil {
		return Task{}, err
	}
	if err := validatePriority(t.priority); err != nil {
		return Task{}, err
	}
	registry.Lock()
	if _, ok := registry.m[t.path]; !ok {
		registry.m[t.path] = t
	}
	registry.Unlock()
	return t, nil
}

// Must returns t, and panics when err is not nil. It wraps New in the
// declaration of a package variable.
func Must(t Task, err error) Task {
	if err != nil {
		panic(err)
	}
	return t
}

// Lookup returns the first task made from the function with that module
// path (Django's import_string of Task.module_path). A worker of a backend
// that stores tasks uses it to find the function again.
func Lookup(modulePath string) (Task, bool) {
	registry.RLock()
	defer registry.RUnlock()
	t, ok := registry.m[modulePath]
	return t, ok
}

// modulePath returns the runtime name of fn, such as
// "example.com/shop/orders.sendInvoice", or "" for a nil function.
func modulePath(fn Func) string {
	if fn == nil {
		return ""
	}
	f := runtime.FuncForPC(reflect.ValueOf(fn).Pointer())
	if f == nil {
		return ""
	}
	return f.Name()
}

// isTopLevel reports whether the runtime name path names a function declared
// at the top level of a package. A closure, a method value or an
// instantiated generic function has a longer name.
func isTopLevel(path string) bool {
	if path == "" || strings.Contains(path, "[") {
		return false
	}
	last := path[strings.LastIndexByte(path, '/')+1:]
	pkg, name, ok := strings.Cut(last, ".")
	return ok && pkg != "" && name != "" && !strings.ContainsAny(name, ".()")
}

// Name returns the name of the function, without its package.
func (t Task) Name() string {
	return t.path[strings.LastIndexByte(t.path, '.')+1:]
}

// ModulePath returns the import path and the name of the function, such as
// "example.com/shop/orders.sendInvoice".
func (t Task) ModulePath() string { return t.path }

// Func returns the function of the task.
func (t Task) Func() Func { return t.fn }

// Priority returns the priority of the task.
func (t Task) Priority() int { return t.priority }

// QueueName returns the queue of the task.
func (t Task) QueueName() string { return t.queueName }

// Backend returns the alias of the backend of the task.
func (t Task) Backend() string { return t.backend }

// RunAfter returns the earliest time at which the task runs; the zero time
// means as soon as possible.
func (t Task) RunAfter() time.Time { return t.runAfter }

// Equal reports whether t and other run the same function with the same
// options.
func (t Task) Equal(other Task) bool {
	return t.path == other.path && t.priority == other.priority && t.queueName == other.queueName &&
		t.backend == other.backend && t.runAfter.Equal(other.runAfter)
}

// Using returns a copy of the task with the options applied, checked against
// its backend (Django's Task.using).
func (t Task) Using(opts ...Option) (Task, error) {
	for _, opt := range opts {
		opt(&t)
	}
	b, err := t.GetBackend()
	if err != nil {
		return Task{}, err
	}
	if err := b.ValidateTask(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// GetBackend returns the backend of the task.
func (t Task) GetBackend() (Backend, error) { return Get(t.backend) }

// Enqueue queues the task with the arguments and keyword arguments, and
// returns its Result. The immediate backend runs the task before it returns.
func (t Task) Enqueue(ctx context.Context, args []any, kwargs map[string]any) (*Result, error) {
	b, err := t.GetBackend()
	if err != nil {
		return nil, err
	}
	return b.Enqueue(ctx, t, args, kwargs)
}

// GetResult returns the result with that id from the backend of the task. It
// fails with a *ResultDoesNotExistError when there is none, and with a
// *ResultMismatchError when the result belongs to another task.
func (t Task) GetResult(ctx context.Context, id string) (*Result, error) {
	b, err := t.GetBackend()
	if err != nil {
		return nil, err
	}
	r, err := b.GetResult(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Task.path != t.path {
		return nil, &ResultMismatchError{Msg: "Task does not match (received '" + r.Task.path + "')"}
	}
	return r, nil
}

// Call runs the function of the task in the calling goroutine, without a
// backend and without a Result.
func (t Task) Call(ctx context.Context, args []any, kwargs map[string]any) (any, error) {
	return t.fn(ctx, args, kwargs)
}

// Context is what a running task learns about itself (Django's TaskContext).
type Context struct {
	// Result is the result of the run.
	Result *Result
}

// Attempt returns the number of the attempt, 1 for the first run.
func (c Context) Attempt() int { return c.Result.Attempts() }

// contextKey keys the task context in a context.Context.
type contextKey struct{}

// WithContext returns ctx carrying the task context of r. A backend calls the
// function of a task with it.
func WithContext(ctx context.Context, r *Result) context.Context {
	return context.WithValue(ctx, contextKey{}, Context{Result: r})
}

// FromContext returns the task context of the task that runs with ctx. ok is
// false outside a run, as in Task.Call.
func FromContext(ctx context.Context) (c Context, ok bool) {
	c, ok = ctx.Value(contextKey{}).(Context)
	return c, ok
}
