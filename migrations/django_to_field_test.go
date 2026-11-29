package migrations_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// toField returns f, a foreign key, with the tag to_field= naming the field
// name of its target.
func toField(f migrations.FieldState, name string) migrations.FieldState {
	f.RelToField = name
	return f
}

// unique returns f with unique=True.
func unique(f migrations.FieldState) migrations.FieldState {
	f.Unique = true
	return f
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_rename_field_foreign_key_to_field
func TestRenameFieldForeignKeyToField(t *testing.T) {
	before := models{
		model("app", "Foo", idField, unique(intField("Field", "field"))),
		model("app", "Bar", idField, toField(fkField("Foo", "foo_id", "app.Foo"), "Field")),
	}
	after := models{
		model("app", "Foo", idField, unique(intField("RenamedField", "renamed_field"))),
		model("app", "Bar", idField, toField(fkField("Foo", "foo_id", "app.Foo"), "RenamedField")),
	}
	changes := getChanges(t, before, after, migrations.FixedQuestioner{Rename: true})
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "RenameField")
	op := operationAt[migrations.RenameField](t, changes, "app", 0, 0)
	djangotest.AssertEqual(t, op.OldName, "Field")
	djangotest.AssertEqual(t, op.NewName, "RenamedField")
}

// No Django test exists: a foreign key whose to_field changes gets an
// AlterField, and the operation moves the FOREIGN KEY constraint to the new
// target column.
func TestAlterFieldToFieldChange(t *testing.T) {
	before := models{
		model("app", "Foo", idField, unique(intField("Code", "code"))),
		model("app", "Bar", idField, fkField("Foo", "foo_id", "app.Foo")),
	}
	after := models{
		model("app", "Foo", idField, unique(intField("Code", "code"))),
		model("app", "Bar", idField, toField(fkField("Foo", "foo_id", "app.Foo"), "Code")),
	}
	changes := getChanges(t, before, after, migrations.FixedQuestioner{})
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "AlterField")
	djangotest.AssertEqual(t, operationAt[migrations.AlterField](t, changes, "app", 0, 0).Field.RelToField, "Code")

	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		appLabel := "test_alfltf"
		state := applyOps(t, db, appLabel, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{idField, unique(intField("Code", "code"))}},
			migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{idField, fkField("Foo", "foo_id", appLabel+".Foo")}},
		)
		djangotest.AssertFKExists(t, db, appLabel+"_bar", "foo_id", appLabel+"_foo", "id")
		withToField := toField(fkField("Foo", "foo_id", appLabel+".Foo"), "Code")
		state = applyOps(t, db, appLabel, state, migrations.AlterField{Model: "Bar", Field: withToField})
		djangotest.AssertFKExists(t, db, appLabel+"_bar", "foo_id", appLabel+"_foo", "code")
		djangotest.AssertFKNotExists(t, db, appLabel+"_bar", "foo_id", appLabel+"_foo", "id")
		// AddField creates the constraint on the target column as well.
		applyOps(t, db, appLabel, state, migrations.AddField{
			Model: "Bar", Field: toField(fkField("Other", "other_id", appLabel+".Foo"), "Code"),
		})
		djangotest.AssertFKExists(t, db, appLabel+"_bar", "other_id", appLabel+"_foo", "code")
	})
}

// No Django test exists: the column type of a foreign key is not part of its
// definition in Django, so a new type of the field it refers to gives an
// AlterField of that field only.
func TestAlterFieldOfToFieldTargetOnly(t *testing.T) {
	fk := toField(fkField("Foo", "foo_id", "app.Foo"), "Code")
	charFK := fk
	charFK.Kind, charFK.MaxLength = orm.KindChar, 100
	before := models{
		model("app", "Foo", idField, unique(intField("Code", "code"))),
		model("app", "Bar", idField, fk),
	}
	after := models{
		model("app", "Foo", idField, unique(charField("Code", "code", 100))),
		model("app", "Bar", idField, charFK),
	}
	changes := getChanges(t, before, after, migrations.FixedQuestioner{})
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "AlterField")
	djangotest.AssertEqual(t, operationAt[migrations.AlterField](t, changes, "app", 0, 0).Model, "Foo")
}

