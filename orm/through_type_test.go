package orm_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// btBook is the target of btAuthor.Books.
type btBook struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// btAuthor has a many-to-many field with an auto-created through model.
type btAuthor struct {
	ID    int64
	Name  string `orm:"max_length=50"`
	Books orm.M2M[btBook]
}

// btAuthorBooks is the type of the rows of the through model of
// btAuthor.Books. The foreign keys are named after the models btAuthor and
// btBook, with the first letter in upper case.
type btAuthorBooks struct {
	ID       int64
	BtAuthor orm.FK[btAuthor]
	BtBook   orm.FK[btBook]
}

// btWrongTarget has a foreign key to the wrong model.
type btWrongTarget struct {
	ID       int64
	BtAuthor orm.FK[btAuthor]
	BtBook   orm.FK[btAuthor]
}

// btMissingField lacks the foreign key to btBook.
type btMissingField struct {
	ID       int64
	BtAuthor orm.FK[btAuthor]
}

// btExtraField has a field that the through model does not have.
type btExtraField struct {
	ID       int64
	BtAuthor orm.FK[btAuthor]
	BtBook   orm.FK[btBook]
	Note     string
}

// btTagged gives a field an orm tag.
type btTagged struct {
	ID       int64
	BtAuthor orm.FK[btAuthor] `orm:"on_delete=cascade"`
	BtBook   orm.FK[btBook]
}

// No Django test exists: Django's Author.books.through is a model class. In
// Go, RegisterThrough binds a struct type to the through model, so that Query
// reads, creates and deletes the rows of the join table with that type, and
// the many-to-many manager sees the rows.
func TestRegisterThroughQueries(t *testing.T) {
	models := []any{
		djangotest.App("throughtype", &btBook{}, &btAuthor{}),
		djangotest.Through(&btAuthorBooks{}, &btAuthor{}, "books"),
	}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		m, ok := db.Registry().ModelOf(&btAuthorBooks{})
		if !ok {
			t.Fatal("btAuthorBooks is not bound")
		}
		authorModel, _ := db.Registry().ModelOf(btAuthor{})
		books, _ := authorModel.ManyToManyField("books")
		if m != books.Rel.Through {
			t.Fatalf("ModelOf(btAuthorBooks) = %s, want the through model of btAuthor.Books", m.Label())
		}
		djangotest.AssertEqual(t, m.AutoCreated(), true)
		djangotest.AssertEqual(t, m.Name(), "btAuthor_books")
		djangotest.AssertEqual(t, m.Table(), "throughtype_btauthor_books")
		djangotest.AssertEqual(t, m.VerboseName(), "btauthor-btbook relationship")
		djangotest.AssertEqual(t, m.GoType(), reflect.TypeFor[btAuthorBooks]())

		author := create(t, db, &btAuthor{Name: "Author"})
		first := create(t, db, &btBook{Name: "First"})
		second := create(t, db, &btBook{Name: "Second"})

		// A row created through the type is a link of the manager.
		row := create(t, db, &btAuthorBooks{BtAuthor: fkTo[btAuthor](author.ID), BtBook: fkTo[btBook](first.ID)})
		if row.ID == 0 {
			t.Fatal("the created row has no primary key")
		}
		linked := mustAll(t, orm.Many[btBook](db, author, "books").OrderBy("id"))
		djangotest.AssertEqual(t, len(linked), 1)
		djangotest.AssertEqual(t, linked[0].ID, first.ID)

		// A link the manager adds is a row of the type.
		if err := orm.Many[btBook](db, author, "books").Add(ctx, second); err != nil {
			t.Fatal(err)
		}
		rows := mustAll(t, orm.Query[btAuthorBooks](db).Filter("btauthor", author.ID).OrderBy("id"))
		djangotest.AssertEqual(t, len(rows), 2)
		djangotest.AssertEqual(t, rows[0].ID, row.ID)
		djangotest.AssertEqual(t, rows[0].BtBook.PK(), first.ID)
		djangotest.AssertEqual(t, rows[1].BtAuthor.PK(), author.ID)
		djangotest.AssertEqual(t, rows[1].BtBook.PK(), second.ID)

		// A row deleted through the type is no link of the manager.
		n, err := orm.Query[btAuthorBooks](db).Filter("btbook", first.ID).Delete(ctx)
		if err != nil {
			t.Fatal(err)
		}
		djangotest.AssertEqual(t, n, int64(1))
		linked = mustAll(t, orm.Many[btBook](db, author, "books").OrderBy("id"))
		djangotest.AssertEqual(t, len(linked), 1)
		djangotest.AssertEqual(t, linked[0].ID, second.ID)
	})
}

