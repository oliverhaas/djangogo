package orm_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/m2m_through/models.py.

type m2mtPerson struct {
	ID   int64
	Name string `orm:"max_length=128"`
}

// Meta sets default name ordering as in Django's m2m_through.Person.
func (m2mtPerson) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

type m2mtGroup struct {
	ID                int64
	Name              string              `orm:"max_length=128"`
	Members           orm.M2M[m2mtPerson] `orm:"through=m2mtMembership"`
	CustomMembers     orm.M2M[m2mtPerson] `orm:"through=m2mtCustomMembership;related_name=custom"`
	NoDefaultsNoNulls orm.M2M[m2mtPerson] `orm:"through=m2mtNoDefaultsOrNulls;related_name=testnodefaultsnonulls"`
}

// Meta sets default name ordering as in Django's m2m_through.Group.
func (m2mtGroup) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

type m2mtMembership struct {
	ID           int64
	Person       orm.FK[m2mtPerson] `orm:"on_delete=cascade"`
	Group        orm.FK[m2mtGroup]  `orm:"on_delete=cascade"`
	DateJoined   time.Time
	InviteReason string `orm:"max_length=64;null"`
}

// Meta sets default ordering as in Django's m2m_through.Membership and
// gives date_joined its default=datetime.now.
func (m2mtMembership) Meta() orm.Meta {
	return orm.Meta{
		Ordering: []string{"date_joined", "invite_reason", "group"},
		DefaultFunc: map[string]orm.ValueFunc{
			"date_joined": func(context.Context) (any, error) { return time.Now(), nil },
		},
	}
}

type m2mtCustomMembership struct {
	ID         int64
	Person     orm.FK[m2mtPerson]     `orm:"on_delete=cascade;column=custom_person_column;related_name=custom_person_related_name"`
	Group      orm.FK[m2mtGroup]      `orm:"on_delete=cascade"`
	WeirdFK    orm.FK[m2mtMembership] `orm:"null;on_delete=set_null"`
	DateJoined time.Time              `orm:"auto_now_add"`
}

// Meta sets custom table and ordering as in Django's m2m_through.CustomMembership.
func (m2mtCustomMembership) Meta() orm.Meta {
	return orm.Meta{Table: "test_m2mt_table", Ordering: []string{"date_joined"}}
}

type m2mtNoDefaultsOrNulls struct {
	ID              int64
	Person          orm.FK[m2mtPerson] `orm:"on_delete=cascade"`
	Group           orm.FK[m2mtGroup]  `orm:"on_delete=cascade"`
	NoDefaultNoNull int64
}

type m2mtPersonSelfRef struct {
	ID         int64
	Name       string                     `orm:"max_length=5"`
	Friends    orm.M2M[m2mtPersonSelfRef] `orm:"through=m2mtFriendship;symmetrical=false"`
	SymFriends orm.M2M[m2mtPersonSelfRef] `orm:"through=m2mtSymmetricalFriendship;symmetrical=true"`
}

type m2mtFriendship struct {
	ID           int64
	First        orm.FK[m2mtPersonSelfRef] `orm:"on_delete=cascade;related_name=rel_from_set"`
	Second       orm.FK[m2mtPersonSelfRef] `orm:"on_delete=cascade;related_name=rel_to_set"`
	DateFriended time.Time                 `orm:"auto_now_add"`
}

type m2mtSymmetricalFriendship struct {
	ID           int64
	First        orm.FK[m2mtPersonSelfRef] `orm:"on_delete=cascade"`
	Second       orm.FK[m2mtPersonSelfRef] `orm:"on_delete=cascade;related_name=+"`
	DateFriended orm.Date                  `orm:"type=date"`
}

type m2mtEvent struct {
	ID       int64
	Title    string              `orm:"max_length=50"`
	Invitees orm.M2M[m2mtPerson] `orm:"through=m2mtInvitation;through_fields=event,invitee;related_name=events_invited"`
}

type m2mtInvitation struct {
	ID      int64
	Event   orm.FK[m2mtEvent]  `orm:"on_delete=cascade;related_name=invitations"`
	Inviter orm.FK[m2mtPerson] `orm:"on_delete=cascade;related_name=invitations_sent"`
	Invitee orm.FK[m2mtPerson] `orm:"on_delete=cascade;related_name=invitations"`
}

type m2mtEmployee struct {
	ID           int64
	Name         string                `orm:"max_length=5"`
	Subordinates orm.M2M[m2mtEmployee] `orm:"through=m2mtRelationship;through_fields=source,target;symmetrical=false"`
}

// Meta sets pk ordering as in Django's m2m_through.Employee.
func (m2mtEmployee) Meta() orm.Meta { return orm.Meta{Ordering: []string{"pk"}} }

type m2mtRelationship struct {
	ID      int64
	Another orm.FK[m2mtEmployee] `orm:"null;on_delete=set_null;related_name=rel_another_set"`
	Target  orm.FK[m2mtEmployee] `orm:"on_delete=cascade;related_name=rel_target_set"`
	Source  orm.FK[m2mtEmployee] `orm:"on_delete=cascade;related_name=rel_source_set"`
}

// m2mtIngredient is tests/m2m_through/models.py::Ingredient.
type m2mtIngredient struct {
	ID    int64
	Iname string `orm:"max_length=20;unique"`
}

