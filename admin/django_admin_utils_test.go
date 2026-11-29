package admin_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/admin"
	"github.com/oliverhaas/djangogo/djangotest"
)

// Ported from Django: tests/admin_utils/tests.py::UtilsTests.test_quote
func TestUtilsQuote(t *testing.T) {
	djangotest.AssertEqual(t, admin.Quote("something\nor\nother"), "something_0Aor_0Aother")
}

// No Django test exists: Django checks unquote through the admin views of a
// model with a string primary key. The test checks that Unquote undoes Quote
// for every character that Quote escapes.
func TestUtilsUnquoteUndoesQuote(t *testing.T) {
	const pk = "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 1234567890 " +
		`-_.!~*'() ;/?:@&=+$, <>#%" {}|\^[]` + "`\n"
	djangotest.AssertEqual(t, admin.Unquote(admin.Quote(pk)), pk)
	djangotest.AssertEqual(t, admin.Quote("123/history"), "123_2Fhistory")
}
