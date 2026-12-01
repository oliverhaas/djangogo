package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file cover unmanaged models (Meta.Unmanaged, Django's
// managed=False) in the migrations: the autodetector, the optimizer, the
// operations and the writer.

// The model states of Django's AutodetectorTests for unmanaged models. Django
// makes AuthorUnmanaged a child of Author without fields of its own; the Go
// model states have no bases, so it is a model without fields.
var (
	authorUnmanaged = variant(model("testapp", "AuthorUnmanaged"),
		func(m *migrations.ModelState) { m.Unmanaged = true })
	authorUnmanagedManaged   = model("testapp", "AuthorUnmanaged")
	authorUnmanagedDefaultPK = model("testapp", "Author", idField)
	authorUnmanagedCustomPK  = model("testapp", "Author", primaryKey(intField("PkField", "pk_field")))
)

// primaryKey returns f as the primary key.
func primaryKey(f migrations.FieldState) migrations.FieldState {
	f.PrimaryKey = true
	return f
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_unmanaged_create
func TestUnmanagedCreate(t *testing.T) {
	// First, we test adding an unmanaged model.
	changes := getChanges(t, models{authorEmpty}, models{authorEmpty, authorUnmanaged}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0),
		migrations.CreateModel{Name: "AuthorUnmanaged", Unmanaged: true})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_unmanaged_delete
func TestUnmanagedDelete(t *testing.T) {
	changes := getChanges(t, models{authorEmpty, authorUnmanaged}, models{authorEmpty}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "DeleteModel")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_unmanaged_to_managed
func TestUnmanagedToManaged(t *testing.T) {
	// Now, we test turning an unmanaged model into a managed model.
	changes := getChanges(t,
		models{authorEmpty, authorUnmanaged}, models{authorEmpty, authorUnmanagedManaged}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelOptions")
	djangotest.AssertEqual(t, operationAt[migrations.AlterModelOptions](t, changes, "testapp", 0, 0),
		migrations.AlterModelOptions{Name: "AuthorUnmanaged"})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_managed_to_unmanaged
func TestManagedToUnmanaged(t *testing.T) {
	// Now, we turn managed to unmanaged.
	changes := getChanges(t,
		models{authorEmpty, authorUnmanagedManaged}, models{authorEmpty, authorUnmanaged}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelOptions")
	djangotest.AssertEqual(t, operationAt[migrations.AlterModelOptions](t, changes, "testapp", 0, 0),
		migrations.AlterModelOptions{Name: "AuthorUnmanaged", Unmanaged: true})
}

// #23415 - The autodetector must correctly deal with custom FK on unmanaged
// models.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_unmanaged_custom_pk
func TestUnmanagedCustomPK(t *testing.T) {
	for _, author := range []*migrations.ModelState{authorUnmanagedDefaultPK, authorUnmanagedCustomPK} {
		changes := getChanges(t, nil, models{author, book}, nil)
		// The model the FK on the book model points to.
		fk := operationAt[migrations.CreateModel](t, changes, "otherapp", 0, 0).Fields[2]
		djangotest.AssertEqual(t, fk.Name, "Author")
		djangotest.AssertEqual(t, fk.RelTo, "testapp.Author")
	}
}

// No Django test exists: an unmanaged model gets its CreateModel without its
// relation fields, indexes and unique-together sets, and no operation that
// changes the database follows.
func TestUnmanagedCreateLeavesOutRelationsAndIndexes(t *testing.T) {
	unmanagedBook := variant(book, func(m *migrations.ModelState) {
		m.Unmanaged = true
		m.Indexes = []migrations.Index{{Name: "book_title_idx", Fields: []string{"Title"}}}
		m.UniqueTogether = [][]string{{"Author", "Title"}}
	})
	changes := getChanges(t, models{authorEmpty}, models{authorEmpty, unmanagedBook}, nil)
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "otherapp", 0, 0),
		migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{idField, titleField}, Unmanaged: true})
}

// No Django test exists: the fields of a kept unmanaged model are not
// compared, its table is.
func TestUnmanagedKeptModelComparesTableOnly(t *testing.T) {
	before := variant(authorName, func(m *migrations.ModelState) { m.Unmanaged = true })
	after := variant(authorEmpty, func(m *migrations.ModelState) { m.Unmanaged = true; m.Table = "author_one" })
	changes := getChanges(t, models{before}, models{after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterModelTable")
}

// The Go migrations record one model option, Unmanaged; the test sets it
// where Django sets verbose_name_plural.
//
// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_alter_model_options
func TestOptimizerCreateAlterModelOptions(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.CreateModel{Name: "Foo"},
		migrations.AlterModelOptions{Name: "Foo", Unmanaged: true},
	}, []migrations.Operation{
		migrations.CreateModel{Name: "Foo", Unmanaged: true},
	})
}

// Django removes verbose_name; the Go test removes Unmanaged.
//
// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_model_and_remove_model_options
func TestOptimizerCreateModelAndRemoveModelOptions(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.CreateModel{Name: "MyModel", Unmanaged: true},
		migrations.AlterModelOptions{Name: "MyModel"},
	}, []migrations.Operation{
		migrations.CreateModel{Name: "MyModel"},
	})
}

// No Django test exists: a later AlterModelOptions or DeleteModel replaces an
// AlterModelOptions of the same model.
func TestOptimizerAlterModelOptionsReplaced(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.AlterModelOptions{Name: "Foo", Unmanaged: true},
		migrations.AlterModelOptions{Name: "Foo"},
	}, []migrations.Operation{
		migrations.AlterModelOptions{Name: "Foo"},
	})
	assertOptimizesTo(t, []migrations.Operation{
		migrations.AlterModelOptions{Name: "Foo", Unmanaged: true},
		migrations.DeleteModel{Name: "Foo"},
	}, []migrations.Operation{
		migrations.DeleteModel{Name: "Foo"},
	})
}

