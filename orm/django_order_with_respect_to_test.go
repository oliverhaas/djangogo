package orm_test

import (
	"context"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// owrQuestion is tests/order_with_respect_to/models.py::Question.
type owrQuestion struct {
	ID   int64
	Text string `orm:"max_length=200"`
}

// owrAnswer is tests/order_with_respect_to/models.py::Answer: its answers
// keep the order of each question.
type owrAnswer struct {
	ID       int64
	Text     string              `orm:"max_length=200"`
	Question orm.FK[owrQuestion] `orm:"on_delete=cascade"`
	Order    orm.OrderWrt
}

// Meta orders answers with respect to their question.
func (owrAnswer) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "question"} }

// owrPost is tests/order_with_respect_to/models.py::Post: posts keep the
// order of each parent post.
type owrPost struct {
	ID     int64
	Title  string          `orm:"max_length=200"`
	Parent orm.FK[owrPost] `orm:"null;on_delete=set_null;related_name=children"`
	Order  orm.OrderWrt
}

// Meta orders posts with respect to their parent.
func (owrPost) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "parent"} }

// owrEntity is tests/order_with_respect_to/models.py::Entity.
type owrEntity struct {
	ID int64
}

// owrDimension is tests/order_with_respect_to/models.py::Dimension: its
// primary key is a one-to-one field.
type owrDimension struct {
	Entity orm.O2O[owrEntity] `orm:"pk;on_delete=cascade"`
}

// owrComponent is tests/order_with_respect_to/models.py::Component: an
// order with respect to a model with a one-to-one primary key.
type owrComponent struct {
	ID        int64
	Dimension orm.FK[owrDimension] `orm:"on_delete=cascade"`
	Order     orm.OrderWrt
}

// Meta orders components with respect to their dimension.
func (owrComponent) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "dimension"} }

// owrModels returns the model list for the order_with_respect_to test app.
func owrModels() []any {
	return []any{djangotest.App("order_with_respect_to",
		&owrQuestion{}, &owrAnswer{}, &owrPost{}, &owrEntity{}, &owrDimension{}, &owrComponent{})}
}

// owrSetUp creates the question of BaseOrderWithRespectToTests.setUpTestData
// with its four answers.
func owrSetUp(t *testing.T, db *orm.DB) *owrQuestion {
	t.Helper()
	q1 := create(t, db, &owrQuestion{Text: "Which Beatle starts with the letter 'R'?"})
	for _, text := range []string{"John", "Paul", "George", "Ringo"} {
		create(t, db, &owrAnswer{Text: text, Question: fkOf(q1)})
	}
	return q1
}

// owrAnswers returns the answers of q in their order, Django's
// q.answer_set.all().
func owrAnswers(db *orm.DB, q *owrQuestion) *orm.QuerySet[owrAnswer] {
	return orm.Related[owrAnswer](db, q, "owranswer_set")
}

// owrText returns the text of an answer, Django's attrgetter("text").
func owrText(a owrAnswer) string { return a.Text }

// owrPKs returns the primary keys of answers as GetOrder returns them.
func owrPKs(answers []owrAnswer) []any {
	out := make([]any, len(answers))
	for i, a := range answers {
		out[i] = a.ID
	}
	return out
}

// owrOrder returns the primary keys of the answers of q in their order,
// Django's q.get_answer_order().
func owrOrder(t *testing.T, db *orm.DB, q *owrQuestion) []any {
	t.Helper()
	ids, err := orm.GetOrder[owrAnswer](db, q).Flat(context.Background())
	if err != nil {
		t.Fatalf("get_answer_order: %v", err)
	}
	return ids
}

