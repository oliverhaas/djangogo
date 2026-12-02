package orm_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/queries/models.py that the ported tests of
// test_bulk_update.py use besides Note, Tag, Number and Article of
// django_queries_models_test.go. SpecialCategory inherits SimpleCategory
// under multi-table inheritance.

type buCustomPk struct {
	Name  string `orm:"pk;max_length=10"`
	Extra string `orm:"max_length=10"`
}

type buSimpleCategory struct {
	ID   int64
	Name string `orm:"max_length=25"`
}

type buSpecialCategory struct {
	buSimpleCategory
	SpecialName string `orm:"max_length=35"`
}

type buIndividual struct {
	ID    int64
	Alive bool
}

// Meta gives the table name of Django's Individual.
func (buIndividual) Meta() orm.Meta { return orm.Meta{Table: "Individual"} }

type buCustomDbColumn struct {
	ID           int64
	CustomColumn *int64     `orm:"column=custom_name;null"`
	IPAddress    netip.Addr `orm:"null"`
}

type buJSONFieldNullable struct {
	ID        int64
	JSONField json.RawMessage `orm:"null;blank"`
}

type buSingleObject struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

type buRelatedObject struct {
	ID     int64
	Single orm.FK[buSingleObject] `orm:"null;on_delete=set_null"`
	F      *int64                 `orm:"null"`
}

type buOrder struct {
	ID   int64   `orm:"pk;type=int"`
	Name *string `orm:"max_length=12;null;default="`
}

type buValid struct {
	ID     int64
	Valid  string `orm:"max_length=10"`
	Parent orm.M2M[buValid]
}

type buDetail struct {
	ID   int64
	Data string `orm:"max_length=10"`
}

type buMember struct {
	Name    string            `orm:"max_length=10"`
	Details orm.O2O[buDetail] `orm:"pk;on_delete=cascade"`
}

type buPage struct {
	ID   int64
	Text string `orm:"type=text"`
}

type buParagraph struct {
	ID   int64
	Text string `orm:"type=text"`
	Page orm.M2M[buPage]
}

type buFood struct {
	ID   int64
	Name string `orm:"max_length=20;unique"`
}

// buModels returns the models of the queries app that the bulk_update tests
// use.
func buModels() []any {
	return []any{djangotest.App("queries",
		&qDumbCategory{}, &qNamedCategory{}, &qTag{}, &qNote{}, &qNumber{}, &qArticle{},
		&buCustomPk{}, &buSimpleCategory{}, &buSpecialCategory{}, &buIndividual{}, &buCustomDbColumn{},
		&buJSONFieldNullable{}, &buSingleObject{}, &buRelatedObject{}, &buOrder{}, &buValid{},
		&buDetail{}, &buMember{}, &buPage{}, &buParagraph{}, &buFood{},
	)}
}

// buUpdate runs BulkUpdate and fails the test when it fails.
func buUpdate[T any](t *testing.T, db *orm.DB, objs []*T, fields []string, opts ...orm.BulkOption) int64 {
	t.Helper()
	n, err := orm.Query[T](db).BulkUpdate(context.Background(), objs, fields, opts...)
	if err != nil {
		t.Fatalf("BulkUpdate: %v", err)
	}
	return n
}

// buAssertError checks that err holds msg.
func buAssertError(t *testing.T, err error, msg string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatalf("error = %v, want one with %q", err, msg)
	}
}

// buNotes creates the notes of BulkUpdateNoteTests.setUpTestData.
func buNotes(t *testing.T, db *orm.DB) []*qNote {
	notes := make([]*qNote, 0, 10)
	for i := range 10 {
		notes = append(notes, create(t, db, &qNote{Note: fmt.Sprint(i), Misc: fmt.Sprint(i)}))
	}
	return notes
}

// buTags creates the tags of BulkUpdateNoteTests.create_tags.
func buTags(t *testing.T, db *orm.DB) []*qTag {
	tags := make([]*qTag, 0, 10)
	for i := range 10 {
		tags = append(tags, create(t, db, &qTag{Name: fmt.Sprint(i)}))
	}
	return tags
}

