package orm_test

import (
	"context"
	"slices"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Models ported from Django's tests/known_related_objects/models.py.

// Tournament is Django's known_related_objects.Tournament.
type Tournament struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=30"`
}

// Organiser is Django's known_related_objects.Organiser.
type Organiser struct {
	orm.RelCache
	ID   int64
	Name string `orm:"max_length=30"`
}

// Pool is Django's known_related_objects.Pool.
type Pool struct {
	orm.RelCache
	ID         int64
	Name       string             `orm:"max_length=30"`
	Tournament orm.FK[Tournament] `orm:"on_delete=cascade"`
	Organiser  orm.FK[Organiser]  `orm:"on_delete=cascade"`
}

// PoolStyle is Django's known_related_objects.PoolStyle.
type PoolStyle struct {
	orm.RelCache
	ID          int64
	Name        string        `orm:"max_length=30"`
	Pool        orm.O2O[Pool] `orm:"on_delete=cascade"`
	AnotherPool orm.O2O[Pool] `orm:"null;on_delete=cascade;related_name=another_style"`
}

// kroModels returns the models of the known_related_objects test app.
func kroModels() []any {
	return []any{djangotest.App("known_related_objects", &Tournament{}, &Organiser{}, &Pool{}, &PoolStyle{})}
}

// kroFixture holds the rows of ExistingRelatedInstancesTests.setUpTestData.
type kroFixture struct {
	t1, t2         *Tournament
	o1             *Organiser
	p1, p2, p3, p4 *Pool
	ps1, ps2, ps3  *PoolStyle
}

// kroEach runs fn on each database with the rows of
// ExistingRelatedInstancesTests.setUpTestData.
func kroEach(t *testing.T, fn func(t *testing.T, db *orm.DB, f kroFixture)) {
	djangotest.EachDB(t, kroModels(), func(t *testing.T, db *orm.DB) {
		var f kroFixture
		f.t1 = create(t, db, &Tournament{Name: "Tourney 1"})
		f.t2 = create(t, db, &Tournament{Name: "Tourney 2"})
		f.o1 = create(t, db, &Organiser{Name: "Organiser 1"})
		pool := func(name string, tournament *Tournament) *Pool {
			return create(t, db, &Pool{
				Name: name, Tournament: fkTo[Tournament](tournament.ID), Organiser: fkTo[Organiser](f.o1.ID),
			})
		}
		f.p1 = pool("T1 Pool 1", f.t1)
		f.p2 = pool("T1 Pool 2", f.t1)
		f.p3 = pool("T2 Pool 1", f.t2)
		f.p4 = pool("T2 Pool 2", f.t2)
		f.ps1 = create(t, db, &PoolStyle{Name: "T1 Pool 2 Style", Pool: o2oTo[Pool](f.p2.ID)})
		f.ps2 = create(t, db, &PoolStyle{Name: "T2 Pool 1 Style", Pool: o2oTo[Pool](f.p3.ID)})
		f.ps3 = create(t, db, &PoolStyle{
			Name: "T1 Pool 1/3 Style", Pool: o2oTo[Pool](f.p1.ID), AnotherPool: o2oTo[Pool](f.p3.ID),
		})
		fn(t, db, f)
	})
}

// kroHolds returns the object that rel holds, and fails the test when rel
// holds none, so that reading it would run a query.
func kroHolds[T any](t *testing.T, rel interface{ Object() (*T, bool) }) *T {
	t.Helper()
	obj, ok := rel.Object()
	if !ok || obj == nil {
		var zero T
		t.Fatalf("the relation holds no %T", zero)
	}
	return obj
}

