// Package forceinsertupdate_test ports Django's tests/force_insert_update.
// It lives in its own package because the error messages of the tests name
// the models, whose names other tests use as well.
package forceinsertupdate_test

import (
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Counter is tests/force_insert_update/models.py::Counter.
type Counter struct {
	ID    int64
	Name  string `orm:"max_length=10"`
	Value int64  `orm:"type=int"`
}

// InheritedCounter is tests/force_insert_update/models.py::InheritedCounter.
type InheritedCounter struct {
	Counter
	Tag string `orm:"max_length=10"`
}

// ProxyCounter is tests/force_insert_update/models.py::ProxyCounter.
type ProxyCounter struct{ Counter }

// Meta makes ProxyCounter a proxy of Counter.
func (ProxyCounter) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// SubCounter is tests/force_insert_update/models.py::SubCounter.
type SubCounter struct{ Counter }

// SubSubCounter is tests/force_insert_update/models.py::SubSubCounter.
type SubSubCounter struct{ SubCounter }

// OtherSubCounter is tests/force_insert_update/models.py::OtherSubCounter.
type OtherSubCounter struct {
	Counter `orm:"parent_link=other_counter_ptr"`
}

// DiamondSubSubCounter is
// tests/force_insert_update/models.py::DiamondSubSubCounter, a child of
// SubCounter and OtherSubCounter, which have Counter as their parent.
type DiamondSubSubCounter struct {
	SubCounter
	OtherSubCounter
}

// WithCustomPK is tests/force_insert_update/models.py::WithCustomPK.
type WithCustomPK struct {
	Name  int64 `orm:"pk;type=int"`
	Value int64 `orm:"type=int"`
}

// models returns the models of Django's force_insert_update test app.
func models() []any {
	return []any{djangotest.App("force_insert_update",
		&Counter{}, &InheritedCounter{}, &ProxyCounter{}, &SubCounter{}, &SubSubCounter{},
		&OtherSubCounter{}, &DiamondSubSubCounter{}, &WithCustomPK{})}
}
