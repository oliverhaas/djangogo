package migrations_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/migrations"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_rename_index
//
// Go: RenameIndex has no old_fields form, which names an unnamed
// index_together index, so the two cases with old_fields are left out.
func TestOptimizerRenameIndex(t *testing.T) {
	assertOptimizesTo(t, []migrations.Operation{
		migrations.RenameIndex{Model: "Pony", NewName: "mid_name", OldName: "old_name"},
		migrations.RenameIndex{Model: "Pony", NewName: "new_name", OldName: "mid_name"},
	}, []migrations.Operation{
		migrations.RenameIndex{Model: "Pony", NewName: "new_name", OldName: "old_name"},
	})
}

// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_add_rename_index
func TestOptimizerAddRenameIndex(t *testing.T) {
	tests := []struct {
		name    string
		index   migrations.Index
		renamed migrations.Index
	}{
		{
			"fields",
			migrations.Index{Fields: []string{"Weight", "Pink"}, Name: "mid_name"},
			migrations.Index{Fields: []string{"Weight", "Pink"}, Name: "new_name"},
		},
		{
			"expression",
			migrations.Index{Expressions: []orm.Expr{orm.Abs("weight")}, Name: "mid_name"},
			migrations.Index{Expressions: []orm.Expr{orm.Abs("weight")}, Name: "new_name"},
		},
		{
			"condition",
			migrations.Index{
				Expressions: []orm.Expr{orm.Abs("weight")}, Name: "mid_name", Condition: orm.Q("weight__gt", 0),
			},
			migrations.Index{
				Expressions: []orm.Expr{orm.Abs("weight")}, Name: "new_name", Condition: orm.Q("weight__gt", 0),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertOptimizesTo(t, []migrations.Operation{
				migrations.AddIndex{Model: "Pony", Index: tt.index},
				migrations.RenameIndex{Model: "Pony", NewName: "new_name", OldName: "mid_name"},
			}, []migrations.Operation{
				migrations.AddIndex{Model: "Pony", Index: tt.renamed},
			})
			assertDoesNotOptimize(t, []migrations.Operation{
				migrations.AddIndex{Model: "Pony", Index: tt.index},
				migrations.RenameIndex{Model: "Pony", NewName: "new_name", OldName: "other_name"},
			})
		})
	}
}

// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_model_rename_index_no_old_fields
func TestOptimizerCreateModelRenameIndexNoOldFields(t *testing.T) {
	assertDoesNotOptimize(t, []migrations.Operation{
		migrations.CreateModel{
			Name:    "Pony",
			Fields:  []migrations.FieldState{optimizerWeight, optimizerAge},
			Indexes: []migrations.Index{{Fields: []string{"Age"}, Name: "idx_pony_age"}},
		},
		migrations.RenameIndex{Model: "Pony", NewName: "idx_pony_age_new", OldName: "idx_pony_age"},
	})
}

// Ported from Django: tests/migrations/test_optimizer.py::OptimizerTests.test_create_model_no_reordering_of_inherited_model
//
// Go: CreateModel has no bases. ChildModel inherits from ParentModel
// through a one-to-one primary key to it, the parent link Django adds.
func TestOptimizerCreateModelNoReorderingOfInheritedModel(t *testing.T) {
	parentPtr := fkField("ParentModelPtr", "parentmodel_ptr_id", "migrations.ParentModel")
	parentPtr.RelKind, parentPtr.PrimaryKey = orm.RelO2O, true
	foo := charField("Foo", "foo", 255)
	parent := migrations.CreateModel{Name: "ParentModel", Fields: []migrations.FieldState{charField("Bar", "bar", 255)}}
	child := migrations.CreateModel{Name: "ChildModel", Fields: []migrations.FieldState{parentPtr, charField("Baz", "baz", 255)}}
	fk := fkField("FK", "fk_id", "migrations.ChildModel")
	assertOptimizesTo(t, []migrations.Operation{
		migrations.CreateModel{Name: "Other", Fields: []migrations.FieldState{foo}},
		parent,
		child,
		migrations.AddField{Model: "Other", Field: fk},
	}, []migrations.Operation{
		parent,
		child,
		migrations.CreateModel{Name: "Other", Fields: []migrations.FieldState{foo, fk}},
	})
}
