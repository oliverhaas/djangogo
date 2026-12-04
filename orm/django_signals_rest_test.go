package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/signals/tests.py::SignalTests.test_decorators
// Go: the @receiver decorator is the call of OnPreSave. A handler is
// connected for its Go type, so both handlers have the sender Person, where
// Django connects the first one for all senders.
func TestSignalsDecorators(t *testing.T) {
	eachSignals(t, func(t *testing.T, ctx context.Context, db *orm.DB) {
		var data []*sgPerson
		decoratedHandler := func(_ context.Context, obj *sgPerson) error {
			data = append(data, obj)
			return nil
		}
		decoratedHandlerWithSenderArg := func(_ context.Context, obj *sgPerson) error {
			data = append(data, obj)
			return nil
		}
		defer orm.OnPreSave(decoratedHandler)()
		defer orm.OnPreSave(decoratedHandlerWithSenderArg)()

		p1 := sgCreate(ctx, t, db, &sgPerson{FirstName: "John", LastName: "Smith"})
		djangotest.AssertEqual(t, data, []*sgPerson{p1, p1})
	})
}
