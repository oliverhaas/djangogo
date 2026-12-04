package modelinheritance_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mustCreate saves obj through the queryset of its model and returns it.
func mustCreate[T any](t *testing.T, db *orm.DB, obj *T) *T {
	t.Helper()
	if err := orm.Query[T](db).Create(context.Background(), obj); err != nil {
		t.Fatalf("create %T: %v", obj, err)
	}
	return obj
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_abstract
func TestAbstract(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// The Student and Worker models both have name and age fields and
		// get the String method of CommonInfo.
		w1 := mustCreate(t, db, &Worker{CommonInfo: CommonInfo{Name: "Fred", Age: 35}, Job: "Quarry worker"})
		mustCreate(t, db, &Worker{CommonInfo: CommonInfo{Name: "Barney", Age: 34}, Job: "Quarry worker"})
		s := mustCreate(t, db, &Student{CommonInfo: CommonInfo{Name: "Pebbles", Age: 5}, SchoolClass: "1B"})
		djangotest.AssertEqual(t, fmt.Sprint(w1), "Fred")
		djangotest.AssertEqual(t, fmt.Sprint(s), "Pebbles")

		// The children get the Meta of their parent when they declare none.
		got, err := orm.Query[Worker](db).Values("name").All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, fmt.Sprint(got), "[map[name:Barney] map[name:Fred]]")

		// Student declares a Meta of its own, which replaces the one of
		// CommonInfo, so Students have no ordering.
		student, _ := db.Registry().ModelOf(&Student{})
		djangotest.AssertEqual(t, len(student.Ordering()), 0)

		// CommonInfo is not a model of its own.
		_, err = orm.NewRegistry().Register(&CommonInfo{})
		const msg = "orm: model CommonInfo is abstract"
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("Register(&CommonInfo{}): %v, want an error containing %q", err, msg)
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_model_with_distinct_accessors
func TestModelWithDistinctAccessors(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// The Post model has distinct accessors for the Comment and Link
		// models.
		post := mustCreate(t, db, &Post{Title: "Lorem Ipsum"})
		comment := &Comment{Attachment: Attachment{Content: "Save $ on V1agr@"}, IsSpam: true}
		if err := orm.RelatedSet[Comment](db, post, "attached_comment_set").Create(ctx, comment); err != nil {
			t.Fatal(err)
		}
		link := &Link{
			Attachment: Attachment{Content: "The web framework for perfections with deadlines."},
			URL:        "http://www.djangoproject.com/",
		}
		if err := orm.RelatedSet[Link](db, post, "attached_link_set").Create(ctx, link); err != nil {
			t.Fatal(err)
		}

		// The Post model has no accessor named attached_%(class)s_set.
		_, err := orm.RelatedSet[Comment](db, post, "attached_%(class)s_set").All(ctx)
		if err == nil {
			t.Fatal("RelatedSet(attached_%(class)s_set) succeeded, want an error")
		}
	})
}

// Ported from Django: tests/model_inheritance/tests.py::ModelInheritanceTests.test_model_with_distinct_related_query_name
func TestModelWithDistinctRelatedQueryName(t *testing.T) {
	djangotest.EachDB(t, inheritanceModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		posts, err := orm.Query[Post](db).Filter("attached_model_inheritance_comments__is_spam", true).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, len(posts), 0)

		// The Post model has no related query name based on the related
		// name (attached_comment_set).
		_, err = orm.Query[Post](db).Filter("attached_comment_set__is_spam", true).All(ctx)
		const msg = "cannot resolve keyword 'attached_comment_set' into field."
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("filter on attached_comment_set: %v, want an error containing %q", err, msg)
		}
	})
}

// Referenced is the Referenced model of
// InheritanceSameModelNameTests.test_abstract_fk_related_name.
type Referenced struct{ ID int64 }

// AbstractReferent is the abstract base of
// InheritanceSameModelNameTests.test_abstract_fk_related_name.
type AbstractReferent struct {
	Reference orm.FK[Referenced] `orm:"related_name=%(app_label)s_%(class)s_references"`
}

// Meta makes AbstractReferent abstract.
func (AbstractReferent) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// Referent is the Referent model of the app model_inheritance in
// InheritanceSameModelNameTests.test_abstract_fk_related_name.
type Referent struct {
	ID int64
	AbstractReferent
}

// foreignReferent returns the Referent model of the app tests in
// InheritanceSameModelNameTests.test_abstract_fk_related_name, a type of the
// same name as Referent.
func foreignReferent() any {
	type Referent struct {
		ID int64
		AbstractReferent
	}
	return &Referent{}
}

// Ported from Django: tests/model_inheritance/tests.py::InheritanceSameModelNameTests.test_abstract_fk_related_name
func TestAbstractFKRelatedName(t *testing.T) {
	reg := djangotest.NewRegistry(t,
		djangotest.App("model_inheritance", &Referenced{}, &Referent{}),
		djangotest.App("tests", foreignReferent()))
	referenced, _ := reg.ModelOf(&Referenced{})
	if _, ok := referenced.ReverseRelation("%(app_label)s_%(class)s_references"); ok {
		t.Fatal("Referenced has the reverse relation %(app_label)s_%(class)s_references")
	}
	local, ok := referenced.ReverseRelation("model_inheritance_referent_references")
	if !ok {
		t.Fatal("Referenced has no reverse relation model_inheritance_referent_references")
	}
	djangotest.AssertEqual(t, local.Source.Label(), "model_inheritance.Referent")
	foreign, ok := referenced.ReverseRelation("tests_referent_references")
	if !ok {
		t.Fatal("Referenced has no reverse relation tests_referent_references")
	}
	djangotest.AssertEqual(t, foreign.Source.Label(), "tests.Referent")
}

// These tests check that a field of a child class replaces a class attribute,
// property or method of its parent with Django's DeferredAttribute
// descriptor. In Go a field of the child struct shadows a promoted field or
// method of the embedded parent by the selector rules of the language.
//
// No Go counterpart: tests/model_inheritance/tests.py::ModelInheritanceTests.test_shadow_parent_attribute_with_field: Python descriptors
// No Go counterpart: tests/model_inheritance/tests.py::ModelInheritanceTests.test_shadow_parent_property_with_field: Python descriptors
// No Go counterpart: tests/model_inheritance/tests.py::ModelInheritanceTests.test_shadow_parent_method_with_field: Python descriptors
