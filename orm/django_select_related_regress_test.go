package orm_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/select_related_regress/models.py.

// srrBuilding is Django's Building.
type srrBuilding struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// srrDevice is Django's Device.
type srrDevice struct {
	ID       int64
	Building orm.FK[srrBuilding] `orm:"on_delete=cascade"`
	Name     string              `orm:"max_length=10"`
}

// srrPort is Django's Port.
type srrPort struct {
	ID         int64
	Device     orm.FK[srrDevice] `orm:"on_delete=cascade"`
	PortNumber string            `orm:"max_length=10"`
}

// srrConnection is Django's Connection.
type srrConnection struct {
	ID    int64
	Start orm.FK[srrPort] `orm:"on_delete=cascade;related_name=connection_start;unique"`
	End   orm.FK[srrPort] `orm:"on_delete=cascade;related_name=connection_end;unique"`
}

// srrTUser is Django's TUser.
type srrTUser struct {
	ID   int64
	Name string `orm:"max_length=200"`
}

// srrPerson is Django's Person.
type srrPerson struct {
	ID   int64
	User orm.FK[srrTUser] `orm:"on_delete=cascade;unique"`
}

// srrOrganizer is Django's Organizer.
type srrOrganizer struct {
	ID     int64
	Person orm.FK[srrPerson] `orm:"on_delete=cascade"`
}

// srrStudent is Django's Student.
type srrStudent struct {
	ID     int64
	Person orm.FK[srrPerson] `orm:"on_delete=cascade"`
}

// srrClass is Django's Class.
type srrClass struct {
	ID  int64
	Org orm.FK[srrOrganizer] `orm:"on_delete=cascade"`
}

// srrEnrollment is Django's Enrollment.
type srrEnrollment struct {
	ID  int64
	Std orm.FK[srrStudent] `orm:"on_delete=cascade"`
	Cls orm.FK[srrClass]   `orm:"on_delete=cascade"`
}

// srrCountry is Django's Country.
type srrCountry struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// srrState is Django's State.
type srrState struct {
	orm.RelCache
	ID      int64
	Name    string             `orm:"max_length=50"`
	Country orm.FK[srrCountry] `orm:"on_delete=cascade"`
}

// srrClientStatus is Django's ClientStatus.
type srrClientStatus struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// srrClient is Django's Client.
type srrClient struct {
	orm.RelCache
	ID     int64
	Name   string                  `orm:"max_length=50"`
	State  orm.FK[srrState]        `orm:"null;on_delete=set_null"`
	Status orm.FK[srrClientStatus] `orm:"on_delete=cascade"`
}

// srrSpecialClient is Django's SpecialClient, a child of Client.
type srrSpecialClient struct {
	srrClient
	Value int64 `orm:"type=int"`
}

// srrParent is Django's Parent.
type srrParent struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// srrChild is Django's Child, a child of Parent.
type srrChild struct {
	srrParent
	Value int64 `orm:"type=int"`
}

// srrItem is Django's Item.
type srrItem struct {
	ID    int64
	Name  string           `orm:"max_length=10"`
	Child orm.FK[srrChild] `orm:"null;on_delete=set_null"`
}

// srrFowl is Django's Fowl.
type srrFowl struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// srrHen is Django's Hen, a child of Fowl.
type srrHen struct{ srrFowl }

// srrChick is Django's Chick, a child of Fowl with a mother.
type srrChick struct {
	srrFowl
	Mother orm.FK[srrHen] `orm:"on_delete=cascade"`
}

// srrBase is Django's abstract Base.
type srrBase struct {
	Name       string `orm:"max_length=10"`
	LotsOfText string `orm:"type=text"`
}

// Meta makes srrBase abstract.
func (srrBase) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// srrA is Django's A.
type srrA struct {
	orm.RelCache
	ID int64
	srrBase
	AField string `orm:"max_length=10"`
}