// owrSetOrder gives the answers of q the order of ids, Django's
// q.set_answer_order(ids).
func owrSetOrder(t *testing.T, db *orm.DB, q *owrQuestion, ids []any) {
	t.Helper()
	if err := orm.SetOrder[owrAnswer](context.Background(), db, q, ids); err != nil {
		t.Fatalf("set_answer_order: %v", err)
	}
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_default_to_insertion_order
func TestOrderWithRespectToDefaultToInsertionOrder(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		q1 := owrSetUp(t, db)
		djangotest.AssertQuerySetEqual(t, owrAnswers(db, q1),
			[]string{"John", "Paul", "George", "Ringo"}, owrText)
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_previous_and_next_in_order
func TestOrderWithRespectToPreviousAndNextInOrder(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q1 := owrSetUp(t, db)
		answers := mustAll(t, owrAnswers(db, q1))
		a1 := answers[0]
		djangotest.AssertEqual(t, a1.Text, "John")
		next, err := orm.GetNextInOrder(ctx, db, &a1)
		if err != nil {
			t.Fatalf("get_next_in_order: %v", err)
		}
		djangotest.AssertEqual(t, next.Text, "Paul")

		a2 := answers[len(answers)-1]
		djangotest.AssertEqual(t, a2.Text, "Ringo")
		previous, err := orm.GetPreviousInOrder(ctx, db, &a2)
		if err != nil {
			t.Fatalf("get_previous_in_order: %v", err)
		}
		djangotest.AssertEqual(t, previous.Text, "George")
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_item_ordering
func TestOrderWithRespectToItemOrdering(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q1 := owrSetUp(t, db)
		answers := mustAll(t, owrAnswers(db, q1))
		a1 := answers[1]
		idList := owrPKs(answers)
		question1, err := a1.Question.Fetch(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertSequenceEqual(t, owrOrder(t, db, question1), idList)

		// It doesn't matter which answer we use to check the order, it will
		// always be the same.
		a2 := create(t, db, &owrAnswer{Text: "Number five", Question: fkOf(q1)})
		question2, err := a2.Question.Fetch(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertSequenceEqual(t, owrOrder(t, db, question1), owrOrder(t, db, question2))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_set_order_unrelated_object
func TestOrderWithRespectToSetOrderUnrelatedObject(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		q1 := owrSetUp(t, db)
		q := create(t, db, &owrQuestion{Text: "other"})
		a := create(t, db, &owrAnswer{Text: "Number five", Question: fkOf(q)})
		owrSetOrder(t, db, q1, append(owrPKs(mustAll(t, owrAnswers(db, q1))), a.ID))
		djangotest.AssertEqual(t, mustGet(t, orm.Query[owrAnswer](db), "pk", a.ID).Order, orm.OrderWrt(0))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_change_ordering
func TestOrderWithRespectToChangeOrdering(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q1 := owrSetUp(t, db)
		a := create(t, db, &owrAnswer{Text: "Number five", Question: fkOf(q1)})

		// Swap the last two items in the order list.
		idList := owrPKs(mustAll(t, owrAnswers(db, q1)))
		x := idList[len(idList)-1]
		idList = slices.Insert(idList[:len(idList)-1], len(idList)-2, x)

		question, err := a.Question.Fetch(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		// By default, the ordering is different from the swapped version.
		if slices.Equal(owrOrder(t, db, question), idList) {
			t.Fatalf("get_answer_order() = %v, want a different order", idList)
		}

		// Change the ordering to the swapped version, which changes the
		// ordering of the queryset.
		owrSetOrder(t, db, question, idList)
		djangotest.AssertQuerySetEqual(t, owrAnswers(db, q1),
			[]string{"John", "Paul", "George", "Number five", "Ringo"}, owrText)
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_recursive_ordering
func TestOrderWithRespectToRecursiveOrdering(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		p1 := create(t, db, &owrPost{Title: "1"})
		p2 := create(t, db, &owrPost{Title: "2"})
		p11 := create(t, db, &owrPost{Title: "1.1", Parent: fkOf(p1)})
		p12 := create(t, db, &owrPost{Title: "1.2", Parent: fkOf(p1)})
		create(t, db, &owrPost{Title: "2.1", Parent: fkOf(p2)})
		p13 := create(t, db, &owrPost{Title: "1.3", Parent: fkOf(p1)})
		ids, err := orm.GetOrder[owrPost](db, p1).Flat(context.Background())
		if err != nil {
			t.Fatalf("get_post_order: %v", err)
		}
		djangotest.AssertSequenceEqual(t, ids, []any{p11.ID, p12.ID, p13.ID})
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_delete_and_insert
func TestOrderWithRespectToDeleteAndInsert(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		owrSetUp(t, db)
		q1 := create(t, db, &owrQuestion{Text: "What is your favorite color?"})
		q2 := create(t, db, &owrQuestion{Text: "What color is it?"})
		a1 := create(t, db, &owrAnswer{Text: "Blue", Question: fkOf(q1)})
		a2 := create(t, db, &owrAnswer{Text: "Red", Question: fkOf(q1)})
		a3 := create(t, db, &owrAnswer{Text: "Green", Question: fkOf(q1)})
		a4 := create(t, db, &owrAnswer{Text: "Yellow", Question: fkOf(q1)})
		ids := func() []int64 {
			answers := mustAll(t, owrAnswers(db, q1))
			out := make([]int64, len(answers))
			for i, a := range answers {
				out[i] = a.ID
			}
			return out
		}
		djangotest.AssertSequenceEqual(t, ids(), []int64{a1.ID, a2.ID, a3.ID, a4.ID})
		a3.Question = fkOf(q2)
		if err := orm.Query[owrAnswer](db).Save(ctx, a3); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[owrAnswer](db).Filter("pk", a1.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		newAnswer := create(t, db, &owrAnswer{Text: "Black", Question: fkOf(q1)})
		djangotest.AssertSequenceEqual(t, ids(), []int64{a2.ID, a4.ID, newAnswer.ID})
	})
}

// owrWriteToOtherRouter sends every write to the database "other", Django's
// WriteToOtherRouter of test_database_routing.
type owrWriteToOtherRouter struct{}

// DBForWrite returns "other".
func (owrWriteToOtherRouter) DBForWrite(*orm.Model, orm.Hints) string { return "other" }

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_database_routing
func TestOrderWithRespectToDatabaseRouting(t *testing.T) {
	models := owrModels()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	run := func(t *testing.T, db, other *orm.DB) {
		q1 := owrSetUp(t, db)
		routed := mdbRouting(t, db, other, owrWriteToOtherRouter{})
		djangotest.AssertNumQueries(t, routed.Using("default"), 0, func() {
			djangotest.AssertNumQueries(t, routed.Using("other"), 1, func() {
				owrSetOrder(t, routed, q1, []any{3, 1, 2, 4})
			})
		})
	}
	t.Run("sqlite", func(t *testing.T) {
		run(t, djangotest.NewDB(t, models...), djangotest.NewDB(t, otherModels...))
	})
	t.Run("postgres", func(t *testing.T) {
		run(t, djangotest.NewPostgresDB(t, models...), djangotest.NewPostgresDB(t, otherModels...))
	})
}

// owrBulkCreate creates answers with BulkCreate and returns them.
func owrBulkCreate(t *testing.T, db *orm.DB, answers ...*owrAnswer) []*owrAnswer {
	t.Helper()
	if err := orm.Query[owrAnswer](db).BulkCreate(context.Background(), answers); err != nil {
		t.Fatalf("bulk_create: %v", err)
	}
	return answers
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_with_empty_parent
func TestOrderWithRespectToBulkCreateWithEmptyParent(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		question := create(t, db, &owrQuestion{Text: "Test Question"})
		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(question), Text: "Answer 0"},
			&owrAnswer{Question: fkOf(question), Text: "Answer 1"},
			&owrAnswer{Question: fkOf(question), Text: "Answer 2"})
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(2))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_with_existing_children
func TestOrderWithRespectToBulkCreateWithExistingChildren(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		question := create(t, db, &owrQuestion{Text: "Test Question"})
		create(t, db, &owrAnswer{Question: fkOf(question), Text: "Existing 0"})
		create(t, db, &owrAnswer{Question: fkOf(question), Text: "Existing 1"})
		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(question), Text: "New Answer 0"},
			&owrAnswer{Question: fkOf(question), Text: "New Answer 1"})
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(2))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(3))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_multiple_parents
func TestOrderWithRespectToBulkCreateMultipleParents(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		question0 := create(t, db, &owrQuestion{Text: "Question 0"})
		question1 := create(t, db, &owrQuestion{Text: "Question 1"})
		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(question0), Text: "Q0 Answer 0"},
			&owrAnswer{Question: fkOf(question1), Text: "Q1 Answer 0"},
			&owrAnswer{Question: fkOf(question0), Text: "Q0 Answer 1"},
			&owrAnswer{Question: fkOf(question1), Text: "Q1 Answer 1"})
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[3].Order, orm.OrderWrt(1))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_mixed_scenario
func TestOrderWithRespectToBulkCreateMixedScenario(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		question0 := create(t, db, &owrQuestion{Text: "Question 0"})
		question1 := create(t, db, &owrQuestion{Text: "Question 1"})
		create(t, db, &owrAnswer{Question: fkOf(question1), Text: "Q1 Existing 0"})
		create(t, db, &owrAnswer{Question: fkOf(question1), Text: "Q1 Existing 1"})
		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(question0), Text: "Q0 New 0"},
			&owrAnswer{Question: fkOf(question1), Text: "Q1 New 0"},
			&owrAnswer{Question: fkOf(question0), Text: "Q0 New 1"})
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(2))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_respects_mixed_manual_order
//
// Go: an Order of zero is unset, as Django's None, so BulkCreate assigns it.
func TestOrderWithRespectToBulkCreateRespectsMixedManualOrder(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		questionA := create(t, db, &owrQuestion{Text: "Question A"})
		questionB := create(t, db, &owrQuestion{Text: "Question B"})

		// Existing answers to push initial _order forward.
		create(t, db, &owrAnswer{Question: fkOf(questionA), Text: "Q-A Existing 0"})
		create(t, db, &owrAnswer{Question: fkOf(questionB), Text: "Q-B Existing 0"})
		create(t, db, &owrAnswer{Question: fkOf(questionB), Text: "Q-B Existing 1"})

		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(questionA), Text: "Q-A Manual 4", Order: 4},
			&owrAnswer{Question: fkOf(questionB), Text: "Q-B Auto 2"},
			&owrAnswer{Question: fkOf(questionA), Text: "Q-A Auto"},
			&owrAnswer{Question: fkOf(questionB), Text: "Q-B Manual 10", Order: 10},
			&owrAnswer{Question: fkOf(questionA), Text: "Q-A Manual 7", Order: 7},
			&owrAnswer{Question: fkOf(questionB), Text: "Q-B Auto 3"})
		qaManual4, qbAuto2, qaAuto := created[0], created[1], created[2]
		qbManual10, qaManual7, qbAuto3 := created[3], created[4], created[5]

		// Manual values should stay untouched.
		djangotest.AssertEqual(t, qaManual4.Order, orm.OrderWrt(4))
		djangotest.AssertEqual(t, qbManual10.Order, orm.OrderWrt(10))
		djangotest.AssertEqual(t, qaManual7.Order, orm.OrderWrt(7))
		// Existing max was 0, so auto gets 1.
		djangotest.AssertEqual(t, qaAuto.Order, orm.OrderWrt(1))
		// Existing max was 1, so the next autos get 2 and 3 (manual 10 is
		// skipped).
		djangotest.AssertEqual(t, qbAuto2.Order, orm.OrderWrt(2))
		djangotest.AssertEqual(t, qbAuto3.Order, orm.OrderWrt(3))
	})
}

