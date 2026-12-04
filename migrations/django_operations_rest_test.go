package migrations_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_create_model_with_duplicate_base: Go's CreateModel has no bases; a multi-table child is a model with a one-to-one primary key.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_create_model_with_duplicate_manager_name: the migration state records no managers.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_create_proxy_model: the migration state has no proxy models; StateFromRegistry leaves them out because they have no table.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_create_model_managers: the migration state records no managers.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_delete_proxy_model: the migration state has no proxy models.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_model_managers: the migration state records no managers, so there is no AlterModelManagers.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_model_managers_emptying: the migration state records no managers, so there is no AlterModelManagers.
// No Go counterpart: tests/migrations/test_operations.py::TestCreateModel.test_references_model_mixin: Go's CreateModel has no bases, so a mixin cannot be referenced.

// shetlandPonyOperation is the CreateModel of the multi-table child of Pony
// in Django's test_create_model_inheritance and set_up_test_model. The state
// has no bases: the child is a model whose primary key is a one-to-one field
// to its parent.
func shetlandPonyOperation(app string) migrations.CreateModel {
	ponyPtr := fkField("PonyPtr", "pony_ptr_id", app+".Pony")
	ponyPtr.RelKind, ponyPtr.PrimaryKey = orm.RelO2O, true
	return migrations.CreateModel{
		Name: "ShetlandPony",
		Fields: []migrations.FieldState{
			ponyPtr,
			{Name: "Cuteness", Column: "cuteness", Kind: orm.KindInt, Default: int64(1)},
		},
	}
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_create_model_inheritance
//
// Go: the state has no bases. The child is a model whose primary key is a
// one-to-one field to its parent, the parent link Django adds.
func TestCreateModelInheritance(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_crmoih", testModelOptions{})
		// Test the state alteration.
		operation := shetlandPonyOperation("test_crmoih")
		newState := stateForwards(t, "test_crmoih", projectState, operation)
		modelOf(t, newState, "test_crmoih", "ShetlandPony")
		// Test the database alteration.
		djangotest.AssertTableNotExists(t, db, "test_crmoih_shetlandpony")
		databaseForwards(t, db, "test_crmoih", operation, projectState, newState)
		djangotest.AssertTableExists(t, db, "test_crmoih_shetlandpony")
		// And test reversal.
		databaseBackwards(t, db, "test_crmoih", operation, newState, projectState)
		djangotest.AssertTableNotExists(t, db, "test_crmoih_shetlandpony")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_delete_mti_model
func TestDeleteMTIModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_dlmtimo", testModelOptions{mtiModel: true})
		// Test the state alteration.
		operation := migrations.DeleteModel{Name: "ShetlandPony"}
		newState := stateForwards(t, "test_dlmtimo", projectState, operation)
		modelOf(t, projectState, "test_dlmtimo", "ShetlandPony")
		if _, ok := newState.Model("test_dlmtimo", "ShetlandPony"); ok {
			t.Error("ShetlandPony is still in the new state")
		}
		// Test the database alteration.
		djangotest.AssertTableExists(t, db, "test_dlmtimo_pony")
		djangotest.AssertTableExists(t, db, "test_dlmtimo_shetlandpony")
		djangotest.AssertColumnExists(t, db, "test_dlmtimo_shetlandpony", "pony_ptr_id")
		databaseForwards(t, db, "test_dlmtimo", operation, projectState, newState)
		djangotest.AssertTableExists(t, db, "test_dlmtimo_pony")
		djangotest.AssertTableNotExists(t, db, "test_dlmtimo_shetlandpony")
		// And test reversal.
		databaseBackwards(t, db, "test_dlmtimo", operation, newState, projectState)
		djangotest.AssertTableExists(t, db, "test_dlmtimo_pony")
		djangotest.AssertTableExists(t, db, "test_dlmtimo_shetlandpony")
		djangotest.AssertColumnExists(t, db, "test_dlmtimo_shetlandpony", "pony_ptr_id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_model_with_superclass_fk
func TestRenameModelWithSuperclassFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_rmwsc", testModelOptions{relatedModel: true, mtiModel: true})
		// Test the state alteration.
		operation := migrations.RenameModel{OldName: "ShetlandPony", NewName: "LittleHorse"}
		djangotest.AssertEqual(t, operation.Describe(), "Rename model ShetlandPony to LittleHorse")
		newState := stateForwards(t, "test_rmwsc", projectState, operation)
		if _, ok := newState.Model("test_rmwsc", "ShetlandPony"); ok {
			t.Error("ShetlandPony is still in the new state")
		}
		modelOf(t, newState, "test_rmwsc", "LittleHorse")
		// RenameModel shouldn't repoint the superclass's relations, only
		// local ones.
		djangotest.AssertEqual(t, fieldOf(t, newState, "test_rmwsc", "Rider", "Pony").RelTo,
			fieldOf(t, projectState, "test_rmwsc", "Rider", "Pony").RelTo)
		// Before running the migration we have a table for Shetland Pony,
		// not Little Horse.
		djangotest.AssertTableExists(t, db, "test_rmwsc_shetlandpony")
		djangotest.AssertTableNotExists(t, db, "test_rmwsc_littlehorse")
		// And the foreign key on rider points to pony, not shetland pony.
		djangotest.AssertFKExists(t, db, "test_rmwsc_rider", "pony_id", "test_rmwsc_pony", "id")
		djangotest.AssertFKNotExists(t, db, "test_rmwsc_rider", "pony_id", "test_rmwsc_shetlandpony", "id")
		databaseForwards(t, db, "test_rmwsc", operation, projectState, newState)
		// Now we have a little horse table, not shetland pony.
		djangotest.AssertTableNotExists(t, db, "test_rmwsc_shetlandpony")
		djangotest.AssertTableExists(t, db, "test_rmwsc_littlehorse")
		// But the foreign keys still point at pony, not little horse.
		djangotest.AssertFKExists(t, db, "test_rmwsc_rider", "pony_id", "test_rmwsc_pony", "id")
		djangotest.AssertFKNotExists(t, db, "test_rmwsc_rider", "pony_id", "test_rmwsc_littlehorse", "id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_model_with_m2m_models_in_different_apps_with_same_name
//
// Go: the rows go in with SQL, as the state renders no models.
func TestRenameModelWithM2MModelsInDifferentAppsWithSameName(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app1, app2 = "test_rmw_m2m_1", "test_rmw_m2m_2"
		projectState := applyOps(t, db, app1, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField}},
		)
		projectState = applyOps(t, db, app2, projectState,
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{
				idField, m2mField("Riders", app1+".Rider"),
			}},
		)
		m2mTable := app2 + "_rider_riders"
		djangotest.AssertColumnExists(t, db, m2mTable, "from_rider_id")
		djangotest.AssertColumnExists(t, db, m2mTable, "to_rider_id")
		mustExec(t, db, "INSERT INTO "+app1+"_rider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app2+"_rider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+m2mTable+" (from_rider_id, to_rider_id) VALUES (1, 1)")
		// Rename model.
		projectState2 := projectState.Clone()
		applyOps(t, db, app2, projectState, migrations.RenameModel{OldName: "Rider", NewName: "Pony"})
		m2mTable = app2 + "_pony_riders"
		djangotest.AssertColumnExists(t, db, m2mTable, "pony_id")
		djangotest.AssertColumnExists(t, db, m2mTable, "rider_id")
		mustExec(t, db, "INSERT INTO "+app1+"_rider (id) VALUES (2)")
		mustExec(t, db, "INSERT INTO "+app2+"_pony (id) VALUES (2)")
		mustExec(t, db, "INSERT INTO "+m2mTable+" (pony_id, rider_id) VALUES (2, 2)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app1+"_rider"), 2)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app2+"_pony"), 2)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+m2mTable), 2)
		// Reversal.
		unapplyOps(t, db, app2, projectState2, migrations.RenameModel{OldName: "Rider", NewName: "Pony"})
		m2mTable = app2 + "_rider_riders"
		djangotest.AssertColumnExists(t, db, m2mTable, "to_rider_id")
		djangotest.AssertColumnExists(t, db, m2mTable, "from_rider_id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_model_with_db_table_rename_m2m
//
// Go: the rows go in with SQL, as the state renders no models.
func TestRenameModelWithDBTableRenameM2M(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rmwdbrm2m"
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Pony", Table: "pony", Fields: []migrations.FieldState{
				idField, m2mField("Riders", app+".Rider"),
			}},
		)
		applyOps(t, db, app, projectState, migrations.RenameModel{OldName: "Pony", NewName: "PinkPony"})
		mustExec(t, db, "INSERT INTO pony (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app+"_rider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO pony_riders (pinkpony_id, rider_id) VALUES (1, 1)")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_m2m_through_model
//
// Go: the rows go in with SQL, as the state renders no models.
func TestRenameM2MThroughModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rename_through"
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{
				idField, fkField("Rider", "rider_id", app+".Rider"), fkField("Pony", "pony_id", app+".Pony"),
			}},
			migrations.AddField{Model: "Pony", Field: m2mThroughField("Riders", app+".Rider", app+".PonyRider")},
		)
		mustExec(t, db, "INSERT INTO "+app+"_pony (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app+"_rider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app+"_ponyrider (pony_id, rider_id) VALUES (1, 1)")

		applyOps(t, db, app, projectState, migrations.RenameModel{OldName: "PonyRider", NewName: "PonyRider2"})
		mustExec(t, db, "INSERT INTO "+app+"_rider (id) VALUES (2)")
		mustExec(t, db, "INSERT INTO "+app+"_ponyrider2 (pony_id, rider_id) VALUES (1, 2)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app+"_pony"), 1)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app+"_rider"), 2)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app+"_ponyrider2"), 2)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM "+app+"_ponyrider2 WHERE pony_id = ?", 1), 2)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_m2m_model_after_rename_field
