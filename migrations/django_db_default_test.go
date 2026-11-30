package migrations_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The database default tests insert rows with SQL. A column left out of an
// INSERT gets its database default, as a field that the ORM leaves to it.
// Django's objects.create(weight=4) writes the default 3 of pink, so the
// statements write it too.

// authorNameDBDefault is AutodetectorTests.author_name_db_default.
var authorNameDBDefault = model("testapp", "Author", idField,
	migrations.FieldState{
		Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 200,
		DBDefault: new(orm.Value("Ada Lovelace")),
	})

// queryValue returns the single value a query yields.
func queryValue[T any](t *testing.T, db *orm.DB, query string, args ...any) T {
	t.Helper()
	var v T
	if err := db.SQL().QueryRowContext(context.Background(), rebind(db, query), args...).Scan(&v); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return v
}

// assertAlmostEqual fails the test unless got and want agree to seven
// decimal places (Django's assertAlmostEqual).
func assertAlmostEqual(t *testing.T, got, want float64) {
	t.Helper()
	if math.Round((got-want)*1e7) != 0 {
		t.Errorf("got %v, want almost %v", got, want)
	}
}

// columnDefault returns the default of a column as the database reports it,
// "" for none (Django's column_classes default).
func columnDefault(t *testing.T, db *orm.DB, table, column string) string {
	t.Helper()
	query := `SELECT dflt_value FROM pragma_table_info(?) WHERE name = ?`
	if db.Dialect().Name() == "postgres" {
		query = `SELECT pg_get_expr(d.adbin, d.adrelid) FROM pg_attrdef d ` +
			`JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum ` +
			`JOIN pg_class c ON c.oid = d.adrelid ` +
			`WHERE pg_table_is_visible(c.oid) AND c.relname = $1 AND a.attname = $2`
	}
	var def sql.NullString
	err := db.SQL().QueryRowContext(context.Background(), query, table, column).Scan(&def)
	if err != nil && err != sql.ErrNoRows {
		t.Fatalf("default of %s.%s: %v", table, column, err)
	}
	return def.String
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_not_null_field_with_db_default
func TestAddNotNullFieldWithDBDefault(t *testing.T) {
	q := &countingQuestioner{}
	changes := getChanges(t, models{authorEmpty}, models{authorNameDBDefault}, q)
	djangotest.AssertEqual(t, q.additions, 0)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AddField")
	op := operationAt[migrations.AddField](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, op.Field.Name, "Name")
	djangotest.AssertEqual(t, op.Default, nil)
	djangotest.AssertEqual(t, *op.Field.DBDefault, orm.Value("Ada Lovelace"))
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_field_to_not_null_with_db_default
func TestAlterFieldToNotNullWithDBDefault(t *testing.T) {
	q := &countingQuestioner{}
	changes := getChanges(t, models{authorNameNull}, models{authorNameDBDefault}, q)
	djangotest.AssertEqual(t, q.alterations, 0)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterField")
	op := operationAt[migrations.AlterField](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, op.Field.Name, "Name")
	djangotest.AssertEqual(t, op.Default, nil)
	djangotest.AssertEqual(t, *op.Field.DBDefault, orm.Value("Ada Lovelace"))
}

// TestAutodetectorSameDBDefaultNoChange checks that two equal database
// defaults in different expressions are no alteration.
func TestAutodetectorSameDBDefaultNoChange(t *testing.T) {
	changes := getChanges(t, models{authorNameDBDefault}, models{authorNameDBDefault}, nil)
	djangotest.AssertEqual(t, len(changes), 0)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_field_database_default
func TestAddFieldDatabaseDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_adfldd", "test_adfldd_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindFloat, Null: true,
			DBDefault: new(orm.Value(float64(4))),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
		field := fieldOf(t, newState, app, "Pony", "Height")
		djangotest.AssertEqual(t, field.Default, nil)
		djangotest.AssertEqual(t, *field.DBDefault, orm.Value(float64(4)))
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 4)")
		djangotest.AssertColumnNotExists(t, db, table, "height")
		// Add field.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnExists(t, db, table, "height")
		djangotest.AssertEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE weight = 4"), 4)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 5)")
		djangotest.AssertEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE weight = 5"), 4)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnNotExists(t, db, table, "height")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_field_database_default_special_char_escaping
func TestAddFieldDatabaseDefaultSpecialCharEscaping(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_adflddsce", "test_adflddsce_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 4)")
		oldPonyPK := queryInt(t, db, "SELECT id FROM "+table+" WHERE weight = 4")
		for _, dbDefault := range []string{"%", "'", `"`} {
			t.Run(dbDefault, func(t *testing.T) {
				operation := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
					Name: "SpecialChar", Column: "special_char", Kind: orm.KindChar, MaxLength: 1,
					DBDefault: new(orm.Value(dbDefault)),
				}}
				newState := stateForwards(t, app, projectState, operation)
				djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
				field := fieldOf(t, newState, app, "Pony", "SpecialChar")
				djangotest.AssertEqual(t, field.Default, nil)
				djangotest.AssertEqual(t, *field.DBDefault, orm.Value(dbDefault))
				djangotest.AssertColumnNotExists(t, db, table, "special_char")
				databaseForwards(t, db, app, operation, projectState, newState)
				defer databaseBackwards(t, db, app, operation, newState, projectState)
				djangotest.AssertColumnExists(t, db, table, "special_char")
				mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 5)")
				newPonyPK := queryInt(t, db, "SELECT max(id) FROM "+table)
				djangotest.AssertEqual(t,
					queryValue[string](t, db, "SELECT special_char FROM "+table+" WHERE id = ?", newPonyPK), dbDefault)
				djangotest.AssertEqual(t,
					queryValue[string](t, db, "SELECT special_char FROM "+table+" WHERE id = ?", oldPonyPK), dbDefault)
			})
		}
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_field_database_default_function
func TestAddFieldDatabaseDefaultFunction(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_adflddf", "test_adflddf_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindFloat, DBDefault: new(orm.Pi()),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
		field := fieldOf(t, newState, app, "Pony", "Height")
		djangotest.AssertEqual(t, field.Default, nil)
		djangotest.AssertEqual(t, *field.DBDefault, orm.Pi())
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 4)")
		djangotest.AssertColumnNotExists(t, db, table, "height")
		// Add field.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnExists(t, db, table, "height")
		assertAlmostEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE weight = 4"), math.Pi)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 5)")
		assertAlmostEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE weight = 5"), math.Pi)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_add_field_both_defaults
