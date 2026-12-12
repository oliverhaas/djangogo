package modelmeta_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// registry returns the resolved registry of the models.
func registry(t *testing.T) *orm.Registry {
	t.Helper()
	return djangotest.NewRegistry(t, models()...)
}

// model returns the model named name in reg.
func model(t *testing.T, reg *orm.Registry, name string) *orm.Model {
	t.Helper()
	m, ok := reg.Get("model_meta." + name)
	if !ok {
		t.Fatalf("no model %s", name)
	}
	return m
}

// attname returns Django's attname of f: the name of the column attribute.
func attname(f *orm.Field) string {
	if f.Rel != nil && f.Rel.Kind != orm.RelM2M {
		return f.Attr + "_id"
	}
	return f.Attr
}

// attnames returns the attnames of fields.
func attnames(fields []*orm.Field) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = attname(f)
	}
	return out
}

// ownerName returns the name of the concrete model of the model of e, or ""
// for current, Django's OptionsBaseTests._model.
func ownerName(current *orm.Model, e orm.MetaField) string {
	m := e.Flags().Model.ConcreteModel()
	if m == current {
		return ""
	}
	return m.Name()
}

// relatedObjects returns the names and ownerName of the entries of
// m.GetFields(opts...) that are auto-created and not concrete, the reverse
// relations, sorted by name, as RelatedObjectsTests compares them.
func relatedObjects(m *orm.Model, opts ...orm.FieldsOption) [][2]string {
	var out [][2]string
	for _, e := range m.GetFields(opts...) {
		if f := e.Flags(); f.AutoCreated && !f.Concrete {
			out = append(out, [2]string{f.Name, ownerName(m, e)})
		}
	}
	return sortedPairs(out...)
}

// sortedPairs returns pairs sorted by name, as RelatedObjectsTests sorts
// them, and then by owner.
//
// Go: Django sorts by name only and keeps the order of get_fields() among
// equal names; the owner as the second key makes the order independent of
// the order of GetFields.
func sortedPairs(pairs ...[2]string) [][2]string {
	slices.SortFunc(pairs, func(a, b [2]string) int {
		return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1]))
	})
	return pairs
}

// Go: GetFields returns a new slice on each call, so a change to it changes
// no later result.
//
// Ported from Django: tests/model_meta/tests.py::GetFieldsTests.test_get_fields_is_immutable
func TestGetFieldsIsImmutable(t *testing.T) {
	person := model(t, registry(t), "Person")
	for range 2 {
		fields := person.GetFields()
		want := fields[0]
		fields[0] = nil
		_ = append(fields, nil)
		djangotest.AssertEqual(t, person.GetFields()[0], want)
	}
}

// Go: tests/model_meta/tests.py::LabelTests.test_label is TestModelMetaLabel in orm/django_model_meta_test.go.
// Go: tests/model_meta/tests.py::LabelTests.test_label_lower is TestModelMetaLabelLower in orm/django_model_meta_test.go.

// Go: the abstract base AbstractPerson is no registered model, so it has no
// metadata. The ForeignObject fields are left out (see the package doc).
//
// Ported from Django: tests/model_meta/tests.py::DataTests.test_fields
func TestDataFields(t *testing.T) {
	reg := registry(t)
	for name, want := range map[string][]string{
		"Person": {
			"id", "data_abstract", "fk_abstract_id", "content_type_abstract_id", "object_id_abstract",
			"data_base", "fk_base_id", "content_type_base_id", "object_id_base",
			"baseperson_ptr_id", "data_inherited", "fk_inherited_id", "content_type_concrete_id", "object_id_concrete",
		},
		"BasePerson": {
			"id", "data_abstract", "fk_abstract_id", "content_type_abstract_id", "object_id_abstract",
			"data_base", "fk_base_id", "content_type_base_id", "object_id_base",
		},
		"Relating": {
			"id", "baseperson_id", "baseperson_hidden_id", "person_id", "person_hidden_id",
			"proxyperson_id", "proxyperson_hidden_id",
		},
	} {
		djangotest.AssertEqual(t, attnames(model(t, reg, name).Fields()), want)
	}
}

// localFields holds the expected results of DataTests.test_local_fields and
// test_local_concrete_fields, which are equal without the ForeignObject
// fields.
var localFields = map[string][]string{
	"Person": {"baseperson_ptr_id", "data_inherited", "fk_inherited_id", "content_type_concrete_id", "object_id_concrete"},
	"BasePerson": {
		"id", "data_abstract", "fk_abstract_id", "content_type_abstract_id", "object_id_abstract",
		"data_base", "fk_base_id", "content_type_base_id", "object_id_base",
	},
	"Relating": {
		"id", "baseperson_id", "baseperson_hidden_id", "person_id", "person_hidden_id",
		"proxyperson_id", "proxyperson_hidden_id",
	},
}

