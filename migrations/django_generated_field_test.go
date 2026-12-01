package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// noVirtualGenerated is the skip message of the tests of virtual generated
// columns on PostgreSQL, Django's supports_virtual_generated_columns.
const noVirtualGenerated = "PostgreSQL does not support virtual generated columns."

// skipVirtualOnPostgres skips the test of a virtual generated column (persist
// false) on PostgreSQL.
func skipVirtualOnPostgres(t *testing.T, db *orm.DB, persist bool) {
	t.Helper()
	if !persist && isPostgres(db) {
		t.Skip(noVirtualGenerated)
	}
}

// generatedField returns a field whose column the database computes from
// expr, Django's GeneratedField(expression=expr, db_persist=persist).
func generatedField(name, column string, kind orm.Kind, expr orm.Expr, persist bool) migrations.FieldState {
	return migrations.FieldState{Name: name, Column: column, Kind: kind, Generated: new(expr), DBPersist: persist}
}

// modifiedPink returns the integer field modified_pink of Django's generated
// field operation tests, computed from expr.
func modifiedPink(expr orm.Expr, persist bool) migrations.FieldState {
	return generatedField("ModifiedPink", "modified_pink", orm.KindInt, expr, persist)
}

// assertErrorMessage fails the test unless err holds msg (Django's
// assertRaisesMessage).
func assertErrorMessage(t *testing.T, err error, msg string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Errorf("got error %v, want %q", err, msg)
	}
}

// modifyingGeneratedMessage is Django's error for an AlterField of a
// generated field of the Pony model of app.
func modifyingGeneratedMessage(app string) string {
	return "Modifying GeneratedFields is not supported - the field " +
		app + ".Pony.modified_pink must be removed and re-added with the new definition."
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_generated_field
func TestAddGeneratedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_add_generated_field"
		applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField}},
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{
				idField,
				charField("Name", "name", 20),
				fkField("Rider", "rider_id", app+".Rider"),
				generatedField("NameAndID", "name_and_id", orm.KindText, orm.Concat("name", "rider_id"), true),
			}},
		)
		mustExec(t, db, "INSERT INTO "+app+"_rider (id) VALUES (1)")
		mustExec(t, db, "INSERT INTO "+app+"_pony (id, name, rider_id) VALUES (1, 'pony', 1)")
		const query = "SELECT name_and_id FROM " + app + "_pony WHERE id = 1"
		djangotest.AssertEqual(t, queryValue[string](t, db, query), "pony1")

		mustExec(t, db, "INSERT INTO "+app+"_rider (id) VALUES (2)")
		mustExec(t, db, "UPDATE "+app+"_pony SET name = 'pony', rider_id = 2 WHERE id = 1")
		djangotest.AssertEqual(t, queryValue[string](t, db, query), "pony2")
	})
}

// testInvalidGeneratedFieldChanges is Django's
// _test_invalid_generated_field_changes.
func testInvalidGeneratedFieldChanges(t *testing.T, persist bool) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, persist)
		regular := migrations.FieldState{Name: "ModifiedPink", Column: "modified_pink", Kind: orm.KindInt, Default: int64(1)}
		generated1 := modifiedPink(orm.F("pink").Add(orm.F("pink")), persist)
		generated2 := modifiedPink(orm.F("pink").Add(orm.F("pink")).Add(orm.F("pink")), persist)
		tests := []struct {
			app        string
			add, alter migrations.FieldState
		}{
			{"test_igfc_1", regular, generated1},
			{"test_igfc_2", generated1, regular},
			{"test_igfc_3", generated1, generated2},
		}
		for _, tt := range tests {
			projectState := setUpTestModel(t, db, tt.app, testModelOptions{})
			_, err := tryApplyOps(db, tt.app, projectState,
				migrations.AddField{Model: "Pony", Field: tt.add},
				migrations.AlterField{Model: "Pony", Field: tt.alter},
			)
			assertErrorMessage(t, err, modifyingGeneratedMessage(tt.app))
		}
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_invalid_generated_field_changes_stored
func TestInvalidGeneratedFieldChangesStored(t *testing.T) {
	testInvalidGeneratedFieldChanges(t, true)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_invalid_generated_field_changes_virtual
func TestInvalidGeneratedFieldChangesVirtual(t *testing.T) {
	testInvalidGeneratedFieldChanges(t, false)
}

// testInvalidGeneratedFieldChangesOnRename is Django's
// _test_invalid_generated_field_changes_on_rename.
func testInvalidGeneratedFieldChangesOnRename(t *testing.T, persist bool) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, persist)
		const app = "test_igfcor"
		operation := migrations.AddField{Model: "Pony", Field: modifiedPink(orm.F("pink").Add(orm.F("pink")), persist)}
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		newState := stateForwards(t, app, projectState, operation)
		// Add generated column.
		databaseForwards(t, db, app, operation, projectState, newState)
		// Rename field used in the generated field.
		_, err := tryApplyOps(db, app, newState,
			migrations.RenameField{Model: "Pony", OldName: "Pink", NewName: "RenamedPink"},
			migrations.AlterField{Model: "Pony", Field: modifiedPink(orm.F("renamed_pink"), persist)},
		)
		assertErrorMessage(t, err, modifyingGeneratedMessage(app))
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_invalid_generated_field_changes_on_rename_stored
func TestInvalidGeneratedFieldChangesOnRenameStored(t *testing.T) {
	testInvalidGeneratedFieldChangesOnRename(t, true)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_invalid_generated_field_changes_on_rename_virtual
func TestInvalidGeneratedFieldChangesOnRenameVirtual(t *testing.T) {
	testInvalidGeneratedFieldChangesOnRename(t, false)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_invalid_generated_field_persistency_change
//
// Go: the test needs stored and virtual generated columns, so it runs on
// SQLite only.
func TestInvalidGeneratedFieldPersistencyChange(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, false)
		const app = "test_igfpc"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		_, err := tryApplyOps(db, app, projectState,
			migrations.AddField{Model: "Pony", Field: modifiedPink(orm.F("pink"), true)},
			migrations.AlterField{Model: "Pony", Field: modifiedPink(orm.F("pink"), false)},
		)
		assertErrorMessage(t, err, modifyingGeneratedMessage(app))
	})
}