//
// Go: the object that the new model creates gets the default 3 from the
// ORM, which the orm tests cover. Here the rows written without the column
// get the database default.
func TestAddFieldBothDefaults(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_adflbddd", "test_adflbddd_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindFloat,
			Default: float64(3), DBDefault: new(orm.Value(float64(4))),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, len(modelOf(t, newState, app, "Pony").Fields), 6)
		field := fieldOf(t, newState, app, "Pony", "Height")
		djangotest.AssertEqual(t, field.Default, any(float64(3)))
		djangotest.AssertEqual(t, *field.DBDefault, orm.Value(float64(4)))
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 4)")
		prePonyPK := queryInt(t, db, "SELECT id FROM "+table+" WHERE weight = 4")
		djangotest.AssertColumnNotExists(t, db, table, "height")
		// Add field.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnExists(t, db, table, "height")
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 10)")
		postPonyPK := queryInt(t, db, "SELECT id FROM "+table+" WHERE weight = 10")
		djangotest.AssertEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE id = ?", prePonyPK), 4)
		djangotest.AssertEqual(t, queryValue[float64](t, db, "SELECT height FROM "+table+" WHERE id = ?", postPonyPK), 4)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnNotExists(t, db, table, "height")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_add_database_default
//
// Go: the weight of the test model is an integer field, so the operation
// also makes it a float field, Django's FloatField.
func TestAlterFieldAddDatabaseDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alfladd", "test_alfladd_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Weight", Column: "weight", Kind: orm.KindFloat, DBDefault: new(orm.Value(4.5)),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, projectState, app, "Pony", "Weight").DBDefault, (*orm.Expr)(nil))
		djangotest.AssertEqual(t, *fieldOf(t, newState, app, "Pony", "Weight").DBDefault, orm.Value(4.5))
		assertNotNullViolation(t, db, execSQL(db, "INSERT INTO "+table+" (pink) VALUES (3)"))
		// Alter field.
		databaseForwards(t, db, app, operation, projectState, newState)
		mustExec(t, db, "INSERT INTO "+table+" (pink) VALUES (3)")
		djangotest.AssertEqual(t, queryValue[float64](t, db, "SELECT weight FROM "+table), 4.5)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertNotNullViolation(t, db, execSQL(db, "INSERT INTO "+table+" (pink) VALUES (3)"))
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_change_default_to_database_default
//
// Go: the default 3 of pink lives in the ORM, not in the column, so the
// reversal is checked by a row without pink, which the column refuses again.
func TestAlterFieldChangeDefaultToDatabaseDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alflcdtdd", "test_alflcdtdd_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Pink", Column: "pink", Kind: orm.KindInt, DBDefault: new(orm.Value(int64(4))),
		}}
		newState := stateForwards(t, app, projectState, operation)
		oldPink := fieldOf(t, projectState, app, "Pony", "Pink")
		djangotest.AssertEqual(t, oldPink.Default, any(int64(3)))
		djangotest.AssertEqual(t, oldPink.DBDefault, (*orm.Expr)(nil))
		newPink := fieldOf(t, newState, app, "Pony", "Pink")
		djangotest.AssertEqual(t, newPink.Default, nil)
		djangotest.AssertEqual(t, *newPink.DBDefault, orm.Value(int64(4)))
		assertNotNullViolation(t, db, execSQL(db, "INSERT INTO "+table+" (weight) VALUES (1)"))
		// Alter field.
		databaseForwards(t, db, app, operation, projectState, newState)
		mustExec(t, db, "INSERT INTO "+table+" (weight) VALUES (1)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT pink FROM "+table), 4)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		assertNotNullViolation(t, db, execSQL(db, "INSERT INTO "+table+" (weight) VALUES (1)"))
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_add_database_default_func
//
// Go: the weight of the test model is an integer field, so the operation
// also makes it a float field, Django's FloatField.
func TestAlterFieldAddDatabaseDefaultFunc(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alfladdf", "test_alfladdf_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Weight", Column: "weight", Kind: orm.KindFloat, DBDefault: new(orm.Pi()),
		}}
		newState := stateForwards(t, app, projectState, operation)
		oldWeight := fieldOf(t, projectState, app, "Pony", "Weight")
		djangotest.AssertEqual(t, oldWeight.Default, nil)
		djangotest.AssertEqual(t, oldWeight.DBDefault, (*orm.Expr)(nil))
		newWeight := fieldOf(t, newState, app, "Pony", "Weight")
		djangotest.AssertEqual(t, newWeight.Default, nil)
		djangotest.AssertEqual(t, *newWeight.DBDefault, orm.Pi())
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 1)")
		// Alter field.
		databaseForwards(t, db, app, operation, projectState, newState)
		mustExec(t, db, "INSERT INTO "+table+" (pink) VALUES (4)")
		assertAlmostEqual(t, queryValue[float64](t, db, "SELECT weight FROM "+table+" WHERE pink = 4"), math.Pi)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (5, 1)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT weight FROM "+table+" WHERE pink = 5"), 1)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_change_nullable_to_database_default_not_null