// Ported from Django: tests/schema/tests.py::SchemaTests.test_rename_referenced_field
//
// Django renames the field with alter_field; the Go test uses RenameField,
// which alters the field the same way.
func TestSchemaRenameReferencedField(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		authorFields := []migrations.FieldState{idField, unique(charField("Name", "name", 255))}
		author := toField(fkField("Author", "author_id", "schema.Author"), "Name")
		author.Kind, author.MaxLength = orm.KindChar, 255
		bookFields := []migrations.FieldState{idField, author}
		state := applyOps(t, db, "schema", migrations.NewProjectState(),
			migrations.CreateModel{Name: "Author", Fields: authorFields},
			migrations.CreateModel{Name: "Book", Fields: bookFields},
		)
		state = applyOps(t, db, "schema", state, migrations.RenameField{Model: "Author", OldName: "Name", NewName: "Renamed"})
		// Ensure the foreign key reference was updated.
		djangotest.AssertFKExists(t, db, "schema_book", "author_id", "schema_author", "renamed")
		djangotest.AssertEqual(t, fieldOf(t, state, "schema", "Book", "Author").RelToField, "Renamed")
	})
}

// setUpToFieldRider creates Rider with an integer field Code of the given
// kind and Pony with a foreign key to Rider.Code.
func setUpToFieldRider(t *testing.T, db *orm.DB, app string, kind orm.Kind) *migrations.ProjectState {
	t.Helper()
	code := migrations.FieldState{Name: "Code", Column: "code", Kind: kind, Unique: true}
	rider := toField(fkField("Rider", "rider_id", app+".Rider"), "Code")
	rider.Kind = kind
	return applyOps(t, db, app, migrations.NewProjectState(),
		migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{idField, code}},
		migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{idField, rider}},
	)
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_reloads_state_on_fk_with_to_field_target_type_change
func TestAlterFieldReloadsStateOnFKWithToFieldTargetTypeChange(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		appLabel := "test_alflrsfkwtflttc"
		projectState := setUpToFieldRider(t, db, appLabel, orm.KindInt)
		operation := migrations.AlterField{Model: "Rider", Field: unique(charField("Code", "code", 100))}
		state := applyOps(t, db, appLabel, projectState, operation)
		idType := columnType(t, db, appLabel+"_rider", "code")
		fkType := columnType(t, db, appLabel+"_pony", "rider_id")
		djangotest.AssertEqual(t, fkType, idType)
		djangotest.AssertColumnNotNull(t, db, appLabel+"_rider", "code")
		djangotest.AssertColumnNotNull(t, db, appLabel+"_pony", "rider_id")
		djangotest.AssertFKExists(t, db, appLabel+"_pony", "rider_id", appLabel+"_rider", "code")
		rider := fieldOf(t, state, appLabel, "Pony", "Rider")
		djangotest.AssertEqual(t, rider.Kind, orm.KindChar)
		djangotest.AssertEqual(t, rider.MaxLength, 100)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_reloads_state_fk_with_to_field_related_name_target_type_change
//
// The Go state has no related_name, so the test differs from
// TestAlterFieldReloadsStateOnFKWithToFieldTargetTypeChange in the kind of
// the target field only.
func TestAlterFieldReloadsStateFKWithToFieldRelatedNameTargetTypeChange(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		appLabel := "test_alflrsfkwtflrnttc"
		projectState := setUpToFieldRider(t, db, appLabel, orm.KindPositiveInt)
		operation := migrations.AlterField{Model: "Rider", Field: unique(charField("Code", "code", 100))}
		applyOps(t, db, appLabel, projectState, operation)
	})
}

// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_field_reloads_state_on_fk_with_to_field_target_changes
//
// Django's regression is about MySQL; the Go test also checks that the
// foreign keys survive and that their columns take the new length. The app
// label is shorter than Django's, whose table names PostgreSQL truncates to
// the same 63 characters.
func TestAlterFieldReloadsStateOnFKWithToFieldTargetChanges(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		appLabel := "test_alflrsfkwtftc"
		charPK := migrations.FieldState{Name: "ID", Column: "id", Kind: orm.KindChar, MaxLength: 100, PrimaryKey: true}
		slug := unique(charField("Slug", "slug", 100))
		rider := toField(fkField("Rider", "rider_id", appLabel+".Rider"), "Slug")
		rider.Kind, rider.MaxLength = orm.KindChar, 100
		pony := toField(fkField("Pony", "pony_id", appLabel+".Pony"), "Slug")
		pony.Kind, pony.MaxLength = orm.KindChar, 100
		projectState := applyOps(t, db, appLabel, migrations.NewProjectState(),
			migrations.CreateModel{Name: "Rider", Fields: []migrations.FieldState{charPK, slug}},
			migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{charPK, rider, slug}},
			migrations.CreateModel{Name: "PonyRider", Fields: []migrations.FieldState{idField, pony}},
		)
		applyOps(t, db, appLabel, projectState,
			migrations.AlterField{Model: "Rider", Field: unique(charField("Slug", "slug", 99))},
			migrations.AlterField{Model: "Pony", Field: unique(charField("Slug", "slug", 99))},
		)
		djangotest.AssertFKExists(t, db, appLabel+"_pony", "rider_id", appLabel+"_rider", "slug")
		djangotest.AssertFKExists(t, db, appLabel+"_ponyrider", "pony_id", appLabel+"_pony", "slug")
		want := wantColumnType(db, "varchar(99)", "character varying(99)")
		djangotest.AssertEqual(t, columnType(t, db, appLabel+"_pony", "rider_id"), want)
		djangotest.AssertEqual(t, columnType(t, db, appLabel+"_ponyrider", "pony_id"), want)
	})
}

// Ported from Django: tests/migrations/test_operations.py::FieldOperationTests.test_references_field_by_to_fields
func TestReferencesFieldByToFields(t *testing.T) {
	operation := migrations.AddField{Model: "Model", Field: toField(fkField("Field", "field_id", "migrations.Other"), "Field")}
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Other", "Field", "migrations"), true)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Other", "whatever", "migrations"), false)
	djangotest.AssertEqual(t, migrations.ReferencesField(operation, "Missing", "whatever", "migrations"), false)
}

// No Django test exists: the to_field= tag of a foreign key reaches the
// state of the registry by the Go name of the target field, a foreign key to
// the primary key records none, and the rendered migration keeps it.
func TestToFieldStateFromRegistryAndWriter(t *testing.T) {
	type regAuthor struct {
		ID   int64
		Name string `orm:"max_length=50;unique"`
	}
	type regBook struct {
		ID     int64
		Author orm.FK[regAuthor] `orm:"on_delete=cascade;to_field=name;related_name=books"`
		Editor orm.FK[regAuthor] `orm:"on_delete=cascade;to_field=id;related_name=edited"`
	}
	reg := orm.NewRegistry()
	for _, m := range []any{&regAuthor{}, &regBook{}} {
		if _, err := reg.RegisterApp("blog", m); err != nil {
			t.Fatalf("RegisterApp %T: %v", m, err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	reg.Freeze()

	state := migrations.StateFromRegistry(reg)
	book, ok := state.Model("blog", "regBook")
	if !ok {
		t.Fatal("regBook missing from ProjectState")
	}
	author, _ := book.FieldByName("Author")
	djangotest.AssertEqual(t, author.RelToField, "Name")
	djangotest.AssertEqual(t, author.Kind, orm.KindChar)
	djangotest.AssertEqual(t, author.MaxLength, 50)
	editor, _ := book.FieldByName("Editor")
	djangotest.AssertEqual(t, editor.RelToField, "")

	changes, err := migrations.NewAutodetector(migrations.NewProjectState(), state, nil).Changes(nil, nil, "")
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	assertNumberMigrations(t, changes, "blog", 1)
	src, err := migrations.RenderMigration("blog", *changes["blog"][0])
	if err != nil {
		t.Fatalf("RenderMigration: %v", err)
	}
	if n := strings.Count(src, `RelToField: "Name"`); n != 1 {
		t.Errorf("rendered migration has RelToField: \"Name\" %d times, want 1:\n%s", n, src)
	}
}
