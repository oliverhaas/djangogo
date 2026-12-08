package contenttypes_test

import (
	"context"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Question is tests/contenttypes_tests/models.py::Question.
type Question struct {
	ID        int64
	Text      string `orm:"max_length=200"`
	AnswerSet contenttypes.GenericRelation[Answer]
}

// Answer is tests/contenttypes_tests/models.py::Answer: its answers keep the
// order of each question, which a generic foreign key holds. It embeds
// orm.RelCache, so the test_fields ports can defer its fields.
type Answer struct {
	orm.RelCache
	ID          int64
	Text        string                           `orm:"max_length=200"`
	ContentType orm.FK[contenttypes.ContentType] `orm:"on_delete=cascade"`
	ObjectID    int64                            `orm:"type=positive_int"`
	Question    contenttypes.GenericForeignKey
	Order       orm.OrderWrt
}

// Meta orders answers with respect to their question.
func (Answer) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "question"} }

// Post is tests/contenttypes_tests/models.py::Post: an ordered tag on an
// item.
type Post struct {
	ID          int64
	Title       string                           `orm:"max_length=200"`
	ContentType orm.FK[contenttypes.ContentType] `orm:"null;on_delete=cascade"`
	ObjectID    *int64                           `orm:"type=positive_int"`
	Parent      contenttypes.GenericForeignKey
	Children    contenttypes.GenericRelation[Post]
	Order       orm.OrderWrt
}

// Meta orders posts with respect to their parent.
func (Post) Meta() orm.Meta { return orm.Meta{OrderWithRespectTo: "parent"} }

// gfkOrderModels returns the models of OrderWithRespectToGFKTests.
func gfkOrderModels() []any {
	return []any{contenttypes.App{}, djangotest.App("contenttypes_tests", &Question{}, &Answer{}, &Post{})}
}

// gfkOrderSetUp creates the question of
// BaseOrderWithRespectToTests.setUpTestData with its four answers.
func gfkOrderSetUp(t *testing.T, db *orm.DB) *Question {
	t.Helper()
	q1 := mustCreate(t, db, &Question{Text: "Which Beatle starts with the letter 'R'?"})
	for _, text := range []string{"John", "Paul", "George", "Ringo"} {
		createAnswer(t, db, q1, text)
	}
	return q1
}

// newAnswer returns an unsaved answer to q with the order order, Django's
// Answer(question=q, text=text, _order=order).
func newAnswer(t *testing.T, db *orm.DB, q *Question, text string, order orm.OrderWrt) *Answer {
	t.Helper()
	a := &Answer{Text: text, Order: order}
	setObject(t, db, a, "question", q)
	return a
}

// createAnswer creates an answer to q, Django's
// Answer.objects.create(text=text, question=q).
func createAnswer(t *testing.T, db *orm.DB, q *Question, text string) *Answer {
	t.Helper()
	return mustCreate(t, db, newAnswer(t, db, q, text, 0))
}

// createPost creates a post with the parent parent, Django's
// Post.objects.create(title=title, parent=parent).
func createPost(t *testing.T, db *orm.DB, title string, parent *Post) *Post {
	t.Helper()
	p := &Post{Title: title}
	if parent != nil {
		setObject(t, db, p, "parent", parent)
	}
	return mustCreate(t, db, p)
}

// answerSet returns the answers of q in their order, Django's
// q.answer_set.all().
func answerSet(db *orm.DB, q *Question) *orm.QuerySet[Answer] {
	return orm.GenericSet[Answer](db, q, "answer_set").QuerySet()
}

// answerTexts returns the texts of the answers of q in their order.
func answerTexts(t *testing.T, db *orm.DB, q *Question) []string {
	t.Helper()
	answers := allAnswers(t, answerSet(db, q))
	texts := make([]string, len(answers))
	for i, a := range answers {
		texts[i] = a.Text
	}
	return texts
}

// allAnswers returns the answers of qs.
func allAnswers(t *testing.T, qs *orm.QuerySet[Answer]) []Answer {
	t.Helper()
	answers, err := qs.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return answers
}

