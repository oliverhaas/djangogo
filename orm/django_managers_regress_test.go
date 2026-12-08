package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The swappable tests of tests/managers_regress/tests.py are in
// django_swappable_test.go.

// No Go counterpart: tests/managers_regress/tests.py::TestManagerInheritance.test_manager_class_getitem: Manager[Child1] is Python's generic alias syntax; a Go manager is generic by construction.

// mgrAbstractBase1 is Django's managers_regress.AbstractBase1. Its managers
// manager1, manager2 and objects are declared on each model that embeds it,
// because a Go manager is typed per model.
type mgrAbstractBase1 struct {
	Name string `orm:"max_length=50"`
}

// Meta marks mgrAbstractBase1 abstract.
func (mgrAbstractBase1) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// mgrAbstractBase2 is Django's managers_regress.AbstractBase2. Its manager
// restricted is declared on mgrChild2.
type mgrAbstractBase2 struct {
	Value int
}

// Meta marks mgrAbstractBase2 abstract.
func (mgrAbstractBase2) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// mgrAbstractBase3 is Django's managers_regress.AbstractBase3, an abstract
// base without a manager.
type mgrAbstractBase3 struct {
	Comment string `orm:"max_length=50"`
}

// Meta marks mgrAbstractBase3 abstract.
func (mgrAbstractBase3) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// mgrParent is Django's managers_regress.Parent.
type mgrParent struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta declares the only manager of mgrParent, manager, which holds fred.
func (mgrParent) Meta() orm.Meta { return orm.Meta{Managers: []orm.AnyManager{mgrParentManager}} }

// mgrChild1 is Django's managers_regress.Child1.
type mgrChild1 struct {
	ID int64
	mgrAbstractBase1
	Data string `orm:"max_length=25"`
}

// Meta declares the managers that Child1 takes from AbstractBase1.
func (mgrChild1) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{mgrChild1Manager1, mgrChild1Manager2, orm.NewManager[mgrChild1]("objects", nil)}}
}

// mgrChild2 is Django's managers_regress.Child2.
type mgrChild2 struct {
	ID int64
	mgrAbstractBase1
	mgrAbstractBase2
	Data string `orm:"max_length=25"`
}

// Meta declares the managers that Child2 takes from AbstractBase1 and
// AbstractBase2, in Django's order.
func (mgrChild2) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager("manager1", mgrOnlyFred[mgrChild2]),
		orm.NewManager("manager2", mgrOnlyBarney[mgrChild2]),
		orm.NewManager[mgrChild2]("objects", nil),
		mgrChild2Restricted,
	}}
}

// mgrChild3 is Django's managers_regress.Child3.
type mgrChild3 struct {
	ID int64
	mgrAbstractBase1
	mgrAbstractBase3
	Data string `orm:"max_length=25"`
}

// Meta declares the managers that Child3 takes from AbstractBase1.
func (mgrChild3) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{mgrChild3Manager1, mgrChild3Manager2, orm.NewManager[mgrChild3]("objects", nil)}}
}

// mgrChild4 is Django's managers_regress.Child4.
type mgrChild4 struct {
	ID int64
	mgrAbstractBase1
	Data string `orm:"max_length=25"`
}

// Meta declares the plain manager default of Child4 first, then the
// managers it takes from AbstractBase1.
func (mgrChild4) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager[mgrChild4]("default", nil),
		mgrChild4Manager1,
		orm.NewManager("manager2", mgrOnlyBarney[mgrChild4]),
		orm.NewManager[mgrChild4]("objects", nil),
	}}
}

// mgrChild5 is Django's managers_regress.Child5.
type mgrChild5 struct {
	ID int64
	mgrAbstractBase3
	Name string `orm:"max_length=25"`
}

// Meta declares the managers of Child5: default, which holds fred, and
// objects.
func (mgrChild5) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{
		orm.NewManager("default", mgrOnlyFred[mgrChild5]),
		orm.NewManager[mgrChild5]("objects", nil),
	}}
}

// mgrChild6 is Django's managers_regress.Child6, a multi-table child of
// mgrChild4. It has the plain manager objects; Django's Child6 takes the
// managers of Child4, whose default manager is plain as well.
type mgrChild6 struct {
	mgrChild4
	Value int
}

// mgrChild7 is Django's managers_regress.Child7, a multi-table child of
// mgrParent.
type mgrChild7 struct {
	mgrParent
}