// testAddGeneratedField is Django's _test_add_generated_field.
func testAddGeneratedField(t *testing.T, persist bool) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, persist)
		const app = "test_agf"
		operation := migrations.AddField{Model: "Pony", Field: modifiedPink(orm.F("pink").Add(orm.F("pink")), persist)}
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
		// Add generated column.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnExists(t, db, app+"_pony", "modified_pink")
		mustExec(t, db, "INSERT INTO "+app+"_pony (id, pink, weight) VALUES (1, 5, 3)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT modified_pink FROM "+app+"_pony WHERE id = 1"), 10)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnNotExists(t, db, app+"_pony", "modified_pink")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_generated_field_stored
func TestAddGeneratedFieldStored(t *testing.T) {
	testAddGeneratedField(t, true)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_generated_field_virtual
func TestAddGeneratedFieldVirtual(t *testing.T) {
	testAddGeneratedField(t, false)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_generated_field_changes_output_field
func TestGeneratedFieldChangesOutputField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_gfcof"
		operation := migrations.AddField{Model: "Pony", Field: modifiedPink(orm.F("pink").Add(orm.F("pink")), true)}
		fromState := setUpTestModel(t, db, app, testModelOptions{})
		toState := stateForwards(t, app, fromState, operation)
		// Add generated column.
		databaseForwards(t, db, app, operation, fromState, toState)
		// Update output_field used in the generated field.
		decimal := modifiedPink(orm.F("pink").Add(orm.F("pink")), true)
		decimal.Kind, decimal.MaxDigits, decimal.DecimalPlaces = orm.KindDecimal, 16, 2
		alter := migrations.AlterField{Model: "Pony", Field: decimal}
		fromState = toState.Clone()
		toState = applyOps(t, db, app, fromState, alter)
		databaseForwards(t, db, app, alter, fromState, toState)
	})
}

// testRemoveGeneratedField is Django's _test_remove_generated_field.
func testRemoveGeneratedField(t *testing.T, persist bool) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, persist)
		const app = "test_rgf"
		operation := migrations.AddField{Model: "Pony", Field: modifiedPink(orm.F("pink").Add(orm.F("pink")), persist)}
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
		// Add generated column.
		databaseForwards(t, db, app, operation, projectState, newState)
		projectState = newState
		remove := migrations.RemoveField{Model: "Pony", Field: "ModifiedPink"}
		newState = stateForwards(t, app, projectState, remove)
		// Remove generated column.
		databaseForwards(t, db, app, remove, projectState, newState)
		djangotest.AssertColumnNotExists(t, db, app+"_pony", "modified_pink")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_remove_generated_field_stored
