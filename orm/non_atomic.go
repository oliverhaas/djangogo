package orm

import (
	"context"
	"net/http"
)

// InAtomicBlock reports whether ctx is inside an atomic block of db, Django's
// connection.in_atomic_block.
func (db *DB) InAtomicBlock(ctx context.Context) bool {
	return db.txState(ctx) != nil
}

// NonAtomicRequests exempts view from the transaction that ATOMIC_REQUESTS
// (conf.Database.AtomicRequests) opens around every view, on the databases of
// the aliases, Django's transaction.non_atomic_requests. Without an alias it
// exempts the view on DefaultAlias. The marks add up:
// NonAtomicRequests(NonAtomicRequests(v, "a"), "b") is exempt on both.
//
// Put it around the view, or around a wrapper of the view whose
// Unwrap() http.Handler method returns the view: NonAtomicAliases follows
// those methods.
func NonAtomicRequests(view http.Handler, aliases ...string) http.Handler {
	if len(aliases) == 0 {
		aliases = []string{DefaultAlias}
	}
	return &nonAtomicView{view: view, aliases: aliases}
}

// nonAtomicView is the handler of NonAtomicRequests.
type nonAtomicView struct {
	view    http.Handler
	aliases []string
}

// ServeHTTP serves the view.
func (h *nonAtomicView) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.view.ServeHTTP(w, r)
}

// Unwrap returns the view, so that urls.ResolverMatch.FuncPath names it.
func (h *nonAtomicView) Unwrap() http.Handler { return h.view }

// NonAtomicAliases returns the aliases on which NonAtomicRequests exempts
// view. It follows the Unwrap() http.Handler methods of wrappers down to the
// view.
func NonAtomicAliases(view http.Handler) []string {
	var aliases []string
	for view != nil {
		if h, ok := view.(*nonAtomicView); ok {
			aliases = append(aliases, h.aliases...)
		}
		u, ok := view.(interface{ Unwrap() http.Handler })
		if !ok {
			break
		}
		view = u.Unwrap()
	}
	return aliases
}
