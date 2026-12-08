package auth_test

import (
	"context"
	"testing"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// Article is Django's swappable_models.Article.
type Article struct {
	ID              int64
	Title           string `orm:"max_length=100"`
	PublicationDate orm.Date
}

// Meta makes the model swappable by the setting TEST_ARTICLE_MODEL.
func (Article) Meta() orm.Meta { return orm.Meta{Swappable: "TEST_ARTICLE_MODEL"} }

// AlternateArticle is Django's swappable_models.AlternateArticle.
type AlternateArticle struct {
	ID              int64
	Title           string `orm:"max_length=100"`
	PublicationDate orm.Date
	Byline          string `orm:"max_length=100"`
}

// Ported from Django: tests/swappable_models/tests.py::SwappableModelTests.test_generated_data
//
// Permissions and content types are not created for a swapped model.
func TestSwappableModelGeneratedData(t *testing.T) {
	models := append(authModels(),
		djangotest.Swap("TEST_ARTICLE_MODEL", "swappable_models.AlternateArticle"),
		djangotest.App("swappable_models", &Article{}, &AlternateArticle{}),
	)
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		// Re-run migrate. This will re-build the permissions and content
		// types.
		_, err := auth.SyncPermissions(ctx, db)
		must(t, err)

		// Content types and permissions exist for the swapped model, but not
		// for the swappable model.
		type appModel struct{ app, model string }
		perms, err := orm.Query[auth.Permission](db).All(ctx)
		must(t, err)
		permModels := map[appModel]bool{}
		for _, p := range perms {
			ct, err := contenttypes.GetForID(ctx, db, p.ContentTypeID)
			must(t, err)
			permModels[appModel{ct.AppLabel, ct.Model}] = true
		}
		djangotest.AssertEqual(t, permModels[appModel{"swappable_models", "alternatearticle"}], true)
		djangotest.AssertEqual(t, permModels[appModel{"swappable_models", "article"}], false)

		cts, err := orm.Query[contenttypes.ContentType](db).All(ctx)
		must(t, err)
		ctModels := map[appModel]bool{}
		for _, ct := range cts {
			ctModels[appModel{ct.AppLabel, ct.Model}] = true
		}
		djangotest.AssertEqual(t, ctModels[appModel{"swappable_models", "alternatearticle"}], true)
		djangotest.AssertEqual(t, ctModels[appModel{"swappable_models", "article"}], false)
	})
}