// buNoteIDs returns the primary keys of notes.
func buNoteIDs(notes []*qNote) []int64 {
	ids := make([]int64, 0, len(notes))
	for _, n := range notes {
		ids = append(ids, n.ID)
	}
	return ids
}

// buNoteID returns the primary key of a note.
func buNoteID(n qNote) int64 { return n.ID }

// buAssertValues checks the values of key over the rows of T, in any order.
func buAssertValues[T any](t *testing.T, db *orm.DB, key string, want []any) {
	t.Helper()
	got := qcFlat(t, orm.Query[T](db).ValuesList(key))
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", key, got, want)
	}
	rest := slices.Clone(want)
	for _, g := range got {
		i := slices.IndexFunc(rest, func(w any) bool { return equalValue(g, w) })
		if i < 0 {
			t.Fatalf("%s = %v, want %v", key, got, want)
		}
		rest = slices.Delete(rest, i, i+1)
	}
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_simple
func TestBulkUpdateNoteSimple(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		want := make([]any, 0, len(notes))
		for _, note := range notes {
			note.Note = fmt.Sprintf("test-%d", note.ID)
			want = append(want, note.Note)
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			buUpdate(t, db, notes, []string{"note"})
		})
		buAssertValues[qNote](t, db, "note", want)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_multiple_fields
func TestBulkUpdateNoteMultipleFields(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		wantNote := make([]any, 0, len(notes))
		wantMisc := make([]any, 0, len(notes))
		for _, note := range notes {
			note.Note = fmt.Sprintf("test-%d", note.ID)
			note.Misc = fmt.Sprintf("misc-%d", note.ID)
			wantNote = append(wantNote, note.Note)
			wantMisc = append(wantMisc, note.Misc)
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			buUpdate(t, db, notes, []string{"note", "misc"})
		})
		buAssertValues[qNote](t, db, "note", wantNote)
		buAssertValues[qNote](t, db, "misc", wantMisc)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_batch_size
