package serializers_test

import (
	"context"
	"database/sql/driver"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/internal/pyjson"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/serializers"
)

// testFormats holds the serializer formats exercised by SerializersTestBase and
// SerializersTransactionTestBase tests.
var testFormats = []string{"json", "jsonl", "xml", "yaml"}

// CategoryMetaData is Django's serializers.CategoryMetaData.
type CategoryMetaData struct {
	orm.RelCache
	ID    int64
	Kind  string `orm:"max_length=10"`
	Name  string `orm:"max_length=10"`
	Value string `orm:"max_length=10"`
}

// Meta sets the unique_together constraint on CategoryMetaData.
func (CategoryMetaData) Meta() orm.Meta {
	return orm.Meta{UniqueTogether: [][]string{{"kind", "name"}}}
}

// String formats CategoryMetaData as "[kind:name]=value".
func (c CategoryMetaData) String() string {
	return fmt.Sprintf("[%s:%s]=%s", c.Kind, c.Name, c.Value)
}

// NaturalKey returns the (kind, name) natural key of CategoryMetaData.
func (c CategoryMetaData) NaturalKey() []any {
	return []any{c.Kind, c.Name}
}

// GetByNaturalKey looks up a CategoryMetaData row by (kind, name).
func (*CategoryMetaData) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 2 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[CategoryMetaData](db).Get(ctx, "kind", key[0], "name", key[1])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Category is Django's serializers.Category.
type Category struct {
	orm.RelCache
	ID       int64
	Name     string                   `orm:"max_length=20"`
	MetaData orm.FK[CategoryMetaData] `orm:"null;on_delete=set_null"`
}

// Meta orders Category rows by name.
func (Category) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"name"}}
}

// String returns the category name.
func (c Category) String() string { return c.Name }

// Author is Django's serializers.Author.
type Author struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=20"`
}

// Meta orders Author rows by name.
func (Author) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"name"}}
}

// String returns the author name.
func (a Author) String() string { return a.Name }

// Topic is Django's serializers.Topic.
type Topic struct {
	orm.RelCache
	ID       int64
	Name     string           `orm:"max_length=255"`
	Category orm.FK[Category] `orm:"on_delete=cascade"`
}

// Article is Django's serializers.Article.
type Article struct {
	orm.RelCache
	ID         int64
	Author     orm.FK[Author] `orm:"on_delete=cascade"`
	Headline   string         `orm:"max_length=50"`
	PubDate    time.Time
	Categories orm.M2M[Category]
	MetaData   orm.M2M[CategoryMetaData]
	Topics     orm.M2M[Topic]
}

// Meta orders Article rows by pub_date.
func (Article) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"pub_date"}}
}

// String returns the article headline.
func (a Article) String() string { return a.Headline }

// AuthorProfile is Django's serializers.AuthorProfile.
type AuthorProfile struct {
	orm.RelCache
	Author      orm.O2O[Author] `orm:"pk;on_delete=cascade"`
	DateOfBirth orm.Date
}

// Score is Django's serializers.Score.
type Score struct {
	ID    int64
	Score float64
}

// Actor is Django's serializers.Actor, whose primary key is its name.
type Actor struct {
	Name string `orm:"pk;max_length=20"`
}

// Meta orders Actor rows by name.
func (Actor) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"name"}}
}

// Movie is Django's serializers.Movie, with a foreign key to an Actor.
type Movie struct {
	ID    int64
	Actor orm.FK[Actor] `orm:"on_delete=cascade"`
	Title string        `orm:"max_length=50"`
	Price orm.Decimal   `orm:"max_digits=6;decimal_places=2;default=0.00"`
}

// Meta orders Movie rows by title.
func (Movie) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"title"}}
}

// Team is Django's serializers.Team, the value of TeamField.
type Team struct {
	Title string
}

// ToString returns the title, Django's Team.to_string.
func (t Team) ToString() string { return t.Title }

// Scan builds the team from its title, TeamField.from_db_value and
// to_python.
func (t *Team) Scan(src any) error {
	s, _ := src.(string)
	t.Title = s
	return nil
}

// Value returns the title, TeamField.get_db_prep_save.
func (t Team) Value() (driver.Value, error) { return t.Title, nil }

// Player is Django's serializers.Player. The tag of Team gives the base
// field and the options of TeamField.
type Player struct {
	ID   int64
	Name string `orm:"max_length=50"`
	Rank int64
	Team Team `orm:"type=char;max_length=100"`
}