func TestAlterFieldChangeNullableToDatabaseDefaultNotNull(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alflcntddnn", "test_alflcntddnn_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Green", Column: "green", Kind: orm.KindInt, DBDefault: new(orm.Value(int64(4))),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, projectState, app, "Pony", "Green").DBDefault, (*orm.Expr)(nil))
		djangotest.AssertEqual(t, *fieldOf(t, newState, app, "Pony", "Green").DBDefault, orm.Value(int64(4)))
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 1)")
		oldPonyPK := queryInt(t, db, "SELECT id FROM "+table)
		djangotest.AssertEqual(t,
			queryValue[sql.NullInt64](t, db, "SELECT green FROM "+table+" WHERE id = ?", oldPonyPK), sql.NullInt64{})
		// Alter field.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT green FROM "+table+" WHERE id = ?", oldPonyPK), 4)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 2)")
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT green FROM "+table+" WHERE weight = 2"), 4)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 3)")
		djangotest.AssertEqual(t,
			queryValue[sql.NullInt64](t, db, "SELECT green FROM "+table+" WHERE weight = 3"), sql.NullInt64{})
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_change_nullable_to_decimal_database_default_not_null
func TestAlterFieldChangeNullableToDecimalDatabaseDefaultNotNull(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alflcntdddn", "test_alflcntdddn_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		operation1 := migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindDecimal, Null: true, MaxDigits: 5, DecimalPlaces: 2,
		}}
		operation2 := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindDecimal, MaxDigits: 5, DecimalPlaces: 2,
			DBDefault: new(orm.Value(orm.MustDecimal("12.22"))),
		}}
		djangotest.AssertColumnNotExists(t, db, table, "height")
		// Add field.
		newState := stateForwards(t, app, projectState, operation1)
		databaseForwards(t, db, app, operation1, projectState, newState)
		djangotest.AssertColumnExists(t, db, table, "height")
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 1)")
		djangotest.AssertEqual(t,
			queryValue[sql.NullString](t, db, "SELECT height FROM "+table+" WHERE weight = 1"), sql.NullString{})
		// Alter field.
		projectState, newState = newState, stateForwards(t, app, newState, operation2)
		databaseForwards(t, db, app, operation2, projectState, newState)
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT height FROM "+table+" WHERE weight = 1"), "12.22")
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 2)")
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT height FROM "+table+" WHERE weight = 2"), "12.22")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_change_blank_nullable_database_default_to_not_null
func TestAlterFieldChangeBlankNullableDatabaseDefaultToNotNull(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app, table = "test_alflcbnddnn", "test_alflcbnddnn_pony"
		projectState := setUpTestModel(t, db, app, testModelOptions{})
		const def = "Yellow"
		operation := migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Yellow", Column: "yellow", Kind: orm.KindChar, MaxLength: 20, Blank: true,
			DBDefault: new(orm.Value(def)),
		}}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertColumnNull(t, db, table, "yellow")
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight, yellow) VALUES (3, 1, NULL)")
		ponyPK := queryInt(t, db, "SELECT id FROM "+table)
		djangotest.AssertEqual(t,
			queryValue[sql.NullString](t, db, "SELECT yellow FROM "+table+" WHERE id = ?", ponyPK), sql.NullString{})
		// Alter field.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnNotNull(t, db, table, "yellow")
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT yellow FROM "+table+" WHERE id = ?", ponyPK), def)
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight) VALUES (3, 2)")
		djangotest.AssertEqual(t, queryValue[string](t, db, "SELECT yellow FROM "+table+" WHERE weight = 2"), def)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnNull(t, db, table, "yellow")
		mustExec(t, db, "INSERT INTO "+table+" (pink, weight, yellow) VALUES (3, 3, NULL)")
		djangotest.AssertEqual(t,
			queryValue[sql.NullString](t, db, "SELECT yellow FROM "+table+" WHERE weight = 3"), sql.NullString{})
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_keep_db_default
func TestSchemaRenameKeepDBDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		birthYear := migrations.FieldState{
			Name: "BirthYear", Column: "birth_year", Kind: orm.KindInt, DBDefault: new(orm.Value(int64(1985))),
		}
		state := createSchemaModel(t, db, "schema", "AuthorDbDefault", idField, birthYear)
		djangotest.AssertEqual(t, columnDefault(t, db, "schema_authordbdefault", "birth_year"), "1985")
		renamed := birthYear
		renamed.Column = "renamed_year"
		alterSchemaField(t, db, "schema", state, "AuthorDbDefault", renamed)
		djangotest.AssertEqual(t, columnDefault(t, db, "schema_authordbdefault", "renamed_year"), "1985")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_both_defaults_preserves_db_default