// Meta declares the plain manager objects of Child7.
func (mgrChild7) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager[mgrChild7]("objects", nil)}}
}

// mgrRelatedModel is Django's managers_regress.RelatedModel.
type mgrRelatedModel struct {
	ID      int64
	TestGfk contenttypes.GenericRelation[mgrRelationModel] `orm:"content_type_field=gfk_ctype;object_id_field=gfk_id"`
	Exact   *bool                                          `orm:"null"`
}

// mgrRelationModel is Django's managers_regress.RelationModel.
type mgrRelationModel struct {
	ID       int64
	Fk       orm.FK[mgrRelatedModel]          `orm:"on_delete=cascade;related_name=test_fk"`
	M2m      orm.M2M[mgrRelatedModel]         `orm:"related_name=test_m2m"`
	GfkCtype orm.FK[contenttypes.ContentType] `orm:"null;on_delete=set_null"`
	GfkID    *int64                           `orm:"type=int"`
	Gfk      contenttypes.GenericForeignKey   `orm:"ct_field=gfk_ctype;fk_field=gfk_id"`
}

// The managers of the models above that the tests use by name.
var (
	mgrParentManager    = orm.NewManager("manager", mgrOnlyFred[mgrParent])
	mgrChild1Manager1   = orm.NewManager("manager1", mgrOnlyFred[mgrChild1])
	mgrChild1Manager2   = orm.NewManager("manager2", mgrOnlyBarney[mgrChild1])
	mgrChild2Restricted = orm.NewManager("restricted", mgrValue42[mgrChild2])
	mgrChild3Manager1   = orm.NewManager("manager1", mgrOnlyFred[mgrChild3])
	mgrChild3Manager2   = orm.NewManager("manager2", mgrOnlyBarney[mgrChild3])
	mgrChild4Manager1   = orm.NewManager("manager1", mgrOnlyFred[mgrChild4])
)

// mgrOnlyFred restricts qs to the rows named fred, Django's OnlyFred.
func mgrOnlyFred[T any](qs *orm.QuerySet[T]) *orm.QuerySet[T] {
	return qs.Filter("name", "fred")
}

// mgrOnlyBarney restricts qs to the rows named barney, Django's OnlyBarney.
func mgrOnlyBarney[T any](qs *orm.QuerySet[T]) *orm.QuerySet[T] {
	return qs.Filter("name", "barney")
}

// mgrValue42 restricts qs to the rows whose value is 42, Django's Value42.
func mgrValue42[T any](qs *orm.QuerySet[T]) *orm.QuerySet[T] {
	return qs.Filter("value", 42)
}

