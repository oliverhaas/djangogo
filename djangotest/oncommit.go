package djangotest

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"runtime"

	"github.com/oliverhaas/djangogo/orm"
)

// OnCommitOption is an optional argument of CaptureOnCommitCallbacks.
type OnCommitOption func(*onCommitConfig)

// onCommitConfig collects the options of CaptureOnCommitCallbacks.
type onCommitConfig struct {
	execute bool
}

// Execute makes CaptureOnCommitCallbacks run the callbacks it captures,
// Django's execute=True.
func Execute() OnCommitOption {
	return func(c *onCommitConfig) { c.execute = true }
}

// CaptureOnCommitCallbacks runs fn and returns the callbacks that fn
// registers on db with OnCommit or OnCommitRobust, in the order of
// registration, Django's captureOnCommitCallbacks. A callback that the
// rollback of a nested Atomic block dropped is not returned.
//
// ctx must be inside a transaction of db. Django's TestCase runs every test in
// one; here the test opens it with db.Atomic and returns an error at the end,
// so that it rolls back. Outside a transaction OnCommit runs a callback at
// once and there is nothing to capture, so the helper stops the test.
//
// The callbacks stay registered, as in Django: they run if the transaction
// commits. With Execute they also run when fn returns, with ctx, so a
// callback that registers more callbacks gets them captured and run too. The
// error of a robust callback is logged with slog, as OnCommitRobust does. The
// error of another callback fails the test, and the callbacks after it do not
// run.
func CaptureOnCommitCallbacks(ctx context.Context, t TB, db *orm.DB, fn func(), opts ...OnCommitOption) []func(ctx context.Context) error {
	t.Helper()
	c := &onCommitConfig{}
	for _, opt := range opts {
		opt(c)
	}
	if !db.InAtomicBlock(ctx) {
		t.Fatalf("CaptureOnCommitCallbacks needs a context inside a transaction of database %q (see orm.DB.Atomic): outside one, OnCommit runs a callback at once.", db.Alias())
		return nil
	}
	start := len(db.PendingOnCommit(ctx))
	fn()
	var captured []func(ctx context.Context) error
	for {
		pending := db.PendingOnCommit(ctx)
		start = min(start, len(pending))
		for _, cb := range pending[start:] {
			captured = append(captured, cb.Func)
			if !c.execute {
				continue
			}
			err := cb.Func(ctx)
			if err == nil {
				continue
			}
			if !cb.Robust {
				t.Errorf("OnCommit callback %s returned an error: %v", funcName(cb.Func), err)
				return captured
			}
			slog.ErrorContext(ctx, fmt.Sprintf("Error calling %s in OnCommit() (%v).", funcName(cb.Func), err), "error", err)
		}
		// The callbacks that ran registered more: capture those in turn.
		if len(db.PendingOnCommit(ctx)) == len(pending) {
			return captured
		}
		start = len(pending)
	}
}

// funcName returns the name of fn as the runtime knows it, the counterpart of
// Python's __qualname__ in Django's messages.
func funcName(fn func(ctx context.Context) error) string {
	return runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
}
