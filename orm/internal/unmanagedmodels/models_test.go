// Package unmanagedmodels_test ports Django's tests/unmanaged_models. It
// lives in its own package because the tests declare models with names that
// the orm tests use as well.
//
// Go: FA and FB give the attribute names fa and fb, Django's f_a and f_b.
package unmanagedmodels_test

import (
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// A01 is tests/unmanaged_models/models.py::A01. The models of the first set
// are managed: the test database has their tables.
type A01 struct {
	ID int64
	FA string `orm:"max_length=10;index"`
	FB int64
}

// Meta names the table.
func (A01) Meta() orm.Meta { return orm.Meta{Table: "a01"} }

// B01 is tests/unmanaged_models/models.py::B01.
type B01 struct {
	ID  int64
	FkA orm.FK[A01] `orm:"on_delete=cascade"`
	FA  string      `orm:"max_length=10;index"`
	FB  int64
}

// Meta names the table.
func (B01) Meta() orm.Meta { return orm.Meta{Table: "b01"} }

// C01 is tests/unmanaged_models/models.py::C01.
type C01 struct {
	ID  int64
	MmA orm.M2M[A01] `orm:"db_table=d01"`
	FA  string       `orm:"max_length=10;index"`
	FB  int64
}

// Meta names the table.
func (C01) Meta() orm.Meta { return orm.Meta{Table: "c01"} }

// A02 is tests/unmanaged_models/models.py::A02. The models of the second set
// shadow the tables of the first one, some with fewer columns, and are not
// managed, so creating the tables makes no second table.
type A02 struct {
	ID int64
	FA string `orm:"max_length=10;index"`
}

// Meta names the table of A01 and leaves the table alone.
func (A02) Meta() orm.Meta { return orm.Meta{Table: "a01", Unmanaged: true} }

// B02 is tests/unmanaged_models/models.py::B02.
type B02 struct {
	ID  int64
	FkA orm.FK[A02] `orm:"on_delete=cascade"`
	FA  string      `orm:"max_length=10;index"`
	FB  int64
}

// Meta names the table of B01 and leaves the table alone.
func (B02) Meta() orm.Meta { return orm.Meta{Table: "b01", Unmanaged: true} }

// C02 is tests/unmanaged_models/models.py::C02. Its intermediate model
// reuses the join table of C01.
type C02 struct {
	ID  int64
	MmA orm.M2M[A02] `orm:"through=Intermediate"`
	FA  string       `orm:"max_length=10;index"`
	FB  int64
}

// Meta names the table of C01 and leaves the table alone.
func (C02) Meta() orm.Meta { return orm.Meta{Table: "c01", Unmanaged: true} }

// Intermediate is tests/unmanaged_models/models.py::Intermediate.
type Intermediate struct {
	ID  int64
	A02 orm.FK[A02] `orm:"on_delete=cascade;column=a01_id"`
	C02 orm.FK[C02] `orm:"on_delete=cascade;column=c01_id"`
}

// Meta names the join table of C01 and leaves the table alone.
func (Intermediate) Meta() orm.Meta { return orm.Meta{Table: "d01", Unmanaged: true} }

// Proxy1 is tests/unmanaged_models/models.py::Proxy1. It only makes the
// test database create the table of Unmanaged1.
type Proxy1 struct {
	ID int64
}

// Meta names the table.
func (Proxy1) Meta() orm.Meta { return orm.Meta{Table: "unmanaged_models_proxy1"} }

// Proxy2 is tests/unmanaged_models/models.py::Proxy2. It only makes the
// test database create the table of Unmanaged2.
type Proxy2 struct {
	ID int64
}

// Meta names the table.
func (Proxy2) Meta() orm.Meta { return orm.Meta{Table: "unmanaged_models_proxy2"} }

// Unmanaged1 is tests/unmanaged_models/models.py::Unmanaged1.
type Unmanaged1 struct {
	ID int64
}

// Meta names the table of Proxy1 and leaves the table alone.
func (Unmanaged1) Meta() orm.Meta {
	return orm.Meta{Table: "unmanaged_models_proxy1", Unmanaged: true}
}

// Unmanaged2 is tests/unmanaged_models/models.py::Unmanaged2: the join table
// between two unmanaged models is not created.
type Unmanaged2 struct {
	ID int64
	Mm orm.M2M[Unmanaged1]
}

// Meta names the table of Proxy2 and leaves the table alone.
func (Unmanaged2) Meta() orm.Meta {
	return orm.Meta{Table: "unmanaged_models_proxy2", Unmanaged: true}
}

// Managed1 is tests/unmanaged_models/models.py::Managed1: the join table
// between a managed and an unmanaged model is created.
type Managed1 struct {
	ID int64
	Mm orm.M2M[Unmanaged1]
}

// unmanagedModels returns the models of the app unmanaged_models.
func unmanagedModels() []any {
	return []any{djangotest.App("unmanaged_models",
		&A01{}, &B01{}, &C01{}, &A02{}, &B02{}, &C02{}, &Intermediate{},
		&Proxy1{}, &Proxy2{}, &Unmanaged1{}, &Unmanaged2{}, &Managed1{},
	)}
}
