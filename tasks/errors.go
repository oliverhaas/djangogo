package tasks

import (
	"errors"

	"github.com/oliverhaas/djangogo/conf"
)

// ErrGetResultNotSupported is the error of GetResult and Result.Refresh for a
// backend that keeps no results.
var ErrGetResultNotSupported = errors.New("This backend does not support retrieving or refreshing results.") //nolint:revive,staticcheck // Django's message

// InvalidTaskError reports a task that its backend cannot run (Django's
// InvalidTask).
type InvalidTaskError struct {
	// Msg is the error text.
	Msg string
}

// Error returns the message.
func (e *InvalidTaskError) Error() string { return e.Msg }

// InvalidTaskBackendError reports a backend alias that is not configured, or
// a backend that cannot be built (Django's InvalidTaskBackend). It unwraps to
// a *conf.ImproperlyConfigured.
type InvalidTaskBackendError struct {
	// Msg is the error text.
	Msg string
}

// Error returns the message.
func (e *InvalidTaskBackendError) Error() string { return e.Msg }

// Unwrap returns the error as a *conf.ImproperlyConfigured.
func (e *InvalidTaskBackendError) Unwrap() error { return &conf.ImproperlyConfigured{Msg: e.Msg} }

// ResultDoesNotExistError reports a result id that the backend does not know
// (Django's TaskResultDoesNotExist).
type ResultDoesNotExistError struct {
	// ID is the id of the result.
	ID string
}

// Error returns the id.
func (e *ResultDoesNotExistError) Error() string { return e.ID }

// ResultMismatchError reports a result that belongs to another task (Django's
// TaskResultMismatch).
type ResultMismatchError struct {
	// Msg is the error text.
	Msg string
}

// Error returns the message.
func (e *ResultMismatchError) Error() string { return e.Msg }
