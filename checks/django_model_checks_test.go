package checks_test

import (
	"strings"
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

// acrossAppsRegistry registers model1 under the app basic and model2 under
// check_framework, Django's isolate_apps("basic", "check_framework") with
// the app_label of each model in its Meta.
func acrossAppsRegistry(t *testing.T, model1, model2 any) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("basic", model1); err != nil {
		t.Fatalf("RegisterApp(basic, %T): %v", model1, err)
	}
	if _, err := reg.RegisterApp("check_framework", model2); err != nil {
		t.Fatalf("RegisterApp(check_framework, %T): %v", model2, err)
	}
	_ = reg.Resolve()
	return reg
}

// fooIndex is the index of IndexNameTests, on the primary key and named foo.
func fooIndex() orm.Index { return orm.Index{Fields: []string{"ID"}, Name: "foo"} }

// inSameModel is Model of IndexNameTests.test_collision_in_same_model.
type inSameModel struct {
	ID int64
}

// Meta declares the index foo twice.
func (inSameModel) Meta() orm.Meta { return orm.Meta{Indexes: []orm.Index{fooIndex(), fooIndex()}} }

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_collision_in_same_model
//
// Go: the registry refuses the model with the message of models.E029.
func TestIndexNameCollisionInSameModel(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("check_framework", &inSameModel{})
	want := "index name 'foo' is not unique for model check_framework.inSameModel"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("RegisterApp error = %v, want one that contains %q", err, want)
	}
}

// inModel1 is Model1 of IndexNameTests.
type inModel1 struct {
	ID int64
}

// Meta declares the index foo.
func (inModel1) Meta() orm.Meta { return orm.Meta{Indexes: []orm.Index{fooIndex()}} }

// inModel2 is Model2 of IndexNameTests.
type inModel2 struct {
	ID int64
}

// Meta declares the index foo.
func (inModel2) Meta() orm.Meta { return orm.Meta{Indexes: []orm.Index{fooIndex()}} }

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_collision_in_different_models
func TestIndexNameCollisionInDifferentModels(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &inModel1{}, &inModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"index name 'foo' is not unique among models: check_framework.inModel1, check_framework.inModel2.",
		checks.ID("models.E030"),
	))
}

// inAbstractModel is AbstractModel of
// IndexNameTests.test_collision_abstract_model.
type inAbstractModel struct {
	ID int64
}

// Meta makes the model abstract and declares the index foo.
func (inAbstractModel) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Indexes: []orm.Index{fooIndex()}}
}

// inAbstractModel1 is Model1 of IndexNameTests.test_collision_abstract_model.
type inAbstractModel1 struct {
	inAbstractModel
}

// inAbstractModel2 is Model2 of IndexNameTests.test_collision_abstract_model.
type inAbstractModel2 struct {
	inAbstractModel
}

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_collision_abstract_model
func TestIndexNameCollisionAbstractModel(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &inAbstractModel1{}, &inAbstractModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"index name 'foo' is not unique among models: check_framework.inAbstractModel1, check_framework.inAbstractModel2.",
		checks.ID("models.E030"),
	))
}

// inIModel is AbstractModel of
// IndexNameTests.test_no_collision_abstract_model_interpolation.
type inIModel struct {
	ID   int64
	Name string `orm:"max_length=20"`
}

// Meta makes the model abstract and declares an index whose name holds the
// app label and the model name.
func (inIModel) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Indexes: []orm.Index{
		{Fields: []string{"Name"}, Name: "%(app_label)s_%(class)s_foo"},
	}}
}

// inIModel1 is Model1 of
// IndexNameTests.test_no_collision_abstract_model_interpolation.
type inIModel1 struct {
	inIModel
}

// inIModel2 is Model2 of
// IndexNameTests.test_no_collision_abstract_model_interpolation.
type inIModel2 struct {
	inIModel
}

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_no_collision_abstract_model_interpolation
//
// Go: the models have short names, because an index name holds at most 30
// characters (models.E034).
func TestIndexNameNoCollisionAbstractModelInterpolation(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &inIModel1{}, &inIModel2{})

	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_collision_across_apps
func TestIndexNameCollisionAcrossApps(t *testing.T) {
	reg := acrossAppsRegistry(t, &inModel1{}, &inModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"index name 'foo' is not unique among models: basic.inModel1, check_framework.inModel2.",
		checks.ID("models.E030"),
	))
}

// interpolatedIndex is the index of
// IndexNameTests.test_no_collision_across_apps_interpolation.
func interpolatedIndex() orm.Index {
	return orm.Index{Fields: []string{"ID"}, Name: "%(app_label)s_%(class)s_foo"}
}

// inAModel1 is Model1 of
// IndexNameTests.test_no_collision_across_apps_interpolation.
type inAModel1 struct {
	ID int64
}

// Meta declares the interpolated index.
func (inAModel1) Meta() orm.Meta { return orm.Meta{Indexes: []orm.Index{interpolatedIndex()}} }

// inAModel2 is Model2 of
// IndexNameTests.test_no_collision_across_apps_interpolation.
type inAModel2 struct {
	ID int64
}

// Meta declares the interpolated index.
func (inAModel2) Meta() orm.Meta { return orm.Meta{Indexes: []orm.Index{interpolatedIndex()}} }

