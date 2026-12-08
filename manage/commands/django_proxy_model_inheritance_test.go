package commands_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// pmiNiceModel is Django's proxy_model_inheritance app2.NiceModel.
type pmiNiceModel struct {
	ID int64
}

// pmiProxyModel is Django's proxy_model_inheritance app1.ProxyModel, a proxy
// of a model of another app.
type pmiProxyModel struct{ pmiNiceModel }

// Meta makes pmiProxyModel a proxy.
func (pmiProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// dependentApp is a test app that starts after the apps it depends on.
type dependentApp struct {
	djangotest.AppModels
	deps []string
}

// Dependencies returns the labels of the apps that the app depends on.
func (a dependentApp) Dependencies() []string { return a.deps }

// Proxy model inheritance across apps can result in migrate not creating the
// table for the proxied model (#12286). The test installs two apps, runs
// migrate, and checks that the table has been created.
//
// Go: app1 imports the package of app2 for the struct its proxy embeds, so it
// declares app2 as a dependency and starts after it.
//
// Ported from Django: tests/proxy_model_inheritance/tests.py::ProxyModelInheritanceTests.test_table_exists
func TestProxyModelInheritanceTableExists(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		c := newCommand(t, db, nil,
			dependentApp{AppModels: djangotest.App("app1", &pmiProxyModel{}), deps: []string{"app2"}},
			djangotest.App("app2", &pmiNiceModel{}))
		c.call("migrate", "--run-syncdb")
		ctx := context.Background()
		appDB := orm.NewDB(db.SQL(), db.Dialect(), c.app.Models)
		n, err := orm.Query[pmiNiceModel](appDB).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(0))
		n, err = orm.Query[pmiProxyModel](appDB).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(0))
	})
}