// CreateModel creates no table for an unmanaged model.
//
// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_create_unmanaged_model
//
// Go: Django's test creates a proxy model, which the Go migrations do not
// record; the Go test creates the unmanaged model the test is named after.
// The description has no "proxy".
func TestCreateUnmanagedModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_crummo", testModelOptions{})
		// Test the state alteration.
		operation := migrations.CreateModel{
			Name: "UnmanagedPony", Fields: []migrations.FieldState{idField}, Unmanaged: true,
		}
		djangotest.AssertEqual(t, operation.Describe(), "Create model UnmanagedPony")
		newState := stateForwards(t, "test_crummo", projectState, operation)
		djangotest.AssertEqual(t, modelOf(t, newState, "test_crummo", "UnmanagedPony").Unmanaged, true)
		// Test the database alteration.
		unmanagedTable, ponyTable := "test_crummo_unmanagedpony", "test_crummo_pony"
		djangotest.AssertTableNotExists(t, db, unmanagedTable)
		djangotest.AssertTableExists(t, db, ponyTable)
		databaseForwards(t, db, "test_crummo", operation, projectState, newState)
		djangotest.AssertTableNotExists(t, db, unmanagedTable)
		djangotest.AssertTableExists(t, db, ponyTable)
		// And test reversal.
		databaseBackwards(t, db, "test_crummo", operation, newState, projectState)
		djangotest.AssertTableNotExists(t, db, unmanagedTable)
		djangotest.AssertTableExists(t, db, ponyTable)
	})
}

// ponyState returns the state with the model Pony of app, without its table.
func ponyState(t *testing.T, app string, unmanaged bool) *migrations.ProjectState {
	t.Helper()
	return stateForwards(t, app, migrations.NewProjectState(), migrations.CreateModel{
		Name:      "Pony",
		Fields:    []migrations.FieldState{idField, pinkField, weightField},
		Unmanaged: unmanaged,
	})
}

// Tests the AlterModelOptions operation.
//
// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_model_options
//
// Go: the operation sets Unmanaged where Django's sets permissions. It
// changes the state only, so the test needs no table.
func TestAlterModelOptions(t *testing.T) {
	projectState := ponyState(t, "test_almoop", false)
	// Test the state alteration (no DB alteration to test).
	operation := migrations.AlterModelOptions{Name: "Pony", Unmanaged: true}
	djangotest.AssertEqual(t, operation.Describe(), "Change Meta options on Pony")
	djangotest.AssertEqual(t, migrations.FormattedDescription(operation), "~ Change Meta options on Pony")
	djangotest.AssertEqual(t, operation.NameFragment(), "alter_pony_options")
	newState := stateForwards(t, "test_almoop", projectState, operation)
	djangotest.AssertEqual(t, modelOf(t, projectState, "test_almoop", "Pony").Unmanaged, false)
	djangotest.AssertEqual(t, modelOf(t, newState, "test_almoop", "Pony").Unmanaged, true)
}

// The AlterModelOptions operation removes keys from the dict (#23121).
//
// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_model_options_emptying
//
// Go: the empty operation sets Unmanaged back to false.
func TestAlterModelOptionsEmptying(t *testing.T) {
	projectState := ponyState(t, "test_almoop", true)
	// Test the state alteration (no DB alteration to test).
	operation := migrations.AlterModelOptions{Name: "Pony"}
	djangotest.AssertEqual(t, operation.Describe(), "Change Meta options on Pony")
	newState := stateForwards(t, "test_almoop", projectState, operation)
	djangotest.AssertEqual(t, modelOf(t, projectState, "test_almoop", "Pony").Unmanaged, true)
	djangotest.AssertEqual(t, modelOf(t, newState, "test_almoop", "Pony").Unmanaged, false)
}

// No Django test exists: the operations on an unmanaged model change no
// table.
func TestUnmanagedModelOperationsChangeNoTable(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		// The table exists but belongs to the database.
		mustExec(t, db, "CREATE TABLE test_unop_pony (id integer PRIMARY KEY, pink integer)")
		t.Cleanup(func() { _ = execSQL(db, "DROP TABLE test_unop_pony") })
		projectState := stateForwards(t, "test_unop", migrations.NewProjectState(), migrations.CreateModel{
			Name: "Pony", Fields: []migrations.FieldState{idField, pinkField}, Unmanaged: true,
		})
		for _, operation := range []migrations.Operation{
			migrations.AddField{Model: "Pony", Field: weightField},
			migrations.RemoveField{Model: "Pony", Field: "Pink"},
			migrations.AlterModelTable{Name: "Pony", Table: "test_unop_pony_2"},
			migrations.DeleteModel{Name: "Pony"},
		} {
			newState := stateForwards(t, "test_unop", projectState, operation)
			databaseForwards(t, db, "test_unop", operation, projectState, newState)
			djangotest.AssertTableExists(t, db, "test_unop_pony")
			djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM test_unop_pony WHERE pink = 1"), int64(0))
		}
	})
}

// No Django test exists: the writer writes Unmanaged on CreateModel and
// AlterModelOptions.
func TestWriteUnmanagedOperations(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField}, Unmanaged: true},
			migrations.AlterModelOptions{Name: "Pony"},
			migrations.AlterModelOptions{Name: "Pony", Unmanaged: true},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, "\t\t\t\tUnmanaged: true,\n\t\t\t},")
	assertContains(t, src, `migrations.AlterModelOptions{Name: "Pony"},`)
	assertContains(t, src, `migrations.AlterModelOptions{Name: "Pony", Unmanaged: true},`)
}
