package orm_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models of Django's tests/queries/models.py for QuerySetBitwiseOperationTests.

// bwSchool is School.
type bwSchool struct {
	ID int64
}

// bwClassroom is Classroom.
type bwClassroom struct {
	ID            int64
	Name          string           `orm:"max_length=20"`
	HasBlackboard *bool            `orm:"null"`
	School        orm.FK[bwSchool] `orm:"on_delete=cascade;related_name=classroom"`
}

// bwTag is Tag, without the fields that the tests do not use.
type bwTag struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// bwNote is Note, without the fields that the tests do not use.
type bwNote struct {
	ID   int64
	Note string        `orm:"max_length=100"`
	Tag  orm.FK[bwTag] `orm:"null;on_delete=set_null"`
}

// bwAnnotation is Annotation.
type bwAnnotation struct {
	ID    int64
	Name  string        `orm:"max_length=10"`
	Tag   orm.FK[bwTag] `orm:"on_delete=cascade"`
	Notes orm.M2M[bwNote]
}

// bwBaseUser is BaseUser.
type bwBaseUser struct {
	ID         int64
	Annotation orm.FK[bwAnnotation] `orm:"null;on_delete=cascade"`
}

// bwTask is Task.
type bwTask struct {
	ID      int64
	Title   string             `orm:"max_length=10"`
	Owner   orm.FK[bwBaseUser] `orm:"on_delete=cascade;related_name=owner"`
	Creator orm.FK[bwBaseUser] `orm:"on_delete=cascade;related_name=creator"`
	Note    orm.FK[bwNote]     `orm:"null;on_delete=cascade"`
}

// bwTeacher is Teacher, of Queries4Tests.test_join_reuse_order.
type bwTeacher struct {
	ID      int64
	Schools orm.M2M[bwSchool]
	Friends orm.M2M[bwTeacher]
}

// bwModels returns the models of the bitwise operation tests.
func bwModels() []any {
	return []any{djangotest.App("queries_bw",
		&bwSchool{}, &bwClassroom{}, &bwTag{}, &bwNote{}, &bwAnnotation{}, &bwBaseUser{}, &bwTask{}, &bwTeacher{},
	)}
}

// bwData is the data of QuerySetBitwiseOperationTests.setUpTestData.
type bwData struct {
	school                     *bwSchool
	room1, room2, room3, room4 *bwClassroom
	annotation1                *bwAnnotation
	baseUser1, baseUser2       *bwBaseUser
}

// bwSetup creates the data of QuerySetBitwiseOperationTests.setUpTestData.
func bwSetup(t *testing.T, db *orm.DB) bwData {
	t.Helper()
	yes, no := true, false
	var d bwData
	d.school = create(t, db, &bwSchool{})
	room := func(blackboard *bool, name string) *bwClassroom {
		return create(t, db, &bwClassroom{School: fkTo[bwSchool](d.school.ID), HasBlackboard: blackboard, Name: name})
	}
	d.room1 = room(&no, "Room 1")
	d.room2 = room(&yes, "Room 2")
	d.room3 = room(&yes, "Room 3")
	d.room4 = room(&no, "Room 4")
	tag := create(t, db, &bwTag{})
	d.annotation1 = create(t, db, &bwAnnotation{Tag: fkTo[bwTag](tag.ID)})
	annotation2 := create(t, db, &bwAnnotation{Tag: fkTo[bwTag](tag.ID)})
	note := create(t, db, &bwNote{Tag: fkTo[bwTag](tag.ID)})
	if err := orm.Many[bwNote](db, d.annotation1, "notes").Add(context.Background(), note); err != nil {
		t.Fatal(err)
	}
	d.baseUser1 = create(t, db, &bwBaseUser{Annotation: fkTo[bwAnnotation](d.annotation1.ID)})
	d.baseUser2 = create(t, db, &bwBaseUser{Annotation: fkTo[bwAnnotation](annotation2.ID)})
	create(t, db, &bwTask{
		Owner:   fkTo[bwBaseUser](d.baseUser2.ID),
		Creator: fkTo[bwBaseUser](d.baseUser2.ID),
		Note:    fkTo[bwNote](note.ID),
	})
	return d
}

// bwRoomName is the transform of the classroom assertions.
func bwRoomName(r bwClassroom) string { return r.Name }

// bwRooms returns the names of rooms.
func bwRooms(rooms ...*bwClassroom) []string {
	out := make([]string, len(rooms))
	for i, r := range rooms {
		out[i] = r.Name
	}
	return out
}

// bwSliceCase is one of the tests of combining sliced querysets.
type bwSliceCase struct {
	name     string
	combine  func(a, b *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom]
	lhs, rhs func(rooms *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom]
	want     func(d bwData) []string
}

// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_or_with_rhs_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_or_with_lhs_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_or_with_both_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_or_with_both_slice_and_ordering
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_xor_with_rhs_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_xor_with_lhs_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_xor_with_both_slice
// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_xor_with_both_slice_and_ordering
//
// Go: a slice without an ordering takes the rows in primary key order, which
// Django's tests rely on the database to give.
func TestQuerySetBitwiseOperationSlices(t *testing.T) {
	or := func(a, b *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] { return a.Or(b) }
	xor := func(a, b *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] { return a.Xor(b) }
	blackboard := func(has bool) func(*orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] {
		return func(rooms *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] {
			return rooms.Filter("has_blackboard", has)
		}
	}
	first := func(has bool, order string) func(*orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] {
		return func(rooms *orm.QuerySet[bwClassroom]) *orm.QuerySet[bwClassroom] {
			return rooms.Filter("has_blackboard", has).OrderBy(order).Limit(1)
		}
	}
	cases := []bwSliceCase{
		{
			"or_with_rhs_slice", or, blackboard(true), first(false, "pk"),
			func(d bwData) []string { return bwRooms(d.room1, d.room2, d.room3) },
		},
		{
			"or_with_lhs_slice", or, first(true, "pk"), blackboard(false),
			func(d bwData) []string { return bwRooms(d.room1, d.room2, d.room4) },
		},
		{
			"or_with_both_slice", or, first(false, "pk"), first(true, "pk"),
			func(d bwData) []string { return bwRooms(d.room1, d.room2) },
		},
		{
			"or_with_both_slice_and_ordering", or, first(false, "-pk"), first(true, "-name"),
			func(d bwData) []string { return bwRooms(d.room3, d.room4) },
		},
		{
			"xor_with_rhs_slice", xor, blackboard(true), first(false, "pk"),
			func(d bwData) []string { return bwRooms(d.room1, d.room2, d.room3) },
		},
		{
			"xor_with_lhs_slice", xor, first(true, "pk"), blackboard(false),
			func(d bwData) []string { return bwRooms(d.room1, d.room2, d.room4) },
		},
		{
			"xor_with_both_slice", xor, first(false, "pk"), first(true, "pk"),
			func(d bwData) []string { return bwRooms(d.room1, d.room2) },
		},
		{
			"xor_with_both_slice_and_ordering", xor, first(false, "-pk"), first(true, "-name"),
			func(d bwData) []string { return bwRooms(d.room3, d.room4) },
		},
	}
	djangotest.EachDB(t, bwModels(), func(t *testing.T, db *orm.DB) {
		d := bwSetup(t, db)
		rooms := orm.Query[bwClassroom](db)
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				djangotest.AssertQuerySetEqual(t, tc.combine(tc.lhs(rooms), tc.rhs(rooms)),
					tc.want(d), bwRoomName, djangotest.Unordered())
			})
		}
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_subquery_aliases
func TestQuerySetBitwiseOperationSubqueryAliases(t *testing.T) {
	djangotest.EachDB(t, bwModels(), func(t *testing.T, db *orm.DB) {
		d := bwSetup(t, db)
		schools := orm.Query[bwSchool](db)
		combined := schools.Filter("pk__isnull", false).And(schools.Filter(orm.Exists(
			orm.Query[bwClassroom](db).Filter("has_blackboard", true, "school", orm.OuterRef("pk")),
		)))
		schoolID := func(s bwSchool) int64 { return s.ID }
		djangotest.AssertQuerySetEqual(t, combined, []int64{d.school.ID}, schoolID)
		nested := schools.Filter("pk__in", combined.Values("pk"))
		djangotest.AssertQuerySetEqual(t, nested, []int64{d.school.ID}, schoolID)
	})
}

// Ported from Django: tests/queries/tests.py::QuerySetBitwiseOperationTests.test_conflicting_aliases_during_combine
func TestQuerySetBitwiseOperationConflictingAliasesDuringCombine(t *testing.T) {
	djangotest.EachDB(t, bwModels(), func(t *testing.T, db *orm.DB) {
		d := bwSetup(t, db)
		qs1 := orm.Related[bwBaseUser](db, d.annotation1, "bwbaseuser_set")
		notes := orm.Many[bwNote](db, d.annotation1, "notes").QuerySet()
		qs2 := orm.Query[bwBaseUser](db).Filter(
			orm.Q("owner__note__in", notes).Or(orm.Q("creator__note__in", notes)),
		)
		userID := func(u bwBaseUser) int64 { return u.ID }
		djangotest.AssertQuerySetEqual(t, qs1, []int64{d.baseUser1.ID}, userID)
		djangotest.AssertQuerySetEqual(t, qs2, []int64{d.baseUser2.ID}, userID)
		want := []int64{d.baseUser1.ID, d.baseUser2.ID}
		djangotest.AssertQuerySetEqual(t, qs1.Or(qs2), want, userID, djangotest.Unordered())
		djangotest.AssertQuerySetEqual(t, qs2.Or(qs1), want, userID, djangotest.Unordered())
	})
}
