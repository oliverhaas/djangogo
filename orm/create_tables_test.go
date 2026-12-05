package orm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// cycleTeam and cyclePlayer reference each other, so neither table can be
// created with all of its foreign keys before the other one exists.
type cycleTeam struct {
	ID      int64
	Name    string              `orm:"max_length=50"`
	Captain orm.FK[cyclePlayer] `orm:"null"`
}

type cyclePlayer struct {
	ID   int64
	Name string `orm:"max_length=50"`
	Team orm.FK[cycleTeam]
}

// TestCreateTablesMutualForeignKeys creates two tables that reference each
// other, and both foreign keys are enforced afterwards.
//
// No Django test exists: Django's schema editor adds the foreign keys of a
// PostgreSQL table after the tables are created (deferred_sql), which every
// test database with such models relies on.
func TestCreateTablesMutualForeignKeys(t *testing.T) {
	djangotest.EachDB(t, []any{&cycleTeam{}, &cyclePlayer{}}, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		team := cycleTeam{Name: "Rovers"}
		if err := orm.Query[cycleTeam](db).Create(ctx, &team); err != nil {
			t.Fatal(err)
		}
		player := cyclePlayer{Name: "Ada"}
		player.Team.SetPK(team.ID)
		if err := orm.Query[cyclePlayer](db).Create(ctx, &player); err != nil {
			t.Fatal(err)
		}
		if _, err := orm.Query[cycleTeam](db).Filter("id", team.ID).Update(ctx, "captain", player.ID); err != nil {
			t.Fatal(err)
		}
		got, err := orm.Query[cycleTeam](db).Get(ctx, "captain__name", "Ada")
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, got.ID, team.ID)

		_, err = orm.Query[cycleTeam](db).Filter("id", team.ID).Update(ctx, "captain", player.ID+100)
		if !errors.Is(err, orm.ErrForeignKeyViolation) {
			t.Errorf("a captain that does not exist: %v, want a foreign key violation", err)
		}
	})
}

// rdfTag is the target of the many-to-many field of rdfCommented.
type rdfTag struct {
	ID int64
}

// rdfCommented is a model for a database with comments only.
type rdfCommented struct {
	ID   int64
	Tags orm.M2M[rdfTag]
}

// Meta requires comments.
func (rdfCommented) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureComments}}
}

// rdfSQLite is a model for SQLite only.
type rdfSQLite struct {
	ID int64
}

// Meta names SQLite as the only backend.
func (rdfSQLite) Meta() orm.Meta { return orm.Meta{RequiredDBVendor: "sqlite"} }

// No Django test exists: CreateTables creates no table for a model that the
// database does not fit (Meta.RequiredDBFeatures and Meta.RequiredDBVendor),
// and no join table for its many-to-many field, as Django's test database
// and migrate skip a model whose Options.can_migrate is false.
func TestCreateTablesRequiredDBFeatures(t *testing.T) {
	djangotest.EachDB(t, []any{&rdfTag{}, &rdfCommented{}, &rdfSQLite{}}, func(t *testing.T, db *orm.DB) {
		reg := db.Registry()
		commented, _ := reg.ModelOf(&rdfCommented{})
		onSQLite, _ := reg.ModelOf(&rdfSQLite{})
		tags, _ := commented.ManyToManyField("Tags")
		postgres := db.Dialect().Name() == "postgres"
		djangotest.AssertEqual(t, commented.CanMigrate(db.Dialect()), postgres)
		djangotest.AssertEqual(t, onSQLite.CanMigrate(db.Dialect()), !postgres)
		djangotest.AssertEqual(t, commented.RequiredDBFeatures(), []orm.Feature{orm.FeatureComments})
		djangotest.AssertEqual(t, onSQLite.RequiredDBVendor(), "sqlite")
		assertTable := djangotest.AssertTableNotExists
		if postgres {
			assertTable = djangotest.AssertTableExists
		}
		assertTable(t, db, commented.Table())
		assertTable(t, db, tags.Rel.Through.Table())
		assertSQLite := djangotest.AssertTableExists
		if postgres {
			assertSQLite = djangotest.AssertTableNotExists
		}
		assertSQLite(t, db, onSQLite.Table())
		tag, _ := reg.ModelOf(&rdfTag{})
		djangotest.AssertTableExists(t, db, tag.Table())
	})
}

// No Django test exists: Features.Supports answers for the feature names of
// Django's connection.features, and is false for a name it does not know.
func TestFeaturesSupports(t *testing.T) {
	f := orm.Features{Comments: true}
	djangotest.AssertEqual(t, f.Supports(orm.FeatureComments), true)
	djangotest.AssertEqual(t, f.Supports(orm.FeatureCoveringIndexes), false)
	djangotest.AssertEqual(t, f.Supports(orm.FeaturePartialIndexes), true)
	djangotest.AssertEqual(t, f.Supports("supports_unknown"), false)
}