// Meta orders ingredients by iname as in Django's Ingredient.
func (m2mtIngredient) Meta() orm.Meta { return orm.Meta{Ordering: []string{"iname"}} }

// m2mtRecipe is tests/m2m_through/models.py::Recipe.
type m2mtRecipe struct {
	ID          int64
	Rname       string                  `orm:"max_length=20;unique"`
	Ingredients orm.M2M[m2mtIngredient] `orm:"through=m2mtRecipeIngredient;related_name=recipes"`
}

// Meta orders recipes by rname as in Django's Recipe.
func (m2mtRecipe) Meta() orm.Meta { return orm.Meta{Ordering: []string{"rname"}} }

// m2mtRecipeIngredient is tests/m2m_through/models.py::RecipeIngredient,
// whose foreign keys point at iname and rname.
type m2mtRecipeIngredient struct {
	ID         int64
	Ingredient orm.FK[m2mtIngredient] `orm:"on_delete=cascade;to_field=iname"`
	Recipe     orm.FK[m2mtRecipe]     `orm:"on_delete=cascade;to_field=rname"`
}

// m2mtModels returns the model list for the m2m_through test app.
func m2mtModels() []any {
	return []any{djangotest.App("m2m_through",
		&m2mtPerson{}, &m2mtGroup{}, &m2mtMembership{}, &m2mtCustomMembership{},
		&m2mtNoDefaultsOrNulls{}, &m2mtPersonSelfRef{}, &m2mtFriendship{},
		&m2mtSymmetricalFriendship{}, &m2mtEvent{}, &m2mtInvitation{},
		&m2mtEmployee{}, &m2mtRelationship{}, &m2mtIngredient{}, &m2mtRecipe{},
		&m2mtRecipeIngredient{},
	)}
}

// m2mtFixture holds the base people and groups for M2mThroughTests.
type m2mtFixture struct {
	bob, jim, jane *m2mtPerson
	rock, roll     *m2mtGroup
}

// m2mtSetUp creates the base people and groups.
func m2mtSetUp(t *testing.T, db *orm.DB) m2mtFixture {
	t.Helper()
	return m2mtFixture{
		bob:  create(t, db, &m2mtPerson{Name: "Bob"}),
		jim:  create(t, db, &m2mtPerson{Name: "Jim"}),
		jane: create(t, db, &m2mtPerson{Name: "Jane"}),
		rock: create(t, db, &m2mtGroup{Name: "Rock"}),
		roll: create(t, db, &m2mtGroup{Name: "Roll"}),
	}
}

// personNames extracts Name values from m2mtPerson slices.
func personNames(ps []m2mtPerson) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return out
}