// kroStyleOf returns the PoolStyle of pool through the reverse one-to-one
// relation name, Django's pool.poolstyle.
func kroStyleOf(t *testing.T, db *orm.DB, pool *Pool, name string) *PoolStyle {
	t.Helper()
	style, err := orm.RelatedOne[PoolStyle](context.Background(), db, pool, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return style
}

// kroPoolsOf returns the pools of owner, Django's owner.pool_set.all().
func kroPoolsOf(db *orm.DB, owner any) *orm.QuerySet[Pool] {
	return orm.RelatedSet[Pool](db, owner, "pool_set").QuerySet()
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_foreign_key
func TestKnownRelatedObjectsForeignKey(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			tournament := mustGet(t, orm.Query[Tournament](db), "pk", f.t1.ID)
			pool := mustAll(t, kroPoolsOf(db, &tournament).Limit(1))[0]
			if got := kroHolds(t, pool.Tournament); got != &tournament {
				t.Errorf("pool.Tournament holds %p, want the tournament %p", got, &tournament)
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_foreign_key_prefetch_related
//
// Go: Get returns a copy of the row that the prefetch ran on, so the pool
// holds that row, equal to the tournament.
func TestKnownRelatedObjectsForeignKeyPrefetchRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			tournament := mustGet(t, orm.Query[Tournament](db).PrefetchRelated("pool_set"), "pk", f.t1.ID)
			pool := mustAll(t, kroPoolsOf(db, &tournament))[0]
			djangotest.AssertEqual(t, kroHolds(t, pool.Tournament).ID, tournament.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_foreign_key_multiple_prefetch
func TestKnownRelatedObjectsForeignKeyMultiplePrefetch(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			tournaments := mustAll(t, orm.Query[Tournament](db).PrefetchRelated("pool_set").OrderBy("pk"))
			for i := range 2 {
				pool := mustAll(t, kroPoolsOf(db, &tournaments[i]))[0]
				if got := kroHolds(t, pool.Tournament); got != &tournaments[i] {
					t.Errorf("pool %d holds %p, want tournaments[%d] %p", i, got, i, &tournaments[i])
				}
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_queryset_or
func TestKnownRelatedObjectsQuerySetOr(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			pools := mustAll(t, kroPoolsOf(db, f.t1).Or(kroPoolsOf(db, f.t2)))
			var related []*Tournament
			for _, pool := range pools {
				if got := kroHolds(t, pool.Tournament); !slices.Contains(related, got) {
					related = append(related, got)
				}
			}
			if len(related) != 2 || !slices.Contains(related, f.t1) || !slices.Contains(related, f.t2) {
				t.Errorf("the pools hold %v, want the tournaments %p and %p", related, f.t1, f.t2)
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_queryset_or_different_cached_items
func TestKnownRelatedObjectsQuerySetOrDifferentCachedItems(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			pools := kroPoolsOf(db, f.t1).Or(kroPoolsOf(db, f.o1))
			first := mustAll(t, pools.Filter("pk", f.p1.ID).Limit(1))[0]
			if got := kroHolds(t, first.Tournament); got != f.t1 {
				t.Errorf("first.Tournament holds %p, want %p", got, f.t1)
			}
			if got := kroHolds(t, first.Organiser); got != f.o1 {
				t.Errorf("first.Organiser holds %p, want %p", got, f.o1)
			}
		})
	})
}

// kroTournamentIDs returns the primary keys of the tournaments of pools,
// which reads each tournament that a pool does not hold.
func kroTournamentIDs(t *testing.T, db *orm.DB, pools []Pool) []int64 {
	t.Helper()
	var ids []int64
	for i := range pools {
		tournament, err := pools[i].Tournament.Fetch(context.Background(), db)
		if err != nil {
			t.Fatalf("Tournament: %v", err)
		}
		if !slices.Contains(ids, tournament.ID) {
			ids = append(ids, tournament.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_queryset_or_only_one_with_precache
func TestKnownRelatedObjectsQuerySetOrOnlyOneWithPrecache(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		want := []int64{f.t1.ID, f.t2.ID}
		// 2 queries here as pool 3 has tournament 2, which is not cached.
		djangotest.AssertNumQueries(t, db, 2, func() {
			pools := mustAll(t, kroPoolsOf(db, f.t1).Or(orm.Query[Pool](db).Filter("pk", f.p3.ID)))
			djangotest.AssertEqual(t, kroTournamentIDs(t, db, pools), want)
		})
		// And the other direction.
		djangotest.AssertNumQueries(t, db, 2, func() {
			pools := mustAll(t, orm.Query[Pool](db).Filter("pk", f.p3.ID).Or(kroPoolsOf(db, f.t1)))
			djangotest.AssertEqual(t, kroTournamentIDs(t, db, pools), want)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_queryset_and
func TestKnownRelatedObjectsQuerySetAnd(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			pools := kroPoolsOf(db, f.t1).And(kroPoolsOf(db, f.o1))
			first := mustAll(t, pools.Filter("pk", f.p1.ID).Limit(1))[0]
			if got := kroHolds(t, first.Tournament); got != f.t1 {
				t.Errorf("first.Tournament holds %p, want %p", got, f.t1)
			}
			if got := kroHolds(t, first.Organiser); got != f.o1 {
				t.Errorf("first.Organiser holds %p, want %p", got, f.o1)
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_one_to_one
//
// Go: O2O.Fetch does not know the object it belongs to, so the pool it
// loads does not hold the style, and reading it back runs a third query.
func TestKnownRelatedObjectsOneToOne(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 3, func() {
			style := mustGet(t, orm.Query[PoolStyle](db), "pk", f.ps1.ID)
			pool, err := style.Pool.Fetch(context.Background(), db)
			if err != nil {
				t.Fatalf("Pool: %v", err)
			}
			djangotest.AssertEqual(t, kroStyleOf(t, db, pool, "poolstyle").ID, style.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_one_to_one_select_related
//
// Go: Get returns a copy of the row that the pool refers to, so the pool
// holds a style equal to the one Get returns.
func TestKnownRelatedObjectsOneToOneSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			style := mustGet(t, orm.Query[PoolStyle](db).SelectRelated("pool"), "pk", f.ps1.ID)
			pool := kroHolds(t, style.Pool)
			djangotest.AssertEqual(t, kroStyleOf(t, db, pool, "poolstyle").ID, style.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_one_to_one_multi_select_related
//
// Go: All returns copies of the rows that the pools refer to, so each pool
// holds a style equal to the one All returns.
func TestKnownRelatedObjectsOneToOneMultiSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			styles := mustAll(t, orm.Query[PoolStyle](db).SelectRelated("pool").OrderBy("pk"))
			for i := range 2 {
				back := kroStyleOf(t, db, kroHolds(t, styles[i].Pool), "poolstyle")
				djangotest.AssertEqual(t, [2]any{back.ID, back.Name}, [2]any{styles[i].ID, styles[i].Name})
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_one_to_one_prefetch_related
//
// Go: Get returns a copy of the row that the prefetch ran on, so the pool
// holds a style equal to the one Get returns.
func TestKnownRelatedObjectsOneToOnePrefetchRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			style := mustGet(t, orm.Query[PoolStyle](db).PrefetchRelated("pool"), "pk", f.ps1.ID)
			pool := kroHolds(t, style.Pool)
			djangotest.AssertEqual(t, kroStyleOf(t, db, pool, "poolstyle").ID, style.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_one_to_one_multi_prefetch_related
func TestKnownRelatedObjectsOneToOneMultiPrefetchRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			styles := mustAll(t, orm.Query[PoolStyle](db).PrefetchRelated("pool").OrderBy("pk"))
			for i := range 2 {
				if back := kroStyleOf(t, db, kroHolds(t, styles[i].Pool), "poolstyle"); back != &styles[i] {
					t.Errorf("styles[%d].Pool holds the style %p, want %p", i, back, &styles[i])
				}
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_one_to_one
func TestKnownRelatedObjectsReverseOneToOne(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			pool := mustGet(t, orm.Query[Pool](db), "pk", f.p2.ID)
			style := kroStyleOf(t, db, &pool, "poolstyle")
			if got := kroHolds(t, style.Pool); got != &pool {
				t.Errorf("style.Pool holds %p, want the pool %p", got, &pool)
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_one_to_one_select_related
//
// Go: Get returns a copy of the row that the style refers to, so the style
// holds a pool equal to the one Get returns.
func TestKnownRelatedObjectsReverseOneToOneSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			pool := mustGet(t, orm.Query[Pool](db).SelectRelated("poolstyle"), "pk", f.p2.ID)
			style := kroStyleOf(t, db, &pool, "poolstyle")
			djangotest.AssertEqual(t, kroHolds(t, style.Pool).ID, pool.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_one_to_one_prefetch_related
//
// Go: Get returns a copy of the row that the prefetch ran on, so the style
// holds a pool equal to the one Get returns.
func TestKnownRelatedObjectsReverseOneToOnePrefetchRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			pool := mustGet(t, orm.Query[Pool](db).PrefetchRelated("poolstyle"), "pk", f.p2.ID)
			style := kroStyleOf(t, db, &pool, "poolstyle")
			djangotest.AssertEqual(t, kroHolds(t, style.Pool).ID, pool.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_one_to_one_multi_select_related
//
// Go: All returns copies of the rows that the styles refer to, so each
// style holds a pool equal to the one All returns.
func TestKnownRelatedObjectsReverseOneToOneMultiSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			pools := mustAll(t, orm.Query[Pool](db).SelectRelated("poolstyle").OrderBy("pk"))
			for _, i := range []int{1, 2} {
				back := kroHolds(t, kroStyleOf(t, db, &pools[i], "poolstyle").Pool)
				djangotest.AssertEqual(t, [2]any{back.ID, back.Name}, [2]any{pools[i].ID, pools[i].Name})
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_one_to_one_multi_prefetch_related
func TestKnownRelatedObjectsReverseOneToOneMultiPrefetchRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			pools := mustAll(t, orm.Query[Pool](db).PrefetchRelated("poolstyle").OrderBy("pk"))
			for _, i := range []int{1, 2} {
				if back := kroHolds(t, kroStyleOf(t, db, &pools[i], "poolstyle").Pool); back != &pools[i] {
					t.Errorf("pools[%d].poolstyle holds the pool %p, want %p", i, back, &pools[i])
				}
			}
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_reverse_fk_select_related_multiple
//
// Go: All returns copies of the rows that the pools refer to, so each pool
// holds a style equal to the one All returns.
func TestKnownRelatedObjectsReverseFKSelectRelatedMultiple(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		djangotest.AssertNumQueries(t, db, 1, func() {
			ps := mustAll(t, orm.Query[PoolStyle](db).Annotate(
				"pool_1", orm.FilteredRelation("pool"),
				"pool_2", orm.FilteredRelation("another_pool"),
			).SelectRelated("pool_1", "pool_2").OrderBy("-pk"))
			pool1 := frJoined[Pool](t, &ps[0], "pool_1")
			djangotest.AssertEqual(t, kroStyleOf(t, db, pool1, "poolstyle").ID, ps[0].ID)
			pool2 := frJoined[Pool](t, &ps[0], "pool_2")
			djangotest.AssertEqual(t, kroStyleOf(t, db, pool2, "another_style").ID, ps[0].ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_multilevel_reverse_fk_cyclic_select_related
func TestKnownRelatedObjectsMultilevelReverseFKCyclicSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, _ kroFixture) {
		ctx := context.Background()
		djangotest.AssertNumQueries(t, db, 3, func() {
			p := mustAll(t, orm.Query[PoolStyle](db).Annotate(
				"tournament_pool", orm.FilteredRelation("pool__tournament__pool"),
			).SelectRelated("tournament_pool", "tournament_pool__tournament"))
			joined := kroHolds(t, frJoined[Pool](t, &p[0], "tournament_pool").Tournament)
			pool, err := p[0].Pool.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Pool: %v", err)
			}
			tournament, err := pool.Tournament.Fetch(ctx, db)
			if err != nil {
				t.Fatalf("Tournament: %v", err)
			}
			djangotest.AssertEqual(t, joined.ID, tournament.ID)
		})
	})
}

// Ported from Django: tests/known_related_objects/tests.py::ExistingRelatedInstancesTests.test_multilevel_reverse_fk_select_related
func TestKnownRelatedObjectsMultilevelReverseFKSelectRelated(t *testing.T) {
	kroEach(t, func(t *testing.T, db *orm.DB, f kroFixture) {
		djangotest.AssertNumQueries(t, db, 2, func() {
			p := mustAll(t, orm.Query[Tournament](db).Filter("id", f.t2.ID).Annotate(
				"style", orm.FilteredRelation("pool__another_style"),
			).SelectRelated("style"))
			style := frJoined[PoolStyle](t, &p[0], "style")
			pool, err := style.AnotherPool.Fetch(context.Background(), db)
			if err != nil {
				t.Fatalf("AnotherPool: %v", err)
			}
			djangotest.AssertEqual(t, pool.ID, f.p3.ID)
		})
	})
}

// kroEmployee has a foreign key to its own model, so a filtered relation of
// two joins comes back to the model of the owner.
type kroEmployee struct {
	orm.RelCache
	ID   int64
	Name string              `orm:"max_length=30"`
	Boss orm.FK[kroEmployee] `orm:"null;on_delete=cascade;related_name=reports"`
}

// No Django test exists: a filtered relation of more than one join leaves the
// foreign key of its object alone, as Django's local_setter_noop does, even
// when the relation ends on a reverse relation to the model of the owner.
func TestKnownRelatedObjectsMultilevelFilteredRelationKeepsForeignKey(t *testing.T) {
	models := []any{djangotest.App("known_related_objects", &kroEmployee{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		boss := create(t, db, &kroEmployee{Name: "boss"})
		a := create(t, db, &kroEmployee{Name: "a", Boss: fkTo[kroEmployee](boss.ID)})
		b := create(t, db, &kroEmployee{Name: "b", Boss: fkTo[kroEmployee](boss.ID)})
		rows := mustAll(t, orm.Query[kroEmployee](db).Filter("pk", a.ID).Annotate(
			"colleague", orm.FilteredRelation("boss__reports", orm.Q("boss__reports__name", "b")),
		).SelectRelated("colleague"))
		colleague := frJoined[kroEmployee](t, &rows[0], "colleague")
		djangotest.AssertEqual(t, colleague.ID, b.ID)
		djangotest.AssertEqual(t, colleague.Boss.PK(), boss.ID)
	})
}