// srrB is Django's B.
type srrB struct {
	orm.RelCache
	ID int64
	srrBase
	BField string `orm:"max_length=10"`
}

// srrC is Django's C.
type srrC struct {
	orm.RelCache
	ID int64
	srrBase
	CA          orm.FK[srrA] `orm:"on_delete=cascade"`
	CB          orm.FK[srrB] `orm:"on_delete=cascade"`
	IsPublished bool
}

// srrModels returns the model list for the select_related_regress test app.
func srrModels() []any {
	return []any{djangotest.App("select_related_regress",
		&srrBuilding{}, &srrDevice{}, &srrPort{}, &srrConnection{},
		&srrTUser{}, &srrPerson{}, &srrOrganizer{}, &srrStudent{}, &srrClass{}, &srrEnrollment{},
		&srrCountry{}, &srrState{}, &srrClientStatus{}, &srrClient{}, &srrSpecialClient{},
		&srrParent{}, &srrChild{}, &srrItem{},
		&srrFowl{}, &srrHen{}, &srrChick{},
		&srrA{}, &srrB{}, &srrC{},
	)}
}

// srrLoaded returns the object that fk holds, failing the test when the
// query did not load it.
func srrLoaded[T any](t *testing.T, fk orm.FK[T]) *T {
	t.Helper()
	obj, ok := fk.Object()
	if !ok || obj == nil {
		t.Fatalf("the related %T is not loaded", obj)
	}
	return obj
}

// srrFetch returns the object that fk refers to, loading it when the query
// did not, as Django's attribute access does.
func srrFetch[T any](t *testing.T, db *orm.DB, fk *orm.FK[T]) *T {
	t.Helper()
	obj, err := fk.Fetch(context.Background(), db)
	if err != nil {
		t.Fatalf("fetch %T: %v", obj, err)
	}
	return obj
}

// srrPortLabel is Django's Port.__str__: the name of the device and the
// port number.
func srrPortLabel(t *testing.T, db *orm.DB, p *srrPort) string {
	t.Helper()
	return srrFetch(t, db, &p.Device).Name + "/" + p.PortNumber
}

