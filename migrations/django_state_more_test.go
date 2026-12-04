package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
)

// The Go migration state is a set of plain values. It renders no model
// classes (Django's StateApps), records no managers or bases and has no
// real_apps, so the tests of those parts of Django's state have no Go
// counterpart.
//
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_custom_default_manager_added_to_the_model_state: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_custom_default_manager_named_objects_with_false_migration_flag: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_no_duplicate_managers: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_custom_default_manager: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_custom_base_manager: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_manager_refer_correct_model_version: the migration state records no managers.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_apps_bulk_update: the state renders no apps registry, so there is no StateApps.bulk_update.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_render: the state renders no model classes; the schema editor reads the model states.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_render_model_inheritance: the state renders no model classes and records no bases.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_render_model_with_multiple_inheritance: the state renders no model classes and records no bases.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_render_project_dependencies: the state renders no model classes.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_render_unique_app_labels: the state renders no model classes.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_reload_related_model_on_non_relational_fields: the state renders no models, so there is nothing to reload.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_reload_model_relationship_consistency: the state renders no models, so there is nothing to reload.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_real_apps: ProjectState has no real_apps; it holds only the models of the migrations.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_real_apps_non_set: ProjectState has no real_apps; it holds only the models of the migrations.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_choices_iterator: Python iterators; Go choices are a slice that reading does not consume.
// No Go counterpart: tests/migrations/test_state.py::StateTests.test_composite_pk_state: composite primary keys are out of scope.
// No Go counterpart: tests/migrations/test_state.py::StateRelationsTests.test_relations_population: ProjectState has no lazily populated relations cache; Referencing reads the models each time.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_custom_model_base: the migration state records no bases.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_bound_field_sanity_check: a FieldState is a value that is never bound to a model.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_sanity_check_to: FieldState names its related model by a label string, so it cannot hold a model type.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_sanity_check_through: FieldState names its through model by a label string, so it cannot hold a model type.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_fields_immutability: the state renders no model classes, so no rendered model shares a field with it.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_repr: Python repr, and the state records no bases to resolve.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_create_swappable: the registry leaves a swapped model out, so the state has no swappable option.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_create_swappable_from_abstract: the registry leaves a swapped model out, so the state has no swappable option.
// No Go counterpart: tests/migrations/test_state.py::ModelStateTests.test_custom_manager_swappable: the migration state records no managers.

// Django's RelatedModelsTests test get_related_models_recursive, which walks
// the relations and bases of rendered model classes. The Go state renders no
// model classes and records no bases; Referencing lists the direct
// relations to a model.
//
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_unrelated: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_direct_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_direct_hidden_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_fk_through_proxy: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_nested_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_two_sided: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_circle: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_nested_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_multiple_bases: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_multiple_nested_bases: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_base_to_base_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_base_to_subclass_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_direct_m2m: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_direct_m2m_self: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_intermediate_m2m_self: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_intermediate_m2m: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_intermediate_m2m_extern_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_intermediate_m2m_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_generic_fk: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_abstract_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_nested_abstract_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_proxy_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_nested_proxy_base: get_related_models_recursive works on rendered model classes.
// No Go counterpart: tests/migrations/test_state.py::RelatedModelsTests.test_multiple_mixed_bases: get_related_models_recursive works on rendered model classes.

