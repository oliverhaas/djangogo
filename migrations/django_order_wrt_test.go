package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// orderWrtField is the field of type orm.OrderWrt of a model with
// Meta.OrderWithRespectTo, the _order field that Django adds to the model.
var orderWrtField = migrations.FieldState{Name: "Order", Column: "_order", Kind: orm.KindInt, OrderWrt: true}

// authorWithBookOrderWrt is Django's author_with_book_order_wrt: the Author
// with a foreign key to Book and order_with_respect_to = "book".
var authorWithBookOrderWrt = variant(authorWithBook, func(m *migrations.ModelState) {
	m.Fields = append(m.Fields, orderWrtField)
	m.OrderWithRespectTo = "Book"
})

// Setting order_with_respect_to adds a field.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_set_alter_order_with_respect_to
//
// Go: the operation also names the field of type orm.OrderWrt that it adds.
func TestSetAlterOrderWithRespectTo(t *testing.T) {
	changes := getChanges(t, models{book, authorWithBook}, models{book, authorWithBookOrderWrt}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterOrderWithRespectTo")
	djangotest.AssertEqual(t, operationAt[migrations.AlterOrderWithRespectTo](t, changes, "testapp", 0, 0),
		migrations.AlterOrderWithRespectTo{Name: "Author", OrderWithRespectTo: "Book", OrderField: "Order"})
}

// Setting order_with_respect_to when adding the FK too does things in the
// right order.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_alter_order_with_respect_to
func TestAddAlterOrderWithRespectTo(t *testing.T) {
	changes := getChanges(t, models{authorName}, models{book, authorWithBookOrderWrt}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AddField", "AlterOrderWithRespectTo")
	addField := operationAt[migrations.AddField](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, addField.Model, "Author")
	djangotest.AssertEqual(t, addField.Field.Name, "Book")
	alter := operationAt[migrations.AlterOrderWithRespectTo](t, changes, "testapp", 0, 1)
	djangotest.AssertEqual(t, alter.Name, "Author")
	djangotest.AssertEqual(t, alter.OrderWithRespectTo, "Book")
}

// Removing order_with_respect_to when removing the FK too does things in the
// right order.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_remove_alter_order_with_respect_to
func TestRemoveAlterOrderWithRespectTo(t *testing.T) {
	changes := getChanges(t, models{book, authorWithBookOrderWrt}, models{authorName}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterOrderWithRespectTo", "RemoveField")
	djangotest.AssertEqual(t, operationAt[migrations.AlterOrderWithRespectTo](t, changes, "testapp", 0, 0),
		migrations.AlterOrderWithRespectTo{Name: "Author"})
	djangotest.AssertEqual(t, operationAt[migrations.RemoveField](t, changes, "testapp", 0, 1),
		migrations.RemoveField{Model: "Author", Field: "Book"})
}

// Setting order_with_respect_to when adding the whole model does things in
// the right order.
//
// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_model_order_with_respect_to
//
// Go: the CreateModel lists the field of type orm.OrderWrt, so that the
// state knows the name of its struct field. Django leaves _order out and
// derives it from the option.
func TestAddModelOrderWithRespectTo(t *testing.T) {
	changes := getChanges(t, nil, models{book, authorWithBookOrderWrt}, nil)
	// Right number/type of migrations?
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	create := operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, create.Name, "Author")
	djangotest.AssertEqual(t, create.OrderWithRespectTo, "Book")
	djangotest.AssertEqual(t, create.Fields, []migrations.FieldState{
		idField, nameField, fkField("Book", "book_id", "otherapp.Book"), orderWrtField,
	})
}

// authorOrderWrt returns Django's Author of the
// test_add_model_order_with_respect_to_* tests: an id, a name, a foreign key
// to Book and order_with_respect_to = "book", with change applied.
func authorOrderWrt(change func(*migrations.ModelState)) *migrations.ModelState {
	return variant(authorWithBookOrderWrt, change)
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_model_order_with_respect_to_unique_together
func TestAddModelOrderWithRespectToUniqueTogether(t *testing.T) {
	after := authorOrderWrt(func(m *migrations.ModelState) { m.UniqueTogether = [][]string{{"ID", "Order"}} })
	changes := getChanges(t, nil, models{book, after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	create := operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, create.Name, "Author")
	djangotest.AssertEqual(t, create.OrderWithRespectTo, "Book")
	djangotest.AssertEqual(t, create.UniqueTogether, [][]string{{"ID", "Order"}})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_model_order_with_respect_to_constraint
func TestAddModelOrderWithRespectToConstraint(t *testing.T) {
	constraint := orm.CheckConstraint{Condition: orm.Q("_order__gt", 1), Name: "book_order_gt_1"}
	after := authorOrderWrt(func(m *migrations.ModelState) { m.Constraints = []orm.Constraint{constraint} })
	changes := getChanges(t, nil, models{book, after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	create := operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, create.Name, "Author")
	djangotest.AssertEqual(t, create.OrderWithRespectTo, "Book")
	djangotest.AssertEqual(t, create.Constraints, []orm.Constraint{constraint})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_add_model_order_with_respect_to_index
func TestAddModelOrderWithRespectToIndex(t *testing.T) {
	index := migrations.Index{Fields: []string{"Order"}, Name: "book_order_idx"}
	after := authorOrderWrt(func(m *migrations.ModelState) { m.Indexes = []migrations.Index{index} })
	changes := getChanges(t, nil, models{book, after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "CreateModel")
	create := operationAt[migrations.CreateModel](t, changes, "testapp", 0, 0)
	djangotest.AssertEqual(t, create.Name, "Author")
	djangotest.AssertEqual(t, create.OrderWithRespectTo, "Book")
	djangotest.AssertEqual(t, create.Indexes, []migrations.Index{index})
}

// Ported from Django: tests/migrations/test_autodetector.py::AutodetectorTests.test_set_alter_order_with_respect_to_index_constraint_unique_together
func TestSetAlterOrderWithRespectToIndexConstraintUniqueTogether(t *testing.T) {
	tests := []struct {
		operation   string
		extraOption func(*migrations.ModelState)
	}{
		{"AddIndex", func(m *migrations.ModelState) {
			m.Indexes = []migrations.Index{{Fields: []string{"Order"}, Name: "book_order_idx"}}
		}},
		{"AddConstraint", func(m *migrations.ModelState) {
			m.Constraints = []orm.Constraint{
				orm.CheckConstraint{Condition: orm.Q("_order__gt", 1), Name: "book_order_gt_1"},
			}
		}},
		{"AlterUniqueTogether", func(m *migrations.ModelState) { m.UniqueTogether = [][]string{{"ID", "Order"}} }},
	}
	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			after := authorOrderWrt(tt.extraOption)
			changes := getChanges(t, models{book, authorWithBook}, models{book, after}, nil)
			assertNumberMigrations(t, changes, "testapp", 1)
			assertOperationTypes(t, changes, "testapp", 0, "AlterOrderWithRespectTo", tt.operation)
		})
	}
}

// No Django test exists: a model that keeps order_with_respect_to and
// changes the field it names gets AlterOrderWithRespectTo without a field.
func TestChangeAlterOrderWithRespectTo(t *testing.T) {
	before := variant(authorWithBookOrderWrt, func(m *migrations.ModelState) {
		m.Fields = append(m.Fields, fkField("Publisher", "publisher_id", "testapp.Publisher"))
	})
	after := variant(before, func(m *migrations.ModelState) { m.OrderWithRespectTo = "Publisher" })
	changes := getChanges(t, models{book, publisher, before}, models{book, publisher, after}, nil)
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "AlterOrderWithRespectTo")
	djangotest.AssertEqual(t, operationAt[migrations.AlterOrderWithRespectTo](t, changes, "testapp", 0, 0),
		migrations.AlterOrderWithRespectTo{Name: "Author", OrderWithRespectTo: "Publisher"})
}

// No Django test exists: a renamed field that order_with_respect_to names
// gets RenameField only, because RenameField renames the option. Django's
// state keeps the old name and adds AlterOrderWithRespectTo.
func TestRenameFieldOrderWithRespectTo(t *testing.T) {
	after := variant(authorWithBookOrderWrt, func(m *migrations.ModelState) {
		for i, f := range m.Fields {
			if f.Name == "Book" {
				m.Fields[i] = fkField("Novel", "novel_id", "otherapp.Book")
			}
		}
		m.OrderWithRespectTo = "Novel"
	})
	changes := getChanges(t, models{book, authorWithBookOrderWrt}, models{book, after}, migrations.FixedQuestioner{Rename: true})
	assertNumberMigrations(t, changes, "testapp", 1)
	assertOperationTypes(t, changes, "testapp", 0, "RenameField")

	state := makeProjectState(book, authorWithBookOrderWrt)
	if err := (migrations.RenameField{Model: "Author", OldName: "Book", NewName: "Novel"}).StateForwards("testapp", state); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, state.Models["testapp.Author"].OrderWithRespectTo, "Novel")
}

// Tests the AlterOrderWithRespectTo operation.
//
// Ported from Django: tests/migrations/test_operations.py::OperationTests.test_alter_order_with_respect_to
//
// Go: the rows are inserted with SQL, and the writer tests cover what
// Django's deconstruct() checks.
func TestAlterOrderWithRespectTo(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alorwrtto"
		projectState := setUpTestModel(t, db, app, testModelOptions{relatedModel: true})
		// Test the state alteration
		operation := migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Pony", OrderField: "Order"}
		djangotest.AssertEqual(t, operation.Describe(), "Set order_with_respect_to on Rider to pony")
		djangotest.AssertEqual(t, migrations.FormattedDescription(operation),
			"~ Set order_with_respect_to on Rider to pony")
		djangotest.AssertEqual(t, operation.NameFragment(), "alter_rider_order_with_respect_to")
		newState := stateForwards(t, app, projectState, operation)
		djangotest.AssertEqual(t, modelOf(t, projectState, app, "Rider").OrderWithRespectTo, "")
		djangotest.AssertEqual(t, modelOf(t, newState, app, "Rider").OrderWithRespectTo, "Pony")
		// Make sure there's no matching index
		djangotest.AssertColumnNotExists(t, db, app+"_rider", "_order")
		// Create some rows before alteration
		mustExec(t, db, "INSERT INTO test_alorwrtto_pony (id, pink, weight) VALUES (1, 3, 50)")
		mustExec(t, db, "INSERT INTO test_alorwrtto_rider (id, pony_id, friend_id) VALUES (1, 1, NULL), (2, 1, NULL)")
		mustExec(t, db, "UPDATE test_alorwrtto_rider SET friend_id = id")
		// Test the database alteration
		databaseForwards(t, db, app, operation, projectState, newState)
		djangotest.AssertColumnExists(t, db, app+"_rider", "_order")
		// Check for correct value in rows
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT _order FROM test_alorwrtto_rider WHERE id = 1"), int64(0))
		djangotest.AssertEqual(t, queryInt(t, db, "SELECT _order FROM test_alorwrtto_rider WHERE id = 2"), int64(0))
		// And test reversal
		databaseBackwards(t, db, app, operation, newState, projectState)
		djangotest.AssertColumnNotExists(t, db, app+"_rider", "_order")
	})
}

// No Django test exists: AlterOrderWithRespectTo that unsets the option
// removes the field of type orm.OrderWrt from the state and its column from
// the table, and one that changes the field it names keeps both.
func TestAlterOrderWithRespectToUnsetAndChange(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		const app = "test_alorwrttu"
		projectState := setUpTestModel(t, db, app, testModelOptions{relatedModel: true})
		set := migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Pony", OrderField: "Order"}
		setState := applyOps(t, db, app, projectState, set)
		djangotest.AssertEqual(t, fieldOf(t, setState, app, "Rider", "Order"), orderWrtField)

		change := migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Friend"}
		changeState := stateForwards(t, app, setState, change)
		djangotest.AssertEqual(t, modelOf(t, changeState, app, "Rider").OrderWithRespectTo, "Friend")
		djangotest.AssertEqual(t, fieldOf(t, changeState, app, "Rider", "Order"), orderWrtField)
		databaseForwards(t, db, app, change, setState, changeState)
		djangotest.AssertColumnExists(t, db, app+"_rider", "_order")

		unset := migrations.AlterOrderWithRespectTo{Name: "Rider"}
		djangotest.AssertEqual(t, unset.Describe(), "Set order_with_respect_to on Rider to None")
		unsetState := stateForwards(t, app, changeState, unset)
		djangotest.AssertEqual(t, modelOf(t, unsetState, app, "Rider").OrderWithRespectTo, "")
		_, ok := modelOf(t, unsetState, app, "Rider").FieldByName("Order")
		djangotest.AssertEqual(t, ok, false)
		databaseForwards(t, db, app, unset, changeState, unsetState)
		djangotest.AssertColumnNotExists(t, db, app+"_rider", "_order")
		databaseBackwards(t, db, app, unset, unsetState, changeState)
		djangotest.AssertColumnExists(t, db, app+"_rider", "_order")
		unapplyOps(t, db, app, projectState, set)
		djangotest.AssertColumnNotExists(t, db, app+"_rider", "_order")
	})
}