// groupNames extracts Name values from m2mtGroup slices.
func groupNames(gs []m2mtGroup) []string {
	out := make([]string, len(gs))
	for i, g := range gs {
		out[i] = g.Name
	}
	return out
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_retrieve_intermediate_items
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_retrieve_reverse_intermediate_items
func TestM2MThroughRetrieveItems(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.roll.ID)})

		members, err := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		if err != nil {
			t.Fatalf("rock.members: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Jane", "Jim"})

		groups, err := orm.Many[m2mtGroup](db, f.jim, "m2mtgroup_set").All(ctx)
		if err != nil {
			t.Fatalf("jim.m2mtgroup_set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, groupNames(groups), []string{"Rock", "Roll"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_add_on_m2m_with_intermediate_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_add_on_m2m_with_intermediate_model_callable_through_default
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_add_on_m2m_with_intermediate_model_value_required
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_add_on_m2m_with_intermediate_model_value_required_fails
func TestM2MThroughAddAndDefaults(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		// Add with through_defaults.
		if err := orm.Many[m2mtPerson](db, f.rock, "members").AddWith(ctx, []*m2mtPerson{f.bob},
			orm.ThroughDefaults(orm.Defaults{"invite_reason": "He is good."}),
		); err != nil {
			t.Fatalf("AddWith: %v", err)
		}
		members, err := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		if err != nil {
			t.Fatalf("members: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Bob"})

		ms, err := orm.Related[m2mtMembership](db, f.rock, "m2mtmembership_set").Get(ctx)
		if err != nil {
			t.Fatalf("membership get: %v", err)
		}
		djangotest.AssertEqual(t, ms.InviteReason, "He is good.")

		// Callable through_default is evaluated once per AddWith call.
		calls := 0
		reasonFn := func() any {
			calls++
			return "Reason #" + string(rune('0'+calls))
		}
		if err := orm.Many[m2mtPerson](db, f.roll, "members").AddWith(ctx, []*m2mtPerson{f.bob, f.jane},
			orm.ThroughDefaults(orm.Defaults{"invite_reason": reasonFn}),
		); err != nil {
			t.Fatalf("AddWith callable: %v", err)
		}
		djangotest.AssertEqual(t, calls, 1)
		bobMS, err := orm.Query[m2mtMembership](db).Get(ctx, "group", f.roll, "person", f.bob)
		if err != nil {
			t.Fatalf("bobMS: %v", err)
		}
		janeMS, err := orm.Query[m2mtMembership](db).Get(ctx, "group", f.roll, "person", f.jane)
		if err != nil {
			t.Fatalf("janeMS: %v", err)
		}
		djangotest.AssertEqual(t, bobMS.InviteReason, janeMS.InviteReason)

		// Required non-null through column without default succeeds with ThroughDefaults.
		if err := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls").AddWith(ctx, []*m2mtPerson{f.jim},
			orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(1)}),
		); err != nil {
			t.Fatalf("AddWith required: %v", err)
		}
		reqRow, err := orm.Query[m2mtNoDefaultsOrNulls](db).Get(ctx, "group", f.rock, "person", f.jim)
		if err != nil {
			t.Fatalf("get required row: %v", err)
		}
		djangotest.AssertEqual(t, reqRow.NoDefaultNoNull, int64(1))

		// Required non-null through column without ThroughDefaults fails with ErrIntegrity.
		err = orm.Many[m2mtPerson](db, f.roll, "no_defaults_no_nulls").Add(ctx, f.jim)
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("Add missing required field error = %v, want ErrIntegrity", err)
		}
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_create_on_m2m_with_intermediate_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_create_on_m2m_with_intermediate_model_value_required
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_create_on_m2m_with_intermediate_model_value_required_fails
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_get_or_create_on_m2m_with_intermediate_model_value_required
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_update_or_create_on_m2m_with_intermediate_model_value_required
func TestM2MThroughCreateGetOrCreateUpdateOrCreate(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		annie := &m2mtPerson{Name: "Annie"}
		if err := orm.Many[m2mtPerson](db, f.rock, "members").Create(ctx, annie,
			orm.ThroughDefaults(orm.Defaults{"invite_reason": "She was just awesome."}),
		); err != nil {
			t.Fatalf("Create with through defaults: %v", err)
		}
		members, _ := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Annie"})
		ms, err := orm.Related[m2mtMembership](db, f.rock, "m2mtmembership_set").Get(ctx)
		if err != nil {
			t.Fatalf("membership get: %v", err)
		}
		djangotest.AssertEqual(t, ms.InviteReason, "She was just awesome.")

		// Create with required through field.
		p1 := &m2mtPerson{Name: "Test1"}
		if err := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls").Create(ctx, p1,
			orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(1)}),
		); err != nil {
			t.Fatalf("Create required: %v", err)
		}

		// Create missing required through field fails with ErrIntegrity.
		p2 := &m2mtPerson{Name: "Test2"}
		if err := orm.Many[m2mtPerson](db, f.roll, "no_defaults_no_nulls").Create(ctx, p2); !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("Create missing required = %v, want ErrIntegrity", err)
		}

		// GetOrCreate with ThroughDefaults.
		_, created, err := orm.Many[m2mtPerson](db, f.roll, "no_defaults_no_nulls").GetOrCreate(ctx, nil,
			"name", "TestGOC",
			orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(2)}),
		)
		if err != nil {
			t.Fatalf("GetOrCreate: %v", err)
		}
		djangotest.AssertEqual(t, created, true)

		// UpdateOrCreate with ThroughDefaults.
		_, created, err = orm.Many[m2mtPerson](db, f.roll, "no_defaults_no_nulls").UpdateOrCreate(ctx, nil,
			"name", "TestUOC",
			orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(3)}),
		)
		if err != nil {
			t.Fatalf("UpdateOrCreate: %v", err)
		}
		djangotest.AssertEqual(t, created, true)
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_remove_on_m2m_with_intermediate_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_remove_on_m2m_with_intermediate_model_multiple
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_set_on_m2m_with_intermediate_model_value_required
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_clear_removes_all_the_m2m_relationships
func TestM2MThroughRemoveSetClear(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		// Multiple intermediate rows for same pair are both returned and both removed.
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID), InviteReason: "1"})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID), InviteReason: "2"})
		members, _ := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Jim", "Jim"})

		if err := orm.Many[m2mtPerson](db, f.rock, "members").Remove(ctx, f.jim); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		members, _ = orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		djangotest.AssertEqual(t, len(members), 0)

		// Set preserves existing through row unless SetClear() is given.
		ndMgr := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls")
		if err := ndMgr.Set(ctx, []*m2mtPerson{f.jim}, orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(1)})); err != nil {
			t.Fatalf("Set 1: %v", err)
		}
		if err := ndMgr.Set(ctx, []*m2mtPerson{f.jim}, orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(2)})); err != nil {
			t.Fatalf("Set 2 (no clear): %v", err)
		}
		row, err := orm.Query[m2mtNoDefaultsOrNulls](db).Get(ctx, "group", f.rock, "person", f.jim)
		if err != nil {
			t.Fatalf("get row: %v", err)
		}
		djangotest.AssertEqual(t, row.NoDefaultNoNull, int64(1))

		if err := ndMgr.Set(ctx, []*m2mtPerson{f.jim}, orm.SetClear(), orm.ThroughDefaults(orm.Defaults{"no_default_no_null": int64(2)})); err != nil {
			t.Fatalf("Set 2 (clear): %v", err)
		}
		row, err = orm.Query[m2mtNoDefaultsOrNulls](db).Get(ctx, "group", f.rock, "person", f.jim)
		if err != nil {
			t.Fatalf("get row after clear: %v", err)
		}
		djangotest.AssertEqual(t, row.NoDefaultNoNull, int64(2))

		// Clear removes all relationships.
		if err := ndMgr.Clear(ctx); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		rem, _ := ndMgr.All(ctx)
		djangotest.AssertEqual(t, len(rem), 0)
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_model_by_attribute_name_of_related_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_order_by_relational_field_through_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_model_by_related_model_name
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_model_by_custom_related_name
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_through_fields
func TestM2MThroughQueriesAndThroughFields(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.roll.ID)})

		gs, err := orm.Query[m2mtGroup](db).Filter("members__name", "Bob").All(ctx)
		if err != nil {
			t.Fatalf("Group filter members__name: %v", err)
		}
		djangotest.AssertSequenceEqual(t, groupNames(gs), []string{"Roll"})

		ps, err := orm.Query[m2mtPerson](db).Filter("m2mtgroup__name", "Rock").All(ctx)
		if err != nil {
			t.Fatalf("Person filter m2mtgroup__name: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(ps), []string{"Jane", "Jim"})

		// Custom related_name and order_by through model relation.
		today := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
		yesterday := today.Add(-24 * time.Hour)
		db.Now = func() time.Time { return yesterday }
		create(t, db, &m2mtCustomMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		db.Now = func() time.Time { return today }
		create(t, db, &m2mtCustomMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		db.Now = nil

		ps, err = orm.Many[m2mtPerson](db, f.rock, "custom_members").OrderBy("custom_person_related_name").All(ctx)
		if err != nil {
			t.Fatalf("order_by custom_person_related_name: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(ps), []string{"Jim", "Bob"})

		ps, err = orm.Query[m2mtPerson](db).Filter("custom__name", "Rock").All(ctx)
		if err != nil {
			t.Fatalf("filter custom__name: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(ps), []string{"Bob", "Jim"})

		// through_fields disambiguates multiple FKs to Person on Invitation.
		ev := create(t, db, &m2mtEvent{Title: "Rockwhale 2014"})
		create(t, db, &m2mtInvitation{Event: fkTo[m2mtEvent](ev.ID), Inviter: fkTo[m2mtPerson](f.bob.ID), Invitee: fkTo[m2mtPerson](f.jim.ID)})
		create(t, db, &m2mtInvitation{Event: fkTo[m2mtEvent](ev.ID), Inviter: fkTo[m2mtPerson](f.bob.ID), Invitee: fkTo[m2mtPerson](f.jane.ID)})
		invitees, err := orm.Many[m2mtPerson](db, ev, "invitees").All(ctx)
		if err != nil {
			t.Fatalf("event.invitees: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(invitees), []string{"Jane", "Jim"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_non_symmetrical_first_side
// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_non_symmetrical_second_side
// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_through_fields_self_referential
// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_add_on_symmetrical_m2m_with_intermediate_model
// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_set_on_symmetrical_m2m_with_intermediate_model
func TestM2MThroughSelfReferential(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()

		tony := create(t, db, &m2mtPersonSelfRef{Name: "Tony"})
		chris := create(t, db, &m2mtPersonSelfRef{Name: "Chris"})
		anne := create(t, db, &m2mtPersonSelfRef{Name: "Anne"})
		kate := create(t, db, &m2mtPersonSelfRef{Name: "Kate"})

		// Non-symmetrical explicit through.
		create(t, db, &m2mtFriendship{First: fkTo[m2mtPersonSelfRef](tony.ID), Second: fkTo[m2mtPersonSelfRef](chris.ID)})
		got, err := orm.Many[m2mtPersonSelfRef](db, tony, "friends").All(ctx)
		if err != nil {
			t.Fatalf("tony.friends: %v", err)
		}
		djangotest.AssertEqual(t, len(got), 1)
		djangotest.AssertEqual(t, got[0].Name, "Chris")

		got, err = orm.Many[m2mtPersonSelfRef](db, chris, "friends").All(ctx)
		if err != nil {
			t.Fatalf("chris.friends: %v", err)
		}
		djangotest.AssertEqual(t, len(got), 0)

		// Symmetrical explicit through adds mirror entries.
		dAdd := orm.NewDate(2013, time.January, 5)
		dSet := orm.NewDate(2025, time.June, 15)
		if err := orm.Many[m2mtPersonSelfRef](db, tony, "sym_friends").AddWith(ctx, []*m2mtPersonSelfRef{anne, chris},
			orm.ThroughDefaults(orm.Defaults{"date_friended": dAdd}),
		); err != nil {
			t.Fatalf("sym_friends.AddWith: %v", err)
		}
		if err := orm.Many[m2mtPersonSelfRef](db, tony, "sym_friends").Set(ctx, []*m2mtPersonSelfRef{anne, kate},
			orm.ThroughDefaults(orm.Defaults{"date_friended": dSet}),
		); err != nil {
			t.Fatalf("sym_friends.Set: %v", err)
		}
		got, err = orm.Many[m2mtPersonSelfRef](db, tony, "sym_friends").OrderBy("name").All(ctx)
		if err != nil {
			t.Fatalf("tony.sym_friends: %v", err)
		}
		djangotest.AssertEqual(t, len(got), 2)
		djangotest.AssertEqual(t, got[0].Name, "Anne")
		djangotest.AssertEqual(t, got[1].Name, "Kate")

		anneFriends, err := orm.Many[m2mtPersonSelfRef](db, anne, "sym_friends").All(ctx)
		if err != nil {
			t.Fatalf("anne.sym_friends: %v", err)
		}
		djangotest.AssertEqual(t, len(anneFriends), 1)
		djangotest.AssertEqual(t, anneFriends[0].Name, "Tony")

		kateFriends, err := orm.Many[m2mtPersonSelfRef](db, kate, "sym_friends").All(ctx)
		if err != nil {
			t.Fatalf("kate.sym_friends: %v", err)
		}
		djangotest.AssertEqual(t, len(kateFriends), 1)
		djangotest.AssertEqual(t, kateFriends[0].Name, "Tony")

		// Anne's original date is preserved while Kate gets dSet.
		anneRel, err := orm.Query[m2mtSymmetricalFriendship](db).Get(ctx, "first", anne)
		if err != nil {
			t.Fatalf("anneRel: %v", err)
		}
		djangotest.AssertEqual(t, anneRel.DateFriended, dAdd)
		kateRel, err := orm.Query[m2mtSymmetricalFriendship](db).Get(ctx, "first", kate)
		if err != nil {
			t.Fatalf("kateRel: %v", err)
		}
		djangotest.AssertEqual(t, kateRel.DateFriended, dSet)

		// Self-referential through_fields with 3 FKs to Employee.
		john := create(t, db, &m2mtEmployee{Name: "john"})
		peter := create(t, db, &m2mtEmployee{Name: "peter"})
		mary := create(t, db, &m2mtEmployee{Name: "mary"})
		harry := create(t, db, &m2mtEmployee{Name: "harry"})
		create(t, db, &m2mtRelationship{Source: fkTo[m2mtEmployee](john.ID), Target: fkTo[m2mtEmployee](peter.ID)})
		create(t, db, &m2mtRelationship{Source: fkTo[m2mtEmployee](john.ID), Target: fkTo[m2mtEmployee](mary.ID)})
		create(t, db, &m2mtRelationship{Source: fkTo[m2mtEmployee](john.ID), Target: fkTo[m2mtEmployee](harry.ID), Another: fkTo[m2mtEmployee](peter.ID)})

		subs, err := orm.Many[m2mtEmployee](db, john, "subordinates").All(ctx)
		if err != nil {
			t.Fatalf("john.subordinates: %v", err)
		}
		subNames := make([]string, len(subs))
		for i, s := range subs {
			subNames[i] = s.Name
		}
		djangotest.AssertSequenceEqual(t, subNames, []string{"peter", "mary", "harry"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_get_on_intermediate_model
//
// Go: the test compares the keys of the relations in place of repr().
func TestM2MThroughGetOnIntermediateModel(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.rock.ID)})

		got, err := orm.Query[m2mtMembership](db).Get(ctx, "person", f.jane, "group", f.rock)
		if err != nil {
			t.Fatalf("get membership: %v", err)
		}
		djangotest.AssertEqual(t, got.Person.Key(), any(f.jane.ID))
		djangotest.AssertEqual(t, got.Group.Key(), any(f.rock.ID))
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_filter_on_intermediate_model
func TestM2MThroughFilterOnIntermediateModel(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)
		m1 := create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		m2 := create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.rock.ID)})

		got, err := orm.Query[m2mtMembership](db).Filter("group", f.rock).All(ctx)
		if err != nil {
			t.Fatalf("filter memberships: %v", err)
		}
		ids := make([]int64, len(got))
		for i, m := range got {
			ids[i] = m.ID
		}
		djangotest.AssertSequenceEqual(t, ids, []int64{m1.ID, m2.ID})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_set_on_m2m_with_intermediate_model_callable_through_default
func TestM2MThroughSetCallableThroughDefault(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		err := orm.Many[m2mtPerson](db, f.rock, "members").Set(ctx, []*m2mtPerson{f.bob, f.jane},
			orm.ThroughDefaults(orm.Defaults{"invite_reason": func() any { return "Why not?" }}),
		)
		if err != nil {
			t.Fatalf("Set: %v", err)
		}
		members, err := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		if err != nil {
			t.Fatalf("members: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Bob", "Jane"})
		n, err := orm.Related[m2mtMembership](db, f.rock, "m2mtmembership_set").
			Filter("invite_reason__startswith", "Why not?").Count(ctx)
		if err != nil {
			t.Fatalf("count: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(2))
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_create_on_m2m_with_intermediate_model_callable_through_default
func TestM2MThroughCreateCallableThroughDefault(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		annie := &m2mtPerson{Name: "Annie"}
		err := orm.Many[m2mtPerson](db, f.rock, "members").Create(ctx, annie,
			orm.ThroughDefaults(orm.Defaults{"invite_reason": func() any { return "She was just awesome." }}),
		)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		members, err := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		if err != nil {
			t.Fatalf("members: %v", err)
		}
		djangotest.AssertEqual(t, len(members), 1)
		djangotest.AssertEqual(t, members[0].ID, annie.ID)
		ms, err := orm.Related[m2mtMembership](db, f.rock, "m2mtmembership_set").Get(ctx)
		if err != nil {
			t.Fatalf("membership get: %v", err)
		}
		djangotest.AssertEqual(t, ms.InviteReason, "She was just awesome.")
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_get_or_create_on_m2m_with_intermediate_model_value_required_fails
func TestM2MThroughGetOrCreateValueRequiredFails(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		_, _, err := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls").GetOrCreate(context.Background(), nil, "name", "Test")
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("GetOrCreate error = %v, want ErrIntegrity", err)
		}
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_update_or_create_on_m2m_with_intermediate_model_value_required_fails
func TestM2MThroughUpdateOrCreateValueRequiredFails(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		_, _, err := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls").UpdateOrCreate(context.Background(), nil, "name", "Test")
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("UpdateOrCreate error = %v, want ErrIntegrity", err)
		}
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_set_on_m2m_with_intermediate_model
func TestM2MThroughSetOnM2MWithIntermediateModel(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)

		people, err := orm.Query[m2mtPerson](db).Filter("name__in", []string{"Bob", "Jim"}).All(ctx)
		if err != nil {
			t.Fatalf("people: %v", err)
		}
		members := make([]*m2mtPerson, len(people))
		for i := range people {
			members[i] = &people[i]
		}
		if err := orm.Many[m2mtPerson](db, f.rock, "members").Set(ctx, members); err != nil {
			t.Fatalf("Set: %v", err)
		}
		got, err := orm.Many[m2mtPerson](db, f.rock, "members").All(ctx)
		if err != nil {
			t.Fatalf("members: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(got), []string{"Bob", "Jim"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_set_on_m2m_with_intermediate_model_value_required_fails
func TestM2MThroughSetValueRequiredFails(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		err := orm.Many[m2mtPerson](db, f.rock, "no_defaults_no_nulls").Set(context.Background(), []*m2mtPerson{f.jim})
		if !errors.Is(err, orm.ErrIntegrity) {
			t.Fatalf("Set error = %v, want ErrIntegrity", err)
		}
	})
}

// m2mtGroupsOf returns the names of the groups of p through Membership.
func m2mtGroupsOf(t *testing.T, db *orm.DB, p *m2mtPerson) []string {
	t.Helper()
	gs, err := orm.Many[m2mtGroup](db, p, "m2mtgroup_set").All(context.Background())
	if err != nil {
		t.Fatalf("%s.m2mtgroup_set: %v", p.Name, err)
	}
	return groupNames(gs)
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_add_on_reverse_m2m_with_intermediate_model
func TestM2MThroughAddOnReverse(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		if err := orm.Many[m2mtGroup](db, f.bob, "m2mtgroup_set").Add(context.Background(), f.rock); err != nil {
			t.Fatalf("Add: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mtGroupsOf(t, db, f.bob), []string{"Rock"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_create_on_reverse_m2m_with_intermediate_model
func TestM2MThroughCreateOnReverse(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		funk := &m2mtGroup{Name: "Funk"}
		if err := orm.Many[m2mtGroup](db, f.bob, "m2mtgroup_set").Create(context.Background(), funk); err != nil {
			t.Fatalf("Create: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mtGroupsOf(t, db, f.bob), []string{"Funk"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_remove_on_reverse_m2m_with_intermediate_model
func TestM2MThroughRemoveOnReverse(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		if err := orm.Many[m2mtGroup](db, f.bob, "m2mtgroup_set").Remove(context.Background(), f.rock); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mtGroupsOf(t, db, f.bob), []string{})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_set_on_reverse_m2m_with_intermediate_model
func TestM2MThroughSetOnReverse(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)
		groups, err := orm.Query[m2mtGroup](db).Filter("name__in", []string{"Rock", "Roll"}).All(ctx)
		if err != nil {
			t.Fatalf("groups: %v", err)
		}
		ptrs := make([]*m2mtGroup, len(groups))
		for i := range groups {
			ptrs[i] = &groups[i]
		}
		if err := orm.Many[m2mtGroup](db, f.bob, "m2mtgroup_set").Set(ctx, ptrs); err != nil {
			t.Fatalf("Set: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mtGroupsOf(t, db, f.bob), []string{"Rock", "Roll"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_clear_on_reverse_removes_all_the_m2m_relationships
func TestM2MThroughClearOnReverse(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.roll.ID)})
		if err := orm.Many[m2mtGroup](db, f.jim, "m2mtgroup_set").Clear(context.Background()); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, m2mtGroupsOf(t, db, f.jim), []string{})
	})
}

// m2mtRollMemberships creates the memberships in Roll of the tests that
// query by an attribute of Membership.
func m2mtRollMemberships(t *testing.T, db *orm.DB, f m2mtFixture) {
	t.Helper()
	create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.roll.ID), InviteReason: "She was just awesome."})
	create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.roll.ID), InviteReason: "He is good."})
	create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.roll.ID)})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_first_model_by_intermediate_model_attribute
func TestM2MThroughQueryFirstModelByIntermediateAttribute(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		m2mtRollMemberships(t, db, f)
		gs, err := orm.Query[m2mtGroup](db).Filter("m2mtmembership__invite_reason", "She was just awesome.").All(context.Background())
		if err != nil {
			t.Fatalf("filter: %v", err)
		}
		djangotest.AssertSequenceEqual(t, groupNames(gs), []string{"Roll"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_second_model_by_intermediate_model_attribute
func TestM2MThroughQuerySecondModelByIntermediateAttribute(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		m2mtRollMemberships(t, db, f)
		ps, err := orm.Query[m2mtPerson](db).Filter("m2mtmembership__invite_reason", "She was just awesome.").All(context.Background())
		if err != nil {
			t.Fatalf("filter: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(ps), []string{"Jane"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_query_model_by_intermediate_can_return_non_unique_queryset
func TestM2MThroughQueryByIntermediateNonUnique(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		jan2006 := time.Date(2006, 1, 1, 0, 0, 0, 0, time.UTC)
		jan2004 := time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC)
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.rock.ID), DateJoined: jan2006})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.roll.ID), DateJoined: jan2004})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.roll.ID)})
		create(t, db, &m2mtMembership{Person: fkTo[m2mtPerson](f.jane.ID), Group: fkTo[m2mtGroup](f.roll.ID), DateJoined: jan2004})

		ps, err := orm.Query[m2mtPerson](db).Filter("m2mtmembership__date_joined__gt", jan2004).All(context.Background())
		if err != nil {
			t.Fatalf("filter: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(ps), []string{"Jane", "Jim", "Jim"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_custom_related_name_forward_empty_qs
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_custom_related_name_reverse_empty_qs
func TestM2MThroughCustomRelatedNameEmpty(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)
		members, err := orm.Many[m2mtPerson](db, f.rock, "custom_members").All(ctx)
		if err != nil {
			t.Fatalf("rock.custom_members: %v", err)
		}
		djangotest.AssertEqual(t, len(members), 0)
		groups, err := orm.Many[m2mtGroup](db, f.bob, "custom").All(ctx)
		if err != nil {
			t.Fatalf("bob.custom: %v", err)
		}
		djangotest.AssertEqual(t, len(groups), 0)
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_custom_related_name_forward_non_empty_qs
// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_custom_related_name_reverse_non_empty_qs
func TestM2MThroughCustomRelatedNameNonEmpty(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		f := m2mtSetUp(t, db)
		create(t, db, &m2mtCustomMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		create(t, db, &m2mtCustomMembership{Person: fkTo[m2mtPerson](f.jim.ID), Group: fkTo[m2mtGroup](f.rock.ID)})

		members, err := orm.Many[m2mtPerson](db, f.rock, "custom_members").All(ctx)
		if err != nil {
			t.Fatalf("rock.custom_members: %v", err)
		}
		djangotest.AssertSequenceEqual(t, personNames(members), []string{"Bob", "Jim"})
		groups, err := orm.Many[m2mtGroup](db, f.bob, "custom").All(ctx)
		if err != nil {
			t.Fatalf("bob.custom: %v", err)
		}
		djangotest.AssertSequenceEqual(t, groupNames(groups), []string{"Rock"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughTests.test_custom_related_name_doesnt_conflict_with_fky_related_name
func TestM2MThroughCustomRelatedNameNoFKConflict(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		f := m2mtSetUp(t, db)
		c := create(t, db, &m2mtCustomMembership{Person: fkTo[m2mtPerson](f.bob.ID), Group: fkTo[m2mtGroup](f.rock.ID)})
		got, err := orm.Related[m2mtCustomMembership](db, f.bob, "custom_person_related_name").All(context.Background())
		if err != nil {
			t.Fatalf("bob.custom_person_related_name: %v", err)
		}
		djangotest.AssertEqual(t, len(got), 1)
		djangotest.AssertEqual(t, got[0].ID, c.ID)
	})
}

// selfRefNames returns the names of the friends of p through the relation
// name.
func selfRefNames(t *testing.T, db *orm.DB, p *m2mtPersonSelfRef, name string) []string {
	t.Helper()
	got, err := orm.Many[m2mtPersonSelfRef](db, p, name).All(context.Background())
	if err != nil {
		t.Fatalf("%s.%s: %v", p.Name, name, err)
	}
	out := make([]string, len(got))
	for i, g := range got {
		out[i] = g.Name
	}
	return out
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_empty_qs
func TestM2MThroughSelfReferentialEmpty(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		tony := create(t, db, &m2mtPersonSelfRef{Name: "Tony"})
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, tony, "friends"), []string{})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_non_symmetrical_clear_first_side
func TestM2MThroughSelfReferentialClearFirstSide(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		tony := create(t, db, &m2mtPersonSelfRef{Name: "Tony"})
		chris := create(t, db, &m2mtPersonSelfRef{Name: "Chris"})
		create(t, db, &m2mtFriendship{First: fkTo[m2mtPersonSelfRef](tony.ID), Second: fkTo[m2mtPersonSelfRef](chris.ID)})

		if err := orm.Many[m2mtPersonSelfRef](db, chris, "friends").Clear(context.Background()); err != nil {
			t.Fatalf("Clear: %v", err)
		}
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, chris, "friends"), []string{})
		// The relation is not symmetrical, so the link of Tony stays.
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, tony, "friends"), []string{"Chris"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_non_symmetrical_both
func TestM2MThroughSelfReferentialBoth(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		tony := create(t, db, &m2mtPersonSelfRef{Name: "Tony"})
		chris := create(t, db, &m2mtPersonSelfRef{Name: "Chris"})
		create(t, db, &m2mtFriendship{First: fkTo[m2mtPersonSelfRef](tony.ID), Second: fkTo[m2mtPersonSelfRef](chris.ID)})
		create(t, db, &m2mtFriendship{First: fkTo[m2mtPersonSelfRef](chris.ID), Second: fkTo[m2mtPersonSelfRef](tony.ID)})

		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, tony, "friends"), []string{"Chris"})
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, chris, "friends"), []string{"Tony"})
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughReferentialTests.test_self_referential_symmetrical
func TestM2MThroughSelfReferentialSymmetrical(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		today := orm.NewDate(2025, time.June, 15)
		tony := create(t, db, &m2mtPersonSelfRef{Name: "Tony"})
		chris := create(t, db, &m2mtPersonSelfRef{Name: "Chris"})
		create(t, db, &m2mtSymmetricalFriendship{
			First: fkTo[m2mtPersonSelfRef](tony.ID), Second: fkTo[m2mtPersonSelfRef](chris.ID), DateFriended: today,
		})
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, tony, "sym_friends"), []string{"Chris"})
		// A through row created by hand gets no mirror row.
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, chris, "sym_friends"), []string{})
		create(t, db, &m2mtSymmetricalFriendship{
			First: fkTo[m2mtPersonSelfRef](chris.ID), Second: fkTo[m2mtPersonSelfRef](tony.ID), DateFriended: today,
		})
		djangotest.AssertSequenceEqual(t, selfRefNames(t, db, chris, "sym_friends"), []string{"Tony"})
	})
}

