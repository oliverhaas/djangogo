package views

import (
	"context"
	"net/http"
	"sync"
)

// errorRecordKey is the context key of the record of TrackErrors.
type errorRecordKey struct{}

// errorRecord keeps the first error that ServeError got for a request.
type errorRecord struct {
	mu  sync.Mutex
	err error
}

// TrackErrors returns r with a record of the errors that ServeError gets for
// r and for the requests derived from it, and a function that returns the
// first of them, or nil. ATOMIC_REQUESTS reads it to roll back the
// transaction of a view that returned an error, as Django rolls back a view
// that raises.
func TrackErrors(r *http.Request) (*http.Request, func() error) {
	rec := &errorRecord{}
	return r.WithContext(context.WithValue(r.Context(), errorRecordKey{}, rec)), rec.first
}

// noteError records err for the TrackErrors of r, if there is one.
func noteError(r *http.Request, err error) {
	rec, ok := r.Context().Value(errorRecordKey{}).(*errorRecord)
	if !ok {
		return
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.err == nil {
		rec.err = err
	}
}

// first returns the first recorded error.
func (rec *errorRecord) first() error {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return rec.err
}
