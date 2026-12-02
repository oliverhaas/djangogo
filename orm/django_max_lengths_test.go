package orm_test

import (
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// mlenPersonWithDefaultMaxLengths is
// tests/max_lengths/models.py::PersonWithDefaultMaxLengths.
type mlenPersonWithDefaultMaxLengths struct {
	ID       int64
	Email    string `orm:"type=email"`
	Vcard    orm.FieldFile
	Homepage string `orm:"type=url"`
	Avatar   string `orm:"type=filepath"`
}

// mlenPersonWithCustomMaxLengths is
// tests/max_lengths/models.py::PersonWithCustomMaxLengths.
type mlenPersonWithCustomMaxLengths struct {
	ID       int64
	Email    string        `orm:"type=email;max_length=250"`
	Vcard    orm.FieldFile `orm:"max_length=250"`
	Homepage string        `orm:"type=url;max_length=250"`
	Avatar   string        `orm:"type=filepath;max_length=250"`
}

// mlenModels returns the model list for the max_lengths test app.
func mlenModels() []any {
	return []any{djangotest.App("max_lengths", &mlenPersonWithDefaultMaxLengths{}, &mlenPersonWithCustomMaxLengths{})}
}

// mlenVerifyMaxLength checks the max length of the field name of the model
// of v.
func mlenVerifyMaxLength(t *testing.T, reg *orm.Registry, v any, name string, length int) {
	t.Helper()
	m, ok := reg.ModelOf(v)
	djangotest.AssertEqual(t, ok, true)
	f, ok := m.FieldByName(name)
	djangotest.AssertEqual(t, ok, true)
	djangotest.AssertEqual(t, f.MaxLength, length)
}

// Ported from Django: tests/max_lengths/tests.py::MaxLengthArgumentsTests.test_default_max_lengths
func TestDefaultMaxLengths(t *testing.T) {
	reg := djangotest.NewRegistry(t, mlenModels()...)
	p := &mlenPersonWithDefaultMaxLengths{}
	mlenVerifyMaxLength(t, reg, p, "Email", 254)
	mlenVerifyMaxLength(t, reg, p, "Vcard", 100)
	mlenVerifyMaxLength(t, reg, p, "Homepage", 200)
	mlenVerifyMaxLength(t, reg, p, "Avatar", 100)
}

// Ported from Django: tests/max_lengths/tests.py::MaxLengthArgumentsTests.test_custom_max_lengths
func TestCustomMaxLengths(t *testing.T) {
	reg := djangotest.NewRegistry(t, mlenModels()...)
	p := &mlenPersonWithCustomMaxLengths{}
	for _, name := range []string{"Email", "Vcard", "Homepage", "Avatar"} {
		mlenVerifyMaxLength(t, reg, p, name, 250)
	}
}

// Ported from Django: tests/max_lengths/tests.py::MaxLengthORMTests.test_custom_max_lengths
func TestCustomMaxLengthsORM(t *testing.T) {
	djangotest.EachDB(t, mlenModels(), func(t *testing.T, db *orm.DB) {
		// a value longer than any of the default fields could hold.
		long := strings.Repeat("X", 250)
		for _, field := range []string{"email", "vcard", "homepage", "avatar"} {
			p := &mlenPersonWithCustomMaxLengths{
				Email: "someone@example.com", Vcard: orm.FieldFile{Name: "vcard"},
				Homepage: "http://example.com/", Avatar: "me.jpg",
			}
			var got func(*mlenPersonWithCustomMaxLengths) string
			switch field {
			case "email":
				p.Email, got = long, func(p *mlenPersonWithCustomMaxLengths) string { return p.Email }
			case "vcard":
				p.Vcard.Name, got = long, func(p *mlenPersonWithCustomMaxLengths) string { return p.Vcard.Name }
			case "homepage":
				p.Homepage, got = long, func(p *mlenPersonWithCustomMaxLengths) string { return p.Homepage }
			case "avatar":
				p.Avatar, got = long, func(p *mlenPersonWithCustomMaxLengths) string { return p.Avatar }
			}
			create(t, db, p)
			djangotest.AssertEqual(t, got(p), long)
			stored := mustGet(t, orm.Query[mlenPersonWithCustomMaxLengths](db), "pk", p.ID)
			djangotest.AssertEqual(t, got(&stored), long)
		}
	})
}
