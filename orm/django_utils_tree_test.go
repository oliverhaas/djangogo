package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Django's tree.Node is the base of Q, and orm.Cond is the Go counterpart of
// both. A Node holds any children and has the placeholder connector DEFAULT;
// a Cond holds key/value leaves and nested conditions, and its default
// connector is AND. A Cond is immutable: And, Or and Not return new values
// where a Node changes itself with add and negate.

// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_repr: Python repr; String is the one text form of a Cond.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_hash: a Cond is not hashable or comparable in Go.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_len: a Cond does not expose its children.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_bool: a Cond does not expose its children.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_contains: a Cond does not expose its children.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_create: Node.create builds an instance of a Python subclass.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_copy: a Cond is a value, so there is no shared children list to copy.
// No Go counterpart: tests/utils_tests/test_tree.py::NodeTests.test_deepcopy: a Cond is a value, so there is no shared children list to copy.

// node1 is the Node([("a", 1), ("b", 2)]) of Django's NodeTests.setUp.
func node1() orm.Cond { return orm.Q("a", 1, "b", 2) }

// assertNotSameCond checks that got and other are different conditions.
func assertNotSameCond(t *testing.T, got, other orm.Cond) {
	t.Helper()
	if a, b := condSource(t, got), condSource(t, other); a == b {
		t.Errorf("conditions are the same, want different: %s", a)
	}
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_str
// Go: the connector of a Cond is AND where a Node has DEFAULT.
func TestNodeStr(t *testing.T) {
	djangotest.AssertEqual(t, node1().String(), "(AND: ('a', 1), ('b', 2))")
	djangotest.AssertEqual(t, orm.Q().String(), "(AND: )")
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_add
// Go: And returns the new condition where Node.add appends to the node.
func TestNodeAdd(t *testing.T) {
	node3 := node1().And(orm.Q("c", 3))
	djangotest.AssertEqual(t, node3.String(), "(AND: ('a', 1), ('b', 2), ('c', 3))")
	// node1 is unchanged.
	djangotest.AssertEqual(t, node1().String(), "(AND: ('a', 1), ('b', 2))")
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_add_eq_child_mixed_connector
// Go: the leaves are key/value pairs where Django's are the strings "a" and
// "b".
func TestNodeAddEqChildMixedConnector(t *testing.T) {
	node := orm.Q("a", 1).Or(orm.Q("b", 2))
	got := node.And(orm.Q("a", 1))
	djangotest.AssertEqual(t, got.String(), "(AND: (OR: ('a', 1), ('b', 2)), ('a', 1))")
	assertSameCond(t, got, orm.Q(orm.Q("a", 1).Or(orm.Q("b", 2)), "a", 1))
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_negate
// Go: Not returns the negated condition where Node.negate flips the node.
func TestNodeNegate(t *testing.T) {
	negated := node1().Not()
	djangotest.AssertEqual(t, negated.String(), "(NOT (AND: ('a', 1), ('b', 2)))")
	assertNotSameCond(t, negated, node1())
	assertSameCond(t, negated.Not(), node1())
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_eq_children
func TestNodeEqChildren(t *testing.T) {
	assertSameCond(t, orm.Q("a", 1, "b", 2), node1())
	assertNotSameCond(t, node1(), orm.Q("a", 1))
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_eq_connector
// Go: an empty Cond has no connector of its own, so the conditions have the
// same children and different connectors.
func TestNodeEqConnector(t *testing.T) {
	assertSameCond(t, orm.Q("a", 1).And(orm.Q("b", 2)), node1())
	assertNotSameCond(t, orm.Q("a", 1).Or(orm.Q("b", 2)), node1())
}

// Ported from Django: tests/utils_tests/test_tree.py::NodeTests.test_eq_negated
func TestNodeEqNegated(t *testing.T) {
	assertNotSameCond(t, orm.Not(orm.Q("a", 1)), orm.Q("a", 1))
}