// No Django test exists: setting the option from none needs the name of the
// field of type orm.OrderWrt to add.
func TestAlterOrderWithRespectToNeedsOrderField(t *testing.T) {
	state := migrations.NewProjectState()
	addStateModel(t, state, "test_alorwrtnf", "Rider", fkField("Pony", "pony_id", "test_alorwrtnf.Pony"))
	err := migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Pony"}.StateForwards("test_alorwrtnf", state)
	djangotest.AssertEqual(t, err != nil, true)
}

// CreateModel, AlterModelTable, AlterOrderWithRespectTo and DeleteModel
// collapse into nothing.
//
// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_alter_owrt_delete_model
func TestOptimizerCreateAlterOwrtDeleteModel(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{optimizerName}},
		migrations.AlterModelTable{Name: "Foo", Table: "woohoo"},
		migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "A", OrderField: "Order"},
		migrations.DeleteModel{Name: "Foo"},
	}, nil)
}

// Two AlterOrderWithRespectTo collapse into the second.
//
// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_alter_alter_owrt_model
func TestOptimizerAlterAlterOwrtModel(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "A"},
		migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "B"},
	}, []migrations.Operation{
		migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "B"},
	})
}

// CreateModel and AlterOrderWithRespectTo followed by an add, alter, rename
// or remove field optimize to CreateModel with the option.
//
// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_alter_owrt_field
//
// The test inlines Django's _test_create_alter_foo_field for
// AlterOrderWithRespectTo. Go: the CreateModel also gets the field of type
// orm.OrderWrt that the operation adds, and loses it with the option when
// the field that the option names is removed.
func TestOptimizerCreateAlterOwrtField(t *testing.T) {
	a, b, c := intField("A", "a"), intField("B", "b"), intField("C", "c")
	alter := migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "B", OrderField: "Order"}
	foo := func(wrt string, fields ...migrations.FieldState) migrations.CreateModel {
		return migrations.CreateModel{Name: "Foo", Fields: fields, OrderWithRespectTo: wrt}
	}
	// AddField
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b), alter, migrations.AddField{Model: "Foo", Field: c}},
		[]migrations.Operation{foo("B", a, b, orderWrtField, c)},
	)
	// AlterField
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b), alter, migrations.AlterField{Model: "Foo", Field: charField("B", "b", 255)}},
		[]migrations.Operation{foo("B", a, charField("B", "b", 255), orderWrtField)},
	)
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b, c), alter, migrations.AlterField{Model: "Foo", Field: charField("C", "c", 255)}},
		[]migrations.Operation{foo("B", a, b, charField("C", "c", 255), orderWrtField)},
	)
	// RenameField
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b), alter, migrations.RenameField{Model: "Foo", OldName: "B", NewName: "C"}},
		[]migrations.Operation{foo("C", a, c, orderWrtField)},
	)
	assertOptimizesTo(t,
		[]migrations.Operation{
			foo("", a, b), alter,
			migrations.RenameField{Model: "Foo", OldName: "B", NewName: "X"},
			migrations.RenameField{Model: "Foo", OldName: "X", NewName: "C"},
		},
		[]migrations.Operation{foo("C", a, c, orderWrtField)},
	)
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b, c), alter, migrations.RenameField{Model: "Foo", OldName: "C", NewName: "D"}},
		[]migrations.Operation{foo("B", a, b, intField("D", "d"), orderWrtField)},
	)
	// RemoveField
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b), alter, migrations.RemoveField{Model: "Foo", Field: "B"}},
		[]migrations.Operation{foo("", a)},
	)
	assertOptimizesTo(t,
		[]migrations.Operation{foo("", a, b, c), alter, migrations.RemoveField{Model: "Foo", Field: "C"}},
		[]migrations.Operation{foo("B", a, b, orderWrtField)},
	)
}