// mgrModels returns the models of Django's managers_regress test app.
func mgrModels() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("managers_regress",
			&mgrParent{},
			&mgrChild1{},
			&mgrChild2{},
			&mgrChild3{},
			&mgrChild4{},
			&mgrChild5{},
			&mgrChild6{},
			&mgrChild7{},
			&mgrRelatedModel{},
			&mgrRelationModel{},
		),
	}
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_managers
//
// Go: a manager is typed per model, so an abstract base cannot hand its
// managers to the models that embed it, and a multi-table child does not take
// the managers of its parent. Each model declares the managers that Django's
// model inherits, in Django's order, which gives the same default managers.
// Rows are compared by their unique data or name.
func TestManagersRegressManagers(t *testing.T) {
	djangotest.EachDB(t, mgrModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &mgrChild1{mgrAbstractBase1: mgrAbstractBase1{Name: "fred"}, Data: "a1"})
		create(t, db, &mgrChild1{mgrAbstractBase1: mgrAbstractBase1{Name: "barney"}, Data: "a2"})
		create(t, db, &mgrChild2{mgrAbstractBase1: mgrAbstractBase1{Name: "fred"}, mgrAbstractBase2: mgrAbstractBase2{Value: 1}, Data: "b1"})
		create(t, db, &mgrChild2{mgrAbstractBase1: mgrAbstractBase1{Name: "barney"}, mgrAbstractBase2: mgrAbstractBase2{Value: 42}, Data: "b2"})
		create(t, db, &mgrChild3{mgrAbstractBase1: mgrAbstractBase1{Name: "fred"}, mgrAbstractBase3: mgrAbstractBase3{Comment: "yes"}, Data: "c1"})
		create(t, db, &mgrChild3{mgrAbstractBase1: mgrAbstractBase1{Name: "barney"}, mgrAbstractBase3: mgrAbstractBase3{Comment: "no"}, Data: "c2"})
		create(t, db, &mgrChild4{mgrAbstractBase1: mgrAbstractBase1{Name: "fred"}, Data: "d1"})
		create(t, db, &mgrChild4{mgrAbstractBase1: mgrAbstractBase1{Name: "barney"}, Data: "d2"})
		create(t, db, &mgrChild5{Name: "fred", mgrAbstractBase3: mgrAbstractBase3{Comment: "yes"}})
		create(t, db, &mgrChild5{Name: "barney", mgrAbstractBase3: mgrAbstractBase3{Comment: "no"}})
		create(t, db, &mgrChild6{mgrChild4: mgrChild4{mgrAbstractBase1: mgrAbstractBase1{Name: "fred"}, Data: "f1"}, Value: 42})
		create(t, db, &mgrChild6{mgrChild4: mgrChild4{mgrAbstractBase1: mgrAbstractBase1{Name: "barney"}, Data: "f2"}, Value: 42})
		create(t, db, &mgrChild7{mgrParent{Name: "fred"}})
		create(t, db, &mgrChild7{mgrParent{Name: "barney"}})

		data1 := func(c mgrChild1) string { return c.Data }
		djangotest.AssertQuerySetEqual(t, mgrChild1Manager1.Query(db), []string{"a1"}, data1)
		djangotest.AssertQuerySetEqual(t, mgrChild1Manager2.Query(db), []string{"a2"}, data1)
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild1](db), []string{"a1"}, data1)

		data2 := func(c mgrChild2) string { return c.Data }
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild2](db), []string{"b1"}, data2)
		djangotest.AssertQuerySetEqual(t, mgrChild2Restricted.Query(db), []string{"b2"}, data2)

		data3 := func(c mgrChild3) string { return c.Data }
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild3](db), []string{"c1"}, data3)
		djangotest.AssertQuerySetEqual(t, mgrChild3Manager1.Query(db), []string{"c1"}, data3)
		djangotest.AssertQuerySetEqual(t, mgrChild3Manager2.Query(db), []string{"c2"}, data3)

		// Since Child6 inherits from Child4, the corresponding rows from f1
		// and f2 also appear here. This is the expected result.
		data4 := func(c mgrChild4) string { return c.Data }
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild4](db).OrderBy("data"),
			[]string{"d1", "d2", "f1", "f2"}, data4)
		djangotest.AssertQuerySetEqual(t, mgrChild4Manager1.Query(db), []string{"d1", "f1"}, data4, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild5](db), []string{"fred yes"},
			func(c mgrChild5) string { return c.Name + " " + c.Comment }, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild6](db), []string{"f1", "f2"},
			func(c mgrChild6) string { return c.Data }, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, orm.DefaultQuery[mgrChild7](db).OrderBy("name"),
			[]string{"barney", "fred"}, func(c mgrChild7) string { return c.Name })
	})
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_abstract_manager
//
// Go: Django's AttributeError "type object 'AbstractBase3' has no attribute
// 'objects'" comes from the Python class. A query of the struct of an
// abstract base reports the error of the next two tests, which names the
// cause.
func TestManagersRegressAbstractManager(t *testing.T) {
	db := djangotest.NewDB(t, mgrModels()...)
	_, err := orm.Query[mgrAbstractBase3](db).All(context.Background())
	assertErrorContains(t, err, "Manager isn't available; mgrAbstractBase3 is abstract")
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_custom_abstract_manager
func TestManagersRegressCustomAbstractManager(t *testing.T) {
	db := djangotest.NewDB(t, mgrModels()...)
	restricted := orm.NewManager("restricted", mgrValue42[mgrAbstractBase2])
	_, err := restricted.Query(db).All(context.Background())
	assertErrorContains(t, err, "Manager isn't available; mgrAbstractBase2 is abstract")
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_explicit_abstract_manager
func TestManagersRegressExplicitAbstractManager(t *testing.T) {
	db := djangotest.NewDB(t, mgrModels()...)
	objects := orm.NewManager[mgrAbstractBase1]("objects", nil)
	_, err := objects.Query(db).All(context.Background())
	assertErrorContains(t, err, "Manager isn't available; mgrAbstractBase1 is abstract")
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_regress_3871
//
// Go: Django renders {{ related.test_fk.all.0 }} and the other two related
// managers in a template. The test reads the first row of each related
// manager and compares its primary key.
func TestManagersRegress3871(t *testing.T) {
	djangotest.EachDB(t, mgrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		related := create(t, db, &mgrRelatedModel{})
		relation := &mgrRelationModel{Fk: fkOf(related)}
		if err := contenttypes.SetObject(ctx, db, relation, "gfk", related); err != nil {
			t.Fatalf("relation.gfk = related: %v", err)
		}
		create(t, db, relation)
		if err := orm.Many[mgrRelatedModel](db, relation, "m2m").Add(ctx, related); err != nil {
			t.Fatalf("relation.m2m.add: %v", err)
		}

		fk, err := orm.RelatedSet[mgrRelationModel](db, related, "test_fk").All(ctx)
		mgrAssertFirst(t, "test_fk", fk, err, relation.ID)
		gfk, err := orm.GenericSet[mgrRelationModel](db, related, "test_gfk").All(ctx)
		mgrAssertFirst(t, "test_gfk", gfk, err, relation.ID)
		m2m, err := orm.Many[mgrRelationModel](db, related, "test_m2m").All(ctx)
		mgrAssertFirst(t, "test_m2m", m2m, err, relation.ID)
	})
}

// mgrAssertFirst checks that the related manager name read rows without an
// error and that its first row has the primary key want.
func mgrAssertFirst(t *testing.T, name string, rows []mgrRelationModel, err error, want int64) {
	t.Helper()
	if err != nil {
		t.Errorf("related.%s.all: %v", name, err)
		return
	}
	if len(rows) == 0 {
		t.Errorf("related.%s.all is empty, want the relation %d", name, want)
		return
	}
	djangotest.AssertEqual(t, rows[0].ID, want)
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_field_can_be_called_exact
func TestManagersRegressFieldCanBeCalledExact(t *testing.T) {
	djangotest.EachDB(t, mgrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		exact := false
		related := create(t, db, &mgrRelatedModel{Exact: &exact})
		relation := &mgrRelationModel{}
		if err := orm.RelatedSet[mgrRelationModel](db, related, "test_fk").Create(ctx, relation); err != nil {
			t.Fatalf("related.test_fk.create: %v", err)
		}
		got, err := orm.RelatedSet[mgrRelationModel](db, related, "test_fk").Get(ctx)
		if err != nil {
			t.Fatalf("related.test_fk.get: %v", err)
		}
		djangotest.AssertEqual(t, got.ID, relation.ID)
	})
}

// mgrPlainModel is the PlainModel of Django's test_implicit_inheritance.
type mgrPlainModel struct {
	ID int64
}

// Meta declares the only manager of mgrPlainModel, custom_manager.
func (mgrPlainModel) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager[mgrPlainModel]("custom_manager", nil)}}
}

