package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// collatedField returns f with the collation collation.
func collatedField(f migrations.FieldState, collation string) migrations.FieldState {
	f.DBCollation = collation
	return f
}

// addCICollation creates the case-insensitive collation of Django's
// _add_ci_collation on PostgreSQL and returns its name. The schema of the
// test holds it, so the test needs no cleanup.
func addCICollation(t *testing.T, db *orm.DB) string {
	t.Helper()
	mustExec(t, db, `CREATE COLLATION IF NOT EXISTS case_insensitive `+
		`(provider = icu, locale = 'und-u-ks-level2', deterministic = false)`)
	return "case_insensitive"
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_collation_charfield
func TestSchemaDBCollationCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		createSchemaModel(t, db, "schema", "Foo", idField,
			collatedField(charField("Field", "field", 255), collation))
		djangotest.AssertColumnCollation(t, db, "schema_foo", "field", collation)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_db_collation_textfield
func TestSchemaDBCollationTextfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		createSchemaModel(t, db, "schema", "Foo", idField, migrations.FieldState{
			Name: "Field", Column: "field", Kind: orm.KindText, DBCollation: collation,
		})
		djangotest.AssertColumnCollation(t, db, "schema_foo", "field", collation)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_add_field_db_collation
func TestSchemaAddFieldDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		field := collatedField(charField("Alias", "alias", 255), collation)
		field.Default = ""
		applyOps(t, db, "schema", state, migrations.AddField{Model: "Author", Field: field})
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "alias"),
			wantColumnType(db, "varchar(255)", "character varying(255)"))
		djangotest.AssertColumnCollation(t, db, "schema_author", "alias", collation)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_db_collation
func TestSchemaAlterFieldDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		state = alterSchemaField(t, db, "schema", state, "Author", collatedField(schemaAuthorName, collation))
		djangotest.AssertColumnCollation(t, db, "schema_author", "name", collation)
		alterSchemaField(t, db, "schema", state, "Author", schemaAuthorName)
		djangotest.AssertColumnCollation(t, db, "schema_author", "name", "")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_type_preserve_db_collation
//
// Go: Django passes the fields of the second alter_field in swapped order,
// which changes nothing for the collation. The port widens the column.
func TestSchemaAlterFieldTypePreserveDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		newField := collatedField(schemaAuthorName, collation)
		state = alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertColumnCollation(t, db, "schema_author", "name", collation)
		// Changing a field type should preserve the collation.
		newField.MaxLength = 511
		alterSchemaField(t, db, "schema", state, "Author", newField)
		djangotest.AssertEqual(t, columnType(t, db, "schema_author", "name"),
			wantColumnType(db, "varchar(511)", "character varying(511)"))
		// Collation is preserved.
		djangotest.AssertColumnCollation(t, db, "schema_author", "name", collation)
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_primary_key_db_collation
func TestSchemaAlterPrimaryKeyDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		when := migrations.FieldState{Name: "When", Column: "when", Kind: orm.KindChar, MaxLength: 1, PrimaryKey: true}
		state := applyOps(t, db, "schema", migrations.NewProjectState(), migrations.CreateModel{
			Name: "Thing", Table: "drop", Fields: []migrations.FieldState{when},
		})
		state = alterSchemaField(t, db, "schema", state, "Thing", collatedField(when, collation))
		djangotest.AssertPrimaryKey(t, db, "drop", "when")
		djangotest.AssertColumnCollation(t, db, "drop", "when", collation)
		alterSchemaField(t, db, "schema", state, "Thing", when)
		djangotest.AssertPrimaryKey(t, db, "drop", "when")
		djangotest.AssertColumnCollation(t, db, "drop", "when", "")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_alter_field_type_and_db_collation
func TestSchemaAlterFieldTypeAndDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		state := createSchemaModel(t, db, "schema", "Note", schemaNoteFields...)
		state = alterSchemaField(t, db, "schema", state, "Note", collatedField(charField("Info", "info", 255), collation))
		djangotest.AssertEqual(t, columnType(t, db, "schema_note", "info"),
			wantColumnType(db, "varchar(255)", "character varying(255)"))
		djangotest.AssertColumnCollation(t, db, "schema_note", "info", collation)
		alterSchemaField(t, db, "schema", state, "Note", schemaNoteInfo)
		djangotest.AssertEqual(t, columnType(t, db, "schema_note", "info"), "text")
		djangotest.AssertColumnCollation(t, db, "schema_note", "info", "")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_ci_cs_db_collation
func TestSchemaCICSDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		csCollation, ciCollation := djangotest.CollationFor(db, "cs"), djangotest.CollationFor(db, "ci")
		if isPostgres(db) {
			csCollation = "en-x-icu"
			ciCollation = addCICollation(t, db)
		}
		state := createSchemaModel(t, db, "schema", "Author", schemaAuthorFields...)
		// Case-insensitive collation.
		state = alterSchemaField(t, db, "schema", state, "Author", collatedField(schemaAuthorName, ciCollation))
		mustExec(t, db, `INSERT INTO schema_author (name) VALUES (?)`, "ANDREW")
		djangotest.AssertEqual(t, queryInt(t, db, `SELECT count(*) FROM schema_author WHERE name = ?`, "Andrew"), int64(1))
		// Case-sensitive collation.
		alterSchemaField(t, db, "schema", state, "Author", collatedField(schemaAuthorName, csCollation))
		djangotest.AssertEqual(t, queryInt(t, db, `SELECT count(*) FROM schema_author WHERE name = ?`, "Andrew"), int64(0))
	})
}

// No Go counterpart: tests/schema/tests.py::SchemaTests.test_db_collation_arrayfield
//
// Go: djangogo has no ArrayField.

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_with_collation_charfield
func TestSchemaUniqueWithCollationCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		ciCollation := addCICollation(t, db)
		createSchemaModel(t, db, "schema", "CiCharModel", idField,
			unique(collatedField(charField("Field", "field", 16), ciCollation)))
		djangotest.AssertColumnCollation(t, db, "schema_cicharmodel", "field", ciCollation)
		djangotest.AssertUniqueConstraintExists(t, db, "schema_cicharmodel", "field")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_unique_with_deterministic_collation_charfield
func TestSchemaUniqueWithDeterministicCollationCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		collation := djangotest.CollationFor(db, "deterministic")
		if collation == "" {
			t.Skip("This backend does not support deterministic collations.")
		}
		createSchemaModel(t, db, "schema", "CharModel", idField,
			unique(collatedField(charField("Field", "field", 255), collation)))
		constraints := djangotest.ConstraintsForColumn(t, db, "schema_charmodel", "field")
		djangotest.AssertIn(t, "schema_charmodel_field_8b338dea_like", constraints)
		djangotest.AssertIn(t, "varchar_pattern_ops",
			djangotest.ConstraintOpclasses(t, db, "schema_charmodel_field_8b338dea_like"))
		djangotest.AssertColumnCollation(t, db, "schema_charmodel", "field", collation)
		djangotest.AssertUniqueConstraintExists(t, db, "schema_charmodel", "field")
	})
}

// relationToCollatedKey creates CharModel with a unique field of the
// collation collation and RelationModel with a one-to-one field to it, as
// Django's test_relation_to_collation_charfield does. The one-to-one field
// takes the type of the field it refers to, as the autodetector writes it.
func relationToCollatedKey(t *testing.T, db *orm.DB, model, collation string) {
	t.Helper()
	key := unique(collatedField(charField("Field", "field", 16), collation))
	relation := toField(fkField("Field", "field_id", "schema."+model), "Field")
	relation.RelKind, relation.Unique = orm.RelO2O, true
	relation.Kind, relation.MaxLength, relation.DBCollation = orm.KindChar, 16, collation
	applyOps(t, db, "schema", migrations.NewProjectState(),
		migrations.CreateModel{Name: model, Fields: []migrations.FieldState{idField, key}},
		migrations.CreateModel{Name: "RelationModel", Fields: []migrations.FieldState{idField, relation}},
	)
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_relation_to_collation_charfield
func TestSchemaRelationToCollationCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		if !isPostgres(db) {
			return
		}
		ciCollation := addCICollation(t, db)
		relationToCollatedKey(t, db, "CiCharModel", ciCollation)
		djangotest.AssertColumnCollation(t, db, "schema_relationmodel", "field_id", ciCollation)
		djangotest.AssertColumnCollation(t, db, "schema_cicharmodel", "field", ciCollation)
		djangotest.AssertUniqueConstraintExists(t, db, "schema_relationmodel", "field_id")
	})
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_relation_to_deterministic_collation_charfield
func TestSchemaRelationToDeterministicCollationCharfield(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		skipUnlessPostgres(t, db)
		collation := djangotest.CollationFor(db, "deterministic")
		if collation == "" {
			t.Skip("This backend does not support deterministic collations.")
		}
		relationToCollatedKey(t, db, "CharModel", collation)
		constraints := djangotest.ConstraintsForColumn(t, db, "schema_charmodel", "field")
		djangotest.AssertIn(t, "schema_charmodel_field_8b338dea_like", constraints)
		djangotest.AssertIn(t, "varchar_pattern_ops",
			djangotest.ConstraintOpclasses(t, db, "schema_charmodel_field_8b338dea_like"))
		relConstraints := djangotest.ConstraintsForColumn(t, db, "schema_relationmodel", "field_id")
		djangotest.AssertIn(t, "schema_relationmodel_field_id_395fbb08_like", relConstraints)
		djangotest.AssertIn(t, "varchar_pattern_ops",
			djangotest.ConstraintOpclasses(t, db, "schema_relationmodel_field_id_395fbb08_like"))
		djangotest.AssertColumnCollation(t, db, "schema_relationmodel", "field_id", collation)
		djangotest.AssertColumnCollation(t, db, "schema_charmodel", "field", collation)
		djangotest.AssertUniqueConstraintExists(t, db, "schema_relationmodel", "field_id")
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_create_fk_models_to_pk_field_db_collation
//
// Go: a foreign key carries the type of the key it refers to, collation
// included, as the autodetector writes it. TestStateFromRegistryCollation
// checks that the state of a registered model has it.
func TestCreateFKModelsToPKFieldDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		const app = "test_cfkmtopkfdbc"
		id := collatedField(charField("ID", "id", 10), collation)
		id.PrimaryKey = true
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{id}})
		pony := fkField("Pony", "pony_id", app+".Pony")
		pony.Kind, pony.MaxLength, pony.DBCollation = orm.KindChar, 10, collation
		// ForeignKey.
		operation := migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField, pony}}
		newState := stateForwards(t, app, projectState, operation)
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnCollation(t, db, app+"_rider", "pony_id", collation)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		// OneToOneField.
		shetland := pony
		shetland.RelKind, shetland.PrimaryKey = orm.RelO2O, true
		operation = migrations.CreateModel{Name: "ShetlandPony", Fields: []migrations.FieldState{
			shetland,
			{Name: "Cuteness", Column: "cuteness", Kind: orm.KindInt, Default: int64(1)},
		}}
		newState = stateForwards(t, app, projectState, operation)
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnCollation(t, db, app+"_shetlandpony", "pony_id", collation)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_pk_fk_db_collation
func TestAlterFieldPKFKDBCollation(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		collation := djangotest.CollationFor(db, "non_default")
		const app = "test_alflpkfkdbc"
		id := charField("ID", "id", 10)
		id.PrimaryKey = true
		pony := fkField("Pony", "pony_id", app+".Pony")
		pony.Kind, pony.MaxLength = orm.KindChar, 10
		projectState := applyOps(t, db, app, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{id}},
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField, pony}},
			migrations.CreateModel{Name: "Stable", Fields: []migrations.FieldState{idField, m2mField("Ponies", app+".Pony")}},
		)
		// State alteration.
		operation := migrations.AlterField{Model: "Pony", Field: collatedField(id, collation)}
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, fieldOf(t, newState, app, "Rider", "Pony").DBCollation, collation)
		// Database alteration.
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnCollation(t, db, app+"_pony", "id", collation)
		djangotest.AssertColumnCollation(t, db, app+"_rider", "pony_id", collation)
		djangotest.AssertColumnCollation(t, db, app+"_stable_ponies", "pony_id", collation)
		// Reversal.
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnCollation(t, db, app+"_rider", "pony_id", "")
		djangotest.AssertColumnCollation(t, db, app+"_stable_ponies", "pony_id", "")
	})
}

