package migrations_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// agnosticRouter is a router that doesn't have an opinion regarding
// migrating.
type agnosticRouter struct{}

func (agnosticRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) { return false, false }

// migrateNothingRouter is a router that doesn't allow migrating.
type migrateNothingRouter struct{}

func (migrateNothingRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) {
	return false, true
}

// migrateEverythingRouter is a router that always allows migrating.
type migrateEverythingRouter struct{}

func (migrateEverythingRouter) AllowMigrate(string, string, orm.Hints) (allow, ok bool) {
	return true, true
}

// migrateWhenFooRouter is a router that allows migrating depending on a
// hint.
type migrateWhenFooRouter struct{}

func (migrateWhenFooRouter) AllowMigrate(_, _ string, hints orm.Hints) (allow, ok bool) {
	foo, _ := hints["foo"].(bool)
	return foo, true
}

// routedDB returns a handle on the database of db that asks routers, the
// counterpart of override_settings(DATABASE_ROUTERS=routers).
func routedDB(t *testing.T, db *orm.DB, routers ...any) *orm.DB {
	t.Helper()
	r, err := orm.NewConnectionRouter(routers...)
	if err != nil {
		t.Fatal(err)
	}
	return orm.NewDB(db.SQL(), db.Dialect(), db.Registry(), orm.WithRouter(r))
}

// testCreateModel checks that CreateModel honors the routers of db
// (MultiDBOperationTests._test_create_model).
func testCreateModel(t *testing.T, db *orm.DB, app string, shouldRun bool) {
	t.Helper()
	operation := migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField}}
	// Test the state alteration.
	projectState := migrations.NewProjectState()
	newState := stateForwards(t, app, projectState, operation)
	// Test the database alteration.
	table := app + "_pony"
	djangotest.AssertTableNotExists(t, db, table)
	databaseForwards(t, db, app, operation, projectState, newState)
	if shouldRun {
		djangotest.AssertTableExists(t, db, table)
	} else {
		djangotest.AssertTableNotExists(t, db, table)
	}
	// And test reversal.
	databaseBackwards(t, db, app, operation, newState, projectState)
	djangotest.AssertTableNotExists(t, db, table)
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_create_model
//
// Test when router doesn't have an opinion (i.e. CreateModel should run).
func TestMultiDBCreateModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testCreateModel(t, routedDB(t, db, agnosticRouter{}), "test_mltdb_crmo", true)
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_create_model2
//
// Test when router returns False (i.e. CreateModel shouldn't run).
func TestMultiDBCreateModel2(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testCreateModel(t, routedDB(t, db, migrateNothingRouter{}), "test_mltdb_crmo2", false)
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_create_model3
//
// Test when router returns True (i.e. CreateModel should run).
func TestMultiDBCreateModel3(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testCreateModel(t, routedDB(t, db, migrateEverythingRouter{}), "test_mltdb_crmo3", true)
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_create_model4
//
// Test multiple routers.
func TestMultiDBCreateModel4(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testCreateModel(t, routedDB(t, db, agnosticRouter{}, agnosticRouter{}), "test_mltdb_crmo4", true)
		testCreateModel(t, routedDB(t, db, migrateNothingRouter{}, migrateEverythingRouter{}), "test_mltdb_crmo4", false)
		testCreateModel(t, routedDB(t, db, migrateEverythingRouter{}, migrateNothingRouter{}), "test_mltdb_crmo4", true)
	})
}

// testRunSQL checks that RunSQL honors the routers of the handle that
// routers builds on db (MultiDBOperationTests._test_run_sql). Django's
// weight is a float; the test model has an integer weight.
func testRunSQL(t *testing.T, db *orm.DB, app string, shouldRun bool, hints orm.Hints, routers ...any) {
	t.Helper()
	projectState := setUpTestModel(t, routedDB(t, db, migrateEverythingRouter{}), app, testModelOptions{})

	operation := migrations.RunSQL{
		SQL: []string{
			fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (1, 3);", app),
			fmt.Sprintf("INSERT INTO %s_pony (pink, weight) VALUES (3, 5);", app),
		},
		Hints: hints,
	}
	// Test the state alteration does nothing.
	newState := stateForwards(t, app, projectState, operation)
	djangotest.AssertEqual(t, newState, projectState)
	// Test the database alteration.
	count := "SELECT COUNT(*) FROM " + app + "_pony"
	djangotest.AssertEqual(t, queryInt(t, db, count), 0)
	databaseForwards(t, routedDB(t, db, routers...), app, operation, projectState, newState)
	want := int64(0)
	if shouldRun {
		want = 2
	}
	djangotest.AssertEqual(t, queryInt(t, db, count), want)
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_sql_migrate_nothing_router
func TestMultiDBRunSQLMigrateNothingRouter(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunSQL(t, db, "test_mltdb_runsql", false, nil, migrateNothingRouter{})
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_sql_migrate_foo_router_without_hints
func TestMultiDBRunSQLMigrateFooRouterWithoutHints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunSQL(t, db, "test_mltdb_runsql2", false, nil, migrateWhenFooRouter{})
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_sql_migrate_foo_router_with_hints
func TestMultiDBRunSQLMigrateFooRouterWithHints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunSQL(t, db, "test_mltdb_runsql3", true, orm.Hints{"foo": true}, migrateWhenFooRouter{})
	})
}