// ComplexModel is Django's serializers.ComplexModel.
type ComplexModel struct {
	ID     int64
	Field1 string `orm:"max_length=10"`
	Field2 string `orm:"max_length=10"`
	Field3 string `orm:"max_length=10"`
}

// Anchor is Django's serializers.Anchor.
type Anchor struct {
	ID   int64
	Data string `orm:"max_length=30"`
}

// Meta orders Anchor rows by id.
func (Anchor) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"id"}}
}

// M2MData is Django's serializers.M2MData.
type M2MData struct {
	ID   int64
	Data orm.M2M[Anchor]
}

// NaturalKeyAnchor is Django's serializers.NaturalKeyAnchor.
type NaturalKeyAnchor struct {
	orm.RelCache
	ID    int64
	Data  string  `orm:"max_length=100;unique"`
	Title *string `orm:"max_length=100;null"`
}

// NaturalKey returns the single-element natural key (data,) of NaturalKeyAnchor.
func (n NaturalKeyAnchor) NaturalKey() []any {
	return []any{n.Data}
}

// GetByNaturalKey looks up a NaturalKeyAnchor row by data.
func (*NaturalKeyAnchor) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[NaturalKeyAnchor](db).Get(ctx, "data", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FKDataNaturalKey is Django's serializers.FKDataNaturalKey.
type FKDataNaturalKey struct {
	orm.RelCache
	ID   int64
	Data orm.FK[NaturalKeyAnchor] `orm:"null;on_delete=set_null"`
}

// NaturalKeyThing is Django's serializers.NaturalKeyThing.
type NaturalKeyThing struct {
	orm.RelCache
	ID          int64
	Key         string                   `orm:"max_length=100;unique"`
	OtherThing  orm.FK[NaturalKeyThing]  `orm:"null;on_delete=cascade"`
	OtherThings orm.M2M[NaturalKeyThing] `orm:"related_name=thing_m2m_set;symmetrical=false"`
}

// String returns the key of NaturalKeyThing.
func (n NaturalKeyThing) String() string { return n.Key }

// NaturalKey returns the single-element natural key (key,) of NaturalKeyThing.
func (n NaturalKeyThing) NaturalKey() []any {
	return []any{n.Key}
}

// GetByNaturalKey looks up a NaturalKeyThing row by key.
func (*NaturalKeyThing) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[NaturalKeyThing](db).Get(ctx, "key", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// NaturalPKWithDefault is Django's serializers.NaturalPKWithDefault.
type NaturalPKWithDefault struct {
	orm.RelCache
	ID   orm.UUID `orm:"pk;default=uuid4;editable=false"`
	Name string   `orm:"max_length=100;unique"`
}

// NaturalKey returns the single-element natural key (name,) of NaturalPKWithDefault.
func (n NaturalPKWithDefault) NaturalKey() []any {
	return []any{n.Name}
}

// GetByNaturalKey looks up a NaturalPKWithDefault row by name.
func (*NaturalPKWithDefault) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[NaturalPKWithDefault](db).Get(ctx, "name", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FKAsPKNoNaturalKey is Django's serializers.FKAsPKNoNaturalKey, whose
// primary key is a foreign key to NaturalKeyAnchor.
type FKAsPKNoNaturalKey struct {
	orm.RelCache
	PkFk orm.FK[NaturalKeyAnchor] `orm:"pk;on_delete=cascade"`
}

// NaturalKey panics, as the serializers must not call it.
func (FKAsPKNoNaturalKey) NaturalKey() []any {
	panic("This method was not expected to be called.")
}

// GetByNaturalKey returns an error, as Django's FKAsPKNoNaturalKeyManager
// defers to a Manager without get_by_natural_key.
func (*FKAsPKNoNaturalKey) GetByNaturalKey(context.Context, *orm.DB, ...any) (any, error) {
	return nil, errors.New("FKAsPKNoNaturalKey has no get_by_natural_key")
}

// BaseModel is Django's serializers.BaseModel.
type BaseModel struct {
	ID         int64
	ParentData int64
}

// ProxyBaseModel is Django's serializers.ProxyBaseModel.
type ProxyBaseModel struct{ BaseModel }

// Meta makes ProxyBaseModel a proxy.
func (ProxyBaseModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// ProxyProxyBaseModel is Django's serializers.ProxyProxyBaseModel.
type ProxyProxyBaseModel struct{ ProxyBaseModel }

// Meta makes ProxyProxyBaseModel a proxy.
func (ProxyProxyBaseModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Parent is Django's serializers.Parent from models/multi_table.py.
type Parent struct {
	orm.RelCache
	ID         int64
	ParentData string `orm:"max_length=30;unique"`
	// ParentM2m is spelled so that its attribute is Django's parent_m2m.
	ParentM2m orm.M2M[Parent]
}

// NaturalKey returns the natural key (parent_data,) of Parent.
func (p Parent) NaturalKey() []any { return []any{p.ParentData} }

// GetByNaturalKey looks up a Parent row by parent_data, Django's
// ParentManager.get_by_natural_key.
func (*Parent) GetByNaturalKey(ctx context.Context, db *orm.DB, key ...any) (any, error) {
	if len(key) != 1 {
		return nil, orm.ErrDoesNotExist
	}
	row, err := orm.Query[Parent](db).Get(ctx, "parent_data", key[0])
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Child is Django's serializers.Child from models/multi_table.py, a child of
// Parent under multi-table inheritance.
type Child struct {
	Parent
	ChildData string `orm:"max_length=30;unique"`
}

// serializerModels returns the test models registered under the "serializers" app.
func serializerModels() []any {
	return []any{
		contenttypes.App{},
		djangotest.App("serializers",
			append([]any{
				&CategoryMetaData{},
				&Category{},
				&Author{},
				&Topic{},
				&Article{},
				&AuthorProfile{},
				&Actor{},
				&Movie{},
				&Score{},
				&Player{},
				&ComplexModel{},
				&Anchor{},
				&M2MData{},
				&NaturalKeyAnchor{},
				&FKDataNaturalKey{},
				&NaturalKeyThing{},
				&NaturalPKWithDefault{},
				&FKAsPKNoNaturalKey{},
				&BaseModel{},
				&ProxyBaseModel{},
				&ProxyProxyBaseModel{},
				&Parent{},
				&Child{},
			}, serializerDataModels()...)...,
		),
	}
}

// baseTestData holds the rows created by SerializersTestBase.setUpTestData.
type baseTestData struct {
	sports *Category
	music  *Category
	opEd   *Category
	joe    *Author
	jane   *Author
	a1     *Article
	a2     *Article
}

// seedBaseTestData populates db with the rows of SerializersTestBase.setUpTestData.
func seedBaseTestData(t *testing.T, db *orm.DB) baseTestData {
	t.Helper()
	ctx := context.Background()

	sports := mustCreate(t, db, &Category{Name: "Sports"})
	music := mustCreate(t, db, &Category{Name: "Music"})
	opEd := mustCreate(t, db, &Category{Name: "Op-Ed"})

	joe := mustCreate(t, db, &Author{Name: "Joe"})
	jane := mustCreate(t, db, &Author{Name: "Jane"})

	a1 := mustCreate(t, db, &Article{
		Author:   fkTo[Author](jane.ID),
		Headline: "Poker has no place on ESPN",
		PubDate:  time.Date(2006, 6, 16, 11, 0, 0, 0, time.UTC),
	})
	if err := orm.Many[Category](db, a1, "categories").Set(ctx, []*Category{sports, opEd}); err != nil {
		t.Fatalf("Set a1 categories: %v", err)
	}

	a2 := mustCreate(t, db, &Article{
		Author:   fkTo[Author](joe.ID),
		Headline: "Time to reform copyright",
		PubDate:  time.Date(2006, 6, 16, 13, 0, 11, 345*1000, time.UTC),
	})
	if err := orm.Many[Category](db, a2, "categories").Set(ctx, []*Category{music, opEd}); err != nil {
		t.Fatalf("Set a2 categories: %v", err)
	}

	return baseTestData{
		sports: sports,
		music:  music,
		opEd:   opEd,
		joe:    joe,
		jane:   jane,
		a1:     a1,
		a2:     a2,
	}
}

// mustCreate inserts obj into db and fails the test on error.
func mustCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("Create(%T): %v", obj, err)
	}
	return obj
}

// fkTo returns an orm.FK[T] with pk set.
func fkTo[T any](pk int64) orm.FK[T] {
	var f orm.FK[T]
	f.SetPK(pk)
	return f
}

// o2oTo returns an orm.O2O[T] with pk set.
func o2oTo[T any](pk int64) orm.O2O[T] {
	var o orm.O2O[T]
	o.SetPK(pk)
	return o
}

// collectDeserialized drains an iter.Seq2[*serializers.DeserializedObject, error]
// into a slice or returns the first error encountered.
func collectDeserialized(
	ctx context.Context,
	db *orm.DB,
	format string,
	data string,
	opts ...serializers.Option,
) ([]*serializers.DeserializedObject, error) {
	var out []*serializers.DeserializedObject
	for obj, err := range serializers.Deserialize(ctx, db, format, strings.NewReader(data), opts...) {
		if err != nil {
			return out, err
		}
		out = append(out, obj)
	}
	return out, nil
}

// validateOutput reports whether serialStr is valid serialized output for format.
func validateOutput(format, serialStr string) bool {
	switch format {
	case "json":
		_, err := pyjson.Decode([]byte(serialStr))
		return err == nil
	case "jsonl":
		for _, line := range strings.Split(serialStr, "\n") {
			if line == "" {
				continue
			}
			if _, err := pyjson.Decode([]byte(line)); err != nil {
				return false
			}
		}
		return true
	case "xml":
		dec := xml.NewDecoder(strings.NewReader(serialStr))
		seenRoot := false
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return seenRoot
			}
			if err != nil {
				return false
			}
			if _, ok := tok.(xml.StartElement); ok {
				seenRoot = true
			}
		}
	case "yaml":
		var v any
		return yaml.Unmarshal([]byte(serialStr), &v) == nil
	default:
		return false
	}
}

// loadYAMLObjects parses yaml serializer output into its list of objects,
// as Django's yaml.safe_load in the yaml helpers of YamlSerializerTestCase.
func loadYAMLObjects(t *testing.T, serialStr string) []map[string]any {
	t.Helper()
	var objs []map[string]any
	if err := yaml.Unmarshal([]byte(serialStr), &objs); err != nil {
		t.Fatalf("Decode YAML: %v", err)
	}
	return objs
}

// getPKValues extracts the pk values from serialStr for format.
func getPKValues(t *testing.T, format, serialStr string) []any {
	t.Helper()
	switch format {
	case "json":
		v, err := pyjson.Decode([]byte(serialStr))
		if err != nil {
			t.Fatalf("Decode JSON: %v", err)
		}
		list, ok := v.([]any)
		if !ok {
			t.Fatalf("expected JSON list, got %T", v)
		}
		out := make([]any, 0, len(list))
		for _, item := range list {
			obj, ok := item.(pyjson.Object)
			if !ok {
				t.Fatalf("expected JSON object, got %T", item)
			}
			pk, _ := obj.Get("pk")
			out = append(out, pk)
		}
		return out
	case "jsonl":
		var out []any
		for _, line := range strings.Split(serialStr, "\n") {
			if line == "" {
				continue
			}
			v, err := pyjson.Decode([]byte(line))
			if err != nil {
				t.Fatalf("Decode JSONL: %v", err)
			}
			obj, ok := v.(pyjson.Object)
			if !ok {
				t.Fatalf("expected JSON object, got %T", v)
			}
			pk, _ := obj.Get("pk")
			out = append(out, pk)
		}
		return out
	case "xml":
		var out []any
		dec := xml.NewDecoder(strings.NewReader(serialStr))
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return out
			}
			if err != nil {
				t.Fatalf("Decode XML: %v", err)
			}
			se, ok := tok.(xml.StartElement)
			if !ok || se.Name.Local != "object" {
				continue
			}
			var pk any
			for _, a := range se.Attr {
				if a.Name.Local == "pk" && a.Value != "" {
					pk = a.Value
					break
				}
			}
			out = append(out, pk)
		}
	case "yaml":
		var out []any
		for _, obj := range loadYAMLObjects(t, serialStr) {
			out = append(out, obj["pk"])
		}
		return out
	default:
		t.Fatalf("unsupported format %q", format)
		return nil
	}
}

