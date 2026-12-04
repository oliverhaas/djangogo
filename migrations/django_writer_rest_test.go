package migrations_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port the rest of Django's tests/migrations/test_writer.py.
// Django serializes one value at a time with MigrationWriter.serialize. The Go
// writer has no such entry point, so the tests render a migration and look
// for the value in the source.

// renderOps returns the source of a migration with the operations ops.
func renderOps(t *testing.T, ops ...migrations.Operation) string {
	t.Helper()
	src, err := migrations.RenderMigration("migrations", migrations.Migration{
		App: "migrations", Name: "0002_second", Operations: ops,
	})
	djangotest.AssertEqual(t, err, nil)
	return src
}

// renderDefault returns the source of a migration that adds a field of kind
// with the default v.
func renderDefault(t *testing.T, kind orm.Kind, v any) string {
	t.Helper()
	return renderOperation(t, migrations.AddField{
		Model: "MyModel",
		Field: migrations.FieldState{Name: "MyField", Column: "my_field", Kind: kind, Default: v},
	})
}

// The import lines a migration file starts with when it names no other
// package than migrations and orm.
const (
	importMigrations = "\t\"github.com/oliverhaas/djangogo/migrations\"\n"
	importORM        = "\t\"github.com/oliverhaas/djangogo/orm\"\n"
)

// Go: an integer default is written as int64 and a float default as float64,
// the types the ORM reads back. Infinity and NaN have no Go literal, so they
// are written with the math package. Django's round trip is the compiled
// migration of TestGeneratedMigrationsBuild, which has such defaults. Go has
// no Decimal subclass such as Money.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_numbers
func TestWriterSerializeNumbers(t *testing.T) {
	for _, c := range []struct {
		kind     orm.Kind
		value    any
		want     string
		usesMath bool
	}{
		{orm.KindInt, int64(1), "Default: int64(1)}", false},
		{orm.KindFloat, 1.2, "Default: float64(1.2)}", false},
		{orm.KindFloat, math.Inf(1), "Default: math.Inf(1)}", true},
		{orm.KindFloat, math.Inf(-1), "Default: math.Inf(-1)}", true},
		{orm.KindFloat, math.NaN(), "Default: math.NaN()}", true},
		{orm.KindDecimal, orm.MustDecimal("1.3"), `Default: orm.MustDecimal("1.3")}`, false},
	} {
		src := renderDefault(t, c.kind, c.value)
		assertContains(t, src, c.want)
		if c.usesMath {
			assertContains(t, src, "import (\n\t\"math\"\n\n"+importMigrations+importORM+")\n")
		} else {
			assertNotContains(t, src, `"math"`)
		}
	}
}

// No Django test exists: NaN is not equal to itself, so a NaN default must
// not make the autodetector alter the field on every run.
func TestWriterNaNDefaultIsUnchanged(t *testing.T) {
	score := migrations.FieldState{Name: "Score", Column: "score", Kind: orm.KindFloat, Default: math.NaN()}
	before := model("testapp", "Author", idField, score)
	after := model("testapp", "Author", idField, withDefault(score, math.NaN()))
	changes := getChanges(t, models{before}, models{after}, nil)
	assertNumberMigrations(t, changes, "testapp", 0)
}

// Go: nil is a missing default, which the writer leaves out.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_constants
func TestWriterSerializeConstants(t *testing.T) {
	assertContains(t, renderDefault(t, orm.KindBool, true), "Kind: orm.KindBool, Default: true}")
	assertContains(t, renderDefault(t, orm.KindBool, false), "Kind: orm.KindBool, Default: false}")
	assertNotContains(t, renderDefault(t, orm.KindBool, nil), "Default")
}

// Go: the bytes of a binary field are written as a []byte literal.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_strings
func TestWriterSerializeStrings(t *testing.T) {
	assertContains(t, renderDefault(t, orm.KindBinary, []byte("foobar")),
		"Default: []byte{0x66, 0x6f, 0x6f, 0x62, 0x61, 0x72}}")
	assertContains(t, renderDefault(t, orm.KindChar, "föobár"), `Default: "föobár"}`)
	assertContains(t, renderDefault(t, orm.KindChar, "foobar"), `Default: "foobar"}`)
}

// Go: SQL with line breaks is written as a raw string, which reads better.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_multiline_strings
func TestWriterSerializeMultilineStrings(t *testing.T) {
	assertContains(t, renderDefault(t, orm.KindBinary, []byte("foo\nbar")),
		"Default: []byte{0x66, 0x6f, 0x6f, 0xa, 0x62, 0x61, 0x72}}")
	assertContains(t, renderDefault(t, orm.KindText, "föo\nbár"), `Default: "föo\nbár"}`)
	assertContains(t, renderDefault(t, orm.KindText, "foo\nbar"), `Default: "foo\nbar"}`)
	assertContains(t, renderOperation(t, migrations.RunSQL{SQL: []string{"SELECT 1\nFROM foo"}}),
		"[]string{`SELECT 1\nFROM foo`}")
}

