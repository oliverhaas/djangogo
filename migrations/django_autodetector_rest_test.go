package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file cover the rest of Django's AutodetectorTests:
// renamed indexes, primary keys that are relations, the parent links of
// multi-table inheritance and the foreign keys to proxy models.

// parentLink returns the one-to-one primary key that links a child of
// multi-table inheritance to its parent. The Go model states have no bases:
// this field, which Django adds for a base, stands for it.
func parentLink(name, column, to string) migrations.FieldState {
	f := o2oField(name, column, to)
	f.PrimaryKey = true
	return f
}

// appModel is a model struct and the app to register it under.
type appModel struct {
	app   string
	model any
}

// registryModels registers the models under their apps, in order, and
// returns the model states of the registry. A proxy model has no state of its
// own: a relation to it refers to its concrete model.
func registryModels(t *testing.T, regs ...appModel) models {
	t.Helper()
	reg := orm.NewRegistry()
	for _, r := range regs {
		if _, err := reg.RegisterApp(r.app, r.model); err != nil {
			t.Fatalf("RegisterApp: %v", err)
		}
	}
	if err := reg.Resolve(); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	ps := migrations.StateFromRegistry(reg)
	out := make(models, 0, len(ps.Order))
	for _, label := range ps.Order {
		out = append(out, ps.Models[label])
	}
	return out
}