func TestSchemaAddFieldBothDefaultsPreservesDBDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		state := createSchemaModel(t, db, "schema", "Author", idField)
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: migrations.FieldState{
			Name: "BirthYear", Column: "birth_year", Kind: orm.KindInt,
			Default: int64(1985), DBDefault: new(orm.Value(int64(1988))),
		}})
		djangotest.AssertEqual(t, columnDefault(t, db, "schema_author", "birth_year"), "1988")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_text_field_with_db_default
func TestSchemaAddTextFieldWithDBDefault(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		createSchemaModel(t, db, "schema", "Author", idField, migrations.FieldState{
			Name: "Description", Column: "description", Kind: orm.KindText, DBDefault: new(orm.Value("(missing)")),
		})
		def := columnDefault(t, db, "schema_author", "description")
		if !strings.Contains(def, "(missing)") {
			t.Errorf("default %q does not contain (missing)", def)
		}
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_default_equivalent_sql_noop
//
// Go: Django's db_default="foo" and db_default=Value("foo") are both
// Value("foo") here, so the test alters a field into an equal copy.
func TestSchemaDBDefaultEquivalentSQLNoop(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		name := migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindText, DBDefault: new(orm.Value("foo"))}
		createSchemaModel(t, db, "schema", "Author", idField, name)
		newField := name
		newField.DBDefault = new(orm.Value("foo"))
		djangotest.AssertEqual(t, len(collectAlter(t, db.Dialect(), name, newField, nil)), 0)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_default_output_field_resolving
func TestSchemaDBDefaultOutputFieldResolving(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		createSchemaModel(t, db, "schema", "Author", idField, migrations.FieldState{
			Name: "Data", Column: "data", Kind: orm.KindJSON,
			DBDefault: new(orm.Value(map[string]any{"epoch": time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)})),
		})
		mustExec(t, db, "INSERT INTO schema_author DEFAULT VALUES")
		var data map[string]any
		if err := json.Unmarshal([]byte(queryValue[string](t, db, "SELECT data FROM schema_author")), &data); err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, data, map[string]any{"epoch": "1970-01-01T00:00:00Z"})
	})
}