// Go: a field default is a single value, so the collections of a migration
// are the arguments of RunSQL, the hints, whose keys are written in order,
// the unique-together sets and the JSON of a JSON field default.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_collections
func TestWriterSerializeCollections(t *testing.T) {
	src := renderOps(t,
		migrations.RunSQL{
			SQL:   []string{"SELECT %s, %s, %s, %s"},
			Args:  [][]any{{"a", 2, true, nil}},
			Hints: orm.Hints{"lalalala": "yeah", "a": 1},
		},
		migrations.AlterUniqueTogether{Name: "MyModel", UniqueTogether: [][]string{{"Two", "Three", "Eighty"}}},
	)
	assertContains(t, src, `[][]any{{"a", 2, true, nil}},`)
	assertContains(t, src, `orm.Hints{"a": 1, "lalalala": "yeah"},`)
	assertContains(t, src, `{"Two", "Three", "Eighty"},`)

	src = renderDefault(t, orm.KindJSON, json.RawMessage(`{"lalalala": ["yeah", "no", "maybe"]}`))
	assertContains(t, src, `Default: json.RawMessage("{\"lalalala\": [\"yeah\", \"no\", \"maybe\"]}")}`)
	assertContains(t, src, "import (\n\t\"encoding/json\"\n\n"+importMigrations+importORM+")\n")
}

// Go: the migration state has no choices, which do not change the schema.
// uuid.uuid4 as a default is orm.DefaultUUID4.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_uuid
func TestWriterSerializeUUID(t *testing.T) {
	for _, s := range []string{"5c859437-d061-4847-b3f7-e6b78852f8c8", "c7853ec1-2ea3-4359-b02d-b54e8f1bcee2"} {
		assertContains(t, renderDefault(t, orm.KindUUID, orm.MustUUID(s)), `Default: orm.MustUUID("`+s+`")}`)
	}
	assertContains(t, renderDefault(t, orm.KindUUID, orm.DefaultUUID4), "Default: orm.DefaultUUID4}")
}

// Go: a datetime field takes no default= tag, so a field default is a date
// or a time of day. datetime.datetime.now as a one-off default is
// migrations.Now, and as a field default it is auto_now_add.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_datetime
func TestWriterSerializeDatetime(t *testing.T) {
	assertContains(t, renderDefault(t, orm.KindDate, orm.MustDate("2014-01-01")), `Default: orm.MustDate("2014-01-01")}`)
	assertContains(t, renderDefault(t, orm.KindTime, orm.MustTime("01:01:00")), `Default: orm.MustTime("01:01:00")}`)
	assertContains(t, renderDefault(t, orm.KindTime, orm.MustTime("01:01:00.5")), `Default: orm.MustTime("01:01:00.500000")}`)

	src := renderOperation(t, migrations.AddField{
		Model: "MyModel", Field: dateTimeField("Created", "created"), Default: migrations.Now,
	})
	assertContains(t, src, "Default: migrations.Now,\n")
	src = renderOperation(t, migrations.AddField{Model: "MyModel", Field: autoNowAdd(dateTimeField("Created", "created"))})
	assertContains(t, src, "Kind: orm.KindDateTime, AutoNowAdd: true}")
}

// Go: a field is written as a FieldState literal. Its flags follow the order
// of the struct, where Django sorts the keyword arguments.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_fields
func TestWriterSerializeFields(t *testing.T) {
	src := renderOperation(t, migrations.AddField{Model: "MyModel", Field: charField("Name", "name", 255)})
	assertContains(t, src, `Field: migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindChar, MaxLength: 255},`)
	assertContains(t, src, importMigrations+importORM)

	text := migrations.FieldState{Name: "Notes", Column: "notes", Kind: orm.KindText, Null: true, Blank: true}
	src = renderOperation(t, migrations.AddField{Model: "MyModel", Field: text})
	assertContains(t, src, `Field: migrations.FieldState{Name: "Notes", Column: "notes", Kind: orm.KindText, Null: true, Blank: true},`)
}