// mgrProxyModel is the ProxyModel of Django's test_implicit_inheritance.
type mgrProxyModel struct{ mgrPlainModel }

// Meta makes mgrProxyModel a proxy.
func (mgrProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// mgrDefaultPlainModel is the PlainModel of Django's
// test_default_manager_inheritance.
type mgrDefaultPlainModel struct {
	ID int64
}

// Meta declares the managers another_manager and custom_manager and makes
// custom_manager the default manager.
func (mgrDefaultPlainModel) Meta() orm.Meta {
	return orm.Meta{
		Managers: []orm.AnyManager{
			orm.NewManager[mgrDefaultPlainModel]("another_manager", nil),
			orm.NewManager[mgrDefaultPlainModel]("custom_manager", nil),
		},
		DefaultManager: "custom_manager",
	}
}

// mgrDefaultProxyModel is the ProxyModel of Django's
// test_default_manager_inheritance.
type mgrDefaultProxyModel struct{ mgrDefaultPlainModel }

// Meta makes mgrDefaultProxyModel a proxy.
func (mgrDefaultProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// mgrBasePlainModel is the PlainModel of Django's
// test_base_manager_inheritance.
type mgrBasePlainModel struct {
	ID int64
}

// Meta declares the managers another_manager and custom_manager and makes
// custom_manager the base manager.
func (mgrBasePlainModel) Meta() orm.Meta {
	return orm.Meta{
		Managers: []orm.AnyManager{
			orm.NewManager[mgrBasePlainModel]("another_manager", nil),
			orm.NewManager[mgrBasePlainModel]("custom_manager", nil),
		},
		BaseManager: "custom_manager",
	}
}

// mgrBaseProxyModel is the ProxyModel of Django's
// test_base_manager_inheritance.
type mgrBaseProxyModel struct{ mgrBasePlainModel }

// Meta makes mgrBaseProxyModel a proxy.
func (mgrBaseProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// mgrNoDupBase is the model whose manager the proxy of
// test_manager_no_duplicates overrides.
type mgrNoDupBase struct {
	ID int64
}

// Meta declares the plain manager custom_manager.
func (mgrNoDupBase) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager[mgrNoDupBase]("custom_manager", nil)}}
}

