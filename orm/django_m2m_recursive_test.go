package orm_test

import (
	"context"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// m2mrecPerson is tests/m2m_recursive/models.py::Person: a symmetrical
// relation to itself, a symmetrical one through Colleague and a
// non-symmetrical one with a related name.
type m2mrecPerson struct {
	ID         int64
	Name       string `orm:"max_length=20"`
	Friends    orm.M2M[m2mrecPerson]
	Colleagues orm.M2M[m2mrecPerson] `orm:"symmetrical=true;through=m2mrecColleague"`
	Idols      orm.M2M[m2mrecPerson] `orm:"symmetrical=false;related_name=stalkers"`
}

// String returns the name, as Django's Person.__str__.
func (p m2mrecPerson) String() string { return p.Name }

// m2mrecColleague is tests/m2m_recursive/models.py::Colleague.
type m2mrecColleague struct {
	ID        int64
	First     orm.FK[m2mrecPerson] `orm:"on_delete=cascade"`
	Second    orm.FK[m2mrecPerson] `orm:"on_delete=cascade;related_name=+"`
	FirstMeet orm.Date             `orm:"type=date"`
}

// m2mrecModels returns the model list for the m2m_recursive test app.
func m2mrecModels() []any {
	return []any{djangotest.App("m2m_recursive", &m2mrecPerson{}, &m2mrecColleague{})}
}

// m2mrecPeople holds Anne, Bill, Chuck and David of setUpTestData.
type m2mrecPeople struct {
	a, b, c, d *m2mrecPerson
}

// m2mrecCreate creates Anne, Bill, Chuck and David.
func m2mrecCreate(t *testing.T, db *orm.DB) m2mrecPeople {
	t.Helper()
	return m2mrecPeople{
		a: create(t, db, &m2mrecPerson{Name: "Anne"}),
		b: create(t, db, &m2mrecPerson{Name: "Bill"}),
		c: create(t, db, &m2mrecPerson{Name: "Chuck"}),
		d: create(t, db, &m2mrecPerson{Name: "David"}),
	}
}

// m2mrecSetUp is RecursiveM2MTests.setUpTestData: Anne befriends Bill and
// Chuck, and David befriends Anne and Chuck.
func m2mrecSetUp(t *testing.T, db *orm.DB) m2mrecPeople {
	t.Helper()
	ctx := context.Background()
	p := m2mrecCreate(t, db)
	if err := orm.Many[m2mrecPerson](db, p.a, "friends").Add(ctx, p.b, p.c); err != nil {
		t.Fatalf("a.friends.add: %v", err)
	}
	// Add m2m for Anne and Chuck in reverse direction.
	if err := orm.Many[m2mrecPerson](db, p.d, "friends").Add(ctx, p.a, p.c); err != nil {
		t.Fatalf("d.friends.add: %v", err)
	}
	return p
}

// m2mrecMeet returns the through_defaults of a first meeting on the given day.
func m2mrecMeet(year int, month time.Month, day int) orm.ManyOption {
	return orm.ThroughDefaults(orm.Defaults{"first_meet": orm.NewDate(year, month, day)})
}

// m2mrecSetUpColleagues is RecursiveSymmetricalM2MThroughTests.setUpTestData:
// Anne works with Bill and Chuck, and David with Anne and Chuck.
func m2mrecSetUpColleagues(t *testing.T, db *orm.DB) m2mrecPeople {
	t.Helper()
	ctx := context.Background()
	p := m2mrecCreate(t, db)
	if err := orm.Many[m2mrecPerson](db, p.a, "colleagues").AddWith(ctx, []*m2mrecPerson{p.b, p.c},
		m2mrecMeet(2013, time.January, 5)); err != nil {
		t.Fatalf("a.colleagues.add: %v", err)
	}
	// Add m2m for Anne and Chuck in reverse direction.
	if err := orm.Many[m2mrecPerson](db, p.d, "colleagues").AddWith(ctx, []*m2mrecPerson{p.a, p.c},
		m2mrecMeet(2015, time.June, 15)); err != nil {
		t.Fatalf("d.colleagues.add: %v", err)
	}
	return p
}

// m2mrecNames returns the names of the people of the relation name of p.
func m2mrecNames(t *testing.T, db *orm.DB, p *m2mrecPerson, name string, ordering ...any) []string {
	t.Helper()
	qs := orm.Many[m2mrecPerson](db, p, name).QuerySet()
	if len(ordering) > 0 {
		qs = qs.OrderBy(ordering...)
	}
	got, err := qs.All(context.Background())
	if err != nil {
		t.Fatalf("%s.%s: %v", p.Name, name, err)
	}
	out := make([]string, len(got))
	for i, g := range got {
		out[i] = g.Name
	}
	return out
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_all
func TestRecursiveM2MAll(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		for _, tc := range []struct {
			person  *m2mrecPerson
			friends []string
		}{
			{p.a, []string{"Bill", "Chuck", "David"}},
			{p.b, []string{"Anne"}},
			{p.c, []string{"Anne", "David"}},
			{p.d, []string{"Anne", "Chuck"}},
		} {
			t.Run(tc.person.Name, func(t *testing.T) {
				djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, tc.person, "friends"), tc.friends)
			})
		}
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_reverse_add
func TestRecursiveM2MReverseAdd(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		// Add m2m for Anne in reverse direction.
		if err := orm.Many[m2mrecPerson](db, p.b, "friends").Add(context.Background(), p.a); err != nil {
			t.Fatalf("b.friends.add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "friends"), []string{"Bill", "Chuck", "David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.b, "friends"), []string{"Anne"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_remove
func TestRecursiveM2MRemove(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		if err := orm.Many[m2mrecPerson](db, p.b, "friends").Remove(context.Background(), p.a); err != nil {
			t.Fatalf("b.friends.remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "friends"), []string{"Chuck", "David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.b, "friends"), []string{})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_clear
func TestRecursiveM2MClear(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		// Clear m2m for Anne.
		if err := orm.Many[m2mrecPerson](db, p.a, "friends").Clear(context.Background()); err != nil {
			t.Fatalf("a.friends.clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "friends"), []string{})
		// Reverse m2m relationships should be removed.
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.c, "friends"), []string{"David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.d, "friends"), []string{"Chuck"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_add_via_related_name
func TestRecursiveM2MAddViaRelatedName(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		// Add m2m with custom related name for Anne in reverse direction.
		if err := orm.Many[m2mrecPerson](db, p.d, "stalkers").Add(context.Background(), p.a); err != nil {
			t.Fatalf("d.stalkers.add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "idols"), []string{"David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "stalkers"), []string{})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_add_in_both_directions
func TestRecursiveM2MAddInBothDirections(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		ctx := context.Background()
		// Adding the same relation twice results in a single relation.
		if err := orm.Many[m2mrecPerson](db, p.a, "idols").Add(ctx, p.d); err != nil {
			t.Fatalf("a.idols.add: %v", err)
		}
		if err := orm.Many[m2mrecPerson](db, p.d, "stalkers").Add(ctx, p.a); err != nil {
			t.Fatalf("d.stalkers.add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "idols"), []string{"David"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveM2MTests.test_recursive_m2m_related_to_self
func TestRecursiveM2MRelatedToSelf(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUp(t, db)
		if err := orm.Many[m2mrecPerson](db, p.a, "idols").Add(context.Background(), p.a); err != nil {
			t.Fatalf("a.idols.add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "idols"), []string{"Anne"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "stalkers"), []string{"Anne"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveSymmetricalM2MThroughTests.test_recursive_m2m_all
func TestRecursiveSymmetricalM2MThroughAll(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUpColleagues(t, db)
		for _, tc := range []struct {
			person     *m2mrecPerson
			colleagues []string
		}{
			{p.a, []string{"Bill", "Chuck", "David"}},
			{p.b, []string{"Anne"}},
			{p.c, []string{"Anne", "David"}},
			{p.d, []string{"Anne", "Chuck"}},
		} {
			t.Run(tc.person.Name, func(t *testing.T) {
				djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, tc.person, "colleagues"), tc.colleagues)
			})
		}
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveSymmetricalM2MThroughTests.test_recursive_m2m_reverse_add
func TestRecursiveSymmetricalM2MThroughReverseAdd(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUpColleagues(t, db)
		// Add m2m for Anne in reverse direction.
		if err := orm.Many[m2mrecPerson](db, p.b, "colleagues").AddWith(context.Background(), []*m2mrecPerson{p.a},
			m2mrecMeet(2013, time.January, 5)); err != nil {
			t.Fatalf("b.colleagues.add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "colleagues"), []string{"Bill", "Chuck", "David"},
			djangotest.Unordered())
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.b, "colleagues"), []string{"Anne"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveSymmetricalM2MThroughTests.test_recursive_m2m_remove
func TestRecursiveSymmetricalM2MThroughRemove(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUpColleagues(t, db)
		if err := orm.Many[m2mrecPerson](db, p.b, "colleagues").Remove(context.Background(), p.a); err != nil {
			t.Fatalf("b.colleagues.remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "colleagues"), []string{"Chuck", "David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.b, "colleagues"), []string{})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveSymmetricalM2MThroughTests.test_recursive_m2m_clear
func TestRecursiveSymmetricalM2MThroughClear(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUpColleagues(t, db)
		// Clear m2m for Anne.
		if err := orm.Many[m2mrecPerson](db, p.a, "colleagues").Clear(context.Background()); err != nil {
			t.Fatalf("a.colleagues.clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "friends"), []string{})
		// Reverse m2m relationships is removed.
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.c, "colleagues"), []string{"David"})
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.d, "colleagues"), []string{"Chuck"})
	})
}

// Ported from Django: tests/m2m_recursive/tests.py::RecursiveSymmetricalM2MThroughTests.test_recursive_m2m_set
func TestRecursiveSymmetricalM2MThroughSet(t *testing.T) {
	djangotest.EachDB(t, m2mrecModels(), func(t *testing.T, db *orm.DB) {
		p := m2mrecSetUpColleagues(t, db)
		// Set new relationships for Chuck.
		if err := orm.Many[m2mrecPerson](db, p.c, "colleagues").Set(context.Background(), []*m2mrecPerson{p.b, p.d},
			m2mrecMeet(2013, time.January, 5)); err != nil {
			t.Fatalf("c.colleagues.set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.c, "colleagues", "name"), []string{"Bill", "David"})
		// Reverse m2m relationships is removed.
		djangotest.AssertSequenceEqual(t, m2mrecNames(t, db, p.a, "colleagues", "name"), []string{"Bill", "David"})
	})
}