// newThroughRegistry returns a registry with btBook and btAuthor registered
// and not resolved.
func newThroughRegistry(t *testing.T) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	for _, m := range []any{&btBook{}, &btAuthor{}} {
		if _, err := reg.RegisterApp("throughtype", m); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

// No Django test exists: RegisterThrough binds a type after Resolve too, and
// Resolve binds it again to the through model that it builds anew. A type
// whose fields differ from those of the through model is refused, by
// RegisterThrough after Resolve and by Resolve before it.
func TestRegisterThroughErrors(t *testing.T) {
	t.Run("after Resolve", func(t *testing.T) {
		reg := newThroughRegistry(t)
		if err := reg.Resolve(); err != nil {
			t.Fatal(err)
		}
		if err := reg.RegisterThrough(btAuthorBooks{}, &btAuthor{}, "Books"); err != nil {
			t.Fatal(err)
		}
		// The same binding again is no error.
		if err := reg.RegisterThrough(&btAuthorBooks{}, btAuthor{}, "Books"); err != nil {
			t.Fatal(err)
		}
		if err := reg.Resolve(); err != nil {
			t.Fatal(err)
		}
		authorModel, _ := reg.ModelOf(btAuthor{})
		books, _ := authorModel.ManyToManyField("books")
		m, ok := reg.ModelOf(btAuthorBooks{})
		if !ok || m != books.Rel.Through {
			t.Fatal("btAuthorBooks is not bound to the through model that the second Resolve built")
		}
		pk := m.PrimaryKey()
		djangotest.AssertEqual(t, pk.GoType(), reflect.TypeFor[int64]())
	})
	t.Run("mismatch after Resolve", func(t *testing.T) {
		reg := newThroughRegistry(t)
		if err := reg.Resolve(); err != nil {
			t.Fatal(err)
		}
		err := reg.RegisterThrough(&btMissingField{}, &btAuthor{}, "books")
		assertErrorContains(t, err,
			"does not match the through model throughtype.btAuthor_books: it has no field BtBook of type orm.FK[btBook]")
		if _, ok := reg.ModelOf(btMissingField{}); ok {
			t.Error("a refused type is bound")
		}
	})
	t.Run("mismatch before Resolve", func(t *testing.T) {
		for _, tc := range []struct {
			row  any
			want string
		}{
			{&btWrongTarget{}, "field BtBook has the type "},
			{&btExtraField{}, "the through model has no field Note"},
			{&btTagged{}, "field BtAuthor has an orm tag"},
		} {
			reg := newThroughRegistry(t)
			if err := reg.RegisterThrough(tc.row, &btAuthor{}, "books"); err != nil {
				t.Fatal(err)
			}
			err := reg.Resolve()
			assertErrorContains(t, err, "does not match the through model throughtype.btAuthor_books: ")
			assertErrorContains(t, err, tc.want)
		}
	})
	t.Run("wrong field or row", func(t *testing.T) {
		reg := newThroughRegistry(t)
		assertErrorContains(t, reg.RegisterThrough(&btAuthorBooks{}, &btAuthor{}, "name"),
			"model throughtype.btAuthor has no many-to-many field name")
		assertErrorContains(t, reg.RegisterThrough(&btBook{}, &btAuthor{}, "books"),
			"is the registered model throughtype.btBook")
		if err := reg.RegisterThrough(&btAuthorBooks{}, &btAuthor{}, "books"); err != nil {
			t.Fatal(err)
		}
		assertErrorContains(t, reg.RegisterThrough(&btExtraField{}, &btAuthor{}, "books"),
			"the through model of field Books of model throughtype.btAuthor is already bound to")
	})
}