// mgrNoDupProxy is the TestModel of Django's test_manager_no_duplicates, as a
// proxy of mgrNoDupBase.
type mgrNoDupProxy struct{ mgrNoDupBase }

// Meta makes mgrNoDupProxy a proxy that declares its own custom_manager.
func (mgrNoDupProxy) Meta() orm.Meta {
	return orm.Meta{Proxy: true, Managers: []orm.AnyManager{mgrNoDupCustom}}
}

// mgrNoDupCustom is the custom_manager of mgrNoDupProxy.
var mgrNoDupCustom = orm.NewManager[mgrNoDupProxy]("custom_manager", nil)

// mgrInheritanceModel returns the model of the struct of v in a registry of
// the models of TestManagerInheritance.
func mgrInheritanceModel(t *testing.T, v any) *orm.Model {
	t.Helper()
	reg := djangotest.NewRegistry(t, djangotest.App("managers_regress",
		&mgrPlainModel{}, &mgrProxyModel{},
		&mgrDefaultPlainModel{}, &mgrDefaultProxyModel{},
		&mgrBasePlainModel{}, &mgrBaseProxyModel{},
		&mgrNoDupBase{}, &mgrNoDupProxy{},
	))
	m, ok := reg.ModelOf(v)
	if !ok {
		t.Fatalf("no model for %T", v)
	}
	return m
}

// Ported from Django: tests/managers_regress/tests.py::TestManagerInheritance.test_implicit_inheritance
//
// Go: managers are told apart by name; "_base_manager" is the plain base
// manager of a model without Meta.BaseManager. A Go manager is typed per
// model, so ModelWithAbstractParent and MTIModel have no counterpart: an
// abstract base and the parent of a multi-table child hand no managers on.
// Only the proxy takes the managers of the model it embeds.
func TestManagerInheritanceImplicit(t *testing.T) {
	for _, v := range []any{&mgrPlainModel{}, &mgrProxyModel{}} {
		m := mgrInheritanceModel(t, v)
		djangotest.AssertEqual(t, m.BaseManager().Name(), "_base_manager")
		djangotest.AssertEqual(t, m.DefaultManager().Name(), "custom_manager")
	}
}

// Ported from Django: tests/managers_regress/tests.py::TestManagerInheritance.test_default_manager_inheritance
//
// Go: see TestManagerInheritanceImplicit for the models without a
// counterpart.
func TestManagerInheritanceDefault(t *testing.T) {
	for _, v := range []any{&mgrDefaultPlainModel{}, &mgrDefaultProxyModel{}} {
		djangotest.AssertEqual(t, mgrInheritanceModel(t, v).DefaultManager().Name(), "custom_manager")
	}
}

// Ported from Django: tests/managers_regress/tests.py::TestManagerInheritance.test_base_manager_inheritance
//
// Go: see TestManagerInheritanceImplicit for the models without a
// counterpart.
func TestManagerInheritanceBase(t *testing.T) {
	for _, v := range []any{&mgrBasePlainModel{}, &mgrBaseProxyModel{}} {
		djangotest.AssertEqual(t, mgrInheritanceModel(t, v).BaseManager().Name(), "custom_manager")
	}
}

// Ported from Django: tests/managers_regress/tests.py::TestManagerInheritance.test_manager_no_duplicates
//
// Go: an abstract base hands no managers on, so the model that overrides an
// inherited manager by name is a proxy, the one model that takes managers.
func TestManagerInheritanceNoDuplicates(t *testing.T) {
	m := mgrInheritanceModel(t, &mgrNoDupProxy{})
	managers := m.Managers()
	if len(managers) != 1 {
		t.Fatalf("managers = %d, want 1", len(managers))
	}
	djangotest.AssertEqual(t, managers[0], orm.AnyManager(mgrNoDupCustom))
	got, ok := m.Manager("custom_manager")
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, got, orm.AnyManager(mgrNoDupCustom))
}