// Go: LocalFields is Django's local_concrete_fields, which equals
// local_fields without the ForeignObject fields (see the package doc).
// AbstractPerson has no metadata (see TestDataFields).
//
// Ported from Django: tests/model_meta/tests.py::DataTests.test_local_fields
func TestDataLocalFields(t *testing.T) {
	reg := registry(t)
	for name, want := range localFields {
		m := model(t, reg, name)
		fields := m.LocalFields()
		djangotest.AssertEqual(t, attnames(fields), want)
		for _, f := range fields {
			if flags := f.Flags(); flags.Model != m || flags.ManyToMany {
				t.Errorf("%s.%s: model %v, many-to-many %v", name, f.Attr, flags.Model, flags.ManyToMany)
			}
		}
	}
}

// Go: AbstractPerson has no metadata (see TestDataFields).
//
// Ported from Django: tests/model_meta/tests.py::DataTests.test_local_concrete_fields
func TestDataLocalConcreteFields(t *testing.T) {
	reg := registry(t)
	for name, want := range localFields {
		fields := model(t, reg, name).LocalFields()
		djangotest.AssertEqual(t, attnames(fields), want)
		for _, f := range fields {
			if f.Column == "" {
				t.Errorf("%s.%s has no column", name, f.Attr)
			}
		}
	}
}

// Go: AbstractPerson has no metadata (see TestDataFields).
//
// Ported from Django: tests/model_meta/tests.py::M2MTests.test_many_to_many
func TestM2MManyToMany(t *testing.T) {
	reg := registry(t)
	for name, want := range map[string][]string{
		"Person": {
			"m2m_abstract", "friends_abstract", "following_abstract",
			"m2m_base", "friends_base", "following_base",
			"m2m_inherited", "friends_inherited", "following_inherited",
		},
		"BasePerson": {
			"m2m_abstract", "friends_abstract", "following_abstract",
			"m2m_base", "friends_base", "following_base",
		},
		"Relating": {"basepeople", "basepeople_hidden", "people", "people_hidden"},
	} {
		fields := model(t, reg, name).ManyToMany()
		djangotest.AssertEqual(t, attnames(fields), want)
		for _, f := range fields {
			if flags := f.Flags(); !flags.ManyToMany || !flags.IsRelation {
				t.Errorf("%s.%s: flags %+v", name, f.Attr, flags)
			}
		}
	}
}

// Go: AbstractPerson has no metadata (see TestDataFields).
//
// Ported from Django: tests/model_meta/tests.py::M2MTests.test_many_to_many_with_model
func TestM2MManyToManyWithModel(t *testing.T) {
	reg := registry(t)
	b := "BasePerson"
	for name, want := range map[string][]string{
		"Person":     {b, b, b, b, b, b, "", "", ""},
		"BasePerson": {"", "", "", "", "", ""},
		"Relating":   {"", "", "", ""},
	} {
		m := model(t, reg, name)
		got := make([]string, 0, len(m.ManyToMany()))
		for _, f := range m.ManyToMany() {
			got = append(got, ownerName(m, f))
		}
		djangotest.AssertEqual(t, got, want)
	}
}

// Go: the reverse relations of the ForeignObject fields are left out (see
// the package doc).
//
// Ported from Django: tests/model_meta/tests.py::RelatedObjectsTests.test_related_objects
func TestRelatedObjects(t *testing.T) {
	reg := registry(t)
	person := func(owner string) [][2]string {
		b := "BasePerson"
		return sortedPairs(
			[2]string{"followers_abstract", b}, [2]string{"followers_base", b},
			[2]string{"relating_baseperson", b}, [2]string{"relating_basepeople", b},
			[2]string{"followers_concrete", owner}, [2]string{"personthroughproxysubclass", owner},
			[2]string{"relating_person", owner}, [2]string{"relating_people", owner},
			[2]string{"relating_proxyperson", owner},
		)
	}
	for name, want := range map[string][][2]string{
		"Person":      person(""),
		"ProxyPerson": person("Person"),
		"BasePerson":  basePersonRelated(),
		"Relation":    relationRelated(),
	} {
		djangotest.AssertEqual(t, relatedObjects(model(t, reg, name)), want)
	}
}

// basePersonRelated returns the related objects of BasePerson, with and
// without its parents, which it has none of.
func basePersonRelated() [][2]string {
	return sortedPairs(
		[2]string{"followers_abstract", ""}, [2]string{"followers_base", ""},
		[2]string{"person", ""}, [2]string{"relating_baseperson", ""},
		[2]string{"relating_basepeople", ""},
	)
}