func TestRemoveGeneratedFieldStored(t *testing.T) {
	testRemoveGeneratedField(t, true)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_remove_generated_field_virtual
func TestRemoveGeneratedFieldVirtual(t *testing.T) {
	testRemoveGeneratedField(t, false)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_field_after_generated_field
//
// Go: the rows are written with SQL, which names the values of pink and
// static the way Django's objects.create writes the Python defaults.
func TestAddFieldAfterGeneratedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_adfagf"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation1 := migrations.AddField{Model: "Pony", Field: generatedField(
			"Generated", "generated", orm.KindInt, orm.Value(int64(1)), true)}
		operation2 := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Static", Column: "static", Kind: orm.KindInt, Default: int64(2),
		}}
		newState := stateForwards(t, app, projectState, operation1)
		databaseForwards(t, db, app, operation1, projectState, newState)
		projectState = newState
		mustExec(t, db, "INSERT INTO "+app+"_pony (id, pink, weight) VALUES (1, 3, 20)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT generated FROM "+app+"_pony WHERE id = 1"), 1)
		newState = stateForwards(t, app, projectState, operation2)
		databaseForwards(t, db, app, operation2, projectState, newState)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT generated FROM "+app+"_pony WHERE id = 1"), 1)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT static FROM "+app+"_pony WHERE id = 1"), 2)
		mustExec(t, db, "INSERT INTO "+app+"_pony (id, pink, weight, static) VALUES (2, 3, 20, 2)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT generated FROM "+app+"_pony WHERE id = 2"), 1)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT static FROM "+app+"_pony WHERE id = 2"), 2)
	})
}