func TestBulkUpdateNoteBatchSize(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		djangotest.AssertNumQueries(t, db, len(notes), func() {
			buUpdate(t, db, notes, []string{"note"}, orm.BatchSize(1))
		})
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_max_batch_size
//
// Go: a row binds its primary key in the IN list and its key and value in
// the CASE, three parameters for one field.
func TestBulkUpdateNoteMaxBatchSize(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		size := bcMaxBatch(db, 3, len(notes))
		djangotest.AssertNumQueries(t, db, (len(notes)+size-1)/size, func() {
			buUpdate(t, db, notes, []string{"note"})
		})
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_unsaved_models
func TestBulkUpdateNoteUnsavedModels(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		objs := append(buNotes(t, db), &qNote{Note: "test", Misc: "test"})
		_, err := orm.Query[qNote](db).BulkUpdate(context.Background(), objs, []string{"note"})
		buAssertError(t, err, "all bulk_update() objects must have a primary key set")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_foreign_keys_do_not_lookup
func TestBulkUpdateNoteForeignKeysDoNotLookup(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		tags := buTags(t, db)
		for i, note := range notes {
			note.Tag = fkOf(tags[i])
		}
		djangotest.AssertNumQueries(t, db, 1, func() {
			buUpdate(t, db, notes, []string{"tag"})
		})
		djangotest.AssertQuerySetEqual(t, orm.Query[qNote](db).Filter("tag__isnull", false).OrderBy("pk"),
			buNoteIDs(notes), buNoteID)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_set_field_to_null
func TestBulkUpdateNoteSetFieldToNull(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		tags := buTags(t, db)
		if _, err := orm.Query[qNote](db).Update(context.Background(), "tag", tags[0]); err != nil {
			t.Fatalf("Update: %v", err)
		}
		for _, note := range notes {
			note.Tag = orm.FK[qTag]{}
		}
		buUpdate(t, db, notes, []string{"tag"})
		djangotest.AssertQuerySetEqual(t, orm.Query[qNote](db).Filter("tag__isnull", true),
			buNoteIDs(notes), buNoteID, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_set_mixed_fields_to_null
func TestBulkUpdateNoteSetMixedFieldsToNull(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		tags := buTags(t, db)
		midpoint := len(notes) / 2
		top, bottom := notes[:midpoint], notes[midpoint:]
		for _, note := range top {
			note.Tag = orm.FK[qTag]{}
		}
		for _, note := range bottom {
			note.Tag = fkOf(tags[0])
		}
		buUpdate(t, db, notes, []string{"tag"})
		djangotest.AssertQuerySetEqual(t, orm.Query[qNote](db).Filter("tag__isnull", true),
			buNoteIDs(top), buNoteID, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, orm.Query[qNote](db).Filter("tag__isnull", false),
			buNoteIDs(bottom), buNoteID, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateNoteTests.test_functions
//
// Go: a struct field cannot hold an expression, so AssignTo gives each note
// the expression that Django sets on the attribute.
func TestBulkUpdateNoteFunctions(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := buNotes(t, db)
		if _, err := orm.Query[qNote](db).Update(context.Background(), "note", "TEST"); err != nil {
			t.Fatal(err)
		}
		opts := make([]orm.BulkOption, 0, len(notes))
		for _, note := range notes {
			opts = append(opts, orm.AssignTo(note, "note", orm.Lower("note")))
		}
		buUpdate(t, db, notes, []string{"note"}, opts...)
		buAssertValues[qNote](t, db, "note", slices.Repeat([]any{"test"}, len(notes)))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_no_fields
func TestBulkUpdateNoFields(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qNote](db).BulkUpdate(context.Background(), nil, nil)
		buAssertError(t, err, "field names must be given to bulk_update()")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_invalid_batch_size
func TestBulkUpdateInvalidBatchSize(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		for _, size := range []int{-1, 0} {
			_, err := orm.Query[qNote](db).BulkUpdate(context.Background(), nil, []string{"note"}, orm.BatchSize(size))
			buAssertError(t, err, "batch size must be a positive integer")
		}
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_nonexistent_field
func TestBulkUpdateNonexistentField(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qNote](db).BulkUpdate(context.Background(), nil, []string{"nonexistent"})
		buAssertError(t, err, "qNote: has no field named 'nonexistent'")
		if !errors.Is(err, orm.ErrFieldError) {
			t.Fatalf("error = %v, want an orm.FieldError", err)
		}
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_update_primary_key
func TestBulkUpdateUpdatePrimaryKey(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[qNote](db).BulkUpdate(context.Background(), nil, []string{"id"})
		buAssertError(t, err, "bulk_update() cannot be used with primary key fields")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_update_custom_primary_key
func TestBulkUpdateUpdateCustomPrimaryKey(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[buCustomPk](db).BulkUpdate(context.Background(), nil, []string{"name"})
		buAssertError(t, err, "bulk_update() cannot be used with primary key fields")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_update_inherited_primary_key
func TestBulkUpdateUpdateInheritedPrimaryKey(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[buSpecialCategory](db).BulkUpdate(context.Background(), nil, []string{"id"})
		buAssertError(t, err, "bulk_update() cannot be used with primary key fields")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_empty_objects
func TestBulkUpdateEmptyObjects(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		var rows int64
		djangotest.AssertNumQueries(t, db, 0, func() {
			rows = buUpdate[qNote](t, db, nil, []string{"note"})
		})
		djangotest.AssertEqual(t, rows, int64(0))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_large_batch
func TestBulkUpdateLargeBatch(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		objs := make([]*qNote, 0, 2000)
		for i := range 2000 {
			objs = append(objs, &qNote{Note: fmt.Sprint(i), Misc: fmt.Sprint(i)})
		}
		bcCreate(t, db, objs)
		rows := mustAll(t, orm.Query[qNote](db))
		notes := make([]*qNote, len(rows))
		for i := range rows {
			notes[i] = &rows[i]
		}
		djangotest.AssertEqual(t, buUpdate(t, db, notes, []string{"note"}), int64(2000))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_updated_rows_when_passing_duplicates
func TestBulkUpdateUpdatedRowsWhenPassingDuplicates(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		note := create(t, db, &qNote{Note: "test-note", Misc: "test"})
		djangotest.AssertEqual(t, buUpdate(t, db, []*qNote{note, note}, []string{"note"}), int64(1))
		// Duplicates in different batches.
		djangotest.AssertEqual(t, buUpdate(t, db, []*qNote{note, note}, []string{"note"}, orm.BatchSize(1)), int64(2))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_only_concrete_fields_allowed
func TestBulkUpdateOnlyConcreteFieldsAllowed(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		obj := create(t, db, &buValid{Valid: "test"})
		detail := create(t, db, &buDetail{Data: "test"})
		paragraph := create(t, db, &buParagraph{Text: "test"})
		create(t, db, &buMember{Name: "test", Details: o2oOf(detail)})
		const msg = "bulk_update() can only be used with concrete fields"
		_, err := orm.Query[buDetail](db).BulkUpdate(ctx, []*buDetail{detail}, []string{"bumember"})
		buAssertError(t, err, msg)
		_, err = orm.Query[buParagraph](db).BulkUpdate(ctx, []*buParagraph{paragraph}, []string{"page"})
		buAssertError(t, err, msg)
		_, err = orm.Query[buValid](db).BulkUpdate(ctx, []*buValid{obj}, []string{"parent"})
		buAssertError(t, err, msg)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_custom_db_columns
func TestBulkUpdateCustomDbColumns(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		one, two := int64(1), int64(2)
		model := create(t, db, &buCustomDbColumn{CustomColumn: &one})
		model.CustomColumn = &two
		buUpdate(t, db, []*buCustomDbColumn{model}, []string{"custom_column"})
		if err := orm.Query[buCustomDbColumn](db).RefreshFromDB(context.Background(), model); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, *model.CustomColumn, int64(2))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_custom_pk
func TestBulkUpdateCustomPk(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		customPks := make([]*buCustomPk, 0, 10)
		for i := range 10 {
			customPks = append(customPks, create(t, db, &buCustomPk{Name: fmt.Sprintf("pk-%d", i)}))
		}
		want := make([]any, 0, len(customPks))
		for _, model := range customPks {
			model.Extra = "extra-" + model.Name
			want = append(want, model.Extra)
		}
		buUpdate(t, db, customPks, []string{"extra"})
		buAssertValues[buCustomPk](t, db, "extra", want)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_falsey_pk_value
func TestBulkUpdateFalseyPkValue(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		name := "test"
		order := create(t, db, &buOrder{ID: 0, Name: &name})
		updated := "updated"
		order.Name = &updated
		buUpdate(t, db, []*buOrder{order}, []string{"name"})
		if err := orm.Query[buOrder](db).RefreshFromDB(context.Background(), order); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, *order.Name, "updated")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_inherited_fields
func TestBulkUpdateInheritedFields(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		categories := make([]*buSpecialCategory, 0, 10)
		for i := range 10 {
			categories = append(categories, create(t, db, &buSpecialCategory{
				buSimpleCategory: buSimpleCategory{Name: fmt.Sprint(i)}, SpecialName: fmt.Sprint(i),
			}))
		}
		wantName := make([]any, 0, len(categories))
		wantSpecial := make([]any, 0, len(categories))
		for _, category := range categories {
			category.Name = fmt.Sprintf("test-%d", category.ID)
			category.SpecialName = "special-test-" + category.SpecialName
			wantName = append(wantName, category.Name)
			wantSpecial = append(wantSpecial, category.SpecialName)
		}
		buUpdate(t, db, categories, []string{"name", "special_name"})
		buAssertValues[buSpecialCategory](t, db, "name", wantName)
		buAssertValues[buSpecialCategory](t, db, "special_name", wantSpecial)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_field_references
//
// Go: AssignTo holds the expression that Django sets on the attribute.
func TestBulkUpdateFieldReferences(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		numbers := make([]*qNumber, 0, 10)
		opts := make([]orm.BulkOption, 0, 10)
		for range 10 {
			number := create(t, db, &qNumber{})
			numbers = append(numbers, number)
			opts = append(opts, orm.AssignTo(number, "num", orm.F("num").Add(1)))
		}
		buUpdate(t, db, numbers, []string{"num"}, opts...)
		ids := make([]int64, 0, len(numbers))
		for _, n := range numbers {
			ids = append(ids, n.ID)
		}
		djangotest.AssertQuerySetEqual(t, orm.Query[qNumber](db).Filter("num", 1), ids,
			func(n qNumber) int64 { return n.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_f_expression
//
// Go: AssignTo holds the expression that Django sets on the attribute.
func TestBulkUpdateFExpression(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		notes := make([]*qNote, 0, 10)
		opts := make([]orm.BulkOption, 0, 10)
		for range 10 {
			note := create(t, db, &qNote{Note: "test_note", Misc: "test_misc"})
			notes = append(notes, note)
			opts = append(opts, orm.AssignTo(note, "misc", orm.F("note")))
		}
		buUpdate(t, db, notes, []string{"misc"}, opts...)
		djangotest.AssertQuerySetEqual(t, orm.Query[qNote](db).Filter("misc", "test_note"),
			buNoteIDs(notes), buNoteID, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_booleanfield
func TestBulkUpdateBooleanfield(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		individuals := make([]*buIndividual, 0, 10)
		for range 10 {
			individuals = append(individuals, create(t, db, &buIndividual{Alive: false}))
		}
		for _, individual := range individuals {
			individual.Alive = true
		}
		buUpdate(t, db, individuals, []string{"alive"})
		djangotest.AssertEqual(t, mustCount(t, orm.Query[buIndividual](db).Filter("alive", true)), int64(len(individuals)))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_ipaddressfield
func TestBulkUpdateIpaddressfield(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		for _, ip := range []string{"2001::1", "1.2.3.4"} {
			t.Run(ip, func(t *testing.T) {
				models := make([]*buCustomDbColumn, 0, 10)
				for range 10 {
					models = append(models, create(t, db, &buCustomDbColumn{IPAddress: netip.MustParseAddr("0.0.0.0")}))
				}
				ids := make([]int64, 0, len(models))
				for _, model := range models {
					model.IPAddress = netip.MustParseAddr(ip)
					ids = append(ids, model.ID)
				}
				buUpdate(t, db, models, []string{"ip_address"})
				djangotest.AssertQuerySetEqual(t, orm.Query[buCustomDbColumn](db).Filter("ip_address", ip),
					ids, func(m buCustomDbColumn) int64 { return m.ID }, djangotest.Unordered())
			})
		}
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_datetime_field
func TestBulkUpdateDatetimeField(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		articles := make([]*qArticle, 0, 10)
		for i := range 10 {
			articles = append(articles, create(t, db, &qArticle{Name: fmt.Sprint(i), Created: time.Now()}))
		}
		pointInTime := day(1991, time.October, 31)
		ids := make([]int64, 0, len(articles))
		for _, article := range articles {
			article.Created = pointInTime
			ids = append(ids, article.ID)
		}
		buUpdate(t, db, articles, []string{"created"})
		djangotest.AssertQuerySetEqual(t, orm.Query[qArticle](db).Filter("created", pointInTime),
			ids, func(a qArticle) int64 { return a.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_json_field
func TestBulkUpdateJSONField(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		objs := make([]*buJSONFieldNullable, 0, 10)
		for i := range 10 {
			objs = append(objs, &buJSONFieldNullable{JSONField: json.RawMessage(fmt.Sprintf(`{"a": %d}`, i))})
		}
		bcCreate(t, db, objs)
		rows := mustAll(t, orm.Query[buJSONFieldNullable](db))
		updated := make([]*buJSONFieldNullable, len(rows))
		ids := make([]int64, len(rows))
		for i := range rows {
			var value struct{ A int }
			if err := json.Unmarshal(rows[i].JSONField, &value); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			rows[i].JSONField = json.RawMessage(fmt.Sprintf(`{"c": %d}`, value.A+1))
			updated[i], ids[i] = &rows[i], rows[i].ID
		}
		buUpdate(t, db, updated, []string{"json_field"})
		djangotest.AssertQuerySetEqual(t, orm.Query[buJSONFieldNullable](db).Filter("json_field__has_key", "c"),
			ids, func(o buJSONFieldNullable) int64 { return o.ID }, djangotest.Unordered())
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_json_field_sql_null
//
// Go: the case direct_none_assignment only. The cases value_none_assignment
// and expression_none_assignment assign an expression to the attribute,
// which a field of a Go struct cannot hold.
func TestBulkUpdateJSONFieldSQLNull(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		obj := create(t, db, &buJSONFieldNullable{JSONField: json.RawMessage(`{}`)})
		obj.JSONField = nil
		buUpdate(t, db, []*buJSONFieldNullable{obj}, []string{"json_field"})
		djangotest.AssertQuerySetEqual(t, orm.Query[buJSONFieldNullable](db).Filter("json_field__isnull", true),
			[]int64{obj.ID}, func(o buJSONFieldNullable) int64 { return o.ID })
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_nullable_fk_after_related_save
func TestBulkUpdateNullableFKAfterRelatedSave(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &buRelatedObject{})
		child := &buSingleObject{}
		parent.Single.SetObject(child, nil)
		create(t, db, child)
		buUpdate(t, db, []*buRelatedObject{parent}, []string{"single"})
		djangotest.AssertEqual(t, parent.Single.Key(), any(child.ID))
		if err := orm.Query[buRelatedObject](db).RefreshFromDB(context.Background(), parent); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, parent.Single.PK(), child.ID)
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_unsaved_parent
func TestBulkUpdateUnsavedParent(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &buRelatedObject{})
		parent.Single.SetObject(&buSingleObject{}, nil)
		_, err := orm.Query[buRelatedObject](db).BulkUpdate(context.Background(), []*buRelatedObject{parent}, []string{"single"})
		buAssertError(t, err, "bulk_update() prohibited to prevent data loss due to unsaved related object 'single'")
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_unspecified_unsaved_parent
func TestBulkUpdateUnspecifiedUnsavedParent(t *testing.T) {
	djangotest.EachDB(t, buModels(), func(t *testing.T, db *orm.DB) {
		parent := create(t, db, &buRelatedObject{})
		parent.Single.SetObject(&buSingleObject{}, nil)
		f := int64(42)
		parent.F = &f
		buUpdate(t, db, []*buRelatedObject{parent}, []string{"f"})
		if err := orm.Query[buRelatedObject](db).RefreshFromDB(context.Background(), parent); err != nil {
			t.Fatalf("RefreshFromDB: %v", err)
		}
		djangotest.AssertEqual(t, *parent.F, int64(42))
		djangotest.AssertEqual(t, parent.Single.Key(), nil)
	})
}

// buWriteToOtherRouter sends every write to the database "other", Django's
// WriteToOtherRouter.
type buWriteToOtherRouter struct{}

func (buWriteToOtherRouter) DBForWrite(*orm.Model, orm.Hints) string { return "other" }

// buEachRouted runs fn on each backend with a handle whose writes go to the
// database "other", and the handle of "other".
func buEachRouted(t *testing.T, fn func(t *testing.T, db, other *orm.DB)) {
	models := buModels()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	run := func(t *testing.T, db, other *orm.DB) {
		routed := mdbRouting(t, db, other, buWriteToOtherRouter{})
		fn(t, routed, routed.Using("other"))
	}
	t.Run("sqlite", func(t *testing.T) {
		run(t, djangotest.NewDB(t, models...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, djangotest.NewPostgresDB(t, models...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_database_routing
func TestBulkUpdateDatabaseRouting(t *testing.T) {
	buEachRouted(t, func(t *testing.T, db, other *orm.DB) {
		note := create(t, db, &qNote{Note: "create"})
		note.Note = "bulk_update"
		djangotest.AssertNumQueries(t, other, 1, func() {
			buUpdate(t, db, []*qNote{note}, []string{"note"})
		})
	})
}

// Ported from Django: tests/queries/test_bulk_update.py::BulkUpdateTests.test_database_routing_batch_atomicity
func TestBulkUpdateDatabaseRoutingBatchAtomicity(t *testing.T) {
	buEachRouted(t, func(t *testing.T, db, _ *orm.DB) {
		f1 := create(t, db, &buFood{Name: "Banana"})
		f2 := create(t, db, &buFood{Name: "Apple"})
		f1.Name = "Kiwi"
		f2.Name = "Kiwi"
		_, err := orm.Query[buFood](db).BulkUpdate(context.Background(), []*buFood{f1, f2}, []string{"name"}, orm.BatchSize(1))
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("error = %v, want an integrity error", err)
		}
		djangotest.AssertEqual(t, mustExists(t, orm.Query[buFood](db).Filter("name", "Kiwi")), false)
	})
}
