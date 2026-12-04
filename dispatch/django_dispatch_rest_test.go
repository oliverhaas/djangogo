package dispatch_test

import (
	"context"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/djangotest"
)

// Ported from Django: tests/dispatch/tests.py::ReceiverTestCase.test_receiver_single_signal
// Go: the @receiver decorator is the call of Connect.
func TestReceiverSingleSignal(t *testing.T) {
	var aSignal dispatch.Signal[bool]
	state := false
	defer aSignal.Connect(func(_ context.Context, val bool) error {
		state = val
		return nil
	})()
	must(t, aSignal.Send(context.Background(), true))
	djangotest.AssertEqual(t, state, true)
}

// Ported from Django: tests/dispatch/tests.py::ReceiverTestCase.test_receiver_signal_list
// Go: the @receiver decorator with a list of signals is a call of Connect on
// each signal.
func TestReceiverSignalList(t *testing.T) {
	var aSignal, bSignal, cSignal dispatch.Signal[string]
	var state []string
	f := record(&state)
	for _, sig := range []*dispatch.Signal[string]{&aSignal, &bSignal, &cSignal} {
		t.Cleanup(sig.Connect(f))
	}
	ctx := context.Background()
	must(t, aSignal.Send(ctx, "a"))
	must(t, cSignal.Send(ctx, "c"))
	must(t, bSignal.Send(ctx, "b"))
	for _, want := range []string{"a", "b", "c"} {
		if !slices.Contains(state, want) {
			t.Errorf("state %v lacks %q", state, want)
		}
	}
}
