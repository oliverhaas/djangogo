package migrations_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/tests/custommigrationoperations"
	"github.com/oliverhaas/djangogo/tests/custommigrationoperations/moreoperations"
)

// The import paths of the packages of the custom operations, Django's
// custom_migration_operations.operations and .more_operations.
const (
	customOpsImportPath = "github.com/oliverhaas/djangogo/tests/custommigrationoperations"
	moreOpsImportPath   = customOpsImportPath + "/moreoperations"
)

// customOpsImports is the import block of a migration with operations of
// package custommigrationoperations, Django's {"import custom_migration_operations.operations"}.
const customOpsImports = "import (\n" + importMigrations + "\tcustommigrationoperations \"" + customOpsImportPath + "\"\n)\n"

// writeOperation renders a migration with the operation op. It returns the
// text of the operation without the indentation of the file, as Django's
// OperationWriter(operation, indentation=0) returns it, and the whole file.
func writeOperation(t *testing.T, op migrations.Operation) (buff, src string) {
	t.Helper()
	src = renderOperation(t, op)
	const start, end = "\t\tOperations: []migrations.Operation{\n", "\n\t\t},\n"
	i := strings.Index(src, start)
	j := strings.LastIndex(src, end)
	if i < 0 || j < i+len(start) {
		t.Fatalf("no operations in:\n%s", src)
	}
	lines := strings.Split(src[i+len(start):j], "\n")
	for n, line := range lines {
		lines[n] = strings.TrimPrefix(line, "\t\t\t")
	}
	return strings.Join(lines, "\n"), src
}

// Go: an operation without fields is an empty composite literal, where
// Django calls the class without arguments.
//
// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_empty_signature
func TestOperationWriterEmptySignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.TestOperation{})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.TestOperation{},")
}

// Go: the positional arguments of Django's operation are fields of the
// struct, which the literal names, as Django names them by their parameters.
//
// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_args_signature
func TestOperationWriterArgsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ArgsOperation{Arg1: 1, Arg2: 2})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ArgsOperation{\n"+
		"\tArg1: 1,\n"+
		"\tArg2: 2,\n"+
		"},")
}

// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_kwargs_signature
func TestOperationWriterKwargsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.KwargsOperation{Kwarg1: 1})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.KwargsOperation{\n"+
		"\tKwarg1: 1,\n"+
		"},")
}

// Go: a field left at its zero value is left out of the literal, as Django
// leaves out a keyword argument of None. gofmt aligns the values.
//
// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_args_kwargs_signature
func TestOperationWriterArgsKwargsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ArgsKwargsOperation{Arg1: 1, Arg2: 2, Kwarg2: 4})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ArgsKwargsOperation{\n"+
		"\tArg1:   1,\n"+
		"\tArg2:   2,\n"+
		"\tKwarg2: 4,\n"+
		"},")
}

// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_nested_args_signature
func TestOperationWriterNestedArgsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ArgsOperation{
		Arg1: custommigrationoperations.ArgsOperation{Arg1: 1, Arg2: 2},
		Arg2: custommigrationoperations.KwargsOperation{Kwarg1: 3, Kwarg2: 4},
	})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ArgsOperation{\n"+
		"\tArg1: custommigrationoperations.ArgsOperation{\n"+
		"\t\tArg1: 1,\n"+
		"\t\tArg2: 2,\n"+
		"\t},\n"+
		"\tArg2: custommigrationoperations.KwargsOperation{\n"+
		"\t\tKwarg1: 3,\n"+
		"\t\tKwarg2: 4,\n"+
		"\t},\n"+
		"},")
}

// Go: a string is a double-quoted Go literal, which keeps the line break as
// an escape, as Django's repr does.
//
// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_multiline_args_signature
func TestOperationWriterMultilineArgsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ArgsOperation{Arg1: "test\n    arg1", Arg2: "test\narg2"})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ArgsOperation{\n"+
		"\tArg1: \"test\\n    arg1\",\n"+
		"\tArg2: \"test\\narg2\",\n"+
		"},")
}

// Go: there is no serialization_expand_args. A slice whose elements fit on
// one line stays on one line, as gofmt leaves it; a slice with an element
// that spans lines gets a line per element, as
// TestOperationWriterNestedOperationExpandArgsSignature shows.
//
// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_expand_args_signature
func TestOperationWriterExpandArgsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ExpandArgsOperation{Arg: []any{1, 2}})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ExpandArgsOperation{\n"+
		"\tArg: []any{1, 2},\n"+
		"},")
}

// Ported from Django: tests/migrations/test_writer.py::OperationWriterTests.test_nested_operation_expand_args_signature
func TestOperationWriterNestedOperationExpandArgsSignature(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.ExpandArgsOperation{Arg: []any{
		custommigrationoperations.KwargsOperation{Kwarg1: 1, Kwarg2: 2},
	}})
	assertContains(t, src, customOpsImports)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.ExpandArgsOperation{\n"+
		"\tArg: []any{\n"+
		"\t\tcustommigrationoperations.KwargsOperation{\n"+
		"\t\t\tKwarg1: 1,\n"+
		"\t\t\tKwarg2: 2,\n"+
		"\t\t},\n"+
		"\t},\n"+
		"},")
}