// createdField returns the field called name of the CreateModel at
// opPosition of the migration at position of app.
func createdField(
	t *testing.T, changes map[string][]*migrations.Migration, app string, position, opPosition int, name string,
) migrations.FieldState {
	t.Helper()
	op := operationAt[migrations.CreateModel](t, changes, app, position, opPosition)
	for _, f := range op.Fields {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("CreateModel %s has no field %s\n%s", op.Name, name, reprChanges(changes))
	return migrations.FieldState{}
}

// pxAuthor is Django's testapp.Author of the proxy tests (author_empty).
type pxAuthor struct {
	ID int64
}

// pxAuthorProxy is Django's AuthorProxy, a proxy of pxAuthor.
type pxAuthorProxy struct{ pxAuthor }

// Meta makes pxAuthorProxy a proxy model.
func (pxAuthorProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pxAAuthorProxyProxy is Django's AAuthorProxyProxy, a proxy of the proxy
// pxAuthorProxy.
type pxAAuthorProxyProxy struct{ pxAuthorProxy }

// Meta makes pxAAuthorProxyProxy a proxy model.
func (pxAAuthorProxyProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pxAuthorChild is Django's AuthorProxy without proxy=True
// (author_proxy_notproxy and author_proxy_third_notproxy): a multi-table
// child of pxAuthor. It is a type of its own because Meta makes a struct a
// proxy model.
type pxAuthorChild struct{ pxAuthor }

// pxAAuthorChildProxy is Django's AAuthorProxyProxy once AuthorProxy uses
// multi-table inheritance: a proxy of pxAuthorChild.
type pxAAuthorChildProxy struct{ pxAuthorChild }

// Meta makes pxAAuthorChildProxy a proxy model.
func (pxAAuthorChildProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pxAuthorCustomPK is Django's author_custom_pk.
type pxAuthorCustomPK struct {
	PkField int64 `orm:"pk"`
}

// pxAuthorCustomPKProxy is Django's thirdapp.AuthorProxy of
// author_custom_pk.
type pxAuthorCustomPKProxy struct{ pxAuthorCustomPK }

// Meta makes pxAuthorCustomPKProxy a proxy model.
func (pxAuthorCustomPKProxy) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// pxBook is Django's otherapp.Book with a foreign key to the model T
// (book_proxy_fk). A generic struct model is named without its type
// arguments, so every instance is the model pxBook.
type pxBook[T any] struct {
	ID     int64
	Author orm.FK[T] `orm:"on_delete=cascade"`
	Title  string    `orm:"max_length=200"`
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_rename_indexes
func TestRenameIndexes(t *testing.T) {
	bookRenamedIndexes := withIndexes(book,
		migrations.Index{Name: "renamed_book_title_author_idx", Fields: []string{"Author", "Title"}})
	changes := getChanges(t, models{authorEmpty, bookIndexes}, models{authorEmpty, bookRenamedIndexes}, nil)
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "RenameIndex")
	djangotest.AssertEqual(t, operationAt[migrations.RenameIndex](t, changes, "otherapp", 0, 0),
		migrations.RenameIndex{Model: "Book", OldName: "book_title_author_idx", NewName: "renamed_book_title_author_idx"})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_auto_field_does_not_request_default
//
// Go: the one auto kind, orm.KindAuto, stands for AutoField, BigAutoField
// and SmallAutoField, so the subtests are one case.
func TestAddAutoFieldDoesNotRequestDefault(t *testing.T) {
	initialState := model("testapp", "Author", primaryKey(intField("Pkfield", "pkfield")))
	updatedState := model("testapp", "Author", idField, intField("Pkfield", "pkfield"))
	q := &countingQuestioner{}
	getChanges(t, models{initialState}, models{updatedState}, q)
	djangotest.AssertEqual(t, q.additions, 0)
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_rename_referenced_primary_key
func TestRenameReferencedPrimaryKey(t *testing.T) {
	fooFK := fkField("Foo", "foo_id", "app.Foo")
	fooFK.Kind, fooFK.MaxLength = orm.KindChar, 255
	before := models{
		model("app", "Foo", charPK("ID", "id")),
		model("app", "Bar", idField, fooFK),
	}
	after := models{
		model("app", "Foo", charPK("RenamedID", "renamed_id")),
		model("app", "Bar", idField, fooFK),
	}
	changes := getChanges(t, before, after, migrations.FixedQuestioner{Rename: true})
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "RenameField")
	rename := operationAt[migrations.RenameField](t, changes, "app", 0, 0)
	djangotest.AssertEqual(t, rename.OldName, "ID")
	djangotest.AssertEqual(t, rename.NewName, "RenamedID")
}

// FK dependencies still work on proxy models.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_fk_dependency
//
// Go: a proxy model has no migration state, so the foreign key to the proxy
// refers to its concrete model. otherapp depends on testapp, the app of the
// concrete model, and thirdapp gets no migration.
func TestProxyFKDependency(t *testing.T) {
	changes := getChanges(t, nil, registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"thirdapp", &pxAuthorProxy{}},
		appModel{"otherapp", &pxBook[pxAuthorProxy]{}},
	), nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0).Name, "pxAuthor")
	assertMigrationDependencies(t, changes, "testapp", 0)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "otherapp", 0, 0).Name, "pxBook")
	assertMigrationDependencies(t, changes, "otherapp", 0, k("testapp", "auto_1"))
	assertNumberMigrations(t, changes, "thirdapp", 0)
}

// #23415 - The autodetector must correctly deal with custom FK on proxy
// models.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_custom_pk
//
// Go: the foreign key to the proxy refers to its concrete model, with the
// default and with a custom primary key.
func TestProxyCustomPK(t *testing.T) {
	// First, we test the default pk field name
	changes := getChanges(t, nil, registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"thirdapp", &pxAuthorProxy{}},
		appModel{"otherapp", &pxBook[pxAuthorProxy]{}},
	), nil)
	// The model the FK is pointing from and to.
	djangotest.AssertEqual(t, createdField(t, changes, "otherapp", 0, 0, "Author").RelTo, "testapp.pxAuthor")
	// Now, we test the custom pk field name
	changes = getChanges(t, nil, registryModels(t,
		appModel{"testapp", &pxAuthorCustomPK{}},
		appModel{"thirdapp", &pxAuthorCustomPKProxy{}},
		appModel{"otherapp", &pxBook[pxAuthorCustomPKProxy]{}},
	), nil)
	// The model the FK is pointing from and to.
	djangotest.AssertEqual(t, createdField(t, changes, "otherapp", 0, 0, "Author").RelTo, "testapp.pxAuthorCustomPK")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_to_mti_with_fk_to_proxy
