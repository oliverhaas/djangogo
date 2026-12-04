package dispatch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/dispatch"
	"github.com/oliverhaas/djangogo/djangotest"
)

// No Go counterpart: tests/dispatch/tests.py::DispatcherTests.test_cannot_connect_no_kwargs,
// tests/dispatch/tests.py::DispatcherTests.test_cannot_connect_non_callable:
// a Receiver is a typed Go func, and the compiler checks its arguments.
//
// No Go counterpart: tests/dispatch/tests.py::DispatcherTests.test_send_different_no_sender,
// tests/dispatch/tests.py::DispatcherTests.test_unweakrefable_sender:
// a Signal has no senders; a program that wants one signal per sender
// declares one Signal value for each.
//
// No Go counterpart: tests/dispatch/tests.py::DispatcherTests.test_garbage_collected_receiver,
// tests/dispatch/tests.py::DispatcherTests.test_garbage_collected_sender,
// tests/dispatch/tests.py::DispatcherTests.test_cached_garbaged_collected:
// a Signal holds its receivers with strong references; the disconnect
// function that Connect returns removes one.
//
// No Go counterpart: tests/dispatch/tests.py::DispatcherTests.test_multiple_registration:
// two funcs cannot be compared, so connecting one twice adds it twice.
// ConnectUID is the way to connect a receiver once (see TestUIDRegistration).

// record returns a receiver that appends its argument to got.
func record(got *[]string) dispatch.Receiver[string] {
	return func(_ context.Context, val string) error {
		*got = append(*got, val)
		return nil
	}
}

// assertClean checks that sig has no receiver left (assertTestIsClean).
func assertClean(t *testing.T, sig *dispatch.Signal[string]) {
	t.Helper()
	djangotest.AssertEqual(t, sig.HasReceivers(), false)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send
// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_connected_no_sender
// Go: a Signal has no senders, so a receiver gets every send, as a receiver
// that Django connects without a sender does.
func TestSend(t *testing.T) {
	var sig dispatch.Signal[string]
	var got []string
	disconnect := sig.Connect(record(&got))
	djangotest.AssertEqual(t, sig.Send(context.Background(), "test"), nil)
	djangotest.AssertSequenceEqual(t, got, []string{"test"})
	disconnect()
	assertClean(t, &sig)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_no_receivers
func TestSendNoReceivers(t *testing.T) {
	var sig dispatch.Signal[string]
	djangotest.AssertEqual(t, sig.Send(context.Background(), "test"), nil)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_uid_registration
func TestUIDRegistration(t *testing.T) {
	var sig dispatch.Signal[string]
	var first, second []string
	sig.ConnectUID("uid", record(&first))
	sig.ConnectUID("uid", record(&second))
	must(t, sig.Send(context.Background(), "test"))
	djangotest.AssertSequenceEqual(t, first, []string{"test"})
	djangotest.AssertEqual(t, len(second), 0)
	djangotest.AssertEqual(t, sig.DisconnectUID("uid"), true)
	assertClean(t, &sig)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_robust_success
// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_robust_ignored_sender
// Go: a Signal has no senders, so a receiver gets every send, as a receiver
// that Django connects without a sender does.
func TestSendRobustSuccess(t *testing.T) {
	var sig dispatch.Signal[string]
	var got []string
	disconnect := sig.Connect(record(&got))
	djangotest.AssertEqual(t, sig.SendRobust(context.Background(), "test"), nil)
	djangotest.AssertSequenceEqual(t, got, []string{"test"})
	disconnect()
	assertClean(t, &sig)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_robust_no_receivers
func TestSendRobustNoReceivers(t *testing.T) {
	var sig dispatch.Signal[string]
	djangotest.AssertEqual(t, sig.SendRobust(context.Background(), "test"), nil)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_send_robust_fail
//
// Django logs the error to the logger django.dispatch; SendRobust returns
// it, after the receivers that follow have run.
func TestSendRobustFail(t *testing.T) {
	var sig dispatch.Signal[string]
	errThis := errors.New("this")
	disconnectFails := sig.Connect(func(context.Context, string) error { return errThis })
	var got []string
	disconnectRecord := sig.Connect(record(&got))
	err := sig.SendRobust(context.Background(), "test")
	djangotest.AssertErrorIs(t, err, errThis)
	djangotest.AssertSequenceEqual(t, got, []string{"test"})
	disconnectFails()
	disconnectRecord()
	assertClean(t, &sig)
}

// No Django test exists: Send stops at the first error, as an exception
// stops Django's send.
func TestSendStopsAtFirstError(t *testing.T) {
	var sig dispatch.Signal[string]
	errThis := errors.New("this")
	sig.Connect(func(context.Context, string) error { return errThis })
	var got []string
	sig.Connect(record(&got))
	djangotest.AssertErrorIs(t, sig.Send(context.Background(), "test"), errThis)
	djangotest.AssertEqual(t, len(got), 0)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_disconnection
func TestDisconnection(t *testing.T) {
	var sig dispatch.Signal[string]
	var got []string
	disconnect1 := sig.Connect(record(&got))
	disconnect2 := sig.Connect(record(&got))
	disconnect3 := sig.Connect(record(&got))
	disconnect1()
	disconnect2()
	disconnect3()
	// A second call does nothing.
	disconnect1()
	assertClean(t, &sig)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_values_returned_by_disconnection
//
// The function that Connect returns reports nothing; DisconnectUID reports
// whether it removed a receiver.
func TestValuesReturnedByDisconnection(t *testing.T) {
	var sig dispatch.Signal[string]
	var got []string
	sig.ConnectUID("receiver_1", record(&got))
	djangotest.AssertEqual(t, sig.DisconnectUID("receiver_1"), true)
	djangotest.AssertEqual(t, sig.DisconnectUID("receiver_2"), false)
	assertClean(t, &sig)
}

// Ported from Django: tests/dispatch/tests.py::DispatcherTests.test_has_listeners
func TestHasListeners(t *testing.T) {
	var sig dispatch.Signal[string]
	djangotest.AssertEqual(t, sig.HasReceivers(), false)
	var got []string
	disconnect := sig.Connect(record(&got))
	djangotest.AssertEqual(t, sig.HasReceivers(), true)
	disconnect()
	djangotest.AssertEqual(t, sig.HasReceivers(), false)
}

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
