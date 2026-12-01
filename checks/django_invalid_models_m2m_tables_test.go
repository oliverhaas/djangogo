package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the intermediary table tests of the
// OtherModelTests of Django's tests/invalid_models_tests/test_models.py. The
// models are local types, which declare no methods; an embedded abstract
// base gives each its Meta.

// tableMyappFoo gives a model the table myapp_foo.
type tableMyappFoo struct{}

// Meta names the table.
func (tableMyappFoo) Meta() orm.Meta { return orm.Meta{Abstract: true, Table: "myapp_foo"} }

// tableMyappBar gives a model the table myapp_bar.
type tableMyappBar struct{}

// Meta names the table.
func (tableMyappBar) Meta() orm.Meta { return orm.Meta{Abstract: true, Table: "myapp_bar"} }

// tableBarFoos gives a model the table bar_foos.
type tableBarFoos struct{}

// Meta names the table.
func (tableBarFoos) Meta() orm.Meta { return orm.Meta{Abstract: true, Table: "bar_foos"} }

// tableBar gives a model the table bar.
type tableBar struct{}

// Meta names the table.
func (tableBar) Meta() orm.Meta { return orm.Meta{Abstract: true, Table: "bar"} }

// unmanaged leaves the table of a model alone.
type unmanaged struct{}

// Meta sets Unmanaged.
func (unmanaged) Meta() orm.Meta { return orm.Meta{Abstract: true, Unmanaged: true} }

// unmanagedTableD1 gives a model the table d1 and leaves it alone.
type unmanagedTableD1 struct{}

// Meta names the table and sets Unmanaged.
func (unmanagedTableD1) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Table: "d1", Unmanaged: true}
}

// proxy makes a model a proxy of the model whose struct it embeds.
type proxy struct{}

// Meta sets Proxy.
func (proxy) Meta() orm.Meta { return orm.Meta{Abstract: true, Proxy: true} }