// relationRelated returns the related objects of Relation without the
// hidden ones.
func relationRelated() [][2]string {
	return sortedPairs(
		[2]string{"fk_abstract_rel", ""}, [2]string{"fk_base_rel", ""},
		[2]string{"m2m_abstract_rel", ""}, [2]string{"m2m_base_rel", ""},
		[2]string{"fk_concrete_rel", ""}, [2]string{"m2m_concrete_rel", ""},
	)
}

// Go: the reverse relations of the ForeignObject fields are left out (see
// the package doc).
//
// Ported from Django: tests/model_meta/tests.py::RelatedObjectsTests.test_related_objects_local
func TestRelatedObjectsLocal(t *testing.T) {
	reg := registry(t)
	person := func(owner string) [][2]string {
		return sortedPairs(
			[2]string{"followers_concrete", owner}, [2]string{"personthroughproxysubclass", owner},
			[2]string{"relating_person", owner}, [2]string{"relating_people", owner},
			[2]string{"relating_proxyperson", owner},
		)
	}
	for name, want := range map[string][][2]string{
		"Person":      person(""),
		"ProxyPerson": person("Person"),
		"BasePerson":  basePersonRelated(),
		"Relation":    relationRelated(),
	} {
		djangotest.AssertEqual(t, relatedObjects(model(t, reg, name), orm.IncludeParents(false)), want)
	}
}

// personHiddenLocal returns the hidden and visible related objects of
// Person without its parents, with owner as the owner name.
func personHiddenLocal(owner string) [][2]string {
	out := make([][2]string, 0, 16)
	for _, name := range []string{
		"+", "_model_meta_relating_people_hidden_+",
		"Person_following_inherited+", "Person_following_inherited+",
		"Person_friends_inherited+", "Person_friends_inherited+",
		"Person_m2m_inherited+", "Relating_people+", "Relating_people_hidden+",
		"followers_concrete", "friends_inherited_rel_+", "personthroughproxysubclass",
		"relating_people", "relating_person", "relating_proxyperson", "relating_proxyperson_hidden+",
	} {
		out = append(out, [2]string{name, owner})
	}
	return out
}

// basePersonHidden returns the hidden and visible related objects of
// BasePerson, with owner as the owner name.
func basePersonHidden(owner string) [][2]string {
	out := make([][2]string, 0, 18)
	for _, name := range []string{
		"+", "_model_meta_relating_basepeople_hidden_+",
		"BasePerson_following_abstract+", "BasePerson_following_abstract+",
		"BasePerson_following_base+", "BasePerson_following_base+",
		"BasePerson_friends_abstract+", "BasePerson_friends_abstract+",
		"BasePerson_friends_base+", "BasePerson_friends_base+",
		"BasePerson_m2m_abstract+", "BasePerson_m2m_base+",
		"Relating_basepeople+", "Relating_basepeople_hidden+",
		"followers_abstract", "followers_base", "friends_abstract_rel_+", "friends_base_rel_+",
	} {
		out = append(out, [2]string{name, owner})
	}
	return out
}

// relationHidden returns the hidden and visible related objects of
// Relation.
//
// Go: Django's eleven "+" entries are the reverse relations of the generic
// relations of the persons and their proxies, which GetFields does not list.
// The reverse relations of the ForeignObject fields are left out (see the
// package doc).
func relationHidden() [][2]string {
	return sortedPairs(
		[2]string{"BasePerson_m2m_abstract+", ""}, [2]string{"BasePerson_m2m_base+", ""},
		[2]string{"Person_m2m_inherited+", ""},
		[2]string{"fk_abstract_rel", ""}, [2]string{"fk_base_rel", ""}, [2]string{"fk_concrete_rel", ""},
		[2]string{"m2m_abstract_rel", ""}, [2]string{"m2m_base_rel", ""}, [2]string{"m2m_concrete_rel", ""},
	)
}

// Go: see relationHidden for Relation.
//
// Ported from Django: tests/model_meta/tests.py::RelatedObjectsTests.test_related_objects_include_hidden
func TestRelatedObjectsIncludeHidden(t *testing.T) {
	reg := registry(t)
	person := func(owner string) [][2]string {
		out := slices.Concat(personHiddenLocal(owner), basePersonHidden("BasePerson"),
			[][2]string{{"relating_basepeople", "BasePerson"}, {"relating_baseperson", "BasePerson"}})
		return sortedPairs(out...)
	}
	base := slices.Concat(basePersonHidden(""),
		[][2]string{{"person", ""}, {"relating_basepeople", ""}, {"relating_baseperson", ""}})
	for name, want := range map[string][][2]string{
		"Person":      person(""),
		"ProxyPerson": person("Person"),
		"BasePerson":  sortedPairs(base...),
		"Relation":    relationHidden(),
	} {
		djangotest.AssertEqual(t, relatedObjects(model(t, reg, name), orm.IncludeHidden(true)), want)
	}
}