//
// Go: the proxy model has no state, so there is no DeleteModel of it: the
// multi-table child gets a CreateModel only. It is the struct pxAuthorChild,
// because Meta makes a struct a proxy model.
func TestProxyToMTIWithFKToProxy(t *testing.T) {
	// First, test the pk table and field name.
	toState := registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"thirdapp", &pxAuthorProxy{}},
		appModel{"otherapp", &pxBook[pxAuthorProxy]{}},
	)
	changes := getChanges(t, nil, toState, nil)
	djangotest.AssertEqual(t, createdField(t, changes, "otherapp", 0, 0, "Author").RelTo, "testapp.pxAuthor")

	// Change AuthorProxy to use MTI.
	fromState := toState
	toState = registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"thirdapp", &pxAuthorChild{}},
		appModel{"otherapp", &pxBook[pxAuthorChild]{}},
	)
	changes = getChanges(t, fromState, toState, nil)
	// Right number/type of migrations for the AuthorProxy model?
	assertNumberMigrations(t, changes, "thirdapp", 1)
	assertOperationTypes(t, changes, "thirdapp", 0, "CreateModel")
	// Right number/type of migrations for the Book model with a FK to
	// AuthorProxy?
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "AlterField")
	// otherapp should depend on thirdapp.
	assertMigrationDependencies(t, changes, "otherapp", 0, k("thirdapp", "auto_1"))
	// Now, test the pk table and field name.
	djangotest.AssertEqual(t, operationAt[migrations.AlterField](t, changes, "otherapp", 0, 0).Field.RelTo,
		"thirdapp.pxAuthorChild")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_to_mti_with_fk_to_proxy_proxy
//
// Go: the proxy models have no state, so the foreign key to the proxy of the
// proxy refers to the concrete model, first pxAuthor and then the
// multi-table child pxAuthorChild, which gets a CreateModel only.
func TestProxyToMTIWithFKToProxyProxy(t *testing.T) {
	// First, test the pk table and field name.
	toState := registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"testapp", &pxAuthorProxy{}},
		appModel{"testapp", &pxAAuthorProxyProxy{}},
		appModel{"otherapp", &pxBook[pxAAuthorProxyProxy]{}},
	)
	changes := getChanges(t, nil, toState, nil)
	djangotest.AssertEqual(t, createdField(t, changes, "otherapp", 0, 0, "Author").RelTo, "testapp.pxAuthor")

	// Change AuthorProxy to use MTI. FK still points to AAuthorProxyProxy,
	// a proxy of AuthorProxy.
	fromState := toState
	toState = registryModels(t,
		appModel{"testapp", &pxAuthor{}},
		appModel{"testapp", &pxAuthorChild{}},
		appModel{"testapp", &pxAAuthorChildProxy{}},
		appModel{"otherapp", &pxBook[pxAAuthorChildProxy]{}},
	)
	changes = getChanges(t, fromState, toState, nil)
	// Right number/type of migrations for the AuthorProxy model?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	// Right number/type of migrations for the Book model with a FK to
	// AAuthorProxyProxy?
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "AlterField")
	// otherapp should depend on testapp.
	assertMigrationDependencies(t, changes, "otherapp", 0, k("testapp", "auto_1"))
	// Now, test the pk table and field name.
	djangotest.AssertEqual(t, operationAt[migrations.AlterField](t, changes, "otherapp", 0, 0).Field.RelTo,
		"testapp.pxAuthorChild")
}

// A model with a m2m field that specifies a "through" model cannot be
// removed in the same migration as that through model as the schema will
// pass through an inconsistent state. The autodetector should produce two
// migrations to avoid this issue.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_m2m_w_through_multistep_remove
func TestM2MWThroughMultistepRemove(t *testing.T) {
	authorWithM2MThrough := model("testapp", "Author", idField,
		m2mThroughField("Publishers", "testapp.Publisher", "testapp.Contract"))
	contract := model("testapp", "Contract", idField,
		fkField("Author", "author_id", "testapp.Author"),
		fkField("Publisher", "publisher_id", "testapp.Publisher"))
	changes := getChanges(t, models{authorWithM2MThrough, publisher, contract}, models{publisher}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "RemoveField", "RemoveField", "DeleteModel", "DeleteModel")
	djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "testapp", 0, 0),
		migrations.RemoveField{Model: "Contract", Field: "Author"})
	djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "testapp", 0, 1),
		migrations.RemoveField{Model: "Contract", Field: "Publisher"})
	djangotest.AssertEqual(t, operationAt[migrations.DeleteModel](t, changes, "testapp", 0, 2).Name, "Author")
	djangotest.AssertEqual(t, operationAt[migrations.DeleteModel](t, changes, "testapp", 0, 3).Name, "Contract")
}

