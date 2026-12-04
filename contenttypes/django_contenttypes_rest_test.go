package contenttypes_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// ctReadOtherRouter reads every model from "other" and writes every model to
// "default", the TestRouter of tests/contenttypes_tests/test_models.py.
type ctReadOtherRouter struct{}

func (ctReadOtherRouter) DBForRead(*orm.Model, orm.Hints) string  { return "other" }
func (ctReadOtherRouter) DBForWrite(*orm.Model, orm.Hints) string { return orm.DefaultAlias }

// Ported from Django: tests/contenttypes_tests/test_models.py::ContentTypesMultidbTests.test_multidb
//
// Go: Sync creates the content types on "other" first, which Django's test
// database setup does for every database.
func TestMultidb(t *testing.T) {
	ctx := context.Background()
	def := djangotest.NewDB(t, testModels()...)
	other := djangotest.NewDB(t, append(testModels(), djangotest.Alias("other"))...)
	r, err := orm.NewConnectionRouter(ctReadOtherRouter{})
	if err != nil {
		t.Fatal(err)
	}
	defHandle := orm.NewDB(def.SQL(), def.Dialect(), def.Registry(), orm.WithRouter(r))
	otherHandle := orm.NewDB(other.SQL(), other.Dialect(), def.Registry(), orm.WithAlias("other"), orm.WithRouter(r))
	db := defHandle.Routing(otherHandle)
	if _, err := contenttypes.Sync(ctx, otherHandle); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	contenttypes.ClearCache(db)
	author := model(t, db, &Author{})
	onDefault := djangotest.CaptureQueries(defHandle)
	onOther := djangotest.CaptureQueries(otherHandle)
	_, err = contenttypes.GetForModel(ctx, db, author)
	onDefault.Stop()
	onOther.Stop()
	if err != nil {
		t.Fatalf("GetForModel: %v", err)
	}
	djangotest.AssertEqual(t, onDefault.Len(), 0)
	djangotest.AssertEqual(t, onOther.Len(), 1)
}

// No Go counterpart: tests/contenttypes_tests/test_models.py::ContentTypesTests.test_get_for_models_migrations
// and tests/contenttypes_tests/test_models.py::ContentTypesTests.test_get_for_models_migrations_create_model
// look up content types through the historical ContentType model of a
// migration's ProjectState. djangogo migrations have no historical model
// classes; RunGo code reads the content types through the registered models.

// No Go counterpart: tests/contenttypes_tests/test_models.py::ContentTypesTests.test_str_auth
// expects the verbose name of the auth app in str(ct). A ContentType value
// does not know the registry, so its String shows the app label; see TestStr.

// No Go counterpart: tests/contenttypes_tests/test_migrations.py::MultiDBRemoveContentTypeNameTests.test_add_legacy_name_other_database
// runs add_legacy_name of the 0002_remove_content_type_name migration. The Go
// contenttypes app starts from the table without the legacy name column and
// has no such migration.

// TODO-PORT: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_existing_content_type_rename: migrate does not insert a RenameContentType operation after RenameModel.
// TODO-PORT: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_existing_content_type_rename_other_database: migrate does not insert a RenameContentType operation after RenameModel.
// TODO-PORT: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_missing_content_type_rename_ignore: migrate does not insert a RenameContentType operation after RenameModel.
// TODO-PORT: tests/contenttypes_tests/test_operations.py::ContentTypeOperationsTests.test_content_type_rename_conflict: migrate does not insert a RenameContentType operation after RenameModel.
