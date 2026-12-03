package orm_test

import (
	"net/http"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// unwrapper is a wrapper of a view with an Unwrap method.
type unwrapper struct{ http.Handler }

func (u unwrapper) Unwrap() http.Handler { return u.Handler }

// TestNonAtomicAliases checks the aliases that NonAtomicRequests marks,
// through the wrappers that unwrap to the view.
//
// No Django test exists: Django's tests serve the views; see
// TestNoAutoTransaction of the djangogo package.
func TestNonAtomicAliases(t *testing.T) {
	view := http.NotFoundHandler()
	djangotest.AssertEqual(t, orm.NonAtomicAliases(view), []string(nil))
	djangotest.AssertEqual(t, orm.NonAtomicAliases(orm.NonAtomicRequests(view)), []string{orm.DefaultAlias})
	marked := orm.NonAtomicRequests(unwrapper{orm.NonAtomicRequests(view, "a")}, "b", "c")
	djangotest.AssertEqual(t, orm.NonAtomicAliases(marked), []string{"b", "c", "a"})
	// A wrapper without Unwrap hides the mark.
	hidden := http.StripPrefix("/x", orm.NonAtomicRequests(view))
	djangotest.AssertEqual(t, orm.NonAtomicAliases(hidden), []string(nil))
}
