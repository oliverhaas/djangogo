package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file are ports of Django's
// tests/check_framework/test_model_checks.py.

// emptyRouter is EmptyRouter of Django's test_model_checks.py: a router
// without an opinion, which only makes the settings name a router.
type emptyRouter struct{}

// AllowMigrate leaves the choice to the next router.
func (emptyRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) { return false, false }

// routerMessages runs the built-in checks tagged models on reg with settings
// that name a database router, Django's override_settings(DATABASE_ROUTERS=
// [EmptyRouter]).
func routerMessages(reg *orm.Registry) []checks.Message {
	s := conf.Settings{DatabaseRouters: []any{emptyRouter{}}}
	ctx := &checks.Context{Settings: &s, Models: reg}
	return checks.Default.Run(ctx, checks.RunOptions{Tags: []string{checks.TagModels}})
}

// Model1 is the first model of DuplicateDBTableTests.
type Model1 struct {
	ID int64
}

// Meta names the table both models use.
func (*Model1) Meta() orm.Meta { return orm.Meta{Table: "test_table"} }

// Model2 is the second model of DuplicateDBTableTests.
type Model2 struct {
	ID int64
}

// Meta names the table both models use.
func (*Model2) Meta() orm.Meta { return orm.Meta{Table: "test_table"} }

// duplicateTableRegistry registers Model1 under app1 and Model2 under app2.
func duplicateTableRegistry(t *testing.T, app1, app2 string) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp(app1, &Model1{}); err != nil {
		t.Fatalf("RegisterApp(%q, Model1): %v", app1, err)
	}
	if _, err := reg.RegisterApp(app2, &Model2{}); err != nil {
		t.Fatalf("RegisterApp(%q, Model2): %v", app2, err)
	}
	return reg
}

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_collision_in_same_app
func TestCollisionInSameApp(t *testing.T) {
	reg := duplicateTableRegistry(t, "check_framework", "check_framework")

	assertMessages(t, modelMessages(reg), checks.Error(
		"db_table 'test_table' is used by multiple models: check_framework.Model1, check_framework.Model2.",
		checks.Obj("test_table"),
		checks.ID("models.E028"),
	))
}

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_collision_in_same_app_database_routers_installed
func TestCollisionInSameAppDatabaseRoutersInstalled(t *testing.T) {
	reg := duplicateTableRegistry(t, "check_framework", "check_framework")

	assertMessages(t, routerMessages(reg), checks.Warning(
		"db_table 'test_table' is used by multiple models: check_framework.Model1, check_framework.Model2.",
		checks.Hint("You have configured settings.DATABASE_ROUTERS. Verify that check_framework.Model1, check_framework.Model2 are correctly routed to separate databases."),
		checks.Obj("test_table"),
		checks.ID("models.W035"),
	))
}

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_collision_across_apps
func TestCollisionAcrossApps(t *testing.T) {
	reg := duplicateTableRegistry(t, "basic", "check_framework")

	assertMessages(t, modelMessages(reg), checks.Error(
		"db_table 'test_table' is used by multiple models: basic.Model1, check_framework.Model2.",
		checks.Obj("test_table"),
		checks.ID("models.E028"),
	))
}

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_collision_across_apps_database_routers_installed
func TestCollisionAcrossAppsDatabaseRoutersInstalled(t *testing.T) {
	reg := duplicateTableRegistry(t, "basic", "check_framework")

	assertMessages(t, routerMessages(reg), checks.Warning(
		"db_table 'test_table' is used by multiple models: basic.Model1, check_framework.Model2.",
		checks.Hint("You have configured settings.DATABASE_ROUTERS. Verify that basic.Model1, check_framework.Model2 are correctly routed to separate databases."),
		checks.Obj("test_table"),
		checks.ID("models.W035"),
	))
}

// dtUnmanaged is Unmanaged of DuplicateDBTableTests.
type dtUnmanaged struct {
	ID int64
}

// Meta names the table and leaves it alone.
func (dtUnmanaged) Meta() orm.Meta { return orm.Meta{Table: "test_table", Unmanaged: true} }

// dtManaged is Managed of DuplicateDBTableTests.
type dtManaged struct {
	ID int64
}

// Meta names the table.
func (dtManaged) Meta() orm.Meta { return orm.Meta{Table: "test_table"} }

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_no_collision_for_unmanaged_models
func TestNoCollisionForUnmanagedModels(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &dtUnmanaged{}, &dtManaged{})

	assertMessages(t, modelMessages(reg))
}

// dtModel is Model of DuplicateDBTableTests.
type dtModel struct {
	ID int64
}

// Meta names the table.
func (dtModel) Meta() orm.Meta { return orm.Meta{Table: "test_table"} }

// dtProxyModel is ProxyModel of DuplicateDBTableTests.
type dtProxyModel struct {
	dtModel
}

// Meta makes the model a proxy of dtModel.
func (dtProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/check_framework/test_model_checks.py::DuplicateDBTableTests.test_no_collision_for_proxy_models
func TestNoCollisionForProxyModels(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &dtModel{}, &dtProxyModel{})

	djangotest.AssertEqual(t, model(t, reg, &dtProxyModel{}).Table(), model(t, reg, &dtModel{}).Table())
	assertMessages(t, modelMessages(reg))
}