// renderState collects the SQL that creates the tables of every model of
// state, in the order of the state. It stands in for Django's
// ProjectState.apps: both resolve every relation, and both fail on a
// relation to a model the state does not have.
func renderState(state *migrations.ProjectState) error {
	ctx := context.Background()
	_, err := migrations.CollectSQL(sqlite.New(), func(e *migrations.SchemaEditor) error {
		for _, label := range state.Order {
			ms := state.Models[label]
			op := migrations.CreateModel{Name: ms.Name}
			if err := op.DatabaseForwards(ctx, ms.App, e, state, state); err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

// Ported from Django: tests/migrations/test_state.py::StateTests.test_dangling_references_throw_error
//
// Go: the models are model states, not model classes. Rendering stops at
// the first relation to a missing model, so each case checks the first
// message of Django's list.
func TestDanglingReferencesThrowError(t *testing.T) {
	nameField := migrations.FieldState{Name: "Name", Column: "name", Kind: orm.KindText}
	addAuthor := func(state *migrations.ProjectState) {
		addStateModel(t, state, "migrations", "Author", nameField)
	}
	addPublisher := func(state *migrations.ProjectState) {
		addStateModel(t, state, "migrations", "Publisher", nameField)
	}
	addBook := func(state *migrations.ProjectState) {
		addStateModel(t, state, "migrations", "Book",
			fkField("Author", "author_id", "migrations.Author"),
			fkField("Publisher", "publisher_id", "migrations.Publisher"))
	}
	addMagazine := func(state *migrations.ProjectState) {
		addStateModel(t, state, "migrations", "Magazine", m2mField("Authors", "migrations.Author"))
	}

	// Make a valid ProjectState and render it.
	projectState := migrations.NewProjectState()
	addAuthor(projectState)
	addPublisher(projectState)
	addBook(projectState)
	addMagazine(projectState)
	djangotest.AssertEqual(t, len(projectState.Order), 4)
	if err := renderState(projectState); err != nil {
		t.Fatalf("render the valid state: %v", err)
	}

	assertDangling := func(t *testing.T, state *migrations.ProjectState, msg string) {
		t.Helper()
		err := renderState(state)
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("render error = %v, want it to contain %q", err, msg)
		}
	}
	// Now make an invalid one with a ForeignKey.
	projectState = migrations.NewProjectState()
	addBook(projectState)
	assertDangling(t, projectState, "field Author refers to model migrations.Author, which is not in the migration state")

	// And another with ManyToManyField.
	projectState = migrations.NewProjectState()
	addMagazine(projectState)
	assertDangling(t, projectState, "field Authors refers to model migrations.Author, which is not in the migration state")

	// And now with multiple models and multiple fields.
	addBook(projectState)
	assertDangling(t, projectState, "field Authors refers to model migrations.Author, which is not in the migration state")
}

// Ported from Django: tests/migrations/test_state.py::StateRelationsTests.test_add_field_m2m_with_through
//
// Go: Referencing lists the referring fields in the order of the models in
// the state, so Post.Tags comes before PostTag.Tag. Django lists the models
// in the order the relations were added.
func TestStateRelationsAddFieldM2MWithThrough(t *testing.T) {
	projectState := baseProjectState(t)
	addStateModel(t, projectState, "tests", "Tag")
	addStateModel(t, projectState, "tests", "PostTag",
		fkField("Post", "post_id", "tests.Post"),
		fkField("Tag", "tag_id", "tests.Tag"))
	djangotest.AssertEqual(t, projectState.Referencing("tests.Post"), []string{"tests.PostTag.Post"})
	djangotest.AssertEqual(t, projectState.Referencing("tests.Tag"), []string{"tests.PostTag.Tag"})
	// Add a many-to-many field with the through model.
	op := migrations.AddField{Model: "Post", Field: m2mThroughField("Tags", "tests.Tag", "tests.PostTag")}
	if err := op.StateForwards("tests", projectState); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, projectState.Referencing("tests.Post"), []string{"tests.PostTag.Post"})
	djangotest.AssertEqual(t, projectState.Referencing("tests.Tag"), []string{"tests.Post.Tags", "tests.PostTag.Tag"})
	djangotest.AssertEqual(t, fieldOf(t, projectState, "tests", "Post", "Tags"),
		m2mThroughField("Tags", "tests.Tag", "tests.PostTag"))
}

// Ported from Django: tests/migrations/test_state.py::ModelStateTests.test_fields_ordering_equality
//
// Go: ModelState has no equality. The order of the fields matters to
// Django's equality nowhere but in the autodetector, so the port checks
// that the autodetector finds no change between the two states.
func TestModelStateFieldsOrderingEquality(t *testing.T) {
	name := charField("Name", "name", 100)
	hidden := migrations.FieldState{Name: "Hidden", Column: "hidden", Kind: orm.KindBool}
	state := model("migrations", "Tag", idField, name, hidden)
	// Purposely re-ordered.
	reorderedState := model("migrations", "Tag", idField, hidden, name)
	changes := getChanges(t, models{state}, models{reorderedState}, nil)
	assertNumberMigrations(t, changes, "migrations", 0)
}

// IndexedAbstract is the abstract model of
// ModelStateTests.test_abstract_model_children_inherit_indexes.
type IndexedAbstract struct {
	Name string `orm:"max_length=50"`
}

// Meta makes the model abstract with an unnamed index on Name.
func (IndexedAbstract) Meta() orm.Meta {
	return orm.Meta{Abstract: true, Indexes: []orm.Index{{Fields: []string{"name"}}}}
}

// Child1 is the first child model of
// ModelStateTests.test_abstract_model_children_inherit_indexes.
type Child1 struct {
	ID int64
	IndexedAbstract
}

// Child2 is the second child model of
// ModelStateTests.test_abstract_model_children_inherit_indexes.
type Child2 struct {
	ID int64
	IndexedAbstract
}

// Ported from Django: tests/migrations/test_state.py::ModelStateTests.test_abstract_model_children_inherit_indexes
//
// Go: an abstract model is not registered and has no state, so the check
// that the state of the abstract model has no index names is left out.
func TestModelStateAbstractModelChildrenInheritIndexes(t *testing.T) {
	reg := orm.NewRegistry()
	child1, err := reg.RegisterApp("migrations", &Child1{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.RegisterApp("migrations", &Child2{}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Resolve(); err != nil {
		t.Fatal(err)
	}
	projectState := migrations.StateFromRegistry(reg)
	child1State := modelOf(t, projectState, "migrations", "Child1")
	child2State := modelOf(t, projectState, "migrations", "Child2")
	indexNames := func(ms *migrations.ModelState) []string {
		names := make([]string, len(ms.Indexes))
		for i, idx := range ms.Indexes {
			names[i] = idx.Name
		}
		return names
	}
	djangotest.AssertEqual(t, indexNames(child1State), []string{"migrations__name_b0afd7_idx"})
	djangotest.AssertEqual(t, indexNames(child2State), []string{"migrations__name_016466_idx"})

	// Modifying the state doesn't modify the index on the model.
	child1State.Indexes[0].Name = "bar"
	djangotest.AssertEqual(t, child1.Indexes()[0].Name, "migrations__name_b0afd7_idx")
}

// explicitIndexModel is TestModel of ModelStateTests.test_explicit_index_name.
type explicitIndexModel struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta gives the model an index with an explicit name.
func (explicitIndexModel) Meta() orm.Meta {
	return orm.Meta{Indexes: []orm.Index{{Fields: []string{"name"}, Name: "foo_idx"}}}
}

// Ported from Django: tests/migrations/test_state.py::ModelStateTests.test_explicit_index_name
func TestModelStateExplicitIndexName(t *testing.T) {
	projectState := stateFromModels(t, "migrations", &explicitIndexModel{})
	modelState := modelOf(t, projectState, "migrations", "explicitIndexModel")
	indexNames := make([]string, len(modelState.Indexes))
	for i, idx := range modelState.Indexes {
		indexNames[i] = idx.Name
	}
	djangotest.AssertEqual(t, indexNames, []string{"foo_idx"})
}