// orderWrtStateAuthor and orderWrtStateBook are the models of
// TestIgnoreOrderWrt.
type orderWrtStateAuthor struct {
	ID   int64
	Name string `orm:"type=text"`
}

type orderWrtStateBook struct {
	ID     int64
	Author orm.FK[orderWrtStateAuthor] `orm:"on_delete=cascade"`
	Order  orm.OrderWrt
}

// Meta orders the books of an author.
func (orderWrtStateBook) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "author"} }

// Makes sure ProjectState doesn't include OrderWrt fields when making from
// existing models.
//
// Ported from Django: tests/migrations/test_state.py::StateTests.test_ignore_order_wrt
//
// Go: the state keeps the field of type orm.OrderWrt under the name of its
// struct field, flagged as such, and the option names the struct field of
// the foreign key. Django leaves _order out and derives it from the option.
func TestIgnoreOrderWrt(t *testing.T) {
	state := stateFromModels(t, "migrations", &orderWrtStateAuthor{}, &orderWrtStateBook{})
	ms := modelOf(t, state, "migrations", "orderWrtStateBook")
	djangotest.AssertEqual(t, fieldNames(ms), []string{"ID", "Author", "Order"})
	djangotest.AssertEqual(t, ms.OrderWithRespectTo, "Author")
	djangotest.AssertEqual(t, fieldOf(t, state, "migrations", "orderWrtStateBook", "Order"), orderWrtField)
}