// getFieldValues extracts the values of fieldName across all objects in
// serialStr for format.
func getFieldValues(t *testing.T, format, serialStr, fieldName string) []any {
	t.Helper()
	switch format {
	case "json":
		v, err := pyjson.Decode([]byte(serialStr))
		if err != nil {
			t.Fatalf("Decode JSON: %v", err)
		}
		list, ok := v.([]any)
		if !ok {
			t.Fatalf("expected JSON list, got %T", v)
		}
		var out []any
		for _, item := range list {
			obj, ok := item.(pyjson.Object)
			if !ok {
				t.Fatalf("expected JSON object, got %T", item)
			}
			fieldsRaw, ok := obj.Get("fields")
			if !ok {
				continue
			}
			fieldsObj, ok := fieldsRaw.(pyjson.Object)
			if !ok {
				continue
			}
			if val, found := fieldsObj.Get(fieldName); found {
				out = append(out, val)
			}
		}
		return out
	case "jsonl":
		var out []any
		for _, line := range strings.Split(serialStr, "\n") {
			if line == "" {
				continue
			}
			v, err := pyjson.Decode([]byte(line))
			if err != nil {
				t.Fatalf("Decode JSONL: %v", err)
			}
			obj, ok := v.(pyjson.Object)
			if !ok {
				t.Fatalf("expected JSON object, got %T", v)
			}
			fieldsRaw, ok := obj.Get("fields")
			if !ok {
				continue
			}
			fieldsObj, ok := fieldsRaw.(pyjson.Object)
			if !ok {
				continue
			}
			if val, found := fieldsObj.Get(fieldName); found {
				out = append(out, val)
			}
		}
		return out
	case "xml":
		var out []any
		dec := xml.NewDecoder(strings.NewReader(serialStr))
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return out
			}
			if err != nil {
				t.Fatalf("Decode XML: %v", err)
			}
			se, ok := tok.(xml.StartElement)
			if !ok || se.Name.Local != "field" {
				continue
			}
			matched := false
			for _, a := range se.Attr {
				if a.Name.Local == "name" && a.Value == fieldName {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
			var b strings.Builder
			depth := 1
			for depth > 0 {
				inner, err := dec.Token()
				if err != nil {
					t.Fatalf("Decode XML field: %v", err)
				}
				switch it := inner.(type) {
				case xml.StartElement:
					depth++
				case xml.EndElement:
					depth--
				case xml.CharData:
					if depth == 1 {
						b.Write(it)
					}
				}
			}
			out = append(out, b.String())
		}
	case "yaml":
		// Django's helper returns each value as a string, as the YAML
		// reader gives some fields other types.
		var out []any
		for _, obj := range loadYAMLObjects(t, serialStr) {
			fields, ok := obj["fields"].(map[string]any)
			if !ok {
				continue
			}
			val, found := fields[fieldName]
			if !found {
				continue
			}
			if s, ok := val.(string); ok {
				out = append(out, s)
			} else {
				out = append(out, fmt.Sprint(val))
			}
		}
		return out
	default:
		t.Fatalf("unsupported format %q", format)
		return nil
	}
}