//
// Go: the rows go in with SQL, as the state renders no models.
func TestRenameM2MModelAfterRenameField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rename_multiple"
		applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField, charField("Name", "name", 20)}},
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField, fkField("Pony", "pony_id", app+".Pony")}},
			migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{idField, m2mField("Riders", app+".Rider")}},
			migrations.RenameField{Model: "Pony", OldName: "Name", NewName: "FancyName", Column: "fancy_name"},
			migrations.RenameModel{OldName: "Rider", NewName: "Jockey"},
		)
		// No "no such column" error means the column was renamed correctly.
		mustExec(t, db, "INSERT INTO "+app+"_pony (id, fancy_name) VALUES (1, ?)", "a good name")
		mustExec(t, db, "INSERT INTO "+app+"_jockey (id, pony_id) VALUES (1, 1)")
		mustExec(t, db, "INSERT INTO "+app+"_ponyrider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app+"_ponyrider_riders (ponyrider_id, jockey_id) VALUES (1, 1)")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_m2m_field_with_2_references
//
// Go: the rows go in with SQL, as the state renders no models.
func TestRenameM2MFieldWith2References(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rename_many_refs"
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Person", Fields: []migrations.FieldState{idField, charField("Name", "name", 255)}},
			migrations.CreateModel{Name: "Relation", Fields: []migrations.FieldState{
				idField, fkField("Child", "child_id", app+".Person"), fkField("Parent", "parent_id", app+".Person"),
			}},
			migrations.AddField{Model: "Person", Field: m2mThroughField("ParentsOrChildren", app+".Person", app+".Relation")},
		)
		mustExec(t, db, "INSERT INTO "+app+"_person (id, name) VALUES (1, ?)", "John Doe")
		mustExec(t, db, "INSERT INTO "+app+"_person (id, name) VALUES (2, ?)", "Jane Smith")
		mustExec(t, db, "INSERT INTO "+app+"_relation (child_id, parent_id) VALUES (2, 1)")
		djangotest.AssertTableExists(t, db, app+"_person")
		djangotest.AssertTableNotExists(t, db, app+"_other")

		applyOps(t, db, app, projectState, migrations.RenameModel{OldName: "Person", NewName: "Other"})
		djangotest.AssertTableNotExists(t, db, app+"_person")
		djangotest.AssertTableExists(t, db, app+"_other")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_binaryfield
//
// Go: the pony goes in and comes back with SQL, as the state renders no
// models.
func TestAddBinaryField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_adbinfl", testModelOptions{})
		mustExec(t, db, "INSERT INTO test_adbinfl_pony (id, pink, weight) VALUES (1, 3, 42)")
		binary := func(name string, def []byte) migrations.AddField {
			return migrations.AddField{Model: "Pony", Field: migrations.FieldState{
				Name: name, Column: strings.ToLower(name), Kind: orm.KindBinary, Default: def,
			}}
		}
		applyOps(t, db, "test_adbinfl", projectState,
			binary("Blob", []byte("some text")),
			binary("Empty", []byte{}),
			// If not properly quoted digits would be interpreted as an int.
			binary("Digits", []byte("42")),
			// Manual quoting is fragile and could trip on quotes.
			binary("Quotes", []byte(`"'"`)),
		)
		var blob, empty, digits, quotes []byte
		row := db.SQL().QueryRowContext(context.Background(),
			"SELECT blob, empty, digits, quotes FROM test_adbinfl_pony WHERE id = 1")
		if err := row.Scan(&blob, &empty, &digits, &quotes); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, string(blob), "some text")
		djangotest.AssertEqual(t, string(empty), "")
		djangotest.AssertEqual(t, string(digits), "42")
		djangotest.AssertEqual(t, string(quotes), `"'"`)
	})
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_field_foreignobject_noop: the ORM has no ForeignObject with from_fields and to_fields.