// Go: see relationHidden for Relation.
//
// Ported from Django: tests/model_meta/tests.py::RelatedObjectsTests.test_related_objects_include_hidden_local_only
func TestRelatedObjectsIncludeHiddenLocalOnly(t *testing.T) {
	reg := registry(t)
	base := slices.Concat(basePersonHidden(""),
		[][2]string{{"person", ""}, {"relating_basepeople", ""}, {"relating_baseperson", ""}})
	for name, want := range map[string][][2]string{
		"Person":      sortedPairs(personHiddenLocal("")...),
		"ProxyPerson": sortedPairs(personHiddenLocal("Person")...),
		"BasePerson":  sortedPairs(base...),
		"Relation":    relationHidden(),
	} {
		got := relatedObjects(model(t, reg, name), orm.IncludeHidden(true), orm.IncludeParents(false))
		djangotest.AssertEqual(t, got, want)
	}
}

// Go: AbstractPerson has no metadata (see TestDataFields).
//
// Ported from Django: tests/model_meta/tests.py::PrivateFieldsTests.test_private_fields
func TestPrivateFields(t *testing.T) {
	reg := registry(t)
	for name, want := range map[string][]string{
		"BasePerson": {"generic_relation_base", "content_object_base", "generic_relation_abstract", "content_object_abstract"},
		"Person": {
			"content_object_concrete", "generic_relation_concrete", "generic_relation_base",
			"content_object_base", "generic_relation_abstract", "content_object_abstract",
		},
	} {
		pfs := model(t, reg, name).PrivateFields()
		got := make([]string, 0, len(pfs))
		for _, pf := range pfs {
			got = append(got, pf.Attr)
		}
		slices.Sort(got)
		slices.Sort(want)
		djangotest.AssertEqual(t, got, want)
	}
}

// details returns Django's OptionsBaseTests._details of e without the
// relation itself: the owner name, whether e is a field rather than a
// reverse relation, and whether it is a many-to-many relation.
func details(current *orm.Model, e orm.MetaField) (string, bool, bool) {
	_, reverse := e.(*orm.ReverseRelation)
	return ownerName(current, e), !reverse, e.Flags().ManyToMany
}

// getField returns Person.GetField(name).
func getField(t *testing.T, name string) (*orm.Model, orm.MetaField) {
	t.Helper()
	person := model(t, registry(t), "Person")
	e, err := person.GetField(name)
	if err != nil {
		t.Fatal(err)
	}
	return person, e
}

// assertDetails checks the details of e.
func assertDetails(t *testing.T, current *orm.Model, e orm.MetaField, owner string, direct, m2m bool) {
	t.Helper()
	gotOwner, gotDirect, gotM2M := details(current, e)
	if gotOwner != owner || gotDirect != direct || gotM2M != m2m {
		t.Errorf("details = (%q, %v, %v), want (%q, %v, %v)", gotOwner, gotDirect, gotM2M, owner, direct, m2m)
	}
}

// Ported from Django: tests/model_meta/tests.py::GetFieldByNameTests.test_get_data_field
func TestGetDataField(t *testing.T) {
	person, e := getField(t, "data_abstract")
	assertDetails(t, person, e, "BasePerson", true, false)
	if f, ok := e.(*orm.Field); !ok || f.Kind != orm.KindChar {
		t.Errorf("GetField(data_abstract) = %#v, want a char field", e)
	}
}

// Ported from Django: tests/model_meta/tests.py::GetFieldByNameTests.test_get_m2m_field
func TestGetM2MField(t *testing.T) {
	person, e := getField(t, "m2m_base")
	assertDetails(t, person, e, "BasePerson", true, true)
	if f, ok := e.(*orm.Field); !ok || f.Rel == nil || f.Rel.Kind != orm.RelM2M {
		t.Errorf("GetField(m2m_base) = %#v, want a many-to-many field", e)
	}
}

// Ported from Django: tests/model_meta/tests.py::GetFieldByNameTests.test_get_related_object
func TestGetRelatedObject(t *testing.T) {
	person, e := getField(t, "relating_baseperson")
	assertDetails(t, person, e, "BasePerson", false, false)
	if _, ok := e.(*orm.ReverseRelation); !ok {
		t.Errorf("GetField(relating_baseperson) = %#v, want a reverse relation", e)
	}
}

