package m2mthroughregress_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// multiTableData holds the objects of MultiTableTests.setUpTestData.
type multiTableData struct {
	alice, bob, chris, dan *Person
	teamAlpha              *Group
	event                  *Event
}

// setUpMultiTable creates an event with two individual competitors and a
// competing team, through models that are children of Competitor.
func setUpMultiTable(t *testing.T, db *orm.DB) multiTableData {
	t.Helper()
	d := multiTableData{
		alice:     create(t, db, &Person{Name: "Alice"}),
		bob:       create(t, db, &Person{Name: "Bob"}),
		chris:     create(t, db, &Person{Name: "Chris"}),
		dan:       create(t, db, &Person{Name: "Dan"}),
		teamAlpha: create(t, db, &Group{Name: "Alpha"}),
	}
	create(t, db, &Membership{Person: fkTo(d.alice), Group: fkTo(d.teamAlpha), Price: 100})
	create(t, db, &Membership{Person: fkTo(d.bob), Group: fkTo(d.teamAlpha), Price: 100})
	d.event = create(t, db, &Event{Name: "Exposition Match"})
	create(t, db, &IndividualCompetitor{Competitor: Competitor{Event: fkTo(d.event)}, Person: fkTo(d.chris)})
	create(t, db, &IndividualCompetitor{Competitor: Competitor{Event: fkTo(d.event)}, Person: fkTo(d.dan)})
	create(t, db, &CompetingTeam{Competitor: Competitor{Event: fkTo(d.event)}, Team: fkTo(d.teamAlpha)})
	return d
}

// eventNames returns the names of events.
func eventNames(events []Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.Name
	}
	return out
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_query
func TestM2MThroughRegressMultiTableQuery(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpMultiTable(t, db)
		got := all(t, orm.Many[Group](db, d.event, "teams").QuerySet())
		djangotest.AssertSequenceEqual(t, sortedLabels(got), []string{"Alpha"})
	})
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_reverse_query
func TestM2MThroughRegressMultiTableReverseQuery(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpMultiTable(t, db)
		got := all(t, orm.Many[Event](db, d.chris, "event_set").QuerySet())
		djangotest.AssertSequenceEqual(t, eventNames(got), []string{"Exposition Match"})
	})
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_query_proxied
func TestM2MThroughRegressMultiTableQueryProxied(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpMultiTable(t, db)
		got := all(t, orm.Many[Person](db, d.event, "special_people").QuerySet())
		djangotest.AssertSequenceEqual(t, sortedLabels(got), []string{"Chris", "Dan"})
	})
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_reverse_query_proxied
func TestM2MThroughRegressMultiTableReverseQueryProxied(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		d := setUpMultiTable(t, db)
		got := all(t, orm.Many[Event](db, d.chris, "special_event_set").QuerySet())
		djangotest.AssertSequenceEqual(t, eventNames(got), []string{"Exposition Match"})
	})
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_prefetch_proxied
func TestM2MThroughRegressMultiTablePrefetchProxied(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUpMultiTable(t, db)
		qs := orm.Query[Event](db).Filter("name", "Exposition Match").PrefetchRelated("special_people")
		djangotest.AssertNumQueries(t, db, 2, func() {
			events := all(t, qs)
			djangotest.AssertSequenceEqual(t, eventNames(events), []string{"Exposition Match"})
			people := all(t, orm.Many[Person](db, &events[0], "special_people").QuerySet())
			djangotest.AssertSequenceEqual(t, sortedLabels(people), []string{"Chris", "Dan"})
		})
	})
}

// Ported from Django: tests/m2m_through_regress/test_multitable.py::MultiTableTests.test_m2m_prefetch_reverse_proxied
func TestM2MThroughRegressMultiTablePrefetchReverseProxied(t *testing.T) {
	djangotest.EachDB(t, models(), func(t *testing.T, db *orm.DB) {
		setUpMultiTable(t, db)
		qs := orm.Query[Person](db).Filter("name", "Dan").PrefetchRelated("special_event_set")
		djangotest.AssertNumQueries(t, db, 2, func() {
			people := all(t, qs)
			djangotest.AssertSequenceEqual(t, labels(people), []string{"Dan"})
			events := all(t, orm.Many[Event](db, &people[0], "special_event_set").QuerySet())
			djangotest.AssertSequenceEqual(t, eventNames(events), []string{"Exposition Match"})
		})
	})
}
