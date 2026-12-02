package tasks

import (
	"context"
	"crypto/rand"

	"github.com/oliverhaas/djangogo/timezone"
)

// ImmediateBackend runs each task in Enqueue, in the calling goroutine
// (Django's ImmediateBackend). It is the default backend. It keeps no
// results, so GetResult and Result.Refresh fail.
type ImmediateBackend struct {
	BaseBackend
	workerID string
}

// NewImmediateBackend returns the immediate backend with that alias and
// settings.
func NewImmediateBackend(alias string, cfg BackendConfig) *ImmediateBackend {
	return &ImmediateBackend{
		BaseBackend: NewBaseBackend(alias, cfg, Features{SupportsPriority: true}),
		workerID:    rand.Text(),
	}
}

// Enqueue validates t, runs it with the arguments and keyword arguments, and
// returns the finished result. A task that returns an error or panics fails;
// its Result holds the Error. Enqueue itself fails only for an invalid task,
// arguments that are not JSON values, or an error of a signal receiver.
func (b *ImmediateBackend) Enqueue(ctx context.Context, t Task, args []any, kwargs map[string]any) (*Result, error) {
	if err := b.ValidateTask(t); err != nil {
		return nil, err
	}
	r, err := NewResult(t, b.Alias(), args, kwargs)
	if err != nil {
		return nil, err
	}
	if err := b.execute(ctx, r); err != nil {
		return nil, err
	}
	return r, nil
}

// execute runs the task of r and records the outcome in r, sending the
// signals of each step.
func (b *ImmediateBackend) execute(ctx context.Context, r *Result) error {
	r.EnqueuedAt = timezone.Now()
	if err := TaskEnqueued.Send(ctx, Event{Backend: b, Result: r}); err != nil {
		return err
	}
	start := timezone.Now()
	r.Status = StatusRunning
	r.StartedAt = start
	r.LastAttemptedAt = start
	r.WorkerIDs = append(r.WorkerIDs, b.workerID)
	if err := TaskStarted.Send(ctx, Event{Backend: b, Result: r}); err != nil {
		return err
	}
	value, failure := run(ctx, r)
	r.FinishedAt = timezone.Now()
	if failure != nil {
		r.Errors = append(r.Errors, *failure)
		r.Status = StatusFailed
	} else {
		r.returnValue = value
		r.Status = StatusSuccessful
	}
	return TaskFinished.Send(ctx, Event{Backend: b, Result: r})
}