// Ported from Django: tests/model_meta/tests.py::GetFieldByNameTests.test_get_related_m2m
func TestGetRelatedM2M(t *testing.T) {
	person, e := getField(t, "relating_people")
	assertDetails(t, person, e, "", false, true)
	if _, ok := e.(*orm.ReverseRelation); !ok {
		t.Errorf("GetField(relating_people) = %#v, want a reverse relation", e)
	}
}

// Ported from Django: tests/model_meta/tests.py::GetFieldByNameTests.test_get_generic_relation
func TestGetGenericRelation(t *testing.T) {
	person, e := getField(t, "generic_relation_base")
	assertDetails(t, person, e, "", true, false)
	if _, ok := e.(*orm.GenericRelation); !ok {
		t.Errorf("GetField(generic_relation_base) = %#v, want a generic relation", e)
	}
}

// No Go counterpart: tests/model_meta/tests.py::GetFieldByNameTests.test_get_fields_only_searches_forward_on_apps_not_ready
// reads a model before its app registry is ready. Registry.Resolve builds
// the reverse relations of every model before any query or GetField call.

// Go: the error of a name that names nothing is a FieldError, Django's
// FieldDoesNotExist.
func TestGetFieldDoesNotExist(t *testing.T) {
	person := model(t, registry(t), "Person")
	_, err := person.GetField("nonexistent")
	if err == nil || !strings.Contains(err.Error(), "Person: has no field named 'nonexistent'") {
		t.Errorf("GetField(nonexistent) error = %v", err)
	}
}

// RelationTreeTests check the cache of Django's private
// Options._relation_tree. Registry.Resolve builds the reverse relations once;
// TestRelatedObjectsIncludeHidden checks them.
//
// No Go counterpart: tests/model_meta/tests.py::RelationTreeTests.test_clear_cache_clears_relation_tree: private cache
// No Go counterpart: tests/model_meta/tests.py::RelationTreeTests.test_first_relation_tree_access_populates_all: private cache
// No Go counterpart: tests/model_meta/tests.py::RelationTreeTests.test_relations_related_objects: private cache

// parentNames returns the names of the ancestors of the model named name in
// reg.
func parentNames(t *testing.T, reg *orm.Registry, name string) []string {
	t.Helper()
	parents := model(t, reg, name).Parents()
	out := make([]string, 0, len(parents))
	for _, p := range parents {
		out = append(out, p.Name())
	}
	return out
}

// Ported from Django: tests/model_meta/tests.py::AllParentsTests.test_all_parents
// Go: Model.Parents is Django's all_parents and get_parent_list.
func TestAllParents(t *testing.T) {
	reg := registry(t)
	djangotest.AssertEqual(t, parentNames(t, reg, "CommonAncestor"), []string{})
	djangotest.AssertEqual(t, parentNames(t, reg, "FirstParent"), []string{"CommonAncestor"})
	djangotest.AssertEqual(t, parentNames(t, reg, "SecondParent"), []string{"CommonAncestor"})
	djangotest.AssertEqual(t, parentNames(t, reg, "Child"), []string{"FirstParent", "SecondParent", "CommonAncestor"})
}

// Ported from Django: tests/model_meta/tests.py::AllParentsTests.test_get_parent_list
// Go: Model.Parents is both of Django's lists, so the test checks that a
// copy of the list keeps the order.
func TestGetParentList(t *testing.T) {
	reg := registry(t)
	child := model(t, reg, "Child")
	djangotest.AssertEqual(t, slices.Clone(child.Parents()), child.Parents())
	djangotest.AssertEqual(t, len(child.Parents()), 3)
}

// No Go counterpart: tests/model_meta/tests.py::PropertyNamesTests.test_person
// checks Python properties and descriptors.

// No Go counterpart: tests/model_meta/tests.py::ReturningFieldsTests.test_pk
// checks Django's db_returning_fields; Create reads back the primary key
// of an auto field, as Django does.

// Go: Register rejects an abstract base, which Go itself can create.
//
// Ported from Django: tests/model_meta/tests.py::AbstractModelTests.test_abstract_model_not_instantiated
func TestAbstractModelNotInstantiated(t *testing.T) {
	_, err := orm.NewRegistry().RegisterApp("model_meta", &AbstractPerson[BasePerson]{})
	if err == nil || !strings.Contains(err.Error(), "is abstract (Meta.Abstract)") {
		t.Errorf("RegisterApp(AbstractPerson) error = %v, want the abstract error", err)
	}
}
