// Package dispatch holds Signal, a list of receivers that code calls when an
// event happens (Django's django.dispatch).
//
// A signal carries one argument type. The auth package, for example, sends
// auth.UserLoggedIn with an auth.LoggedInEvent after each login:
//
//	disconnect := auth.UserLoggedIn.Connect(
//		func(ctx context.Context, ev auth.LoggedInEvent) error {
//			log.Printf("%s logged in", auth.GetUsername(ev.User))
//			return nil
//		})
//	defer disconnect()
//
// Django filters receivers by sender; here a receiver looks at the argument
// instead, such as the type of the user.
package dispatch

import (
	"context"
	"errors"
	"sync"
)

// Receiver handles the argument of a signal. Its error goes back to the
// code that sent the signal.
type Receiver[A any] func(ctx context.Context, arg A) error

// Signal calls its receivers with an argument of type A when code sends it
// (Django's Signal). The zero value is a signal without receivers. A Signal
// is safe for concurrent use and must not be copied after first use.
type Signal[A any] struct {
	mu        sync.RWMutex
	nextID    uint64
	receivers []receiver[A]
}

// receiver is one connected Receiver with the id that disconnects it and
// its dispatch UID, "" for none.
type receiver[A any] struct {
	id  uint64
	uid string
	fn  Receiver[A]
}

// Connect adds fn to the receivers and returns a function that removes it
// again (Django's connect and disconnect). Calling the function a second
// time does nothing.
func (s *Signal[A]) Connect(fn Receiver[A]) (disconnect func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := s.nextID
	s.receivers = append(s.receivers, receiver[A]{id: id, fn: fn})
	return func() { s.remove(func(r receiver[A]) bool { return r.id == id }) }
}

// ConnectUID adds fn under the dispatch UID uid. While a receiver with that
// UID is connected, ConnectUID with the same UID does nothing (Django's
// connect with dispatch_uid).
func (s *Signal[A]) ConnectUID(uid string, fn Receiver[A]) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.receivers {
		if r.uid == uid {
			return
		}
	}
	s.nextID++
	s.receivers = append(s.receivers, receiver[A]{id: s.nextID, uid: uid, fn: fn})
}

// DisconnectUID removes the receiver connected under the dispatch UID uid
// and reports whether there was one (Django's disconnect with
// dispatch_uid).
func (s *Signal[A]) DisconnectUID(uid string) bool {
	return s.remove(func(r receiver[A]) bool { return r.uid == uid })
}

// remove deletes the first receiver that match accepts and reports whether
// there was one.
func (s *Signal[A]) remove(match func(receiver[A]) bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.receivers {
		if match(r) {
			s.receivers = append(s.receivers[:i:i], s.receivers[i+1:]...)
			return true
		}
	}
	return false
}

// HasReceivers reports whether a receiver is connected (Django's
// has_listeners).
func (s *Signal[A]) HasReceivers() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.receivers) > 0
}

// snapshot returns the receivers as they are now, so that a receiver can
// connect and disconnect while the signal runs.
func (s *Signal[A]) snapshot() []receiver[A] {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]receiver[A](nil), s.receivers...)
}

// Send calls the receivers in the order of their connection and returns
// the first error, which skips the receivers after it (Django's send). A
// receiver that connects or disconnects during Send changes the next Send.
func (s *Signal[A]) Send(ctx context.Context, arg A) error {
	for _, r := range s.snapshot() {
		if err := r.fn(ctx, arg); err != nil {
			return err
		}
	}
	return nil
}

// SendRobust calls every receiver, also after an error, and returns the
// errors joined with errors.Join, nil when there is none (Django's
// send_robust).
func (s *Signal[A]) SendRobust(ctx context.Context, arg A) error {
	var errs []error
	for _, r := range s.snapshot() {
		if err := r.fn(ctx, arg); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