// answerPKs returns the primary keys of answers as GetOrder returns them.
func answerPKs(answers []Answer) []any {
	out := make([]any, len(answers))
	for i, a := range answers {
		out[i] = a.ID
	}
	return out
}

// answerOrder returns the primary keys of the answers of q in their order,
// Django's q.get_answer_order().
func answerOrder(t *testing.T, db *orm.DB, q *Question) []any {
	t.Helper()
	ids, err := orm.GetOrder[Answer](db, q).Flat(context.Background())
	if err != nil {
		t.Fatalf("get_answer_order: %v", err)
	}
	return ids
}

// setAnswerOrder gives the answers of q the order of ids, Django's
// q.set_answer_order(ids).
func setAnswerOrder(t *testing.T, db *orm.DB, q *Question, ids []any) {
	t.Helper()
	if err := orm.SetOrder[Answer](context.Background(), db, q, ids); err != nil {
		t.Fatalf("set_answer_order: %v", err)
	}
}

// questionOf returns the question of a, Django's a.question.
func questionOf(t *testing.T, db *orm.DB, a *Answer) *Question {
	t.Helper()
	q, ok := getObject(t, db, a, "question").(*Question)
	if !ok {
		t.Fatalf("question of answer %d is not a *Question", a.ID)
	}
	return q
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_default_to_insertion_order
func TestOrderWithRespectToGFKDefaultToInsertionOrder(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		q1 := gfkOrderSetUp(t, db)
		djangotest.AssertEqual(t, answerTexts(t, db, q1), []string{"John", "Paul", "George", "Ringo"})
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_previous_and_next_in_order
func TestOrderWithRespectToGFKPreviousAndNextInOrder(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q1 := gfkOrderSetUp(t, db)
		answers := allAnswers(t, answerSet(db, q1))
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

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_item_ordering
func TestOrderWithRespectToGFKItemOrdering(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		q1 := gfkOrderSetUp(t, db)
		answers := allAnswers(t, answerSet(db, q1))
		a1 := answers[1]
		idList := answerPKs(answers)
		djangotest.AssertSequenceEqual(t, answerOrder(t, db, questionOf(t, db, &a1)), idList)

		// It doesn't matter which answer we use to check the order, it will
		// always be the same.
		a2 := createAnswer(t, db, q1, "Number five")
		djangotest.AssertSequenceEqual(t,
			answerOrder(t, db, questionOf(t, db, &a1)), answerOrder(t, db, questionOf(t, db, a2)))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_set_order_unrelated_object
func TestOrderWithRespectToGFKSetOrderUnrelatedObject(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		q1 := gfkOrderSetUp(t, db)
		q := mustCreate(t, db, &Question{Text: "other"})
		a := createAnswer(t, db, q, "Number five")
		setAnswerOrder(t, db, q1, append(answerPKs(allAnswers(t, answerSet(db, q1))), a.ID))
		got, err := orm.Query[Answer](db).Get(ctx, "pk", a.ID)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.Order, orm.OrderWrt(0))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_change_ordering
func TestOrderWithRespectToGFKChangeOrdering(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		q1 := gfkOrderSetUp(t, db)
		a := createAnswer(t, db, q1, "Number five")

		// Swap the last two items in the order list.
		idList := answerPKs(allAnswers(t, answerSet(db, q1)))
		x := idList[len(idList)-1]
		idList = slices.Insert(idList[:len(idList)-1], len(idList)-2, x)

		question := questionOf(t, db, a)
		// By default, the ordering is different from the swapped version.
		if slices.Equal(answerOrder(t, db, question), idList) {
			t.Fatalf("get_answer_order() = %v, want a different order", idList)
		}

		// Change the ordering to the swapped version, which changes the
		// ordering of the queryset.
		setAnswerOrder(t, db, question, idList)
		djangotest.AssertEqual(t, answerTexts(t, db, q1),
			[]string{"John", "Paul", "George", "Number five", "Ringo"})
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_recursive_ordering
func TestOrderWithRespectToGFKRecursiveOrdering(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		p1 := createPost(t, db, "1", nil)
		p2 := createPost(t, db, "2", nil)
		p11 := createPost(t, db, "1.1", p1)
		p12 := createPost(t, db, "1.2", p1)
		createPost(t, db, "2.1", p2)
		p13 := createPost(t, db, "1.3", p1)
		ids, err := orm.GetOrder[Post](db, p1).Flat(context.Background())
		if err != nil {
			t.Fatalf("get_post_order: %v", err)
		}
		djangotest.AssertSequenceEqual(t, ids, []any{p11.ID, p12.ID, p13.ID})
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_delete_and_insert
func TestOrderWithRespectToGFKDeleteAndInsert(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		gfkOrderSetUp(t, db)
		q1 := mustCreate(t, db, &Question{Text: "What is your favorite color?"})
		q2 := mustCreate(t, db, &Question{Text: "What color is it?"})
		a1 := createAnswer(t, db, q1, "Blue")
		a2 := createAnswer(t, db, q1, "Red")
		a3 := createAnswer(t, db, q1, "Green")
		a4 := createAnswer(t, db, q1, "Yellow")
		ids := func() []int64 {
			answers := allAnswers(t, answerSet(db, q1))
			out := make([]int64, len(answers))
			for i, a := range answers {
				out[i] = a.ID
			}
			return out
		}
		djangotest.AssertSequenceEqual(t, ids(), []int64{a1.ID, a2.ID, a3.ID, a4.ID})
		setObject(t, db, a3, "question", q2)
		if err := orm.Query[Answer](db).Save(ctx, a3); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[Answer](db).Filter("pk", a1.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		newAnswer := createAnswer(t, db, q1, "Black")
		djangotest.AssertSequenceEqual(t, ids(), []int64{a2.ID, a4.ID, newAnswer.ID})
	})
}

// gfkWriteToOtherRouter sends every write to the database "other", Django's
// WriteToOtherRouter of test_database_routing.
type gfkWriteToOtherRouter struct{}

// DBForWrite returns "other".
func (gfkWriteToOtherRouter) DBForWrite(*orm.Model, orm.Hints) string { return "other" }

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_database_routing
//
// Go: the update matches the content type by its natural key, so it runs no
// query on "default" without the content type cache.
func TestOrderWithRespectToGFKDatabaseRouting(t *testing.T) {
	models := gfkOrderModels()
	otherModels := slices.Concat(models, []any{djangotest.Alias("other")})
	run := func(t *testing.T, db, other *orm.DB) {
		q1 := gfkOrderSetUp(t, db)
		r, err := orm.NewConnectionRouter(gfkWriteToOtherRouter{})
		if err != nil {
			t.Fatal(err)
		}
		def := orm.NewDB(db.SQL(), db.Dialect(), db.Registry(), orm.WithRouter(r))
		oth := orm.NewDB(other.SQL(), other.Dialect(), db.Registry(), orm.WithAlias("other"), orm.WithRouter(r))
		routed := def.Routing(oth)
		djangotest.AssertNumQueries(t, routed.Using("default"), 0, func() {
			djangotest.AssertNumQueries(t, routed.Using("other"), 1, func() {
				setAnswerOrder(t, routed, q1, []any{3, 1, 2, 4})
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

// bulkCreateAnswers creates answers with BulkCreate and returns them.
func bulkCreateAnswers(t *testing.T, db *orm.DB, answers ...*Answer) []*Answer {
	t.Helper()
	if err := orm.Query[Answer](db).BulkCreate(context.Background(), answers); err != nil {
		t.Fatalf("bulk_create: %v", err)
	}
	return answers
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_with_empty_parent
func TestOrderWithRespectToGFKBulkCreateWithEmptyParent(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		question := mustCreate(t, db, &Question{Text: "Test Question"})
		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, question, "Answer 0", 0),
			newAnswer(t, db, question, "Answer 1", 0),
			newAnswer(t, db, question, "Answer 2", 0))
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(2))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_with_existing_children
func TestOrderWithRespectToGFKBulkCreateWithExistingChildren(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		question := mustCreate(t, db, &Question{Text: "Test Question"})
		createAnswer(t, db, question, "Existing 0")
		createAnswer(t, db, question, "Existing 1")
		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, question, "New Answer 0", 0),
			newAnswer(t, db, question, "New Answer 1", 0))
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(2))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(3))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_multiple_parents
func TestOrderWithRespectToGFKBulkCreateMultipleParents(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		question0 := mustCreate(t, db, &Question{Text: "Question 0"})
		question1 := mustCreate(t, db, &Question{Text: "Question 1"})
		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, question0, "Q0 Answer 0", 0),
			newAnswer(t, db, question1, "Q1 Answer 0", 0),
			newAnswer(t, db, question0, "Q0 Answer 1", 0),
			newAnswer(t, db, question1, "Q1 Answer 1", 0))
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[3].Order, orm.OrderWrt(1))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_mixed_scenario
func TestOrderWithRespectToGFKBulkCreateMixedScenario(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		question0 := mustCreate(t, db, &Question{Text: "Question 0"})
		question1 := mustCreate(t, db, &Question{Text: "Question 1"})
		createAnswer(t, db, question1, "Q1 Existing 0")
		createAnswer(t, db, question1, "Q1 Existing 1")
		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, question0, "Q0 New 0", 0),
			newAnswer(t, db, question1, "Q1 New 0", 0),
			newAnswer(t, db, question0, "Q0 New 1", 0))
		djangotest.AssertEqual(t, created[0].Order, orm.OrderWrt(0))
		djangotest.AssertEqual(t, created[2].Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, created[1].Order, orm.OrderWrt(2))
	})
}

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_respects_mixed_manual_order
//
// Go: an Order of zero is unset, as Django's None, so BulkCreate assigns it.
func TestOrderWithRespectToGFKBulkCreateRespectsMixedManualOrder(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		questionA := mustCreate(t, db, &Question{Text: "Question A"})
		questionB := mustCreate(t, db, &Question{Text: "Question B"})

		// Existing answers to push initial _order forward.
		createAnswer(t, db, questionA, "Q-A Existing 0")
		createAnswer(t, db, questionB, "Q-B Existing 0")
		createAnswer(t, db, questionB, "Q-B Existing 1")

		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, questionA, "Q-A Manual 4", 4),
			newAnswer(t, db, questionB, "Q-B Auto 2", 0),
			newAnswer(t, db, questionA, "Q-A Auto", 0),
			newAnswer(t, db, questionB, "Q-B Manual 10", 10),
			newAnswer(t, db, questionA, "Q-A Manual 7", 7),
			newAnswer(t, db, questionB, "Q-B Auto 3", 0))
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

