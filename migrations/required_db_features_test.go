package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// No Django test exists: CreateModel creates no table on a database without
// the features of RequiredDBFeatures or of another backend than
// RequiredDBVendor, as Django's Operation.allow_migrate_model checks
// Options.can_migrate. The state records both options.
func TestCreateModelRequiredDBFeatures(t *testing.T) {
	djangotest.EachDB(t, nil, func(t *testing.T, db *orm.DB) {
		for _, tc := range []struct {
			operation migrations.CreateModel
			table     string
			created   bool
		}{
			{
				operation: migrations.CreateModel{
					Name: "Commented", Fields: []migrations.FieldState{idField},
					RequiredDBFeatures: []orm.Feature{orm.FeatureComments},
				},
				table:   "test_crrdf_commented",
				created: db.Features().Comments,
			},
			{
				operation: migrations.CreateModel{
					Name: "Postgres", Fields: []migrations.FieldState{idField}, RequiredDBVendor: "postgres",
				},
				table:   "test_crrdf_postgres",
				created: db.Dialect().Name() == "postgres",
			},
			{
				operation: migrations.CreateModel{
					Name: "Unknown", Fields: []migrations.FieldState{idField},
					RequiredDBFeatures: []orm.Feature{"supports_unknown"},
				},
				table: "test_crrdf_unknown",
			},
		} {
			projectState := migrations.NewProjectState()
			newState := stateForwards(t, "test_crrdf", projectState, tc.operation)
			ms := modelOf(t, newState, "test_crrdf", tc.operation.Name)
			djangotest.AssertEqual(t, ms.RequiredDBFeatures, tc.operation.RequiredDBFeatures)
			djangotest.AssertEqual(t, ms.RequiredDBVendor, tc.operation.RequiredDBVendor)
			databaseForwards(t, db, "test_crrdf", tc.operation, projectState, newState)
			if tc.created {
				djangotest.AssertTableExists(t, db, tc.table)
			} else {
				djangotest.AssertTableNotExists(t, db, tc.table)
			}
			databaseBackwards(t, db, "test_crrdf", tc.operation, newState, projectState)
			djangotest.AssertTableNotExists(t, db, tc.table)
		}
	})
}

// No Django test exists: the writer writes RequiredDBFeatures and
// RequiredDBVendor on CreateModel, and imports the orm package for them.
func TestWriteRequiredDBFeatures(t *testing.T) {
	m := migrations.Migration{
		App: "migrations", Name: "0001_initial", Initial: true,
		Operations: []migrations.Operation{
			migrations.CreateModel{
				Name: "Pony", Fields: []migrations.FieldState{idField},
				RequiredDBFeatures: []orm.Feature{orm.FeatureComments, orm.FeatureCoveringIndexes},
				RequiredDBVendor:   "postgres",
			},
		},
	}
	src, err := migrations.RenderMigration("migrations", m)
	djangotest.AssertEqual(t, err, nil)
	assertContains(t, src, `"github.com/oliverhaas/djangogo/orm"`)
	assertContains(t, src, `RequiredDBFeatures: []orm.Feature{"supports_comments", "supports_covering_indexes"},`)
	assertContains(t, src, `RequiredDBVendor:   "postgres",`)
}

// rdfPony is a model that needs comments and PostgreSQL.
type rdfPony struct {
	ID int64
}

// Meta requires comments and PostgreSQL.
func (rdfPony) Meta() orm.Meta {
	return orm.Meta{RequiredDBFeatures: []orm.Feature{orm.FeatureComments}, RequiredDBVendor: "postgres"}
}

// No Django test exists: the state of a registry records the
// RequiredDBFeatures and RequiredDBVendor of a model, as Django's
// ModelState.from_model keeps every option.
func TestStateFromRegistryRequiredDBFeatures(t *testing.T) {
	reg := orm.NewRegistry()
	if _, err := reg.RegisterApp("test_rdf", &rdfPony{}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Resolve(); err != nil {
		t.Fatal(err)
	}
	ms := modelOf(t, migrations.StateFromRegistry(reg), "test_rdf", "rdfPony")
	djangotest.AssertEqual(t, ms.RequiredDBFeatures, []orm.Feature{orm.FeatureComments})
	djangotest.AssertEqual(t, ms.RequiredDBVendor, "postgres")
}