// testRunGo checks that RunGo honors the routers of the handle that routers
// builds on db (MultiDBOperationTests._test_run_python).
func testRunGo(t *testing.T, db *orm.DB, app string, shouldRun bool, hints orm.Hints, routers ...any) {
	t.Helper()
	projectState := setUpTestModel(t, routedDB(t, db, migrateEverythingRouter{}), app, testModelOptions{})

	// Create the operation.
	innerMethod := func(ctx context.Context, tx *orm.DB, _ *migrations.ProjectState) error {
		if _, err := tx.SQL().ExecContext(ctx, "INSERT INTO "+app+"_pony (pink, weight) VALUES (1, 3)"); err != nil {
			return err
		}
		// Django's Pony.objects.create(weight=5) fills pink with its default.
		_, err := tx.SQL().ExecContext(ctx, "INSERT INTO "+app+"_pony (pink, weight) VALUES (3, 5)")
		return err
	}
	operation := migrations.RunGo{Forward: innerMethod, Hints: hints}
	// Test the state alteration does nothing.
	newState := stateForwards(t, app, projectState, operation)
	djangotest.AssertEqual(t, newState, projectState)
	// Test the database alteration.
	count := "SELECT COUNT(*) FROM " + app + "_pony"
	djangotest.AssertEqual(t, queryInt(t, db, count), 0)
	databaseForwards(t, routedDB(t, db, routers...), app, operation, projectState, newState)
	want := int64(0)
	if shouldRun {
		want = 2
	}
	djangotest.AssertEqual(t, queryInt(t, db, count), want)
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_python_migrate_nothing_router
func TestMultiDBRunGoMigrateNothingRouter(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunGo(t, db, "test_mltdb_runpython", false, nil, migrateNothingRouter{})
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_python_migrate_foo_router_without_hints
func TestMultiDBRunGoMigrateFooRouterWithoutHints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunGo(t, db, "test_mltdb_runpython2", false, nil, migrateWhenFooRouter{})
	})
}

// Ported from Django: tests/migrations/test_multidb.py::MultiDBOperationTests.test_run_python_migrate_foo_router_with_hints
func TestMultiDBRunGoMigrateFooRouterWithHints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		testRunGo(t, db, "test_mltdb_runpython3", true, orm.Hints{"foo": true}, migrateWhenFooRouter{})
	})
}

// No Django test exists: the model operations pass the model name and the
// model state as hints, the alias of the database and the app label, and
// skip the other operations of a model the routers keep off a database.
func TestMultiDBModelOperationHints(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_mltdb_hints"
		router := &recordingRouter{}
		r, err := orm.NewConnectionRouter(router)
		if err != nil {
			t.Fatal(err)
		}
		routed := orm.NewDB(db.SQL(), db.Dialect(), db.Registry(), orm.WithAlias("other"), orm.WithRouter(r))
		projectState := applyOps(t, routed, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField}},
			migrations.AddField{Model: "Pony", Field: pinkField},
			migrations.AddIndex{Model: "Pony", Index: migrations.Index{Name: "pony_pink_idx", Fields: []string{"Pink"}}},
		)
		djangotest.AssertTableNotExists(t, db, app+"_pony")
		djangotest.AssertEqual(t, len(router.calls), 3)
		for _, c := range router.calls {
			djangotest.AssertEqual(t, c, "other "+app+" pony Pony")
		}
		modelOf(t, projectState, app, "Pony")
	})
}

// recordingRouter keeps every model off the database and records the
// questions it gets.
type recordingRouter struct{ calls []string }

func (r *recordingRouter) AllowMigrate(db, app string, hints orm.Hints) (allow, ok bool) {
	name := ""
	if ms, isState := hints["model"].(*migrations.ModelState); isState {
		name = ms.Name
	}
	r.calls = append(r.calls, fmt.Sprintf("%s %s %v %s", db, app, hints["model_name"], name))
	return false, true
}
