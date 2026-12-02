package checks_test

import (
	"testing"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// Ported from Django: tests/model_fields/test_foreignkey.py::ForeignKeyTests.test_warning_when_unique_true_on_fk
func TestWarningWhenUniqueTrueOnFK(t *testing.T) {
	type Foo struct {
		ID int64
	}
	type FKUniqueTrue struct {
		ID      int64
		FkField orm.FK[Foo] `orm:"on_delete=cascade;unique"`
	}
	reg := modelRegistry(t, "model_fields", &Foo{}, &FKUniqueTrue{})
	assertMessages(t, modelMessages(reg), checks.Warning(
		"Setting unique=True on a ForeignKey has the same effect as using a OneToOneField.",
		checks.Hint("ForeignKey(unique=True) is usually better served by a OneToOneField."),
		checks.Obj("model_fields.FKUniqueTrue.fk_field"),
		checks.ID("fields.W342"),
	))
}