// pkLessSerializedString returns the format-specific pkless fixture string for
// TestSerializersPKLessSerializedStrings.
func pkLessSerializedString(t *testing.T, format string) string {
	t.Helper()
	switch format {
	case "json":
		return `[
    {
        "pk": null,
        "model": "serializers.category",
        "fields": {"name": "Reference"}
    }, {
        "model": "serializers.category",
        "fields": {"name": "Non-fiction"}
    }]`
	case "jsonl":
		return "{\"pk\": null,\"model\": \"serializers.category\",\"fields\": {\"name\": \"Reference\"}}\n" +
			"{\"model\": \"serializers.category\",\"fields\": {\"name\": \"Non-fiction\"}}"
	case "xml":
		return `<?xml version="1.0" encoding="utf-8"?>
<django-objects version="1.0">
    <object model="serializers.category">
        <field type="CharField" name="name">Reference</field>
    </object>
    <object model="serializers.category">
        <field type="CharField" name="name">Non-fiction</field>
    </object>
</django-objects>`
	case "yaml":
		return `- model: serializers.category
  pk: null
  fields:
    name: Reference
- model: serializers.category
  fields:
    name: Non-fiction`
	default:
		t.Fatalf("unsupported format %q", format)
		return ""
	}
}

// mappingOrderingTemplate returns the format-specific expected output template
// for TestSerializersDeterministicMappingOrdering.
func mappingOrderingTemplate(t *testing.T, format string) string {
	t.Helper()
	switch format {
	case "json":
		return `[
{
  "model": "serializers.article",
  "pk": %d,
  "fields": {
    "author": %d,
    "headline": "Poker has no place on ESPN",
    "pub_date": "2006-06-16T11:00:00Z",
    "categories": [
      %d,
      %d
    ],
    "meta_data": [],
    "topics": []
  }
}
]
`
	case "jsonl":
		return "{\"model\": \"serializers.article\",\"pk\": %d," +
			"\"fields\": {" +
			"\"author\": %d," +
			"\"headline\": \"Poker has no place on ESPN\"," +
			"\"pub_date\": \"2006-06-16T11:00:00Z\"," +
			"\"categories\": [%d,%d]," +
			"\"meta_data\": []," +
			"\"topics\": []}}\n"
	case "xml":
		return `<?xml version="1.0" encoding="utf-8"?>
<django-objects version="1.0">
  <object model="serializers.article" pk="%d">
    <field name="author" rel="ManyToOneRel" to="serializers.author">%d</field>
    <field name="headline" type="CharField">Poker has no place on ESPN</field>
    <field name="pub_date" type="DateTimeField">2006-06-16T11:00:00+00:00</field>
    <field name="categories" rel="ManyToManyRel" to="serializers.category"><object pk="%d"></object><object pk="%d"></object></field>
    <field name="meta_data" rel="ManyToManyRel" to="serializers.categorymetadata"></field>
    <field name="topics" rel="ManyToManyRel" to="serializers.topic"></field>
  </object>
</django-objects>`
	case "yaml":
		return `- model: serializers.article
  pk: %d
  fields:
    author: %d
    headline: Poker has no place on ESPN
    pub_date: 2006-06-16 11:00:00+00:00
    categories:
    - %d
    - %d
    meta_data: []
    topics: []
`
	default:
		t.Fatalf("unsupported format %q", format)
		return ""
	}
}

