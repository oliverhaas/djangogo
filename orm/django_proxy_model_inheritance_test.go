package orm_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// pmiConcreteModel is Django's proxy_model_inheritance.ConcreteModel.
type pmiConcreteModel struct {
	ID int64
}

// pmiProxyModel is Django's proxy_model_inheritance.ProxyModel.
type pmiProxyModel struct{ pmiConcreteModel }

// Meta makes pmiProxyModel a proxy.
func (pmiProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmiConcreteModelSubclass is Django's
// proxy_model_inheritance.ConcreteModelSubclass, a multi-table child of the
// proxy ProxyModel.
type pmiConcreteModelSubclass struct{ pmiProxyModel }

// Meta keeps pmiConcreteModelSubclass from taking the Meta of the proxy it
// embeds through Go's method promotion, which would make it a proxy too.
func (pmiConcreteModelSubclass) Meta() orm.Meta { return orm.Meta{} }

// pmiConcreteModelSubclassProxy is Django's
// proxy_model_inheritance.ConcreteModelSubclassProxy.
type pmiConcreteModelSubclassProxy struct{ pmiConcreteModelSubclass }

// Meta makes pmiConcreteModelSubclassProxy a proxy.
func (pmiConcreteModelSubclassProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pmiModels returns the models of Django's proxy_model_inheritance test app.
func pmiModels() []any {
	return []any{djangotest.App("proxy_model_inheritance",
		&pmiConcreteModel{}, &pmiProxyModel{}, &pmiConcreteModelSubclass{}, &pmiConcreteModelSubclassProxy{})}
}

// Deleting an instance of a model proxying a multi-table inherited subclass
// cascades the delete down the whole inheritance chain (#18083).
//
// Ported from Django: tests/proxy_model_inheritance/tests.py::MultiTableInheritanceProxyTest.test_model_subclass_proxy
func TestProxyModelInheritanceModelSubclassProxy(t *testing.T) {
	djangotest.EachDB(t, pmiModels(), func(t *testing.T, db *orm.DB) {
		instance := create(t, db, &pmiConcreteModelSubclassProxy{})
		mustDelete(t, orm.Query[pmiConcreteModelSubclassProxy](db).Filter("pk", instance.ID))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[pmiConcreteModelSubclassProxy](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[pmiConcreteModelSubclass](db)), int64(0))
		djangotest.AssertEqual(t, mustCount(t, orm.Query[pmiConcreteModel](db)), int64(0))
	})
}

// Ported from Django: tests/proxy_model_inheritance/tests.py::MultiTableInheritanceProxyTest.test_deletion_through_intermediate_proxy
func TestProxyModelInheritanceDeletionThroughIntermediateProxy(t *testing.T) {
	djangotest.EachDB(t, pmiModels(), func(t *testing.T, db *orm.DB) {
		child := create(t, db, &pmiConcreteModelSubclass{})
		proxy := mustGet(t, orm.Query[pmiProxyModel](db), "pk", child.ID)
		mustDelete(t, orm.Query[pmiProxyModel](db).Filter("pk", proxy.ID))
		djangotest.AssertEqual(t, mustExists(t, orm.Query[pmiConcreteModel](db)), false)
		djangotest.AssertEqual(t, mustExists(t, orm.Query[pmiConcreteModelSubclass](db)), false)
	})
}