// Go: a duration is written in nanoseconds, with the time import.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_timedelta
func TestWriterSerializeTimedelta(t *testing.T) {
	assertContains(t, renderDefault(t, orm.KindDuration, time.Duration(0)), "Default: time.Duration(0)}")
	src := renderDefault(t, orm.KindDuration, 42*time.Minute)
	assertContains(t, src, "Default: time.Duration(2520000000000)}")
	assertContains(t, src, "import (\n\t\"time\"\n\n"+importMigrations+importORM+")\n")
}

// Go: the lists of a migration are slices. An empty list of reverse SQL,
// which means there is nothing to undo, is written as an empty slice.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_empty_nonempty_tuple
func TestWriterSerializeEmptyNonemptyTuple(t *testing.T) {
	assertContains(t, renderOperation(t, migrations.RunSQL{SQL: []string{"SELECT 1"}, ReverseSQL: []string{}}),
		"[]string{},\n")
	assertContains(t, renderOperation(t, migrations.RunSQL{SQL: []string{"a"}}), `[]string{"a"},`)
	assertContains(t, renderOperation(t, migrations.RunSQL{SQL: []string{"a", "b", "c"}}), `[]string{"a", "b", "c"},`)
}

// Go: a function literal is the local function. The file cannot refer to it,
// so the writer refuses it.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_serialize_local_function_reference
func TestWriterSerializeLocalFunctionReference(t *testing.T) {
	local := func(context.Context, *orm.DB, *migrations.ProjectState) error { return nil }
	_, _, err := renderRunGo(migrations.RunGo{Forward: local}, migrations.RenderOptions{})
	if !errors.Is(err, migrations.ErrNotSerializable) || !strings.Contains(err.Error(), "only top-level functions can be written") {
		t.Errorf("err = %v, want a serialization error", err)
	}
}

// Go: the datetime fields have auto_now_add for a default of
// datetime.datetime.now, and the state has no options such as verbose_name
// or bases. The file is not run here: TestGeneratedMigrationsBuild compiles
// and runs the files the writer writes.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_simple_migration
func TestWriterSimpleMigration(t *testing.T) {
	fields := []migrations.FieldState{
		autoNowAdd(dateTimeField("Charfield", "charfield")),
		autoNowAdd(dateTimeField("Datetimefield", "datetimefield")),
	}
	m := migrations.Migration{
		App: "testapp", Name: "0002_second",
		Dependencies: []migrations.Key{k("testapp", "some_other_one")},
		Operations: []migrations.Operation{
			migrations.CreateModel{Name: "MyModel", Fields: fields},
			migrations.CreateModel{Name: "MyModel2", Fields: fields},
			migrations.CreateModel{Name: "MyModel3", Fields: fields},
			migrations.DeleteModel{Name: "MyModel"},
			migrations.AddField{Model: "OtherModel", Field: fields[1]},
		},
	}
	src, err := migrations.RenderMigration("testapp", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, "func init() {\n\tmigrations.Register(migrations.Migration{\n")
	assertContains(t, src, "\t\tDependencies: []migrations.Key{\n\t\t\t{App: \"testapp\", Name: \"some_other_one\"},\n\t\t},\n")
	assertContains(t, src, "migrations.DeleteModel{Name: \"MyModel\"},")
	djangotest.AssertEqual(t, strings.Count(src, "migrations.CreateModel{"), 3)
}

// Go: the command passes the directory of the migrations of the app, and the
// writer names the file after the migration. Python packages have no
// counterpart.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_migration_path
func TestWriterMigrationPath(t *testing.T) {
	base := t.TempDir()
	for _, app := range []string{"normal", "with_package_model", "without_init_file"} {
		dir := filepath.Join(base, app, "migrations")
		path, err := migrations.WriteMigration(dir, app, migrations.Migration{App: app, Name: "0001_initial"})
		djangotest.AssertEqual(t, err, nil)
		djangotest.AssertEqual(t, path, filepath.Join(dir, "0001_initial.go"))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("Stat(%q): %v", path, err)
		}
	}
}

// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_sorted_dependencies
func TestWriterSortedDependencies(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0002_second",
		Operations: []migrations.Operation{
			migrations.AddField{Model: "MyModel", Field: intField("MyField", "my_field")},
		},
		Dependencies: []migrations.Key{
			k("testapp10", "0005_fifth"),
			k("testapp02", "0005_third"),
			k("testapp02", "0004_sixth"),
			k("testapp01", "0001_initial"),
		},
	}
	src, _, err := migrations.RenderMigrationWith("migrations", m, migrations.RenderOptions{})
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, "\t\tDependencies: []migrations.Key{\n"+
		"\t\t\t{App: \"testapp01\", Name: \"0001_initial\"},\n"+
		"\t\t\t{App: \"testapp02\", Name: \"0004_sixth\"},\n"+
		"\t\t\t{App: \"testapp02\", Name: \"0005_third\"},\n"+
		"\t\t\t{App: \"testapp10\", Name: \"0005_fifth\"},\n"+
		"\t\t},\n")
}