// collatedModel has a char primary key and a text field with a collation,
// and a foreign key and a many-to-many field to itself.
type collatedModel struct {
	Code    string                `orm:"pk;max_length=10;db_collation=nocase"`
	Notes   string                `orm:"type=text;db_collation=binary"`
	Parent  orm.FK[collatedModel] `orm:"null;on_delete=cascade"`
	Friends orm.M2M[collatedModel]
}

// No Django test exists: the state of a registered model holds the
// collations of its fields, and a foreign key takes the collation of the key
// it refers to, as Django's ForeignKey.db_parameters does.
func TestStateFromRegistryCollation(t *testing.T) {
	state := stateFromModels(t, "migrations", &collatedModel{})
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "collatedModel", "Code").DBCollation, "nocase")
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "collatedModel", "Notes").DBCollation, "binary")
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "collatedModel", "Parent").DBCollation, "nocase")
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "collatedModel", "Friends").DBCollation, "")
}

// Ported from Django: tests/model_fields/test_charfield.py::TestMethods.test_deconstruct and tests/model_fields/test_textfield.py::TestMethods.test_deconstruct
//
// Go: the migration writer is the counterpart of deconstruct. A field
// without a collation writes none.
func TestWriteDBCollation(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{
				idField,
				charField("Plain", "plain", 20),
				collatedField(charField("Name", "name", 20), "utf8_esperanto_ci"),
				{Name: "Notes", Column: "notes", Kind: orm.KindText, DBCollation: "utf8_esperanto_ci"},
			}},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `{Name: "Plain", Column: "plain", Kind: orm.KindChar, MaxLength: 20},`)
	assertContains(t, src, `{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 20, DBCollation: "utf8_esperanto_ci"},`)
	assertContains(t, src, `{Name: "Notes", Column: "notes", Kind: orm.KindText, DBCollation: "utf8_esperanto_ci"},`)
}

// No Django test exists: the autodetector alters a field whose collation
// changed.
func TestAutodetectorDBCollation(t *testing.T) {
	collated := variant(authorName, func(m *migrations.ModelState) {
		m.Fields[1].DBCollation = "nocase"
	})
	changes := getChanges(t, models{authorName}, models{collated}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterField")
	djangotest.AssertEqual(t,
		operationAt[migrations.AlterField](t, changes, "testapp", 0, 0).Field.DBCollation, "nocase")
}