// Go: the test reads the source instead of running it. The two operations
// named TestOperation come from two packages, which the file imports under
// their own names, and the CreateModel of package custommigrationoperations stays apart from
// the one of package migrations.
//
// Ported from Django: tests/migrations/test_writer.py::WriterTests.test_custom_operation
func TestWriterCustomOperation(t *testing.T) {
	src := renderOps(t,
		custommigrationoperations.TestOperation{},
		custommigrationoperations.CreateModel{},
		migrations.CreateModel{Name: "MyModel"},
		moreoperations.TestOperation{},
	)
	assertContains(t, src, "import (\n"+importMigrations+
		"\tcustommigrationoperations \""+customOpsImportPath+"\"\n"+
		"\tmoreoperations \""+moreOpsImportPath+"\"\n"+
		")\n")
	assertContains(t, src, "\t\tOperations: []migrations.Operation{\n"+
		"\t\t\tcustommigrationoperations.TestOperation{},\n"+
		"\t\t\tcustommigrationoperations.CreateModel{},\n"+
		"\t\t\tmigrations.CreateModel{\n"+
		"\t\t\t\tName:   \"MyModel\",\n"+
		"\t\t\t\tFields: []migrations.FieldState{},\n"+
		"\t\t\t},\n"+
		"\t\t\tmoreoperations.TestOperation{},\n"+
		"\t\t},\n")
}

// No Django test exists: a field of a custom operation is written with the
// literal of its type. A constant in an interface that would not keep its
// type gets a conversion, a map is written with its keys in order, the
// values the migration state holds are written as the state writes them,
// and a pointer to a struct is the address of a literal.
func TestWriterCustomOperationFieldTypes(t *testing.T) {
	buff, src := writeOperation(t, custommigrationoperations.TypedOperation{
		Name:       "x",
		Count:      3,
		Ratio:      1,
		Small:      0.5,
		Mode:       "fast",
		Any:        custommigrationoperations.Mode("slow"),
		Names:      []string{"a", "b"},
		Options:    map[string]any{"b": int64(2), "a": true},
		Field:      migrations.FieldState{Name: "f", Column: "f", Kind: orm.KindInt},
		Operations: []migrations.Operation{migrations.DeleteModel{Name: "Old"}},
		Next:       &custommigrationoperations.ArgsOperation{Arg1: 1.5},
	})
	assertContains(t, src, importORM)
	djangotest.AssertEqual(t, buff, "custommigrationoperations.TypedOperation{\n"+
		"\tName:       \"x\",\n"+
		"\tCount:      3,\n"+
		"\tRatio:      1.0,\n"+
		"\tSmall:      0.5,\n"+
		"\tMode:       \"fast\",\n"+
		"\tAny:        custommigrationoperations.Mode(\"slow\"),\n"+
		"\tNames:      []string{\"a\", \"b\"},\n"+
		"\tOptions:    map[string]any{\"a\": true, \"b\": int64(2)},\n"+
		"\tField:      migrations.FieldState{Name: \"f\", Column: \"f\", Kind: orm.KindInt},\n"+
		"\tOperations: []migrations.Operation{migrations.DeleteModel{Name: \"Old\"}},\n"+
		"\tNext: &custommigrationoperations.ArgsOperation{\n"+
		"\t\tArg1: 1.5,\n"+
		"\t},\n"+
		"},")
}

// No Django test exists: Django imports the module of any operation. A Go
// file cannot set an unexported field or name an unexported type of another
// package, so the writer refuses such an operation, as it refuses a value
// without a Go literal. The package of the file names its own types.
func TestWriterCustomOperationRefused(t *testing.T) {
	for name, op := range map[string]migrations.Operation{
		"unexported field": custommigrationoperations.NewHiddenOperation("a", "b"),
		"unexported type":  plainOperation{},
		"complex number":   custommigrationoperations.ArgsOperation{Arg1: complex(1, 2)},
	} {
		_, err := migrations.RenderMigration("migrations", migrations.Migration{
			App: "migrations", Name: "0001_initial", Operations: []migrations.Operation{op},
		})
		if !errors.Is(err, migrations.ErrNotSerializable) {
			t.Errorf("%s: RenderMigration error = %v, want ErrNotSerializable", name, err)
		}
	}

	// An unexported field at its zero value is left out.
	buff, _ := writeOperation(t, custommigrationoperations.NewHiddenOperation("a", ""))
	djangotest.AssertEqual(t, buff, "custommigrationoperations.HiddenOperation{\n\tVisible: \"a\",\n},")

	src, _, err := migrations.RenderMigrationWith("migrations", migrations.Migration{
		App: "migrations", Name: "0001_initial", Operations: []migrations.Operation{plainOperation{}},
	}, migrations.RenderOptions{ImportPath: thisImportPath})
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, "\t\t\tplainOperation{},\n")
	assertNotContains(t, src, thisImportPath)
}