// Ported from Django: tests/contenttypes_tests/test_order_with_respect_to.py::OrderWithRespectToGFKTests.test_bulk_create_allows_duplicate_order_values
func TestOrderWithRespectToGFKBulkCreateAllowsDuplicateOrderValues(t *testing.T) {
	djangotest.EachDB(t, gfkOrderModels(), func(t *testing.T, db *orm.DB) {
		gfkOrderSetUp(t, db)
		question := mustCreate(t, db, &Question{Text: "Duplicated Test"})

		// Existing answer to set initial _order=0.
		createAnswer(t, db, question, "Existing Answer")
		created := bulkCreateAnswers(t, db,
			newAnswer(t, db, question, "Manual Order 1", 1),
			newAnswer(t, db, question, "Auto Order 1", 0),
			newAnswer(t, db, question, "Auto Order 2", 0),
			newAnswer(t, db, question, "Manual Order 1 Duplicate", 1))
		manual1, auto1, auto2, manual2 := created[0], created[1], created[2], created[3]

		// Manual values are as assigned, even if duplicated.
		djangotest.AssertEqual(t, manual1.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, manual2.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, auto1.Order, orm.OrderWrt(1))
		djangotest.AssertEqual(t, auto2.Order, orm.OrderWrt(2))
	})
}