// assertColumnTypesEqual asserts that every column has the type of the first
// one, Django's assertIdTypeEqualsFkType. The columns after the first are
// foreign keys and stay NOT NULL.
func assertColumnTypesEqual(t *testing.T, db *orm.DB, columns ...[2]string) {
	t.Helper()
	want := columnType(t, db, columns[0][0], columns[0][1])
	for _, c := range columns[1:] {
		if got := columnType(t, db, c[0], c[1]); got != want {
			t.Errorf("type of %s.%s = %q, want %q as %s.%s", c[0], c[1], got, want, columns[0][0], columns[0][1])
		}
		djangotest.AssertColumnNotNull(t, db, c[0], c[1])
	}
}

// floatPK is the primary key of Django's AlterField(..., FloatField(primary_key=True)).
var floatPK = migrations.FieldState{Name: "ID", Column: "id", Kind: orm.KindFloat, PrimaryKey: true}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_pk_fk
//
// Go: Django compares the NULL settings too. SQLite reports the key
// INTEGER PRIMARY KEY AUTOINCREMENT as nullable, so only the foreign keys
// are checked to be NOT NULL.
func TestAlterFieldPKFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alflpkfk"
		projectState := setUpTestModel(t, db, app, testModelOptions{relatedModel: true})
		projectState = applyOps(t, db, app, projectState,
			migrations.CreateModel{Name: "Stable", Fields: []migrations.FieldState{idField, m2mField("Ponies", app+".Pony")}},
			migrations.AddField{Model: "Pony", Field: m2mField("Stables", app+".Stable")},
		)
		// Test the state alteration.
		operation := migrations.AlterField{Model: "Pony", Field: floatPK}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, projectState, app, "Pony", "ID").Kind, orm.KindAuto)
		djangotest.AssertEqual(t, fieldOf(t, newState, app, "Pony", "ID").Kind, orm.KindFloat)
		assertIDTypeEqualsFKType := func() {
			t.Helper()
			assertColumnTypesEqual(t, db,
				[2]string{app + "_pony", "id"},
				[2]string{app + "_rider", "pony_id"},
				[2]string{app + "_pony_stables", "pony_id"},
				[2]string{app + "_stable_ponies", "pony_id"},
			)
		}
		assertIDTypeEqualsFKType()
		// Test the database alteration.
		databaseForwards(t, db, app, operation, projectState, newState)
		assertIDTypeEqualsFKType()
		djangotest.AssertFKExists(t, db, app+"_pony_stables", "pony_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_stable_ponies", "pony_id", app+"_pony", "id")
		// And test reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertIDTypeEqualsFKType()
		djangotest.AssertFKExists(t, db, app+"_pony_stables", "pony_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_stable_ponies", "pony_id", app+"_pony", "id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_pk_mti_fk
//
// Go: the auto key is already 64-bit, Django's BigAutoField, so the key
// becomes a float key to change its type.
func TestAlterFieldPKMTIFK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alflpkmtifk"
		projectState := setUpTestModel(t, db, app, testModelOptions{mtiModel: true})
		projectState = applyOps(t, db, app, projectState,
			migrations.CreateModel{Name: "ShetlandRider", Fields: []migrations.FieldState{
				idField, fkField("Pony", "pony_id", app+".ShetlandPony"),
			}},
		)
		operation := migrations.AlterField{Model: "Pony", Field: floatPK}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, newState, app, "Pony", "ID").Kind, orm.KindFloat)
		assertIDTypeEqualsMTIFKType := func() {
			t.Helper()
			assertColumnTypesEqual(t, db,
				[2]string{app + "_pony", "id"},
				[2]string{app + "_shetlandpony", "pony_ptr_id"},
				[2]string{app + "_shetlandrider", "pony_id"},
			)
		}
		assertIDTypeEqualsMTIFKType()
		// Alter primary key.
		databaseForwards(t, db, app, operation, projectState, newState)
		assertIDTypeEqualsMTIFKType()
		djangotest.AssertFKExists(t, db, app+"_shetlandpony", "pony_ptr_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_shetlandrider", "pony_id", app+"_shetlandpony", "pony_ptr_id")
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertIDTypeEqualsMTIFKType()
		djangotest.AssertFKExists(t, db, app+"_shetlandpony", "pony_ptr_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_shetlandrider", "pony_id", app+"_shetlandpony", "pony_ptr_id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_pk_mti_and_fk_to_base
//
// Go: the auto key is already 64-bit, Django's BigAutoField, so the key
// becomes a float key to change its type.
func TestAlterFieldPKMTIAndFKToBase(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alflpkmtiftb"
		projectState := setUpTestModel(t, db, app, testModelOptions{mtiModel: true, relatedModel: true})
		operation := migrations.AlterField{Model: "Pony", Field: floatPK}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, newState, app, "Pony", "ID").Kind, orm.KindFloat)
		assertIDTypeEqualsMTIFKType := func() {
			t.Helper()
			assertColumnTypesEqual(t, db,
				[2]string{app + "_pony", "id"},
				[2]string{app + "_shetlandpony", "pony_ptr_id"},
				[2]string{app + "_rider", "pony_id"},
			)
		}
		assertIDTypeEqualsMTIFKType()
		// Alter primary key.
		databaseForwards(t, db, app, operation, projectState, newState)
		assertIDTypeEqualsMTIFKType()
		djangotest.AssertFKExists(t, db, app+"_shetlandpony", "pony_ptr_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_rider", "pony_id", app+"_pony", "id")
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertIDTypeEqualsMTIFKType()
		djangotest.AssertFKExists(t, db, app+"_shetlandpony", "pony_ptr_id", app+"_pony", "id")
		djangotest.AssertFKExists(t, db, app+"_rider", "pony_id", app+"_pony", "id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_id_pk_to_uuid_pk
func TestAlterIDPKToUUIDPK(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alidpktuuidpk"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		// Add UUID field.
		projectState = applyOps(t, db, app, projectState, migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "UUID", Column: "uuid", Kind: orm.KindUUID,
		}})
		// Remove ID.
		projectState = applyOps(t, db, app, projectState, migrations.RemoveField{Model: "Pony", Field: "ID"})
		djangotest.AssertColumnNotExists(t, db, app+"_pony", "id")
		// Rename to ID.
		projectState = applyOps(t, db, app, projectState,
			migrations.RenameField{Model: "Pony", OldName: "UUID", NewName: "ID", Column: "id"})
		djangotest.AssertColumnNotExists(t, db, app+"_pony", "uuid")
		djangotest.AssertColumnExists(t, db, app+"_pony", "id")
		// Change to a primary key.
		applyOps(t, db, app, projectState, migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "ID", Column: "id", Kind: orm.KindUUID, PrimaryKey: true,
		}})
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_pk_fk_char_to_int
//
// Go: a foreign key carries the type of the key it refers to, so the parent
// key of Child is a char column of 255 characters.
func TestAlterFieldPKFKCharToInt(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "alter_field_pk_fk_char_to_int"
		parent := fkField("Parent", "parent_id", app+".Parent")
		parent.Kind, parent.MaxLength = orm.KindChar, 255
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Parent", Fields: []migrations.FieldState{charPK("ID", "id")}},
			migrations.CreateModel{Name: "Child", Fields: []migrations.FieldState{idField, parent}},
		)
		applyOps(t, db, app, projectState, migrations.AlterField{Model: "Parent", Field: migrations.FieldState{
			Name: "ID", Column: "id", Kind: orm.KindBigInt, PrimaryKey: true,
		}})
	})
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_field_index_together: Go models have no index_together.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_field_add_non_nullable_field_with_composite_pk: composite primary keys are out of scope.

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_index
//
// Go: the statements are counted with CollectSQL instead of
// assertNumQueries: PostgreSQL renames the index, SQLite, which has no
// can_rename_index, drops it and creates it again. The writer output stands
// in for deconstruct.
func TestRenameIndex(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rnin"
		projectState := setUpTestModel(t, db, app, testModelOptions{index: true})
		tableName := app + "_pony"
		djangotest.AssertIndexNameExists(t, db, tableName, "pony_pink_idx")
		djangotest.AssertIndexNameNotExists(t, db, tableName, "new_pony_test_idx")
		operation := migrations.RenameIndex{Model: "Pony", NewName: "new_pony_test_idx", OldName: "pony_pink_idx"}
		djangotest.AssertEqual(t, operation.Describe(), "Rename index pony_pink_idx on Pony to new_pony_test_idx")
		djangotest.AssertEqual(t, migrations.FormattedDescription(operation),
			"~ Rename index pony_pink_idx on Pony to new_pony_test_idx")
		djangotest.AssertEqual(t, operation.NameFragment(), "rename_pony_pink_idx_new_pony_test_idx")

		newState := stateForwards(t, app, projectState, operation)
		// Rename index.
		expectedQueries := 1
		if db.Dialect().Name() == "sqlite" {
			expectedQueries = 2
		}
		djangotest.AssertEqual(t, len(collectForwards(t, db, app, operation, projectState, newState)), expectedQueries)
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertIndexNameNotExists(t, db, tableName, "pony_pink_idx")
		djangotest.AssertIndexNameExists(t, db, tableName, "new_pony_test_idx")
		// Reversal.
		djangotest.AssertEqual(t, len(collectBackwards(t, db, app, operation, newState, projectState)), expectedQueries)
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertIndexNameExists(t, db, tableName, "pony_pink_idx")
		djangotest.AssertIndexNameNotExists(t, db, tableName, "new_pony_test_idx")
		// Deconstruction.
		assertContains(t, renderOperation(t, operation),
			`migrations.RenameIndex{Model: "Pony", OldName: "pony_pink_idx", NewName: "new_pony_test_idx"}`)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_index_arguments
//
// Go: there is no old_fields form, so the arguments cannot conflict. A
// RenameIndex without an old name fails when it changes the state.
func TestRenameIndexArguments(t *testing.T) {
	state := migrations.NewProjectState()
	err := migrations.RenameIndex{Model: "Pony", NewName: "new_idx_name"}.StateForwards("test_rnin", state)
	if err == nil || !strings.Contains(err.Error(), "RenameIndex requires OldName and NewName to be set") {
		t.Errorf("StateForwards error = %v, want the missing OldName", err)
	}
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_index_unnamed_index: it renames an unnamed index_together index by its old_fields; Go models have no index_together.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_index_unknown_unnamed_index: it renames an unnamed index_together index by its old_fields; Go models have no index_together.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_index_unnamed_index_with_unique_index: it renames an unnamed index_together index by its old_fields; Go models have no index_together.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_rename_index_state_forwards_unnamed_index: it renames an unnamed index_together index by its old_fields; Go models have no index_together.

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_rename_index_state_forwards
//
// Go: the state renders no models. The test checks that the new state has
// the new name and the old state keeps the old one.
func TestRenameIndexStateForwards(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_rnidsf"
		projectState := setUpTestModel(t, db, app, testModelOptions{index: true})
		operation := migrations.RenameIndex{Model: "Pony", NewName: "new_pony_pink_idx", OldName: "pony_pink_idx"}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, modelOf(t, newState, app, "Pony").Indexes[0].Name, "new_pony_pink_idx")
		djangotest.AssertEqual(t, modelOf(t, projectState, app, "Pony").Indexes[0].Name, "pony_pink_idx")
	})
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_index_together: Go models have no index_together, so there is no AlterIndexTogether.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_index_together_remove: Go models have no index_together, so there is no AlterIndexTogether.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_alter_index_together_remove_with_unique_together: Go models have no index_together, so there is no AlterIndexTogether.

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_run_sql_params
//
// Go: the arguments of a statement are in RunSQL.Args at its position, and
// the placeholders are written as "?".
func TestRunSQLParams(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		projectState := setUpTestModel(t, db, "test_runsql", testModelOptions{})
		// Create the operation.
		operation := migrations.RunSQL{
			SQL:        []string{"CREATE TABLE i_love_ponies (id int, special_thing varchar(15));"},
			ReverseSQL: []string{"DROP TABLE i_love_ponies"},
		}
		paramOperation := migrations.RunSQL{
			// Forwards.
			SQL: []string{
				"INSERT INTO i_love_ponies (id, special_thing) VALUES (1, 'Django');",
				"INSERT INTO i_love_ponies (id, special_thing) VALUES (2, ?);",
				"INSERT INTO i_love_ponies (id, special_thing) VALUES (?, ?);",
			},
			Args: [][]any{nil, {"Ponies"}, {3, "Python"}},
			// Backwards.
			ReverseSQL: []string{
				"DELETE FROM i_love_ponies WHERE special_thing = 'Django';",
				"DELETE FROM i_love_ponies WHERE special_thing = 'Ponies';",
				"DELETE FROM i_love_ponies WHERE id = ? OR special_thing = ?;",
			},
			ReverseArgs: [][]any{nil, nil, {3, "Python"}},
		}
		// Make sure there's no table.
		djangotest.AssertTableNotExists(t, db, "i_love_ponies")
		newState := projectState.Clone()
		// Test the database alteration.
		databaseForwards(t, db, "test_runsql", operation, projectState, newState)
		// Test parameter passing.
		databaseForwards(t, db, "test_runsql", paramOperation, projectState, newState)
		// Make sure all the SQL was processed.
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM i_love_ponies"), 3)
		databaseBackwards(t, db, "test_runsql", paramOperation, newState, projectState)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM i_love_ponies"), 0)
		// And test reversal.
		databaseBackwards(t, db, "test_runsql", operation, newState, projectState)
		djangotest.AssertTableNotExists(t, db, "i_love_ponies")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_run_sql_params_invalid
//
// Go: Args is typed, so a statement cannot come with a malformed tuple.
// The counterpart is a RunSQL with more argument lists than statements,
// which fails in both directions.
func TestRunSQLParamsInvalid(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		projectState := setUpTestModel(t, db, "test_runsql", testModelOptions{})
		newState := projectState.Clone()
		operation := migrations.RunSQL{
			// Forwards.
			SQL:  []string{"INSERT INTO foo (bar) VALUES ('buz');"},
			Args: [][]any{nil, {"invalid"}},
			// Backwards.
			ReverseSQL:  []string{"DELETE FROM foo WHERE bar = 'buz';"},
			ReverseArgs: [][]any{nil, {"invalid"}, {"parameter count"}},
		}
		err := migrations.WithSchemaEditor(ctx, db, func(e *migrations.SchemaEditor) error {
			return operation.DatabaseForwards(ctx, "test_runsql", e, projectState, newState)
		})
		if err == nil || !strings.Contains(err.Error(), "RunSQL has 2 argument lists for 1 statements") {
			t.Errorf("DatabaseForwards error = %v, want the argument count", err)
		}
		err = migrations.WithSchemaEditor(ctx, db, func(e *migrations.SchemaEditor) error {
			return operation.DatabaseBackwards(ctx, "test_runsql", e, newState, projectState)
		})
		if err == nil || !strings.Contains(err.Error(), "RunSQL has 3 argument lists for 1 statements") {
			t.Errorf("DatabaseBackwards error = %v, want the argument count", err)
		}
	})
}