// Ported from Django: tests/migrations/test_operations.py::FieldOperationTests.test_references_field_by_generated_field
func TestReferencesFieldByGeneratedField(t *testing.T) {
	operation := migrations.AddField{Model: "Model", Field: generatedField(
		"Field", "field", orm.KindInt, orm.F("foo").Add(orm.F("bar")), true)}
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Model", "foo", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Model", "bar", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Model", "alien", "migrations"), false)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Other", "foo", "migrations"), false)
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_field_before_generated_field
func TestAutodetectorAddFieldBeforeGeneratedField(t *testing.T) {
	expression := orm.Concat(orm.Lower("name"), orm.Lower("surname"))
	initial := model("testapp", "Author", idField, charField("Name", "name", 20))
	updated := model("testapp", "Author", idField,
		charField("Name", "name", 20),
		charField("Surname", "surname", 20),
		migrations.FieldState{
			Name: "LowerFullName", Column: "lower_full_name", Kind: orm.KindChar, MaxLength: 30,
			Generated: new(expression), DBPersist: true,
		},
	)
	changes := getChanges(t, models{initial}, models{updated}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AddField", "AddField")
	op := operationAt[migrations.AddField](t, changes, "testapp", 0, 1)
	djangotest.AssertEqual(t, *op.Field.Generated, expression)
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_fk_before_generated_field
func TestAutodetectorAddFKBeforeGeneratedField(t *testing.T) {
	expression := orm.Concat("name", "publisher_id")
	initial := model("testapp", "Author", idField, charField("Name", "name", 20))
	updated := models{
		model("testapp", "Publisher", idField, charField("Name", "name", 20)),
		model("testapp", "Author", idField,
			charField("Name", "name", 20),
			fkField("Publisher", "publisher_id", "testapp.Publisher"),
			migrations.FieldState{
				Name: "LowerFullName", Column: "lower_full_name", Kind: orm.KindChar, MaxLength: 20,
				Generated: new(expression), DBPersist: true,
			},
		),
	}
	changes := getChanges(t, models{initial}, updated, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel", "AddField", "AddField")
	op := operationAt[migrations.AddField](t, changes, "testapp", 0, 2)
	djangotest.AssertEqual(t, *op.Field.Generated, expression)
}

// assertRemovedFields asserts the RemoveField operations of the first
// migration of testapp, in order.
func assertRemovedFields(t *testing.T, changes map[string][]*migrations.Migration, names ...string) {
	t.Helper()
	types := make([]string, len(names))
	for i := range names {
		types[i] = "RemoveField"
	}
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, types...)
	for i, name := range names {
		djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "testapp", 0, i).Field, name)
	}
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_remove_generated_field_before_its_base_field
func TestAutodetectorRemoveGeneratedFieldBeforeItsBaseField(t *testing.T) {
	initial := model("testapp", "Author", idField,
		charField("Name", "name", 20),
		migrations.FieldState{
			Name: "UpperName", Column: "upper_name", Kind: orm.KindChar, MaxLength: 255,
			Generated: new(orm.Upper("name")), DBPersist: true,
		},
	)
	changes := getChanges(t, models{initial}, models{model("testapp", "Author", idField)}, nil)
	assertRemovedFields(t, changes, "UpperName", "Name")
}

// fullNameAuthor is the Author model state of Django's tests that remove a
// generated field with more than one base field.
func fullNameAuthor() *migrations.ModelState {
	return model("testapp", "Author", idField,
		charField("FirstName", "first_name", 20),
		charField("LastName", "last_name", 20),
		migrations.FieldState{
			Name: "FullName", Column: "full_name", Kind: orm.KindChar, MaxLength: 255,
			Generated: new(orm.Concat("first_name", "last_name")), DBPersist: true,
		},
	)
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_remove_generated_field_before_multiple_base_fields
func TestAutodetectorRemoveGeneratedFieldBeforeMultipleBaseFields(t *testing.T) {
	changes := getChanges(t, models{fullNameAuthor()}, models{model("testapp", "Author", idField)}, nil)
	assertRemovedFields(t, changes, "FullName", "FirstName", "LastName")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_remove_generated_field_and_one_of_multiple_base_fields
func TestAutodetectorRemoveGeneratedFieldAndOneOfMultipleBaseFields(t *testing.T) {
	// Only remove full_name and first_name.
	updated := model("testapp", "Author", idField, charField("LastName", "last_name", 20))
	changes := getChanges(t, models{fullNameAuthor()}, models{updated}, nil)
	assertRemovedFields(t, changes, "FullName", "FirstName")
}

// No Django test exists: the autodetector alters a generated field whose
// expression changed, and the AlterField then fails, as in Django, and it
// finds no change for an equal expression.
func TestAutodetectorGeneratedExpressionChange(t *testing.T) {
	before := fullNameAuthor()
	same := fullNameAuthor()
	assertNumberMigrations(t, getChanges(t, models{before}, models{same}, nil), "testapp", 0)
	after := variant(before, func(m *migrations.ModelState) {
		m.Fields[3].Generated = new(orm.Concat("last_name", "first_name"))
	})
	changes := getChanges(t, models{before}, models{after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterField")
}

// No Django test exists: the writer spells out the expression and the
// persistence of a generated field.
func TestWriteGeneratedField(t *testing.T) {
	src, err := migrations.RenderMigration("migrations", migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{
				idField,
				pinkField,
				modifiedPink(orm.F("pink").Add(orm.F("pink")), true),
				generatedField("Upper", "upper", orm.KindText, orm.Upper("yellow"), false),
			}},
		},
	})
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `Generated: new(orm.F("pink").Add(orm.F("pink"))), DBPersist: true},`)
	assertContains(t, src, `{Name: "Upper", Column: "upper", Kind: orm.KindText, Generated: new(orm.Upper(orm.F("yellow")))},`)
}

// genPony is a model with a stored and a virtual generated field, for the
// project state of registered models.
type genPony struct {
	ID      int64
	Pink    int
	Doubled int `orm:"generated=stored"`
	Tripled int `orm:"generated=virtual"`
}

// Meta gives the generated fields their expressions.
func (genPony) Meta() orm.Meta {
	return orm.Meta{Generated: map[string]orm.Expr{
		"Doubled": orm.F("pink").Mul(2),
		"Tripled": orm.F("pink").Mul(3),
	}}
}

// No Django test exists: the project state of a registered model holds the
// expressions and the persistence of its generated fields.
func TestStateFromRegistryGeneratedField(t *testing.T) {
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("gen", &genPony{}); err != nil {
		t.Fatal(err)
	}
	state := migrations.StateFromRegistry(reg)
	doubled := fieldOf(t, state, "gen", "genPony", "Doubled")
	djangotest.AssertEqual(t, *doubled.Generated, orm.F("pink").Mul(2))
	djangotest.AssertEqual(t, doubled.DBPersist, true)
	tripled := fieldOf(t, state, "gen", "genPony", "Tripled")
	djangotest.AssertEqual(t, *tripled.Generated, orm.F("pink").Mul(3))
	djangotest.AssertEqual(t, tripled.DBPersist, false)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_generated_field_with_kt_model
//
// Go: Django checks that no query holds Python's None. The port checks the
// SQL for Go's spelling of a missing value and reads the value of the
// column.
func TestSchemaAddGeneratedFieldWithKTModel(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		op := migrations.CreateModel{Name: "GeneratedFieldKTModel", Fields: []migrations.FieldState{
			idField,
			{Name: "Data", Column: "data", Kind: orm.KindJSON},
			generatedField("Status", "status", orm.KindText, orm.KT("data__status"), true),
		}}
		empty := migrations.NewProjectState()
		next := stateForwards(t, "schema", empty, op)
		stmts, err := migrations.CollectSQL(db.Dialect(), func(e *migrations.SchemaEditor) error {
			return op.DatabaseForwards(context.Background(), "schema", e, empty, next)
		})
		djangotest.AssertEqual(t, err, nil)
		for _, stmt := range stmts {
			if strings.Contains(stmt, "<nil>") || strings.Contains(stmt, "%!") {
				t.Errorf("statement holds a missing value: %s", stmt)
			}
		}
		databaseForwards(t, db, "schema", op, empty, next)
		mustExec(t, db, `INSERT INTO schema_generatedfieldktmodel (id, data) VALUES (1, '{"status": "active"}')`)
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT status FROM schema_generatedfieldktmodel"), "active")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_generated_boolean_field
func TestSchemaAddGeneratedBooleanField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipVirtualOnPostgres(t, db, false)
		createSchemaModel(t, db, "schema", "GeneratedBooleanFieldModel",
			idField,
			migrations.FieldState{Name: "Value", Column: "value", Kind: orm.KindInt, Null: true},
			generatedField("HasValue", "has_value", orm.KindBool,
				orm.ExpressionWrapper(orm.Q("value__isnull", false), orm.Field{Kind: orm.KindBool}), false),
		)
		const table = "schema_generatedbooleanfieldmodel"
		mustExec(t, db, "INSERT INTO "+table+" (id) VALUES (1)")
		djangotest.AssertEqual(t, queryValue[bool](t, db, "SELECT has_value FROM "+table+" WHERE id = 1"), false)
		mustExec(t, db, "INSERT INTO "+table+" (id, value) VALUES (2, 1)")
		djangotest.AssertEqual(t, queryValue[bool](t, db, "SELECT has_value FROM "+table+" WHERE id = 2"), true)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_generated_field
func TestSchemaAddGeneratedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		vatPrice := generatedField("VatPrice", "vat_price", orm.KindDecimal,
			orm.Round(orm.F("price").Mul(orm.Value(orm.MustDecimal("1.22"))), 2), true)
		vatPrice.MaxDigits, vatPrice.DecimalPlaces = 8, 2
		createSchemaModel(t, db, "schema", "GeneratedFieldOutputFieldModel",
			idField,
			migrations.FieldState{Name: "Price", Column: "price", Kind: orm.KindDecimal, MaxDigits: 7, DecimalPlaces: 2},
			vatPrice,
		)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_generated_field_contains
func TestSchemaAddGeneratedFieldContains(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "GeneratedFieldContainsModel",
			idField,
			migrations.FieldState{Name: "Text", Column: "text", Kind: orm.KindText, Default: "foo"},
			generatedField("Generated", "generated", orm.KindText, orm.Concat("text", orm.Value("%")), true),
		)
		containsFoo := generatedField("ContainsFoo", "contains_foo", orm.KindBool,
			orm.ExpressionWrapper(orm.Q("text__contains", "foo"), orm.Field{Kind: orm.KindBool}), true)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "GeneratedFieldContainsModel", Field: containsFoo})

		const table = "schema_generatedfieldcontainsmodel"
		mustExec(t, db, "INSERT INTO "+table+" (id, text) VALUES (1, 'foo')")
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT text FROM "+table), "foo")
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT generated FROM "+table), "foo%")
		djangotest.AssertEqual(t, queryValue[bool](t, db, "SELECT contains_foo FROM "+table), true)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_generated_field
func TestSchemaAlterGeneratedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		generated := generatedField("Generated", "generated", orm.KindInt, orm.F("number"), true)
		state := createSchemaModel(t, db, "schema", "GeneratedFieldIndexedModel",
			idField,
			migrations.FieldState{Name: "Number", Column: "number", Kind: orm.KindInt, Default: int64(1)},
			generated,
		)
		generated.DBIndex = true
		alterSchemaField(t, db, "schema", state, "GeneratedFieldIndexedModel", generated)
		djangotest.AssertIndexExists(t, db, "schema_generatedfieldindexedmodel", "generated")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_db_comment_generated_field
//
// Go: Django skips the test without supports_comments. The port adds the
// field on both dialects and reads the comment on PostgreSQL.
func TestSchemaAddDBCommentGeneratedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const comment = "Custom comment"
		field := generatedField("Volume", "volume", orm.KindInt, orm.Value(int64(1)), true)
		field.DBComment = comment
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		if isPostgres(db) {
			djangotest.AssertColumnComment(t, db, "schema_author", "volume", comment)
		}
	})
}