// Go: the imports of the standard library come first, in a group of their
// own, as goimports writes them. The defaults are a duration and a JSON
// document, as a datetime field takes no default.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_sorted_imports
func TestWriterSortedImports(t *testing.T) {
	src := renderOps(t,
		migrations.AddField{Model: "MyModel", Field: migrations.FieldState{
			Name: "MyField", Column: "my_field", Kind: orm.KindDuration, Default: time.Hour,
		}},
		migrations.AddField{Model: "MyModel", Field: migrations.FieldState{
			Name: "MyField2", Column: "my_field2", Kind: orm.KindJSON, Default: json.RawMessage(`{}`),
		}},
	)
	assertContains(t, src, "import (\n\t\"encoding/json\"\n\t\"time\"\n\n"+importMigrations+importORM+")\n")
}

// Go: the state has no verbose names, so the options are the managed flag.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_models_import_omitted
func TestWriterModelsImportOmitted(t *testing.T) {
	src := renderOperation(t, migrations.AlterModelOptions{Name: "Model", Unmanaged: true})
	assertContains(t, src, "import (\n"+importMigrations+")\n")
	assertNotContains(t, src, "djangogo/orm")
}

// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_empty_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_args_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_kwargs_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_args_kwargs_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_nested_args_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_multiline_args_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_expand_args_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::OperationWriterTests.test_nested_operation_expand_args_signature: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// TODO-PORT: tests/migrations/test_writer.py::WriterTests.test_custom_operation: the writer refuses an operation of another package; writing a custom operation as a struct literal of its exported fields is missing.
// No Go counterpart: tests/migrations/test_writer.py::OperationWriterTests.test_keyword_only_args_signature: Go has no keyword-only parameters; an operation is a struct literal with named fields.

// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_builtin_types: Go types are not values that a migration holds.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_lazy_objects: Go has no lazy objects.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_enums: a default of an enumeration type is held as the value of its base kind, and the state has no choices.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_enum_flags: Go has no enum.Flag; a default is held as the value of its base kind.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_choices: the migration state has no choices, which do not change the schema; an orm.Enum default is held as its base value.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_dictionary_choices: the migration state has no choices, which do not change the schema.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_callable_choices: the migration state has no choices, which do not change the schema.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_nested_class: Go has no nested types.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_nested_class_method: Go has no nested types, and a method value is a closure, which TestSerializeFunctions shows is refused.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_pathlib: the migration state has no path options such as the path of a FilePathField.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_path_like: the migration state has no path options such as the path of a FilePathField.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_zoneinfo: the migration state holds no time zones, as a datetime field takes no default.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_decorated_functions: Go has no decorators; a function that a wrapper returns is a closure, which TestSerializeFunctions shows is refused.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_settings: the migration state holds no settings references such as settings.AUTH_USER_MODEL.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_iterators: Go has no generators; a migration holds slices.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_compiled_regex: the migration state has no validators, which do not change the schema.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_class_based_validators: the migration state has no validators, which do not change the schema.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_range: Go has no range objects.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_builtins: Python builtins as values have no Go counterpart.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_unbound_method_reference: a Go method expression takes the receiver as its first parameter, so it is not a GoFunc.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_managers: the migration state has no managers.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_frozensets: Go has no set type; unique-together sets are slices, written in order.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_set: Go has no set type; unique-together sets are slices, written in order.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partial: Go has no functools.partial; a RunGo function is a top-level function.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partial_posarg: Go has no functools.partial; a RunGo function is a top-level function.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partial_kwarg: Go has no functools.partial; a RunGo function is a top-level function.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partial_mixed: Go has no functools.partial; a RunGo function is a top-level function.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partial_non_identifier_keyword: Go has no functools.partial or keyword arguments.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_functools_partialmethod: Go has no functools.partialmethod.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_type_none: Go types are not values that a migration holds.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_type_model: the migration state has no bases such as models.Model.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_migration_path_distributed_namespace: Python namespace packages have no Go counterpart.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_deconstruct_class_arguments: Go types are not values that a field default holds.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_serialize_non_identifier_keyword_args: Go has no keyword arguments; a struct literal names its fields.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_register_serializer: the writer writes the value types of the field kinds; a custom value type reaches the state as the value of its base kind.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_register_non_serializer: there is no serializer registry; see test_register_serializer.
// No Go counterpart: tests/migrations/test_writer.py::WriterTests.test_composite_pk_import: composite primary keys are out of scope.
