package orm_test

// Ports of tests/save_delete_hooks.

import (
	"context"
	"errors"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// sdhPerson is tests/save_delete_hooks/models.py::Person, which records the
// steps of its save in data.
type sdhPerson struct {
	ID        int64
	FirstName string `orm:"max_length=20"`
	LastName  string `orm:"max_length=20"`
	data      []string
	refuse    bool
}

func (p sdhPerson) String() string { return p.FirstName + " " + p.LastName }

// errSdhRefused is the error of BeforeSave for a person with refuse set.
var errSdhRefused = errors.New("refused")

// BeforeSave records the start of a save, or stops it when refuse is set.
func (p *sdhPerson) BeforeSave(context.Context, any) error {
	if p.refuse {
		return errSdhRefused
	}
	p.data = append(p.data, "Before save")
	return nil
}

// AfterSave records the end of a save.
func (p *sdhPerson) AfterSave(context.Context, any) error {
	p.data = append(p.data, "After save")
	return nil
}

// sdhModels returns the app of the save_delete_hooks tests.
func sdhModels() []any {
	return []any{djangotest.App("save_delete_hooks", &sdhPerson{})}
}

// Ported from Django: tests/save_delete_hooks/tests.py::SaveDeleteHookTests.test_basic
//
// The orm has no delete of one object, so the deletion half deletes the row
// through a queryset, which runs no hooks.
func TestSaveDeleteHooksBasic(t *testing.T) {
	djangotest.EachDB(t, sdhModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		people := orm.Query[sdhPerson](db)
		p := &sdhPerson{FirstName: "John", LastName: "Smith"}
		djangotest.AssertSequenceEqual(t, p.data, nil)
		if err := people.Save(ctx, p); err != nil {
			t.Fatalf("Save: %v", err)
		}
		djangotest.AssertSequenceEqual(t, p.data, []string{"Before save", "After save"})
		djangotest.AssertQuerySetEqual(t, people, []string{"John Smith"}, sdhPerson.String)

		if _, err := people.Filter("pk", p.ID).Delete(ctx); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		djangotest.AssertQuerySetEqual(t, people, []string{}, sdhPerson.String)
	})
}

// No Django test exists: Create runs the hooks as Save does, and an error of
// BeforeSave stops the save before any query.
func TestSaveHooksCreateAndRefuse(t *testing.T) {
	djangotest.EachDB(t, sdhModels(), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		people := orm.Query[sdhPerson](db)
		p := &sdhPerson{FirstName: "John", LastName: "Smith"}
		if err := people.Create(ctx, p); err != nil {
			t.Fatalf("Create: %v", err)
		}
		djangotest.AssertSequenceEqual(t, p.data, []string{"Before save", "After save"})
		if err := people.Save(ctx, p); err != nil {
			t.Fatalf("Save: %v", err)
		}
		djangotest.AssertSequenceEqual(t, p.data, []string{"Before save", "After save", "Before save", "After save"})

		p.refuse, p.FirstName = true, "Jane"
		djangotest.AssertNumQueries(t, db, 0, func() {
			djangotest.AssertErrorIs(t, people.Save(ctx, p), errSdhRefused)
			djangotest.AssertErrorIs(t, people.Create(ctx, &sdhPerson{refuse: true}), errSdhRefused)
		})
		djangotest.AssertQuerySetEqual(t, people, []string{"John Smith"}, sdhPerson.String)
	})
}
