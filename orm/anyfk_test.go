package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// afUser is the default model of the setting AF_USER_MODEL.
type afUser struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// Meta makes the model swappable by the setting AF_USER_MODEL.
func (afUser) Meta() orm.Meta { return orm.Meta{Swappable: "AF_USER_MODEL"} }

// afCustomUser replaces afUser.
type afCustomUser struct {
	ID    int64
	Email string `orm:"max_length=50"`
}

// afNote is the target of an AnyFK by label.
type afNote struct {
	ID   int64
	Text string `orm:"max_length=50"`
}

// afEntry refers to the user model by the setting and to afNote by label.
type afEntry struct {
	ID   int64
	User orm.AnyFK `orm:"to=AF_USER_MODEL;on_delete=cascade"`
	Note orm.AnyFK `orm:"to=anyfk.afnote;null;blank;on_delete=set_null"`
}

// afModels returns the models of the AnyFK tests, with AF_USER_MODEL set to
// label, or unset for "".
func afModels(label string) []any {
	var out []any
	if label != "" {
		out = append(out, djangotest.Swap("AF_USER_MODEL", label))
	}
	return append(out, djangotest.App("anyfk", &afUser{}, &afCustomUser{}, &afNote{}, &afEntry{}))
}

// afField returns the field name of afEntry.
func afField(t *testing.T, db *orm.DB, name string) *orm.Field {
	t.Helper()
	m, ok := db.Registry().ModelOf(afEntry{})
	if !ok {
		t.Fatal("afEntry is not registered")
	}
	f, ok := m.FieldByName(name)
	if !ok {
		t.Fatalf("afEntry has no field %s", name)
	}
	return f
}

// No Django test exists: an AnyFK to a setting without a value refers to the
// model whose Meta.Swappable names the setting, and one to a label to that
// model, matched without regard to case.
func TestAnyFKDefaultTarget(t *testing.T) {
	db := djangotest.NewDB(t, afModels("")...)
	djangotest.AssertEqual(t, afField(t, db, "User").Rel.Target.Name(), "afUser")
	djangotest.AssertEqual(t, afField(t, db, "Note").Rel.Target.Name(), "afNote")
	djangotest.AssertEqual(t, afField(t, db, "User").Rel.To, "AF_USER_MODEL")
}

// No Django test exists: an AnyFK to a setting refers to the model that the
// value of the setting names, as Django's ForeignKey(settings.AUTH_USER_MODEL)
// does. Joins, SelectRelated, PrefetchRelated, Fetch and the cascade of a
// delete follow it.
func TestAnyFKSwappedTarget(t *testing.T) {
	djangotest.EachDB(t, afModels("anyfk.afCustomUser"), func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		djangotest.AssertEqual(t, afField(t, db, "User").Rel.Target.Name(), "afCustomUser")

		u := afCustomUser{Email: "a@example.com"}
		must(t, orm.Query[afCustomUser](db).Create(ctx, &u))
		note := afNote{Text: "n"}
		must(t, orm.Query[afNote](db).Create(ctx, &note))
		e := afEntry{}
		e.User.SetObject(&u, u.ID)
		e.Note.SetPK(note.ID)
		must(t, orm.Query[afEntry](db).Create(ctx, &e))

		got, err := orm.Query[afEntry](db).Filter("user__email", "a@example.com").Get(ctx)
		must(t, err)
		djangotest.AssertEqual(t, got.User.PK(), u.ID)
		if _, loaded := got.User.Object(); loaded {
			t.Fatal("the user is loaded without SelectRelated")
		}
		obj, err := got.User.Fetch(ctx, db)
		must(t, err)
		djangotest.AssertEqual(t, obj.(*afCustomUser).Email, "a@example.com")

		got, err = orm.Query[afEntry](db).SelectRelated("user", "note").Get(ctx, "pk", e.ID)
		must(t, err)
		obj, loaded := got.User.Object()
		djangotest.AssertEqual(t, loaded, true)
		djangotest.AssertEqual(t, obj.(*afCustomUser).Email, "a@example.com")
		obj, _ = got.Note.Object()
		djangotest.AssertEqual(t, obj.(*afNote).Text, "n")

		rows, err := orm.Query[afEntry](db).PrefetchRelated("user").All(ctx)
		must(t, err)
		obj, loaded = rows[0].User.Object()
		djangotest.AssertEqual(t, loaded, true)
		djangotest.AssertEqual(t, obj.(*afCustomUser).ID, u.ID)

		_, err = orm.Query[afNote](db).Filter("pk", note.ID).Delete(ctx)
		must(t, err)
		got, err = orm.Query[afEntry](db).Get(ctx, "pk", e.ID)
		must(t, err)
		djangotest.AssertEqual(t, got.Note.Key(), nil)

		_, err = orm.Query[afCustomUser](db).Filter("pk", u.ID).Delete(ctx)
		must(t, err)
		n, err := orm.Query[afEntry](db).Count(ctx)
		must(t, err)
		djangotest.AssertEqual(t, n, int64(0))
	})
}

// No Django test exists: Fetch of an AnyFK that the code built and never
// saved does not know the target model.
func TestAnyFKFetchUnknownTarget(t *testing.T) {
	db := djangotest.NewDB(t, afModels("")...)
	var e afEntry
	e.User.SetPK(1)
	_, err := e.User.Fetch(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "target model is not known") {
		t.Fatalf("err = %v", err)
	}
}

// afNoTo is an AnyFK without the tag to=.
type afNoTo struct {
	ID   int64
	User orm.AnyFK
}

// afToOnFK has the tag to= on a typed FK.
type afToOnFK struct {
	ID   int64
	User orm.FK[afUser] `orm:"to=anyfk.afUser"`
}

// afMissing refers to a label that names no model.
type afMissing struct {
	ID   int64
	User orm.AnyFK `orm:"to=anyfk.nothing"`
}

// afNoDefault refers to a setting that has no value and no default model.
type afNoDefault struct {
	ID   int64
	User orm.AnyFK `orm:"to=AF_OTHER_MODEL"`
}

// No Django test exists: the registry refuses an AnyFK without to=, the tag
// to= on a typed relation, and a to= that names no model.
func TestAnyFKErrors(t *testing.T) {
	for _, tc := range []struct {
		model any
		want  string
	}{
		{&afNoTo{}, "an orm.AnyFK needs the tag to="},
		{&afToOnFK{}, "to= is only valid on an orm.AnyFK"},
		{&afMissing{}, "to=anyfk.nothing: orm: no model is registered under the label"},
		{&afNoDefault{}, "to=AF_OTHER_MODEL: the setting has no value and no model is swappable by it"},
	} {
		reg := orm.NewRegistry()
		_, err := reg.RegisterApp("anyfk", &afUser{})
		must(t, err)
		_, err = reg.RegisterApp("anyfk", tc.model)
		if err == nil {
			err = reg.Resolve()
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%T: err = %v, want %q", tc.model, err, tc.want)
		}
	}
}

// must fails the test on err.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