// Ported from Django: tests/order_with_respect_to/base_tests.py::BaseOrderWithRespectToTests.test_bulk_create_allows_duplicate_order_values
func TestOrderWithRespectToBulkCreateAllowsDuplicateOrderValues(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		owrSetUp(t, db)
		question := create(t, db, &owrQuestion{Text: "Duplicated Test"})

		// Existing answer to set initial _order=0.
		create(t, db, &owrAnswer{Question: fkOf(question), Text: "Existing Answer"})
		created := owrBulkCreate(t, db,
			&owrAnswer{Question: fkOf(question), Text: "Manual Order 1", Order: 1},
			&owrAnswer{Question: fkOf(question), Text: "Auto Order 1"},
			&owrAnswer{Question: fkOf(question), Text: "Auto Order 2"},
			&owrAnswer{Question: fkOf(question), Text: "Manual Order 1 Duplicate", Order: 1})
		manual1, auto1, auto2, manual2 := created[0], created[1], created[2], created[3]

		// Manual values are as assigned, even if duplicated.
		djangotest.AssertEqual(t, manual1.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, manual2.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, auto1.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, auto2.Order, orm.OrderWrt(2))
	})
}

// owrBar is the model Bar of OrderWithRespectToTests.test_duplicate_order_field.
type owrBar struct {
	ID int64
}