// privateFieldModel is the model PrivateFieldModel of
// StateTests.test_order_with_respect_to_private_field: it orders its rows
// with respect to a generic foreign key.
type privateFieldModel struct {
	ID          int64
	ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ObjectID    int64                            `orm:"type=positive_int"`
	Private     contenttypes.GenericForeignKey
	Order       orm.OrderWrt
}

// Meta orders the rows with respect to the generic foreign key.
func (privateFieldModel) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "private"} }

// Ported from Django: tests/migrations/test_state.py::ModelStateTests.test_order_with_respect_to_private_field
//
// Go: the state keeps the option, under the name of the struct field of the
// generic foreign key, and the field of type orm.OrderWrt. Django drops the
// option for a private field, so its migrations create no _order column for
// a model that orders its rows with respect to a generic foreign key.
func TestOrderWithRespectToPrivateField(t *testing.T) {
	reg := djangotest.NewRegistry(t, contenttypes.App{}, djangotest.App("migrations", &privateFieldModel{}))
	state := migrations.StateFromRegistry(reg)
	ms := modelOf(t, state, "migrations", "privateFieldModel")
	djangotest.AssertEqual(t, ms.OrderWithRespectTo, "Private")
	djangotest.AssertEqual(t, fieldNames(ms), []string{"ID", "ContentType", "ObjectID", "Order"})

	// No Django test exists: makemigrations creates the model with the
	// option and the _order column.
	changes, err := migrations.NewAutodetector(migrations.NewProjectState(), state, nil).DetectChanges(nil)
	djangotest.AssertEqual(t, err, nil)
	assertNumberMigrations(t, changes, "migrations", 1)
	assertOperationTypes(t, changes, "migrations", 0, "CreateModel")
	create := operationAt[migrations.CreateModel](t, changes, "migrations", 0, 0)
	djangotest.AssertEqual(t, create.OrderWithRespectTo, "Private")
	djangotest.AssertEqual(t, create.Fields[len(create.Fields)-1], orderWrtField)
}