// Ported from Django: tests/check_framework/test_model_checks.py::IndexNameTests.test_no_collision_across_apps_interpolation
//
// Go: Django's test puts the index in Meta.constraints, which takes no
// index in Go; the port declares it in Meta.Indexes.
func TestIndexNameNoCollisionAcrossAppsInterpolation(t *testing.T) {
	reg := acrossAppsRegistry(t, &inAModel1{}, &inAModel2{})

	assertMessages(t, modelMessages(reg))
}

// fooConstraint is the constraint of ConstraintNameTests, named foo.
func fooConstraint() orm.Constraint {
	return orm.CheckConstraint{Condition: orm.Q("id__gt", 0), Name: "foo"}
}

// cnModel1 is Model1 of ConstraintNameTests.
type cnModel1 struct {
	ID int64
}

// Meta declares the constraint foo.
func (cnModel1) Meta() orm.Meta { return orm.Meta{Constraints: []orm.Constraint{fooConstraint()}} }

// cnModel2 is Model2 of ConstraintNameTests.
type cnModel2 struct {
	ID int64
}

// Meta declares the constraint foo.
func (cnModel2) Meta() orm.Meta { return orm.Meta{Constraints: []orm.Constraint{fooConstraint()}} }

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_collision_in_different_models
func TestConstraintNameCollisionInDifferentModels(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &cnModel1{}, &cnModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"constraint name 'foo' is not unique among models: check_framework.cnModel1, check_framework.cnModel2.",
		checks.ID("models.E032"),
	))
}

// cnAbstractModel is AbstractModel of
// ConstraintNameTests.test_collision_abstract_model.
type cnAbstractModel struct {
	ID int64
}

// Meta makes the model abstract and declares the constraint foo.
func (cnAbstractModel) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Constraints: []orm.Constraint{fooConstraint()}}
}

// cnAbstractModel1 is Model1 of
// ConstraintNameTests.test_collision_abstract_model.
type cnAbstractModel1 struct {
	cnAbstractModel
}

// cnAbstractModel2 is Model2 of
// ConstraintNameTests.test_collision_abstract_model.
type cnAbstractModel2 struct {
	cnAbstractModel
}

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_collision_abstract_model
func TestConstraintNameCollisionAbstractModel(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &cnAbstractModel1{}, &cnAbstractModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"constraint name 'foo' is not unique among models: check_framework.cnAbstractModel1, check_framework.cnAbstractModel2.",
		checks.ID("models.E032"),
	))
}

// interpolatedConstraint is the constraint of the interpolation tests of
// ConstraintNameTests, whose name holds the app label and the model name.
func interpolatedConstraint() orm.Constraint {
	return orm.CheckConstraint{Condition: orm.Q("id__gt", 0), Name: "%(app_label)s_%(class)s_foo"}
}

// cnInterpolatedModel is AbstractModel of
// ConstraintNameTests.test_no_collision_abstract_model_interpolation.
type cnInterpolatedModel struct {
	ID int64
}

// Meta makes the model abstract and declares the interpolated constraint.
func (cnInterpolatedModel) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Constraints: []orm.Constraint{interpolatedConstraint()}}
}

// cnInterpolatedModel1 is Model1 of
// ConstraintNameTests.test_no_collision_abstract_model_interpolation.
type cnInterpolatedModel1 struct {
	cnInterpolatedModel
}

// cnInterpolatedModel2 is Model2 of
// ConstraintNameTests.test_no_collision_abstract_model_interpolation.
type cnInterpolatedModel2 struct {
	cnInterpolatedModel
}

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_no_collision_abstract_model_interpolation
func TestConstraintNameNoCollisionAbstractModelInterpolation(t *testing.T) {
	reg := modelRegistry(t, "check_framework", &cnInterpolatedModel1{}, &cnInterpolatedModel2{})

	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_collision_across_apps
func TestConstraintNameCollisionAcrossApps(t *testing.T) {
	reg := acrossAppsRegistry(t, &cnModel1{}, &cnModel2{})

	assertMessages(t, modelMessages(reg), checks.Error(
		"constraint name 'foo' is not unique among models: basic.cnModel1, check_framework.cnModel2.",
		checks.ID("models.E032"),
	))
}

// cnAppModel1 is Model1 of
// ConstraintNameTests.test_no_collision_across_apps_interpolation.
type cnAppModel1 struct {
	ID int64
}

// Meta declares the interpolated constraint.
func (cnAppModel1) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{interpolatedConstraint()}}
}

// cnAppModel2 is Model2 of
// ConstraintNameTests.test_no_collision_across_apps_interpolation.
type cnAppModel2 struct {
	ID int64
}

// Meta declares the interpolated constraint.
func (cnAppModel2) Meta() orm.Meta {
	return orm.Meta{Constraints: []orm.Constraint{interpolatedConstraint()}}
}

// Ported from Django: tests/check_framework/test_model_checks.py::ConstraintNameTests.test_no_collision_across_apps_interpolation
func TestConstraintNameNoCollisionAcrossAppsInterpolation(t *testing.T) {
	reg := acrossAppsRegistry(t, &cnAppModel1{}, &cnAppModel2{})

	assertMessages(t, modelMessages(reg))
}