// owrFoo declares its _order field with orm.OrderWrt, as Foo declares
// order = models.OrderWrt().
type owrFoo struct {
	ID    int64
	Bar   orm.FK[owrBar] `orm:"on_delete=cascade"`
	Order orm.OrderWrt
}

// Meta orders foos with respect to their bar.
func (owrFoo) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "bar"} }

// Ported from Django: tests/order_with_respect_to/tests.py::OrderWithRespectToTests.test_duplicate_order_field
//
// Go: the model declares the field of type orm.OrderWrt that holds _order,
// and the registry gives it no second one.
func TestOrderWithRespectToDuplicateOrderField(t *testing.T) {
	reg := djangotest.NewRegistry(t, djangotest.App("order_with_respect_to", &owrBar{}, &owrFoo{}))
	m, ok := reg.ModelOf(&owrFoo{})
	if !ok {
		t.Fatal("Foo is not registered")
	}
	count := 0
	for _, f := range m.Fields() {
		if f.Attr == "_order" {
			count++
		}
	}
	djangotest.AssertEqual(t, count, 1)
}

// Ported from Django: tests/order_with_respect_to/tests.py::TestOrderWithRespectToOneToOnePK.test_set_order
func TestOrderWithRespectToOneToOnePKSetOrder(t *testing.T) {
	djangotest.EachDB(t, owrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		e := create(t, db, &owrEntity{})
		d := create(t, db, &owrDimension{Entity: o2oOf(e)})
		components := orm.RelatedSet[owrComponent](db, d, "owrcomponent_set")
		c1, c2 := &owrComponent{}, &owrComponent{}
		for _, c := range []*owrComponent{c1, c2} {
			if err := components.Create(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
		if err := orm.SetOrder[owrComponent](ctx, db, d, []any{c1.ID, c2.ID}); err != nil {
			t.Fatalf("set_component_order: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, components.QuerySet(), []int64{c1.ID, c2.ID},
			func(c owrComponent) int64 { return c.ID })
	})
}
