package orm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// swRelation is Django's model_meta.Relation, a model that is not swappable.
type swRelation struct {
	ID int64
}

// swSwappable is Django's model_meta.Swappable.
type swSwappable struct {
	ID int64
}

// Meta makes the model swappable by the setting MODEL_META_TESTS_SWAPPED.
func (swSwappable) Meta() orm.Meta { return orm.Meta{Swappable: "MODEL_META_TESTS_SWAPPED"} }

// swRegistry returns an unresolved registry of the model_meta models with
// the setting MODEL_META_TESTS_SWAPPED set to value, or unset for "".
func swRegistry(t *testing.T, value string) (*orm.Registry, *orm.Model, *orm.Model) {
	t.Helper()
	reg := orm.NewRegistry()
	if err := reg.Swap("MODEL_META_TESTS_SWAPPED", value); err != nil {
		t.Fatal(err)
	}
	rel, err := reg.RegisterApp("model_meta", &swRelation{})
	if err != nil {
		t.Fatal(err)
	}
	swappable, err := reg.RegisterApp("model_meta", &swSwappable{})
	if err != nil {
		t.Fatal(err)
	}
	return reg, rel, swappable
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_plain_model_none
func TestSwappedPlainModelNone(t *testing.T) {
	_, rel, _ := swRegistry(t, "")
	djangotest.AssertEqual(t, rel.Swapped(), "")
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_unset
func TestSwappedUnset(t *testing.T) {
	_, _, swappable := swRegistry(t, "")
	djangotest.AssertEqual(t, swappable.Swapped(), "")
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_set_and_unset
func TestSwappedSetAndUnset(t *testing.T) {
	reg, _, swappable := swRegistry(t, "model_meta.swRelation")
	djangotest.AssertEqual(t, swappable.Swapped(), "model_meta.swRelation")
	if err := reg.Swap("MODEL_META_TESTS_SWAPPED", ""); err != nil {
		t.Fatal(err)
	}
	djangotest.AssertEqual(t, swappable.Swapped(), "")
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_setting_none
func TestSwappedSettingNone(t *testing.T) {
	_, _, swappable := swRegistry(t, "")
	djangotest.AssertEqual(t, swappable.Swapped(), "")
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_setting_non_label
func TestSwappedSettingNonLabel(t *testing.T) {
	_, _, swappable := swRegistry(t, "not-a-label")
	djangotest.AssertEqual(t, swappable.Swapped(), "not-a-label")
}

// Ported from Django: tests/model_meta/tests.py::SwappedTests.test_setting_self
func TestSwappedSettingSelf(t *testing.T) {
	_, _, swappable := swRegistry(t, "model_meta.swswappable")
	djangotest.AssertEqual(t, swappable.Swapped(), "")
}

// swArticle is Django's swappable_models.Article.
type swArticle struct {
	ID              int64
	Title           string `orm:"max_length=100"`
	PublicationDate orm.Date
}

// Meta makes the model swappable by the setting TEST_ARTICLE_MODEL.
func (swArticle) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_ARTICLE_MODEL"} }

// swAlternateArticle is Django's swappable_models.AlternateArticle.
type swAlternateArticle struct {
	ID              int64
	Title           string `orm:"max_length=100"`
	PublicationDate orm.Date
	Byline          string `orm:"max_length=100"`
}

// Ported from Django: tests/swappable_models/tests.py::SwappableModelTests.test_case_insensitive
func TestSwappableModelCaseInsensitive(t *testing.T) {
	djangotest.EachDB(t, []any{
		djangotest.Swap("TEST_ARTICLE_MODEL", "swappable_models.swarticle"),
		djangotest.App("swappable_models", &swArticle{}, &swAlternateArticle{}),
	}, func(t *testing.T, db *orm.DB) {
		if _, err := orm.Query[swArticle](db).All(context.Background()); err != nil {
			t.Fatal(err)
		}
		m, _ := db.Registry().ModelOf(swArticle{})
		djangotest.AssertEqual(t, m.Swapped(), "")
	})
}

// No Django test exists: a swapped model has no table, adds no reverse
// relation and is missing from Registry.Models, as from Django's
// apps.get_models.
func TestSwappedModelLeftOut(t *testing.T) {
	db := djangotest.NewDB(t,
		djangotest.Swap("TEST_ARTICLE_MODEL", "swappable_models.swAlternateArticle"),
		djangotest.App("swappable_models", &swArticle{}, &swAlternateArticle{}),
	)
	reg := db.Registry()
	for _, m := range reg.Models() {
		if m.Name() == "swArticle" {
			t.Fatal("Models() holds the swapped model")
		}
	}
	swapped := reg.SwappedModels()
	if len(swapped) != 1 || swapped[0].Name() != "swArticle" {
		t.Fatalf("SwappedModels() = %v", swapped)
	}
	if _, err := db.Exec(context.Background(), "SELECT 1 FROM swappable_models_swarticle"); err == nil {
		t.Fatal("the table of the swapped model exists")
	}
	err := orm.Query[swArticle](db).Create(context.Background(), &swArticle{Title: "a"})
	djangotest.AssertEqual(t, errString(err),
		"orm: Manager isn't available; 'swappable_models.swArticle' has been swapped for 'swappable_models.swAlternateArticle'")
}

// errString returns the message of err, or "" for nil.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// swParent is Django's managers_regress.Parent.
type swParent struct {
	ID   int64
	Name string `orm:"max_length=50"`
}

// swSwappableModel is the SwappableModel of Django's managers_regress
// tests.
type swSwappableModel struct {
	ID int64
}

// Meta makes the model swappable by the setting TEST_SWAPPABLE_MODEL, with
// the managers objects and stuff.
func (swSwappableModel) Meta() orm.Meta {
	return orm.Meta{
		Swappable: "TEST_SWAPPABLE_MODEL",
		Managers:  []orm.AnyManager{orm.NewManager[swSwappableModel]("objects", nil), orm.NewManager[swSwappableModel]("stuff", nil)},
	}
}

// swManagerDB returns a database of the managers_regress models with the
// swappable model swapped for swParent.
func swManagerDB(t *testing.T) *orm.DB {
	t.Helper()
	return djangotest.NewDB(t,
		djangotest.Swap("TEST_SWAPPABLE_MODEL", "managers_regress.swParent"),
		djangotest.App("managers_regress", &swParent{}, &swSwappableModel{}),
	)
}

// swManagerMsg is the message of a query of the swapped model.
const swManagerMsg = "Manager isn't available; 'managers_regress.swSwappableModel' has been swapped for 'managers_regress.swParent'"

// swAssertSwappedErr asserts that err carries swManagerMsg.
func swAssertSwappedErr(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), swManagerMsg) {
		t.Fatalf("err = %v, want %q", err, swManagerMsg)
	}
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_swappable_manager
func TestSwappableManager(t *testing.T) {
	db := swManagerDB(t)
	_, err := orm.DefaultQuery[swSwappableModel](db).All(context.Background())
	swAssertSwappedErr(t, err)
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_custom_swappable_manager
func TestCustomSwappableManager(t *testing.T) {
	db := swManagerDB(t)
	_, err := orm.ManagerQuery[swSwappableModel](db, "stuff").All(context.Background())
	swAssertSwappedErr(t, err)
}

// Ported from Django: tests/managers_regress/tests.py::ManagersRegressionTests.test_explicit_swappable_manager
func TestExplicitSwappableManager(t *testing.T) {
	db := swManagerDB(t)
	_, err := orm.ManagerQuery[swSwappableModel](db, "objects").All(context.Background())
	swAssertSwappedErr(t, err)
}

// swAlternateModel is the AlternateModel of Django's proxy_models test.
type swAlternateModel struct {
	ID int64
}

// swProxyModel is the ProxyModel of Django's proxy_models test, a proxy of
// the swapped swSwappableModel.
type swProxyModel struct{ swSwappableModel }

// Meta makes swProxyModel a proxy.
func (swProxyModel) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// Ported from Django: tests/proxy_models/tests.py::ProxyModelTests.test_swappable
func TestProxySwappable(t *testing.T) {
	reg := orm.NewRegistry()
	if err := reg.Swap("TEST_SWAPPABLE_MODEL", "proxy_models.swAlternateModel"); err != nil {
		t.Fatal(err)
	}
	for _, m := range []any{&swSwappableModel{}, &swAlternateModel{}} {
		if _, err := reg.RegisterApp("proxy_models", m); err != nil {
			t.Fatal(err)
		}
	}
	_, err := reg.RegisterApp("proxy_models", &swProxyModel{})
	djangotest.AssertEqual(t, errString(err), "orm: swProxyModel cannot proxy the swapped model 'proxy_models.swAlternateModel'")
}