// Django's ModelState.get_field("_order") returns the field that
// order_with_respect_to names, or a field named _order when there is no such
// option. The state keeps the field of type orm.OrderWrt, so FieldByName
// returns that field under its own name, and no field has the name _order.
//
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_modelstate_get_field_order_wrt: FieldByName has no "_order" alias for the order_with_respect_to field.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_modelstate_get_field_no_order_wrt_order_field: a struct field named _order is not exported, and the ORM maps only exported fields.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_get_order_field_after_removed_order_with_respect_to_field: a struct field named _order is not exported, and the ORM maps only exported fields.

// No Django test exists: the writer writes the option of CreateModel, the
// flag of the field of type orm.OrderWrt and AlterOrderWithRespectTo.
func TestWriteOrderWithRespectTo(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{
				Name: "Rider", Fields: []migrations.FieldState{idField, intField("Pony", "pony"), orderWrtField},
				OrderWithRespectTo: "Pony",
			},
			migrations.AlterOrderWithRespectTo{Name: "Rider"},
			migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Pony", OrderField: "Order"},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `{Name: "Order", Column: "_order", Kind: orm.KindInt, OrderWrt: true},`)
	assertContains(t, src, "\t\t\t\tOrderWithRespectTo: \"Pony\",\n\t\t\t},")
	assertContains(t, src, `migrations.AlterOrderWithRespectTo{Name: "Rider"},`)
	assertContains(t, src,
		`migrations.AlterOrderWithRespectTo{Name: "Rider", OrderWithRespectTo: "Pony", OrderField: "Order"},`)
}
