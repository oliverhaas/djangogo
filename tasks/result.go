package tasks

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/oliverhaas/djangogo/internal/pyjson"
)

// ErrTaskFailed is the error of Result.ReturnValue for a failed task.
var ErrTaskFailed = errors.New("Task failed") //nolint:staticcheck // Django's message

// ErrNotFinished is the error of Result.ReturnValue for a task that has not
// finished.
var ErrNotFinished = errors.New("Task has not finished yet") //nolint:staticcheck // Django's message

// Error is an error that a run of a task returned or panicked with (Django's
// TaskError).
type Error struct {
	// Type is the Go type of the error or of the panic value, such as
	// "*errors.errorString".
	Type string
	// Traceback describes the error. It ends with the line
	// "<Type>: <message>"; for a panic, the stack of the goroutine comes
	// first.
	Traceback string
}

// errorOf returns the Error of an error that a task function returned.
func errorOf(err error) Error {
	typ := fmt.Sprintf("%T", err)
	return Error{Type: typ, Traceback: typ + ": " + err.Error() + "\n"}
}

// panicErrorOf returns the Error of a panic value, with the stack of the
// goroutine that panicked.
func panicErrorOf(p any, stack []byte) Error {
	typ := fmt.Sprintf("%T", p)
	return Error{Type: typ, Traceback: string(stack) + "\n" + typ + ": " + fmt.Sprint(p) + "\n"}
}

// Result is the state of one enqueued run of a task (Django's TaskResult). A
// backend fills it in; Refresh reloads it from a backend that keeps results.
type Result struct {
	// Task is the task that was enqueued.
	Task Task
	// ID identifies the result in its backend.
	ID string
	// Status is the state of the run.
	Status Status
	// EnqueuedAt, StartedAt and FinishedAt are the times at which the task
	// was enqueued, started and finished; the zero time means not yet.
	EnqueuedAt time.Time
	StartedAt  time.Time
	FinishedAt time.Time
	// LastAttemptedAt is the time of the last attempt to run the task.
	LastAttemptedAt time.Time
	// Args and Kwargs are the arguments and keyword arguments, as JSON
	// values.
	Args   []any
	Kwargs map[string]any
	// Backend is the alias of the backend that enqueued the task.
	Backend string
	// Errors lists the errors of the failed runs.
	Errors []Error
	// WorkerIDs lists the workers that ran the task, one entry per attempt.
	WorkerIDs []string

	returnValue any
}

// NewResult returns a ready result of t with a new id, for a backend that
// enqueues t. The arguments must be JSON values.
func NewResult(t Task, backend string, args []any, kwargs map[string]any) (*Result, error) {
	nargs, err := pyjson.Normalize(args)
	if err != nil {
		return nil, err
	}
	nkwargs, err := pyjson.Normalize(kwargs)
	if err != nil {
		return nil, err
	}
	r := &Result{
		Task: t, ID: rand.Text(), Status: StatusReady, Backend: backend,
		Args: []any{}, Kwargs: map[string]any{}, Errors: []Error{}, WorkerIDs: []string{},
	}
	if nargs != nil {
		r.Args = nargs.([]any)
	}
	if nkwargs != nil {
		r.Kwargs = nkwargs.(map[string]any)
	}
	return r, nil
}

// ReturnValue returns the return value of a successful run. It fails with
// ErrTaskFailed after a failed run and with ErrNotFinished before the run
// finished, so a task that returns nil is told apart.
func (r *Result) ReturnValue() (any, error) {
	switch r.Status {
	case StatusSuccessful:
		return r.returnValue, nil
	case StatusFailed:
		return nil, ErrTaskFailed
	}
	return nil, ErrNotFinished
}

// SetReturnValue stores the return value of a successful run, which must be
// a JSON value. A backend that runs tasks calls it.
func (r *Result) SetReturnValue(v any) error {
	n, err := pyjson.Normalize(v)
	if err != nil {
		return err
	}
	r.returnValue = n
	return nil
}

// IsFinished reports whether the run failed or succeeded.
func (r *Result) IsFinished() bool {
	return r.Status == StatusFailed || r.Status == StatusSuccessful
}

// Attempts returns the number of times a worker ran the task.
func (r *Result) Attempts() int { return len(r.WorkerIDs) }

// Refresh reloads the state of the run from the backend. It fails for a
// backend that does not keep results.
func (r *Result) Refresh(ctx context.Context) error {
	b, err := r.Task.GetBackend()
	if err != nil {
		return err
	}
	fresh, err := b.GetResult(ctx, r.ID)
	if err != nil {
		return err
	}
	r.Errors = fresh.Errors
	r.returnValue = fresh.returnValue
	r.FinishedAt = fresh.FinishedAt
	r.StartedAt = fresh.StartedAt
	r.LastAttemptedAt = fresh.LastAttemptedAt
	r.Status = fresh.Status
	r.EnqueuedAt = fresh.EnqueuedAt
	r.WorkerIDs = fresh.WorkerIDs
	return nil
}

// clone returns a deep copy of r, which shares no slice or map with it.
func (r *Result) clone() *Result {
	c := *r
	c.Args = pyjson.Clone(r.Args).([]any)
	c.Kwargs = pyjson.Clone(r.Kwargs).(map[string]any)
	c.returnValue = pyjson.Clone(r.returnValue)
	c.Errors = append([]Error{}, r.Errors...)
	c.WorkerIDs = append([]string{}, r.WorkerIDs...)
	return &c
}

// run calls the function of the task of r with the task context. It returns
// the normalized return value, or the Error of a returned error, a panic or a
// return value that is not a JSON value.
func run(ctx context.Context, r *Result) (value any, failure *Error) {
	defer func() {
		if p := recover(); p != nil {
			e := panicErrorOf(p, debug.Stack())
			value, failure = nil, &e
		}
	}()
	v, err := r.Task.fn(WithContext(ctx, r), r.Args, r.Kwargs)
	if err == nil {
		v, err = pyjson.Normalize(v)
	}
	if err != nil {
		e := errorOf(err)
		return nil, &e
	}
	return v, nil
}