// m2mtCurry holds the objects of M2mThroughToFieldsTests.setUpTestData.
type m2mtCurry struct {
	pea, potato, tomato *m2mtIngredient
	curry               *m2mtRecipe
}

// m2mtSetUpCurry creates a curry of three ingredients through
// RecipeIngredient, whose foreign keys point at iname and rname.
func m2mtSetUpCurry(t *testing.T, db *orm.DB) m2mtCurry {
	t.Helper()
	c := m2mtCurry{
		pea:    create(t, db, &m2mtIngredient{Iname: "pea"}),
		potato: create(t, db, &m2mtIngredient{Iname: "potato"}),
		tomato: create(t, db, &m2mtIngredient{Iname: "tomato"}),
		curry:  create(t, db, &m2mtRecipe{Rname: "curry"}),
	}
	for _, ing := range []*m2mtIngredient{c.potato, c.pea, c.tomato} {
		create(t, db, &m2mtRecipeIngredient{Recipe: fkOf(c.curry), Ingredient: fkOf(ing)})
	}
	return c
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughToFieldsTests.test_retrieval
func TestM2MThroughToFieldsRetrieval(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := m2mtSetUpCurry(t, db)

		got, err := orm.Many[m2mtIngredient](db, c.curry, "ingredients").All(ctx)
		if err != nil {
			t.Fatalf("curry.ingredients: %v", err)
		}
		names := make([]string, len(got))
		for i, ing := range got {
			names[i] = ing.Iname
		}
		djangotest.AssertSequenceEqual(t, names, []string{"pea", "potato", "tomato"})

		recipe, err := orm.Many[m2mtRecipe](db, c.tomato, "recipes").Get(ctx)
		if err != nil {
			t.Fatalf("tomato.recipes.get: %v", err)
		}
		djangotest.AssertEqual(t, recipe.ID, c.curry.ID)
	})
}