// TestWriteFieldDBDefault checks that a migration file writes the database
// default of a field with the calls that build it.
func TestWriteFieldDBDefault(t *testing.T) {
	m := migrations.Migration{App: "testapp", Name: "0002_height", Operations: []migrations.Operation{
		migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "Height", Column: "height", Kind: orm.KindFloat, DBDefault: new(orm.Pi().Add(orm.Value(4.5))),
		}},
		migrations.AlterField{Model: "Pony", Field: migrations.FieldState{
			Name: "Yellow", Column: "yellow", Kind: orm.KindChar, MaxLength: 20, DBDefault: new(orm.Value("Yellow")),
		}},
		migrations.AddField{Model: "Pony", Field: migrations.FieldState{
			Name: "CaseWhen", Column: "case_when", Kind: orm.KindInt, DBDefault: new(orm.Case(
				orm.When{Cond: orm.Q(orm.GreaterThan(2, 1), orm.In(1, []int{1, 2}), orm.HasKeys(orm.F("data"), []string{"a"})), Then: 3},
			).Default(4)),
		}},
	}}
	src, _, err := migrations.RenderMigrationWith("testapp", m, migrations.RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, src, `DBDefault: new(orm.Pi().Add(orm.Value(float64(4.5))))`)
	assertContains(t, src, `DBDefault: new(orm.Value("Yellow"))`)
	assertContains(t, src, `DBDefault: new(orm.Case(orm.When{Cond: orm.Q(`+
		`orm.GreaterThan(orm.Value(int64(2)), int64(1)), `+
		`orm.In(orm.Value(int64(1)), []any{int64(1), int64(2)}), `+
		`orm.HasKeys(orm.F("data"), []string{"a"})), Then: orm.Value(int64(3))}).Default(orm.Value(int64(4))))`)
}