// forwardRefsSerializedString returns the format-specific fixture string for
// TestSerializersForwardRefs.
func forwardRefsSerializedString(t *testing.T, format string) string {
	t.Helper()
	switch format {
	case "json":
		return `[
    {
        "pk": 1,
        "model": "serializers.article",
        "fields": {
            "headline": "Forward references pose no problem",
            "pub_date": "2006-06-16T15:00:00",
            "categories": [1],
            "author": 1
        }
    },
    {
        "pk": 1,
        "model": "serializers.category",
        "fields": {
            "name": "Reference"
        }
    },
    {
        "pk": 1,
        "model": "serializers.author",
        "fields": {
            "name": "Agnes"
        }
    }]`
	case "jsonl":
		return "{\"pk\": 1,\"model\": \"serializers.article\",\"fields\": {\"headline\": \"Forward references pose no problem\",\"pub_date\": \"2006-06-16T15:00:00\",\"categories\": [1],\"author\": 1}}\n" +
			"{\"pk\": 1,\"model\": \"serializers.category\",\"fields\": {\"name\": \"Reference\"}}\n" +
			"{\"pk\": 1,\"model\": \"serializers.author\",\"fields\": {\"name\": \"Agnes\"}}"
	case "xml":
		return `<?xml version="1.0" encoding="utf-8"?>
<django-objects version="1.0">
    <object pk="1" model="serializers.article">
        <field to="serializers.author" name="author" rel="ManyToOneRel">1</field>
        <field type="CharField" name="headline">Forward references pose no problem</field>
        <field type="DateTimeField" name="pub_date">2006-06-16T15:00:00</field>
        <field to="serializers.category" name="categories" rel="ManyToManyRel">
            <object pk="1"></object>
        </field>
        <field to="serializers.categorymetadata" name="meta_data" rel="ManyToManyRel"></field>
    </object>
    <object pk="1" model="serializers.author">
        <field type="CharField" name="name">Agnes</field>
    </object>
    <object pk="1" model="serializers.category">
        <field type="CharField" name="name">Reference</field></object>
</django-objects>`
	case "yaml":
		return `- model: serializers.article
  pk: 1
  fields:
    headline: Forward references pose no problem
    pub_date: 2006-06-16 15:00:00
    categories: [1]
    author: 1
- model: serializers.category
  pk: 1
  fields:
    name: Reference
- model: serializers.author
  pk: 1
  fields:
    name: Agnes`
	default:
		t.Fatalf("unsupported format %q", format)
		return ""
	}
}