// Ported from Django: tests/m2m_through/tests.py::M2mThroughToFieldsTests.test_count
// Ported from Django: tests/m2m_through/tests.py::M2mThroughToFieldsTests.test_exists
func TestM2MThroughToFieldsCountExists(t *testing.T) {
	djangotest.EachDB(t, m2mtModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		c := m2mtSetUpCurry(t, db)

		n, err := orm.Many[m2mtIngredient](db, c.curry, "ingredients").Count(ctx)
		if err != nil {
			t.Fatalf("count ingredients: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(3))
		n, err = orm.Many[m2mtRecipe](db, c.tomato, "recipes").Count(ctx)
		if err != nil {
			t.Fatalf("count recipes: %v", err)
		}
		djangotest.AssertEqual(t, n, int64(1))

		ok, err := orm.Many[m2mtIngredient](db, c.curry, "ingredients").Exists(ctx)
		if err != nil {
			t.Fatalf("exists ingredients: %v", err)
		}
		djangotest.AssertEqual(t, ok, true)
		ok, err = orm.Many[m2mtRecipe](db, c.tomato, "recipes").Exists(ctx)
		if err != nil {
			t.Fatalf("exists recipes: %v", err)
		}
		djangotest.AssertEqual(t, ok, true)
	})
}

// No Go counterpart: tests/m2m_through/tests.py::M2mThroughTests.test_reverse_inherited_m2m_with_through_fields_list_hashable
//
// Go: the test checks that Python can hash the reverse relation of a child
// model when through_fields is a list. A Go tag holds through_fields as a
// string, and nothing hashes a relation.

// No Go counterpart: tests/m2m_through/tests.py::M2mThroughToFieldsTests.test_choices
//
// Go: Field.GetChoices returns the choices of the field and reads no rows.
// The admin reads the rows of a relation with orm.LabeledRowsWhere.