// Bases of other models come first.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_bases_first
//
// Go: the base is the parent link of Aardvark.
func TestBasesFirst(t *testing.T) {
	aardvarkBasedOnAuthor := model("testapp", "Aardvark",
		parentLink("AuthorPtr", "author_ptr_id", "testapp.Author"))
	changes := getChanges(t, nil, models{aardvarkBasedOnAuthor, authorName}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel", "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0).Name, "Author")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 1).Name, "Aardvark")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_bases_first_mixed_case_app_label
//
// Go: the base of Restaurant is its parent link.
func TestBasesFirstMixedCaseAppLabel(t *testing.T) {
	appLabel := "MiXedCaseApp"
	changes := getChanges(t, nil, models{
		model(appLabel, "Owner", idField),
		model(appLabel, "Place", idField, fkField("Owner", "owner_id", "MiXedCaseApp.Owner")),
		model(appLabel, "Restaurant", parentLink("PlacePtr", "place_ptr_id", "MiXedCaseApp.Place")),
	}, nil)
	assertNumberMigrations(t, changes, appLabel, 1)
	assertOperationTypes(t, changes, appLabel, 0, "CreateModel", "CreateModel", "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, appLabel, 0, 0).Name, "Owner")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, appLabel, 0, 1).Name, "Place")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, appLabel, 0, 2).Name, "Restaurant")
}

// A relation used as the primary key is kept as part of CreateModel.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_pk_fk_included
func TestPKFKIncluded(t *testing.T) {
	aardvarkPKFKAuthor := model("testapp", "Aardvark", parentLink("ID", "id", "testapp.Author"))
	changes := getChanges(t, nil, models{aardvarkPKFKAuthor, authorName}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel", "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0).Name, "Author")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "testapp", 0, 1).Name, "Aardvark")
	djangotest.AssertEqual(t, createdField(t, changes, "testapp", 0, 1, "ID").RelTo, "testapp.Author")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_unique_together_fk_to_m2m
func TestAlterUniqueTogetherFKToM2M(t *testing.T) {
	changes := getChanges(t,
		models{authorName, bookUniqueTogether},
		models{authorName, model("otherapp", "Book", idField, m2mField("Author", "testapp.Author"), titleField)},
		nil)
	assertNumberMigrations(t, changes, "otherapp", 1)
	assertOperationTypes(t, changes, "otherapp", 0, "AlterUniqueTogether", "RemoveField", "AddField")
	alter := operationAt[migrations.AlterUniqueTogether](t, changes, "otherapp", 0, 0)
	djangotest.AssertEqual(t, alter.Name, "Book")
	djangotest.AssertEqual(t, len(alter.UniqueTogether), 0)
	djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "otherapp", 0, 1),
		migrations.RemoveField{Model: "Book", Field: "Author"})
	add := operationAt[migrations.AddField](t, changes, "otherapp", 0, 2)
	djangotest.AssertEqual(t, add.Model, "Book")
	djangotest.AssertEqual(t, add.Field.Name, "Author")
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_mti_inheritance_model_removal
//
// Go: the base of Dog is its parent link.
func TestMTIInheritanceModelRemoval(t *testing.T) {
	animal := model("app", "Animal", idField)
	dog := model("app", "Dog", parentLink("AnimalPtr", "animal_ptr_id", "app.Animal"))
	changes := getChanges(t, models{animal, dog}, models{animal}, nil)
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "DeleteModel")
	djangotest.AssertEqual(t, operationAt[migrations.DeleteModel](t, changes, "app", 0, 0).Name, "Dog")
}

