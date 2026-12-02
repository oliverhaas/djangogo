package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// rlkUser is tests/reverse_lookup/models.py::User.
type rlkUser struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// rlkPoll is tests/reverse_lookup/models.py::Poll.
type rlkPoll struct {
	ID       int64
	Question string          `orm:"max_length=200"`
	Creator  orm.FK[rlkUser] `orm:"on_delete=cascade"`
}

// rlkChoice is tests/reverse_lookup/models.py::Choice: two foreign keys to
// rlkPoll with related names.
type rlkChoice struct {
	ID          int64
	Name        string          `orm:"max_length=100"`
	Poll        orm.FK[rlkPoll] `orm:"on_delete=cascade;related_name=poll_choice"`
	RelatedPoll orm.FK[rlkPoll] `orm:"on_delete=cascade;related_name=related_choice"`
}

// rlkSetUp registers the reverse_lookup models and creates the rows of
// ReverseLookupTests.setUpTestData.
func rlkSetUp(t *testing.T, fn func(t *testing.T, db *orm.DB)) {
	t.Helper()
	models := []any{djangotest.App("reverse_lookup", &rlkUser{}, &rlkPoll{}, &rlkChoice{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		john := create(t, db, &rlkUser{Name: "John Doe"})
		jim := create(t, db, &rlkUser{Name: "Jim Bo"})
		firstPoll := create(t, db, &rlkPoll{Question: "What's the first question?", Creator: fkOf(john)})
		secondPoll := create(t, db, &rlkPoll{Question: "What's the second question?", Creator: fkOf(jim)})
		create(t, db, &rlkChoice{Poll: fkOf(firstPoll), RelatedPoll: fkOf(secondPoll), Name: "This is the answer."})
		fn(t, db)
	})
}

// Go: the reverse query name of a relation without a related name is the
// model name, rlkpoll for the Go type rlkPoll.
//
// Ported from Django: tests/reverse_lookup/tests.py::ReverseLookupTests.test_reverse_by_field
func TestReverseByField(t *testing.T) {
	rlkSetUp(t, func(t *testing.T, db *orm.DB) {
		u1 := mustGet(t, orm.Query[rlkUser](db), "rlkpoll__question__exact", "What's the first question?")
		djangotest.AssertEqual(t, u1.Name, "John Doe")
		u2 := mustGet(t, orm.Query[rlkUser](db), "rlkpoll__question__exact", "What's the second question?")
		djangotest.AssertEqual(t, u2.Name, "Jim Bo")
	})
}

// Ported from Django: tests/reverse_lookup/tests.py::ReverseLookupTests.test_reverse_by_related_name
func TestReverseByRelatedName(t *testing.T) {
	rlkSetUp(t, func(t *testing.T, db *orm.DB) {
		p1 := mustGet(t, orm.Query[rlkPoll](db), "poll_choice__name__exact", "This is the answer.")
		djangotest.AssertEqual(t, p1.Question, "What's the first question?")
		p2 := mustGet(t, orm.Query[rlkPoll](db), "related_choice__name__exact", "This is the answer.")
		djangotest.AssertEqual(t, p2.Question, "What's the second question?")
	})
}

// Ported from Django: tests/reverse_lookup/tests.py::ReverseLookupTests.test_reverse_field_name_disallowed
func TestReverseFieldNameDisallowed(t *testing.T) {
	rlkSetUp(t, func(t *testing.T, db *orm.DB) {
		_, err := orm.Query[rlkPoll](db).Get(context.Background(), "choice__name__exact", "This is the answer")
		assertFieldError(t, err, "annot resolve keyword 'choice' into field. Choices are: "+
			"creator, creator_id, id, poll_choice, question, related_choice")
	})
}
