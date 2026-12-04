package contenttypes

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/checks"
	"github.com/oliverhaas/djangogo/orm"
)

// maxModelNameLength is the max_length of ContentType.model.
const maxModelNameLength = 100

// Checks returns the system checks of the contenttypes app (Django's
// django.contrib.contenttypes.checks).
func (App) Checks() []checks.Check {
	return []checks.Check{
		{Run: CheckGenericForeignKeys, Tags: []string{checks.TagModels}},
		{Run: CheckModelNameLengths, Tags: []string{checks.TagModels}},
		{Run: CheckGenericRelations, Tags: []string{checks.TagModels}},
	}
}

// CheckGenericForeignKeys reports a generic foreign key or a generic relation
// whose name ends with an underscore (fields.E001), the part of Django's
// check_generic_foreign_keys that Registry.Resolve leaves to the checks:
// Resolve refuses a generic foreign key whose fields are missing or of the
// wrong kind with the messages of contenttypes.E001 to contenttypes.E004.
func CheckGenericForeignKeys(ctx *checks.Context) []checks.Message {
	var out []checks.Message
	for _, m := range checkedModels(ctx) {
		for _, pf := range m.PrivateFields() {
			if strings.HasSuffix(pf.Attr, "_") {
				out = append(out, checks.Error(
					"Field names must not end with an underscore.",
					checks.Obj(m.Label()+"."+pf.Attr),
					checks.ID("fields.E001"),
				))
			}
		}
	}
	return out
}

// CheckGenericRelations reports a generic relation whose related model has
// no generic foreign key on the two fields of the relation
// (contenttypes.E004), the check of Django's GenericRelation. The relation
// still works, as in Django.
func CheckGenericRelations(ctx *checks.Context) []checks.Message {
	var out []checks.Message
	for _, m := range checkedModels(ctx) {
		for _, gr := range m.GenericRelations() {
			if gr.Related == nil || gr.HasGenericKey() {
				continue
			}
			out = append(out, checks.Error(
				fmt.Sprintf("The GenericRelation defines a relation with the model '%s', "+
					"but that model does not have a GenericForeignKey.", gr.Related.Label()),
				checks.Obj(m.Label()+"."+gr.Name),
				checks.ID("contenttypes.E004"),
			))
		}
	}
	return out
}

// CheckModelNameLengths reports a model whose lowercased name is longer than
// the model column of ContentType holds, 100 characters (contenttypes.E005),
// Django's check_model_name_lengths.
func CheckModelNameLengths(ctx *checks.Context) []checks.Message {
	var out []checks.Message
	for _, m := range checkedModels(ctx) {
		if n := utf8.RuneCountInString(strings.ToLower(m.Name())); n > maxModelNameLength {
			out = append(out, checks.Error(
				fmt.Sprintf("Model names must be at most %d characters (got %d).", maxModelNameLength, n),
				checks.Obj(m),
				checks.ID("contenttypes.E005"),
			))
		}
	}
	return out
}

// checkedModels returns the models of the run of ctx: those of the apps it
// names, or every model.
func checkedModels(ctx *checks.Context) []*orm.Model {
	if ctx.Models == nil {
		return nil
	}
	var models []*orm.Model
	for _, m := range ctx.Models.Models() {
		if len(ctx.Apps) == 0 || slices.Contains(ctx.Apps, m.App()) {
			models = append(models, m)
		}
	}
	return models
}