// No Django test exists: the writer writes the arguments of RunSQL with
// their types, and an argument it cannot write is an error.
func TestWriteRunSQLArgs(t *testing.T) {
	src := renderOperation(t, migrations.RunSQL{
		SQL:         []string{"SELECT 1", "SELECT ?, ?, ?, ?, ?"},
		Args:        [][]any{nil, {int64(3), "x", 1.5, true, nil}},
		ReverseSQL:  []string{"SELECT ?"},
		ReverseArgs: [][]any{{2}},
	})
	assertContains(t, src, `[][]any{nil, {int64(3), "x", float64(1.5), true, nil}},`)
	assertContains(t, src, `ReverseArgs: [][]any{{2}},`)

	_, err := migrations.RenderMigration("migrations", migrations.Migration{
		App: "migrations", Name: "0001_initial", Operations: []migrations.Operation{
			migrations.RunSQL{SQL: []string{"SELECT ?"}, Args: [][]any{{[]string{"x"}}}},
		},
	})
	if !errors.Is(err, migrations.ErrNotSerializable) {
		t.Errorf("RenderMigration error = %v, want ErrNotSerializable", err)
	}
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_run_python_invalid_reverse_code: RunGo.Reverse is a typed GoFunc, so a value that is not callable does not compile.

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_model_with_bigautofield
//
// Go: the auto key is always 64-bit, Django's BigAutoField. The rows go in
// with SQL after the models are created, instead of through a RunPython
// function with the historical models.
func TestModelWithBigAutoField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		createAuthor := migrations.CreateModel{Name: "Author", Fields: []migrations.FieldState{
			idField, charField("Name", "name", 100),
		}}
		createBook := migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{
			idField, charField("Title", "title", 100), fkField("Author", "author_id", "test_author.Author"),
		}}
		projectState := applyOps(t, db, "test_author", migrations.NewProjectState(), createAuthor)
		applyOps(t, db, "test_book", projectState, createBook)

		const big = int64(1) << 33
		mustExec(t, db, "INSERT INTO test_author_author (name) VALUES (?)", "Hemingway")
		author1 := queryInt(t, db, "SELECT id FROM test_author_author WHERE name = ?", "Hemingway")
		mustExec(t, db, "INSERT INTO test_book_book (title, author_id) VALUES (?, ?)", "Old Man and The Sea", author1)
		mustExec(t, db, "INSERT INTO test_book_book (id, title, author_id) VALUES (?, ?, ?)", big, "A farewell to arms", author1)

		mustExec(t, db, "INSERT INTO test_author_author (id, name) VALUES (?, ?)", big, "Remarque")
		mustExec(t, db, "INSERT INTO test_book_book (title, author_id) VALUES (?, ?)", "All quiet on the western front", big)
		mustExec(t, db, "INSERT INTO test_book_book (title, author_id) VALUES (?, ?)", "Arc de Triomphe", big)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM test_book_book WHERE author_id = ?", big), 2)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT COUNT(*) FROM test_book_book WHERE id = ?", big), 1)
	})
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_autofield__bigautofield_foreignfield_growth: the ORM has one auto key kind, 64-bit, so an auto key cannot grow.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_smallfield_autofield_foreignfield_growth: the ORM has one auto key kind, 64-bit, so there is no SmallAutoField to grow.
// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_smallfield_bigautofield_foreignfield_growth: the ORM has one auto key kind, 64-bit, so there is no SmallAutoField to grow.

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_separate_database_and_state2
//
// Go has no SeparateDatabaseAndState. RunSQL with StateOperations splits the
// database change from the state change in the same way: its SQL creates
// and drops the tables of Django's database operations, and the state
// operations depend on each other as in Django.
func TestSeparateDatabaseAndState2(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_separatedatabaseandstate2"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		// Create the operation.
		databaseSQL := []string{
			"CREATE TABLE iloveponies (id integer PRIMARY KEY)",
			// An integer key, not an auto key, because the table is dropped
			// right away.
			"CREATE TABLE ilovemoreponies (id integer PRIMARY KEY)",
			"DROP TABLE ilovemoreponies",
			"CREATE TABLE iloveevenmoreponies (id integer PRIMARY KEY)",
		}
		stateOperations := []migrations.Operation{
			migrations.CreateModel{Name: "SomethingElse", Table: "somethingelse", Fields: []migrations.FieldState{idField}},
			migrations.DeleteModel{Name: "SomethingElse"},
			migrations.CreateModel{
				Name: "SomethingCompletelyDifferent", Table: "somethingcompletelydifferent",
				Fields: []migrations.FieldState{idField},
			},
		}
		operation := migrations.RunSQL{
			SQL:             databaseSQL,
			ReverseSQL:      []string{"DROP TABLE iloveevenmoreponies", "DROP TABLE iloveponies"},
			StateOperations: stateOperations,
		}
		// Test the state alteration.
		newState := stateForwards(t, app, projectState, operation)
		assertModelsAndTables := func(afterDB bool) {
			t.Helper()
			// Tables and models exist, or don't, as they should.
			for _, name := range []string{"SomethingElse", "ILovePonies", "ILoveMorePonies", "ILoveEvenMorePonies"} {
				if _, ok := newState.Model(app, name); ok {
					t.Errorf("model %s is in the new state", name)
				}
			}
			djangotest.AssertEqual(t, len(modelOf(t, newState, app, "SomethingCompletelyDifferent").Fields), 1)
			djangotest.AssertTableNotExists(t, db, "somethingelse")
			djangotest.AssertTableNotExists(t, db, "somethingcompletelydifferent")
			djangotest.AssertTableNotExists(t, db, "ilovemoreponies")
			if afterDB {
				djangotest.AssertTableExists(t, db, "iloveponies")
				djangotest.AssertTableExists(t, db, "iloveevenmoreponies")
			} else {
				djangotest.AssertTableNotExists(t, db, "iloveponies")
				djangotest.AssertTableNotExists(t, db, "iloveevenmoreponies")
			}
		}
		assertModelsAndTables(false)
		// Test the database alteration.
		databaseForwards(t, db, app, operation, projectState, newState)
		assertModelsAndTables(true)
		// And test reversal.
		djangotest.AssertEqual(t, operation.Reversible(), true)
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertModelsAndTables(false)
	})
}

// No Go counterpart: tests/migrations/test_operations.py::OperationTests.test_composite_pk_operations: composite primary keys are out of scope.

// No Go counterpart: tests/migrations/test_operations.py::FieldOperationTests.test_references_field_by_from_fields: the ORM has no ForeignObject with from_fields and to_fields.

// Ported from Django: tests/migrations/test_operations.py::FieldOperationTests.test_references_field_by_through
func TestReferencesFieldByThrough(t *testing.T) {
	operation := migrations.AddField{Model: "Model", Field: m2mThroughField("Field", "migrations.Other", "migrations.Through")}
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Other", "whatever", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Through", "whatever", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Missing", "whatever", "migrations"), false)
}

// Go: the through fields are the Go names of the foreign keys.
//
// Ported from Django: tests/migrations/test_operations.py::FieldOperationTests.test_reference_field_by_through_fields
func TestReferenceFieldByThroughFields(t *testing.T) {
	field := m2mThroughField("Field", "migrations.Other", "migrations.Through")
	field.RelThroughFields = [2]string{"First", "Second"}
	operation := migrations.AddField{Model: "Model", Field: field}
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Other", "whatever", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Through", "whatever", "migrations"), false)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Through", "First", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Through", "Second", "migrations"), true)
}