// m2mTableNameClashRegistry registers the models of test_m2m_table_name_clash.
func m2mTableNameClashRegistry(t *testing.T) *orm.Registry {
	t.Helper()
	type Bar struct {
		tableMyappBar
		ID int64
	}
	type Foo struct {
		tableMyappFoo
		ID  int64
		Bar orm.M2M[Bar] `orm:"db_table=myapp_bar"`
	}
	return modelRegistry(t, invalidModelsApp, &Foo{}, &Bar{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_table_name_clash
func TestOtherModelM2MTableNameClash(t *testing.T) {
	reg := m2mTableNameClashRegistry(t)
	assertMessages(t, modelMessages(reg), checks.Error(
		"The field's intermediary table 'myapp_bar' clashes with the table name of 'invalid_models_tests.Bar'.",
		checks.Obj("invalid_models_tests.Foo.bar"),
		checks.ID("fields.E340"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_table_name_clash_database_routers_installed
func TestOtherModelM2MTableNameClashDatabaseRoutersInstalled(t *testing.T) {
	reg := m2mTableNameClashRegistry(t)
	assertMessages(t, routerMessages(reg), checks.Warning(
		"The field's intermediary table 'myapp_bar' clashes with the table name of 'invalid_models_tests.Bar'.",
		checks.Hint("You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Bar' is correctly routed to a separate database."),
		checks.Obj("invalid_models_tests.Foo.bar"),
		checks.ID("fields.W344"),
	))
}

// m2mFieldTableNameClashRegistry registers the models of
// test_m2m_field_table_name_clash.
func m2mFieldTableNameClashRegistry(t *testing.T) *orm.Registry {
	t.Helper()
	type Foo struct {
		ID int64
	}
	type Bar struct {
		ID   int64
		Foos orm.M2M[Foo] `orm:"db_table=clash"`
	}
	type Baz struct {
		ID   int64
		Foos orm.M2M[Foo] `orm:"db_table=clash"`
	}
	return modelRegistry(t, invalidModelsApp, &Foo{}, &Bar{}, &Baz{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_field_table_name_clash
func TestOtherModelM2MFieldTableNameClash(t *testing.T) {
	reg := m2mFieldTableNameClashRegistry(t)
	assertMessages(t, modelMessages(reg),
		checks.Error(
			"The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Baz.foos'.",
			checks.Obj("invalid_models_tests.Bar.foos"),
			checks.ID("fields.E340"),
		),
		checks.Error(
			"The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Bar.foos'.",
			checks.Obj("invalid_models_tests.Baz.foos"),
			checks.ID("fields.E340"),
		),
	)
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_field_table_name_clash_database_routers_installed
func TestOtherModelM2MFieldTableNameClashDatabaseRoutersInstalled(t *testing.T) {
	reg := m2mFieldTableNameClashRegistry(t)
	pairs := [][2]string{{"Bar", "Baz"}, {"Baz", "Bar"}}
	want := make([]checks.Message, 0, len(pairs))
	for _, c := range pairs {
		want = append(want, checks.Warning(
			"The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests."+c[1]+".foos'.",
			checks.Hint("You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests."+c[1]+".foos' is correctly routed to a separate database."),
			checks.Obj("invalid_models_tests."+c[0]+".foos"),
			checks.ID("fields.W344"),
		))
	}
	assertMessages(t, routerMessages(reg), want...)
}

// m2mAutogeneratedTableNameClashRegistry registers the models of
// test_m2m_autogenerated_table_name_clash.
func m2mAutogeneratedTableNameClashRegistry(t *testing.T) *orm.Registry {
	t.Helper()
	type Foo struct {
		tableBarFoos
		ID int64
	}
	type Bar struct {
		tableBar
		ID int64
		// The autogenerated table is bar_foos.
		Foos orm.M2M[Foo]
	}
	return modelRegistry(t, invalidModelsApp, &Foo{}, &Bar{})
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_autogenerated_table_name_clash
func TestOtherModelM2MAutogeneratedTableNameClash(t *testing.T) {
	reg := m2mAutogeneratedTableNameClashRegistry(t)
	assertMessages(t, modelMessages(reg), checks.Error(
		"The field's intermediary table 'bar_foos' clashes with the table name of 'invalid_models_tests.Foo'.",
		checks.Obj("invalid_models_tests.Bar.foos"),
		checks.ID("fields.E340"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_autogenerated_table_name_clash_database_routers_installed
func TestOtherModelM2MAutogeneratedTableNameClashDatabaseRoutersInstalled(t *testing.T) {
	reg := m2mAutogeneratedTableNameClashRegistry(t)
	assertMessages(t, routerMessages(reg), checks.Warning(
		"The field's intermediary table 'bar_foos' clashes with the table name of 'invalid_models_tests.Foo'.",
		checks.Hint("You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Foo' is correctly routed to a separate database."),
		checks.Obj("invalid_models_tests.Bar.foos"),
		checks.ID("fields.W344"),
	))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_unmanaged_shadow_models_not_checked
func TestOtherModelM2MUnmanagedShadowModelsNotChecked(t *testing.T) {
	type A1 struct {
		ID int64
	}
	type C1 struct {
		ID  int64
		MmA orm.M2M[A1] `orm:"db_table=d1"`
	}
	// Unmanaged models that shadow the models above. No check reports the
	// tables they reuse.
	type A2 struct {
		unmanaged
		ID int64
	}
	type C2 struct {
		unmanaged
		ID  int64
		MmA orm.M2M[A2] `orm:"through=Intermediate"`
	}
	type Intermediate struct {
		unmanagedTableD1
		ID int64
		A2 orm.FK[A2] `orm:"on_delete=cascade;column=a1_id"`
		C2 orm.FK[C2] `orm:"on_delete=cascade;column=c1_id"`
	}
	reg := modelRegistry(t, invalidModelsApp, &A1{}, &C1{}, &A2{}, &C2{}, &Intermediate{})
	assertMessages(t, modelMessages(reg))
}

// Ported from Django: tests/invalid_models_tests/test_models.py::OtherModelTests.test_m2m_to_concrete_and_proxy_allowed
func TestOtherModelM2MToConcreteAndProxyAllowed(t *testing.T) {
	type A struct {
		ID int64
	}
	type C struct {
		ID       int64
		MmA      orm.M2M[A] `orm:"through=Through"`
		MmAproxy orm.M2M[A] `orm:"through=ThroughProxy;related_name=proxied_m2m"`
	}
	type Through struct {
		ID int64
		A  orm.FK[A] `orm:"on_delete=cascade"`
		C  orm.FK[C] `orm:"on_delete=cascade"`
	}
	type ThroughProxy struct {
		Through
		proxy
	}
	reg := modelRegistry(t, invalidModelsApp, &A{}, &Through{}, &ThroughProxy{}, &C{})
	assertMessages(t, modelMessages(reg))
}