// Removing a base field takes place before adding a new inherited model
// that has a field with the same name.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_model_with_field_removed_from_base_model
//
// Go: the base of Book is its parent link.
func TestAddModelWithFieldRemovedFromBaseModel(t *testing.T) {
	before := models{model("app", "Readable", idField, titleField)}
	after := models{
		model("app", "Readable", idField),
		model("app", "Book", parentLink("ReadablePtr", "readable_ptr_id", "app.Readable"), titleField),
	}
	changes := getChanges(t, before, after, nil)
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "RemoveField", "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "app", 0, 0),
		migrations.RemoveField{Model: "Readable", Field: "Title"})
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 1).Name, "Book")
}

// Inheriting models doesn't move *_ptr fields into AddField operations.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_multiple_bases
func TestMultipleBases(t *testing.T) {
	type A struct {
		AID int64 `orm:"pk"`
	}
	type B struct {
		BID int64 `orm:"pk"`
	}
	type C struct {
		A
		B
	}
	type D struct {
		A
		B
	}
	type E struct {
		A
		B
	}
	after := registryModels(t,
		appModel{"app", &A{}},
		appModel{"app", &B{}},
		appModel{"app", &C{}},
		appModel{"app", &D{}},
		appModel{"app", &E{}},
	)
	changes := getChanges(t, nil, after, nil)
	assertNumberMigrations(t, changes, "app", 1)
	assertOperationTypes(t, changes, "app", 0, "CreateModel", "CreateModel", "CreateModel", "CreateModel", "CreateModel")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 0).Name, "A")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 1).Name, "B")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 2).Name, "C")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 3).Name, "D")
	djangotest.AssertEqual(t, operationAt[migrations.CreateModel](t, changes, "app", 0, 4).Name, "E")
}

// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_supports_functools_partial: upload_to is a Go function in Meta.UploadTo outside the migration state, and Go has no functools.partial.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_foreign_object_from_to_fields_list: the ORM has no ForeignObject with from_fields and to_fields.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_rename_foreign_object_fields: the ORM has no ForeignObject with from_fields and to_fields.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_rename_model_case: a model name is a case-sensitive Go type name, so a name in other case is another model.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_renamed_referenced_m2m_model_case: a model name is a case-sensitive Go type name, so a name in other case is another model.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_identical_regex_doesnt_alter: the field state has no validators; they check values in Go and leave the column alone.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_different_regex_does_alter: the field state has no validators; they check values in Go and leave the column alone.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_regex_string_to_compiled_regex: the field state has no validators; they check values in Go and leave the column alone.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy: the migration state leaves proxy models out, so no CreateModel of a proxy exists.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_non_model_parent: the migration state leaves proxy models out and has no bases, so there is no mixin base.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_model_options_proxy: the migration state leaves proxy models out and records no verbose_name.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_proxy_bases_first: the migration state leaves proxy models out, so there is no CreateModel of a proxy to order.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_custom_deconstructible: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_deconstruct_field_kwarg: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_deconstructible_list: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_deconstructible_tuple: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_deconstructible_dict: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_nested_deconstructible_objects: a field default in the state is a plain Go value compared with ==; there is no deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_deconstruct_type: a field default in the state is a plain Go value compared with ==; there is no deconstruct() of a class.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_model_options: the migration state records no permissions or verbose_name; Unmanaged, the one option of the Go AlterModelOptions, is covered by test_managed_to_unmanaged.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_alter_model_managers: the migration state records no managers, so there is no AlterModelManagers.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_default_related_name_option: the migration state records no default_related_name; it names reverse accessors in Go only.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_custom_fk_with_hardcoded_to: a Go field state always names its target in RelTo; there is no field class that fixes to= and leaves it out of deconstruct().
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_composite_pk: composite primary keys are out of scope.
// No Go counterpart: tests/migrations/test_autodetector.py::AutodetectorTests.test_remove_composite_pk: composite primary keys are out of scope.
