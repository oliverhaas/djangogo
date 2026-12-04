package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// A model declares its primary key as a field of its struct, and the
// auto-created table of a many-to-many relation has a BigAutoField id, the
// default of DEFAULT_AUTO_FIELD. There is no DEFAULT_AUTO_FIELD setting and no
// AppConfig.default_auto_field to choose, check or reject.
//
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_value_of_default_auto_field_setting: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_auto_field_setting_nonexistent: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_app_default_auto_field_nonexistent: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_auto_field_setting_non_auto: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_app_default_auto_field_non_auto: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_auto_field_setting_none: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_app_default_auto_field_none: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_auto_field_setting: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_default_auto_field_setting_bigautofield_subclass: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_app_default_auto_field: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_m2m_default_auto_field_setting: no setting
// No Go counterpart: tests/model_options/test_default_pk.py::TestDefaultPK.test_m2m_app_default_auto_field: no setting

// Go: djangogo has no db_tablespace option and no DEFAULT_TABLESPACE setting.
//
// No Go counterpart: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_model: no tablespaces
// No Go counterpart: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_ignored_for_model: no tablespaces
// No Go counterpart: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_indexed_field: no tablespaces
// No Go counterpart: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_ignored_for_indexed_field: no tablespaces
// No Go counterpart: tests/model_options/test_tablespaces.py::TablespacesTests.test_tablespace_for_many_to_many_field: no tablespaces

// drnAuthor is tests/model_options/models/default_related_name.py::Author.
type drnAuthor struct {
	ID        int64
	FirstName string `orm:"max_length=128"`
	LastName  string `orm:"max_length=128"`
}

// drnEditor is Django's Editor.
type drnEditor struct {
	ID                int64
	Name              string            `orm:"max_length=128"`
	BestsellingAuthor orm.FK[drnAuthor] `orm:"on_delete=cascade"`
}

// drnBook is Django's Book, with the default related name "books".
type drnBook struct {
	ID      int64
	Title   string `orm:"max_length=128"`
	Authors orm.M2M[drnAuthor]
	Editor  orm.FK[drnEditor] `orm:"on_delete=cascade;related_name=edited_books"`
}

// Meta sets the default related name.
func (drnBook) Meta() orm.Meta { return orm.Meta{DefaultRelatedName: "books"} }

// drnStore is Django's abstract Store, whose default related name names
// each child.
type drnStore struct {
	ID      int64
	Name    string `orm:"max_length=128"`
	Address string `orm:"max_length=128"`
}

// Meta makes drnStore abstract.
func (drnStore) Meta() orm.Meta {
	return orm.Meta{Abstract: true, DefaultRelatedName: "%(app_label)s_%(model_name)ss"}
}

// drnBookStore is Django's BookStore.
type drnBookStore struct {
	drnStore
	AvailableBooks orm.M2M[drnBook]
}

// drnEditorStore is Django's EditorStore, with a default related name of
// its own.
type drnEditorStore struct {
	drnStore
	Editor         orm.FK[drnEditor] `orm:"on_delete=cascade"`
	AvailableBooks orm.M2M[drnBook]
}

// Meta overrides the default related name of drnStore.
func (drnEditorStore) Meta() orm.Meta { return orm.Meta{DefaultRelatedName: "editor_stores"} }

// drnEach runs fn on each database with the rows of setUpTestData.
func drnEach(t *testing.T, fn func(t *testing.T, db *orm.DB, author *drnAuthor, editor *drnEditor, book *drnBook)) {
	t.Helper()
	models := []any{djangotest.App("model_options",
		&drnAuthor{}, &drnEditor{}, &drnBook{}, &drnBookStore{}, &drnEditorStore{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		author := create(t, db, &drnAuthor{FirstName: "Dave", LastName: "Loper"})
		editor := create(t, db, &drnEditor{Name: "Test Editions", BestsellingAuthor: fkOf(author)})
		book := create(t, db, &drnBook{Title: "Test Book", Editor: fkOf(editor)})
		if err := orm.Many[drnAuthor](db, book, "authors").Add(context.Background(), author); err != nil {
			t.Fatal(err)
		}
		fn(t, db, author, editor, book)
	})
}

// drnIDs returns the ids of the rows of a reverse relation of owner.
func drnIDs[T any](t *testing.T, db *orm.DB, owner any, name string, id func(*T) int64) []int64 {
	t.Helper()
	rows, err := orm.Related[T](db, owner, name).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(rows))
	for i := range rows {
		ids[i] = id(&rows[i])
	}
	return ids
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_no_default_related_name
func TestDefaultRelatedNameNoDefaultRelatedName(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, author *drnAuthor, editor *drnEditor, _ *drnBook) {
		got := drnIDs(t, db, author, "drneditor_set", func(e *drnEditor) int64 { return e.ID })
		djangotest.AssertSequenceEqual(t, got, []int64{editor.ID})
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_default_related_name
func TestDefaultRelatedNameDefaultRelatedName(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, author *drnAuthor, _ *drnEditor, book *drnBook) {
		got := drnIDs(t, db, author, "books", func(b *drnBook) int64 { return b.ID })
		djangotest.AssertSequenceEqual(t, got, []int64{book.ID})
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_default_related_name_in_queryset_lookup
func TestDefaultRelatedNameInQuerysetLookup(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, author *drnAuthor, _ *drnEditor, book *drnBook) {
		got, err := orm.Query[drnAuthor](db).Get(context.Background(), "books", book)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, author.ID)
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_model_name_not_available_in_queryset_lookup
func TestDefaultRelatedNameModelNameNotAvailableInQuerysetLookup(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, _ *drnAuthor, _ *drnEditor, book *drnBook) {
		_, err := orm.Query[drnAuthor](db).Get(context.Background(), "drnbook", book)
		assertFieldError(t, err, "annot resolve keyword 'drnbook' into field.")
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_related_name_overrides_default_related_name
func TestDefaultRelatedNameRelatedNameOverridesDefaultRelatedName(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, _ *drnAuthor, editor *drnEditor, book *drnBook) {
		got := drnIDs(t, db, editor, "edited_books", func(b *drnBook) int64 { return b.ID })
		djangotest.AssertSequenceEqual(t, got, []int64{book.ID})
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_inheritance
//
// Go: the model name of BookStore is drnbookstore.
func TestDefaultRelatedNameInheritance(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, _ *drnAuthor, _ *drnEditor, book *drnBook) {
		got := drnIDs(t, db, book, "model_options_drnbookstores", func(s *drnBookStore) int64 { return s.ID })
		djangotest.AssertSequenceEqual(t, got, []int64{})
	})
}

// Ported from Django: tests/model_options/test_default_related_name.py::DefaultRelatedNameTests.test_inheritance_with_overridden_default_related_name
func TestDefaultRelatedNameInheritanceWithOverriddenDefaultRelatedName(t *testing.T) {
	drnEach(t, func(t *testing.T, db *orm.DB, _ *drnAuthor, _ *drnEditor, book *drnBook) {
		got := drnIDs(t, db, book, "editor_stores", func(s *drnEditorStore) int64 { return s.ID })
		djangotest.AssertSequenceEqual(t, got, []int64{})
	})
}
