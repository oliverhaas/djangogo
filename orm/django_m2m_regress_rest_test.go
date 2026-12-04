package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/m2m_regress/models.py that use multi-table
// inheritance. They have their own app list, so the field choices in the
// error of TestM2MRegressInternalRelatedNameNotInErrorMsg stay as they are.

// m2mrSelfReferChild is SelfReferChild, a child of m2mrSelfRefer.
type m2mrSelfReferChild struct {
	m2mrSelfRefer
}

// m2mrSelfReferChildSibling is SelfReferChildSibling, another child of
// m2mrSelfRefer.
type m2mrSelfReferChildSibling struct {
	m2mrSelfRefer
}

// m2mrTagCollection is TagCollection, a child of m2mrTag with a
// many-to-many relation to its parent model.
type m2mrTagCollection struct {
	m2mrTag
	Tags orm.M2M[m2mrTag] `orm:"related_name=tag_collections"`
}

// m2mrInheritModels returns the app of the multi-table inheritance tests.
func m2mrInheritModels() []any {
	return []any{djangotest.App("m2m_regress",
		&m2mrSelfRefer{}, &m2mrSelfReferChild{}, &m2mrSelfReferChildSibling{},
		&m2mrTag{}, &m2mrTagCollection{}, &m2mrEntry{},
	)}
}

// m2mrTagNames returns the names of tags, in order.
func m2mrTagNames(tags []m2mrTag) []string {
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = tag.Name
	}
	return names
}

// Ported from Django: tests/m2m_regress/tests.py::M2MRegressionTests.test_m2m_inheritance_symmetry
func TestM2MRegressInheritanceSymmetry(t *testing.T) {
	djangotest.EachDB(t, m2mrInheritModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		child := create(t, db, &m2mrSelfReferChild{m2mrSelfRefer: m2mrSelfRefer{Name: "Hanna"}})
		sibling := create(t, db, &m2mrSelfReferChildSibling{m2mrSelfRefer: m2mrSelfRefer{Name: "Beth"}})
		if err := orm.Many[m2mrSelfRefer](db, child, "related").Add(ctx, &sibling.m2mrSelfRefer); err != nil {
			t.Fatalf("Add: %v", err)
		}
		related, err := orm.Many[m2mrSelfRefer](db, child, "related").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertEqual(t, len(related), 1)
		djangotest.AssertEqual(t, related[0].ID, sibling.ID)
		related, err = orm.Many[m2mrSelfRefer](db, sibling, "related").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertEqual(t, len(related), 1)
		djangotest.AssertEqual(t, related[0].ID, child.ID)
	})
}

// Ported from Django: tests/m2m_regress/tests.py::M2MRegressionTests.test_create_copy_with_m2m
//
// Go: Django reads the old topics lazily, through a queryset that keeps the
// old primary key. Here they are read before the copy is saved.
func TestM2MRegressCreateCopyWithM2M(t *testing.T) {
	djangotest.EachDB(t, m2mrInheritModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		t1 := create(t, db, &m2mrTag{Name: "t1"})
		create(t, db, &m2mrEntry{Name: "e1"})
		entry, err := orm.Query[m2mrEntry](db).OrderBy("pk").First(ctx)
		if err != nil {
			t.Fatalf("First: %v", err)
		}
		if err := orm.Many[m2mrTag](db, &entry, "topics").Set(ctx, []*m2mrTag{t1}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		oldTopics, err := orm.Many[m2mrTag](db, &entry, "topics").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		oldID := entry.ID
		entry.ID = 0
		if err := orm.Query[m2mrEntry](db).Save(ctx, &entry); err != nil {
			t.Fatalf("Save: %v", err)
		}
		if entry.ID == oldID {
			t.Fatalf("the copy kept the primary key %d", oldID)
		}
		topics := make([]*m2mrTag, len(oldTopics))
		for i := range oldTopics {
			topics[i] = &oldTopics[i]
		}
		if err := orm.Many[m2mrTag](db, &entry, "topics").Set(ctx, topics); err != nil {
			t.Fatalf("Set: %v", err)
		}
		entry, err = orm.Query[m2mrEntry](db).Get(ctx, "pk", entry.ID)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		got, err := orm.Many[m2mrTag](db, &entry, "topics").All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrTagNames(got), []string{"t1"})
	})
}

// Ported from Django: tests/m2m_regress/tests.py::M2MRegressionTests.test_add_m2m_with_base_class
func TestM2MRegressAddM2MWithBaseClass(t *testing.T) {
	djangotest.EachDB(t, m2mrInheritModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		t1 := create(t, db, &m2mrTag{Name: "t1"})
		t2 := create(t, db, &m2mrTag{Name: "t2"})
		created := create(t, db, &m2mrTagCollection{m2mrTag: m2mrTag{Name: "c1"}})
		if err := orm.Many[m2mrTag](db, created, "tags").Set(ctx, []*m2mrTag{t1, t2}); err != nil {
			t.Fatalf("Set: %v", err)
		}
		c1, err := orm.Query[m2mrTagCollection](db).Get(ctx, "name", "c1")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		tags, err := orm.Many[m2mrTag](db, &c1, "tags").QuerySet().OrderBy("name").All(ctx)
		if err != nil {
			t.Fatalf("tags: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrTagNames(tags), []string{"t1", "t2"})
		collections, err := orm.Many[m2mrTagCollection](db, t1, "tag_collections").All(ctx)
		if err != nil {
			t.Fatalf("tag_collections: %v", err)
		}
		djangotest.AssertEqual(t, len(collections), 1)
		djangotest.AssertEqual(t, collections[0].ID, c1.ID)
	})
}

// No Go counterpart: tests/m2m_regress/tests.py::M2MRegressionTests.test_manager_class_caching:
// it checks that Django builds the related manager class once; a Go manager
// is a value of one generic type.
//
// No Go counterpart: tests/m2m_regress/tests.py::M2MRegressionTests.test_m2m_abstract_split:
// a model method named split broke Django's add_lazy_relation, which takes a
// model or a string. Go resolves relations by type, and methods take no part.
//
// No Go counterpart: tests/m2m_regress/tests.py::M2MRegressionTests.test_assigning_invalid_data_to_m2m_doesnt_clear_existing_relations:
// ManyManager.Set takes []*T, so an int does not compile.
