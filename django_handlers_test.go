package djangogo

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
)

// The tests in this file are ports from Django's tests/handlers/tests.py.

// newTransactionApp builds an application with the views of Django's
// handlers/views.py that tell whether they run in a transaction, Django's
// connection.in_atomic_block. Go spells the boolean "true" and "false".
func newTransactionApp(t *testing.T, atomicRequests bool) *Application {
	t.Helper()
	db := memoryDB(t)
	db.AtomicRequests = atomicRequests
	var app *Application
	inTransaction := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, app.DB.InAtomicBlock(r.Context()))
	})
	app = newWiredApp(t, conf.Settings{Database: db, AllowedHosts: []string{djangotest.DefaultHost}}, routeApp{[]urls.Route{
		urls.Path("in_transaction/", inTransaction, "in_transaction"),
		urls.Path("not_in_transaction/", orm.NonAtomicRequests(inTransaction), "not_in_transaction"),
		// Go: using=None is the default alias, which NonAtomicRequests also
		// takes without an alias.
		urls.Path("not_in_transaction_using_none/",
			orm.NonAtomicRequests(inTransaction, orm.DefaultAlias), "not_in_transaction_using_none"),
		urls.Path("not_in_transaction_using_text/",
			orm.NonAtomicRequests(inTransaction, "incorrect"), "not_in_transaction_using_text"),
	}})
	return app
}

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_no_transaction
func TestNoTransaction(t *testing.T) {
	app := newTransactionApp(t, false)
	resp := djangotest.NewClient(t, app.Handler).Get("/in_transaction/")
	djangotest.AssertContains(t, resp, "false")
}

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_auto_transaction
func TestAutoTransaction(t *testing.T) {
	app := newTransactionApp(t, true)
	resp := djangotest.NewClient(t, app.Handler).Get("/in_transaction/")
	djangotest.AssertContains(t, resp, "true")
}

// No Go counterpart: tests/handlers/tests.py::TransactionsPerRequestTests.test_auto_transaction_async_view.
// Go has no async views.

// Ported from Django: tests/handlers/tests.py::TransactionsPerRequestTests.test_no_auto_transaction
func TestNoAutoTransaction(t *testing.T) {
	app := newTransactionApp(t, true)
	client := djangotest.NewClient(t, app.Handler)
	djangotest.AssertContains(t, client.Get("/not_in_transaction/"), "false")
	djangotest.AssertContains(t, client.Get("/not_in_transaction_using_none/"), "false")
	// The view is exempt on another database.
	djangotest.AssertContains(t, client.Get("/not_in_transaction_using_text/"), "true")
}