// srrRefresh loads the deferred field name of obj, as Django's access to a
// deferred attribute does.
func srrRefresh[T any](t *testing.T, db *orm.DB, obj *T, name string) {
	t.Helper()
	if !slices.Contains(orm.DeferredFields(obj), name) {
		return
	}
	if err := orm.Query[T](db).RefreshFromDB(context.Background(), obj, name); err != nil {
		t.Fatalf("refresh %s: %v", name, err)
	}
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_7110
//
// Go: SelectRelated without names clears the relations, as Django's
// select_related(None); Django 6.1 deprecates select_related() without
// arguments. The test names the relations that it follows.
func TestSelectRelatedRegress7110(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		b := create(t, db, &srrBuilding{Name: "101"})
		dev1 := create(t, db, &srrDevice{Name: "router", Building: fkOf(b)})
		dev2 := create(t, db, &srrDevice{Name: "switch", Building: fkOf(b)})
		dev3 := create(t, db, &srrDevice{Name: "server", Building: fkOf(b)})
		port1 := create(t, db, &srrPort{PortNumber: "4", Device: fkOf(dev1)})
		port2 := create(t, db, &srrPort{PortNumber: "7", Device: fkOf(dev2)})
		port3 := create(t, db, &srrPort{PortNumber: "1", Device: fkOf(dev3)})
		c1 := create(t, db, &srrConnection{Start: fkOf(port1), End: fkOf(port2)})
		c2 := create(t, db, &srrConnection{Start: fkOf(port2), End: fkOf(port3)})

		type row struct {
			id         int64
			start, end string
		}
		want := []row{{c1.ID, "router/4", "switch/7"}, {c2.ID, "switch/7", "server/1"}}
		rows := func(conns []srrConnection) []row {
			out := make([]row, len(conns))
			for i := range conns {
				c := &conns[i]
				out[i] = row{c.ID, srrPortLabel(t, db, srrFetch(t, db, &c.Start)), srrPortLabel(t, db, srrFetch(t, db, &c.End))}
			}
			return out
		}

		filtered := orm.Query[srrConnection](db).Filter("start__device__building", b, "end__device__building", b)
		djangotest.AssertSequenceEqual(t, rows(mustAll(t, filtered.OrderBy("id"))), want)

		connections := filtered.SelectRelated("start__device__building", "end__device__building").OrderBy("id")
		capture := djangotest.CaptureQueries(db)
		conns := mustAll(t, connections)
		capture.Stop()
		djangotest.AssertSequenceEqual(t, rows(conns), want)

		// This final query should only have seven tables (port, device and
		// building twice each, plus connection once). Thus, 6 joins plus the
		// FROM table.
		djangotest.AssertEqual(t, strings.Count(capture.Queries()[0].SQL, " JOIN "), 6)
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_8106
//
// Go: SelectRelated without names clears the relations, as Django's
// select_related(None); Django 6.1 deprecates select_related() without
// arguments. The test names the relations that it follows.
func TestSelectRelatedRegress8106(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		us := create(t, db, &srrTUser{Name: "std"})
		usp := create(t, db, &srrPerson{User: fkOf(us)})
		uo := create(t, db, &srrTUser{Name: "org"})
		uop := create(t, db, &srrPerson{User: fkOf(uo)})
		s := create(t, db, &srrStudent{Person: fkOf(usp)})
		o := create(t, db, &srrOrganizer{Person: fkOf(uop)})
		c := create(t, db, &srrClass{Org: fkOf(o)})
		create(t, db, &srrEnrollment{Std: fkOf(s), Cls: fkOf(c)})

		eRelated := mustAll(t, orm.Query[srrEnrollment](db).SelectRelated("std__person__user", "cls__org__person__user").Limit(1))[0]
		djangotest.AssertEqual(t,
			srrLoaded(t, srrLoaded(t, srrLoaded(t, eRelated.Std).Person).User).Name, "std")
		djangotest.AssertEqual(t,
			srrLoaded(t, srrLoaded(t, srrLoaded(t, srrLoaded(t, eRelated.Cls).Org).Person).User).Name, "org")
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_8036
func TestSelectRelatedRegress8036(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		create(t, db, &srrCountry{Name: "Australia"})
		active := create(t, db, &srrClientStatus{Name: "active"})
		client := create(t, db, &srrClient{Name: "client", Status: fkOf(active)})

		djangotest.AssertEqual(t, client.Status.PK(), active.ID)
		for _, related := range [][]string{
			nil,
			{"state"},
			{"state", "status"},
			{"state__country"},
			{"state__country", "status"},
			{"status"},
		} {
			t.Run(strings.Join(related, ","), func(t *testing.T) {
				first := mustAll(t, orm.Query[srrClient](db).SelectRelated(related...).Limit(1))[0]
				status := srrFetch(t, db, &first.Status)
				djangotest.AssertEqual(t, status.ID, active.ID)
				djangotest.AssertEqual(t, status.Name, "active")
			})
		}
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_multi_table_inheritance
func TestSelectRelatedRegressMultiTableInheritance(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		c1 := create(t, db, &srrChild{srrParent: srrParent{Name: "child1"}, Value: 42})
		i1 := create(t, db, &srrItem{Name: "item1", Child: fkOf(c1)})
		i2 := create(t, db, &srrItem{Name: "item2"})

		items := mustAll(t, orm.Query[srrItem](db).SelectRelated("child").OrderBy("name"))
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = it.ID
		}
		djangotest.AssertSequenceEqual(t, ids, []int64{i1.ID, i2.ID})
		child := srrLoaded(t, items[0].Child)
		djangotest.AssertEqual(t, child.Name, "child1")
		djangotest.AssertEqual(t, child.Value, int64(42))
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_12851
func TestSelectRelatedRegress12851(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		australia := create(t, db, &srrCountry{Name: "Australia"})
		active := create(t, db, &srrClientStatus{Name: "active"})
		wa := create(t, db, &srrState{Name: "Western Australia", Country: fkOf(australia)})
		create(t, db, &srrClient{Name: "Brian Burke", State: fkOf(wa), Status: fkOf(active)})

		burke, err := orm.Query[srrClient](db).SelectRelated("state").Defer("state__name").Get(ctx, "name", "Brian Burke")
		if err != nil {
			t.Fatalf("get burke: %v", err)
		}
		djangotest.AssertEqual(t, burke.Name, "Brian Burke")
		state := srrLoaded(t, burke.State)
		srrRefresh(t, db, state, "name")
		djangotest.AssertEqual(t, state.Name, "Western Australia")

		// Still works if we're dealing with an inherited class.
		create(t, db, &srrSpecialClient{
			srrClient: srrClient{Name: "Troy Buswell", State: fkOf(wa), Status: fkOf(active)}, Value: 42,
		})
		for _, tc := range []struct {
			name string
			qs   *orm.QuerySet[srrSpecialClient]
		}{
			{"defer state__name", orm.Query[srrSpecialClient](db).SelectRelated("state").Defer("state__name")},
			// Still works if we defer an attribute on the inherited class.
			{"defer value", orm.Query[srrSpecialClient](db).SelectRelated("state").Defer("value", "state__name")},
			// Also works if you use only, rather than defer.
			{"only", orm.Query[srrSpecialClient](db).SelectRelated("state").Only("name", "state")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				troy, err := tc.qs.Get(ctx, "name", "Troy Buswell")
				if err != nil {
					t.Fatalf("get troy: %v", err)
				}
				djangotest.AssertEqual(t, troy.Name, "Troy Buswell")
				srrRefresh(t, db, &troy, "value")
				djangotest.AssertEqual(t, troy.Value, int64(42))
				state := srrLoaded(t, troy.State)
				srrRefresh(t, db, state, "name")
				djangotest.AssertEqual(t, state.Name, "Western Australia")
			})
		}
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_null_join_promotion
func TestSelectRelatedRegressNullJoinPromotion(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		australia := create(t, db, &srrCountry{Name: "Australia"})
		active := create(t, db, &srrClientStatus{Name: "active"})
		wa := create(t, db, &srrState{Name: "Western Australia", Country: fkOf(australia)})
		bob := create(t, db, &srrClient{Name: "Bob", Status: fkOf(active)})
		jack := create(t, db, &srrClient{Name: "Jack", Status: fkOf(active), State: fkOf(wa)})

		ids := func(cs []srrClient) []int64 {
			out := make([]int64, len(cs))
			for i, c := range cs {
				out[i] = c.ID
			}
			return out
		}

		qs := orm.Query[srrClient](db).Filter("state", wa).SelectRelated("state")
		capture := djangotest.CaptureQueries(db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			clients := mustAll(t, qs)
			djangotest.AssertSequenceEqual(t, ids(clients), []int64{jack.ID})
			djangotest.AssertEqual(t, srrLoaded(t, clients[0].State).ID, wa.ID)
		})
		capture.Stop()
		// The select_related join wasn't promoted as there was already an
		// existing (even if trimmed) inner join to state.
		if sql := capture.Queries()[0].SQL; strings.Contains(sql, "LEFT OUTER") {
			t.Errorf("SQL %q has a LEFT OUTER JOIN", sql)
		}

		qs = orm.Query[srrClient](db).SelectRelated("state").OrderBy("name")
		capture = djangotest.CaptureQueries(db)
		djangotest.AssertNumQueries(t, db, 1, func() {
			clients := mustAll(t, qs)
			djangotest.AssertSequenceEqual(t, ids(clients), []int64{bob.ID, jack.ID})
			if obj, _ := clients[0].State.Object(); obj != nil || clients[0].State.Key() != nil {
				t.Errorf("bob.state = %v (key %v), want None", obj, clients[0].State.Key())
			}
			djangotest.AssertEqual(t, srrLoaded(t, clients[1].State).ID, wa.ID)
		})
		capture.Stop()
		// The select_related join was promoted as there is already an
		// existing join.
		if sql := capture.Queries()[0].SQL; !strings.Contains(sql, "LEFT OUTER") {
			t.Errorf("SQL %q has no LEFT OUTER JOIN", sql)
		}
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_19870
//
// Go: SelectRelated without names clears the relations, as Django's
// select_related(None); Django 6.1 deprecates select_related() without
// arguments. The test names the relations that it follows.
func TestSelectRelatedRegress19870(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		hen := create(t, db, &srrHen{srrFowl{Name: "Hen"}})
		create(t, db, &srrChick{srrFowl: srrFowl{Name: "Chick"}, Mother: fkOf(hen)})

		first := mustAll(t, orm.Query[srrChick](db).Limit(1))[0]
		djangotest.AssertEqual(t, srrFetch(t, db, &first.Mother).Name, "Hen")
		related := mustAll(t, orm.Query[srrChick](db).SelectRelated("mother").Limit(1))[0]
		djangotest.AssertEqual(t, srrLoaded(t, related.Mother).Name, "Hen")
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_10733
//
// Go: the fields CA and CB of srrC have the attributes ca and cb, Django's
// c_a and c_b. SelectRelated names the relations, as SelectRelated without
// names clears them.
func TestSelectRelatedRegress10733(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		a := create(t, db, &srrA{srrBase: srrBase{Name: "a", LotsOfText: "lots_of_text_a"}, AField: "a_field"})
		b := create(t, db, &srrB{srrBase: srrBase{Name: "b", LotsOfText: "lots_of_text_b"}, BField: "b_field"})
		c := create(t, db, &srrC{
			srrBase: srrBase{Name: "c", LotsOfText: "lots_of_text_c"}, IsPublished: true, CA: fkOf(a), CB: fkOf(b),
		})
		results := orm.Query[srrC](db).Only(
			"name", "lots_of_text", "ca", "cb", "cb__lots_of_text", "ca__name", "cb__name",
		).SelectRelated("ca", "cb")
		rows := mustAll(t, results)
		djangotest.AssertEqual(t, len(rows), 1)
		djangotest.AssertEqual(t, rows[0].ID, c.ID)
		djangotest.AssertNumQueries(t, db, 0, func() {
			qsC := rows[0]
			djangotest.AssertEqual(t, qsC.Name, "c")
			djangotest.AssertEqual(t, qsC.LotsOfText, "lots_of_text_c")
			djangotest.AssertEqual(t, srrLoaded(t, qsC.CB).LotsOfText, "lots_of_text_b")
			djangotest.AssertEqual(t, srrLoaded(t, qsC.CA).Name, "a")
			djangotest.AssertEqual(t, srrLoaded(t, qsC.CB).Name, "b")
		})
	})
}

// Ported from Django: tests/select_related_regress/tests.py::SelectRelatedRegressTests.test_regression_22508
//
// Go: the reverse relation of srrPort is srrport_set, Django's port_set.
func TestSelectRelatedRegress22508(t *testing.T) {
	djangotest.EachDB(t, srrModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		building := create(t, db, &srrBuilding{Name: "101"})
		device := create(t, db, &srrDevice{Name: "router", Building: fkOf(building)})
		create(t, db, &srrPort{PortNumber: "1", Device: fkOf(device)})

		got, err := orm.Query[srrDevice](db).Get(ctx)
		if err != nil {
			t.Fatalf("get device: %v", err)
		}
		port, err := orm.Related[srrPort](db, &got, "srrport_set").SelectRelated("device__building").Get(ctx)
		if err != nil {
			t.Fatalf("get port: %v", err)
		}
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertEqual(t, srrLoaded(t, srrLoaded(t, port.Device).Building).Name, "101")
		})
	})
}
