package serializers_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// YamlSerializerTestCase and YamlSerializerTransactionTestCase run the shared
// tests of SerializersTestBase and SerializersTransactionTestBase for yaml;
// testFormats holds "yaml", and the yaml cases of the helpers in
// models_test.go hold the yaml texts of the test case.

// Ported from Django: tests/serializers/test_yaml.py::YamlSerializerTestCase.test_yaml_deserializer_exception
// Check that malformed YAML input yields a DeserializationError.
func TestYamlSerializerDeserializerException(t *testing.T) {
	djangotest.EachDB(t, serializerModels(), func(t *testing.T, db *orm.DB) {
		_, err := collectDeserialized(context.Background(), db, "yaml", "{")
		djangotest.AssertErrorIs(t, err, serializers.ErrDeserialization)
	})
}

// No Django test exists: strings that a YAML 1.1 reader resolves to another
// type are single-quoted, as PyYAML writes them, and read back as strings.
func TestYamlSerializerQuotesAmbiguousStrings(t *testing.T) {
	names := []string{"10:00:00", "yes", "", "12.30", "plain text"}
	const want = `- model: serializers.author
  pk: 1
  fields:
    name: '10:00:00'
- model: serializers.author
  pk: 2
  fields:
    name: 'yes'
- model: serializers.author
  pk: 3
  fields:
    name: ''
- model: serializers.author
  pk: 4
  fields:
    name: '12.30'
- model: serializers.author
  pk: 5
  fields:
    name: plain text
`
	djangotest.EachDB(t, serializerModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		authors := make([]Author, len(names))
		for i, name := range names {
			authors[i] = Author{ID: int64(i + 1), Name: name}
		}
		out, err := serializers.Serialize(ctx, db, "yaml", authors)
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		djangotest.AssertEqual(t, out, want)

		objs, err := collectDeserialized(ctx, db, "yaml", out)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		djangotest.AssertEqual(t, len(objs), len(names))
		for i, obj := range objs {
			djangotest.AssertEqual(t, *obj.Object.(*Author), authors[i])
		}
	})
}

// No Django test exists: a string with line breaks round-trips, as PyYAML
// writes it quoted.
func TestYamlSerializerMultilineString(t *testing.T) {
	djangotest.EachDB(t, serializerModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		author := Author{ID: 1, Name: "two\n  lines "}
		out, err := serializers.Serialize(ctx, db, "yaml", []Author{author})
		if err != nil {
			t.Fatalf("Serialize: %v", err)
		}
		objs, err := collectDeserialized(ctx, db, "yaml", out)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		djangotest.AssertEqual(t, *objs[0].Object.(*Author), author)
	})
}

// No Django test exists: anchors, aliases and merge keys resolve as in
// PyYAML's SafeLoader, and a later key replaces a merged one.
func TestYamlDeserializerMergeKeys(t *testing.T) {
	const data = `- model: serializers.author
  pk: 1
  fields: &jane
    name: Jane
- model: serializers.author
  pk: 2
  fields:
    <<: *jane
    name: Joe
- model: serializers.author
  pk: 3
  fields: *jane
`
	djangotest.EachDB(t, serializerModels(), func(t *testing.T, db *orm.DB) {
		objs, err := collectDeserialized(context.Background(), db, "yaml", data)
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		djangotest.AssertEqual(t, len(objs), 3)
		djangotest.AssertEqual(t, *objs[0].Object.(*Author), Author{ID: 1, Name: "Jane"})
		djangotest.AssertEqual(t, *objs[1].Object.(*Author), Author{ID: 2, Name: "Joe"})
		djangotest.AssertEqual(t, *objs[2].Object.(*Author), Author{ID: 3, Name: "Jane"})
	})
}

// No Django test exists: a document whose aliases expand without bound, by
// nesting or by pointing at an ancestor, yields a DeserializationError
// instead of exhausting memory.
func TestYamlDeserializerExcessiveAliasing(t *testing.T) {
	var b strings.Builder
	b.WriteString("- &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 10; i++ {
		prev := "*a" + string(rune('0'+i-1))
		b.WriteString("- &a" + string(rune('0'+i)) + " [" + strings.Repeat(prev+", ", 9) + prev + "]\n")
	}
	documents := map[string]string{
		"nested": b.String(),
		"cycle":  "- &a [*a]\n",
	}
	djangotest.EachDB(t, serializerModels(), func(t *testing.T, db *orm.DB) {
		for name, data := range documents {
			_, err := collectDeserialized(context.Background(), db, "yaml", data)
			if err == nil {
				t.Errorf("%s: no error", name)
				continue
			}
			djangotest.AssertErrorIs(t, err, serializers.ErrDeserialization)
		}
	})
}
