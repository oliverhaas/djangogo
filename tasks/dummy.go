package tasks

import (
	"context"
	"sync"

	"github.com/oliverhaas/djangogo/timezone"
)

// DummyBackend keeps the results of the enqueued tasks and runs nothing
// (Django's DummyBackend), for tests. Its results live in the process, so
// Features.SupportsGetResult is false.
type DummyBackend struct {
	BaseBackend
	mu      sync.Mutex
	results []*Result
}

// NewDummyBackend returns the dummy backend with that alias and settings.
func NewDummyBackend(alias string, cfg BackendConfig) *DummyBackend {
	return &DummyBackend{BaseBackend: NewBaseBackend(alias, cfg, Features{SupportsDefer: true, SupportsPriority: true})}
}

// Enqueue validates t, stores a ready result of it and returns a copy of
// that result.
func (b *DummyBackend) Enqueue(ctx context.Context, t Task, args []any, kwargs map[string]any) (*Result, error) {
	if err := b.ValidateTask(t); err != nil {
		return nil, err
	}
	r, err := NewResult(t, b.Alias(), args, kwargs)
	if err != nil {
		return nil, err
	}
	r.EnqueuedAt = timezone.Now()
	b.mu.Lock()
	b.results = append(b.results, r)
	b.mu.Unlock()
	if err := TaskEnqueued.Send(ctx, Event{Backend: b, Result: r}); err != nil {
		return nil, err
	}
	// Return a copy, so the caller cannot change the stored result.
	return r.clone(), nil
}

// GetResult returns the stored result with that id.
func (b *DummyBackend) GetResult(_ context.Context, id string) (*Result, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range b.results {
		if r.ID == id {
			return r, nil
		}
	}
	return nil, &ResultDoesNotExistError{ID: id}
}

// Results returns the stored results, oldest first. They are the stored
// values: a test changes one to simulate a worker.
func (b *DummyBackend) Results() []*Result {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*Result{}, b.results...)
}

// Clear removes the stored results.
func (b *DummyBackend) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.results = nil
}
